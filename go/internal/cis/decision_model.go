package cis

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	ort "github.com/yalue/onnxruntime_go"
	"github.com/yugavto/apps/pkg/ortenv"
)

const (
	decisionMaxLen         = 64
	decisionConcurrency    = 2
	decisionDefaultTimeout = 50 * time.Millisecond
)

var (
	ErrDecisionBusy   = errors.New("decision model busy (timeout)")
	ErrDecisionClosed = errors.New("decision model closed")
)

type decisionLabelsFile struct {
	Version    string   `json:"version"`
	NumClasses int      `json:"num_classes"`
	Labels     []string `json:"labels"`
}

// DecisionPrediction holds the structured output of one ONNX inference pass.
type DecisionPrediction struct {
	Labels      []string           `json:"predicted"`
	Scores      map[string]float64 `json:"scores,omitempty"`
	InferenceMs int64              `json:"inference_ms"`
}

type decisionSlot struct {
	session       *ort.AdvancedSession
	inputIDs      *ort.Tensor[int64]
	attentionMask *ort.Tensor[int64]
	tokenTypeIDs  *ort.Tensor[int64]
	output        *ort.Tensor[float32]
	idsBuf        []int64
	maskBuf       []int64
	typeBuf       []int64
}

func (sl *decisionSlot) destroy() {
	if sl == nil {
		return
	}
	if sl.session != nil {
		sl.session.Destroy()
	}
	if sl.inputIDs != nil {
		sl.inputIDs.Destroy()
	}
	if sl.attentionMask != nil {
		sl.attentionMask.Destroy()
	}
	if sl.tokenTypeIDs != nil {
		sl.tokenTypeIDs.Destroy()
	}
	if sl.output != nil {
		sl.output.Destroy()
	}
}

// DecisionModel runs local ONNX int8 multi-label inference with bounded concurrency (pool=2)
// and single-threaded ORT sessions to protect the 2 vCPU host.
type DecisionModel struct {
	tokenizer  *WordPieceTokenizer
	labels     []string
	thresholds []float32
	pool       chan *decisionSlot
	slots      []*decisionSlot
	closeOnce  sync.Once
	closed     bool
	mu         sync.RWMutex
}

// NewDecisionModel loads search_decision_int8.onnx, vocab.txt, labels.json, thresholds.json from dir.
func NewDecisionModel(dir string) (*DecisionModel, error) {
	if dir == "" {
		return nil, nil
	}
	if err := ortenv.Init(); err != nil {
		return nil, err
	}

	tok, err := LoadWordPieceTokenizer(filepath.Join(dir, "vocab.txt"))
	if err != nil {
		return nil, fmt.Errorf("load vocab: %w", err)
	}

	lblRaw, err := os.ReadFile(filepath.Join(dir, "labels.json"))
	if err != nil {
		return nil, fmt.Errorf("read labels.json: %w", err)
	}
	var lf decisionLabelsFile
	if err := json.Unmarshal(lblRaw, &lf); err != nil {
		return nil, fmt.Errorf("parse labels.json: %w", err)
	}
	if len(lf.Labels) == 0 {
		return nil, errors.New("labels.json has 0 labels")
	}

	thRaw, err := os.ReadFile(filepath.Join(dir, "thresholds.json"))
	if err != nil {
		return nil, fmt.Errorf("read thresholds.json: %w", err)
	}
	var thMap map[string]float64
	if err := json.Unmarshal(thRaw, &thMap); err != nil {
		return nil, fmt.Errorf("parse thresholds.json: %w", err)
	}
	thresholds := make([]float32, len(lf.Labels))
	for i, lbl := range lf.Labels {
		if v, ok := thMap[lbl]; ok && v > 0 && v < 1 {
			thresholds[i] = float32(v)
		} else {
			thresholds[i] = 0.75
		}
	}

	modelPath := filepath.Join(dir, "search_decision_int8.onnx")
	if _, err := os.Stat(modelPath); err != nil {
		return nil, fmt.Errorf("stat model: %w", err)
	}

	dm := &DecisionModel{
		tokenizer:  tok,
		labels:     lf.Labels,
		thresholds: thresholds,
		pool:       make(chan *decisionSlot, decisionConcurrency),
		slots:      make([]*decisionSlot, 0, decisionConcurrency),
	}

	numClasses := int64(len(lf.Labels))
	for i := 0; i < decisionConcurrency; i++ {
		sl, err := newDecisionSlot(modelPath, numClasses)
		if err != nil {
			dm.Close()
			return nil, fmt.Errorf("init slot %d: %w", i, err)
		}
		dm.slots = append(dm.slots, sl)
		dm.pool <- sl
	}

	return dm, nil
}

func newDecisionSlot(modelPath string, numClasses int64) (*decisionSlot, error) {
	idsBuf := make([]int64, decisionMaxLen)
	maskBuf := make([]int64, decisionMaxLen)
	typeBuf := make([]int64, decisionMaxLen)

	inShape := ort.NewShape(1, decisionMaxLen)
	inIDs, err := ort.NewTensor(inShape, idsBuf)
	if err != nil {
		return nil, err
	}
	inMask, err := ort.NewTensor(inShape, maskBuf)
	if err != nil {
		inIDs.Destroy()
		return nil, err
	}
	inType, err := ort.NewTensor(inShape, typeBuf)
	if err != nil {
		inIDs.Destroy()
		inMask.Destroy()
		return nil, err
	}

	outShape := ort.NewShape(1, numClasses)
	outTensor, err := ort.NewEmptyTensor[float32](outShape)
	if err != nil {
		inIDs.Destroy()
		inMask.Destroy()
		inType.Destroy()
		return nil, err
	}

	opts, err := ortenv.NewSingleThreadOptions()
	if err != nil {
		inIDs.Destroy()
		inMask.Destroy()
		inType.Destroy()
		outTensor.Destroy()
		return nil, err
	}
	defer opts.Destroy()

	session, err := ort.NewAdvancedSession(
		modelPath,
		[]string{"input_ids", "attention_mask", "token_type_ids"},
		[]string{"logits"},
		[]ort.Value{inIDs, inMask, inType},
		[]ort.Value{outTensor},
		opts,
	)
	if err != nil {
		inIDs.Destroy()
		inMask.Destroy()
		inType.Destroy()
		outTensor.Destroy()
		return nil, err
	}

	return &decisionSlot{
		session:       session,
		inputIDs:      inIDs,
		attentionMask: inMask,
		tokenTypeIDs:  inType,
		output:        outTensor,
		idsBuf:        idsBuf,
		maskBuf:       maskBuf,
		typeBuf:       typeBuf,
	}, nil
}

// Predict executes one bounded inference pass. Returns ErrDecisionBusy if all slots are occupied past timeout.
func (dm *DecisionModel) Predict(ctx context.Context, query string) (*DecisionPrediction, error) {
	if dm == nil {
		return nil, nil
	}
	dm.mu.RLock()
	if dm.closed {
		dm.mu.RUnlock()
		return nil, ErrDecisionClosed
	}

	var slot *decisionSlot
	select {
	case slot = <-dm.pool:
	case <-ctx.Done():
		dm.mu.RUnlock()
		return nil, ErrDecisionBusy
	}
	defer func() {
		dm.pool <- slot
		dm.mu.RUnlock()
	}()

	start := time.Now()
	dm.tokenizer.EncodeInto(query, slot.idsBuf, slot.maskBuf, slot.typeBuf)
	if err := slot.session.Run(); err != nil {
		return nil, fmt.Errorf("onnx run: %w", err)
	}
	elapsed := time.Since(start).Milliseconds()

	logits := slot.output.GetData()
	if len(logits) != len(dm.labels) {
		return nil, fmt.Errorf("unexpected logits len %d != %d", len(logits), len(dm.labels))
	}

	pred := &DecisionPrediction{
		Labels:      make([]string, 0, 4),
		Scores:      make(map[string]float64, 4),
		InferenceMs: elapsed,
	}
	qLower := strings.ToLower(query)
	for i, logit := range logits {
		prob := float32(1.0 / (1.0 + math.Exp(float64(-logit))))
		if prob >= dm.thresholds[i] {
			lbl := dm.labels[i]
			if lbl == "trans:auto" && !hasAutoTransHint(qLower) {
				continue
			}
			pred.Labels = append(pred.Labels, lbl)
			pred.Scores[lbl] = math.Round(float64(prob)*10000) / 10000
		}
	}
	return pred, nil
}

// Close waits for in-flight predictions and releases all ONNX sessions and tensors.
func (dm *DecisionModel) Close() {
	if dm == nil {
		return
	}
	dm.closeOnce.Do(func() {
		dm.mu.Lock()
		dm.closed = true
		for _, sl := range dm.slots {
			sl.destroy()
		}
		dm.slots = nil
		dm.mu.Unlock()
	})
}

func hasAutoTransHint(qLower string) bool {
	return strings.Contains(qLower, "автомат") ||
		strings.Contains(qLower, "акпп") ||
		strings.Contains(qLower, "auto") ||
		strings.Contains(qLower, "коробк")
}

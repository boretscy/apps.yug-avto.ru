package cis

import (
	"context"
	"os"
	"path/filepath"
	"sort"
	"testing"
	"time"

	"github.com/yugavto/apps/internal/orientation"
)

func TestDecisionModelWithYOLOAndLatency(t *testing.T) {
	modelDir := os.Getenv("SEARCH_DECISION_DIR")
	if modelDir == "" {
		modelDir = "/var/www/admin/data/www/models/search_decision"
	}
	if _, err := os.Stat(filepath.Join(modelDir, "search_decision_int8.onnx")); os.IsNotExist(err) {
		t.Skipf("decision model not found at %s", modelDir)
	}

	// 1. Co-load yolov8n.onnx in the exact same process (Phase 3 gate B2)
	yoloPath := "../../yolov8n.onnx"
	if _, err := os.Stat(yoloPath); err == nil {
		det, err := orientation.NewDetector(yoloPath)
		if err != nil {
			t.Fatalf("NewDetector(yolov8n.onnx) failed: %v", err)
		}
		defer det.Destroy()
		t.Log("Co-loaded yolov8n.onnx successfully with Threads=1")
	}

	// 2. Load DecisionModel (pool=2, Threads=1)
	dm, err := NewDecisionModel(modelDir)
	if err != nil {
		t.Fatalf("NewDecisionModel failed: %v", err)
	}
	defer dm.Close()

	// 3. Smoke assertions on key queries (including mixed negations)
	smoke := []struct {
		query    string
		wantLbl  string
	}{
		{"кроссовер на автомате в краснодаре", "body:crossover"},
		{"семейный внедорожник не китайский", "neg:not_chinese"},
		{"киа кроссовер кроме механики", "not_trans:mech"},
		{"с пробегом полный привод дизель", "drive:full"},
	}
	for _, sc := range smoke {
		ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
		pred, err := dm.Predict(ctx, sc.query)
		cancel()
		if err != nil {
			t.Fatalf("Predict(%q) error: %v", sc.query, err)
		}
		found := false
		for _, l := range pred.Labels {
			if l == sc.wantLbl {
				found = true
				break
			}
		}
		t.Logf("Q=%q => labels=%v scores=%v (%dms)", sc.query, pred.Labels, pred.Scores, pred.InferenceMs)
		if !found {
			t.Errorf("Q=%q expected label %q in %v", sc.query, sc.wantLbl, pred.Labels)
		}
	}

	// 4. Real p50/p95 CPU latency benchmark on host (46.29.9.98, 2 vCPU)
	queries := []string{
		"кроссовер на автомате в краснодаре",
		"семейный внедорожник не китайский",
		"киа кроссовер кроме рио",
		"с пробегом полный привод дизель до 2 млн",
		"лада веста седан механика",
		"новый гибрид без вариатора",
	}
	const runs = 60
	latMs := make([]float64, 0, runs)
	for i := 0; i < runs; i++ {
		q := queries[i%len(queries)]
		t0 := time.Now()
		ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
		_, err := dm.Predict(ctx, q)
		cancel()
		if err != nil {
			t.Fatalf("bench run %d error: %v", i, err)
		}
		latMs = append(latMs, float64(time.Since(t0).Microseconds())/1000.0)
	}
	sort.Float64s(latMs)
	p50 := latMs[int(float64(runs)*0.50)]
	p95 := latMs[int(float64(runs)*0.95)]
	t.Logf("Host 46.29.9.98 latency (%d runs, Threads=1): p50=%.2f ms, p95=%.2f ms (gate <= 40 ms)", runs, p50, p95)
	if p95 > 40.0 {
		t.Errorf("p95 latency %.2f ms exceeds 40 ms gate", p95)
	}
}

func TestDecisionModelV3HardNegatives(t *testing.T) {
	modelDir := os.Getenv("SEARCH_DECISION_DIR")
	if modelDir == "" {
		modelDir = "/var/www/admin/data/www/models/search_decision"
	}
	if _, err := os.Stat(filepath.Join(modelDir, "search_decision_int8.onnx")); os.IsNotExist(err) {
		t.Skipf("decision model not found at %s", modelDir)
	}
	dm, err := NewDecisionModel(modelDir)
	if err != nil {
		t.Fatalf("NewDecisionModel: %v", err)
	}
	defer dm.Close()

	antiCases := []string{
		"Авто китай",
		"Авто",
		"Газ",
		"танк 4",
		"Шкода р",
		"Тойота рав 4",
		"Машина за 1,700",
		"Вакансии",
	}
	for _, q := range antiCases {
		ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
		pred, err := dm.Predict(ctx, q)
		cancel()
		if err != nil {
			t.Fatalf("Predict(%q): %v", q, err)
		}
		if len(pred.Labels) > 0 {
			t.Errorf("Hard negative %q triggered false positives: %v (scores=%v)", q, pred.Labels, pred.Scores)
		} else {
			t.Logf("Hard negative %q => [] (PASS)", q)
		}
	}
}

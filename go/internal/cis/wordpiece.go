package cis

import (
	"bufio"
	"fmt"
	"os"
	"strings"
	"unicode"
)

const (
	wordPieceMaxInputChars = 100
	wordPiecePadToken      = "[PAD]"
	wordPieceUnkToken      = "[UNK]"
	wordPieceClsToken      = "[CLS]"
	wordPieceSepToken      = "[SEP]"
)

// WordPieceTokenizer implements cased BERT WordPiece tokenization matching
// HuggingFace AutoTokenizer.from_pretrained("cointegrated/rubert-tiny2").
type WordPieceTokenizer struct {
	vocab map[string]int64
	padID int64
	unkID int64
	clsID int64
	sepID int64
}

// LoadWordPieceTokenizer loads a vocab.txt file (one token per line, 0-based IDs).
func LoadWordPieceTokenizer(vocabPath string) (*WordPieceTokenizer, error) {
	f, err := os.Open(vocabPath)
	if err != nil {
		return nil, fmt.Errorf("open vocab: %w", err)
	}
	defer f.Close()

	vocab := make(map[string]int64, 90000)
	scanner := bufio.NewScanner(f)
	scanner.Buffer(make([]byte, 64*1024), 1024*1024)
	var id int64
	for scanner.Scan() {
		tok := scanner.Text()
		vocab[tok] = id
		id++
	}
	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("scan vocab: %w", err)
	}

	t := &WordPieceTokenizer{vocab: vocab}
	var ok bool
	if t.padID, ok = vocab[wordPiecePadToken]; !ok {
		return nil, fmt.Errorf("vocab missing %s", wordPiecePadToken)
	}
	if t.unkID, ok = vocab[wordPieceUnkToken]; !ok {
		return nil, fmt.Errorf("vocab missing %s", wordPieceUnkToken)
	}
	if t.clsID, ok = vocab[wordPieceClsToken]; !ok {
		return nil, fmt.Errorf("vocab missing %s", wordPieceClsToken)
	}
	if t.sepID, ok = vocab[wordPieceSepToken]; !ok {
		return nil, fmt.Errorf("vocab missing %s", wordPieceSepToken)
	}
	return t, nil
}

// EncodeInto writes fixed-length [maxLen] input_ids, attention_mask, token_type_ids
// directly into caller-provided buffers.
func (t *WordPieceTokenizer) EncodeInto(text string, inputIDs, attentionMask, tokenTypeIDs []int64) {
	maxLen := len(inputIDs)
	for i := 0; i < maxLen; i++ {
		inputIDs[i] = t.padID
		attentionMask[i] = 0
		tokenTypeIDs[i] = 0
	}
	if maxLen < 2 {
		return
	}

	tokens := t.tokenize(text)
	maxContent := maxLen - 2
	if len(tokens) > maxContent {
		tokens = tokens[:maxContent]
	}

	pos := 0
	inputIDs[pos] = t.clsID
	attentionMask[pos] = 1
	pos++

	for _, id := range tokens {
		inputIDs[pos] = id
		attentionMask[pos] = 1
		pos++
	}

	inputIDs[pos] = t.sepID
	attentionMask[pos] = 1
}

func (t *WordPieceTokenizer) tokenize(text string) []int64 {
	cleaned := cleanText(text)
	basicTokens := splitBasicTokens(cleaned)
	out := make([]int64, 0, len(basicTokens)*2)
	for _, bt := range basicTokens {
		out = append(out, t.wordPiece(bt)...)
	}
	return out
}

func cleanText(text string) string {
	var b strings.Builder
	b.Grow(len(text))
	for _, r := range text {
		if r == 0 || r == 0xFFFD || isControl(r) {
			continue
		}
		if isWhitespace(r) {
			b.WriteByte(' ')
		} else {
			b.WriteRune(r)
		}
	}
	return b.String()
}

func isWhitespace(r rune) bool {
	if r == ' ' || r == '\t' || r == '\n' || r == '\r' {
		return true
	}
	return unicode.Is(unicode.Zs, r)
}

func isControl(r rune) bool {
	if r == '\t' || r == '\n' || r == '\r' {
		return false
	}
	return unicode.Is(unicode.Cc, r) || unicode.Is(unicode.Cf, r)
}

func isBertPunctuation(r rune) bool {
	if (r >= 33 && r <= 47) || (r >= 58 && r <= 64) || (r >= 91 && r <= 96) || (r >= 123 && r <= 126) {
		return true
	}
	return unicode.IsPunct(r)
}

func splitBasicTokens(text string) []string {
	fields := strings.Fields(text)
	var out []string
	for _, tok := range fields {
		runes := []rune(tok)
		start := 0
		for i, r := range runes {
			if isBertPunctuation(r) {
				if i > start {
					out = append(out, string(runes[start:i]))
				}
				out = append(out, string(r))
				start = i + 1
			}
		}
		if start < len(runes) {
			out = append(out, string(runes[start:]))
		}
	}
	return out
}

func (t *WordPieceTokenizer) wordPiece(token string) []int64 {
	runes := []rune(token)
	if len(runes) > wordPieceMaxInputChars {
		return []int64{t.unkID}
	}
	var subIDs []int64
	start := 0
	for start < len(runes) {
		end := len(runes)
		var curID int64
		found := false
		for start < end {
			substr := string(runes[start:end])
			if start > 0 {
				substr = "##" + substr
			}
			if id, ok := t.vocab[substr]; ok {
				curID = id
				found = true
				break
			}
			end--
		}
		if !found {
			return []int64{t.unkID}
		}
		subIDs = append(subIDs, curID)
		start = end
	}
	return subIDs
}

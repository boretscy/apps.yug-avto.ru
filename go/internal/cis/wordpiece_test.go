package cis

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

type goldenTokenCase struct {
	Query         string  `json:"query"`
	InputIDs      []int64 `json:"input_ids"`
	AttentionMask []int64 `json:"attention_mask"`
	TokenTypeIDs  []int64 `json:"token_type_ids"`
}

func TestWordPieceConformance(t *testing.T) {
	modelDir := os.Getenv("SEARCH_DECISION_DIR")
	if modelDir == "" {
		modelDir = "/var/www/admin/data/www/models/search_decision"
	}
	vocabPath := filepath.Join(modelDir, "vocab.txt")
	goldenPath := filepath.Join(modelDir, "golden_tokens.json")

	if _, err := os.Stat(goldenPath); os.IsNotExist(err) {
		t.Skipf("golden_tokens.json not found at %s", goldenPath)
	}

	tok, err := LoadWordPieceTokenizer(vocabPath)
	if err != nil {
		t.Fatalf("LoadWordPieceTokenizer: %v", err)
	}

	raw, err := os.ReadFile(goldenPath)
	if err != nil {
		t.Fatalf("read golden_tokens.json: %v", err)
	}
	var cases []goldenTokenCase
	if err := json.Unmarshal(raw, &cases); err != nil {
		t.Fatalf("unmarshal golden_tokens.json: %v", err)
	}
	if len(cases) < 300 {
		t.Fatalf("expected >= 300 golden cases, got %d", len(cases))
	}

	inputIDs := make([]int64, 64)
	attnMask := make([]int64, 64)
	typeIDs := make([]int64, 64)

	mismatches := 0
	for i, tc := range cases {
		tok.EncodeInto(tc.Query, inputIDs, attnMask, typeIDs)
		ok := true
		for j := 0; j < 64; j++ {
			if inputIDs[j] != tc.InputIDs[j] || attnMask[j] != tc.AttentionMask[j] || typeIDs[j] != tc.TokenTypeIDs[j] {
				ok = false
				break
			}
		}
		if !ok {
			mismatches++
			if mismatches <= 5 {
				t.Errorf("case #%d %q mismatch:\n  got  ids=%v\n  want ids=%v", i, tc.Query, inputIDs[:16], tc.InputIDs[:16])
			}
		}
	}
	if mismatches > 0 {
		t.Fatalf("WordPiece conformance failed: %d/%d mismatches", mismatches, len(cases))
	}
	t.Logf("WordPiece conformance PASSED: %d/%d exact matches (100%%)", len(cases), len(cases))
}

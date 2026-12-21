package cis

import (
	"strings"
	"testing"
)

func TestMaskPII(t *testing.T) {
	cases := []struct {
		name     string
		input    string
		contains string
		absent   string
	}{
		{
			name:     "phone +7 with dashes",
			input:    "киа рио звонить +7-918-123-45-67 срочно",
			contains: "[PHONE]",
			absent:   "918",
		},
		{
			name:     "phone 8 with parens and spaces",
			input:    "8 (928) 555 44 33 солярис",
			contains: "[PHONE]",
			absent:   "555",
		},
		{
			name:     "email inside query",
			input:    "тигуан ответ на test.user+1@mail.ru",
			contains: "[EMAIL]",
			absent:   "mail.ru",
		},
		{
			name:     "17-char VIN inside query",
			input:    "проверить XTA219010L0654321 лада гранта",
			contains: "[VIN]",
			absent:   "XTA219010L0654321",
		},
		{
			name:     "price 2500000 not masked as phone",
			input:    "кроссовер до 2500000",
			contains: "2500000",
			absent:   "[PHONE]",
		},
		{
			name:     "year 2024 not masked",
			input:    "рав4 2024 автомат",
			contains: "2024",
			absent:   "[PHONE]",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := MaskPII(tc.input)
			if tc.contains != "" && !strings.Contains(got, tc.contains) {
				t.Errorf("MaskPII(%q) = %q, expected to contain %q", tc.input, got, tc.contains)
			}
			if tc.absent != "" && strings.Contains(got, tc.absent) {
				t.Errorf("MaskPII(%q) = %q, expected NOT to contain %q", tc.input, got, tc.absent)
			}
		})
	}
}

func TestSanitizeQueryOrderMaskThenTruncate(t *testing.T) {
	longPrefix := strings.Repeat("а", 245)
	input := longPrefix + " +79181234567"
	got := SanitizeQuery(input)
	if strings.Contains(got, "918") {
		t.Fatalf("SanitizeQuery leaked phone digits after truncation: %q", got)
	}
	if len([]rune(got)) > searchLogMaxLen {
		t.Fatalf("SanitizeQuery exceeded max runes: %d", len([]rune(got)))
	}
}

func TestIsScannerNoise(t *testing.T) {
	cases := []struct {
		query string
		want  bool
	}{
		{"lada\x27 AND SLEEP(3)-- -", true},
		{"lada\x27 AND 1=2-- -", true},
		{"lada\x27MeuoAO<\x27\">)ccWmZJ", true},
		{"<b>XSSTEST</b>", true},
		{"<script>alert(1)</script>", true},
		{"chery UNION SELECT 1,2", true},
		{"Хуавей дарго с пробегом", false},
		{"Chery Tiggo 7 Pro Max", false},
		{"naval jolion", false},
		{"Краснодар", false},
		{"omoda Frnbd", false},
	}
	for _, tc := range cases {
		if got := IsScannerNoise(tc.query); got != tc.want {
			t.Errorf("IsScannerNoise(%q) = %v, want %v", tc.query, got, tc.want)
		}
	}
}

package cis

import "testing"

func TestLevenshteinAndFuzzyBrand(t *testing.T) {
	brands := []Brand{
		{ID: 1, Code: "haval", Name: "HAVAL", RuName: "ХАВАЛ"},
		{ID: 2, Code: "skoda", Name: "SKODA", RuName: "ШКОДА"},
		{ID: 3, Code: "mercedes-benz", Name: "Mercedes-Benz", RuName: "Мерседес-Бенц"},
		{ID: 4, Code: "lada", Name: "LADA (ВАЗ)", RuName: "ЛАДА (ВАЗ)"},
	}

	cases := []struct {
		query    string
		wantCode string
	}{
		{"naval", "haval"},
		{"shkola", "skoda"},
		{"mercedes-benzede", "mercedes-benz"},
		{"lada", "lada"},
		{"xyz", ""},
	}
	for _, tc := range cases {
		got := matchBrandFromList(tc.query, brands)
		gotCode := ""
		if got != nil {
			gotCode = got.Code
		}
		if gotCode != tc.wantCode {
			t.Errorf("matchBrandFromList(%q) = %q, want %q", tc.query, gotCode, tc.wantCode)
		}
	}
}

func TestMatchCityInSearch(t *testing.T) {
	svc := &Service{}
	res := &SearchResult{
		Parser: make(map[string][]interface{}),
		Pseudo: make(map[string]PseudoEntry),
	}
	if !svc.matchCity("Краснодар", res) {
		t.Fatalf("expected matchCity(Краснодар) = true")
	}
	if !res.Filter.CityFiltered {
		t.Fatalf("expected CityFiltered = true")
	}
	if res.Pseudo["city"].Value != "Краснодар" {
		t.Fatalf("unexpected Pseudo city: %+v", res.Pseudo["city"])
	}
}

func TestFixLayoutWord(t *testing.T) {
	if got := fixLayout("Frnbd"); got != "актив" {
		t.Errorf("fixLayout(Frnbd) = %q, want %q", got, "актив")
	}
}

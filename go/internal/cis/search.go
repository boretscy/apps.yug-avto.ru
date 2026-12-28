package cis

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"math"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"
	"time"
)

type SearchResult struct {
	Query        string                   `json:"query"`
	Filter       VehicleFilter            `json:"filter"`
	Parser       map[string][]interface{} `json:"parser"`
	Pseudo       map[string]PseudoEntry   `json:"pseudo"`
	Counts       SearchCounts             `json:"counts"`
	VehiclesNew  []VehicleRow             `json:"vehicles_new,omitempty"`
	VehiclesUsed []VehicleRow             `json:"vehicles_used,omitempty"`
}

type PseudoEntry struct {
	Name  string `json:"name"`
	Value string `json:"value"`
}

type SearchCounts struct {
	New  int `json:"new"`
	Used int `json:"used"`
}

var (
	stopWords = map[string]bool{
		"или": true, "и": true, "на": true, "с": true, "без": true,
		"не": true, "в": true, "во": true, "для": true, "кроме": true,
		"до": true, "от": true, "по": true, "за": true, "из": true,
		"под": true, "при": true, "только": true, "юг": true, "авто": true,
		"машина": true, "машины": true, "автомобиль": true, "автомобили": true,
		"ili": true, "na": true, "bez": true, "ne": true, "vo": true, "dlya": true,
		"krome": true, "do": true, "ot": true, "po": true, "za": true, "iz": true,
		"pod": true, "pri": true, "tolko": true, "yug": true, "avto": true,
		"mashina": true, "mashiny": true, "avtomobil": true, "avtomobili": true,
		"probegom": true, "probeg": true, "nalichii": true, "skidkoy": true, "skidka": true,
		"novyy": true, "novaya": true, "novye": true, "semeynyy": true, "nedorogoy": true,
		"byudzhetnyy": true, "kommercheskiy": true, "rybalki": true, "kitayskiy": true,
		"kitaytsev": true, "russkiy": true, "privod": true, "privoda": true,
		"or": true, "and": true, "the": true, "a": true, "an": true,
	}

	rangePatterns = []struct {
		re   *regexp.Regexp
		proc func([]string, *VehicleFilter)
	}{
		{regexp.MustCompile(`(?i)(?:не\s+)?(?:старше|новее|ранее|позже)\s+(\d{4})`),
			func(m []string, f *VehicleFilter) {
				y, _ := strconv.Atoi(m[1])
				if strings.Contains(strings.ToLower(m[0]), "старше") || strings.Contains(strings.ToLower(m[0]), "ранее") {
					f.YearTo = y
				} else {
					f.YearFrom = y
				}
			}},
		{regexp.MustCompile(`(?i)(?:до|после)\s+(\d{4})\s*(?:г(?:од(?:а)?)?)?`),
			func(m []string, f *VehicleFilter) {
				y, _ := strconv.Atoi(m[1])
				if strings.Contains(strings.ToLower(m[0]), "до") {
					f.YearTo = y
				} else {
					f.YearFrom = y
				}
			}},
		{regexp.MustCompile(`(\d{4})\s*[-–—]\s*(\d{4})`),
			func(m []string, f *VehicleFilter) {
				f.YearFrom, _ = strconv.Atoi(m[1])
				f.YearTo, _ = strconv.Atoi(m[2])
			}},
		{regexp.MustCompile(`(?i)(\d{4})\s*г(?:од(?:а)?)?`),
			func(m []string, f *VehicleFilter) {
				y, _ := strconv.Atoi(m[1])
				if y > 1900 && y < 2100 {
					f.YearTo = y
				}
			}},
		{regexp.MustCompile(`(?i)(?:до|не дороже|не более)\s+([\d\s]+)(?:\s*(?:млн?|тыс?яч?|руб(?:лей)?|₽|\$|€|евро|баксов|тыщ))?`),
			func(m []string, f *VehicleFilter) {
				val := parseHumanNumber(m[1]) * applyMultiplier(m[0])
				if val > 0 {
					f.PriceTo = val
				}
			}},
		{regexp.MustCompile(`(?i)(?:от|не меньше|дороже)\s+([\d\s]+)(?:\s*(?:млн?|тыс?яч?|руб(?:лей)?|₽|\$|€|евро|баксов|тыщ))?`),
			func(m []string, f *VehicleFilter) {
				val := parseHumanNumber(m[1]) * applyMultiplier(m[0])
				if val > 0 {
					f.PriceFrom = val
				}
			}},
		{regexp.MustCompile(`(?i)([\d\s]+)\s*(?:млн?|тыс?|тыщ)?\s*[-–—]\s*([\d\s]+)\s*(?:млн?|тыс?|тыщ)?`),
			func(m []string, f *VehicleFilter) {
				fromVal := parseHumanNumber(m[1]) * detectMultiplier(m[0])
				toVal := parseHumanNumber(m[2]) * detectMultiplier(m[0])
				if fromVal > 0 && toVal > 0 && fromVal < toVal {
					f.PriceFrom = fromVal
					f.PriceTo = toVal
				}
			}},
		{regexp.MustCompile(`(?i)(?:пробег[а]?|км|километраж)\s*(?:до|не более)\s*([\d\s]+)(?:\s*к(?:м)?)?`),
			func(m []string, f *VehicleFilter) {
				val := parseHumanNumber(m[1]) * 1000
				if val > 0 {
					f.MileageTo = int(val)
				}
			}},
		{regexp.MustCompile(`(?i)(?:до|не более)\s+([\d\s]+)(?:\s*к(?:м)?\s*|\s*)(?:км|километров|тыщ|тысяч)`),
			func(m []string, f *VehicleFilter) {
				val := parseHumanNumber(m[1]) * 1000
				if val > 0 {
					f.MileageTo = int(val)
				}
			}},
		{regexp.MustCompile(`(?i)пробег[а]?\s+([\d\s]+)(?:\s*км?|тыс?|тысяч)?`),
			func(m []string, f *VehicleFilter) {
				val := parseHumanNumber(m[1]) * 1000
				if val > 0 {
					f.MileageTo = int(val)
				}
			}},
		{regexp.MustCompile(`(?i)(?:объ[еe]м(?:ом|а|)?)\s*(?:до|от)?\s*([\d,.]+)\s*(?:л|литр)?`),
			func(m []string, f *VehicleFilter) {
				vol := parseFloatNormalized(m[1])
				if vol > 0 {
					f.VolumeTo = int(math.Round(vol * 1000))
					if strings.Contains(strings.ToLower(m[0]), "от") {
						f.VolumeFrom = f.VolumeTo
						f.VolumeTo = 0
					}
				}
			}},
		{regexp.MustCompile(`(?i)(\d{2,4})\s*[-–—]\s*(\d{2,4})\s*(?:сил|л[\.\s]*с[\.]*|лошадиных)`),
			func(m []string, f *VehicleFilter) {
				f.PowerFrom, _ = strconv.Atoi(m[1])
				f.PowerTo, _ = strconv.Atoi(m[2])
			}},
		{regexp.MustCompile(`(?i)(?:до|не более)\s+(\d{2,4})\s*(?:сил|л[\.\s]*с[\.]*|лошадиных)`),
			func(m []string, f *VehicleFilter) {
				f.PowerTo, _ = strconv.Atoi(m[1])
			}},
		{regexp.MustCompile(`(?i)(?:от|не менее)\s+(\d{2,4})\s*(?:сил|л[\.\s]*с[\.]*|лошадиных)`),
			func(m []string, f *VehicleFilter) {
				f.PowerFrom, _ = strconv.Atoi(m[1])
			}},
		{regexp.MustCompile(`(?i)(?:со\s+)?скидк[аи]`),
			func(m []string, f *VehicleFilter) {
				f.Tag = "discount"
			}},
		{regexp.MustCompile(`(?i)(?:в\s+)?наличии`),
			func(m []string, f *VehicleFilter) {
				f.Tag = "instock"
			}},
	}

	bigramBrands = map[string]string{
		"land rover":      "land-rover",
		"mercedes benz":   "mercedes-benz",
		"mercedes-benz":   "mercedes-benz",
		"alfa romeo":      "alfa-romeo",
		"great wall":      "great-wall",
		"haval pro":       "haval-pro",
		"haval city":      "haval-city",
		"range rover":     "land-rover",
		"rolls royce":     "rolls-royce",
		"aston martin":    "aston-martin",
	}

	multiWordDrive = map[string]string{
		"полный привод":    "full",
		"4wd":             "full",
		"4x4":             "full",
		"передний привод": "front",
		"задний привод":   "rare",
	}

	synonymMap = map[string]string{
		"мерс": "mercedes-benz", "мерин": "mercedes-benz", "мерседес": "mercedes-benz",
		"бэха": "bmw", "бумер": "bmw", "бмв": "bmw", "bimmer": "bmw",
		"ауди": "audi",
		"лексус": "lexus",
		"тойота": "toyota", "хонда": "honda",
		"ниссан": "nissan", "мазда": "mazda",
		"субару": "subaru", "митсу": "mitsubishi", "мицу": "mitsubishi",
		"форд": "ford", "шевроле": "chevrolet",
		"шкода": "skoda", "киа": "kia",
		"хёндэ": "hyundai", "хендай": "hyundai", "хендэ": "hyundai",
		"жигуль": "lada", "жигули": "lada", "ваз": "lada", "лада": "lada",
		"вольво": "volvo", "опель": "opel",
		"пежо": "peugeot", "рено": "renault",
		"ситроен": "citroen", "ягуар": "jaguar",
		"джип": "jeep", "черри": "chery",
		"джили": "geely", "хавал": "haval", "хавейл": "haval", "хавэйл": "haval", "хуавей": "haval",
		"джетур": "jetour", "эксид": "exeed",
		"омода": "omoda", "лисян": "lixiang",
		"седан": "sedan", "универсал": "wagon",
		"хэтч": "hatchback", "хетч": "hatchback",
		"лифтбек": "liftback", "кабриолет": "cabriolet",
		"купе": "cupe", "кроссовер": "crossover",
		"внедорожник": "suv", "паркетник": "crossover",
		"минивен": "minivan", "минивэн": "minivan",
		"пикап": "pickup", "фургон": "van",
		"автомат": "auto", "механика": "mech", "ручка": "mech",
		"робот": "robot", "вариатор": "variator",
		"акпп": "auto", "мкпп": "mech",
		"полный": "full", "передний": "front", "задний": "rare",
		"бензин": "petrol", "бензинов": "petrol",
		"дизель": "diesel", "гибрид": "gibrid",
		"электро": "electro", "газ": "gas",
		"белый": "white", "черный": "black", "чёрный": "black",
		"красный": "red", "синий": "blue",
		"зеленый": "green", "зелёный": "green",
		"серый": "gray", "серебрист": "silver",
		"голубой": "lightblue", "желтый": "yellow",
		"оранжевый": "orange", "коричнев": "brown",
		"бежевый": "beige", "фиолетов": "purple",
		"золотой": "gold", "бордов": "burgundy",
		"universal": "wagon", "universaly": "wagon",
		"krossover": "crossover", "krossovery": "crossover", "parketnik": "crossover",
		"vnedorozhnik": "suv", "vnedorozhniki": "suv", "dzhip": "suv",
		"pikap": "pickup", "pikapy": "pickup",
		"sedan": "sedan", "sedany": "sedan",
		"khetchbek": "hatchback", "khetch": "hatchback",
		"liftbek": "liftback", "miniven": "minivan",
		"furgon": "van", "bortovoy": "flatbed", "mikroavtobus": "microbus",
		"kupe": "cupe", "kabriolet": "cabriolet",
		"avtomat": "auto", "avtomate": "auto", "akpp": "auto",
		"mekhanika": "mech", "mekhanike": "mech", "mkpp": "mech", "ruchka": "mech",
		"robot": "robot", "robote": "robot", "variator": "variator", "variatore": "variator",
		"polnyy": "full", "polnom": "full", "peredniy": "front", "perednego": "front", "zadniy": "rare",
		"benzin": "petrol", "benzinovyy": "petrol", "dizel": "diesel", "dizele": "diesel",
		"gibrid": "gibrid", "elektro": "electro", "elektromobil": "electro",
		"gaz": "gas", "gazu": "gas", "turbo": "turbo",
		"khuavey": "haval", "khaveyl": "haval", "khaval": "haval",
	}
)

func (s *Service) SearchVehicles(query string) (*SearchResult, error) {
	query = strings.TrimSpace(query)
	if query == "" {
		return nil, nil
	}

	// Detect if input is entirely Latin characters (possible Russian-keyboard typo)
	isLatin := true
	for _, r := range query {
		if r >= 0x0400 && r <= 0x04FF {
			isLatin = false
			break
		}
	}

	searchQuery := query
	if isLatin {
		searchQuery = fixLayout(query)
	}
	searchQuery = normalizeQuery(searchQuery)

	res := &SearchResult{
		Query:  searchQuery,
		Filter: VehicleFilter{},
		Parser: make(map[string][]interface{}),
		Pseudo: make(map[string]PseudoEntry),
	}

	s.extractRanges(searchQuery, &res.Filter)

	remainder := searchQuery
	for _, rp := range rangePatterns {
		remainder = rp.re.ReplaceAllString(remainder, " ")
	}

	words := tokenizeWords(remainder)
	if len(words) > 0 {
		s.matchWords(words, res)
	}

	s.fillCounts(res)

	// If no matches found with fixLayout, try without it
	if isLatin && res.Counts.New == 0 && res.Counts.Used == 0 {
		altQuery := normalizeQuery(query)
		if altQuery != searchQuery {
			altRes := &SearchResult{
				Query:  altQuery,
				Filter: VehicleFilter{},
				Parser: make(map[string][]interface{}),
				Pseudo: make(map[string]PseudoEntry),
			}
			s.extractRanges(altQuery, &altRes.Filter)
			remainderAlt := altQuery
			for _, rp := range rangePatterns {
				remainderAlt = rp.re.ReplaceAllString(remainderAlt, " ")
			}
			wordsAlt := tokenizeWords(remainderAlt)
			if len(wordsAlt) > 0 {
				s.matchWords(wordsAlt, altRes)
			}
			s.fillCounts(altRes)
			if altRes.Counts.New > 0 || altRes.Counts.Used > 0 {
				res = altRes
			}
		}
	}

	if res.Counts.New > 0 {
		f := res.Filter
		f.TypeID = 1
		f.Limit = 3
		q, args, _ := s.BuildVehicleQuery(f)
		s.db.Select(&res.VehiclesNew, q, args...)
	}
	if res.Counts.Used > 0 {
		f := res.Filter
		f.TypeID = 2
		f.Limit = 3
		q, args, _ := s.BuildVehicleQuery(f)
		s.db.Select(&res.VehiclesUsed, q, args...)
	}

	return res, nil
}

func (s *Service) extractRanges(query string, f *VehicleFilter) {
	for _, rp := range rangePatterns {
		matches := rp.re.FindAllStringSubmatch(query, -1)
		for _, m := range matches {
			rp.proc(m, f)
		}
	}
}

func tokenizeWords(s string) []string {

	raw := strings.Fields(s)
	var words []string
	for _, w := range raw {
		w = strings.TrimSpace(w)
		w = strings.ToLower(w)
		if len(w) <= 1 {
			continue
		}
		if stopWords[w] {
			continue
		}
		if _, err := strconv.Atoi(w); err == nil {
			continue
		}
		words = append(words, w)
	}
	return words
}

func (s *Service) matchWords(words []string, res *SearchResult) {
	used := make(map[int]bool)

	for i := 0; i < len(words)-1; i++ {
		if used[i] || used[i+1] {
			continue
		}
		bigram := strings.ToLower(words[i] + " " + words[i+1])
		if code, ok := bigramBrands[bigram]; ok {
			if b := s.findBrandByCode(code); b != nil {
				res.Parser["brand"] = append(res.Parser["brand"], b)
				res.Filter.Brand = append(res.Filter.Brand, b.Code)
				res.Pseudo["brand"] = PseudoEntry{"Бренд", b.Name}
				used[i] = true
				used[i+1] = true
				continue
			}
		}
		if code, ok := multiWordDrive[bigram]; ok {
			res.Parser["drive"] = append(res.Parser["drive"], map[string]string{"code": code})
			res.Filter.Drive = append(res.Filter.Drive, code)
			res.Pseudo["drive"] = PseudoEntry{"Привод", bigram}
			used[i] = true
			used[i+1] = true
			continue
		}
	}

	matchedBrand := false
	for i, w := range words {
		if used[i] {
			continue
		}
		if s.matchSingleWord(w, &matchedBrand, res) {
			used[i] = true
			continue
		}
		// Per-word layout fallback ONLY for Latin-only words (e.g. "omoda Frnbd" -> "актив")
		if isLatinOnly(w) {
			fixed := strings.ToLower(strings.TrimSpace(fixLayout(w)))
			if fixed != "" && fixed != w && s.matchSingleWord(fixed, &matchedBrand, res) {
				used[i] = true
				continue
			}
		}
	}

	// Fallback: if no brand matched, try matching standalone model names (len >= 4)
	if !matchedBrand && len(res.Filter.Model) == 0 {
		for i, w := range words {
			if used[i] || utf8.RuneCountInString(w) < 4 {
				continue
			}
			if s.matchModelWithoutBrand(w, res) {
				used[i] = true
				break
			}
		}
	}
}

func isLatinOnly(s string) bool {
	hasLat := false
	for _, r := range s {
		if (r >= 0x0400 && r <= 0x04FF) {
			return false
		}
		if (r >= 65 && r <= 90) || (r >= 97 && r <= 122) {
			hasLat = true
		}
	}
	return hasLat
}

func (s *Service) matchSingleWord(w string, matchedBrand *bool, res *SearchResult) bool {
	canonical := synonymMap[w]
	if canonical != "" {
		w = canonical
	}
	if s.matchCity(w, res) {
		return true
	}
	if s.matchBodySimple(w, res) {
		return true
	}
	if s.matchTransmissionSimple(w, res) {
		return true
	}
	if s.matchDriveSimple(w, res) {
		return true
	}
	if s.matchEngineSimple(w, res) {
		return true
	}
	if s.matchColorSimple(w, res) {
		return true
	}
	if !*matchedBrand && s.matchBrand(w, res) {
		*matchedBrand = true
		return true
	}
	if *matchedBrand && s.matchModel(w, res) {
		return true
	}
	return false
}

var searchCityAliases = map[string]string{
	"краснодар":     "krasnodar",
	"краснодаре":    "krasnodar",
	"krasnodar":     "krasnodar",
	"майкоп":        "maykop",
	"майкопе":       "maykop",
	"maykop":        "maykop",
	"новороссийск":  "novorossiysk",
	"новороссийске": "novorossiysk",
	"novorossiysk":  "novorossiysk",
	"яблоновский":   "yablonovskiy",
	"яблоновском":   "yablonovskiy",
	"yablonovskiy":  "yablonovskiy",
	"krasnodare":    "krasnodar",
	"maykope":       "maykop",
	"novorossiyske": "novorossiysk",
	"yablonovskom":  "yablonovskiy",
}

func (s *Service) matchCity(w string, res *SearchResult) bool {
	key, ok := searchCityAliases[strings.ToLower(w)]
	if !ok {
		return false
	}
	def, ok := knownCities[key]
	if !ok {
		return false
	}
	cityNames := []string{def.Name}
	// Mirror city.go rule: Krasnodar and Yablonovskiy are always paired
	if def.Name == "Краснодар" {
		cityNames = append(cityNames, "Яблоновский")
	} else if def.Name == "Яблоновский" {
		cityNames = append(cityNames, "Краснодар")
	}
	if s.db != nil {
		placeholders := make([]string, len(cityNames))
		args := make([]interface{}, len(cityNames))
		for i, name := range cityNames {
			placeholders[i] = "?"
			args[i] = name
		}
		var codes []int
		q := fmt.Sprintf("SELECT DISTINCT code FROM yapps_app_cis_dealerships WHERE city IN (%s)", strings.Join(placeholders, ","))
		if err := s.db.Select(&codes, q, args...); err == nil && len(codes) > 0 {
			res.Filter.CityDealerships = codes
		}
	}
	res.Filter.CityFiltered = true
	res.Parser["city"] = append(res.Parser["city"], map[string]string{"name": def.Name, "code": key})
	res.Pseudo["city"] = PseudoEntry{"Город", def.Name}
	return true
}

func levenshteinRunes(a, b string) int {
	ra := []rune(a)
	rb := []rune(b)
	la, lb := len(ra), len(rb)
	if la == 0 {
		return lb
	}
	if lb == 0 {
		return la
	}
	prev := make([]int, lb+1)
	curr := make([]int, lb+1)
	for j := 0; j <= lb; j++ {
		prev[j] = j
	}
	for i := 1; i <= la; i++ {
		curr[0] = i
		for j := 1; j <= lb; j++ {
			cost := 1
			if ra[i-1] == rb[j-1] {
				cost = 0
			}
			del := prev[j] + 1
			ins := curr[j-1] + 1
			sub := prev[j-1] + cost
			m := del
			if ins < m {
				m = ins
			}
			if sub < m {
				m = sub
			}
			curr[j] = m
		}
		prev, curr = curr, prev
	}
	return prev[lb]
}

func fuzzyMaxDist(runeLen int) int {
	switch {
	case runeLen >= 6:
		return 2
	case runeLen >= 4:
		return 1
	default:
		return 0
	}
}

func bestFuzzyMatch(q string, candidates []string) int {
	qLen := utf8.RuneCountInString(q)
	maxDist := fuzzyMaxDist(qLen)
	if maxDist == 0 {
		return -1
	}
	bestIdx := -1
	bestDist := maxDist + 1
	for i, cand := range candidates {
		if cand == "" {
			continue
		}
		cLen := utf8.RuneCountInString(cand)
		if cLen < 3 {
			continue
		}
		diff := qLen - cLen
		if diff < 0 {
			diff = -diff
		}
		if diff > maxDist {
			continue
		}
		d := levenshteinRunes(q, cand)
		if d < bestDist {
			bestDist = d
			bestIdx = i
		}
	}
	return bestIdx
}

func (s *Service) matchBrand(w string, res *SearchResult) bool {
	b := s.findBrand(w)
	if b != nil {
		res.Parser["brand"] = append(res.Parser["brand"], b)
		res.Filter.Brand = append(res.Filter.Brand, b.Code)
		res.Pseudo["brand"] = PseudoEntry{"Бренд", b.Name}
		return true
	}
	return false
}

func (s *Service) findBrand(q string) *Brand {
	q = strings.ToLower(q)
	brands := s.loadBrands()
	return matchBrandFromList(q, brands)
}

func matchBrandFromList(q string, brands []Brand) *Brand {
	q = strings.ToLower(strings.TrimSpace(q))
	if utf8.RuneCountInString(q) < 3 {
		return nil
	}
	for i := range brands {
		name := strings.ToLower(brands[i].Name)
		ruName := strings.ToLower(brands[i].RuName)
		code := strings.ToLower(brands[i].Code)
		if strings.Contains(name, q) || strings.Contains(ruName, q) || strings.Contains(code, q) {
			return &brands[i]
		}
		if utf8.RuneCountInString(q) >= 6 {
			if (utf8.RuneCountInString(code) >= 5 && strings.Contains(q, code)) ||
				(utf8.RuneCountInString(name) >= 5 && strings.Contains(q, name)) {
				return &brands[i]
			}
		}
	}
	// Fuzzy fallback (Levenshtein) for typos like "naval" -> "haval", "shkola" -> "skoda"
	if fuzzyMaxDist(utf8.RuneCountInString(q)) > 0 {
		bestIdx := -1
		bestDist := fuzzyMaxDist(utf8.RuneCountInString(q)) + 1
		for i := range brands {
			cands := []string{
				strings.ToLower(brands[i].Code),
				strings.ToLower(brands[i].Name),
				strings.ToLower(brands[i].RuName),
			}
			if idx := bestFuzzyMatch(q, cands); idx >= 0 {
				d := levenshteinRunes(q, cands[idx])
				if d < bestDist {
					bestDist = d
					bestIdx = i
				}
			}
		}
		if bestIdx >= 0 {
			return &brands[bestIdx]
		}
	}
	return nil
}

func (s *Service) findBrandByCode(code string) *Brand {
	brands := s.loadBrands()
	for i := range brands {
		if strings.EqualFold(brands[i].Code, code) {
			return &brands[i]
		}
	}
	return nil
}

func (s *Service) loadBrands() []Brand {
	var brands []Brand
	s.db.Select(&brands, "SELECT id, ext_id, code, name, ru_name FROM yapps_app_cis_brands")
	return brands
}

func (s *Service) ensureRefs() {
	if len(s.bodies) == 0 {
		s.loadReferenceData()
	}
}

func (s *Service) matchModel(w string, res *SearchResult) bool {
	if len(res.Parser["brand"]) == 0 {
		return false
	}
	w = strings.ToLower(w)
	matched := false
	for _, b := range res.Parser["brand"] {
		brand, ok := b.(*Brand)
		if !ok {
			continue
		}
		for _, table := range []string{"yapps_app_cis_models_new", "yapps_app_cis_models_used"} {
			var models []Model
			s.db.Select(&models, fmt.Sprintf(
				"SELECT id, ext_id, brand_id, code, name, ru_name FROM %s WHERE brand_id = ?", table), brand.ID)
			for _, m := range models {
				if strings.Contains(strings.ToLower(m.Name), w) ||
					strings.Contains(strings.ToLower(m.RuName), w) ||
					strings.Contains(strings.ToLower(m.Code), w) {
					res.Parser["model"] = append(res.Parser["model"], m)
					res.Filter.Model = append(res.Filter.Model, m.Code)
					if !matched {
						res.Pseudo["model"] = PseudoEntry{"Модель", m.Name}
					}
					matched = true
				}
			}
			if !matched && fuzzyMaxDist(utf8.RuneCountInString(w)) > 0 {
				bestIdx := -1
				bestDist := fuzzyMaxDist(utf8.RuneCountInString(w)) + 1
				for idx, m := range models {
					cands := []string{
						strings.ToLower(m.Code),
						strings.ToLower(m.Name),
						strings.ToLower(m.RuName),
					}
					if ci := bestFuzzyMatch(w, cands); ci >= 0 {
						d := levenshteinRunes(w, cands[ci])
						if d < bestDist {
							bestDist = d
							bestIdx = idx
						}
					}
				}
				if bestIdx >= 0 {
					m := models[bestIdx]
					res.Parser["model"] = append(res.Parser["model"], m)
					res.Filter.Model = append(res.Filter.Model, m.Code)
					res.Pseudo["model"] = PseudoEntry{"Модель", m.Name}
					matched = true
				}
			}
		}
	}
	return matched
}

func (s *Service) matchModelWithoutBrand(w string, res *SearchResult) bool {
	if s.db == nil {
		return false
	}
	w = strings.ToLower(w)
	matched := false
	seenCode := make(map[string]bool)
	for _, table := range []string{"yapps_app_cis_models_new", "yapps_app_cis_models_used"} {
		var models []Model
		s.db.Select(&models, fmt.Sprintf("SELECT id, ext_id, brand_id, code, name, ru_name FROM %s", table))
		for _, m := range models {
			if seenCode[m.Code] {
				continue
			}
			if strings.Contains(strings.ToLower(m.Name), w) ||
				strings.Contains(strings.ToLower(m.RuName), w) ||
				strings.Contains(strings.ToLower(m.Code), w) {
				seenCode[m.Code] = true
				res.Parser["model"] = append(res.Parser["model"], m)
				res.Filter.Model = append(res.Filter.Model, m.Code)
				if !matched {
					res.Pseudo["model"] = PseudoEntry{"Модель", m.Name}
					if len(res.Filter.Brand) == 0 && m.BrandID > 0 {
						for _, br := range s.loadBrands() {
							if br.ID == m.BrandID {
								bCopy := br
								res.Parser["brand"] = append(res.Parser["brand"], &bCopy)
								res.Filter.Brand = append(res.Filter.Brand, bCopy.Code)
								res.Pseudo["brand"] = PseudoEntry{"Бренд", bCopy.Name}
								break
							}
						}
					}
				}
				matched = true
			}
		}
	}
	return matched
}

func (s *Service) matchColorSimple(w string, res *SearchResult) bool {
	s.ensureRefs()
	w = strings.ToLower(w)
	for _, c := range s.colors {
		if strings.Contains(strings.ToLower(c.Name), w) || strings.Contains(strings.ToLower(c.Code), w) {
			res.Parser["color"] = append(res.Parser["color"], c)
			res.Filter.Color = append(res.Filter.Color, c.Code)
			res.Pseudo["color"] = PseudoEntry{"Цвет", c.Name}
			return true
		}
	}
	return false
}

func (s *Service) matchBodySimple(w string, res *SearchResult) bool {
	s.ensureRefs()
	w = strings.ToLower(w)
	for _, b := range s.bodies {
		if strings.Contains(strings.ToLower(b.Name), w) || strings.Contains(strings.ToLower(b.Code), w) {
			res.Parser["body"] = append(res.Parser["body"], b)
			res.Filter.Body = []string{b.Code}
			res.Pseudo["body"] = PseudoEntry{"Кузов", b.Name}
			return true
		}
	}
	return false
}

func (s *Service) matchTransmissionSimple(w string, res *SearchResult) bool {
	s.ensureRefs()
	w = strings.ToLower(w)
	for _, t := range s.transmissions {
		if strings.Contains(strings.ToLower(t.Name), w) || strings.Contains(strings.ToLower(t.Code), w) {
			res.Parser["transmission"] = append(res.Parser["transmission"], t)
			res.Filter.Transmission = append(res.Filter.Transmission, t.Code)
			res.Pseudo["transmission"] = PseudoEntry{"КПП", t.Name}
			return true
		}
	}
	return false
}

func (s *Service) matchDriveSimple(w string, res *SearchResult) bool {
	s.ensureRefs()
	w = strings.ToLower(w)
	for _, d := range s.drives {
		if strings.Contains(strings.ToLower(d.Name), w) || strings.Contains(strings.ToLower(d.Code), w) {
			res.Parser["drive"] = append(res.Parser["drive"], d)
			res.Filter.Drive = append(res.Filter.Drive, d.Code)
			res.Pseudo["drive"] = PseudoEntry{"Привод", d.Name}
			return true
		}
	}
	return false
}

func (s *Service) matchEngineSimple(w string, res *SearchResult) bool {
	s.ensureRefs()
	w = strings.ToLower(w)
	for _, e := range s.engines {
		if strings.Contains(strings.ToLower(e.Name), w) || strings.Contains(strings.ToLower(e.Code), w) {
			res.Parser["engine"] = append(res.Parser["engine"], e)
			res.Filter.Engine = append(res.Filter.Engine, e.Code)
			res.Pseudo["engine"] = PseudoEntry{"Двигатель", e.Name}
			return true
		}
	}
	return false
}

func (s *Service) fillCounts(res *SearchResult) {
	if len(res.Filter.Brand) == 0 && len(res.Filter.Model) == 0 &&
		res.Filter.PriceFrom == 0 && res.Filter.PriceTo == 0 &&
		res.Filter.YearFrom == 0 && res.Filter.YearTo == 0 &&
		res.Filter.PowerFrom == 0 && res.Filter.PowerTo == 0 &&
		res.Filter.MileageTo == 0 && len(res.Filter.Transmission) == 0 &&
		len(res.Filter.Engine) == 0 && len(res.Filter.Drive) == 0 &&
		len(res.Filter.Body) == 0 && len(res.Filter.Color) == 0 &&
		len(res.Filter.NotBrand) == 0 && len(res.Filter.NotTransmission) == 0 &&
		len(res.Filter.NotBody) == 0 && len(res.Filter.NotDrive) == 0 &&
		res.Filter.Tag == "" && !res.Filter.CityFiltered {
		res.Counts = SearchCounts{}
		return
	}

	res.Counts = SearchCounts{}
	if res.Filter.TypeID == 0 || res.Filter.TypeID == 1 {
		newF := res.Filter
		newF.TypeID = 1
		if cnt, err := s.CountVehicles(newF); err == nil {
			res.Counts.New = cnt
		} else {
			log.Printf("fillCounts new error: %v", err)
		}
	}
	if res.Filter.TypeID == 0 || res.Filter.TypeID == 2 {
		usedF := res.Filter
		usedF.TypeID = 2
		if cnt, err := s.CountVehicles(usedF); err == nil {
			res.Counts.Used = cnt
		} else {
			log.Printf("fillCounts used error: %v", err)
		}
	}
}

func parseHumanNumber(s string) float64 {
	s = strings.TrimSpace(s)
	s = strings.ReplaceAll(s, " ", "")
	s = strings.ReplaceAll(s, "\u00a0", "")
	v, err := strconv.ParseFloat(s, 64)
	if err != nil {
		return 0
	}
	return v
}

func applyMultiplier(fullMatch string) float64 {
	lm := strings.ToLower(fullMatch)
	if strings.Contains(lm, "млн") {
		return 1_000_000
	}
	if strings.Contains(lm, "тыс") || strings.Contains(lm, "тыщ") {
		return 1_000
	}
	return 1
}

func detectMultiplier(fullMatch string) float64 {
	return applyMultiplier(fullMatch)
}

func parseFloatNormalized(s string) float64 {
	s = strings.TrimSpace(s)
	s = strings.ReplaceAll(s, ",", ".")
	v, err := strconv.ParseFloat(s, 64)
	if err != nil {
		return 0
	}
	return v
}

func fixLayout(s string) string {
	latToRus := map[rune]rune{
		'q': 'й', 'w': 'ц', 'e': 'у', 'r': 'к', 't': 'е', 'y': 'н', 'u': 'г',
		'i': 'ш', 'o': 'щ', 'p': 'з', '[': 'х', ']': 'ъ',
		'a': 'ф', 's': 'ы', 'd': 'в', 'f': 'а', 'g': 'п', 'h': 'р',
		'j': 'о', 'k': 'л', 'l': 'д', ';': 'ж', '\'': 'э',
		'z': 'я', 'x': 'ч', 'c': 'с', 'v': 'м', 'b': 'и', 'n': 'т',
		'm': 'ь', ',': 'б', '.': 'ю', '/': '.',
	}
	rusToLat := make(map[rune]rune, len(latToRus))
	for k, v := range latToRus {
		rusToLat[v] = k
	}

	latCount := 0
	rusCount := 0
	for _, r := range s {
		if r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' {
			latCount++
		}
		if r >= 'а' && r <= 'я' || r >= 'А' && r <= 'Я' {
			rusCount++
		}
	}

	var b strings.Builder
	if latCount > 0 && rusCount == 0 {
		for _, r := range s {
			if r >= 'A' && r <= 'Z' {
				if v, ok := latToRus[rune(r-'A'+'a')]; ok {
					b.WriteRune(v)
				} else {
					b.WriteRune(r)
				}
			} else if v, ok := latToRus[r]; ok {
				b.WriteRune(v)
			} else {
				b.WriteRune(r)
			}
		}
		return b.String()
	}
	if rusCount > 0 && latCount == 0 {
		for _, r := range s {
			if r >= 'А' && r <= 'Я' {
				if v, ok := rusToLat[rune(r-'А'+'а')]; ok {
					b.WriteRune(v)
				} else {
					b.WriteRune(r)
				}
			} else if v, ok := rusToLat[r]; ok {
				b.WriteRune(v)
			} else {
				b.WriteRune(r)
			}
		}
		return b.String()
	}
	return s
}

func (s *Service) handleSearch(w http.ResponseWriter, r *http.Request) {
	query := r.URL.Query().Get("q")
	if query == "" && r.Method == "POST" {
		var body struct {
			Query string `json:"query"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err == nil {
			query = body.Query
		}
	}
	if query == "" {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.WriteHeader(http.StatusBadRequest)
		w.Write([]byte(`{"error":"missing q param"}`))
		return
	}

	start := time.Now()
	res, err := s.SearchVehicles(query)
	if err != nil {
		log.Printf("handleSearch error: %v", err)
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.WriteHeader(http.StatusInternalServerError)
		w.Write([]byte(`{"error":"internal server error"}`))
		return
	}

	if s.decisionMode == "fallback" && s.decisionModel != nil && res != nil &&
		res.Counts.New == 0 && res.Counts.Used == 0 &&
		!IsScannerNoise(query) && !isIncompleteLiveQuery(query) {
		if applied, fbJSON := s.applyDecisionFallback(query, res); applied {
			s.searchLogger.LogWithShadow(query, res, time.Since(start).Milliseconds(), "fallback", fbJSON)
			w.Header().Set("Content-Type", "application/json; charset=utf-8")
			json.NewEncoder(w).Encode(res)
			return
		}
	}

	latencyMs := time.Since(start).Milliseconds()
	if s.decisionMode == "shadow" && s.decisionModel != nil && !IsScannerNoise(query) {
		qCopy := query
		resCopy := res
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), decisionDefaultTimeout)
			defer cancel()
			pred, err := s.decisionModel.Predict(ctx, qCopy)
			payload := map[string]interface{}{"status": "ok"}
			if err != nil {
				payload["status"] = err.Error()
			} else if pred != nil {
				payload["predicted"] = pred.Labels
				payload["scores"] = pred.Scores
				payload["inference_ms"] = pred.InferenceMs
			}
			shadowJSON, _ := json.Marshal(payload)
			s.searchLogger.LogWithShadow(qCopy, resCopy, latencyMs, "shadow", shadowJSON)
		}()
	} else {
		s.searchLogger.Log(query, res, latencyMs, "dict")
	}

	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	json.NewEncoder(w).Encode(res)
}


var (
	decisionChineseBrands = []string{
		"chery", "geely", "haval", "haval-city", "haval-pro", "omoda", "jaecoo",
		"exeed", "jetour", "changan", "tank", "lixiang", "voyah", "baic", "kaiyi",
		"faw", "gac", "hongqi", "belgee", "tenet", "deepal", "jeland", "xpeng", "jac",
	}
	decisionRussianBrands = []string{
		"lada", "uaz", "gaz", "moskvich", "sollers", "xsite", "evolute",
	}
)

func isIncompleteLiveQuery(q string) bool {
	trimmed := strings.TrimSpace(q)
	if utf8.RuneCountInString(trimmed) < 4 {
		return true
	}
	fields := strings.Fields(trimmed)
	if len(fields) >= 2 && utf8.RuneCountInString(fields[len(fields)-1]) == 1 {
		return true
	}
	return false
}

func removeFromSlice(list []string, target string) []string {
	out := list[:0]
	for _, x := range list {
		if !strings.EqualFold(x, target) {
			out = append(out, x)
		}
	}
	return out
}

func (s *Service) applyDecisionFallback(query string, res *SearchResult) (bool, []byte) {
	ctx, cancel := context.WithTimeout(context.Background(), decisionDefaultTimeout)
	defer cancel()

	pred, err := s.decisionModel.Predict(ctx, query)
	if err != nil || pred == nil || len(pred.Labels) == 0 {
		return false, nil
	}

	changed := false
	for _, lbl := range pred.Labels {
		parts := strings.SplitN(lbl, ":", 2)
		if len(parts) != 2 {
			continue
		}
		k, v := parts[0], parts[1]
		switch k {
		case "type":
			if v == "new" && res.Filter.TypeID == 0 {
				res.Filter.TypeID = 1
				res.Pseudo["type"] = PseudoEntry{"Тип", "Новые"}
				changed = true
			} else if v == "used" && res.Filter.TypeID == 0 {
				res.Filter.TypeID = 2
				res.Pseudo["type"] = PseudoEntry{"Тип", "С пробегом"}
				changed = true
			}
		case "body":
			if len(res.Filter.Body) == 0 {
				res.Filter.Body = []string{v}
				changed = true
			}
		case "trans":
			if len(res.Filter.Transmission) == 0 {
				res.Filter.Transmission = []string{v}
				changed = true
			}
		case "drive":
			if len(res.Filter.Drive) == 0 {
				res.Filter.Drive = []string{v}
				changed = true
			}
		case "engine":
			if len(res.Filter.Engine) == 0 {
				res.Filter.Engine = []string{v}
				changed = true
			}
		case "tag":
			if res.Filter.Tag == "" {
				res.Filter.Tag = v
				changed = true
			}
		case "city":
			if !res.Filter.CityFiltered && s.matchCity(v, res) {
				changed = true
			}
		case "not_trans":
			res.Filter.NotTransmission = append(res.Filter.NotTransmission, v)
			res.Filter.Transmission = removeFromSlice(res.Filter.Transmission, v)
			changed = true
		case "not_body":
			res.Filter.NotBody = append(res.Filter.NotBody, v)
			res.Filter.Body = removeFromSlice(res.Filter.Body, v)
			changed = true
		case "not_drive":
			res.Filter.NotDrive = append(res.Filter.NotDrive, v)
			res.Filter.Drive = removeFromSlice(res.Filter.Drive, v)
			changed = true
		case "neg":
			if v == "not_chinese" {
				res.Filter.NotBrand = append(res.Filter.NotBrand, decisionChineseBrands...)
				res.Pseudo["not_brand"] = PseudoEntry{"Исключить", "Китайские бренды"}
				changed = true
			} else if v == "not_russian" {
				res.Filter.NotBrand = append(res.Filter.NotBrand, decisionRussianBrands...)
				res.Pseudo["not_brand"] = PseudoEntry{"Исключить", "Российские бренды"}
				changed = true
			}
		}
	}

	if !changed {
		return false, nil
	}

	s.fillCounts(res)
	res.VehiclesNew = nil
	res.VehiclesUsed = nil
	if res.Counts.New > 0 {
		f := res.Filter
		f.TypeID = 1
		f.Limit = 3
		if q, args, err := s.BuildVehicleQuery(f); err == nil {
			s.db.Select(&res.VehiclesNew, q, args...)
		}
	}
	if res.Counts.Used > 0 {
		f := res.Filter
		f.TypeID = 2
		f.Limit = 3
		if q, args, err := s.BuildVehicleQuery(f); err == nil {
			s.db.Select(&res.VehiclesUsed, q, args...)
		}
	}

	payload := map[string]interface{}{
		"status":       "ok",
		"applied":      true,
		"predicted":    pred.Labels,
		"scores":       pred.Scores,
		"inference_ms": pred.InferenceMs,
	}
	b, _ := json.Marshal(payload)
	return true, b
}

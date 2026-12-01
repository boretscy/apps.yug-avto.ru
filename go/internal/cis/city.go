package cis

import (
	"fmt"
	"net/http"
	"sort"
	"strings"
)

type cityDef struct {
	Name   string
	InCity string
	Order  int
}

var knownCities = map[string]cityDef{
	"krasnodar":    {Name: "Краснодар", InCity: "Краснодаре", Order: 1},
	"краснодар":    {Name: "Краснодар", InCity: "Краснодаре", Order: 1},
	"maykop":       {Name: "Майкоп", InCity: "Майкопе", Order: 2},
	"майкоп":       {Name: "Майкоп", InCity: "Майкопе", Order: 2},
	"novorossiysk": {Name: "Новороссийск", InCity: "Новороссийске", Order: 3},
	"новороссийск": {Name: "Новороссийск", InCity: "Новороссийске", Order: 3},
	"yablonovskiy": {Name: "Яблоновский", InCity: "Яблоновском", Order: 4},
	"яблоновский":  {Name: "Яблоновский", InCity: "Яблоновском", Order: 4},
}

const defaultInCityText = "Краснодаре, Майкопе, Новороссийске и Яблоновском"

// applyCityFilter resolves ?city= query values (names or URL slugs) into dealership codes
// and returns a formatted prepositional city string for API responses.
func (s *Service) applyCityFilter(f *VehicleFilter, r *http.Request) string {
	rawCities := getMultiQuery(r.URL.Query(), "city")
	if len(rawCities) == 0 {
		return defaultInCityText
	}

	seen := make(map[string]bool)
	var matched []cityDef

	for _, raw := range rawCities {
		key := strings.ToLower(strings.TrimSpace(raw))
		if key == "" {
			continue
		}
		if def, ok := knownCities[key]; ok {
			if !seen[def.Name] {
				seen[def.Name] = true
				matched = append(matched, def)
			}
			continue
		}

		var dbRow struct {
			City   string `db:"city"`
			InCity string `db:"in_city"`
		}
		if err := s.db.Get(&dbRow, "SELECT city, in_city FROM yapps_app_cis_dealerships WHERE LOWER(city) = ? AND city != '' LIMIT 1", key); err == nil && dbRow.City != "" {
			if !seen[dbRow.City] {
				seen[dbRow.City] = true
				inVal := strings.TrimSpace(dbRow.InCity)
				if inVal == "" {
					inVal = dbRow.City
				}
				matched = append(matched, cityDef{Name: dbRow.City, InCity: inVal, Order: 100})
			}
		}
	}

	if len(matched) == 0 {
		f.CityFiltered = true
		f.CityDealerships = nil
		return ""
	}

	// Всегда объединяем Краснодар и Яблоновский в фильтрации
	if seen["Краснодар"] && !seen["Яблоновский"] {
		seen["Яблоновский"] = true
		matched = append(matched, knownCities["yablonovskiy"])
	} else if seen["Яблоновский"] && !seen["Краснодар"] {
		seen["Краснодар"] = true
		matched = append(matched, knownCities["krasnodar"])
	}

	sort.SliceStable(matched, func(i, j int) bool {
		if matched[i].Order != matched[j].Order {
			return matched[i].Order < matched[j].Order
		}
		return matched[i].Name < matched[j].Name
	})

	var totalCities int
	if err := s.db.Get(&totalCities, "SELECT COUNT(DISTINCT city) FROM yapps_app_cis_dealerships WHERE city != ''"); err == nil && totalCities > 0 && len(matched) >= totalCities {
		return formatInCities(matched)
	}

	placeholders := make([]string, len(matched))
	args := make([]interface{}, len(matched))
	for i, c := range matched {
		placeholders[i] = "?"
		args[i] = c.Name
	}

	var codes []int
	query := fmt.Sprintf("SELECT DISTINCT code FROM yapps_app_cis_dealerships WHERE city IN (%s)", strings.Join(placeholders, ","))
	if err := s.db.Select(&codes, query, args...); err != nil {
		// On DB failure do not drop all vehicles silently, fallback to unfiltered
		return formatInCities(matched)
	}

	f.CityFiltered = true
	f.CityDealerships = codes

	return formatInCities(matched)
}

func formatInCities(cities []cityDef) string {
	switch len(cities) {
	case 0:
		return defaultInCityText
	case 1:
		return cities[0].InCity
	default:
		parts := make([]string, len(cities)-1)
		for i := 0; i < len(cities)-1; i++ {
			parts[i] = cities[i].InCity
		}
		return strings.Join(parts, ", ") + " и " + cities[len(cities)-1].InCity
	}
}

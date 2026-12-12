package cis

import (
	"log"
	"net/http"
	"strings"
)

type DealershipListItem struct {
	Code      int    `db:"code" json:"code"`
	TypeID    int    `db:"type_id" json:"type_id"`
	Name      string `db:"name" json:"name"`
	URL       string `db:"url" json:"url"`
	Phone     string `db:"phone" json:"phone"`
	Address   string `db:"address" json:"address"`
	City      string `db:"city" json:"city"`
	InCity    string `db:"in_city" json:"in_city"`
	CoordsLat string `db:"coords_lat" json:"coords_lat"`
	CoordsLon string `db:"coords_lon" json:"coords_lon"`
	BrandCode string `db:"brand_code" json:"brand_code"`
	BrandName string `db:"brand_name" json:"brand_name"`
	CtID      int    `db:"ct_id" json:"ct_id"`
	CtToken   string `db:"ct_token" json:"ct_token"`
	WorkTime  string `db:"-" json:"work_time"`
}

const defaultDealershipWorkTime = "Ежедневно, 08:00 - 20:00"

func (s *Service) handleDealerships(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	typeParam := strings.ToLower(strings.TrimSpace(q.Get("type")))

	var wheres []string
	var args []interface{}

	switch typeParam {
	case "1", "new":
		wheres = append(wheres, "d.type_id = ?")
		args = append(args, 1)
	case "2", "used":
		wheres = append(wheres, "d.type_id = ?")
		args = append(args, 2)
	}

	whereClause := ""
	if len(wheres) > 0 {
		whereClause = "WHERE " + strings.Join(wheres, " AND ")
	}

	query := `
		SELECT
			d.code,
			d.type_id,
			COALESCE(d.name, '') AS name,
			COALESCE(d.url, '') AS url,
			COALESCE(d.phone, '') AS phone,
			COALESCE(d.address, '') AS address,
			COALESCE(d.city, '') AS city,
			COALESCE(d.in_city, '') AS in_city,
			COALESCE(d.coords_lat, '') AS coords_lat,
			COALESCE(d.coords_lon, '') AS coords_lon,
			COALESCE(b.code, '') AS brand_code,
			COALESCE(b.name, '') AS brand_name,
			COALESCE(d.ct_id, 0) AS ct_id,
			COALESCE(d.ct_token, '') AS ct_token
		FROM yapps_app_cis_dealerships d
		LEFT JOIN yapps_app_cis_brands b ON b.id = d.brand_id
		` + whereClause + `
		ORDER BY d.name ASC
	`

	var items []DealershipListItem
	if err := s.db.Select(&items, query, args...); err != nil {
		log.Printf("handleDealerships select error: %v", err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "internal server error"})
		return
	}

	if items == nil {
		items = []DealershipListItem{}
	}
	for i := range items {
		items[i].WorkTime = defaultDealershipWorkTime
	}

	writeJSON(w, http.StatusOK, map[string]interface{}{
		"items": items,
		"total": len(items),
	})
}

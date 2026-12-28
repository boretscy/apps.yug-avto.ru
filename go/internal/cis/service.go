package cis

import (
	"encoding/json"
	"fmt"
	"log"
	"math"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/jmoiron/sqlx"

	"github.com/yugavto/apps/internal/orientation"
	"github.com/yugavto/apps/pkg/autocrm"
)

const (
	statusInStock = 1
	statusOnWay   = 2
)

var UsedDealershipIDs = []int{1364, 1367, 1370, 1373, 1489, 1492, 1499, 1502, 1533, 1328}

type BrandAlias struct {
	Codes       []string // expanded brand codes, e.g. ["chery", "tenet"]
	DisplayName string   // meta display, e.g. "Chery и Tenet"
}

// brandAlias returns alias brands for a given brand code.
// When a brand has aliases, filtering by it (without model) should also include the aliases.


// expandFilterBrands expands f.Brand to include alias brands when applicable.
// Only applies to new cars (typeID == 1). Returns the alias info for meta overrides, or nil if no expansion.
func expandFilterBrands(f *VehicleFilter, typeID int) *BrandAlias {
	if typeID == 1 && len(f.Brand) == 1 && len(f.Model) == 0 {
		// No specific model — check brand aliases
		alias := defaultBrandAlias(f.Brand[0])
		if len(alias.Codes) > 1 {
			f.Brand = alias.Codes
			return &alias
		}
	}
	return nil
}

// defaultBrandAlias is a package-level version for use outside Service methods.
func defaultBrandAlias(brandCode string) BrandAlias {
	switch brandCode {
	case "chery":
		return BrandAlias{Codes: []string{"chery", "tenet"}, DisplayName: "Chery и Tenet"}
	case "tank":
		return BrandAlias{Codes: []string{"tank", "wey"}, DisplayName: "Tank и Wey"}
	case "wey":
		return BrandAlias{Codes: []string{"wey", "tank"}, DisplayName: "Tank и Wey"}
	}
	return BrandAlias{Codes: []string{brandCode}}
}

type Service struct {
	searchLogger  *SearchLogger
	decisionModel *DecisionModel
	decisionMode  string
	db             *sqlx.DB
	crm            *autocrm.Client
	bodies         []Body
	colors         []Color
	transmissions  []Transmission
	engines        []Engine
	drives         []Drive
	comparisons    []Comparison
	tags           []TagEntity
	uploadDir      string
	imageBaseURL   string
	failedBrandsMu sync.RWMutex
	failedBrands   map[int]bool
	tableNamesMu   sync.RWMutex
	prodTable      string
	cronTable      string
	orient         *orientation.Detector

	refCodesMu        sync.RWMutex
	brandCodes        map[string]bool
	modelCodes        map[string]bool
	equipmentCodes    map[string]bool
	bodyCodes         map[string]bool
	engineCodes       map[string]bool
	driveCodes        map[string]bool
	transmissionCodes map[string]bool
	colorCodes        map[string]bool

	blockedUntilMu sync.RWMutex
	blockedUntil   time.Time

	uaepMu           sync.RWMutex
	uaepModels       map[string]bool // key: "modelID:dealershipCode" (e.g. "3107433:1334")
	uaepModelExtMap  map[int]int     // key: modelExtID -> internal modelID

	priorityDetailCh chan priorityReq
	priorityInQueue  map[int]bool
	priorityMu       sync.Mutex
}

type priorityReq struct {
	ExtID  int
	TypeID int
}


func NewService(db *sqlx.DB, crm *autocrm.Client, uploadDir, imageBaseURL, onnxModelPath string) *Service {
	var det *orientation.Detector
	if onnxModelPath != "" {
		var err error
		det, err = orientation.NewDetector(onnxModelPath)
		if err != nil {
			log.Printf("orientation detector disabled: %v", err)
		}
	}
	return &Service{
		db:                db,
		crm:               crm,
		uploadDir:         uploadDir,
		imageBaseURL:      imageBaseURL,
		failedBrands:      make(map[int]bool),
		orient:            det,
		brandCodes:        make(map[string]bool),
		modelCodes:        make(map[string]bool),
		bodyCodes:         make(map[string]bool),
		engineCodes:       make(map[string]bool),
		driveCodes:        make(map[string]bool),
		transmissionCodes: make(map[string]bool),
		colorCodes:        make(map[string]bool),
		uaepModels:        make(map[string]bool),
		uaepModelExtMap:   make(map[int]int),
		priorityDetailCh:  make(chan priorityReq, 200),
		priorityInQueue:   make(map[int]bool),
	}
}

func (s *Service) Init() error {
	if err := s.loadReferenceData(); err != nil {
		return fmt.Errorf("load reference: %w", err)
	}
	if err := s.loadReferenceCodes(); err != nil {
		log.Printf("load reference codes error: %v", err)
	}
	if err := s.loadUAEP(); err != nil {
		log.Printf("load UAEP error: %v", err)
	}
	if err := s.LoadTableNames(); err != nil {
		return fmt.Errorf("load table names: %w", err)
	}

	// Запускаем фоновое периодическое обновление имен таблиц и справочников
	go func() {
		ticker := time.NewTicker(10 * time.Second)
		for range ticker.C {
			if err := s.LoadTableNames(); err != nil {
				log.Printf("LoadTableNames background error: %v", err)
			}
			if err := s.loadReferenceCodes(); err != nil {
				log.Printf("loadReferenceCodes background error: %v", err)
			}
			if err := s.loadUAEP(); err != nil {
				log.Printf("loadUAEP background error: %v", err)
			}
		}
	}()

	s.startPriorityWorker()

	return nil
}

func (s *Service) loadReferenceData() error {
	s.bodies = nil
	if err := s.db.Select(&s.bodies, "SELECT id, code, name FROM yapps_app_cis_bodies"); err != nil {
		return err
	}
	s.colors = nil
	if err := s.db.Select(&s.colors, "SELECT id, code, name, param FROM yapps_app_cis_colors"); err != nil {
		return err
	}
	s.transmissions = nil
	if err := s.db.Select(&s.transmissions, "SELECT id, code, name, meta FROM yapps_app_cis_transmissions"); err != nil {
		return err
	}
	s.engines = nil
	if err := s.db.Select(&s.engines, "SELECT id, code, name FROM yapps_app_cis_engines"); err != nil {
		return err
	}
	s.drives = nil
	if err := s.db.Select(&s.drives, "SELECT id, code, name, meta FROM yapps_app_cis_drives"); err != nil {
		return err
	}
	s.comparisons = nil
	if err := s.db.Select(&s.comparisons, "SELECT id, entity, desired, value FROM yapps_app_cis_comparisons"); err != nil {
		return err
	}
	s.tags = nil
	if err := s.db.Select(&s.tags, "SELECT id, name, icon FROM yapps_app_cis_tags"); err != nil {
		log.Printf("warning: select yapps_app_cis_tags: %v", err)
	}
	return nil
}

func (s *Service) loadReferenceCodes() error {
	var brands []string
	if err := s.db.Select(&brands, "SELECT code FROM yapps_app_cis_brands WHERE code != ''"); err != nil {
		return err
	}
	brandMap := make(map[string]bool, len(brands))
	for _, b := range brands {
		brandMap[strings.ToLower(strings.TrimSpace(b))] = true
	}

	var models []string
	if err := s.db.Select(&models, "SELECT code FROM yapps_app_cis_models_new WHERE code != '' UNION SELECT code FROM yapps_app_cis_models_used WHERE code != ''"); err != nil {
		return err
	}
	modelMap := make(map[string]bool, len(models))
	for _, m := range models {
		modelMap[strings.ToLower(strings.TrimSpace(m))] = true
	}

	var equipments []string
	if err := s.db.Select(&equipments, "SELECT code FROM yapps_app_cis_equipments WHERE code != ''"); err != nil {
		log.Printf("warning: select yapps_app_cis_equipments: %v", err)
	}
	equipmentMap := make(map[string]bool, len(equipments))
	for _, eq := range equipments {
		equipmentMap[strings.ToLower(strings.TrimSpace(eq))] = true
	}

	var bodies []string
	if err := s.db.Select(&bodies, "SELECT code FROM yapps_app_cis_bodies WHERE code != ''"); err != nil {
		return err
	}
	bodyMap := make(map[string]bool, len(bodies))
	for _, b := range bodies {
		bodyMap[strings.ToLower(strings.TrimSpace(b))] = true
	}
	for _, alias := range []string{"suv", "sedan", "hatchback", "liftback", "wagon", "minivan", "coupe", "cabriolet", "pickup", "van", "flatbed", "bus", "chassis"} {
		bodyMap[alias] = true
	}

	var engines []string
	if err := s.db.Select(&engines, "SELECT code FROM yapps_app_cis_engines WHERE code != ''"); err != nil {
		return err
	}
	engineMap := make(map[string]bool, len(engines))
	for _, e := range engines {
		engineMap[strings.ToLower(strings.TrimSpace(e))] = true
	}
	for _, alias := range []string{"petrol", "diesel", "gibrid", "hybrid", "electric", "gas", "turbo"} {
		engineMap[alias] = true
	}

	var drives []string
	if err := s.db.Select(&drives, "SELECT code FROM yapps_app_cis_drives WHERE code != ''"); err != nil {
		return err
	}
	driveMap := make(map[string]bool, len(drives))
	for _, d := range drives {
		driveMap[strings.ToLower(strings.TrimSpace(d))] = true
	}
	for _, alias := range []string{"full", "front", "rear", "rare", "4wd", "2wd", "awd", "fwd", "rwd"} {
		driveMap[alias] = true
	}

	var transmissions []string
	if err := s.db.Select(&transmissions, "SELECT code FROM yapps_app_cis_transmissions WHERE code != ''"); err != nil {
		return err
	}
	transMap := make(map[string]bool, len(transmissions))
	for _, t := range transmissions {
		transMap[strings.ToLower(strings.TrimSpace(t))] = true
	}
	for _, alias := range []string{"auto", "mech", "robot", "variator", "automatic", "manual", "amt", "cvt"} {
		transMap[alias] = true
	}

	var colors []string
	if err := s.db.Select(&colors, "SELECT code FROM yapps_app_cis_colors WHERE code != ''"); err != nil {
		return err
	}
	colorMap := make(map[string]bool, len(colors))
	for _, c := range colors {
		colorMap[strings.ToLower(strings.TrimSpace(c))] = true
	}

	s.refCodesMu.Lock()
	s.brandCodes = brandMap
	s.modelCodes = modelMap
	s.equipmentCodes = equipmentMap
	s.bodyCodes = bodyMap
	s.engineCodes = engineMap
	s.driveCodes = driveMap
	s.transmissionCodes = transMap
	s.colorCodes = colorMap
	s.refCodesMu.Unlock()

	return nil
}

func (s *Service) loadUAEP() error {
	type uaepRow struct {
		ModelID        int `db:"model_id"`
		DealershipCode int `db:"dealership_code"`
	}
	var rows []uaepRow
	err := s.db.Select(&rows, `
		SELECT u.model_id, d.code AS dealership_code
		FROM yapps_app_cis_models_dealerships_uaep u
		JOIN yapps_app_cis_dealerships d ON d.id = u.dealership_id
	`)
	if err != nil {
		return err
	}

	m := make(map[string]bool, len(rows))
	for _, r := range rows {
		m[fmt.Sprintf("%d:%d", r.ModelID, r.DealershipCode)] = true
	}

	type extRow struct {
		ID    int `db:"id"`
		ExtID int `db:"ext_id"`
	}
	var extRows []extRow
	_ = s.db.Select(&extRows, "SELECT id, ext_id FROM yapps_app_cis_models_new WHERE ext_id > 0")
	extMap := make(map[int]int, len(extRows))
	for _, er := range extRows {
		extMap[er.ExtID] = er.ID
	}

	s.uaepMu.Lock()
	s.uaepModels = m
	s.uaepModelExtMap = extMap
	s.uaepMu.Unlock()
	return nil
}

func (s *Service) IsUAEPActive(modelID int, dealershipCode int) bool {
	s.uaepMu.RLock()
	defer s.uaepMu.RUnlock()
	return s.uaepModels[fmt.Sprintf("%d:%d", modelID, dealershipCode)]
}

func (s *Service) IsUAEPActiveByExtID(modelExtID int, dealershipCode int) bool {
	s.uaepMu.RLock()
	defer s.uaepMu.RUnlock()
	internalID := s.uaepModelExtMap[modelExtID]
	if internalID == 0 {
		return false
	}
	return s.uaepModels[fmt.Sprintf("%d:%d", internalID, dealershipCode)]
}

// SanitizeFilter validates and sanitizes incoming filter fields against reference dictionaries.
// If any filter category contains tokens but ALL tokens in that category are invalid, it returns false (broken route 404).
// If some tokens are valid and some invalid, invalid tokens are dropped and valid are kept.
func (s *Service) SanitizeFilter(f *VehicleFilter, typeID int) bool {
	s.refCodesMu.RLock()
	defer s.refCodesMu.RUnlock()

	// 1. Brands
	if len(f.Brand) > 0 && len(s.brandCodes) > 0 {
		var valid []string
		for _, b := range f.Brand {
			clean := strings.ToLower(strings.TrimSpace(b))
			if s.brandCodes[clean] {
				valid = append(valid, b)
			}
		}
		if len(valid) == 0 {
			return false
		}
		f.Brand = valid
	}

	// 2. Models
	if len(f.Model) > 0 && len(s.modelCodes) > 0 {
		var valid []string
		for _, m := range f.Model {
			clean := strings.ToLower(strings.TrimSpace(m))
			if s.modelCodes[clean] {
				valid = append(valid, m)
			}
		}
		if len(valid) == 0 {
			return false
		}
		f.Model = valid
	}

	// 2.1 Equipments
	if len(f.Equipment) > 0 && len(s.equipmentCodes) > 0 {
		var valid []string
		for _, eq := range f.Equipment {
			clean := strings.ToLower(strings.TrimSpace(eq))
			if s.equipmentCodes[clean] {
				valid = append(valid, eq)
			}
		}
		if len(valid) == 0 {
			return false
		}
		f.Equipment = valid
	}

	// 3. Body
	if len(f.Body) > 0 && len(s.bodyCodes) > 0 {
		var valid []string
		for _, b := range f.Body {
			clean := strings.ToLower(strings.TrimSpace(b))
			if s.bodyCodes[clean] {
				valid = append(valid, b)
			}
		}
		if len(valid) == 0 {
			return false
		}
		f.Body = valid
	}

	// 4. Engine
	if len(f.Engine) > 0 && len(s.engineCodes) > 0 {
		var valid []string
		for _, e := range f.Engine {
			clean := strings.ToLower(strings.TrimSpace(e))
			if s.engineCodes[clean] {
				valid = append(valid, e)
			}
		}
		if len(valid) == 0 {
			return false
		}
		f.Engine = valid
	}

	// 5. Drive
	if len(f.Drive) > 0 && len(s.driveCodes) > 0 {
		var valid []string
		for _, d := range f.Drive {
			clean := strings.ToLower(strings.TrimSpace(d))
			if s.driveCodes[clean] {
				valid = append(valid, d)
			}
		}
		if len(valid) == 0 {
			return false
		}
		f.Drive = valid
	}

	// 6. Transmission
	if len(f.Transmission) > 0 && len(s.transmissionCodes) > 0 {
		var valid []string
		for _, t := range f.Transmission {
			clean := strings.ToLower(strings.TrimSpace(t))
			if s.transmissionCodes[clean] {
				valid = append(valid, t)
			}
		}
		if len(valid) == 0 {
			return false
		}
		f.Transmission = valid
	}

	// 7. Color
	if len(f.Color) > 0 && len(s.colorCodes) > 0 {
		var valid []string
		for _, c := range f.Color {
			clean := strings.ToLower(strings.TrimSpace(c))
			if s.colorCodes[clean] {
				valid = append(valid, c)
			}
		}
		if len(valid) == 0 {
			return false
		}
		f.Color = valid
	}

	return true
}

func (s *Service) LoadTableNames() error {
	prod, cron, err := s.queryTableNames()
	if err != nil {
		return err
	}
	s.tableNamesMu.Lock()
	s.prodTable = prod
	s.cronTable = cron
	s.tableNamesMu.Unlock()
	return nil
}

func (s *Service) queryTableNames() (prod, cron string, err error) {
	var tbls []struct {
		Name  string `db:"name"`
		Value string `db:"value"`
	}
	err = s.db.Select(&tbls, "SELECT name, value FROM yapps_app_cis_tables WHERE id = 1")
	if err != nil {
		return "", "", err
	}
	for _, t := range tbls {
		if t.Name == "prod" {
			prod = t.Value
		} else if t.Name == "cron" {
			cron = t.Value
		}
	}
	if prod == "" && cron == "" {
		prod = "yapps_app_cis_vehicles_one"
		cron = "yapps_app_cis_vehicles_two"
	} else if prod == "" {
		if cron == "yapps_app_cis_vehicles_one" {
			prod = "yapps_app_cis_vehicles_two"
		} else {
			prod = "yapps_app_cis_vehicles_one"
		}
	} else if cron == "" {
		if prod == "yapps_app_cis_vehicles_one" {
			cron = "yapps_app_cis_vehicles_two"
		} else {
			cron = "yapps_app_cis_vehicles_one"
		}
	}
	return prod, cron, nil
}

func (s *Service) TableNames() (prod, cron string) {
	s.tableNamesMu.RLock()
	defer s.tableNamesMu.RUnlock()
	return s.prodTable, s.cronTable
}

func (s *Service) ToggleTables() error {
	tx, err := s.db.Beginx()
	if err != nil {
		return fmt.Errorf("begin tx: %w", err)
	}
	defer tx.Rollback()

	var prod string
	_ = tx.QueryRow("SELECT value FROM yapps_app_cis_tables WHERE id = 1 AND name = 'prod'").Scan(&prod)

	if prod == "" {
		prod = "yapps_app_cis_vehicles_two"
	}

	var cron string
	if prod == "yapps_app_cis_vehicles_one" {
		cron = "yapps_app_cis_vehicles_two"
	} else {
		cron = "yapps_app_cis_vehicles_one"
	}

	// Обновляем только имя prod-таблицы (cron вычисляется динамически)
	if _, err := tx.Exec("UPDATE yapps_app_cis_tables SET value = ? WHERE id = 1 AND name = 'prod'", cron); err != nil {
		return fmt.Errorf("update prod table: %w", err)
	}

	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit tx: %w", err)
	}

	s.tableNamesMu.Lock()
	s.prodTable = cron
	s.cronTable = prod
	s.tableNamesMu.Unlock()

	return nil
}

func (s *Service) IsOK() (bool, error) {
	prod, cron := s.TableNames()
	var newCount int
	if err := s.db.Get(&newCount, fmt.Sprintf("SELECT COUNT(*) FROM %s WHERE type_id = 1", cron)); err != nil {
		return false, fmt.Errorf("count new vehicles: %w", err)
	}
	if newCount == 0 {
		return false, nil
	}
	var prodCount int
	if err := s.db.Get(&prodCount, fmt.Sprintf("SELECT COUNT(*) FROM %s WHERE type_id = 1", prod)); err != nil {
		return false, fmt.Errorf("count prod vehicles: %w", err)
	}
	if newCount < prodCount {
		deficit := prodCount - newCount
		if deficit > 100 && float64(newCount) < float64(prodCount)*0.95 {
			log.Printf("cron %d < prod %d (deficit %d > 100 and > 5%%), waiting", newCount, prodCount, deficit)
			return false, nil
		}
		log.Printf("cron %d < prod %d (deficit %d, within tolerance), toggling anyway", newCount, prodCount, deficit)
	}
	var usedCount int
	if err := s.db.Get(&usedCount, fmt.Sprintf("SELECT COUNT(*) FROM %s WHERE type_id = 2", cron)); err != nil {
		return false, fmt.Errorf("count new used vehicles: %w", err)
	}
	var prodUsedCount int
	if err := s.db.Get(&prodUsedCount, fmt.Sprintf("SELECT COUNT(*) FROM %s WHERE type_id = 2", prod)); err != nil {
		return false, fmt.Errorf("count prod used vehicles: %w", err)
	}
	if usedCount == 0 && prodUsedCount > 0 {
		log.Printf("cron usedCount is 0 while prodUsedCount is %d, waiting for used sync to finish", prodUsedCount)
		return false, nil
	}
	if usedCount < prodUsedCount {
		deficit := prodUsedCount - usedCount
		if deficit > 50 && float64(usedCount) < float64(prodUsedCount)*0.9 {
			log.Printf("cron used %d < prod used %d (deficit %d), waiting for used sync", usedCount, prodUsedCount, deficit)
			return false, nil
		}
	}
	// Проверка корректности цен: недопустимы нулевые или отрицательные цены
	var invalidPriceCount int
	if err := s.db.Get(&invalidPriceCount, fmt.Sprintf("SELECT COUNT(*) FROM %s WHERE price <= 0", cron)); err != nil {
		return false, fmt.Errorf("check invalid prices: %w", err)
	}
	if invalidPriceCount > 0 {
		log.Printf("cron table has %d vehicles with non-positive prices, waiting for full sync", invalidPriceCount)
		return false, nil
	}

	// Проверка полноты характеристик (specifications/options):
	// В cronTable доля машин без характеристик не должна превышать prodTable
	var cronMissingSpecs int
	if err := s.db.Get(&cronMissingSpecs, fmt.Sprintf("SELECT COUNT(*) FROM %s WHERE raw NOT LIKE '%%\"specifications\"%%' AND raw NOT LIKE '%%\"options\"%%'", cron)); err != nil {
		return false, fmt.Errorf("check cron missing specs: %w", err)
	}
	var prodMissingSpecs int
	_ = s.db.Get(&prodMissingSpecs, fmt.Sprintf("SELECT COUNT(*) FROM %s WHERE raw NOT LIKE '%%\"specifications\"%%' AND raw NOT LIKE '%%\"options\"%%'", prod))

	if cronMissingSpecs > prodMissingSpecs && cronMissingSpecs > 10 {
		log.Printf("cron has %d vehicles without specs (prod has %d), waiting for details to complete", cronMissingSpecs, prodMissingSpecs)
		return false, nil
	}

	return true, nil
}

func (s *Service) ClearCronTable() error {
	cron := s.vehicleTable()
	_, err := s.db.Exec(fmt.Sprintf("TRUNCATE %s", cron))
	return err
}

func (s *Service) vehicleTable() string {
	s.tableNamesMu.RLock()
	defer s.tableNamesMu.RUnlock()
	return s.cronTable
}

func (s *Service) apiTable() string {
	s.tableNamesMu.RLock()
	defer s.tableNamesMu.RUnlock()
	return s.prodTable
}

func (s *Service) SyncBrands(section string) error {
	_, err := s.SyncBrandsWithItems(section)
	return err
}

func (s *Service) SyncBrandsWithItems(section string) ([]autocrm.BrandItem, error) {
	brands, err := s.crm.GetBrands()
	if err != nil {
		return nil, fmt.Errorf("get brands: %w", err)
	}

	for _, b := range brands.Items {
		brandName := b.Name
		if brandName == "Chevrolet" {
			brandName = "Chevrolet NAV"
		} else if brandName == "Chevrolet Auto" {
			brandName = "Chevrolet"
		} else if brandName == "HAVAL Pro" {
			brandName = "HAVAL PRO"
		} else if brandName == "Nordcross" {
			brandName = "Nordcross (Lynk & Co)"
		}

		code := generateBrandAlias(brandName)

		code = strings.ToLower(code)
		code = strings.NewReplacer(" ", "-", "_", "-", "--", "-").Replace(code)

		var ruName string
		if section == "new" {
			ruName = transliterateBrandToRu(brandName)
		}

		_, err := s.db.Exec(`
			INSERT INTO yapps_app_cis_brands (ext_id, code, name, ru_name)
			VALUES (?, ?, ?, ?)
			ON DUPLICATE KEY UPDATE name = VALUES(name), ru_name = VALUES(ru_name), code = VALUES(code)
		`, b.ID, code, brandName, ruName)
		if err != nil {
			return nil, fmt.Errorf("save brand %s: %w", brandName, err)
		}
	}

	log.Printf("synced %d brands for %s", len(brands.Items), section)
	return brands.Items, nil
}

func (s *Service) SyncModels(brandExtID int, section string) error {
	models, err := s.crm.GetModels(brandExtID)
	if err != nil {
		return err
	}

	var brand Brand
	err = s.db.Get(&brand, "SELECT id, ext_id FROM yapps_app_cis_brands WHERE ext_id = ?", brandExtID)
	if err != nil {
		return fmt.Errorf("brand %d: %w", brandExtID, err)
	}

	table := "yapps_app_cis_models_new"
	if section == "used" {
		table = "yapps_app_cis_models_used"
	}

	bodyIDs := make(map[string]int)
	for _, b := range s.bodies {
		bodyIDs[b.Code] = b.ID
	}

	for _, m := range models.Items {
		code := generateModelAlias(m.Name, section)
		if m.ID == 2016 {
			code = "new-tugella"
		}
		code = strings.ToLower(code)
		code = strings.NewReplacer(" ", "-", "_", "-", "--", "-").Replace(code)

		bodyID := bodyIDs[m.BodyType]

		_, err := s.db.Exec(fmt.Sprintf(`
			INSERT INTO %s (ext_id, brand_id, code, name, ru_name, image, body_id)
			VALUES (?, ?, ?, ?, ?, ?, ?)
			ON DUPLICATE KEY UPDATE name = VALUES(name), code = IF(code = '' OR code LIKE 'novaya-%%' OR code LIKE 'novyy-%%', VALUES(code), code), brand_id = VALUES(brand_id), image = VALUES(image), body_id = VALUES(body_id)
		`, table), m.ID, brand.ID, code, m.Name, "", m.Image, bodyID)
		if err != nil {
			log.Printf("save model %d (%s): %v", m.ID, m.Name, err)
			continue
		}
	}
	return nil
}

func (s *Service) SyncUsedModels(models []autocrm.FilterModel) error {
	if len(models) == 0 {
		return nil
	}

	var brands []Brand
	if err := s.db.Select(&brands, "SELECT id, ext_id FROM yapps_app_cis_brands"); err != nil {
		return fmt.Errorf("select brands: %w", err)
	}
	brandMap := make(map[int]int, len(brands))
	for _, b := range brands {
		brandMap[b.ExtID] = b.ID
	}

	for _, m := range models {
		brandID, ok := brandMap[m.BrandID]
		if !ok {
			continue
		}
		code := generateModelAlias(m.Name, "used")
		_, err := s.db.Exec(`
			INSERT INTO yapps_app_cis_models_used (ext_id, brand_id, code, name, ru_name)
			VALUES (?, ?, ?, ?, '')
			ON DUPLICATE KEY UPDATE name = VALUES(name), code = VALUES(code), brand_id = VALUES(brand_id)
		`, m.ID, brandID, code, m.Name)
		if err != nil {
			log.Printf("sync used model error (%d %s): %v", m.ID, m.Name, err)
		}
	}
	log.Printf("synced %d used models from filter", len(models))
	return nil
}

func (s *Service) SyncAllBrands() error {
	brands, err := s.SyncBrandsWithItems("new")
	if err != nil {
		return err
	}

	for _, b := range brands {
		if err := s.SyncModels(b.ID, "new"); err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) SyncVehicles(section string) error {
	page := 1
	var total int

	for {
		resp, err := s.crm.GetVehiclesList(section, page)
		if err != nil {
			return fmt.Errorf("page %d: %w", page, err)
		}

		for _, v := range resp.Items {
			if v.Dealership != nil && v.Dealership.ID == 1514 {
				continue
			}
			if section == "used" && !contains(UsedDealershipIDs, v.Dealership.ID) {
				continue
			}

			if err := s.processVehicle(&v, section); err != nil {
				log.Printf("process vehicle %d: %v", v.ID, err)
			}
		}

		total += len(resp.Items)
		if resp.Meta == nil || page >= resp.Meta.PageCount {
			break
		}
		page++
	}

	log.Printf("synced %d %s vehicles", total, section)
	return nil
}

var allowedUsedDealerships = map[int]bool{
	1364: true, 1367: true, 1370: true, 1373: true,
	1489: true, 1492: true, 1499: true, 1502: true,
	1533: true, 1328: true,
}
func (s *Service) SyncVehicleDetail(extID int, typeID int, tableName string) (vin string, updateImages bool, alert *EquipmentAlert, missingModel *MissingModelAlert, err error) {
	raw, err := s.crm.GetVehicleDetail(extID)
	if err != nil {
		return "", false, nil, nil, err
	}
	vin = raw.Vin

	// Filter used vehicles by allowed dealerships
	if typeID == 2 {
		if extID == 1314264 {
			return vin, false, nil, nil, nil
		}
		if raw.Dealership == nil || !allowedUsedDealerships[raw.Dealership.ID] {
			return vin, false, nil, nil, nil
		}
	}

	updImg, alert, missingModel, err := s.saveVehicle(raw, typeID, tableName)
	return vin, updImg, alert, missingModel, err
}

func (s *Service) processVehicle(raw *autocrm.VehicleRaw, section string) error {
	typeID := 1
	if section == "used" {
		typeID = 2
	}

	prodTable := s.apiTable()
	cronTable := s.vehicleTable()

	// 1. Проверяем совпадение цен в prodTable
	var dbRow struct {
		Price    float64 `db:"price"`
		MinPrice float64 `db:"min_price"`
	}
	err := s.db.Get(&dbRow, fmt.Sprintf("SELECT price, min_price FROM %s WHERE ext_id = ?", prodTable), raw.ID)
	if err == nil {
		price := raw.Price
		minPrice := raw.MinPrice

		// Учитываем доп. оборудование в цене, если применимо
		var model Model
		modelTable := "yapps_app_cis_models_new"
		if typeID == 2 && raw.RefModelID > 0 {
			modelTable = "yapps_app_cis_models_used"
		}
		modelExtID := raw.ModelID
		if typeID == 2 && raw.RefModelID > 0 {
			modelExtID = raw.RefModelID
		}
		if s.db.Get(&model, fmt.Sprintf("SELECT id, ext_id, use_additional_equipment_in_price FROM %s WHERE ext_id = ?", modelTable), modelExtID) == nil {
			dealershipCode := 0
			if raw.Dealership != nil {
				dealershipCode = raw.Dealership.ID
			}
			if (model.UseUAEP || s.IsUAEPActive(model.ID, dealershipCode)) && raw.AdditionalEquipmentPrice > 0 {
				price -= raw.AdditionalEquipmentPrice
				minPrice -= raw.AdditionalEquipmentPrice
			}
		}

		// Если цена не изменилась, переносим запись по SQL напрямую
		if dbRow.Price == price && dbRow.MinPrice == minPrice {
			_, copyErr := s.db.Exec(fmt.Sprintf(`
				INSERT INTO %s
					(ext_id, type_id, brand_id, model_id, vin, name, price, min_price,
					 transmission, engine, drive, body, color, dealership_id,
					 volume, power, year, mileage, instock, onway, discount,
					 update_images, use_internal_images, raw, created, synced_at)
				SELECT 
					ext_id, type_id, brand_id, model_id, vin, name, price, min_price,
					transmission, engine, drive, body, color, dealership_id,
					volume, power, year, mileage, instock, onway, discount,
					update_images, use_internal_images, raw, created, synced_at
				FROM %s WHERE ext_id = ?
				ON DUPLICATE KEY UPDATE
					price = VALUES(price),
					min_price = VALUES(min_price)
			`, cronTable, prodTable), raw.ID)
			if copyErr == nil {
				return nil
			}
		}
	}

	// 2. В противном случае делаем детальный запрос к AutoCRM
	_, _, _, _, err = s.SyncVehicleDetail(raw.ID, typeID, cronTable)
	return err
}

func (s *Service) saveVehicle(raw *autocrm.VehicleRaw, typeID int, tableName string) (bool, *EquipmentAlert, *MissingModelAlert, error) {
	if raw.Status == nil || (raw.Status.ID != statusInStock && raw.Status.ID != statusOnWay) {
		return false, nil, nil, nil
	}
	if typeID == 2 {
		if raw.ID == 1314264 {
			return false, nil, nil, nil
		}
		if raw.Dealership == nil || !allowedUsedDealerships[raw.Dealership.ID] {
			return false, nil, nil, nil
		}
	}

	brandExtID := raw.BrandID
	if typeID == 2 && raw.RefModelID > 0 {
		brandExtID = raw.BrandID
	}

	var brand Brand
	err := s.db.Get(&brand, "SELECT id, ext_id, code, name, ru_name FROM yapps_app_cis_brands WHERE ext_id = ?", brandExtID)
	if err != nil {
		return false, nil, nil, fmt.Errorf("brand %d: %w", brandExtID, err)
	}

	// Для новых автомобилей (typeID == 1) проверяем наличие model_id
	if typeID == 1 && raw.ModelID == 0 {
		dlName := ""
		if raw.Dealership != nil {
			dlName = raw.Dealership.Name
		}
		refModel := raw.RefModelName
		if refModel == "" && raw.ModelName != "" {
			refModel = raw.ModelName
		}
		brandTitle := brand.Name
		if brandTitle == "" {
			brandTitle = raw.BrandName
		}
		missingAlert := &MissingModelAlert{
			ID:         raw.ID,
			VIN:        raw.Vin,
			Brand:      brandTitle,
			BrandExtID: brandExtID,
			RefModel:   refModel,
			Dealership: dlName,
		}
		return false, nil, missingAlert, fmt.Errorf("new vehicle %d (vin: %s) has no model_id in AutoCRM (ref_model: %s)", raw.ID, raw.Vin, refModel)
	}

	modelExtID := raw.ModelID
	modelTable := "yapps_app_cis_models_new"
	if typeID == 2 && raw.RefModelID > 0 {
		modelExtID = raw.RefModelID
		modelTable = "yapps_app_cis_models_used"
	}

	var model Model
	if typeID == 2 && raw.RefModelID > 0 {
		err = s.db.Get(&model, fmt.Sprintf("SELECT id, ext_id, brand_id, code, name, ru_name, image, body_id FROM %s WHERE ext_id = ? AND brand_id = ?", modelTable), modelExtID, brand.ID)
	} else {
		err = s.db.Get(&model, fmt.Sprintf("SELECT id, ext_id, brand_id, code, name, ru_name, image, body_id, use_additional_equipment_in_price FROM %s WHERE ext_id = ? AND brand_id = ?", modelTable), modelExtID, brand.ID)
	}
	if err != nil {
		section := "new"
		if typeID == 2 {
			section = "used"
		}
		s.failedBrandsMu.RLock()
		brandFailed := s.failedBrands[brandExtID]
		s.failedBrandsMu.RUnlock()
		if brandFailed {
			return false, nil, nil, fmt.Errorf("model %d brand %d: %w (brand previously failed)", modelExtID, brand.ID, err)
		}
		log.Printf("model %d brand %d not found, syncing %s models for brand %d", modelExtID, brand.ID, section, brandExtID)
		if syncErr := s.SyncModels(brandExtID, section); syncErr != nil {
			s.failedBrandsMu.Lock()
			s.failedBrands[brandExtID] = true
			s.failedBrandsMu.Unlock()
			return false, nil, nil, fmt.Errorf("model %d brand %d: %w (sync models failed: %v)", modelExtID, brand.ID, err, syncErr)
		}
		if typeID == 2 && raw.RefModelID > 0 {
			err = s.db.Get(&model, fmt.Sprintf("SELECT id, ext_id, brand_id, code, name, ru_name, image, body_id FROM %s WHERE ext_id = ? AND brand_id = ?", modelTable), modelExtID, brand.ID)
		} else {
			err = s.db.Get(&model, fmt.Sprintf("SELECT id, ext_id, brand_id, code, name, ru_name, image, body_id, use_additional_equipment_in_price FROM %s WHERE ext_id = ? AND brand_id = ?", modelTable), modelExtID, brand.ID)
		}
		if err != nil {
			// Fallback: model might exist under a different brand (autocrm data inconsistency)
			var fallbackErr error
			if typeID == 2 && raw.RefModelID > 0 {
				fallbackErr = s.db.Get(&model, fmt.Sprintf("SELECT id, ext_id, brand_id, code, name, ru_name, image, body_id FROM %s WHERE ext_id = ?", modelTable), modelExtID)
			} else {
				fallbackErr = s.db.Get(&model, fmt.Sprintf("SELECT id, ext_id, brand_id, code, name, ru_name, image, body_id, use_additional_equipment_in_price FROM %s WHERE ext_id = ?", modelTable), modelExtID)
			}
			if fallbackErr == nil {
				log.Printf("model %d found under brand %d (vehicle brand %d), using model's brand", modelExtID, model.BrandID, brand.ID)
				var modelBrand Brand
				if fbErr := s.db.Get(&modelBrand, "SELECT id, ext_id, code, name, ru_name FROM yapps_app_cis_brands WHERE id = ?", model.BrandID); fbErr == nil {
					brand = modelBrand
				} else {
					s.failedBrandsMu.Lock()
					s.failedBrands[brandExtID] = true
					s.failedBrandsMu.Unlock()
					return false, nil, nil, fmt.Errorf("model %d brand %d not found in brands: %w", model.ID, model.BrandID, fbErr)
				}
			} else {
				s.failedBrandsMu.Lock()
				s.failedBrands[brandExtID] = true
				s.failedBrandsMu.Unlock()
				return false, nil, nil, fmt.Errorf("model %d brand %d: %w (after sync, fallback: %v)", modelExtID, brand.ID, err, fallbackErr)
			}
		}
	}

	if typeID == 2 && raw.RefModelName != "" && model.Name != raw.RefModelName {
		log.Printf("model %d name mismatch (db: %s, autocrm: %s), updating", model.ID, model.Name, raw.RefModelName)
		code := generateModelAlias(raw.RefModelName, "used")
		_, _ = s.db.Exec("UPDATE yapps_app_cis_models_used SET name = ?, code = ?, brand_id = ? WHERE id = ?", raw.RefModelName, code, brand.ID, model.ID)
		model.Name = raw.RefModelName
		model.Code = code
	}

	price := raw.Price
	minPrice := raw.MinPrice
	dealershipCode := 0
	if raw.Dealership != nil {
		dealershipCode = raw.Dealership.ID
	}
	if (model.UseUAEP || s.IsUAEPActive(model.ID, dealershipCode)) && raw.AdditionalEquipmentPrice > 0 {
		price -= raw.AdditionalEquipmentPrice
		minPrice -= raw.AdditionalEquipmentPrice
	}

	cronTable := tableName
	var oldRawJSON string
	s.db.Get(&oldRawJSON, "SELECT raw FROM "+s.apiTable()+" WHERE ext_id = ?", raw.ID)
	if oldRawJSON == "" && cronTable != "" && cronTable != s.apiTable() {
		s.db.Get(&oldRawJSON, "SELECT raw FROM "+cronTable+" WHERE ext_id = ?", raw.ID)
	}
	updateImages := true
	if oldRawJSON != "" {
		var oldRaw autocrm.VehicleRaw
		if json.Unmarshal([]byte(oldRawJSON), &oldRaw) == nil {
			oldJSON, _ := json.Marshal(oldRaw.Images)
			newJSON, _ := json.Marshal(raw.Images)
			updateImages = string(oldJSON) != string(newJSON)
			if !updateImages && len(raw.Images) > 0 {
				var dbImgCount int
				if err := s.db.Get(&dbImgCount, "SELECT COUNT(*) FROM yapps_app_cis_images WHERE ext_id = ?", raw.ID); err == nil {
					if dbImgCount != len(raw.Images) {
						updateImages = true
					}
				}
			}

			// Если во входящем объекте нет характеристик, но в базе они уже были — сохраняем их
			if len(raw.Specifications) == 0 && (len(oldRaw.Specifications) > 0 || len(oldRaw.Options) > 0 || len(oldRaw.RawOptions) > 0) {
				raw.Specifications = oldRaw.Specifications
				raw.Options = oldRaw.Options
				raw.RawOptions = oldRaw.RawOptions
				if raw.ModificationName == "" {
					raw.ModificationName = oldRaw.ModificationName
				}
				if raw.EquipmentName == "" {
					raw.EquipmentName = oldRaw.EquipmentName
				}
				if raw.GenerationName == "" {
					raw.GenerationName = oldRaw.GenerationName
				}
				if len(raw.Discounts) == 0 {
					raw.Discounts = oldRaw.Discounts
				}
			}
			if raw.BodyType == "" && oldRaw.BodyType != "" {
				raw.BodyType = oldRaw.BodyType
			}
			if len(raw.General) == 0 && len(oldRaw.General) > 0 {
				raw.General = oldRaw.General
			}
		}
	}

	engineCode := resolveComparison(s.comparisons, "engines", extractGeneral(raw.General, "Двигатель"))
	transmissionCode := resolveComparison(s.comparisons, "transmissions", extractGeneral(raw.General, "Трансмиссия"))
	driveVal := extractSpecByName(raw.Specifications, "Привод")
	if driveVal == "" {
		driveVal = extractSpec(raw.Specifications, 11)
	}
	driveCode := resolveComparison(s.comparisons, "drives", driveVal)
	if driveCode == "" && raw.ModificationName != "" {
		driveCode = resolveComparison(s.comparisons, "drives", raw.ModificationName)
	}
	bodyCode := resolveBody(s.comparisons, raw.BodyType, model.Name)
	if bodyCode == "" && model.BodyID > 0 {
		for _, b := range s.bodies {
			if b.ID == model.BodyID {
				bodyCode = b.Code
				break
			}
		}
	}
	colorCode := resolveComparison(s.comparisons, "colors", extractGeneral(raw.General, "Цвет"))

	// Resolve comparison ValueID → actual code from reference table
	if bodyCode != "" {
		if id, err := strconv.Atoi(bodyCode); err == nil {
			for _, b := range s.bodies {
				if b.ID == id {
					bodyCode = b.Code
					break
				}
			}
		}
	}
	if bodyCode == "" {
		bodyCode = "none"
	}
	if engineCode != "" {
		if id, err := strconv.Atoi(engineCode); err == nil {
			for _, e := range s.engines {
				if e.ID == id {
					engineCode = e.Code
					break
				}
			}
		}
	}
	if engineCode == "" {
		engineCode = "none"
	}
	if transmissionCode != "" {
		if id, err := strconv.Atoi(transmissionCode); err == nil {
			for _, t := range s.transmissions {
				if t.ID == id {
					transmissionCode = t.Code
					break
				}
			}
		}
	}
	if transmissionCode == "" {
		transmissionCode = "none"
	}
	if driveCode != "" {
		if id, err := strconv.Atoi(driveCode); err == nil {
			for _, d := range s.drives {
				if d.ID == id {
					driveCode = d.Code
					break
				}
			}
		}
	}
	if driveCode == "" {
		driveCode = "none"
	}
	if colorCode != "" {
		if id, err := strconv.Atoi(colorCode); err == nil {
			for _, c := range s.colors {
				if c.ID == id {
					colorCode = c.Code
					break
				}
			}
		}
	}
	if colorCode == "" {
		colorCode = "none"
	}

	volume, power := parseEngine(extractGeneral(raw.General, "Двигатель"))
	year := parseIntField(raw.General, 4)
	mileage := 0
	if typeID == 2 {
		mileage = parseIntField(raw.General, 5)
	}

	instock := raw.Status.ID == statusInStock
	onway := raw.Status.ID == statusOnWay
	discount := raw.Price > raw.MinPrice

	created := parseDate(raw.VehicleEntryDate)
	if created == 0 {
		created = parseDate(raw.VehicleReceiptDate)
	}

	// Preserve use_internal_images from prod table (carry over if already processed)
	useInternalImages := 0
	prodTable := s.apiTable()
	var prodUseInternal int
	if err := s.db.Get(&prodUseInternal, fmt.Sprintf("SELECT use_internal_images FROM %s WHERE ext_id = ?", prodTable), raw.ID); err == nil && prodUseInternal == 1 {
		useInternalImages = 1
	}
	// Also check images table directly (in case prod table was cleared)
	if useInternalImages == 0 {
		var imgCount int
		s.db.Get(&imgCount, "SELECT COUNT(*) FROM yapps_app_cis_images WHERE ext_id = ?", raw.ID)
		if imgCount > 0 {
			useInternalImages = 1
		}
	}

	name := brand.Name + " " + model.Name
	if raw.EquipmentName != "" {
		name += " " + raw.EquipmentName
	} else if raw.Equipment != "" {
		name += " " + raw.Equipment
	}

	rawJSON, _ := json.Marshal(raw)

	_, err = s.db.Exec(fmt.Sprintf(`
		INSERT INTO %s
			(ext_id, type_id, brand_id, model_id, vin, name, price, min_price,
			 transmission, engine, drive, body, color, dealership_id,
			 volume, power, year, mileage, instock, onway, discount,
			 update_images, use_internal_images, raw, created)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON DUPLICATE KEY UPDATE
			price = VALUES(price),
			min_price = VALUES(min_price),
			transmission = VALUES(transmission),
			engine = VALUES(engine),
			drive = VALUES(drive),
			body = VALUES(body),
			color = VALUES(color),
			volume = VALUES(volume),
			power = VALUES(power),
			year = VALUES(year),
			mileage = VALUES(mileage),
			instock = VALUES(instock),
			onway = VALUES(onway),
			discount = VALUES(discount),
			update_images = VALUES(update_images),
			use_internal_images = VALUES(use_internal_images),
			raw = VALUES(raw),
			name = VALUES(name),
			vin = VALUES(vin),
			dealership_id = VALUES(dealership_id),
			brand_id = VALUES(brand_id),
			model_id = VALUES(model_id),
			created = VALUES(created)
	`, cronTable),
		raw.ID, typeID, brand.ID, model.ID, raw.Vin, name, price, minPrice,
		transmissionCode, engineCode, driveCode, bodyCode, colorCode,
		raw.Dealership.ID, volume, power, year, mileage, instock, onway, discount,
		updateImages, useInternalImages, rawJSON, created,
	)

	var alert *EquipmentAlert
	if typeID == 1 {
		origEquipment := ""
		if raw.EquipmentName != "" {
			origEquipment = raw.EquipmentName
		} else if raw.Equipment != "" {
			origEquipment = raw.Equipment
		}

		if origEquipment != "" {
			rxCyrillic := regexp.MustCompile(`[а-яА-ЯёЁ]`)
			if !rxCyrillic.MatchString(origEquipment) {
				// Проверить наличие перевода в таблице yapps_app_cis_equipments
				var count int
				checkErr := s.db.Get(&count, `
					SELECT COUNT(*) FROM yapps_app_cis_equipments 
					WHERE brand_id = ? AND model_id = ? AND name = ?
				`, brand.ID, model.ID, origEquipment)
				if checkErr == nil && count == 0 {
					alert = &EquipmentAlert{
						Brand:     brand.Name,
						Model:     model.Name,
						Equipment: origEquipment,
					}
				}
			}
		}
	}

	return updateImages, alert, nil, err
}

func resolveComparison(comparisons []Comparison, entity, value string) string {
	if value == "" {
		return ""
	}
	for _, c := range comparisons {
		if c.Entity == entity && strings.Contains(strings.ToLower(value), strings.ToLower(c.Desired)) {
			return strconv.Itoa(c.Value)
		}
	}
	return ""
}

func resolveBody(comparisons []Comparison, bodyType, modelName string) string {
	if modelName != "" {
		r := resolveComparison(comparisons, "bodies", modelName)
		if r != "" {
			return r
		}
	}
	if bodyType != "" {
		r := resolveComparison(comparisons, "bodies", bodyType)
		if r != "" {
			return r
		}
	}
	return ""
}

func extractGeneral(general []autocrm.GeneralField, name string) string {
	for _, g := range general {
		if g.Name == name {
			return fmt.Sprintf("%v", g.Value)
		}
	}
	return ""
}

func extractSpec(specs []autocrm.SpecField, index int) string {
	if index < len(specs) {
		return fmt.Sprintf("%v", specs[index].Value)
	}
	return ""
}

func extractSpecByName(specs []autocrm.SpecField, name string) string {
	for _, s := range specs {
		if strings.EqualFold(strings.TrimSpace(s.Name), name) {
			return fmt.Sprintf("%v", s.Value)
		}
	}
	return ""
}

func parseIntField(general []autocrm.GeneralField, index int) int {
	if index >= len(general) {
		return 0
	}
	v, _ := strconv.Atoi(fmt.Sprintf("%v", general[index].Value))
	return v
}

var engineRegex = regexp.MustCompile(`([\d,]+)\s*\((\d+)\s*л\.с\.\)`)

func parseEngine(val string) (volume int, power int) {
	matches := engineRegex.FindStringSubmatch(val)
	if len(matches) < 3 {
		return 0, 0
	}
	v, _ := strconv.ParseFloat(strings.Replace(matches[1], ",", ".", 1), 64)
	volume = int(math.Round(v * 1000))
	p, _ := strconv.Atoi(matches[2])
	power = p
	return
}

func parseDate(date string) int64 {
	if date == "" {
		return 0
	}
	t, err := time.Parse("2006-01-02 15:04:05", date)
	if err != nil {
		t, err = time.Parse("2006-01-02", date)
		if err != nil {
			return 0
		}
	}
	return t.Unix()
}

func generateBrandAlias(name string) string {
	name = strings.TrimSpace(name)
	switch name {
	case "ГАЗ":
		return "gaz"
	case "ЗАЗ":
		return "zaz"
	case "УАЗ":
		return "uaz"
	case "ТагАЗ":
		return "tagaz"
	case "Москвич":
		return "moskvich"
	case "Амберавто":
		return "amberauto"
	case "LADA (ВАЗ)":
		return "lada"
	}

	name = strings.NewReplacer("+", "-plus", " ", "-", "_", "-", "/", "-", "\\", "-", "(", "-", ")", "-").Replace(name)

	var result strings.Builder
	for _, r := range name {
		if unicode.IsLetter(r) || unicode.IsDigit(r) || r == '-' {
			result.WriteRune(r)
		}
	}
	alias := result.String()
	alias = strings.ToLower(alias)
	alias = strings.NewReplacer("--", "-").Replace(alias)
	return strings.Trim(alias, "-")
}

var (
	reModelDup          = regexp.MustCompile(`^(.*?)\s*[/|(]\s*(.*?)[ )]*$`)
	reModelGen          = regexp.MustCompile(`(\d+)\s*(?:поколение|пок|генерация|gen)`)
	reModelNewWord      = regexp.MustCompile(`(?:^|[\s\[\(])(?:новый|новая|новое|новые|new)(?:$|[\s\]\)])`)
	reModelRestyling    = regexp.MustCompile(`рестайлинг|рестайл`)
	reModelNonAlnum     = regexp.MustCompile(`[^a-z0-9]+`)
	reModelLetterDigit  = regexp.MustCompile(`([a-z])-(\d+)`)
	reModelDigitLetter  = regexp.MustCompile(`(\d+)-([a-z])([^a-z]|$)`)
	phoneticTranslitRep = strings.NewReplacer(
		"эй", "a", "ай", "a", "би", "b", "си", "c", "це", "c", "ди", "d",
		"эф", "f", "джи", "g", "эйч", "h", "джей", "j", "кей", "k", "ка", "k",
		"эль", "l", "эм", "m", "эн", "n", "пи", "p", "ку", "q", "кью", "q",
		"эр", "r", "эс", "s", "ти", "t", "ви", "v", "дабл", "w", "икс", "x",
		"игрек", "y", "уай", "y", "зет", "z", "зед", "z",
		"а", "a", "б", "b", "в", "v", "г", "g", "д", "d", "е", "e", "ё", "yo",
		"ж", "zh", "з", "z", "и", "i", "й", "y", "к", "k", "л", "l", "м", "m",
		"н", "n", "о", "o", "п", "p", "р", "r", "с", "s", "т", "t", "у", "u",
		"ф", "f", "х", "kh", "ц", "ts", "ч", "ch", "ш", "sh", "щ", "shch",
		"ы", "y", "э", "e", "ю", "yu", "я", "ya", "ъ", "", "ь", "",
	)
	modelAliasReplacer = strings.NewReplacer(
		// Символы
		"+", "plus",
		"&", "and",
		".", "",
		// Длинные фразы и коммерческая/кузовная специфика (из Cis.php)
		"бортовая платформа с тентом", "flatbed-van",
		"с увеличенной крышей", "big-roof",
		"цельнометаллический", "cargo",
		"грузопассажирский", "cargo-passenger",
		"изотермический", "isothermal",
		"маршрутное такси", "taxi",
		"рефрижератор", "refrigerator",
		"универсал", "wagon",
		"пригород", "suburb",
		"евроборт", "euroboard",
		"минивэн", "minivan",
		"минивен", "minivan",
		"автобус", "bus",
		"турист", "tourist",
		"серия", "series",
		"шасси", "chassis",
		"фургон", "van",
		"бортовой", "board",
		"борт", "board",
		"3-дв.", "3-door",
		"3-дв", "3-door",
		"5-дв.", "5-door",
		"5-дв", "5-door",
		// Фонетические индексы
		"эй", "a", "ай", "a", "би", "b", "си", "c", "це", "c", "ди", "d",
		"эф", "f", "джи", "g", "эйч", "h", "джей", "j", "кей", "k", "ка", "k",
		"эль", "l", "эм", "m", "эн", "n", "пи", "p", "ку", "q", "кью", "q",
		"эр", "r", "эс", "s", "ти", "t", "ви", "v", "дабл", "w", "икс", "x",
		"игрек", "y", "уай", "y", "зет", "z", "зед", "z",
		// Стандартная транслитерация
		"а", "a", "б", "b", "в", "v", "г", "g", "д", "d", "е", "e", "ё", "yo",
		"ж", "zh", "з", "z", "и", "i", "й", "y", "к", "k", "л", "l", "м", "m",
		"н", "n", "о", "o", "п", "p", "р", "r", "с", "s", "т", "t", "у", "u",
		"ф", "f", "х", "kh", "ц", "ts", "ч", "ch", "ш", "sh", "щ", "shch",
		"ы", "y", "э", "e", "ю", "yu", "я", "ya", "ъ", "", "ь", "",
	)
)

func generateModelAlias(name, section string) string {
	text := strings.TrimSpace(name)

	// 1. Предварительная очистка дублей: "Икс 55 (X55)" или "БиДжей 60 (BJ60)"
	if m := reModelDup.FindStringSubmatch(text); len(m) == 3 {
		part1 := strings.TrimSpace(m[1])
		part2 := strings.TrimSpace(m[2])

		temp := phoneticTranslitRep.Replace(strings.ToLower(part1))
		clean1 := reModelNonAlnum.ReplaceAllString(temp, "")
		clean2 := reModelNonAlnum.ReplaceAllString(strings.ToLower(part2), "")
		if clean1 != "" && clean1 == clean2 {
			text = part1
		}
	}

	text = strings.ToLower(text)

	// 2. Обработка поколений (например, "3 поколение" -> gen3)
	generation := ""
	if gm := reModelGen.FindStringSubmatch(text); len(gm) == 2 {
		generation = "gen" + gm[1]
		text = strings.Replace(text, gm[0], "", 1)
	}

	// 3. Суффиксы состояния (выносятся в конец алиаса: new, restyling)
	var suffixes []string
	if reModelNewWord.MatchString(text) {
		text = reModelNewWord.ReplaceAllString(text, " ")
		suffixes = append(suffixes, "new")
	}
	if reModelRestyling.MatchString(text) {
		text = reModelRestyling.ReplaceAllString(text, " ")
		suffixes = append(suffixes, "restyling")
	}

	// 4. Словарь замен и транслитерация
	text = modelAliasReplacer.Replace(text)

	// 5. Очистка и схлопывание дефисов между буквами и цифрами
	text = reModelNonAlnum.ReplaceAllString(text, "-")
	text = strings.Trim(text, "-")
	text = reModelLetterDigit.ReplaceAllString(text, "$1$2")
	text = reModelDigitLetter.ReplaceAllString(text, "$1$2$3")

	// 6. Сборка итогового слага
	var parts []string
	if text != "" {
		parts = append(parts, text)
	}
	if generation != "" {
		parts = append(parts, generation)
	}
	for _, s := range suffixes {
		if s != "" {
			parts = append(parts, s)
		}
	}

	return strings.Join(parts, "-")
}

func transliterate(text string) string {
	mapping := map[rune]string{
		'А': "A", 'Б': "B", 'В': "V", 'Г': "G", 'Д': "D",
		'Е': "E", 'Ё': "Yo", 'Ж': "Zh", 'З': "Z", 'И': "I",
		'Й': "Y", 'К': "K", 'Л': "L", 'М': "M", 'Н': "N",
		'О': "O", 'П': "P", 'Р': "R", 'С': "S", 'Т': "T",
		'У': "U", 'Ф': "F", 'Х': "Kh", 'Ц': "Ts", 'Ч': "Ch",
		'Ш': "Sh", 'Щ': "Shch", 'Ъ': "", 'Ы': "Y", 'Ь': "",
		'Э': "E", 'Ю': "Yu", 'Я': "Ya",
		'а': "a", 'б': "b", 'в': "v", 'г': "g", 'д': "d",
		'е': "e", 'ё': "yo", 'ж': "zh", 'з': "z", 'и': "i",
		'й': "y", 'к': "k", 'л': "l", 'м': "m", 'н': "n",
		'о': "o", 'п': "p", 'р': "r", 'с': "s", 'т': "t",
		'у': "u", 'ф': "f", 'х': "kh", 'ц': "ts", 'ч': "ch",
		'ш': "sh", 'щ': "shch", 'ъ': "", 'ы': "y", 'ь': "",
		'э': "e", 'ю': "yu", 'я': "ya",
	}

	var result strings.Builder
	for _, r := range text {
		if s, ok := mapping[r]; ok {
			result.WriteString(s)
		} else if unicode.IsLetter(r) || unicode.IsDigit(r) || r == '-' || r == ' ' {
			result.WriteRune(r)
		}
	}
	return result.String()
}

func transliterateBrandToRu(text string) string {
	mapping := map[string]string{
		"Kia": "Киа", "Hyundai": "Хендэ", "Lada": "Лада",
		"Renault": "Рено", "Nissan": "Ниссан", "Toyota": "Тойота",
		"Volkswagen": "Фольксваген", "Skoda": "Шкода", "Ford": "Форд",
		"Chevrolet": "Шевроле", "BMW": "БМВ", "Mercedes-Benz": "Мерседес-Бенц",
		"Audi": "Ауди", "Mitsubishi": "Митсубиси", "Mazda": "Мазда",
		"Lexus": "Лексус", "Honda": "Хонда", "Suzuki": "Сузуки",
		"Subaru": "Субару", "Peugeot": "Пежо", "Citroen": "Ситроен",
		"Opel": "Опель", "Volvo": "Вольво", "Land Rover": "Ленд Ровер",
		"Jaguar": "Ягуар", "Mini": "Мини", "Porsche": "Порше",
		"Chery": "Чери", "Geely": "Джили", "Haval": "Хавал",
		"Changan": "Чанган", "Jetour": "Джетур", "Omoda": "Омода",
		"Exeed": "Эксид", "Lixiang": "Лисян", "Zeekr": "Зикр",
		"BYD": "БИД", "Voyah": "Воях", "Xcite": "Иксит",
		"Nordcross":             "Нордкросс",
		"Nordcross (Lynk & Co)": "Нордкросс",
		"TENET":                 "Тенет",
		"TENET+":                "Тенет+",
	}
	if v, ok := mapping[text]; ok {
		return v
	}
	return text
}

func contains(slice []int, val int) bool {
	for _, s := range slice {
		if s == val {
			return true
		}
	}
	return false
}

func (s *Service) StartBackgroundRefresher() {
	log.Println("CIS background detail refresher started")
	ticker := time.NewTicker(15 * time.Second)
	for range ticker.C {
		if s.isBlocked() {
			continue
		}
		prodTable := s.apiTable()

		var oldest struct {
			ExtID  int `db:"ext_id"`
			TypeID int `db:"type_id"`
		}
		// Выбираем самый давно обновленный по synced_at автомобиль из prodTable
		err := s.db.Get(&oldest, fmt.Sprintf("SELECT ext_id, type_id FROM %s ORDER BY synced_at ASC LIMIT 1", prodTable))
		if err != nil {
			continue
		}

		log.Printf("Background sync vehicle detail: ext_id=%d type_id=%d", oldest.ExtID, oldest.TypeID)
		_, _, _, _, err = s.SyncVehicleDetail(oldest.ExtID, oldest.TypeID, prodTable)
		if err != nil {
			log.Printf("Background sync vehicle detail error for %d: %v", oldest.ExtID, err)
			if strings.Contains(err.Error(), "status 403") || strings.Contains(err.Error(), "forbidden") {
				log.Println("DDoS-Guard block detected on refresher. Initiating cooldown...")
				s.setBlock(3 * time.Minute)
			}
		}
		
		// Обновляем synced_at в любом случае, чтобы не зацикливаться на одном авто
		s.db.Exec(fmt.Sprintf("UPDATE %s SET synced_at = CURRENT_TIMESTAMP WHERE ext_id = ?", prodTable), oldest.ExtID)
	}
}

func (s *Service) isBlocked() bool {
	s.blockedUntilMu.RLock()
	defer s.blockedUntilMu.RUnlock()
	return time.Now().Before(s.blockedUntil)
}

func (s *Service) setBlock(duration time.Duration) {
	s.blockedUntilMu.Lock()
	defer s.blockedUntilMu.Unlock()
	s.blockedUntil = time.Now().Add(duration)
}

func (s *Service) EnqueuePriorityDetail(extID, typeID int) {
	s.priorityMu.Lock()
	defer s.priorityMu.Unlock()
	if s.priorityInQueue[extID] {
		return
	}
	select {
	case s.priorityDetailCh <- priorityReq{ExtID: extID, TypeID: typeID}:
		s.priorityInQueue[extID] = true
	default:
		// Queue full, drop
	}
}

func (s *Service) startPriorityWorker() {
	go func() {
		for req := range s.priorityDetailCh {
			if s.isBlocked() {
				time.Sleep(10 * time.Second)
			}
			prodTable := s.apiTable()
			cronTable := s.vehicleTable()

			log.Printf("priority detail sync: ext_id=%d type_id=%d", req.ExtID, req.TypeID)

			raw, err := s.crm.GetVehicleDetail(req.ExtID)
			if err != nil {
				log.Printf("priority detail fetch error (ext_id=%d): %v", req.ExtID, err)
			} else {
				canSave := true
				if raw.Status == nil || (raw.Status.ID != statusInStock && raw.Status.ID != statusOnWay) {
					canSave = false
				}
				if req.TypeID == 2 {
					if req.ExtID == 1314264 || raw.Dealership == nil || !allowedUsedDealerships[raw.Dealership.ID] {
						canSave = false
					}
				} else if req.TypeID == 1 {
					if raw.Dealership != nil && raw.Dealership.ID == 1514 {
						canSave = false
					}
				}

				if canSave {
					if prodTable != "" {
						_, alert, _, err := s.saveVehicle(raw, req.TypeID, prodTable)
						if err != nil {
							log.Printf("priority detail sync error (prod): %v", err)
						}
						if alert != nil {
							log.Printf("priority detail alert: %s %s %s", alert.Brand, alert.Model, alert.Equipment)
						}
					}
					if cronTable != "" && cronTable != prodTable {
						_, _, _, err := s.saveVehicle(raw, req.TypeID, cronTable)
						if err != nil {
							log.Printf("priority detail sync error (cron): %v", err)
						}
					}
				}
			}

			s.priorityMu.Lock()
			delete(s.priorityInQueue, req.ExtID)
			s.priorityMu.Unlock()

			time.Sleep(600 * time.Millisecond)
		}
	}()
}

// InitSearchLogger starts the async search telemetry logger.
func (s *Service) InitSearchLogger(env string) {
	s.searchLogger = NewSearchLogger(s.db, env)
}

// ShutdownSearchLogger flushes and stops the search telemetry logger.
func (s *Service) ShutdownSearchLogger() {
	if s.searchLogger != nil {
		s.searchLogger.Shutdown()
	}
}

// InitDecisionModel loads the local ONNX int8 search decision model when mode is shadow.
func (s *Service) InitDecisionModel(mode, dir string) error {
	s.decisionMode = mode
	if (mode != "shadow" && mode != "fallback") || dir == "" {
		return nil
	}
	dm, err := NewDecisionModel(dir)
	if err != nil {
		s.decisionMode = "off"
		return err
	}
	s.decisionModel = dm
	log.Printf("cis: search decision model loaded (mode=%s, dir=%s, classes=%d)", mode, dir, len(dm.labels))
	return nil
}

// ShutdownDecisionModel releases ONNX Runtime sessions cleanly.
func (s *Service) ShutdownDecisionModel() {
	if s.decisionModel != nil {
		s.decisionModel.Close()
	}
}

package widgets

import (
	"database/sql"
	"errors"

	"github.com/jmoiron/sqlx"
)

// Store описывает доступ к данным Виджетов 3.0 в БД
type Store interface {
	ValidateUserToken(token string) (bool, error)
	FindLandByURL(rawURL string) (*Land, error)
	GetActiveLandDCs(landID int) ([]LandDC, error)
	GetSiteByID(siteID int) (*Site, error)
	FindSiteByURL(urls ...string) (*Site, error)
	FindShowroomSiteID(hostLink string) (int, error)
	GetSettingsBySiteID(siteID int) (*WidgetSettings, error)
	IsShutdown(siteID int, nowUnix int64) (bool, error)
	FindWidgetByURL(siteID, typeID int, targetURL string) (*Widget, error)
	FindLatestWidgetByType(siteID, typeID int) (*Widget, error)
	GetWidgetByID(id int) (*Widget, error)
	IsWidgetBoundToURL(widgetID int, targetURL string) (bool, error)
}

// SQLStore реализация Store поверх sqlx.DB
type SQLStore struct {
	db *sqlx.DB
}

func NewSQLStore(db *sqlx.DB) *SQLStore {
	return &SQLStore{db: db}
}

func (s *SQLStore) ValidateUserToken(token string) (bool, error) {
	if s.db == nil || token == "" {
		return false, nil
	}
	var count int
	err := s.db.Get(&count, "SELECT COUNT(*) FROM yapps_users WHERE public_key = ?", token)
	if err != nil {
		return false, err
	}
	return count > 0, nil
}

func (s *SQLStore) FindLandByURL(rawURL string) (*Land, error) {
	if s.db == nil || rawURL == "" {
		return nil, nil
	}
	var land Land
	err := s.db.Get(&land, `
		SELECT id,
			COALESCE(url, '') AS url,
			site_id,
			COALESCE(ru_name, '') AS ru_name,
			COALESCE(yandex_id, '') AS yandex_id,
			COALESCE(calltouch_id, '') AS calltouch_id,
			COALESCE(recipients, '') AS recipients,
			COALESCE(cis_link, '') AS cis_link,
			COALESCE(use_cb, 0) AS use_cb,
			COALESCE(use_lg, 0) AS use_lg,
			COALESCE(use_nv, 0) AS use_nv,
			COALESCE(use_av, 0) AS use_av
		FROM yapps_app_lands
		WHERE url = ?
		LIMIT 1`, rawURL)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &land, nil
}

func (s *SQLStore) GetActiveLandDCs(landID int) ([]LandDC, error) {
	if s.db == nil || landID <= 0 {
		return nil, nil
	}
	var dcs []LandDC
	err := s.db.Select(&dcs, `
		SELECT DISTINCT d.id,
			COALESCE(d.ru_name, '') AS ru_name,
			COALESCE(d.coords_lat, '') AS coords_lat,
			COALESCE(d.coords_lon, '') AS coords_lon,
			COALESCE(d.cis_link, '') AS cis_link,
			COALESCE(d.recipients, '') AS recipients
		FROM yapps_app_lands_dcs ld
		INNER JOIN yapps_dcs d ON d.id = ld.dc_id
		WHERE ld.land_id = ? AND d.hidden = 0
		ORDER BY d.sort ASC, d.id ASC`, landID)
	if err != nil {
		return nil, err
	}
	return dcs, nil
}

func (s *SQLStore) GetSiteByID(siteID int) (*Site, error) {
	if s.db == nil || siteID <= 0 {
		return nil, nil
	}
	var site Site
	err := s.db.Get(&site, `
		SELECT id,
			COALESCE(url, '') AS url,
			COALESCE(ru_name, '') AS ru_name,
			COALESCE(yandex_id, '') AS yandex_id,
			COALESCE(calltouch_id, '') AS calltouch_id,
			COALESCE(calltouch_sess, '') AS calltouch_sess
		FROM yapps_sites
		WHERE id = ?
		LIMIT 1`, siteID)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &site, nil
}

func (s *SQLStore) FindSiteByURL(urls ...string) (*Site, error) {
	if s.db == nil || len(urls) == 0 {
		return nil, nil
	}
	q, args, err := sqlx.In(`
		SELECT id,
			COALESCE(url, '') AS url,
			COALESCE(ru_name, '') AS ru_name,
			COALESCE(yandex_id, '') AS yandex_id,
			COALESCE(calltouch_id, '') AS calltouch_id,
			COALESCE(calltouch_sess, '') AS calltouch_sess
		FROM yapps_sites
		WHERE url IN (?)
		LIMIT 1`, urls)
	if err != nil {
		return nil, err
	}
	var site Site
	err = s.db.Get(&site, s.db.Rebind(q), args...)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &site, nil
}

func (s *SQLStore) FindShowroomSiteID(hostLink string) (int, error) {
	if s.db == nil || hostLink == "" {
		return 0, nil
	}
	var siteID int
	err := s.db.Get(&siteID, "SELECT site_id FROM yapps_showrooms WHERE url = ? LIMIT 1", hostLink)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, nil
	}
	return siteID, err
}

func (s *SQLStore) GetSettingsBySiteID(siteID int) (*WidgetSettings, error) {
	if s.db == nil || siteID <= 0 {
		return nil, nil
	}
	var st WidgetSettings
	err := s.db.Get(&st, "SELECT * FROM yapps_app_widgets_v3_settings WHERE site_id = ? LIMIT 1", siteID)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &st, nil
}

func (s *SQLStore) IsShutdown(siteID int, nowUnix int64) (bool, error) {
	if s.db == nil || siteID <= 0 {
		return false, nil
	}
	var count int
	err := s.db.Get(&count, "SELECT COUNT(*) FROM yapps_app_widgets_shutdowns WHERE site_id = ? AND start <= ? AND end >= ?", siteID, nowUnix, nowUnix)
	if err != nil {
		return false, err
	}
	return count > 0, nil
}

func (s *SQLStore) FindWidgetByURL(siteID, typeID int, targetURL string) (*Widget, error) {
	if s.db == nil || siteID <= 0 || targetURL == "" {
		return nil, nil
	}
	var w Widget
	err := s.db.Get(&w, `
		SELECT w.id, COALESCE(w.type_id, 0) AS type_id, COALESCE(w.site_id, 0) AS site_id, COALESCE(w.active, 0) AS active, COALESCE(w.public_key, "") AS public_key, COALESCE(w.cb_title, "") AS cb_title, COALESCE(w.cb_text, "") AS cb_text, COALESCE(w.cb_button_text, "") AS cb_button_text, COALESCE(w.cb_image_back, "") AS cb_image_back, COALESCE(w.cb_image_front, "") AS cb_image_front, COALESCE(w.term_personal, "") AS term_personal, COALESCE(w.term_politic, "") AS term_politic, COALESCE(w.lg_title, "") AS lg_title, COALESCE(w.lg_subtitle, "") AS lg_subtitle, COALESCE(w.lg_text, "") AS lg_text, COALESCE(w.lg_button_text, "") AS lg_button_text, COALESCE(w.lg_marking, "") AS lg_marking, COALESCE(w.lg_image_back, "") AS lg_image_back, COALESCE(w.lg_image_front, "") AS lg_image_front, COALESCE(w.lg_timer_use, 0) AS lg_timer_use, COALESCE(w.lg_timer, 0) AS lg_timer
		FROM yapps_app_widgets_v3 w
		INNER JOIN yapps_app_widgets_v3_urls u ON u.widget_id = w.id
		WHERE w.site_id = ? AND w.active = 1 AND w.type_id = ? AND u.value = ?
		ORDER BY w.id DESC
		LIMIT 1`, siteID, typeID, targetURL)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	s.loadWidgetDetails(&w)
	return &w, nil
}

func (s *SQLStore) FindLatestWidgetByType(siteID, typeID int) (*Widget, error) {
	if s.db == nil || siteID <= 0 {
		return nil, nil
	}
	var w Widget
	err := s.db.Get(&w, `
		SELECT id, COALESCE(type_id, 0) AS type_id, COALESCE(site_id, 0) AS site_id, COALESCE(active, 0) AS active, COALESCE(public_key, "") AS public_key, COALESCE(cb_title, "") AS cb_title, COALESCE(cb_text, "") AS cb_text, COALESCE(cb_button_text, "") AS cb_button_text, COALESCE(cb_image_back, "") AS cb_image_back, COALESCE(cb_image_front, "") AS cb_image_front, COALESCE(term_personal, "") AS term_personal, COALESCE(term_politic, "") AS term_politic, COALESCE(lg_title, "") AS lg_title, COALESCE(lg_subtitle, "") AS lg_subtitle, COALESCE(lg_text, "") AS lg_text, COALESCE(lg_button_text, "") AS lg_button_text, COALESCE(lg_marking, "") AS lg_marking, COALESCE(lg_image_back, "") AS lg_image_back, COALESCE(lg_image_front, "") AS lg_image_front, COALESCE(lg_timer_use, 0) AS lg_timer_use, COALESCE(lg_timer, 0) AS lg_timer
		FROM yapps_app_widgets_v3
		WHERE site_id = ? AND active = 1 AND type_id = ?
		ORDER BY id DESC
		LIMIT 1`, siteID, typeID)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	s.loadWidgetDetails(&w)
	return &w, nil
}

func (s *SQLStore) GetWidgetByID(id int) (*Widget, error) {
	if s.db == nil || id <= 0 {
		return nil, nil
	}
	var w Widget
	err := s.db.Get(&w, "SELECT * FROM yapps_app_widgets_v3 WHERE id = ? LIMIT 1", id)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	s.loadWidgetDetails(&w)
	return &w, nil
}

func (s *SQLStore) IsWidgetBoundToURL(widgetID int, targetURL string) (bool, error) {
	if s.db == nil || widgetID <= 0 || targetURL == "" {
		return false, nil
	}
	var count int
	err := s.db.Get(&count, "SELECT COUNT(*) FROM yapps_app_widgets_v3_urls WHERE widget_id = ? AND value = ?", widgetID, targetURL)
	if err != nil {
		return false, err
	}
	return count > 0, nil
}

func (s *SQLStore) loadWidgetDetails(w *Widget) {
	if w == nil || s.db == nil {
		return
	}
	_ = s.db.Select(&w.Recipients, "SELECT recipient FROM yapps_app_widgets_v3_recipients WHERE widget_id = ?", w.ID)
	_ = s.db.Select(&w.URL, "SELECT value FROM yapps_app_widgets_v3_urls WHERE widget_id = ?", w.ID)
}

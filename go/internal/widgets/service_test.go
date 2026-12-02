package widgets

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

type mockStore struct {
	userTokens   map[string]bool
	lands        map[string]*Land
	landDCs      map[int][]LandDC
	sitesByID    map[int]*Site
	sitesByURL   map[string]*Site
	showrooms    map[string]int
	settings     map[int]*WidgetSettings
	shutdowns    map[int]bool
	widgetsByURL map[string]*Widget // key: "siteID:typeID:url"
	latestWidget map[string]*Widget // key: "siteID:typeID"
	widgetsByID  map[int]*Widget
	boundURLs    map[string]bool // key: "widgetID:url"
}

func newMockStore() *mockStore {
	return &mockStore{
		userTokens:   make(map[string]bool),
		lands:        make(map[string]*Land),
		landDCs:      make(map[int][]LandDC),
		sitesByID:    make(map[int]*Site),
		sitesByURL:   make(map[string]*Site),
		showrooms:    make(map[string]int),
		settings:     make(map[int]*WidgetSettings),
		shutdowns:    make(map[int]bool),
		widgetsByURL: make(map[string]*Widget),
		latestWidget: make(map[string]*Widget),
		widgetsByID:  make(map[int]*Widget),
		boundURLs:    make(map[string]bool),
	}
}

func (m *mockStore) ValidateUserToken(token string) (bool, error) {
	return m.userTokens[token], nil
}

func (m *mockStore) FindLandByURL(rawURL string) (*Land, error) {
	return m.lands[rawURL], nil
}

func (m *mockStore) GetActiveLandDCs(landID int) ([]LandDC, error) {
	return m.landDCs[landID], nil
}

func (m *mockStore) GetSiteByID(siteID int) (*Site, error) {
	return m.sitesByID[siteID], nil
}

func (m *mockStore) FindSiteByURL(urls ...string) (*Site, error) {
	for _, u := range urls {
		if s, ok := m.sitesByURL[u]; ok {
			return s, nil
		}
	}
	return nil, nil
}

func (m *mockStore) FindShowroomSiteID(hostLink string) (int, error) {
	return m.showrooms[hostLink], nil
}

func (m *mockStore) GetSettingsBySiteID(siteID int) (*WidgetSettings, error) {
	return m.settings[siteID], nil
}

func (m *mockStore) IsShutdown(siteID int, _ int64) (bool, error) {
	return m.shutdowns[siteID], nil
}

func (m *mockStore) FindWidgetByURL(siteID, typeID int, targetURL string) (*Widget, error) {
	key := widgetURLKey(siteID, typeID, targetURL)
	return m.widgetsByURL[key], nil
}

func (m *mockStore) FindLatestWidgetByType(siteID, typeID int) (*Widget, error) {
	key := widgetTypeKey(siteID, typeID)
	return m.latestWidget[key], nil
}

func (m *mockStore) GetWidgetByID(id int) (*Widget, error) {
	return m.widgetsByID[id], nil
}

func (m *mockStore) IsWidgetBoundToURL(widgetID int, targetURL string) (bool, error) {
	return m.boundURLs[boundKey(widgetID, targetURL)], nil
}

func widgetURLKey(siteID, typeID int, targetURL string) string {
	return strings.Join([]string{itoa(siteID), itoa(typeID), targetURL}, ":")
}

func widgetTypeKey(siteID, typeID int) string {
	return itoa(siteID) + ":" + itoa(typeID)
}

func boundKey(widgetID int, targetURL string) string {
	return itoa(widgetID) + ":" + targetURL
}

func itoa(v int) string {
	return string(rune('0'+v/10)) + string(rune('0'+v%10))
}

func setupTempTemplates(t *testing.T) string {
	t.Helper()
	root := t.TempDir()

	dirs := []string{
		filepath.Join(root, "core", "YApps", "css"),
		filepath.Join(root, "core", "YApps", "js"),
		filepath.Join(root, "core", "YApps", "html", "Widgets3", "Buttons"),
		filepath.Join(root, "core", "YApps", "html", "Widgets3", "Widgets"),
		filepath.Join(root, "pub", "libs", "jquery", "3.7.1"),
		filepath.Join(root, "pub", "libs", "jquery-cookie", "1.4.1"),
	}
	for _, d := range dirs {
		if err := os.MkdirAll(d, 0755); err != nil {
			t.Fatalf("mkdir %s: %v", d, err)
		}
	}

	write := func(rel, content string) {
		if err := os.WriteFile(filepath.Join(root, rel), []byte(content), 0644); err != nil {
			t.Fatalf("write %s: %v", rel, err)
		}
	}

	write("core/YApps/css/Widgets3.css", ".w{color:%% COLOR_BUTTON_TEXT %%;margin-bottom:%% MARGIN_BOTTOM %%;margin-right:%% MARGIN_RIGHT %%;}")
	write("core/YApps/html/Widgets3.html", "<div id=\"w\">%% BUTTON_CB %%%% BUTTON_LG %%%% BUTTON_NV %%%% BUTTON_CIS %%%% WIDGET_CB %%%% WIDGET_LG %%</div>")
	write("core/YApps/html/Widgets3/Buttons/CB.html", "[BTN_CB:%% CLUE %%]")
	write("core/YApps/html/Widgets3/Buttons/LG.html", "[BTN_LG:%% CLUE %%]")
	write("core/YApps/html/Widgets3/Buttons/NV.html", "[BTN_NV:%% COORDS_LAT %%,%% COORDS_LON %%]")
	write("core/YApps/html/Widgets3/Buttons/CIS.html", "[BTN_CIS:%% CIS_LINK %%]")
	write("core/YApps/html/Widgets3/CB.html", "[CB:id=%% WIDGET_ID %%,back=%% WIDGET_IMAGE_BACK %%,checked=%% WIDGET_TERM_CHECKED %%,hours=%% WIDGET_HOUR_OPTIONS %%]")
	write("core/YApps/html/Widgets3/LG.html", "[LG:id=%% WIDGET_ID %%,marking=%% WIDGET_MARKING %%,checked=%% WIDGET_TERM_CHECKED %%,timer=%% WIDGET_TIMER %%]")
	write("core/YApps/html/Widgets3/Widgets/Timer.html", "[TIMER:%% D %%d %% H %%h]")
	write("core/YApps/js/Widgets3.js", `var cfg={css:%% CSS %%,html:%% HTML %%,api:"%% API_URL %%",ya:"%% YA_ID %%",ct:"%% CT_ID %%",cts:"%% CT_S %%",cb:"%% CB %%",lg:"%% LG %%",term:"%% TERM_CHECKED %%"};`)
	write("pub/libs/jquery/3.7.1/jquery.min.js", "/*jquery*/")
	write("pub/libs/jquery-cookie/1.4.1/jquery.cookie.min.js", "/*cookie*/")

	return root
}

func TestGetScript_LandingContextNVAndCISAndAnalytics(t *testing.T) {
	root := setupTempTemplates(t)
	st := newMockStore()

	st.sitesByID[1] = &Site{
		ID:            1,
		URL:           "https://yug-avto.ru/",
		RuName:        "Юг-Авто",
		YandexID:      "site-ya",
		CalltouchID:   "site-ct",
		CalltouchSess: "site-sess",
	}
	st.sitesByURL["https://yug-avto.ru/"] = st.sitesByID[1]
	st.settings[1] = &WidgetSettings{
		SiteID:      1,
		Active:      1,
		UseLibs:     0,
		TermChecked: 1,
		CISLink:     "https://site-cis/",
	}
	st.lands["https://promo.yug-avto.ru/krasnodar/"] = &Land{
		ID:          10,
		URL:         "https://promo.yug-avto.ru/krasnodar/",
		SiteID:      1,
		RuName:      "Промо Краснодар",
		YandexID:    "land-ya",
		CalltouchID: "land-ct",
		UseNV:       1,
		UseAV:       1,
	}
	st.landDCs[10] = []LandDC{
		{ID: 5, RuName: "ДЦ 1", CoordsLat: "45.01", CoordsLon: "38.97", CISLink: "https://dc-cis/"},
	}

	svc := NewServiceWithStore(st, root, "tok")
	svc.now = func() time.Time {
		return time.Date(2026, 5, 10, 10, 0, 0, 0, moscowLoc)
	}

	script, err := svc.GetScript("https://promo.yug-avto.ru/krasnodar/?utm=1", "https://atest.yug-avto.ru/api/v1/widgets/stat?token=tok")
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if !strings.HasPrefix(script, "/*cookie*/") {
		t.Fatalf("expected jquery.cookie.min.js even when UseLibs=0, got: %s", script)
	}
	if strings.Contains(script, "/*jquery*/") {
		t.Fatalf("did not expect jquery.min.js when UseLibs=0")
	}
	if !strings.Contains(script, `ya:"land-ya"`) {
		t.Fatalf("expected land yandex_id override, got: %s", script)
	}
	if !strings.Contains(script, `ct:"land-ct",cts:""`) {
		t.Fatalf("expected calltouch_id override and calltouch_sess reset, got: %s", script)
	}
	if !strings.Contains(script, `api:"https://atest.yug-avto.ru/api/v1/widgets/stat?token=tok"`) {
		t.Fatalf("expected dynamic api url, got: %s", script)
	}
	if !strings.Contains(script, `term:true`) {
		t.Fatalf("expected term:true, got: %s", script)
	}
	if !strings.Contains(script, "[BTN_NV:45.01,38.97]") {
		t.Fatalf("expected NV button for single DC, got: %s", script)
	}
	if !strings.Contains(script, "[BTN_CIS:https://dc-cis/]") {
		t.Fatalf("expected CIS fallback to DC cis_link, got: %s", script)
	}
	if !strings.Contains(script, "#222222") || !strings.Contains(script, "90px") || !strings.Contains(script, "60px") {
		t.Fatalf("expected PHP default colors and margins in CSS, got: %s", script)
	}

	// Если на лендинге >1 ДЦ, NV должен скрываться; если и AV выключен -> пустой ответ ""
	st.landDCs[10] = append(st.landDCs[10], LandDC{ID: 6, CoordsLat: "45.02", CoordsLon: "38.98"})
	svc.bundleCache.Clear()
	script2, err := svc.GetScript("https://promo.yug-avto.ru/krasnodar/", "https://atest.yug-avto.ru/api/v1/widgets/stat?token=tok")
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if strings.Contains(script2, "[BTN_NV:") {
		t.Fatalf("NV must be hidden when len(landDCs) > 1")
	}
	if !strings.Contains(script2, "[BTN_CIS:https://site-cis/]") {
		t.Fatalf("CIS must fallback to settings.cis_link when len(landDCs) > 1")
	}
}

func TestGetScript_DynamicTimeShutdownAndLGTimerNotFrozenByCache(t *testing.T) {
	root := setupTempTemplates(t)
	st := newMockStore()

	st.sitesByID[2] = &Site{ID: 2, URL: "https://site.ru/", RuName: "Site"}
	st.sitesByURL["https://site.ru/"] = st.sitesByID[2]
	st.settings[2] = &WidgetSettings{SiteID: 2, Active: 1, UseCB: 1, UseLG: 1}
	st.widgetsByURL[widgetURLKey(2, 1, "/")] = &Widget{ID: 1, SiteID: 2, TypeID: 1, Active: 1}

	baseTime := time.Date(2026, 5, 10, 9, 30, 0, 0, moscowLoc)
	st.widgetsByURL[widgetURLKey(2, 2, "/")] = &Widget{
		ID:         2,
		SiteID:     2,
		TypeID:     2,
		Active:     1,
		LGMarking:  "ООО Юг-Авто",
		LGTimerUse: 1,
		LGTimer:    baseTime.Add(12 * time.Hour).Unix(),
	}

	svc := NewServiceWithStore(st, root, "tok")
	curr := baseTime
	svc.now = func() time.Time { return curr }

	// 1. В 09:30 MSK оба виджета активны, формат часов %d (без ведущего нуля)
	s1, _ := svc.GetScript("https://site.ru/", "https://h/api/v1/widgets/stat?token=tok")
	if !strings.Contains(s1, "cb:true,lg:true") {
		t.Fatalf("expected both cb and lg true at 09:30 MSK, got: %s", s1)
	}
	if !strings.Contains(s1, "<option value='9' selected>9</option>") {
		t.Fatalf("expected %%d hour option format, got: %s", s1)
	}
	if !strings.Contains(s1, "Реклама. ООО Юг-Авто") {
		t.Fatalf("expected 'Реклама. ' prefix in marking, got: %s", s1)
	}
	if !strings.Contains(s1, defaultCBImageBack) {
		t.Fatalf("expected default CB image back URL, got: %s", s1)
	}

	// 2. В 20:01 MSK (кэш НЕ сбрасываем!) CB должен скрыться, а LG остаться
	curr = time.Date(2026, 5, 10, 20, 1, 0, 0, moscowLoc)
	s2, _ := svc.GetScript("https://site.ru/", "https://h/api/v1/widgets/stat?token=tok")
	if !strings.Contains(s2, "cb:false,lg:true") {
		t.Fatalf("expected cb:false after 20:00 MSK without cache clear, got: %s", s2)
	}

	// 3. Таймер LG истёк -> должны скрыться оба и вернуться пустая строка ""
	curr = baseTime.Add(13 * time.Hour)
	s3, _ := svc.GetScript("https://site.ru/", "https://h/api/v1/widgets/stat?token=tok")
	if s3 != "" {
		t.Fatalf("expected empty script when CB off-hours and LG timer expired, got: %s", s3)
	}

	// 4. Включаем shutdown в 10:00 MSK -> пустая строка ""
	curr = time.Date(2026, 5, 10, 10, 0, 0, 0, moscowLoc)
	st.shutdowns[2] = true
	s4, _ := svc.GetScript("https://site.ru/", "https://h/api/v1/widgets/stat?token=tok")
	if s4 != "" {
		t.Fatalf("expected empty script when shutdown active, got: %s", s4)
	}
}

func TestPushStat_RecipientsPriorityAndSubjectAndPhone(t *testing.T) {
	st := newMockStore()
	st.sitesByID[1] = &Site{ID: 1, URL: "https://yug-avto.ru/", RuName: "Юг-Авто"}
	st.lands["https://promo.yug-avto.ru/"] = &Land{
		ID:         10,
		URL:        "https://promo.yug-avto.ru/",
		SiteID:     1,
		RuName:     "Лендинг Chery",
		Recipients: "land@yug-avto.ru, extra@yug-avto.ru",
	}
	st.landDCs[10] = []LandDC{
		{ID: 1, RuName: "Краснодар", Recipients: "dc1@yug-avto.ru"},
	}
	st.widgetsByID[77] = &Widget{
		ID:         77,
		SiteID:     1,
		Recipients: []string{"personal@yug-avto.ru"},
	}

	svc := NewServiceWithStore(st, "", "tok")
	var gotSubj, gotBody string
	var gotRecs []string
	svc.mailSender = func(subject, body string, recipients []string) error {
		gotSubj = subject
		gotBody = body
		gotRecs = recipients
		return nil
	}

	// 1. Персональный виджет на лендинге (привязан в yapps_app_widgets_v3_urls)
	st.boundURLs[boundKey(77, "https://promo.yug-avto.ru/")] = true
	err := svc.PushStat(StatPayload{
		ID:              77,
		EventName:       "Обратный звонок",
		Source:          "https://promo.yug-avto.ru/page",
		SourceTitle:     "Акция",
		WidgetFormName:  "Иван",
		WidgetFormPhone: "9181234567",
		WidgetFormTime:  "now",
	}, "1.2.3.4")
	if err != nil {
		t.Fatalf("PushStat error: %v", err)
	}
	if gotSubj != "Лендинг: Лендинг Chery (Краснодар). Обратный звонок" {
		t.Fatalf("unexpected subject: %q", gotSubj)
	}
	if len(gotRecs) != 1 || gotRecs[0] != "personal@yug-avto.ru" {
		t.Fatalf("expected personal widget recipients, got: %v", gotRecs)
	}
	if !strings.Contains(gotBody, "+7 (918) 123-45-67") {
		t.Fatalf("expected normalized 10-digit phone in body, got: %s", gotBody)
	}

	// 2. Общий виджет -> приоритет land.recipients
	delete(st.boundURLs, boundKey(77, "https://promo.yug-avto.ru/"))
	_ = svc.PushStat(StatPayload{
		ID:              77,
		EventName:       "Заявка",
		Source:          "https://promo.yug-avto.ru/",
		WidgetFormPhone: "2551234",
	}, "1.2.3.4")
	if len(gotRecs) != 2 || gotRecs[0] != "land@yug-avto.ru" || gotRecs[1] != "extra@yug-avto.ru" {
		t.Fatalf("expected land recipients, got: %v", gotRecs)
	}
	if !strings.Contains(gotBody, "+7 (861) 255-12-34") {
		t.Fatalf("expected normalized 7-digit phone in body, got: %s", gotBody)
	}

	// 3. Fallback на callcenter@adv.yug-avto.ru
	_ = svc.PushStat(StatPayload{
		EventName:       "Тест",
		Source:          "https://unknown.ru/",
		WidgetFormPhone: "89991112233",
	}, "1.2.3.4")
	if len(gotRecs) != 1 || gotRecs[0] != "callcenter@adv.yug-avto.ru" {
		t.Fatalf("expected fallback recipient, got: %v", gotRecs)
	}
}

func TestJsonMarshalNoEscapeValidJS(t *testing.T) {
	raw := "<div class=\"a\">Привет & 'мир'</div>"
	encoded := jsonMarshalNoEscape(raw)
	var decoded string
	if err := json.Unmarshal([]byte(encoded), &decoded); err != nil {
		t.Fatalf("invalid json: %v (%s)", err, encoded)
	}
	if decoded != raw {
		t.Fatalf("roundtrip mismatch: %q != %q", decoded, raw)
	}
}

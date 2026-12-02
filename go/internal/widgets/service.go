package widgets

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"log"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/jmoiron/sqlx"
)

const (
	defaultFallbackRecipient = "callcenter@adv.yug-avto.ru"

	defaultColorButtonText      = "#222222"
	defaultColorButtonHoverText = "#222222"
	defaultMarginBottom         = "90px"
	defaultMarginRight          = "60px"

	defaultCBImageBack  = "https://apps.yug-avto.ru/upload/Widgets3/cb_back.svg"
	defaultCBImageFront = "https://apps.yug-avto.ru/upload/Widgets3/cb_front.png"
	defaultLGImageBack  = "https://apps.yug-avto.ru/upload/Widgets3/lg_back.svg"
	defaultLGImageFront = "https://apps.yug-avto.ru/upload/Widgets3/lg_front.png"

	defaultFormTimeout = "10"
	defaultCBTimeout   = "15"
	defaultLGTimeout1  = "30"
	defaultLGTimeout2  = "15"
)

var (
	moscowLoc  = mustLoadMoscow()
	emailRegex = regexp.MustCompile(`(?i)\b([a-z0-9._-]+@[a-z0-9.-]+)\b`)
)

func mustLoadMoscow() *time.Location {
	loc, err := time.LoadLocation("Europe/Moscow")
	if err != nil {
		return time.FixedZone("MSK", 3*60*60)
	}
	return loc
}

type cachedBundleData struct {
	site        *Site
	land        *Land
	landDCs     []LandDC
	settings    *WidgetSettings
	cbCandidate *Widget
	lgCandidate *Widget
}

type Service struct {
	store       Store
	tokenCache  *TTLCache[bool]
	bundleCache *TTLCache[*cachedBundleData]
	projectRoot string
	apiToken    string
	now         func() time.Time
	mailSender  func(subject, body string, recipients []string) error
}

func NewService(db *sqlx.DB, projectRoot string, apiToken string) *Service {
	return NewServiceWithStore(NewSQLStore(db), projectRoot, apiToken)
}

func NewServiceWithStore(store Store, projectRoot string, apiToken string) *Service {
	return &Service{
		store:       store,
		tokenCache:  NewTTLCache[bool](5 * time.Minute),
		bundleCache: NewTTLCache[*cachedBundleData](60 * time.Second),
		projectRoot: projectRoot,
		apiToken:    apiToken,
		now:         time.Now,
		mailSender:  sendMail,
	}
}

// ValidateUserToken проверяет токен по yapps_users.public_key с кэшированием
func (s *Service) ValidateUserToken(token string) bool {
	if token == "" || s.store == nil {
		return false
	}
	if ok, found := s.tokenCache.Get(token); found {
		return ok
	}
	ok, err := s.store.ValidateUserToken(token)
	if err != nil {
		return false
	}
	s.tokenCache.Set(token, ok)
	return ok
}

// GetScript генерирует бандл виджетов для запрошенного URL.
// apiURL должен указывать на endpoint статистики текущего хоста (например, https://host/api/v1/widgets/stat?token=...).
func (s *Service) GetScript(pageURL string, apiURL string) (string, error) {
	if pageURL == "" {
		return "", nil
	}
	if _, err := url.Parse(pageURL); err != nil {
		return "", fmt.Errorf("invalid page url: %w", err)
	}

	data, err := s.getOrLoadBundleData(pageURL)
	if err != nil {
		return "", err
	}
	if data == nil || data.settings == nil || data.settings.Active == 0 {
		return "", nil
	}

	st := data.settings
	land := data.land
	landDCs := data.landDCs

	// Гейт лендинга: должен быть включён хотя бы один из use_lg, use_cb, use_nv, use_av
	if land != nil && land.UseLG == 0 && land.UseCB == 0 && land.UseNV == 0 && land.UseAV == 0 {
		return "", nil
	}

	now := s.now()

	// Проверка временного отключения по графику (Shutdown) — не кэшируется
	if shutdown, err := s.store.IsShutdown(st.SiteID, now.Unix()); err == nil && shutdown {
		return "", nil
	}

	// Независимые флаги активности на лендинге vs сайте
	useCBFlag := st.UseCB != 0
	useLGFlag := st.UseLG != 0
	useNVFlag := st.UseNV != 0
	useCISFlag := st.UseCIS != 0
	if land != nil {
		useCBFlag = land.UseCB != 0
		useLGFlag = land.UseLG != 0
		useNVFlag = land.UseNV != 0
		useCISFlag = land.UseAV != 0
	}

	// 1. CB: только в рабочее время 08:00–20:00 Europe/Moscow
	var cbWidget *Widget
	if useCBFlag && isCBWorkTime(now) {
		cbWidget = data.cbCandidate
	}

	// 2. LG: проверка живого таймера lg_timer
	var lgWidget *Widget
	if useLGFlag && data.lgCandidate != nil {
		if data.lgCandidate.LGTimerUse == 0 || data.lgCandidate.LGTimer > now.Unix() {
			lgWidget = data.lgCandidate
		}
	}

	// 3. NV: на лендинге строго при len(landDCs) == 1 с координатами; на сайте — из settings
	nvLat, nvLon := "", ""
	if useNVFlag {
		if land != nil {
			if len(landDCs) == 1 {
				lat := strings.TrimSpace(landDCs[0].CoordsLat)
				lon := strings.TrimSpace(landDCs[0].CoordsLon)
				if lat != "" && lon != "" {
					nvLat, nvLon = lat, lon
				}
			}
		} else {
			lat := strings.TrimSpace(st.NVCoordsLat)
			lon := strings.TrimSpace(st.NVCoordsLon)
			if lat != "" && lon != "" {
				nvLat, nvLon = lat, lon
			}
		}
	}
	hasNV := nvLat != "" && nvLon != ""

	// 4. CIS: на лендинге цепочка land.cis_link -> landDCs[0].cis_link (если 1 ДЦ) -> settings.cis_link
	cisLink := ""
	if useCISFlag {
		if land != nil {
			cisLink = strings.TrimSpace(land.CISLink)
			if cisLink == "" && len(landDCs) == 1 {
				cisLink = strings.TrimSpace(landDCs[0].CISLink)
			}
			if cisLink == "" {
				cisLink = strings.TrimSpace(st.CISLink)
			}
		} else {
			cisLink = strings.TrimSpace(st.CISLink)
		}
	}
	hasCIS := cisLink != ""

	// Если ни одна из 4 кнопок не активна — возвращаем пустую строку
	if cbWidget == nil && lgWidget == nil && !hasNV && !hasCIS {
		return "", nil
	}

	// Копируем Site, чтобы переопределения лендинга не мутировали кэш
	var siteCopy Site
	if data.site != nil {
		siteCopy = *data.site
	}
	if land != nil {
		if land.CalltouchID != "" {
			if land.CalltouchID != siteCopy.CalltouchID {
				siteCopy.CalltouchSess = ""
			}
			siteCopy.CalltouchID = land.CalltouchID
			if land.CalltouchSess != "" {
				siteCopy.CalltouchSess = land.CalltouchSess
			}
		}
		if land.YandexID != "" {
			siteCopy.YandexID = land.YandexID
		}
	}

	if apiURL == "" {
		apiURL = "/api/v1/widgets/stat?token=" + url.QueryEscape(s.apiToken)
	}

	cssContent := s.buildCSS(st)
	htmlContent := s.buildHTML(st, cbWidget, lgWidget, nvLat, nvLon, cisLink, now)
	script := s.buildJS(st, &siteCopy, cbWidget, lgWidget, htmlContent, cssContent, apiURL)

	return script, nil
}

func (s *Service) getOrLoadBundleData(pageURL string) (*cachedBundleData, error) {
	if cached, ok := s.bundleCache.Get(pageURL); ok {
		return cached, nil
	}

	ctx, err := s.resolveLandingContext(pageURL)
	if err != nil {
		return nil, err
	}

	settings, site, err := s.resolveSettingsAndSite(pageURL, ctx.land)
	if err != nil {
		return nil, err
	}
	if settings == nil {
		data := &cachedBundleData{}
		s.bundleCache.Set(pageURL, data)
		return data, nil
	}

	isLand := ctx.land != nil
	cbCandidate := s.selectWidgetMatch(settings.SiteID, 1, pageURL, isLand)
	lgCandidate := s.selectWidgetMatch(settings.SiteID, 2, pageURL, isLand)

	data := &cachedBundleData{
		site:        site,
		land:        ctx.land,
		landDCs:     ctx.dcs,
		settings:    settings,
		cbCandidate: cbCandidate,
		lgCandidate: lgCandidate,
	}
	s.bundleCache.Set(pageURL, data)
	return data, nil
}

type landingContext struct {
	host string
	land *Land
	dcs  []LandDC
}

func (s *Service) resolveLandingContext(rawURL string) (*landingContext, error) {
	u, _ := url.Parse(rawURL)
	host := ""
	if u != nil {
		host = u.Host
	}

	var land *Land
	var err error
	if hostPath := parseHostPathLink(rawURL); hostPath != "" {
		land, err = s.store.FindLandByURL(hostPath)
		if err != nil {
			return nil, err
		}
	}
	if land == nil && host != "" {
		land, err = s.store.FindLandByURL("https://" + host + "/")
		if err != nil {
			return nil, err
		}
	}

	var dcs []LandDC
	if land != nil && land.ID > 0 {
		dcs, err = s.store.GetActiveLandDCs(land.ID)
		if err != nil {
			return nil, err
		}
	}

	return &landingContext{
		host: host,
		land: land,
		dcs:  dcs,
	}, nil
}

func (s *Service) resolveSettingsAndSite(pageURL string, land *Land) (*WidgetSettings, *Site, error) {
	var site *Site
	var err error

	if land != nil && land.SiteID > 0 {
		site, err = s.store.GetSiteByID(land.SiteID)
		if err != nil {
			return nil, nil, err
		}
		if site != nil && site.URL != "" {
			if siteByURL, err := s.store.FindSiteByURL(site.URL); err == nil && siteByURL != nil {
				site = siteByURL
			}
		}
	} else {
		hostLink := parseHostLink(pageURL)
		u, _ := url.Parse(pageURL)
		host := ""
		if u != nil {
			host = u.Host
		}
		candidates := make([]string, 0, 2)
		if hostLink != "" {
			candidates = append(candidates, hostLink)
		}
		if host != "" && host != hostLink {
			candidates = append(candidates, host)
		}
		if len(candidates) > 0 {
			site, err = s.store.FindSiteByURL(candidates...)
			if err != nil {
				return nil, nil, err
			}
		}
	}

	var settings *WidgetSettings
	if site != nil && site.ID > 0 {
		settings, err = s.store.GetSettingsBySiteID(site.ID)
		if err != nil {
			return nil, nil, err
		}
	}

	// Fallback через yapps_showrooms по parseHostLink
	if settings == nil {
		if hostLink := parseHostLink(pageURL); hostLink != "" {
			showroomSiteID, err := s.store.FindShowroomSiteID(hostLink)
			if err != nil {
				return nil, nil, err
			}
			if showroomSiteID > 0 {
				settings, err = s.store.GetSettingsBySiteID(showroomSiteID)
				if err != nil {
					return nil, nil, err
				}
				if site == nil {
					site, err = s.store.GetSiteByID(showroomSiteID)
					if err != nil {
						return nil, nil, err
					}
				}
			}
		}
	}

	return settings, site, nil
}

func (s *Service) selectWidgetMatch(siteID int, typeID int, pageURL string, isLand bool) *Widget {
	if siteID <= 0 {
		return nil
	}

	var parsedURL string
	if isLand {
		parsedURL = parseHostLink(pageURL)
	} else {
		parsedURL = parseWidgetURL(pageURL)
	}

	if parsedURL != "" {
		if w, err := s.store.FindWidgetByURL(siteID, typeID, parsedURL); err != nil { log.Printf("[widgets] FindWidgetByURL(%d,%d,%s) err: %v", siteID, typeID, parsedURL, err) } else if w != nil {
			return w
		}
	}

	if w, err := s.store.FindWidgetByURL(siteID, typeID, "/"); err != nil { log.Printf("[widgets] FindWidgetByURL(%d,%d,/) err: %v", siteID, typeID, err) } else if w != nil {
		return w
	}

	// Fallback без URL только для CB (type_id = 1)
	if typeID == 1 {
		if w, err := s.store.FindLatestWidgetByType(siteID, 1); err != nil { log.Printf("[widgets] FindLatestWidgetByType(%d,1) err: %v", siteID, err) } else if w != nil {
			return w
		}
	}

	return nil
}

func isCBWorkTime(now time.Time) bool {
	msk := now.In(moscowLoc)
	start := time.Date(msk.Year(), msk.Month(), msk.Day(), 8, 0, 0, 0, moscowLoc)
	end := time.Date(msk.Year(), msk.Month(), msk.Day(), 20, 0, 0, 0, moscowLoc)
	return !msk.Before(start) && !msk.After(end)
}

// PushStat обрабатывает отправку формы виджета (без серверного дублирования Calltouch)
func (s *Service) PushStat(p StatPayload, clientIP string) error {
	var widget *Widget
	if p.ID > 0 {
		widget, _ = s.store.GetWidgetByID(p.ID)
	}

	var ctx *landingContext
	if p.Source != "" {
		ctx, _ = s.resolveLandingContext(p.Source)
	}
	var land *Land
	var landDCs []LandDC
	if ctx != nil {
		land = ctx.land
		landDCs = ctx.dcs
	}

	var siteID int
	if widget != nil && widget.SiteID > 0 {
		siteID = widget.SiteID
	} else if land != nil && land.SiteID > 0 {
		siteID = land.SiteID
	}

	var siteName string
	if siteID > 0 {
		if site, err := s.store.GetSiteByID(siteID); err == nil && site != nil {
			siteName = site.RuName
		}
	}

	recipients := s.resolveRecipients(p.Source, widget, land, landDCs)

	var headerTitle string
	if land != nil {
		dcLabel := ""
		if len(landDCs) == 1 && landDCs[0].RuName != "" {
			dcLabel = " (" + landDCs[0].RuName + ")"
		}
		landName := land.RuName
		if landName == "" {
			landName = siteName
		}
		headerTitle = fmt.Sprintf("Лендинг: %s%s. %s", landName, dcLabel, p.EventName)
	} else {
		headerTitle = fmt.Sprintf("Сайт: %s. %s", siteName, p.EventName)
	}

	var body strings.Builder
	body.WriteString(fmt.Sprintf("<h3>%s</h3>", headerTitle))
	if p.WidgetFormName != "" {
		body.WriteString(fmt.Sprintf("Имя: %s<br />", p.WidgetFormName))
	}
	phoneFormatted := formatPhoneOut(p.WidgetFormPhone)
	body.WriteString(fmt.Sprintf("Телефон: %s<br />", phoneFormatted))
	if p.WidgetFormTime != "" {
		timeStr := "Сейчас"
		if p.WidgetFormTime != "now" {
			timeStr = p.WidgetFormTime
		}
		body.WriteString(fmt.Sprintf("Время звонка: %s<br />", timeStr))
	}
	body.WriteString("<br /><br />")
	title := p.SourceTitle
	if title == "" {
		title = p.Source
	}
	body.WriteString(fmt.Sprintf("Страница-источник: <a href=\"%s\" target=\"_blank\">%s</a>", p.Source, title))

	if len(recipients) > 0 && s.mailSender != nil {
		if err := s.mailSender(headerTitle, body.String(), recipients); err != nil {
			log.Printf("[widgets] sendmail error: %v", err)
		}
	}

	s.logForm(p)
	return nil
}

func (s *Service) resolveRecipients(sourceURL string, widget *Widget, land *Land, landDCs []LandDC) []string {
	var recipients []string

	if land != nil {
		parsedLandURL := parseHostLink(sourceURL)
		isPersonalWidget := false
		if widget != nil && widget.ID > 0 && parsedLandURL != "" {
			if bound, err := s.store.IsWidgetBoundToURL(widget.ID, parsedLandURL); err == nil && bound {
				isPersonalWidget = true
			}
		}

		if isPersonalWidget && len(widget.Recipients) > 0 {
			recipients = append(recipients, widget.Recipients...)
		}
		if len(recipients) == 0 && land.Recipients != "" {
			recipients = append(recipients, findEmails(land.Recipients)...)
		}
		if len(recipients) == 0 && len(landDCs) > 0 {
			for _, dc := range landDCs {
				if dc.Recipients != "" {
					recipients = append(recipients, findEmails(dc.Recipients)...)
				}
			}
		}
		if len(recipients) == 0 && widget != nil && len(widget.Recipients) > 0 {
			recipients = append(recipients, widget.Recipients...)
		}
	} else if widget != nil && len(widget.Recipients) > 0 {
		recipients = append(recipients, widget.Recipients...)
	}

	if len(recipients) == 0 {
		recipients = []string{defaultFallbackRecipient}
	}

	return uniqueNonEmptyStrings(recipients)
}

func sendMail(subject, body string, recipients []string) error {
	cmd := exec.Command("/usr/sbin/sendmail", "-t")
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return err
	}

	go func() {
		defer stdin.Close()
		fmt.Fprintf(stdin, "To: %s\r\n", strings.Join(recipients, ", "))
		fmt.Fprint(stdin, "From: widgets@apps.yug-avto.ru\r\n")
		fmt.Fprintf(stdin, "Subject: =?UTF-8?B?%s?=\r\n", base64.StdEncoding.EncodeToString([]byte(subject)))
		fmt.Fprint(stdin, "MIME-Version: 1.0\r\n")
		fmt.Fprint(stdin, "Content-Type: text/html; charset=utf-8\r\n")
		fmt.Fprint(stdin, "\r\n")
		fmt.Fprint(stdin, body)
	}()

	return cmd.Run()
}

func (s *Service) logForm(p StatPayload) {
	if s.projectRoot == "" {
		return
	}
	now := s.now()
	dir := filepath.Join(s.projectRoot, "core", "YApps", "Logs", "Widgets3", now.Format("2006"), now.Format("01"))
	_ = os.MkdirAll(dir, 0755)

	filePath := filepath.Join(dir, now.Format("02")+".json")
	u, _ := url.Parse(p.Source)
	host := "unknown"
	if u != nil && u.Host != "" {
		host = u.Host
	}

	logs := make(map[string]map[string]interface{})
	if data, err := os.ReadFile(filePath); err == nil {
		_ = json.Unmarshal(data, &logs)
	}

	if logs[host] == nil {
		logs[host] = make(map[string]interface{})
	}
	logs[host][now.Format("15:04:05")] = p

	data, err := json.MarshalIndent(logs, "", "  ")
	if err == nil {
		_ = os.WriteFile(filePath, data, 0644)
	}
}

// URL-хелперы (совместимые с PHP Helper::parseHostLink / parseHostPathLink / parseWidgetURL)

func parseHostLink(rawURL string) string {
	u, err := url.Parse(rawURL)
	if err != nil || u.Host == "" {
		return ""
	}
	scheme := u.Scheme
	if scheme == "" {
		scheme = "https"
	}
	return scheme + "://" + u.Host + "/"
}

func parseHostPathLink(rawURL string) string {
	u, err := url.Parse(rawURL)
	if err != nil || u.Host == "" {
		return ""
	}
	scheme := u.Scheme
	if scheme == "" {
		scheme = "https"
	}
	return scheme + "://" + u.Host + u.Path
}

func parseWidgetURL(rawURL string) string {
	u, err := url.Parse(rawURL)
	if err != nil || u.Host == "" {
		return ""
	}
	if u.Path == "" || u.Path == "/" {
		return "/"
	}
	scheme := u.Scheme
	if scheme == "" {
		scheme = "https"
	}
	return scheme + "://" + u.Host + u.Path
}

func findEmails(text string) []string {
	return emailRegex.FindAllString(text, -1)
}

func uniqueNonEmptyStrings(items []string) []string {
	seen := make(map[string]struct{}, len(items))
	out := make([]string, 0, len(items))
	for _, item := range items {
		item = strings.TrimSpace(item)
		if item == "" {
			continue
		}
		if _, ok := seen[item]; ok {
			continue
		}
		seen[item] = struct{}{}
		out = append(out, item)
	}
	return out
}

func formatPhoneOut(p string) string {
	digits := formatDigitsOnly(p)
	if len(digits) > 11 {
		digits = digits[:11]
	}
	if len(digits) == 10 {
		digits = "7" + digits
	} else if len(digits) == 7 {
		digits = "7861" + digits
	} else if len(digits) == 11 && digits[0] == '8' {
		digits = "7" + digits[1:]
	}

	if len(digits) == 11 {
		return fmt.Sprintf("+%s (%s) %s-%s-%s", digits[0:1], digits[1:4], digits[4:7], digits[7:9], digits[9:11])
	}
	return p
}

func formatDigitsOnly(s string) string {
	var sb strings.Builder
	for _, r := range s {
		if r >= '0' && r <= '9' {
			sb.WriteRune(r)
		}
	}
	return sb.String()
}

func getWord(q int, flag string) string {
	res := map[string][]string{
		"d":     {"день", "дня", "дней"},
		"h":     {"час", "часа", "часов"},
		"m":     {"минута", "минуты", "минут"},
		"s":     {"секунда", "секунды", "секунд"},
		"a":     {"автомобиль", "автомобиля", "автомобилей"},
		"hot":   {"горячее предложение", "горячих предложения", "горячих предложений"},
		"offer": {"предложение", "предложения", "предложений"},
	}

	words, found := res[flag]
	if !found {
		return ""
	}

	mod10 := q % 10
	mod100 := q % 100

	if mod10 == 1 && mod100 != 11 {
		return words[0]
	}
	if mod10 >= 2 && mod10 <= 4 && (mod100 < 10 || mod100 >= 20) {
		return words[1]
	}
	return words[2]
}

func hexToRgb(hex string) string {
	hex = strings.TrimPrefix(hex, "#")
	if len(hex) == 3 {
		hex = string([]byte{hex[0], hex[0], hex[1], hex[1], hex[2], hex[2]})
	}
	if len(hex) != 6 {
		return "0,0,0"
	}
	r, _ := strconv.ParseInt(hex[0:2], 16, 32)
	g, _ := strconv.ParseInt(hex[2:4], 16, 32)
	b, _ := strconv.ParseInt(hex[4:6], 16, 32)
	return fmt.Sprintf("%d,%d,%d", r, g, b)
}

func jsonMarshalNoEscape(v any) string {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		return "\"\""
	}
	return strings.TrimSuffix(buf.String(), "\n")
}

func (s *Service) readHtmlFile(path string) string {
	data, err := os.ReadFile(filepath.Join(s.projectRoot, "core", "YApps", "html", "Widgets3", path))
	if err != nil {
		return ""
	}
	return string(data)
}

func (s *Service) readMainHtml() string {
	data, err := os.ReadFile(filepath.Join(s.projectRoot, "core", "YApps", "html", "Widgets3.html"))
	if err != nil {
		return ""
	}
	return string(data)
}

func (s *Service) buildCSS(st *WidgetSettings) string {
	cssPath := filepath.Join(s.projectRoot, "core", "YApps", "css", "Widgets3.css")
	data, err := os.ReadFile(cssPath)
	if err != nil {
		return ""
	}
	css := string(data)

	css = strings.ReplaceAll(css, "%% COLOR_BG %%", st.ColorWidgetBG)
	css = strings.ReplaceAll(css, "%% COLOR_TEXT %%", st.ColorWidgetText)
	css = strings.ReplaceAll(css, "%% COLOR_ICON_LIGHT %%", st.ColorIconLight)
	css = strings.ReplaceAll(css, "%% COLOR_ICON_DARK %%", st.ColorIconDark)
	css = strings.ReplaceAll(css, "%% COLOR_ICON_HOVER_LIGHT %%", st.ColorIconHoverLight)
	css = strings.ReplaceAll(css, "%% COLOR_ICON_HOVER_DARK %%", st.ColorIconHoverDark)
	css = strings.ReplaceAll(css, "%% COLOR_ICON_HOVER_SHADOW %%", hexToRgb(st.ColorIconHoverShadow))
	css = strings.ReplaceAll(css, "%% COLOR_ICON_BUTTON %%", hexToRgb(st.ColorIconButton))
	css = strings.ReplaceAll(css, "%% COLOR_ICON_HOVER_BUTTON %%", st.ColorIconHoverButton)
	css = strings.ReplaceAll(css, "%% COLOR_ICON_HOVER_BUTTON_SHADOW %%", hexToRgb(st.ColorIconHoverButtonShad))
	css = strings.ReplaceAll(css, "%% COLOR_FIELD_BORDER %%", st.ColorWidgetFieldBorder)
	css = strings.ReplaceAll(css, "%% COLOR_FIELD_BG %%", st.ColorWidgetFieldBG)
	css = strings.ReplaceAll(css, "%% COLOR_BUTTON %%", st.ColorWidgetButton)

	btnText := st.ColorWidgetButtonText
	if btnText == "" {
		btnText = defaultColorButtonText
	}
	css = strings.ReplaceAll(css, "%% COLOR_BUTTON_TEXT %%", btnText)

	css = strings.ReplaceAll(css, "%% COLOR_BUTTON_HOVER %%", st.ColorWidgetButtonHover)

	btnHoverText := st.ColorWidgetButtonHoverTx
	if btnHoverText == "" {
		btnHoverText = defaultColorButtonHoverText
	}
	css = strings.ReplaceAll(css, "%% COLOR_BUTTON_HOVER_TEXT %%", btnHoverText)

	css = strings.ReplaceAll(css, "%% COLOR_TERMS %%", st.ColorWidgetTerms)
	css = strings.ReplaceAll(css, "%% COLOR_TIMER_BG %%", st.ColorWidgetTimerBG)
	css = strings.ReplaceAll(css, "%% COLOR_TIMER_TEXT %%", st.ColorWidgetTimerText)
	css = strings.ReplaceAll(css, "%% COLOR_ERROR %%", st.ColorWidgetError)

	mBottom := st.MarginBottom
	if mBottom == "" {
		mBottom = defaultMarginBottom
	}
	css = strings.ReplaceAll(css, "%% MARGIN_BOTTOM %%", mBottom)

	mRight := st.MarginRight
	if mRight == "" {
		mRight = defaultMarginRight
	}
	css = strings.ReplaceAll(css, "%% MARGIN_RIGHT %%", mRight)

	addStylesCSSPath := filepath.Join(s.projectRoot, "upload", "Widgets3", "AddStyles", strconv.Itoa(st.SiteID)+".css")
	if data, err := os.ReadFile(addStylesCSSPath); err == nil {
		css += "\n" + string(data)
	}

	return css
}

func (s *Service) buildHTML(st *WidgetSettings, cb *Widget, lg *Widget, nvLat, nvLon, cisLink string, now time.Time) string {
	mainHtml := s.readMainHtml()
	if mainHtml == "" {
		return ""
	}

	btnCB := ""
	if cb != nil {
		btnCB = s.readHtmlFile("Buttons/CB.html")
		btnCB = strings.ReplaceAll(btnCB, "%% CLUE %%", st.CBClue)
	}

	btnLG := ""
	if lg != nil {
		btnLG = s.readHtmlFile("Buttons/LG.html")
		btnLG = strings.ReplaceAll(btnLG, "%% CLUE %%", st.LGClue)
	}

	btnNV := ""
	if nvLat != "" && nvLon != "" {
		btnNV = s.readHtmlFile("Buttons/NV.html")
		btnNV = strings.ReplaceAll(btnNV, "%% COORDS_LON %%", nvLon)
		btnNV = strings.ReplaceAll(btnNV, "%% COORDS_LAT %%", nvLat)
		btnNV = strings.ReplaceAll(btnNV, "%% CLUE %%", st.NVClue)
	}

	btnCIS := ""
	if cisLink != "" {
		btnCIS = s.readHtmlFile("Buttons/CIS.html")
		btnCIS = strings.ReplaceAll(btnCIS, "%% CIS_LINK %%", cisLink)
		btnCIS = strings.ReplaceAll(btnCIS, "%% CLUE %%", st.CISClue)
	}

	termCheckedAttr := ""
	if st.TermChecked != 0 {
		termCheckedAttr = "checked"
	}

	widgetCB := ""
	if cb != nil {
		widgetCB = s.readHtmlFile("CB.html")
		widgetCB = strings.ReplaceAll(widgetCB, "%% WIDGET_ID %%", strconv.Itoa(cb.ID))
		widgetCB = strings.ReplaceAll(widgetCB, "%% WIDGET_TITLE %%", cb.CBTitle)
		widgetCB = strings.ReplaceAll(widgetCB, "%% WIDGET_TEXT %%", cb.CBText)
		widgetCB = strings.ReplaceAll(widgetCB, "%% WIDGET_BUTTON %%", cb.CBButtonText)
		widgetCB = strings.ReplaceAll(widgetCB, "%% WIDGET_FORM_SUCCESS %%", st.FormSuccess)
		widgetCB = strings.ReplaceAll(widgetCB, "%% WIDGET_FORM_ERROR %%", st.FormError)

		cbImgBack := cb.CBImageBack
		if cbImgBack == "" {
			cbImgBack = defaultCBImageBack
		}
		widgetCB = strings.ReplaceAll(widgetCB, "%% WIDGET_IMAGE_BACK %%", cbImgBack)

		cbImgFront := cb.CBImageFront
		if cbImgFront == "" {
			cbImgFront = defaultCBImageFront
		}
		widgetCB = strings.ReplaceAll(widgetCB, "%% WIDGET_IMAGE_FRONT %%", cbImgFront)

		termPers := cb.TermPersonal
		if termPers == "" {
			termPers = st.TermPersonal
		}
		widgetCB = strings.ReplaceAll(widgetCB, "%% WIDGET_TERM_PERSONAL %%", termPers)

		termComm := cb.TermPolitic
		if termComm == "" {
			termComm = st.TermCommunications
		}
		widgetCB = strings.ReplaceAll(widgetCB, "%% WIDGET_TERM_COMMUNICATIONS %%", termComm)
		widgetCB = strings.ReplaceAll(widgetCB, "%% WIDGET_TERM_CHECKED %%", termCheckedAttr)

		hourOpts := strings.Builder{}
		currHour := now.In(moscowLoc).Hour()
		for i := currHour; i < 20; i++ {
			sel := ""
			if i == currHour {
				sel = "selected"
			}
			hourOpts.WriteString(fmt.Sprintf("<option value='%d' %s>%d</option>", i, sel, i))
		}
		widgetCB = strings.ReplaceAll(widgetCB, "%% WIDGET_HOUR_OPTIONS %%", hourOpts.String())
	}

	widgetLG := ""
	if lg != nil {
		widgetLG = s.readHtmlFile("LG.html")
		widgetLG = strings.ReplaceAll(widgetLG, "%% WIDGET_ID %%", strconv.Itoa(lg.ID))
		widgetLG = strings.ReplaceAll(widgetLG, "%% WIDGET_TITLE %%", lg.LGTitle)
		widgetLG = strings.ReplaceAll(widgetLG, "%% WIDGET_SUBTITLE %%", lg.LGSubtitle)
		widgetLG = strings.ReplaceAll(widgetLG, "%% WIDGET_TEXT %%", lg.LGText)
		widgetLG = strings.ReplaceAll(widgetLG, "%% WIDGET_BUTTON %%", lg.LGButtonText)
		widgetLG = strings.ReplaceAll(widgetLG, "%% WIDGET_FORM_SUCCESS %%", st.FormSuccess)
		widgetLG = strings.ReplaceAll(widgetLG, "%% WIDGET_FORM_ERROR %%", st.FormError)

		marking := ""
		if lg.LGMarking != "" {
			marking = "Реклама. " + lg.LGMarking
		}
		widgetLG = strings.ReplaceAll(widgetLG, "%% WIDGET_MARKING %%", marking)

		lgImgBack := lg.LGImageBack
		if lgImgBack == "" {
			lgImgBack = defaultLGImageBack
		}
		widgetLG = strings.ReplaceAll(widgetLG, "%% WIDGET_IMAGE_BACK %%", lgImgBack)

		lgImgFront := lg.LGImageFront
		if lgImgFront == "" {
			lgImgFront = defaultLGImageFront
		}
		widgetLG = strings.ReplaceAll(widgetLG, "%% WIDGET_IMAGE_FRONT %%", lgImgFront)

		termPers := lg.TermPersonal
		if termPers == "" {
			termPers = st.TermPersonal
		}
		widgetLG = strings.ReplaceAll(widgetLG, "%% WIDGET_TERM_PERSONAL %%", termPers)

		termComm := lg.TermPolitic
		if termComm == "" {
			termComm = st.TermCommunications
		}
		widgetLG = strings.ReplaceAll(widgetLG, "%% WIDGET_TERM_COMMUNICATIONS %%", termComm)
		widgetLG = strings.ReplaceAll(widgetLG, "%% WIDGET_TERM_CHECKED %%", termCheckedAttr)

		timerHTML := ""
		if lg.LGTimerUse != 0 {
			timerHTML = s.readHtmlFile("Widgets/Timer.html")
			diff := lg.LGTimer - now.Unix()
			if diff < 0 {
				diff = 0
			}

			d := diff / (24 * 60 * 60)
			h := (diff - d*24*60*60) / (60 * 60)
			m := (diff - d*24*60*60 - h*60*60) / 60
			se := diff - d*24*60*60 - h*60*60 - m*60

			timerHTML = strings.ReplaceAll(timerHTML, "%% D %%", strconv.FormatInt(d, 10))
			timerHTML = strings.ReplaceAll(timerHTML, "%% D_D %%", getWord(int(d), "d"))
			timerHTML = strings.ReplaceAll(timerHTML, "%% H %%", strconv.FormatInt(h, 10))
			timerHTML = strings.ReplaceAll(timerHTML, "%% H_D %%", getWord(int(h), "h"))
			timerHTML = strings.ReplaceAll(timerHTML, "%% M %%", strconv.FormatInt(m, 10))
			timerHTML = strings.ReplaceAll(timerHTML, "%% M_D %%", getWord(int(m), "m"))
			timerHTML = strings.ReplaceAll(timerHTML, "%% S %%", strconv.FormatInt(se, 10))
			timerHTML = strings.ReplaceAll(timerHTML, "%% S_D %%", getWord(int(se), "s"))
		}
		widgetLG = strings.ReplaceAll(widgetLG, "%% WIDGET_TIMER %%", timerHTML)
	}

	mainHtml = strings.ReplaceAll(mainHtml, "%% BUTTON_LG %%", btnLG)
	mainHtml = strings.ReplaceAll(mainHtml, "%% BUTTON_NV %%", btnNV)
	mainHtml = strings.ReplaceAll(mainHtml, "%% BUTTON_CIS %%", btnCIS)
	mainHtml = strings.ReplaceAll(mainHtml, "%% BUTTON_CB %%", btnCB)
	mainHtml = strings.ReplaceAll(mainHtml, "%% WIDGET_CB %%", widgetCB)
	mainHtml = strings.ReplaceAll(mainHtml, "%% WIDGET_LG %%", widgetLG)

	return mainHtml
}

func (s *Service) buildJS(st *WidgetSettings, site *Site, cb *Widget, lg *Widget, htmlContent, cssContent, apiURL string) string {
	jsPath := filepath.Join(s.projectRoot, "core", "YApps", "js", "Widgets3.js")
	data, err := os.ReadFile(jsPath)
	if err != nil {
		return ""
	}
	jsStr := string(data)

	formTimeout := st.FormTimeout
	if formTimeout == "" || formTimeout == "0" {
		formTimeout = defaultFormTimeout
	}
	cbTimeout := st.CBTimeout
	if cbTimeout == "" || cbTimeout == "0" {
		cbTimeout = defaultCBTimeout
	}
	lgTimeout1 := st.LGTimeout1
	if lgTimeout1 == "" || lgTimeout1 == "0" {
		lgTimeout1 = defaultLGTimeout1
	}
	lgTimeout2 := st.LGTimeout2
	if lgTimeout2 == "" || lgTimeout2 == "0" {
		lgTimeout2 = defaultLGTimeout2
	}

	jsStr = strings.ReplaceAll(jsStr, "%% CSS %%", jsonMarshalNoEscape(minifyCSS(cssContent)))
	jsStr = strings.ReplaceAll(jsStr, "%% HTML %%", jsonMarshalNoEscape(minifyHTML(htmlContent)))
	jsStr = strings.ReplaceAll(jsStr, `"%% API_URL %%"`, jsonMarshalNoEscape(apiURL))
	jsStr = strings.ReplaceAll(jsStr, `"%% FORM_TIMEOUT %%"`, formTimeout)
	jsStr = strings.ReplaceAll(jsStr, `"%% CB_TIMEOUT %%"`, cbTimeout)
	jsStr = strings.ReplaceAll(jsStr, `"%% LG_TIMEOUT_1 %%"`, lgTimeout1)
	jsStr = strings.ReplaceAll(jsStr, `"%% LG_TIMEOUT_2 %%"`, lgTimeout2)
	jsStr = strings.ReplaceAll(jsStr, "%% CT_ID %%", site.CalltouchID)
	jsStr = strings.ReplaceAll(jsStr, "%% CT_S %%", site.CalltouchSess)

	yaID := `""`
	if site.YandexID != "" {
		yaID = jsonMarshalNoEscape(site.YandexID)
	}
	jsStr = strings.ReplaceAll(jsStr, `"%% YA_ID %%"`, yaID)

	hasCB := "false"
	if cb != nil {
		hasCB = "true"
	}
	jsStr = strings.ReplaceAll(jsStr, `"%% CB %%"`, hasCB)

	hasLG := "false"
	if lg != nil {
		hasLG = "true"
	}
	jsStr = strings.ReplaceAll(jsStr, `"%% LG %%"`, hasLG)

	termCheckedJS := "false"
	if st.TermChecked != 0 {
		termCheckedJS = "true"
	}
	jsStr = strings.ReplaceAll(jsStr, `"%% TERM_CHECKED %%"`, termCheckedJS)

	var script strings.Builder
	if st.UseLibs == 1 {
		jqueryPath := filepath.Join(s.projectRoot, "pub", "libs", "jquery", "3.7.1", "jquery.min.js")
		if jqData, err := os.ReadFile(jqueryPath); err == nil {
			script.Write(jqData)
			script.WriteString("\n")
		}
	}

	// jquery.cookie.min.js подключается безусловно
	cookiePath := filepath.Join(s.projectRoot, "pub", "libs", "jquery-cookie", "1.4.1", "jquery.cookie.min.js")
	if cookieData, err := os.ReadFile(cookiePath); err == nil {
		script.Write(cookieData)
		script.WriteString("\n")
	}

	script.WriteString(jsStr)

	addStylesJSPath := filepath.Join(s.projectRoot, "upload", "Widgets3", "AddStyles", strconv.Itoa(st.SiteID)+".js")
	if data, err := os.ReadFile(addStylesJSPath); err == nil {
		script.WriteString("\n" + string(data))
	}

	return script.String()
}

func minifyCSS(css string) string {
	css = strings.ReplaceAll(css, "\n", "")
	css = strings.ReplaceAll(css, "\r", "")
	for strings.Contains(css, "  ") {
		css = strings.ReplaceAll(css, "  ", " ")
	}
	return css
}

func minifyHTML(html string) string {
	html = strings.ReplaceAll(html, "\n", "")
	html = strings.ReplaceAll(html, "\r", "")
	for strings.Contains(html, "  ") {
		html = strings.ReplaceAll(html, "  ", " ")
	}
	return html
}

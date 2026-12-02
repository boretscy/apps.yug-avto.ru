package widgets

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"

	"github.com/gorilla/mux"
)

var validCallbackRegex = regexp.MustCompile(`^[a-zA-Z0-9_.$\(\)\[\]]+$`)

type Handler struct {
	svc *Service
}

func NewHandler(svc *Service) *Handler {
	return &Handler{svc: svc}
}

func (h *Handler) RegisterRoutes(r *mux.Router) {
	// Маршрут генерации бандла скрипта
	r.HandleFunc("/api/v1/widgets/script", h.handleScript).Methods(http.MethodGet, http.MethodOptions)
	r.HandleFunc("/API/get/widgets3-script/", h.handleScript).Methods(http.MethodGet, http.MethodOptions)

	// Маршруты приема статистики / формы
	r.HandleFunc("/api/v1/widgets/stat", h.handleStat).Methods(http.MethodPost, http.MethodOptions)
	r.HandleFunc("/API/stat/", h.handleStat).Methods(http.MethodPost, http.MethodOptions)
}

func SetCORSHeaders(w http.ResponseWriter) {
	w.Header().Set("Access-Control-Allow-Origin", "*")
	w.Header().Set("Access-Control-Allow-Methods", "GET,POST,PUT,DELETE,HEAD,OPTIONS")
	w.Header().Set("Access-Control-Allow-Headers", "Origin,Content-Type,Accept,Authorization")
}

func ExtractToken(r *http.Request) string {
	if tok := r.URL.Query().Get("token"); tok != "" {
		return tok
	}
	authHeader := r.Header.Get("Authorization")
	if strings.HasPrefix(authHeader, "Bearer ") {
		return strings.TrimPrefix(authHeader, "Bearer ")
	}
	return ""
}

func (h *Handler) handleScript(w http.ResponseWriter, r *http.Request) {
	SetCORSHeaders(w)
	w.Header().Set("Content-Type", "application/javascript; charset=utf-8")

	if r.Method == http.MethodOptions {
		w.WriteHeader(http.StatusOK)
		return
	}

	pageURL := r.URL.Query().Get("r")
	if pageURL == "" {
		pageURL = r.Header.Get("Referer")
	}

	if pageURL == "" {
		w.WriteHeader(http.StatusOK)
		return
	}

	apiURL := buildAPIStatURL(r, h.svc.apiToken)
	script, err := h.svc.GetScript(pageURL, apiURL)
	if err != nil {
		log.Printf("[widgets] GetScript error for %q: %v", pageURL, err)
		w.WriteHeader(http.StatusInternalServerError)
		return
	}

	w.WriteHeader(http.StatusOK)
	if script != "" {
		_, _ = w.Write([]byte(script))
	}
}

func buildAPIStatURL(r *http.Request, fallbackToken string) string {
	scheme := "http"
	if proto := r.Header.Get("X-Forwarded-Proto"); proto != "" {
		scheme = strings.ToLower(strings.TrimSpace(strings.Split(proto, ",")[0]))
	} else if r.TLS != nil {
		scheme = "https"
	}

	host := r.Host
	if host == "" {
		host = "apps.yug-avto.ru"
	}

	token := ExtractToken(r)
	if token == "" {
		token = fallbackToken
	}

	return fmt.Sprintf("%s://%s/api/v1/widgets/stat?token=%s", scheme, host, url.QueryEscape(token))
}

func (h *Handler) handleStat(w http.ResponseWriter, r *http.Request) {
	SetCORSHeaders(w)
	w.Header().Set("Content-Type", "application/json; charset=utf-8")

	if r.Method == http.MethodOptions {
		w.WriteHeader(http.StatusOK)
		return
	}

	var payload StatPayload

	bodyBytes, err := io.ReadAll(r.Body)
	if err == nil && len(bodyBytes) > 0 {
		trimmed := bytes.TrimSpace(bodyBytes)
		ct := strings.ToLower(r.Header.Get("Content-Type"))
		if strings.Contains(ct, "application/json") || bytes.HasPrefix(trimmed, []byte("{")) {
			_ = json.Unmarshal(trimmed, &payload)
		}
		// Восстанавливаем Body для r.ParseForm()
		r.Body = io.NopCloser(bytes.NewReader(bodyBytes))
	}

	_ = r.ParseForm()
	if len(r.Form) > 0 {
		if payload.ID == 0 {
			if idStr := r.Form.Get("Id"); idStr != "" {
				if idVal, convErr := strconv.Atoi(strings.TrimSpace(idStr)); convErr == nil {
					payload.ID = idVal
				}
			}
		}
		if payload.AppName == "" {
			payload.AppName = strings.TrimSpace(r.Form.Get("AppName"))
		}
		if payload.EventName == "" {
			payload.EventName = strings.TrimSpace(r.Form.Get("EventName"))
		}
		if payload.Source == "" {
			payload.Source = strings.TrimSpace(r.Form.Get("Source"))
		}
		if payload.SourceTitle == "" {
			payload.SourceTitle = strings.TrimSpace(r.Form.Get("source_title"))
		}
		if payload.WidgetFormName == "" {
			payload.WidgetFormName = strings.TrimSpace(r.Form.Get("yapps-widget-form-name"))
		}
		if payload.WidgetFormPhone == "" {
			payload.WidgetFormPhone = strings.TrimSpace(r.Form.Get("yapps-widget-form-phone"))
		}
		if payload.WidgetFormTime == "" {
			payload.WidgetFormTime = strings.TrimSpace(r.Form.Get("yapps-widget-form-time"))
		}
		if payload.CTSiteID == "" {
			payload.CTSiteID = strings.TrimSpace(r.Form.Get("CT_site_id"))
		}
		if payload.CTSubject == "" {
			payload.CTSubject = strings.TrimSpace(r.Form.Get("CT_subject"))
		}
		if payload.CTSessionID == "" {
			payload.CTSessionID = strings.TrimSpace(r.Form.Get("CT_sessionId"))
		}
		if payload.CTFio == "" {
			payload.CTFio = strings.TrimSpace(r.Form.Get("CT_fio"))
		}
		if payload.CTPhoneNumber == "" {
			payload.CTPhoneNumber = strings.TrimSpace(r.Form.Get("CT_phoneNumber"))
		}
		if payload.CTRequestURL == "" {
			payload.CTRequestURL = strings.TrimSpace(r.Form.Get("CT_requestUrl"))
		}
	}

	clientIP := r.Header.Get("X-Real-IP")
	if clientIP == "" {
		clientIP = r.RemoteAddr
	}

	_ = h.svc.PushStat(payload, clientIP)

	respBytes, _ := json.Marshal(StatResponse{
		Status:      "success",
		ErrorCode:   0,
		Description: nil,
	})

	callback := strings.TrimSpace(r.Form.Get("callback"))
	if callback == "" {
		callback = strings.TrimSpace(r.URL.Query().Get("callback"))
	}
	if callback != "" && validCallbackRegex.MatchString(callback) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(callback))
		_, _ = w.Write(respBytes)
		return
	}

	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(respBytes)
}

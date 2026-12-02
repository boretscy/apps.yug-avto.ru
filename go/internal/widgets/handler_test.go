package widgets

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/mux"
)

func setupTestRouter(t *testing.T) (*mux.Router, *mockStore, *Service, *string) {
	t.Helper()
	root := setupTempTemplates(t)
	st := newMockStore()
	st.userTokens["user-db-token"] = true
	st.sitesByID[1] = &Site{ID: 1, URL: "https://yug-avto.ru/", RuName: "Юг-Авто"}
	st.sitesByURL["https://yug-avto.ru/"] = st.sitesByID[1]
	st.settings[1] = &WidgetSettings{SiteID: 1, Active: 1, UseCB: 1}
	st.widgetsByURL[widgetURLKey(1, 1, "/")] = &Widget{
		ID:         11,
		SiteID:     1,
		TypeID:     1,
		Active:     1,
		Recipients: []string{"cb@yug-avto.ru"},
	}
	st.widgetsByID[11] = st.widgetsByURL[widgetURLKey(1, 1, "/")]

	svc := NewServiceWithStore(st, root, "static-token")
	svc.now = func() time.Time {
		return time.Date(2026, 5, 10, 12, 0, 0, 0, moscowLoc)
	}
	var lastSubject string
	svc.mailSender = func(subject, _ string, _ []string) error {
		lastSubject = subject
		return nil
	}

	hdr := NewHandler(svc)
	r := mux.NewRouter()
	hdr.RegisterRoutes(r)

	return r, st, svc, &lastSubject
}

func TestHandler_OptionsCORS(t *testing.T) {
	r, _, _, _ := setupTestRouter(t)

	for _, path := range []string{"/api/v1/widgets/script", "/API/get/widgets3-script/", "/api/v1/widgets/stat", "/API/stat/"} {
		req := httptest.NewRequest(http.MethodOptions, path, nil)
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("OPTIONS %s status = %d, want 200", path, rec.Code)
		}
		if rec.Header().Get("Access-Control-Allow-Origin") != "*" {
			t.Fatalf("OPTIONS %s missing CORS Allow-Origin", path)
		}
	}
}

func TestHandler_ScriptEndpoints(t *testing.T) {
	r, _, _, _ := setupTestRouter(t)

	// 1. Отсутствие r/Referer -> 200 OK и пустая строка ""
	reqEmpty := httptest.NewRequest(http.MethodGet, "/API/get/widgets3-script/?token=static-token", nil)
	recEmpty := httptest.NewRecorder()
	r.ServeHTTP(recEmpty, reqEmpty)
	if recEmpty.Code != http.StatusOK || recEmpty.Body.String() != "" {
		t.Fatalf("expected 200 empty body, got %d %q", recEmpty.Code, recEmpty.Body.String())
	}

	// 2. Валидный запрос через /api/v1/widgets/script и /API/get/widgets3-script/
	for _, path := range []string{
		"/api/v1/widgets/script?token=user-db-token&r=https://yug-avto.ru/",
		"/API/get/widgets3-script/?token=user-db-token&r=https://yug-avto.ru/",
	} {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		req.Host = "atest.yug-avto.ru"
		req.Header.Set("X-Forwarded-Proto", "https")
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("GET %s status = %d", path, rec.Code)
		}
		body := rec.Body.String()
		if !strings.Contains(body, `api:"https://atest.yug-avto.ru/api/v1/widgets/stat?token=user-db-token"`) {
			t.Fatalf("GET %s missing dynamic api url in body: %s", path, body)
		}
	}
}

func TestHandler_StatFormURLEncodedJSONAndCallback(t *testing.T) {
	r, _, _, lastSubject := setupTestRouter(t)

	// 1. application/x-www-form-urlencoded (основной формат Widgets3.js) + callback
	form := url.Values{}
	form.Set("Id", "11")
	form.Set("AppName", "Widgets3")
	form.Set("EventName", "Обратный звонок")
	form.Set("Source", "https://yug-avto.ru/")
	form.Set("source_title", "Главная")
	form.Set("yapps-widget-form-name", "Пётр")
	form.Set("yapps-widget-form-phone", "+7 (918) 000-11-22")
	form.Set("yapps-widget-form-time", "now")
	form.Set("callback", "cbFn")

	reqForm := httptest.NewRequest(http.MethodPost, "/API/stat/?token=static-token", strings.NewReader(form.Encode()))
	reqForm.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	recForm := httptest.NewRecorder()
	r.ServeHTTP(recForm, reqForm)

	if recForm.Code != http.StatusOK {
		t.Fatalf("POST form status = %d", recForm.Code)
	}
	wantResp := `cbFn{"status":"success","error_code":0,"description":null}`
	if recForm.Body.String() != wantResp {
		t.Fatalf("POST form body = %q, want %q", recForm.Body.String(), wantResp)
	}
	if *lastSubject != "Сайт: Юг-Авто. Обратный звонок" {
		t.Fatalf("unexpected mail subject: %q", *lastSubject)
	}

	// 2. application/json на /api/v1/widgets/stat
	jsonBody := `{"Id":11,"AppName":"Widgets3","EventName":"Лид","Source":"https://yug-avto.ru/","yapps-widget-form-phone":"9180001122"}`
	reqJSON := httptest.NewRequest(http.MethodPost, "/api/v1/widgets/stat?token=static-token", strings.NewReader(jsonBody))
	reqJSON.Header.Set("Content-Type", "application/json")
	recJSON := httptest.NewRecorder()
	r.ServeHTTP(recJSON, reqJSON)

	if recJSON.Code != http.StatusOK {
		t.Fatalf("POST json status = %d", recJSON.Code)
	}
	wantJSONResp := `{"status":"success","error_code":0,"description":null}`
	if recJSON.Body.String() != wantJSONResp {
		t.Fatalf("POST json body = %q, want %q", recJSON.Body.String(), wantJSONResp)
	}
}

func TestValidateUserToken_Cached(t *testing.T) {
	_, st, svc, _ := setupTestRouter(t)
	if !svc.ValidateUserToken("user-db-token") {
		t.Fatal("expected user-db-token to be valid")
	}
	if svc.ValidateUserToken("unknown") {
		t.Fatal("expected unknown token to be invalid")
	}
	// Проверяем, что значение закэшировано
	st.userTokens["user-db-token"] = false
	if !svc.ValidateUserToken("user-db-token") {
		t.Fatal("expected cached true for user-db-token")
	}
}

package main

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/domozzz/welfare/internal/config"
	"github.com/domozzz/welfare/internal/mailer"
	"github.com/domozzz/welfare/internal/storage"
)

// Guards against the API router never being wired into the server: a real
// route must answer 401 without a session, not 404. Nil pool is fine because
// the session check rejects before touching the database.
func TestBuildRouter_ServesAPIRoutes(t *testing.T) {
	r := buildRouter(config.Config{OTPPepper: "p", CitizenIDPepper: "cp", SessionCookieDomain: "localhost"},
		nil, &mailer.Fake{}, storage.NewFake())

	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/v1/me", nil))
	if w.Code != 401 {
		t.Fatalf("GET /api/v1/me = %d, want 401 (404 means the API router is not served)", w.Code)
	}

	hw := httptest.NewRecorder()
	r.ServeHTTP(hw, httptest.NewRequest(http.MethodGet, "/healthz", nil))
	if hw.Code != 200 {
		t.Fatalf("GET /healthz = %d, want 200", hw.Code)
	}
}

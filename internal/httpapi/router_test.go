package httpapi

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"

	"github.com/domozzz/welfare/internal/authotp"
	"github.com/domozzz/welfare/internal/mailer"
	"github.com/domozzz/welfare/internal/session"
	"github.com/domozzz/welfare/internal/storage"
)

// newRouterNoDB builds the router the way main does, but with a nil pool. It
// is only usable for routes that reject before touching the database (no
// session cookie, or an oversized body).
func newRouterNoDB() *gin.Engine {
	return NewRouter(Deps{
		OTP:             &authotp.Store{Pepper: "p"},
		Sessions:        &session.Store{},
		Mail:            &mailer.Fake{},
		Store:           storage.NewFake(),
		CookieDomain:    "localhost",
		OTPPepper:       "p",
		CitizenIDPepper: "cp",
	})
}

// Regression guard for the nested-MaxBytesReader bug: a >1 MiB body must be
// rejected on a JSON route. The companion "accepted on the upload route" half
// lives in TestUploadDocument_AcceptsBodyOverOneMiB.
func TestJSONRoute_RejectsBodyOverOneMiB(t *testing.T) {
	r := newRouterNoDB()
	body := `{"email":"a@b.com","pad":"` + strings.Repeat("x", 2<<20) + `"}`
	req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/email-otp/request", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	if w.Code != 422 {
		t.Fatalf("status = %d, want 422 for a 2 MiB JSON body; body=%s", w.Code, w.Body.String())
	}
}

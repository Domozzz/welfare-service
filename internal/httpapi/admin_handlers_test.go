package httpapi

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/domozzz/welfare/internal/mailer"
)

func promoteToAdmin(t *testing.T, pool *pgxpool.Pool, email string) {
	t.Helper()
	_, err := pool.Exec(context.Background(),
		`update app_private.users set role = 'ADMIN' where email_normalized = $1`, email)
	if err != nil {
		t.Fatalf("promote to admin: %v", err)
	}
}

func TestAdminSummary_ForbiddenForNonAdmin(t *testing.T) {
	r, fakeMail, _ := newTestRouter(t)
	cookie := loginAsNewUser(t, r, fakeMail, "regularuser@example.com")

	req := httptest.NewRequest(http.MethodGet, "/api/v1/admin/dashboard/summary", nil)
	req.AddCookie(cookie)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	if w.Code != 403 {
		t.Fatalf("status = %d, want 403", w.Code)
	}
}

func TestAdminListApplications_OldestPendingFirst(t *testing.T) {
	r, fakeMail, pool := newTestRouter(t)

	cookieUser1 := loginAsNewUser(t, r, fakeMail, "queue-user1@example.com")
	submitDraft(t, r, cookieUser1)
	cookieUser2 := loginAsNewUser(t, r, fakeMail, "queue-user2@example.com")
	submitDraft(t, r, cookieUser2)

	adminCookie := loginAsNewUser(t, r, fakeMail, "queue-admin@example.com")
	promoteToAdmin(t, pool, "queue-admin@example.com")
	// Need a fresh session carrying the ADMIN role since role is baked into the session row.
	adminCookie = reLogin(t, r, fakeMail, "queue-admin@example.com")

	req := httptest.NewRequest(http.MethodGet, "/api/v1/admin/applications?status=PENDING_REVIEW", nil)
	req.AddCookie(adminCookie)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	if w.Code != 200 {
		t.Fatalf("status = %d, body=%s", w.Code, w.Body.String())
	}
	firstIdx := strings.Index(w.Body.String(), "queue-user1@example.com")
	secondIdx := strings.Index(w.Body.String(), "queue-user2@example.com")
	if firstIdx == -1 || secondIdx == -1 || firstIdx > secondIdx {
		t.Fatalf("expected user1 (submitted first) before user2 in body: %s", w.Body.String())
	}
}

func submitDraft(t *testing.T, r *gin.Engine, cookie *http.Cookie) {
	t.Helper()
	createReq := httptest.NewRequest(http.MethodPost, "/api/v1/applications", strings.NewReader(validFormJSON()))
	createReq.Header.Set("Content-Type", "application/json")
	createReq.AddCookie(cookie)
	r.ServeHTTP(httptest.NewRecorder(), createReq)

	submitReq := httptest.NewRequest(http.MethodPost, "/api/v1/applications/me/submit", nil)
	submitReq.AddCookie(cookie)
	r.ServeHTTP(httptest.NewRecorder(), submitReq)
}

func reLogin(t *testing.T, r *gin.Engine, fakeMail *mailer.Fake, email string) *http.Cookie {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/email-otp/request", strings.NewReader(`{"email":"`+email+`"}`))
	req.Header.Set("Content-Type", "application/json")
	r.ServeHTTP(httptest.NewRecorder(), req)
	code := fakeMail.Sent[len(fakeMail.Sent)-1].Body
	code = code[len(code)-6:]
	vreq := httptest.NewRequest(http.MethodPost, "/api/v1/auth/email-otp/verify",
		strings.NewReader(`{"email":"`+email+`","otpCode":"`+code+`"}`))
	vreq.Header.Set("Content-Type", "application/json")
	vw := httptest.NewRecorder()
	r.ServeHTTP(vw, vreq)
	return vw.Result().Cookies()[0]
}

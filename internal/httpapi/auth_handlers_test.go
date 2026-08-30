package httpapi

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/domozzz/welfare/internal/authotp"
	"github.com/domozzz/welfare/internal/mailer"
	"github.com/domozzz/welfare/internal/session"
	"github.com/domozzz/welfare/internal/storage"
)

func newTestRouter(t *testing.T) (*gin.Engine, *mailer.Fake, *pgxpool.Pool) {
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("TEST_DATABASE_URL not set")
	}
	pool, err := pgxpool.New(context.Background(), url)
	if err != nil {
		t.Fatalf("pool: %v", err)
	}
	fakeMail := &mailer.Fake{}
	d := Deps{
		Pool:            pool,
		OTP:             &authotp.Store{Pool: pool, Pepper: "test-pepper"},
		Sessions:        &session.Store{Pool: pool},
		Mail:            fakeMail,
		Store:           storage.NewFake(),
		CookieDomain:    "localhost",
		OTPPepper:       "test-pepper",
		CitizenIDPepper: "test-citizen-pepper",
	}
	return NewRouter(d), fakeMail, pool
}

func TestOTPRequest_SendsEmailAndReturnsGenericResponse(t *testing.T) {
	r, fakeMail, _ := newTestRouter(t)

	body := strings.NewReader(`{"email":"citizen@example.com"}`)
	req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/email-otp/request", body)
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != 200 {
		t.Fatalf("status = %d, body = %s", w.Code, w.Body.String())
	}
	if len(fakeMail.Sent) != 1 {
		t.Fatalf("expected 1 email sent, got %d", len(fakeMail.Sent))
	}
}

func TestOTPRequest_SendFailureMarksChallengeSendFailed(t *testing.T) {
	r, fakeMail, pool := newTestRouter(t)
	fakeMail.FailNext = true

	email := "send-failure@example.com"
	body := strings.NewReader(`{"email":"` + email + `"}`)
	req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/email-otp/request", body)
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != 503 {
		t.Fatalf("status = %d, body = %s, want 503", w.Code, w.Body.String())
	}

	var status string
	err := pool.QueryRow(context.Background(),
		`select status from app_private.email_otp_challenges
		 where email_normalized = $1 order by created_at desc limit 1`,
		email,
	).Scan(&status)
	if err != nil {
		t.Fatalf("select status: %v", err)
	}
	if status != "SEND_FAILED" {
		t.Fatalf("status = %q, want SEND_FAILED", status)
	}
}

func TestOTPVerify_CreatesSessionAndMeReturnsRegister(t *testing.T) {
	r, fakeMail, pool := newTestRouter(t)
	_ = pool

	reqBody := strings.NewReader(`{"email":"newcitizen@example.com"}`)
	req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/email-otp/request", reqBody)
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	if w.Code != 200 {
		t.Fatalf("request status = %d", w.Code)
	}
	code := fakeMail.Sent[len(fakeMail.Sent)-1].Body[len(fakeMail.Sent[len(fakeMail.Sent)-1].Body)-6:]

	verifyBody := strings.NewReader(`{"email":"newcitizen@example.com","otpCode":"` + code + `"}`)
	vreq := httptest.NewRequest(http.MethodPost, "/api/v1/auth/email-otp/verify", verifyBody)
	vreq.Header.Set("Content-Type", "application/json")
	vw := httptest.NewRecorder()
	r.ServeHTTP(vw, vreq)
	if vw.Code != 200 {
		t.Fatalf("verify status = %d body = %s", vw.Code, vw.Body.String())
	}
	cookies := vw.Result().Cookies()
	if len(cookies) == 0 {
		t.Fatal("expected a session cookie to be set")
	}

	meReq := httptest.NewRequest(http.MethodGet, "/api/v1/me", nil)
	meReq.AddCookie(cookies[0])
	meW := httptest.NewRecorder()
	r.ServeHTTP(meW, meReq)
	if meW.Code != 200 || !strings.Contains(meW.Body.String(), "REGISTER") {
		t.Fatalf("me status=%d body=%s, want nextAction=REGISTER", meW.Code, meW.Body.String())
	}
}

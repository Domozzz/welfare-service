package httpapi

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"github.com/domozzz/welfare/internal/mailer"
)

func promoteToAdmin(t *testing.T, db *gorm.DB, email string) {
	t.Helper()
	err := db.WithContext(context.Background()).Exec(
		`update app_private.users set role = 'ADMIN' where email_normalized = ?`, email).Error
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
	r, fakeMail, db := newTestRouter(t)

	cookieUser1 := loginAsNewUser(t, r, fakeMail, "queue-user1@example.com")
	submitDraft(t, r, cookieUser1)
	cookieUser2 := loginAsNewUser(t, r, fakeMail, "queue-user2@example.com")
	submitDraft(t, r, cookieUser2)

	adminCookie := loginAsNewUser(t, r, fakeMail, "queue-admin@example.com")
	promoteToAdmin(t, db, "queue-admin@example.com")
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

func TestAdminApprove_VersionConflictReturns409(t *testing.T) {
	r, fakeMail, db := newTestRouter(t)
	cookie := loginAsNewUser(t, r, fakeMail, "approve-user1@example.com")
	submitDraft(t, r, cookie)

	adminCookie := loginAsNewUser(t, r, fakeMail, "approve-admin1@example.com")
	promoteToAdmin(t, db, "approve-admin1@example.com")
	adminCookie = reLogin(t, r, fakeMail, "approve-admin1@example.com")

	var appID string
	_ = db.WithContext(context.Background()).Raw(
		`select a.id from app_private.applications a join app_private.users u on u.id=a.user_id
		 where u.email_normalized = ?`, "approve-user1@example.com").Row().Scan(&appID)

	req := httptest.NewRequest(http.MethodPost, "/api/v1/admin/applications/"+appID+"/approve",
		strings.NewReader(`{"expectedVersion":99,"note":"test"}`))
	req.Header.Set("Content-Type", "application/json")
	req.AddCookie(adminCookie)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	if w.Code != 409 {
		t.Fatalf("status = %d, want 409; body=%s", w.Code, w.Body.String())
	}
}

func TestAdminApprove_HappyPathInsertsReviewAndOutbox(t *testing.T) {
	r, fakeMail, db := newTestRouter(t)
	cookie := loginAsNewUser(t, r, fakeMail, "approve-user2@example.com")
	submitDraft(t, r, cookie)

	adminCookie := loginAsNewUser(t, r, fakeMail, "approve-admin2@example.com")
	promoteToAdmin(t, db, "approve-admin2@example.com")
	adminCookie = reLogin(t, r, fakeMail, "approve-admin2@example.com")

	var appID string
	var version int
	_ = db.WithContext(context.Background()).Raw(
		`select a.id, a.version from app_private.applications a join app_private.users u on u.id=a.user_id
		 where u.email_normalized = ?`, "approve-user2@example.com").Row().Scan(&appID, &version)

	req := httptest.NewRequest(http.MethodPost, "/api/v1/admin/applications/"+appID+"/approve",
		strings.NewReader(`{"expectedVersion":`+strconv.Itoa(version)+`,"note":"looks good"}`))
	req.Header.Set("Content-Type", "application/json")
	req.AddCookie(adminCookie)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	if w.Code != 200 {
		t.Fatalf("status = %d, want 200; body=%s", w.Code, w.Body.String())
	}

	var reviewCount, outboxCount int
	_ = db.WithContext(context.Background()).Raw(`select count(*) from app_private.application_reviews where application_id = ?`, appID).Row().Scan(&reviewCount)
	_ = db.WithContext(context.Background()).Raw(`select count(*) from app_private.notification_outbox where application_id = ? and event_type = 'APPLICATION_APPROVED_EMAIL'`, appID).Row().Scan(&outboxCount)
	if reviewCount != 1 || outboxCount != 1 {
		t.Fatalf("reviewCount=%d outboxCount=%d, want 1/1", reviewCount, outboxCount)
	}

	var secondReq = httptest.NewRequest(http.MethodPost, "/api/v1/admin/applications/"+appID+"/approve",
		strings.NewReader(`{"expectedVersion":`+strconv.Itoa(version)+`,"note":"dup"}`))
	secondReq.Header.Set("Content-Type", "application/json")
	secondReq.AddCookie(adminCookie)
	secondW := httptest.NewRecorder()
	r.ServeHTTP(secondW, secondReq)
	if secondW.Code != 409 {
		t.Fatalf("second approve status = %d, want 409 (already approved)", secondW.Code)
	}
}

func TestAdminReject_HappyPathInsertsReviewAndOutboxWithNote(t *testing.T) {
	r, fakeMail, db := newTestRouter(t)
	cookie := loginAsNewUser(t, r, fakeMail, "reject-user1@example.com")
	submitDraft(t, r, cookie)

	adminCookie := loginAsNewUser(t, r, fakeMail, "reject-admin1@example.com")
	promoteToAdmin(t, db, "reject-admin1@example.com")
	adminCookie = reLogin(t, r, fakeMail, "reject-admin1@example.com")

	var appID string
	var version int
	_ = db.WithContext(context.Background()).Raw(
		`select a.id, a.version from app_private.applications a join app_private.users u on u.id=a.user_id
		 where u.email_normalized = ?`, "reject-user1@example.com").Row().Scan(&appID, &version)

	req := httptest.NewRequest(http.MethodPost, "/api/v1/admin/applications/"+appID+"/reject",
		strings.NewReader(`{"expectedVersion":`+strconv.Itoa(version)+`,"note":"เอกสารไม่ครบ"}`))
	req.Header.Set("Content-Type", "application/json")
	req.AddCookie(adminCookie)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	if w.Code != 200 {
		t.Fatalf("status = %d, want 200; body=%s", w.Code, w.Body.String())
	}

	var reviewCount int
	var payload string
	_ = db.WithContext(context.Background()).Raw(`select count(*) from app_private.application_reviews where application_id = ?`, appID).Row().Scan(&reviewCount)
	err := db.WithContext(context.Background()).Raw(
		`select payload::text from app_private.notification_outbox where application_id = ? and event_type = 'APPLICATION_REJECTED_EMAIL'`,
		appID,
	).Row().Scan(&payload)
	if reviewCount != 1 || err != nil {
		t.Fatalf("reviewCount=%d, want 1; outbox lookup err=%v", reviewCount, err)
	}
	if !strings.Contains(payload, "เอกสารไม่ครบ") {
		t.Fatalf("expected outbox payload to carry the review note, got: %s", payload)
	}
}

func reLogin(t *testing.T, r *gin.Engine, fakeMail *mailer.Fake, email string) *http.Cookie {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/email-otp/request", strings.NewReader(`{"email":"`+email+`"}`))
	req.Header.Set("Content-Type", "application/json")
	r.ServeHTTP(httptest.NewRecorder(), req)
	code := extractOTPCode(fakeMail.Sent[len(fakeMail.Sent)-1].Body)
	vreq := httptest.NewRequest(http.MethodPost, "/api/v1/auth/email-otp/verify",
		strings.NewReader(`{"email":"`+email+`","otpCode":"`+code+`"}`))
	vreq.Header.Set("Content-Type", "application/json")
	vw := httptest.NewRecorder()
	r.ServeHTTP(vw, vreq)
	cookies := vw.Result().Cookies()
	if vw.Code != 200 || len(cookies) == 0 {
		t.Fatalf("verify failed: status=%d body=%s", vw.Code, vw.Body.String())
	}
	return cookies[0]
}

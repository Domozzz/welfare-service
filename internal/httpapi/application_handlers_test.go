package httpapi

import (
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"

	"github.com/domozzz/welfare/internal/mailer"
)

var otpCodePattern = regexp.MustCompile(`\d{6}`)

// extractOTPCode pulls the 6-digit code out of an OTP email body. The code
// is embedded mid-sentence in the Thai message, not at the string's end, so
// slicing the last N bytes silently grabs multi-byte Thai text instead.
func extractOTPCode(body string) string {
	return otpCodePattern.FindString(body)
}

func loginAsNewUser(t *testing.T, r *gin.Engine, fakeMail *mailer.Fake, email string) *http.Cookie {
	t.Helper()
	reqBody := strings.NewReader(`{"email":"` + email + `"}`)
	req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/email-otp/request", reqBody)
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	last := fakeMail.Sent[len(fakeMail.Sent)-1]
	code := extractOTPCode(last.Body)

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

func TestCreateApplication_RejectsUnknownField(t *testing.T) {
	r, fakeMail, _ := newTestRouter(t)
	cookie := loginAsNewUser(t, r, fakeMail, "draft-unknown@example.com")

	req := httptest.NewRequest(http.MethodPost, "/api/v1/applications",
		strings.NewReader(`{"citizenId":"1101700207366","hackerField":"x"}`))
	req.Header.Set("Content-Type", "application/json")
	req.AddCookie(cookie)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	if w.Code != 422 {
		t.Fatalf("status = %d, want 422; body=%s", w.Code, w.Body.String())
	}
}

func TestCreateApplication_ValidDraftThenGet(t *testing.T) {
	r, fakeMail, _ := newTestRouter(t)
	cookie := loginAsNewUser(t, r, fakeMail, "draft-valid@example.com")

	body := validFormJSON()
	req := httptest.NewRequest(http.MethodPost, "/api/v1/applications", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.AddCookie(cookie)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	if w.Code != 200 {
		t.Fatalf("create status = %d, body=%s", w.Code, w.Body.String())
	}

	getReq := httptest.NewRequest(http.MethodGet, "/api/v1/applications/me", nil)
	getReq.AddCookie(cookie)
	getW := httptest.NewRecorder()
	r.ServeHTTP(getW, getReq)
	if getW.Code != 200 || !strings.Contains(getW.Body.String(), `"status":"DRAFT"`) {
		t.Fatalf("get status=%d body=%s, want DRAFT", getW.Code, getW.Body.String())
	}
}

func TestCreateApplication_DuplicateForSameUserReturns409(t *testing.T) {
	r, fakeMail, _ := newTestRouter(t)
	cookie := loginAsNewUser(t, r, fakeMail, "draft-duplicate@example.com")

	body := validFormJSON()

	req := httptest.NewRequest(http.MethodPost, "/api/v1/applications", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.AddCookie(cookie)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	if w.Code != 200 {
		t.Fatalf("first create status = %d, want 200; body=%s", w.Code, w.Body.String())
	}

	req2 := httptest.NewRequest(http.MethodPost, "/api/v1/applications", strings.NewReader(body))
	req2.Header.Set("Content-Type", "application/json")
	req2.AddCookie(cookie)
	w2 := httptest.NewRecorder()
	r.ServeHTTP(w2, req2)
	if w2.Code != 409 || !strings.Contains(w2.Body.String(), "DUPLICATE_APPLICATION") {
		t.Fatalf("second create status = %d, want 409 DUPLICATE_APPLICATION; body=%s", w2.Code, w2.Body.String())
	}
}

func validFormJSON() string {
	return `{
		"citizenId":"1101700207366","title":"นาย","firstName":"สมชาย","lastName":"ใจดี",
		"birthDate":"1990-01-01","phone":"0812345678","address":"123 หมู่ 1","provinceCode":"10",
		"isThaiCitizen":true,"disqualifyingStatuses":["NONE"],"isCompanyRelatedPerson":false,
		"hasSecuritiesOrBonds":false,"isClaimedAsTaxDependent":false,
		"annualIncome":"50000","annualPaymentToOthers":"0","financialAssetsTotal":"0",
		"totalCreditLimit":"0","annualLifeInsurancePremium":"0","hasCreditCard":false,
		"isRegisteredFarmer":false,"condominiumAreaSqm":"0","residentialLandAreaSqWa":"0",
		"totalLandAreaRai":"0","vehicleDeclaration":"NO_VEHICLE",
		"informationCertified":true,"privacyConsentAccepted":true
	}`
}

// The full citizen ID must never be stored or served back; only the last 4.
func TestGetMyApplication_DoesNotReturnFullCitizenID(t *testing.T) {
	r, fakeMail, _ := newTestRouter(t)
	cookie := loginAsNewUser(t, r, fakeMail, "cid-redact@example.com")

	req := httptest.NewRequest(http.MethodPost, "/api/v1/applications", strings.NewReader(validFormJSON()))
	req.Header.Set("Content-Type", "application/json")
	req.AddCookie(cookie)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	if w.Code != 200 {
		t.Fatalf("create status = %d, body=%s", w.Code, w.Body.String())
	}

	getReq := httptest.NewRequest(http.MethodGet, "/api/v1/applications/me", nil)
	getReq.AddCookie(cookie)
	getW := httptest.NewRecorder()
	r.ServeHTTP(getW, getReq)
	if strings.Contains(getW.Body.String(), "1101700207366") {
		t.Fatalf("response leaks the full citizen ID: %s", getW.Body.String())
	}
	if !strings.Contains(getW.Body.String(), `"citizenId":"7366"`) {
		t.Fatalf("expected citizenId to carry only the last 4 digits; body=%s", getW.Body.String())
	}
}

func TestCheckCitizenIDStatus_RejectsBadFormat(t *testing.T) {
	r, fakeMail, _ := newTestRouter(t)
	cookie := loginAsNewUser(t, r, fakeMail, "cid-status-bad@example.com")

	req := httptest.NewRequest(http.MethodGet, "/api/v1/citizen-id/status?citizenId=12345", nil)
	req.AddCookie(cookie)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	if w.Code != 422 {
		t.Fatalf("status = %d, want 422; body=%s", w.Code, w.Body.String())
	}
}

func TestCheckCitizenIDStatus_ExistsFalseWhenUnused(t *testing.T) {
	r, fakeMail, _ := newTestRouter(t)
	cookie := loginAsNewUser(t, r, fakeMail, "cid-status-unused@example.com")

	// A distinct 13-digit ID from validFormJSON()'s "1101700207366", so this
	// doesn't collide with the other tests that create an application.
	req := httptest.NewRequest(http.MethodGet, "/api/v1/citizen-id/status?citizenId=1101700207501", nil)
	req.AddCookie(cookie)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	if w.Code != 200 || !strings.Contains(w.Body.String(), `"exists":false`) {
		t.Fatalf("status=%d body=%s, want 200 exists:false", w.Code, w.Body.String())
	}
}

func TestCheckCitizenIDStatus_ExistsTrueAfterCreate(t *testing.T) {
	r, fakeMail, _ := newTestRouter(t)
	cookie := loginAsNewUser(t, r, fakeMail, "cid-status-used@example.com")

	createReq := httptest.NewRequest(http.MethodPost, "/api/v1/applications", strings.NewReader(validFormJSON()))
	createReq.Header.Set("Content-Type", "application/json")
	createReq.AddCookie(cookie)
	r.ServeHTTP(httptest.NewRecorder(), createReq)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/citizen-id/status?citizenId=1101700207366", nil)
	req.AddCookie(cookie)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	if w.Code != 200 || !strings.Contains(w.Body.String(), `"exists":true`) {
		t.Fatalf("status=%d body=%s, want 200 exists:true", w.Code, w.Body.String())
	}
	// The application's real status must never leak through this endpoint —
	// only whether the citizen ID exists at all.
	if strings.Contains(w.Body.String(), "status") {
		t.Fatalf("response leaks application status: %s", w.Body.String())
	}
}

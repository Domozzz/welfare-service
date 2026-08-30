package httpapi

import (
	"net/mail"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm/clause"

	"github.com/domozzz/welfare/internal/authotp"
	"github.com/domozzz/welfare/internal/mailer"
	"github.com/domozzz/welfare/internal/models"
	"github.com/domozzz/welfare/internal/session"
)

func normalizeEmail(raw string) (string, bool) {
	e := strings.ToLower(strings.TrimSpace(raw))
	if len(e) == 0 || len(e) > 254 {
		return "", false
	}
	parsed, err := mail.ParseAddress(e)
	if err != nil {
		return "", false
	}
	// Return the parsed address, not the raw input: "Foo <a@b.com>" must not
	// become a second identity for the same mailbox.
	return strings.ToLower(strings.TrimSpace(parsed.Address)), true
}

type otpRequestBody struct {
	Email string `json:"email"`
}

// isSuperAdminEmail reports whether the bypass in handleOTPRequest/
// handleOTPVerify applies to this address. Disabled (always false) unless an
// operator explicitly set SUPER_ADMIN_EMAIL.
func (d Deps) isSuperAdminEmail(normalizedEmail string) bool {
	return d.SuperAdminEmail != "" && normalizedEmail == d.SuperAdminEmail
}

// handleOTPRequest godoc
// @Summary Request an email OTP
// @Tags auth
// @Accept json
// @Produce json
// @Param body body otpRequestBody true "Email to send the OTP to"
// @Success 200 {object} map[string]string
// @Failure 422 {object} map[string]string
// @Failure 503 {object} map[string]string
// @Router /auth/email-otp/request [post]
func (d Deps) handleOTPRequest(c *gin.Context) {
	var body otpRequestBody
	if !BindStrictJSON(c, &body) {
		return
	}
	email, ok := normalizeEmail(body.Email)
	if !ok {
		c.JSON(422, gin.H{"error": "VALIDATION_ERROR", "field": "email", "message": "อีเมลไม่ถูกต้อง"})
		return
	}

	// The super-admin bypass account never gets a real emailed code (see
	// handleOTPVerify), so there's nothing to send here — just report the
	// same generic success the normal flow would.
	if d.isSuperAdminEmail(email) {
		c.JSON(200, gin.H{"message": "หากอีเมลนี้ถูกต้อง ระบบได้ส่งรหัสยืนยันไปแล้ว"})
		return
	}

	challengeID, code, err := d.OTP.CreateChallenge(c.Request.Context(), email, c.ClientIP())
	switch err {
	case nil:
		subject, bodyHTML := mailer.OTPEmail(code)
		if sendErr := d.Mail.Send(c.Request.Context(), email, subject, bodyHTML); sendErr != nil {
			_ = d.OTP.MarkSendFailed(c.Request.Context(), challengeID) // best-effort
			c.JSON(503, gin.H{"error": "SEND_FAILED"})
			return
		}
	case authotp.ErrRateLimited:
		// fall through to generic response to avoid enumeration signal
	default:
		c.JSON(500, gin.H{"error": "INTERNAL_ERROR"})
		return
	}
	c.JSON(200, gin.H{"message": "หากอีเมลนี้ถูกต้อง ระบบได้ส่งรหัสยืนยันไปแล้ว"})
}

type otpVerifyBody struct {
	Email   string `json:"email"`
	OtpCode string `json:"otpCode"`
}

// handleOTPVerify godoc
// @Summary Verify an email OTP and start a session
// @Description On success, sets a session cookie.
// @Tags auth
// @Accept json
// @Produce json
// @Param body body otpVerifyBody true "Email and OTP code"
// @Success 200 {object} map[string]string
// @Failure 422 {object} map[string]string
// @Router /auth/email-otp/verify [post]
func (d Deps) handleOTPVerify(c *gin.Context) {
	var body otpVerifyBody
	if !BindStrictJSON(c, &body) {
		return
	}
	email, ok := normalizeEmail(body.Email)
	if !ok || len(body.OtpCode) != 6 {
		c.JSON(422, gin.H{"error": "VALIDATION_ERROR", "message": "ข้อมูลไม่ถูกต้อง"})
		return
	}

	bypass := d.isSuperAdminEmail(email) && d.SuperAdminCode != "" && body.OtpCode == d.SuperAdminCode
	if !bypass {
		verified, err := d.OTP.VerifyChallenge(c.Request.Context(), email, body.OtpCode)
		if err != nil || !verified {
			c.JSON(422, gin.H{"error": "OTP_INVALID", "message": "รหัสยืนยันไม่ถูกต้องหรือหมดอายุ"})
			return
		}
	}

	user := models.User{Email: email, EmailNormalized: email}
	var onConflict clause.OnConflict
	if bypass {
		// Also promotes to ADMIN on the spot: the whole point of this
		// account is to bootstrap admin access without a separate manual
		// DB step, so it must not depend on one.
		user.Role = "ADMIN"
		onConflict = clause.OnConflict{
			Columns:   []clause.Column{{Name: "email_normalized"}},
			DoUpdates: clause.AssignmentColumns([]string{"role"}),
		}
	} else {
		user.Role = "USER"
		// A plain "already exists, nothing to change" upsert still needs a
		// DO UPDATE (not DO NOTHING) so Postgres returns the existing row's
		// id/role via RETURNING instead of silently affecting zero rows.
		onConflict = clause.OnConflict{
			Columns:   []clause.Column{{Name: "email_normalized"}},
			DoUpdates: clause.AssignmentColumns([]string{"email_normalized"}),
		}
	}
	if err := d.DB.WithContext(c.Request.Context()).Clauses(onConflict).Create(&user).Error; err != nil {
		c.JSON(500, gin.H{"error": "INTERNAL_ERROR"})
		return
	}
	userID, role := user.ID, user.Role

	ttl := 8 * time.Hour
	if role == "ADMIN" {
		ttl = 2 * time.Hour
	}
	token, err := d.Sessions.Create(c.Request.Context(), userID, role, ttl)
	if err != nil {
		c.JSON(500, gin.H{"error": "INTERNAL_ERROR"})
		return
	}
	session.SetCookie(c, token, ttl, d.CookieDomain)
	c.JSON(200, gin.H{"role": role})
}

// handleLogout godoc
// @Summary Log out the current session
// @Tags auth
// @Produce json
// @Security SessionCookie
// @Success 200 {object} map[string]string
// @Router /auth/logout [post]
func (d Deps) handleLogout(c *gin.Context) {
	token, _ := c.Cookie(session.CookieName)
	if token != "" {
		_ = d.Sessions.Revoke(c.Request.Context(), token)
	}
	session.ClearCookie(c, d.CookieDomain)
	c.JSON(200, gin.H{"message": "ออกจากระบบแล้ว"})
}

// handleMe godoc
// @Summary Get the current user's role and next action
// @Tags auth
// @Produce json
// @Security SessionCookie
// @Success 200 {object} map[string]string
// @Router /me [get]
func (d Deps) handleMe(c *gin.Context) {
	userID := c.GetString("userID")
	role := c.GetString("role")

	if role == "ADMIN" {
		c.JSON(200, gin.H{"role": role, "nextAction": "ADMIN_REVIEW_QUEUE"})
		return
	}

	var app models.Application
	err := d.DB.WithContext(c.Request.Context()).Where("user_id = ?", userID).First(&app).Error

	nextAction := "REGISTER"
	switch {
	case err != nil:
		nextAction = "REGISTER"
	case app.Status == "DRAFT":
		nextAction = "CONTINUE_REGISTRATION"
	case app.Status == "PENDING_REVIEW":
		nextAction = "WAIT_FOR_REVIEW"
	case app.Status == "APPROVED":
		nextAction = "SHOW_APPROVED"
	case app.Status == "REJECTED":
		nextAction = "SHOW_REJECTED"
	}
	c.JSON(200, gin.H{"role": role, "nextAction": nextAction})
}

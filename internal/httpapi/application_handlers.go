package httpapi

import (
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/domozzz/welfare/internal/application"
	"github.com/domozzz/welfare/internal/citizenid"
)

var registrationCutoff = time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)

// handleCheckCitizenIDStatus godoc
// @Summary Check whether a citizen ID is already registered to an application
// @Tags applications
// @Produce json
// @Security SessionCookie
// @Param citizenId query string true "13-digit Thai citizen ID"
// @Success 200 {object} map[string]interface{}
// @Failure 422 {object} map[string]string
// @Router /citizen-id/status [get]
func (d Deps) handleCheckCitizenIDStatus(c *gin.Context) {
	raw := c.Query("citizenId")
	normalizedID := citizenid.Normalize(raw)
	if !citizenid.ValidateChecksum(normalizedID) {
		c.JSON(422, gin.H{"error": "VALIDATION_ERROR", "field": "citizenId", "message": "เลขประจำตัวประชาชนไม่ถูกต้อง"})
		return
	}

	hash := citizenid.Hash(normalizedID, d.CitizenIDPepper)
	// Deliberately only reports existence, never the application's status:
	// that status (e.g. APPROVED/REJECTED) is another person's private welfare
	// data and must not be discoverable by anyone who merely knows their ID
	// number.
	var discard string
	err := d.Pool.QueryRow(c.Request.Context(),
		`select status from app_private.applications where citizen_id_hash = $1`, hash,
	).Scan(&discard)
	c.JSON(200, gin.H{"exists": err == nil})
}

func fieldErrorsResponse(c *gin.Context, errs []application.FieldError) {
	c.JSON(422, gin.H{"error": "VALIDATION_ERROR", "fields": errs})
}

// handleCreateApplication godoc
// @Summary Create a draft welfare application
// @Tags applications
// @Accept json
// @Produce json
// @Security SessionCookie
// @Param body body application.ApplicationForm true "Application form"
// @Success 200 {object} map[string]string
// @Failure 422 {object} map[string]interface{}
// @Failure 409 {object} map[string]string
// @Router /applications [post]
func (d Deps) handleCreateApplication(c *gin.Context) {
	var form application.ApplicationForm
	if !BindStrictJSON(c, &form) {
		return
	}
	if errs := application.Validate(form); len(errs) > 0 {
		fieldErrorsResponse(c, errs)
		return
	}

	userID := c.GetString("userID")
	normalizedID := citizenid.Normalize(form.CitizenID)
	hash := citizenid.Hash(normalizedID, d.CitizenIDPepper)
	last4 := citizenid.Last4(normalizedID)
	// Never persist the full citizen ID: only the hash and last 4 digits.
	formToStore := form
	formToStore.CitizenID = ""
	formJSON, _ := json.Marshal(formToStore)

	tag, err := d.Pool.Exec(c.Request.Context(),
		`insert into app_private.applications
		 (user_id, citizen_id_hash, citizen_id_last4, form, status)
		 values ($1, $2, $3, $4, 'DRAFT')
		 on conflict (user_id) do nothing`,
		userID, hash, last4, formJSON,
	)
	if err != nil {
		if isUniqueViolation(err) {
			c.JSON(409, gin.H{"error": "DUPLICATE_APPLICATION"})
			return
		}
		c.JSON(500, gin.H{"error": "INTERNAL_ERROR"})
		return
	}
	if tag.RowsAffected() == 0 {
		c.JSON(409, gin.H{"error": "DUPLICATE_APPLICATION"})
		return
	}
	c.JSON(200, gin.H{"message": "บันทึกร่างใบสมัครแล้ว"})
}

// handleUpdateApplication godoc
// @Summary Update the current user's draft application
// @Tags applications
// @Accept json
// @Produce json
// @Security SessionCookie
// @Param body body application.ApplicationForm true "Application form"
// @Success 200 {object} map[string]string
// @Failure 422 {object} map[string]interface{}
// @Failure 409 {object} map[string]string
// @Router /applications/me [put]
func (d Deps) handleUpdateApplication(c *gin.Context) {
	var form application.ApplicationForm
	if !BindStrictJSON(c, &form) {
		return
	}
	if errs := application.Validate(form); len(errs) > 0 {
		fieldErrorsResponse(c, errs)
		return
	}

	userID := c.GetString("userID")
	normalizedID := citizenid.Normalize(form.CitizenID)
	hash := citizenid.Hash(normalizedID, d.CitizenIDPepper)
	last4 := citizenid.Last4(normalizedID)
	// Never persist the full citizen ID: only the hash and last 4 digits.
	formToStore := form
	formToStore.CitizenID = ""
	formJSON, _ := json.Marshal(formToStore)

	tag, err := d.Pool.Exec(c.Request.Context(),
		`update app_private.applications
		 set citizen_id_hash = $2, citizen_id_last4 = $3, form = $4, updated_at = now()
		 where user_id = $1 and status = 'DRAFT'`,
		userID, hash, last4, formJSON,
	)
	if err != nil {
		if isUniqueViolation(err) {
			c.JSON(409, gin.H{"error": "DUPLICATE_APPLICATION"})
			return
		}
		c.JSON(500, gin.H{"error": "INTERNAL_ERROR"})
		return
	}
	if tag.RowsAffected() == 0 {
		c.JSON(409, gin.H{"error": "INVALID_STATE_TRANSITION"})
		return
	}
	c.JSON(200, gin.H{"message": "อัปเดตใบสมัครแล้ว"})
}

// handleGetMyApplication godoc
// @Summary Get the current user's application
// @Tags applications
// @Produce json
// @Security SessionCookie
// @Success 200 {object} map[string]interface{}
// @Failure 404 {object} map[string]string
// @Router /applications/me [get]
func (d Deps) handleGetMyApplication(c *gin.Context) {
	userID := c.GetString("userID")
	var (
		status          string
		applicationNo   *string
		formJSON        []byte
		version         int
		screeningResult *string
		citizenIDLast4  string
	)
	err := d.Pool.QueryRow(c.Request.Context(),
		`select status, application_no, form, version, screening_result, citizen_id_last4
		 from app_private.applications where user_id = $1`,
		userID,
	).Scan(&status, &applicationNo, &formJSON, &version, &screeningResult, &citizenIDLast4)
	if err != nil {
		c.JSON(404, gin.H{"error": "NOT_FOUND"})
		return
	}
	var form application.ApplicationForm
	_ = json.Unmarshal(formJSON, &form)
	// The stored form has no citizen ID; surface only the last 4 digits.
	form.CitizenID = citizenIDLast4
	c.JSON(200, gin.H{
		"status":          status,
		"applicationNo":   applicationNo,
		"version":         version,
		"screeningResult": screeningResult,
		"form":            form,
	})
}

// handleSubmitApplication godoc
// @Summary Submit the current user's draft application for review
// @Tags applications
// @Produce json
// @Security SessionCookie
// @Success 200 {object} map[string]string
// @Failure 422 {object} map[string]interface{}
// @Failure 409 {object} map[string]string
// @Router /applications/me/submit [post]
func (d Deps) handleSubmitApplication(c *gin.Context) {
	userID := c.GetString("userID")
	var formJSON []byte
	var status string
	err := d.Pool.QueryRow(c.Request.Context(),
		`select form, status from app_private.applications where user_id = $1`, userID,
	).Scan(&formJSON, &status)
	if err != nil {
		c.JSON(404, gin.H{"error": "NOT_FOUND"})
		return
	}
	if status != "DRAFT" {
		c.JSON(409, gin.H{"error": "INVALID_STATE_TRANSITION"})
		return
	}

	var form application.ApplicationForm
	_ = json.Unmarshal(formJSON, &form)
	// The full citizen ID is deliberately not persisted (hash + last4 only),
	// so it cannot be re-validated here; it was validated on create/update.
	errs := slices.DeleteFunc(application.Validate(form), func(e application.FieldError) bool {
		return e.Field == "citizenId"
	})
	if len(errs) > 0 {
		fieldErrorsResponse(c, errs)
		return
	}

	var docCount int
	_ = d.Pool.QueryRow(c.Request.Context(),
		`select count(distinct document_type) from app_private.documents d
		 join app_private.applications a on a.id = d.application_id
		 where a.user_id = $1 and d.document_type in ('ID_CARD_COPY','INCOME_EVIDENCE')`,
		userID,
	).Scan(&docCount)
	if docCount < 2 {
		c.JSON(422, gin.H{"error": "MISSING_REQUIRED_DOCUMENTS"})
		return
	}

	result, failedRules := application.Screen(form, registrationCutoff)
	failedJSON, _ := json.Marshal(failedRules)
	applicationNo := generateApplicationNo()

	tag, err := d.Pool.Exec(c.Request.Context(),
		`update app_private.applications
		 set status = 'PENDING_REVIEW', screening_result = $2, failed_rules = $3,
		     rule_set_version = $4, application_no = $5, submitted_at = now(),
		     version = version + 1, updated_at = now()
		 where user_id = $1 and status = 'DRAFT'`,
		userID, result, failedJSON, application.RuleSetVersion, applicationNo,
	)
	if err != nil || tag.RowsAffected() == 0 {
		c.JSON(409, gin.H{"error": "INVALID_STATE_TRANSITION"})
		return
	}
	c.JSON(200, gin.H{"message": "ส่งใบสมัครแล้ว รอการตรวจสอบ", "applicationNo": applicationNo})
}

func isUniqueViolation(err error) bool {
	return err != nil && containsPGCode(err, "23505")
}

func generateApplicationNo() string {
	buf := make([]byte, 4)
	_, _ = rand.Read(buf)
	return fmt.Sprintf("WF%d%02X%02X%02X%02X", time.Now().Year(), buf[0], buf[1], buf[2], buf[3])
}

func containsPGCode(err error, code string) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == code
}

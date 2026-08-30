package httpapi

import (
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/domozzz/welfare/internal/application"
	"github.com/domozzz/welfare/internal/citizenid"
)

var registrationCutoff = time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)

func fieldErrorsResponse(c *gin.Context, errs []application.FieldError) {
	c.JSON(422, gin.H{"error": "VALIDATION_ERROR", "fields": errs})
}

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
	hash := citizenid.Hash(normalizedID, c.MustGet("otpPepper").(string))
	last4 := citizenid.Last4(normalizedID)
	formJSON, _ := json.Marshal(form)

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
	hash := citizenid.Hash(normalizedID, c.MustGet("otpPepper").(string))
	last4 := citizenid.Last4(normalizedID)
	formJSON, _ := json.Marshal(form)

	tag, err := d.Pool.Exec(c.Request.Context(),
		`update app_private.applications
		 set citizen_id_hash = $2, citizen_id_last4 = $3, form = $4, updated_at = now()
		 where user_id = $1 and status = 'DRAFT'`,
		userID, hash, last4, formJSON,
	)
	if err != nil {
		c.JSON(500, gin.H{"error": "INTERNAL_ERROR"})
		return
	}
	if tag.RowsAffected() == 0 {
		c.JSON(409, gin.H{"error": "INVALID_STATE_TRANSITION"})
		return
	}
	c.JSON(200, gin.H{"message": "อัปเดตใบสมัครแล้ว"})
}

func (d Deps) handleGetMyApplication(c *gin.Context) {
	userID := c.GetString("userID")
	var (
		status          string
		applicationNo   *string
		formJSON        []byte
		version         int
		screeningResult *string
	)
	err := d.Pool.QueryRow(c.Request.Context(),
		`select status, application_no, form, version, screening_result
		 from app_private.applications where user_id = $1`,
		userID,
	).Scan(&status, &applicationNo, &formJSON, &version, &screeningResult)
	if err != nil {
		c.JSON(404, gin.H{"error": "NOT_FOUND"})
		return
	}
	var form application.ApplicationForm
	_ = json.Unmarshal(formJSON, &form)
	c.JSON(200, gin.H{
		"status":          status,
		"applicationNo":   applicationNo,
		"version":         version,
		"screeningResult": screeningResult,
		"form":            form,
	})
}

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
	if errs := application.Validate(form); len(errs) > 0 {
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

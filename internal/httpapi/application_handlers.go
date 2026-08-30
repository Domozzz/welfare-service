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
	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"github.com/domozzz/welfare/internal/application"
	"github.com/domozzz/welfare/internal/citizenid"
	"github.com/domozzz/welfare/internal/models"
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
	if !citizenid.ValidateFormat(normalizedID) {
		c.JSON(422, gin.H{"error": "VALIDATION_ERROR", "field": "citizenId", "message": "เลขประจำตัวประชาชนไม่ถูกต้อง"})
		return
	}

	hash := citizenid.Hash(normalizedID, d.CitizenIDPepper)
	// Deliberately only reports existence, never the application's status:
	// that status (e.g. APPROVED/REJECTED) is another person's private welfare
	// data and must not be discoverable by anyone who merely knows their ID
	// number.
	var app models.Application
	err := d.DB.WithContext(c.Request.Context()).Where("citizen_id_hash = ?", hash).First(&app).Error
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

	app := models.Application{
		UserID:         userID,
		CitizenIDHash:  &hash,
		CitizenIDLast4: &last4,
		Form:           formJSON,
		Status:         "DRAFT",
		Version:        1,
	}
	result := d.DB.WithContext(c.Request.Context()).
		Clauses(clause.OnConflict{Columns: []clause.Column{{Name: "user_id"}}, DoNothing: true}).
		Create(&app)
	if result.Error != nil {
		if isUniqueViolation(result.Error) {
			c.JSON(409, gin.H{"error": "DUPLICATE_APPLICATION"})
			return
		}
		c.JSON(500, gin.H{"error": "INTERNAL_ERROR"})
		return
	}
	if result.RowsAffected == 0 {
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

	result := d.DB.WithContext(c.Request.Context()).Model(&models.Application{}).
		Where("user_id = ? AND status = ?", userID, "DRAFT").
		Updates(map[string]any{
			"citizen_id_hash":  hash,
			"citizen_id_last4": last4,
			"form":             formJSON,
		})
	if result.Error != nil {
		if isUniqueViolation(result.Error) {
			c.JSON(409, gin.H{"error": "DUPLICATE_APPLICATION"})
			return
		}
		c.JSON(500, gin.H{"error": "INTERNAL_ERROR"})
		return
	}
	if result.RowsAffected == 0 {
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

	var app models.Application
	if err := d.DB.WithContext(c.Request.Context()).Where("user_id = ?", userID).First(&app).Error; err != nil {
		c.JSON(404, gin.H{"error": "NOT_FOUND"})
		return
	}

	var form application.ApplicationForm
	_ = json.Unmarshal(app.Form, &form)
	// The stored form has no citizen ID; surface only the last 4 digits.
	if app.CitizenIDLast4 != nil {
		form.CitizenID = *app.CitizenIDLast4
	}
	c.JSON(200, gin.H{
		"status":          app.Status,
		"applicationNo":   app.ApplicationNo,
		"version":         app.Version,
		"screeningResult": app.ScreeningResult,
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
	ctx := c.Request.Context()

	var app models.Application
	if err := d.DB.WithContext(ctx).Where("user_id = ?", userID).First(&app).Error; err != nil {
		c.JSON(404, gin.H{"error": "NOT_FOUND"})
		return
	}
	if app.Status != "DRAFT" {
		c.JSON(409, gin.H{"error": "INVALID_STATE_TRANSITION"})
		return
	}

	var form application.ApplicationForm
	_ = json.Unmarshal(app.Form, &form)
	// The full citizen ID is deliberately not persisted (hash + last4 only),
	// so it cannot be re-validated here; it was validated on create/update.
	errs := slices.DeleteFunc(application.Validate(form), func(e application.FieldError) bool {
		return e.Field == "citizenId"
	})
	if len(errs) > 0 {
		fieldErrorsResponse(c, errs)
		return
	}

	var docCount int64
	d.DB.WithContext(ctx).Model(&models.Document{}).
		Distinct("document_type").
		Where("application_id = ? AND document_type IN ?", app.ID, []string{"ID_CARD_COPY", "INCOME_EVIDENCE"}).
		Count(&docCount)
	if docCount < 2 {
		c.JSON(422, gin.H{"error": "MISSING_REQUIRED_DOCUMENTS"})
		return
	}

	result, failedRules := application.Screen(form, registrationCutoff)
	failedJSON, _ := json.Marshal(failedRules)
	applicationNo := generateApplicationNo()

	execResult := d.DB.WithContext(ctx).Model(&models.Application{}).
		Where("user_id = ? AND status = ?", userID, "DRAFT").
		Updates(map[string]any{
			"status":           "PENDING_REVIEW",
			"screening_result": result,
			"failed_rules":     failedJSON,
			"rule_set_version": application.RuleSetVersion,
			"application_no":   applicationNo,
			"submitted_at":     time.Now(),
			"version":          gorm.Expr("version + 1"),
		})
	if execResult.Error != nil || execResult.RowsAffected == 0 {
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

// containsPGCode still checks for the underlying *pgconn.PgError: GORM's
// postgres driver runs on pgx under the hood and passes its errors through
// unchanged (TranslateError is left off in dbtx.NewDB), so errors.As keeps
// working exactly like it did against pgxpool.
func containsPGCode(err error, code string) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == code
}

package httpapi

import (
	"encoding/json"
	"errors"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"github.com/domozzz/welfare/internal/application"
	"github.com/domozzz/welfare/internal/models"
)

// errAbortTx is a sentinel used only to make (*gorm.DB).Transaction roll back
// when a handler has already decided the HTTP outcome itself (via a status
// variable) — it is never surfaced to the caller as a real error.
var errAbortTx = errors.New("abort transaction")

// handleAdminSummary godoc
// @Summary Get application counts by status
// @Tags admin
// @Produce json
// @Security SessionCookie
// @Success 200 {object} map[string]interface{}
// @Router /admin/dashboard/summary [get]
func (d Deps) handleAdminSummary(c *gin.Context) {
	type statusCount struct {
		Status string
		Count  int
	}
	var rows []statusCount
	if err := d.DB.WithContext(c.Request.Context()).Model(&models.Application{}).
		Select("status, count(*) as count").
		Group("status").
		Scan(&rows).Error; err != nil {
		c.JSON(500, gin.H{"error": "INTERNAL_ERROR"})
		return
	}
	counts := map[string]int{}
	for _, r := range rows {
		counts[r.Status] = r.Count
	}
	c.JSON(200, gin.H{"counts": counts})
}

// handleAdminListApplications godoc
// @Summary List applications by status
// @Tags admin
// @Produce json
// @Security SessionCookie
// @Param status query string false "Application status" default(PENDING_REVIEW)
// @Success 200 {object} map[string]interface{}
// @Router /admin/applications [get]
func (d Deps) handleAdminListApplications(c *gin.Context) {
	status := c.DefaultQuery("status", "PENDING_REVIEW")

	type queueRow struct {
		ID            string     `json:"id"`
		ApplicationNo *string    `json:"applicationNo"`
		Status        string     `json:"status"`
		SubmittedAt   *time.Time `json:"submittedAt"`
		Email         string     `json:"email"`
	}
	results := []queueRow{}
	err := d.DB.WithContext(c.Request.Context()).Model(&models.Application{}).
		Select(`app_private.applications.id, app_private.applications.application_no,
		        app_private.applications.status, app_private.applications.submitted_at,
		        app_private.users.email`).
		Joins("JOIN app_private.users ON app_private.users.id = app_private.applications.user_id").
		Where("app_private.applications.status = ?", status).
		Order("app_private.applications.submitted_at ASC NULLS LAST").
		Scan(&results).Error
	if err != nil {
		c.JSON(500, gin.H{"error": "INTERNAL_ERROR"})
		return
	}
	c.JSON(200, gin.H{"applications": results})
}

// handleAdminGetApplication godoc
// @Summary Get an application's full detail, including documents
// @Tags admin
// @Produce json
// @Security SessionCookie
// @Param id path string true "Application ID"
// @Success 200 {object} map[string]interface{}
// @Failure 404 {object} map[string]string
// @Router /admin/applications/{id} [get]
func (d Deps) handleAdminGetApplication(c *gin.Context) {
	id := c.Param("id")
	ctx := c.Request.Context()

	var app models.Application
	if err := d.DB.WithContext(ctx).Where("id = ?", id).First(&app).Error; err != nil {
		c.JSON(404, gin.H{"error": "NOT_FOUND"})
		return
	}
	var user models.User
	_ = d.DB.WithContext(ctx).Where("id = ?", app.UserID).First(&user).Error

	var form application.ApplicationForm
	_ = json.Unmarshal(app.Form, &form)
	// The stored form has no citizen ID; surface only the last 4 digits.
	if app.CitizenIDLast4 != nil {
		form.CitizenID = *app.CitizenIDLast4
	}
	var failedRules []string
	_ = json.Unmarshal(app.FailedRules, &failedRules)
	// A PASS screening stores a JSON null (nil slice marshaled with no
	// failures); normalize to [] so API consumers always get an array.
	if failedRules == nil {
		failedRules = []string{}
	}

	var documents []models.Document
	d.DB.WithContext(ctx).Where("application_id = ?", app.ID).Find(&documents)
	type doc struct {
		ID         string `json:"id"`
		Type       string `json:"documentType"`
		MimeType   string `json:"mimeType"`
		SizeBytes  int64  `json:"sizeBytes"`
		ScanStatus string `json:"scanStatus"`
	}
	docs := make([]doc, 0, len(documents))
	for _, d := range documents {
		docs = append(docs, doc{ID: d.ID, Type: d.DocumentType, MimeType: d.MimeType, SizeBytes: d.SizeBytes, ScanStatus: d.ScanStatus})
	}

	c.JSON(200, gin.H{
		"status": app.Status, "version": app.Version, "email": user.Email,
		"screeningResult": app.ScreeningResult, "failedRules": failedRules,
		"form": form, "documents": docs,
	})
}

// handleAdminDocumentURL godoc
// @Summary Get a short-lived presigned URL for a document
// @Tags admin
// @Produce json
// @Security SessionCookie
// @Param id path string true "Application ID"
// @Param documentId path string true "Document ID"
// @Success 200 {object} map[string]interface{}
// @Failure 404 {object} map[string]string
// @Router /admin/applications/{id}/documents/{documentId}/access-url [get]
func (d Deps) handleAdminDocumentURL(c *gin.Context) {
	applicationID := c.Param("id")
	documentID := c.Param("documentId")

	var doc models.Document
	if err := d.DB.WithContext(c.Request.Context()).
		Where("id = ? AND application_id = ?", documentID, applicationID).
		First(&doc).Error; err != nil {
		c.JSON(404, gin.H{"error": "NOT_FOUND"})
		return
	}
	url, err := d.Store.PresignGet(c.Request.Context(), doc.ObjectKey, 5*time.Minute)
	if err != nil {
		c.JSON(500, gin.H{"error": "INTERNAL_ERROR"})
		return
	}
	c.JSON(200, gin.H{"url": url, "expiresInSeconds": 300})
}

// handleAdminDeleteApplication godoc
// @Summary Permanently delete an application and its documents (dev/test utility)
// @Tags admin
// @Produce json
// @Security SessionCookie
// @Param id path string true "Application ID"
// @Success 200 {object} map[string]string
// @Failure 404 {object} map[string]string
// @Router /admin/applications/{id} [delete]
//
// ponytail: this bypasses the normal DRAFT/PENDING_REVIEW/APPROVED/REJECTED
// workflow entirely and hard-deletes citizen data with no audit trail — it
// exists only so a developer can reset a test account's one-application-per-user
// constraint locally without burning another OTP email. Do not expose this in
// a real deployment; a production system would need retention/audit rules
// around deleting welfare records, which this endpoint deliberately skips.
func (d Deps) handleAdminDeleteApplication(c *gin.Context) {
	applicationID := c.Param("id")
	ctx := c.Request.Context()

	var documents []models.Document
	d.DB.WithContext(ctx).Where("application_id = ?", applicationID).Find(&documents)
	objectKeys := make([]string, len(documents))
	for i, doc := range documents {
		objectKeys[i] = doc.ObjectKey
	}

	notFound := false
	err := d.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("application_id = ?", applicationID).Delete(&models.NotificationOutbox{}).Error; err != nil {
			return err
		}
		if err := tx.Where("application_id = ?", applicationID).Delete(&models.ApplicationReview{}).Error; err != nil {
			return err
		}
		if err := tx.Where("application_id = ?", applicationID).Delete(&models.Document{}).Error; err != nil {
			return err
		}
		result := tx.Where("id = ?", applicationID).Delete(&models.Application{})
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected == 0 {
			notFound = true
			return errAbortTx
		}
		return nil
	})
	if notFound {
		c.JSON(404, gin.H{"error": "NOT_FOUND"})
		return
	}
	if err != nil {
		c.JSON(500, gin.H{"error": "INTERNAL_ERROR"})
		return
	}

	for _, key := range objectKeys {
		_ = d.Store.Delete(ctx, key)
	}
	c.JSON(200, gin.H{"message": "ลบใบสมัครแล้ว"})
}

type approveBody struct {
	ExpectedVersion int    `json:"expectedVersion"`
	Note            string `json:"note"`
}

// handleAdminApprove godoc
// @Summary Approve a pending application
// @Tags admin
// @Accept json
// @Produce json
// @Security SessionCookie
// @Param id path string true "Application ID"
// @Param body body approveBody true "Optimistic-lock version and review note"
// @Success 200 {object} map[string]string
// @Failure 404 {object} map[string]string
// @Failure 409 {object} map[string]string
// @Router /admin/applications/{id}/approve [post]
func (d Deps) handleAdminApprove(c *gin.Context) {
	var body approveBody
	if !BindStrictJSON(c, &body) {
		return
	}
	applicationID := c.Param("id")
	adminID := c.GetString("userID")
	ctx := c.Request.Context()

	var outcome string
	err := d.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var app models.Application
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			Where("id = ?", applicationID).First(&app).Error; err != nil {
			outcome = "not_found"
			return err
		}
		if app.Version != body.ExpectedVersion {
			outcome = "version_conflict"
			return errAbortTx
		}
		if app.Status != "PENDING_REVIEW" {
			outcome = "invalid_state"
			return errAbortTx
		}

		newVersion := app.Version + 1
		now := time.Now()
		if err := tx.Model(&app).Updates(map[string]any{
			"status": "APPROVED", "approved_at": &now, "approved_by": adminID, "version": newVersion,
		}).Error; err != nil {
			return err
		}

		review := models.ApplicationReview{
			ApplicationID: applicationID, AdminID: adminID, Decision: "APPROVED", Note: body.Note, Version: newVersion,
		}
		if err := tx.Create(&review).Error; err != nil {
			return err
		}

		outbox := models.NotificationOutbox{
			ApplicationID: applicationID, EventType: "APPLICATION_APPROVED_EMAIL",
			Payload: []byte("{}"), Status: "PENDING", NextAttemptAt: time.Now(),
		}
		return tx.Create(&outbox).Error
	})

	switch outcome {
	case "not_found":
		c.JSON(404, gin.H{"error": "NOT_FOUND"})
		return
	case "version_conflict":
		c.JSON(409, gin.H{"error": "APPLICATION_VERSION_CONFLICT"})
		return
	case "invalid_state":
		c.JSON(409, gin.H{"error": "INVALID_STATE_TRANSITION"})
		return
	}
	if err != nil {
		c.JSON(500, gin.H{"error": "INTERNAL_ERROR"})
		return
	}
	c.JSON(200, gin.H{"message": "อนุมัติใบสมัครแล้ว"})
}

type rejectBody struct {
	ExpectedVersion int    `json:"expectedVersion"`
	Note            string `json:"note"`
}

// handleAdminReject godoc
// @Summary Reject a pending application
// @Tags admin
// @Accept json
// @Produce json
// @Security SessionCookie
// @Param id path string true "Application ID"
// @Param body body rejectBody true "Optimistic-lock version and review note"
// @Success 200 {object} map[string]string
// @Failure 404 {object} map[string]string
// @Failure 409 {object} map[string]string
// @Router /admin/applications/{id}/reject [post]
func (d Deps) handleAdminReject(c *gin.Context) {
	var body rejectBody
	if !BindStrictJSON(c, &body) {
		return
	}
	applicationID := c.Param("id")
	adminID := c.GetString("userID")
	ctx := c.Request.Context()

	var outcome string
	err := d.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var app models.Application
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			Where("id = ?", applicationID).First(&app).Error; err != nil {
			outcome = "not_found"
			return err
		}
		if app.Version != body.ExpectedVersion {
			outcome = "version_conflict"
			return errAbortTx
		}
		if app.Status != "PENDING_REVIEW" {
			outcome = "invalid_state"
			return errAbortTx
		}

		newVersion := app.Version + 1
		if err := tx.Model(&app).Updates(map[string]any{
			"status": "REJECTED", "version": newVersion,
		}).Error; err != nil {
			return err
		}

		review := models.ApplicationReview{
			ApplicationID: applicationID, AdminID: adminID, Decision: "REJECTED", Note: body.Note, Version: newVersion,
		}
		if err := tx.Create(&review).Error; err != nil {
			return err
		}

		payload, _ := json.Marshal(map[string]string{"note": body.Note})
		outbox := models.NotificationOutbox{
			ApplicationID: applicationID, EventType: "APPLICATION_REJECTED_EMAIL",
			Payload: payload, Status: "PENDING", NextAttemptAt: time.Now(),
		}
		return tx.Create(&outbox).Error
	})

	switch outcome {
	case "not_found":
		c.JSON(404, gin.H{"error": "NOT_FOUND"})
		return
	case "version_conflict":
		c.JSON(409, gin.H{"error": "APPLICATION_VERSION_CONFLICT"})
		return
	case "invalid_state":
		c.JSON(409, gin.H{"error": "INVALID_STATE_TRANSITION"})
		return
	}
	if err != nil {
		c.JSON(500, gin.H{"error": "INTERNAL_ERROR"})
		return
	}
	c.JSON(200, gin.H{"message": "ปฏิเสธใบสมัครแล้ว"})
}

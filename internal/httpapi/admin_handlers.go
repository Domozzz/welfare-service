package httpapi

import (
	"encoding/json"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/domozzz/welfare/internal/application"
)

// handleAdminSummary godoc
// @Summary Get application counts by status
// @Tags admin
// @Produce json
// @Security SessionCookie
// @Success 200 {object} map[string]interface{}
// @Router /admin/dashboard/summary [get]
func (d Deps) handleAdminSummary(c *gin.Context) {
	rows, err := d.Pool.Query(c.Request.Context(),
		`select status, count(*) from app_private.applications group by status`)
	if err != nil {
		c.JSON(500, gin.H{"error": "INTERNAL_ERROR"})
		return
	}
	defer rows.Close()
	counts := map[string]int{}
	for rows.Next() {
		var status string
		var n int
		_ = rows.Scan(&status, &n)
		counts[status] = n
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
	rows, err := d.Pool.Query(c.Request.Context(),
		`select a.id, a.application_no, a.status, a.submitted_at, u.email
		 from app_private.applications a
		 join app_private.users u on u.id = a.user_id
		 where a.status = $1
		 order by a.submitted_at asc nulls last`,
		status,
	)
	if err != nil {
		c.JSON(500, gin.H{"error": "INTERNAL_ERROR"})
		return
	}
	defer rows.Close()

	type row struct {
		ID            string     `json:"id"`
		ApplicationNo *string    `json:"applicationNo"`
		Status        string     `json:"status"`
		SubmittedAt   *time.Time `json:"submittedAt"`
		Email         string     `json:"email"`
	}
	results := []row{}
	for rows.Next() {
		var r row
		if err := rows.Scan(&r.ID, &r.ApplicationNo, &r.Status, &r.SubmittedAt, &r.Email); err != nil {
			c.JSON(500, gin.H{"error": "INTERNAL_ERROR"})
			return
		}
		results = append(results, r)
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
	var (
		formJSON        []byte
		status          string
		version         int
		screeningResult *string
		failedRulesJSON []byte
		email           string
		citizenIDLast4  string
	)
	err := d.Pool.QueryRow(c.Request.Context(),
		`select a.form, a.status, a.version, a.screening_result, a.failed_rules, u.email, a.citizen_id_last4
		 from app_private.applications a join app_private.users u on u.id = a.user_id
		 where a.id = $1`,
		id,
	).Scan(&formJSON, &status, &version, &screeningResult, &failedRulesJSON, &email, &citizenIDLast4)
	if err != nil {
		c.JSON(404, gin.H{"error": "NOT_FOUND"})
		return
	}

	var form application.ApplicationForm
	_ = json.Unmarshal(formJSON, &form)
	// The stored form has no citizen ID; surface only the last 4 digits.
	form.CitizenID = citizenIDLast4
	var failedRules []string
	_ = json.Unmarshal(failedRulesJSON, &failedRules)
	// A PASS screening stores a JSON null (nil slice marshaled with no
	// failures); normalize to [] so API consumers always get an array.
	if failedRules == nil {
		failedRules = []string{}
	}

	docRows, _ := d.Pool.Query(c.Request.Context(),
		`select id, document_type, mime_type, size_bytes, scan_status from app_private.documents where application_id = $1`, id)
	defer docRows.Close()
	type doc struct {
		ID         string `json:"id"`
		Type       string `json:"documentType"`
		MimeType   string `json:"mimeType"`
		SizeBytes  int64  `json:"sizeBytes"`
		ScanStatus string `json:"scanStatus"`
	}
	docs := []doc{}
	for docRows.Next() {
		var dd doc
		_ = docRows.Scan(&dd.ID, &dd.Type, &dd.MimeType, &dd.SizeBytes, &dd.ScanStatus)
		docs = append(docs, dd)
	}

	c.JSON(200, gin.H{
		"status": status, "version": version, "email": email,
		"screeningResult": screeningResult, "failedRules": failedRules,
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
	var objectKey string
	err := d.Pool.QueryRow(c.Request.Context(),
		`select object_key from app_private.documents where id = $1 and application_id = $2`,
		documentID, applicationID,
	).Scan(&objectKey)
	if err != nil {
		c.JSON(404, gin.H{"error": "NOT_FOUND"})
		return
	}
	url, err := d.Store.PresignGet(c.Request.Context(), objectKey, 5*time.Minute)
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

	rows, err := d.Pool.Query(c.Request.Context(),
		`select object_key from app_private.documents where application_id = $1`, applicationID)
	if err != nil {
		c.JSON(500, gin.H{"error": "INTERNAL_ERROR"})
		return
	}
	var objectKeys []string
	for rows.Next() {
		var key string
		if err := rows.Scan(&key); err != nil {
			rows.Close()
			c.JSON(500, gin.H{"error": "INTERNAL_ERROR"})
			return
		}
		objectKeys = append(objectKeys, key)
	}
	rows.Close()

	tx, err := d.Pool.Begin(c.Request.Context())
	if err != nil {
		c.JSON(500, gin.H{"error": "INTERNAL_ERROR"})
		return
	}
	defer tx.Rollback(c.Request.Context())

	if _, err := tx.Exec(c.Request.Context(),
		`delete from app_private.notification_outbox where application_id = $1`, applicationID,
	); err != nil {
		c.JSON(500, gin.H{"error": "INTERNAL_ERROR"})
		return
	}
	if _, err := tx.Exec(c.Request.Context(),
		`delete from app_private.application_reviews where application_id = $1`, applicationID,
	); err != nil {
		c.JSON(500, gin.H{"error": "INTERNAL_ERROR"})
		return
	}
	if _, err := tx.Exec(c.Request.Context(),
		`delete from app_private.documents where application_id = $1`, applicationID,
	); err != nil {
		c.JSON(500, gin.H{"error": "INTERNAL_ERROR"})
		return
	}
	tag, err := tx.Exec(c.Request.Context(),
		`delete from app_private.applications where id = $1`, applicationID,
	)
	if err != nil {
		c.JSON(500, gin.H{"error": "INTERNAL_ERROR"})
		return
	}
	if tag.RowsAffected() == 0 {
		c.JSON(404, gin.H{"error": "NOT_FOUND"})
		return
	}
	if err := tx.Commit(c.Request.Context()); err != nil {
		c.JSON(500, gin.H{"error": "INTERNAL_ERROR"})
		return
	}

	for _, key := range objectKeys {
		_ = d.Store.Delete(c.Request.Context(), key)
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

	tx, err := d.Pool.Begin(c.Request.Context())
	if err != nil {
		c.JSON(500, gin.H{"error": "INTERNAL_ERROR"})
		return
	}
	defer tx.Rollback(c.Request.Context())

	var status string
	var version int
	err = tx.QueryRow(c.Request.Context(),
		`select status, version from app_private.applications where id = $1 for update`,
		applicationID,
	).Scan(&status, &version)
	if err != nil {
		c.JSON(404, gin.H{"error": "NOT_FOUND"})
		return
	}
	if version != body.ExpectedVersion {
		c.JSON(409, gin.H{"error": "APPLICATION_VERSION_CONFLICT"})
		return
	}
	if status != "PENDING_REVIEW" {
		c.JSON(409, gin.H{"error": "INVALID_STATE_TRANSITION"})
		return
	}

	newVersion := version + 1
	_, err = tx.Exec(c.Request.Context(),
		`update app_private.applications
		 set status = 'APPROVED', approved_at = now(), approved_by = $2, version = $3, updated_at = now()
		 where id = $1`,
		applicationID, adminID, newVersion,
	)
	if err != nil {
		c.JSON(500, gin.H{"error": "INTERNAL_ERROR"})
		return
	}

	_, err = tx.Exec(c.Request.Context(),
		`insert into app_private.application_reviews (application_id, admin_id, decision, note, version)
		 values ($1, $2, 'APPROVED', $3, $4)`,
		applicationID, adminID, body.Note, newVersion,
	)
	if err != nil {
		c.JSON(500, gin.H{"error": "INTERNAL_ERROR"})
		return
	}

	_, err = tx.Exec(c.Request.Context(),
		`insert into app_private.notification_outbox (application_id, event_type, payload)
		 values ($1, 'APPLICATION_APPROVED_EMAIL', '{}'::jsonb)`,
		applicationID,
	)
	if err != nil {
		c.JSON(500, gin.H{"error": "INTERNAL_ERROR"})
		return
	}

	if err := tx.Commit(c.Request.Context()); err != nil {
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

	tx, err := d.Pool.Begin(c.Request.Context())
	if err != nil {
		c.JSON(500, gin.H{"error": "INTERNAL_ERROR"})
		return
	}
	defer tx.Rollback(c.Request.Context())

	var status string
	var version int
	err = tx.QueryRow(c.Request.Context(),
		`select status, version from app_private.applications where id = $1 for update`,
		applicationID,
	).Scan(&status, &version)
	if err != nil {
		c.JSON(404, gin.H{"error": "NOT_FOUND"})
		return
	}
	if version != body.ExpectedVersion {
		c.JSON(409, gin.H{"error": "APPLICATION_VERSION_CONFLICT"})
		return
	}
	if status != "PENDING_REVIEW" {
		c.JSON(409, gin.H{"error": "INVALID_STATE_TRANSITION"})
		return
	}

	newVersion := version + 1
	if _, err := tx.Exec(c.Request.Context(),
		`update app_private.applications set status = 'REJECTED', version = $2, updated_at = now() where id = $1`,
		applicationID, newVersion,
	); err != nil {
		c.JSON(500, gin.H{"error": "INTERNAL_ERROR"})
		return
	}
	if _, err := tx.Exec(c.Request.Context(),
		`insert into app_private.application_reviews (application_id, admin_id, decision, note, version)
		 values ($1, $2, 'REJECTED', $3, $4)`,
		applicationID, adminID, body.Note, newVersion,
	); err != nil {
		c.JSON(500, gin.H{"error": "INTERNAL_ERROR"})
		return
	}

	if _, err := tx.Exec(c.Request.Context(),
		`insert into app_private.notification_outbox (application_id, event_type, payload)
		 values ($1, 'APPLICATION_REJECTED_EMAIL', jsonb_build_object('note', $2::text))`,
		applicationID, body.Note,
	); err != nil {
		c.JSON(500, gin.H{"error": "INTERNAL_ERROR"})
		return
	}

	if err := tx.Commit(c.Request.Context()); err != nil {
		c.JSON(500, gin.H{"error": "INTERNAL_ERROR"})
		return
	}
	c.JSON(200, gin.H{"message": "ปฏิเสธใบสมัครแล้ว"})
}

package httpapi

import (
	"encoding/json"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/domozzz/welfare/internal/application"
)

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
	var results []row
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

func (d Deps) handleAdminGetApplication(c *gin.Context) {
	id := c.Param("id")
	var (
		formJSON        []byte
		status          string
		version         int
		screeningResult *string
		failedRulesJSON []byte
		email           string
	)
	err := d.Pool.QueryRow(c.Request.Context(),
		`select a.form, a.status, a.version, a.screening_result, a.failed_rules, u.email
		 from app_private.applications a join app_private.users u on u.id = a.user_id
		 where a.id = $1`,
		id,
	).Scan(&formJSON, &status, &version, &screeningResult, &failedRulesJSON, &email)
	if err != nil {
		c.JSON(404, gin.H{"error": "NOT_FOUND"})
		return
	}

	var form application.ApplicationForm
	_ = json.Unmarshal(formJSON, &form)
	var failedRules []string
	_ = json.Unmarshal(failedRulesJSON, &failedRules)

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
	var docs []doc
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

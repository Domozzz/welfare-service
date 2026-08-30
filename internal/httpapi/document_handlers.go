package httpapi

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

const maxDocBytes = 10 << 20 // 10 MiB

var allowedMimeTypes = map[string]string{
	"application/pdf": "pdf",
	"image/jpeg":      "jpg",
	"image/png":       "png",
}

var singlePerType = map[string]bool{"ID_CARD_COPY": true, "INCOME_EVIDENCE": true}

// handleUploadDocument godoc
// @Summary Upload a document for the current user's draft application
// @Tags applications
// @Accept multipart/form-data
// @Produce json
// @Security SessionCookie
// @Param documentType formData string true "ID_CARD_COPY, INCOME_EVIDENCE, or OTHER"
// @Param file formData file true "PDF, JPEG, or PNG, max 10 MiB"
// @Success 200 {object} map[string]string
// @Failure 422 {object} map[string]string
// @Failure 409 {object} map[string]string
// @Router /applications/me/documents [post]
func (d Deps) handleUploadDocument(c *gin.Context) {
	userID := c.GetString("userID")

	var appID, status string
	err := d.DB.WithContext(c.Request.Context()).Raw(
		`select id, status from app_private.applications where user_id = ?`, userID,
	).Row().Scan(&appID, &status)
	if err != nil {
		c.JSON(404, gin.H{"error": "NOT_FOUND"})
		return
	}
	if status != "DRAFT" {
		c.JSON(409, gin.H{"error": "INVALID_STATE_TRANSITION"})
		return
	}

	docType := c.PostForm("documentType")
	if docType != "ID_CARD_COPY" && docType != "INCOME_EVIDENCE" && docType != "OTHER" {
		c.JSON(422, gin.H{"error": "VALIDATION_ERROR", "field": "documentType"})
		return
	}

	var existingCount int
	_ = d.DB.WithContext(c.Request.Context()).Raw(
		`select count(*) from app_private.documents where application_id = ?`, appID,
	).Row().Scan(&existingCount)
	if existingCount >= 5 {
		c.JSON(422, gin.H{"error": "TOO_MANY_DOCUMENTS"})
		return
	}

	fileHeader, err := c.FormFile("file")
	if err != nil {
		c.JSON(422, gin.H{"error": "VALIDATION_ERROR", "field": "file"})
		return
	}
	if fileHeader.Size > maxDocBytes {
		c.JSON(422, gin.H{"error": "FILE_TOO_LARGE"})
		return
	}
	contentType := fileHeader.Header.Get("Content-Type")
	ext, allowed := allowedMimeTypes[contentType]
	if !allowed {
		c.JSON(422, gin.H{"error": "UNSUPPORTED_FILE_TYPE"})
		return
	}

	f, err := fileHeader.Open()
	if err != nil {
		c.JSON(500, gin.H{"error": "INTERNAL_ERROR"})
		return
	}
	defer f.Close()

	hasher := sha256.New()
	buf, err := io.ReadAll(io.TeeReader(f, hasher))
	if err != nil {
		c.JSON(500, gin.H{"error": "INTERNAL_ERROR"})
		return
	}
	fileHash := hex.EncodeToString(hasher.Sum(nil))
	objectKey := fmt.Sprintf("welfare/applications/%s/%s.%s", appID, uuid.NewString(), ext)

	if err := d.Store.Put(c.Request.Context(), objectKey, bytes.NewReader(buf), int64(len(buf)), contentType); err != nil {
		c.JSON(500, gin.H{"error": "INTERNAL_ERROR"})
		return
	}

	var documentID string
	err = d.DB.WithContext(c.Request.Context()).Raw(
		`insert into app_private.documents
		 (application_id, document_type, object_key, file_hash, size_bytes, mime_type)
		 values (?, ?, ?, ?, ?, ?)
		 returning id`,
		appID, docType, objectKey, fileHash, len(buf), contentType,
	).Row().Scan(&documentID)
	if err != nil {
		_ = d.Store.Delete(c.Request.Context(), objectKey)
		if singlePerType[docType] && isUniqueViolation(err) {
			c.JSON(409, gin.H{"error": "DOCUMENT_TYPE_ALREADY_UPLOADED"})
			return
		}
		c.JSON(500, gin.H{"error": "INTERNAL_ERROR"})
		return
	}
	c.JSON(200, gin.H{"message": "อัปโหลดเอกสารแล้ว", "objectKey": objectKey, "documentId": documentID})
}

// handleDeleteDocument godoc
// @Summary Delete a document from the current user's draft application
// @Tags applications
// @Produce json
// @Security SessionCookie
// @Param documentId path string true "Document ID"
// @Success 200 {object} map[string]string
// @Failure 404 {object} map[string]string
// @Failure 409 {object} map[string]string
// @Router /applications/me/documents/{documentId} [delete]
func (d Deps) handleDeleteDocument(c *gin.Context) {
	userID := c.GetString("userID")
	documentID := c.Param("documentId")

	var objectKey, status string
	err := d.DB.WithContext(c.Request.Context()).Raw(
		`select doc.object_key, a.status from app_private.documents doc
		 join app_private.applications a on a.id = doc.application_id
		 where doc.id = ? and a.user_id = ?`,
		documentID, userID,
	).Row().Scan(&objectKey, &status)
	if err != nil {
		c.JSON(404, gin.H{"error": "NOT_FOUND"})
		return
	}
	if status != "DRAFT" {
		c.JSON(409, gin.H{"error": "INVALID_STATE_TRANSITION"})
		return
	}

	d.DB.WithContext(c.Request.Context()).Exec(`delete from app_private.documents where id = ?`, documentID)
	_ = d.Store.Delete(c.Request.Context(), objectKey)
	c.JSON(200, gin.H{"message": "ลบเอกสารแล้ว"})
}

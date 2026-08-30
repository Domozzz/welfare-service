package httpapi

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"github.com/domozzz/welfare/internal/models"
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

	docType := c.PostForm("documentType")
	if docType != "ID_CARD_COPY" && docType != "INCOME_EVIDENCE" && docType != "OTHER" {
		c.JSON(422, gin.H{"error": "VALIDATION_ERROR", "field": "documentType"})
		return
	}

	var existingCount int64
	d.DB.WithContext(ctx).Model(&models.Document{}).Where("application_id = ?", app.ID).Count(&existingCount)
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
	objectKey := fmt.Sprintf("welfare/applications/%s/%s.%s", app.ID, uuid.NewString(), ext)

	if err := d.Store.Put(ctx, objectKey, bytes.NewReader(buf), int64(len(buf)), contentType); err != nil {
		c.JSON(500, gin.H{"error": "INTERNAL_ERROR"})
		return
	}

	doc := models.Document{
		ApplicationID: app.ID,
		DocumentType:  docType,
		ObjectKey:     objectKey,
		FileHash:      fileHash,
		SizeBytes:     int64(len(buf)),
		MimeType:      contentType,
		ScanStatus:    "NOT_SCANNED",
	}
	if err := d.DB.WithContext(ctx).Create(&doc).Error; err != nil {
		_ = d.Store.Delete(ctx, objectKey)
		if singlePerType[docType] && isUniqueViolation(err) {
			c.JSON(409, gin.H{"error": "DOCUMENT_TYPE_ALREADY_UPLOADED"})
			return
		}
		c.JSON(500, gin.H{"error": "INTERNAL_ERROR"})
		return
	}
	c.JSON(200, gin.H{"message": "อัปโหลดเอกสารแล้ว", "objectKey": objectKey, "documentId": doc.ID})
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
	ctx := c.Request.Context()

	var doc models.Document
	if err := d.DB.WithContext(ctx).Where("id = ?", documentID).First(&doc).Error; err != nil {
		c.JSON(404, gin.H{"error": "NOT_FOUND"})
		return
	}
	var app models.Application
	if err := d.DB.WithContext(ctx).Where("id = ? AND user_id = ?", doc.ApplicationID, userID).First(&app).Error; err != nil {
		c.JSON(404, gin.H{"error": "NOT_FOUND"})
		return
	}
	if app.Status != "DRAFT" {
		c.JSON(409, gin.H{"error": "INVALID_STATE_TRANSITION"})
		return
	}

	d.DB.WithContext(ctx).Delete(&doc)
	_ = d.Store.Delete(ctx, doc.ObjectKey)
	c.JSON(200, gin.H{"message": "ลบเอกสารแล้ว"})
}

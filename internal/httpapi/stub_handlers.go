package httpapi

import "github.com/gin-gonic/gin"

// Placeholder handlers for routes owned by later tasks (applications, admin
// review). Task 7 only wires the auth surface; these keep router.go's full
// route table (as specified in the build plan) compiling until the
// application/admin tasks replace them with real implementations.
// ponytail: stubs return 501, replace one-by-one as each task lands.

func notImplemented(c *gin.Context) {
	c.JSON(501, gin.H{"error": "NOT_IMPLEMENTED"})
}

func (d Deps) handleCreateApplication(c *gin.Context)     { notImplemented(c) }
func (d Deps) handleUpdateApplication(c *gin.Context)     { notImplemented(c) }
func (d Deps) handleGetMyApplication(c *gin.Context)      { notImplemented(c) }
func (d Deps) handleUploadDocument(c *gin.Context)        { notImplemented(c) }
func (d Deps) handleDeleteDocument(c *gin.Context)        { notImplemented(c) }
func (d Deps) handleSubmitApplication(c *gin.Context)     { notImplemented(c) }
func (d Deps) handleAdminSummary(c *gin.Context)          { notImplemented(c) }
func (d Deps) handleAdminListApplications(c *gin.Context) { notImplemented(c) }
func (d Deps) handleAdminGetApplication(c *gin.Context)   { notImplemented(c) }
func (d Deps) handleAdminDocumentURL(c *gin.Context)      { notImplemented(c) }
func (d Deps) handleAdminApprove(c *gin.Context)          { notImplemented(c) }
func (d Deps) handleAdminReject(c *gin.Context)           { notImplemented(c) }

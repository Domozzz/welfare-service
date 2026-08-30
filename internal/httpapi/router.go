package httpapi

import (
	"os"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/domozzz/welfare/internal/authotp"
	"github.com/domozzz/welfare/internal/mailer"
	"github.com/domozzz/welfare/internal/session"
	"github.com/domozzz/welfare/internal/storage"
)

type Deps struct {
	Pool         *pgxpool.Pool
	OTP          *authotp.Store
	Sessions     *session.Store
	Mail         mailer.Mailer
	Store        storage.ObjectStore
	CookieDomain string
	OTPPepper    string
}

func NewRouter(d Deps) *gin.Engine {
	r := gin.New()
	r.Use(gin.Recovery())
	r.Use(RedactingLogger(os.Stdout))
	r.MaxMultipartMemory = 10 << 20 // 10 MiB, matches per-file limit
	// Global 1 MiB cap for JSON endpoints; the document-upload route below
	// overrides it with LimitBodyN(11<<20) since it needs to accept ~10 MiB
	// files plus multipart overhead.
	r.Use(LimitBody)
	r.Use(func(c *gin.Context) {
		c.Set("otpPepper", d.OTPPepper)
		c.Next()
	})

	v1 := r.Group("/api/v1")
	{
		v1.POST("/auth/email-otp/request", d.handleOTPRequest)
		v1.POST("/auth/email-otp/verify", d.handleOTPVerify)
		v1.POST("/auth/logout", session.RequireSession(d.Sessions), d.handleLogout)
		v1.GET("/me", session.RequireSession(d.Sessions), d.handleMe)

		user := v1.Group("", session.RequireSession(d.Sessions), session.RequireRole("USER"))
		user.POST("/applications", d.handleCreateApplication)
		user.PUT("/applications/me", d.handleUpdateApplication)
		user.GET("/applications/me", d.handleGetMyApplication)
		user.POST("/applications/me/documents", LimitBodyN(11<<20), d.handleUploadDocument)
		user.DELETE("/applications/me/documents/:documentId", d.handleDeleteDocument)
		user.POST("/applications/me/submit", d.handleSubmitApplication)

		admin := v1.Group("/admin", session.RequireSession(d.Sessions), session.RequireRole("ADMIN"))
		admin.GET("/dashboard/summary", d.handleAdminSummary)
		admin.GET("/applications", d.handleAdminListApplications)
		admin.GET("/applications/:id", d.handleAdminGetApplication)
		admin.GET("/applications/:id/documents/:documentId/access-url", d.handleAdminDocumentURL)
		admin.POST("/applications/:id/approve", d.handleAdminApprove)
		admin.POST("/applications/:id/reject", d.handleAdminReject)
	}
	return r
}

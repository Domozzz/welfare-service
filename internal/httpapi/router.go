package httpapi

import (
	"os"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5/pgxpool"
	swaggerFiles "github.com/swaggo/files"
	ginSwagger "github.com/swaggo/gin-swagger"

	"github.com/domozzz/welfare/internal/authotp"
	"github.com/domozzz/welfare/internal/mailer"
	"github.com/domozzz/welfare/internal/session"
	"github.com/domozzz/welfare/internal/storage"
)

type Deps struct {
	Pool          *pgxpool.Pool
	OTP           *authotp.Store
	Sessions      *session.Store
	Mail          mailer.Mailer
	Store         storage.ObjectStore
	CookieDomain  string
	AllowedOrigin string
	OTPPepper     string
	// CitizenIDPepper is deliberately distinct from OTPPepper: rotating the
	// OTP pepper must not invalidate every stored citizen_id_hash.
	CitizenIDPepper string
	// SuperAdminEmail/SuperAdminCode: see config.Config for what this does.
	// Both empty disables it.
	SuperAdminEmail string
	SuperAdminCode  string
}

func NewRouter(d Deps) *gin.Engine {
	r := gin.New()
	r.Use(gin.Recovery())
	r.Use(RedactingLogger(os.Stdout))
	r.MaxMultipartMemory = 10 << 20 // 10 MiB, matches per-file limit

	r.Use(CORS(d.AllowedOrigin))

	r.GET("/healthz", func(c *gin.Context) { c.JSON(200, gin.H{"status": "ok"}) })
	r.GET("/swagger/*any", ginSwagger.WrapHandler(swaggerFiles.Handler))

	// LimitBody (1 MiB) is applied per-group rather than via r.Use: nesting
	// http.MaxBytesReader cannot *raise* a limit, so a global 1 MiB wrapper
	// would silently defeat the upload route's LimitBodyN(11<<20).
	v1 := r.Group("/api/v1")
	{
		auth := v1.Group("", LimitBody)
		auth.POST("/auth/email-otp/request", d.handleOTPRequest)
		auth.POST("/auth/email-otp/verify", d.handleOTPVerify)
		auth.POST("/auth/logout", session.RequireSession(d.Sessions), d.handleLogout)
		auth.GET("/me", session.RequireSession(d.Sessions), d.handleMe)

		user := v1.Group("", session.RequireSession(d.Sessions), session.RequireRole("USER"))
		// Everything except the upload route gets the 1 MiB JSON cap.
		userJSON := user.Group("", LimitBody)
		userJSON.GET("/citizen-id/status", d.handleCheckCitizenIDStatus)
		userJSON.POST("/applications", d.handleCreateApplication)
		userJSON.PUT("/applications/me", d.handleUpdateApplication)
		userJSON.GET("/applications/me", d.handleGetMyApplication)
		userJSON.DELETE("/applications/me/documents/:documentId", d.handleDeleteDocument)
		userJSON.POST("/applications/me/submit", d.handleSubmitApplication)
		user.POST("/applications/me/documents", LimitBodyN(11<<20), d.handleUploadDocument)

		admin := v1.Group("/admin", LimitBody, session.RequireSession(d.Sessions), session.RequireRole("ADMIN"))
		admin.GET("/dashboard/summary", d.handleAdminSummary)
		admin.GET("/applications", d.handleAdminListApplications)
		admin.GET("/applications/:id", d.handleAdminGetApplication)
		admin.GET("/applications/:id/documents/:documentId/access-url", d.handleAdminDocumentURL)
		admin.POST("/applications/:id/approve", d.handleAdminApprove)
		admin.POST("/applications/:id/reject", d.handleAdminReject)
		admin.DELETE("/applications/:id", d.handleAdminDeleteApplication)
	}
	return r
}

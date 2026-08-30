package main

import (
	"context"
	"log"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"github.com/domozzz/welfare/internal/authotp"
	"github.com/domozzz/welfare/internal/config"
	"github.com/domozzz/welfare/internal/dbtx"
	_ "github.com/domozzz/welfare/internal/docs"
	"github.com/domozzz/welfare/internal/httpapi"
	"github.com/domozzz/welfare/internal/mailer"
	"github.com/domozzz/welfare/internal/session"
	"github.com/domozzz/welfare/internal/storage"
	"github.com/domozzz/welfare/internal/worker"
)

// @title Welfare Service API
// @version 1.0
// @description Citizen welfare application intake, screening, and admin review API.
// @BasePath /api/v1
// @securityDefinitions.apikey SessionCookie
// @in cookie
// @name session
// @description Session cookie set by /auth/email-otp/verify.
func main() {
	cfg, err := config.Load()
	if err != nil {
		log.Fatalf("config: %v", err)
	}

	ctx := context.Background()
	db, err := dbtx.NewDB(ctx, cfg.DatabaseURL)
	if err != nil {
		log.Fatalf("db: %v", err)
	}
	sqlDB, err := db.DB()
	if err != nil {
		log.Fatalf("db: %v", err)
	}
	defer sqlDB.Close()

	mail, err := mailer.NewSES(cfg.SMTPHost, cfg.SMTPPort, cfg.SMTPUser, cfg.SMTPPass, cfg.SESFromAddress)
	if err != nil {
		log.Fatalf("mailer: %v", err)
	}
	store, err := storage.NewS3(cfg.S3Region, cfg.S3Bucket)
	if err != nil {
		log.Fatalf("storage: %v", err)
	}

	workerCtx, cancelWorker := context.WithCancel(context.Background())
	defer cancelWorker()
	go worker.Run(workerCtx, db, mail, 5*time.Second)

	r := buildRouter(cfg, db, mail, store)

	log.Printf("listening on :%s", cfg.Port)
	if err := r.Run(":" + cfg.Port); err != nil {
		log.Fatalf("server: %v", err)
	}
}

// buildRouter wires every Deps field the API needs. Split out of main so a
// test can assert the API surface is actually served.
func buildRouter(cfg config.Config, db *gorm.DB, mail mailer.Mailer, store storage.ObjectStore) *gin.Engine {
	return httpapi.NewRouter(httpapi.Deps{
		DB:              db,
		OTP:             &authotp.Store{DB: db, Pepper: cfg.OTPPepper},
		Sessions:        &session.Store{DB: db},
		Mail:            mail,
		Store:           store,
		CookieDomain:    cfg.SessionCookieDomain,
		AllowedOrigin:   cfg.AllowedOrigin,
		OTPPepper:       cfg.OTPPepper,
		CitizenIDPepper: cfg.CitizenIDPepper,
		SuperAdminEmail: cfg.SuperAdminEmail,
		SuperAdminCode:  cfg.SuperAdminCode,
	})
}

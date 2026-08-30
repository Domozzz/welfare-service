package config

import (
	"fmt"
	"os"
	"strings"
)

type Config struct {
	DatabaseURL         string
	OTPPepper           string
	CitizenIDPepper     string
	SessionCookieDomain string
	SMTPHost            string
	SMTPPort            string
	SMTPUser            string
	SMTPPass            string
	SESFromAddress      string
	S3Bucket            string
	S3Region            string
	Port                string
	AllowedOrigin       string
}

func Load() (Config, error) {
	loadDotEnv(".env")
	cfg := Config{
		DatabaseURL:         os.Getenv("DATABASE_URL"),
		OTPPepper:           os.Getenv("OTP_PEPPER"),
		CitizenIDPepper:     os.Getenv("CITIZEN_ID_PEPPER"),
		SessionCookieDomain: os.Getenv("SESSION_COOKIE_DOMAIN"),
		SMTPHost:            os.Getenv("SMTP_HOST"),
		SMTPPort:            os.Getenv("SMTP_PORT"),
		SMTPUser:            os.Getenv("SMTP_USER"),
		SMTPPass:            os.Getenv("SMTP_PASS"),
		SESFromAddress:      os.Getenv("SES_FROM_ADDRESS"),
		S3Bucket:            os.Getenv("S3_BUCKET"),
		S3Region:            os.Getenv("S3_REGION"),
		Port:                os.Getenv("PORT"),
		AllowedOrigin:       os.Getenv("CORS_ALLOWED_ORIGIN"),
	}
	if cfg.AllowedOrigin == "" {
		cfg.AllowedOrigin = "http://localhost:5173"
	}
	required := map[string]string{
		"DATABASE_URL":          cfg.DatabaseURL,
		"OTP_PEPPER":            cfg.OTPPepper,
		"CITIZEN_ID_PEPPER":     cfg.CitizenIDPepper,
		"SESSION_COOKIE_DOMAIN": cfg.SessionCookieDomain,
		"SMTP_HOST":             cfg.SMTPHost,
		"SMTP_PORT":             cfg.SMTPPort,
		"SMTP_USER":             cfg.SMTPUser,
		"SMTP_PASS":             cfg.SMTPPass,
		"SES_FROM_ADDRESS":      cfg.SESFromAddress,
		"S3_BUCKET":             cfg.S3Bucket,
		"S3_REGION":             cfg.S3Region,
		"PORT":                  cfg.Port,
	}
	for name, val := range required {
		if val == "" {
			return Config{}, fmt.Errorf("missing required env var %s", name)
		}
	}
	return cfg, nil
}

func loadDotEnv(path string) {
	data, err := os.ReadFile(path)
	if err != nil {
		return
	}
	for _, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		k, v, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		k = strings.TrimSpace(k)
		if _, exists := os.LookupEnv(k); !exists {
			_ = os.Setenv(k, v)
		}
	}
}

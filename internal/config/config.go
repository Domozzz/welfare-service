package config

import (
	"fmt"
	"os"
)

type Config struct {
	DatabaseURL         string
	OTPPepper           string
	CitizenIDPepper     string
	SessionCookieDomain string
	SESRegion           string
	S3Bucket            string
	S3Region            string
	Port                string
}

func Load() (Config, error) {
	cfg := Config{
		DatabaseURL:         os.Getenv("DATABASE_URL"),
		OTPPepper:           os.Getenv("OTP_PEPPER"),
		CitizenIDPepper:     os.Getenv("CITIZEN_ID_PEPPER"),
		SessionCookieDomain: os.Getenv("SESSION_COOKIE_DOMAIN"),
		SESRegion:           os.Getenv("SES_REGION"),
		S3Bucket:            os.Getenv("S3_BUCKET"),
		S3Region:            os.Getenv("S3_REGION"),
		Port:                os.Getenv("PORT"),
	}
	required := map[string]string{
		"DATABASE_URL":          cfg.DatabaseURL,
		"OTP_PEPPER":            cfg.OTPPepper,
		"CITIZEN_ID_PEPPER":     cfg.CitizenIDPepper,
		"SESSION_COOKIE_DOMAIN": cfg.SessionCookieDomain,
		"SES_REGION":            cfg.SESRegion,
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

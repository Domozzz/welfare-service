package config

import "testing"

func TestLoad_MissingRequiredVar(t *testing.T) {
	t.Setenv("DATABASE_URL", "")
	_, err := Load()
	if err == nil {
		t.Fatal("expected error when DATABASE_URL is empty")
	}
}

func TestLoad_Success(t *testing.T) {
	t.Setenv("DATABASE_URL", "postgres://u:p@h:5432/d?sslmode=require")
	t.Setenv("OTP_PEPPER", "pepper")
	t.Setenv("CITIZEN_ID_PEPPER", "cid-pepper")
	t.Setenv("SESSION_COOKIE_DOMAIN", "localhost")
	t.Setenv("SMTP_HOST", "email-smtp.ap-southeast-1.amazonaws.com")
	t.Setenv("SMTP_PORT", "587")
	t.Setenv("SMTP_USER", "smtp-user")
	t.Setenv("SMTP_PASS", "smtp-pass")
	t.Setenv("SES_FROM_ADDRESS", "no-reply@example.com")
	t.Setenv("S3_BUCKET", "welfare-docs")
	t.Setenv("S3_REGION", "ap-southeast-1")
	t.Setenv("PORT", "8080")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cfg.Port != "8080" {
		t.Errorf("Port = %q, want 8080", cfg.Port)
	}
}

package authotp

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"time"

	"gorm.io/gorm"

	"github.com/domozzz/welfare/internal/models"
)

var (
	ErrRateLimited     = errors.New("otp rate limited")
	ErrNoChallenge     = errors.New("no pending otp challenge")
	ErrExpired         = errors.New("otp challenge expired")
	ErrTooManyAttempts = errors.New("too many otp attempts")
)

const (
	codeLifetime    = 5 * time.Minute
	resendCooldown  = 60 * time.Second
	maxAttempts     = 5
	maxPerEmailHour = 5
	maxPerIPHour    = 20
)

func GenerateCode() (string, error) {
	max := int64(1000000)
	n, err := randInt(max)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("%06d", n), nil
}

func randInt(max int64) (int64, error) {
	buf := make([]byte, 4)
	if _, err := rand.Read(buf); err != nil {
		return 0, err
	}
	var v uint32
	for _, b := range buf {
		v = v<<8 | uint32(b)
	}
	return int64(v) % max, nil
}

func HashCode(code, pepper string) string {
	mac := hmac.New(sha256.New, []byte(pepper))
	mac.Write([]byte(code))
	return hex.EncodeToString(mac.Sum(nil))
}

type Store struct {
	DB     *gorm.DB
	Pepper string
}

func (s *Store) CreateChallenge(ctx context.Context, emailNormalized, requesterIP string) (string, string, error) {
	db := s.DB.WithContext(ctx)

	var last models.EmailOTPChallenge
	err := db.Where("email_normalized = ?", emailNormalized).
		Order("created_at desc").
		First(&last).Error
	if err == nil && time.Since(last.CreatedAt) < resendCooldown {
		return "", "", ErrRateLimited
	}

	hourAgo := time.Now().Add(-time.Hour)

	var emailCount int64
	if err := db.Model(&models.EmailOTPChallenge{}).
		Where("email_normalized = ? AND created_at > ?", emailNormalized, hourAgo).
		Count(&emailCount).Error; err != nil {
		return "", "", err
	}
	if emailCount >= maxPerEmailHour {
		return "", "", ErrRateLimited
	}

	var ipCount int64
	if err := db.Model(&models.EmailOTPChallenge{}).
		Where("requester_ip = ? AND created_at > ?", requesterIP, hourAgo).
		Count(&ipCount).Error; err != nil {
		return "", "", err
	}
	if ipCount >= maxPerIPHour {
		return "", "", ErrRateLimited
	}

	code, err := GenerateCode()
	if err != nil {
		return "", "", err
	}

	challenge := models.EmailOTPChallenge{
		EmailNormalized: emailNormalized,
		Purpose:         "LOGIN",
		CodeHash:        HashCode(code, s.Pepper),
		Status:          "PENDING",
		MaxAttempts:     maxAttempts,
		RequesterIP:     requesterIP,
		ExpiresAt:       time.Now().Add(codeLifetime),
	}
	if err := db.Create(&challenge).Error; err != nil {
		return "", "", err
	}
	return challenge.ID, code, nil
}

// MarkSendFailed marks a challenge SEND_FAILED after the mail provider
// rejected delivery, per the global constraint: no session may be created
// off a challenge whose code the user never received.
func (s *Store) MarkSendFailed(ctx context.Context, challengeID string) error {
	return s.DB.WithContext(ctx).Model(&models.EmailOTPChallenge{}).
		Where("id = ?", challengeID).
		Update("status", "SEND_FAILED").Error
}

func (s *Store) VerifyChallenge(ctx context.Context, emailNormalized, code string) (bool, error) {
	db := s.DB.WithContext(ctx)

	var challenge models.EmailOTPChallenge
	err := db.Where("email_normalized = ? AND status = ?", emailNormalized, "PENDING").
		Order("created_at desc").
		First(&challenge).Error
	if err != nil {
		return false, ErrNoChallenge
	}
	if time.Now().After(challenge.ExpiresAt) {
		db.Model(&challenge).Update("status", "EXPIRED")
		return false, ErrExpired
	}
	if challenge.Attempts >= challenge.MaxAttempts {
		return false, ErrTooManyAttempts
	}

	if HashCode(code, s.Pepper) != challenge.CodeHash {
		db.Model(&challenge).Update("attempts", gorm.Expr("attempts + 1"))
		return false, nil
	}

	err = db.Model(&challenge).Update("status", "CONSUMED").Error
	return true, err
}

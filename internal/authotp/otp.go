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

	"github.com/jackc/pgx/v5/pgxpool"
)

var (
	ErrRateLimited      = errors.New("otp rate limited")
	ErrNoChallenge      = errors.New("no pending otp challenge")
	ErrExpired          = errors.New("otp challenge expired")
	ErrTooManyAttempts  = errors.New("too many otp attempts")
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
	Pool   *pgxpool.Pool
	Pepper string
}

func (s *Store) CreateChallenge(ctx context.Context, emailNormalized, requesterIP string) (string, string, error) {
	var lastCreated time.Time
	err := s.Pool.QueryRow(ctx,
		`select created_at from app_private.email_otp_challenges
		 where email_normalized = $1 order by created_at desc limit 1`,
		emailNormalized,
	).Scan(&lastCreated)
	if err == nil && time.Since(lastCreated) < resendCooldown {
		return "", "", ErrRateLimited
	}

	var emailCount int
	if err := s.Pool.QueryRow(ctx,
		`select count(*) from app_private.email_otp_challenges
		 where email_normalized = $1 and created_at > now() - interval '1 hour'`,
		emailNormalized,
	).Scan(&emailCount); err != nil {
		return "", "", err
	}
	if emailCount >= maxPerEmailHour {
		return "", "", ErrRateLimited
	}

	var ipCount int
	if err := s.Pool.QueryRow(ctx,
		`select count(*) from app_private.email_otp_challenges
		 where requester_ip = $1 and created_at > now() - interval '1 hour'`,
		requesterIP,
	).Scan(&ipCount); err != nil {
		return "", "", err
	}
	if ipCount >= maxPerIPHour {
		return "", "", ErrRateLimited
	}

	code, err := GenerateCode()
	if err != nil {
		return "", "", err
	}
	hash := HashCode(code, s.Pepper)

	var id string
	err = s.Pool.QueryRow(ctx,
		`insert into app_private.email_otp_challenges
		 (email_normalized, code_hash, status, max_attempts, requester_ip, expires_at)
		 values ($1, $2, 'PENDING', $3, $4, now() + $5)
		 returning id`,
		emailNormalized, hash, maxAttempts, requesterIP, codeLifetime,
	).Scan(&id)
	if err != nil {
		return "", "", err
	}
	return id, code, nil
}

// MarkSendFailed marks a challenge SEND_FAILED after the mail provider
// rejected delivery, per the global constraint: no session may be created
// off a challenge whose code the user never received.
func (s *Store) MarkSendFailed(ctx context.Context, challengeID string) error {
	_, err := s.Pool.Exec(ctx,
		`update app_private.email_otp_challenges set status = 'SEND_FAILED' where id = $1`,
		challengeID,
	)
	return err
}

func (s *Store) VerifyChallenge(ctx context.Context, emailNormalized, code string) (bool, error) {
	var (
		id        string
		codeHash  string
		attempts  int
		maxAtt    int
		expiresAt time.Time
	)
	err := s.Pool.QueryRow(ctx,
		`select id, code_hash, attempts, max_attempts, expires_at
		 from app_private.email_otp_challenges
		 where email_normalized = $1 and status = 'PENDING'
		 order by created_at desc limit 1`,
		emailNormalized,
	).Scan(&id, &codeHash, &attempts, &maxAtt, &expiresAt)
	if err != nil {
		return false, ErrNoChallenge
	}
	if time.Now().After(expiresAt) {
		_, _ = s.Pool.Exec(ctx, `update app_private.email_otp_challenges set status = 'EXPIRED' where id = $1`, id)
		return false, ErrExpired
	}
	if attempts >= maxAtt {
		return false, ErrTooManyAttempts
	}

	if HashCode(code, s.Pepper) != codeHash {
		_, _ = s.Pool.Exec(ctx, `update app_private.email_otp_challenges set attempts = attempts + 1 where id = $1`, id)
		return false, nil
	}

	_, err = s.Pool.Exec(ctx, `update app_private.email_otp_challenges set status = 'CONSUMED' where id = $1`, id)
	return true, err
}

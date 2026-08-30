package session

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5/pgxpool"
)

var ErrSessionInvalid = errors.New("invalid session")

const CookieName = "session"

type Session struct {
	UserID    string
	Role      string
	ExpiresAt time.Time
}

type Store struct {
	Pool *pgxpool.Pool
}

func hashToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

func generateToken() (string, error) {
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(buf), nil
}

func (s *Store) Create(ctx context.Context, userID, role string, ttl time.Duration) (string, error) {
	token, err := generateToken()
	if err != nil {
		return "", err
	}
	_, err = s.Pool.Exec(ctx,
		`insert into app_private.sessions (user_id, token_hash, role, expires_at)
		 values ($1, $2, $3, now() + $4)`,
		userID, hashToken(token), role, ttl,
	)
	if err != nil {
		return "", err
	}
	return token, nil
}

func (s *Store) Lookup(ctx context.Context, rawToken string) (Session, error) {
	var sess Session
	err := s.Pool.QueryRow(ctx,
		`select user_id, role, expires_at from app_private.sessions
		 where token_hash = $1 and revoked_at is null and expires_at > now()`,
		hashToken(rawToken),
	).Scan(&sess.UserID, &sess.Role, &sess.ExpiresAt)
	if err != nil {
		return Session{}, ErrSessionInvalid
	}
	return sess, nil
}

func (s *Store) Revoke(ctx context.Context, rawToken string) error {
	_, err := s.Pool.Exec(ctx,
		`update app_private.sessions set revoked_at = now() where token_hash = $1`,
		hashToken(rawToken),
	)
	return err
}

func RequireSession(store *Store) gin.HandlerFunc {
	return func(c *gin.Context) {
		token, err := c.Cookie(CookieName)
		if err != nil || token == "" {
			c.AbortWithStatusJSON(401, gin.H{"error": "UNAUTHENTICATED"})
			return
		}
		sess, err := store.Lookup(c.Request.Context(), token)
		if err != nil {
			c.AbortWithStatusJSON(401, gin.H{"error": "UNAUTHENTICATED"})
			return
		}
		c.Set("userID", sess.UserID)
		c.Set("role", sess.Role)
		c.Next()
	}
}

func RequireRole(role string) gin.HandlerFunc {
	return func(c *gin.Context) {
		if c.GetString("role") != role {
			c.AbortWithStatusJSON(403, gin.H{"error": "FORBIDDEN"})
			return
		}
		c.Next()
	}
}

func SetCookie(c *gin.Context, token string, ttl time.Duration, domain string) {
	c.SetSameSite(http.SameSiteStrictMode)
	c.SetCookie(CookieName, token, int(ttl.Seconds()), "/", domain, true, true)
}

func ClearCookie(c *gin.Context, domain string) {
	c.SetCookie(CookieName, "", -1, "/", domain, true, true)
}

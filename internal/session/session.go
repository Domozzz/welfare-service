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
	"gorm.io/gorm"

	"github.com/domozzz/welfare/internal/models"
)

var ErrSessionInvalid = errors.New("invalid session")

const CookieName = "session"

type Session struct {
	UserID    string
	Role      string
	ExpiresAt time.Time
}

type Store struct {
	DB *gorm.DB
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
	record := models.Session{
		UserID:    userID,
		TokenHash: hashToken(token),
		Role:      role,
		ExpiresAt: time.Now().Add(ttl),
	}
	if err := s.DB.WithContext(ctx).Create(&record).Error; err != nil {
		return "", err
	}
	return token, nil
}

func (s *Store) Lookup(ctx context.Context, rawToken string) (Session, error) {
	var record models.Session
	err := s.DB.WithContext(ctx).
		Where("token_hash = ? AND revoked_at IS NULL AND expires_at > ?", hashToken(rawToken), time.Now()).
		First(&record).Error
	if err != nil {
		return Session{}, ErrSessionInvalid
	}
	return Session{UserID: record.UserID, Role: record.Role, ExpiresAt: record.ExpiresAt}, nil
}

func (s *Store) Revoke(ctx context.Context, rawToken string) error {
	now := time.Now()
	return s.DB.WithContext(ctx).Model(&models.Session{}).
		Where("token_hash = ?", hashToken(rawToken)).
		Update("revoked_at", &now).Error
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

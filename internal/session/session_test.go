package session

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

func TestHashToken_Deterministic(t *testing.T) {
	h1 := hashToken("abc")
	h2 := hashToken("abc")
	if h1 != h2 {
		t.Error("hashToken must be deterministic")
	}
	if hashToken("abc") == hashToken("xyz") {
		t.Error("different tokens must hash differently")
	}
}

func TestStore_CreateLookupRevoke(t *testing.T) {
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("TEST_DATABASE_URL not set")
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, url)
	if err != nil {
		t.Fatalf("pool: %v", err)
	}
	defer pool.Close()

	var userID string
	err = pool.QueryRow(ctx,
		`insert into app_private.users (email, email_normalized, role) values ($1,$1,'USER') returning id`,
		"session-test@example.com",
	).Scan(&userID)
	if err != nil {
		t.Fatalf("insert user: %v", err)
	}

	store := &Store{Pool: pool}
	token, err := store.Create(ctx, userID, "USER", time.Hour)
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	sess, err := store.Lookup(ctx, token)
	if err != nil || sess.UserID != userID {
		t.Fatalf("Lookup: sess=%+v err=%v", sess, err)
	}
	if err := store.Revoke(ctx, token); err != nil {
		t.Fatalf("Revoke: %v", err)
	}
	if _, err := store.Lookup(ctx, token); err != ErrSessionInvalid {
		t.Fatalf("expected ErrSessionInvalid after revoke, got %v", err)
	}
}

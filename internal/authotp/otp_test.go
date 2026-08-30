package authotp

import (
	"context"
	"os"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
)

func TestGenerateCode(t *testing.T) {
	code, err := GenerateCode()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(code) != 6 {
		t.Fatalf("len(code) = %d, want 6", len(code))
	}
	for _, r := range code {
		if r < '0' || r > '9' {
			t.Fatalf("code %q contains non-digit", code)
		}
	}
}

func TestHashCode_DeterministicPerPepper(t *testing.T) {
	h1 := HashCode("123456", "pepper-a")
	h2 := HashCode("123456", "pepper-a")
	if h1 != h2 {
		t.Error("HashCode must be deterministic for same pepper")
	}
	if HashCode("123456", "pepper-b") == h1 {
		t.Error("HashCode must differ with different pepper")
	}
}

func TestStore_CreateAndVerifyChallenge(t *testing.T) {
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

	store := &Store{Pool: pool, Pepper: "test-pepper"}
	email := "otp-test@example.com"
	_, code, err := store.CreateChallenge(ctx, email, "127.0.0.1")
	if err != nil {
		t.Fatalf("CreateChallenge: %v", err)
	}
	ok, err := store.VerifyChallenge(ctx, email, code)
	if err != nil || !ok {
		t.Fatalf("VerifyChallenge ok=%v err=%v, want ok=true", ok, err)
	}
	ok, err = store.VerifyChallenge(ctx, email, code)
	if err != ErrNoChallenge {
		t.Fatalf("second verify: ok=%v err=%v, want ErrNoChallenge", ok, err)
	}
}

func TestStore_MarkSendFailed(t *testing.T) {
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

	store := &Store{Pool: pool, Pepper: "test-pepper"}
	email := "otp-send-failed@example.com"
	id, code, err := store.CreateChallenge(ctx, email, "127.0.0.1")
	if err != nil {
		t.Fatalf("CreateChallenge: %v", err)
	}

	if err := store.MarkSendFailed(ctx, id); err != nil {
		t.Fatalf("MarkSendFailed: %v", err)
	}

	// A SEND_FAILED challenge must not be usable to create a session.
	ok, verr := store.VerifyChallenge(ctx, email, code)
	if verr != ErrNoChallenge {
		t.Fatalf("VerifyChallenge after send failure: ok=%v err=%v, want ErrNoChallenge", ok, verr)
	}

	var status string
	if err := pool.QueryRow(ctx,
		`select status from app_private.email_otp_challenges where id = $1`, id,
	).Scan(&status); err != nil {
		t.Fatalf("select status: %v", err)
	}
	if status != "SEND_FAILED" {
		t.Fatalf("status = %q, want SEND_FAILED", status)
	}
}

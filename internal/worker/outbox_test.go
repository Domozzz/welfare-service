package worker

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/domozzz/welfare/internal/mailer"
)

func setupOutboxRow(t *testing.T, pool *pgxpool.Pool) (userID, appID string) {
	t.Helper()
	ctx := context.Background()
	err := pool.QueryRow(ctx,
		`insert into app_private.users (email, email_normalized) values ($1,$1) returning id`,
		"outbox-test@example.com",
	).Scan(&userID)
	if err != nil {
		t.Fatalf("insert user: %v", err)
	}
	err = pool.QueryRow(ctx,
		`insert into app_private.applications (user_id, status) values ($1,'APPROVED') returning id`,
		userID,
	).Scan(&appID)
	if err != nil {
		t.Fatalf("insert application: %v", err)
	}
	_, err = pool.Exec(ctx,
		`insert into app_private.notification_outbox (application_id, event_type, payload)
		 values ($1, 'APPLICATION_APPROVED_EMAIL', '{}'::jsonb)`,
		appID,
	)
	if err != nil {
		t.Fatalf("insert outbox: %v", err)
	}
	return userID, appID
}

func setupRejectedOutboxRow(t *testing.T, pool *pgxpool.Pool, note string) (appID string) {
	t.Helper()
	ctx := context.Background()
	var userID string
	err := pool.QueryRow(ctx,
		`insert into app_private.users (email, email_normalized) values ($1,$1) returning id`,
		"outbox-reject-test@example.com",
	).Scan(&userID)
	if err != nil {
		t.Fatalf("insert user: %v", err)
	}
	err = pool.QueryRow(ctx,
		`insert into app_private.applications (user_id, status) values ($1,'REJECTED') returning id`,
		userID,
	).Scan(&appID)
	if err != nil {
		t.Fatalf("insert application: %v", err)
	}
	_, err = pool.Exec(ctx,
		`insert into app_private.notification_outbox (application_id, event_type, payload)
		 values ($1, 'APPLICATION_REJECTED_EMAIL', jsonb_build_object('note', $2::text))`,
		appID, note,
	)
	if err != nil {
		t.Fatalf("insert outbox: %v", err)
	}
	return appID
}

// event_type must actually steer which template gets sent — a regression
// here would silently tell every rejected applicant they were approved.
func TestProcessBatch_SendsRejectedEmailWithNote(t *testing.T) {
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

	appID := setupRejectedOutboxRow(t, pool, "เอกสารไม่ครบ")
	fakeMail := &mailer.Fake{}

	if err := processBatch(ctx, pool, fakeMail); err != nil {
		t.Fatalf("processBatch: %v", err)
	}
	if len(fakeMail.Sent) != 1 {
		t.Fatalf("expected 1 email sent, got %d", len(fakeMail.Sent))
	}
	sent := fakeMail.Sent[0]
	if !strings.Contains(sent.Body, "เอกสารไม่ครบ") {
		t.Fatalf("expected rejection email body to include the note, got: %s", sent.Body)
	}
	if strings.Contains(sent.Body, "อนุมัติแล้ว") {
		t.Fatalf("rejection email must not read like an approval, got: %s", sent.Body)
	}

	var status string
	_ = pool.QueryRow(ctx, `select status from app_private.notification_outbox where application_id = $1`, appID).Scan(&status)
	if status != "SENT" {
		t.Fatalf("status = %q, want SENT", status)
	}
}

func TestProcessBatch_SendsAndMarksSent(t *testing.T) {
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

	_, appID := setupOutboxRow(t, pool)
	fakeMail := &mailer.Fake{}

	if err := processBatch(ctx, pool, fakeMail); err != nil {
		t.Fatalf("processBatch: %v", err)
	}
	if len(fakeMail.Sent) != 1 {
		t.Fatalf("expected 1 email sent, got %d", len(fakeMail.Sent))
	}

	var status string
	_ = pool.QueryRow(ctx, `select status from app_private.notification_outbox where application_id = $1`, appID).Scan(&status)
	if status != "SENT" {
		t.Fatalf("status = %q, want SENT", status)
	}
}

func TestProcessBatch_RetriesOnSendFailure(t *testing.T) {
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

	_, appID := setupOutboxRow(t, pool)
	fakeMail := &mailer.Fake{FailNext: true}

	if err := processBatch(ctx, pool, fakeMail); err != nil {
		t.Fatalf("processBatch: %v", err)
	}

	var status string
	var attempts int
	var nextAttempt time.Time
	_ = pool.QueryRow(ctx,
		`select status, attempts, next_attempt_at from app_private.notification_outbox where application_id = $1`,
		appID,
	).Scan(&status, &attempts, &nextAttempt)
	if status != "PENDING" || attempts != 1 {
		t.Fatalf("status=%q attempts=%d, want PENDING/1", status, attempts)
	}
	if !nextAttempt.After(time.Now()) {
		t.Fatal("expected next_attempt_at to be rescheduled in the future")
	}
}

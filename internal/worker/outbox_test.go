package worker

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"

	"gorm.io/gorm"

	"github.com/domozzz/welfare/internal/dbtx"
	"github.com/domozzz/welfare/internal/mailer"
)

func setupOutboxRow(t *testing.T, db *gorm.DB) (userID, appID string) {
	t.Helper()
	ctx := context.Background()
	email := "outbox-test@example.com"
	err := db.WithContext(ctx).Raw(
		`insert into app_private.users (email, email_normalized) values (?,?) returning id`,
		email, email,
	).Row().Scan(&userID)
	if err != nil {
		t.Fatalf("insert user: %v", err)
	}
	err = db.WithContext(ctx).Raw(
		`insert into app_private.applications (user_id, status) values (?,'APPROVED') returning id`,
		userID,
	).Row().Scan(&appID)
	if err != nil {
		t.Fatalf("insert application: %v", err)
	}
	err = db.WithContext(ctx).Exec(
		`insert into app_private.notification_outbox (application_id, event_type, payload)
		 values (?, 'APPLICATION_APPROVED_EMAIL', '{}'::jsonb)`,
		appID,
	).Error
	if err != nil {
		t.Fatalf("insert outbox: %v", err)
	}
	return userID, appID
}

func setupRejectedOutboxRow(t *testing.T, db *gorm.DB, note string) (appID string) {
	t.Helper()
	ctx := context.Background()
	var userID string
	email := "outbox-reject-test@example.com"
	err := db.WithContext(ctx).Raw(
		`insert into app_private.users (email, email_normalized) values (?,?) returning id`,
		email, email,
	).Row().Scan(&userID)
	if err != nil {
		t.Fatalf("insert user: %v", err)
	}
	err = db.WithContext(ctx).Raw(
		`insert into app_private.applications (user_id, status) values (?,'REJECTED') returning id`,
		userID,
	).Row().Scan(&appID)
	if err != nil {
		t.Fatalf("insert application: %v", err)
	}
	err = db.WithContext(ctx).Exec(
		`insert into app_private.notification_outbox (application_id, event_type, payload)
		 values (?, 'APPLICATION_REJECTED_EMAIL', jsonb_build_object('note', ?::text))`,
		appID, note,
	).Error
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
	db, err := dbtx.NewDB(ctx, url)
	if err != nil {
		t.Fatalf("db: %v", err)
	}

	appID := setupRejectedOutboxRow(t, db, "เอกสารไม่ครบ")
	fakeMail := &mailer.Fake{}

	if err := processBatch(ctx, db, fakeMail); err != nil {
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
	_ = db.WithContext(ctx).Raw(`select status from app_private.notification_outbox where application_id = ?`, appID).Row().Scan(&status)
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
	db, err := dbtx.NewDB(ctx, url)
	if err != nil {
		t.Fatalf("db: %v", err)
	}

	_, appID := setupOutboxRow(t, db)
	fakeMail := &mailer.Fake{}

	if err := processBatch(ctx, db, fakeMail); err != nil {
		t.Fatalf("processBatch: %v", err)
	}
	if len(fakeMail.Sent) != 1 {
		t.Fatalf("expected 1 email sent, got %d", len(fakeMail.Sent))
	}

	var status string
	_ = db.WithContext(ctx).Raw(`select status from app_private.notification_outbox where application_id = ?`, appID).Row().Scan(&status)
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
	db, err := dbtx.NewDB(ctx, url)
	if err != nil {
		t.Fatalf("db: %v", err)
	}

	_, appID := setupOutboxRow(t, db)
	fakeMail := &mailer.Fake{FailNext: true}

	if err := processBatch(ctx, db, fakeMail); err != nil {
		t.Fatalf("processBatch: %v", err)
	}

	var status string
	var attempts int
	var nextAttempt time.Time
	_ = db.WithContext(ctx).Raw(
		`select status, attempts, next_attempt_at from app_private.notification_outbox where application_id = ?`,
		appID,
	).Row().Scan(&status, &attempts, &nextAttempt)
	if status != "PENDING" || attempts != 1 {
		t.Fatalf("status=%q attempts=%d, want PENDING/1", status, attempts)
	}
	if !nextAttempt.After(time.Now()) {
		t.Fatal("expected next_attempt_at to be rescheduled in the future")
	}
}

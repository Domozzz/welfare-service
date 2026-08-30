package worker

import (
	"context"
	"encoding/json"
	"log"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"github.com/domozzz/welfare/internal/mailer"
	"github.com/domozzz/welfare/internal/models"
)

var retrySchedule = []time.Duration{
	1 * time.Minute, 5 * time.Minute, 30 * time.Minute, 2 * time.Hour, 6 * time.Hour,
}

// maxAttempts is 6 so all five retrySchedule backoffs are actually used:
// attempts 1-5 reschedule, attempt 6 fails permanently.
const maxAttempts = 6
const batchSize = 10

func Run(ctx context.Context, db *gorm.DB, mail mailer.Mailer, pollInterval time.Duration) {
	ticker := time.NewTicker(pollInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if err := processBatch(ctx, db, mail); err != nil {
				log.Printf("outbox worker: %v", err)
			}
		}
	}
}

type outboxRow struct {
	ID            string
	ApplicationID string
	EventType     string
	Payload       []byte
	Attempts      int
	Email         string
	ApplicationNo *string
	FirstName     string
}

func processBatch(ctx context.Context, db *gorm.DB, mail mailer.Mailer) error {
	var claimed []outboxRow

	err := db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		return tx.Table("app_private.notification_outbox AS o").
			Select(`o.id, o.application_id, o.event_type, o.payload, o.attempts, u.email, a.application_no,
			        coalesce(a.form->>'firstName', '') as first_name`).
			Joins("JOIN app_private.applications a ON a.id = o.application_id").
			Joins("JOIN app_private.users u ON u.id = a.user_id").
			Where("o.status = ? AND o.next_attempt_at <= ?", "PENDING", time.Now()).
			Order("o.next_attempt_at ASC").
			Limit(batchSize).
			Clauses(clause.Locking{Strength: "UPDATE", Table: clause.Table{Name: "o"}, Options: "SKIP LOCKED"}).
			Scan(&claimed).Error
	})
	if err != nil {
		return err
	}

	for _, r := range claimed {
		appNo := ""
		if r.ApplicationNo != nil {
			appNo = *r.ApplicationNo
		}

		var subject, body string
		switch r.EventType {
		case "APPLICATION_REJECTED_EMAIL":
			var payload struct {
				Note string `json:"note"`
			}
			_ = json.Unmarshal(r.Payload, &payload) // malformed/empty payload just means no note
			subject, body = mailer.RejectedEmail(r.FirstName, appNo, payload.Note)
		default: // APPLICATION_APPROVED_EMAIL and any legacy rows
			subject, body = mailer.ApprovedEmail(r.FirstName, appNo)
		}

		// Bound each send: the claiming tx is already committed, so a call
		// slower than the poll interval would be re-claimed and re-sent.
		sendCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
		sendErr := mail.Send(sendCtx, r.Email, subject, body)
		cancel()

		outbox := db.WithContext(ctx).Model(&models.NotificationOutbox{}).Where("id = ?", r.ID)
		if sendErr == nil {
			outbox.Update("status", "SENT")
			continue
		}

		attempts := r.Attempts + 1
		if attempts >= maxAttempts {
			outbox.Updates(map[string]any{
				"status": "FAILED", "attempts": attempts, "last_error": sendErr.Error(),
			})
			continue
		}
		delay := retrySchedule[attempts-1]
		outbox.Updates(map[string]any{
			"attempts": attempts, "next_attempt_at": time.Now().Add(delay), "last_error": sendErr.Error(),
		})
	}
	return nil
}

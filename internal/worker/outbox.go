package worker

import (
	"context"
	"encoding/json"
	"log"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/domozzz/welfare/internal/mailer"
)

var retrySchedule = []time.Duration{
	1 * time.Minute, 5 * time.Minute, 30 * time.Minute, 2 * time.Hour, 6 * time.Hour,
}

// maxAttempts is 6 so all five retrySchedule backoffs are actually used:
// attempts 1-5 reschedule, attempt 6 fails permanently.
const maxAttempts = 6
const batchSize = 10

func Run(ctx context.Context, pool *pgxpool.Pool, mail mailer.Mailer, pollInterval time.Duration) {
	ticker := time.NewTicker(pollInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if err := processBatch(ctx, pool, mail); err != nil {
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

func processBatch(ctx context.Context, pool *pgxpool.Pool, mail mailer.Mailer) error {
	tx, err := pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	rows, err := tx.Query(ctx,
		`select o.id, o.application_id, o.event_type, o.payload, o.attempts, u.email, a.application_no, coalesce(a.form->>'firstName', '')
		 from app_private.notification_outbox o
		 join app_private.applications a on a.id = o.application_id
		 join app_private.users u on u.id = a.user_id
		 where o.status = 'PENDING' and o.next_attempt_at <= now()
		 order by o.next_attempt_at asc
		 limit $1
		 for update of o skip locked`,
		batchSize,
	)
	if err != nil {
		return err
	}
	var claimed []outboxRow
	for rows.Next() {
		var r outboxRow
		if err := rows.Scan(&r.ID, &r.ApplicationID, &r.EventType, &r.Payload, &r.Attempts, &r.Email, &r.ApplicationNo, &r.FirstName); err != nil {
			rows.Close()
			return err
		}
		claimed = append(claimed, r)
	}
	rows.Close()
	if err := tx.Commit(ctx); err != nil {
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
		if sendErr == nil {
			_, _ = pool.Exec(ctx, `update app_private.notification_outbox set status = 'SENT' where id = $1`, r.ID)
			continue
		}

		attempts := r.Attempts + 1
		if attempts >= maxAttempts {
			_, _ = pool.Exec(ctx,
				`update app_private.notification_outbox set status = 'FAILED', attempts = $2, last_error = $3 where id = $1`,
				r.ID, attempts, sendErr.Error(),
			)
			continue
		}
		delay := retrySchedule[attempts-1]
		_, _ = pool.Exec(ctx,
			`update app_private.notification_outbox
			 set attempts = $2, next_attempt_at = now() + $3, last_error = $4
			 where id = $1`,
			r.ID, attempts, delay, sendErr.Error(),
		)
	}
	return nil
}

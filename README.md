# welfare-service

Go/Gin backend for a demo Thai welfare-card registration system: email-OTP login, a 5-step citizen application with document upload, self-declared eligibility screening, and an admin review/approval workflow.

> **This is a demonstration system.** Its `APPROVED` status is an internal demo workflow result, not an official government eligibility decision. It does not query any government database, tax record, land registry, or financial institution — all screening runs on data the citizen typed in themselves.

Companion frontend: [`welfare-web`](../welfare-web) (Vue 3). This service is the only thing it talks to — no Supabase or AWS credentials ever reach the browser.

## What this service does

- **Auth**: passwordless email OTP (6 digits, 5-minute lifetime), no passwords anywhere.
- **Roles**: `USER` (citizens, the default) and `ADMIN` (provisioned directly in the database — there is no self-service admin signup).
- **Citizen flow**: create a draft application → fill a 5-step form → upload required documents (ID card + income evidence, both to private S3) → submit → wait for review.
- **Screening**: a self-declared eligibility check (`WELFARE_RULESET_2569_V1`) runs on submit — income/assets/land/etc. thresholds, no external verification.
- **Admin flow**: review the queue, inspect documents via short-lived presigned URLs, approve or reject with an atomic, optimistic-locked transaction.
- **Notifications**: approval/rejection emails are queued in a transactional outbox and sent by an in-process worker (retries with backoff), not sent inline from the request.

For the full design — OTP policy, DB schema/ER diagram, screening thresholds, roles — see the architecture doc (ask whoever holds the team's design docs link, or regenerate it from source).

## Tech stack

| Layer | Choice |
| --- | --- |
| Language/framework | Go 1.26+, [Gin](https://github.com/gin-gonic/gin) |
| Database | PostgreSQL (Supabase-managed), accessed via [pgx/v5](https://github.com/jackc/pgx) — schema `app_private` |
| File storage | Private AWS S3 bucket |
| Email | AWS SES, sent over SMTP (`net/smtp`), not the SES API |
| API docs | [swaggo](https://github.com/swaggo/swag) — served at `/swagger/index.html` |

## Prerequisites

Before you start, you need:

1. **Go 1.26 or newer** — `go version`
2. **A PostgreSQL database** with network access from your machine (a [Supabase](https://supabase.com) project's Postgres works out of the box; any other reachable Postgres 14+ also works).
3. **An AWS account** with:
   - A private S3 bucket (Block Public Access on).
   - An SES SMTP credential (**not** a regular AWS access key — SES has a separate "SMTP credentials" section in its console) with a verified sender identity, in a region where SES is out of sandbox mode (or with your test recipient also verified, if still in sandbox).

If you don't have these yet, get them first — the service will refuse to start without a working database URL, and OTP emails simply won't send without a working SMTP credential (the server still boots either way).

## Quick start (from a fresh clone)

```bash
# 1. Get dependencies
go mod download

# 2. Create your local env file
cp .env.example .env
# then open .env and fill in every value — see the table below for what each one means

# 3. Apply the database schema (pick ONE option)

# Option A — you have the Supabase CLI and this is a Supabase project:
supabase db push

# Option B — you don't have the CLI, but you have `psql`:
psql "$DATABASE_URL" -f supabase/migrations/0001_init.sql

# Option C — you don't have psql either, use Go directly:
cat <<'EOF' > /tmp/migrate.go
package main
import ("context";"os";"github.com/jackc/pgx/v5")
func main() {
    sql, _ := os.ReadFile("supabase/migrations/0001_init.sql")
    conn, err := pgx.Connect(context.Background(), os.Getenv("DATABASE_URL"))
    if err != nil { panic(err) }
    defer conn.Close(context.Background())
    if _, err := conn.Exec(context.Background(), string(sql)); err != nil { panic(err) }
}
EOF
set -a && source .env && set +a
go run /tmp/migrate.go && rm /tmp/migrate.go

# 4. Run it
go run ./cmd/server
```

You should see the full route table print, then `listening on :8080`. Check it's alive:

```bash
curl http://localhost:8080/healthz
# {"status":"ok"}
```

Then open **http://localhost:8080/swagger/index.html** to browse and try every endpoint interactively.

`.env` is loaded automatically on startup (see `loadDotEnv` in `internal/config/config.go`) — you don't need to `source` it yourself before `go run`.

## Environment variables

All of these are **required** unless marked optional. The server refuses to start (`config: missing required env var ...`) if any required one is empty.

| Variable | Example | What it's for |
| --- | --- | --- |
| `DATABASE_URL` | `postgresql://postgres:PASSWORD@db.xxxx.supabase.co:5432/postgres?sslmode=require` | Postgres connection string. Must include `sslmode=require`. |
| `SESSION_COOKIE_DOMAIN` | `localhost` | Domain the session cookie is scoped to. |
| `CORS_ALLOWED_ORIGIN` | `http://localhost:5173` | The **exact** frontend origin allowed to make credentialed requests. Optional — defaults to `http://localhost:5173` if unset. |
| `S3_BUCKET` | `my-welfare-bucket` | Private S3 bucket for uploaded documents. |
| `S3_REGION` | `ap-southeast-1` | Region of that bucket. |
| `PORT` | `8080` | Port the API listens on. |
| `SMTP_HOST` | `email-smtp.eu-west-1.amazonaws.com` | Your SES SMTP endpoint (region-specific — check the SES console). |
| `SMTP_PORT` | `587` | SMTP port (587 for STARTTLS). |
| `SMTP_USER` | — | SES **SMTP** username (from SES's "SMTP Settings" page — different from an IAM access key). |
| `SMTP_PASS` | — | SES SMTP password. |
| `SES_FROM_ADDRESS` | `no-reply@yourdomain.com` | Must be a **verified** sender identity in SES, in the same region as `SMTP_HOST`. |
| `AWS_ACCESS_KEY_ID` | — | Needed for S3 access (`s3:PutObject`, `s3:GetObject`, `s3:DeleteObject` on the bucket above). |
| `AWS_SECRET_ACCESS_KEY` | — | Paired with the key above. |
| `AWS_REGION` | `eu-west-1` | Region the AWS SDK defaults to (S3 uses `S3_REGION` explicitly; this covers everything else the SDK needs a region for). |
| `OTP_PEPPER` | a long random string | HMAC key for hashing OTP codes before storage. Generate with `openssl rand -hex 32`. |
| `CITIZEN_ID_PEPPER` | a long random string | HMAC key for hashing citizen IDs. **Must be different from `OTP_PEPPER`** — rotating one must not invalidate the other. Generate the same way. |
| `SUPER_ADMIN_EMAIL` *(optional)* | `admin@yourorg.com` | If set together with `SUPER_ADMIN_CODE`, this one email can log in with that fixed code instead of a real OTP, and is auto-promoted to `ADMIN` on first use. Leave both blank (the default) to disable this entirely. Meant only for bootstrapping the first admin account or local dev. |
| `SUPER_ADMIN_CODE` *(optional)* | `999999` | The fixed 6-digit bypass code paired with `SUPER_ADMIN_EMAIL`. |

**Never commit `.env`.** It's already git-ignored.

## Running tests

```bash
go test ./...
```

Most tests are pure unit tests and always run. Tests that need a real database are gated behind `TEST_DATABASE_URL` and **skip silently** if it's unset:

```bash
TEST_DATABASE_URL="$DATABASE_URL" go test ./...
```

⚠️ Point `TEST_DATABASE_URL` at a **disposable** database, not your real data — these tests insert and delete real rows (users, applications, sessions, outbox entries). Running them against a database you care about will leave test junk behind.

## Project structure

```
cmd/server/main.go          — entrypoint: wires config, DB pool, mailer, S3, router, and starts the outbox worker goroutine
internal/config/            — env var loading (including .env autoload)
internal/dbtx/               — pgxpool construction
internal/authotp/            — OTP generation, hashing, rate limiting
internal/citizenid/          — citizen ID normalization/hashing (format-only, no checksum — see code comments)
internal/session/            — server-side session store + Gin auth/role middleware
internal/mailer/             — SMTP mailer + the 3 real email templates
internal/storage/            — S3 object store (put/presign/delete)
internal/application/        — application form model, validation, and screening rules
internal/httpapi/            — all HTTP handlers, router, middleware (CORS, body limits, logging)
internal/worker/             — the outbox poller that actually sends queued emails
internal/docs/               — generated Swagger/OpenAPI spec (regenerate with the command below)
supabase/migrations/         — SQL schema
```

To regenerate the Swagger docs after changing any handler's `@` annotations:

```bash
go run github.com/swaggo/swag/cmd/swag@v1.16.6 init -g cmd/server/main.go -o internal/docs
```

## A few things worth knowing before you touch this

- Vue (or anything else) should only ever talk to this API — never give a frontend direct Supabase or AWS credentials.
- Every backend-derived field (`status`, `role`, `applicationNo`, `screeningResult`, etc.) is computed server-side and rejected if a client tries to send it — request bodies use strict JSON decoding that errors on unknown fields.
- The full citizen ID is never stored or returned — only its HMAC hash (for uniqueness lookups) and last 4 digits.
- `DELETE /api/v1/admin/applications/:id` exists **only for local dev/testing** (to reset a test account without burning another OTP email). It hard-deletes with no audit trail and must never be exposed in a real deployment.

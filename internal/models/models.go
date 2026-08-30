// Package models holds GORM struct mappings for every table in the
// app_private schema (supabase/migrations/0001_init.sql). Column types are
// plain Go primitives (string for enum/inet columns, []byte for jsonb) —
// pgx already round-trips these correctly at the wire level, so no custom
// Scanner/Valuer types are needed.
//
// Every ID field carries `default:gen_random_uuid()` so GORM omits it from
// INSERT when empty and reads the DB-generated value back via RETURNING.
// CreatedAt/UpdatedAt use GORM's naming convention, so GORM manages them
// itself instead of relying on the column's `now()` default.
package models

import "time"

type User struct {
	ID              string    `gorm:"column:id;primaryKey;default:gen_random_uuid()"`
	Email           string    `gorm:"column:email"`
	EmailNormalized string    `gorm:"column:email_normalized"`
	Role            string    `gorm:"column:role"`
	CreatedAt       time.Time `gorm:"column:created_at"`
}

func (User) TableName() string { return "app_private.users" }

type EmailOTPChallenge struct {
	ID              string    `gorm:"column:id;primaryKey;default:gen_random_uuid()"`
	EmailNormalized string    `gorm:"column:email_normalized"`
	Purpose         string    `gorm:"column:purpose"`
	CodeHash        string    `gorm:"column:code_hash"`
	Status          string    `gorm:"column:status"`
	Attempts        int       `gorm:"column:attempts"`
	MaxAttempts     int       `gorm:"column:max_attempts"`
	RequesterIP     string    `gorm:"column:requester_ip"`
	ExpiresAt       time.Time `gorm:"column:expires_at"`
	CreatedAt       time.Time `gorm:"column:created_at"`
}

func (EmailOTPChallenge) TableName() string { return "app_private.email_otp_challenges" }

type Session struct {
	ID        string     `gorm:"column:id;primaryKey;default:gen_random_uuid()"`
	UserID    string     `gorm:"column:user_id"`
	TokenHash string     `gorm:"column:token_hash"`
	Role      string     `gorm:"column:role"`
	ExpiresAt time.Time  `gorm:"column:expires_at"`
	RevokedAt *time.Time `gorm:"column:revoked_at"`
	CreatedAt time.Time  `gorm:"column:created_at"`
}

func (Session) TableName() string { return "app_private.sessions" }

type Application struct {
	ID              string     `gorm:"column:id;primaryKey;default:gen_random_uuid()"`
	UserID          string     `gorm:"column:user_id"`
	ApplicationNo   *string    `gorm:"column:application_no"`
	Status          string     `gorm:"column:status"`
	CitizenIDHash   *string    `gorm:"column:citizen_id_hash"`
	CitizenIDLast4  *string    `gorm:"column:citizen_id_last4"`
	Form            []byte     `gorm:"column:form"`
	ScreeningResult *string    `gorm:"column:screening_result"`
	FailedRules     []byte     `gorm:"column:failed_rules"`
	RuleSetVersion  *string    `gorm:"column:rule_set_version"`
	Version         int        `gorm:"column:version"`
	SubmittedAt     *time.Time `gorm:"column:submitted_at"`
	ApprovedAt      *time.Time `gorm:"column:approved_at"`
	ApprovedBy      *string    `gorm:"column:approved_by"`
	CreatedAt       time.Time  `gorm:"column:created_at"`
	UpdatedAt       time.Time  `gorm:"column:updated_at"`
}

func (Application) TableName() string { return "app_private.applications" }

type Document struct {
	ID            string    `gorm:"column:id;primaryKey;default:gen_random_uuid()"`
	ApplicationID string    `gorm:"column:application_id"`
	DocumentType  string    `gorm:"column:document_type"`
	ObjectKey     string    `gorm:"column:object_key"`
	FileHash      string    `gorm:"column:file_hash"`
	SizeBytes     int64     `gorm:"column:size_bytes"`
	MimeType      string    `gorm:"column:mime_type"`
	ScanStatus    string    `gorm:"column:scan_status"`
	CreatedAt     time.Time `gorm:"column:created_at"`
}

func (Document) TableName() string { return "app_private.documents" }

type ApplicationReview struct {
	ID            string    `gorm:"column:id;primaryKey;default:gen_random_uuid()"`
	ApplicationID string    `gorm:"column:application_id"`
	AdminID       string    `gorm:"column:admin_id"`
	Decision      string    `gorm:"column:decision"`
	Note          string    `gorm:"column:note"`
	Version       int       `gorm:"column:version"`
	CreatedAt     time.Time `gorm:"column:created_at"`
}

func (ApplicationReview) TableName() string { return "app_private.application_reviews" }

type NotificationOutbox struct {
	ID            string    `gorm:"column:id;primaryKey;default:gen_random_uuid()"`
	ApplicationID string    `gorm:"column:application_id"`
	EventType     string    `gorm:"column:event_type"`
	Payload       []byte    `gorm:"column:payload"`
	Status        string    `gorm:"column:status"`
	Attempts      int       `gorm:"column:attempts"`
	NextAttemptAt time.Time `gorm:"column:next_attempt_at"`
	LastError     *string   `gorm:"column:last_error"`
	CreatedAt     time.Time `gorm:"column:created_at"`
}

func (NotificationOutbox) TableName() string { return "app_private.notification_outbox" }

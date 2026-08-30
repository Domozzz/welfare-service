-- supabase/migrations/0001_init.sql
create schema if not exists app_private;

create type app_private.user_role as enum ('USER', 'ADMIN');

create table app_private.users (
    id uuid primary key default gen_random_uuid(),
    email text not null,
    email_normalized text not null unique,
    role app_private.user_role not null default 'USER',
    created_at timestamptz not null default now()
);

create type app_private.otp_purpose as enum ('LOGIN');
create type app_private.otp_status as enum ('PENDING', 'CONSUMED', 'EXPIRED', 'SEND_FAILED');

create table app_private.email_otp_challenges (
    id uuid primary key default gen_random_uuid(),
    email_normalized text not null,
    purpose app_private.otp_purpose not null default 'LOGIN',
    code_hash text not null,
    status app_private.otp_status not null default 'PENDING',
    attempts int not null default 0,
    max_attempts int not null default 5,
    requester_ip inet,
    expires_at timestamptz not null,
    created_at timestamptz not null default now()
);
create index idx_otp_lookup on app_private.email_otp_challenges (email_normalized, purpose, status, expires_at);

create table app_private.sessions (
    id uuid primary key default gen_random_uuid(),
    user_id uuid not null references app_private.users(id),
    token_hash text not null unique,
    role app_private.user_role not null,
    expires_at timestamptz not null,
    revoked_at timestamptz,
    created_at timestamptz not null default now()
);

create type app_private.application_status as enum ('DRAFT', 'PENDING_REVIEW', 'APPROVED', 'REJECTED');

create table app_private.applications (
    id uuid primary key default gen_random_uuid(),
    user_id uuid not null unique references app_private.users(id),
    application_no text unique,
    status app_private.application_status not null default 'DRAFT',
    citizen_id_hash text unique,
    citizen_id_last4 text,
    form jsonb not null default '{}'::jsonb,
    screening_result text,
    failed_rules jsonb,
    rule_set_version text,
    version int not null default 1,
    submitted_at timestamptz,
    approved_at timestamptz,
    approved_by uuid references app_private.users(id),
    created_at timestamptz not null default now(),
    updated_at timestamptz not null default now()
);

create type app_private.document_type as enum ('ID_CARD_COPY', 'INCOME_EVIDENCE', 'OTHER');
create type app_private.scan_status as enum ('NOT_SCANNED');

create table app_private.documents (
    id uuid primary key default gen_random_uuid(),
    application_id uuid not null references app_private.applications(id) on delete cascade,
    document_type app_private.document_type not null,
    object_key text not null unique,
    file_hash text not null,
    size_bytes bigint not null,
    mime_type text not null,
    scan_status app_private.scan_status not null default 'NOT_SCANNED',
    created_at timestamptz not null default now()
);
create unique index uq_document_single_per_type
    on app_private.documents (application_id, document_type)
    where document_type in ('ID_CARD_COPY', 'INCOME_EVIDENCE');

create type app_private.review_decision as enum ('APPROVED', 'REJECTED');

create table app_private.application_reviews (
    id uuid primary key default gen_random_uuid(),
    application_id uuid not null references app_private.applications(id),
    admin_id uuid not null references app_private.users(id),
    decision app_private.review_decision not null,
    note text,
    version int not null,
    created_at timestamptz not null default now()
);

create type app_private.outbox_status as enum ('PENDING', 'SENT', 'FAILED');

create table app_private.notification_outbox (
    id uuid primary key default gen_random_uuid(),
    application_id uuid not null references app_private.applications(id),
    event_type text not null,
    payload jsonb not null,
    status app_private.outbox_status not null default 'PENDING',
    attempts int not null default 0,
    next_attempt_at timestamptz not null default now(),
    last_error text,
    created_at timestamptz not null default now(),
    unique (application_id, event_type)
);

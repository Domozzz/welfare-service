package mailer

import (
	"context"
	"fmt"
	"net/smtp"
)

type Mailer interface {
	Send(ctx context.Context, toEmail, subject, body string) error
}

// smtpMailer sends via SES's SMTP interface (net/smtp), the same path
// AWS_ACCESS_KEY/SECRET-based SES API access would use but keyed off
// SMTP credentials instead — needed because IAM users often carry S3
// permissions without a matching ses:SendEmail grant.
type smtpMailer struct {
	host, port, user, pass, from string
}

func NewSES(host, port, user, pass, from string) (Mailer, error) {
	if host == "" || port == "" || user == "" || pass == "" || from == "" {
		return nil, fmt.Errorf("smtp mailer: host, port, user, pass, and from must all be set")
	}
	return &smtpMailer{host: host, port: port, user: user, pass: pass, from: from}, nil
}

func (m *smtpMailer) Send(ctx context.Context, toEmail, subject, body string) error {
	msg := "From: " + m.from + "\r\n" +
		"To: " + toEmail + "\r\n" +
		"Subject: " + subject + "\r\n" +
		"MIME-Version: 1.0\r\n" +
		"Content-Type: text/plain; charset=utf-8\r\n" +
		"\r\n" + body
	auth := smtp.PlainAuth("", m.user, m.pass, m.host)
	return smtp.SendMail(m.host+":"+m.port, auth, m.from, []string{toEmail}, []byte(msg))
}

type FakeMail struct {
	To, Subject, Body string
}

type Fake struct {
	Sent     []FakeMail
	FailNext bool
}

func (f *Fake) Send(ctx context.Context, toEmail, subject, body string) error {
	if f.FailNext {
		f.FailNext = false
		return fmt.Errorf("simulated send failure")
	}
	f.Sent = append(f.Sent, FakeMail{To: toEmail, Subject: subject, Body: body})
	return nil
}

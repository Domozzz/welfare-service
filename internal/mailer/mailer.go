package mailer

import (
	"context"
	"fmt"

	"github.com/aws/aws-sdk-go-v2/aws"
	awscfg "github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/service/ses"
	"github.com/aws/aws-sdk-go-v2/service/ses/types"
)

type Mailer interface {
	Send(ctx context.Context, toEmail, subject, body string) error
}

type sesMailer struct {
	client *ses.Client
	from   string
}

func NewSES(region, fromAddress string) (Mailer, error) {
	cfg, err := awscfg.LoadDefaultConfig(context.Background(), awscfg.WithRegion(region))
	if err != nil {
		return nil, fmt.Errorf("load aws config: %w", err)
	}
	return &sesMailer{client: ses.NewFromConfig(cfg), from: fromAddress}, nil
}

func (m *sesMailer) Send(ctx context.Context, toEmail, subject, body string) error {
	_, err := m.client.SendEmail(ctx, &ses.SendEmailInput{
		Source: aws.String(m.from),
		Destination: &types.Destination{
			ToAddresses: []string{toEmail},
		},
		Message: &types.Message{
			Subject: &types.Content{Data: aws.String(subject)},
			Body:    &types.Body{Text: &types.Content{Data: aws.String(body)}},
		},
	})
	return err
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

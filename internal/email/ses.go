package email

import (
	"context"
	"fmt"
	"html"

	"github.com/aws/aws-sdk-go-v2/service/sesv2"
	"github.com/aws/aws-sdk-go-v2/service/sesv2/types"
)

type sesClient interface {
	SendEmail(context.Context, *sesv2.SendEmailInput, ...func(*sesv2.Options)) (*sesv2.SendEmailOutput, error)
}

type SES struct {
	client sesClient
	from   string
}

func NewSES(client sesClient, from string) *SES {
	return &SES{client: client, from: from}
}

func (s *SES) SendMagicLink(ctx context.Context, recipient, link string) error {
	_, err := s.client.SendEmail(ctx, &sesv2.SendEmailInput{
		FromEmailAddress: &s.from,
		Destination: &types.Destination{
			ToAddresses: []string{recipient},
		},
		Content: &types.EmailContent{
			Simple: &types.Message{
				Subject: &types.Content{Data: stringPointer("Your AjarAI sign-in link"), Charset: stringPointer("UTF-8")},
				Body: &types.Body{
					Text: &types.Content{
						Data:    stringPointer(fmt.Sprintf("Use this link to sign in to AjarAI. It expires in 15 minutes:\n\n%s\n", link)),
						Charset: stringPointer("UTF-8"),
					},
					Html: &types.Content{
						Data:    stringPointer(fmt.Sprintf(`<p>Use this link to sign in to AjarAI. It expires in 15 minutes:</p><p><a href="%s">Sign in to AjarAI</a></p>`, html.EscapeString(link))),
						Charset: stringPointer("UTF-8"),
					},
				},
			},
		},
	})
	return err
}

func stringPointer(value string) *string {
	return &value
}

package service_test

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/Notifuse/notifuse/internal/domain"
	"github.com/Notifuse/notifuse/internal/service"
	"github.com/Notifuse/notifuse/pkg/logger"
	"github.com/stretchr/testify/require"
)

type outboundCapture func(*http.Request) (*http.Response, error)

func (c outboundCapture) Do(r *http.Request) (*http.Response, error) { return c(r) }

func TestProviderMessageAlternatives(t *testing.T) {
	log := logger.NewLogger()
	for _, kind := range []domain.EmailProviderKind{domain.EmailProviderKindBrevo, domain.EmailProviderKindSendGrid, domain.EmailProviderKindMailgun, domain.EmailProviderKindMailjet, domain.EmailProviderKindSparkPost, domain.EmailProviderKindPostmark} {
		t.Run(string(kind), func(t *testing.T) {
			const htmlBody = "<p>Orchard in bloom</p>"
			const address = "reader@example.org"
			status := 200
			calls := 0
			var htmlPart, plainPart string
			capture := outboundCapture(func(req *http.Request) (*http.Response, error) {
				calls++
				require.Equal(t, "POST", req.Method)
				require.Equal(t, "https", req.URL.Scheme)
				defer req.Body.Close()
				raw, e := io.ReadAll(req.Body)
				require.NoError(t, e)
				if kind == domain.EmailProviderKindMailgun {
					data, e := url.ParseQuery(string(raw))
					require.NoError(t, e)
					require.Contains(t, data.Get("to"), address)
					htmlPart, plainPart = data.Get("html"), data.Get("text")
				} else {
					type obj = map[string]any
					var m obj
					require.NoError(t, json.Unmarshal(raw, &m))
					require.Contains(t, string(raw), address)
					switch kind {
					case domain.EmailProviderKindSendGrid:
						parts := m["content"].([]any)
						require.Len(t, parts, 2)
						require.Equal(t, "text/plain", parts[0].(obj)["type"])
						require.Equal(t, "text/html", parts[1].(obj)["type"])
						htmlPart, plainPart = parts[1].(obj)["value"].(string), parts[0].(obj)["value"].(string)
					case domain.EmailProviderKindMailjet:
						msg := m["Messages"].([]any)[0].(obj)
						htmlPart, plainPart = msg["HTMLPart"].(string), msg["TextPart"].(string)
					case domain.EmailProviderKindSparkPost:
						content := m["content"].(obj)
						htmlPart, plainPart = content["html"].(string), content["text"].(string)
					case domain.EmailProviderKindBrevo:
						htmlPart, plainPart = m["htmlContent"].(string), m["textContent"].(string)
					case domain.EmailProviderKindPostmark:
						htmlPart, plainPart = m["HtmlBody"].(string), m["TextBody"].(string)
					}
				}
				return &http.Response{StatusCode: status, Body: io.NopCloser(strings.NewReader(`{"messageId":"simulation"}`)), Header: make(http.Header)}, nil
			})
			provider := &domain.EmailProvider{Kind: kind}
			var deliver func(context.Context, domain.SendEmailProviderRequest) error
			switch kind {
			case domain.EmailProviderKindBrevo:
				provider.Brevo = &domain.BrevoSettings{APIKey: "test"}
				deliver = service.NewBrevoService(capture, log).SendEmail
			case domain.EmailProviderKindSendGrid:
				provider.SendGrid = &domain.SendGridSettings{APIKey: "test"}
				deliver = service.NewSendGridService(capture, nil, log).SendEmail
			case domain.EmailProviderKindMailjet:
				provider.Mailjet = &domain.MailjetSettings{APIKey: "test", SecretKey: "test"}
				deliver = service.NewMailjetService(capture, nil, log).SendEmail
			case domain.EmailProviderKindSparkPost:
				provider.SparkPost = &domain.SparkPostSettings{APIKey: "test", Endpoint: "https://api.sparkpost.com"}
				deliver = service.NewSparkPostService(capture, nil, log).SendEmail
			case domain.EmailProviderKindMailgun:
				provider.Mailgun = &domain.MailgunSettings{APIKey: "test", Domain: "example.org", Region: "EU"}
				deliver = service.NewMailgunService(capture, nil, log, "").SendEmail
			case domain.EmailProviderKindPostmark:
				provider.Postmark = &domain.PostmarkSettings{ServerToken: "test"}
				deliver = service.NewPostmarkService(capture, nil, log).SendEmail
			}
			input := domain.SendEmailProviderRequest{Provider: provider, WorkspaceID: "test", IntegrationID: "test", FromName: "Farm", FromAddress: "sender@example.org", To: address, Subject: "Field notes", Content: htmlBody, TextContent: "Custom summary", MessageID: "sim-12"}
			require.NoError(t, deliver(context.Background(), input))
			require.Equal(t, htmlBody, htmlPart)
			require.Equal(t, input.TextContent, plainPart)
			input.TextContent = ""
			require.NoError(t, deliver(context.Background(), input))
			require.Equal(t, htmlBody, htmlPart)
			require.Equal(t, "Orchard in bloom", strings.TrimSpace(plainPart))
			status = 429
			require.Error(t, deliver(context.Background(), input))
			require.Equal(t, 3, calls)
		})
	}
}

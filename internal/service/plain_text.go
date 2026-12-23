package service

import (
	"github.com/Notifuse/notifuse/internal/domain"
	"github.com/Notifuse/notifuse/pkg/notifuse_mjml"
)

// Old queue entries and provider tests carry only HTML.
func messageText(request domain.SendEmailProviderRequest) string {
	if request.TextContent != "" {
		return request.TextContent
	}
	return notifuse_mjml.PlainText(request.Content)
}

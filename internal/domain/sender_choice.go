package domain

import "errors"

var ErrSenderUnavailable = errors.New("sender_id is not available on this email integration")

// Explicit per-message choices are strict. Only templates without an override
// use the integration's usual default selection.
func (p *EmailProvider) SenderFor(override, inherited string) (*EmailSender, error) {
	if override == "" {
		if p == nil {
			return nil, nil
		}
		return p.GetSender(inherited), nil
	}
	if p != nil {
		for i := range p.Senders {
			if p.Senders[i].ID == override {
				return &p.Senders[i], nil
			}
		}
	}
	return nil, ErrSenderUnavailable
}
func (b *Broadcast) SenderChoice(templateID string) string {
	for _, v := range b.TestSettings.Variations {
		if v.TemplateID == templateID {
			return v.SenderID
		}
	}
	return ""
}
func (b *Broadcast) HasSenderChoices() bool {
	for _, v := range b.TestSettings.Variations {
		if v.SenderID != "" {
			return true
		}
	}
	return false
}
func (b *Broadcast) CheckSenders(provider *EmailProvider, remainingOnly bool) error {
	if remainingOnly && b.CompletedAt != nil {
		return nil
	}
	choices := make(map[string]string)
	for _, v := range b.TestSettings.Variations {
		if remainingOnly && b.WinningTemplate != nil && *b.WinningTemplate != v.TemplateID {
			continue
		}
		if id, seen := choices[v.TemplateID]; seen && id != v.SenderID {
			return ErrSenderUnavailable
		}
		choices[v.TemplateID] = v.SenderID
		if v.SenderID != "" {
			if _, err := provider.SenderFor(v.SenderID, ""); err != nil {
				return err
			}
		}
	}
	return nil
}

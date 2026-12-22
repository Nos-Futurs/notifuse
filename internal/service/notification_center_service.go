package service

import (
	"context"
	"fmt"
	"strings"

	"github.com/Notifuse/notifuse/internal/domain"
	"github.com/Notifuse/notifuse/pkg/logger"
)

type NotificationCenterService struct {
	contactRepo   domain.ContactRepository
	workspaceRepo domain.WorkspaceRepository
	listRepo      domain.ListRepository
	logger        logger.Logger
}

func NewNotificationCenterService(
	contactRepo domain.ContactRepository,
	workspaceRepo domain.WorkspaceRepository,
	listRepo domain.ListRepository,
	logger logger.Logger,
) *NotificationCenterService {
	return &NotificationCenterService{
		contactRepo:   contactRepo,
		workspaceRepo: workspaceRepo,
		listRepo:      listRepo,
		logger:        logger,
	}
}

// GetContactPreferences returns the notification center data for a contact
// It returns public lists and public transactional notifications
func (s *NotificationCenterService) GetContactPreferences(ctx context.Context, workspaceID string, email string, emailHMAC string) (*domain.ContactPreferencesResponse, error) {
	// Verify that the email HMAC is valid
	// This is a simple security measure to verify the request is legitimate
	// The workspace should have a secret key that is used to generate the HMAC
	workspace, err := s.workspaceRepo.GetByID(ctx, workspaceID)
	if err != nil {
		s.logger.Error(fmt.Sprintf("Failed to get workspace: %v", err))
		return nil, fmt.Errorf("failed to get workspace: %w", err)
	}

	// Using the workspace's settings secret key to verify the HMAC
	secretKey := workspace.Settings.SecretKey

	if !domain.VerifyEmailHMAC(email, emailHMAC, secretKey) {
		return nil, fmt.Errorf("invalid email verification")
	}

	// Get the contact
	contact, err := s.contactRepo.GetContactByEmail(ctx, workspaceID, email)
	if err != nil {
		if strings.Contains(err.Error(), "contact not found") {
			return nil, err
		}
		s.logger.WithField("email", email).Error(fmt.Sprintf("Failed to get contact: %v", err))
		return nil, fmt.Errorf("failed to get contact: %w", err)
	}

	// Get public lists for this workspace
	var publicLists []*domain.List

	// Get lists using the list service

	lists, err := s.listRepo.GetLists(ctx, workspaceID)
	if err != nil {
		s.logger.Error(fmt.Sprintf("Failed to get lists: %v", err))
	} else {
		// Filter to only include public lists
		for _, list := range lists {
			if list.IsPublic && list.DeletedAt == nil {
				publicLists = append(publicLists, list)
			}
		}
	}

	visible := make(map[string]bool, len(lists))
	for _, list := range lists {
		if list.DeletedAt == nil {
			visible[list.ID] = list.IsPublic
		}
	}
	filtered := make([]*domain.ContactList, 0, len(contact.ContactLists))
	for _, m := range contact.ContactLists {
		if m == nil || m.DeletedAt != nil {
			continue
		}
		if public, exists := visible[m.ListID]; exists && (public || m.Status == domain.ContactListStatusActive) {
			filtered = append(filtered, m)
		}
	}
	copyContact := *contact
	copyContact.ContactLists = filtered
	contact = &copyContact
	policy := workspace.Settings.EmailTracking
	if policy == nil {
		policy = &domain.EmailTrackingSettings{OpensEnabled: workspace.Settings.EmailTrackingEnabled, ClicksEnabled: workspace.Settings.EmailTrackingEnabled, UnknownConsent: "track"}
	}
	return &domain.ContactPreferencesResponse{
		TrackingPolicy: policy,
		Contact:        contact,
		PublicLists:    publicLists,
		ContactLists:   contact.ContactLists,
		LogoURL:        workspace.Settings.LogoURL,
		WebsiteURL:     workspace.Settings.WebsiteURL,
	}, nil
}

// UpdateContactPreferences updates a contact's language and/or timezone
func (s *NotificationCenterService) UpdateContactPreferences(ctx context.Context, req *domain.UpdateContactPreferencesRequest) error {
	workspace, err := s.workspaceRepo.GetByID(ctx, req.WorkspaceID)
	if err != nil {
		s.logger.Error(fmt.Sprintf("Failed to get workspace: %v", err))
		return fmt.Errorf("failed to get workspace: %w", err)
	}

	if !domain.VerifyEmailHMAC(req.Email, req.EmailHMAC, workspace.Settings.SecretKey) {
		return fmt.Errorf("invalid email verification")
	}

	contact := &domain.Contact{Email: req.Email}
	if req.TrackingOpensConsent != nil {
		contact.TrackingOpensConsent = &domain.NullableString{String: *req.TrackingOpensConsent}
	}
	if req.TrackingClicksConsent != nil {
		contact.TrackingClicksConsent = &domain.NullableString{String: *req.TrackingClicksConsent}
	}
	if req.TrackingOpensConsent != nil || req.TrackingClicksConsent != nil {
		contact.TrackingConsentSource = "notification_center"
	}
	if req.Language != "" {
		contact.Language = &domain.NullableString{String: req.Language, IsNull: false}
	}
	if req.Timezone != "" {
		contact.Timezone = &domain.NullableString{String: req.Timezone, IsNull: false}
	}

	_, err = s.contactRepo.UpsertContact(ctx, req.WorkspaceID, contact)
	if err != nil {
		s.logger.Error(fmt.Sprintf("Failed to upsert contact preferences: %v", err))
		return fmt.Errorf("failed to update contact preferences: %w", err)
	}

	return nil
}

package service

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"time"

	"github.com/Notifuse/notifuse/internal/domain"
)

func undoCode(key, workspace, email, list string, changed time.Time) string {
	mac := hmac.New(sha256.New, []byte(key))
	json.NewEncoder(mac).Encode([]string{"notification-center/undo/v1", workspace, email, list, changed.UTC().Format(time.RFC3339Nano)})
	return base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}

func (s *ListService) UndoUnsubscribe(ctx context.Context, r domain.UndoRequest) (*domain.List, error) {
	denied := domain.Conflict("Membership cannot be restored")
	w, err := s.workspaceRepo.GetByID(ctx, r.WorkspaceID)
	if err != nil {
		return nil, err
	}
	key := w.Settings.SecretKey
	if key == "" || !hmac.Equal([]byte(r.EmailHMAC), []byte(domain.ComputeEmailHMAC(r.Email, key))) {
		return nil, domain.ErrMissingIdentity
	}
	membership, err := s.contactListRepo.GetContactListByIDs(ctx, w.ID, r.Email, r.ListID)
	var missing *domain.ErrContactListNotFound
	if errors.As(err, &missing) {
		return nil, denied
	}
	if err != nil {
		return nil, err
	}
	if membership == nil || membership.Status != domain.ContactListStatusUnsubscribed || membership.DeletedAt != nil {
		return nil, denied
	}
	expected := undoCode(key, w.ID, r.Email, r.ListID, membership.UpdatedAt)
	if !hmac.Equal([]byte(expected), []byte(r.Token)) {
		return nil, domain.InvalidInput{Cause: errors.New("invalid or expired undo code")}
	}
	list, err := s.repo.GetListByID(ctx, w.ID, r.ListID)
	if err != nil {
		return nil, err
	}
	ok, err := s.contactListRepo.RestoreMembership(ctx, w.ID, r.Email, r.ListID, membership.UpdatedAt)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, denied
	}
	return list, nil
}

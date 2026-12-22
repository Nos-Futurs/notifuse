package domain

import (
	"github.com/stretchr/testify/require"
	"strings"
	"testing"
)

func TestNotificationLimits(t *testing.T) {
	var create CreateTransactionalRequest
	create.WorkspaceID = "demo"
	create.Notification.Name = strings.Repeat("é", 256)
	create.Notification.ID = strings.Repeat("x", 33)
	require.ErrorContains(t, create.Validate(), "32 characters")
	create.Notification.ID = create.Notification.ID[:32]
	require.ErrorContains(t, create.Validate(), "255 characters")
	var update UpdateTransactionalRequest
	update.WorkspaceID = "demo"
	update.ID = create.Notification.ID
	update.Updates.Name = strings.Repeat("🌳", 255)
	require.NoError(t, update.Validate())
	update.Updates.Name += "é"
	require.ErrorContains(t, update.Validate(), "255 characters")
	update.ID += "a"
	require.ErrorContains(t, update.Validate(), "32 characters")
}

func TestNewWorkspaceSlug(t *testing.T) {
	for _, id := range []string{"BadId", strings.Repeat("a", 21)} {
		request := CreateWorkspaceRequest{ID: id, Name: "test"}
		require.ErrorContains(t, request.Validate(""), "invalid create workspace request: id")
	}
}

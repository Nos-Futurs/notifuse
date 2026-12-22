package repository

import (
	"context"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/golang/mock/gomock"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestMessageHistoryRepository_GetBySMTPMessageID(t *testing.T) {
	mockWorkspaceRepo, repo, mock, db, cleanup := setupMessageHistoryTest(t)
	defer cleanup()

	ctx := context.Background()
	ws := "ws-1"

	t.Run("found", func(t *testing.T) {
		mockWorkspaceRepo.EXPECT().GetConnection(gomock.Any(), ws).Return(db, nil)
		rows := sqlmock.NewRows([]string{"id", "contact_email", "automation_id"}).
			AddRow("m1", "jane@x.com", "auto-1")
		mock.ExpectQuery("SELECT id, contact_email, automation_id FROM message_history").
			WithArgs("orig@x.com").
			WillReturnRows(rows)

		m, err := repo.GetBySMTPMessageID(ctx, ws, "orig@x.com")
		require.NoError(t, err)
		require.NotNil(t, m)
		assert.Equal(t, "m1", m.ID)
		assert.Equal(t, "jane@x.com", m.ContactEmail)
		require.NotNil(t, m.AutomationID)
		assert.Equal(t, "auto-1", *m.AutomationID)
	})

	t.Run("not found returns nil", func(t *testing.T) {
		mockWorkspaceRepo.EXPECT().GetConnection(gomock.Any(), ws).Return(db, nil)
		mock.ExpectQuery("SELECT id, contact_email, automation_id FROM message_history").
			WithArgs("missing@x.com").
			WillReturnRows(sqlmock.NewRows([]string{"id", "contact_email", "automation_id"}))

		m, err := repo.GetBySMTPMessageID(ctx, ws, "missing@x.com")
		require.NoError(t, err)
		assert.Nil(t, m)
	})
}

func TestDeliveryTargets(t *testing.T) {
	ws, repo, mock, db, cleanup := setupMessageHistoryTest(t)
	defer cleanup()
	ctx := context.Background()
	ws.EXPECT().GetConnection(ctx, "w").Return(db, nil).Times(2)
	for _, fail := range []bool{false, true} {
		rows := sqlmock.NewRows([]string{"id", "contact_email"}).AddRow("a", "first@example.org").AddRow("b", "next@example.org")
		if fail {
			rows.RowError(1, context.Canceled)
		}
		mock.ExpectQuery("SELECT id, contact_email FROM message_history WHERE id = ANY").WithArgs(`{"a","b"}`).WillReturnRows(rows).RowsWillBeClosed()
		got, err := repo.DeliveryTargets(ctx, "w", []string{"a", "b"})
		if fail {
			require.ErrorIs(t, err, context.Canceled)
		} else {
			require.NoError(t, err)
			require.Equal(t, map[string]string{"a": "first@example.org", "b": "next@example.org"}, got)
		}
	}
	require.NoError(t, mock.ExpectationsWereMet())
}

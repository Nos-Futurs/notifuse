package queue

import (
	"errors"
	"github.com/Notifuse/notifuse/pkg/emailerror"
	"github.com/stretchr/testify/require"
	"testing"
	"time"
)

func TestProviderPressure(t *testing.T) {
	for _, c := range []struct {
		msg            string
		status         int
		limited, quota bool
	}{
		{"rate exceeded", 0, true, false}, {"", 429, true, false}, {"daily quota exceeded", 429, true, true}, {"mailbox quota exceeded", 0, false, false}, {"not_enough_credits", 402, true, true}, {"authentication rejected", 401, false, false},
	} {
		limited, quota := providerLimit(&emailerror.ClassifiedError{Original: errors.New(c.msg), HTTPStatus: c.status})
		require.Equal(t, c.limited, limited, c.msg)
		require.Equal(t, c.quota, quota, c.msg)
	}
	l := NewIntegrationRateLimiter()
	now := time.Now()
	for _, want := range []float64{5, 2, 1} {
		require.False(t, l.refused("a", now))
		require.Equal(t, want, float64(l.GetOrCreateLimiter("a", 600).Limit()))
	}
	require.Equal(t, 10., float64(l.GetOrCreateLimiter("b", 600).Limit()))
	require.False(t, l.refused("a", now.Add(29*time.Second)))
	require.True(t, l.refused("a", now.Add(30*time.Second)))
	l.accepted("a")
	require.False(t, l.refused("a", now.Add(time.Hour)))
	for range 12 {
		l.accepted("a")
	}
	require.Equal(t, 10., float64(l.GetOrCreateLimiter("a", 600).Limit()))
}

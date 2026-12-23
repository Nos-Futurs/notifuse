package service

import (
	"context"
	"github.com/Notifuse/notifuse/internal/domain"
	"github.com/Notifuse/notifuse/pkg/emailerror"
	"github.com/stretchr/testify/require"
	"net"
	"testing"
	"time"
)

func TestSMTPInterruptedGreeting(t *testing.T) {
	server, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	defer server.Close()
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	result := make(chan error, 1)
	go func() {
		result <- sendSMTPContext(ctx, &domain.SMTPSettings{Host: "127.0.0.1", Port: server.Addr().(*net.TCPAddr).Port}, "from@example.org", nil, nil, nil)
	}()
	server.(*net.TCPListener).SetDeadline(time.Now().Add(2 * time.Second))
	c, e := server.Accept()
	require.NoError(t, e)
	defer c.Close()
	cancel()
	select {
	case e := <-result:
		require.ErrorIs(t, e, context.Canceled)
	case <-time.After(time.Second):
		t.Fatal("blocked on SMTP greeting")
	}
	for _, kind := range []domain.EmailProviderKind{domain.EmailProviderKindSMTP, domain.EmailProviderKindSES} {
		classified := emailerror.NewClassifier().Classify(context.DeadlineExceeded, kind)
		require.True(t, classified.Retryable)
		require.False(t, classified.IsRecipientError())
	}
}

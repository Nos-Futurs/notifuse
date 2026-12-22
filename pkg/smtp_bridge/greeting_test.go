package smtp_bridge

import (
	"encoding/base64"
	"net"
	"net/textproto"
	"testing"
	"time"

	"github.com/Notifuse/notifuse/pkg/logger"
	"github.com/emersion/go-smtp"
	"github.com/stretchr/testify/require"
)

func TestAuthenticatedGreeting(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	s := smtp.NewServer(NewBackend(func(string, string) (string, error) { return "local", nil }, nil, logger.NewLogger()))
	s.Domain = "localhost"
	s.AllowInsecureAuth = true
	defer s.Close()
	go s.Serve(ln)
	c, err := net.DialTimeout("tcp", ln.Addr().String(), time.Second)
	require.NoError(t, err)
	defer c.Close()
	require.NoError(t, c.SetDeadline(time.Now().Add(4*time.Second)))
	proto := textproto.NewConn(c)
	_, _, err = proto.ReadResponse(220)
	require.NoError(t, err)
	for _, cmd := range []struct {
		line string
		code int
	}{
		{"EHLO test.local", 250},
		{"AUTH PLAIN " + base64.StdEncoding.EncodeToString([]byte("\x00local\x00fixture")), 235},
		{"EHLO test.local", 250},
		{"MAIL FROM:<user@example.org>", 250},
		{"QUIT", 221},
	} {
		require.NoError(t, proto.PrintfLine("%s", cmd.line))
		_, _, err = proto.ReadResponse(cmd.code)
		require.NoError(t, err)
	}
}

package config

import (
	"github.com/stretchr/testify/require"
	"strings"
	"testing"
)

func TestSecretKeyPolicy(t *testing.T) {
	for _, s := range []string{"", "short", "your-secret-key-here", strings.Repeat("x", 31), strings.Repeat("a", 32) + ","} {
		_, err := parseKeys(s)
		require.Error(t, err)
	}
	first := strings.Repeat("z", 32)
	keys, err := parseKeys(first + ",old")
	require.NoError(t, err)
	require.Equal(t, []string{first, "old"}, keys)
}

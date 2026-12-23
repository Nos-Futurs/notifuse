package crypto

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
)

// ClickProof binds the complete opaque redirect token to the sending workspace.
func ClickProof(key, token string) string {
	if key == "" {
		return ""
	}
	mac := hmac.New(sha256.New, []byte(key))
	mac.Write([]byte("notifuse/redirect/v1\x00"))
	mac.Write([]byte(token))
	return base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}
func ValidClick(key, token, proof string) bool {
	return key != "" && hmac.Equal([]byte(ClickProof(key, token)), []byte(proof))
}

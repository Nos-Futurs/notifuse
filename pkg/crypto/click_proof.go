package crypto

import (
	"crypto/hkdf"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"strconv"
	"strings"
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

// VerifyDeliveredLink accepts the wire format used in mail sent before migration.
// Keep the original timestamp spelling and purpose in the authenticated data.
func VerifyDeliveredLink(secret, route string, fields []string) bool {
	if secret == "" || len(fields) != 4 || (route != "v" && route != "r") {
		return false
	}
	stamp, signature, found := strings.Cut(fields[2], ".")
	if !found || len(signature) != 22 {
		return false
	}
	if _, err := strconv.ParseInt(stamp, 10, 64); err != nil {
		return false
	}
	for _, value := range fields {
		if strings.ContainsRune(value, 0) {
			return false
		}
	}
	key, err := hkdf.Key(sha256.New, []byte(secret), nil, "notifuse-tracking-v2", sha256.Size)
	if err != nil {
		return false
	}
	payload := strings.Join([]string{route, fields[0], fields[1], stamp, fields[3]}, "\x00")
	check := hmac.New(sha256.New, key)
	_, _ = check.Write([]byte(payload))
	supplied, err := base64.RawURLEncoding.Strict().DecodeString(signature)
	return err == nil && hmac.Equal(supplied, check.Sum(nil)[:16])
}

package control

import (
	"crypto/sha256"
	"encoding/base64"
	"strings"
)

type CreationPolicy struct {
	PrivateID string   `json:"privateID,omitempty"`
	Mode      string   `json:"mode"`
	Limit     int      `json:"limit"`
	Allowed   []string `json:"allowed,omitempty"`
}

func ValidID(s string) bool {
	b, e := base64.RawURLEncoding.Strict().DecodeString(s)
	return e == nil && len(b) == 32 && len(s) == 43
}
func OwnerID(token string) string {
	raw, ok := strings.CutPrefix(token, "owner.")
	if !ok || !ValidID(raw) {
		return ""
	}
	sum := sha256.Sum256([]byte(token))
	return base64.RawURLEncoding.EncodeToString(sum[:])
}

package modelendpoint

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"strings"
)

// NewKey returns a fresh 256-bit bearer token, hex encoded.
func NewKey() (string, error) {
	var raw [32]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return "", err
	}
	return hex.EncodeToString(raw[:]), nil
}

// ValidKey reports whether token is a 256-bit hex bearer key.
func ValidKey(token string) bool {
	if len(token) != hex.EncodedLen(len([32]byte{})) {
		return false
	}
	_, err := hex.DecodeString(token)
	return err == nil
}

// Hint is the key's last four characters, for display without the secret.
func Hint(token string) string {
	if len(token) < 4 {
		return ""
	}
	return token[len(token)-4:]
}

func authorized(header, key string) bool {
	const prefix = "Bearer "
	token := ""
	if len(header) >= len(prefix) && strings.EqualFold(header[:len(prefix)], prefix) {
		token = strings.TrimSpace(header[len(prefix):])
	}
	sum := sha256.Sum256([]byte(token))
	var want [sha256.Size]byte
	if key != "" {
		want = sha256.Sum256([]byte(key))
	}
	match := subtle.ConstantTimeCompare(sum[:], want[:]) == 1
	return key != "" && match
}

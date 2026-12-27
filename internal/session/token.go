package session

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"fmt"
)

const TokenBytes = 32

var tokenEncoding = base64.RawURLEncoding

func GenerateToken() (string, []byte, error) {
	raw := make([]byte, TokenBytes)
	if _, err := rand.Read(raw); err != nil {
		return "", nil, fmt.Errorf("generate session token: %w", err)
	}

	encoded := tokenEncoding.EncodeToString(raw)
	return encoded, HashToken(encoded), nil
}

func HashToken(token string) []byte {
	sum := sha256.Sum256([]byte(token))
	return sum[:]
}

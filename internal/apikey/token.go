package apikey

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"strings"
)

const (
	TokenPrefix  = "ps_live_"
	KeyIDBytes   = 8
	SecretBytes  = 32
	keyIDLength  = KeyIDBytes * 2
	secretLength = 43
)

var secretEncoding = base64.RawURLEncoding

type Token struct {
	KeyID  string
	Secret string
	Value  string
	Hash   []byte
}

func GenerateToken() (Token, error) {
	rawKeyID := make([]byte, KeyIDBytes)
	if _, err := rand.Read(rawKeyID); err != nil {
		return Token{}, fmt.Errorf("generate api key id: %w", err)
	}

	rawSecret := make([]byte, SecretBytes)
	if _, err := rand.Read(rawSecret); err != nil {
		return Token{}, fmt.Errorf("generate api key secret: %w", err)
	}

	keyID := hex.EncodeToString(rawKeyID)
	secret := secretEncoding.EncodeToString(rawSecret)
	value := FormatToken(keyID, secret)

	return Token{
		KeyID:  keyID,
		Secret: secret,
		Value:  value,
		Hash:   HashToken(value),
	}, nil
}

func FormatToken(keyID, secret string) string {
	return TokenPrefix + keyID + "_" + secret
}

func KeyPrefix(keyID string) string {
	return TokenPrefix + keyID
}

func HashToken(token string) []byte {
	sum := sha256.Sum256([]byte(token))
	return sum[:]
}

func ParseToken(token string) (keyID, secret string, ok bool) {
	rest, found := strings.CutPrefix(token, TokenPrefix)
	if !found {
		return "", "", false
	}

	keyID, secret, found = strings.Cut(rest, "_")
	if !found || !validKeyID(keyID) || !validSecret(secret) {
		return "", "", false
	}

	return keyID, secret, true
}

func VerifyTokenHash(expected []byte, token string) bool {
	computed := HashToken(token)
	return subtle.ConstantTimeCompare(expected, computed) == 1
}

func validKeyID(value string) bool {
	if len(value) != keyIDLength {
		return false
	}
	for i := 0; i < len(value); i++ {
		c := value[i]
		if (c < '0' || c > '9') && (c < 'a' || c > 'f') {
			return false
		}
	}

	return true
}

func validSecret(value string) bool {
	if len(value) != secretLength {
		return false
	}

	decoded, err := secretEncoding.DecodeString(value)
	return err == nil && len(decoded) == SecretBytes
}

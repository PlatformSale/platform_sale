package csrf

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
)

var (
	ErrInvalidKey       = errors.New("invalid csrf key")
	ErrInvalidTTL       = errors.New("invalid csrf ttl")
	ErrMissing          = errors.New("csrf token missing")
	ErrMismatch         = errors.New("csrf token mismatch")
	ErrMalformed        = errors.New("malformed csrf token")
	ErrInvalidSignature = errors.New("invalid csrf token signature")
	ErrExpired          = errors.New("csrf token expired")
)

const tokenBytes = 32

var encoding = base64.RawURLEncoding

type Codec struct {
	keys [][]byte
	ttl  time.Duration
	now  func() time.Time
}

func New(keys [][]byte, ttl time.Duration, now func() time.Time) (*Codec, error) {
	if len(keys) == 0 {
		return nil, fmt.Errorf("%w: at least one key is required", ErrInvalidKey)
	}
	if ttl <= 0 {
		return nil, fmt.Errorf("%w: must be positive", ErrInvalidTTL)
	}

	copied := make([][]byte, len(keys))
	for i, key := range keys {
		if len(key) == 0 {
			return nil, fmt.Errorf("%w: key must not be empty", ErrInvalidKey)
		}
		copied[i] = append([]byte(nil), key...)
	}
	if now == nil {
		now = time.Now
	}

	return &Codec{
		keys: copied,
		ttl:  ttl,
		now:  now,
	}, nil
}

func (c *Codec) TTL() time.Duration {
	return c.ttl
}

func (c *Codec) Issue() (string, error) {
	random := make([]byte, tokenBytes)
	if _, err := rand.Read(random); err != nil {
		return "", fmt.Errorf("generate csrf token: %w", err)
	}

	payload := encoding.EncodeToString(random) + "." + strconv.FormatInt(c.now().Add(c.ttl).UTC().Unix(), 10)
	signature := sign(payload, c.keys[0])

	return payload + "." + encoding.EncodeToString(signature), nil
}

func (c *Codec) Verify(value string) error {
	parts := strings.Split(value, ".")
	if len(parts) != 3 || parts[0] == "" || parts[1] == "" || parts[2] == "" {
		return ErrMalformed
	}

	signature, err := encoding.DecodeString(parts[2])
	if err != nil {
		return ErrMalformed
	}
	payload := parts[0] + "." + parts[1]
	if !c.validSignature(payload, signature) {
		return ErrInvalidSignature
	}

	expiresAt, err := strconv.ParseInt(parts[1], 10, 64)
	if err != nil || expiresAt <= 0 {
		return ErrMalformed
	}
	if !c.now().UTC().Before(time.Unix(expiresAt, 0).UTC()) {
		return ErrExpired
	}

	return nil
}

func (c *Codec) Check(cookieValue, formValue string) error {
	if cookieValue == "" || formValue == "" {
		return ErrMissing
	}
	if !hmac.Equal([]byte(cookieValue), []byte(formValue)) {
		return ErrMismatch
	}

	return c.Verify(cookieValue)
}

func (c *Codec) validSignature(payload string, signature []byte) bool {
	for _, key := range c.keys {
		if hmac.Equal(signature, sign(payload, key)) {
			return true
		}
	}

	return false
}

func sign(payload string, key []byte) []byte {
	mac := hmac.New(sha256.New, key)
	_, _ = mac.Write([]byte(payload))
	return mac.Sum(nil)
}

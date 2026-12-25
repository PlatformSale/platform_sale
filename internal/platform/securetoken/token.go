package securetoken

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
)

var (
	ErrInvalidKey       = errors.New("invalid token key")
	ErrInvalidClaims    = errors.New("invalid token claims")
	ErrMalformed        = errors.New("malformed token")
	ErrInvalidSignature = errors.New("invalid token signature")
	ErrExpired          = errors.New("token expired")
	ErrWrongPurpose     = errors.New("unexpected token purpose")
)

var encoding = base64.RawURLEncoding

type Claims struct {
	Purpose   string
	CompanyID uuid.UUID
	UserID    uuid.UUID
	ExpiresAt time.Time
}

type payload struct {
	Purpose   string `json:"purpose"`
	CompanyID string `json:"company_id"`
	UserID    string `json:"user_id"`
	ExpiresAt int64  `json:"exp"`
}

type Codec struct {
	keys [][]byte
	now  func() time.Time
}

func New(keys [][]byte, now func() time.Time) (*Codec, error) {
	if len(keys) == 0 {
		return nil, fmt.Errorf("%w: at least one key is required", ErrInvalidKey)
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
		now:  now,
	}, nil
}

func (c *Codec) Sign(claims Claims) (string, error) {
	if err := validateClaims(claims); err != nil {
		return "", err
	}

	body, err := json.Marshal(payload{
		Purpose:   claims.Purpose,
		CompanyID: claims.CompanyID.String(),
		UserID:    claims.UserID.String(),
		ExpiresAt: claims.ExpiresAt.UTC().Unix(),
	})
	if err != nil {
		return "", fmt.Errorf("marshal token payload: %w", err)
	}

	encodedPayload := encoding.EncodeToString(body)
	signature := sign([]byte(encodedPayload), c.keys[0])

	return encodedPayload + "." + encoding.EncodeToString(signature), nil
}

func (c *Codec) Verify(token, expectedPurpose string) (Claims, error) {
	encodedPayload, encodedSignature, ok := strings.Cut(token, ".")
	if !ok || encodedPayload == "" || encodedSignature == "" || strings.Contains(encodedSignature, ".") {
		return Claims{}, ErrMalformed
	}

	signature, err := encoding.DecodeString(encodedSignature)
	if err != nil {
		return Claims{}, ErrMalformed
	}
	if !c.validSignature([]byte(encodedPayload), signature) {
		return Claims{}, ErrInvalidSignature
	}

	body, err := encoding.DecodeString(encodedPayload)
	if err != nil {
		return Claims{}, ErrMalformed
	}

	var p payload
	if err := json.Unmarshal(body, &p); err != nil {
		return Claims{}, ErrMalformed
	}

	claims, err := p.claims()
	if err != nil {
		return Claims{}, err
	}
	if expectedPurpose != "" && claims.Purpose != expectedPurpose {
		return Claims{}, fmt.Errorf("%w: %q", ErrWrongPurpose, claims.Purpose)
	}
	if !c.now().UTC().Before(claims.ExpiresAt) {
		return Claims{}, ErrExpired
	}

	return claims, nil
}

func (c *Codec) validSignature(payload, signature []byte) bool {
	for _, key := range c.keys {
		if hmac.Equal(signature, sign(payload, key)) {
			return true
		}
	}

	return false
}

func (p payload) claims() (Claims, error) {
	companyID, err := uuid.Parse(p.CompanyID)
	if err != nil {
		return Claims{}, ErrMalformed
	}
	userID, err := uuid.Parse(p.UserID)
	if err != nil {
		return Claims{}, ErrMalformed
	}
	if p.ExpiresAt <= 0 {
		return Claims{}, ErrMalformed
	}

	claims := Claims{
		Purpose:   p.Purpose,
		CompanyID: companyID,
		UserID:    userID,
		ExpiresAt: time.Unix(p.ExpiresAt, 0).UTC(),
	}
	if err := validateClaims(claims); err != nil {
		return Claims{}, ErrMalformed
	}

	return claims, nil
}

func validateClaims(claims Claims) error {
	if strings.TrimSpace(claims.Purpose) == "" {
		return fmt.Errorf("%w: purpose is required", ErrInvalidClaims)
	}
	if claims.CompanyID == uuid.Nil {
		return fmt.Errorf("%w: company id is required", ErrInvalidClaims)
	}
	if claims.UserID == uuid.Nil {
		return fmt.Errorf("%w: user id is required", ErrInvalidClaims)
	}
	if claims.ExpiresAt.IsZero() {
		return fmt.Errorf("%w: expiration is required", ErrInvalidClaims)
	}

	return nil
}

func sign(payload, key []byte) []byte {
	mac := hmac.New(sha256.New, key)
	_, _ = mac.Write(payload)
	return mac.Sum(nil)
}

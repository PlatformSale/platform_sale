package session

import (
	"fmt"
	"net/netip"
	"time"

	"github.com/google/uuid"
)

const tokenHashLen = 32

type Session struct {
	ID          uuid.UUID
	UserID      uuid.UUID
	CompanyID   uuid.UUID
	TokenHash   []byte
	CreatedAt   time.Time
	ActivatedAt *time.Time
	LastSeenAt  time.Time
	ExpiresAt   time.Time
	RevokedAt   *time.Time
	IP          netip.Addr
	UserAgent   string
}

func NewPending(
	companyID uuid.UUID,
	userID uuid.UUID,
	tokenHash []byte,
	now time.Time,
	linkTTL time.Duration,
	ip netip.Addr,
	userAgent string,
) (*Session, error) {
	if companyID == uuid.Nil {
		return nil, fmt.Errorf("%w: must not be empty", ErrInvalidCompanyID)
	}
	if userID == uuid.Nil {
		return nil, fmt.Errorf("%w: must not be empty", ErrInvalidUserID)
	}
	if len(tokenHash) != tokenHashLen {
		return nil, fmt.Errorf("%w: must be %d bytes", ErrInvalidTokenHash, tokenHashLen)
	}
	if linkTTL <= 0 {
		return nil, fmt.Errorf("%w: must be positive", ErrInvalidTTL)
	}

	now = now.UTC()
	s := &Session{
		UserID:     userID,
		CompanyID:  companyID,
		TokenHash:  append([]byte(nil), tokenHash...),
		CreatedAt:  now,
		LastSeenAt: now,
		ExpiresAt:  now.Add(linkTTL),
		UserAgent:  userAgent,
	}
	if ip.IsValid() {
		s.IP = ip
	}

	return s, nil
}

func (s *Session) Activate(tokenHash []byte, now time.Time, ttl time.Duration) error {
	if len(tokenHash) != tokenHashLen {
		return fmt.Errorf("%w: must be %d bytes", ErrInvalidTokenHash, tokenHashLen)
	}
	if ttl <= 0 {
		return fmt.Errorf("%w: must be positive", ErrInvalidTTL)
	}
	if s.ActivatedAt != nil {
		return ErrNotPending
	}
	if s.RevokedAt != nil {
		return ErrRevoked
	}

	now = now.UTC()
	if !now.Before(s.ExpiresAt) {
		return ErrExpired
	}

	s.TokenHash = append([]byte(nil), tokenHash...)
	s.ActivatedAt = &now
	s.LastSeenAt = now
	s.ExpiresAt = now.Add(ttl)

	return nil
}

func (s *Session) Revoke(now time.Time) {
	if s.RevokedAt != nil {
		return
	}

	now = now.UTC()
	s.RevokedAt = &now
}

func (s *Session) Touch(now time.Time) {
	now = now.UTC()
	if now.After(s.LastSeenAt) {
		s.LastSeenAt = now
	}
}

func (s *Session) IsPending(now time.Time) bool {
	return s.ActivatedAt == nil && s.RevokedAt == nil && now.UTC().Before(s.ExpiresAt)
}

func (s *Session) IsActive(now time.Time) bool {
	return s.ActivatedAt != nil && s.RevokedAt == nil && now.UTC().Before(s.ExpiresAt)
}

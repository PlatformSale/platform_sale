package apikey

import (
	"fmt"
	"sort"
	"strings"
)

const (
	ScopeCustomersRead  = "customers:read"
	ScopeCustomersWrite = "customers:write"
)

var availableScopes = []string{
	ScopeCustomersRead,
	ScopeCustomersWrite,
}

func AvailableScopes() []string {
	return append([]string(nil), availableScopes...)
}

func IsKnownScope(scope string) bool {
	for _, known := range availableScopes {
		if known == scope {
			return true
		}
	}

	return false
}

func NormalizeScopes(raw []string) []string {
	seen := make(map[string]struct{}, len(raw))
	normalized := make([]string, 0, len(raw))

	for _, scope := range raw {
		scope = strings.TrimSpace(scope)
		if scope == "" {
			continue
		}
		if _, ok := seen[scope]; ok {
			continue
		}
		seen[scope] = struct{}{}
		normalized = append(normalized, scope)
	}

	sort.Strings(normalized)
	return normalized
}

func ValidateScopes(raw []string) ([]string, error) {
	normalized := NormalizeScopes(raw)
	if len(normalized) == 0 {
		return nil, fmt.Errorf("%w: at least one scope is required", ErrInvalidScopes)
	}

	for _, scope := range normalized {
		if !IsKnownScope(scope) {
			return nil, fmt.Errorf("%w: unknown scope %q", ErrInvalidScopes, scope)
		}
	}

	return normalized, nil
}

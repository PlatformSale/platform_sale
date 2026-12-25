package company

import (
	"fmt"
	"strings"
)

const MaxSubdomainLength = 63

var reservedSubdomains = map[string]struct{}{
	"account":       {},
	"accounts":      {},
	"admin":         {},
	"administrator": {},
	"api":           {},
	"app":           {},
	"assets":        {},
	"auth":          {},
	"billing":       {},
	"blog":          {},
	"cdn":           {},
	"ci":            {},
	"demo":          {},
	"dev":           {},
	"development":   {},
	"dns":           {},
	"docs":          {},
	"email":         {},
	"files":         {},
	"ftp":           {},
	"gateway":       {},
	"git":           {},
	"github":        {},
	"gitlab":        {},
	"help":          {},
	"id":            {},
	"imap":          {},
	"internal":      {},
	"join":          {},
	"localhost":     {},
	"login":         {},
	"logout":        {},
	"mail":          {},
	"media":         {},
	"metrics":       {},
	"monitor":       {},
	"ns":            {},
	"ns1":           {},
	"ns2":           {},
	"ns3":           {},
	"ns4":           {},
	"oauth":         {},
	"office":        {},
	"pop":           {},
	"pop3":          {},
	"prod":          {},
	"production":    {},
	"proxy":         {},
	"registry":      {},
	"root":          {},
	"secure":        {},
	"sftp":          {},
	"signin":        {},
	"signup":        {},
	"smtp":          {},
	"sso":           {},
	"stage":         {},
	"staging":       {},
	"static":        {},
	"status":        {},
	"support":       {},
	"system":        {},
	"test":          {},
	"testing":       {},
	"upload":        {},
	"uploads":       {},
	"vpn":           {},
	"web":           {},
	"webmail":       {},
	"welcome":       {},
	"www":           {},
}

func NormalizeSubdomain(raw string) (string, error) {
	label := strings.ToLower(strings.TrimSpace(raw))
	if label == "" {
		return "", fmt.Errorf("%w: must not be empty", ErrInvalidDomain)
	}
	if len(label) > MaxSubdomainLength {
		return "", fmt.Errorf("%w: must be at most %d characters", ErrInvalidDomain, MaxSubdomainLength)
	}
	if strings.HasPrefix(label, "xn--") {
		return "", fmt.Errorf("%w: punycode subdomains are not allowed", ErrInvalidDomain)
	}

	for i := 0; i < len(label); i++ {
		c := label[i]
		isLetter := c >= 'a' && c <= 'z'
		isDigit := c >= '0' && c <= '9'
		if !isLetter && !isDigit && c != '-' {
			return "", fmt.Errorf("%w: %q is not a valid subdomain", ErrInvalidDomain, raw)
		}
	}
	if label[0] == '-' || label[len(label)-1] == '-' {
		return "", fmt.Errorf("%w: must not start or end with a hyphen", ErrInvalidDomain)
	}
	if _, reserved := reservedSubdomains[label]; reserved {
		return "", fmt.Errorf("%w: %q", ErrSubdomainReserved, label)
	}

	return label, nil
}

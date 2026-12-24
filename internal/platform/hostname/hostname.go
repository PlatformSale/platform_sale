package hostname

import (
	"errors"
	"fmt"
	"strings"

	"golang.org/x/net/idna"
)

const MaxLength = 253

var ErrInvalid = errors.New("invalid hostname")

func Normalize(raw string) (string, error) {
	host := strings.TrimSpace(raw)
	host = strings.TrimSuffix(host, ".")
	host = strings.ToLower(host)
	if host == "" {
		return "", fmt.Errorf("%w: must not be empty", ErrInvalid)
	}
	if strings.ContainsAny(host, " \t\r\n/:?#@") {
		return "", fmt.Errorf("%w: must be a host name without scheme, port or path", ErrInvalid)
	}

	ascii, err := idna.Lookup.ToASCII(host)
	if err != nil {
		return "", fmt.Errorf("%w: %v", ErrInvalid, err)
	}
	if len(ascii) > MaxLength {
		return "", fmt.Errorf("%w: must be at most %d characters", ErrInvalid, MaxLength)
	}
	if !isValid(ascii) {
		return "", fmt.Errorf("%w: %q is not a valid host name", ErrInvalid, raw)
	}

	return ascii, nil
}

func isValid(host string) bool {
	if len(host) == 0 || len(host) > MaxLength {
		return false
	}

	for _, label := range strings.Split(host, ".") {
		if len(label) == 0 || len(label) > 63 {
			return false
		}
		if label[0] == '-' || label[len(label)-1] == '-' {
			return false
		}
		for i := 0; i < len(label); i++ {
			c := label[i]
			isLetter := c >= 'a' && c <= 'z'
			isDigit := c >= '0' && c <= '9'
			if !isLetter && !isDigit && c != '-' {
				return false
			}
		}
	}

	return true
}

// Package shortener holds the pure logic of the service: generating short codes
// and validating target URLs. It has no web or database code, so it is easy to test.
package shortener

import (
	"crypto/rand"
	"errors"
	"math/big"
	"net/url"
	"strings"
)

const (
	alphabet = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789"
	// CodeLength is 7 so a code can never equal the fixed route "/health" (6 chars).
	CodeLength = 7
	maxURLLen  = 2048
)

// ErrInvalidURL is returned for anything that is not a plain http(s) URL.
var ErrInvalidURL = errors.New("please enter a valid http:// or https:// URL")

// NewCode returns a random code made of letters and digits (cryptographically random).
func NewCode() (string, error) {
	out := make([]byte, CodeLength)
	max := big.NewInt(int64(len(alphabet)))
	for i := range out {
		n, err := rand.Int(rand.Reader, max)
		if err != nil {
			return "", err
		}
		out[i] = alphabet[n.Int64()]
	}
	return string(out), nil
}

// ValidateURL trims the input and accepts only absolute http/https URLs with a host.
func ValidateURL(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" || len(raw) > maxURLLen {
		return "", ErrInvalidURL
	}
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return "", ErrInvalidURL
	}
	return raw, nil
}

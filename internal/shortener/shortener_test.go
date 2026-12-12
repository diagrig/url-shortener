package shortener

import (
	"strings"
	"testing"
)

func TestNewCodeLengthAndAlphabet(t *testing.T) {
	seen := map[string]bool{}
	for i := 0; i < 200; i++ {
		code, err := NewCode()
		if err != nil {
			t.Fatal(err)
		}
		if len(code) != CodeLength {
			t.Fatalf("code %q has length %d, want %d", code, len(code), CodeLength)
		}
		for _, r := range code {
			if !strings.ContainsRune(alphabet, r) {
				t.Fatalf("code %q contains unexpected character %q", code, r)
			}
		}
		seen[code] = true
	}
	if len(seen) < 199 {
		t.Fatalf("codes are not random enough: %d unique of 200", len(seen))
	}
}

func TestValidateURL(t *testing.T) {
	valid := []string{
		"https://example.com",
		"  http://example.com/a/b?x=1#frag  ",
		"https://example.com:8443/path",
	}
	for _, in := range valid {
		if _, err := ValidateURL(in); err != nil {
			t.Errorf("ValidateURL(%q) = %v, want ok", in, err)
		}
	}
	invalid := []string{
		"", "   ", "not a url", "example.com", "ftp://example.com",
		"javascript:alert(1)", "http://", "//example.com",
		"https://" + strings.Repeat("a", 3000) + ".com",
	}
	for _, in := range invalid {
		if _, err := ValidateURL(in); err == nil {
			t.Errorf("ValidateURL(%q) accepted, want error", in)
		}
	}
}

func TestValidateURLTrims(t *testing.T) {
	got, err := ValidateURL("  https://example.com/x  ")
	if err != nil || got != "https://example.com/x" {
		t.Fatalf("got %q, %v", got, err)
	}
}

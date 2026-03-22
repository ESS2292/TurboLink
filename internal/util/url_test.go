package util

import (
	"bytes"
	"testing"
)

func TestValidateURL(t *testing.T) {
	valid := []string{
		"http://example.com",
		"https://example.com/path?q=1",
		"https://EXAMPLE.com/Some/Path?A=B",
	}

	for _, input := range valid {
		if err := ValidateURL(input); err != nil {
			t.Fatalf("ValidateURL(%q) unexpected error: %v", input, err)
		}
	}
}

func TestValidateURLRejectsInvalid(t *testing.T) {
	invalid := []string{
		"",
		" example.com",
		"ftp://example.com",
		"http:///missing-host",
		"https://example.com#frag",
		"https://user@example.com",
		"https://example.com:99999",
		"javascript:alert(1)",
	}

	for _, input := range invalid {
		if err := ValidateURL(input); err == nil {
			t.Fatalf("ValidateURL(%q) expected error", input)
		}
	}
}

func TestNormalizeURL(t *testing.T) {
	tests := []struct {
		input string
		want  string
	}{
		{input: "HTTP://Example.COM", want: "http://example.com"},
		{input: "https://Example.COM:443/path?a=1", want: "https://example.com/path?a=1"},
		{input: "http://Example.COM:80/path", want: "http://example.com/path"},
		{input: "https://Example.COM:8443/path?q=1", want: "https://example.com:8443/path?q=1"},
		{input: "https://EXAMPLE.com/Some/Path?A=B", want: "https://example.com/Some/Path?A=B"},
	}

	for _, tc := range tests {
		got, err := NormalizeURL(tc.input)
		if err != nil {
			t.Fatalf("NormalizeURL(%q) unexpected error: %v", tc.input, err)
		}
		if got != tc.want {
			t.Fatalf("NormalizeURL(%q) = %q, want %q", tc.input, got, tc.want)
		}
	}
}

func TestHashNormalizedURL(t *testing.T) {
	a := HashNormalizedURL("https://example.com")
	b := HashNormalizedURL("https://example.com")
	c := HashNormalizedURL("https://example.com/path")

	if len(a) != 32 {
		t.Fatalf("hash length = %d, want 32", len(a))
	}
	if !bytes.Equal(a, b) {
		t.Fatal("expected identical hashes for identical input")
	}
	if bytes.Equal(a, c) {
		t.Fatal("expected distinct hashes for distinct input")
	}
}

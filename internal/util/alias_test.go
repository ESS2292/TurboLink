package util

import "testing"

func TestValidateCustomAliasValid(t *testing.T) {
	valid := []string{
		"abc",
		"ABC",
		"a-b_c9",
		"TurboLink_123",
		"abcdefghijklmnop",
	}

	for _, input := range valid {
		if err := ValidateCustomAlias(input); err != nil {
			t.Fatalf("ValidateCustomAlias(%q) unexpected error: %v", input, err)
		}
	}
}

func TestValidateCustomAliasInvalid(t *testing.T) {
	invalid := []string{
		"",
		"ab",
		"abcdefghijklmnopq",
		" health",
		"ready ",
		"api",
		"Health",
		"rea dy",
		"abc!",
		"abc/",
		"abc.def",
	}

	for _, input := range invalid {
		if err := ValidateCustomAlias(input); err == nil {
			t.Fatalf("ValidateCustomAlias(%q) expected error", input)
		}
	}
}

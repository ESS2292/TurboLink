package util

import "testing"

func TestEncodeBase62(t *testing.T) {
	tests := []struct {
		value uint64
		want  string
	}{
		{value: 0, want: "0"},
		{value: 1, want: "1"},
		{value: 10, want: "A"},
		{value: 61, want: "z"},
		{value: 62, want: "10"},
		{value: 63, want: "11"},
		{value: 3843, want: "zz"},
		{value: ^uint64(0), want: "LygHa16AHYF"},
	}

	for _, tc := range tests {
		if got := EncodeBase62(tc.value); got != tc.want {
			t.Fatalf("EncodeBase62(%d) = %q, want %q", tc.value, got, tc.want)
		}
	}
}

func TestDecodeBase62(t *testing.T) {
	tests := []struct {
		input string
		want  uint64
	}{
		{input: "0", want: 0},
		{input: "1", want: 1},
		{input: "A", want: 10},
		{input: "z", want: 61},
		{input: "10", want: 62},
		{input: "zz", want: 3843},
		{input: "LygHa16AHYF", want: ^uint64(0)},
	}

	for _, tc := range tests {
		got, err := DecodeBase62(tc.input)
		if err != nil {
			t.Fatalf("DecodeBase62(%q) unexpected error: %v", tc.input, err)
		}
		if got != tc.want {
			t.Fatalf("DecodeBase62(%q) = %d, want %d", tc.input, got, tc.want)
		}
	}
}

func TestBase62Reversible(t *testing.T) {
	values := []uint64{0, 1, 2, 61, 62, 63, 12345, 987654321, ^uint64(0)}

	for _, value := range values {
		encoded := EncodeBase62(value)
		decoded, err := DecodeBase62(encoded)
		if err != nil {
			t.Fatalf("DecodeBase62(%q) unexpected error: %v", encoded, err)
		}
		if decoded != value {
			t.Fatalf("round trip failed: value=%d encoded=%q decoded=%d", value, encoded, decoded)
		}
	}
}

func TestDecodeBase62Invalid(t *testing.T) {
	inputs := []string{"", "abc!", "O-", "LygHa16AHYFX"}

	for _, input := range inputs {
		if _, err := DecodeBase62(input); err == nil {
			t.Fatalf("DecodeBase62(%q) expected error", input)
		}
	}
}

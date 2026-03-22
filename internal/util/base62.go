package util

import (
	"fmt"
)

const base62Alphabet = "0123456789ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz"

var base62DecodeTable = func() [256]byte {
	var table [256]byte
	for i := range table {
		table[i] = 0xFF
	}
	for i := 0; i < len(base62Alphabet); i++ {
		table[base62Alphabet[i]] = byte(i)
	}
	return table
}()

func EncodeBase62(value uint64) string {
	if value == 0 {
		return "0"
	}

	var buf [11]byte
	i := len(buf)

	for value > 0 {
		i--
		buf[i] = base62Alphabet[value%62]
		value /= 62
	}

	return string(buf[i:])
}

func DecodeBase62(input string) (uint64, error) {
	if input == "" {
		return 0, fmt.Errorf("empty base62 input")
	}

	var value uint64

	for i := 0; i < len(input); i++ {
		digit := base62DecodeTable[input[i]]
		if digit == 0xFF {
			return 0, fmt.Errorf("invalid base62 character %q", input[i])
		}

		if value > (^uint64(0)-uint64(digit))/62 {
			return 0, fmt.Errorf("base62 value overflow")
		}

		value = value*62 + uint64(digit)
	}

	return value, nil
}

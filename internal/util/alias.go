package util

import (
	"fmt"
	"strings"
)

const (
	MinCustomAliasLength = 3
	MaxCustomAliasLength = 16
)

var reservedAliases = map[string]struct{}{
	"health": {},
	"ready":  {},
	"api":    {},
}

func ValidateCustomAlias(input string) error {
	if input == "" {
		return fmt.Errorf("%w: custom alias is required", ErrInvalidInput)
	}
	if strings.TrimSpace(input) != input {
		return fmt.Errorf("%w: custom alias must not contain surrounding whitespace", ErrInvalidInput)
	}
	if len(input) < MinCustomAliasLength {
		return fmt.Errorf("%w: custom alias must be at least %d characters", ErrInvalidInput, MinCustomAliasLength)
	}
	if len(input) > MaxCustomAliasLength {
		return fmt.Errorf("%w: custom alias must be at most %d characters", ErrInvalidInput, MaxCustomAliasLength)
	}
	if _, ok := reservedAliases[strings.ToLower(input)]; ok {
		return fmt.Errorf("%w: custom alias is reserved", ErrInvalidInput)
	}

	for i := 0; i < len(input); i++ {
		ch := input[i]
		if (ch >= 'a' && ch <= 'z') || (ch >= 'A' && ch <= 'Z') || (ch >= '0' && ch <= '9') || ch == '_' || ch == '-' {
			continue
		}
		return fmt.Errorf("%w: custom alias may contain only letters, numbers, '_' and '-'", ErrInvalidInput)
	}

	return nil
}

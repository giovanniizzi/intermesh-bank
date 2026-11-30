// Package iban implements Intermesh Bank's proprietary 12-character demo IBAN.
// These identifiers use MOD-97 check digits but are not ISO 13616 bank IBANs.
package iban

import (
	"fmt"
	"strings"
	"unicode"
)

// Normalize removes Unicode whitespace and uppercases ASCII letters. It neither
// validates the result nor removes punctuation or other malformed characters.
func Normalize(value string) string {
	return strings.Map(func(c rune) rune {
		if unicode.IsSpace(c) {
			return -1
		}
		if c >= 'a' && c <= 'z' {
			return c - 'a' + 'A'
		}
		return c
	}, value)
}

// Generate uses an explicit two-letter uppercase country code and positive
// account sequence value (1–99,999,999). No country-specific rules are applied.
func Generate(country string, serial int64) (string, error) {
	if !countryCode(country) {
		return "", fmt.Errorf("country code must contain two uppercase ASCII letters")
	}
	if serial < 1 || serial > 99_999_999 {
		return "", fmt.Errorf("IBAN account sequence out of range")
	}
	account := fmt.Sprintf("%08d", serial)
	return country + checkDigits(country, account) + account, nil
}

// Valid checks canonical CCkkNNNNNNNN syntax and MOD-97 digits. The numeric
// account component must be positive. Call Normalize explicitly for user input.
// Country-code syntax is checked without a registry or national banking rules.
func Valid(value string) bool {
	if len(value) != 12 || !countryCode(value[:2]) {
		return false
	}
	for i := 2; i < len(value); i++ {
		if value[i] < '0' || value[i] > '9' {
			return false
		}
	}
	return value[4:] != "00000000" && value[2:4] == checkDigits(value[:2], value[4:])
}

func countryCode(value string) bool {
	return len(value) == 2 && value[0] >= 'A' && value[0] <= 'Z' && value[1] >= 'A' && value[1] <= 'Z'
}

// Call only with validated canonical components. Rearrange as account + country
// + "00", expand letters to 10–35 and calculate the international MOD-97 digits.
func checkDigits(country, account string) string {
	remainder := 0
	for _, c := range account + country + "00" {
		if c >= 'A' && c <= 'Z' {
			remainder = (remainder*100 + int(c-'A') + 10) % 97
		} else {
			remainder = (remainder*10 + int(c-'0')) % 97
		}
	}
	return fmt.Sprintf("%02d", 98-remainder)
}

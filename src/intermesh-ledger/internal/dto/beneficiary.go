package dto

import (
	"errors"
	"strings"
	"unicode"
	"unicode/utf8"
)

// NormalizeBeneficiary preserves spelling and uses Unicode whitespace folding only.
// Matching uses Go's Unicode simple case folding, without NFC or fuzzy matching.
func NormalizeBeneficiary(value string) (string, error) {
	if !utf8.ValidString(value) || strings.ContainsFunc(value, func(r rune) bool {
		return unicode.IsControl(r) || r == '\u2028' || r == '\u2029'
	}) {
		return "", errors.New("invalid beneficiary name")
	}
	value = strings.Join(strings.Fields(value), " ")
	if value == "" || utf8.RuneCountInString(value) > 100 {
		return "", errors.New("invalid beneficiary name")
	}
	return value, nil
}

func BeneficiaryMatches(a, b string) bool {
	a, err := NormalizeBeneficiary(a)
	if err != nil {
		return false
	}
	b, err = NormalizeBeneficiary(b)
	return err == nil && strings.EqualFold(a, b)
}

func DecodeBeneficiary(raw []byte) (string, error) {
	if len(raw) == 0 || raw[0] != '"' {
		return "", errors.New("invalid beneficiary name")
	}
	value, err := decodeJSONString(raw)
	if err != nil {
		return "", err
	}
	return NormalizeBeneficiary(value)
}

type BeneficiaryVerification struct {
	Status string `json:"status"`
	Reason string `json:"reason,omitempty"`
}

package dto

import (
	"encoding/json"
	"errors"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

// NormalizeDescription preserves internal text and trims Unicode White_Space.
func NormalizeDescription(value string) (string, error) {
	if !utf8.ValidString(value) || strings.ContainsFunc(value, unicode.IsControl) {
		return "", errors.New("invalid transfer description")
	}
	value = strings.TrimFunc(value, unicode.IsSpace)
	if strings.ContainsAny(value, "\u2028\u2029") {
		return "", errors.New("invalid transfer description")
	}
	if utf8.RuneCountInString(value) > 140 {
		return "", errors.New("transfer description exceeds 140 characters")
	}
	return value, nil
}

func ValidDescription(value string) bool {
	normalized, err := NormalizeDescription(value)
	return err == nil && normalized == value
}

func DecodeDescription(raw json.RawMessage) (string, error) {
	if string(raw) == "null" {
		return "", nil
	}
	value, err := decodeJSONString(raw)
	if err != nil {
		return "", err
	}
	return NormalizeDescription(value)
}

// encoding/json replaces unpaired escaped surrogates; reject them before decoding.
func decodeJSONString(raw json.RawMessage) (string, error) {
	if !utf8.Valid(raw) {
		return "", errors.New("invalid description encoding")
	}

	for i := 0; i < len(raw); i++ {
		if raw[i] != '\\' {
			continue
		}
		i++
		if i >= len(raw) || raw[i] != 'u' {
			continue
		}
		if i+4 >= len(raw) {
			return "", errors.New("invalid description encoding")
		}
		code, err := strconv.ParseUint(string(raw[i+1:i+5]), 16, 16)
		if err != nil {
			return "", err
		}
		i += 4
		if code >= 0xD800 && code <= 0xDBFF {
			if i+6 >= len(raw) || string(raw[i+1:i+3]) != `\u` {
				return "", errors.New("unpaired surrogate")
			}
			low, err := strconv.ParseUint(string(raw[i+3:i+7]), 16, 16)
			if err != nil || low < 0xDC00 || low > 0xDFFF {
				return "", errors.New("unpaired surrogate")
			}
			i += 6
		} else if code >= 0xDC00 && code <= 0xDFFF {
			return "", errors.New("unpaired surrogate")
		}
	}
	var value string
	if err := json.Unmarshal(raw, &value); err != nil {
		return "", err
	}
	return value, nil
}

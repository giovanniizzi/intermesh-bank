package dto

import (
	"encoding/json"
	"os"
	"testing"
)

func TestSharedDescriptionContract(t *testing.T) {
	body, err := os.ReadFile("testdata/descriptions.json")
	if err != nil {
		t.Fatal(err)
	}
	var cases struct {
		Valid []struct {
			Input      json.RawMessage
			Normalized string
		}
		Invalid []json.RawMessage
	}
	if err := json.Unmarshal(body, &cases); err != nil {
		t.Fatal(err)
	}
	for _, tc := range cases.Valid {
		got, err := DecodeDescription(tc.Input)
		if err != nil || got != tc.Normalized || !ValidDescription(got) {
			t.Fatalf("normalization mismatch for %s: %q %v", tc.Input, got, err)
		}
	}
	for _, raw := range cases.Invalid {
		if _, err := DecodeDescription(raw); err == nil {
			t.Fatalf("accepted invalid description: %s", raw)
		}
	}
	if _, err := NormalizeDescription(string([]byte{0xff})); err == nil {
		t.Fatal("accepted malformed UTF-8")
	}
	if _, err := DecodeDescription([]byte{'"', 0xff, '"'}); err == nil {
		t.Fatal("accepted malformed JSON UTF-8")
	}
	if ValidDescription(" untrimmed ") {
		t.Fatal("accepted noncanonical repository description")
	}
}

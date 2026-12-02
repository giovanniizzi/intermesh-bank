package dto

import (
	"encoding/json"
	"os"
	"testing"
)

func TestSharedBeneficiaryContract(t *testing.T) {
	raw, err := os.ReadFile("testdata/beneficiaries.json")
	if err != nil {
		t.Fatal(err)
	}
	var vectors struct {
		Valid []struct {
			Input      json.RawMessage
			Normalized string
		}
		Invalid            []json.RawMessage
		Matches, Different [][2]string
	}
	if err := json.Unmarshal(raw, &vectors); err != nil {
		t.Fatal(err)
	}
	for _, v := range vectors.Valid {
		got, err := DecodeBeneficiary(v.Input)
		if err != nil || got != v.Normalized {
			t.Fatalf("normalization %q %v", got, err)
		}
	}
	for _, v := range vectors.Invalid {
		if _, err := DecodeBeneficiary(v); err == nil {
			t.Fatalf("accepted %s", v)
		}
	}
	for _, v := range vectors.Matches {
		if !BeneficiaryMatches(v[0], v[1]) {
			t.Fatalf("simple fold mismatch %q", v)
		}
	}
	for _, v := range vectors.Different {
		if BeneficiaryMatches(v[0], v[1]) {
			t.Fatalf("unexpected fuzzy match %q", v)
		}
	}
}

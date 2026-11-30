package iban

import (
	"encoding/json"
	"fmt"
	"math"
	"math/big"
	"os"
	"strings"
	"testing"
)

type testExamples struct {
	Generated []struct {
		Country string
		Serial  int64
		IBAN    string
	}
	Normalized []struct{ Input, IBAN string }
	Invalid    []string
}

// The frontend consumes this same fixture to enforce identical format rules.
func examples(t *testing.T) testExamples {
	t.Helper()
	var cases testExamples
	data, err := os.ReadFile("testdata/examples.json")
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(data, &cases); err != nil {
		t.Fatal(err)
	}
	if len(cases.Generated) == 0 || len(cases.Normalized) == 0 || len(cases.Invalid) == 0 {
		t.Fatal("shared validation fixture is empty")
	}
	return cases
}

func TestGenerate(t *testing.T) {
	for _, tc := range examples(t).Generated {
		got, err := Generate(tc.Country, tc.Serial)
		if err != nil || got != tc.IBAN || !Valid(got) {
			t.Fatalf("%s/%d: got %q (%v), want %q", tc.Country, tc.Serial, got, err, tc.IBAN)
		}
		again, _ := Generate(tc.Country, tc.Serial)
		if again != got || got[4:] != fmt.Sprintf("%08d", tc.Serial) {
			t.Fatal("generation must preserve the sequence deterministically")
		}
		if got != referenceIBAN(tc.Country, tc.Serial) {
			t.Fatal("streaming MOD-97 differs from independent whole-number arithmetic")
		}
	}
}

func TestGenerationBoundariesAndUniqueness(t *testing.T) {
	seen := make(map[string]bool)
	for _, country := range []string{"IT", "DE", "FR", "GB", "US", "JP", "ZA", "ZZ"} {
		for _, serial := range []int64{1, 2, 9, 10, 99, 100, 1001, 4000, 99_999_999} {
			value, err := Generate(country, serial)
			if err != nil || len(value) != 12 || !Valid(value) || seen[value] || value != referenceIBAN(country, serial) {
				t.Fatalf("invalid or duplicate identifier: %s/%d (%v)", country, serial, err)
			}
			seen[value] = true
		}
	}
	for _, country := range []string{"", "I", "ITA", "it", "It", "1T", "I1", "ＩＴ", "I-", " I", "\xffT"} {
		if value, err := Generate(country, 1); err == nil || value != "" {
			t.Fatal("invalid country-code syntax accepted")
		}
	}
	for _, serial := range []int64{-1, 0, 100_000_000, math.MinInt64, math.MaxInt64} {
		if value, err := Generate("IT", serial); err == nil || value != "" {
			t.Fatal("out-of-range sequence accepted")
		}
	}
}

func TestNormalizationAndValidation(t *testing.T) {
	for _, tc := range examples(t).Normalized {
		value := Normalize(tc.Input)
		if value != tc.IBAN || Normalize(value) != value || !Valid(value) {
			t.Fatalf("unexpected normalization: %q", tc.Input)
		}
		if tc.Input != value && Valid(tc.Input) {
			t.Fatal("normalization must be explicit before canonical validation")
		}
	}
	for _, value := range examples(t).Invalid {
		if Valid(value) || Valid(Normalize(value)) {
			t.Fatalf("malformed IBAN accepted: %q", value)
		}
	}
}

func TestChecksumMutations(t *testing.T) {
	for _, tc := range examples(t).Generated {
		for i := 2; i < len(tc.IBAN); i++ {
			bad := []byte(tc.IBAN)
			bad[i] = '0' + (bad[i]-'0'+1)%10
			if Valid(string(bad)) {
				t.Fatalf("single-digit mutation accepted at %d", i)
			}
		}
	}
}

// Use arbitrary-precision arithmetic independently of the production algorithm.
func referenceIBAN(country string, serial int64) string {
	var decimal strings.Builder
	fmt.Fprintf(&decimal, "%08d", serial)
	for _, c := range country {
		fmt.Fprint(&decimal, c-'A'+10)
	}
	decimal.WriteString("00")
	number, _ := new(big.Int).SetString(decimal.String(), 10)
	check := 98 - number.Mod(number, big.NewInt(97)).Int64()
	return fmt.Sprintf("%s%02d%08d", country, check, serial)
}

package currency_test

import (
	json "encoding/json/v2"
	"testing"

	"github.com/deliri/primitive/v2026/currency"
)

// Counterexample: USD, CAD and EUR parse, format and encode exactly as before
// JOD was admitted. The same file passes on the unmodified base.
func TestExistingCurrenciesGolden(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		raw       string
		canonical string
		wire      string
		minor     int64
		code      currency.Code
	}{
		{code: currency.CodeUSD, raw: "0.01", minor: 1, canonical: "0.01", wire: `{"currency":"USD","minor_units":"1"}`},
		{code: currency.CodeUSD, raw: "14000.5", minor: 1400050, canonical: "14000.50", wire: `{"currency":"USD","minor_units":"1400050"}`},
		{code: currency.CodeCAD, raw: "-12.34", minor: -1234, canonical: "-12.34", wire: `{"currency":"CAD","minor_units":"-1234"}`},
		{code: currency.CodeCAD, raw: "92233720368547758.07", minor: 9223372036854775807, canonical: "92233720368547758.07", wire: `{"currency":"CAD","minor_units":"9223372036854775807"}`},
		{code: currency.CodeEUR, raw: "1000", minor: 100000, canonical: "1000.00", wire: `{"currency":"EUR","minor_units":"100000"}`},
	} {
		amount, err := currency.Parse(tc.code, tc.raw)
		minor, _ := amount.MinorUnits()
		text, _ := amount.Decimal()
		wire, wireErr := json.Marshal(amount)
		if err != nil || wireErr != nil || minor != tc.minor || text != tc.canonical || string(wire) != tc.wire {
			t.Fatalf("%v %q = %d %q %s (%v %v)", tc.code, tc.raw, minor, text, wire, err, wireErr)
		}
	}
	for _, refused := range []struct {
		raw  string
		code currency.Code
	}{{code: currency.CodeUSD, raw: "0.001"}, {code: currency.CodeCAD, raw: "92233720368547758.08"}, {code: currency.CodeEUR, raw: "1,000.00"}} {
		if _, err := currency.Parse(refused.code, refused.raw); err == nil {
			t.Fatalf("%v %q admitted, want refusal", refused.code, refused.raw)
		}
	}
}

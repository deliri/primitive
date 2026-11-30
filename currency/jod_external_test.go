package currency_test

import (
	"bytes"
	json "encoding/json/v2"
	"errors"
	"math"
	"testing"

	"github.com/deliri/primitive/v2026/core"
	"github.com/deliri/primitive/v2026/currency"
)

// JOD has three minor-unit digits: 1 dinar is 1,000 fils (ISO 4217).
func TestJordanianDinarParsingAndFormatting(t *testing.T) {
	t.Parallel()
	if digits, err := currency.CodeJOD.FractionDigits(); err != nil || digits != currency.MinorUnitDigitsThree {
		t.Fatalf("JOD digits = (%d,%v), want 3", digits, err)
	}
	for _, tc := range []struct {
		raw       string
		fils      int64
		canonical string
	}{
		{raw: "0.001", fils: 1, canonical: "0.001"},
		{raw: "21000", fils: 21_000_000, canonical: "21000.000"},
		{raw: "21000.000", fils: 21_000_000, canonical: "21000.000"},
		// Stated rule: fewer fraction digits than the currency's are admitted
		// and zero-padded on the right, so a two-decimal string is exact.
		{raw: "21000.00", fils: 21_000_000, canonical: "21000.000"},
		{raw: "21000.5", fils: 21_000_500, canonical: "21000.500"},
		{raw: "-0.001", fils: -1, canonical: "-0.001"},
		{raw: "9223372036854775.807", fils: math.MaxInt64, canonical: "9223372036854775.807"},
		{raw: "-9223372036854775.808", fils: math.MinInt64, canonical: "-9223372036854775.808"},
	} {
		amount, err := currency.Parse(currency.CodeJOD, tc.raw)
		fils, filsErr := amount.MinorUnits()
		text, textErr := amount.Decimal()
		if err != nil || filsErr != nil || textErr != nil || fils != tc.fils || text != tc.canonical {
			t.Fatalf("Parse(JOD, %q) = %d %q (%v %v %v), want %d %q", tc.raw, fils, text, err, filsErr, textErr, tc.fils, tc.canonical)
		}
		again, err := currency.Parse(currency.CodeJOD, text)
		if err != nil || again != amount {
			t.Fatalf("canonical %q did not parse back exactly: %v", text, err)
		}
	}
	for raw, want := range map[string]error{
		"0.0001":                core.ErrCurrencyDecimal,
		"21000.0000":            core.ErrCurrencyDecimal,
		"1.":                    core.ErrCurrencyDecimal,
		".5":                    core.ErrCurrencyDecimal,
		"9223372036854775.808":  core.ErrCurrencyOverflow,
		"-9223372036854775.809": core.ErrCurrencyOverflow,
	} {
		if amount, err := currency.Parse(currency.CodeJOD, raw); !errors.Is(err, want) || amount != (currency.Amount{}) {
			t.Fatalf("Parse(JOD, %q) = (%v, %v), want %v", raw, amount, err, want)
		}
	}
}

func TestJordanianDinarArithmeticBounds(t *testing.T) {
	t.Parallel()
	largest, err := currency.New(currency.CodeJOD, math.MaxInt64)
	fil, filErr := currency.Parse(currency.CodeJOD, "0.001")
	if err := errors.Join(err, filErr); err != nil {
		t.Fatal(err)
	}
	if sum, err := largest.Add(fil); !errors.Is(err, core.ErrCurrencyOverflow) || sum != (currency.Amount{}) {
		t.Fatalf("largest + 0.001 = (%v, %v), want overflow", sum, err)
	}
	bid, err := currency.Parse(currency.CodeJOD, "21000")
	if err != nil {
		t.Fatal(err)
	}
	usd, err := currency.Parse(currency.CodeUSD, "21000")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := bid.Add(usd); !errors.Is(err, core.ErrCurrencyMismatch) {
		t.Fatalf("JOD + USD = %v, want mismatch", err)
	}
	if total, err := bid.Add(fil); err != nil {
		t.Fatal(err)
	} else if text, _ := total.Decimal(); text != "21000.001" {
		t.Fatalf("21000 + 0.001 JOD = %q, want 21000.001", text)
	}
}

func TestJordanianDinarWireRoundTrip(t *testing.T) {
	t.Parallel()
	bid, err := currency.Parse(currency.CodeJOD, "21000")
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		amount currency.Amount
		wire   string
	}{
		{amount: bid, wire: `{"currency":"JOD","minor_units":"21000000"}`},
		{amount: must(currency.New(currency.CodeJOD, 1)), wire: `{"currency":"JOD","minor_units":"1"}`},
		{amount: must(currency.New(currency.CodeJOD, math.MaxInt64)), wire: `{"currency":"JOD","minor_units":"9223372036854775807"}`},
		{amount: must(currency.New(currency.CodeJOD, math.MinInt64)), wire: `{"currency":"JOD","minor_units":"-9223372036854775808"}`},
	} {
		encoded, err := json.Marshal(tc.amount)
		if err != nil || string(encoded) != tc.wire {
			t.Fatalf("Marshal = %s (%v), want %s", encoded, err, tc.wire)
		}
		var decoded currency.Amount
		if err := json.Unmarshal(encoded, &decoded); err != nil || decoded != tc.amount {
			t.Fatalf("Unmarshal(%s) = (%v, %v), want exact amount", encoded, decoded, err)
		}
		again, err := json.Marshal(decoded)
		if err != nil || !bytes.Equal(again, encoded) {
			t.Fatalf("second Marshal = %s, want byte-identical %s", again, encoded)
		}
	}
	code, err := currency.ParseCode("JOD")
	provider, providerErr := currency.CodeJOD.ProviderCode()
	fromProvider, parseErr := currency.ParseProviderCode("jod")
	if err != nil || code != currency.CodeJOD || providerErr != nil || provider != "jod" || parseErr != nil || fromProvider != currency.CodeJOD {
		t.Fatalf("JOD tokens = %v %q %v (%v %v %v)", code, provider, fromProvider, err, providerErr, parseErr)
	}
	if _, err := currency.ParseCode("jod"); !errors.Is(err, core.ErrCurrencyContract) {
		t.Fatalf("ParseCode(jod) = %v, want canonical uppercase only", err)
	}
}

// Report, not addition: the other three- and zero-decimal currencies Deliri
// may meet. BHD and JPY are supported; KWD, OMR, TND and KRW are not.
func TestOtherThreeAndZeroDecimalCurrencies(t *testing.T) {
	t.Parallel()
	for token, want := range map[string]uint8{"BHD": currency.MinorUnitDigitsThree, "JPY": currency.MinorUnitDigitsZero} {
		code, err := currency.ParseCode(token)
		digits, digitsErr := code.FractionDigits()
		if err != nil || digitsErr != nil || digits != want {
			t.Fatalf("%s = (%d, %v %v), want %d digits", token, digits, err, digitsErr, want)
		}
	}
	if amount, err := currency.Parse(currency.CodeJPY, "1.0"); !errors.Is(err, core.ErrCurrencyDecimal) || amount != (currency.Amount{}) {
		t.Fatalf("JPY with a fraction = (%v, %v), want refusal", amount, err)
	}
	for _, token := range []string{"KWD", "OMR", "TND", "KRW"} {
		if code, err := currency.ParseCode(token); !errors.Is(err, core.ErrCurrencyContract) || code != currency.CodeUnknown {
			t.Fatalf("%s = (%v, %v), want not admitted", token, code, err)
		}
	}
}

func must(amount currency.Amount, err error) currency.Amount {
	if err != nil {
		panic(err)
	}
	return amount
}

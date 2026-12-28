package terms

import (
	"strings"
	"testing"
	"time"
)

func TestParseAmountGroupings(t *testing.T) {
	cases := []struct {
		in   string
		exp  int
		want int64
	}{
		{"100000", 2, 10000000},
		{"1,00,000", 2, 10000000}, // Indian grouping
		{"100,000", 2, 10000000},  // international grouping
		{"12,34,567.50", 2, 123456750},
		{"1,234,567.5", 2, 123456750},
		{"1,000", 2, 100000},
		{"0.05", 2, 5},
		{"1500", 0, 1500},  // yen: no minor unit
		{"2.125", 3, 2125}, // Kuwaiti dinar: three decimals
		{" 42 ", 2, 4200},
	}
	for _, c := range cases {
		got, err := ParseAmount(c.in, c.exp)
		if err != nil || got != c.want {
			t.Errorf("ParseAmount(%q, %d) = %d, %v; want %d", c.in, c.exp, got, err, c.want)
		}
	}
}

// Trap 25: stripping every comma made 1,5 into 15 and 1,00,00 into 10,000.
func TestParseAmountRefusesMisplacedCommas(t *testing.T) {
	for _, in := range []string{"1,5", "80,50", "1,00,00", "123,45,678", "1,0000", ",100", "100,", "1.5.0", "abc", "-5", "1.", "12,34.5,6"} {
		if v, err := ParseAmount(in, 2); err == nil {
			t.Errorf("ParseAmount(%q) = %d, want an error", in, v)
		} else if !strings.Contains(err.Error(), in) && in != "" {
			t.Errorf("error for %q does not say what was typed: %v", in, err)
		}
	}
}

func TestParseAmountRefusesExtraDecimals(t *testing.T) {
	if _, err := ParseAmount("10.005", 2); err == nil {
		t.Error("three decimals in a two-decimal currency must be refused, not rounded")
	}
	if _, err := ParseAmount("10.5", 0); err == nil {
		t.Error("decimals in yen must be refused")
	}
	if _, err := ParseAmount("", 2); err == nil {
		t.Error("blank must be refused")
	}
}

func TestFormatAmount(t *testing.T) {
	cases := map[string]string{
		FormatAmount(12345678, 2):  "123,456.78",
		FormatAmount(5, 2):         "0.05",
		FormatAmount(0, 2):         "0.00",
		FormatAmount(1500, 0):      "1,500",
		FormatAmount(2125, 3):      "2.125",
		FormatAmount(100000000, 2): "1,000,000.00",
	}
	for got, want := range cases {
		if got != want {
			t.Errorf("got %q want %q", got, want)
		}
	}
}

func TestPercentAndShares(t *testing.T) {
	bp, err := ParsePercent("87.5")
	if err != nil || bp != 8750 {
		t.Fatalf("87.5 -> %d %v", bp, err)
	}
	for _, bad := range []string{"", "101", "1000", "12.345", "x", "-3"} {
		if _, err := ParsePercent(bad); err == nil {
			t.Errorf("ParsePercent(%q) should fail", bad)
		}
	}
	if FormatPercent(8750) != "87.5%" || FormatPercent(3000) != "30%" || FormatPercent(1234) != "12.34%" {
		t.Error("FormatPercent")
	}
	// 30% of 0.01 rounds up to 0.01 for an advance and down to 0 for cover.
	if ShareUp(1, 3000) != 1 || ShareDown(1, 3000) != 0 {
		t.Error("rounding direction")
	}
	if ShareUp(1000001, 3000) != 300001 || ShareDown(1000001, 3000) != 300000 {
		t.Error("rounding of 30% of 10,000.01")
	}
}

func TestFindCurrency(t *testing.T) {
	if c, err := FindCurrency("usd"); err != nil || c.Exponent != 2 {
		t.Error("usd")
	}
	if c, _ := FindCurrency("KWD"); c.Exponent != 3 {
		t.Error("KWD has three decimals")
	}
	if _, err := FindCurrency("XYZ"); err == nil {
		t.Error("unknown currency must be refused, not guessed")
	}
}

func TestAddMonthsClampsToMonthEnd(t *testing.T) {
	cases := []struct{ from, want Date }{
		{NewDate(2026, time.May, 31), NewDate(2027, time.February, 28)},
		{NewDate(2027, time.May, 31), NewDate(2028, time.February, 29)}, // leap year
		{NewDate(2026, time.October, 1), NewDate(2027, time.July, 1)},
		{NewDate(2026, time.December, 31), NewDate(2027, time.September, 30)},
	}
	for _, c := range cases {
		if got := c.from.AddMonths(9); got != c.want {
			t.Errorf("%s + 9 months = %s, want %s", c.from, got, c.want)
		}
	}
	if NewDate(2026, time.December, 31).AddMonths(12) != NewDate(2027, time.December, 31) {
		t.Error("12 months")
	}
	if NewDate(2026, time.January, 1).DaysUntil(NewDate(2026, time.March, 1)) != 59 {
		t.Error("DaysUntil")
	}
	if _, err := ParseDate("2026-02-30"); err == nil {
		t.Error("30 February must be refused")
	}
}

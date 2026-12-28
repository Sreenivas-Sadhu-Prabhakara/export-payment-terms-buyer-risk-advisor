package terms

import (
	"errors"
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"
)

// Currency is an ISO 4217 code with the number of digits after the decimal
// point that its minor unit has. Every amount in this tool is an int64 count
// of that minor unit: cents, paise, centavos, fils. No float ever holds money.
type Currency struct {
	Code     string `json:"code"`
	Name     string `json:"name"`
	Exponent int    `json:"exponent"`
}

// Currencies are the invoice currencies the form offers. The exponents are
// ISO 4217's. A currency not listed is refused rather than guessed at, because
// a wrong exponent multiplies or divides every amount by ten or a hundred.
var Currencies = []Currency{
	{"USD", "US dollar", 2}, {"EUR", "Euro", 2}, {"GBP", "Pound sterling", 2},
	{"AED", "UAE dirham", 2}, {"SAR", "Saudi riyal", 2}, {"QAR", "Qatari riyal", 2},
	{"KWD", "Kuwaiti dinar", 3}, {"BHD", "Bahraini dinar", 3}, {"OMR", "Omani rial", 3},
	{"JPY", "Japanese yen", 0}, {"KRW", "South Korean won", 0}, {"CNY", "Chinese yuan", 2},
	{"HKD", "Hong Kong dollar", 2}, {"SGD", "Singapore dollar", 2}, {"MYR", "Malaysian ringgit", 2},
	{"THB", "Thai baht", 2}, {"IDR", "Indonesian rupiah", 2}, {"VND", "Vietnamese dong", 0},
	{"AUD", "Australian dollar", 2}, {"NZD", "New Zealand dollar", 2}, {"CAD", "Canadian dollar", 2},
	{"CHF", "Swiss franc", 2}, {"ZAR", "South African rand", 2}, {"KES", "Kenyan shilling", 2},
	{"NGN", "Nigerian naira", 2}, {"BDT", "Bangladeshi taka", 2}, {"LKR", "Sri Lankan rupee", 2},
	{"NPR", "Nepalese rupee", 2}, {"INR", "Indian rupee", 2}, {"PHP", "Philippine peso", 2},
}

// FindCurrency looks a code up, case-insensitively.
func FindCurrency(code string) (Currency, error) {
	code = strings.ToUpper(strings.TrimSpace(code))
	for _, c := range Currencies {
		if c.Code == code {
			return c, nil
		}
	}
	if code == "" {
		return Currency{}, errors.New("choose the invoice currency")
	}
	return Currency{}, fmt.Errorf("%q is not a currency this tool knows the minor unit of", code)
}

var (
	plainDigits   = regexp.MustCompile(`^[0-9]+$`)
	indianGroups  = regexp.MustCompile(`^[0-9]{1,2}(,[0-9]{2})*,[0-9]{3}$`)
	westernGroups = regexp.MustCompile(`^[0-9]{1,3}(,[0-9]{3})+$`)
)

// ParseAmount reads a typed amount into minor units of a currency with the
// given exponent. A comma is accepted only as a well-formed thousands
// separator, in Indian (12,34,567) or international (1,234,567) grouping.
// Anything else — "1,5", "80,50", "1,00,00" — is refused with what was typed,
// because stripping commas turns those into 15, 8050 and 10000. More decimal
// places than the currency has are refused, not rounded: a typed amount is
// what the invoice says, and silently rounding it changes the invoice.
func ParseAmount(raw string, exponent int) (int64, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return 0, errors.New("no amount was typed")
	}
	if strings.HasPrefix(s, "-") {
		return 0, fmt.Errorf("%q is negative: amounts here are never below nought", raw)
	}
	whole, frac, hasPoint := strings.Cut(s, ".")
	if strings.Contains(whole, ",") {
		if !indianGroups.MatchString(whole) && !westernGroups.MatchString(whole) {
			return 0, fmt.Errorf("%q has a comma in the wrong place: use commas only to group thousands (1,00,000 or 100,000) and a full stop for decimals", raw)
		}
		whole = strings.ReplaceAll(whole, ",", "")
	}
	if !plainDigits.MatchString(whole) {
		return 0, fmt.Errorf("%q is not an amount", raw)
	}
	if hasPoint {
		if frac == "" || !plainDigits.MatchString(frac) {
			return 0, fmt.Errorf("%q is not an amount", raw)
		}
		if len(frac) > exponent {
			if exponent == 0 {
				return 0, fmt.Errorf("%q has decimals, but this currency has no minor unit", raw)
			}
			return 0, fmt.Errorf("%q has more than %d decimal places", raw, exponent)
		}
	}
	frac += strings.Repeat("0", exponent-len(frac))
	value, err := strconv.ParseInt(whole+frac, 10, 64)
	if err != nil || value > math.MaxInt64/20000 {
		// The bound leaves room to multiply by a basis-point share without overflow.
		return 0, fmt.Errorf("%q is too large", raw)
	}
	return value, nil
}

// FormatAmount prints minor units with international thousands grouping and
// the currency's own decimal places, e.g. 12345678 USD -> "123,456.78".
func FormatAmount(minor int64, exponent int) string {
	neg := minor < 0
	if neg {
		minor = -minor
	}
	digits := strconv.FormatInt(minor, 10)
	if len(digits) <= exponent {
		digits = strings.Repeat("0", exponent-len(digits)+1) + digits
	}
	whole, frac := digits[:len(digits)-exponent], digits[len(digits)-exponent:]
	var b strings.Builder
	for i, r := range whole {
		if i > 0 && (len(whole)-i)%3 == 0 {
			b.WriteByte(',')
		}
		b.WriteRune(r)
	}
	out := b.String()
	if exponent > 0 {
		out += "." + frac
	}
	if neg {
		out = "-" + out
	}
	return out
}

// ParsePercent reads a percentage such as "30" or "87.5" into basis points
// (hundredths of a per cent), up to two decimal places, 0 to 100 per cent.
func ParsePercent(raw string) (int, error) {
	s := strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(raw), "%"))
	if s == "" {
		return 0, errors.New("no percentage was typed")
	}
	whole, frac, hasPoint := strings.Cut(s, ".")
	if !plainDigits.MatchString(whole) || (hasPoint && (frac == "" || !plainDigits.MatchString(frac))) {
		return 0, fmt.Errorf("%q is not a percentage", raw)
	}
	if len(frac) > 2 {
		return 0, fmt.Errorf("%q has more than two decimal places", raw)
	}
	frac += strings.Repeat("0", 2-len(frac))
	if len(whole) > 3 {
		return 0, fmt.Errorf("%q is more than 100 per cent", raw)
	}
	bp, _ := strconv.Atoi(whole + frac)
	if bp > 10000 {
		return 0, fmt.Errorf("%q is more than 100 per cent", raw)
	}
	return bp, nil
}

// FormatPercent prints basis points as a percentage, e.g. 8750 -> "87.5%".
func FormatPercent(bp int) string {
	s := strconv.Itoa(bp / 100)
	if r := bp % 100; r != 0 {
		s += strings.TrimRight(fmt.Sprintf(".%02d", r), "0")
	}
	return s + "%"
}

// ShareDown is amount × bp / 10000, rounded down to the minor unit. Used for
// insurance cover, so the tool never counts a fraction of a cent of cover the
// policy does not give.
func ShareDown(amount int64, bp int) int64 { return amount * int64(bp) / 10000 }

// ShareUp is amount × bp / 10000, rounded up to the minor unit. Used for an
// advance, so the advance asked for is never less than the percentage.
func ShareUp(amount int64, bp int) int64 {
	return (amount*int64(bp) + 9999) / 10000
}

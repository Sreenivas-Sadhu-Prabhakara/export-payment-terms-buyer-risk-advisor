package terms

import (
	"fmt"
)

// Method is a way of being paid, ordered from the safest for the exporter to
// the riskiest. The order is what the engine works with: every factor sets the
// riskiest method it will allow, and the advice is the safest of those.
type Method int

const (
	Advance       Method = iota // paid in full before shipping
	ConfirmedLC                 // irrevocable LC, confirmed by a bank the exporter trusts
	UnconfirmedLC               // irrevocable LC, the issuing bank's undertaking only
	DP                          // documents against payment (sight collection)
	DA                          // documents against acceptance (usance collection)
	OpenAccount                 // goods and documents go first, buyer pays later
	methodCount
)

var methodNames = [...]string{"advance", "confirmed-lc", "unconfirmed-lc", "dp", "da", "open-account"}

var methodLabels = [...]string{
	"Full advance payment",
	"Confirmed irrevocable letter of credit",
	"Unconfirmed irrevocable letter of credit",
	"Documents against payment (D/P)",
	"Documents against acceptance (D/A)",
	"Open account",
}

// String is the short code used in JSON and forms.
func (m Method) String() string {
	if m < 0 || m >= methodCount {
		return "unknown"
	}
	return methodNames[m]
}

// Label is the plain name.
func (m Method) Label() string {
	if m < 0 || m >= methodCount {
		return "unknown method"
	}
	return methodLabels[m]
}

// IsLC reports whether the method is a letter of credit.
func (m Method) IsLC() bool { return m == ConfirmedLC || m == UnconfirmedLC }

// ExtendsCredit reports whether the buyer, not a bank, owes the money.
func (m Method) ExtendsCredit() bool { return m == DP || m == DA || m == OpenAccount }

// ParseMethod refuses anything not listed.
func ParseMethod(raw string) (Method, error) {
	for i, n := range methodNames {
		if n == raw {
			return Method(i), nil
		}
	}
	return 0, fmt.Errorf("%q is not a payment method", raw)
}

// MarshalText writes the short code.
func (m Method) MarshalText() ([]byte, error) { return []byte(m.String()), nil }

// UnmarshalText reads the short code.
func (m *Method) UnmarshalText(b []byte) error {
	parsed, err := ParseMethod(string(b))
	if err != nil {
		return err
	}
	*m = parsed
	return nil
}

// MethodInfo is one method for the interface.
type MethodInfo struct {
	Code  Method `json:"code"`
	Label string `json:"label"`
}

// AllMethods lists the ladder, safest first.
func AllMethods() []MethodInfo {
	out := make([]MethodInfo, 0, methodCount)
	for m := Advance; m < methodCount; m++ {
		out = append(out, MethodInfo{m, m.Label()})
	}
	return out
}

// Policy is this tool's starting convention for how much risk each factor
// allows. None of it is a rule of any authority. It is kept with the data
// file, the owner changes it, and every saved memo keeps a copy of the policy
// it was judged under.
type Policy struct {
	// CountryCeiling[r] is the riskiest method allowed for a buyer in a
	// country rated r on the OECD 0–7 scale; index 8 is a country with no
	// rating entered.
	CountryCeiling [9]Method `json:"countryCeiling"`
	// RepeatOrders is how many orders paid on time make a buyer established.
	RepeatOrders int `json:"repeatOrders"`
	// PartAdvanceBP is the part advance suggested, in basis points, when the
	// goods are made to order or the buyer is new.
	PartAdvanceBP int `json:"partAdvanceBP"`
	// StaleDays is how old a country rating may be before it is flagged.
	StaleDays int `json:"staleDays"`
}

// Unrated is the CountryCeiling index for a country with no rating.
const Unrated = 8

// DefaultPolicy is the starting convention.
func DefaultPolicy() Policy {
	return Policy{
		CountryCeiling: [9]Method{
			OpenAccount, OpenAccount, DA, DA, DP, ConfirmedLC, ConfirmedLC, Advance,
			ConfirmedLC, // no rating: judged as a poorly rated country until one is entered
		},
		RepeatOrders:  3,
		PartAdvanceBP: 3000,
		StaleDays:     180,
	}
}

// Validate refuses a policy that cannot be applied.
func (p Policy) Validate() error {
	for i, m := range p.CountryCeiling {
		if m < 0 || m >= methodCount {
			return fmt.Errorf("the ceiling for rating %d is not a payment method", i)
		}
	}
	if p.RepeatOrders < 1 || p.RepeatOrders > 100 {
		return fmt.Errorf("orders paid on time before a buyer counts as established must be 1 to 100, not %d", p.RepeatOrders)
	}
	if p.PartAdvanceBP < 0 || p.PartAdvanceBP > 10000 {
		return fmt.Errorf("the part advance must be 0 to 100 per cent")
	}
	if p.StaleDays < 1 || p.StaleDays > 3650 {
		return fmt.Errorf("a rating may be 1 to 3650 days old before it is flagged, not %d", p.StaleDays)
	}
	return nil
}

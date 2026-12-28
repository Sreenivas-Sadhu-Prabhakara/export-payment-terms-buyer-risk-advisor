package terms

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"
)

// Date is a calendar day with no time and no zone. Shipment dates, LC dates
// and realisation deadlines are days, and a time.Time would let a zone shift
// one of them across midnight.
type Date struct {
	Year  int
	Month time.Month
	Day   int
}

// NewDate builds a Date. It does not normalise: callers pass a real day.
func NewDate(y int, m time.Month, d int) Date { return Date{y, m, d} }

// Today is the local calendar day at the moment of the call. It is read per
// request, never cached, so a page left open overnight does not judge against
// yesterday.
func Today() Date { return FromTime(time.Now()) }

// FromTime takes the calendar day of t in t's own location.
func FromTime(t time.Time) Date { return Date{t.Year(), t.Month(), t.Day()} }

// Zero reports whether no date was given.
func (d Date) Zero() bool { return d.Year == 0 }

func (d Date) time() time.Time { return time.Date(d.Year, d.Month, d.Day, 12, 0, 0, 0, time.UTC) }

// String is ISO 8601, or empty for no date.
func (d Date) String() string {
	if d.Zero() {
		return ""
	}
	return fmt.Sprintf("%04d-%02d-%02d", d.Year, int(d.Month), d.Day)
}

// Before reports whether d is strictly earlier than o.
func (d Date) Before(o Date) bool { return d.time().Before(o.time()) }

// After reports whether d is strictly later than o.
func (d Date) After(o Date) bool { return d.time().After(o.time()) }

// AddDays moves by whole days.
func (d Date) AddDays(n int) Date { return FromTime(d.time().AddDate(0, 0, n)) }

// AddMonths moves by calendar months and clamps to the last day of the target
// month. Go's AddDate would turn 31 May + 9 months into 2 or 3 March, two or
// three days past the end of February, which would print a realisation
// deadline later than the rule allows.
func (d Date) AddMonths(n int) Date {
	first := time.Date(d.Year, d.Month, 1, 12, 0, 0, 0, time.UTC).AddDate(0, n, 0)
	last := first.AddDate(0, 1, -1).Day()
	day := d.Day
	if day > last {
		day = last
	}
	return Date{first.Year(), first.Month(), day}
}

// DaysUntil is the number of days from d to o (negative if o is earlier).
func (d Date) DaysUntil(o Date) int {
	return int(o.time().Sub(d.time()).Hours() / 24)
}

// ParseDate reads YYYY-MM-DD. An empty string is the zero Date, not an error;
// callers decide whether a date is required.
func ParseDate(raw string) (Date, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return Date{}, nil
	}
	t, err := time.Parse("2006-01-02", raw)
	if err != nil {
		return Date{}, fmt.Errorf("%q is not a date: use YYYY-MM-DD", raw)
	}
	if t.Year() < 1990 || t.Year() > 2200 {
		return Date{}, fmt.Errorf("%q is outside the years this tool handles", raw)
	}
	return FromTime(t), nil
}

// MarshalJSON writes "YYYY-MM-DD" or "".
func (d Date) MarshalJSON() ([]byte, error) { return json.Marshal(d.String()) }

// UnmarshalJSON reads "YYYY-MM-DD" or "".
func (d *Date) UnmarshalJSON(b []byte) error {
	var s string
	if err := json.Unmarshal(b, &s); err != nil {
		return fmt.Errorf("a date must be a string: %w", err)
	}
	parsed, err := ParseDate(s)
	if err != nil {
		return err
	}
	*d = parsed
	return nil
}

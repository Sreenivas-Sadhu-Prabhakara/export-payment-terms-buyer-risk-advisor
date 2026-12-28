package terms

import (
	"testing"
	"time"
)

func TestRealisationPeriodFromOctober2026(t *testing.T) {
	p := RealisationPeriod(NewDate(2026, time.October, 1), false)
	if !p.Held || p.Months != 9 || p.Secondary || p.Source != FEMASource {
		t.Fatalf("foreign-currency export from 1 Oct 2026: %+v", p)
	}
	p = RealisationPeriod(NewDate(2027, time.March, 3), true)
	if !p.Held || p.Months != 12 || p.Secondary {
		t.Fatalf("rupee export: %+v", p)
	}
}

// law_check: never print 15 or 18 months for an export from 1 October 2026.
func TestNoFifteenOrEighteenMonthsAfterOctober2026(t *testing.T) {
	d := NewDate(2026, time.October, 1)
	for i := 0; i < 3*365; i++ {
		for _, inr := range []bool{false, true} {
			p := RealisationPeriod(d, inr)
			if p.Months == 15 || p.Months == 18 || !p.Held || p.Secondary {
				t.Fatalf("%s inr=%v gave %+v", d, inr, p)
			}
		}
		d = d.AddDays(1)
	}
}

func TestOlderBucketsAreMarkedSecondary(t *testing.T) {
	cases := []struct {
		d      Date
		months int
	}{
		{NewDate(2025, time.November, 13), 9},
		{NewDate(2025, time.November, 14), 15},
		{NewDate(2026, time.June, 4), 15},
		{NewDate(2026, time.June, 5), 9},
		{NewDate(2026, time.September, 30), 9},
	}
	for _, c := range cases {
		p := RealisationPeriod(c.d, false)
		if !p.Held || p.Months != c.months || !p.Secondary || p.Note == "" {
			t.Errorf("%s: %+v, want %d months marked secondary", c.d, p, c.months)
		}
	}
	if p := RealisationPeriod(NewDate(2026, time.September, 30), true); p.Held {
		t.Errorf("a rupee export before 1 Oct 2026 has no period in this tool: %+v", p)
	}
}

func TestDeadlineUsesBankExtension(t *testing.T) {
	start := NewDate(2026, time.November, 30)
	p := RealisationPeriod(start, false)
	if got := p.Deadline(start, Date{}); got != NewDate(2027, time.August, 30) {
		t.Errorf("deadline %s", got)
	}
	ext := NewDate(2027, time.December, 31)
	if got := p.Deadline(start, ext); got != ext {
		t.Errorf("extension ignored: %s", got)
	}
}

package terms

import (
	"errors"
	"fmt"
	"regexp"
	"strings"
	"unicode"
)

// Country is one row of the owner's own country-risk table. The tool ships
// none: a country rating is reference data that changes several times a year,
// and a remembered one would be an authoritative-looking wrong value. The owner
// copies each rating from a source they name, with the date they read it.
type Country struct {
	Code string `json:"code"` // ISO 3166-1 alpha-2, the key
	Name string `json:"name"`
	// Rating is the OECD country risk category 0–7. HighIncome marks a high
	// income OECD or euro-area country, which the OECD does not classify but
	// prices like category 0; it is judged as 0. Rated false means no rating.
	Rated      bool   `json:"rated"`
	Rating     int    `json:"rating"`
	HighIncome bool   `json:"highIncome"`
	Source     string `json:"source"` // e.g. "OECD country risk classification, list of 27 June 2026"
	AsOf       Date   `json:"asOf"`   // when the owner read the source
	// Restricted marks a country the owner must not ship to, or must screen
	// first: sanctions, an ECGC restricted-cover note, a bank's own list.
	Restricted bool   `json:"restricted"`
	Note       string `json:"note"`
}

var codePattern = regexp.MustCompile(`^[A-Z]{2}$`)

// Effective is the rating the engine judges with, and whether there is one.
func (c Country) Effective() (int, bool) {
	if c.HighIncome {
		return 0, true
	}
	return c.Rating, c.Rated
}

// RatingText says what the rating is in words.
func (c Country) RatingText() string {
	switch {
	case c.HighIncome:
		return "high income OECD or euro area, not classified by the OECD (judged as category 0)"
	case c.Rated:
		return fmt.Sprintf("OECD category %d", c.Rating)
	default:
		return "no rating entered"
	}
}

// Clean trims and validates a country before it is saved.
func (c Country) Clean() (Country, error) {
	c.Code = strings.ToUpper(strings.TrimSpace(c.Code))
	c.Name = strings.Join(strings.Fields(c.Name), " ")
	c.Source = strings.TrimSpace(c.Source)
	c.Note = strings.TrimSpace(c.Note)
	if !codePattern.MatchString(c.Code) {
		return c, fmt.Errorf("%q is not a two-letter ISO country code (AE, US, DE …)", c.Code)
	}
	if NormaliseName(c.Name) == "" {
		return c, errors.New("give the country's name")
	}
	if c.HighIncome {
		c.Rated, c.Rating = false, 0
	}
	if c.Rated && (c.Rating < 0 || c.Rating > 7) {
		return c, fmt.Errorf("an OECD category runs 0 to 7, not %d", c.Rating)
	}
	if !c.Rated {
		c.Rating = 0
	}
	if c.Rated || c.HighIncome {
		if c.Source == "" {
			return c, errors.New("say where the rating came from, so it can be checked again")
		}
		if c.AsOf.Zero() {
			return c, errors.New("give the date you read the rating")
		}
	}
	return c, nil
}

// NormaliseName folds case, spaces and punctuation, so "U.A.E." and "uae",
// or "Viet Nam" and "Vietnam", compare equal.
func NormaliseName(s string) string {
	lower := strings.ToLower(strings.TrimSpace(s))
	lower = strings.TrimPrefix(lower, "the ") // "The Netherlands", never the "Th" of Thailand
	var b strings.Builder
	for _, r := range lower {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// LookAlike reports whether two names are probably the same country typed two
// ways: equal once normalised, one contained in the other, or within two
// edits.
func LookAlike(a, b string) bool {
	x, y := NormaliseName(a), NormaliseName(b)
	if x == "" || y == "" {
		return false
	}
	if x == y || (len(x) >= 4 && strings.Contains(y, x)) || (len(y) >= 4 && strings.Contains(x, y)) {
		return true
	}
	// "UAE" and "United Arab Emirates", "UK" and "United Kingdom"
	if (len(x) <= 4 && x == initials(b)) || (len(y) <= 4 && y == initials(a)) {
		return true
	}
	return len(x) >= 5 && len(y) >= 5 && editDistance(x, y) <= 2
}

func initials(name string) string {
	var b strings.Builder
	for _, w := range strings.FieldsFunc(strings.ToLower(name), func(r rune) bool { return !unicode.IsLetter(r) }) {
		if w != "of" && w != "the" && w != "and" {
			b.WriteRune([]rune(w)[0])
		}
	}
	return b.String()
}

func editDistance(a, b string) int {
	ra, rb := []rune(a), []rune(b)
	prev := make([]int, len(rb)+1)
	for j := range prev {
		prev[j] = j
	}
	for i := 1; i <= len(ra); i++ {
		cur := make([]int, len(rb)+1)
		cur[0] = i
		for j := 1; j <= len(rb); j++ {
			cost := 1
			if ra[i-1] == rb[j-1] {
				cost = 0
			}
			cur[j] = min(prev[j]+1, cur[j-1]+1, prev[j-1]+cost)
		}
		prev = cur
	}
	return prev[len(rb)]
}

// Stale reports whether the rating was read more than days ago.
func (c Country) Stale(today Date, days int) bool {
	if c.AsOf.Zero() {
		return false
	}
	return c.AsOf.DaysUntil(today) > days
}

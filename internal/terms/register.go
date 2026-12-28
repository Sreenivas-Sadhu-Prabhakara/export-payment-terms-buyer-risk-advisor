package terms

import (
	"fmt"
	"sort"
	"time"
)

// Book is everything the tool keeps: the owner's country table, their policy,
// and the deal memos they chose to save.
type Book struct {
	Countries []Country `json:"countries"`
	Policy    Policy    `json:"policy"`
	Memos     []Memo    `json:"memos"`
	NextMemo  int       `json:"nextMemo"`
}

// Memo is one saved assessment. It keeps the deal, the country row and the
// policy as they were when it was saved, so a later change to a rating or to
// the policy cannot rewrite what an old memo said.
type Memo struct {
	ID         int       `json:"id"`
	RecordedAt time.Time `json:"recordedAt"` // when it was saved, by this machine's clock
	Deal       Deal      `json:"deal"`
	Policy     Policy    `json:"policy"`
	Advice     Advice    `json:"advice"`
}

// New is an empty book with the default policy.
func New() *Book {
	return &Book{Countries: []Country{}, Memos: []Memo{}, Policy: DefaultPolicy(), NextMemo: 1}
}

// Normalise repairs what an older or hand-edited file may lack.
func (b *Book) Normalise() {
	if b.Countries == nil {
		b.Countries = []Country{}
	}
	if b.Memos == nil {
		b.Memos = []Memo{}
	}
	if b.Policy.Validate() != nil {
		b.Policy = DefaultPolicy()
	}
	for _, m := range b.Memos {
		if m.ID >= b.NextMemo {
			b.NextMemo = m.ID + 1
		}
	}
	if b.NextMemo < 1 {
		b.NextMemo = 1
	}
	sort.Slice(b.Countries, func(i, j int) bool { return b.Countries[i].Name < b.Countries[j].Name })
}

// FindCountry looks a code up.
func (b *Book) FindCountry(code string) (*Country, bool) {
	for i := range b.Countries {
		if b.Countries[i].Code == code {
			c := b.Countries[i]
			return &c, true
		}
	}
	return nil, false
}

// PutResult says what saving a country changed or might have got wrong.
type PutResult struct {
	Country    Country  `json:"country"`
	Updated    bool     `json:"updated"`
	LookAlikes []string `json:"lookAlikes"` // other rows that may be the same country typed another way
	OldMemos   []int    `json:"oldMemos"`   // saved memos judged on this country's previous rating
}

// PutCountry adds a country or updates the row with the same code. A second
// row whose name normalises to the same name is refused; near-misses are
// reported beside the result.
func (b *Book) PutCountry(in Country) (PutResult, error) {
	c, err := in.Clean()
	if err != nil {
		return PutResult{}, err
	}
	res := PutResult{Country: c, LookAlikes: []string{}, OldMemos: []int{}}
	at := -1
	for i, o := range b.Countries {
		if o.Code == c.Code {
			at = i
			continue
		}
		if NormaliseName(o.Name) == NormaliseName(c.Name) {
			return PutResult{}, fmt.Errorf("%q is already in the table as %s (%s): one country, one row", c.Name, o.Name, o.Code)
		}
		if LookAlike(o.Name, c.Name) {
			res.LookAlikes = append(res.LookAlikes, o.Name+" ("+o.Code+")")
		}
	}
	if at >= 0 {
		old := b.Countries[at]
		res.Updated = true
		or, ook := old.Effective()
		nr, nok := c.Effective()
		if or != nr || ook != nok || old.Restricted != c.Restricted {
			for _, m := range b.Memos {
				if m.Deal.CountryCode == c.Code {
					res.OldMemos = append(res.OldMemos, m.ID)
				}
			}
		}
		b.Countries[at] = c
	} else {
		b.Countries = append(b.Countries, c)
	}
	b.Normalise()
	return res, nil
}

// RemoveCountry deletes a row. Saved memos keep their own copy.
func (b *Book) RemoveCountry(code string) bool {
	for i, c := range b.Countries {
		if c.Code == code {
			b.Countries = append(b.Countries[:i], b.Countries[i+1:]...)
			return true
		}
	}
	return false
}

// Assess judges a deal against the current table and policy.
func (b *Book) Assess(d Deal, today Date) Advice {
	var country *Country
	if d.CountryCode != "" {
		country, _ = b.FindCountry(d.CountryCode)
	}
	return Assess(d, country, b.Policy, today)
}

// SaveMemo assesses the deal afresh and keeps the result with its snapshots.
func (b *Book) SaveMemo(d Deal, now time.Time) Memo {
	m := Memo{ID: b.NextMemo, RecordedAt: now, Deal: d, Policy: b.Policy, Advice: b.Assess(d, FromTime(now))}
	b.NextMemo++
	b.Memos = append(b.Memos, m)
	return m
}

// RemoveMemo deletes a saved memo. Memos are working notes, not a statutory
// register, so the owner may clear them.
func (b *Book) RemoveMemo(id int) bool {
	for i, m := range b.Memos {
		if m.ID == id {
			b.Memos = append(b.Memos[:i], b.Memos[i+1:]...)
			return true
		}
	}
	return false
}

package terms

import (
	"encoding/json"
	"testing"
	"time"
)

func TestCountryCleanRequiresSourceAndDate(t *testing.T) {
	if _, err := (Country{Code: "ae", Name: "UAE", Rated: true, Rating: 2}).Clean(); err == nil {
		t.Error("a rating with no source must be refused")
	}
	if _, err := (Country{Code: "AE", Name: "UAE", Rated: true, Rating: 2, Source: "OECD"}).Clean(); err == nil {
		t.Error("a rating with no date must be refused")
	}
	if _, err := (Country{Code: "AE", Name: "UAE", Rated: true, Rating: 8, Source: "x", AsOf: today}).Clean(); err == nil {
		t.Error("category 8 does not exist")
	}
	if _, err := (Country{Code: "UAE", Name: "UAE"}).Clean(); err == nil {
		t.Error("three-letter code")
	}
	c, err := (Country{Code: " ae ", Name: "  United  Arab Emirates "}).Clean()
	if err != nil || c.Code != "AE" || c.Name != "United Arab Emirates" {
		t.Errorf("%+v %v", c, err)
	}
}

// Risk 1 / trap 20: one country typed two ways.
func TestDuplicateAndLookAlikeCountries(t *testing.T) {
	b := New()
	if _, err := b.PutCountry(Country{Code: "AE", Name: "U.A.E."}); err != nil {
		t.Fatal(err)
	}
	if _, err := b.PutCountry(Country{Code: "XX", Name: "uae"}); err == nil {
		t.Error("the same name under another code must be refused")
	}
	if _, err := b.PutCountry(Country{Code: "NE", Name: "Niger"}); err != nil {
		t.Fatal(err)
	}
	res, err := b.PutCountry(Country{Code: "NG", Name: "Nigeria"})
	if err != nil || len(res.LookAlikes) != 1 {
		t.Errorf("Niger and Nigeria should be shown side by side: %+v %v", res, err)
	}
	if NormaliseName("Thailand") != "thailand" || NormaliseName("The Netherlands") != "netherlands" {
		t.Error("NormaliseName")
	}
	if !LookAlike("U.A.E", "United Arab Emirates") || !LookAlike("United States of America", "USA") || !LookAlike("uk", "United Kingdom") {
		t.Error("an abbreviation should be shown beside the full name")
	}
	if LookAlike("India", "Indonesia") {
		t.Error("India and Indonesia are not look-alikes")
	}
}

// Trap 15 / 24: a later rating change must not rewrite a saved memo, and the
// owner is told which memos were judged on the old one.
func TestMemoKeepsItsSnapshot(t *testing.T) {
	b := New()
	if _, err := b.PutCountry(*germany()); err != nil {
		t.Fatal(err)
	}
	d := mustDeal(t, baseForm())
	m := b.SaveMemo(d, time.Date(2026, 12, 29, 10, 0, 0, 0, time.UTC))
	if m.Advice.Recommended != OpenAccount || m.ID != 1 {
		t.Fatalf("%+v", m.Advice.Recommended)
	}
	res, err := b.PutCountry(Country{Code: "DE", Name: "Germany", Rated: true, Rating: 6, Source: "made up", AsOf: today})
	if err != nil || !res.Updated || len(res.OldMemos) != 1 || res.OldMemos[0] != 1 {
		t.Fatalf("%+v %v", res, err)
	}
	if b.Memos[0].Advice.Recommended != OpenAccount || b.Memos[0].Advice.Country.HighIncome != true {
		t.Error("the saved memo changed when the rating did")
	}
	if b.Assess(d, today).Recommended != ConfirmedLC {
		t.Error("a new assessment should use the new rating")
	}

	// It survives a round trip through the data file's JSON.
	raw, err := json.Marshal(b)
	if err != nil {
		t.Fatal(err)
	}
	back := New()
	if err := json.Unmarshal(raw, back); err != nil {
		t.Fatal(err)
	}
	back.Normalise()
	if back.Memos[0].Advice.Recommended != OpenAccount || back.Memos[0].Deal.OrderValue != 2000000 || back.NextMemo != 2 {
		t.Errorf("round trip: %+v", back.Memos[0].Advice.Recommended)
	}
	if !b.RemoveMemo(1) || b.RemoveMemo(1) {
		t.Error("RemoveMemo")
	}
}

func TestPolicyValidateAndNormalise(t *testing.T) {
	if DefaultPolicy().Validate() != nil {
		t.Fatal("default policy invalid")
	}
	p := DefaultPolicy()
	p.RepeatOrders = 0
	if p.Validate() == nil {
		t.Error("repeat orders 0")
	}
	b := &Book{}
	b.Normalise()
	if b.Policy.RepeatOrders != 3 || b.Countries == nil || b.NextMemo != 1 {
		t.Errorf("%+v", b)
	}
	var m Method
	if err := m.UnmarshalText([]byte("cash")); err == nil {
		t.Error("unknown method")
	}
}

package main

import (
	"encoding/json"
	"io/fs"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/sreenivas-sadhu-prabhakara/export-payment-terms-buyer-risk-advisor/internal/terms"
)

func newTestServer(t *testing.T, path string) *Server {
	t.Helper()
	store, err := OpenStore(path)
	if err != nil {
		t.Fatal(err)
	}
	ui, err := fs.Sub(webFiles, "web")
	if err != nil {
		t.Fatal(err)
	}
	s := NewServer(store, ui)
	s.now = func() time.Time { return time.Date(2026, 12, 29, 10, 0, 0, 0, time.Local) }
	return s
}

func call(t *testing.T, s *Server, method, url, body string) (int, map[string]any) {
	t.Helper()
	req := httptest.NewRequest(method, url, strings.NewReader(body))
	rec := httptest.NewRecorder()
	s.ServeHTTP(rec, req)
	var out map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &out)
	return rec.Code, out
}

const germanyJSON = `{"code":"DE","name":"Germany","highIncome":true,"source":"OECD country risk classification (made up for the test)","asOf":"2026-12-01"}`

const dealJSON = `{"market":"IN","buyer":"Made-up Traders","countryCode":"DE","currency":"USD",
 "orderValue":"20,000","outstanding":"0","affordableLoss":"50,000","ordersOnTime":"5","lateOrDispute":"no",
 "creditReport":"satisfactory","customGoods":"no","creditDays":"60","exportKind":"goods","startDate":"2027-01-15",
 "inr":"no","overdue1yr":"no","hasCover":"no","hasLC":"no"}`

func TestAssessSaveAndSurviveRestart(t *testing.T) {
	path := filepath.Join(t.TempDir(), "data.json")
	s := newTestServer(t, path)
	if code, out := call(t, s, "PUT", "/api/country", germanyJSON); code != 200 {
		t.Fatalf("put country %d %v", code, out)
	}
	code, out := call(t, s, "POST", "/api/assess", dealJSON)
	if code != 200 || out["recommended"] != "open-account" {
		t.Fatalf("assess %d %v", code, out["recommended"])
	}
	if code, out = call(t, s, "POST", "/api/memo", dealJSON); code != 200 || out["id"].(float64) != 1 {
		t.Fatalf("memo %d %v", code, out)
	}

	info, err := os.Stat(path)
	if err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("data file %v %v", info, err)
	}

	s2 := newTestServer(t, path)
	_, state := call(t, s2, "GET", "/api/state", "")
	memos := state["memos"].([]any)
	if len(memos) != 1 || len(state["countries"].([]any)) != 1 {
		t.Fatalf("after restart: %v", state)
	}
	advice := memos[0].(map[string]any)["advice"].(map[string]any)
	if advice["recommended"] != "open-account" {
		t.Error("memo advice lost on restart")
	}
}

func TestFormProblemsAreListed(t *testing.T) {
	s := newTestServer(t, filepath.Join(t.TempDir(), "d.json"))
	bad := strings.Replace(dealJSON, `"orderValue":"20,000"`, `"orderValue":"20,00"`, 1)
	bad = strings.Replace(bad, `"overdue1yr":"no"`, `"overdue1yr":""`, 1)
	code, out := call(t, s, "POST", "/api/assess", strings.Replace(bad, `"countryCode":"DE"`, `"countryCode":""`, 1))
	problems, _ := out["problems"].([]any)
	if code != 400 || len(problems) != 2 {
		t.Fatalf("%d %v", code, out)
	}
	if !strings.Contains(problems[0].(string), "20,00") {
		t.Errorf("the problem should quote what was typed: %v", problems[0])
	}
	if code, _ := call(t, s, "POST", "/api/assess", `{"market":"IN","surprise":1}`); code != 400 {
		t.Error("unknown fields must be refused")
	}
}

// A form naming a country that has since been deleted must not be judged as unrated in silence.
func TestDeletedCountryIsRefused(t *testing.T) {
	s := newTestServer(t, filepath.Join(t.TempDir(), "d.json"))
	call(t, s, "PUT", "/api/country", germanyJSON)
	if code, _ := call(t, s, "DELETE", "/api/country?code=DE", ""); code != 200 {
		t.Fatal("delete")
	}
	code, out := call(t, s, "POST", "/api/assess", dealJSON)
	if code != 400 || !strings.Contains(out["error"].(string), "not in your rating table") {
		t.Fatalf("%d %v", code, out)
	}
}

func TestPolicyIsValidated(t *testing.T) {
	s := newTestServer(t, filepath.Join(t.TempDir(), "d.json"))
	p := terms.DefaultPolicy()
	p.RepeatOrders = 0
	raw, _ := json.Marshal(p)
	if code, _ := call(t, s, "PUT", "/api/policy", string(raw)); code != 400 {
		t.Error("invalid policy accepted")
	}
	bad := strings.Replace(string(mustJSON(t, terms.DefaultPolicy())), `"open-account"`, `"cash"`, 1)
	if code, _ := call(t, s, "PUT", "/api/policy", bad); code != 400 {
		t.Error("unknown method in policy accepted")
	}
	p = terms.DefaultPolicy()
	p.RepeatOrders = 5
	if code, out := call(t, s, "PUT", "/api/policy", string(mustJSON(t, p))); code != 200 || out["repeatOrders"].(float64) != 5 {
		t.Errorf("%d %v", code, out)
	}
}

func TestCountryDuplicateRefusedAndOldMemosNamed(t *testing.T) {
	s := newTestServer(t, filepath.Join(t.TempDir(), "d.json"))
	call(t, s, "PUT", "/api/country", germanyJSON)
	if code, _ := call(t, s, "PUT", "/api/country", `{"code":"DD","name":"germany."}`); code != 400 {
		t.Error("duplicate name accepted")
	}
	call(t, s, "POST", "/api/memo", dealJSON)
	_, out := call(t, s, "PUT", "/api/country", `{"code":"DE","name":"Germany","rated":true,"rating":5,"source":"made up","asOf":"2026-12-28"}`)
	if old := out["oldMemos"].([]any); len(old) != 1 {
		t.Errorf("old memos not named: %v", out)
	}
}

func TestDamagedDataFileIsRefused(t *testing.T) {
	dir := t.TempDir()
	for name, content := range map[string]string{"empty.json": "", "cut.json": `{"countries":[{"code":"DE"`, "bad.json": `{"policy":{"countryCeiling":["cash"]}}`,
		// a strict policy with one damaged figure must not open as the looser default
		"policy.json": `{"policy":{"countryCeiling":["advance","advance","advance","advance","advance","advance","advance","advance","advance"],"repeatOrders":3,"partAdvanceBP":3000,"staleDays":0}}`,
		// a rating out of range used to crash every assessment of that country
		"rating.json": `{"countries":[{"code":"AE","name":"United Arab Emirates","rated":true,"rating":9,"source":"x","asOf":"2026-12-01"}]}`} {
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := OpenStore(path); err == nil {
			t.Errorf("%s opened without complaint", name)
		}
	}
}

// A rating "read on" a future date (a typed 2027 for 2026) would never be flagged as stale.
func TestFutureRatingDateIsRefused(t *testing.T) {
	s := newTestServer(t, filepath.Join(t.TempDir(), "d.json"))
	future := strings.Replace(germanyJSON, "2026-12-01", "2027-12-01", 1)
	if code, out := call(t, s, "PUT", "/api/country", future); code != 400 {
		t.Fatalf("future as-of date answered %d %v", code, out)
	}
	if code, out := call(t, s, "PUT", "/api/country", strings.Replace(germanyJSON, "2026-12-01", "2026-12-29", 1)); code != 200 {
		t.Fatalf("today's date refused: %d %v", code, out)
	}
}

func TestFailedSaveLeavesMemoryUnchanged(t *testing.T) {
	dir := t.TempDir()
	s := newTestServer(t, filepath.Join(dir, "sub", "d.json"))
	call(t, s, "PUT", "/api/country", germanyJSON)
	if err := os.Chmod(filepath.Join(dir, "sub"), 0o500); err != nil {
		t.Fatal(err)
	}
	defer os.Chmod(filepath.Join(dir, "sub"), 0o700)
	if code, _ := call(t, s, "POST", "/api/memo", dealJSON); code != 500 {
		t.Fatalf("save into a read-only folder answered %d", code)
	}
	_, state := call(t, s, "GET", "/api/state", "")
	if len(state["memos"].([]any)) != 0 {
		t.Error("memory changed although the save failed")
	}
}

func TestInterfaceIsServed(t *testing.T) {
	s := newTestServer(t, filepath.Join(t.TempDir(), "d.json"))
	req := httptest.NewRequest("GET", "/", nil)
	rec := httptest.NewRecorder()
	s.ServeHTTP(rec, req)
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), "Open MSME") {
		t.Fatalf("%d", rec.Code)
	}
}

func mustJSON(t *testing.T, v any) []byte {
	t.Helper()
	raw, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

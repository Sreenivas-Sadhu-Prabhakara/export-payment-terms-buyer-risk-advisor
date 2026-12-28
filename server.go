package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/sreenivas-sadhu-prabhakara/export-payment-terms-buyer-risk-advisor/internal/terms"
)

// maxBodyBytes caps every request body; the interface never sends anything large.
const maxBodyBytes = 1 << 20

// Server wires the local web interface and the JSON API over one Store. It is
// same-origin only and makes no outbound request of any kind.
type Server struct {
	store *Store
	ui    fs.FS
	mux   *http.ServeMux
	now   func() time.Time // the clock, read per request; tests replace it
}

// NewServer builds the router.
func NewServer(store *Store, ui fs.FS) *Server {
	s := &Server{store: store, ui: ui, mux: http.NewServeMux(), now: time.Now}
	s.mux.Handle("GET /", http.FileServerFS(s.ui))
	s.mux.HandleFunc("GET /api/state", s.handleState)
	s.mux.HandleFunc("POST /api/assess", s.handleAssess)
	s.mux.HandleFunc("POST /api/memo", s.handleSaveMemo)
	s.mux.HandleFunc("DELETE /api/memo", s.handleDeleteMemo)
	s.mux.HandleFunc("PUT /api/country", s.handlePutCountry)
	s.mux.HandleFunc("DELETE /api/country", s.handleDeleteCountry)
	s.mux.HandleFunc("PUT /api/policy", s.handlePutPolicy)
	return s
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("Cache-Control", "no-store")
	s.mux.ServeHTTP(w, r)
}

type stateResponse struct {
	Today         terms.Date         `json:"today"`
	DataFile      string             `json:"dataFile"`
	Countries     []terms.Country    `json:"countries"`
	Policy        terms.Policy       `json:"policy"`
	DefaultPolicy terms.Policy       `json:"defaultPolicy"`
	Memos         []terms.Memo       `json:"memos"`
	Currencies    []terms.Currency   `json:"currencies"`
	Methods       []terms.MethodInfo `json:"methods"`
	FEMA          string             `json:"fema"`
	FEMASource    string             `json:"femaSource"`
	UCPSource     string             `json:"ucpSource"`
}

func (s *Server) handleState(w http.ResponseWriter, r *http.Request) {
	out := stateResponse{
		Today: terms.FromTime(s.now()), DataFile: s.store.Path(), DefaultPolicy: terms.DefaultPolicy(),
		Currencies: terms.Currencies, Methods: terms.AllMethods(),
		FEMA: terms.FEMANotification, FEMASource: terms.FEMASource, UCPSource: terms.UCPSource,
	}
	s.store.Read(func(b *terms.Book) {
		out.Countries = append([]terms.Country{}, b.Countries...)
		out.Policy = b.Policy
		out.Memos = append([]terms.Memo{}, b.Memos...)
	})
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) deal(w http.ResponseWriter, r *http.Request) (terms.Deal, bool) {
	var form terms.DealForm
	if err := decodeBody(r, &form); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return terms.Deal{}, false
	}
	d, err := terms.ParseDeal(form)
	if err != nil {
		var fe *terms.FormError
		if errors.As(err, &fe) {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": "Some answers need fixing.", "problems": fe.Problems})
			return terms.Deal{}, false
		}
		writeError(w, http.StatusBadRequest, err)
		return terms.Deal{}, false
	}
	known := true
	if d.CountryCode != "" {
		s.store.Read(func(b *terms.Book) { _, known = b.FindCountry(d.CountryCode) })
	}
	if !known {
		// A stale form naming a deleted country must not be judged as "not in the table" silently.
		writeError(w, http.StatusBadRequest, fmt.Errorf("country %s is not in your rating table any more: choose again", d.CountryCode))
		return terms.Deal{}, false
	}
	return d, true
}

func (s *Server) handleAssess(w http.ResponseWriter, r *http.Request) {
	d, ok := s.deal(w, r)
	if !ok {
		return
	}
	var out terms.Advice
	today := terms.FromTime(s.now())
	s.store.Read(func(b *terms.Book) { out = b.Assess(d, today) })
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handleSaveMemo(w http.ResponseWriter, r *http.Request) {
	d, ok := s.deal(w, r)
	if !ok {
		return
	}
	var saved terms.Memo
	now := s.now()
	if err := s.store.Write(func(b *terms.Book) error {
		saved = b.SaveMemo(d, now)
		return nil
	}); err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, saved)
}

func (s *Server) handleDeleteMemo(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.Atoi(r.URL.Query().Get("id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, fmt.Errorf("%q is not a memo number", r.URL.Query().Get("id")))
		return
	}
	if err := s.store.Write(func(b *terms.Book) error {
		if !b.RemoveMemo(id) {
			return fmt.Errorf("there is no memo %d", id)
		}
		return nil
	}); err != nil {
		writeError(w, http.StatusNotFound, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]int{"removed": id})
}

func (s *Server) handlePutCountry(w http.ResponseWriter, r *http.Request) {
	var in terms.Country
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if today := terms.FromTime(s.now()); in.AsOf.After(today) {
		// A future "read on" date would keep a stale rating from ever being flagged.
		writeError(w, http.StatusBadRequest, fmt.Errorf("the date you read the rating, %s, is after today (%s)", in.AsOf, today))
		return
	}
	var res terms.PutResult
	if err := s.store.Write(func(b *terms.Book) error {
		var err error
		res, err = b.PutCountry(in)
		return err
	}); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) handleDeleteCountry(w http.ResponseWriter, r *http.Request) {
	code := strings.ToUpper(strings.TrimSpace(r.URL.Query().Get("code")))
	if err := s.store.Write(func(b *terms.Book) error {
		if !b.RemoveCountry(code) {
			return fmt.Errorf("%q is not in the table", code)
		}
		return nil
	}); err != nil {
		writeError(w, http.StatusNotFound, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"removed": code})
}

func (s *Server) handlePutPolicy(w http.ResponseWriter, r *http.Request) {
	var in terms.Policy
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if err := in.Validate(); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if err := s.store.Write(func(b *terms.Book) error { b.Policy = in; return nil }); err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, in)
}

func decodeBody(r *http.Request, target any) error {
	decoder := json.NewDecoder(io.LimitReader(r.Body, maxBodyBytes))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		return fmt.Errorf("could not read the request: %w", err)
	}
	return nil
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func writeError(w http.ResponseWriter, status int, err error) {
	writeJSON(w, status, map[string]string{"error": err.Error()})
}

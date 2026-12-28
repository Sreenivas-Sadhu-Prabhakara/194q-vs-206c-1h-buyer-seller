package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"time"

	"github.com/sreenivas-sadhu-prabhakara/194q-vs-206c-1h-buyer-seller/internal/tds"
)

const maxBodyBytes = 1 << 20

// Server wires the local web interface and the JSON API over one Store.
type Server struct {
	store *Store
	ui    fs.FS
	mux   *http.ServeMux
	now   func() time.Time
}

// NewServer builds the router.
func NewServer(store *Store, ui fs.FS) *Server {
	s := &Server{store: store, ui: ui, mux: http.NewServeMux(), now: time.Now}
	s.mux.Handle("GET /", http.FileServerFS(ui))
	s.mux.HandleFunc("GET /api/state", s.handleState)
	s.mux.HandleFunc("POST /api/decide", s.handleDecide)
	s.mux.HandleFunc("POST /api/next", s.handleNext)
	s.mux.HandleFunc("POST /api/entries", s.handleEntry)
	return s
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("Cache-Control", "no-store")
	s.mux.ServeHTTP(w, r)
}

// today is taken at the moment of each request, never at start-up.
func (s *Server) today() string { return s.now().Format("2006-01-02") }

type rulesInfo struct {
	Threshold      int64             `json:"threshold"`
	TurnoverTest   string            `json:"turnoverTest"`
	EarliestDate   string            `json:"earliestDate"`
	TCSEndDate     string            `json:"tcsEndDate"`
	NewActDate     string            `json:"newActDate"`
	CheckedThrough string            `json:"checkedThrough"`
	CheckedOn      string            `json:"checkedOn"`
	Sources        map[string]string `json:"sources"`
	Table          []tds.RuleRow     `json:"table"`
}

func (s *Server) handleState(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"today":    s.today(),
		"fy":       tds.FY(s.today()),
		"dataFile": s.store.Path(),
		"ledger":   tds.Replay(s.store.Log()),
		"rules": rulesInfo{tds.ThresholdPaise, tds.TurnoverTestText, tds.EarliestDate, tds.TCSEndDate,
			tds.NewActDate, tds.CheckedThrough, tds.CheckedOn, tds.Sources, tds.RuleTable()},
	})
}

type decideRequest struct {
	tds.Case
	Before string `json:"before"` // counted earlier in the year, rupees as typed
	Amount string `json:"amount"` // this credit, payment or receipt
}

type decideResponse struct {
	Verdict tds.Verdict `json:"verdict"`
	Before  int64       `json:"before"`
	Amount  int64       `json:"amount"`
	Taxable int64       `json:"taxable"`
	RateBP  int64       `json:"rateBP"`
	Tax     int64       `json:"tax"`
	Rounded bool        `json:"rounded"`
}

func (s *Server) handleDecide(w http.ResponseWriter, r *http.Request) {
	var req decideRequest
	if err := decodeBody(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if req.Date == "" {
		req.Date = s.today()
	}
	before, err := tds.ParseRupees(req.Before)
	if err != nil {
		writeError(w, http.StatusBadRequest, fmt.Errorf("value already counted this year: %w", err))
		return
	}
	amount, err := tds.ParseRupees(req.Amount)
	if err != nil {
		writeError(w, http.StatusBadRequest, fmt.Errorf("this amount: %w", err))
		return
	}
	if amount <= 0 {
		writeError(w, http.StatusBadRequest, errors.New("give the amount of this credit, payment or receipt"))
		return
	}
	v, err := tds.Decide(req.Case)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	out := decideResponse{Verdict: v, Before: before, Amount: amount, Taxable: tds.Split(before, amount)}
	if v.Acts() {
		out.RateBP = v.RateBP(req.NoPAN)
		out.Tax = tds.Tax(out.Taxable, out.RateBP)
		out.Rounded = out.Taxable > 0 && out.Tax == 0
	}
	writeJSON(w, http.StatusOK, out)
}

// entryRequest carries amounts as the user typed them, parsed here.
type entryRequest struct {
	Kind           tds.Kind `json:"kind"`
	Name           string   `json:"name"`
	Role           tds.Role `json:"role"`
	Party          int      `json:"party"`
	FY             string   `json:"fy"`
	Over           tds.Tri  `json:"over"`
	Resident       tds.Tri  `json:"resident"`
	Date           string   `json:"date"`
	Ref            string   `json:"ref"`
	Amount         string   `json:"amount"`
	FromAdvance    string   `json:"fromAdvance"`
	Deducted       string   `json:"deducted"`
	Advance        bool     `json:"advance"`
	NoPAN          bool     `json:"noPAN"`
	OtherProvision bool     `json:"otherProvision"`
	Supersedes     int      `json:"supersedes"`
	Reason         string   `json:"reason"`
	Note           string   `json:"note"`
	Confirm        bool     `json:"confirm"`
}

func (req entryRequest) entry() (tds.Entry, error) {
	e := tds.Entry{Kind: req.Kind, Name: req.Name, Role: req.Role, Party: req.Party, FY: req.FY, Over: req.Over,
		Resident: req.Resident, Date: req.Date, Ref: req.Ref, Advance: req.Advance, NoPAN: req.NoPAN,
		OtherProvision: req.OtherProvision, Supersedes: req.Supersedes, Reason: req.Reason, Note: req.Note}
	var err error
	if e.Paise, err = tds.ParseRupees(req.Amount); err != nil {
		return e, fmt.Errorf("amount: %w", err)
	}
	if e.FromAdvance, err = tds.ParseRupees(req.FromAdvance); err != nil {
		return e, fmt.Errorf("part already paid in advance: %w", err)
	}
	if e.Deducted, err = tds.ParseRupees(req.Deducted); err != nil {
		return e, fmt.Errorf("tax actually deducted or collected: %w", err)
	}
	return e, nil
}

// handleEntry appends one entry. If it would change the tax due on entries
// already recorded, it is refused with 409 and the list of changes until the
// request comes back with confirm set.
func (s *Server) handleEntry(w http.ResponseWriter, r *http.Request) {
	var req entryRequest
	if err := decodeBody(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	e, err := req.entry()
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	recorded, today := s.now().Format(time.RFC3339), s.today()
	var changes []tds.Change
	_, err = s.store.Update(func(l tds.Log) (tds.Log, error) {
		found, perr := tds.Preview(l, e, recorded, today)
		if perr != nil {
			return l, perr
		}
		changes = found
		if len(changes) > 0 && !req.Confirm {
			return l, errNeedsConfirm
		}
		return tds.Append(l, e, recorded, today)
	})
	switch {
	case errors.Is(err, errNeedsConfirm):
		writeJSON(w, http.StatusConflict, map[string]any{"error": "this entry changes the tax due on entries already recorded: check the list and confirm", "changes": changes})
	case err != nil:
		writeError(w, http.StatusBadRequest, err)
	default:
		writeJSON(w, http.StatusOK, map[string]any{"ledger": tds.Replay(s.store.Log()), "changes": changes})
	}
}

var errNeedsConfirm = errors.New("needs confirmation")

func (s *Server) handleNext(w http.ResponseWriter, r *http.Request) {
	var req entryRequest
	if err := decodeBody(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	e, err := req.entry()
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if e.Date == "" {
		e.Date = s.today()
	}
	n, err := tds.NextInvoice(s.store.Log(), e)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, n)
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
	encoder := json.NewEncoder(w)
	encoder.SetEscapeHTML(true)
	_ = encoder.Encode(payload)
}

func writeError(w http.ResponseWriter, status int, err error) {
	writeJSON(w, status, map[string]string{"error": err.Error()})
}

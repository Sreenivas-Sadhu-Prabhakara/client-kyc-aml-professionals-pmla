package main

import (
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"strings"

	"github.com/sreenivas-sadhu-prabhakara/client-kyc-aml-professionals-pmla/internal/kyc"
)

// maxBodyBytes caps every request body. The interface never sends anything
// large; a watchlist import of a few thousand names is well inside this.
const maxBodyBytes = 8 << 20 // 8 MiB

// Server wires the local web interface and the JSON API over one Store.
// Everything is same-origin: the interface is served from the binary and talks
// to /api on the same loopback address. There is no other origin and no outbound
// request of any kind.
type Server struct {
	store *Store
	ui    fs.FS
	mux   *http.ServeMux
}

// NewServer builds the router.
func NewServer(store *Store, ui fs.FS) *Server {
	s := &Server{store: store, ui: ui, mux: http.NewServeMux()}
	s.routes()
	return s
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("Cache-Control", "no-store")
	s.mux.ServeHTTP(w, r)
}

func (s *Server) routes() {
	s.mux.Handle("GET /", http.FileServerFS(s.ui))

	s.mux.HandleFunc("GET /api/state", s.handleState)
	s.mux.HandleFunc("GET /api/records", s.handleRecords)
	s.mux.HandleFunc("GET /api/log", s.handleLog)
	s.mux.HandleFunc("GET /api/record", s.handleRecord)
	s.mux.HandleFunc("GET /api/scope", s.handleScope)
	s.mux.HandleFunc("GET /api/risk", s.handleRisk)
	s.mux.HandleFunc("GET /api/retention", s.handleRetention)
	s.mux.HandleFunc("GET /api/screen", s.handleScreen)
	s.mux.HandleFunc("GET /api/export.csv", s.handleExport)

	s.mux.HandleFunc("POST /api/record", s.handleAppend)
	s.mux.HandleFunc("POST /api/settings", s.handleSettings)
	s.mux.HandleFunc("POST /api/watch", s.handleWatch)
	s.mux.HandleFunc("POST /api/watchlist.csv", s.handleImportWatchlist)
}

// ---------- reads ----------

type stateResponse struct {
	Today      kyc.Date            `json:"today"`
	DataFile   string              `json:"dataFile"`
	Settings   kyc.Settings        `json:"settings"`
	Draft      bool                `json:"draft"`
	Defaults   defaultsInfo        `json:"defaults"`
	Activities []kyc.ScopeActivity `json:"activities"`
	Factors    []kyc.RiskFactor    `json:"factors"`
	Citations  any                 `json:"citations"`
	Counts     kyc.Counts          `json:"counts"`
	Chain      kyc.ChainVerdict    `json:"chain"`
	LookAlikes []kyc.LookAlikePair `json:"clientLookAlikes"`
	Watchlist  int                 `json:"watchlistSize"`
}

type defaultsInfo struct {
	BOThresholdBps         int `json:"boThresholdBps"`
	TxnRetentionYears      int `json:"txnRetentionYears"`
	IdentityRetentionYears int `json:"identityRetentionYears"`
}

func (s *Server) handleState(w http.ResponseWriter, r *http.Request) {
	out := stateResponse{
		Today:      kyc.Today(),
		DataFile:   s.store.Path(),
		Activities: kyc.Activities(),
		Factors:    kyc.Factors(),
		Citations:  kyc.Citations,
		LookAlikes: []kyc.LookAlikePair{},
		Defaults: defaultsInfo{
			BOThresholdBps:         kyc.DefaultBOThresholdBps,
			TxnRetentionYears:      kyc.DefaultTxnRetentionYears,
			IdentityRetentionYears: kyc.DefaultIdentityRetentionYears,
		},
	}
	asOf := kyc.Today()
	s.store.Read(func(reg *kyc.Register) {
		out.Settings = reg.Settings
		out.Draft = reg.Draft()
		out.Counts = reg.Summarise(asOf)
		out.Chain = reg.Verify()
		out.Watchlist = len(reg.Watchlist)
		if la := reg.ClientLookAlikes(); la != nil {
			out.LookAlikes = la
		}
	})
	writeJSON(w, http.StatusOK, out)
}

type recordsResponse struct {
	AsOf    kyc.Date            `json:"asOf"`
	Draft   bool                `json:"draft"`
	Records []kyc.CurrentRecord `json:"records"`
	Counts  kyc.Counts          `json:"counts"`
}

func (s *Server) handleRecords(w http.ResponseWriter, r *http.Request) {
	asOf, err := asOfParam(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	out := recordsResponse{AsOf: asOf, Records: []kyc.CurrentRecord{}}
	s.store.Read(func(reg *kyc.Register) {
		out.Draft = reg.Draft()
		out.Records = append(out.Records, reg.CurrentRecords(asOf)...)
		out.Counts = reg.Summarise(asOf)
	})
	writeJSON(w, http.StatusOK, out)
}

type logResponse struct {
	AsOf  kyc.Date         `json:"asOf"`
	Rows  []kyc.Row        `json:"rows"`
	Chain kyc.ChainVerdict `json:"chain"`
}

func (s *Server) handleLog(w http.ResponseWriter, r *http.Request) {
	asOf, err := asOfParam(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	out := logResponse{AsOf: asOf, Rows: []kyc.Row{}}
	s.store.Read(func(reg *kyc.Register) {
		out.Rows = append(out.Rows, reg.Rows(asOf)...)
		out.Chain = reg.Verify()
	})
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handleRecord(w http.ResponseWriter, r *http.Request) {
	seq, err := intParam(r, "seq")
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	var found bool
	var entry kyc.Entry
	s.store.Read(func(reg *kyc.Register) {
		for _, e := range reg.Rows(kyc.Today()) {
			if e.Entry.Seq == seq {
				entry = e.Entry
				found = true
				return
			}
		}
	})
	if !found {
		writeError(w, http.StatusNotFound, fmt.Errorf("no record #%d", seq))
		return
	}
	writeJSON(w, http.StatusOK, entry)
}

func (s *Server) handleScope(w http.ResponseWriter, r *http.Request) {
	codes := splitCodes(r.URL.Query().Get("codes"))
	writeJSON(w, http.StatusOK, kyc.AssessScope(codes))
}

func (s *Server) handleRisk(w http.ResponseWriter, r *http.Request) {
	codes := splitCodes(r.URL.Query().Get("factors"))
	writeJSON(w, http.StatusOK, kyc.RateRisk(codes))
}

func (s *Server) handleRetention(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	txn, err := kyc.ParseDate(q.Get("txn"))
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	end, err := kyc.ParseDate(q.Get("end"))
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	closed, err := kyc.ParseDate(q.Get("closed"))
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	asOf, err := asOfParam(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	var txnYears, idYears int
	s.store.Read(func(reg *kyc.Register) {
		txnYears = reg.Settings.TxnRetentionYears
		idYears = reg.Settings.IdentityRetentionYears
	})
	writeJSON(w, http.StatusOK, kyc.Retention(txn, end, closed, txnYears, idYears, asOf))
}

func (s *Server) handleScreen(w http.ResponseWriter, r *http.Request) {
	name := r.URL.Query().Get("name")
	var out kyc.ScreenResult
	s.store.Read(func(reg *kyc.Register) { out = kyc.Screen(name, reg.Watchlist) })
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handleExport(w http.ResponseWriter, r *http.Request) {
	asOf, err := asOfParam(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	// A generic filename: no client identifier ever appears in an export name.
	w.Header().Set("Content-Disposition", `attachment; filename="kyc-register.csv"`)
	s.store.Read(func(reg *kyc.Register) {
		_ = kyc.WriteRegisterCSV(w, reg, asOf, reg.Draft())
	})
}

// ---------- writes ----------

func (s *Server) handleAppend(w http.ResponseWriter, r *http.Request) {
	var in kyc.Draft
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	saved, err := s.store.Append(in)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, saved)
}

func (s *Server) handleSettings(w http.ResponseWriter, r *http.Request) {
	var in kyc.Settings
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if err := s.store.SaveSettings(in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	s.handleState(w, r)
}

func (s *Server) handleWatch(w http.ResponseWriter, r *http.Request) {
	var in kyc.WatchEntry
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if err := s.store.AddWatch(in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"added": in.Name})
}

type importResponse struct {
	Imported int      `json:"imported"`
	Warnings []string `json:"warnings"`
}

func (s *Server) handleImportWatchlist(w http.ResponseWriter, r *http.Request) {
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxBodyBytes))
	if err != nil {
		writeError(w, http.StatusRequestEntityTooLarge, fmt.Errorf("that file is too large to import: %w", err))
		return
	}
	list, warnings, err := kyc.ReadWatchlistCSV(strings.NewReader(string(body)))
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	mode := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("mode")))
	out := importResponse{Imported: len(list), Warnings: warnings}
	if out.Warnings == nil {
		out.Warnings = []string{}
	}
	switch mode {
	case "", "replace":
		if err := s.store.ReplaceWatchlist(list); err != nil {
			writeError(w, http.StatusInternalServerError, err)
			return
		}
	case "merge":
		for _, wl := range list {
			if err := s.store.AddWatch(wl); err != nil {
				out.Warnings = append(out.Warnings, err.Error())
			}
		}
	default:
		writeError(w, http.StatusBadRequest, fmt.Errorf("mode %q is not \"merge\" or \"replace\"", mode))
		return
	}
	writeJSON(w, http.StatusOK, out)
}

// ---------- plumbing ----------

func asOfParam(r *http.Request) (kyc.Date, error) {
	raw := strings.TrimSpace(r.URL.Query().Get("asOf"))
	if raw == "" {
		return kyc.Today(), nil
	}
	parsed, err := kyc.ParseDate(raw)
	if err != nil {
		return kyc.Date{}, err
	}
	if parsed.Zero() {
		return kyc.Today(), nil
	}
	return parsed, nil
}

func intParam(r *http.Request, key string) (int, error) {
	raw := strings.TrimSpace(r.URL.Query().Get(key))
	n := 0
	if raw == "" {
		return 0, fmt.Errorf("%s is required", key)
	}
	for _, c := range raw {
		if c < '0' || c > '9' {
			return 0, fmt.Errorf("%q is not a %s", raw, key)
		}
		n = n*10 + int(c-'0')
	}
	return n, nil
}

func splitCodes(raw string) []string {
	parts := strings.Split(raw, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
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

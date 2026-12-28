package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/sreenivas-sadhu-prabhakara/peza-boi-incentive-compliance-tracker/internal/incentive"
)

const maxBodyBytes = 1 << 20

// Server wires the local web interface and the JSON API over one Store.
type Server struct {
	store *Store
	ui    fs.FS
	mux   *http.ServeMux
	host  string // the address it listens on, also accepted as a Host header
	today func() time.Time
	now   func() string
}

// NewServer builds the router.
func NewServer(store *Store, ui fs.FS, listenAddr string) *Server {
	s := &Server{store: store, ui: ui, mux: http.NewServeMux(), host: listenAddr,
		today: incentive.Today, now: func() string { return time.Now().Format(time.RFC3339) }}
	s.routes()
	return s
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("Cache-Control", "no-store")
	// A page on another site must not reach this tool through a renamed host
	// (DNS rebinding) or a plain form post (a write must be JSON, which a
	// cross-site form cannot send without a preflight this server never answers).
	if !s.hostAllowed(r.Host) {
		writeError(w, http.StatusForbidden, fmt.Errorf("host %q is not this tool's address", r.Host))
		return
	}
	if r.Method != http.MethodGet && r.Method != http.MethodHead &&
		!strings.HasPrefix(r.Header.Get("Content-Type"), "application/json") {
		writeError(w, http.StatusUnsupportedMediaType, errors.New("send JSON"))
		return
	}
	s.mux.ServeHTTP(w, r)
}

func (s *Server) hostAllowed(h string) bool {
	if h == s.host {
		return true
	}
	name, _, err := net.SplitHostPort(h)
	if err != nil {
		name = h
	}
	return name == "127.0.0.1" || name == "localhost" || name == "::1"
}

func (s *Server) routes() {
	s.mux.Handle("GET /", http.FileServerFS(s.ui))
	s.mux.HandleFunc("GET /api/state", s.handleState)
	s.mux.HandleFunc("PUT /api/enterprise", s.handleEnterprise)
	s.mux.HandleFunc("PUT /api/entitlement", s.handlePutEntitlement)
	s.mux.HandleFunc("DELETE /api/entitlement", s.handleDeleteEntitlement)
	s.mux.HandleFunc("PUT /api/certificate", s.handlePutCertificate)
	s.mux.HandleFunc("DELETE /api/certificate", s.handleDeleteCertificate)
	s.mux.HandleFunc("POST /api/sales", s.handleSales)
	s.mux.HandleFunc("PUT /api/report", s.handlePutReport)
	s.mux.HandleFunc("DELETE /api/report", s.handleDeleteReport)
	s.mux.HandleFunc("POST /api/filing", s.handleFiling)
	s.mux.HandleFunc("PUT /api/tick", s.handleTick)
	s.mux.HandleFunc("PUT /api/param", s.handleParam)
}

type paramView struct {
	incentive.ParamDef
	Value     int64 `json:"value"`
	Confirmed bool  `json:"confirmed"`
}

type stateResponse struct {
	Today        string                    `json:"today"`
	DataFile     string                    `json:"dataFile"`
	Enterprise   incentive.Enterprise      `json:"enterprise"`
	Entitlements []incentive.Entitlement   `json:"entitlements"`
	Certificates []incentive.Certificate   `json:"certificates"`
	Sales        []incentive.SalesEntry    `json:"sales"`
	Years        []incentive.YearShare     `json:"years"`
	Reports      []incentive.Report        `json:"reports"`
	Params       []paramView               `json:"params"`
	ParamLog     []incentive.ParamChange   `json:"paramLog"`
	Summary      incentive.Summary         `json:"summary"`
	Kinds        map[incentive.Kind]string `json:"kinds"`
	Agencies     []string                  `json:"agencies"`
}

func (s *Server) handleState(w http.ResponseWriter, r *http.Request) {
	today := s.today()
	asOf := today
	if raw := strings.TrimSpace(r.URL.Query().Get("asOf")); raw != "" {
		d, err := incentive.ParseDate(raw)
		if err != nil {
			writeError(w, http.StatusBadRequest, err)
			return
		}
		asOf = d
	}
	out := stateResponse{Today: incentive.ISO(today), DataFile: s.store.Path(), Kinds: incentive.KindLabels, Agencies: incentive.Agencies}
	var err error
	s.store.Read(func(reg *incentive.Register) {
		out.Enterprise = reg.Enterprise
		out.Entitlements = append([]incentive.Entitlement{}, reg.Entitlements...)
		out.Certificates = append([]incentive.Certificate{}, reg.Certificates...)
		out.Sales = append([]incentive.SalesEntry{}, reg.Sales...)
		sort.Slice(out.Sales, func(i, j int) bool { return out.Sales[i].Seq > out.Sales[j].Seq })
		out.Reports = append([]incentive.Report{}, reg.Reports...)
		out.ParamLog = append([]incentive.ParamChange{}, reg.ParamLog...)
		for _, d := range incentive.ParamDefs {
			v := paramView{ParamDef: d, Value: reg.Param(d.Key), Confirmed: reg.Params[d.Key].Confirmed}
			out.Params = append(out.Params, v)
		}
		years := map[int]bool{asOf.Year(): true, asOf.Year() - 1: true}
		for _, e := range reg.Sales {
			if y, err := strconv.Atoi(e.Month[:4]); err == nil {
				years[y] = true
			}
		}
		var ys []int
		for y := range years {
			ys = append(ys, y)
		}
		sort.Sort(sort.Reverse(sort.IntSlice(ys)))
		for _, y := range ys {
			out.Years = append(out.Years, reg.ShareOf(y, today))
		}
		out.Summary, err = reg.Summarise(asOf, today)
	})
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) write(w http.ResponseWriter, fn func(reg *incentive.Register) (any, error)) {
	var result any
	if err := s.store.Write(func(reg *incentive.Register) error {
		var err error
		result, err = fn(reg)
		return err
	}); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (s *Server) handleEnterprise(w http.ResponseWriter, r *http.Request) {
	var in incentive.Enterprise
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	s.write(w, func(reg *incentive.Register) (any, error) { return in, reg.SetEnterprise(in) })
}

func (s *Server) handlePutEntitlement(w http.ResponseWriter, r *http.Request) {
	var in incentive.Entitlement
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	s.write(w, func(reg *incentive.Register) (any, error) { return reg.PutEntitlement(in) })
}

func (s *Server) handleDeleteEntitlement(w http.ResponseWriter, r *http.Request) {
	id := r.URL.Query().Get("id")
	s.write(w, func(reg *incentive.Register) (any, error) {
		return map[string]string{"deleted": id}, reg.DeleteEntitlement(id)
	})
}

func (s *Server) handlePutCertificate(w http.ResponseWriter, r *http.Request) {
	var in incentive.Certificate
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	s.write(w, func(reg *incentive.Register) (any, error) { return reg.PutCertificate(in) })
}

func (s *Server) handleDeleteCertificate(w http.ResponseWriter, r *http.Request) {
	id := r.URL.Query().Get("id")
	s.write(w, func(reg *incentive.Register) (any, error) {
		return map[string]string{"deleted": id}, reg.DeleteCertificate(id)
	})
}

type salesRequest struct {
	Month    string `json:"month"`
	Export   string `json:"export"`
	Domestic string `json:"domestic"`
	Note     string `json:"note"`
	Withdraw bool   `json:"withdraw"`
}

func (s *Server) handleSales(w http.ResponseWriter, r *http.Request) {
	var in salesRequest
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	var ex, dom incentive.Centavos
	if !in.Withdraw {
		var err error
		if ex, err = incentive.ParsePesos(in.Export); err != nil {
			writeError(w, http.StatusBadRequest, fmt.Errorf("export sales: %w", err))
			return
		}
		if dom, err = incentive.ParsePesos(in.Domestic); err != nil {
			writeError(w, http.StatusBadRequest, fmt.Errorf("domestic sales: %w", err))
			return
		}
	}
	s.write(w, func(reg *incentive.Register) (any, error) {
		return reg.AddSales(in.Month, ex, dom, in.Note, in.Withdraw, s.today(), s.now())
	})
}

func (s *Server) handlePutReport(w http.ResponseWriter, r *http.Request) {
	var in incentive.Report
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	s.write(w, func(reg *incentive.Register) (any, error) {
		rep, notices, err := reg.PutReport(in)
		if notices == nil {
			notices = []string{}
		}
		return map[string]any{"report": rep, "notices": notices}, err
	})
}

func (s *Server) handleDeleteReport(w http.ResponseWriter, r *http.Request) {
	id := r.URL.Query().Get("id")
	s.write(w, func(reg *incentive.Register) (any, error) {
		return map[string]string{"deleted": id}, reg.DeleteReport(id)
	})
}

type filingRequest struct {
	ReportID  string `json:"reportId"`
	PeriodKey string `json:"periodKey"`
	FiledOn   string `json:"filedOn"`
	Reference string `json:"reference"`
	Note      string `json:"note"`
	Withdraw  bool   `json:"withdraw"`
}

func (s *Server) handleFiling(w http.ResponseWriter, r *http.Request) {
	var in filingRequest
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	s.write(w, func(reg *incentive.Register) (any, error) {
		return reg.RecordFiling(in.ReportID, in.PeriodKey, in.FiledOn, in.Reference, in.Note, in.Withdraw, s.today(), s.now())
	})
}

type tickRequest struct {
	ReportID  string `json:"reportId"`
	PeriodKey string `json:"periodKey"`
	ItemID    string `json:"itemId"`
	On        bool   `json:"on"`
}

func (s *Server) handleTick(w http.ResponseWriter, r *http.Request) {
	var in tickRequest
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	s.write(w, func(reg *incentive.Register) (any, error) {
		return in, reg.SetTick(in.ReportID, in.PeriodKey, in.ItemID, in.On, s.today())
	})
}

type paramRequest struct {
	Key       string `json:"key"`
	Value     string `json:"value"` // as typed: a percentage, a peso amount or a whole number
	Confirmed bool   `json:"confirmed"`
}

// parseParamValue reads a typed value in the parameter's own unit. A
// percentage with two decimals in hundredths is exactly basis points.
func parseParamValue(unit incentive.Unit, raw string) (int64, error) {
	switch unit {
	case incentive.BasisPoints:
		v, err := incentive.ParsePesos(strings.TrimSuffix(strings.TrimSpace(raw), "%"))
		if err != nil {
			return 0, fmt.Errorf("%q is not a percentage with up to two decimals", raw)
		}
		return int64(v), nil
	case incentive.Money:
		v, err := incentive.ParsePesos(raw)
		return int64(v), err
	default:
		v, err := strconv.ParseInt(strings.TrimSpace(raw), 10, 64)
		if err != nil {
			return 0, fmt.Errorf("%q is not a whole number", raw)
		}
		return v, nil
	}
}

func (s *Server) handleParam(w http.ResponseWriter, r *http.Request) {
	var in paramRequest
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	var def incentive.ParamDef
	for _, d := range incentive.ParamDefs {
		if d.Key == in.Key {
			def = d
		}
	}
	if def.Key == "" {
		writeError(w, http.StatusBadRequest, fmt.Errorf("%q is not a setting this tool has", in.Key))
		return
	}
	v, err := parseParamValue(def.Unit, in.Value)
	if err != nil {
		writeError(w, http.StatusBadRequest, fmt.Errorf("%s: %w", def.Label, err))
		return
	}
	s.write(w, func(reg *incentive.Register) (any, error) {
		return in, reg.SetParam(in.Key, v, in.Confirmed, s.now())
	})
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

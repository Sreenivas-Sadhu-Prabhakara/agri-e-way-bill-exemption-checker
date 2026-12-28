package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"sort"
	"strconv"
	"time"

	"github.com/sreenivas-sadhu-prabhakara/agri-e-way-bill-exemption-checker/internal/agriewb"
)

const maxBodyBytes = 1 << 20 // 1 MiB: a check is a few kilobytes

// Server wires the local web interface and the JSON API over one Store. It
// is same-origin only and makes no outbound request.
type Server struct {
	store *Store
	ui    fs.FS
	mux   *http.ServeMux
	now   func() time.Time
}

// NewServer builds the router. now is the clock, so tests can fix "today".
func NewServer(store *Store, ui fs.FS, now func() time.Time) *Server {
	s := &Server{store: store, ui: ui, mux: http.NewServeMux(), now: now}
	s.mux.Handle("GET /", http.FileServerFS(ui))
	s.mux.HandleFunc("GET /api/state", s.handleState)
	s.mux.HandleFunc("POST /api/decide", s.handleDecide)
	s.mux.HandleFunc("POST /api/checks", s.handleSaveCheck)
	s.mux.HandleFunc("POST /api/checks/{id}/prepare", s.handlePrepare)
	s.mux.HandleFunc("GET /api/checks/{id}/request.json", s.handleDownload)
	s.mux.HandleFunc("POST /api/checks/{id}/ewb", s.handleRecordEWB)
	s.mux.HandleFunc("PUT /api/entry", s.handlePutEntry)
	s.mux.HandleFunc("POST /api/entry/confirm", s.handleConfirm)
	s.mux.HandleFunc("PUT /api/state-limit", s.handleStateLimit)
	s.mux.HandleFunc("PUT /api/params", s.handleParams)
	return s
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("Cache-Control", "no-store")
	s.mux.ServeHTTP(w, r)
}

type stateInfo struct {
	Code int    `json:"code"`
	Name string `json:"name"`
}

type stateResponse struct {
	Today       string               `json:"today"`
	DataFile    string               `json:"dataFile"`
	Params      agriewb.Params       `json:"params"`
	Defaults    agriewb.Params       `json:"defaults"`
	Entries     []agriewb.Entry      `json:"entries"`
	StateLimits []agriewb.StateLimit `json:"stateLimits"`
	Checks      []agriewb.SavedCheck `json:"checks"`
	States      []stateInfo          `json:"states"`
	SubSupply   map[int]string       `json:"subSupply"`
	DocTypes    map[string]string    `json:"docTypes"`
	Units       []string             `json:"units"`
}

func (s *Server) handleState(w http.ResponseWriter, r *http.Request) {
	out := stateResponse{Today: agriewb.Today(s.now()), DataFile: s.store.Path(), Defaults: agriewb.DefaultParams(),
		SubSupply: agriewb.SubSupplyTypes, DocTypes: agriewb.DocTypes, Units: agriewb.QtyUnits}
	for code, name := range agriewb.States {
		out.States = append(out.States, stateInfo{code, name})
	}
	sort.Slice(out.States, func(i, j int) bool { return out.States[i].Name < out.States[j].Name })
	s.store.Read(func(d *agriewb.Data) {
		out.Params, out.Entries, out.StateLimits = d.Params, d.Entries, d.StateLimits
		out.Checks = make([]agriewb.SavedCheck, len(d.Checks))
		for i := range d.Checks { // newest first
			out.Checks[i] = d.Checks[len(d.Checks)-1-i]
		}
	})
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handleDecide(w http.ResponseWriter, r *http.Request) {
	var m agriewb.Movement
	if err := decodeBody(r, &m); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	var v agriewb.Verdict
	var err error
	s.store.Read(func(d *agriewb.Data) { v, err = d.Decide(m) })
	if err != nil {
		writeError(w, http.StatusUnprocessableEntity, err)
		return
	}
	writeJSON(w, http.StatusOK, v)
}

func (s *Server) handleSaveCheck(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Ref      string           `json:"ref"`
		Movement agriewb.Movement `json:"movement"`
	}
	if err := decodeBody(r, &body); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	var saved agriewb.SavedCheck
	err := s.store.Write(func(d *agriewb.Data) error {
		var err error
		saved, err = d.SaveCheck(body.Movement, body.Ref, s.now())
		return err
	})
	if err != nil {
		writeError(w, http.StatusUnprocessableEntity, err)
		return
	}
	writeJSON(w, http.StatusOK, saved)
}

func checkID(r *http.Request) (int, error) {
	id, err := strconv.Atoi(r.PathValue("id"))
	if err != nil {
		return 0, fmt.Errorf("%q is not a check number", r.PathValue("id"))
	}
	return id, nil
}

func (s *Server) handlePrepare(w http.ResponseWriter, r *http.Request) {
	id, err := checkID(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	var a agriewb.PartA
	if err := decodeBody(r, &a); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	var req *agriewb.GenRequest
	var issues []agriewb.Issue
	errBlocked := errors.New("blocked")
	err = s.store.Write(func(d *agriewb.Data) error {
		var err error
		req, issues, err = d.Prepare(id, a, s.now())
		if err == nil && req == nil {
			return errBlocked // nothing to save
		}
		return err
	})
	if err != nil && !errors.Is(err, errBlocked) {
		writeError(w, http.StatusUnprocessableEntity, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"request": req, "issues": issues})
}

func (s *Server) handleDownload(w http.ResponseWriter, r *http.Request) {
	id, err := checkID(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	var req *agriewb.GenRequest
	s.store.Read(func(d *agriewb.Data) {
		if id >= 1 && id <= len(d.Checks) {
			req = d.Checks[id-1].Prepared
		}
	})
	if req == nil {
		writeError(w, http.StatusNotFound, fmt.Errorf("no request has been prepared for check %d", id))
		return
	}
	raw, err := json.MarshalIndent(req, "", "  ")
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	// The file name carries the check number only: no GSTIN, no party name.
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="ewb-request-check-%d.json"`, id))
	_, _ = w.Write(append(raw, '\n'))
}

func (s *Server) handleRecordEWB(w http.ResponseWriter, r *http.Request) {
	id, err := checkID(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	var body struct {
		EWBNo string `json:"ewbNo"`
	}
	if err := decodeBody(r, &body); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if err := s.store.Write(func(d *agriewb.Data) error { return d.RecordEWB(id, body.EWBNo, s.now()) }); err != nil {
		writeError(w, http.StatusUnprocessableEntity, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) handlePutEntry(w http.ResponseWriter, r *http.Request) {
	var e agriewb.Entry
	if err := decodeBody(r, &e); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	dry := r.URL.Query().Get("dry") == "1"
	var stale []int
	err := s.store.Write(func(d *agriewb.Data) error {
		var err error
		stale, err = d.PutEntry(e, dry)
		return err
	})
	if err != nil {
		writeError(w, http.StatusUnprocessableEntity, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"staleChecks": stale, "saved": !dry})
}

func (s *Server) handleConfirm(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Key     string `json:"key"`
		Version int    `json:"version"`
		Note    string `json:"note"`
	}
	if err := decodeBody(r, &body); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if err := s.store.Write(func(d *agriewb.Data) error {
		return d.ConfirmEntry(body.Key, body.Version, body.Note, s.now())
	}); err != nil {
		writeError(w, http.StatusUnprocessableEntity, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) handleStateLimit(w http.ResponseWriter, r *http.Request) {
	var body struct {
		State   int    `json:"state"`
		LimitRs string `json:"limitRs"`
		Source  string `json:"source"`
		Clear   bool   `json:"clear"`
	}
	if err := decodeBody(r, &body); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	limit, err := agriewb.ParsePaise(body.LimitRs)
	if err != nil && !body.Clear {
		writeError(w, http.StatusUnprocessableEntity, err)
		return
	}
	if err := s.store.Write(func(d *agriewb.Data) error {
		return d.SetStateLimit(agriewb.StateLimit{State: body.State, LimitPaise: limit, Source: body.Source}, body.Clear, s.now())
	}); err != nil {
		writeError(w, http.StatusUnprocessableEntity, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) handleParams(w http.ResponseWriter, r *http.Request) {
	var p agriewb.Params
	if err := decodeBody(r, &p); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if err := s.store.Write(func(d *agriewb.Data) error { return d.SetParams(p) }); err != nil {
		writeError(w, http.StatusUnprocessableEntity, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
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

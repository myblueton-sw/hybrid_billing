package server

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/myblueton-sw/hybrid_billing/apps/api/demoload"
	"github.com/myblueton-sw/hybrid_billing/modules/commands"
	"github.com/myblueton-sw/hybrid_billing/modules/identity"
)

type simulationSummary struct {
	demoload.FocusProfile
	Account, Status, Amount                string
	Received, Rows, Bytes, Needed, Columns int
	Next                                   int64
}

type simulationView struct {
	Period                                         string
	Revision, Limit, Used, Maximum, Interval, Days int
	Auto                                           bool
	Items                                          []simulationSummary
}

type simulationDetail struct {
	Examples map[string]string
	Fields   []demoload.DemoField
	Rows     [][]string
}

func (m *focusSimulation) summary() simulationView {
	s := m.state
	out := simulationView{demoload.DemoPeriod, s.Revision, s.Limit, s.used(), simulationMax, int(simulationInterval / time.Second), demoload.DemoDays, s.Auto, nil}
	for _, p := range demoload.FocusProfiles() {
		src, ok := s.Sources[p.ID]
		if !ok {
			src.Status = "ready"
		}
		n := len(src.Receipts)
		item := simulationSummary{FocusProfile: p, Account: p.Account(), Status: src.Status, Received: n, Rows: n * 2, Bytes: simulationBytes(src), Next: src.Next, Needed: src.Needed, Columns: len(p.Columns())}
		if n > 0 && p.ID != "coreweave" {
			item.Amount = demoload.Cents(src.cents)
		}
		out.Items = append(out.Items, item)
	}
	return out
}

func simulationAmount(p demoload.FocusProfile, rows [][]string) (int, error) {
	for i, f := range p.Columns() {
		if f.Name != "BilledCost" {
			continue
		}
		total := 0
		for _, row := range rows {
			amount, err := strconv.Atoi(strings.Replace(row[i], ".", "", 1))
			if err != nil || demoload.Cents(amount) != row[i] {
				return 0, errSimulation
			}
			total += amount
		}
		return total, nil
	}
	if p.ID == "coreweave" {
		return 0, nil
	}
	return 0, errSimulation
}

func (src *simulationSource) apply(p demoload.FocusProfile, d demoload.DemoDelivery) error {
	rows, err := p.Verify(d)
	if err != nil {
		return err
	}
	value, err := simulationAmount(p, rows)
	if err != nil {
		return err
	}
	if p.Cumulative {
		src.cents = value
	} else {
		src.cents += value
	}
	return nil
}

func (m *focusSimulation) detail(p demoload.FocusProfile) (simulationDetail, error) {
	out := simulationDetail{Fields: p.Fields(), Rows: [][]string{}, Examples: p.Examples(demoload.DemoPeriod)}
	r := m.state.Sources[p.ID].Receipts
	if p.Cumulative && len(r) > 0 {
		r = r[len(r)-1:]
	}
	for _, d := range r {
		rows, err := p.Verify(d)
		if err != nil {
			return out, err
		}
		out.Rows = append(out.Rows, rows...)
	}
	return out, nil
}

func (s *Server) demoCollection(w http.ResponseWriter, r *http.Request) {
	req := r.Header.Get("X-Request-Id")
	w.Header().Set("Cache-Control", "no-store")
	if !s.demoSignIn() || s.cfg.AWSCostAccount != "" || s.simulation == nil {
		failCode(w, commands.UnsupportedCommand, req)
		return
	}
	if r.Header.Get(clientHeader) != ConsoleClient {
		fail(w, 403, CodeOrigin, req)
		return
	}
	var cmd simulationCommand
	var action cycleCommand
	cycle := r.URL.Path == "/api/v1/demo/focus-cycle"
	var dest any = &cmd
	if cycle {
		dest = &action
	}
	if r.Method == http.MethodPost {
		b, err := io.ReadAll(io.LimitReader(r.Body, 1025))
		dec := json.NewDecoder(bytes.NewReader(b))
		if err != nil || len(b) > 1024 || !uniqueJSONKeys(dec, 0) || dec.Decode(new(any)) != io.EOF || strictDecode(b, dest) != nil {
			fail(w, 400, "request_invalid", req)
			return
		}
	}
	if r.URL.RawQuery != "" {
		fail(w, 400, "request_invalid", req)
		return
	}
	m := s.simulation
	m.mu.Lock()
	s.domain.RLock()
	var out any
	var err error
	func() {
		defer m.mu.Unlock()
		defer s.domain.RUnlock()
		active, answer, ok := s.self(w, r)
		if !ok {
			return
		}
		if !active.directDemo || answer.Workspace() != SampleWorkspace || answer.Role() != identity.Administrator {
			failCode(w, commands.PermissionDenied, req)
			return
		}
		if r.Method == http.MethodPost && s.held() {
			failCode(w, commands.PermissionDenied, req)
			return
		}
		if cycle || r.PathValue("period") != "" {
			if m.failure != nil || m.cycle == nil || m.cycle.failure != nil {
				err = errors.New("sample cycle unavailable")
				return
			}
		}
		if cycle {
			if r.Method == http.MethodPost {
				if err = m.cycle.change(action, answer.User(), s.clock()); err != nil {
					return
				}
			}
			out, err = m.cycle.book.view()
			return
		}
		if month := r.PathValue("period"); month != "" {
			known := slices.Contains(cyclePeriods, month)
			if !known || r.Method != http.MethodGet {
				fail(w, 404, "not_found", req)
				return
			}
			data, loadErr := m.cycle.book.month(month)
			if loadErr != nil {
				err = loadErr
				return
			}
			if id := r.PathValue("provider"); id != "" {
				detail, found := data.details[id]
				if !found {
					fail(w, 404, "not_found", req)
					return
				}
				out = detail
			} else {
				out = data.summary
			}
			return
		}
		if m.failure != nil {
			err = m.failure
			return
		}
		if r.Method == http.MethodPost {
			if err = m.change(cmd, s.clock()); err != nil {
				return
			}
		}
		if id := r.PathValue("provider"); id != "" {
			p, ok := sourceProfile(id)
			if !ok {
				fail(w, 404, "not_found", req)
				return
			}
			out, err = m.detail(p)
		} else {
			out = m.summary()
		}
	}()
	switch {
	case errors.Is(err, errSimulationConflict):
		fail(w, 409, "state_changed", req)
	case errors.Is(err, errSimulation):
		fail(w, 400, "request_invalid", req)
	case err != nil:
		failCode(w, commands.DependencyUnavailable, req)
	case out != nil:
		writeJSON(w, 200, req, out)
	}
}

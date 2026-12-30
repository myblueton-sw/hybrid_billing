package server

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/myblueton-sw/hybrid_billing/modules/commands"
	"github.com/myblueton-sw/hybrid_billing/modules/identity"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
)

var errPortfolioDenied = errors.New("portfolio outside grant")

type portfolioMapping struct {
	Workspace string
	Revision  int
	Owners    [96]string
}
type portfolioUpdate struct {
	Revision              int
	Month, Workload, Team string
}

func validTeam(id string) bool {
	for j := range portfolioTeams {
		if id == fmt.Sprintf("T%02d", j+1) {
			return true
		}
	}
	return false
}
func portfolioLoad(path string) (portfolioMapping, error) {
	m := portfolioMapping{Workspace: SampleWorkspace, Revision: 1}
	info, err := os.Lstat(path)
	if errors.Is(err, os.ErrNotExist) {
		return m, nil
	}
	if err != nil || !info.Mode().IsRegular() || info.Size() > 4096 {
		return m, errSimulation
	}
	b, err := os.ReadFile(path)
	var saved struct {
		Workspace string
		Revision  int
		Owners    []*string
	}
	if err != nil || !json.Valid(b) || !uniqueJSONKeys(json.NewDecoder(bytes.NewReader(b)), 0) || strictDecode(b, &saved) != nil || saved.Revision < 2 || saved.Workspace != SampleWorkspace || len(saved.Owners) != 18 && len(saved.Owners) != len(m.Owners) {
		return m, errSimulation
	}
	m.Revision = saved.Revision
	for j, entry := range saved.Owners {
		if entry == nil {
			return m, errSimulation
		}
		id := *entry
		m.Owners[j] = id
		if id != "" && (!validTeam(id) || len(saved.Owners) == 18 && id > "T12") {
			return m, errSimulation
		}
	}
	return m, nil
}
func portfolioSave(path string, m portfolioMapping, change portfolioUpdate, actor string) error {
	if actor != SampleAdmin {
		return errPortfolioDenied
	}
	if change.Revision != m.Revision {
		return errSimulationConflict
	}
	if change.Month != cyclePeriods[1] || !validTeam(change.Team) {
		return errSimulation
	}
	index := -1
	for j := range portfolioApps {
		if change.Workload == fmt.Sprintf("W%02d", j+1) {
			index = j
		}
	}
	if index < 0 || portfolioOwner(index, change.Month, m) == change.Team {
		return errSimulation
	}
	m.Owners[index] = change.Team
	m.Revision++
	file, err := os.CreateTemp(filepath.Dir(path), ".org-map-*")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	if err = json.NewEncoder(file).Encode(m); err == nil {
		err = file.Sync()
	}
	if e := file.Close(); err == nil {
		err = e
	}
	if err != nil {
		return err
	}
	return os.Rename(file.Name(), path)
}
func (s *Server) demoPortfolio(w http.ResponseWriter, r *http.Request) {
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
	var change portfolioUpdate
	var cmd ledgerCommand
	var payload struct {
		Schedule *monthlyRule
		ledgerCommand
		Revision        int
		Team, Workload  string
		InternalProfile string
		Saved           *portfolioScope
		Entry           *managedEntry
	}
	post := r.Method == http.MethodPost
	if post {
		data, err := io.ReadAll(io.LimitReader(r.Body, 8193))
		dec := json.NewDecoder(bytes.NewReader(data))
		if r.URL.RawQuery != "" || err != nil || len(data) > 8192 || !boundedJSONKeys(dec, 0, 5) || dec.Decode(new(any)) != io.EOF || strictDecode(data, &payload) != nil {
			fail(w, 400, "request_invalid", req)
			return
		}
	}
	cmd = payload.ledgerCommand
	change = portfolioUpdate{payload.Revision, cmd.Month, payload.Workload, payload.Team}
	args, err := url.ParseQuery(r.URL.RawQuery)
	if err != nil || len(r.URL.RawQuery) > 8192 {
		fail(w, 400, "request_invalid", req)
		return
	}
	for k, values := range args {
		switch k {
		case "recurring", "profile", "month", "scope", "id", "q", "state", "manager", "sort", "page", "provider", "account", "service", "sources", "slice", "customer", "documents", "internal":
		default:
			fail(w, 400, "request_invalid", req)
			return
		}
		if len(values) != 1 {
			fail(w, 400, "request_invalid", req)
			return
		}
	}
	for _, key := range []string{"provider", "service", "account", "customer"} {
		if raw := args.Get(key); raw != "" {
			items := strings.Split(raw, "|")
			if len(items) > 32 || slices.ContainsFunc(items, func(x string) bool { return strings.TrimSpace(x) == "" || len([]rune(x)) > 48 }) {
				fail(w, 400, "request_invalid", req)
				return
			}
		}
	}
	page := 1
	if args.Has("page") {
		page, _ = strconv.Atoi(args.Get("page"))
	}
	q := portfolioQuery{Profile: args.Get("profile"), Month: args.Get("month"), Scope: args.Get("scope"), ID: args.Get("id"), Search: args.Get("q"), State: args.Get("state"), Manager: args.Get("manager"), Sort: args.Get("sort"), Page: page, Provider: args.Get("provider"), Account: args.Get("account"), Service: args.Get("service"), Sources: args.Get("sources") == "1"}
	q.Slice = args.Get("slice") == "1"
	q.Customer = args.Get("customer")
	q.Documents = args.Get("documents") == "1"
	if args.Has("documents") && !q.Documents {
		fail(w, 400, "request_invalid", req)
		return
	}
	if args.Has("slice") && (!q.Slice || q.ID != "" && !internalProfile(q.Profile)) || args.Has("customer") && (!q.Slice || q.Profile != "msp") {
		fail(w, 400, "request_invalid", req)
		return
	}
	sim := s.simulation
	var out any
	func() {
		sim.mu.Lock()
		defer sim.mu.Unlock()
		s.domain.RLock()
		defer s.domain.RUnlock()
		active, answer, ok := s.self(w, r)
		if !ok {
			return
		}
		if args.Has("recurring") || payload.Schedule != nil {
			if !post && (len(args) != 1 || args.Get("recurring") != "1") || payload.Entry != nil || payload.Saved != nil || payload.InternalProfile != "" || payload.Team != "" || payload.Workload != "" || payload.Revision != 0 {
				err = errSimulation
				return
			}
			out, err = s.recurringView(active, answer, cmd, payload.Schedule, post)
			return
		}
		reviewer := s.portfolioMember(active, answer, replayReviewUser)
		if post && (payload.InternalProfile != "" || payload.Entry != nil || payload.Saved != nil || cmd.Action == "approve-internal" || cmd.Action == "submit-internal") {
			admin := active.directDemo && answer.Workspace() == SampleWorkspace && answer.Role() == identity.Administrator && answer.User() == SampleAdmin && !s.held() && s.sampleWriteAllowed(answer)
			if !internalProfile(payload.InternalProfile) || (!admin && !reviewer) || payload.Team != "" || payload.Workload != "" {
				err = errPortfolioDenied
				return
			}
			l, e := sim.ledger(active, s.clock())
			if e == nil && l.common != nil {
				l = l.common
			}
			if e != nil {
				err = e
				return
			}
			if cmd.Version != l.version() {
				err = errSimulationConflict
				return
			}
			if payload.Entry != nil {
				if !admin || !s.trainingPortal() || active.alternateSample || payload.Saved != nil || cmd != (ledgerCommand{Action: cmd.Action, Month: cmd.Month, Version: cmd.Version}) || !slices.Contains(portfolioPeriods, cmd.Month) {
					err = errPortfolioDenied
					return
				}
				mapping, e := portfolioLoad(l.orgFile)
				if e != nil {
					err = e
					return
				}
				err = l.changeDirectory(payload.InternalProfile, payload.Revision, cmd.Action, *payload.Entry, mapping)
			} else if payload.Saved != nil {
				if !admin || cmd.Action != "save-view" && cmd.Action != "remove-view" {
					err = errPortfolioDenied
					return
				}
				err = l.changeScope(payload.InternalProfile, payload.Revision, *payload.Saved, cmd.Action == "remove-view")
			} else {
				if !s.trainingPortal() || active.alternateSample || payload.Revision != 0 {
					err = errPortfolioDenied
					return
				}
				mapping, e := portfolioLoad(l.orgFile)
				if e != nil {
					err = e
					return
				}
				err = l.decideInternal(payload.InternalProfile, cmd, answer.User(), mapping, s.clock())
			}
			if err == nil {
				out = map[string]bool{"ok": true}
			}
			return
		}
		if args.Has("internal") {
			if !reviewer || len(args) != 1 || args.Get("internal") != "pending" {
				err = errPortfolioDenied
				return
			}
			l, e := sim.ledger(active, s.clock())
			if e == nil && l.common != nil {
				l = l.common
			}
			if e != nil {
				err = e
				return
			}
			m, e := portfolioLoad(l.orgFile)
			if e != nil {
				err = e
				return
			}
			queue, e := l.pendingInternal(m)
			if e != nil {
				err = e
				return
			}
			out = map[string]any{"Internal": queue, "InternalVersion": l.version()}
			return
		}
		if reviewer {
			if r.URL.RawQuery != "" || post && cmd.Action != "approve" {
				err = errPortfolioDenied
				return
			}
			ledger, e := sim.ledger(active, s.clock())
			if e != nil {
				err = e
				return
			}
			if post {
				err = ledger.correct(cmd, answer.User(), s.clock())
			}
			out = map[string]any{"Version": ledger.version(), "Pending": ledger.pending()}
			return
		}
		if !active.directDemo || answer.Workspace() != SampleWorkspace || answer.Role() != identity.Administrator || portfolioRole(answer.User()) == "" || s.held() || active.alternateSample && answer.User() != SampleAdmin {
			err = errPortfolioDenied
			return
		}
		ledger, loadErr := sim.ledger(active, s.clock())
		if loadErr == nil && ledger.common != nil && ((!post && q.Profile != "msp") || (post && (cmd.Action == "" || cmd.Action == "switch" && cmd.Version == ledger.common.version()))) {
			ledger = ledger.common
		}
		if loadErr != nil {
			err = loadErr
			return
		}
		path := ledger.orgFile
		state, e := portfolioLoad(path)
		if e != nil {
			err = errors.New("organization mapping unavailable")
			return
		}
		if post {
			if answer.User() != SampleAdmin {
				err = errPortfolioDenied
				return
			}
			if cmd.Version != ledger.version() {
				err = errSimulationConflict
				return
			}
			switch cmd.Action {
			case "switch":
				s.sessions.mu.Lock()
				current := s.sessions.byID[active.verifier]
				if current == nil || current.alternateSample != active.alternateSample {
					err = errSimulationConflict
				} else {
					current.alternateSample = !active.alternateSample
				}
				s.sessions.mu.Unlock()
			case "":
				dir, e := ledger.directory("single_enterprise")
				if e != nil {
					err = e
					return
				}
				for _, src := range ledger.export.Sources {
					if src.Profile == "single_enterprise" && src.Workload == change.Workload {
						_, rule := dir.resolve(&src, change.Month, customerAssignment{})
						if rule.Group != "" {
							err = errSimulationConflict
							return
						}
					}
				}
				err = portfolioSave(path, state, change, answer.User())
			default:
				if (cmd.Action == "publish" || cmd.Action == "correct") && (!s.trainingPortal() || active.alternateSample) || !s.sampleWriteAllowed(answer) || cmd.Action == "inquire" && (s.cfg.PortalPublication != "" || s.closingReadAllowed(answer) != "") {
					err = errPortfolioDenied
					return
				}
				if cmd.Action == "preview-pricing" {
					out, err = ledger.previewPricing(cmd)
					return
				}
				err = ledger.change(cmd, s.clock())
			}
			if err == nil {
				out = map[string]int{"Revision": state.Revision + 1}
			}
			return
		}
		v, e := ledger.view(q, answer.User(), state)
		if e == nil && internalProfile(q.Profile) {
			canWrite := answer.User() == SampleAdmin && s.sampleWriteAllowed(answer)
			if canWrite {
				book, load := ledger.scopes(q.Profile)
				if load != nil {
					err = load
					return
				}
				v.Saved = &book
			}
			if !active.alternateSample && s.trainingPortal() {
				if canWrite {
					d, e := ledger.directory(q.Profile)
					if e != nil {
						err = e
						return
					}
					if v.Directory, err = d.options(ledger, state); err != nil {
						return
					}
				}
				if err = ledger.internalView(&v, q, state, canWrite); err != nil {
					return
				}
			}
		}
		v.Training = s.trainingPortal() && answer.User() == SampleAdmin && !active.alternateSample && s.sampleWriteAllowed(answer) && q.Profile == "msp"
		v.CanInquire = s.closingReadAllowed(answer) == "" && s.cfg.PortalPublication == "" && answer.User() == SampleAdmin && s.sampleWriteAllowed(answer)
		if !strings.HasSuffix(r.URL.Path, "/query") {
			v.Focus = nil
		}
		out, err = v, e
	}()
	switch {
	case !post && strings.HasSuffix(r.URL.Path, "/query") && errors.Is(err, errLedgerPending):
		w.Header().Set("Retry-After", "2")
		writeJSON(w, http.StatusAccepted, req, map[string]bool{"pending": true})
	case errors.Is(err, errPortfolioDenied):
		failCode(w, commands.PermissionDenied, req)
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

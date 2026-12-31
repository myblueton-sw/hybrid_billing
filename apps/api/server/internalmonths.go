package server

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"path/filepath"
	"sort"
	"time"

	"github.com/myblueton-sw/hybrid_billing/modules/appendjournal"
	"github.com/myblueton-sw/hybrid_billing/modules/commands"
	"github.com/myblueton-sw/hybrid_billing/modules/focusread"
	"github.com/myblueton-sw/hybrid_billing/modules/gate"
	"github.com/myblueton-sw/hybrid_billing/modules/pricingauthority"
)

type monthInput struct{ File, Connection, Period, Preview string }
type monthEntry struct {
	Source                           monthSource
	Match                            monthMatch
	Workspace, Seed, Actor, Previous string
	Version                          int
	At                               time.Time
}
type monthKey struct{ Provider, Billing, Account, Period string }

func (m monthSource) key() monthKey {
	return monthKey{m.Provider, m.Billing, m.Account, m.Period}
}
func (e monthEntry) digest() string {
	raw, _ := json.Marshal(e)
	hash := sha256.Sum256(raw)
	return hex.EncodeToString(hash[:])
}

type monthLine struct {
	CustomerName, ContractName                                      string
	Provider, Account, Period, Currency, Amount, Contract, Customer string
	Rows, Version                                                   int
}

func (s *Server) monthLineOf(e monthEntry) monthLine {
	m := e.Source
	account := m.Account
	if len(account) > 4 {
		account = "•••• " + account[len(account)-4:]
	}
	name := ""
	if meta := s.contracts.get(e.Workspace, e.Match.Contract); meta != nil {
		name = meta.name
	}
	if e.Seed == SeedSample {
		account = m.Account
	}
	return monthLine{s.orgLabel(e.Workspace, e.Match.Customer), name, m.Provider, account, m.Period, m.Currency, m.Amount, e.Match.Contract, e.Match.Customer, m.Rows, e.Version}
}

type monthAnswer struct {
	Focus           *focusQueryResult `json:"focusQuery,omitempty"`
	Examples        map[string]string
	Sample          bool
	Status, Preview string
	Line            monthLine
	History         []monthLine
	Connections     []string
}
type monthBook map[monthKey]monthEntry

func (e monthEntry) valid(ws, seed string, prev monthEntry) bool {
	_, err := parseMonthAmount(e.Source.Amount)
	return err == nil && e.Workspace == ws && e.Seed == seed && e.Actor != "" && e.Match.Fingerprint != "" && e.Match.Contract != "" && e.Match.Customer != "" && !e.At.IsZero() && e.Source.Rows > 0 && e.Source.Digest != "" && focusread.CheckPeriod(e.Source.Period) == nil && monthCurrency.MatchString(e.Source.Currency) && e.Version == prev.Version+1 && e.Previous == prev.digest()
}
func restoreMonths(entries []appendjournal.Entry, ws, seed string) (monthBook, error) {
	out := monthBook{}
	for _, item := range entries {
		var e monthEntry
		if item.Kind != "monthly" || json.Unmarshal(item.Body, &e) != nil || !e.valid(ws, seed, out[e.Source.key()]) {
			return nil, appendjournal.ErrCorrupt
		}
		out[e.Source.key()] = e
	}
	return out, nil
}
func (s *Server) internalMonths(w http.ResponseWriter, r *http.Request) {
	id := r.Header.Get("X-Request-Id")
	post := r.Method == http.MethodPost
	var input monthInput
	var src monthSource
	var issue string
	sample := s.cfg.Seed == SeedSample
	if post {
		dec := json.NewDecoder(r.Body)
		dec.DisallowUnknownFields()
		if dec.Decode(&input) != nil || dec.Decode(new(any)) != io.EOF || len(input.Preview) > 64 || len(input.Connection) > 64 || len(input.Period) > 7 || (input.File == "") == (input.Connection == "") || input.File != "" && input.Period != "" {
			failCode(w, commands.InvalidRequest, id)
			return
		}
		if input.File != "" {
			src, issue = importMonth(input.File, sample)
		}
	}
	s.domain.Lock()
	defer s.domain.Unlock()
	found, answer, ok := s.admitted(w, r)
	if !ok {
		return
	}
	ws := answer.Workspace()
	if ws != s.bootWorkspace || s.held() {
		failCode(w, commands.PermissionDenied, id)
		return
	}
	rights := []gate.Request{{Action: gate.ViewCost, Kind: candidateKind, Fields: []string{candidateField}}, {Action: gate.ImportSources, Kind: gate.InstallationKind}}
	if !sample {
		rights = append(rights, gate.Request{Action: gate.ViewCost, Kind: pricingauthority.ResourceKind, Fields: []string{pricingauthority.EvidenceField}}, gate.Request{Action: gate.UsePricingPolicy, Kind: pricingauthority.ResourceKind})
	}
	for _, right := range rights {
		right.Resource = gate.Resource{WorkspaceID: ws}
		if !s.gate.Decide(answer, ConsoleClient, right).Allowed {
			failCode(w, commands.PermissionDenied, id)
			return
		}
	}
	if post && !s.stepUpRoute(w, found, answer.User(), "internal-months", id) {
		return
	}
	res := monthAnswer{Sample: sample, History: []monthLine{}, Connections: []string{}}
	if sample {
		res.Examples = monthExamples()
	}
	if !sample && s.focusConns != nil && !s.focusConns.failed.Load() {
		for _, v := range s.focusConns.store.List(ws, s.clock()) {
			if !v.Stopped && v.Connection.Provider == focusread.ProviderAWS && v.Connection.Scope == "account" {
				res.Connections = append(res.Connections, v.Connection.ID)
			}
		}
	}
	j, entries, err := appendjournal.Open(appendjournal.Options{Dir: filepath.Join(s.cfg.Data, "internal-months"), Name: "results", MaxBytes: 32 * mib})
	if err != nil {
		failCode(w, commands.DependencyUnavailable, id)
		return
	}
	defer j.Close()
	book, err := restoreMonths(entries, ws, s.cfg.Seed)
	if err != nil {
		failCode(w, commands.DependencyUnavailable, id)
		return
	}
	if post {
		if input.Connection != "" {
			src, issue = s.awsMonth(ws, input.Connection, input.Period)
		}
		var match monthMatch
		if issue == "" {
			match, issue = s.matchMonth(ws, src)
		}
		res.Status = issue
		if issue == "" {
			prev := book[src.key()]
			next := monthEntry{Source: src, Match: match, Workspace: ws, Seed: s.cfg.Seed, Actor: answer.User(), Previous: prev.digest(), Version: prev.Version + 1}
			res.Line = s.monthLineOf(next)
			query := monthQuery(src)
			res.Focus = &query
			switch {
			case prev.Source == src && prev.Match == match:
				res.Status = "existing"
				res.Line = s.monthLineOf(prev)
			case input.Preview == "":
				res.Status = "preview"
				res.Preview = next.digest()
			case input.Preview != next.digest():
				res.Status = "stale"
			default:
				next.At = s.clock().UTC()
				if !next.valid(ws, s.cfg.Seed, prev) {
					failCode(w, commands.InvalidRequest, id)
					return
				}
				if err = j.Append("monthly", next); err != nil {
					failCode(w, commands.DependencyUnavailable, id)
					return
				}
				book[src.key()] = next
				res.Status = "saved"
			}
		}
	}
	current := make([]monthEntry, 0, len(book))
	for _, e := range book {
		current = append(current, e)
	}
	sort.Slice(current, func(i, j int) bool {
		if current[i].At.Equal(current[j].At) {
			return current[i].digest() < current[j].digest()
		}
		return current[i].At.After(current[j].At)
	})
	for _, e := range current[:min(len(current), 100)] {
		res.History = append(res.History, s.monthLineOf(e))
	}
	writeJSON(w, http.StatusOK, id, res)
}

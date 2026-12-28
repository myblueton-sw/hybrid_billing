package server

import (
	"encoding/json"
	"io"
	"net/http"
	"path/filepath"
	"regexp"
	"time"

	"github.com/myblueton-sw/hybrid_billing/modules/appendjournal"
	"github.com/myblueton-sw/hybrid_billing/modules/cases"
	"github.com/myblueton-sw/hybrid_billing/modules/closing"
	"github.com/myblueton-sw/hybrid_billing/modules/gate"
	"github.com/myblueton-sw/hybrid_billing/modules/identity"
)

type portalCaseTarget struct {
	Draft     string `json:",omitempty"`
	Document  string
	Recipient string
	Contract  string
	Period    string
	Number    string
	Total     string
	Currency  string
}

func caseTarget(r replayRecipient, v portalInvoice) portalCaseTarget {
	key, _ := normalizedDigest([]any{SampleWorkspace, r.user, r.customer, r.contract, v})
	return portalCaseTarget{"", key, r.name, r.contract, v.Period, v.Number, v.Total, v.Currency}
}

type portalCaseCommand struct {
	ID       string
	Document string
	Topic    string
	Kind     string
	Reply    string
}
type portalCaseEvent struct {
	CustomerKey string `json:",omitempty"`
	Command     portalCaseCommand
	Actor       string
	At          time.Time
}
type portalCaseRow struct {
	Reference string `json:",omitempty"`
	Reissued  string `json:",omitempty"`
	portalCaseTarget
	ID, Topic, Kind, Reply, Received string
	Customer                         string `json:",omitempty"`
}
type portalCaseBook struct {
	workspace string
	registry  *cases.Registry
	rows      []portalCaseRow
	events    map[string]portalCaseEvent
}

func newPortalCaseBook(clock func() time.Time) (*portalCaseBook, error) {
	registry, err := cases.NewRegistry(cases.Limits{Workspaces: 1, Findings: 1, Cases: 500, CustomerCases: 125, Steps: 10, Messages: 10, Entries: 10, Subjects: 1, Page: 125}, clock)
	return &portalCaseBook{workspace: SampleWorkspace, registry: registry, rows: []portalCaseRow{}, events: map[string]portalCaseEvent{}}, err
}

var portalCaseID = regexp.MustCompile("^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$")

func (b *portalCaseBook) apply(e portalCaseEvent, t portalCaseTarget, r replayRecipient) (bool, bool) {
	c := e.Command
	if !portalCaseID.MatchString(c.ID) || c.Document != t.Document || !validPlanHash(t.Document) || t.Contract != r.contract {
		return false, false
	}
	id, _ := normalizedDigest([]string{c.Document, c.ID})
	key := id
	if c.Reply != "" {
		key += "/answer"
	}
	if prior, ok := b.events[key]; ok {
		return false, prior.Command == c && prior.Actor == e.Actor
	}
	digest, _ := normalizedDigest(e)
	if c.Reply == "" {
		if r.user != e.Actor || c.Kind == cases.KindDispute && t.Number == "" || c.Topic == "access" {
			return false, false
		}
		_, err := b.registry.OpenCase(b.workspace, cases.Case{ID: id, Kind: c.Kind, Topic: c.Topic, Customer: r.customer, Subjects: []cases.Subject{{Document: t.Document}}, Body: digest}, cases.Actor{ID: e.Actor, Customer: r.customer, Side: cases.SideCustomer})
		if err != nil {
			return false, false
		}
		received := ""
		if !e.At.IsZero() {
			received = e.At.UTC().Format("2006-01-02 15:04")
		}
		b.rows = append(b.rows, portalCaseRow{portalCaseTarget: t, ID: c.ID, Topic: c.Topic, Kind: c.Kind, Received: received})
	} else {
		opened, ok := b.events[id]
		if !ok || opened.Command.Document != c.Document || c.Topic != "" || c.Kind != "" || e.Actor == r.user || c.Reply != "reviewed" && (c.Reply != "correction_review" || t.Number == "") {
			return false, false
		}
		_, err := b.registry.Answer(b.workspace, r.customer, id, cases.Actor{ID: e.Actor, Side: cases.SideOperator}, cases.Entry{ID: "answer-" + c.ID, Body: digest})
		if err != nil {
			return false, false
		}
		for i := range b.rows {
			if b.rows[i].ID == c.ID && b.rows[i].Document == c.Document {
				b.rows[i].Reply = c.Reply
			}
		}
	}
	b.events[key] = e
	return true, true
}

func (s *Server) portalCases(w http.ResponseWriter, r *http.Request) {
	if s.cfg.PortalPublication == "" && s.demoSignIn() && s.simulation != nil && s.cfg.AWSCostAccount == "" {
		s.samplePortfolioCases(w, r)
		return
	}
	request := r.Header.Get("X-Request-Id")
	deny := func() { fail(w, http.StatusNotFound, "not_found", request) }
	sample := s.cfg.PortalPublication == "@sample"
	if s.cfg.PortalPublication == "" || sample && (!s.demoSignIn() || s.cfg.replay == nil) || r.URL.RawQuery != "" || (r.Method != http.MethodGet && r.Method != http.MethodPost) {
		deny()
		return
	}
	var c portalCaseCommand
	post := r.Method == http.MethodPost
	if post {
		d := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1024))
		d.DisallowUnknownFields()
		if d.Decode(&c) != nil || d.Decode(new(any)) != io.EOF {
			deny()
			return
		}
	}
	s.domain.Lock()
	defer s.domain.Unlock()
	session, a, ok := s.self(w, r)
	if !ok {
		return
	}
	if a.Kind() != identity.Human || sample && (a.Workspace() != SampleWorkspace || a.MembershipVersion() != 1) || s.held() {
		deny()
		return
	}
	operator := a.Role() == identity.Administrator
	canAnswer := false
	if operator {
		if s.closingReadAllowed(a) != "" {
			deny()
			return
		}
		canAnswer = s.gate.Decide(a, ConsoleClient, gate.Request{Action: gate.OperateClosing, Kind: gate.InstallationKind, Resource: gate.Resource{WorkspaceID: a.Workspace()}}).Allowed
		if post && (!canAnswer || c.Reply == "") {
			deny()
			return
		}
	} else if a.Role() != identity.Member || c.Reply != "" {
		deny()
		return
	}
	resolutions := map[string]portalResolution{}
	targets := map[string]portalCaseTarget{}
	owners := map[string]replayRecipient{}
	dir := filepath.Join(s.cfg.Data, "portal-cases")
	var until time.Time
	if !sample {
		workspace, _ := normalizedDigest(a.Workspace())
		dir = filepath.Join(s.cfg.Data, "published-cases", workspace)
		until = s.publishedCaseTargets(a, operator, targets, owners, resolutions)
		if len(targets) == 0 {
			deny()
			return
		}
	} else {
		for _, recipient := range replayRecipients {
			if !operator && recipient.user != a.User() {
				continue
			}
			page, valid := s.replayPortal(recipient.user)
			if !valid {
				continue
			}
			v, exists := page["statement"].(portalInvoice)
			if invoices, _ := page["invoices"].([]portalInvoice); len(invoices) == 1 {
				v = invoices[0]
				exists = true
			}
			if !exists {
				continue
			}
			t := caseTarget(recipient, v)
			if operator && v.Number != "" {
				item, err := s.closing.registry.Item(SampleWorkspace, closingCyclePrefix+v.Period, recipient.contract, closing.StageIssue, time.Time{})
				evidence, done := lastCompletion(item)
				if err != nil || !done || evidence.Kind != closing.EvidenceInternal {
					continue
				}
				t.Draft = evidence.Reference
			}
			targets[t.Document] = t
			owners[t.Document] = recipient
		}
	}
	if (sample && !operator && len(targets) != 1) || post && targets[c.Document].Document == "" {
		deny()
		return
	}
	if r.URL.Path == "/api/v1/portal/cases/access" {
		if !operator || post {
			deny()
			return
		}
		writeJSON(w, http.StatusOK, request, map[string]bool{"operator": true})
		return
	}
	unavailable := func() { fail(w, http.StatusServiceUnavailable, "unavailable", request) }
	j, entries, err := appendjournal.Open(appendjournal.Options{Dir: dir, Name: "journal", MaxBytes: 4 * mib})
	if err != nil {
		unavailable()
		return
	}
	defer j.Close()
	book, err := newPortalCaseBook(s.clock)
	if err != nil {
		unavailable()
		return
	}
	book.workspace = a.Workspace()
	total := 0
	counts := map[string]int{}
	for _, entry := range entries {
		var e portalCaseEvent
		if entry.Kind != "case" || json.Unmarshal(entry.Body, &e) != nil {
			unavailable()
			return
		}
		if !sample && !validPlanHash(e.CustomerKey) {
			unavailable()
			return
		}
		if e.Command.Reply == "" {
			total++
			counts[e.CustomerKey]++
		}
		key := e.Command.Document
		if t, found := targets[key]; found {
			expected, _ := normalizedDigest(owners[key].customer)
			if !sample && expected != e.CustomerKey {
				unavailable()
				return
			}
			if added, valid := book.apply(e, t, owners[key]); !valid || !added {
				unavailable()
				return
			}
		}
	}
	if sample {
		until = s.clock().Add(time.Minute)
	}
	if !session.idleUntil.IsZero() && session.idleUntil.Before(until) {
		until = session.idleUntil
	}
	if !s.clock().Before(until) {
		deny()
		return
	}
	if !sample && !book.resolveReissues(resolutions, operator, c) {
		deny()
		return
	}
	if post {
		customer, _ := normalizedDigest(owners[c.Document].customer)
		e := portalCaseEvent{Command: c, Actor: a.User(), At: s.clock().UTC(), CustomerKey: customer}
		added, valid := book.apply(e, targets[c.Document], owners[c.Document])
		if !valid {
			deny()
			return
		}
		if added && c.Reply == "" && (total >= 500 || counts[customer] >= 125) {
			fail(w, http.StatusConflict, "case_limit", request)
			return
		}
		if added && j.Append("case", e) != nil {
			unavailable()
			return
		}
	}
	ttl := min(60000, until.Sub(s.clock()).Milliseconds())
	if ttl <= 0 {
		deny()
		return
	}
	writeJSON(w, http.StatusOK, request, map[string]any{"expires_ms": ttl, "rows": book.responseRows(operator, owners), "canAnswer": canAnswer, "operator": operator})
}

func (b *portalCaseBook) responseRows(operator bool, owners map[string]replayRecipient) []portalCaseRow {
	if !operator {
		return b.rows
	}
	rows := make([]portalCaseRow, len(b.rows))
	for i, row := range b.rows {
		row.Customer = owners[row.Document].customer
		rows[i] = row
	}
	return rows
}

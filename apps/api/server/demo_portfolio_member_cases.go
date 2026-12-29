package server

import (
	"github.com/myblueton-sw/hybrid_billing/modules/identity"
	"net/http"
	"slices"
	"time"
)

func validMemberRequest(x portalCaseRow) bool {
	if x.Customer != portalCustomer || !portalCaseID.MatchString(x.ID) || !slices.Contains([]string{"amount", "quantity", "rate", "credit", "tax", "delivery", "other"}, x.Topic) {
		return false
	}
	if x.Kind != "inquiry" && x.Kind != "dispute" {
		return false
	}
	if x.Reply == "reissued" {
		return x.Kind == "dispute" && x.Reissued != ""
	}
	return x.Reissued == "" && (x.Reply == "" || x.Reply == "reviewed" || x.Reply == "correction_review" && x.Kind == "dispute")
}

func (l *sampleLedger) memberRequest(g portalGrant, c portalCaseCommand, now time.Time) (portalCaseRow, bool) {
	successors, ok := portalReplacements(g)
	if !ok || c.Reply != "" || !now.Before(g.Until) {
		return portalCaseRow{}, false
	}
	count := 0
	for _, d := range g.Documents {
		if d.sample == nil || d.sample.token != c.Document || successors[d.Invoice.Number] != "" || d.Replaces != "" && c.Kind == "dispute" {
			continue
		}
		v := d.Invoice
		row := portalCaseRow{portalCaseTarget: portalCaseTarget{Document: d.sample.digest, Recipient: g.Recipient, Period: v.Period, Number: v.Number, Total: v.Total, Currency: v.Currency}, ID: c.ID, Customer: g.Customer, Kind: c.Kind, Topic: c.Topic, Received: now.UTC().Format("2006-01-02 15:04")}
		for _, prior := range l.state.Cases {
			if prior.ID == row.ID || prior.Document == row.Document && prior.Kind == row.Kind && prior.Topic == row.Topic && portalCaseID.MatchString(prior.ID) && prior.Reply != "reviewed" {
				return portalCaseRow{}, false
			}
			if prior.Customer == g.Customer {
				count++
			}
		}
		return row, count < 125 && validMemberRequest(row)
	}
	return portalCaseRow{}, false
}

func (s *Server) memberCases(w http.ResponseWriter, r *http.Request, active session, a identity.Answer, c portalCaseCommand) {
	req := r.Header.Get("X-Request-Id")
	deny := func() { fail(w, 404, "not_found", req) }
	if r.URL.Path != "/api/v1/portal/cases" {
		deny()
		return
	}
	g, ok := s.invoiceGrant(active, a)
	if !ok || len(g.Documents) == 0 {
		deny()
		return
	}
	l, e := s.simulation.ledger(active, s.clock())
	if e != nil {
		deny()
		return
	}
	if r.Method == "POST" {
		row, accepted := l.memberRequest(g, c, s.clock())
		current, grant, valid := s.self(w, r)
		if !valid {
			return
		}
		if !accepted || current.verifier != active.verifier || !s.portfolioMember(current, grant, SampleMember) || r.Header.Get("If-Match") != l.version() {
			deny()
			return
		}
		next := l.state
		next.Cases = append(slices.Clone(next.Cases), row)
		if !l.validInput() {
			fail(w, 409, "state_changed", req)
			return
		}
		if l.commit(next) != nil {
			fail(w, 503, "unavailable", req)
			return
		}
	}
	documents := map[string]string{}
	numbers := map[string]bool{}
	for _, d := range g.Documents {
		documents[d.sample.digest] = d.sample.token
		numbers[d.Invoice.Number] = true
	}
	rows := []portalCaseRow{}
	for _, row := range l.state.Cases {
		key, visible := documents[row.Document]
		if !visible || !validMemberRequest(row) || row.Reissued != "" && !numbers[row.Reissued] {
			continue
		}
		row.Document = key
		rows = append(rows, row)
	}
	ttl := min(int64(60000), g.Until.Sub(s.clock()).Milliseconds())
	if !active.idleUntil.IsZero() {
		ttl = min(ttl, active.idleUntil.Sub(s.clock()).Milliseconds())
	}
	if ttl <= 0 {
		deny()
		return
	}
	writeJSON(w, 200, req, map[string]any{"operator": false, "canAnswer": false, "rows": rows, "version": l.version(), "expires_ms": ttl})
}

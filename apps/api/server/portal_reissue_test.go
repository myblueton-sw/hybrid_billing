package server

import (
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestPortalReissueProjection(t *testing.T) {
	g := demoPortalGrant(start)
	old := g.Documents[0]
	old.Draft = "original"
	old.DraftDigest = strings.Repeat("a", 64)
	next := old
	next.Draft = "replacement"
	next.DraftDigest = strings.Repeat("b", 64)
	next.Replaces = old.Invoice.Number
	next.Invoice.Number = "new"
	next.Invoice.Issued = ""
	next.Release = "on_reissue"
	g.Documents = []portalRelease{next, old}
	record := func(d portalRelease) *correctionDoc {
		return &correctionDoc{Customer: g.Customer, Draft: d.Draft, DraftDigest: d.DraftDigest, Currency: d.Invoice.Currency, Period: d.Invoice.Period, Total: "1100", Scale: 2, Lines: []correctionDocLine{{Amount: "684.5"}, {Amount: "246.75"}, {Amount: "68.75"}, {Amount: "100", Tax: true}}}
	}
	entry := &correctionEntry{state: correctionStateRequested, approved: start, requested: start, request: correctionRecord{Workspace: g.Workspace, Kind: correctionKindReissue, Original: record(old), Replacement: record(next)}}
	sp := &correctionSpace{docs: map[string]*correctionDocState{old.Draft: {replacedIn: "request", replacedBy: next.Draft}}, entries: map[string]*correctionEntry{"request": entry}}
	s := &Server{corrections: &correctionHost{spaces: map[string]*correctionSpace{g.Workspace: sp}}}
	check := func(count int) {
		t.Helper()
		result, ok := s.selectPortalGrant([]portalGrant{g}, g.Workspace, g.User, 1, start)
		if !ok || len(result.Documents) != count {
			t.Fatal("release", ok, len(result.Documents), count)
		}
		if len(s.portalResolutions(result)) != count-1 {
			t.Fatal("resolution")
		}
	}
	check(1)
	entry.state = correctionStateApplied
	check(2)
	check(2)
	s.hold = &trustHold{}
	check(1)
	s.hold = nil
	for _, value := range []*string{&entry.request.Workspace, &entry.request.Original.Customer, &entry.request.Replacement.DraftDigest, &entry.request.Replacement.Lines[1].Amount, &entry.request.Replacement.Lines[3].Amount, &entry.request.Replacement.Period, &entry.request.Replacement.Currency, &entry.request.Replacement.Total} {
		before := *value
		*value = "other"
		check(1)
		*value = before
	}
	entry.state = correctionStateWithdrawn
	check(1)
}

func TestPortalReissueCase(t *testing.T) {
	id, _ := normalizedDigest([]string{"document", "uuid"})
	ref := "case-" + id[:32]
	link := map[string]portalResolution{"invoice": {ref, "new", start}}
	row := portalCaseRow{portalCaseTarget: portalCaseTarget{Number: "invoice", Document: "document"}, Kind: "dispute", ID: "uuid", Reply: "correction_review"}
	book := portalCaseBook{events: map[string]portalCaseEvent{id: {At: start}}}
	book.rows = []portalCaseRow{row}
	if book.resolveReissues(map[string]portalResolution{"document": link["invoice"]}, true, portalCaseCommand{Document: "document", ID: "uuid", Reply: "reviewed"}) {
		t.Fatal("conflicting reply")
	}
	book.rows = []portalCaseRow{row, row, row, row}
	book.rows[1].ID = "another"
	book.rows[2].Kind = "inquiry"
	book.rows[3].Reply = "reviewed"
	book.resolveReissues(map[string]portalResolution{"document": link["invoice"]}, false, portalCaseCommand{})
	if book.rows[0].Reply != "reissued" || book.rows[0].Reissued != "new" || book.rows[0].Reference != "" {
		t.Fatal("completion")
	}
	for _, r := range book.rows[1:] {
		if r.Reply == "reissued" {
			t.Fatal("unrelated")
		}
	}
	book.rows = []portalCaseRow{row}
	book.events[id] = portalCaseEvent{At: start.Add(time.Minute)}
	book.resolveReissues(map[string]portalResolution{"document": link["invoice"]}, true, portalCaseCommand{})
	if book.rows[0].Reply == "reissued" || book.rows[0].Reference != ref {
		t.Fatal("late case")
	}
}

func TestPortalReissueStartup(t *testing.T) {
	cfg := Config{Data: t.TempDir() + "/data", Seed: SeedSample, DemoGrants: true, PortalPublication: sampleReissues, Passwords: fastPasswords(), ServiceCatalog: testServiceCatalog()}
	for _, change := range []func(*Config){
		func(c *Config) { c.Seed = SeedNone; c.DemoGrants = false },
		func(c *Config) { c.DemoGrants = false },
		func(c *Config) { c.ReplayPath = "other" },
		func(c *Config) { c.PortalPublication = "other.json" },
	} {
		bad := cfg
		change(&bad)
		if _, err := New(bad); err != ErrConfig {
			t.Fatal("startup boundary", err)
		}
	}
	s, err := New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if s.publicationPath() != filepath.Join(cfg.Data, "sample-reissues.json") {
		t.Fatal("wrong file")
	}
	s.manual = true
	if err := s.Start(); err != nil {
		t.Fatal(err)
	}
	for _, a := range s.demo {
		if a.Login == MemberLogin {
			return
		}
	}
	t.Fatal("missing demo member")
}

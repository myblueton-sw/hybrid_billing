package server

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/myblueton-sw/hybrid_billing/modules/appendjournal"
	"github.com/myblueton-sw/hybrid_billing/modules/claims"
	"github.com/myblueton-sw/hybrid_billing/modules/gate"
)

var (
	claimsAuthor   = claimsActor{ID: SampleAdmin, Kind: claimsHuman, Client: ConsoleClient}
	claimsApprover = claimsActor{ID: SampleAdmin2, Kind: claimsHuman, Client: ConsoleClient}
	claimsThird    = claimsActor{ID: SampleAdmin3, Kind: claimsHuman, Client: ConsoleClient}
	requestIDs     = regexp.MustCompile(`"request_id":"[^"]*"`)
)

func claimsEntries(t testing.TB, dir string) []appendjournal.Entry {
	t.Helper()
	journal, entries, err := appendjournal.Open(appendjournal.Options{Dir: filepath.Join(dir, claimsJournalDir), Name: claimsJournalName, MaxBytes: 1 << 34})
	if err != nil {
		t.Fatal(err)
	}
	defer journal.Close()
	return entries
}

func copyClaimsEntries(t testing.TB, dir string, entries []appendjournal.Entry) {
	t.Helper()
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	journal, _, err := appendjournal.Open(appendjournal.Options{Dir: filepath.Join(dir, claimsJournalDir), Name: claimsJournalName, MaxBytes: 1 << 34})
	if err != nil {
		t.Fatal(err)
	}
	defer journal.Close()
	for _, entry := range entries {
		if err := journal.AppendPlain(entry.Kind, entry.Body); err != nil {
			t.Fatal(err)
		}
	}
}

func claimsComp(id, kind string, billable bool, route string, instances ...string) claims.Component {
	c := claims.Component{ID: id, Kind: kind, Billable: billable, Route: route, Instances: instances}
	if route == claims.RouteExternal {
		c.Reference = "erp-order-1"
	}
	return c
}

func claimsRevision() claims.Revision {
	return claims.Revision{From: "2026-01-01", To: "2027-01-01", Path: claims.PathResale, Components: []claims.Component{
		claimsComp("usage", claims.KindCSPUsage, true, claims.RoutePlatform, "main"),
		claimsComp("fee", claims.KindMSPService, true, claims.RoutePlatform, "fee-1", "fee-2", "fee-1.rule"),
		claimsComp("ext", claims.KindMSPService, true, claims.RouteExternal, "x-1"),
		claimsComp("open", claims.KindMSPService, true, claims.RouteUnknown, "o-1"),
	}}
}

func claimsMonthly(id, instance, from, to, amount string) claims.Application {
	return claims.Application{ID: id, Scope: claims.Scope{Contract: "c1", Component: "fee", Instance: instance}, Start: from, End: to, Mode: claims.ModeInterval,
		Quantity: "1", Amount: amount, Currency: "USD", Calculation: "calc-1", Lifetime: 3600}
}

func claimsUsage(id, quantity, amount string) claims.Application {
	return claims.Application{ID: id, Scope: claims.Scope{Contract: "c1", Component: "usage", Instance: "main"}, Start: "2026-03-01", End: "2026-04-01", Mode: claims.ModeSource,
		Source: "line-1", CapQuantity: "100", CapAmount: "50", Quantity: quantity, Amount: amount, Currency: "USD", Calculation: "calc-1", Lifetime: 3600}
}

func claimsDo(t testing.TB, f world, who claimsActor, right gate.Action, call func(*claims.Registry) error) {
	t.Helper()
	if err := f.s.claimsWrite(SampleWorkspace, who, right, "sample reason", call); err != nil {
		t.Fatal(err)
	}
}

func claimsEveryKind(t testing.TB, f world) {
	t.Helper()
	ws := SampleWorkspace
	step := func() { f.advance(7 * time.Minute) }
	rev := claimsRevision()
	rev.Components[1].Rules = []claims.RuleBinding{{Rule: "r-flat", Instance: "fee-1.rule"}}
	claimsDo(t, f, claimsAuthor, gate.AuthorClaimRoutes, func(r *claims.Registry) error {
		_, err := r.RecordEligibility(ws, "c1", 1, rev, SampleAdmin)
		return err
	})
	step()
	claimsDo(t, f, claimsApprover, gate.ApproveClaimChanges, func(r *claims.Registry) error {
		_, err := r.ApproveEligibility(ws, "c1", 1, SampleAdmin2)
		return err
	})
	step()
	pin := claimsMonthly("a-pin", "fee-1", "2026-03-01", "2026-04-01", "100")
	pin.Pinned, pin.Lifetime = true, 0
	rule := claims.Application{ID: "a-rule", Scope: claims.Scope{Contract: "c1", Component: "fee", Instance: "fee-1.rule"}, Start: "2026-03-01", End: "2026-04-01",
		Mode: claims.ModeInterval, Quantity: "1", Amount: "5", Currency: "USD", Calculation: "calc-1", Credit: true, Pinned: true}
	printed := claimsUsage("u-1", "10", "5")
	printed.Fingerprint = strings.Repeat("a", 64)
	replacement := claimsMonthly("a-may2", "fee-2", "2026-05-01", "2026-06-01", "41")
	replacement.Replaces = "a-may"
	claimsDo(t, f, claimsAuthor, gate.OperateClaims, func(r *claims.Registry) error {
		if _, refusal, err := r.ReserveBatch(ws, []claims.Application{pin, rule}, SampleAdmin); err != nil || refusal.Reason != "" {
			return errors.Join(err, errors.New(refusal.Reason))
		}
		for _, a := range []claims.Application{printed, claimsMonthly("a-may", "fee-2", "2026-05-01", "2026-06-01", "40"), replacement, claimsMonthly("a-jun", "fee-2", "2026-06-01", "2026-07-01", "40")} {
			if d, err := r.Reserve(ws, a, SampleAdmin); err != nil || d.Reason != "" {
				return errors.Join(err, errors.New(a.ID+" "+d.Reason))
			}
		}
		return nil
	})
	step()
	claimsDo(t, f, claimsAuthor, gate.OperateClaims, func(r *claims.Registry) error {
		if _, err := r.Release(ws, "a-jun", SampleAdmin); err != nil {
			return err
		}
		if _, _, err := r.Confirm(ws, []string{"u-1", "a-may2"}, SampleAdmin); err != nil {
			return err
		}
		_, _, err := r.ConfirmPinned(ws, []string{"a-pin", "a-rule"}, SampleAdmin)
		return err
	})
	step()
	claimsDo(t, f, claimsAuthor, gate.OperateClaims, func(r *claims.Registry) error {
		if _, err := r.Reserve(ws, claimsUsage("u-2", "3", "1"), SampleAdmin); err != nil {
			return err
		}
		if _, _, err := r.Confirm(ws, []string{"u-2"}, SampleAdmin); err != nil {
			return err
		}
		_, err := r.Reverse(ws, claims.Reversal{ID: "rv-1", Application: "u-1", Quantity: "4", Amount: "2"}, SampleAdmin)
		return err
	})
	claimsDo(t, f, claimsApprover, gate.ApproveClaimChanges, func(r *claims.Registry) error {
		_, err := r.ApproveReversal(ws, "rv-1", SampleAdmin2)
		return err
	})
	claimsDo(t, f, claimsAuthor, gate.OperateClaims, func(r *claims.Registry) error {
		if _, err := r.Reverse(ws, claims.Reversal{ID: "rv-2", Application: "u-1", Quantity: "1", Amount: "1"}, SampleAdmin); err != nil {
			return err
		}
		_, err := r.CancelReversal(ws, "rv-2", SampleAdmin)
		return err
	})
	step()
	order := claims.Application{ID: "x-q1", Scope: claims.Scope{Contract: "c1", Component: "ext", Instance: "x-1"}, Start: "2026-01-01", End: "2026-04-01", Mode: claims.ModeInterval,
		Quantity: "1", Amount: "300", Currency: "USD", Calculation: "calc-1"}
	claimsDo(t, f, claimsAuthor, gate.AuthorClaimRoutes, func(r *claims.Registry) error {
		_, err := r.RecordExternal(ws, order, "erp-order-1", claims.Term{Start: "2026-01-01", End: "2026-07-01"}, SampleAdmin)
		return err
	})
	claimsDo(t, f, claimsApprover, gate.ApproveClaimChanges, func(r *claims.Registry) error {
		_, err := r.ApproveExternal(ws, "x-q1", SampleAdmin2)
		return err
	})
	opened := order
	opened.ID, opened.Start, opened.End, opened.Amount, opened.Pinned = "x-apr", "2026-04-01", "2026-05-01", "100", true
	held := claims.Application{ID: "h-1", Scope: claims.Scope{Contract: "c1", Component: "open", Instance: "o-1"}, Start: "2026-03-01", End: "2026-04-01", Mode: claims.ModeInterval,
		Quantity: "1", Amount: "1", Currency: "USD", Calculation: "calc-1", Lifetime: 60}
	claimsDo(t, f, claimsAuthor, gate.OperateClaims, func(r *claims.Registry) error {
		if _, err := r.Reserve(ws, opened, SampleAdmin); err != nil {
			return err
		}
		_, err := r.Check(ws, []claims.Application{held}, SampleAdmin, true)
		return err
	})
	step()
	held.Calculation = "calc-2"
	claimsDo(t, f, claimsAuthor, gate.OperateClaims, func(r *claims.Registry) error {
		if _, err := r.Check(ws, []claims.Application{held}, SampleAdmin, true); err != nil {
			return err
		}
		if _, err := r.RecordConflict(ws, "cand-1", []string{"a-pin", "a-rule"}, "confirm_rejected", SampleAdmin); err != nil {
			return err
		}
		_, err := r.ResolveConflict(ws, "cand-1", SampleAdmin)
		return err
	})
	claimsDo(t, f, claimsApprover, gate.ApproveClaimChanges, func(r *claims.Registry) error {
		_, err := r.ApproveResolution(ws, "cand-1", SampleAdmin2)
		return err
	})
	step()
	claimsDo(t, f, claimsAuthor, gate.AuthorClaimRoutes, func(r *claims.Registry) error {
		_, err := r.DismissRestatement(ws, "line-1", "line-2", SampleAdmin)
		return err
	})
	claimsDo(t, f, claimsApprover, gate.ApproveClaimChanges, func(r *claims.Registry) error {
		_, err := r.ApproveDismissal(ws, "line-1", "line-2", SampleAdmin2)
		return err
	})
	claimsDo(t, f, claimsAuthor, gate.AuthorClaimRoutes, func(r *claims.Registry) error {
		if _, err := r.RecordEligibility(ws, "c1-withdrawn", 1, claimsRevision(), SampleAdmin); err != nil {
			return err
		}
		_, err := r.WithdrawEligibility(ws, "c1-withdrawn", 1, SampleAdmin)
		return err
	})
}

var claimsReadPathsUsed = []string{"/claims/contracts/c1", "/claims/applications/u-1", "/claims/applications/a-jun", "/claims/coverage?contract=c1&component=fee&instance=fee-2",
	"/claims/sources/line-1", "/claims/holds?contract=c1", "/claims/externals?contract=c1"}

func claimsSnapshot(t testing.TB, f world) map[string]string {
	t.Helper()
	reader := f.as(AdminLogin)
	out := map[string]string{}
	for _, path := range claimsReadPathsUsed {
		got := pricingGet(f, reader, path)
		if got.status != 200 {
			t.Fatalf("%s: %d %s", path, got.status, got.raw)
		}
		out[path] = requestIDs.ReplaceAllString(got.raw, "")
	}
	return out
}

func claimsWorld(t *testing.T) (world, map[string]string, []appendjournal.Entry) {
	t.Helper()
	f := setup(t, SeedSample).ready()
	claimsEveryKind(t, f)
	before := claimsSnapshot(t, f)
	f.s.Close()
	return f, before, claimsEntries(t, f.s.cfg.Data)
}

func TestClaimsJournalRestoresEveryRecordKind(t *testing.T) {
	f, before, entries := claimsWorld(t)
	var settings claimsJournalSettings
	if entries[0].Kind != recordClaimsSettings || json.Unmarshal(entries[0].Body, &settings) != nil || settings != DefaultAccessSettings().claimsJournalSettings() {
		t.Fatalf("first record %s %s", entries[0].Kind, entries[0].Body)
	}
	kinds := map[string]int{}
	for _, entry := range entries[1:] {
		op, err := decodeClaimsCommand(entry)
		if err != nil || entry.Kind != recordClaimsCommand {
			t.Fatalf("%s %v", entry.Body, err)
		}
		var stored claimsStoredEntry
		if err := json.Unmarshal(entry.Body, &stored); err != nil || stored.Reason != "sample reason" && stored.Reason != claimsSeedReason {
			t.Fatalf("%s", entry.Body)
		}
		if again, _ := json.Marshal(op); !bytes.Equal(again, stored.Op) {
			t.Fatalf("not stored as json.Marshal: %s", stored.Op)
		}
		kinds[op.Kind]++
	}
	if len(kinds) != len(claimsOpKinds) {
		t.Fatalf("kinds %v", kinds)
	}
	again := f.restart(nil)
	if after := claimsSnapshot(t, again); len(after) != len(before) {
		t.Fatal(after)
	} else {
		for path, body := range before {
			if after[path] != body {
				t.Errorf("%s changed after restart:\n%s\n%s", path, body, after[path])
			}
		}
	}
	claimsDo(t, again, claimsAuthor, gate.OperateClaims, func(r *claims.Registry) error {
		_, err := r.Reserve(SampleWorkspace, claimsMonthly("a-aug", "fee-2", "2026-08-01", "2026-09-01", "40"), SampleAdmin)
		return err
	})
	again.s.Close()
	if got := claimsEntries(t, f.s.cfg.Data); len(got) != len(entries)+1 || got[len(got)-1].Kind != recordClaimsCommand {
		t.Fatalf("an unchanged restart and one write appended %d records", len(got)-len(entries))
	}
}

func forgeClaims(t *testing.T, entries []appendjournal.Entry, index int, from, to string) []appendjournal.Entry {
	t.Helper()
	forged := append([]appendjournal.Entry{}, entries...)
	if !bytes.Contains(forged[index].Body, []byte(from)) {
		t.Fatalf("record %d has no %s: %s", index, from, forged[index].Body)
	}
	forged[index].Body = bytes.Replace(forged[index].Body, []byte(from), []byte(to), 1)
	return forged
}

func claimsIndex(t *testing.T, entries []appendjournal.Entry, kind string) int {
	t.Helper()
	for index, entry := range entries {
		if entry.Kind == recordClaimsCommand && bytes.Contains(entry.Body, []byte(`"kind":"`+kind+`"`)) && !bytes.Contains(entry.Body, []byte(claimsSeedReason)) {
			return index
		}
	}
	t.Fatalf("no %s record", kind)
	return 0
}

func TestADamagedClaimsJournalStopsTheStart(t *testing.T) {
	f, _, entries := claimsWorld(t)
	release := claimsIndex(t, entries, claims.OpRelease)
	approval := claimsIndex(t, entries, claims.OpEligibilityApproval)
	path := func(dir string) string { return filepath.Join(dir, claimsJournalDir, claimsJournalName+".jsonl") }
	cases := map[string]struct {
		damage func(t *testing.T, dir string)
		want   string
	}{
		"a changed byte breaks the hash chain": {func(t *testing.T, dir string) {
			copyClaimsEntries(t, dir, entries)
			data, err := os.ReadFile(path(dir))
			if err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(path(dir), bytes.Replace(data, []byte(`"sample reason"`), []byte(`"sample reasoN"`), 1), 0o600); err != nil {
				t.Fatal(err)
			}
		}, appendjournal.ErrCorrupt.Error()},
		"a removed middle record": {func(t *testing.T, dir string) {
			copyClaimsEntries(t, dir, append(append([]appendjournal.Entry{}, entries[:approval]...), entries[approval+1:]...))
		}, "does not replay"},
		"a command before the settings": {func(t *testing.T, dir string) {
			copyClaimsEntries(t, dir, entries[1:])
		}, "claims journal record 1: the first record is not the settings record"},
		"an unknown record kind": {func(t *testing.T, dir string) {
			copyClaimsEntries(t, dir, append(append([]appendjournal.Entry{}, entries...), appendjournal.Entry{Kind: "note", Body: []byte(`{}`)}))
		}, "an unknown record kind"},
		"an unknown settings member": {func(t *testing.T, dir string) {
			copyClaimsEntries(t, dir, forgeClaims(t, entries, 0, `{"profile":`, `{"extra":1,"profile":`))
		}, "unknown field"},
		"an unknown entry member": {func(t *testing.T, dir string) {
			copyClaimsEntries(t, dir, forgeClaims(t, entries, release, `{"actor":`, `{"extra":1,"actor":`))
		}, "unknown field"},
		"an unknown operation member": {func(t *testing.T, dir string) {
			copyClaimsEntries(t, dir, forgeClaims(t, entries, release, `"op":{"kind":`, `"op":{"extra":1,"kind":`))
		}, "an operation that does not decode strictly"},
		"an operation out of its canonical form": {func(t *testing.T, dir string) {
			copyClaimsEntries(t, dir, forgeClaims(t, entries, release, `"op":{"kind":"release",`, `"op":{"kind":"release","number":0,`))
		}, "an operation that is not in its canonical form"},
		"an unknown operation kind": {func(t *testing.T, dir string) {
			copyClaimsEntries(t, dir, forgeClaims(t, entries, release, `"kind":"release"`, `"kind":"expire"`))
		}, "an unknown operation kind"},
		"a command actor that differs from its operation": {func(t *testing.T, dir string) {
			copyClaimsEntries(t, dir, forgeClaims(t, entries, release, `{"actor":"`+SampleAdmin+`"`, `{"actor":"`+SampleAdmin2+`"`))
		}, "a command whose actor differs from its operation"},
		"a command without an actor": {func(t *testing.T, dir string) {
			copyClaimsEntries(t, dir, forgeClaims(t, entries, release, `{"actor":"`+SampleAdmin+`"`, `{"actor":""`))
		}, "a command whose actor differs from its operation"},
		"a forged approval by the author": {func(t *testing.T, dir string) {
			forged := forgeClaims(t, entries, approval, `{"actor":"`+SampleAdmin2+`"`, `{"actor":"`+SampleAdmin+`"`)
			copyClaimsEntries(t, dir, forgeClaims(t, forged, approval, `"actor":"`+SampleAdmin2+`"`, `"actor":"`+SampleAdmin+`"`))
		}, "does not replay"},
		"another decimal profile": {func(t *testing.T, dir string) {
			copyClaimsEntries(t, dir, forgeClaims(t, entries, 0, `"profile":"synthetic-charge@1"`, `"profile":"synthetic-charge@2"`))
		}, "a profile change needs a versioned migration"},
	}
	for name, c := range cases {
		dir := t.TempDir() + "/data"
		c.damage(t, dir)
		_, err := f.restartWith(func(cfg *Config) { cfg.Data = dir })
		if !errors.Is(err, ErrConfig) || !strings.Contains(err.Error(), "claims journal") || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: %v", name, err)
		}
	}
	dir := t.TempDir() + "/data"
	copyClaimsEntries(t, dir, entries)
	file, err := os.OpenFile(path(dir), os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := file.WriteString(`{"seq":`); err != nil {
		t.Fatal(err)
	}
	file.Close()
	torn, err := f.restartWith(func(cfg *Config) { cfg.Data = dir })
	if err != nil || !torn.s.claimsUsable() {
		t.Fatalf("an unconfirmed torn final line: %v", err)
	}
	torn.s.Close()
}

func TestClaimsSettingsAreRecordedAndLimitsBelowTheJournalRefuseStart(t *testing.T) {
	f, _, entries := claimsWorld(t)
	changed := f.restart(func(c *Config) { c.Access.ClaimsReversals, c.Access.ClaimsJournalMiB = 5, 300 })
	changed.s.Close()
	got := claimsEntries(t, f.s.cfg.Data)
	want := `{"profile":"synthetic-charge@1","contracts":1000,"revisions":100,"components":100,"applications":100000,"sources":100000,"reversals":5,"batch":250,` +
		`"holds":10000,"dismissals":10000,"workspaces":1,"journal_mib":300,"journal_reserve_mib":8}`
	if len(got) != len(entries)+1 || got[len(got)-1].Kind != recordClaimsSettings || string(got[len(got)-1].Body) != want {
		t.Fatalf("settings change %s", got[len(got)-1].Body)
	}
	for name, change := range map[string]func(*Config){
		"reversals":    func(c *Config) { c.Access.ClaimsReversals = 1 },
		"batch":        func(c *Config) { c.Access.ClaimsBatch = 1 },
		"applications": func(c *Config) { c.Access.ClaimsApplications = 5 },
		"holds":        func(c *Config) { c.Access.ClaimsHolds = 1 },
	} {
		_, err := f.restartWith(change)
		if !errors.Is(err, ErrConfig) || !strings.Contains(err.Error(), "claims journal") || !strings.Contains(err.Error(), "lowering a limit below what is stored refuses start") {
			t.Errorf("%s: %v", name, err)
		}
	}
	many := make([]appendjournal.Entry, 0, claimsSettingsLimit+1)
	many = append(many, entries[0])
	for range claimsSettingsLimit - 1 {
		many = append(many, appendjournal.Entry{Kind: recordClaimsSettings, Body: forgeClaims(t, entries, 0, `"reversals":10`, `"reversals":9`)[0].Body})
	}
	dir := t.TempDir() + "/data"
	copyClaimsEntries(t, dir, many)
	if _, err := f.restartWith(func(cfg *Config) { cfg.Data = dir }); !errors.Is(err, ErrConfig) || !strings.Contains(err.Error(), "settings records") {
		t.Fatalf("settings records: %v", err)
	}
}

func TestClaimsWritesNeedARightAndAUsableJournal(t *testing.T) {
	f := setup(t, SeedSample).ready().restart(func(c *Config) { c.Access.ClaimsWorkspaces = 2 })
	ws := SampleWorkspace
	record := func(r *claims.Registry) error {
		_, err := r.RecordEligibility(ws, "c1", 1, claimsRevision(), SampleAdmin)
		return err
	}
	for name, c := range map[string]struct {
		workspace string
		who       claimsActor
		right     gate.Action
	}{
		"a third administrator":      {ws, claimsThird, gate.AuthorClaimRoutes},
		"the member":                 {ws, claimsActor{ID: SampleMember, Kind: claimsHuman, Client: ConsoleClient}, gate.AuthorClaimRoutes},
		"an assistant":               {ws, claimsActor{ID: SampleAdmin, Kind: actorAssistant, Client: ConsoleClient}, gate.AuthorClaimRoutes},
		"an API client":              {ws, claimsActor{ID: SampleAdmin, Kind: claimsHuman, Client: "reporting-app"}, gate.AuthorClaimRoutes},
		"no actor":                   {ws, claimsActor{Kind: claimsHuman, Client: ConsoleClient}, gate.AuthorClaimRoutes},
		"the view right":             {ws, claimsAuthor, gate.ViewClaims},
		"another workspace":          {"other-workspace", claimsAuthor, gate.AuthorClaimRoutes},
		"a right outside the claims": {ws, claimsAuthor, gate.TrustPropose},
	} {
		if err := f.s.claimsWrite(c.workspace, c.who, c.right, "", record); !errors.Is(err, errClaimsDenied) {
			t.Errorf("%s: %v", name, err)
		}
	}
	for _, right := range gate.ClaimRights() {
		if !f.s.claimsAllowed(ws, claimsAuthor, right) || !f.s.claimsAllowed(ws, claimsApprover, right) || f.s.claimsAllowed(ws, claimsThird, right) {
			t.Errorf("%s is not seeded for the first two administrators only", right)
		}
	}
	h := f.s.claims
	if _, err := h.registry.RecordEligibility(ws, "c1", 1, claimsRevision(), SampleAdmin); !errors.Is(err, claims.ErrNotRecorded) || !errors.Is(err, errClaimsUnattributed) || !f.s.claimsUsable() {
		t.Fatalf("an unattributed write: %v", err)
	}
	if err := f.s.claimsWrite(ws, claimsAuthor, gate.AuthorClaimRoutes, "", func(r *claims.Registry) error {
		_, err := r.RecordEligibility(ws, "c1", 1, claimsRevision(), SampleAdmin2)
		return err
	}); !errors.Is(err, claims.ErrNotRecorded) || !errors.Is(err, errClaimsUnattributed) {
		t.Fatalf("a write under another actor: %v", err)
	}
	if err := f.s.claimsWrite(ws, claimsAuthor, gate.AuthorClaimRoutes, "", func(r *claims.Registry) error {
		_, err := r.RecordEligibility("other-workspace", "c1", 1, claimsRevision(), SampleAdmin)
		return err
	}); !errors.Is(err, claims.ErrNotRecorded) || !errors.Is(err, errClaimsUnattributed) {
		t.Fatalf("a write outside the authorized workspace: %v", err)
	}
	size := h.journal.Size()
	claimsDo(t, f, claimsAuthor, gate.AuthorClaimRoutes, record)
	if h.journal.Size() == size {
		t.Fatal("the write was not recorded")
	}
	if err := f.s.claimsWrite(ws, claimsAuthor, gate.AuthorClaimRoutes, "", func(r *claims.Registry) error {
		h.workspace = "other-workspace"
		_, err := r.RecordEligibility("other-workspace", "c1", 1, claimsRevision(), SampleAdmin)
		return err
	}); err != nil {
		t.Fatalf("a second workspace within claims_workspaces: %v", err)
	}
	if err := f.s.claimsWrite(ws, claimsAuthor, gate.AuthorClaimRoutes, "", func(r *claims.Registry) error {
		h.workspace = "third-workspace"
		_, err := r.RecordEligibility("third-workspace", "c1", 1, claimsRevision(), SampleAdmin)
		return err
	}); !errors.Is(err, claims.ErrLimit) {
		t.Fatalf("a third workspace beyond claims_workspaces: %v", err)
	}
	second := func(r *claims.Registry) error {
		_, err := r.RecordEligibility(ws, "c2", 1, claimsRevision(), SampleAdmin)
		return err
	}
	f.s.fault = func(at string) bool { return at == "claims-append" }
	if err := f.s.claimsWrite(ws, claimsAuthor, gate.AuthorClaimRoutes, "", second); !errors.Is(err, claims.ErrJournal) || f.s.claimsUsable() || !h.registry.Failed() {
		t.Fatalf("a failed append: %v", err)
	}
	f.s.fault = nil
	if err := f.s.claimsWrite(ws, claimsAuthor, gate.AuthorClaimRoutes, "", second); !errors.Is(err, claims.ErrJournal) {
		t.Fatalf("a write after the failure: %v", err)
	}
	if err := h.Record(claims.Op{Kind: claims.OpRelease, Actor: SampleAdmin}); !errors.Is(err, errClaimsJournalFailed) {
		t.Fatalf("a record after the failure: %v", err)
	}
	f.code(t, "a read after the failure", pricingGet(f, f.as(AdminLogin), "/claims/holds?contract=c1"), 503, "dependency_unavailable")
	again := f.restart(nil)
	if !again.s.claimsUsable() {
		t.Fatal("the restart does not restore")
	}
	if got := pricingGet(again, again.as(AdminLogin), "/claims/contracts/c2"); got.status != 200 {
		t.Fatalf("the appended record does not restore: %s", got.raw)
	}
}

func TestAFailedClaimsAppendAndAMissingHostRefuseWrites(t *testing.T) {
	f := setup(t, SeedSample).ready()
	ws := SampleWorkspace
	record := func(r *claims.Registry) error {
		_, err := r.RecordEligibility(ws, "c1", 1, claimsRevision(), SampleAdmin)
		return err
	}
	h := f.s.claims
	f.must(h.journal.Close())
	if err := f.s.claimsWrite(ws, claimsAuthor, gate.AuthorClaimRoutes, "", record); !errors.Is(err, claims.ErrJournal) || errors.Is(err, claims.ErrNotRecorded) ||
		!h.failed.Load() || !h.registry.Failed() || f.s.claimsUsable() {
		t.Fatalf("a failed append: %v", err)
	}
	f.s.claims = nil
	if err := f.s.claimsWrite(ws, claimsAuthor, gate.AuthorClaimRoutes, "", record); !errors.Is(err, claims.ErrJournal) || f.s.claimsUsable() {
		t.Fatalf("no host: %v", err)
	}
}

func claimsWide(contract string, components int) claims.Revision {
	rev := claims.Revision{From: "2026-01-01", To: "2027-01-01", Path: claims.PathResale}
	for c := range components {
		instances := make([]string, 1000)
		for i := range instances {
			instances[i] = strings.Repeat("i", 120) + "-" + contract[len(contract)-1:] + string(rune('a'+c)) + "-" + strings.Repeat("0", 3-len(strconv.Itoa(i))) + strconv.Itoa(i)
		}
		rev.Components = append(rev.Components, claimsComp(string(rune('a'+c))+"-comp", claims.KindMSPService, true, claims.RoutePlatform, instances...))
	}
	return rev
}

func TestClaimsRecordBoundAndReserve(t *testing.T) {
	f := setup(t, SeedSample)
	f.s.cfg.Access.ClaimsJournalMiB, f.s.cfg.Access.ClaimsJournalReserveMiB, f.s.cfg.Access.ClaimsHolds = 4, 1, 50
	f = f.ready()
	ws := SampleWorkspace
	h := f.s.claims
	size := h.journal.Size()
	err := f.s.claimsWrite(ws, claimsAuthor, gate.AuthorClaimRoutes, "", func(r *claims.Registry) error {
		_, err := r.RecordEligibility(ws, "big-1", 1, claimsWide("big-1", 9), SampleAdmin)
		return err
	})
	if !errors.Is(err, claims.ErrNotRecorded) || !errors.Is(err, errClaimsTooLarge) || h.journal.Size() != size || !f.s.claimsUsable() {
		t.Fatalf("an over-maximum record: %v", err)
	}
	claimsDo(t, f, claimsAuthor, gate.AuthorClaimRoutes, func(r *claims.Registry) error {
		_, err := r.RecordEligibility(ws, "c1", 1, claimsRevision(), SampleAdmin)
		return err
	})
	claimsDo(t, f, claimsApprover, gate.ApproveClaimChanges, func(r *claims.Registry) error {
		_, err := r.ApproveEligibility(ws, "c1", 1, SampleAdmin2)
		return err
	})
	claimsDo(t, f, claimsAuthor, gate.OperateClaims, func(r *claims.Registry) error {
		for _, id := range []string{"a-1", "a-2"} {
			from := map[string]string{"a-1": "2026-05-01", "a-2": "2026-06-01"}[id]
			to := map[string]string{"a-1": "2026-06-01", "a-2": "2026-07-01"}[id]
			if _, err := r.Reserve(ws, claimsMonthly(id, "fee-2", from, to, "40"), SampleAdmin); err != nil {
				return err
			}
		}
		pinned := claimsMonthly("a-3", "fee-1", "2026-05-01", "2026-06-01", "40")
		pinned.Pinned, pinned.Lifetime = true, 0
		_, err := r.Reserve(ws, pinned, SampleAdmin)
		return err
	})
	refused := false
	for n := 1; n <= 6 && !refused; n++ {
		contract := "big-" + strconv.Itoa(n)
		err := f.s.claimsWrite(ws, claimsAuthor, gate.AuthorClaimRoutes, "", func(r *claims.Registry) error {
			_, err := r.RecordEligibility(ws, contract, 1, claimsWide(contract, 6), SampleAdmin)
			return err
		})
		switch {
		case errors.Is(err, errClaimsReserve) && errors.Is(err, claims.ErrNotRecorded):
			refused = true
		case err != nil:
			t.Fatal(err)
		}
	}
	if !refused || !f.s.claimsUsable() || h.bound != 4*mib || h.reserve != mib || h.journal.Size()+claimsLineOverhead > 3*mib {
		t.Fatalf("ordinary records did not stop at the reserve: %d of %d", h.journal.Size(), h.bound)
	}
	h.reserve = h.bound - h.journal.Size() - claimsLineOverhead
	if err := f.s.claimsWrite(ws, claimsAuthor, gate.AuthorClaimRoutes, "", func(r *claims.Registry) error {
		_, err := r.RecordEligibility(ws, "c2", 1, claimsRevision(), SampleAdmin)
		return err
	}); !errors.Is(err, errClaimsReserve) || !f.s.claimsUsable() {
		t.Fatalf("a small revision inside the reserve: %v", err)
	}
	for name, confirm := range map[string]func(*claims.Registry) error{
		"a confirmation": func(r *claims.Registry) error {
			_, _, err := r.Confirm(ws, []string{"a-2"}, SampleAdmin)
			return err
		},
		"a pinned confirmation": func(r *claims.Registry) error {
			_, _, err := r.ConfirmPinned(ws, []string{"a-3"}, SampleAdmin)
			return err
		},
	} {
		if err := f.s.claimsWrite(ws, claimsAuthor, gate.OperateClaims, "", confirm); !errors.Is(err, claims.ErrNotRecorded) || !errors.Is(err, errClaimsReserve) || !f.s.claimsUsable() {
			t.Fatalf("%s inside the reserve: %v", name, err)
		}
	}
	claimsDo(t, f, claimsAuthor, gate.OperateClaims, func(r *claims.Registry) error {
		_, err := r.Release(ws, "a-1", SampleAdmin)
		return err
	})
	again := f.restart(nil)
	if got := pricingGet(again, again.as(AdminLogin), "/claims/applications/a-1"); got.status != 200 || got.body["application"].(map[string]any)["state"] != claims.StateReleased {
		t.Fatalf("the release in the reserve: %s", got.raw)
	}
	if got := pricingGet(again, again.as(AdminLogin), "/claims/applications/a-2"); got.status != 200 || got.body["application"].(map[string]any)["state"] != claims.StateReserved {
		t.Fatalf("the refused confirmation: %s", got.raw)
	}
}

func claimsLongest(prefix string) string { return prefix + strings.Repeat("z", 128-len(prefix)) }

func TestTheLargestClaimsRecordsArePinnedAndFit(t *testing.T) {
	number := strings.Repeat("9", 64)
	app := func(index int) claims.Application {
		return claims.Application{ID: claimsLongest("app-" + strconv.Itoa(index) + "-"), Scope: claims.Scope{Contract: claimsLongest("c"), Component: claimsLongest("p"), Instance: claimsLongest("i")},
			Start: "2026-01-01", End: "2026-02-01", Mode: claims.ModeInterval, Source: claimsLongest("s"), CapQuantity: number, CapAmount: number, Quantity: number, Amount: number,
			Currency: "USD", Calculation: claimsLongest("k"), Replaces: claimsLongest("r"), CorrectsKind: claims.CorrectsApplication, Corrects: claimsLongest("o"), Lifetime: 86400,
			Credit: true, Pinned: true, Origin: claims.OriginExternal, Reference: claimsLongest("e"), Fingerprint: strings.Repeat("f", 64), Term: claims.Term{Start: "2026-01-01", End: "2026-02-01"}}
	}
	apps, ids := []claims.Application{}, []string{}
	for index := range claimsBatchMax {
		apps = append(apps, app(index))
		ids = append(ids, app(index).ID)
	}
	at := time.Date(2026, 12, 31, 23, 59, 59, 999999999, time.UTC)
	base := claims.Op{At: at, Workspace: claimsLongest("w"), Actor: claimsLongest("a")}
	reason := strings.Repeat("<", 2000)
	sizes := map[string]int{}
	for kind, op := range map[string]claims.Op{
		claims.OpBatch:          {Kind: claims.OpBatch, Applications: apps},
		claims.OpConfirm:        {Kind: claims.OpConfirm, IDs: ids},
		claims.OpConflict:       {Kind: claims.OpConflict, Candidate: claimsLongest("d"), IDs: ids, Reason: claimsLongest("q")},
		claims.OpRelease:        {Kind: claims.OpRelease, ID: claimsLongest("a")},
		claims.OpReversal:       {Kind: claims.OpReversal, Reversal: &claims.Reversal{ID: claimsLongest("v"), Application: claimsLongest("a"), Quantity: number, Amount: number}},
		claims.OpExternal:       {Kind: claims.OpExternal, Application: &apps[0], Reference: claimsLongest("e"), Term: &claims.Term{Start: "2026-01-01", End: "2026-02-01"}},
		claims.OpDismissal:      {Kind: claims.OpDismissal, Source: claimsLongest("s"), Other: claimsLongest("t")},
		claims.OpReversalCancel: {Kind: claims.OpReversalCancel, ID: claimsLongest("v")},
	} {
		op.At, op.Workspace, op.Actor = base.At, base.Workspace, base.Actor
		data, err := encodeClaimsEntry(op.Actor, reason, op)
		if err != nil {
			t.Fatal(err)
		}
		sizes[kind] = len(data)
	}
	want := map[string]int{claims.OpBatch: 488261, claims.OpConfirm: 45254, claims.OpConflict: 45538, claims.OpDismissal: 12777, claims.OpExternal: 14606,
		claims.OpRelease: 12632, claims.OpReversal: 12945, claims.OpReversalCancel: claimsReserveRecord}
	for kind, size := range want {
		if sizes[kind] != size || size+claimsLineOverhead > appendjournal.MaxLine || size > claimsRecordMax {
			t.Errorf("%s: %d bytes, pinned %d", kind, sizes[kind], size)
		}
	}
	reserved := 0
	for kind := range claimsReserveKinds {
		reserved = max(reserved, sizes[kind])
	}
	if len(sizes) != len(want) || claimsRecordMax+claimsLineOverhead != appendjournal.MaxLine || reserved != claimsReserveRecord {
		t.Fatalf("sizes %v", sizes)
	}
}

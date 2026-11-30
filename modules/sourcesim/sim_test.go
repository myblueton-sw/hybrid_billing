package sourcesim

import (
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"testing"
	"testing/fstest"
	"time"

	"github.com/myblueton-sw/hybrid_billing/modules/connectors"
	"github.com/myblueton-sw/hybrid_billing/modules/sourceenvelope"
	"github.com/myblueton-sw/hybrid_billing/packages/primitives/decimal"
)

var (
	start     = time.Date(2026, 11, 30, 9, 0, 0, 0, time.UTC)
	september = time.Date(2026, 9, 1, 0, 0, 0, 0, time.UTC)
	october   = time.Date(2026, 10, 1, 0, 0, 0, 0, time.UTC)
	november  = time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC)
	day       = 24 * time.Hour
)

func target(scope string, operation connectors.Operation, from, to time.Time) connectors.Target {
	return connectors.Target{Workspace: "w1", Connection: "conn-sim", Provider: Provider, SourceAccount: Account, ScopeID: scope, Operation: operation,
		Kind: connectors.ProviderOriginal, PeriodStart: from, PeriodEnd: to}
}

func simulator(t *testing.T, plan FaultPlan) *Simulator {
	t.Helper()
	made, err := New(plan)
	if err != nil {
		t.Fatal(err)
	}
	return made
}

func refusedWith(t *testing.T, name string, err error, reason string) {
	t.Helper()
	var got connectors.Refusal
	if !errors.As(err, &got) || got != (connectors.Refusal{Reason: reason, Answer: connectors.AnswerUnsupported, Alternative: Alternative}) {
		t.Errorf("%s: %v; want %s", name, err, reason)
	}
}

func store(t *testing.T) *sourceenvelope.Store {
	t.Helper()
	profile, err := decimal.NewProfile(decimal.ProfileSpec{ID: "envelope", Revision: "1", InputIntegerDigits: 18, InputScale: 9, ResultIntegerDigits: 18, ResultScale: 9, IntermediateDigits: 40})
	if err != nil {
		t.Fatal(err)
	}
	made, err := sourceenvelope.NewStore(sourceenvelope.Config{Profile: profile, Now: func() time.Time { return start }}, sourceenvelope.Limits{Workspaces: 2, Sources: 2, Envelopes: 1000, Corrections: 10})
	if err != nil {
		t.Fatal(err)
	}
	return made
}

func TestTheFixtureDigestIsTheEmbeddedContent(t *testing.T) {
	paths := []string{}
	fs.WalkDir(embedded, "fixtures", func(path string, entry fs.DirEntry, err error) error {
		if err == nil && !entry.IsDir() {
			paths = append(paths, path)
		}
		return err
	})
	sort.Strings(paths)
	hash := sha256.New()
	for _, path := range paths {
		data, _ := fs.ReadFile(embedded, path)
		disk, err := os.ReadFile(filepath.FromSlash(path))
		if err != nil || string(disk) != string(data) {
			t.Errorf("%s differs from the file on disk: %v", path, err)
		}
		for _, value := range [][]byte{[]byte(path), data} {
			var size [8]byte
			binary.BigEndian.PutUint64(size[:], uint64(len(value)))
			hash.Write(size[:])
			hash.Write(value)
		}
	}
	if got, want := Fixture(), hex.EncodeToString(hash.Sum(nil)); got != want || len(got) != 64 || len(paths) != 18 {
		t.Errorf("the digest %s; want %s over %d files", got, want, len(paths))
	}
	evidence := Evidence(start, 90*day)
	if evidence != (connectors.Evidence{Level: connectors.LevelSimulated, Reference: Fixture(), Verifier: connectors.SimulatorVerifier, ProductVersion: Version, CheckedAt: start, ValidUntil: start.Add(90 * day)}) {
		t.Errorf("the evidence does not state that it is synthetic: %+v", evidence)
	}
	for _, stated := range Capabilities(start, 90*day) {
		if stated.State != connectors.Simulated || stated.Provider != Provider || stated.Evidence != evidence || stated.Condition != Condition() {
			t.Errorf("a capability that claims more than simulation: %+v", stated)
		}
	}
}

func TestTheFixtureIsChecked(t *testing.T) {
	original := fstest.MapFS{}
	fs.WalkDir(embedded, "fixtures", func(path string, entry fs.DirEntry, err error) error {
		if err == nil && !entry.IsDir() {
			data, _ := fs.ReadFile(embedded, path)
			original[path] = &fstest.MapFile{Data: data}
		}
		return err
	})
	if made, err := load(original); err != nil || made.digest != Fixture() {
		t.Fatalf("the copied fixture: %v", err)
	}
	cost := "fixtures/synthetic-payer/2026-09/cost-1.jsonl"
	manifest := "fixtures/synthetic-payer/2026-09/manifest.json"
	page := "fixtures/synthetic-payer/2026-10/invoice-2.json"
	for name, change := range map[string]func(fstest.MapFS){
		"a cost part that changed": func(m fstest.MapFS) {
			m[cost] = &fstest.MapFile{Data: append([]byte(nil), append(m[cost].Data, ' ')...)}
		},
		"an invoice page that changed": func(m fstest.MapFS) {
			m[page] = &fstest.MapFile{Data: []byte(strings.Replace(string(m[page].Data), "41.52", "41.53", 1))}
		},
		"a cost part of the same size that changed": func(m fstest.MapFS) {
			m[cost] = &fstest.MapFile{Data: []byte(strings.Replace(string(m[cost].Data), "19.20", "19.21", 1))}
		},
		"a file the manifest does not list": func(m fstest.MapFS) { m["fixtures/synthetic-payer/2026-09/cost-9.jsonl"] = m[cost] },
		"a stray file":                      func(m fstest.MapFS) { m["fixtures/notes.txt"] = &fstest.MapFile{Data: []byte("x")} },
		"an unknown manifest field": func(m fstest.MapFS) {
			m[manifest] = &fstest.MapFile{Data: []byte(strings.Replace(string(m[manifest].Data), `"revision"`, `"verified": true, "revision"`, 1))}
		},
		"a manifest in the wrong month": func(m fstest.MapFS) {
			m[manifest] = &fstest.MapFile{Data: []byte(strings.Replace(string(m[manifest].Data), "2026-09-01", "2026-08-01", 1))}
		},
		"another account": func(m fstest.MapFS) {
			m["fixtures/account.json"] = &fstest.MapFile{Data: []byte(strings.Replace(string(m["fixtures/account.json"].Data), Account, "aws-123", 1))}
		},
		"a missing part": func(m fstest.MapFS) { delete(m, cost) },
	} {
		copied := fstest.MapFS{}
		for path, file := range original {
			copied[path] = file
		}
		change(copied)
		if _, err := load(copied); !errors.Is(err, ErrFixture) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestTheSimulatorImportsNoNetwork(t *testing.T) {
	entries, _ := os.ReadDir(".")
	for _, entry := range entries {
		if !strings.HasSuffix(entry.Name(), ".go") || strings.HasSuffix(entry.Name(), "_test.go") {
			continue
		}
		parsed, err := parser.ParseFile(token.NewFileSet(), entry.Name(), nil, parser.ImportsOnly)
		if err != nil {
			t.Fatal(err)
		}
		for _, spec := range parsed.Imports {
			path := strings.Trim(spec.Path.Value, `"`)
			if path == "net" || strings.HasPrefix(path, "net/") || path == "os/exec" || path == "syscall" || path == "crypto/tls" || path == "os" {
				t.Errorf("%s imports %s", entry.Name(), path)
			}
		}
	}
}

func TestRefusals(t *testing.T) {
	s := simulator(t, FaultPlan{})
	ctx := context.Background()
	costs := target(Parent, connectors.FetchCosts, september, october)
	for name, c := range map[string]struct {
		change func(*connectors.Target)
		reason string
	}{
		"a real provider":                {func(c *connectors.Target) { c.Provider = "aws" }, ReasonNotSimulated},
		"another source account":         {func(c *connectors.Target) { c.SourceAccount = "123456789012" }, ReasonUnknownAccount},
		"an unknown scope":               {func(c *connectors.Target) { c.ScopeID = "payer-1" }, ReasonUnknownScope},
		"a member while exports are off": {func(c *connectors.Target) { c.ScopeID = "synthetic-member-a" }, ReasonMemberExport},
		"a month with no fixture":        {func(c *connectors.Target) { c.PeriodStart, c.PeriodEnd = november, november.AddDate(0, 1, 0) }, ReasonUnknownPeriod},
		"a containing period":            {func(c *connectors.Target) { c.PeriodEnd = november }, ReasonUnknownPeriod},
		"a partial period":               {func(c *connectors.Target) { c.PeriodEnd = september.Add(15 * day) }, ReasonUnknownPeriod},
		"a pro forma":                    {func(c *connectors.Target) { c.Kind = connectors.ProForma }, ReasonWrongKind},
		"a distributor's sales":          {func(c *connectors.Target) { c.Kind = connectors.DistributorSales }, ReasonWrongKind},
		"a checkpoint of a discovery":    {func(c *connectors.Target) { c.Operation = connectors.Discover }, ReasonWrongOperation},
	} {
		given := costs
		c.change(&given)
		if c.reason != ReasonWrongOperation {
			refusedWith(t, name+" validated", s.ValidateConnection(ctx, given), c.reason)
		}
		_, err := s.Checkpoint(ctx, given)
		refusedWith(t, name+" listed", err, c.reason)
	}
	real := costs
	real.Provider = "aws"
	_, err := s.Discover(ctx, real)
	refusedWith(t, "a real provider discovered", err, ReasonNotSimulated)
	_, err = s.FetchCosts(ctx, connectors.Fetch{Target: real, Part: "cost-1"})
	refusedWith(t, "a real provider fetched", err, ReasonNotSimulated)
	_, err = s.FetchCosts(ctx, connectors.Fetch{Target: costs, Part: "cost-9"})
	refusedWith(t, "an unknown part", err, ReasonUnknownPart)
	_, err = s.FetchCosts(ctx, connectors.Fetch{Target: target(Parent, connectors.FetchInvoices, september, october), Part: "cost-1"})
	refusedWith(t, "costs fetched as invoices", err, ReasonWrongOperation)
	invoices := target(Parent, connectors.FetchInvoices, september, october)
	_, err = s.FetchInvoices(ctx, connectors.Fetch{Target: invoices, Cursor: "page-9"})
	refusedWith(t, "an unknown cursor", err, ReasonUnknownCursor)
	_, err = s.FetchInvoices(ctx, connectors.Fetch{Target: costs, Cursor: "page-1"})
	refusedWith(t, "invoices fetched as costs", err, ReasonWrongOperation)
	members := simulator(t, FaultPlan{MemberExport: true})
	_, err = members.Checkpoint(ctx, target("synthetic-member-a", connectors.FetchInvoices, september, october))
	refusedWith(t, "a member's invoice", err, ReasonNoInvoice)
	_, err = members.Checkpoint(ctx, target("synthetic-member-b", connectors.FetchCosts, september, october))
	refusedWith(t, "a member before its membership", err, ReasonUnknownPeriod)
	cancelled, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := s.Checkpoint(cancelled, costs); !errors.Is(err, context.Canceled) {
		t.Errorf("a cancelled request: %v", err)
	}
	if _, err := s.Discover(cancelled, costs); !errors.Is(err, context.Canceled) {
		t.Errorf("a cancelled discovery: %v", err)
	}
	for name, plan := range map[string]FaultPlan{
		"a revision reported too high that equals the fixture": {ReportedRevision: 1}, "throttles with no wait": {Throttles: 1},
		"a wait with no throttle": {ThrottleWait: time.Second}, "negative throttles": {Throttles: -1, ThrottleWait: time.Second},
		"a wait over a day": {Throttles: 1, ThrottleWait: 25 * time.Hour}, "a withdrawal at a negative call": {WithdrawAt: -1},
		"a change at a negative call": {ChangeAt: -1}, "a part that is text": {MissingPart: "cost 1"}, "a cursor that is a path": {LoopPage: "page/1"},
	} {
		if _, err := New(plan); !errors.Is(err, connectors.ErrInvalid) {
			t.Errorf("%s: %v", name, err)
		}
	}
	if !(FaultPlan{}).Empty() || (FaultPlan{MemberExport: true}).Empty() {
		t.Errorf("the empty plan is not recognised")
	}
}

func TestDiscovery(t *testing.T) {
	scopes, err := simulator(t, FaultPlan{}).Discover(context.Background(), target(Parent, connectors.Discover, time.Time{}, time.Time{}))
	want := []connectors.Scope{{ID: Parent, From: september, To: november}, {ID: "synthetic-member-a", Parent: Parent, From: september, To: november},
		{ID: "synthetic-member-b", Parent: Parent, From: october, To: november}}
	if err != nil || len(scopes) != len(want) {
		t.Fatalf("discovery: %+v %v", scopes, err)
	}
	for index := range want {
		if scopes[index] != want[index] {
			t.Errorf("scope %d: %+v; want %+v", index, scopes[index], want[index])
		}
	}
}

type run struct {
	t          *testing.T
	r          *connectors.Registry
	sim        *Simulator
	store      *sourceenvelope.Store
	stored     int
	duplicates int
}

func newRun(t *testing.T, plan FaultPlan) *run {
	t.Helper()
	now := start
	registry, err := connectors.NewRegistry(connectors.Limits{Capabilities: 8, Collections: 20, Parts: 10, Pages: 10, MaxBytes: 1 << 30, MaxRows: 1 << 20, MaxWait: time.Hour},
		func() time.Time { return now }, connectors.Config{Simulators: map[string]string{Provider: Fixture()}, Validity: 90 * day, SubjectKey: connectors.KeySource, ValidateAttempts: 3})
	if err != nil {
		t.Fatal(err)
	}
	for _, stated := range Capabilities(start, 90*day) {
		if _, err := registry.Declare(stated); err != nil {
			t.Fatalf("the simulator's own capability: %v", err)
		}
	}
	binding := connectors.Binding{Connection: "conn-sim", Provider: Provider, Mode: connectors.ModeSynthetic, Profile: connectors.SyntheticProfile, Condition: Condition(),
		SourceAccount: Account, AccountRole: "payer", Credential: connectors.StageCollector, Scopes: []string{Parent},
		Members: []connectors.Member{{Scope: "synthetic-member-a", From: september, To: november}, {Scope: "synthetic-member-b", From: october, To: november}}, From: september, To: november}
	if _, err := registry.Bind("w1", binding); err != nil {
		t.Fatal(err)
	}
	return &run{t: t, r: registry, sim: simulator(t, plan), store: store(t)}
}

func (x *run) submit(lines []connectors.Line, scope string) {
	x.t.Helper()
	connection := sourceenvelope.Connection{ID: "conn-sim", Workspace: "w1", Source: connectors.EnvelopeSource(Provider, Account), Scopes: []string{scope}}
	for _, line := range lines {
		if line.Envelope.Quality != "synthetic" || line.Envelope.CostOrigin != "synthetic" {
			x.t.Errorf("an envelope that does not state it is synthetic: %+v", line.Envelope)
		}
		got, err := x.store.Submit(connection, line.Envelope)
		if err != nil {
			x.t.Fatalf("an envelope the store refuses: %v %+v", err, line.Envelope)
		}
		if got.Decision == sourceenvelope.DecisionStored {
			x.stored++
		} else {
			x.duplicates++
		}
	}
}

func spec(id, scope string, operation connectors.Operation, from, to time.Time, shape connectors.Shape, cursor string) connectors.Spec {
	return connectors.Spec{ID: id, WorkspaceID: "w1", Connection: "conn-sim", Operation: operation, Kind: connectors.ProviderOriginal, ScopeID: scope, PeriodStart: from,
		PeriodEnd: to, Version: Version, Revision: 1, Shape: shape, Cursor: cursor}
}

func (x *run) costs(id, scope string, from, to time.Time) ([]connectors.Gap, error) {
	x.t.Helper()
	ctx := context.Background()
	at := target(scope, connectors.FetchCosts, from, to)
	listing, err := x.sim.Checkpoint(ctx, at)
	if err != nil {
		return nil, err
	}
	if err := x.r.Start(spec(id, scope, connectors.FetchCosts, from, to, listing.Shape, "")); err != nil {
		x.t.Fatalf("start %s: %v", id, err)
	}
	if _, err := x.r.DeclareManifest("w1", id, listing.Origin, listing.Parts); err != nil {
		x.t.Fatal(err)
	}
	for _, part := range listing.Parts {
		batch, err := x.sim.FetchCosts(ctx, connectors.Fetch{Target: at, Part: part.ID})
		if err != nil {
			continue
		}
		x.submit(batch.Lines, scope)
		x.r.ReceivePart("w1", id, batch.Part)
	}
	return x.r.Complete("w1", id)
}

func (x *run) invoices(id string, from, to time.Time) (connectors.State, error) {
	x.t.Helper()
	ctx := context.Background()
	at := target(Parent, connectors.FetchInvoices, from, to)
	listing, err := x.sim.Checkpoint(ctx, at)
	if err != nil {
		return "", err
	}
	if err := x.r.Start(spec(id, Parent, connectors.FetchInvoices, from, to, connectors.Pages, listing.Cursor)); err != nil {
		x.t.Fatalf("start %s: %v", id, err)
	}
	x.r.DeclareTotal("w1", id, listing.Pages, listing.Rows)
	for cursor, step := listing.Cursor, 0; cursor != "" && step < 10; step++ {
		batch, err := x.sim.FetchInvoices(ctx, connectors.Fetch{Target: at, Cursor: cursor})
		if err != nil {
			return "", err
		}
		state, err := x.r.ReceivePage("w1", id, batch.Cursor, batch.Next, batch.Rows, batch.Checksum)
		if err != nil || state != connectors.Collecting {
			return state, err
		}
		x.submit(batch.Lines, Parent)
		cursor = batch.Next
	}
	if _, err := x.r.Complete("w1", id); err != nil {
		return "", err
	}
	view, _ := x.r.Collection("w1", id)
	return view.State, nil
}

func TestACleanRunThroughTheRegistry(t *testing.T) {
	x := newRun(t, FaultPlan{})
	for _, month := range []time.Time{september, october} {
		id := "costs-" + month.Format("2006-01")
		if missing, err := x.costs(id, Parent, month, month.AddDate(0, 1, 0)); err != nil {
			t.Fatalf("%s: %v %+v", id, err, missing)
		}
		if state, err := x.invoices("invoices-"+month.Format("2006-01"), month, month.AddDate(0, 1, 0)); err != nil || state != connectors.Completed {
			t.Fatalf("invoices of %s: %s %v", month, state, err)
		}
	}
	if x.stored != 17 || x.duplicates != 0 {
		t.Errorf("envelopes stored %d, duplicates %d", x.stored, x.duplicates)
	}
	view, _ := x.r.Collection("w1", "costs-2026-10")
	if view.Mode != connectors.ModeSynthetic || view.Totals.Units != 3 || view.Totals.Rows != 7 || view.Origin != connectors.SourceListed {
		t.Errorf("the October costs: %+v", view)
	}
	effective, err := x.r.Effective(view.Subject)
	if err != nil || effective.Countable || effective.Mode != connectors.ModeSynthetic || effective.Collection.Spec.ID != "costs-2026-10" {
		t.Errorf("a synthetic collection counts: %+v %v", effective, err)
	}
	if answer, _ := x.r.Permit(Provider, Version, connectors.FetchCosts, connectors.ProviderOriginal, Condition()); answer.Answer != connectors.AnswerSimulated {
		t.Errorf("the simulator's capability answers %s", answer.Answer)
	}
	again := newRun(t, FaultPlan{})
	again.store = x.store
	again.costs("costs-2026-09", Parent, september, october)
	if again.duplicates != 5 || again.stored != 0 {
		t.Errorf("a repeated run stored %d and found %d duplicates", again.stored, again.duplicates)
	}
}

func TestFaults(t *testing.T) {
	ctx := context.Background()
	x := newRun(t, FaultPlan{MissingPart: "cost-2"})
	if missing, err := x.costs("missing", Parent, september, october); !errors.Is(err, connectors.ErrRejected) || len(missing) != 1 || missing[0] != (connectors.Gap{What: connectors.GapMissing, Part: "cost-2"}) {
		t.Errorf("a missing part: %+v %v", missing, err)
	}
	if _, err := x.sim.FetchCosts(ctx, connectors.Fetch{Target: target(Parent, connectors.FetchCosts, september, october), Part: "cost-2"}); !errors.Is(err, connectors.ErrPartGone) {
		t.Errorf("the missing part fetched: %v", err)
	}
	x = newRun(t, FaultPlan{CorruptPart: "cost-1"})
	if missing, err := x.costs("corrupt", Parent, september, october); !errors.Is(err, connectors.ErrRejected) || len(missing) != 1 || missing[0] != (connectors.Gap{What: connectors.GapMismatched, Part: "cost-1"}) {
		t.Errorf("a corrupt part: %+v %v", missing, err)
	}
	for _, c := range []struct {
		plan FaultPlan
		why  string
	}{{FaultPlan{RepeatedPage: "page-2"}, "content:page-2"}, {FaultPlan{LoopPage: "page-2"}, "loop:page-2"}, {FaultPlan{LoopPage: "page-1"}, "loop:page-1"}} {
		x = newRun(t, c.plan)
		state, err := x.invoices("paged", october, november)
		view, _ := x.r.Collection("w1", "paged")
		if err != nil || state != connectors.Inconsistent || view.Contradiction != c.why {
			t.Errorf("%+v: %s %v %s", c.plan, state, err, view.Contradiction)
		}
	}
	throttled := simulator(t, FaultPlan{Throttles: 2, ThrottleWait: 30 * time.Second})
	at := target(Parent, connectors.FetchCosts, september, october)
	for call := 1; call <= 2; call++ {
		var wait connectors.Throttle
		if _, err := throttled.Checkpoint(ctx, at); !errors.As(err, &wait) || wait.Wait != 30*time.Second || !errors.Is(err, connectors.ErrThrottled) {
			t.Errorf("call %d: %v", call, err)
		}
	}
	if _, err := throttled.Checkpoint(ctx, at); err != nil || throttled.Calls() != 3 {
		t.Errorf("the call after the throttles: %v %d", err, throttled.Calls())
	}
	withdrawn := simulator(t, FaultPlan{WithdrawAt: 2})
	withdrawn.Checkpoint(ctx, at)
	var loss connectors.AccessLoss
	if _, err := withdrawn.FetchCosts(ctx, connectors.Fetch{Target: at, Part: "cost-1"}); !errors.As(err, &loss) || loss.Reason != connectors.PermissionWithdrawn {
		t.Errorf("a withdrawn permission: %v", err)
	}
	if err := withdrawn.ValidateConnection(ctx, at); !errors.Is(err, connectors.ErrAccessLost) {
		t.Errorf("a withdrawal is lasting: %v", err)
	}
	changed := simulator(t, FaultPlan{ChangeAt: 2})
	if listing, err := changed.Checkpoint(ctx, at); err != nil || listing.Revision != 1 {
		t.Errorf("before the change: %+v %v", listing, err)
	}
	var moved connectors.Moved
	if _, err := changed.FetchCosts(ctx, connectors.Fetch{Target: at, Part: "cost-1"}); !errors.As(err, &moved) || moved.Revision != 2 {
		t.Errorf("a changed source: %v", err)
	}
	if listing, _ := changed.Checkpoint(ctx, at); listing.Revision != 2 {
		t.Errorf("the checkpoint after the change: %d", listing.Revision)
	}
	high := simulator(t, FaultPlan{ReportedRevision: 7})
	listing, _ := high.Checkpoint(ctx, at)
	batch, err := high.FetchCosts(ctx, connectors.Fetch{Target: at, Part: "cost-1"})
	if listing.Revision != 7 || err != nil || batch.Revision != 7 || batch.Lines[0].Envelope.SourceRevision != "7" {
		t.Errorf("a revision reported too high: %d %d %v", listing.Revision, batch.Revision, err)
	}
	x = newRun(t, FaultPlan{MemberExport: true})
	if _, err := x.costs("parent", Parent, october, november); err != nil {
		t.Fatal(err)
	}
	if missing, err := x.costs("member-b", "synthetic-member-b", october, november); err != nil {
		t.Fatalf("a member export: %+v %v", missing, err)
	}
	parentRows, memberRows := map[string]connectors.Line{}, map[string]connectors.Line{}
	for _, part := range []string{"cost-1", "cost-2", "cost-3"} {
		got, _ := x.sim.FetchCosts(ctx, connectors.Fetch{Target: target(Parent, connectors.FetchCosts, october, november), Part: part})
		for _, line := range got.Lines {
			parentRows[line.Envelope.SourceEventID] = line
		}
	}
	got, _ := x.sim.FetchCosts(ctx, connectors.Fetch{Target: target("synthetic-member-b", connectors.FetchCosts, october, november), Part: "cost-1"})
	for _, line := range got.Lines {
		memberRows[line.Envelope.SourceEventID] = line
	}
	for id, line := range memberRows {
		parent, shared := parentRows[id]
		if !shared || parent.Member != "synthetic-member-b" || parent.Envelope.Amount != line.Envelope.Amount || line.Envelope.Scope != "synthetic-member-b" {
			t.Errorf("the member export of %s does not overlap the parent's original: %+v %+v", id, parent, line)
		}
	}
	if len(memberRows) != 2 {
		t.Errorf("the member export has %d rows", len(memberRows))
	}
}

func TestConcurrentCallsAreCounted(t *testing.T) {
	s := simulator(t, FaultPlan{})
	at := target(Parent, connectors.FetchCosts, october, november)
	var group sync.WaitGroup
	for worker := 0; worker < 8; worker++ {
		group.Add(1)
		go func() {
			defer group.Done()
			for call := 0; call < 25; call++ {
				s.FetchCosts(context.Background(), connectors.Fetch{Target: at, Part: "cost-1"})
			}
		}()
	}
	group.Wait()
	if s.Calls() != 200 {
		t.Errorf("calls %d", s.Calls())
	}
}

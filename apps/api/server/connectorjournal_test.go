package server

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/myblueton-sw/hybrid_billing/modules/appendjournal"
	"github.com/myblueton-sw/hybrid_billing/modules/connectors"
	"github.com/myblueton-sw/hybrid_billing/modules/sourcesim"
)

func startedWorld(t *testing.T, dir string, at time.Time, change func(*AccessSettings)) (*collectWorld, error) {
	t.Helper()
	w := &collectWorld{t: t, now: at}
	access := DefaultAccessSettings()
	if change != nil {
		change(&access)
	}
	s, err := New(Config{Data: dir, Seed: SeedNone, Clock: w.clock, Access: access})
	if err != nil {
		return nil, err
	}
	if err := s.Start(); err != nil {
		s.Close()
		return nil, err
	}
	w.s = s
	s.collector.sleep = func(_ context.Context, d time.Duration) error {
		w.pass(d)
		return nil
	}
	return w, nil
}

func mustStart(t *testing.T, dir string, at time.Time, change func(*AccessSettings)) *collectWorld {
	t.Helper()
	w, err := startedWorld(t, dir, at, change)
	if err != nil {
		t.Fatal(err)
	}
	return w
}

func (w *collectWorld) close() {
	w.t.Helper()
	if err := w.s.Close(); err != nil {
		w.t.Fatal(err)
	}
}

func (w *collectWorld) picture(ids []string, subjects []connectors.Subject) string {
	lines := []string{}
	for _, workspace := range []string{"w1", "w2"} {
		for _, id := range ids {
			view, err := w.s.connectors.Collection(workspace, id)
			lines = append(lines, fmt.Sprintf("%s/%s %+v %v", workspace, id, view, err))
		}
		binding, err := w.s.connectors.BindingOf(workspace, "conn-sim")
		lines = append(lines, fmt.Sprintf("%s %+v %v", workspace, binding, err))
	}
	for _, about := range subjects {
		view, err := w.s.connectors.Effective(about)
		shown := view.Collection
		view.Collection = nil
		lines = append(lines, fmt.Sprintf("%+v %v", view, err))
		if shown != nil {
			lines = append(lines, fmt.Sprintf("%+v", *shown))
		}
	}
	permit, err := w.s.connectors.Permit(sourcesim.Provider, sourcesim.Version, connectors.FetchCosts, connectors.ProviderOriginal, sourcesim.Condition())
	return strings.Join(append(lines, fmt.Sprintf("%+v %v", permit, err)), "\n")
}

func TestTheConnectorJournalSurvivesARestart(t *testing.T) {
	dir := t.TempDir() + "/d"
	w := mustStart(t, dir, collectStart, nil).ready()
	for _, req := range []collectRequest{request("costs", connectors.FetchCosts, september), request("invoices", connectors.FetchInvoices, october)} {
		if got, err := w.run(req); err != nil || got.State != connectors.Completed {
			t.Fatalf("%s: %+v %v", req.ID, got, err)
		}
	}
	if _, err := w.s.connectors.Validate("w1", "conn-sim", false); err != nil {
		t.Fatal(err)
	}
	w.adapter(sourcesim.FaultPlan{WithdrawAt: 2})
	if got, _ := w.run(request("lost", connectors.FetchCosts, october)); got.State != connectors.Interrupted {
		t.Fatalf("the interrupted run: %+v", got)
	}
	ids := []string{"costs", "invoices"}
	subjects := []connectors.Subject{w.view("costs").Subject, w.view("invoices").Subject}
	before := w.picture(ids, subjects)
	spent := w.s.collector.spent(lineageOf(w.view("costs").Subject))
	w.close()

	again := mustStart(t, dir, w.clock(), nil)
	if after := again.picture(ids, subjects); after != before {
		t.Errorf("the state after the restart differs:\n%s\n---\n%s", before, after)
	}
	if view := again.view("lost"); view.State != connectors.Abandoned || view.AbandonReason != connectors.Restarted {
		t.Errorf("a collection running at the restart: %s %s", view.State, view.AbandonReason)
	}
	if got := again.s.collector.spent(lineageOf(again.view("costs").Subject)); got != spent || spent != 3 {
		t.Errorf("calls spent before %d after %d", spent, got)
	}
	for _, id := range append(ids, "lost") {
		if _, err := again.s.connectors.Collection("w2", id); !errors.Is(err, connectors.ErrNotFound) {
			t.Errorf("%s is visible from another workspace after the restart: %v", id, err)
		}
	}
	if _, err := again.s.connectors.BindingOf("w2", "conn-sim"); !errors.Is(err, connectors.ErrNotFound) {
		t.Errorf("a binding is visible from another workspace after the restart: %v", err)
	}
	if got, err := again.run(request("after", connectors.FetchCosts, october)); err != nil || got.State != connectors.Completed {
		t.Errorf("a run after the restart: %+v %v", got, err)
	}
	afterRun := again.picture(append(ids, "lost", "after"), subjects)
	again.close()
	third := mustStart(t, dir, again.clock(), nil)
	defer third.close()
	if got := third.picture(append(ids, "lost", "after"), subjects); got != afterRun {
		t.Errorf("a second restart differs:\n%s\n---\n%s", afterRun, got)
	}
}

func TestTheCallBudgetHoldsAcrossARestart(t *testing.T) {
	dir := t.TempDir() + "/d"
	budget := func(a *AccessSettings) { a.ConnectorCallBudget = 10 }
	w := mustStart(t, dir, collectStart, budget).ready()
	for _, id := range []string{"c1", "c2", "c3"} {
		if got, err := w.run(request(id, connectors.FetchCosts, september)); err != nil || got.State != connectors.Completed {
			t.Fatalf("%s: %+v %v", id, got, err)
		}
	}
	w.close()
	again := mustStart(t, dir, w.clock(), budget)
	got, err := again.run(request("c4", connectors.FetchCosts, september))
	if err != nil || got.State != connectors.Abandoned || got.Calls != 1 || again.view("c4").AbandonReason != connectors.LimitReached {
		t.Errorf("the run that spends the budget after a restart: %+v %v", got, err)
	}
	again.close()
	third := mustStart(t, dir, again.clock(), budget)
	defer third.close()
	var refusal collectRefusal
	if _, err := third.run(request("c5", connectors.FetchCosts, september)); !errors.As(err, &refusal) || refusal.Reason != collectBudgetSpent {
		t.Errorf("a run after the budget was spent and the server restarted twice: %v", err)
	}
	if spent := third.s.collector.spent(lineageOf(third.view("c1").Subject)); spent != 10 {
		t.Errorf("calls spent %d", spent)
	}
}

func journalled(t *testing.T) (string, time.Time) {
	t.Helper()
	dir := t.TempDir() + "/d"
	w := mustStart(t, dir, collectStart, nil).ready()
	if got, err := w.run(request("costs", connectors.FetchCosts, september)); err != nil || got.State != connectors.Completed {
		t.Fatalf("a run: %+v %v", got, err)
	}
	w.close()
	return dir, w.clock()
}

func TestADamagedConnectorJournalFailsClosed(t *testing.T) {
	path := func(dir string) string { return filepath.Join(dir, connectorJournalDir, connectorJournalName+".jsonl") }
	for name, damage := range map[string]func(dir string){
		"a changed byte": func(dir string) {
			data, _ := os.ReadFile(path(dir))
			os.WriteFile(path(dir), bytes.Replace(data, []byte(`"fetch_costs"`), []byte(`"fetch_invoi"`), 1), 0o600)
		},
		"a partial last record": func(dir string) {
			data, _ := os.ReadFile(path(dir))
			os.WriteFile(path(dir), data[:len(data)-7], 0o600)
		},
		"a missing last record": func(dir string) {
			data, _ := os.ReadFile(path(dir))
			lines := bytes.SplitAfter(data, []byte("\n"))
			os.WriteFile(path(dir), bytes.Join(lines[:len(lines)-2], nil), 0o600)
		},
		"a missing head": func(dir string) { os.Remove(filepath.Join(dir, connectorJournalDir, connectorJournalName+".head")) },
		"a record of an unknown kind": func(dir string) {
			j, _, _ := appendjournal.Open(appendjournal.Options{Dir: filepath.Join(dir, connectorJournalDir), Name: connectorJournalName, MaxBytes: mib})
			j.Append("mystery", map[string]string{"x": "y"})
			j.Close()
		},
		"a record that does not replay": func(dir string) {
			j, _, _ := appendjournal.Open(appendjournal.Options{Dir: filepath.Join(dir, connectorJournalDir), Name: connectorJournalName, MaxBytes: mib})
			j.Append(recordOp, connectors.Op{Kind: connectors.OpComplete, At: collectStart.Add(time.Hour), Workspace: "w1", ID: "never"})
			j.Close()
		},
		"a spend without a lineage": func(dir string) {
			j, _, _ := appendjournal.Open(appendjournal.Options{Dir: filepath.Join(dir, connectorJournalDir), Name: connectorJournalName, MaxBytes: mib})
			j.Append(recordSpend, journalSpend{})
			j.Close()
		},
	} {
		dir, at := journalled(t)
		damage(dir)
		if w, err := startedWorld(t, dir, at, nil); !errors.Is(err, ErrConfig) {
			if w != nil {
				w.close()
			}
			t.Errorf("%s: %v", name, err)
		}
	}
	dir, at := journalled(t)
	tiny := func(a *AccessSettings) { a.ConnectorJournalMiB = 1 }
	if w, err := startedWorld(t, dir, at, tiny); !errors.Is(err, ErrConfig) || !strings.HasSuffix(err.Error(), "vm_connector_journal_share") {
		if w != nil {
			w.close()
		}
		t.Errorf("a bound of one MiB below a year of vm history: %v", err)
	}
	small := func(a *AccessSettings) { a.ConnectorJournalMiB, a.VMWorkspaces, a.VMSources = 45, 1, 1 }
	if w, err := startedWorld(t, dir, at, small); err != nil {
		t.Errorf("a journal within a small bound that holds a year of vm history: %v", err)
	} else {
		w.close()
	}
}

func TestTheSubjectKeyIsFixedOnceACollectionIsRecorded(t *testing.T) {
	dir := t.TempDir() + "/d"
	w := mustStart(t, dir, collectStart, nil)
	w.declare()
	w.bind("w1", "conn-sim")
	w.close()
	keyed := func(a *AccessSettings) { a.ConnectorSubjectKey = ConnectorKeyConnection }
	again := mustStart(t, dir, w.clock(), keyed)
	if got, err := again.run(request("costs", connectors.FetchCosts, september)); err != nil || got.State != connectors.Completed || again.view("costs").Subject.Connection != "conn-sim" {
		t.Fatalf("a run under the connection key: %+v %v", got, err)
	}
	again.close()
	if w, err := startedWorld(t, dir, again.clock(), nil); !errors.Is(err, ErrConfig) || !strings.Contains(err.Error(), "connector_subject_key") {
		if w != nil {
			w.close()
		}
		t.Errorf("a changed subject key after a collection: %v", err)
	}
	same := mustStart(t, dir, again.clock(), keyed)
	same.close()
}

func TestAStartAfterTheSettingsOrTheFixtureChanged(t *testing.T) {
	dir := t.TempDir() + "/d"
	w := mustStart(t, dir, collectStart, nil).ready()
	for _, req := range []collectRequest{request("costs", connectors.FetchCosts, september), request("invoices", connectors.FetchInvoices, october)} {
		if got, err := w.run(req); err != nil || got.State != connectors.Completed {
			t.Fatalf("%s: %+v %v", req.ID, got, err)
		}
	}
	if _, err := w.s.connectors.Validate("w1", "conn-sim", false); err != nil {
		t.Fatal(err)
	}
	ids := []string{"costs", "invoices"}
	subjects := []connectors.Subject{w.view("costs").Subject, w.view("invoices").Subject}
	before := w.picture(ids, subjects)
	w.close()
	original := simulatorDigest
	defer func() { simulatorDigest = original }()
	simulatorDigest = func() string { return strings.Repeat("ab", 32) }
	lowered := func(a *AccessSettings) {
		a.ConnectorCollections, a.ConnectorParts, a.ConnectorPages, a.ConnectorEvidenceDays, a.ConnectorValidateAttempts = vmCollectionsPerSourceYear, 1, 1, 1, 1
		a.VMWorkspaces, a.VMSources = 1, 1
	}
	again, err := startedWorld(t, dir, w.clock(), lowered)
	if err != nil {
		t.Fatalf("a start after lowering the settings and changing the fixture: %v", err)
	}
	if after := again.picture(ids, subjects); after != before {
		t.Errorf("the history changed:\n%s\n---\n%s", before, after)
	}
	var refusal connectors.Refusal
	fresh := sourcesim.Capabilities(again.clock(), 90*collectDay)[0]
	fresh.Evidence.Reference = simulatorDigest()
	if _, err := again.s.connectors.Declare(fresh); !errors.As(err, &refusal) || refusal.Reason != connectors.ReasonValidityExceeded {
		t.Errorf("a new declaration under the shorter validity: %v", err)
	}
	if _, err := again.s.connectors.Validate("w1", "conn-sim", true); !errors.As(err, &refusal) || refusal.Reason != connectors.ReasonValidationRepeated {
		t.Errorf("a new validation beyond one attempt: %v", err)
	}
	if _, err := again.run(request("new", connectors.FetchCosts, october)); !errors.Is(err, connectors.ErrRejected) && !errors.Is(err, connectors.ErrLimit) {
		t.Errorf("a new run under the earlier fixture digest or beyond the lowered collections: %v", err)
	}
	again.close()
	simulatorDigest = original
	third := mustStart(t, dir, again.clock(), nil)
	defer third.close()
	if after := third.picture(ids, subjects); after != before {
		t.Errorf("the history changed after the settings returned:\n%s\n---\n%s", before, after)
	}
	if got, err := third.run(request("restored", connectors.FetchCosts, october)); err != nil || got.State != connectors.Completed {
		t.Errorf("a run after the settings returned: %+v %v", got, err)
	}
}

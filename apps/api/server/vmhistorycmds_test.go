package server

import (
	"context"
	"net/http"
	"testing"
	"time"

	"github.com/myblueton-sw/hybrid_billing/modules/commands"
	"github.com/myblueton-sw/hybrid_billing/modules/connectors"
	"github.com/myblueton-sw/hybrid_billing/modules/gate"
	"github.com/myblueton-sw/hybrid_billing/modules/onboarding"
	"github.com/myblueton-sw/hybrid_billing/modules/sourcesim"
	"github.com/myblueton-sw/hybrid_billing/modules/vcentersim"
	"github.com/myblueton-sw/hybrid_billing/modules/vmhistory"
)

func TestTheVMHistoryAbandonCommandCarriesItsRight(t *testing.T) {
	f := setup(t, SeedSample).ready()
	definitions := f.s.vmHistoryDefinitions()
	if len(definitions) != 30 {
		t.Fatalf("definitions %d", len(definitions))
	}
	d := definitions[0]
	if d.ID != "vmhistory.collection_abandon" || d.Permission.Action != gate.OperateCollections || d.Permission.Kind != gate.InstallationKind || !d.Mutating || !d.Rationale ||
		d.Approval || len(d.Fields) != 0 || !f.s.mutating[d.ID] {
		t.Errorf("%+v", d)
	}
}

func TestTheVMHistoryAbandonCommandAbandonsADayForReCollection(t *testing.T) {
	c := connectorSetup(t)
	workspace := c.s.Workspace()
	day := start.Truncate(collectDay)
	for _, stated := range vcentersim.Capabilities(c.s.clock(), 90*collectDay) {
		if _, err := c.s.connectors.Declare(stated); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := c.s.connectors.Bind(workspace, vcenterBinding("conn-vc", day.Add(-collectDay))); err != nil {
		t.Fatal(err)
	}
	if err := c.s.roles.grant(workspace, "conn-vc", vcentersim.Provider, onboarding.CollectorReader, "collector:conn-vc"); err != nil {
		t.Fatal(err)
	}
	if _, err := c.s.connectors.Bind(otherSpace, vcenterBinding("conn-vc", day.Add(-collectDay))); err != nil {
		t.Fatal(err)
	}
	if err := c.s.roles.grant(otherSpace, "conn-vc", vcentersim.Provider, onboarding.CollectorReader, "collector:conn-vc"); err != nil {
		t.Fatal(err)
	}
	runIn := func(space string) {
		t.Helper()
		if _, err := c.s.vmCollector.run(context.Background(), vmRequest{ID: "vm-run", Workspace: space, Connection: "conn-vc"}); err != nil {
			t.Fatal(err)
		}
	}
	run := func() { runIn(workspace) }
	run()
	runIn(otherSpace)
	id := dayCollectionID("conn-vc", vmhistory.StreamSamples, day, 1)
	view, err := c.s.connectors.Collection(workspace, id)
	if err != nil || view.State != connectors.Collecting || view.Pages != 8 {
		t.Fatalf("the open day %+v %v", view, err)
	}
	command := vmHistoryCommand + vmAbandonKind
	target := collectionTarget + id
	c.expect(t, "a member without the right", c.runWith(c.m, c.revision(c.a), command, target, map[string]string{}), http.StatusForbidden, string(commands.PermissionDenied))
	finished := dayCollectionID("conn-vc", vmhistory.StreamSamples, day.Add(-collectDay), 1)
	c.expect(t, "a completed day", c.run(c.a, command, collectionTarget+finished, nil), http.StatusUnprocessableEntity, string(commands.InvalidStage))
	c.expect(t, "a collection that does not exist", c.run(c.a, command, collectionTarget+"none", nil), http.StatusForbidden, string(commands.PermissionDenied))
	c.bound(t)
	spec := connectors.Spec{ID: "costs", WorkspaceID: workspace, Connection: "conn-sim", Operation: connectors.FetchCosts, Kind: connectors.ProviderOriginal, ScopeID: sourcesim.Parent,
		PeriodStart: september, PeriodEnd: october, Version: sourcesim.Version, Revision: 1, Shape: connectors.Files}
	if err := c.s.connectors.Start(spec); err != nil {
		t.Fatal(err)
	}
	c.expect(t, "a cost collection", c.run(c.a, command, collectionTarget+"costs", nil), http.StatusForbidden, string(commands.PermissionDenied))
	if view, _ := c.s.connectors.Collection(workspace, "costs"); view.State != connectors.Collecting {
		t.Errorf("the cost collection changed %+v", view)
	}
	done := c.run(c.a, command, target, nil)
	c.expect(t, "the abandonment", done, http.StatusOK, "")
	if fieldOf(done, "state") != vmAbandonedState || fieldOf(done, "stream") != "samples" || fieldOf(done, "day") != day.Format(time.DateOnly) {
		t.Errorf("the outcome %s", done.raw)
	}
	if view, _ := c.s.connectors.Collection(workspace, id); view.State != connectors.Abandoned || view.AbandonReason != connectors.ByOperator {
		t.Fatalf("the abandoned day %+v", view)
	}
	c.expect(t, "the abandonment again", c.run(c.a, command, target, nil), http.StatusOK, "")
	if theirs, _ := c.s.connectors.Collection(otherSpace, id); theirs.State != connectors.Collecting || theirs.Pages != 8 {
		t.Errorf("the same day in another workspace %+v", theirs)
	}
	run()
	again, err := c.s.connectors.Collection(workspace, dayCollectionID("conn-vc", vmhistory.StreamSamples, day, 2))
	if err != nil || again.State != connectors.Collecting || again.Pages != 8 || again.Spec.Cursor != day.Format(time.RFC3339) {
		t.Errorf("the re-collection %+v %v", again, err)
	}
}

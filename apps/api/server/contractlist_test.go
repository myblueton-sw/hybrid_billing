package server

import (
	"encoding/json"
	"fmt"
	"net/url"
	"sort"
	"strings"
	"testing"

	"github.com/myblueton-sw/hybrid_billing/modules/contracts"
	"github.com/myblueton-sw/hybrid_billing/modules/organizations"
)

func (f world) moreContracts(n int) {
	f.t.Helper()
	ws := f.s.Workspace()
	f.s.domain.Lock()
	defer f.s.domain.Unlock()
	for i := 0; i < n; i++ {
		id := fmt.Sprintf("t-contract-%03d", i)
		customer := []string{"sample-le-north", "sample-le-south"}[i%2]
		if err := f.s.orgs.AppendContractRevision(organizations.ContractRevision{ContractID: id, Revision: 1, WorkspaceID: ws, ProviderRef: "t-provider-" + id,
			CustomerID: customer, Path: organizations.Direct, Components: []organizations.Component{{ID: "cloud-usage", Kind: organizations.ProviderCharge,
				ProviderPaymentResponsibleID: customer}}}); err != nil {
			f.t.Fatal(err)
		}
		events := []contracts.Event{{ID: "ev-" + id, Kind: contracts.Start, From: contractDay(2026, 1+i%12, 1), Revision: 1}}
		if err := testContractWrite(f.s, func() error {
			return errOf(f.s.lifecycles.Amend(ws, id, 0, "cw-"+id, nil, events, "", defaultContractPolicy()))
		}); err != nil {
			f.t.Fatal(err)
		}
		f.s.contracts.byKey[planKey(ws, id)] = &contractMeta{workspace: ws, id: id, name: "Test " + id, profile: "sample-profile-north-cb", timezone: "UTC", cycle: "monthly"}
		f.s.contracts.note(ws, id, "cw-"+id, contractSeedActor, contractSeedReason)
	}
}

func (f world) everyContract(a actor, query url.Values) ([]map[string]any, map[string]any) {
	f.t.Helper()
	rows, first := []map[string]any{}, map[string]any(nil)
	for after := ""; ; {
		q := url.Values{}
		for k, v := range query {
			q[k] = v
		}
		if after != "" {
			q.Set("after", after)
		}
		got := f.contractsRead(a, "?"+q.Encode())
		if got.status != 200 || got.body["order"] != "id" {
			f.t.Fatalf("page %s", got.raw)
		}
		if first == nil {
			first = got.body
		} else if got.body["count"] != nil || got.body["buyers"] != nil {
			f.t.Fatalf("a continued page carries no count or buyers: %s", got.raw)
		}
		for _, row := range got.body["contracts"].([]any) {
			rows = append(rows, row.(map[string]any))
		}
		if after, _ = got.body["next"].(string); after == "" {
			return rows, first
		}
	}
}

func contractIDs(rows []map[string]any) []string {
	out := []string{}
	for _, r := range rows {
		out = append(out, r["id"].(string))
	}
	return out
}

func TestContractListFiltersOnTheServerInIDOrder(t *testing.T) {
	f := setup(t, SeedSample).ready()
	f.moreContracts(30)
	root := f.as(AdminLogin)
	all, first := f.everyContract(root, url.Values{"limit": {"7"}})
	if len(all) != 35 || !sort.StringsAreSorted(contractIDs(all)) || whole(first["count"].(map[string]any)["value"]) != 35 || first["count"].(map[string]any)["certainty"] != "exact" {
		t.Fatalf("every contract once, in ID order: %d %v", len(all), first["count"])
	}
	buyers := []string{}
	for _, b := range first["buyers"].([]any) {
		buyers = append(buyers, b.(string))
	}
	for _, filter := range []url.Values{{"state": {"active"}}, {"state": {"not_started"}}, {"settlement": {"settled"}}, {"path": {"internal_chargeback"}},
		{"buyer": {"sample-le-south"}}, {"state": {"active"}, "buyer": {"sample-le-north"}}} {
		want := []string{}
		for _, r := range all {
			if (filter.Get("state") == "" || r["state"] == filter.Get("state")) && (filter.Get("settlement") == "" || r["settlement"] == filter.Get("settlement")) &&
				(filter.Get("path") == "" || r["path"] == filter.Get("path")) && (filter.Get("buyer") == "" || r["buyer"] == filter.Get("buyer")) {
				want = append(want, r["id"].(string))
			}
		}
		filter.Set("limit", "4")
		got, head := f.everyContract(root, filter)
		if strings.Join(contractIDs(got), ",") != strings.Join(want, ",") || whole(head["count"].(map[string]any)["value"]) != len(want) {
			t.Errorf("%v: %v, want %v", filter, contractIDs(got), want)
		}
		if fmt.Sprint(head["buyers"]) != fmt.Sprint(first["buyers"]) {
			t.Errorf("%v: the buyer choices ignore the filters: %v", filter, head["buyers"])
		}
	}
	if len(buyers) < 2 {
		t.Errorf("buyers %v", buyers)
	}
}

func TestContractListStopsAtItsScanBudgetAndContinuesForward(t *testing.T) {
	f := setup(t, SeedSample).ready()
	f.moreContracts(150)
	f.s.cfg.Org.ContractScan = 100
	root := f.as(AdminLogin)
	head := f.contractsRead(root, "?state=active&limit=100")
	if head.body["scan_stopped"] != true || head.body["count"].(map[string]any)["certainty"] != "lower_bound" || head.body["next"] == "" || whole(head.body["scan_budget"]) != 100 {
		t.Fatalf("the first read stops at its budget: %s", head.raw[:min(len(head.raw), 400)])
	}
	all, _ := f.everyContract(root, url.Values{"state": {"active"}, "limit": {"100"}})
	f.s.cfg.Org.ContractScan = 1000
	want, _ := f.everyContract(root, url.Values{"state": {"active"}})
	if strings.Join(contractIDs(all), ",") != strings.Join(contractIDs(want), ",") {
		t.Errorf("continuing past the budget lists every match once: %d of %d", len(all), len(want))
	}
}

func TestContractListCursorIsBoundToItsQuery(t *testing.T) {
	f := setup(t, SeedSample).ready()
	f.moreContracts(10)
	root := f.as(AdminLogin)
	head := f.contractsRead(root, "?limit=3&on=2026-11-16")
	next := head.body["next"].(string)
	for name, query := range map[string]string{
		"another day":    "?limit=3&on=2026-11-17&after=" + next,
		"another filter": "?limit=3&on=2026-11-16&state=active&after=" + next,
		"a forged mark":  "?limit=3&on=2026-11-16&after=0000000000000000." + strings.SplitN(next, ".", 2)[1],
	} {
		if got := f.contractsRead(root, query); got.status != 409 || code(got) != "revision_conflict" {
			t.Errorf("%s: %s", name, got.raw)
		}
	}
	if got := f.contractsRead(root, "?limit=3&on=2026-11-16&after="+next); got.status != 200 {
		t.Errorf("the same query continues: %s", got.raw)
	}
	f.s.counter++
	if got := f.contractsRead(root, "?limit=3&on=2026-11-16&after="+next); got.status != 409 {
		t.Errorf("a new revision invalidates the cursor: %s", got.raw)
	}
	for _, query := range []string{"?limit=0", "?limit=101", "?limit=05", "?state=gone", "?settlement=x", "?path=x", "?buyer=a%20b", "?after=abc", "?after=short.x", "?x=1",
		"?state=active&state=ended", "?on="} {
		if got := f.contractsRead(root, query); got.status != 422 {
			t.Errorf("%s: %d %s", query, got.status, got.raw)
		}
	}
}

func TestContractListContinuedPagesAlsoStopAtTheBudget(t *testing.T) {
	f := setup(t, SeedSample).ready()
	f.moreContracts(150)
	f.s.cfg.Org.ContractScan = 50
	root := f.as(AdminLogin)
	head := f.contractsRead(root, "?buyer=sample-le-south&limit=40")
	if head.body["scan_stopped"] != true || len(head.body["buyers"].([]any)) == 0 {
		t.Fatalf("the first page stops: %s", head.raw[:min(len(head.raw), 300)])
	}
	next := f.contractsRead(root, "?buyer=sample-le-south&limit=40&after="+head.body["next"].(string))
	if next.status != 200 || next.body["scan_stopped"] != true || next.body["next"] == "" || next.body["count"] != nil {
		t.Fatalf("a continued page stops at its own budget and moves on: %s", next.raw[:min(len(next.raw), 300)])
	}
	all, _ := f.everyContract(root, url.Values{"buyer": {"sample-le-south"}, "limit": {"40"}})
	f.s.cfg.Org.ContractScan = 10000
	want, _ := f.everyContract(root, url.Values{"buyer": {"sample-le-south"}})
	if strings.Join(contractIDs(all), ",") != strings.Join(contractIDs(want), ",") {
		t.Errorf("paging through stopped steps lists every match once: %d of %d", len(all), len(want))
	}
}

func TestContractListIsDocumented(t *testing.T) {
	f := setup(t, SeedSample).ready()
	var doc map[string]any
	if err := json.Unmarshal(f.mustOpenAPI(), &doc); err != nil {
		t.Fatal(err)
	}
	entry := doc["x-reads"].(map[string]any)["/contracts"].(map[string]any)["get"].(map[string]any)
	if entry["operationId"] != "contracts.list" || !strings.Contains(entry["x-cursor"].(string), "409") || len(entry["parameters"].([]any)) != 7 {
		t.Errorf("contracts read %+v", entry)
	}
}

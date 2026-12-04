package server

import (
	"errors"
	"fmt"
	"math/big"
	"net/http"
	"testing"
	"time"

	"github.com/myblueton-sw/hybrid_billing/modules/commands"
	"github.com/myblueton-sw/hybrid_billing/modules/vmhistory"
)

func vmBilledHost(t *testing.T) (world, *vmhistory.Registry) {
	t.Helper()
	f := setupWith(t, func(c *Config) {})
	r := vmOrgHost(t, f)
	vmWireCoverage(f.s, r)
	vmWireAll(f.s, r, vmOrgsKnown{})
	return f, r
}

func vmSealFields(t *testing.T, f world, statement string, from, to time.Time) map[string]string {
	t.Helper()
	draft, err := f.s.vmStatementDraft(SampleWorkspace, "vc-1", "org-1", from, to)
	if err != nil {
		t.Fatal(err)
	}
	return map[string]string{"statement": statement, "organization": "org-1", "from": from.Format(time.RFC3339), "to": to.Format(time.RFC3339), "digest": vmDigest(draft)}
}

func TestAFactFeedingAUseIsRefusedAtProposalAndAgainAtApproval(t *testing.T) {
	f, r := vmBilledHost(t)
	a, b := f.as(AdminLogin), f.as(Admin2Login)
	source := vmSourceTarget + "vc-1"
	void := func(proposal, kind, fact string) map[string]string {
		return map[string]string{"proposal": proposal, "kind": kind, "fact": fact, "reason": string(vmhistory.WrongReport)}
	}
	proposed := ok(t, "a void before any use", f.run(a, vmc("void_propose"), source, void("v-span", "span", "vm-s")))
	if _, err := f.s.vmRecordAttribution(SampleWorkspace, "vc-1", "att-0", "h", vmDayText(0), "carol"); err != nil {
		t.Fatal(err)
	}
	f.code(t, "the approval after the host's energy was used", f.run(b, vmc("void_approve"), source, vmDecide("v-span", proposed["digest"].(string))),
		http.StatusUnprocessableEntity, string(commands.InvalidStage))
	if view, _ := r.ProposalOf(SampleWorkspace, "vc-1", "v-span"); view.State != vmhistory.ProposalPending {
		t.Fatalf("a refused approval decided %+v", view)
	}
	for name, stated := range map[string]map[string]string{
		"the VM's placement on the host": void("v-place", "placement", "p-vm"),
		"the host's span":                void("v-host", "span", "h-s"),
		"the mapping of the VM's key":    void("v-map", "org_map", "map-a"),
		"the host's scope":               void("v-scope", "host_scope", "scope"),
	} {
		f.code(t, name, f.run(a, vmc("void_propose"), source, stated), http.StatusUnprocessableEntity, string(commands.InvalidStage))
	}
	held, active := f.s.energyUse.ledger.ActiveFor(SampleWorkspace, "vc-1", vmConsumer("att-0"))
	if !active {
		t.Fatal("no use was taken")
	}
	if _, err := f.s.vmEnergyRelease(SampleWorkspace, held.ID, "carol", vmAnyone); err != nil {
		t.Fatal(err)
	}
	approved := ok(t, "the approval once the use is released", f.run(b, vmc("void_approve"), source, vmDecide("v-span", proposed["digest"].(string))))
	if approved["state"] != string(vmhistory.ProposalApproved) {
		t.Fatalf("the approval %+v", approved)
	}
}

func TestTheSealCommandSealsOnlyTheDraftItsDigestNames(t *testing.T) {
	f, r := vmBilledHost(t)
	a, c := f.as(AdminLogin), f.as(Admin3Login)
	for n := range 2 {
		if _, err := f.s.vmRecordAttribution(SampleWorkspace, "vc-1", fmt.Sprintf("att-%d", n), "h", vmDayText(n), "carol"); err != nil {
			t.Fatal(err)
		}
	}
	source := vmSourceTarget + "vc-1"
	day := 24 * time.Hour
	both := vmSealFields(t, f, "st-1", vmCreated, vmCreated.Add(2*day))
	f.code(t, "an administrator without the billing right", f.run(c, vmc("statement_seal"), source, both), http.StatusForbidden, string(commands.PermissionDenied))
	stale := map[string]string{}
	for k, v := range both {
		stale[k] = v
	}
	stale["digest"] = "x"
	f.code(t, "a digest of another draft", f.run(a, vmc("statement_seal"), source, stale), http.StatusConflict, string(commands.EvidenceStale))
	f.code(t, "a period of no whole days", f.run(a, vmc("statement_seal"), source, map[string]string{"statement": "st-1", "organization": "org-1",
		"from": vmCreated.Add(time.Hour).Format(time.RFC3339), "to": vmCreated.Add(day).Format(time.RFC3339), "digest": "x"}), http.StatusUnprocessableEntity, string(commands.InvalidStage))
	draft, _ := f.s.vmStatementDraft(SampleWorkspace, "vc-1", "org-1", vmCreated, vmCreated.Add(2*day))
	sealed := ok(t, "the seal", f.run(a, vmc("statement_seal"), source, both))
	if sealed["state"] != vmSealed || sealed["microjoules"] != draft.Microjoules || sealed["citations"] != "2" || sealed["statement"] != "st-1" || draft.Microjoules == "0" {
		t.Fatalf("the seal %+v against %+v", sealed, draft)
	}
	if views, err := r.Statements(SampleWorkspace, "vc-1"); err != nil || len(views) != 1 || views[0].Statement.Microjoules != draft.Microjoules {
		t.Fatalf("the sealed statements %+v %v", views, err)
	}
	held, _ := f.s.energyUse.ledger.ActiveFor(SampleWorkspace, "vc-1", vmConsumer("att-0"))
	if _, err := f.s.vmEnergyRelease(SampleWorkspace, held.ID, "carol", vmAnyone); !errors.Is(err, vmhistory.ErrStatementSealed) {
		t.Fatalf("the release of a cited use: %v", err)
	}
	first := vmSealFields(t, f, "st-1", vmCreated, vmCreated.Add(day))
	f.code(t, "the same statement id for another period", f.run(a, vmc("statement_seal"), source, first), http.StatusConflict, string(commands.RevisionConflict))
	first["statement"] = "st-2"
	f.code(t, "a claimed day again", f.run(a, vmc("statement_seal"), source, first), http.StatusUnprocessableEntity, string(commands.InvalidStage))
}

func TestSealsInAnyOrderBillEachRecordedMicrojouleOnce(t *testing.T) {
	day := 24 * time.Hour
	periods := [][2]time.Time{{vmCreated, vmCreated.Add(day)}, {vmCreated.Add(day), vmCreated.Add(2 * day)}, {vmCreated, vmCreated.Add(2 * day)}}
	orders := [][]int{{0, 1, 2}, {0, 2, 1}, {1, 0, 2}, {1, 2, 0}, {2, 0, 1}, {2, 1, 0}}
	for _, order := range orders {
		f, _ := vmBilledHost(t)
		a := f.as(AdminLogin)
		for n := range 2 {
			if _, err := f.s.vmRecordAttribution(SampleWorkspace, "vc-1", fmt.Sprintf("att-%d", n), "h", vmDayText(n), "carol"); err != nil {
				t.Fatal(err)
			}
		}
		whole, _ := f.s.vmStatementDraft(SampleWorkspace, "vc-1", "org-1", vmCreated, vmCreated.Add(2*day))
		want, _ := new(big.Int).SetString(whole.Microjoules, 10)
		total := new(big.Int)
		for k, index := range order {
			got := f.run(a, vmc("statement_seal"), vmSourceTarget+"vc-1", vmSealFields(t, f, fmt.Sprintf("st-%d", k), periods[index][0], periods[index][1]))
			switch got.status {
			case http.StatusOK:
				amount, _ := new(big.Int).SetString(fieldOf(got, "microjoules"), 10)
				total.Add(total, amount)
			case http.StatusUnprocessableEntity:
				if got.body["code"] != string(commands.InvalidStage) {
					t.Fatalf("order %v: %s", order, got.raw)
				}
			default:
				t.Fatalf("order %v: %s", order, got.raw)
			}
		}
		if want == nil || want.Sign() <= 0 || total.Cmp(want) != 0 {
			t.Fatalf("order %v billed %s of %s", order, total, whole.Microjoules)
		}
	}
}

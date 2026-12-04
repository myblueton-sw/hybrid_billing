package server

import (
	"encoding/json"
	"math/rand"
	"net/http"
	"testing"

	"github.com/myblueton-sw/hybrid_billing/modules/organizations"
)

const termsPropertySeeds = 12

var termsComponentSets = []string{
	resaleWithBackup,
	"cloud-usage,provider_charge,sample-le-seller,true",
	"cloud-usage,provider_charge,sample-le-seller,false;managed-service,seller_service,,false",
	"cloud-usage,provider_charge,sample-le-north,false",
}

func checkTermsInvariants(t *testing.T, f world, seed int64, step int) {
	t.Helper()
	for key, list := range f.s.contracts.proposals {
		pending, approved := 0, 0
		for _, p := range list {
			switch p.state {
			case proposalProposed:
				pending++
			case proposalApproved:
				approved++
				if p.decider == p.proposer {
					t.Fatalf("seed %d step %d: %s approved by its proposer", seed, step, key)
				}
				stored, err := f.s.orgs.ContractRevision(p.workspace, p.contract, p.terms.Revision)
				if err != nil || termsDigest(revisionRecordOf(stored)) != p.digest {
					t.Fatalf("seed %d step %d: approved terms differ from the stored revision %v", seed, step, err)
				}
			}
		}
		if pending > 1 || f.s.contracts.proposalRecords(list[0].workspace, list[0].contract) > f.s.cfg.Access.ContractProposals {
			t.Fatalf("seed %d step %d: %s holds %d pending and %d records", seed, step, key, pending, f.s.contracts.proposalRecords(list[0].workspace, list[0].contract))
		}
	}
}

func TestTermsProposalsKeepTheirInvariantsAndReplayEqually(t *testing.T) {
	outcomes := map[string]int{}
	for seed := int64(0); seed < termsPropertySeeds; seed++ {
		dir := t.TempDir() + "/data"
		access := DefaultAccessSettings()
		access.ContractProposals, access.ContractRevisions = 7, 6
		f := setupWith(t, func(c *Config) { c.Data, c.Access = dir, access })
		actors := []actor{f.as(AdminLogin), f.as(Admin2Login), f.as(Admin3Login)}
		rng := rand.New(rand.NewSource(seed))
		targets := [][2]string{{"sample-contract-01", "sample-contract-01"}, {contractsTarget, "new-contract"}}
		for step := 0; step < 14; step++ {
			a := actors[rng.Intn(len(actors))]
			target := targets[rng.Intn(len(targets))]
			pending := f.s.contracts.pending(SampleWorkspace, target[1], proposalTerms)
			digest := "0"
			if pending != nil && rng.Intn(4) > 0 {
				digest = pending.digest
			}
			var got reply
			switch rng.Intn(3) {
			case 0:
				got = f.proposeTerms(a, target[0], target[1], map[string]string{"components": termsComponentSets[rng.Intn(len(termsComponentSets))]})
			case 1:
				got = f.decideTerms(a, "approve", target[0], target[1], digest)
			default:
				got = f.decideTerms(a, "withdraw", target[0], target[1], digest)
			}
			if got.status != http.StatusOK && got.status != http.StatusUnprocessableEntity && got.status != http.StatusForbidden && got.status != http.StatusConflict {
				t.Fatalf("seed %d step %d: %s", seed, step, got.raw)
			}
			if got.status == http.StatusOK {
				outcomes[got.body["business_state"].(string)]++
			} else {
				outcomes[got.body["code"].(string)]++
			}
			checkTermsInvariants(t, f, seed, step)
		}
		want, reads := proposalState(f.s), f.contractReads(actors[0])
		f.must(f.s.Close())
		g := setupWith(t, func(c *Config) { c.Data, c.Access = dir, access })
		if got := proposalState(g.s); got != want {
			t.Fatalf("seed %d: replay\n%s\nwant\n%s", seed, got, want)
		}
		for index, read := range g.contractReads(g.as(AdminLogin)) {
			if read != reads[index] {
				t.Fatalf("seed %d: read %d after restart differs", seed, index)
			}
		}
		g.must(g.s.Close())
	}
	if outcomes[proposalApproved] == 0 || outcomes[proposalWithdrawn] == 0 || outcomes["self_approval_denied"] == 0 || outcomes["approval_stale"] == 0 {
		t.Errorf("the sequences did not reach every outcome: %v", outcomes)
	}
	t.Logf("outcomes %v", outcomes)
}

func TestATermsApprovalAppliesOnlyWhenItsInputsStillHold(t *testing.T) {
	tally := map[bool]int{}
	for seed := int64(0); seed < termsPropertySeeds*2; seed++ {
		f := setup(t, SeedSample).ready()
		root, second := f.as(AdminLogin), f.as(Admin2Login)
		rng := rand.New(rand.NewSource(seed))
		id := "sample-contract-01"
		digest := ok(t, "propose", f.proposeTerms(root, id, id, nil))["digest"].(string)
		sellerActive, bound, moved := true, true, false
		for change := rng.Intn(4); change > 0; change-- {
			switch rng.Intn(4) {
			case 0:
				p, version, err := f.s.orgs.Party(SampleWorkspace, "sample-le-seller")
				f.must(err)
				p.State = organizations.Suspended
				if !sellerActive {
					p.State = organizations.Active
				}
				_, err = f.s.orgs.PutParty(p, version)
				f.must(err)
				sellerActive = !sellerActive
			case 1:
				profile := "sample-profile-south"
				if !bound {
					profile = "sample-profile-north"
				}
				f.useProfile(id, profile)
				bound = !bound
			case 2:
				f.s.cfg.Access.ContractRevisions = 2 + rng.Intn(2)
			default:
				if !moved && sellerActive {
					next, err := f.s.orgs.ContractRevision(SampleWorkspace, id, 2)
					f.must(err)
					next.Revision = 3
					f.must(f.s.orgs.AppendContractRevision(next))
					moved = true
				}
			}
		}
		before := f.revisions(id)
		wantApplied := sellerActive && bound && !moved && f.s.cfg.Access.ContractRevisions >= 3
		got := f.decideTerms(second, "approve", id, id, digest)
		applied := got.status == http.StatusOK
		if applied != wantApplied || applied != (f.revisions(id) == before+1) {
			t.Fatalf("seed %d: seller %v bound %v moved %v limit %d: applied %v, %s", seed, sellerActive, bound, moved, f.s.cfg.Access.ContractRevisions, applied, got.raw)
		}
		if !applied && f.s.contracts.pending(SampleWorkspace, id, proposalTerms) == nil {
			t.Fatalf("seed %d: a refused approval closed the proposal", seed)
		}
		tally[applied]++
		if applied {
			stored, _ := f.s.orgs.ContractRevision(SampleWorkspace, id, 3)
			encoded, _ := json.Marshal(revisionRecordOf(stored))
			if termsDigest(revisionRecordOf(stored)) != digest {
				t.Fatalf("seed %d: applied %s", seed, encoded)
			}
		}
	}
	if tally[true] == 0 || tally[false] == 0 {
		t.Errorf("applied and refused approvals %v", tally)
	}
}

func TestTermsJournalBytesStayWithinTheCapacityFormula(t *testing.T) {
	for seed := int64(0); seed < termsPropertySeeds/2; seed++ {
		access := DefaultAccessSettings()
		access.ContractProposals = 6
		f := setupWith(t, func(c *Config) { c.Access = access })
		root, second := f.as(AdminLogin), f.as(Admin2Login)
		rng := rand.New(rand.NewSource(seed))
		id := "sample-contract-01"
		start := f.s.contractLog.journal.Size()
		for step := 0; step < 12; step++ {
			pending := f.s.contracts.pending(SampleWorkspace, id, proposalTerms)
			switch {
			case pending == nil:
				f.proposeTerms(root, id, id, map[string]string{"components": termsComponentSets[rng.Intn(2)]})
			case rng.Intn(2) == 0:
				f.decideTerms(root, "withdraw", id, id, pending.digest)
			default:
				f.decideTerms(second, "approve", id, id, pending.digest)
			}
			used := f.s.contractLog.journal.Size() - start
			records := f.s.contracts.proposalRecords(SampleWorkspace, id)
			if records > access.ContractProposals || used > int64(records)*int64(contractTermsMaximum+contractLineOverhead) {
				t.Fatalf("seed %d step %d: %d records, %d bytes", seed, step, records, used)
			}
		}
	}
}

func TestConcurrentTermsProposalsAndApprovals(t *testing.T) {
	f := setup(t, SeedSample).ready()
	root, second := f.as(AdminLogin), f.as(Admin2Login)
	ids := []string{"sample-contract-01", "sample-contract-02", "sample-contract-03"}
	done := make(chan int, len(ids)*2)
	for _, id := range ids {
		go func() {
			got := f.proposeTerms(root, id, id, map[string]string{"customer": map[bool]string{true: "sample-le-south", false: "sample-le-north"}[id == "sample-contract-03"]})
			done <- got.status
		}()
		go func() {
			got := f.proposeTerms(second, id, id, map[string]string{"customer": map[bool]string{true: "sample-le-south", false: "sample-le-north"}[id == "sample-contract-03"]})
			done <- got.status
		}()
	}
	accepted := 0
	for range len(ids) * 2 {
		switch <-done {
		case http.StatusOK:
			accepted++
		case http.StatusConflict, http.StatusUnprocessableEntity:
		default:
			t.Error("an unexpected status")
		}
	}
	checkTermsInvariants(t, f, 0, 0)
	if accepted == 0 {
		t.Fatal("no concurrent proposal was accepted")
	}
	pending := f.s.contracts.pendingProposals(SampleWorkspace)
	for _, p := range pending {
		approver := second
		if p.proposer == SampleAdmin2 {
			approver = root
		}
		go func() { done <- f.decideTerms(approver, "approve", p.contract, p.contract, p.digest).status }()
	}
	for range pending {
		if status := <-done; status != http.StatusOK && status != http.StatusConflict {
			t.Errorf("a concurrent approval %d", status)
		}
	}
	checkTermsInvariants(t, f, 0, 1)
}

package pricingpolicy

import (
	"errors"
	"fmt"
	"math/rand"
	"strings"
	"testing"
	"time"

	"github.com/myblueton-sw/hybrid_billing/modules/rating"
)

func randomStep(t *testing.T, f *v2, rnd *rand.Rand, step int, reached map[string]int) {
	t.Helper()
	records, _ := f.r.Records("ws")
	pick := func(kind string) *Record {
		var out []Record
		for _, record := range records {
			if record.Proposal.Kind == kind {
				out = append(out, record)
			}
		}
		if len(out) == 0 {
			return nil
		}
		chosen := out[rnd.Intn(len(out))]
		return &chosen
	}
	id := fmt.Sprintf("r%d", step)
	after := func(prior *Record) time.Time {
		at := prior.Proposal.Spec.From.AddDate(0, 1, 0)
		for !at.After(f.now) {
			at = at.AddDate(0, 1, 0)
		}
		return at.AddDate(0, rnd.Intn(2), 0)
	}
	from := month(1 + rnd.Intn(6))
	var err error
	kind := "tick"
	switch rnd.Intn(9) {
	case 0:
		kind = "propose"
		spec := f.spec
		spec.Scope.Contract = fmt.Sprintf("legacy-%d", rnd.Intn(2))
		spec.Policy.ID, spec.Policy.Version = "legacy", fmt.Sprint(rnd.Intn(3))
		if rnd.Intn(3) == 0 {
			spec.Policy.Rules = []rating.Rule{{ID: "base", Level: rating.Default, Type: rating.Markup, Rate: "0.1"}}
		}
		_, err = f.r.Propose(id, "maker", "Synthetic", spec)
	case 1, 2:
		kind = "draft"
		d := f.draft(fmt.Sprintf("family-%d", rnd.Intn(3)), nil)
		d.Spec.Scope.Contract = fmt.Sprintf("contract-%d", rnd.Intn(2))
		d.Spec.From, d.Spec.To = from, from.AddDate(0, 6+rnd.Intn(12), 0)
		if prior := pick(KindPolicy); prior != nil && rnd.Intn(2) == 0 {
			d.Family, d.Supersedes, d.Spec.Scope = prior.Proposal.Family, &Ref{ID: prior.Proposal.ID, Digest: prior.Digest}, prior.Proposal.Spec.Scope
			d.Spec.From, d.Spec.To = after(prior), prior.Proposal.Spec.To.AddDate(0, rnd.Intn(3), 0)
			if prior.Proposal.Template != nil {
				d.Template = prior.Proposal.Template
				d.Spec.Policy.Rules = []rating.Rule{{ID: "group-a2", Level: rating.Group, Key: "a", Type: rating.Flat, Amount: "10"}}
			}
		} else if template := pick(KindTemplate); template != nil && rnd.Intn(2) == 0 {
			d.Template = &Ref{ID: template.Proposal.ID, Number: template.Proposal.Number, Digest: template.Digest}
			d.Spec.Policy.Rules = []rating.Rule{{ID: "group-a2", Level: rating.Group, Key: "a", Type: rating.Flat, Amount: "10"}}
		}
		stamp(&d)
		_, err = f.r.ProposeDraft(id, "maker", "Synthetic", d)
	case 3:
		kind = "template"
		spec := f.spec
		spec.Scope = Scope{Workspace: "ws"}
		spec.Policy.ID = "shared"
		spec.Policy.Rules = []rating.Rule{{ID: "shared", Level: rating.Default, Type: rating.Markup, Rate: "0.2"}}
		d := Draft{Kind: KindTemplate, Family: fmt.Sprintf("t-%d", rnd.Intn(2)), Spec: spec, Guards: f.guards}
		if prior := pick(KindTemplate); prior != nil && rnd.Intn(2) == 0 {
			d.Family, d.Supersedes = prior.Proposal.Family, &Ref{ID: prior.Proposal.ID, Digest: prior.Digest}
			d.Spec.From, d.Spec.To = after(prior), prior.Proposal.Spec.To
		}
		stamp(&d)
		_, err = f.r.ProposeDraft(id, "maker", "Synthetic", d)
	case 4:
		kind = "binding"
		spec := Spec{Mode: "synthetic", Scope: f.spec.Scope, From: from, To: from.AddDate(0, 6+rnd.Intn(12), 0)}
		spec.Scope.Contract = fmt.Sprintf("contract-%d", rnd.Intn(2))
		m := &BindingMapping{Provider: "azure", SourceVersion: "v1", MappingRevision: "m1", Accounts: []string{fmt.Sprintf("acct-%d", rnd.Intn(3))}, Classes: map[string]rating.Class{"u": rating.CSPUsage}}
		d := Draft{Kind: KindBinding, Family: fmt.Sprintf("b-%d", rnd.Intn(3)), Spec: spec, Binding: m}
		if prior := pick(KindBinding); prior != nil && rnd.Intn(2) == 0 {
			d.Family, d.Supersedes, d.Spec.Scope = prior.Proposal.Family, &Ref{ID: prior.Proposal.ID, Digest: prior.Digest}, prior.Proposal.Spec.Scope
			d.Spec.From, d.Spec.To = after(prior), prior.Proposal.Spec.To
			m.Accounts = prior.Proposal.Binding.Accounts
		}
		_, err = f.r.ProposeDraft(id, "maker", "Synthetic", d)
	case 5, 6:
		kind = "approve"
		if len(records) > 0 {
			record := records[rnd.Intn(len(records))]
			actor := "checker"
			if rnd.Intn(8) == 0 {
				actor = "maker"
			}
			_, err = f.r.Approve("ws", record.Proposal.ID, record.Digest, actor, "Independent review")
			if err == nil && record.State == Pending && record.Proposal.Supersedes != nil {
				reached["superseding/"+record.Proposal.Kind]++
			}
		}
	case 7:
		kind = "revoke"
		if len(records) > 0 && rnd.Intn(3) == 0 {
			record := records[rnd.Intn(len(records))]
			_, err = f.r.Revoke("ws", record.Proposal.ID, record.Digest, "revoker", "Stop")
		}
	default:
		kind = "link"
		if binding := pick(KindBinding); binding != nil {
			start := month(1 + rnd.Intn(8))
			run := Run{ID: fmt.Sprintf("run-%d", rnd.Intn(4)), Closed: true, Effective: true, Provider: "azure", Account: binding.Proposal.Binding.Accounts[0], SourceVersion: "v1", MappingRevision: "m1", From: start, To: start.AddDate(0, 1, 0)}
			_, err = f.r.RecordLink(binding.Proposal.Spec.Scope, "consumer", run, rnd.Intn(2) == 0)
		}
	}
	reached[kind+"/"+kindOf(err)]++
	f.now = f.now.Add(time.Duration(rnd.Intn(3*24)) * time.Hour)
}

func TestRandomHistoriesRestoreToTheLiveState(t *testing.T) {
	reached := map[string]int{}
	for seed := int64(1); seed <= 4000; seed++ {
		rnd := rand.New(rand.NewSource(seed))
		f, recorder := journaled(t)
		steps := 10 + rnd.Intn(30)
		for step := 0; step < steps; step++ {
			randomStep(t, f, rnd, step, reached)
		}
		ops := recorder.ops
		again, ports, err := restoredFrom(t, ops, 40)
		if err != nil || ports.calls != 0 {
			t.Fatalf("seed %d: an accepted history does not restore: %v (port calls %d)", seed, err, ports.calls)
		}
		if dump(t, again) != dump(t, f.r) {
			t.Fatalf("seed %d: the restored registry differs from the live one", seed)
		}
		reached["replay"]++
		if len(ops) == 0 {
			continue
		}
		if _, _, err = restoredFrom(t, ops[:rnd.Intn(len(ops)+1)], 40); err != nil {
			t.Fatalf("seed %d: a prefix does not restore: %v", seed, err)
		}
		index := rnd.Intn(len(ops))
		refused := func(name string, broken []Op) {
			t.Helper()
			r, _, err := restoredFrom(t, broken, 40)
			if !errors.Is(err, ErrConfig) || !r.Failed() {
				t.Fatalf("seed %d: a journal with %s at %d (%s) restores: %v", seed, name, index, ops[index].Kind, err)
			}
			reached["corrupt:"+name]++
		}
		refused("a duplicate", append(append([]Op{}, ops[:index+1]...), ops[index:]...))
		for later := index + 1; later < len(ops); later++ {
			if ops[later].At.After(ops[index].At) {
				broken := append([]Op{}, ops...)
				broken[index], broken[later] = broken[later], broken[index]
				refused("an earlier time", broken)
				break
			}
		}
		broken := append([]Op{}, ops...)
		broken[index].Workspace = "ws2"
		refused("another workspace", broken)
		broken = append([]Op{}, ops...)
		broken[index].Digest = strings.Repeat("e", 64)
		refused("another digest", broken)
	}
	for key, least := range map[string]int{"replay": 4000, "draft/ok": 6000, "template/ok": 3000, "binding/ok": 5000, "propose/ok": 2000, "approve/ok": 15000, "revoke/ok": 1500, "link/ok": 1500,
		"approve/" + kindOf(ErrConflict): 500, "approve/" + kindOf(ErrRejected): 500, "link/" + kindOf(ErrConflict): 150, "superseding/policy": 500, "superseding/template": 150, "superseding/binding": 150, "corrupt:a duplicate": 3900, "corrupt:an earlier time": 1000, "corrupt:another digest": 3900} {
		if reached[key] < least {
			t.Errorf("%s reached %d times, want at least %d (%v)", key, reached[key], least, reached)
		}
	}
}

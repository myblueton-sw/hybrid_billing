package shareuse

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"
)

var (
	may    = time.Date(2026, 5, 1, 0, 0, 0, 0, time.UTC)
	june   = time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC)
	charge = Consumer{Kind: ChargeBasis, ID: "candidate-1"}
	sale   = Consumer{Kind: CostOfSale, ID: "sale-1"}
	whole  = Consumer{Kind: PoolBalance, ID: "balance-1"}
	gone   = Stranded{ConsumerMissing: true, ClaimsClear: true}
)

func valid(id string) bool { return id != "" }

func uses(consumer Consumer, pool string, version int, targets ...string) []*Use {
	out := []*Use{}
	for _, target := range targets {
		out = append(out, &Use{Pool: pool, Version: version, Start: may, End: june, Target: target, Consumer: consumer, Sequence: uint64(version) * 10, Actor: "operator-1"})
	}
	return out
}

func take(t *testing.T, b Book[Key], made []*Use) {
	t.Helper()
	if err := b.JudgeUse(made); err != nil {
		t.Fatal(err)
	}
	b.ApplyUse(made)
	if err := b.Audit(valid); err != nil {
		t.Fatal(err)
	}
}

func want(t *testing.T, err, target error, what string) {
	t.Helper()
	if err != target {
		t.Fatalf("%s: got %v, want %v", what, err, target)
	}
}

func TestTheErrorsAndTheirWireNames(t *testing.T) {
	for err, name := range map[error]string{ErrShareInUse: "share_in_use", ErrNotStranded: "invalid_stage", ErrSelfApproval: "self_approval"} {
		if !errors.Is(err, ErrRejected) || !strings.HasSuffix(err.Error(), ": "+name) {
			t.Fatalf("%v", err)
		}
	}
	for _, err := range []error{ErrInvalid, ErrNotFound, ErrConflict} {
		if errors.Is(err, ErrRejected) {
			t.Fatalf("%v", err)
		}
	}
	for _, kind := range []Kind{ChargeBasis, CostOfSale, PoolBalance} {
		if !kind.Known() {
			t.Fatal(kind)
		}
	}
	for _, kind := range []Kind{"", "charge", "Charge_basis"} {
		if kind.Known() {
			t.Fatal(kind)
		}
	}
}

func TestTheJSONNamesArePinned(t *testing.T) {
	for value, text := range map[any]string{
		Consumer{Kind: CostOfSale, ID: "c-1"}:          `{"kind":"cost_of_sale","id":"c-1"}`,
		Stranded{ConsumerMissing: true}:                `{"consumer_missing":true,"claims_clear":false}`,
		Stranded{ClaimsClear: true}:                    `{"consumer_missing":false,"claims_clear":true}`,
		Consumer{Kind: PoolBalance, ID: "reconcile:1"}: `{"kind":"pool_balance","id":"reconcile:1"}`,
	} {
		out, err := json.Marshal(value)
		if err != nil || string(out) != text {
			t.Fatalf("%s %v", out, err)
		}
	}
	if ConsumerEvent != "consumer_event" || ConsumerMissing != "consumer_missing" || ChargeBasis != "charge_basis" || PoolBalance != "pool_balance" {
		t.Fatal("reason or kind names")
	}
}

func TestAKeyIsThePoolPeriodAndTarget(t *testing.T) {
	use := uses(charge, "dc-1", 2, "t1")[0]
	if KeyOf(use) != (Key{"dc-1", may.Unix(), june.Unix(), "t1"}) {
		t.Fatal(KeyOf(use))
	}
	other := *use
	other.Version, other.Consumer, other.Sequence, other.Start = 3, sale, 99, may.In(time.FixedZone("x", 3600))
	if KeyOf(&other) != KeyOf(use) {
		t.Fatal("the version, consumer, sequence or zone changed the key")
	}
	b := New(KeyOf)
	if len(b.Keys) != 0 || len(b.Consumers) != 0 || len(b.Proposals) != 0 || b.Key(use) != KeyOf(use) {
		t.Fatal("a new book is not empty")
	}
}

func TestOneUsePerKeyOfAnyKind(t *testing.T) {
	b := New(KeyOf)
	take(t, b, uses(charge, "dc-1", 1, "t1", "t2"))
	want(t, b.JudgeUse(uses(sale, "dc-1", 1, "t2")), ErrShareInUse, "cost of sale on a used share")
	want(t, b.JudgeUse(uses(sale, "dc-1", 2, "t1")), ErrShareInUse, "another version of the same period")
	want(t, b.JudgeUse(uses(whole, "dc-1", 1, "t1", "t2", "t3")), ErrShareInUse, "a balance over a used share")
	want(t, b.JudgeUse(uses(sale, "dc-1", 1, "t0", "t3", "t4")), nil, "free shares")
	other := uses(sale, "dc-2", 1, "t1")
	want(t, b.JudgeUse(other), nil, "another pool")
	later := uses(sale, "dc-1", 1, "t1")
	later[0].Start, later[0].End = june, june.AddDate(0, 1, 0)
	want(t, b.JudgeUse(later), nil, "another period")
	if use, found := b.At(KeyOf(uses(sale, "dc-1", 1, "t2")[0])); !found || use.Consumer != charge || use.Target != "t2" {
		t.Fatal(use, found)
	}
	if _, found := b.At(KeyOf(uses(sale, "dc-1", 1, "t3")[0])); found {
		t.Fatal("a free share answers a use")
	}
}

func TestAUseIsAllOrNone(t *testing.T) {
	b := New(KeyOf)
	take(t, b, uses(charge, "dc-1", 1, "t2"))
	want(t, b.JudgeUse(uses(sale, "dc-1", 1, "t1", "t2", "t3")), ErrShareInUse, "one share of three in use")
	want(t, b.JudgeUse(uses(sale, "dc-1", 1, "t3", "t4")), nil, "the free shares")
	if len(b.Keys) != 1 || b.Consumers[sale] != nil {
		t.Fatal("a judgement wrote")
	}
	take(t, b, uses(sale, "dc-1", 1, "t1", "t3"))
	if len(b.Keys) != 3 || len(b.Consumers[sale]) != 2 || b.Keys[KeyOf(b.Consumers[sale][1])] != b.Consumers[sale][1] {
		t.Fatal("not all were applied")
	}
}

func TestATakeIsOneConsumerOneVersionInOrder(t *testing.T) {
	b := New(KeyOf)
	want(t, b.JudgeUse(nil), ErrInvalid, "no uses")
	for name, change := range map[string]func([]*Use){
		"two consumers":    func(made []*Use) { made[1].Consumer = sale },
		"two pools":        func(made []*Use) { made[1].Pool = "dc-2" },
		"two versions":     func(made []*Use) { made[1].Version = 2 },
		"two starts":       func(made []*Use) { made[1].Start = may.AddDate(0, 0, 1) },
		"two ends":         func(made []*Use) { made[1].End = june.AddDate(0, 0, 1) },
		"out of order":     func(made []*Use) { made[0].Target, made[1].Target = "t2", "t1" },
		"a target twice":   func(made []*Use) { made[1].Target = "t1" },
		"a later consumer": func(made []*Use) { made[2].Consumer = whole },
	} {
		made := uses(charge, "dc-1", 1, "t1", "t2", "t3")
		change(made)
		want(t, b.JudgeUse(made), ErrInvalid, name)
	}
	take(t, b, uses(charge, "dc-1", 1, "t1"))
	want(t, b.JudgeUse(uses(charge, "dc-1", 1, "t5")), ErrConflict, "a consumer with uses")
}

func TestAConsumerRepeatsOnlyItsOwnTake(t *testing.T) {
	b := New(KeyOf)
	if sequence, repeated, err := b.Repeat(charge, "dc-1", 1, []string{"t1"}); sequence != 0 || repeated || err != nil {
		t.Fatal("a consumer without uses repeats")
	}
	take(t, b, uses(charge, "dc-1", 3, "t1", "t2"))
	if sequence, repeated, err := b.Repeat(charge, "dc-1", 3, []string{"t1", "t2"}); sequence != 30 || !repeated || err != nil {
		t.Fatal(sequence, repeated, err)
	}
	for name, stated := range map[string]struct {
		pool    string
		version int
		targets []string
	}{"fewer": {"dc-1", 3, []string{"t1"}}, "more": {"dc-1", 3, []string{"t1", "t2", "t3"}}, "others": {"dc-1", 3, []string{"t1", "t3"}}, "first other": {"dc-1", 3, []string{"t0", "t2"}},
		"another pool": {"dc-2", 3, []string{"t1", "t2"}}, "another version": {"dc-1", 4, []string{"t1", "t2"}}} {
		if _, repeated, err := b.Repeat(charge, stated.pool, stated.version, stated.targets); !repeated || err != ErrConflict {
			t.Fatalf("%s: %v %v", name, repeated, err)
		}
	}
}

func TestAConsumerEventReleasesItsUses(t *testing.T) {
	b := New(KeyOf)
	out, held := b.JudgeRelease(charge, "server")
	if held || out.Consumer != charge || out.Actor != "server" || out.Reason != ConsumerEvent || out.Uses != nil || out.Proposer != "" {
		t.Fatal(out, held)
	}
	take(t, b, uses(charge, "dc-1", 1, "t1", "t2"))
	take(t, b, uses(sale, "dc-1", 1, "t3"))
	if written, err := b.JudgePropose(charge, gone, "proposer-1"); !written || err != nil {
		t.Fatal(written, err)
	}
	b.ApplyPropose(charge, "proposer-1")
	if _, held := b.JudgeRelease(charge, "server"); !held {
		t.Fatal("a consumer with uses is not held")
	}
	released := b.ApplyRelease(charge, "server")
	if released.Consumer != charge || released.Actor != "server" || released.Reason != ConsumerEvent || released.Proposer != "proposer-1" || released.Approver != "" || len(released.Uses) != 2 || released.Uses[1].Target != "t2" {
		t.Fatal(released)
	}
	if len(b.Keys) != 1 || b.Consumers[charge] != nil || len(b.Proposals) != 0 || b.Consumers[sale] == nil {
		t.Fatal("the release left state or took another consumer")
	}
	if err := b.Audit(valid); err != nil {
		t.Fatal(err)
	}
	take(t, b, uses(whole, "dc-1", 1, "t1", "t2"))
}

func TestTheStrandedReleaseNeedsTwoPeopleAndBothFindings(t *testing.T) {
	b := New(KeyOf)
	_, err := b.JudgePropose(charge, gone, "proposer-1")
	want(t, err, ErrNotFound, "a proposal without uses")
	want(t, b.JudgeApprove(charge, gone, "approver-1"), ErrNotFound, "an approval without uses")
	take(t, b, uses(charge, "dc-1", 1, "t1", "t2"))
	for name, facts := range map[string]Stranded{"the consumer exists": {ClaimsClear: true}, "a claim depends on it": {ConsumerMissing: true}, "neither": {}} {
		_, err := b.JudgePropose(charge, facts, "proposer-1")
		want(t, err, ErrNotStranded, name+" at the proposal")
	}
	want(t, b.JudgeApprove(charge, gone, "approver-1"), ErrRejected, "an approval without a proposal")
	b.ApplyPropose(charge, "proposer-1")
	if written, err := b.JudgePropose(charge, gone, "proposer-1"); written || err != nil {
		t.Fatal("a repeated proposal writes", written, err)
	}
	if written, err := b.JudgePropose(charge, gone, "proposer-2"); written || err != ErrConflict {
		t.Fatal("a second proposer", written, err)
	}
	want(t, b.JudgeApprove(charge, gone, "proposer-1"), ErrSelfApproval, "the proposer approves")
	for name, facts := range map[string]Stranded{"the consumer exists": {ClaimsClear: true}, "a claim depends on it": {ConsumerMissing: true}} {
		want(t, b.JudgeApprove(charge, facts, "approver-1"), ErrNotStranded, name+" at the approval")
	}
	want(t, b.JudgeApprove(charge, gone, "approver-1"), nil, "another person")
	release := b.ApplyApprove(charge, "approver-1")
	if release.Consumer != charge || release.Actor != "approver-1" || release.Proposer != "proposer-1" || release.Approver != "approver-1" || release.Reason != ConsumerMissing || len(release.Uses) != 2 {
		t.Fatal(release)
	}
	if len(b.Keys) != 0 || len(b.Consumers) != 0 || len(b.Proposals) != 0 {
		t.Fatal("the approval left state")
	}
}

func TestOnlyTheProposerCancels(t *testing.T) {
	b := New(KeyOf)
	_, err := b.JudgeCancel(charge, "proposer-1")
	want(t, err, ErrNotFound, "a cancel without uses")
	take(t, b, uses(charge, "dc-1", 1, "t1"))
	if written, err := b.JudgeCancel(charge, "proposer-1"); written || err != nil {
		t.Fatal("a cancel without a proposal writes", written, err)
	}
	b.ApplyPropose(charge, "proposer-1")
	if written, err := b.JudgeCancel(charge, "other-1"); written || err != ErrRejected {
		t.Fatal("another actor cancels", written, err)
	}
	if written, err := b.JudgeCancel(charge, "proposer-1"); !written || err != nil {
		t.Fatal(written, err)
	}
	b.ApplyCancel(charge)
	if _, found := b.Proposals[charge]; found || b.Consumers[charge] == nil {
		t.Fatal("the cancel kept the proposal or dropped the uses")
	}
	b.ApplyPropose(charge, "proposer-2")
	want(t, b.JudgeApprove(charge, gone, "proposer-1"), nil, "the first proposer approves the second proposal")
}

func TestAReadIsACopy(t *testing.T) {
	b := New(KeyOf)
	if out, proposer, found := b.Of(charge); out != nil || proposer != "" || found {
		t.Fatal("a consumer without uses reads")
	}
	take(t, b, uses(charge, "dc-1", 1, "t1", "t2"))
	b.ApplyPropose(charge, "proposer-1")
	out, proposer, found := b.Of(charge)
	if !found || proposer != "proposer-1" || len(out) != 2 || out[0].Target != "t1" || out[1].Target != "t2" {
		t.Fatal(out, proposer, found)
	}
	out[0].Target = "x"
	use, _ := b.At(KeyOf(b.Consumers[charge][0]))
	use.Version = 9
	if b.Consumers[charge][0].Target != "t1" || b.Consumers[charge][0].Version != 1 {
		t.Fatal("a read shares the stored use")
	}
}

func TestTheAuditFindsABrokenBook(t *testing.T) {
	for name, breakIt := range map[string]func(b Book[Key]){
		"a consumer without uses": func(b Book[Key]) { b.Consumers[whole] = []*Use{} },
		"a consumer over two pools": func(b Book[Key]) {
			use := *b.Consumers[charge][0]
			use.Pool, use.Target = "dc-2", "t9"
			b.Consumers[charge] = append(b.Consumers[charge], &use)
			b.Keys[KeyOf(&use)] = &use
		},
		"a consumer over two versions": func(b Book[Key]) {
			use := *b.Consumers[charge][0]
			use.Version, use.Target = 2, "t9"
			b.Consumers[charge] = append(b.Consumers[charge], &use)
			b.Keys[KeyOf(&use)] = &use
		},
		"targets out of order": func(b Book[Key]) {
			use := *b.Consumers[charge][0]
			use.Target = "t0"
			b.Consumers[charge] = append(b.Consumers[charge], &use)
			b.Keys[KeyOf(&use)] = &use
		},
		"a target twice": func(b Book[Key]) {
			use := *b.Consumers[charge][1]
			b.Consumers[charge] = append(b.Consumers[charge], &use)
			b.Keys[Key{Target: "spare"}] = &use
		},
		"a key without its use": func(b Book[Key]) { b.Keys[Key{Target: "x"}] = b.Consumers[charge][0] },
		"a use without its key": func(b Book[Key]) { delete(b.Keys, KeyOf(b.Consumers[charge][0])) },
		"a key holding a copy": func(b Book[Key]) {
			use := *b.Consumers[charge][0]
			b.Keys[KeyOf(&use)] = &use
		},
		"a key holding another use":     func(b Book[Key]) { b.Keys[KeyOf(b.Consumers[charge][0])] = b.Consumers[sale][0] },
		"a use under another consumer":  func(b Book[Key]) { b.Consumers[charge][0].Consumer = sale },
		"a proposal without uses":       func(b Book[Key]) { b.Proposals[whole] = "a" },
		"a proposal without a proposer": func(b Book[Key]) { b.Proposals[charge] = "" },
	} {
		b := New(KeyOf)
		take(t, b, uses(charge, "dc-1", 1, "t1", "t2"))
		take(t, b, uses(sale, "dc-1", 1, "t3"))
		b.ApplyPropose(sale, "a")
		if err := b.Audit(valid); err != nil {
			t.Fatal(err)
		}
		breakIt(b)
		if err := b.Audit(valid); err == nil {
			t.Errorf("%s: the audit passed", name)
		}
	}
}

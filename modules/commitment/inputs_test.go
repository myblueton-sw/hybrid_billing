package commitment

import (
	"errors"
	"strings"
	"sync"
	"testing"
)

type fakeRights struct {
	mu      sync.Mutex
	granted map[string]bool
	fail    bool
	asked   []string
	during  func()
}

func (f *fakeRights) Holds(workspace, actor, right string) (bool, error) {
	if f.during != nil {
		during := f.during
		f.during = nil
		during()
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.asked = append(f.asked, workspace+"/"+actor+"/"+right)
	if f.fail {
		return false, errors.New("down")
	}
	return f.granted[workspace+"/"+actor+"/"+right], nil
}

func (f *fakeRights) set(workspace, actor, right string, held bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.granted[workspace+"/"+actor+"/"+right] = held
}

type fakeAccounts struct {
	mu        sync.Mutex
	customers map[string]string
	moved     map[string]string
	fail      bool
	asked     []string
}

func (f *fakeAccounts) Customer(workspace, account, day string) (string, bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.asked = append(f.asked, workspace+"/"+account+"/"+day)
	if f.fail {
		return "", false, errors.New("down")
	}
	if customer, ok := f.moved[workspace+"/"+account+"/"+day]; ok {
		return customer, customer != "", nil
	}
	customer, ok := f.customers[workspace+"/"+account]
	return customer, ok, nil
}

func portsFor(workspace string) (Ports, *fakeRights, *fakeAccounts) {
	rights := &fakeRights{granted: map[string]bool{}}
	for _, right := range []string{RightAuthor, RightApprove} {
		rights.set(workspace, "alice", right, true)
		rights.set(workspace, "bob", right, true)
	}
	accounts := &fakeAccounts{customers: map[string]string{workspace + "/acct-a": "A", workspace + "/acct-b": "B"}, moved: map[string]string{}}
	return Ports{Rights: rights, Accounts: accounts}, rights, accounts
}

func attributionInput(number int, from, to string) Input {
	return Input{Kind: InputAttribution, Provider: "aws", Payer: "payer-1", Number: number, From: from, To: to, Attribution: accounts(), Author: "alice"}
}

func allocationInput(number int, from, to string) Input {
	return Input{Kind: InputAllocation, Provider: "aws", Payer: "payer-1", Number: number, From: from, To: to, Allocation: bear(BearProRataUsed, ""), Author: "alice"}
}

func saleInput(number int, from, to string) Input {
	return Input{Kind: InputSale, Provider: "aws", Payer: "payer-1", Number: number, From: from, To: to, Sales: []SalePolicy{share("B", "0.5"), costPlus("A", "0.1", false)}, Author: "alice"}
}

func inputsReady(t *testing.T) (*Registry, Ports, *fakeRights, *fakeAccounts) {
	t.Helper()
	r := open(t)
	record(t, r, commitmentOf("ri-1", PaymentAll, "1200", RecoveryCharged))
	ports, rights, accounts := portsFor("ws")
	return r, ports, rights, accounts
}

func proposed(t *testing.T, r *Registry, ports Ports, in Input) InputView {
	t.Helper()
	view, err := r.ProposeInput("ws", in, ports)
	if err != nil {
		t.Fatalf("propose %s %d: %v", in.Kind, in.Number, err)
	}
	return view
}

func approveInput(r *Registry, ports Ports, view InputView, approver string) (InputView, error) {
	return r.ApproveInput("ws", view.Kind, view.Provider, view.Payer, view.Number, view.Digest, approver, ports)
}

func TestInputVersionsAreTwoPerson(t *testing.T) {
	r, ports, _, _ := inputsReady(t)
	for _, in := range []Input{attributionInput(1, "2026-01", "2026-06"), allocationInput(1, "2026-01", "2026-12"), saleInput(1, "2026-01", "2026-12")} {
		view := proposed(t, r, ports, in)
		if view.Status != InputPending || view.Approver != "" {
			t.Fatalf("%s proposed as %+v", in.Kind, view)
		}
		if _, err := approveInput(r, ports, view, "alice"); kind(err) != "rejected" {
			t.Fatalf("%s self-approval: %v", in.Kind, err)
		}
		done, err := approveInput(r, ports, view, "bob")
		if err != nil || done.Status != InputApproved || done.Approver != "bob" || done.Digest != view.Digest {
			t.Fatalf("%s approval: %+v %v", in.Kind, done, err)
		}
		again, err := approveInput(r, ports, view, "bob")
		if err != nil || again.ApprovedAt != done.ApprovedAt {
			t.Fatalf("%s repeat: %+v %v", in.Kind, again, err)
		}
		if _, err := approveInput(r, ports, view, "carol"); kind(err) != "conflict" {
			t.Fatalf("%s second approver: %v", in.Kind, err)
		}
	}
	got, err := r.Inputs("ws", "aws", "payer-1", "2026-03")
	if err != nil || len(got.Inputs) != 3 || len(got.Missing) != 0 {
		t.Fatalf("inputs in force: %+v %v", got, err)
	}
	if got.Inputs[2].Sales[0].Customer != "A" || got.Inputs[2].Sales[0].Fee != "0.1" {
		t.Fatalf("sales sorted and formed: %+v", got.Inputs[2].Sales)
	}
	later, err := r.Inputs("ws", "aws", "payer-1", "2026-07")
	if err != nil || len(later.Inputs) != 2 || strings.Join(later.Missing, ",") != InputAttribution {
		t.Fatalf("a month without attribution lists it missing: %+v %v", later, err)
	}
}

func TestInputOverlapIsRefused(t *testing.T) {
	r, ports, _, _ := inputsReady(t)
	first := proposed(t, r, ports, allocationInput(1, "2026-01", "2026-06"))
	if _, err := approveInput(r, ports, first, "bob"); err != nil {
		t.Fatal(err)
	}
	overlapping := proposed(t, r, ports, allocationInput(2, "2026-06", "2026-09"))
	if _, err := approveInput(r, ports, overlapping, "bob"); refusal(err) != ReasonInputOverlap {
		t.Fatalf("overlap: %v", err)
	}
	if _, err := r.WithdrawInput("ws", InputAllocation, "aws", "payer-1", 2, "bob"); kind(err) != "rejected" {
		t.Fatalf("withdraw by another person: %v", err)
	}
	if view, err := r.WithdrawInput("ws", InputAllocation, "aws", "payer-1", 2, "alice"); err != nil || view.Status != InputWithdrawn {
		t.Fatalf("withdraw: %+v %v", view, err)
	}
	if _, err := approveInput(r, ports, overlapping, "bob"); kind(err) != "rejected" {
		t.Fatalf("approve withdrawn: %v", err)
	}
	if _, err := r.WithdrawInput("ws", InputAllocation, "aws", "payer-1", 1, "alice"); kind(err) != "rejected" {
		t.Fatalf("withdraw approved: %v", err)
	}
	next := proposed(t, r, ports, allocationInput(3, "2026-07", "2026-12"))
	if _, err := approveInput(r, ports, next, "bob"); err != nil {
		t.Fatalf("adjacent: %v", err)
	}
	other := proposed(t, r, ports, saleInput(1, "2026-03", "2026-03"))
	if _, err := approveInput(r, ports, other, "bob"); err != nil {
		t.Fatalf("another kind never overlaps: %v", err)
	}
}

func TestARightRevokedBeforeApprovalIsRefused(t *testing.T) {
	r, ports, rights, _ := inputsReady(t)
	view := proposed(t, r, ports, allocationInput(1, "2026-01", "2026-12"))
	rights.set("ws", "bob", RightApprove, false)
	if _, err := approveInput(r, ports, view, "bob"); refusal(err) != ReasonRightMissing {
		t.Fatalf("revoked: %v", err)
	}
	rights.set("ws", "bob", RightApprove, true)
	rights.set("other", "carol", RightApprove, true)
	if _, err := approveInput(r, ports, view, "carol"); refusal(err) != ReasonRightMissing {
		t.Fatalf("a right in another workspace: %v", err)
	}
	rights.fail = true
	if _, err := approveInput(r, ports, view, "bob"); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("rights port down: %v", err)
	}
	if _, err := r.ProposeInput("ws", saleInput(1, "2026-01", "2026-12"), ports); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("propose with the port down: %v", err)
	}
	rights.fail = false
	rights.set("ws", "alice", RightAuthor, false)
	if _, err := r.ProposeInput("ws", saleInput(1, "2026-01", "2026-12"), ports); refusal(err) != ReasonRightMissing {
		t.Fatalf("author without right: %v", err)
	}
	if _, err := r.ProposeInput("ws", saleInput(1, "2026-01", "2026-12"), Ports{}); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("no rights port: %v", err)
	}
	versions, _ := r.InputVersions("ws", InputAllocation, "aws", "payer-1")
	if len(versions) != 1 || versions[0].Status != InputPending {
		t.Fatalf("a refused approval writes nothing: %+v", versions)
	}
	sales, _ := r.InputVersions("ws", InputSale, "aws", "payer-1")
	if len(sales) != 0 {
		t.Fatalf("a refused proposal writes nothing: %+v", sales)
	}
	for _, asked := range rights.asked {
		if !strings.HasPrefix(asked, "ws/") {
			t.Fatalf("rights asked outside the workspace: %s", asked)
		}
	}
}

func TestAttributionIsCheckedOnTheFirstAndLastDayOfEveryMonth(t *testing.T) {
	r, ports, _, accts := inputsReady(t)
	view := proposed(t, r, ports, attributionInput(1, "2026-01", "2026-03"))
	accts.moved["ws/acct-b/2026-02-28"] = "C"
	if _, err := approveInput(r, ports, view, "bob"); refusal(err) != ReasonAttributionMismatch {
		t.Fatalf("last day elsewhere: %v", err)
	}
	accts.moved = map[string]string{"ws/acct-a/2026-03-01": ""}
	if _, err := approveInput(r, ports, view, "bob"); refusal(err) != ReasonAttributionMismatch {
		t.Fatalf("first day without a relationship: %v", err)
	}
	accts.moved = map[string]string{}
	accts.fail = true
	if _, err := approveInput(r, ports, view, "bob"); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("accounts port down: %v", err)
	}
	accts.fail = false
	accts.asked = nil
	if _, err := r.ApproveInput("ws", InputAttribution, "aws", "payer-1", 1, view.Digest, "bob", Ports{Rights: ports.Rights}); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("no accounts port: %v", err)
	}
	done, err := approveInput(r, ports, view, "bob")
	if err != nil || done.Status != InputApproved {
		t.Fatalf("matching hierarchy: %+v %v", done, err)
	}
	want := map[string]bool{}
	for _, account := range []string{"acct-a", "acct-b"} {
		for _, day := range []string{"2026-01-01", "2026-01-31", "2026-02-01", "2026-02-28", "2026-03-01", "2026-03-31"} {
			want["ws/"+account+"/"+day] = true
		}
	}
	if len(accts.asked) != len(want) {
		t.Fatalf("asked %v", accts.asked)
	}
	for _, asked := range accts.asked {
		if !want[asked] {
			t.Fatalf("unexpected ask %s", asked)
		}
	}
}

func TestAnotherWorkspaceRelationshipDoesNotMatch(t *testing.T) {
	r, ports, _, accts := inputsReady(t)
	accts.customers = map[string]string{"other/acct-a": "A", "other/acct-b": "B"}
	view := proposed(t, r, ports, attributionInput(1, "2026-01", "2026-01"))
	if _, err := approveInput(r, ports, view, "bob"); refusal(err) != ReasonAttributionMismatch {
		t.Fatalf("other workspace relationship: %v", err)
	}
	if _, err := r.Inputs("other", "aws", "payer-1", "2026-01"); kind(err) != "not_found" {
		t.Fatalf("other workspace read: %v", err)
	}
	if _, err := r.ApproveInput("other", InputAttribution, "aws", "payer-1", 1, view.Digest, "bob", ports); kind(err) != "not_found" {
		t.Fatalf("other workspace approve: %v", err)
	}
	if _, err := r.ProposeInput("ws", Input{Kind: InputSale, Provider: "aws", Payer: "payer-9", Number: 1, From: "2026-01", To: "2026-01", Sales: []SalePolicy{share("A", "0.5")}, Author: "alice"}, ports); kind(err) != "not_found" {
		t.Fatalf("unknown payer: %v", err)
	}
}

func TestInputFormsAndRepeats(t *testing.T) {
	r, ports, _, _ := inputsReady(t)
	bad := []Input{
		{Kind: "other", Provider: "aws", Payer: "payer-1", Number: 1, From: "2026-01", To: "2026-01", Author: "alice"},
		func() Input { in := allocationInput(1, "2026-02", "2026-01"); return in }(),
		func() Input { in := allocationInput(0, "2026-01", "2026-01"); return in }(),
		func() Input { in := allocationInput(1, "2026-01", "2026-01"); in.Author = ""; return in }(),
		func() Input { in := allocationInput(1, "2026-01", "2026-01"); in.Attribution = accounts(); return in }(),
		func() Input {
			in := allocationInput(1, "2026-01", "2026-01")
			in.Sales = []SalePolicy{share("A", "0.5")}
			return in
		}(),
		func() Input {
			in := allocationInput(1, "2026-01", "2026-01")
			in.Allocation.Bearing = "nobody"
			return in
		}(),
		func() Input {
			in := attributionInput(1, "2026-01", "2026-01")
			in.Allocation = bear(BearProRataUsed, "")
			return in
		}(),
		func() Input {
			in := attributionInput(1, "2026-01", "2026-01")
			in.Sales = []SalePolicy{share("A", "0.5")}
			return in
		}(),
		func() Input {
			in := attributionInput(1, "2026-01", "2026-01")
			in.Attribution.Mappings = append(in.Attribution.Mappings, Mapping{Account: "acct-a", Customer: "C"})
			return in
		}(),
		func() Input { in := saleInput(1, "2026-01", "2026-01"); in.Sales = nil; return in }(),
		func() Input {
			in := saleInput(1, "2026-01", "2026-01")
			in.Allocation = bear(BearProRataUsed, "")
			return in
		}(),
		func() Input { in := saleInput(1, "2026-01", "2026-01"); in.Attribution = accounts(); return in }(),
		func() Input {
			in := saleInput(1, "2026-01", "2026-01")
			in.Sales = append(in.Sales, share("A", "0.2"))
			return in
		}(),
		func() Input { in := saleInput(1, "2026-01", "2026-01"); in.Sales[0].Share = "1.5"; return in }(),
	}
	for i, in := range bad {
		if _, err := r.ProposeInput("ws", in, ports); kind(err) != "invalid" {
			t.Fatalf("form %d: %v", i, err)
		}
	}
	if _, err := r.ProposeInput("ws", allocationInput(1, "2026-01", "2036-01"), ports); kind(err) != "limit" {
		t.Fatalf("span: %v", err)
	}
	if _, err := r.ProposeInput("ws", allocationInput(1, "2026-01", "2035-12"), ports); err != nil {
		t.Fatalf("ten years: %v", err)
	}
	if _, err := r.ProposeInput("ws", allocationInput(1, "2026-01", "2035-12"), ports); err != nil {
		t.Fatalf("identical repeat: %v", err)
	}
	if _, err := r.ProposeInput("ws", allocationInput(1, "2026-01", "2026-12"), ports); kind(err) != "conflict" {
		t.Fatalf("changed repeat: %v", err)
	}
	if _, err := r.ProposeInput("ws", allocationInput(2, "2036-01", "2036-12"), ports); kind(err) != "conflict" {
		t.Fatalf("a second pending version: %v", err)
	}
	if _, err := r.ProposeInput("ws", allocationInput(3, "2036-01", "2036-12"), ports); kind(err) != "rejected" {
		t.Fatalf("a gap in numbers: %v", err)
	}
	many := attributionInput(1, "2026-01", "2026-01")
	for i := 0; i < 4; i++ {
		many.Attribution.Mappings = append(many.Attribution.Mappings, Mapping{Account: "x-" + string(rune('a'+i)), Customer: "X"})
	}
	if _, err := r.ProposeInput("ws", many, ports); kind(err) != "limit" {
		t.Fatalf("mappings over the customer limit: %v", err)
	}
	crowded := saleInput(1, "2026-01", "2026-01")
	for _, name := range []string{"C", "D", "E"} {
		crowded.Sales = append(crowded.Sales, share(name, "0.5"))
	}
	if _, err := r.ProposeInput("ws", crowded, ports); kind(err) != "limit" {
		t.Fatalf("sales over the customer limit: %v", err)
	}
	reordered := attributionInput(1, "2026-01", "2026-01")
	reordered.Attribution.Mappings = []Mapping{reordered.Attribution.Mappings[1], reordered.Attribution.Mappings[0]}
	a := proposed(t, r, ports, attributionInput(1, "2026-01", "2026-01"))
	b := proposed(t, r, ports, reordered)
	if a.Digest != b.Digest {
		t.Fatal("mapping order changes the digest")
	}
	if _, err := r.ApproveInput("ws", InputAllocation, "aws", "payer-1", 9, a.Digest, "bob", ports); kind(err) != "not_found" {
		t.Fatalf("missing version: %v", err)
	}
	if _, err := r.ApproveInput("ws", InputAttribution, "aws", "payer-1", 1, strings.Repeat("0", 64), "bob", ports); refusal(err) != ReasonEvidenceStale {
		t.Fatalf("approval of other content: %v", err)
	}
}

func TestStalePinnedInputsAreRefused(t *testing.T) {
	r, ports, _, _ := inputsReady(t)
	pinsOf := func() []InputPin {
		got, err := r.Inputs("ws", "aws", "payer-1", "2026-08")
		if err != nil {
			t.Fatal(err)
		}
		pins := []InputPin{}
		for _, view := range got.Inputs {
			pins = append(pins, InputPin{Kind: view.Kind, Number: view.Number, Digest: view.Digest})
		}
		return pins
	}
	first := proposed(t, r, ports, allocationInput(1, "2026-01", "2026-06"))
	if _, err := approveInput(r, ports, first, "bob"); err != nil {
		t.Fatal(err)
	}
	empty := pinsOf()
	if len(empty) != 0 {
		t.Fatalf("pins: %+v", empty)
	}
	if err := r.CheckInputs("ws", "aws", "payer-1", "2026-08", empty); err != nil {
		t.Fatalf("nothing in force matches nothing: %v", err)
	}
	second := proposed(t, r, ports, allocationInput(2, "2026-07", "2026-12"))
	if err := r.CheckInputs("ws", "aws", "payer-1", "2026-08", empty); err != nil {
		t.Fatalf("a pending version is not in force: %v", err)
	}
	if _, err := approveInput(r, ports, second, "bob"); err != nil {
		t.Fatal(err)
	}
	if err := r.CheckInputs("ws", "aws", "payer-1", "2026-08", empty); refusal(err) != ReasonEvidenceStale {
		t.Fatalf("a newly approved input: %v", err)
	}
	pins := pinsOf()
	if err := r.CheckInputs("ws", "aws", "payer-1", "2026-08", pins); err != nil {
		t.Fatalf("current pins: %v", err)
	}
	for i, change := range []func(*InputPin){
		func(p *InputPin) { p.Number = 1 },
		func(p *InputPin) { p.Digest = first.Digest },
		func(p *InputPin) { p.Kind = InputSale },
	} {
		changed := append([]InputPin{}, pins...)
		change(&changed[0])
		if err := r.CheckInputs("ws", "aws", "payer-1", "2026-08", changed); refusal(err) != ReasonEvidenceStale {
			t.Fatalf("change %d: %v", i, err)
		}
	}
	if err := r.CheckInputs("ws", "aws", "payer-1", "2026-08", append(pins, pins[0])); refusal(err) != ReasonEvidenceStale {
		t.Fatalf("extra pin: %v", err)
	}
}

func TestConcurrentApprovalsLeaveOneApprover(t *testing.T) {
	for round := 0; round < 20; round++ {
		r, ports, rights, _ := inputsReady(t)
		rights.set("ws", "carol", RightApprove, true)
		view := proposed(t, r, ports, saleInput(1, "2026-01", "2026-06"))
		var errs [2]error
		race(func() { _, errs[0] = approveInput(r, ports, view, "bob") }, func() { _, errs[1] = approveInput(r, ports, view, "carol") })
		ok := 0
		for _, err := range errs {
			if err == nil {
				ok++
			} else if kind(err) != "conflict" && refusal(err) != ReasonEvidenceStale {
				t.Fatalf("race: %v", err)
			}
		}
		versions, _ := r.InputVersions("ws", InputSale, "aws", "payer-1")
		if ok != 1 || len(versions) != 1 || versions[0].Status != InputApproved {
			t.Fatalf("one approval wins: %v %+v", errs, versions)
		}
	}
}

const pinnedInputPrint = "3f548169e353338d664225b899348758b7ab969ee81320ca24c66904de452c02"

func TestTheInputPrintIsPinned(t *testing.T) {
	in := allocationInput(1, "2026-01", "2026-12")
	if got := inputDigest("ws", in); got != pinnedInputPrint {
		t.Fatalf("input print %s", got)
	}
	if inputDigest("other", in) == pinnedInputPrint {
		t.Fatal("workspace not printed")
	}
}

func TestAWithdrawalBetweenTheChecksIsStale(t *testing.T) {
	r, ports, rights, _ := inputsReady(t)
	view := proposed(t, r, ports, allocationInput(1, "2026-01", "2026-12"))
	rights.during = func() {
		if _, err := r.WithdrawInput("ws", InputAllocation, "aws", "payer-1", 1, "alice"); err != nil {
			t.Error(err)
		}
	}
	if _, err := approveInput(r, ports, view, "bob"); refusal(err) != ReasonEvidenceStale {
		t.Fatalf("withdrawn while the right was asked: %v", err)
	}
	versions, _ := r.InputVersions("ws", InputAllocation, "aws", "payer-1")
	if versions[0].Status != InputWithdrawn || versions[0].Approver != "" {
		t.Fatalf("stays withdrawn: %+v", versions[0])
	}
}

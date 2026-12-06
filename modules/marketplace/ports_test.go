package marketplace

import (
	"errors"
	"math/rand"
	"reflect"
	"sort"
	"strings"
	"testing"
)

type accountsFunc func(workspace, account, day string) (string, bool, error)

func (f accountsFunc) Customer(workspace, account, day string) (string, bool, error) {
	return f(workspace, account, day)
}

type reconcileFunc func(workspace, provider, account, month, currency string) (ReconcileAnswer, error)

func (f reconcileFunc) Ready(workspace, provider, account, month, currency string) (ReconcileAnswer, error) {
	return f(workspace, provider, account, month, currency)
}

type usageFunc func(workspace, provider, account, month string) (bool, string, string, error)

func (f usageFunc) Counted(workspace, provider, account, month string) (bool, string, string, error) {
	return f(workspace, provider, account, month)
}

type contractsFunc func(workspace, contract, day string) (string, bool, error)

func (f contractsFunc) StateOn(workspace, contract, day string) (string, bool, error) {
	return f(workspace, contract, day)
}

type portLog struct{ calls []string }

func (l *portLog) add(parts ...string) { l.calls = append(l.calls, strings.Join(parts, " ")) }

func testPorts(log *portLog, days map[string]string) Ports {
	return Ports{
		Accounts: accountsFunc(func(workspace, account, day string) (string, bool, error) {
			log.add("customer", workspace, account, day)
			switch {
			case account == "acct-1":
				return "cust-1", true, nil
			case account == "acct-2" && day == "2026-03-01":
				return "cust-2", true, nil
			case account == "acct-2":
				return "cust-3", true, nil
			}
			return "", false, nil
		}),
		Reconciliation: reconcileFunc(func(workspace, provider, account, month, currency string) (ReconcileAnswer, error) {
			log.add("ready", workspace, provider, account, month, currency)
			return ReconcileAnswer{Ready: true, Runs: []ReconcileRun{{ID: "run-b", Verdict: "matched"}, {ID: "run-a", Verdict: "matched"}},
				PurchaseLines: []PurchaseLine{{Category: "software", Amount: "800.00", Currency: "USD"}}}, nil
		}),
		Usage: usageFunc(func(workspace, provider, account, month string) (bool, string, string, error) {
			log.add("counted", workspace, provider, account, month)
			if account == "acct-1" {
				return true, "norm-1", "man-1", nil
			}
			return false, "", "", nil
		}),
		Contracts: contractsFunc(func(workspace, contract, day string) (string, bool, error) {
			log.add("contract", workspace, contract, day)
			state, found := days[day]
			return state, found, nil
		}),
	}
}

func accountLine(source, account string) Line {
	l := line(source, KindSoftware, "100", notApplied())
	l.Account = account
	return l
}

func portRegistry(t testing.TB) *Registry {
	t.Helper()
	r := settlementRegistry(t)
	write(t, r, "tx-1", "2026-03", 1, lines(accountLine("a", "acct-2"), accountLine("b", "acct-1"), accountLine("c", "acct-1")))
	sealed(t, r, "tx-1", "2026-03", 1)
	tx := deal("tx-1", RoleReseller, ChannelMarketplace, TypePrivate, CollectorMSP)
	v := nextVersion(tx, 2, "2026-02")
	v.Contract = "ctr-1"
	approveVersion(t, r, v)
	return r
}

var activeMonth = map[string]string{"2026-03-01": ContractActive, "2026-03-31": ContractActive}

func TestAskGathersEveryPortAnswer(t *testing.T) {
	r := portRegistry(t)
	log := &portLog{}
	a, err := r.Ask(testPorts(log, activeMonth), "ws", "tx-1", "2026-03")
	if err != nil {
		t.Fatal(err)
	}
	runs := []ReconcileRun{{ID: "run-a", Verdict: "matched"}, {ID: "run-b", Verdict: "matched"}}
	reconcile := ReconcileAnswer{Ready: true, Runs: runs, PurchaseLines: []PurchaseLine{{Category: "software", Amount: "800", Currency: "USD"}}}
	want := Answers{Workspace: "ws", Transaction: "tx-1", Month: "2026-03", Provider: "aws", Currency: "USD", Contract: "ctr-1", ContractState: ContractActive,
		Accounts: []AccountAnswer{{Account: "acct-1", Customer: "cust-1", Mapped: true, Reconcile: reconcile, Counted: true, Run: "norm-1", Manifest: "man-1"},
			{Account: "acct-2", Reconcile: reconcile}}}
	if !reflect.DeepEqual(a, want) {
		t.Fatalf("answers:\n%+v\nwant\n%+v", a, want)
	}
	calls := append([]string{}, log.calls...)
	sort.Strings(calls)
	wantCalls := []string{"contract ws ctr-1 2026-03-01", "contract ws ctr-1 2026-03-31", "counted ws aws acct-1 2026-03", "counted ws aws acct-2 2026-03",
		"customer ws acct-1 2026-03-01", "customer ws acct-1 2026-03-31", "customer ws acct-2 2026-03-01", "customer ws acct-2 2026-03-31",
		"ready ws aws acct-1 2026-03 USD", "ready ws aws acct-2 2026-03 USD"}
	if !reflect.DeepEqual(calls, wantCalls) {
		t.Fatalf("calls: %v", calls)
	}
	if v, err := r.TermsAnswered("ws", "tx-1", "2026-03", a); err != nil || v.ContractState != ContractActive || v.Contract != "ctr-1" || v.Version != 2 {
		t.Fatalf("terms: %v %+v", err, v)
	}
	if v, _ := r.Terms("ws", "tx-1", "2026-03"); v.ContractState != ContractUnchecked {
		t.Fatalf("the plain read stays unchecked: %+v", v)
	}
	february, err := r.Ask(Ports{Contracts: testPorts(&portLog{}, map[string]string{"2026-02-01": ContractActive, "2026-02-28": ContractActive}).Contracts}, "ws", "tx-1", "2026-02")
	if err != nil || february.ContractState != ContractActive || february.Contract != "ctr-1" || len(february.Accounts) != 0 {
		t.Fatalf("no sealed statement asks no account: %v %+v", err, february)
	}
	january, err := r.Ask(Ports{}, "ws", "tx-1", "2026-01")
	if err != nil || january.ContractState != ContractUnlinked || january.Contract != "" {
		t.Fatalf("an unlinked contract asks no port: %v %+v", err, january)
	}
	if v, err := r.TermsAnswered("ws", "tx-1", "2026-01", january); err != nil || v.ContractState != ContractUnlinked {
		t.Fatalf("unlinked terms: %v %+v", err, v)
	}
	january.ContractState = ContractActive
	if _, err := r.TermsAnswered("ws", "tx-1", "2026-01", january); !errors.Is(err, ErrPortAnswer) {
		t.Fatalf("a state without a linked contract: %v", err)
	}
	write(t, r, "tx-1", "2026-03", 2, lines(accountLine("a", "acct-7")))
	if unsealed, err := r.Ask(testPorts(&portLog{}, activeMonth), "ws", "tx-1", "2026-03"); err != nil || len(unsealed.Accounts) != 0 {
		t.Fatalf("an unsealed highest revision asks no account: %v %+v", err, unsealed)
	}
}

func TestTheContractStateResolvesThroughThePort(t *testing.T) {
	for name, test := range map[string]struct {
		days map[string]string
		want string
	}{
		"active":            {activeMonth, ContractActive},
		"ends in the month": {map[string]string{"2026-03-01": ContractActive, "2026-03-31": "ended"}, "ended"},
		"starts later":      {map[string]string{"2026-03-01": "not_started", "2026-03-31": ContractActive}, "not_started"},
		"suspended":         {map[string]string{"2026-03-01": "suspended", "2026-03-31": "lapsed"}, "suspended"},
		"missing":           {map[string]string{}, ContractMissing},
		"missing late":      {map[string]string{"2026-03-01": ContractActive}, ContractMissing},
	} {
		r := portRegistry(t)
		a, err := r.Ask(testPorts(&portLog{}, test.days), "ws", "tx-1", "2026-03")
		if err != nil || a.ContractState != test.want {
			t.Errorf("%s: %v %s", name, err, a.ContractState)
			continue
		}
		if v, err := r.TermsAnswered("ws", "tx-1", "2026-03", a); err != nil || v.ContractState != test.want {
			t.Errorf("%s terms: %v %+v", name, err, v)
		}
	}
}

func TestMalformedPortAnswersAreRefused(t *testing.T) {
	failure := errors.New("down")
	for name, change := range map[string]func(*Ports){
		"ready without runs": func(p *Ports) {
			p.Reconciliation = reconcileFunc(func(string, string, string, string, string) (ReconcileAnswer, error) {
				return ReconcileAnswer{Ready: true}, nil
			})
		},
		"a run twice": func(p *Ports) {
			p.Reconciliation = reconcileFunc(func(string, string, string, string, string) (ReconcileAnswer, error) {
				return ReconcileAnswer{Ready: true, Runs: []ReconcileRun{{ID: "r", Verdict: "v"}, {ID: "r", Verdict: "v"}}}, nil
			})
		},
		"a run id": func(p *Ports) {
			p.Reconciliation = reconcileFunc(func(string, string, string, string, string) (ReconcileAnswer, error) {
				return ReconcileAnswer{Runs: []ReconcileRun{{ID: "r 1", Verdict: "v"}}}, nil
			})
		},
		"a verdict": func(p *Ports) {
			p.Reconciliation = reconcileFunc(func(string, string, string, string, string) (ReconcileAnswer, error) {
				return ReconcileAnswer{Runs: []ReconcileRun{{ID: "r", Verdict: ""}}}, nil
			})
		},
		"a purchase amount": func(p *Ports) {
			p.Reconciliation = reconcileFunc(func(string, string, string, string, string) (ReconcileAnswer, error) {
				return ReconcileAnswer{PurchaseLines: []PurchaseLine{{Category: "c", Amount: "x", Currency: "USD"}}}, nil
			})
		},
		"a purchase category": func(p *Ports) {
			p.Reconciliation = reconcileFunc(func(string, string, string, string, string) (ReconcileAnswer, error) {
				return ReconcileAnswer{PurchaseLines: []PurchaseLine{{Category: "", Amount: "1", Currency: "USD"}}}, nil
			})
		},
		"a purchase currency": func(p *Ports) {
			p.Reconciliation = reconcileFunc(func(string, string, string, string, string) (ReconcileAnswer, error) {
				return ReconcileAnswer{PurchaseLines: []PurchaseLine{{Category: "c", Amount: "1", Currency: "usd"}}}, nil
			})
		},
		"a customer id": func(p *Ports) {
			p.Accounts = accountsFunc(func(string, string, string) (string, bool, error) { return "c 1", true, nil })
		},
		"a customer without a mapping": func(p *Ports) {
			p.Accounts = accountsFunc(func(string, string, string) (string, bool, error) { return "cust-1", false, nil })
		},
		"counted without a run": func(p *Ports) {
			p.Usage = usageFunc(func(string, string, string, string) (bool, string, string, error) { return true, "", "man", nil })
		},
		"counted without a manifest": func(p *Ports) {
			p.Usage = usageFunc(func(string, string, string, string) (bool, string, string, error) { return true, "run", "", nil })
		},
		"a run without counting": func(p *Ports) {
			p.Usage = usageFunc(func(string, string, string, string) (bool, string, string, error) { return false, "run", "", nil })
		},
		"a manifest without counting": func(p *Ports) {
			p.Usage = usageFunc(func(string, string, string, string) (bool, string, string, error) { return false, "", "man", nil })
		},
		"a contract state": func(p *Ports) {
			p.Contracts = contractsFunc(func(string, string, string) (string, bool, error) { return "paused", true, nil })
		},
		"a state without a contract": func(p *Ports) {
			p.Contracts = contractsFunc(func(string, string, string) (string, bool, error) { return ContractActive, false, nil })
		},
		"an unknown state without a contract": func(p *Ports) {
			p.Contracts = contractsFunc(func(string, string, string) (string, bool, error) { return "paused", false, nil })
		},
	} {
		ports := testPorts(&portLog{}, activeMonth)
		change(&ports)
		if _, err := portRegistry(t).Ask(ports, "ws", "tx-1", "2026-03"); !errors.Is(err, ErrPortAnswer) || kind(err) != "invalid" {
			t.Errorf("%s: %v", name, err)
		}
	}
	for name, change := range map[string]func(*Ports){
		"accounts":       func(p *Ports) { p.Accounts = nil },
		"reconciliation": func(p *Ports) { p.Reconciliation = nil },
		"usage":          func(p *Ports) { p.Usage = nil },
		"contracts":      func(p *Ports) { p.Contracts = nil },
		"accounts error": func(p *Ports) {
			p.Accounts = accountsFunc(func(string, string, string) (string, bool, error) { return "", false, failure })
		},
		"reconcile error": func(p *Ports) {
			p.Reconciliation = reconcileFunc(func(string, string, string, string, string) (ReconcileAnswer, error) {
				return ReconcileAnswer{}, failure
			})
		},
		"usage error": func(p *Ports) {
			p.Usage = usageFunc(func(string, string, string, string) (bool, string, string, error) { return false, "", "", failure })
		},
		"contract error": func(p *Ports) {
			p.Contracts = contractsFunc(func(string, string, string) (string, bool, error) { return "", false, failure })
		},
	} {
		ports := testPorts(&portLog{}, activeMonth)
		change(&ports)
		if _, err := portRegistry(t).Ask(ports, "ws", "tx-1", "2026-03"); !errors.Is(err, ErrPortUnavailable) || kind(err) != "rejected" {
			t.Errorf("%s: %v", name, err)
		}
	}
	r := portRegistry(t)
	for name, test := range map[string][3]string{"workspace": {"w s", "tx-1", "2026-03"}, "transaction": {"ws", "", "2026-03"}, "month": {"ws", "tx-1", "2026-13"}} {
		if _, err := r.Ask(Ports{}, test[0], test[1], test[2]); kind(err) != "invalid" {
			t.Errorf("%s: %v", name, err)
		}
	}
	for name, test := range map[string][2]string{"missing": {"ws", "tx-9"}, "another workspace": {"other", "tx-1"}} {
		if _, err := r.Ask(Ports{}, test[0], test[1], "2026-03"); kind(err) != "not_found" {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestAnswersOfAnotherScopeAreRefused(t *testing.T) {
	r := portRegistry(t)
	good, err := r.Ask(testPorts(&portLog{}, activeMonth), "ws", "tx-1", "2026-03")
	if err != nil {
		t.Fatal(err)
	}
	for name, change := range map[string]func(*Answers){
		"workspace": func(a *Answers) { a.Workspace = "other" }, "transaction": func(a *Answers) { a.Transaction = "tx-2" },
		"month": func(a *Answers) { a.Month = "2026-04" }, "provider": func(a *Answers) { a.Provider = "gcp" }, "currency": func(a *Answers) { a.Currency = "EUR" },
		"contract":       func(a *Answers) { a.Contract = "ctr-9" },
		"contract state": func(a *Answers) { a.ContractState = "paused" },
		"unlinked state": func(a *Answers) { a.ContractState = ContractUnlinked },
		"an account":     func(a *Answers) { a.Accounts[0].Account = "acct-9" },
		"an extra account": func(a *Answers) {
			a.Accounts = append(a.Accounts, AccountAnswer{Account: "acct-3"})
		},
		"a missing account": func(a *Answers) { a.Accounts = a.Accounts[:1] },
		"ready without runs": func(a *Answers) {
			a.Accounts[1].Reconcile = ReconcileAnswer{Ready: true}
		},
		"mapped without a customer": func(a *Answers) { a.Accounts[0].Customer = "" },
		"a customer unmapped":       func(a *Answers) { a.Accounts[1].Customer = "cust-2" },
	} {
		a := good
		a.Accounts = append([]AccountAnswer{}, good.Accounts...)
		change(&a)
		if _, err := r.TermsAnswered("ws", "tx-1", "2026-03", a); !errors.Is(err, ErrPortAnswer) {
			t.Errorf("%s: %v", name, err)
		}
	}
	if _, err := r.RecordTransaction("other", deal("tx-1", RoleReseller, ChannelMarketplace, TypePrivate, CollectorMSP)); err != nil {
		t.Fatal(err)
	}
	if _, err := r.TermsAnswered("other", "tx-1", "2026-01", good); !errors.Is(err, ErrPortAnswer) {
		t.Fatalf("answers of another workspace: %v", err)
	}
	if _, err := r.TermsAnswered("nobody", "tx-1", "2026-03", good); kind(err) != "not_found" {
		t.Fatalf("an unknown workspace: %v", err)
	}
	if _, err := r.TermsAnswered("ws", "tx-1", "2026-3", good); kind(err) != "invalid" {
		t.Fatalf("a malformed month: %v", err)
	}
	write(t, r, "tx-1", "2026-03", 2, lines(accountLine("a", "acct-2"), accountLine("b", "acct-1"), accountLine("d", "acct-3")))
	sealed(t, r, "tx-1", "2026-03", 2)
	if _, err := r.TermsAnswered("ws", "tx-1", "2026-03", good); !errors.Is(err, ErrPortAnswer) {
		t.Fatalf("answers before a newer sealed revision: %v", err)
	}
	fresh, err := r.Ask(testPorts(&portLog{}, activeMonth), "ws", "tx-1", "2026-03")
	if err != nil || len(fresh.Accounts) != 3 {
		t.Fatalf("fresh answers: %v %+v", err, fresh)
	}
	tx := deal("tx-1", RoleReseller, ChannelMarketplace, TypePrivate, CollectorMSP)
	v := nextVersion(tx, 3, "2026-03")
	v.Contract = "ctr-2"
	approveVersion(t, r, v)
	if _, err := r.TermsAnswered("ws", "tx-1", "2026-03", fresh); !errors.Is(err, ErrPortAnswer) {
		t.Fatalf("answers before a contract change: %v", err)
	}
}

func TestOnlyUsageOverlapIsDismissedByTwoPeople(t *testing.T) {
	r := settlementRegistry(t)
	write(t, r, "tx-1", "2026-03", 1, exampleFacts())
	sealed(t, r, "tx-1", "2026-03", 1)
	for _, hold := range []string{FindingFeeDiffers, HoldNegativeTotal, "contract_not_active", "transaction_voided", FindingPayoutDiffers, ""} {
		if _, err := r.DismissFinding("ws", "tx-1", "2026-03", hold, evidenceA, "author-1"); kind(err) != "invalid" {
			t.Errorf("%q: %v", hold, err)
		}
	}
	for name, call := range map[string]func() error{
		"workspace": func() error {
			_, err := r.DismissFinding("w s", "tx-1", "2026-03", HoldUsageOverlapUnverified, evidenceA, "author-1")
			return err
		},
		"month": func() error {
			_, err := r.DismissFinding("ws", "tx-1", "2026-3", HoldUsageOverlapUnverified, evidenceA, "author-1")
			return err
		},
		"evidence": func() error {
			_, err := r.DismissFinding("ws", "tx-1", "2026-03", HoldUsageOverlapUnverified, "", "author-1")
			return err
		},
		"author": func() error {
			_, err := r.DismissFinding("ws", "tx-1", "2026-03", HoldUsageOverlapUnverified, evidenceA, "")
			return err
		},
		"approver": func() error {
			_, err := r.ApproveDismissal("ws", "tx-1", "2026-03", HoldUsageOverlapUnverified, evidenceA, "a b")
			return err
		},
		"read": func() error { _, err := r.Dismissal("ws", "tx-1", "2026-03", FindingFeeDiffers); return err },
	} {
		if kind(call()) != "invalid" {
			t.Errorf("%s", name)
		}
	}
	if _, err := r.ApproveDismissal("ws", "tx-1", "2026-03", HoldUsageOverlapUnverified, evidenceA, "approver-1"); kind(err) != "not_found" {
		t.Fatalf("an approval without a dismissal: %v", err)
	}
	d, err := r.DismissFinding("ws", "tx-1", "2026-03", HoldUsageOverlapUnverified, evidenceA, "author-1")
	pin := printed("marketplace_dismissal_v1", "ws", "tx-1", "2026-03", HoldUsageOverlapUnverified, "1", "1", evidenceA, "author-1")
	if err != nil || d.State != DismissalPending || d.Number != 1 || d.Statement != 1 || d.Digest != pin || !d.WrittenAt.Equal(start) {
		t.Fatalf("dismissal: %v %+v", err, d)
	}
	if again, err := r.DismissFinding("ws", "tx-1", "2026-03", HoldUsageOverlapUnverified, evidenceA, "author-1"); err != nil || again != d {
		t.Fatalf("a repeat: %v", err)
	}
	if _, err := r.DismissFinding("ws", "tx-1", "2026-03", HoldUsageOverlapUnverified, evidenceB, "author-1"); kind(err) != "conflict" {
		t.Fatalf("other evidence: %v", err)
	}
	if _, err := r.DismissFinding("ws", "tx-1", "2026-03", HoldUsageOverlapUnverified, evidenceA, "author-2"); kind(err) != "conflict" {
		t.Fatalf("another author: %v", err)
	}
	if _, err := r.ApproveDismissal("ws", "tx-1", "2026-03", HoldUsageOverlapUnverified, d.Digest, "author-1"); kind(err) != "rejected" {
		t.Fatalf("self-approval: %v", err)
	}
	if _, err := r.WithdrawDismissal("ws", "tx-1", "2026-03", HoldUsageOverlapUnverified, "author-2"); kind(err) != "rejected" {
		t.Fatalf("a withdrawal by another person: %v", err)
	}
	approved, err := r.ApproveDismissal("ws", "tx-1", "2026-03", HoldUsageOverlapUnverified, d.Digest, "approver-1")
	if err != nil || approved.State != DismissalApproved || approved.Approver != "approver-1" || approved.Digest != pin {
		t.Fatalf("approval: %v %+v", err, approved)
	}
	if again, err := r.ApproveDismissal("ws", "tx-1", "2026-03", HoldUsageOverlapUnverified, d.Digest, "approver-1"); err != nil || again != approved {
		t.Fatalf("a repeat approval: %v", err)
	}
	if _, err := r.ApproveDismissal("ws", "tx-1", "2026-03", HoldUsageOverlapUnverified, d.Digest, "approver-2"); kind(err) != "conflict" {
		t.Fatalf("another approver: %v", err)
	}
	if _, err := r.WithdrawDismissal("ws", "tx-1", "2026-03", HoldUsageOverlapUnverified, "author-1"); kind(err) != "rejected" {
		t.Fatalf("an approved dismissal is not withdrawn: %v", err)
	}
	if got, err := r.Dismissal("ws", "tx-1", "2026-03", HoldUsageOverlapUnverified); err != nil || got != approved {
		t.Fatalf("read: %v", err)
	}
	for name, test := range map[string][3]string{"another month": {"ws", "tx-1", "2026-04"}, "missing transaction": {"ws", "tx-9", "2026-03"}, "another workspace": {"other", "tx-1", "2026-03"}} {
		if _, err := r.Dismissal(test[0], test[1], test[2], HoldUsageOverlapUnverified); kind(err) != "not_found" {
			t.Errorf("read %s: %v", name, err)
		}
		if _, err := r.ApproveDismissal(test[0], test[1], test[2], HoldUsageOverlapUnverified, d.Digest, "approver-1"); kind(err) != "not_found" {
			t.Errorf("approve %s: %v", name, err)
		}
		if _, err := r.WithdrawDismissal(test[0], test[1], test[2], HoldUsageOverlapUnverified, "author-1"); kind(err) != "not_found" {
			t.Errorf("withdraw %s: %v", name, err)
		}
	}
	if _, err := r.DismissFinding("other", "tx-1", "2026-03", HoldUsageOverlapUnverified, evidenceA, "author-1"); kind(err) != "not_found" {
		t.Fatalf("a dismissal in another workspace: %v", err)
	}
}

func TestAWithdrawnDismissalMakesRoomForAnother(t *testing.T) {
	r := open(t)
	record(t, r, deal("tx-1", RoleReseller, ChannelMarketplace, TypePrivate, CollectorMSP))
	for _, month := range []string{"2026-03", "2026-04"} {
		write(t, r, "tx-1", month, 1, lines(line("src-"+month, KindOther, "10", notApplied())))
		sealed(t, r, "tx-1", month, 1)
	}
	if _, err := r.DismissFinding("ws", "tx-1", "2026-05", HoldUsageOverlapUnverified, evidenceA, "author-1"); kind(err) != "rejected" {
		t.Fatalf("a month without a sealed statement: %v", err)
	}
	for number := 1; number <= 3; number++ {
		d, err := r.DismissFinding("ws", "tx-1", "2026-03", HoldUsageOverlapUnverified, evidenceA, "author-1")
		if err != nil || d.Number != number || d.State != DismissalPending {
			t.Fatalf("dismissal %d: %v %+v", number, err, d)
		}
		w, err := r.WithdrawDismissal("ws", "tx-1", "2026-03", HoldUsageOverlapUnverified, "author-1")
		if err != nil || w.State != DismissalWithdrawn || w.Number != number {
			t.Fatalf("withdrawal %d: %v %+v", number, err, w)
		}
		if _, err := r.ApproveDismissal("ws", "tx-1", "2026-03", HoldUsageOverlapUnverified, d.Digest, "approver-1"); kind(err) != "rejected" {
			t.Fatalf("approval of a withdrawn dismissal %d: %v", number, err)
		}
	}
	if _, err := r.DismissFinding("ws", "tx-1", "2026-03", HoldUsageOverlapUnverified, evidenceA, "author-1"); kind(err) != "limit" {
		t.Fatalf("a fourth dismissal: %v", err)
	}
	april, err := r.DismissFinding("ws", "tx-1", "2026-04", HoldUsageOverlapUnverified, evidenceB, "author-2")
	if err != nil || april.Number != 1 {
		t.Fatalf("another month: %v %+v", err, april)
	}
	if _, err := r.VoidTransaction("ws", "tx-1", VoidReasonWithdrawn, evidenceA, "author-1"); err != nil {
		t.Fatal(err)
	}
	if _, err := r.ApproveVoid("ws", "tx-1", "approver-1"); err != nil {
		t.Fatal(err)
	}
	if _, err := r.ApproveDismissal("ws", "tx-1", "2026-04", HoldUsageOverlapUnverified, april.Digest, "approver-1"); kind(err) != "rejected" {
		t.Fatalf("an approval after a void: %v", err)
	}
	if _, err := r.DismissFinding("ws", "tx-1", "2026-05", HoldUsageOverlapUnverified, evidenceA, "author-1"); kind(err) != "rejected" {
		t.Fatalf("a dismissal after a void: %v", err)
	}
	if again, err := r.DismissFinding("ws", "tx-1", "2026-04", HoldUsageOverlapUnverified, evidenceB, "author-2"); err != nil || again.State != DismissalPending {
		t.Fatalf("a repeat after a void: %v", err)
	}
}

func TestRandomPortAnswersAgainstAReference(t *testing.T) {
	rng := rand.New(rand.NewSource(2161))
	states := []string{"", "not_started", ContractActive, "suspended", "lapsed", "ended"}
	seen := map[string]int{}
	r := portRegistry(t)
	for round := 0; round < 1200; round++ {
		days := map[string]string{}
		customers := map[string]string{}
		for _, day := range []string{"2026-03-01", "2026-03-31"} {
			if state := states[rng.Intn(len(states))]; state != "" {
				days[day] = state
			}
			customers[day] = []string{"", "cust-1", "cust-2"}[rng.Intn(3)]
		}
		want := ContractActive
		for _, day := range []string{"2026-03-01", "2026-03-31"} {
			state, found := days[day]
			if !found {
				state = ContractMissing
			}
			if want == ContractActive {
				want = state
			}
		}
		mapped := customers["2026-03-01"] != "" && customers["2026-03-01"] == customers["2026-03-31"]
		ports := testPorts(&portLog{}, days)
		ports.Accounts = accountsFunc(func(_, _, day string) (string, bool, error) { return customers[day], customers[day] != "", nil })
		a, err := r.Ask(ports, "ws", "tx-1", "2026-03")
		if err != nil || a.ContractState != want {
			t.Fatalf("round %d: %v %s want %s", round, err, a.ContractState, want)
		}
		for _, answer := range a.Accounts {
			if answer.Mapped != mapped || mapped && answer.Customer != customers["2026-03-01"] || !mapped && answer.Customer != "" {
				t.Fatalf("round %d mapping: %+v %v", round, answer, customers)
			}
		}
		if v, err := r.TermsAnswered("ws", "tx-1", "2026-03", a); err != nil || v.ContractState != want {
			t.Fatalf("round %d terms: %v", round, err)
		}
		seen[want]++
		seen[map[bool]string{true: "mapped", false: "unmapped"}[mapped]]++
	}
	for _, key := range []string{ContractActive, ContractMissing, "not_started", "suspended", "lapsed", "ended", "mapped", "unmapped"} {
		if seen[key] < 20 {
			t.Errorf("%s reached %d times", key, seen[key])
		}
	}
}

func TestAnApprovalNamesTheDismissalItApproves(t *testing.T) {
	r := settlementRegistry(t)
	write(t, r, "tx-1", "2026-03", 1, exampleFacts())
	sealed(t, r, "tx-1", "2026-03", 1)
	first, err := r.DismissFinding("ws", "tx-1", "2026-03", HoldUsageOverlapUnverified, evidenceA, "author-1")
	if err != nil {
		t.Fatal(err)
	}
	r.WithdrawDismissal("ws", "tx-1", "2026-03", HoldUsageOverlapUnverified, "author-1")
	second, err := r.DismissFinding("ws", "tx-1", "2026-03", HoldUsageOverlapUnverified, evidenceB, "author-1")
	if err != nil || second.Digest == first.Digest {
		t.Fatal(err)
	}
	if _, err := r.ApproveDismissal("ws", "tx-1", "2026-03", HoldUsageOverlapUnverified, first.Digest, "approver-1"); kind(err) != "conflict" {
		t.Fatalf("an approval of a replaced dismissal: %v", err)
	}
	if _, err := r.ApproveDismissal("ws", "tx-1", "2026-03", HoldUsageOverlapUnverified, "x", "approver-1"); kind(err) != "invalid" {
		t.Fatalf("a malformed digest: %v", err)
	}
	if got, _ := r.Dismissal("ws", "tx-1", "2026-03", HoldUsageOverlapUnverified); got.State != DismissalPending || got.Digest != second.Digest {
		t.Fatalf("nothing was approved: %+v", got)
	}
	approved, err := r.ApproveDismissal("ws", "tx-1", "2026-03", HoldUsageOverlapUnverified, second.Digest, "approver-1")
	if err != nil || approved.State != DismissalApproved || approved.Evidence != evidenceB {
		t.Fatalf("approval: %v %+v", err, approved)
	}
	if _, err := r.ApproveDismissal("ws", "tx-1", "2026-03", HoldUsageOverlapUnverified, first.Digest, "approver-1"); kind(err) != "conflict" {
		t.Fatalf("a repeat naming another dismissal: %v", err)
	}
}

func TestADismissalAppliesOnlyToTheRevisionItJudged(t *testing.T) {
	r := settlementRegistry(t)
	applies := func() bool {
		t.Helper()
		ok, err := r.DismissalApplies("ws", "tx-1", "2026-03", HoldUsageOverlapUnverified)
		if err != nil {
			t.Fatal(err)
		}
		return ok
	}
	write(t, r, "tx-1", "2026-03", 1, exampleFacts())
	sealed(t, r, "tx-1", "2026-03", 1)
	d, _ := r.DismissFinding("ws", "tx-1", "2026-03", HoldUsageOverlapUnverified, evidenceA, "author-1")
	if applies() {
		t.Fatal("a pending dismissal applies")
	}
	r.ApproveDismissal("ws", "tx-1", "2026-03", HoldUsageOverlapUnverified, d.Digest, "approver-1")
	if !applies() {
		t.Fatal("an approved dismissal of the sealed highest revision")
	}
	write(t, r, "tx-1", "2026-03", 2, lines(line("x", KindOther, "10", notApplied())))
	if applies() {
		t.Fatal("a newer unsealed revision")
	}
	if _, err := r.DismissFinding("ws", "tx-1", "2026-03", HoldUsageOverlapUnverified, evidenceB, "author-1"); kind(err) != "rejected" {
		t.Fatalf("a dismissal while the highest revision is unsealed: %v", err)
	}
	sealed(t, r, "tx-1", "2026-03", 2)
	if applies() {
		t.Fatal("a newer sealed revision")
	}
	if again, err := r.DismissFinding("ws", "tx-1", "2026-03", HoldUsageOverlapUnverified, evidenceA, "author-1"); err != nil || again.Number != 2 || again.Statement != 2 {
		t.Fatalf("a dismissal of the newer revision: %v %+v", err, again)
	}
	stale, _ := r.DismissFinding("ws", "tx-1", "2026-04", HoldUsageOverlapUnverified, evidenceA, "author-1")
	if stale.Number != 0 {
		t.Fatalf("no sealed statement: %+v", stale)
	}
	write(t, r, "tx-1", "2026-04", 1, lines(line("y", KindOther, "10", notApplied())))
	sealed(t, r, "tx-1", "2026-04", 1)
	pending, _ := r.DismissFinding("ws", "tx-1", "2026-04", HoldUsageOverlapUnverified, evidenceA, "author-1")
	write(t, r, "tx-1", "2026-04", 2, lines(line("z", KindOther, "10", notApplied())))
	sealed(t, r, "tx-1", "2026-04", 2)
	if _, err := r.ApproveDismissal("ws", "tx-1", "2026-04", HoldUsageOverlapUnverified, pending.Digest, "approver-1"); kind(err) != "rejected" {
		t.Fatalf("an approval of a dismissal of an older revision: %v", err)
	}
	for name, test := range map[string][4]string{
		"hold": {"ws", "tx-1", "2026-03", FindingFeeDiffers}, "month": {"ws", "tx-1", "2026-3", HoldUsageOverlapUnverified},
	} {
		if _, err := r.DismissalApplies(test[0], test[1], test[2], test[3]); kind(err) != "invalid" {
			t.Errorf("%s: %v", name, err)
		}
	}
	if _, err := r.DismissalApplies("other", "tx-1", "2026-03", HoldUsageOverlapUnverified); kind(err) != "not_found" {
		t.Fatalf("another workspace: %v", err)
	}
	if ok, err := r.DismissalApplies("ws", "tx-1", "2026-05", HoldUsageOverlapUnverified); ok || err != nil {
		t.Fatalf("no dismissal: %v", err)
	}
}

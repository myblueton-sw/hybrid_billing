package commitment

import (
	"fmt"
	"strings"
	"testing"
)

func move(number int, from, payer string) Version {
	return Version{Number: number, From: from, Payer: payer, Scope: ScopePayerShared, End: "2026-12-31", State: TermActive, Author: "alice"}
}

func approved(t *testing.T, r *Registry, ws, id string, v Version) {
	t.Helper()
	if _, err := r.ProposeVersion(ws, id, v); err != nil {
		t.Fatalf("propose %d: %v", v.Number, err)
	}
	if _, err := r.ApproveVersion(ws, id, v.Number, "bob"); err != nil {
		t.Fatalf("approve %d: %v", v.Number, err)
	}
}

func onPayer(id, payer string) Commitment {
	c := commitmentOf(id, PaymentNone, "0", RecoveryCharged)
	c.PayerAccount = payer
	return c
}

func reasonsOf(t *testing.T, r *Registry, id, month string, number int, lines ...Line) []string {
	t.Helper()
	recurring := fmt.Sprint(len(lines))
	for index := range lines {
		lines[index].Recurring, lines[index].Amortized = "1", "0"
	}
	if _, err := r.RecordPeriod("ws", id, month, number, Facts{Recurring: recurring, Amortized: "0", Lines: lines}); err != nil {
		t.Fatalf("period %s %s %d: %v", id, month, number, err)
	}
	return seal(t, r, id, month, number).Reasons
}

func TestVersionsAreTwoPersonAndOrdered(t *testing.T) {
	r := open(t)
	record(t, r, commitmentOf("c1", PaymentNone, "0", RecoveryCharged))
	listed, err := r.Versions("ws", "c1")
	if err != nil || len(listed.Versions) != 1 || listed.Versions[0].Number != 1 || listed.Versions[0].From != "2026-01-01" ||
		listed.Versions[0].End != "2026-12-31" || listed.Versions[0].Payer != "payer-1" || listed.Versions[0].Status != VersionEffective {
		t.Fatalf("implicit version 1: %+v %v", listed, err)
	}
	v2 := Version{Number: 2, From: "2026-03-10", Payer: "payer-1", Scope: ScopeAccounts, Accounts: []string{"acct-b", "acct-a"}, End: "2026-12-31", State: TermActive, Author: "alice"}
	pending, err := r.ProposeVersion("ws", "c1", v2)
	if err != nil || pending.Status != VersionPending || strings.Join(pending.Accounts, ",") != "acct-a,acct-b" {
		t.Fatalf("propose: %+v %v", pending, err)
	}
	if again, err := r.ProposeVersion("ws", "c1", v2); err != nil || again.Digest != pending.Digest {
		t.Fatal("an identical repeat")
	}
	changed := v2
	changed.From = "2026-03-11"
	checks := map[string]string{}
	_, err = r.ProposeVersion("ws", "c1", changed)
	checks["another proposal while pending"] = kind(err) + "/conflict"
	_, err = r.ApproveVersion("ws", "c1", 2, "alice")
	checks["self approval"] = kind(err) + "/rejected"
	_, err = r.ApproveVersion("ws", "c1", 3, "bob")
	checks["approve a missing number"] = kind(err) + "/not_found"
	_, err = r.WithdrawVersion("ws", "c1", 2, "bob")
	checks["withdraw by another"] = kind(err) + "/rejected"
	effective, err := r.ApproveVersion("ws", "c1", 2, "bob")
	checks["approve"] = kind(err) + "/ok"
	if again, err := r.ApproveVersion("ws", "c1", 2, "bob"); err != nil || again.ApprovedAt != effective.ApprovedAt {
		t.Fatal("a repeated approval")
	}
	_, err = r.ApproveVersion("ws", "c1", 2, "carol")
	checks["a second approver"] = kind(err) + "/conflict"
	_, err = r.ProposeVersion("ws", "c1", changed)
	checks["a different version 2"] = kind(err) + "/conflict"
	gap := move(4, "2026-05-01", "payer-1")
	_, err = r.ProposeVersion("ws", "c1", gap)
	checks["a gap"] = kind(err) + "/rejected"
	for name, from := range map[string]string{"same from": "2026-03-10", "earlier from": "2026-02-01", "from after the end": "2027-01-01"} {
		v := move(3, from, "payer-1")
		if from > v.End {
			v.End = "2027-01-31"
		}
		_, err = r.ProposeVersion("ws", "c1", v)
		checks[name] = kind(err) + "/rejected"
	}
	longer := move(3, "2026-05-01", "payer-1")
	longer.End = "2027-01-31"
	_, err = r.ProposeVersion("ws", "c1", longer)
	checks["an active version that lengthens the end"] = kind(err) + "/rejected"
	shorter := move(3, "2026-05-01", "payer-1")
	shorter.End = "2026-11-30"
	_, err = r.ProposeVersion("ws", "c1", shorter)
	checks["an active version that shortens the end"] = kind(err) + "/rejected"
	_, err = r.ProposeVersion("ws", "missing", move(2, "2026-05-01", "payer-1"))
	checks["a missing commitment"] = kind(err) + "/not_found"
	third := move(3, "2026-05-01", "payer-1")
	if _, err := r.ProposeVersion("ws", "c1", third); err != nil {
		t.Fatal(err)
	}
	withdrawn, err := r.WithdrawVersion("ws", "c1", 3, "alice")
	checks["withdraw by its author"] = kind(err) + "/ok"
	if withdrawn.Status != VersionWithdrawn {
		t.Fatal("withdrawn status")
	}
	_, err = r.ApproveVersion("ws", "c1", 3, "bob")
	checks["approve a withdrawn proposal"] = kind(err) + "/not_found"
	third.From = "2026-06-01"
	_, err = r.ProposeVersion("ws", "c1", third)
	checks["the number again after a withdrawal"] = kind(err) + "/ok"
	for name, got := range checks {
		parts := strings.Split(got, "/")
		if parts[0] != parts[1] {
			t.Errorf("%s: %s, want %s", name, parts[0], parts[1])
		}
	}
	listed, _ = r.Versions("ws", "c1")
	if len(listed.Versions) != 3 || listed.Versions[1].Approver != "bob" || listed.Versions[2].Status != VersionPending {
		t.Fatalf("listed: %+v", listed)
	}
}

func TestVersionForms(t *testing.T) {
	r := open(t)
	record(t, r, commitmentOf("c1", PaymentNone, "0", RecoveryCharged))
	for name, change := range map[string]func(*Version){
		"number 1":                   func(v *Version) { v.Number = 1 },
		"number high":                func(v *Version) { v.Number = 1001 },
		"from":                       func(v *Version) { v.From = "2026-02-30" },
		"from form":                  func(v *Version) { v.From = "2026-2-01" },
		"end":                        func(v *Version) { v.End = "2100-01-01" },
		"end before from":            func(v *Version) { v.End = "2026-03-01" },
		"payer":                      func(v *Version) { v.Payer = "" },
		"scope":                      func(v *Version) { v.Scope = "all" },
		"accounts without the scope": func(v *Version) { v.Accounts = []string{"acct-a"} },
		"scope without accounts":     func(v *Version) { v.Scope = ScopeAccounts },
		"account twice": func(v *Version) {
			v.Scope, v.Accounts = ScopeAccounts, []string{"acct-a", "acct-a"}
		},
		"account form": func(v *Version) {
			v.Scope, v.Accounts = ScopeAccounts, []string{"acct a"}
		},
		"too many accounts": func(v *Version) {
			v.Scope, v.Accounts = ScopeAccounts, []string{}
			for index := 0; index < 9; index++ {
				v.Accounts = append(v.Accounts, fmt.Sprintf("acct-%d", index))
			}
		},
		"state":                    func(v *Version) { v.State = "paused" },
		"exchange without a state": func(v *Version) { v.Exchange = "c2" },
		"exchanged without counterpart": func(v *Version) {
			v.State = TermExchanged
		},
		"exchanged into itself": func(v *Version) { v.State, v.Exchange = TermExchanged, "c1" },
		"author":                func(v *Version) { v.Author = "" },
	} {
		v := move(2, "2026-03-10", "payer-1")
		change(&v)
		if _, err := r.ProposeVersion("ws", "c1", v); kind(err) != "invalid" {
			t.Errorf("%s: %v", name, err)
		}
	}
	for name, call := range map[string]func() error{
		"approve number":  func() error { _, err := r.ApproveVersion("ws", "c1", 1, "bob"); return err },
		"approve actor":   func() error { _, err := r.ApproveVersion("ws", "c1", 2, ""); return err },
		"withdraw number": func() error { _, err := r.WithdrawVersion("ws", "c1", 1001, "alice"); return err },
		"versions":        func() error { _, err := r.Versions("", "c1"); return err },
	} {
		if kind(call()) != "invalid" {
			t.Errorf("%s", name)
		}
	}
}

func TestAMovePutsTheMonthUnderBothPayers(t *testing.T) {
	r := open(t)
	record(t, r, commitmentOf("c1", PaymentNone, "0", RecoveryCharged))
	record(t, r, onPayer("c9", "payer-2"))
	approved(t, r, "ws", "c1", move(2, "2026-03-10", "payer-2"))
	st := r.workspaces["ws"].commitments["c1"]
	payers := func(month string) string {
		seen := []string{}
		for _, v := range st.inForce(month) {
			seen = append(seen, v.v.Payer)
		}
		return strings.Join(seen, ",")
	}
	if payers("2026-02") != "payer-1" || payers("2026-03") != "payer-1,payer-2" || payers("2026-04") != "payer-2" {
		t.Fatalf("payers in force: %s / %s / %s", payers("2026-02"), payers("2026-03"), payers("2026-04"))
	}
	if got := reasonsOf(t, r, "c1", "2026-03", 1, lineFor("c1", "m")); strings.Join(got, ",") != ReasonPayerMovedInMonth {
		t.Fatalf("a move within the month alone: %v", got)
	}
	if got := reasonsOf(t, r, "c1", "2026-02", 1, lineFor("c1", "f")); len(got) != 0 {
		t.Fatalf("before the move: %v", got)
	}
	if got := reasonsOf(t, r, "c1", "2026-04", 1, lineFor("c1", "a")); len(got) != 0 {
		t.Fatalf("after the move: %v", got)
	}
	r2 := open(t)
	record(t, r2, commitmentOf("c1", PaymentNone, "0", RecoveryCharged))
	record(t, r2, onPayer("c9", "payer-2"))
	approved(t, r2, "ws", "c1", move(2, "2026-04-01", "payer-2"))
	if got := reasonsOf(t, r2, "c1", "2026-03", 1, lineFor("c1", "x")); len(got) != 0 {
		t.Fatalf("a move on the first day of the next month: %v", got)
	}
	if got := reasonsOf(t, r2, "c1", "2026-04", 1, lineFor("c1", "y")); len(got) != 0 {
		t.Fatalf("a move on the first day of the month: %v", got)
	}
	r3 := open(t)
	record(t, r3, commitmentOf("c1", PaymentNone, "0", RecoveryCharged))
	record(t, r3, onPayer("c9", "payer-2"))
	approved(t, r3, "ws", "c1", move(2, "2026-03-31", "payer-2"))
	if got := reasonsOf(t, r3, "c1", "2026-03", 1, lineFor("c1", "z")); strings.Join(got, ",") != ReasonPayerMovedInMonth {
		t.Fatalf("a move on the last day of the month: %v", got)
	}
}

func TestMovePayerAndCounterpartOfAnotherWorkspaceAreNotFound(t *testing.T) {
	r := open(t)
	record(t, r, commitmentOf("c1", PaymentNone, "0", RecoveryCharged))
	if _, err := r.RecordCommitment("b", onPayer("c2", "payer-2")); err != nil {
		t.Fatal(err)
	}
	if _, err := r.ProposeVersion("ws", "c1", move(2, "2026-03-10", "payer-2")); kind(err) != "not_found" {
		t.Fatalf("a payer known only in another workspace: %v", err)
	}
	exchange := Version{Number: 2, From: "2026-03-10", Payer: "payer-1", Scope: ScopePayerShared, End: "2026-06-15", State: TermExchanged, Exchange: "c2", Author: "alice"}
	if _, err := r.ProposeVersion("ws", "c1", exchange); kind(err) != "not_found" {
		t.Fatalf("a counterpart only in another workspace: %v", err)
	}
	other := commitmentOf("c3", PaymentNone, "0", RecoveryCharged)
	other.Provider = "gcp"
	other.PayerAccount = "payer-2"
	record(t, r, other)
	if _, err := r.ProposeVersion("ws", "c1", move(2, "2026-03-10", "payer-2")); kind(err) != "not_found" {
		t.Fatalf("a payer known only under another provider: %v", err)
	}
	if listed, _ := r.Versions("b", "c2"); len(listed.ExchangedFrom) != 0 || len(listed.Versions) != 1 {
		t.Fatalf("another workspace changed: %+v", listed)
	}
	if _, err := r.Versions("b", "c1"); kind(err) != "not_found" {
		t.Fatal("versions of another workspace")
	}
	if _, err := r.ApproveVersion("b", "c1", 2, "bob"); kind(err) != "not_found" {
		t.Fatal("approve in another workspace")
	}
}

func TestACancellationWithinAMonth(t *testing.T) {
	r := open(t)
	c := commitmentOf("c1", PaymentNone, "0", RecoveryCharged)
	c.First, c.Last = "2027-01", "2027-12"
	record(t, r, c)
	if got := reasonsOf(t, r, "c1", "2027-03", 1, lineFor("c1", "m1")); len(got) != 0 {
		t.Fatalf("march before: %v", got)
	}
	if _, err := r.RecordPeriod("ws", "c1", "2027-05", 1, Facts{Recurring: "1", Amortized: "0", Lines: []Line{lineFor("c1", "may")}}); err != nil {
		t.Fatal(err)
	}
	cancel := Version{Number: 2, From: "2027-03-14", Payer: "payer-1", Scope: ScopePayerShared, End: "2027-03-14", State: TermCancelled, Author: "alice"}
	approved(t, r, "ws", "c1", cancel)
	if _, err := r.RecordPeriod("ws", "c1", "2027-04", 1, Facts{Recurring: "1", Amortized: "0", Lines: []Line{lineFor("c1", "apr")}}); kind(err) != "rejected" {
		t.Fatalf("april after the cancellation: %v", err)
	}
	if got := reasonsOf(t, r, "c1", "2027-03", 2, lineFor("c1", "m2")); len(got) != 0 {
		t.Fatalf("a correction of march: %v", got)
	}
	if got := seal(t, r, "c1", "2027-05", 1).Reasons; strings.Join(got, ",") != ReasonOutsideTerm {
		t.Fatalf("may written before the cancellation: %v", got)
	}
	if _, err := r.ProposeVersion("ws", "c1", Version{Number: 3, From: "2027-03-14", Payer: "payer-1", Scope: ScopePayerShared, End: "2027-03-14", State: TermActive, Author: "alice"}); kind(err) != "rejected" {
		t.Fatal("a version after the cancellation")
	}
	later := cancel
	later.Number, later.From, later.End = 3, "2027-03-20", "2027-03-20"
	if _, err := r.ProposeVersion("ws", "c1", later); kind(err) != "rejected" {
		t.Fatal("a version after the end")
	}
	r2 := open(t)
	record(t, r2, c)
	beyond := cancel
	beyond.End = "2028-01-01"
	if _, err := r2.ProposeVersion("ws", "c1", beyond); kind(err) != "rejected" {
		t.Fatalf("a cancellation after the end: %v", err)
	}
}

func TestAnExchangeLinksBothCommitments(t *testing.T) {
	r := open(t)
	record(t, r, commitmentOf("c1", PaymentNone, "0", RecoveryCharged))
	record(t, r, commitmentOf("c2", PaymentNone, "0", RecoveryCharged))
	foreign := commitmentOf("c3", PaymentNone, "0", RecoveryCharged)
	foreign.Provider = "gcp"
	record(t, r, foreign)
	euro := commitmentOf("c4", PaymentNone, "0", RecoveryCharged)
	euro.Currency = "EUR"
	record(t, r, euro)
	exchange := Version{Number: 2, From: "2026-06-15", Payer: "payer-1", Scope: ScopePayerShared, End: "2026-06-15", State: TermExchanged, Exchange: "c2", Author: "alice"}
	for name, counterpart := range map[string]string{"another provider": "c3", "another currency": "c4"} {
		v := exchange
		v.Exchange = counterpart
		if _, err := r.ProposeVersion("ws", "c1", v); kind(err) != "rejected" {
			t.Errorf("%s: %v", name, err)
		}
	}
	missing := exchange
	missing.Exchange = "c9"
	if _, err := r.ProposeVersion("ws", "c1", missing); kind(err) != "not_found" {
		t.Fatal("a missing counterpart")
	}
	if _, err := r.ProposeVersion("ws", "c1", exchange); err != nil {
		t.Fatal(err)
	}
	if listed, _ := r.Versions("ws", "c2"); len(listed.ExchangedFrom) != 0 {
		t.Fatal("a pending exchange linked")
	}
	if _, err := r.ApproveVersion("ws", "c1", 2, "bob"); err != nil {
		t.Fatal(err)
	}
	listed, _ := r.Versions("ws", "c2")
	old, _ := r.Versions("ws", "c1")
	if strings.Join(listed.ExchangedFrom, ",") != "c1" || old.Versions[1].Exchange != "c2" || old.Versions[1].State != TermExchanged {
		t.Fatalf("links: %+v %+v", listed, old)
	}
	if _, err := r.RecordPeriod("ws", "c1", "2026-07", 1, Facts{Recurring: "1", Amortized: "0", Lines: []Line{lineFor("c1", "jul")}}); kind(err) != "rejected" {
		t.Fatal("a month after the exchange")
	}
}

func TestTheScopeUnionAppliesOnlyWithinOnePayer(t *testing.T) {
	r := open(t)
	record(t, r, commitmentOf("c1", PaymentNone, "0", RecoveryCharged))
	record(t, r, onPayer("c9", "payer-2"))
	narrow := Version{Number: 2, From: "2026-03-10", Payer: "payer-1", Scope: ScopeAccounts, Accounts: []string{"acct-a"}, End: "2026-12-31", State: TermActive, Author: "alice"}
	approved(t, r, "ws", "c1", narrow)
	acct := func(source, account string) Line {
		line := lineFor("c1", source)
		line.Account = account
		return line
	}
	if got := reasonsOf(t, r, "c1", "2026-03", 1, acct("m", "acct-b")); len(got) != 0 {
		t.Fatalf("the union of one payer's scopes in the month: %v", got)
	}
	if got := reasonsOf(t, r, "c1", "2026-04", 1, acct("a", "acct-b")); strings.Join(got, ",") != ReasonScopeMismatch {
		t.Fatalf("outside the narrowed scope: %v", got)
	}
	if got := reasonsOf(t, r, "c1", "2026-05", 1, acct("y", "acct-a"), unused("u", "1", "0")); len(got) != 0 {
		t.Fatalf("inside the scope, with an unused line: %v", got)
	}
	moved := Version{Number: 3, From: "2026-06-10", Payer: "payer-2", Scope: ScopeAccounts, Accounts: []string{"acct-b"}, End: "2026-12-31", State: TermActive, Author: "alice"}
	approved(t, r, "ws", "c1", moved)
	if got := reasonsOf(t, r, "c1", "2026-06", 1, acct("j", "acct-b")); strings.Join(got, ",") != ReasonScopeMismatch+","+ReasonPayerMovedInMonth {
		t.Fatalf("no union across payers: %v", got)
	}
	if got := reasonsOf(t, r, "c1", "2026-07", 1, acct("k", "acct-b")); len(got) != 0 {
		t.Fatalf("after the move: %v", got)
	}
}

func TestTheNewReasonsInOrder(t *testing.T) {
	r := open(t)
	record(t, r, commitmentOf("c1", PaymentAll, "1", RecoveryCharged))
	record(t, r, commitmentOf("c2", PaymentAll, "1", RecoveryCharged))
	record(t, r, onPayer("c9", "payer-2"))
	write(t, r, "c2", "2026-01", 1, "1", "0", lineFor("c2", "dup"))
	approved(t, r, "ws", "c1", Version{Number: 2, From: "2026-04-10", Payer: "payer-1", Scope: ScopeAccounts, Accounts: []string{"acct-z"}, End: "2026-12-31", State: TermActive, Author: "alice"})
	approved(t, r, "ws", "c1", move(3, "2026-05-10", "payer-2"))
	all := []Line{
		{Source: "dup", Kind: LineUsed, Commitment: "c1", Account: "acct-a", Recurring: "1", Amortized: "2", List: "1"},
		{Source: "f", Kind: LineUsed, Commitment: "c7", Account: "acct-a", Recurring: "1", Amortized: "0", List: "1"},
	}
	write(t, r, "c1", "2026-05", 1, "5", "2", all...)
	want := []string{ReasonForeignCommitment, ReasonDuplicateSource, ReasonCostNotPreserved, ReasonPrepaidExceeded, ReasonScopeMismatch, ReasonPayerMovedInMonth}
	if got := seal(t, r, "c1", "2026-05", 1).Reasons; strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("every reason: %v", got)
	}
	r2 := open(t)
	record(t, r2, commitmentOf("c1", PaymentAll, "1", RecoveryCharged))
	record(t, r2, commitmentOf("c2", PaymentAll, "1", RecoveryCharged))
	write(t, r2, "c2", "2026-01", 1, "1", "0", lineFor("c2", "dup"))
	write(t, r2, "c1", "2026-09", 1, "5", "2", all...)
	approved(t, r2, "ws", "c1", Version{Number: 2, From: "2026-06-10", Payer: "payer-1", Scope: ScopeAccounts, Accounts: []string{"acct-z"}, End: "2026-06-30", State: TermCancelled, Author: "alice"})
	resumed := move(3, "2026-06-20", "payer-1")
	resumed.End = "2026-06-30"
	if _, err := r2.ProposeVersion("ws", "c1", resumed); kind(err) != "rejected" {
		t.Fatalf("a version after a cancellation within its days: %v", err)
	}
	want = []string{ReasonForeignCommitment, ReasonDuplicateSource, ReasonCostNotPreserved, ReasonPrepaidExceeded, ReasonOutsideTerm}
	if got := seal(t, r2, "c1", "2026-09", 1).Reasons; strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("outside the term with the others: %v", got)
	}
}

func TestVersionDigestsAndThePeriodPrint(t *testing.T) {
	_, p := example(t)
	if p.View().Digest != "6481800782ebdc187998fefe761db5eb8d1e06652b2bb1898455b52e8f8eaed1" || len(p.View().Versions) != 1 || p.View().Versions[0].Number != 1 {
		t.Fatalf("the v1 bytes of main: %s", p.View().Digest)
	}
	r := open(t)
	record(t, r, commitmentOf("c1", PaymentNone, "0", RecoveryCharged))
	write(t, r, "c1", "2026-01", 1, "1", "0", lineFor("c1", "a"))
	approved(t, r, "ws", "c1", Version{Number: 2, From: "2026-03-10", Payer: "payer-1", Scope: ScopeAccounts, Accounts: []string{"acct-a"}, End: "2026-12-31", State: TermActive, Author: "alice"})
	listed, _ := r.Versions("ws", "c1")
	one, two := listed.Versions[0].Digest, listed.Versions[1].Digest
	if two != printed("commitment_version_v1", "ws", "c1", "2", "2026-03-10", "payer-1", ScopeAccounts, "1", "acct-a", "2026-12-31", TermActive, "", "alice") ||
		one != printed("commitment_version_v1", "ws", "c1", "1", "2026-01-01", "payer-1", ScopePayerShared, "0", "2026-12-31", TermActive, "", "") {
		t.Fatal("version digests")
	}
	head := []string{"ws", "c1", "aws", "payer-1", KindSavings, "USD", "2026-01", "2026-12", PaymentNone, "0", "0.01", RecoveryCharged}
	for _, check := range []struct {
		month, source string
		label         string
		tail          []string
		stamps        []VersionStamp
	}{
		{"2026-03", "m", "commitment_period_v2", []string{"2", "1", one, "2", two, "", "", "", "1", "", "0", NotProvidedBySource, ""}, []VersionStamp{{1, one}, {2, two}}},
		{"2026-04", "b", "commitment_period_v2", []string{"1", "2", two, "", "", "", "1", "", "0", NotProvidedBySource, ""}, []VersionStamp{{2, two}}},
		{"2026-01", "a", "commitment_period_v1", nil, []VersionStamp{{1, one}}},
	} {
		if check.month != "2026-01" {
			write(t, r, "c1", check.month, 1, "1", "0", lineFor("c1", check.source))
		}
		view := sealed(t, r, "c1", check.month, 1).View()
		fields := append(append([]string{check.label}, head...), check.month, "1", "1", "0", "1", check.source, "used", "c1", "acct-a", "1", "0", "1")
		if view.Digest != printed(append(fields, check.tail...)...) || !sameStamps(view.Versions, check.stamps) {
			t.Fatalf("%s print: %+v", check.month, view)
		}
	}
	c := commitmentOf("c1", PaymentNone, "0", RecoveryCharged)
	facts := Facts{Recurring: "1", Amortized: "0", Lines: []Line{lineFor("c1", "b")}}
	seen := map[string]string{}
	for name, stamps := range map[string][]VersionStamp{
		"version 1":           {{1, "d"}},
		"version 1 digest":    {{1, "e"}},
		"version 2":           {{2, "d"}},
		"version 3":           {{3, "d"}},
		"version 2 digest":    {{2, "e"}},
		"both":                {{1, "d"}, {2, "d"}},
		"both, other digest":  {{1, "d"}, {2, "e"}},
		"none":                {},
		"a byte moved across": {{1, "d"}, {2, "dd"}},
		"a byte moved back":   {{1, "dd"}, {2, "d"}},
	} {
		got := periodDigest("ws", c, "2026-04", 1, facts, stamps)
		if earlier, ok := seen[got]; ok && name != "version 1 digest" && earlier != "version 1 digest" {
			t.Errorf("%s has the digest of %s", name, earlier)
		}
		seen[got] = name
	}
	if periodDigest("ws", c, "2026-04", 1, facts, []VersionStamp{{1, "d"}}) != periodDigest("ws", c, "2026-04", 1, facts, []VersionStamp{{1, "e"}}) {
		t.Fatal("version 1 alone keeps the v1 print")
	}
	base := Version{Number: 2, From: "2026-03-10", Payer: "payer-1", Scope: ScopeAccounts, Accounts: []string{"acct-a"}, End: "2026-12-31", State: TermActive, Author: "alice"}
	seenVersions := map[string]string{versionDigest("ws", "c1", base): "base"}
	for name, change := range map[string]func(*Version, *string, *string){
		"workspace": func(v *Version, w, id *string) { *w = "ws2" },
		"id":        func(v *Version, w, id *string) { *id = "c2" },
		"number":    func(v *Version, w, id *string) { v.Number = 3 },
		"from":      func(v *Version, w, id *string) { v.From = "2026-03-11" },
		"payer":     func(v *Version, w, id *string) { v.Payer = "payer-2" },
		"scope":     func(v *Version, w, id *string) { v.Scope, v.Accounts = ScopePayerShared, nil },
		"accounts":  func(v *Version, w, id *string) { v.Accounts = []string{"acct-b"} },
		"end":       func(v *Version, w, id *string) { v.End = "2026-11-30" },
		"state":     func(v *Version, w, id *string) { v.State = TermCancelled },
		"exchange":  func(v *Version, w, id *string) { v.Exchange = "c3" },
		"author":    func(v *Version, w, id *string) { v.Author = "carol" },
	} {
		v, ws, id := base, "ws", "c1"
		v.Accounts = append([]string{}, base.Accounts...)
		change(&v, &ws, &id)
		got := versionDigest(ws, id, v)
		if earlier, ok := seenVersions[got]; ok {
			t.Errorf("%s has the digest of %s", name, earlier)
		}
		seenVersions[got] = name
	}
}

func TestAMovedCommitmentKeepsOneSourceKey(t *testing.T) {
	r := open(t)
	record(t, r, commitmentOf("c1", PaymentNone, "0", RecoveryCharged))
	record(t, r, onPayer("c3", "payer-2"))
	approved(t, r, "ws", "c1", move(2, "2026-03-01", "payer-2"))
	write(t, r, "c1", "2026-01", 1, "1", "0", lineFor("c1", "x"))
	if got := reasonsOf(t, r, "c1", "2026-04", 1, lineFor("c1", "x")); strings.Join(got, ",") != ReasonDuplicateSource {
		t.Fatalf("one key across the move: %v", got)
	}
	if got := reasonsOf(t, r, "c3", "2026-04", 1, lineFor("c3", "x")); len(got) != 0 {
		t.Fatalf("another identity payer keeps its own key: %v", got)
	}
}

func linearOrders(t *testing.T, build func() *Registry, a, b func(*Registry) string) {
	t.Helper()
	orders := map[string]bool{}
	for _, aFirst := range []bool{true, false} {
		r := build()
		var x, y string
		if aFirst {
			x, y = a(r), b(r)
		} else {
			y = b(r)
			x = a(r)
		}
		orders[x+" | "+y] = true
	}
	for round := 0; round < 200; round++ {
		r := build()
		var x, y string
		race(func() { x = a(r) }, func() { y = b(r) })
		if !orders[x+" | "+y] {
			t.Fatalf("round %d: %q is no sequential order of %v", round, x+" | "+y, orders)
		}
	}
}

func TestAnExchangeVersionRacesLinearizably(t *testing.T) {
	build := func() *Registry {
		r := open(t)
		record(t, r, commitmentOf("c1", PaymentNone, "0", RecoveryCharged))
		record(t, r, commitmentOf("c2", PaymentNone, "0", RecoveryCharged))
		write(t, r, "c1", "2026-07", 1, "1", "0", lineFor("c1", "x"))
		if _, err := r.ProposeVersion("ws", "c1", Version{Number: 2, From: "2026-06-15", Payer: "payer-1", Scope: ScopePayerShared, End: "2026-06-15", State: TermExchanged, Exchange: "c2", Author: "alice"}); err != nil {
			t.Fatal(err)
		}
		write(t, r, "c2", "2026-07", 1, "1", "0", lineFor("c2", "y"))
		return r
	}
	approve := func(r *Registry) string {
		_, err := r.ApproveVersion("ws", "c1", 2, "bob")
		listed, _ := r.Versions("ws", "c2")
		return kind(err) + fmt.Sprint(listed.ExchangedFrom)
	}
	sealOld := func(r *Registry) string {
		s, err := r.Seal("ws", "c1", "2026-07", 1)
		return kind(err) + fmt.Sprint(s.Reasons)
	}
	sealNew := func(r *Registry) string {
		s, err := r.Seal("ws", "c2", "2026-07", 1)
		return kind(err) + fmt.Sprint(s.Reasons)
	}
	recordOld := func(r *Registry) string {
		_, err := r.RecordPeriod("ws", "c1", "2026-08", 1, Facts{Recurring: "1", Amortized: "0", Lines: []Line{lineFor("c1", "z")}})
		return kind(err)
	}
	linearOrders(t, build, approve, sealOld)
	linearOrders(t, build, approve, sealNew)
	linearOrders(t, build, approve, recordOld)
}

func TestAMoveVersionRacesLinearizably(t *testing.T) {
	build := func() *Registry {
		r := open(t)
		record(t, r, commitmentOf("c1", PaymentNone, "0", RecoveryCharged))
		record(t, r, onPayer("c9", "payer-2"))
		write(t, r, "c1", "2026-03", 1, "1", "0", lineFor("c1", "m"))
		write(t, r, "c1", "2026-04", 1, "1", "0", lineFor("c1", "a"))
		if _, err := r.ProposeVersion("ws", "c1", move(2, "2026-03-10", "payer-2")); err != nil {
			t.Fatal(err)
		}
		return r
	}
	approve := func(r *Registry) string { _, err := r.ApproveVersion("ws", "c1", 2, "bob"); return kind(err) }
	sealMarch := func(r *Registry) string {
		s, err := r.Seal("ws", "c1", "2026-03", 1)
		return kind(err) + fmt.Sprint(s.Reasons)
	}
	proposeOther := func(r *Registry) string {
		_, err := r.ProposeVersion("ws", "c9", move(2, "2026-05-01", "payer-1"))
		return kind(err)
	}
	linearOrders(t, build, approve, sealMarch)
	linearOrders(t, build, approve, proposeOther)
}

func TestTheVersionSourceHasNoFloatingPointOrComments(t *testing.T) {
	body := readSource("version.go")
	if body == "" {
		t.Fatal("version.go not read")
	}
	for _, word := range []string{"float", "Float", "big.Rat", "//", "/*", "1e"} {
		if strings.Contains(body, word) {
			t.Errorf("version.go contains %q", word)
		}
	}
}

func in2027(t *testing.T) *Registry {
	r := open(t)
	c := commitmentOf("c1", PaymentNone, "0", RecoveryCharged)
	c.First, c.Last = "2027-01", "2027-12"
	record(t, r, c)
	other := onPayer("c9", "payer-2")
	other.First, other.Last = "2027-01", "2027-12"
	record(t, r, other)
	return r
}

func currentOf(t *testing.T, r *Registry, month string) string {
	t.Helper()
	cur, err := r.Current("ws", "c1", month)
	if err != nil {
		t.Fatal(err)
	}
	return cur.State
}

func TestAChangedVersionReopensASealedMonth(t *testing.T) {
	for name, change := range map[string]struct {
		v            Version
		march, april string
	}{
		"a narrowed scope": {Version{Number: 2, From: "2027-03-10", Payer: "payer-1", Scope: ScopeAccounts, Accounts: []string{"acct-z"}, End: "2027-12-31", State: TermActive, Author: "alice"}, "", ReasonScopeMismatch},
		"a payer move":     {Version{Number: 2, From: "2027-03-10", Payer: "payer-2", Scope: ScopePayerShared, End: "2027-12-31", State: TermActive, Author: "alice"}, ReasonPayerMovedInMonth, ""},
	} {
		r := in2027(t)
		if got := reasonsOf(t, r, "c1", "2027-03", 1, lineFor("c1", "m1")); len(got) != 0 || currentOf(t, r, "2027-03") != CurrentSealed {
			t.Fatalf("%s: march before: %v", name, got)
		}
		write(t, r, "c1", "2027-02", 1, "1", "0", lineFor("c1", "f1"))
		write(t, r, "c1", "2027-04", 1, "1", "0", lineFor("c1", "a1"))
		approved(t, r, "ws", "c1", change.v)
		if state := currentOf(t, r, "2027-03"); state != CurrentVersionChanged {
			t.Fatalf("%s: march after the version: %s", name, state)
		}
		if again, err := r.Seal("ws", "c1", "2027-03", 1); err != nil || again.State != StateSealed {
			t.Fatalf("%s: a repeated seal of the sealed revision: %v", name, err)
		}
		if _, err := r.Seal("ws", "c1", "2027-04", 1); kind(err) != "conflict" {
			t.Fatalf("%s: a revision written under other versions: %v", name, err)
		}
		if state := currentOf(t, r, "2027-04"); state != CurrentVersionChanged {
			t.Fatalf("%s: april: %s", name, state)
		}
		if got := seal(t, r, "c1", "2027-02", 1).Reasons; len(got) != 0 || currentOf(t, r, "2027-02") != CurrentSealed {
			t.Fatalf("%s: february is not changed: %v", name, got)
		}
		for month, want := range map[string]string{"2027-03": change.march, "2027-04": change.april} {
			got := reasonsOf(t, r, "c1", month, 2, lineFor("c1", month+"-2"))
			state := CurrentSealed
			if want != "" {
				state = CurrentCorrectionHeld
			}
			if strings.Join(got, ",") != want || currentOf(t, r, month) != state {
				t.Fatalf("%s: revision 2 of %s: %v", name, month, got)
			}
		}
	}
}

func TestAMonthAfterACancellationReadsOutsideTerm(t *testing.T) {
	r := in2027(t)
	if got := reasonsOf(t, r, "c1", "2027-05", 1, lineFor("c1", "may")); len(got) != 0 || currentOf(t, r, "2027-05") != CurrentSealed {
		t.Fatalf("may before: %v", got)
	}
	if got := reasonsOf(t, r, "c1", "2027-03", 1, lineFor("c1", "mar")); len(got) != 0 {
		t.Fatalf("march before: %v", got)
	}
	approved(t, r, "ws", "c1", Version{Number: 2, From: "2027-03-14", Payer: "payer-1", Scope: ScopePayerShared, End: "2027-03-14", State: TermCancelled, Author: "alice"})
	if state := currentOf(t, r, "2027-05"); state != CurrentOutsideTerm {
		t.Fatalf("may after the cancellation: %s", state)
	}
	if state := currentOf(t, r, "2027-03"); state != CurrentVersionChanged {
		t.Fatalf("march after the cancellation: %s", state)
	}
	st := r.workspaces["ws"].commitments["c1"]
	if len(st.inForce("2027-05")) != 0 || len(st.inForce("2027-03")) != 2 || len(st.inForce("2027-02")) != 1 {
		t.Fatal("versions in force around the cancellation")
	}
	if got := reasonsOf(t, r, "c1", "2027-03", 2, lineFor("c1", "mar2")); len(got) != 0 || currentOf(t, r, "2027-03") != CurrentSealed {
		t.Fatalf("a correction of march: %v", got)
	}
}

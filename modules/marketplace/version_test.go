package marketplace

import "testing"

func nextVersion(tx Transaction, number int, first string) TransactionVersion {
	return TransactionVersion{Transaction: tx.ID, Number: number, First: first, Channel: tx.Channel, Collector: tx.Collector, Participants: tx.Participants,
		Subscription: tx.References.Subscription, Order: tx.References.Order, TermEnd: tx.Term.End, Support: SupportIncluded, Evidence: evidenceC}
}

func approveVersion(t testing.TB, r *Registry, v TransactionVersion) {
	t.Helper()
	if _, err := r.ProposeVersion("ws", v, "author-1"); err != nil {
		t.Fatalf("propose %d: %v", v.Number, err)
	}
	if _, err := r.ApproveVersion("ws", v.Transaction, v.Number, "approver-1"); err != nil {
		t.Fatalf("approve %d: %v", v.Number, err)
	}
}

func termsOf(t testing.TB, r *Registry, month string) TermsView {
	t.Helper()
	v, err := r.Terms("ws", "tx-1", month)
	if err != nil {
		t.Fatalf("terms %s: %v", month, err)
	}
	return v
}

func TestVersionRefusals(t *testing.T) {
	tx := buyerPrivate("tx-1")
	r := open(t)
	record(t, r, tx)
	base := nextVersion(tx, 2, "2026-04")
	forms := map[string]func(*TransactionVersion){
		"number one": func(v *TransactionVersion) { v.Number = 1 }, "number high": func(v *TransactionVersion) { v.Number = 1001 },
		"month": func(v *TransactionVersion) { v.First = "2026-00" }, "end": func(v *TransactionVersion) { v.TermEnd = "26-12" },
		"end before first": func(v *TransactionVersion) { v.TermEnd = "2026-03" }, "region": func(v *TransactionVersion) { v.Region = "eu west" },
		"contract": func(v *TransactionVersion) { v.Contract = "c/1" }, "support": func(v *TransactionVersion) { v.Support = "maybe" },
		"evidence": func(v *TransactionVersion) { v.Evidence = "" }, "transaction": func(v *TransactionVersion) { v.Transaction = "" },
		"buyer collector":       func(v *TransactionVersion) { v.Collector = CollectorMarketplace },
		"distributor collector": func(v *TransactionVersion) { v.Collector = CollectorDistributor },
		"payee for a buyer":     func(v *TransactionVersion) { v.Participants.Payee = "msp-1" },
		"no seller":             func(v *TransactionVersion) { v.Participants.Seller = "" },
		"order":                 func(v *TransactionVersion) { v.Order = "o 1" },
		"subscription":          func(v *TransactionVersion) { v.Subscription = "s 1" },
		"end before the term":   func(v *TransactionVersion) { v.First, v.TermEnd = "2025-10", "2025-11" },
	}
	for name, change := range forms {
		v := base
		change(&v)
		if _, err := r.ProposeVersion("ws", v, "author-1"); kind(err) != "invalid" {
			t.Errorf("%s: %v", name, err)
		}
	}
	if _, err := r.ProposeVersion("ws", base, "a b"); kind(err) != "invalid" {
		t.Fatal("author")
	}
	if _, err := r.ProposeVersion("w s", base, "author-1"); kind(err) != "invalid" {
		t.Fatal("workspace")
	}
	for name, v := range map[string]TransactionVersion{
		"gap": nextVersion(tx, 3, "2026-04"), "before the term": nextVersion(tx, 2, "2025-12"), "after the term": nextVersion(tx, 2, "2027-01"),
	} {
		if name == "after the term" {
			v.TermEnd = "2027-06"
		}
		if _, err := r.ProposeVersion("ws", v, "author-1"); kind(err) != "rejected" {
			t.Errorf("%s: %v", name, err)
		}
	}
	state, err := r.ProposeVersion("ws", base, "author-1")
	if err != nil || state.State != VersionPending || state.Author != "author-1" || state.Digest == "" || !state.WrittenAt.Equal(start) {
		t.Fatalf("%+v %v", state, err)
	}
	if again, err := r.ProposeVersion("ws", base, "author-1"); err != nil || again != state {
		t.Fatalf("repeat: %v", err)
	}
	other := base
	other.Region = "eu-west"
	if _, err := r.ProposeVersion("ws", other, "author-1"); kind(err) != "conflict" {
		t.Fatalf("other facts: %v", err)
	}
	if _, err := r.ProposeVersion("ws", base, "author-2"); kind(err) != "conflict" {
		t.Fatalf("other author: %v", err)
	}
	if _, err := r.ProposeVersion("ws", nextVersion(tx, 3, "2026-05"), "author-1"); kind(err) != "rejected" {
		t.Fatalf("while one is pending: %v", err)
	}
	if _, err := r.ApproveVersion("ws", "tx-1", 2, "author-1"); kind(err) != "rejected" {
		t.Fatalf("self-approval: %v", err)
	}
	approved, err := r.ApproveVersion("ws", "tx-1", 2, "approver-1")
	if err != nil || approved.State != VersionApproved || approved.Approver != "approver-1" {
		t.Fatalf("%+v %v", approved, err)
	}
	if again, err := r.ApproveVersion("ws", "tx-1", 2, "approver-1"); err != nil || again != approved {
		t.Fatalf("repeat approval: %v", err)
	}
	if _, err := r.ApproveVersion("ws", "tx-1", 2, "approver-2"); kind(err) != "conflict" {
		t.Fatalf("second approver: %v", err)
	}
	if _, err := r.ProposeVersion("ws", nextVersion(tx, 3, "2026-03"), "author-1"); kind(err) != "rejected" {
		t.Fatalf("earlier first: %v", err)
	}
	if _, err := r.ProposeVersion("ws", nextVersion(tx, 3, "2026-04"), "author-1"); err != nil {
		t.Fatalf("same first: %v", err)
	}
	if _, err := r.WithdrawVersion("ws", "tx-1", 3, "author-2"); kind(err) != "rejected" {
		t.Fatalf("withdraw by another: %v", err)
	}
	withdrawn, err := r.WithdrawVersion("ws", "tx-1", 3, "author-1")
	if err != nil || withdrawn.State != VersionWithdrawn {
		t.Fatalf("withdraw: %v", err)
	}
	if again, err := r.WithdrawVersion("ws", "tx-1", 3, "author-1"); err != nil || again != withdrawn {
		t.Fatalf("repeat withdraw: %v", err)
	}
	if _, err := r.WithdrawVersion("ws", "tx-1", 2, "author-1"); kind(err) != "rejected" {
		t.Fatalf("withdraw an approved version: %v", err)
	}
	if _, err := r.ApproveVersion("ws", "tx-1", 3, "approver-1"); kind(err) != "rejected" {
		t.Fatalf("approve a withdrawn version: %v", err)
	}
	if _, err := r.ApproveVersion("ws", "tx-1", 4, "approver-1"); kind(err) != "not_found" {
		t.Fatalf("a missing version: %v", err)
	}
	for name, call := range map[string]func() error{
		"approve number":  func() error { _, err := r.ApproveVersion("ws", "tx-1", 1, "approver-1"); return err },
		"withdraw number": func() error { _, err := r.WithdrawVersion("ws", "tx-1", 1001, "author-1"); return err },
		"approve actor":   func() error { _, err := r.ApproveVersion("ws", "tx-1", 2, ""); return err },
		"versions":        func() error { _, err := r.Versions("ws", ""); return err },
	} {
		if kind(call()) != "invalid" {
			t.Errorf("%s", name)
		}
	}
	if _, err := r.ProposeVersion("ws", nextVersion(tx, 4, "2026-05"), "author-1"); kind(err) != "limit" {
		t.Fatalf("limit: %v", err)
	}
	all, err := r.Versions("ws", "tx-1")
	if err != nil || len(all) != 3 || all[0].State != VersionApproved || all[0].Version.Support != SupportUnknown || all[0].Version.Evidence != "" || all[0].Author != "" ||
		all[1].State != VersionApproved || all[2].State != VersionWithdrawn {
		t.Fatalf("%+v %v", all, err)
	}
}

func TestTermsAcrossMonthsAndVersions(t *testing.T) {
	tx := deal("tx-1", RoleReseller, ChannelMarketplace, TypePrivate, CollectorMSP)
	r := open(t)
	record(t, r, tx)
	for month, want := range map[string]string{"2025-12": TermNotStarted, "2026-01": TermActive, "2026-12": TermActive, "2027-01": TermEnded} {
		v := termsOf(t, r, month)
		if v.State != want || v.Version != 1 || v.ContractState != ContractUnlinked || v.Support != SupportUnknown || v.Type != TypePrivate || v.Voided || v.Start != "2026-01" || v.End != "2026-12" {
			t.Errorf("%s: %+v", month, v)
		}
	}
	second := nextVersion(tx, 2, "2026-05")
	second.Channel, second.Collector, second.Participants.Seller = ChannelDistributor, CollectorDistributor, "dist-1"
	second.Region, second.Contract, second.TermEnd = "eu-west", "contract-1", "2026-08"
	approveVersion(t, r, second)
	april, may, september := termsOf(t, r, "2026-04"), termsOf(t, r, "2026-05"), termsOf(t, r, "2026-09")
	if april.Version != 1 || april.Channel != ChannelMarketplace || april.State != TermActive || april.End != "2026-12" {
		t.Fatalf("april %+v", april)
	}
	if may.Version != 2 || may.Channel != ChannelDistributor || may.Collector != CollectorDistributor || may.Region != "eu-west" || may.Contract != "contract-1" ||
		may.ContractState != ContractUnchecked || may.Support != SupportIncluded || may.End != "2026-08" || may.State != TermActive {
		t.Fatalf("may %+v", may)
	}
	if september.State != TermEnded || september.Version != 2 {
		t.Fatalf("september %+v", september)
	}
	renewal := nextVersion(tx, 3, "2026-08")
	renewal.TermEnd = "2027-12"
	approveVersion(t, r, renewal)
	if v := termsOf(t, r, "2027-06"); v.State != TermActive || v.Version != 3 || v.Contract != "" || v.ContractState != ContractUnlinked {
		t.Fatalf("renewal %+v", v)
	}
	if _, err := r.Terms("ws", "tx-1", "2026-1"); kind(err) != "invalid" {
		t.Fatal("month")
	}
	late := nextVersion(tx, 4, "2028-01")
	late.TermEnd = "2028-06"
	if _, err := r.ProposeVersion("ws", late, "author-1"); kind(err) != "rejected" {
		t.Fatalf("after the renewed end: %v", err)
	}
}

func TestAVoidIsTwoPersonAndBlocksNewFacts(t *testing.T) {
	tx := deal("tx-1", RoleReseller, ChannelMarketplace, TypePrivate, CollectorMSP)
	r := open(t)
	record(t, r, tx)
	write(t, r, "tx-1", "2026-03", 1, exampleFacts())
	settlementFacts := SettlementFacts{State: SettlementExpected, Currency: "USD", Gross: "800", Fee: "24", Refund: "0", Tax: "0", Hold: "0", Net: "776"}
	if _, err := r.RecordSettlement("ws", "tx-1", "s1", 1, settlementFacts); err != nil {
		t.Fatal(err)
	}
	pending := terms("pol", "1", "tx-1", "0.1", []string{KindInfrastructure}, Excluded)
	if _, err := r.RecordPolicy("ws", pending, "author-1"); err != nil {
		t.Fatal(err)
	}
	if _, err := r.ProposeVersion("ws", nextVersion(tx, 2, "2026-04"), "author-1"); err != nil {
		t.Fatal(err)
	}
	for name, call := range map[string]func() error{
		"reason": func() error { _, err := r.VoidTransaction("ws", "tx-1", "mistake", evidenceA, "author-1"); return err },
		"evidence": func() error {
			_, err := r.VoidTransaction("ws", "tx-1", VoidReasonWrongIdentity, "", "author-1")
			return err
		},
		"author": func() error {
			_, err := r.VoidTransaction("ws", "tx-1", VoidReasonWrongIdentity, evidenceA, "")
			return err
		},
		"approver": func() error { _, err := r.ApproveVoid("ws", "tx-1", ""); return err },
		"withdraw": func() error { _, err := r.WithdrawVoid("ws", "", "author-1"); return err },
		"read":     func() error { _, err := r.Void("", "tx-1"); return err },
	} {
		if kind(call()) != "invalid" {
			t.Errorf("%s", name)
		}
	}
	for name, call := range map[string]func() error{
		"approve":  func() error { _, err := r.ApproveVoid("ws", "tx-1", "approver-1"); return err },
		"withdraw": func() error { _, err := r.WithdrawVoid("ws", "tx-1", "author-1"); return err },
		"read":     func() error { _, err := r.Void("ws", "tx-1"); return err },
	} {
		if kind(call()) != "not_found" {
			t.Errorf("%s before a void", name)
		}
	}
	first, err := r.VoidTransaction("ws", "tx-1", VoidReasonWithdrawn, evidenceA, "author-1")
	if err != nil || first.State != VoidPending {
		t.Fatalf("%+v %v", first, err)
	}
	if again, err := r.VoidTransaction("ws", "tx-1", VoidReasonWithdrawn, evidenceA, "author-1"); err != nil || again != first {
		t.Fatalf("repeat: %v", err)
	}
	for name, call := range map[string]func() error{
		"reason": func() error {
			_, err := r.VoidTransaction("ws", "tx-1", VoidReasonWrongIdentity, evidenceA, "author-1")
			return err
		},
		"evidence": func() error {
			_, err := r.VoidTransaction("ws", "tx-1", VoidReasonWithdrawn, evidenceC, "author-1")
			return err
		},
		"author": func() error {
			_, err := r.VoidTransaction("ws", "tx-1", VoidReasonWithdrawn, evidenceA, "author-2")
			return err
		},
	} {
		if kind(call()) != "conflict" {
			t.Errorf("another void by %s", name)
		}
	}
	if _, err := r.WithdrawVoid("ws", "tx-1", "author-2"); kind(err) != "rejected" {
		t.Fatalf("withdraw by another: %v", err)
	}
	if w, err := r.WithdrawVoid("ws", "tx-1", "author-1"); err != nil || w.State != VoidWithdrawn {
		t.Fatalf("withdraw: %v", err)
	}
	if w, err := r.WithdrawVoid("ws", "tx-1", "author-1"); err != nil || w.State != VoidWithdrawn {
		t.Fatalf("repeat withdraw: %v", err)
	}
	if _, err := r.WithdrawVoid("ws", "tx-1", "author-2"); kind(err) != "rejected" {
		t.Fatalf("repeat withdraw by another: %v", err)
	}
	if _, err := r.ApproveVoid("ws", "tx-1", "approver-1"); kind(err) != "not_found" {
		t.Fatalf("approve a withdrawn void: %v", err)
	}
	if _, err := r.VoidTransaction("ws", "tx-1", VoidReasonWrongIdentity, evidenceB, "author-1"); err != nil {
		t.Fatalf("a new void after a withdrawal: %v", err)
	}
	if _, err := r.ApproveVoid("ws", "tx-1", "author-1"); kind(err) != "rejected" {
		t.Fatalf("self-approval: %v", err)
	}
	if termsOf(t, r, "2026-03").Voided {
		t.Fatal("a pending void voids")
	}
	done, err := r.ApproveVoid("ws", "tx-1", "approver-1")
	if err != nil || done.State != VoidApproved || done.Approver != "approver-1" || done.Reason != VoidReasonWrongIdentity || done.Evidence != evidenceB {
		t.Fatalf("%+v %v", done, err)
	}
	if again, err := r.ApproveVoid("ws", "tx-1", "approver-1"); err != nil || again != done {
		t.Fatalf("repeat approval: %v", err)
	}
	if _, err := r.ApproveVoid("ws", "tx-1", "approver-2"); kind(err) != "conflict" {
		t.Fatalf("another approver: %v", err)
	}
	if _, err := r.WithdrawVoid("ws", "tx-1", "author-1"); kind(err) != "rejected" {
		t.Fatalf("withdraw an approved void: %v", err)
	}
	if again, err := r.VoidTransaction("ws", "tx-1", VoidReasonWrongIdentity, evidenceB, "author-1"); err != nil || again != done {
		t.Fatalf("repeat of an approved void: %v", err)
	}
	if read, err := r.Void("ws", "tx-1"); err != nil || read != done {
		t.Fatalf("read: %v", err)
	}
	refused := map[string]func() error{
		"statement":  func() error { _, err := r.RecordStatement("ws", "tx-1", "2026-04", 1, exampleFacts()); return err },
		"revision":   func() error { _, err := r.RecordStatement("ws", "tx-1", "2026-03", 2, exampleFacts()); return err },
		"settlement": func() error { _, err := r.RecordSettlement("ws", "tx-1", "s2", 1, settlementFacts); return err },
		"policy": func() error {
			_, err := r.RecordPolicy("ws", terms("pol", "2", "tx-1", "0.1", []string{KindInfrastructure}, Excluded), "author-1")
			return err
		},
		"policy approval": func() error { _, err := r.ApprovePolicy("ws", "pol", "1", "approver-1"); return err },
		"version":         func() error { _, err := r.ApproveVersion("ws", "tx-1", 2, "approver-1"); return err },
		"new version":     func() error { _, err := r.ProposeVersion("ws", nextVersion(tx, 3, "2026-05"), "author-1"); return err },
	}
	for name, call := range refused {
		if err := call(); kind(err) != "rejected" {
			t.Errorf("%s after a void: %v", name, err)
		}
	}
	if _, err := r.RecordStatement("ws", "tx-1", "2026-03", 1, exampleFacts()); err != nil {
		t.Fatalf("a repeat writes nothing: %v", err)
	}
	if _, err := r.RecordSettlement("ws", "tx-1", "s1", 2, settlementFacts); err != nil {
		t.Fatalf("a provider revision of an existing settlement stays recordable: %v", err)
	}
	if _, err := r.Seal("ws", "tx-1", "2026-03", 1); err != nil {
		t.Fatalf("a seal judges recorded facts: %v", err)
	}
	if v := termsOf(t, r, "2026-03"); !v.Voided {
		t.Fatal("terms of a voided transaction")
	}
	if _, err := r.Transaction("ws", "tx-1"); err != nil {
		t.Fatal("a voided transaction keeps its records")
	}
}

func TestAnotherWorkspaceIsAMissingTransaction(t *testing.T) {
	tx := buyerPrivate("tx-1")
	r := open(t)
	record(t, r, tx)
	if _, err := r.RecordTransaction("ws2", buyerPrivate("tx-2")); err != nil {
		t.Fatal(err)
	}
	v := nextVersion(tx, 2, "2026-04")
	for _, ws := range []string{"ws2", "ws3"} {
		calls := map[string]func() error{
			"propose":  func() error { _, err := r.ProposeVersion(ws, v, "author-1"); return err },
			"approve":  func() error { _, err := r.ApproveVersion(ws, "tx-1", 2, "approver-1"); return err },
			"withdraw": func() error { _, err := r.WithdrawVersion(ws, "tx-1", 2, "author-1"); return err },
			"versions": func() error { _, err := r.Versions(ws, "tx-1"); return err },
			"terms":    func() error { _, err := r.Terms(ws, "tx-1", "2026-03"); return err },
			"void": func() error {
				_, err := r.VoidTransaction(ws, "tx-1", VoidReasonWithdrawn, evidenceA, "author-1")
				return err
			},
			"approve v": func() error { _, err := r.ApproveVoid(ws, "tx-1", "approver-1"); return err },
			"withdraw v": func() error {
				_, err := r.WithdrawVoid(ws, "tx-1", "author-1")
				return err
			},
			"read void": func() error { _, err := r.Void(ws, "tx-1"); return err },
		}
		for name, call := range calls {
			if err := call(); kind(err) != "not_found" {
				t.Errorf("%s %s: %v", ws, name, err)
			}
		}
	}
	if vs, _ := r.Versions("ws", "tx-1"); len(vs) != 1 {
		t.Fatal("another workspace wrote")
	}
}

func TestEveryVersionFieldChangesItsDigest(t *testing.T) {
	tx := deal("tx-1", RoleReseller, ChannelMarketplace, TypePrivate, CollectorMSP)
	base := nextVersion(tx, 2, "2026-04")
	digest := func(ws string, v TransactionVersion, author string) string {
		r := open(t)
		record(t, r, tx)
		if ws != "ws" {
			if _, err := r.RecordTransaction(ws, tx); err != nil {
				t.Fatal(err)
			}
		}
		state, err := r.ProposeVersion(ws, v, author)
		if err != nil {
			t.Fatalf("%+v: %v", v, err)
		}
		return state.Digest
	}
	pinned := digest("ws", base, "author-1")
	want := printed("marketplace_version_v1", "ws", "tx-1", "2", "2026-04", ChannelMarketplace, CollectorMSP, "isv-1", "isv-1", "msp-1", "aws", "msp-1",
		"", "", "2026-12", "", "", SupportIncluded, evidenceC, "author-1")
	if pinned != want {
		t.Fatalf("version digest %s", pinned)
	}
	seen := map[string]bool{pinned: true}
	variants := []func(*TransactionVersion){
		func(v *TransactionVersion) { v.First = "2026-05" }, func(v *TransactionVersion) { v.Channel = ChannelDistributor },
		func(v *TransactionVersion) { v.Participants.SoftwareProvider = "isv-2" }, func(v *TransactionVersion) { v.Participants.Seller = "isv-2" },
		func(v *TransactionVersion) { v.Participants.Reseller = "msp-2" }, func(v *TransactionVersion) { v.Participants.Issuer = "isv-2" },
		func(v *TransactionVersion) { v.Participants.Payee = "msp-2" }, func(v *TransactionVersion) { v.Subscription = "sub-1" },
		func(v *TransactionVersion) { v.Order = "ord-1" }, func(v *TransactionVersion) { v.TermEnd = "2026-11" },
		func(v *TransactionVersion) { v.Region = "eu-west" }, func(v *TransactionVersion) { v.Contract = "contract-1" },
		func(v *TransactionVersion) { v.Support = SupportNotIncluded }, func(v *TransactionVersion) { v.Evidence = evidenceB },
		func(v *TransactionVersion) { v.Collector = CollectorMarketplace },
	}
	for index, change := range variants {
		v := base
		change(&v)
		d := digest("ws", v, "author-1")
		if seen[d] {
			t.Errorf("variant %d", index)
		}
		seen[d] = true
	}
	for index, d := range []string{digest("ws", base, "author-2"), digest("ws2", base, "author-1")} {
		if seen[d] {
			t.Errorf("author or workspace %d", index)
		}
		seen[d] = true
	}
}

func TestAVoidedTransactionDoesNotHoldItsReplacement(t *testing.T) {
	r := open(t)
	record(t, r, buyerPrivate("tx-1"))
	withOwn := exampleFacts()
	withOwn.Lines = append(withOwn.Lines, line("own-1", KindOther, "5", notApplied()))
	write(t, r, "tx-1", "2026-03", 1, withOwn)
	seal(t, r, "tx-1", "2026-03", 1)
	record(t, r, buyerPrivate("tx-2"))
	write(t, r, "tx-2", "2026-03", 1, exampleFacts())
	if state := seal(t, r, "tx-2", "2026-03", 1); state.State != StateHeld || len(state.Reasons) != 1 || state.Reasons[0] != ReasonDuplicateSource {
		t.Fatalf("a live duplicate: %+v", state)
	}
	write(t, r, "tx-1", "2026-04", 1, Facts{Lines: []Line{line("own-1", KindOther, "5", notApplied())}})
	if _, err := r.VoidTransaction("ws", "tx-1", VoidReasonWrongIdentity, evidenceA, "author-1"); err != nil {
		t.Fatal(err)
	}
	if _, err := r.ApproveVoid("ws", "tx-1", "approver-1"); err != nil {
		t.Fatal(err)
	}
	if state := seal(t, r, "tx-1", "2026-04", 1); state.State != StateHeld || state.Reasons[0] != ReasonDuplicateSource {
		t.Fatalf("a voided transaction's own months still count: %+v", state)
	}
	if state := seal(t, r, "tx-2", "2026-03", 1); state.State != StateSealed || len(state.Reasons) != 0 {
		t.Fatalf("the replacement after the void: %+v", state)
	}
	record(t, r, buyerPrivate("tx-3"))
	write(t, r, "tx-3", "2026-03", 1, exampleFacts())
	if state := seal(t, r, "tx-3", "2026-03", 1); state.State != StateHeld || state.Reasons[0] != ReasonDuplicateSource {
		t.Fatalf("a duplicate of the replacement: %+v", state)
	}
}

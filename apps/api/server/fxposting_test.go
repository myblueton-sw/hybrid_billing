package server

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/myblueton-sw/hybrid_billing/modules/commands"
	"github.com/myblueton-sw/hybrid_billing/modules/fx"
)

type fxPostingWorld struct {
	fxWorld
	x         formulaIssuance
	candidate chargeCandidate
	need      string
}

func fxAccountingKey(date string) fx.Key {
	return fx.Key{Source: "bank", Series: "books", Base: "USD", Quote: "EUR", Date: date}
}

func newFXPostingWorld(t *testing.T) fxPostingWorld {
	t.Helper()
	x := formulaIssuanceWorld(t)
	f := x.f
	candidate, err := f.s.chargeProducer.candidates.financialCandidate(SampleWorkspace, "formula-candidate")
	f.must(err)
	in := candidate.Envelope.Input
	source, err := x.read()
	f.must(err)
	date := fxPostingDate(source.Basis, 0)
	effective := f.s.clock().UTC().Format(time.DateOnly)
	f.must(f.s.grantFX(SampleAdmin3, f.s.clock()))
	f.s.cfg.Access.FXBooksCurrency = "EUR"
	f.s.cfg.Access.FXOwnerDecisions = FXOwnerDecisionsNamed
	w := fxWorld{world: f}
	contract := in.Normalized.Binding.Contract
	w.fxWrite(func(r *fx.Registry, ws string) error {
		version := fx.VersionInput{Version: 1, Effective: effective, Author: "author", Method: fx.MethodDated, RateSource: "bank", Series: "books",
			Construction: fx.ConstructionDirect, Rule: fx.RuleHold, Spread: "0", Fee: "0", QuoteScale: 4, QuoteMode: "half_even", Tolerance: "0.0001", Quantum: "0.01",
			AmountMode: "half_even", Order: fx.Order}
		_, err := r.RecordPolicyVersion(ws, "books", fx.PolicyAttributes{Level: fx.LevelContract, Key: contract, Purpose: "accounting", Source: "USD", Target: "EUR"}, version)
		if err == nil {
			_, err = r.RecordPolicyApproval(ws, "books", 1, fx.Approvals{Approvers: []string{"boss"}, Reference: "ok"})
		}
		if err == nil {
			_, err = r.RecordObservation(ws, fx.ObservationInput{Key: fxAccountingKey(date), Revision: 1, Unit: 1, Value: "0.9137", Origin: fx.OriginManual, Evidence: "doc", Recorder: "clerk"})
		}
		if err == nil {
			_, err = r.RecordObservationApproval(ws, fxAccountingKey(date), 1, "boss", "ok")
		}
		return err
	})
	w.a, w.b, w.c, w.m = f.as(AdminLogin), f.as(Admin2Login), f.as(Admin3Login), f.as(MemberLogin)
	w.stagePolicy(t, "fx_snapshot_approval_policy", "fxs-1", "1", "fx")
	w.fxAuthority(t, "fx_snapshot_approval_authority", "snap-top", SampleAdmin3, "EUR", "5000")
	need := strings.Join([]string{"accounting", "USD", "EUR", in.Customer, contract, date}, ",")
	return fxPostingWorld{fxWorld: w, x: x, candidate: candidate, need: need}
}

func (w fxPostingWorld) released(t *testing.T, id, needs string) {
	t.Helper()
	digest := w.prepared(t, id, needs)
	ok(t, "request", w.onSnapshot(w.b, fxSnapshotRequestApproval, id, "digest", digest))
	ok(t, "approve", w.onSnapshot(w.c, fxSnapshotApprove, id, "digest", digest))
	ok(t, "release", w.onSnapshot(w.c, fxSnapshotRelease, id, "digest", digest))
}

func (w fxPostingWorld) post(a actor, document, snapshot string) reply {
	return w.runWith(a, w.revision(w.a), fxc(fxPostingRecord), fxTarget, map[string]string{"document": document, "snapshot": snapshot})
}

func (w fxPostingWorld) postings(a actor, query string) reply {
	return w.fxGet(a, "postings"+query)
}

func (w fxPostingWorld) postingRefused(t *testing.T, name, document, snapshot, reason string) {
	t.Helper()
	if got := w.post(w.c, document, snapshot); got.status != http.StatusUnprocessableEntity || got.body["code"] != string(commands.PrerequisiteFailed) {
		t.Errorf("%s: %d %s", name, got.status, got.raw)
	}
	err := inputAuthorityAs(w.world, w.c, func() error {
		_, err := fxHandler{s: w.s, kind: fxPostingRecord}.posting(commands.Context{Workspace: SampleWorkspace, User: SampleAdmin3, Client: ConsoleClient, Fields: map[string]string{"document": document, "snapshot": snapshot}, Rationale: "books"})
		return err
	})
	var failure *commands.Failure
	if !errors.As(err, &failure) || failure.Code != commands.PrerequisiteFailed || fmt.Sprint(failure.Fields) != "["+reason+"]" {
		t.Errorf("%s: want %s, got %v", name, reason, err)
	}
}

type failingTransport struct{ t *testing.T }

func (f failingTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	f.t.Errorf("a posting made an outbound call to %s", r.URL)
	return nil, errors.New("no outbound call is allowed")
}

type failingProvider struct{ t *testing.T }

func (f failingProvider) Fetch(context.Context, fx.FetchRequest) (fx.FetchResponse, error) {
	f.t.Error("a posting called the rate provider")
	return fx.FetchResponse{}, errors.New("no provider call is allowed")
}

func TestAPostingIntentIsRecordedAfterTheFinalApprovalWithAReleasedAccountingSnapshot(t *testing.T) {
	w := newFXPostingWorld(t)
	held := http.DefaultTransport
	http.DefaultTransport = failingTransport{t}
	t.Cleanup(func() { http.DefaultTransport = held })
	w.s.fx.provider = failingProvider{t}
	w.code(t, "an unreleased snapshot", w.post(w.c, "issuance-final", "missing-snap"), http.StatusUnprocessableEntity, string(commands.InvalidStage))
	w.prepared(t, "acct-prepared", w.need)
	w.postingRefused(t, "a prepared snapshot", "issuance-final", "acct-prepared", fxPostingUnreleased)
	w.released(t, "acct-snap", w.need)
	w.code(t, "an unknown document", w.post(w.c, "no-final", "acct-snap"), http.StatusUnprocessableEntity, string(commands.InvalidStage))
	w.code(t, "without activate_fx", w.post(w.m, "issuance-final", "acct-snap"), http.StatusForbidden, string(commands.PermissionDenied))
	got := ok(t, "posting", w.post(w.c, "issuance-final", "acct-snap"))
	if got["state"] != fxPostingState || got["books_currency"] != "EUR" || got["lines"] != "2" {
		t.Fatalf("posting %v", got)
	}
	again := ok(t, "the same posting again", w.post(w.c, "issuance-final", "acct-snap"))
	if again["accounting_total"] != got["accounting_total"] {
		t.Fatalf("a repeated posting changed %v %v", got, again)
	}
	w.released(t, "acct-snap-2", w.need)
	w.code(t, "another snapshot for a recorded document", w.post(w.c, "issuance-final", "acct-snap-2"), http.StatusConflict, string(commands.RevisionConflict))
	posting := w.s.fx.postings[[2]string{SampleWorkspace, "issuance-final"}]
	rows, err := w.x.read()
	w.must(err)
	if posting.Label != fxPostingLabel || posting.BillingCurrency != "USD" || posting.SourceCurrency != "USD" || posting.BooksCurrency != "EUR" || posting.Scale != 2 || posting.BillingTotal != rows.Basis.Net ||
		posting.FinalDigest != w.x.digest || posting.IssuanceDigest != rows.Digest || len(posting.Lines) != 2 {
		t.Fatalf("posting intent %+v", posting)
	}
	for i, line := range posting.Lines {
		if line.Line != rows.Basis.Rows[i].Line || line.Billing != rows.Basis.Rows[i].Net || line.Source != w.candidate.Envelope.Result.Charges[i].Amount || line.Accounting == "" || line.Accounting == line.Billing {
			t.Fatalf("posting line %d %+v", i, line)
		}
	}
	foreign := posting
	foreign.Workspace, foreign.Document = "other-workspace", "aaa-foreign"
	w.s.domain.Lock()
	w.s.fx.postings[[2]string{foreign.Workspace, foreign.Document}] = foreign
	w.s.domain.Unlock()
	page := w.postings(w.c, "")
	if listed, _ := page.body["postings"].([]any); len(listed) != 1 || strings.Contains(page.raw, "aaa-foreign") || strings.Contains(page.raw, "other-workspace") {
		t.Fatalf("the read showed another workspace's posting %s", page.raw)
	}
	w.s.domain.Lock()
	delete(w.s.fx.postings, [2]string{foreign.Workspace, foreign.Document})
	w.s.domain.Unlock()
	if page.status != 200 || !strings.Contains(page.raw, `"document":"issuance-final"`) || !strings.Contains(page.raw, `"state":"recorded_not_sent"`) {
		t.Fatalf("postings read %s", page.raw)
	}
	if limited := w.postings(w.c, "?limit=1"); limited.status != 200 || limited.body["next"] != "issuance-final" {
		t.Fatalf("a full page %s", limited.raw)
	}
	if after := w.postings(w.c, "?after=issuance-final"); after.status != 200 || !strings.Contains(after.raw, `"postings":[]`) {
		t.Fatalf("after the last document %s", after.raw)
	}
	http.DefaultTransport = held
	restarted := w.restart(nil)
	if kept := restarted.s.fx.postings[[2]string{SampleWorkspace, "issuance-final"}]; kept.AccountingTotal != posting.AccountingTotal || len(kept.Lines) != 2 {
		t.Fatalf("the posting intent did not survive a restart %+v", kept)
	}
}

func TestAPostingIsRefusedWithoutBooksCurrencyOrWithAQuantumOtherThanTheERPScale(t *testing.T) {
	w := newFXPostingWorld(t)
	w.released(t, "acct-snap", w.need)
	w.s.cfg.Access.FXBooksCurrency = ""
	w.postingRefused(t, "books currency off", "issuance-final", "acct-snap", fxPostingBooksOff)
	w.s.cfg.Access.FXBooksCurrency = "USD"
	w.postingRefused(t, "books in the document currency", "issuance-final", "acct-snap", fxPostingSameBooks)
	w.s.cfg.Access.FXBooksCurrency = "EUR"
	w.fxWrite(func(r *fx.Registry, ws string) error {
		table := map[string]string{}
		for _, entry := range r.Quanta() {
			code, quantum, _ := strings.Cut(entry, ":")
			table[code] = quantum
		}
		table["EUR"] = "1"
		return r.SetQuanta(table)
	})
	w.postingRefused(t, "a books quantum other than the ERP scale", "issuance-final", "acct-snap", fxPostingScale)
	if len(w.s.fx.postings) != 0 {
		t.Fatalf("a refused posting was kept %v", w.s.fx.postings)
	}
}

func TestAPostingIsRefusedWithoutTheDocumentNeedOrAfterTheSnapshotIsWithdrawn(t *testing.T) {
	w := newFXPostingWorld(t)
	other := strings.Replace(w.need, "accounting,USD,EUR,", "accounting,USD,EUR,", 1)
	other = other[:strings.LastIndex(other, ",")] + ",2026-09-15"
	w.fxWrite(func(r *fx.Registry, ws string) error {
		_, err := r.RecordObservation(ws, fx.ObservationInput{Key: fxAccountingKey("2026-09-15"), Revision: 1, Unit: 1, Value: "0.9", Origin: fx.OriginManual, Evidence: "doc", Recorder: "clerk"})
		if err == nil {
			_, err = r.RecordObservationApproval(ws, fxAccountingKey("2026-09-15"), 1, "boss", "ok")
		}
		return err
	})
	w.released(t, "other-snap", other)
	w.postingRefused(t, "a snapshot without the document need", "issuance-final", "other-snap", fxPostingNeed)
	w.released(t, "acct-snap", w.need)
	fxWithdrawn(w.fxWorld, "acct-snap")
	w.postingRefused(t, "a withdrawn snapshot", "issuance-final", "acct-snap", fxPostingUnreleased)
	if len(w.s.fx.postings) != 0 {
		t.Fatalf("a refused posting was kept %v", w.s.fx.postings)
	}
}

func TestAPostingIsRefusedBeforeTheFinalApproval(t *testing.T) {
	w := newFXPostingWorld(t)
	w.released(t, "acct-snap", w.need)
	w.s.domain.Lock()
	b := w.s.financialFinals["issuance-final"]
	delete(w.s.financialFinals, "issuance-final")
	w.s.domain.Unlock()
	w.code(t, "no final approval", w.post(w.c, "issuance-final", "acct-snap"), http.StatusUnprocessableEntity, string(commands.InvalidStage))
	w.s.domain.Lock()
	b.Workspace = "other-workspace"
	w.s.financialFinals["issuance-final"] = b
	w.s.domain.Unlock()
	w.code(t, "a final of another workspace", w.post(w.c, "issuance-final", "acct-snap"), http.StatusUnprocessableEntity, string(commands.InvalidStage))
	if len(w.s.fx.postings) != 0 {
		t.Fatalf("a refused posting was kept %v", w.s.fx.postings)
	}
}

func TestAPostingAppendFailureFailsTheFXJournal(t *testing.T) {
	w := newFXPostingWorld(t)
	w.released(t, "acct-snap", w.need)
	w.s.fault = func(at string) bool { return at == "fx-append" }
	w.code(t, "an append failure", w.post(w.c, "issuance-final", "acct-snap"), http.StatusServiceUnavailable, string(commands.DependencyUnavailable))
	w.s.fault = nil
	for name, entry := range map[string]fxPostingEntry{"no actor": {Reason: "books", Posting: fxPinnedPosting().Posting}, "no reason": {Actor: "admin", Posting: fxPinnedPosting().Posting}} {
		if err := w.s.fx.recorder.recordPosting(entry); !errors.Is(err, fx.ErrNotRecorded) {
			t.Errorf("an unattributed posting %s was not refused before the append: %v", name, err)
		}
	}
	if !w.s.fx.failed || !w.s.fxUnavailable() || len(w.s.fx.postings) != 0 {
		t.Fatal("a failed posting append left the journal usable or kept the intent")
	}
	if page := w.postings(w.c, ""); page.status != http.StatusServiceUnavailable {
		t.Fatalf("the postings read after a failure %s", page.raw)
	}
}

func TestThePostingPathImportsNoNetwork(t *testing.T) {
	walk, seen := fxNoNetworkWalk(t)
	walk([]string{"fxposting.go"}, "fxposting.go")
	if !seen[fxModule+"modules/fx"] || !seen[fxModule+"modules/commands"] {
		t.Errorf("the walk missed the posting path: %v", seen)
	}
	data, err := os.ReadFile("fxposting.go")
	if err != nil {
		t.Fatal(err)
	}
	for _, call := range []string{"erpadapters", "connector", "egress", "Submit(", "Send(", "Fetch("} {
		if strings.Contains(string(data), call) {
			t.Errorf("the posting path names %s", call)
		}
	}
}

func TestTheSnapshotReadLabelsACorrectionCandidateByItsRecordedRate(t *testing.T) {
	w, fields, _ := fxApprovedCharge(t)
	fxStaled(t, w, "krw-snap")
	w.ok(t, "correction capture", fxCorrectionCapture(w, fields, "krw-fix", "charge-krw"), "captured", "")
	got := w.fxGet(w.a, "snapshots/krw-snap")
	if got.status != http.StatusOK {
		t.Fatalf("snapshot read %s", got.raw)
	}
	labels := map[string]string{}
	for _, item := range got.body["bound_candidates"].([]any) {
		bound := item.(map[string]any)
		labels[bound["id"].(string)] = bound["state"].(string)
	}
	if labels["krw-fix"] != fxCorrectionRate || labels["krw-candidate"] != fxWouldDiffer {
		t.Fatalf("bound candidate labels %v", labels)
	}
}

func fxPinnedPosting() fxPostingEntry {
	return fxPostingEntry{Actor: "admin", Reason: "books", Posting: fxPosting{Label: fxPostingLabel, Workspace: "ws", Document: "final-1", FinalDigest: "f", IssuanceDigest: "i", Candidate: "c",
		CandidateDigest: "cd", Snapshot: "snap", Digest: "d", ContentDigest: "cc", Need: "n", SourceCurrency: "USD", BillingCurrency: "USD", BooksCurrency: "EUR", Scale: 2,
		BillingTotal: "30", AccountingTotal: "27.41", AccountingOnce: "27.41", AccountingSpread: "0", State: fxPostingState,
		Lines: []fxPostingLine{{Line: "l1", Source: "12", Billing: "12", Accounting: "10.96"}}}}
}

func TestThePostingIntentRecordFormatIsPinned(t *testing.T) {
	encoded, err := encodeFXPosting(fxPinnedPosting())
	if err != nil {
		t.Fatal(err)
	}
	const want = `{"actor":"admin","reason":"books","posting":{"label":"fx_posting_intent_v1","workspace":"ws","document":"final-1","final_digest":"f","issuance_source_digest":"i",` +
		`"candidate":"c","candidate_digest":"cd","snapshot":"snap","snapshot_digest":"d","content_digest":"cc","need":"n","source_currency":"USD","billing_currency":"USD",` +
		`"books_currency":"EUR","erp_scale":2,"billing_total":"30","accounting_total":"27.41","accounting_once":"27.41","accounting_difference":"0","state":"recorded_not_sent",` +
		`"lines":[{"line":"l1","source":"12","billing":"12","accounting":"10.96"}]}}`
	if string(encoded) != want {
		t.Fatalf("posting record\n%s\nwant\n%s", encoded, want)
	}
	if recordFXPosting != "posting" || fxPostingHeader != 2048 || fxPostingLineBytes != 640 || fxPostingMaximum(fxPinnedPosting().Posting) != 2688 {
		t.Fatal("the posting record kind or size bound changed")
	}
	for name, change := range map[string]func(*fxPostingEntry){
		"no actor":      func(e *fxPostingEntry) { e.Actor = "" },
		"no reason":     func(e *fxPostingEntry) { e.Reason = "" },
		"another label": func(e *fxPostingEntry) { e.Posting.Label = "fx_posting_intent_v0" },
		"another state": func(e *fxPostingEntry) { e.Posting.State = "sent" },
		"no lines":      func(e *fxPostingEntry) { e.Posting.Lines = nil },
		"an empty line": func(e *fxPostingEntry) { e.Posting.Lines[0].Accounting = "" },
		"a bad id":      func(e *fxPostingEntry) { e.Posting.Document = "bad id" },
	} {
		entry := fxPinnedPosting()
		change(&entry)
		if _, err := restoreFXPostings(nil, []fxPostingEntry{entry}); err == nil {
			t.Errorf("%s was restored", name)
		}
	}
}

func TestAPostingRecordThatIsRepeatedOrNamesAnotherSnapshotIsNotRestored(t *testing.T) {
	w := newFXPostingWorld(t)
	w.released(t, "acct-snap", w.need)
	ok(t, "posting", w.post(w.c, "issuance-final", "acct-snap"))
	entry := fxPostingEntry{Actor: SampleAdmin3, Reason: "books", Posting: w.s.fx.postings[[2]string{SampleWorkspace, "issuance-final"}]}
	registry := w.s.fx.registry
	if got, err := restoreFXPostings(registry, []fxPostingEntry{entry}); err != nil || len(got) != 1 {
		t.Fatalf("the recorded posting was not restored: %v", err)
	}
	for name, entries := range map[string][]fxPostingEntry{
		"a repeated posting": {entry, entry},
		"another snapshot":   {fxPostingChanged(entry, func(p *fxPosting) { p.Snapshot = "acct-none" })},
		"another digest":     {fxPostingChanged(entry, func(p *fxPosting) { p.Digest = p.ContentDigest })},
		"another content":    {fxPostingChanged(entry, func(p *fxPosting) { p.ContentDigest = p.Digest })},
		"another workspace":  {fxPostingChanged(entry, func(p *fxPosting) { p.Workspace = "other-workspace" })},
	} {
		if _, err := restoreFXPostings(registry, entries); err == nil {
			t.Errorf("%s was restored", name)
		}
	}
}

func fxPostingChanged(entry fxPostingEntry, change func(*fxPosting)) fxPostingEntry {
	change(&entry.Posting)
	return entry
}

func TestTheBooksCurrencySettingIsOffByDefaultAndJournaledWhenSet(t *testing.T) {
	base := AccessSettings{}.withDefaults()
	if base.FXBooksCurrency != "" || base.validate() != nil {
		t.Fatalf("books currency default %q %v", base.FXBooksCurrency, base.validate())
	}
	off, err := json.Marshal(base.fxJournalSettings())
	w := base
	w.FXBooksCurrency = "EUR"
	on, onErr := json.Marshal(w.fxJournalSettings())
	if err != nil || onErr != nil || strings.Contains(string(off), "books_currency") || !strings.HasSuffix(string(on), `,"books_currency":"EUR"}`) || w.fxError() != "" || w.validate() != nil {
		t.Fatalf("books currency settings %s %s %q", off, on, w.fxError())
	}
	given := AccessSettings{FXBooksCurrency: "EUR"}.withDefaults()
	if given.FXBooksCurrency != "EUR" {
		t.Fatalf("a given books currency was dropped %q", given.FXBooksCurrency)
	}
}

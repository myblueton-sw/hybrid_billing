package reconcile

import (
	"errors"
	"sync"
	"testing"

	"github.com/myblueton-sw/hybrid_billing/packages/primitives/decimal"
)

type fakeDocuments struct {
	mu      sync.Mutex
	answer  DocumentTotal
	err     error
	calls   int
	asked   DocumentRef
	lines   map[string]DocumentLineRecord
	lineErr error
}

func (f *fakeDocuments) Total(workspaceID string, ref DocumentRef) (DocumentTotal, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls++
	f.asked = ref
	return f.answer, f.err
}

func (f *fakeDocuments) OnPremises(issuer string) bool { return issuer == "vmware" }

func (f *fakeDocuments) Line(workspaceID string, ref DocumentRef, key string) (DocumentLineRecord, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls++
	if f.lineErr != nil {
		return DocumentLineRecord{}, f.lineErr
	}
	found, known := f.lines[key]
	if !known {
		return DocumentLineRecord{}, ErrLineMissing
	}
	return found, nil
}

func (f *fakeDocuments) set(answer DocumentTotal, err error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.answer, f.err = answer, err
}

func documentTotal() DocumentTotal {
	return DocumentTotal{Total: "10.00", Manifest: 3, Content: "content-1", Artifact: "artifact-1", Lines: 2}
}

func derivedSpec(id string) RunSpec {
	spec := rev(id, 1, "USD")
	spec.Total = ""
	return spec
}

func TestTheDocumentTotalComesFromTheDocumentSource(t *testing.T) {
	h, journal := journaled(t)
	wantErr(t, second(h.r.OpenDocument(derivedSpec("d1"), "2026-10")), ErrNoDocuments, "no source")
	source := &fakeDocuments{answer: documentTotal()}
	if err := h.r.UseDocuments(source); err != nil {
		t.Fatal(err)
	}
	wantErr(t, h.r.UseDocuments(source), ErrConflict, "a second source")
	posted := derivedSpec("d1")
	posted.Total = "10"
	wantErr(t, second(h.r.OpenDocument(posted, "2026-10")), ErrInvalid, "a posted total")
	wantErr(t, second(h.r.OpenDocument(derivedSpec("d1"), "")), ErrInvalid, "no period")
	onPremises := derivedSpec("d1")
	onPremises.Issuer = "vmware"
	wantErr(t, second(h.r.OpenDocument(onPremises, "2026-10")), ErrOnPremises, "an on-premises document")
	synthetic := rev("d9", 1, "USD")
	synthetic.Issuer = "vmware"
	wantErr(t, second(h.r.Open(synthetic)), ErrOnPremises, "an on-premises document posted by a caller")
	if _, err := h.r.Open(priced("price-vmware")); err != nil {
		t.Fatal("another basis is not a provider document", err)
	}
	for _, refusal := range []error{ErrTotalNotEligible, ErrNotVerified, ErrMetadataDiffers, ErrRevisionNewer, ErrInputsUnavailable, ErrMixedPurpose} {
		source.set(DocumentTotal{}, refusal)
		wantErr(t, second(h.r.OpenDocument(derivedSpec("d1"), "2026-10")), refusal, refusal.Error())
	}
	if _, err := h.r.Run("ws1", "d1"); !errors.Is(err, ErrNotFound) {
		t.Fatal("a refused document opened a run", err)
	}
	source.set(documentTotal(), nil)
	if state, err := h.r.OpenDocument(derivedSpec("d1"), "2026-10"); err != nil || state != Open {
		t.Fatal(state, err)
	}
	if source.asked != (DocumentRef{Issuer: "aws", Account: "acct-1", Document: "inv-100", Period: "2026-10", Revision: 1, Currency: "USD"}) {
		t.Fatalf("%+v", source.asked)
	}
	if view := h.view("d1"); view.Spec.Total != "10" {
		t.Fatal(view.Spec.Total)
	}
	if again, err := h.r.OpenDocument(derivedSpec("d1"), "2026-10"); err != nil || again != Open {
		t.Fatal("an identical repeat", again, err)
	}
	moved := documentTotal()
	moved.Content = "content-2"
	source.set(moved, nil)
	wantErr(t, second(h.r.OpenDocument(derivedSpec("d1"), "2026-10")), ErrConflict, "the same run over other document records")
	source.set(documentTotal(), nil)
	wantErr(t, second(h.r.Post("ws1", "d1", bill("p1", "10"))), ErrRejected, "a caller-posted part on a document run")
	counted := &fakeCounted{rows: CountedRows{Runs: []string{"n1"}, Rows: []CountedRow{{Run: "n1", Key: "k1", Amount: "10"}}}}
	if err := h.r.UseCounted(counted, 100); err != nil {
		t.Fatal(err)
	}
	if _, err := h.r.ComputeInternal("ws1", "d1"); err != nil {
		t.Fatal(err)
	}
	h.close("d1")
	if h.ready("d1") != "ready[] determined" {
		t.Fatal(h.ready("d1"))
	}
	source.set(DocumentTotal{}, ErrInputsUnavailable)
	if h.ready("d1") != "not_ready[inputs_unavailable] undetermined" {
		t.Fatal(h.ready("d1"))
	}
	source.set(documentTotal(), nil)
	if h.ready("d1") != "ready[] determined" {
		t.Fatal("unavailable inputs did not recover", h.ready("d1"))
	}
	newer := documentTotal()
	newer.Manifest = 4
	source.set(newer, nil)
	if h.ready("d1") != "ready[] determined" {
		t.Fatal("a newer manifest that keeps the document records", h.ready("d1"))
	}
	source.set(moved, nil)
	if h.ready("d1") != "not_ready[input_superseded] undetermined" {
		t.Fatal(h.ready("d1"))
	}
	source.set(DocumentTotal{}, ErrRevisionNewer)
	if h.ready("d1") != "not_ready[input_superseded] undetermined" {
		t.Fatal(h.ready("d1"))
	}
	link, err := h.r.RunDocument("ws1", "d1")
	if err != nil || link == nil || link.Manifest != 3 || link.Period != "2026-10" || link.Artifact != "artifact-1" {
		t.Fatal(link, err)
	}
	h.open(rev("plain", 1, "EUR"))
	if link, err := h.r.RunDocument("ws1", "plain"); err != nil || link != nil {
		t.Fatal("a caller-posted run has a document link", link, err)
	}
	source.set(documentTotal(), nil)
	calls := source.calls
	restarted, _, err := restart(t, h.clock, journal.ops(t), testSettings())
	if err != nil || restarted.dump() != h.r.dump() {
		t.Fatal("the document run does not replay", err)
	}
	if source.calls != calls {
		t.Fatal("replay asked the document source", source.calls-calls)
	}
	if link, err := restarted.RunDocument("ws1", "d1"); err != nil || link == nil || link.Content != "content-1" {
		t.Fatal(link, err)
	}
	if out, _ := restarted.Readiness("ws1", "d1"); len(out.Reasons) != 1 || out.Reasons[0] != InputsUnavailable {
		t.Fatalf("a restart without a document source: %+v", out)
	}
}

func TestSumAmounts(t *testing.T) {
	profile := testProfile(t)
	for name, c := range map[string]struct {
		texts []string
		want  string
		ok    bool
	}{"none": {nil, "0", true}, "lines": {[]string{"6", "4.00", "-0.5"}, "9.5", true}, "unreadable": {[]string{"6", "x"}, "", false},
		"too precise": {[]string{"0.00001"}, "", false}} {
		got, ok := SumAmounts(profile, c.texts)
		if got != c.want || ok != c.ok {
			t.Errorf("%s: %q %v", name, got, ok)
		}
	}
	if _, ok := SumAmounts(decimal.Profile{}, []string{"1"}); ok {
		t.Fatal("a profile that was not built")
	}
}

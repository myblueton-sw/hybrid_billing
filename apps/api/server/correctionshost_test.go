package server

import (
	"encoding/json"
	"errors"
	"math/big"
	"math/rand"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/myblueton-sw/hybrid_billing/modules/appendjournal"
	"github.com/myblueton-sw/hybrid_billing/modules/commands"
	"github.com/myblueton-sw/hybrid_billing/modules/corrections"
)

type fakeCorrectionLive struct {
	docs   map[string]correctionDoc
	issued map[string]bool
	roots  map[string]string
	stale  map[string]bool
	inUse  map[string]bool
}

func newFakeCorrectionLive() *fakeCorrectionLive {
	return &fakeCorrectionLive{docs: map[string]correctionDoc{}, issued: map[string]bool{}, roots: map[string]string{}, stale: map[string]bool{}, inUse: map[string]bool{}}
}

func (l *fakeCorrectionLive) add(d correctionDoc) correctionDoc {
	l.docs[d.Draft], l.issued[d.Draft] = d, true
	return d
}

func (l *fakeCorrectionLive) document(workspace, actor, id string) (correctionDoc, bool, error) {
	d, ok := l.docs[id]
	if !ok || workspace != SampleWorkspace {
		return correctionDoc{}, false, refuse(commands.PermissionDenied)
	}
	return d, l.issued[id], nil
}

func (l *fakeCorrectionLive) root(workspace string, d correctionDoc) (string, error) {
	return l.roots[d.Draft], nil
}

func (l *fakeCorrectionLive) current(workspace string, d correctionDoc) (bool, error) {
	return !l.stale[d.Draft], nil
}

func (l *fakeCorrectionLive) evidence(workspace string, d correctionDoc) (bool, error) {
	return l.inUse[d.Draft], nil
}

func correctionTestDoc(id, candidate string, amounts ...int64) correctionDoc {
	d := correctionDoc{Draft: id, DraftDigest: strings.Repeat("a", 63) + string(rune('0'+len(id)%10)), Kind: "erp-invoice", Customer: "customer-1", Entity: "entity-1",
		Contract: "contract-1", Currency: "USD", Scale: 2, Submitter: "submitter-1", Approver: "reviewer-1", Period: "2026-10", Candidate: candidate, CandidateDigest: candidate + "-digest"}
	total := int64(0)
	for index, amount := range amounts {
		d.Lines = append(d.Lines, correctionDocLine{Amount: correctionFormat(big.NewInt(amount), 2), Tax: index%2 == 1})
		total += amount
	}
	d.Total = correctionFormat(big.NewInt(total), 2)
	return d
}

type correctionTestBed struct {
	t    *testing.T
	dir  string
	h    *correctionHost
	tick time.Time
}

func openCorrectionTestHost(t *testing.T, dir string) (*correctionHost, error) {
	t.Helper()
	journal, entries, err := appendjournal.Open(appendjournal.Options{Dir: dir, Name: correctionJournalName, MaxBytes: correctionJournalMiB * mib, DropTorn: true})
	if err != nil {
		t.Fatal(err)
	}
	h, err := newCorrectionHost(journal, newFakeCorrectionLive(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := restoreCorrections(h, entries); err != nil {
		journal.Close()
		return nil, err
	}
	return h, nil
}

func newCorrectionTestBed(t *testing.T) *correctionTestBed {
	t.Helper()
	dir := filepath.Join(t.TempDir(), correctionJournalDir)
	h, err := openCorrectionTestHost(t, dir)
	if err != nil {
		t.Fatal(err)
	}
	b := &correctionTestBed{t: t, dir: dir, h: h, tick: time.Date(2026, 11, 2, 9, 0, 0, 0, time.UTC)}
	t.Cleanup(func() { b.h.journal.Close() })
	return b
}

func (b *correctionTestBed) reopen() *correctionHost {
	b.t.Helper()
	b.h.journal.Close()
	h, err := openCorrectionTestHost(b.t, b.dir)
	if err != nil {
		b.t.Fatal(err)
	}
	b.h = h
	return h
}

func (b *correctionTestBed) run(rec correctionRecord) (*correctionEntry, error) {
	b.t.Helper()
	b.tick = b.tick.Add(time.Minute)
	rec.V, rec.Workspace, rec.At = correctionRecordVersion, SampleWorkspace, b.tick.Format(correctionTimeFormat)
	e, err := b.h.apply(rec, false)
	if err != nil {
		return nil, err
	}
	if rec.Op == recordCorrectionApprove {
		rec.Credit = e.credit
	}
	if err := b.h.append(rec); err != nil {
		b.t.Fatal(err)
	}
	return e, nil
}

func (b *correctionTestBed) credit(id string, original correctionDoc, lines ...correctionLineRecord) (*correctionEntry, error) {
	return b.run(correctionRecord{Op: recordCorrectionRequest, Actor: "requester-1", ID: id, Kind: correctionKindCredit, Reason: corrections.ReasonPriceError, Evidence: "case-1", Original: &original, Lines: lines})
}

func (b *correctionTestBed) reissue(id string, original, replacement correctionDoc) (*correctionEntry, error) {
	return b.run(correctionRecord{Op: recordCorrectionRequest, Actor: "requester-1", ID: id, Kind: correctionKindReissue, Reason: corrections.ReasonLateSource, Evidence: "case-1", Original: &original, Replacement: &replacement})
}

func (b *correctionTestBed) approve(id string) (*correctionEntry, error) {
	e := b.h.entry(SampleWorkspace, id)
	digest := ""
	if e != nil {
		digest = e.digest
	}
	return b.run(correctionRecord{Op: recordCorrectionApprove, Actor: "approver-1", ID: id, Digest: digest})
}

func (b *correctionTestBed) withdraw(id, actor string) (*correctionEntry, error) {
	return b.run(correctionRecord{Op: recordCorrectionWithdraw, Actor: actor, ID: id})
}

func wantCorrectionReason(t *testing.T, name string, err error, code commands.Code, reason string) {
	t.Helper()
	var failure *commands.Failure
	if !errors.As(err, &failure) || failure.Code != code || reason != "" && (len(failure.Fields) != 1 || failure.Fields[0] != reason) {
		t.Fatalf("%s: got %v, want %s %s", name, err, code, reason)
	}
}

func line(index int, amount string) correctionLineRecord {
	return correctionLineRecord{Line: index, Amount: amount}
}

func correctionReadOf(t *testing.T, h *correctionHost, root string) (correctionChainRead, []correctionTotalRead) {
	t.Helper()
	sp := h.spaces[SampleWorkspace]
	c := h.chain(sp, root)
	return c, correctionTotals(sp, []correctionChainRead{c})
}

func TestCorrectionOneCreditPerDocumentThenOnlyReissue(t *testing.T) {
	b := newCorrectionTestBed(t)
	o := correctionTestDoc("inv-1", "cand-1", 10000, 1000, 5000)
	wantCorrectionReason(t, "an unknown line", func() error { _, err := b.credit("c-0", o, line(3, "1")); return err }(), commands.PrerequisiteFailed, reasonLineUnknown)
	wantCorrectionReason(t, "above the line", func() error { _, err := b.credit("c-0", o, line(1, "10.01")); return err }(), commands.PrerequisiteFailed, reasonLineExceeds)
	wantCorrectionReason(t, "beyond the scale", func() error { _, err := b.credit("c-0", o, line(1, "1.001")); return err }(), commands.PrerequisiteFailed, reasonScaleMismatch)
	wantCorrectionReason(t, "a repeated line", func() error { _, err := b.credit("c-0", o, line(1, "1"), line(1, "2")); return err }(), commands.InvalidRequest, "")
	e, err := b.credit("c-1", o, line(0, "25"), line(1, "2.5"))
	if err != nil || e.difference != "-27.5" || e.target != "132.5" || !e.module {
		t.Fatalf("credit request %+v %v", e, err)
	}
	wantCorrectionReason(t, "a second open correction", func() error { _, err := b.credit("c-2", o, line(2, "1")); return err }(), commands.PrerequisiteFailed, reasonCorrectionPending)
	wantCorrectionReason(t, "the requester approves", func() error {
		_, err := b.run(correctionRecord{Op: recordCorrectionApprove, Actor: "requester-1", ID: "c-1", Digest: e.digest})
		return err
	}(), commands.SelfApprovalDenied, "")
	wantCorrectionReason(t, "the original's approver approves", func() error {
		_, err := b.run(correctionRecord{Op: recordCorrectionApprove, Actor: "reviewer-1", ID: "c-1", Digest: e.digest})
		return err
	}(), commands.SelfApprovalDenied, "")
	wantCorrectionReason(t, "another person withdraws", func() error { _, err := b.withdraw("c-1", "approver-1"); return err }(), commands.PrerequisiteFailed, reasonNotRequester)
	applied, err := b.approve("c-1")
	if err != nil || applied.state != correctionStateApplied || applied.credit == nil || applied.credit.Total != "27.5" || applied.credit.ID != "cn-c-1" ||
		len(applied.credit.Lines) != 2 || !applied.credit.Lines[1].Tax {
		t.Fatalf("applied %+v %v", applied, err)
	}
	wantCorrectionReason(t, "a second credit", func() error { _, err := b.credit("c-3", o, line(2, "1")); return err }(), commands.PrerequisiteFailed, reasonCreditUsed)
	wantCorrectionReason(t, "withdraw after apply", func() error { _, err := b.withdraw("c-1", "requester-1"); return err }(), commands.PrerequisiteFailed, reasonCorrectionApplied)
	wantCorrectionReason(t, "approve after apply", func() error { _, err := b.approve("c-1"); return err }(), commands.PrerequisiteFailed, reasonCorrectionApplied)
	v, err := b.h.registry.EffectiveOf(SampleWorkspace, "inv-1")
	if err != nil || v.Effective != "132.5" || v.Total != "160" || len(v.Unlinked) != 0 {
		t.Fatalf("module effective %+v %v", v, err)
	}
	r := correctionTestDoc("inv-1-r", "cand-2", 20000)
	if _, err := b.reissue("c-4", o, r); err != nil {
		t.Fatal(err)
	}
	if e, err := b.approve("c-4"); err != nil || e.credit == nil || e.credit.Total != "132.5" {
		t.Fatalf("reissue after the credit %+v %v", e, err)
	}
	c, totals := correctionReadOf(t, b.h, "inv-1")
	if c.Head != "inv-1-r" || totals[0] != (correctionTotalRead{Currency: "USD", Invoiced: "160", Reissued: "200", Credited: "160", Net: "200"}) {
		t.Fatalf("chain %+v %+v", c, totals)
	}
	wantCorrectionReason(t, "a replaced original", func() error { _, err := b.credit("c-5", o, line(2, "1")); return err }(), commands.PrerequisiteFailed, reasonOriginalReplaced)
}

func TestCorrectionChainTotalsCountEachDocumentOnce(t *testing.T) {
	b := newCorrectionTestBed(t)
	root := correctionTestDoc("root", "cand-1", 10000)
	r1 := correctionTestDoc("r1", "cand-2", 12000)
	r2 := correctionTestDoc("r2", "cand-3", 9000)
	steps := []func() (*correctionEntry, error){
		func() (*correctionEntry, error) { return b.credit("k1", root, line(0, "20")) },
		func() (*correctionEntry, error) { return b.approve("k1") },
		func() (*correctionEntry, error) { return b.reissue("k2", root, r1) },
		func() (*correctionEntry, error) { return b.approve("k2") },
		func() (*correctionEntry, error) { return b.reissue("k3", r1, r2) },
		func() (*correctionEntry, error) { return b.approve("k3") },
	}
	for index, step := range steps {
		if _, err := step(); err != nil {
			t.Fatalf("step %d: %v", index, err)
		}
	}
	c, totals := correctionReadOf(t, b.h, "root")
	want := correctionTotalRead{Currency: "USD", Invoiced: "100", Reissued: "210", Credited: "220", Net: "90"}
	if len(c.Documents) != 3 || c.Head != "r2" || len(totals) != 1 || totals[0] != want {
		t.Fatalf("chain %+v totals %+v", c, totals)
	}
	wantCorrectionReason(t, "the replaced first replacement", func() error { _, err := b.credit("k4", r1, line(0, "1")); return err }(), commands.PrerequisiteFailed, reasonOriginalReplaced)
	limit := correctionChainMax
	defer func() { correctionChainMax = limit }()
	correctionChainMax = 2
	wantCorrectionReason(t, "a chain at its limit", func() error { _, err := b.reissue("k5", r2, correctionTestDoc("r3", "cand-4", 1)); return err }(), commands.PrerequisiteFailed, "limit")
	correctionChainMax = limit
	g := b.reopen()
	c2, totals2 := correctionReadOf(t, g, "root")
	if c2.Head != "r2" || totals2[0] != want {
		t.Fatalf("replayed chain %+v %+v", c2, totals2)
	}
}

func TestCorrectionReissueAtZeroAndCandidateReuse(t *testing.T) {
	b := newCorrectionTestBed(t)
	o := correctionTestDoc("inv-z", "cand-1", 10000, 500)
	same := correctionTestDoc("inv-z-r", "cand-1", 30000)
	wantCorrectionReason(t, "the original's candidate while money remains", func() error { _, err := b.reissue("z0", o, same); return err }(), commands.PrerequisiteFailed, reasonReplacementMismatch)
	other := correctionTestDoc("inv-z-x", "cand-9", 30000)
	other.Currency = "EUR"
	wantCorrectionReason(t, "another currency", func() error { _, err := b.reissue("z0", o, other); return err }(), commands.PrerequisiteFailed, reasonReplacementMismatch)
	fx := correctionTestDoc("inv-z-f", "cand-8", 30000)
	fx.FXSnapshot = "snap-2"
	wantCorrectionReason(t, "another FX snapshot", func() error { _, err := b.reissue("z0", o, fx); return err }(), commands.PrerequisiteFailed, reasonReplacementMismatch)
	if _, err := b.credit("z1", o, line(0, "100"), line(1, "5")); err != nil {
		t.Fatal(err)
	}
	if _, err := b.approve("z1"); err != nil {
		t.Fatal(err)
	}
	e, err := b.reissue("z2", o, same)
	if err != nil || e.module || e.difference != "0" {
		t.Fatalf("a reissue at zero %+v %v", e, err)
	}
	if _, err := b.withdraw("z2", "requester-1"); err != nil {
		t.Fatal(err)
	}
	e, err = b.reissue("z3", o, same)
	if err != nil {
		t.Fatal(err)
	}
	if e, err = b.approve("z3"); err != nil || e.credit != nil || e.state != correctionStateApplied {
		t.Fatalf("an approved reissue at zero %+v %v", e, err)
	}
	_, totals := correctionReadOf(t, b.h, "inv-z")
	if totals[0] != (correctionTotalRead{Currency: "USD", Invoiced: "105", Reissued: "300", Credited: "105", Net: "300"}) {
		t.Fatalf("totals %+v", totals)
	}
	g := b.reopen()
	if w := g.entry(SampleWorkspace, "z2"); w == nil || w.state != correctionStateWithdrawn || w.module {
		t.Fatalf("the withdrawn reissue at zero did not replay through the host path: %+v", w)
	}
	if a := g.entry(SampleWorkspace, "z3"); a == nil || a.state != correctionStateApplied || g.spaces[SampleWorkspace].docs["inv-z"].replacedBy != "inv-z-r" {
		t.Fatalf("the reissue at zero did not replay: %+v", a)
	}
}

func TestCorrectionIdentityRestsOnTheRecordedDigest(t *testing.T) {
	b := newCorrectionTestBed(t)
	o := correctionTestDoc("inv-i", "cand-1", 10000)
	if _, err := b.credit("i1", o, line(0, "1")); err != nil {
		t.Fatal(err)
	}
	if _, err := b.withdraw("i1", "requester-1"); err != nil {
		t.Fatal(err)
	}
	recreated := o
	recreated.DraftDigest = strings.Repeat("b", 64)
	wantCorrectionReason(t, "a re-created draft under the same identifier", func() error { _, err := b.credit("i2", recreated, line(0, "1")); return err }(), commands.EvidenceStale, "")
	moved := o
	moved.CandidateDigest = "other"
	wantCorrectionReason(t, "another candidate under the same identifier", func() error { _, err := b.credit("i2", moved, line(0, "1")); return err }(), commands.EvidenceStale, "")
	if _, err := b.credit("i2", o, line(0, "1")); err != nil {
		t.Fatalf("the recorded document is refused: %v", err)
	}
	wantCorrectionReason(t, "the replacement is the original", func() error {
		_, err := b.reissue("i3", correctionTestDoc("inv-j", "c", 100), correctionTestDoc("inv-i", "d", 100))
		return err
	}(), commands.PrerequisiteFailed, reasonReplacementInUse)
}

func TestCorrectionApplyRollsBackAndReplayChecksTheCredit(t *testing.T) {
	b := newCorrectionTestBed(t)
	o := correctionTestDoc("inv-f", "cand-1", 10000)
	if _, err := b.credit("f1", o, line(0, "10")); err != nil {
		t.Fatal(err)
	}
	b.h.fault = func(step string) bool { return step == "corrections-apply" }
	e := b.h.entry(SampleWorkspace, "f1")
	_, err := b.h.apply(correctionRecord{V: 1, Op: recordCorrectionApprove, Workspace: SampleWorkspace, Actor: "approver-1", At: b.tick.Add(time.Minute).Format(correctionTimeFormat), ID: "f1", Digest: e.digest}, false)
	sp := b.h.spaces[SampleWorkspace]
	if err == nil || !b.h.failed || len(sp.credits) != 0 || len(sp.docs["inv-f"].credits) != 0 {
		t.Fatalf("a failed apply was not rolled back: %v failed=%v credits=%v", err, b.h.failed, sp.credits)
	}
	g := b.reopen()
	if e := g.entry(SampleWorkspace, "f1"); e == nil || e.state != correctionStateRequested || g.failed {
		t.Fatalf("after restart the correction is not requested: %+v", e)
	}
	b.tick = b.tick.Add(time.Hour)
	if _, err := b.approve("f1"); err != nil {
		t.Fatal(err)
	}
	b.h.journal.Close()
	journal, entries, err := appendjournal.Open(appendjournal.Options{Dir: b.dir, Name: correctionJournalName, MaxBytes: correctionJournalMiB * mib, DropTorn: true})
	if err != nil {
		t.Fatal(err)
	}
	defer journal.Close()
	tampered, changed := []appendjournal.Entry{}, false
	for _, entry := range entries {
		body := strings.Replace(string(entry.Body), `"id":"cn-f1","total":"10"`, `"id":"cn-f1","total":"11"`, 1)
		changed = changed || body != string(entry.Body)
		tampered = append(tampered, appendjournal.Entry{Seq: entry.Seq, Kind: entry.Kind, Body: []byte(body)})
	}
	if !changed {
		t.Fatal("the approve record was not found")
	}
	fresh, err := newCorrectionHost(journal, newFakeCorrectionLive(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := restoreCorrections(fresh, tampered); err == nil || !errors.Is(err, ErrConfig) {
		t.Fatalf("a recorded credit that differs from the recomputed one replayed: %v", err)
	}
	clean, err := newCorrectionHost(journal, newFakeCorrectionLive(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := restoreCorrections(clean, entries); err != nil {
		t.Fatal(err)
	}
	b.h = clean
}

func TestCorrectionJournalRecordsAreCanonicalAndPinned(t *testing.T) {
	rec := correctionRecord{V: 1, Op: recordCorrectionWithdraw, Workspace: "ws", Actor: "a", At: "2026-11-02T09:00:00Z", ID: "c"}
	data, err := encodeCorrectionRecord(rec)
	if err != nil || string(data) != `{"v":1,"op":"withdraw","workspace":"ws","actor":"a","at":"2026-11-02T09:00:00Z","id":"c"}` {
		t.Fatalf("withdraw record %s %v", data, err)
	}
	approve := correctionRecord{V: 1, Op: recordCorrectionApprove, Workspace: "ws", Actor: "a", At: "2026-11-02T09:00:00Z", ID: "c", Digest: "d"}
	if data, _ := encodeCorrectionRecord(approve); string(data) != `{"v":1,"op":"approve","workspace":"ws","actor":"a","at":"2026-11-02T09:00:00Z","id":"c","digest":"d"}` {
		t.Fatalf("a zero reissue approve record %s", data)
	}
	for _, bad := range []string{`{"v":1,"op":"withdraw","workspace":"ws","actor":"a","at":"x","id":"c","extra":1}`, `{"op":"withdraw","v":1,"workspace":"ws","actor":"a","at":"x","id":"c"}`, `{"v":2,"op":"withdraw"}`} {
		if _, err := decodeCorrectionRecord([]byte(bad)); err == nil {
			t.Errorf("decoded %s", bad)
		}
	}
	b := newCorrectionTestBed(t)
	b.reopen()
	b.reopen()
	data, err = os.ReadFile(filepath.Join(b.dir, correctionJournalName+".jsonl"))
	if err != nil || strings.Count(string(data), `"workspaces"`) != 1 {
		t.Fatalf("the settings record was rewritten without a change: %s %v", data, err)
	}
}

func TestCorrectionAppendFaultFailsTheHost(t *testing.T) {
	b := newCorrectionTestBed(t)
	b.h.fault = func(step string) bool { return step == "corrections-append" }
	o := correctionTestDoc("inv-a", "cand-1", 100)
	rec := correctionRecord{V: 1, Op: recordCorrectionRequest, Workspace: SampleWorkspace, Actor: "r", At: b.tick.Format(correctionTimeFormat), ID: "a1", Kind: correctionKindCredit,
		Reason: corrections.ReasonOther, Evidence: "e", Original: &o, Lines: []correctionLineRecord{line(0, "0.5")}}
	if _, err := b.h.apply(rec, false); err != nil {
		t.Fatal(err)
	}
	if err := b.h.append(rec); err == nil || !b.h.failed || b.h.usable() {
		t.Fatalf("an append fault did not fail the host: %v", err)
	}
	g := b.reopen()
	if g.failed {
		t.Fatal("the restarted host is failed")
	}
}

func TestCorrectionLimits(t *testing.T) {
	b := newCorrectionTestBed(t)
	amounts := make([]int64, correctionLinesMax+1)
	for index := range amounts {
		amounts[index] = 1
	}
	wide := correctionTestDoc("inv-w", "cand-1", amounts...)
	wantCorrectionReason(t, "more lines than allowed", func() error { _, err := b.credit("w1", wide, line(0, "0.01")); return err }(), commands.InvalidRequest, "")
	limits := correctionLimits
	defer func() { correctionLimits = limits }()
	correctionLimits.Corrections = 1
	if _, err := b.credit("w2", correctionTestDoc("inv-x", "c", 100), line(0, "0.5")); err != nil {
		t.Fatal(err)
	}
	wantCorrectionReason(t, "the corrections limit", func() error {
		_, err := b.credit("w3", correctionTestDoc("inv-y", "c", 100), line(0, "0.5"))
		return err
	}(), commands.PrerequisiteFailed, "limit")
}

type correctionModelDoc struct {
	lines      []int64
	credited   []int64
	creditUsed bool
	replaced   string
	open       string
	root       string
}

func (d *correctionModelDoc) effective() int64 {
	total := int64(0)
	for index := range d.lines {
		total += d.lines[index] - d.credited[index]
	}
	return total
}

func TestCorrectionLedgerMatchesAnIndependentModel(t *testing.T) {
	seeds, steps := 40, 120
	if testing.Short() {
		seeds = 20
	}
	for seed := int64(1); seed <= int64(seeds); seed++ {
		rng := rand.New(rand.NewSource(seed))
		b := newCorrectionTestBed(t)
		model := map[string]*correctionModelDoc{}
		docs := map[string]correctionDoc{}
		open := map[string]string{}
		kinds := map[string]string{}
		replacements := map[string]string{}
		next := 0
		name := func(prefix string) string { next++; return prefix + strconv.Itoa(next) }
		newDoc := func(root string) string {
			id := name("d")
			amounts := []int64{}
			for n := 1 + rng.Intn(4); n > 0; n-- {
				amounts = append(amounts, int64(1+rng.Intn(50000)))
			}
			docs[id] = correctionTestDoc(id, "cand-"+id, amounts...)
			if root == "" {
				root = id
			}
			model[id] = &correctionModelDoc{lines: amounts, credited: make([]int64, len(amounts)), root: root}
			return id
		}
		roots := []string{newDoc(""), newDoc(""), newDoc("")}
		for step := 0; step < steps; step++ {
			ids := []string{}
			for id := range docs {
				ids = append(ids, id)
			}
			slicesSortStrings(ids)
			target := ids[rng.Intn(len(ids))]
			m := model[target]
			switch rng.Intn(5) {
			case 0, 1:
				var lines []correctionLineRecord
				exceeds := false
				for index := range m.lines {
					if rng.Intn(2) == 0 {
						continue
					}
					left := m.lines[index] - m.credited[index]
					amount := int64(1 + rng.Intn(int(max(left, 1))+1))
					exceeds = exceeds || amount > left
					lines = append(lines, line(index, correctionFormat(big.NewInt(amount), 2)))
				}
				if len(lines) == 0 {
					continue
				}
				id := name("c")
				_, err := b.credit(id, docs[target], lines...)
				switch {
				case m.replaced != "":
					wantCorrectionReason(t, "replaced", err, commands.PrerequisiteFailed, reasonOriginalReplaced)
				case m.open != "":
					wantCorrectionReason(t, "pending", err, commands.PrerequisiteFailed, reasonCorrectionPending)
				case m.creditUsed:
					wantCorrectionReason(t, "used", err, commands.PrerequisiteFailed, reasonCreditUsed)
				case exceeds:
					wantCorrectionReason(t, "exceeds", err, commands.PrerequisiteFailed, reasonLineExceeds)
				case err != nil:
					t.Fatalf("seed %d step %d: credit refused: %v", seed, step, err)
				default:
					m.open, open[id], kinds[id] = id, target, correctionKindCredit
					credited := map[int]int64{}
					for _, l := range lines {
						v, _ := correctionParse(l.Amount, 2)
						credited[l.Line] = v.Int64()
					}
					replacements[id] = encodeModelLines(credited)
				}
			case 2:
				id := name("c")
				r := newDoc(m.root)
				_, err := b.reissue(id, docs[target], docs[r])
				switch {
				case m.replaced != "":
					wantCorrectionReason(t, "replaced", err, commands.PrerequisiteFailed, reasonOriginalReplaced)
					delete(docs, r)
					delete(model, r)
				case m.open != "":
					wantCorrectionReason(t, "pending", err, commands.PrerequisiteFailed, reasonCorrectionPending)
					delete(docs, r)
					delete(model, r)
				case err != nil:
					t.Fatalf("seed %d step %d: reissue refused: %v", seed, step, err)
				default:
					m.open, open[id], kinds[id], replacements[id] = id, target, correctionKindReissue, r
					delete(docs, r)
				}
			case 3, 4:
				if len(open) == 0 {
					continue
				}
				pending := []string{}
				for id := range open {
					pending = append(pending, id)
				}
				slicesSortStrings(pending)
				id := pending[rng.Intn(len(pending))]
				o := model[open[id]]
				if rng.Intn(4) == 0 {
					if _, err := b.withdraw(id, "requester-1"); err != nil {
						t.Fatalf("seed %d: withdraw %v", seed, err)
					}
					if kinds[id] == correctionKindReissue {
						delete(model, replacements[id])
					}
				} else {
					if _, err := b.approve(id); err != nil {
						t.Fatalf("seed %d: approve %v", seed, err)
					}
					if kinds[id] == correctionKindCredit {
						for index, amount := range decodeModelLines(replacements[id]) {
							o.credited[index] += amount
						}
						o.creditUsed = true
					} else {
						for index := range o.lines {
							o.credited[index] = o.lines[index]
						}
						o.replaced = replacements[id]
						r := b.h.spaces[SampleWorkspace].docs[replacements[id]].doc
						docs[r.Draft] = r
					}
				}
				o.open = ""
				delete(open, id)
			}
		}
		checkCorrectionModel(t, seed, b.h, model, roots)
		g := b.reopen()
		checkCorrectionModel(t, seed, g, model, roots)
	}
}

func encodeModelLines(lines map[int]int64) string {
	data, _ := json.Marshal(lines)
	return string(data)
}

func decodeModelLines(text string) map[int]int64 {
	out := map[int]int64{}
	_ = json.Unmarshal([]byte(text), &out)
	return out
}

func slicesSortStrings(values []string) {
	for i := 1; i < len(values); i++ {
		for j := i; j > 0 && values[j] < values[j-1]; j-- {
			values[j], values[j-1] = values[j-1], values[j]
		}
	}
}

func checkCorrectionModel(t *testing.T, seed int64, h *correctionHost, model map[string]*correctionModelDoc, roots []string) {
	t.Helper()
	sp := h.spaces[SampleWorkspace]
	if sp == nil {
		return
	}
	for id, m := range model {
		st := sp.docs[id]
		if st == nil {
			continue
		}
		total, credits := int64(0), int64(0)
		for index := range m.lines {
			total += m.lines[index]
			credits += m.credited[index]
			if st.credited[index].Int64() != m.credited[index] || m.credited[index] > m.lines[index] {
				t.Fatalf("seed %d: %s line %d credited %s, model %d of %d", seed, id, index, st.credited[index], m.credited[index], m.lines[index])
			}
		}
		if st.effective().Int64() != m.effective() || credits > total || m.effective() < 0 {
			t.Fatalf("seed %d: %s effective %s, model %d", seed, id, st.effective(), m.effective())
		}
		if st.creditUsed != m.creditUsed || st.replacedBy != m.replaced {
			t.Fatalf("seed %d: %s state %+v, model %+v", seed, id, st, m)
		}
		count := 0
		for _, e := range sp.entries {
			if e.request.Original.Draft == id && e.request.Kind == correctionKindCredit && e.state == correctionStateApplied {
				count++
			}
		}
		if count > 1 {
			t.Fatalf("seed %d: %s has %d applied credits", seed, id, count)
		}
		if v, err := h.registry.EffectiveOf(SampleWorkspace, id); err == nil && v.Effective != correctionFormat(st.effective(), 2) {
			t.Fatalf("seed %d: %s module effective %s, host %s", seed, id, v.Effective, st.effective())
		}
	}
	for _, root := range roots {
		if sp.docs[root] == nil {
			continue
		}
		c, totals := correctionReadOf(t, h, root)
		invoiced, reissued, credited, net := int64(0), int64(0), int64(0), int64(0)
		for index, d := range c.Documents {
			m := model[d.Draft]
			for i := range m.lines {
				if index == 0 {
					invoiced += m.lines[i]
				} else {
					reissued += m.lines[i]
				}
				credited += m.credited[i]
			}
			if index == len(c.Documents)-1 {
				net = m.effective()
			}
		}
		want := correctionTotalRead{Currency: "USD", Invoiced: correctionFormat(big.NewInt(invoiced), 2), Reissued: correctionFormat(big.NewInt(reissued), 2),
			Credited: correctionFormat(big.NewInt(credited), 2), Net: correctionFormat(big.NewInt(net), 2)}
		if len(totals) != 1 || totals[0] != want || net != invoiced+reissued-credited {
			t.Fatalf("seed %d: chain %s totals %+v, model %+v", seed, root, totals, want)
		}
	}
}

package sharedpool

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"
)

var (
	directLines = strings.Repeat("d", 64)
	commonLines = strings.Repeat("c", 64)
	sourceOne   = strings.Repeat("1", 64)
	sourceTwo   = strings.Repeat("2", 64)
)

func classifiedSpec() Spec {
	direct := weighed(Direct, "200")
	direct.Lines, direct.Digest = 3, directLines
	common := Step{Kind: Common, Amount: "100", ResidualBearer: MSP, Lines: 1, Digest: commonLines}
	spec := stepped("300", direct, common)
	spec.Inputs = Inputs{CountKey: "count-1", Run: "normalize-1", Manifest: "manifest-1", Revision: "rev-1", Target: "pool-a"}
	return spec
}

func TestAClassifiedVersionCarriesItsLineDigests(t *testing.T) {
	h := newHarness(t, nil)
	h.pool(classifiedSpec())
	stored, err := h.r.Pool("ws1", "shared-1", 1)
	if err != nil || stored.Steps[0].Digest != directLines || stored.Steps[0].Lines != 3 || stored.Steps[1].Digest != commonLines {
		t.Fatalf("%+v %v", stored.Steps, err)
	}
	for name, change := range map[string]func(*Spec){
		"another digest":   func(s *Spec) { s.Steps[0].Digest = strings.Repeat("e", 64) },
		"another count":    func(s *Spec) { s.Steps[1].Lines = 2 },
		"another manifest": func(s *Spec) { s.Inputs.Manifest = "manifest-2" },
		"another revision": func(s *Spec) { s.Inputs.Revision = "rev-2" },
		"another pool":     func(s *Spec) { s.Inputs.Target = "pool-b" },
	} {
		spec := classifiedSpec()
		change(&spec)
		wantErr(t, h.r.OpenPool(spec, "opener"), ErrConflict, name)
	}
	for name, change := range map[string]func(*Spec){
		"a classified step without a digest": func(s *Spec) { s.Steps[1].Digest, s.Steps[1].Lines = "", 0 },
		"a classified step without lines":    func(s *Spec) { s.Steps[0].Lines = 0 },
		"a short digest":                     func(s *Spec) { s.Steps[0].Digest = directLines[1:] },
		"an upper-case digest":               func(s *Spec) { s.Steps[0].Digest = strings.Repeat("D", 64) },
		"a digest that is not hex":           func(s *Spec) { s.Steps[0].Digest = strings.Repeat("g", 64) },
		"a classified zero step":             func(s *Spec) { s.Amount, s.Steps[1].Amount = "200", "0" },
		"digests without a count key":        func(s *Spec) { s.Inputs.CountKey = "" },
		"lines without a digest, unclassified": func(s *Spec) {
			s.Inputs.CountKey, s.Steps[0].Digest, s.Steps[1].Digest, s.Steps[1].Lines = "", "", "", 0
		},
		"a digest without lines, unclassified":  func(s *Spec) { s.Inputs.CountKey, s.Steps[0].Lines, s.Steps[1].Digest, s.Steps[1].Lines = "", 0, "", 0 },
		"a negative line count":                 func(s *Spec) { s.Steps[0].Lines = -1 },
		"a classified step with a stray digest": func(s *Spec) { s.Steps[0].Digest = directLines + "0" },
	} {
		spec := classifiedSpec()
		spec.Version = 2
		change(&spec)
		wantErr(t, h.r.OpenPool(spec, "opener"), ErrInvalid, name)
	}
}

func TestAClassifiedRunStagesWithSourceDigests(t *testing.T) {
	h := newHarness(t, nil)
	recorder := h.attach()
	h.pool(classifiedSpec())
	h.pool(alter(stepped("300", weighed(Direct, "200"), Step{Kind: Common, Amount: "100", ResidualBearer: MSP}), func(s *Spec) { s.Version = 2 }))
	h.stepRun(1, "one", StepChunks{Direct, 1}, StepChunks{Common, 0})
	h.stepRun(1, "two", StepChunks{Direct, 2}, StepChunks{Common, 0})
	h.stepRun(2, "plain", StepChunks{Direct, 1}, StepChunks{Common, 0})
	weights := []Weight{w("a", Organization, "3"), w("b", Organization, "1")}
	_, err := h.r.StageStep("ws1", "shared-1", 1, "one", Direct, 1, weights, "starter")
	wantErr(t, err, ErrInvalid, "a classified chunk without its source")
	_, err = h.r.StageFrom("ws1", "shared-1", 2, "plain", Direct, 1, weights, sourceOne, "starter")
	wantErr(t, err, ErrInvalid, "a source on a version that is not classified")
	for _, bad := range []string{sourceOne[1:], strings.ToUpper(strings.Repeat("a", 64)), strings.Repeat("z", 64)} {
		_, err = h.r.StageFrom("ws1", "shared-1", 1, "one", Direct, 1, weights, bad, "starter")
		wantErr(t, err, ErrInvalid, "a malformed source "+bad)
	}
	for _, step := range []StepKind{Common, "other"} {
		_, err = h.r.StageFrom("ws1", "shared-1", 1, "one", step, 1, weights, sourceOne, "starter")
		wantErr(t, err, ErrInvalid, "a chunk of step "+string(step))
	}
	_, err = h.r.StageStep("ws1", "shared-1", 1, "one", "", 1, weights, "starter")
	wantErr(t, err, ErrInvalid, "a step stage without its step")
	if _, err := h.r.StageFrom("ws1", "shared-1", 1, "one", Direct, 1, weights, sourceOne, "starter"); err != nil {
		t.Fatal(err)
	}
	count := len(recorder.ops)
	if _, err := h.r.StageFrom("ws1", "shared-1", 1, "one", Direct, 1, weights, sourceOne, "starter"); err != nil || len(recorder.ops) != count {
		t.Fatal("a repeated chunk", err)
	}
	_, err = h.r.StageFrom("ws1", "shared-1", 1, "one", Direct, 1, weights, sourceTwo, "starter")
	wantErr(t, err, ErrConflict, "the same chunk from another source")
	if _, err := h.r.StageFrom("ws1", "shared-1", 1, "two", Direct, 1, weights[:1], sourceTwo, "stager"); err != nil {
		t.Fatal(err)
	}
	if _, err := h.r.StageFrom("ws1", "shared-1", 1, "two", Direct, 2, weights[1:], sourceOne, "stager"); err != nil {
		t.Fatal(err)
	}
	h.stageStep(2, "plain", Direct, 1, weights...)
	if h.seal(1, "one") != Sealed || h.seal(1, "two") != Sealed || h.seal(2, "plain") != Sealed {
		t.Fatal("seal")
	}
	h.r.mu.Lock()
	one, two, plain := h.r.lookup("ws1", "shared-1", 1, "one").digest, h.r.lookup("ws1", "shared-1", 1, "two").digest, h.r.lookup("ws1", "shared-1", 2, "plain").digest
	h.r.mu.Unlock()
	if !validDigest(one) || one != two {
		t.Fatalf("the cut or the sources change the seal: %s %s", one, two)
	}
	if plain == one {
		t.Fatal("the line digests are not in the version print")
	}
	stage := recorder.ops[indexOf(recorder.ops, OpStage, 0)]
	body, _ := json.Marshal(stage)
	if stage.Source != sourceOne || !strings.HasSuffix(string(body), `"weights":[{"target":"a","bearer":"organization","weight":"3"},{"target":"b","bearer":"organization","weight":"1"}],"source":"`+sourceOne+`"}`) {
		t.Fatalf("%s", body)
	}
	open := recorder.ops[0]
	body, _ = json.Marshal(open)
	if !strings.Contains(string(body), `"steps":[{"kind":"direct","amount":"200","denominator":"weights","residual_bearer":"msp","lines":3,"digest":"`+directLines+`"},{"kind":"common","amount":"100","residual_bearer":"msp","key":"residual","lines":1,"digest":"`+commonLines+`"}],"inputs":{"count_key":"count-1","run":"normalize-1","manifest":"manifest-1","revision":"rev-1","target":"pool-a"}`) {
		t.Fatalf("%s", body)
	}
	r, _, err := restored(t, recorder.ops, nil)
	if err != nil || r.dump() != h.r.dump() {
		t.Fatal("the classified history does not restore", err)
	}
	for name, change := range map[string]func([]Op){
		"a malformed source": func(ops []Op) { ops[indexOf(ops, OpStage, 0)].Source = "x" },
		"a dropped source":   func(ops []Op) { ops[indexOf(ops, OpStage, 0)].Source = "" },
		"a dropped digest": func(ops []Op) {
			spec := *ops[0].Spec
			spec.Steps = append([]Step(nil), spec.Steps...)
			spec.Steps[1].Digest = ""
			ops[0].Spec = &spec
		},
		"an added source": func(ops []Op) { ops[indexOf(ops, OpStage, 3)].Source = sourceOne },
		"a dropped lines": func(ops []Op) {
			spec := *ops[0].Spec
			spec.Steps = append([]Step(nil), spec.Steps...)
			spec.Steps[0].Lines = 0
			ops[0].Spec = &spec
		},
		"a moved line hash": func(ops []Op) {
			spec := *ops[0].Spec
			spec.Steps = append([]Step(nil), spec.Steps...)
			spec.Steps[0].Digest = commonLines
			ops[0].Spec = &spec
		},
	} {
		ops := append([]Op(nil), recorder.ops...)
		change(ops)
		_, _, err := restored(t, ops, nil)
		if !errors.Is(err, ErrConfig) {
			t.Errorf("%s: %v", name, err)
		}
	}
	if _, _, err := restored(t, recorder.ops, nil); err != nil {
		t.Fatal("a corruption case changed the shared history", err)
	}
}

func TestACountKeyWithoutStepsIsNotClassified(t *testing.T) {
	h := newHarness(t, nil)
	recorder := h.attach()
	h.pool(alter(capped(1, 10, "100", ""), func(s *Spec) {
		s.Inputs = Inputs{CountKey: "count-1", Run: "normalize-1", Manifest: "manifest-1", Revision: "rev-1", Target: "pool-a"}
	}))
	h.run(1, "plain", Showback, 1)
	_, err := h.r.StageFrom("ws1", "shared-1", 1, "plain", "", 1, []Weight{w("a", Organization, "1")}, sourceOne, "starter")
	wantErr(t, err, ErrInvalid, "a source on a version without steps")
	h.stage(1, "plain", 1, w("a", Organization, "1"))
	if h.seal(1, "plain") != Sealed {
		t.Fatal("seal")
	}
	h.r.mu.Lock()
	classified, err := h.r.find("ws1", "shared-1", 1).classified(), h.r.audit()
	h.r.mu.Unlock()
	if classified || err != nil {
		t.Fatal("a version without steps is classified or fails the audit", err)
	}
	if _, _, err := restored(t, recorder.ops, nil); err != nil {
		t.Fatal(err)
	}
}

func TestTheRestoreAuditChecksLineAndSourceDigests(t *testing.T) {
	build := func() *harness {
		h := newHarness(t, nil)
		h.pool(classifiedSpec())
		h.pool(alter(stepped("300", weighed(Direct, "200"), Step{Kind: Common, Amount: "100", ResidualBearer: MSP}), func(s *Spec) { s.Version = 2 }))
		h.stepRun(1, "one", StepChunks{Direct, 1}, StepChunks{Common, 0})
		h.stepRun(2, "plain", StepChunks{Direct, 1}, StepChunks{Common, 0})
		if _, err := h.r.StageFrom("ws1", "shared-1", 1, "one", Direct, 1, []Weight{w("a", Organization, "1")}, sourceOne, "starter"); err != nil {
			t.Fatal(err)
		}
		h.stageStep(2, "plain", Direct, 1, w("a", Organization, "1"))
		return h
	}
	for name, breakIt := range map[string]func(r *Registry){
		"a classified step without a digest": func(r *Registry) { r.find("ws1", "shared-1", 1).steps[1].spec.Digest = "" },
		"a classified step without lines":    func(r *Registry) { r.find("ws1", "shared-1", 1).steps[0].spec.Lines = 0 },
		"a digest on a plain step":           func(r *Registry) { r.find("ws1", "shared-1", 2).steps[0].spec.Digest = directLines },
		"lines on a plain step":              func(r *Registry) { r.find("ws1", "shared-1", 2).steps[0].spec.Lines = 1 },
		"a chunk without its source": func(r *Registry) {
			r.lookup("ws1", "shared-1", 1, "one").chunks[place{Direct, 1}].source = ""
		},
		"a malformed source": func(r *Registry) {
			r.lookup("ws1", "shared-1", 1, "one").chunks[place{Direct, 1}].source = "x"
		},
		"a source on a plain chunk": func(r *Registry) {
			r.lookup("ws1", "shared-1", 2, "plain").chunks[place{Direct, 1}].source = sourceOne
		},
	} {
		h := build()
		h.r.mu.Lock()
		if err := h.r.audit(); err != nil {
			t.Fatal(err)
		}
		breakIt(h.r)
		err := h.r.audit()
		h.r.mu.Unlock()
		if err == nil {
			t.Errorf("%s: the audit passed", name)
		}
	}
}

func TestAnOpBeyondTheRecordBoundIsNotWritten(t *testing.T) {
	h := newHarness(t, func(l *Limits) { l.ChunkWeights, l.Targets = 3000, 3000 })
	recorder := h.attach()
	h.pool(capped(1, 10, "100", ""))
	h.run(1, "big", Showback, 1)
	before, count := h.r.dump(), len(recorder.ops)
	weights := make([]Weight, 3000)
	for index := range weights {
		weights[index] = w(strings.Repeat("t", 120)+strings.Repeat("0", 8-len(itoa(index)))+itoa(index), Organization, "99999999.9999")
	}
	_, err := h.r.StageChunk("ws1", "shared-1", 1, "big", 1, weights, "starter")
	wantErr(t, err, ErrLimit, "a stage record over the bound")
	h.unchanged(before, "a stage record over the bound")
	if len(recorder.ops) != count || h.r.Failed() {
		t.Fatal("an oversized record was written or failed the journal")
	}
	if _, err := h.r.StageChunk("ws1", "shared-1", 1, "big", 1, weights[:2000], "starter"); err != nil {
		t.Fatal("a stage record under the bound", err)
	}
	largest := classifiedSpec()
	long := strings.Repeat("x", 128)
	largest.WorkspaceID, largest.Pool = long, long
	largest.Inputs = Inputs{CountKey: long, Run: long, Manifest: long, Revision: long, Target: long}
	largest.Steps = nil
	for _, kind := range []StepKind{Direct, Tag, Ratio, Usage, Reservation} {
		largest.Steps = append(largest.Steps, Step{Kind: kind, Amount: "999999999999.9999", Denominator: ByCapacity, Capacity: "999999999999.9999", ResidualBearer: Unattributed, Lines: 1 << 30, Digest: directLines})
	}
	largest.Steps = append(largest.Steps, Step{Kind: Common, Amount: "999999999999.9999", Denominator: ByWeights, ResidualBearer: Unattributed, Key: ProportionalToPrior, Lines: 1 << 30, Digest: directLines})
	body, err := json.Marshal(Op{Kind: OpOpen, At: start, Workspace: long, Actor: long, Spec: &largest})
	if err != nil || len(body) > 4096 {
		t.Fatalf("the largest open record is %d bytes", len(body))
	}
	t.Logf("largest open record %d bytes, record bound %d", len(body), RecordBound)
}

func TestTheRecordBoundIsInclusive(t *testing.T) {
	h := newHarness(t, nil)
	h.r.enter()
	defer h.r.leave()
	base, err := json.Marshal(Op{Kind: OpOpen, At: h.r.now})
	if err != nil {
		t.Fatal(err)
	}
	pad := strings.Repeat("a", RecordBound-len(base))
	if err := h.r.note(Op{Kind: OpOpen, Actor: pad}); err != nil {
		t.Fatal("a record of exactly the bound", err)
	}
	if err := h.r.note(Op{Kind: OpOpen, Actor: pad + "a"}); !errors.Is(err, ErrLimit) {
		t.Fatal("a record one byte over the bound", err)
	}
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	out := ""
	for ; n > 0; n /= 10 {
		out = string(rune('0'+n%10)) + out
	}
	return out
}

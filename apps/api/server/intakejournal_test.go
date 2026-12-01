package server

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/myblueton-sw/hybrid_billing/modules/appendjournal"
	"github.com/myblueton-sw/hybrid_billing/modules/intake"
	"github.com/myblueton-sw/hybrid_billing/modules/normalize"
	"github.com/myblueton-sw/hybrid_billing/modules/sourcefile"
)

func intakePicture(t *testing.T, p *normalizedCharges) string {
	t.Helper()
	var lines []string
	subjects := map[intake.Subject]bool{}
	for _, stored := range p.intake.StoredArtifacts() {
		view, err := p.intake.Artifact(stored.WorkspaceID, stored.ID)
		if err != nil {
			t.Fatal(err)
		}
		view.Unavailable = false
		lines = append(lines, fmt.Sprintf("%+v", view))
		subjects[view.Spec.Subject] = true
	}
	for at := range subjects {
		status, err := p.intake.Status(at)
		if err != nil {
			t.Fatal(err)
		}
		for number := uint64(1); number <= status.Latest; number++ {
			view, err := p.intake.Manifest(at, number)
			records, recordErr := p.intake.Records(at, number, 0, 100)
			view.OriginalsUnavailable = false
			lines = append(lines, fmt.Sprintf("%+v %v %+v %v", view, err, records, recordErr))
		}
	}
	sort.Strings(lines)
	return strings.Join(lines, "\n")
}

func cellsExpect(p *normalizedCharges) sourcefile.Expect {
	allow := map[string]bool{"billed": true, "currency": true, "start": true, "end": true, "class": true, "service": true}
	return sourcefile.Expect{Layout: sourcefile.Cells, Allow: func(name string) bool { return allow[name] }, Required: []string{"billed", "currency"},
		Amount: "billed", Currency: "currency", Profile: p.sourceProfile}
}

func TestTheIntakeJournalSurvivesRestarts(t *testing.T) {
	dir := t.TempDir() + "/data"
	f := setupWith(t, func(c *Config) { c.Data = dir })
	extra := checkedPacket(t, f, "extra", nil)
	f.must(assembleChecked(f, extra))
	p := f.s.chargeProducer
	stored, err := p.intake.Artifact(SampleWorkspace, "extra-source")
	f.must(err)
	at := stored.Spec.Subject
	prepared, err := p.prepareSource(extra)
	f.must(err)
	body := prepared.bodies[0]
	unexpected := checkedPacket(t, f, "noted", func(c map[string]normalize.Cell) { c["note"] = normalize.Cell{Text: "x"} })
	if err := assembleChecked(f, unexpected); err == nil {
		t.Fatal("an unexpected field was accepted")
	}
	noted := p.files.Refusals(SampleWorkspace)
	f.must(p.markUnavailable())
	if held, _ := p.intake.Artifact(SampleWorkspace, "extra-source"); held.Unavailable {
		t.Fatal("an original still held was marked unavailable")
	}
	before := intakePicture(t, p)
	f.must(f.s.Close())

	g := setupWith(t, func(c *Config) { c.Data = dir })
	q := g.s.chargeProducer
	if restored := q.files.Refusals(SampleWorkspace); len(noted) != 1 || fmt.Sprint(restored) != fmt.Sprint(noted) {
		t.Errorf("refusal metadata after a restart: %+v, want %+v", restored, noted)
	}
	if after := intakePicture(t, q); after != before {
		t.Fatalf("the intake state after a restart differs:\n%s\n---\n%s", before, after)
	}
	if held, _ := q.intake.Artifact(SampleWorkspace, "sample-charge-source"); held.Unavailable {
		t.Error("the sample seed did not re-attach its original")
	}
	held, _ := q.intake.Artifact(SampleWorkspace, "extra-source")
	status, err := q.intake.Status(at)
	if !held.Unavailable || err != nil || !status.OriginalsUnavailable || status.WouldRefuse != intake.RefuseBlocked {
		t.Fatalf("an original lost in the restart: %+v %+v %v", held, status, err)
	}
	if manifest, _ := q.intake.Manifest(at, status.Latest); !manifest.OriginalsUnavailable {
		t.Errorf("%+v", manifest)
	}
	other := checkedPacket(t, g, "other", nil)
	var refused sourceCondition
	if err := assembleChecked(g, other); !errors.As(err, &refused) || refused.Reason != "originals_unavailable" {
		t.Errorf("the candidate path over an unavailable original: %v", err)
	}
	if _, err := q.intake.Publish(at, status.Latest); !errors.Is(err, intake.ErrRejected) {
		t.Errorf("a publication over an unavailable original: %v", err)
	}

	expect := cellsExpect(q)
	if err := q.reattachSource("another-workspace", "extra-source", body, expect); !errors.Is(err, intake.ErrNotFound) {
		t.Errorf("a re-attach in another workspace: %v", err)
	}
	changed := []byte(strings.Replace(string(body), `"15"`, `"16"`, 1))
	if err := q.reattachSource(SampleWorkspace, "extra-source", changed, expect); !errors.Is(err, intake.ErrConflict) {
		t.Errorf("a re-attach with other bytes: %v", err)
	}
	bad := expect
	bad.Allow = func(name string) bool { return name == "billed" }
	var refusal sourceRefusal
	if err := q.reattachSource(SampleWorkspace, "extra-source", body, bad); !errors.As(err, &refusal) {
		t.Errorf("a re-attach that fails the checks: %v", err)
	}
	if held, _ := q.intake.Artifact(SampleWorkspace, "extra-source"); !held.Unavailable {
		t.Fatal("a refused re-attach cleared the mark")
	}
	if err := q.reattachSource(SampleWorkspace, "extra-source", body, expect); err != nil {
		t.Fatal(err)
	}
	if status, _ := q.intake.Status(at); status.OriginalsUnavailable || status.BytesUnavailable != 0 || status.Differs == intake.Blocked {
		t.Errorf("after re-attaching: %+v", status)
	}
	middle := intakePicture(t, q)
	f.must(g.s.Close())

	h := setupWith(t, func(c *Config) {
		c.Data = dir
		c.Access = DefaultAccessSettings()
		c.Access.IntakeBlockBehind = 0
	})
	if after := intakePicture(t, h.s.chargeProducer); after != middle {
		t.Fatalf("the intake state after a second restart differs:\n%s\n---\n%s", middle, after)
	}
	if status, _ := h.s.chargeProducer.intake.Status(at); len(status.BlockingOff) != 1 || status.BlockingOff[0] != intake.PolicyBehind {
		t.Errorf("the current settings are not in force: %+v", status)
	}
	f.must(h.s.Close())
}

func TestADamagedIntakeJournalStopsTheStart(t *testing.T) {
	dir := t.TempDir() + "/data"
	f := setupWith(t, func(c *Config) { c.Data = dir })
	f.must(f.s.Close())
	journal := filepath.Join(dir, intakeJournalDir, intakeJournalName)
	matches, _ := filepath.Glob(journal + "*")
	if len(matches) == 0 {
		t.Fatal("no intake journal was written")
	}
	for _, path := range matches {
		data, err := os.ReadFile(path)
		f.must(err)
		if len(data) > 40 {
			data[len(data)/2] ^= 0x20
		}
		f.must(os.WriteFile(path, data, 0o600))
	}
	s, err := New(Config{ServiceCatalog: testServiceCatalog(), Data: dir, Seed: SeedSample, Passwords: fastPasswords(), Identity: IdentityLimits()})
	f.must(err)
	defer s.Close()
	if err := s.Start(); !errors.Is(err, ErrConfig) {
		t.Errorf("a damaged intake journal: %v", err)
	}
}

func TestAnIntakeJournalRecordThatDoesNotReplayStopsTheStart(t *testing.T) {
	for name, records := range map[string][]intakeRecordBody{
		"unknown kind":  {{kind: "rename", body: map[string]string{"x": "y"}}},
		"no settings":   {{kind: recordOp, body: intake.Op{Kind: intake.OpSeal, Workspace: "w", ID: "a"}}},
		"bad refusal":   {{kind: recordRefusal, body: journalRefusal{}}},
		"unknown field": {{kind: recordOp, body: map[string]string{"kind": "seal", "colour": "red"}}},
	} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir() + "/data"
			writeIntakeJournal(t, dir, records)
			s, err := New(Config{ServiceCatalog: testServiceCatalog(), Data: dir, Seed: SeedNone})
			if err != nil {
				t.Fatal(err)
			}
			defer s.Close()
			if err := s.Start(); !errors.Is(err, ErrConfig) {
				t.Errorf("%v", err)
			}
		})
	}
}

type intakeRecordBody struct {
	kind string
	body any
}

func writeIntakeJournal(t *testing.T, dir string, records []intakeRecordBody) {
	t.Helper()
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	journalAt(t, filepath.Join(dir, intakeJournalDir), intakeJournalName, records)
}

func journalAt(t *testing.T, dir, name string, records []intakeRecordBody) {
	t.Helper()
	journal, _, err := appendjournal.Open(appendjournal.Options{Dir: dir, Name: name, MaxBytes: mib})
	if err != nil {
		t.Fatal(err)
	}
	for _, record := range records {
		if err := journal.Append(record.kind, record.body); err != nil {
			t.Fatal(err)
		}
	}
	if err := journal.Close(); err != nil {
		t.Fatal(err)
	}
}

func TestAPacketCanBeResentAfterAManualReattach(t *testing.T) {
	dir := t.TempDir() + "/data"
	f := setupWith(t, func(c *Config) { c.Data = dir })
	extra := checkedPacket(t, f, "extra", nil)
	f.must(assembleChecked(f, extra))
	prepared, err := f.s.chargeProducer.prepareSource(extra)
	f.must(err)
	f.must(f.s.Close())
	g := setupWith(t, func(c *Config) { c.Data = dir })
	q := g.s.chargeProducer
	f.must(q.reattachSource(SampleWorkspace, "extra-source", prepared.bodies[0], cellsExpect(q)))
	if err := assembleChecked(g, extra); err != nil {
		t.Fatalf("re-sending the packet after a manual re-attach: %v", err)
	}
	if err := assembleChecked(g, checkedPacket(t, g, "extra", func(c map[string]normalize.Cell) { c["service"] = normalize.Cell{Text: "other"} })); err == nil {
		t.Error("a changed packet reused the artifact")
	}
	f.must(g.s.Close())
}

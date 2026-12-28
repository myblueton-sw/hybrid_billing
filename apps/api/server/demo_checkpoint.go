package server

import (
	"bufio"
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sync/atomic"
	"time"

	"github.com/myblueton-sw/hybrid_billing/apps/api/internal/checkpoint"
	"github.com/myblueton-sw/hybrid_billing/modules/appendjournal"
	"github.com/myblueton-sw/hybrid_billing/modules/erpledger"
)

type demoCommit struct {
	Version   int
	Workspace string
	Replay    [32]byte
	Journal   [32]byte
	Content   [32]byte
	Slot      int
	Intake    []byte
}
type demoCheckpoint struct {
	dir       string
	log       *appendjournal.Journal
	head      demoCommit
	data      *checkpoint.Snapshot
	failed    atomic.Bool
	originals map[string][]byte
	seals     demoSeals
	finishing string
	prior     map[string]bool
}

func (d *demoCheckpoint) path(slot int) string {
	return filepath.Join(d.dir, fmt.Sprintf("state-%d.bin", slot))
}

func demoIntakeHead(dir string) ([]byte, error) {
	b, err := os.ReadFile(filepath.Join(dir, intakeJournalDir, intakeJournalName+".head"))
	if errors.Is(err, os.ErrNotExist) {
		return []byte{}, nil
	}
	return b, err
}

func demoIntakePrefix(dir string, head []byte) bool {
	current, err := demoIntakeHead(dir)
	if err != nil {
		return false
	}
	if len(head) == 0 || bytes.Equal(current, head) {
		return true
	}
	var want struct {
		Seq uint64
		Sum string
	}
	if json.Unmarshal(head, &want) != nil || want.Seq == 0 || want.Sum == "" {
		return false
	}
	f, err := os.Open(filepath.Join(dir, intakeJournalDir, intakeJournalName+".jsonl"))
	if err != nil {
		return false
	}
	defer f.Close()
	scan := bufio.NewScanner(f)
	scan.Buffer(nil, appendjournal.MaxLine+1)
	for n := uint64(1); scan.Scan(); n++ {
		if n == want.Seq {
			var got struct {
				Seq uint64
				Sum string
			}
			return json.Unmarshal(scan.Bytes(), &got) == nil && got == want
		}
	}
	return false
}

func demoJournalDigest(dir string, intake []byte) ([32]byte, error) {
	h := sha256.New()
	for _, name := range []string{"intake", "normalize", "contracts", "organizations", "pricing", "closing", "adjustments", "corrections", "exports", "reconcile", "fx", "formula", "claims"} {
		if name == "intake" && intake != nil {
			if len(intake) > 0 {
				fmt.Fprintf(h, "%s:%x\n", name, intake)
			}
			continue
		}
		file := filepath.Join(dir, name, "journal.head")
		b, err := os.ReadFile(file)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return [32]byte{}, err
		}
		fmt.Fprintf(h, "%s:%x\n", name, b)
	}
	var out [32]byte
	copy(out[:], h.Sum(nil))
	return out, nil
}

func (s *Server) openDemoCheckpoint() error {
	if !s.cfg.PersistDemo {
		return nil
	}
	if !s.demoSignIn() || s.Workspace() != SampleWorkspace {
		return ErrConfig
	}
	dir := filepath.Join(s.cfg.Data, "demo-billing")
	if err := checkData(dir); err != nil {
		return err
	}
	j, entries, err := appendjournal.Open(appendjournal.Options{Dir: dir, Name: "commits", MaxBytes: 32 << 20})
	if err != nil {
		return err
	}
	d := &demoCheckpoint{dir: dir, log: j, head: demoCommit{Version: 1, Workspace: s.Workspace()}, originals: map[string][]byte{}}
	s.checkpoint = d
	if s.cfg.ReplayPath != "" {
		b, err := os.ReadFile(s.cfg.ReplayPath)
		if err != nil {
			return err
		}
		d.head.Replay = sha256.Sum256(b)
	}
	var h demoCommit
	if len(entries) > 0 {
		last := entries[len(entries)-1]
		if last.Kind != "commit" || json.Unmarshal(last.Body, &h) != nil || !demoIntakePrefix(s.cfg.Data, h.Intake) {
			return checkpoint.ErrInvalid
		}
	}
	journal, err := demoJournalDigest(s.cfg.Data, h.Intake)
	if err != nil {
		return err
	}
	if len(entries) == 0 {
		if journal != sha256.Sum256(nil) {
			return fmt.Errorf("%w: existing sample journals have no billing checkpoint; preserve them and load a separate demo", ErrStart)
		}
		for slot := 0; slot <= 1; slot++ {
			if _, err := os.Lstat(d.path(slot)); !errors.Is(err, os.ErrNotExist) {
				return checkpoint.ErrInvalid
			}
		}
		return nil
	}
	if (h.Version != 1 && h.Version != 2) || h.Workspace != s.Workspace() || h.Replay != d.head.Replay || h.Journal != journal || h.Slot < 0 || h.Slot > 1 {
		return checkpoint.ErrInvalid
	}
	path := d.path(h.Slot)
	st, err := os.Lstat(path)
	if err != nil || !st.Mode().IsRegular() || st.Size() > checkpoint.MaxBytes || runtime.GOOS != "windows" && (!owned(st) || st.Mode().Perm()&0077 != 0) {
		return checkpoint.ErrInvalid
	}
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	now, err := f.Stat()
	if err != nil || !os.SameFile(st, now) {
		return checkpoint.ErrInvalid
	}
	data, err := checkpoint.Read(f, h.Content)
	if err != nil {
		return err
	}
	d.head = h
	d.data = data
	if h.Version == 2 {
		return d.data.Fields(nil, &d.originals, &d.seals)
	}
	return d.data.Fields(nil, &d.originals)
}

func (s *Server) restoreDemoOriginals() error {
	d := s.checkpoint
	if d == nil || d.data == nil {
		return nil
	}
	p := s.chargeProducer
	s.restoreDemoAnchors(d.seals)
	for id, body := range d.originals {
		v, err := p.intake.Artifact(s.Workspace(), id)
		if err != nil || v.Spec.Subject.WorkspaceID != s.Workspace() || v.Spec.ID != id {
			return checkpoint.ErrInvalid
		}
		digest, err := s.preserve.keepSource(v.Spec, body)
		if err != nil || digest != v.Spec.Bytes {
			return checkpoint.ErrInvalid
		}
	}
	return nil
}

func (s *Server) finishDemoStart() error {
	d := s.checkpoint
	if d == nil {
		return nil
	}
	if d.data == nil {
		if err := s.captureDemoSources(); err != nil {
			return err
		}
		return s.writeDemoCheckpoint()
	}
	if err := s.demoRecords(d.data); err != nil {
		return err
	}
	if _, err := d.data.Finish(); err != nil {
		return err
	}
	d.data = nil
	if !s.restoreDemoSeals(d.seals) {
		return checkpoint.ErrInvalid
	}
	d.seals = nil
	return nil
}

func (s *Server) writeDemoCheckpoint() error {
	d := s.checkpoint
	if d == nil {
		return nil
	}
	if d.failed.Load() {
		return checkpoint.ErrInvalid
	}
	c := checkpoint.Writer()
	seals := s.captureDemoSeals()
	if err := c.Fields(nil, &d.originals, &seals); err != nil {
		return err
	}
	if err := s.demoRecords(c); err != nil {
		return err
	}
	data, err := c.Finish()
	if err != nil {
		return err
	}
	h := d.head
	h.Version = 2
	h.Intake, err = demoIntakeHead(s.cfg.Data)
	if err != nil {
		return err
	}
	h.Journal, err = demoJournalDigest(s.cfg.Data, h.Intake)
	if err != nil {
		return err
	}
	h.Slot = 1 - h.Slot
	h.Content = sha256.Sum256(data)
	f, err := os.CreateTemp(d.dir, "pending-")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, err = f.Write(data)
	if err = errors.Join(err, f.Sync(), f.Close()); err != nil {
		return err
	}
	if err = os.Rename(f.Name(), d.path(h.Slot)); err != nil {
		return err
	}
	if runtime.GOOS != "windows" {
		dir, err := os.Open(d.dir)
		if err != nil {
			return err
		}
		if err = errors.Join(dir.Sync(), dir.Close()); err != nil {
			return err
		}
	}
	if err = d.log.Append("commit", h); err != nil {
		return err
	}
	d.head = h
	return nil
}

func (s *Server) commitDemo() bool {
	if err := s.writeDemoCheckpoint(); err != nil {
		s.checkpoint.failed.Store(true)
		s.log.Error("demo_checkpoint_failed", "error", err)
		return false
	}
	return true
}

func (s *Server) finishDemoLoad(state string) string {
	if s.checkpoint == nil {
		return state
	}
	s.domain.Lock()
	defer s.domain.Unlock()
	if state == demoLoadDone && s.captureDemoSources() != nil {
		s.checkpoint.failed.Store(true)
		return demoLoadFailed
	}
	s.checkpoint.prior = nil
	s.checkpoint.finishing = state
	defer func() { s.checkpoint.finishing = "" }()
	if !s.commitDemo() {
		return demoLoadFailed
	}
	return state
}

func demoRecordFields(x any) []any {
	switch v := x.(type) {
	case *chargeRecord:
		return []any{&v.input, &v.envelope, &v.digest, &v.use}
	case *candidateUse:
		return []any{&v.contract, &v.profile, &v.from, &v.to, &v.run, &v.policy, &v.priced, &v.snapshot, &v.corrects}
	case *financialDocumentRecord:
		return []any{&v.raw, &v.digest, &v.review}
	case *financialERPOwnership:
		return []any{&v.basis, &v.actor, &v.receipt, &v.submission, &v.total, &v.mappings}
	case *financialERPResultRecord:
		return []any{&v.raw, &v.basis, &v.digest, &v.review}
	case *financialERPResultApplication:
		return []any{&v.actor, &v.digest, &v.receipt, &v.document, &v.links, &v.predecessor, &v.before, &v.after, &v.reservedAt}
	case *financialAuthorityBinding:
		return []any{&v.financialPolicyBinding, &v.RevocationReason}
	}
	return nil
}

func (s *Server) demoRecords(c *checkpoint.Snapshot) error {
	w := s.Workspace()
	p, a, i, e := s.chargeProducer, s.inputReviews, s.financialIssuance, s.documentERP
	ledger, ok := e.ledger.(*erpledger.Registry)
	if !ok {
		return checkpoint.ErrInvalid
	}
	j := &s.demoLoad
	j.mu.Lock()
	state := j.state
	if s.checkpoint.finishing != "" {
		state = s.checkpoint.finishing
	}
	err := c.Fields(nil, &j.started, &state, &j.steps)
	if c.Reading() {
		j.state = state
	}
	j.mu.Unlock()
	if err != nil {
		return err
	}
	p.candidates.mu.Lock()
	err = c.Fields(demoRecordFields, &p.candidates.records)
	p.candidates.mu.Unlock()
	if err != nil {
		return err
	}
	if err = c.Fields(demoRecordFields, &p.captureBindings, &p.sources, &p.sourceArtifacts,
		&a.bindings, &a.documents, &a.envelopes,
		&s.approvalIndex, &s.financialCharges, &s.financialFinals, &s.financialPolicies, &s.financialAuthorities,
		&s.erpFinalPolicies, &s.erpFinalAuthorities, &s.formulaPolicies, &s.formulaAuthorities, &s.fxPolicyPolicies, &s.fxSnapshotPolicies, &s.fxPolicyAuthorities, &s.fxSnapshotAuthorities,
		&e.documents, &e.owners, &e.results, &e.resultApplications, &e.resultExternals, &e.resultPreparations, &e.resultTime, &e.documentTime,
		&i.configurations, &i.configurationScopes, &i.draftReviews, &i.draftReviewOrders, &i.drafts, &i.draftScopes, &i.changes, &i.changeOrders, &i.channels, &i.kindReservations, &i.attestations, &i.protectedRules, &i.termIntents, &i.termScopes, &i.bindingIntents, &i.profiles, &i.scopes); err != nil {
		return err
	}
	if err := c.Registries(w, s.approvals, a.registry, a.basis, a.exact, ledger, i.fields, i.terms, i.documents); err != nil {
		return err
	}
	if c.Reading() {
		if (j.state != "" && j.state != demoLoadIdle && j.state != demoLoadDone && j.state != demoLoadFailed) || j.started.After(s.clock().Add(time.Minute)) {
			return checkpoint.ErrInvalid
		}
		for k, v := range p.candidates.records {
			if k[0] != w {
				return checkpoint.ErrInvalid
			}
			if _, err := decodeCandidate(v); err != nil {
				return checkpoint.ErrInvalid
			}
		}
		for _, v := range s.approvalIndex {
			if v.Workspace != w {
				return checkpoint.ErrInvalid
			}
		}
		for _, v := range s.financialCharges {
			if v.Workspace != w {
				return checkpoint.ErrInvalid
			}
		}
		for _, v := range s.financialFinals {
			if v.Workspace != w {
				return checkpoint.ErrInvalid
			}
		}
		for _, v := range i.drafts {
			if v.Workspace != w {
				return checkpoint.ErrInvalid
			}
		}
		for _, v := range i.configurations {
			if v.Workspace != w {
				return checkpoint.ErrInvalid
			}
		}
	}
	return nil
}

func (s *Server) captureDemoSources() error {
	for _, a := range s.chargeProducer.intake.StoredArtifacts() {
		if a.WorkspaceID != s.Workspace() || a.Unavailable || s.checkpoint.prior[a.ID] {
			continue
		}
		_, err := s.preserve.registry.Artifact(a.WorkspaceID, a.ID)
		if err != nil {
			if s.checkpoint.prior == nil {
				continue
			}
			return checkpoint.ErrInvalid
		}
		if err := s.keepDemoOriginal(a.ID, a.Bytes, a.Size); err != nil {
			return err
		}
	}
	return nil
}

func (s *Server) keepDemoOriginal(id, digest string, size int64) error {
	v, err := s.preserve.registry.Artifact(s.Workspace(), id)
	if err != nil {
		return checkpoint.ErrInvalid
	}
	body, err := s.preserve.bytesOf(v)
	if err != nil || int64(len(body)) != size || fmt.Sprintf("%x", sha256.Sum256(body)) != digest {
		return checkpoint.ErrInvalid
	}
	if old, ok := s.checkpoint.originals[id]; ok && !bytes.Equal(old, body) {
		return checkpoint.ErrInvalid
	}
	s.checkpoint.originals[id] = body
	return nil
}

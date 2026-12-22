package server

import (
	"errors"
	"fmt"
	"path/filepath"

	"github.com/myblueton-sw/hybrid_billing/modules/appendjournal"
	"github.com/myblueton-sw/hybrid_billing/modules/evidence"
	"github.com/myblueton-sw/hybrid_billing/modules/evidencelink"
	"github.com/myblueton-sw/hybrid_billing/modules/intake"
	"github.com/myblueton-sw/hybrid_billing/modules/sourcefile"
)

const (
	intakeJournalDir  = "intake"
	intakeJournalName = "journal"
	recordRefusal     = "refusal"
)

type intakeRecorder struct {
	journal *appendjournal.Journal
}

func (r intakeRecorder) Record(op intake.Op) error { return r.journal.Append(recordOp, op) }

type journalRefusal struct {
	Workspace string             `json:"workspace"`
	Refusal   sourcefile.Refusal `json:"refusal"`
}

type intakeContents struct {
	ops      []intake.Op
	refusals map[string][]sourcefile.Refusal
	order    []string
}

func readIntakeJournal(entries []appendjournal.Entry) (intakeContents, error) {
	read := intakeContents{refusals: map[string][]sourcefile.Refusal{}}
	for _, entry := range entries {
		var err error
		switch entry.Kind {
		case recordOp:
			var op intake.Op
			err = strictDecode(entry.Body, &op)
			read.ops = append(read.ops, op)
		case recordRefusal:
			var held journalRefusal
			err = strictDecode(entry.Body, &held)
			if err == nil && (held.Workspace == "" || held.Refusal.At.IsZero()) {
				err = errors.New("a refusal without a workspace or time")
			}
			if _, known := read.refusals[held.Workspace]; !known {
				read.order = append(read.order, held.Workspace)
			}
			read.refusals[held.Workspace] = append(read.refusals[held.Workspace], held.Refusal)
		default:
			err = errors.New("an unknown record kind")
		}
		if err != nil {
			return intakeContents{}, fmt.Errorf("%w: intake journal record %d: %v", ErrConfig, entry.Seq, err)
		}
	}
	return read, nil
}

func (s *Server) openIntakeJournal() (bool, error) {
	p := s.chargeProducer
	if p == nil {
		return false, nil
	}
	journal, entries, err := appendjournal.Open(appendjournal.Options{Dir: filepath.Join(s.cfg.Data, intakeJournalDir), Name: intakeJournalName,
		MaxBytes: int64(s.cfg.Access.IntakeJournalMiB) * mib})
	if errors.Is(err, appendjournal.ErrLocked) {
		return false, fmt.Errorf("%w: intake journal: %w", ErrStart, err)
	}
	if err != nil {
		return false, fmt.Errorf("%w: intake journal: %w", ErrConfig, err)
	}
	read, err := readIntakeJournal(entries)
	if err == nil {
		if restoreErr := p.intake.Restore(read.ops, intakeRecorder{journal: journal}); restoreErr != nil {
			err = fmt.Errorf("%w: intake journal: %w", ErrConfig, restoreErr)
		}
	}
	for _, workspace := range read.order {
		if err == nil {
			err = p.files.RestoreRefusals(workspace, read.refusals[workspace])
		}
	}
	if err == nil {
		err = p.files.UseRecorder(func(workspace string, refusal sourcefile.Refusal) error {
			return journal.Append(recordRefusal, journalRefusal{Workspace: workspace, Refusal: refusal})
		})
	}
	if err != nil {
		journal.Close()
		return false, err
	}
	s.intakeJournal = journal
	s.vmShares.add(vmIntakeUse(read.ops), 0)
	if err := s.restoreDemoOriginals(); err != nil {
		return false, err
	}
	return false, p.markUnavailable()
}

func (s *Server) releaseIntakeJournal() {
	if s.intakeJournal != nil {
		s.intakeJournal.Close()
		s.intakeJournal = nil
	}
}

func (p *normalizedCharges) markUnavailable() error {
	for _, stored := range p.intake.StoredArtifacts() {
		p.restored[[2]string{stored.WorkspaceID, stored.ID}] = true
		if p.keeper != nil && p.keeper.holdsSource(stored.WorkspaceID, stored.ID, stored.Bytes, stored.Size) {
			continue
		}
		if err := p.intake.MarkUnavailable(stored.WorkspaceID, stored.ID); err != nil {
			return fmt.Errorf("%w: intake journal: %w", ErrStart, err)
		}
	}
	return nil
}

func (p *preservation) holdsSource(workspace, id, digest string, size int64) bool {
	view, err := p.registry.Artifact(workspace, id)
	if err != nil || view.State != evidence.Registered || view.Spec.Kind != evidence.SourceOriginal || view.Spec.Digest != digest || view.Spec.Size != size {
		return false
	}
	data, err := p.bytesOf(view)
	return err == nil && evidencelink.Digest(data) == digest && int64(len(data)) == size
}

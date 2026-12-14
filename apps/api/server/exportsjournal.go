package server

import (
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"time"

	"github.com/myblueton-sw/hybrid_billing/modules/appendjournal"
	"github.com/myblueton-sw/hybrid_billing/modules/exports"
)

func (s *Server) openExportsJournal() (bool, error) {
	if s.exportFiles != nil {
		return false, fmt.Errorf("%w: exports journal: already open", ErrConfig)
	}
	journal, entries, err := appendjournal.Open(appendjournal.Options{Dir: filepath.Join(s.cfg.Data, exportsJournalDir), Name: exportsJournalName,
		MaxBytes: exportsJournalBytes, DropTorn: true})
	switch {
	case errors.Is(err, appendjournal.ErrLocked):
		return false, fmt.Errorf("%w: exports journal: %w", ErrStart, err)
	case errors.Is(err, appendjournal.ErrFull):
		return false, fmt.Errorf("%w: exports journal: the stored journal exceeds %d bytes", ErrConfig, exportsJournalBytes)
	case err != nil:
		return false, fmt.Errorf("%w: exports journal: %w", ErrConfig, err)
	}
	host, err := newExportsHost(journal, exportsJournalBytes, s.faulty)
	if err != nil {
		journal.Close()
		return false, fmt.Errorf("%w: exports journal: %w", ErrConfig, err)
	}
	if torn := journal.Dropped(); torn > 0 {
		s.log.Warn("exports journal: an unconfirmed torn final line was dropped", "bytes", torn)
	}
	if err := restoreExports(host, entries, s.bootWorkspace); err != nil {
		journal.Close()
		return false, err
	}
	s.exportFiles = host
	return false, nil
}

func (s *Server) releaseExportsJournal() {
	if s.exportFiles != nil {
		s.exportFiles.journal.Close()
		s.exportFiles = nil
	}
}

func restoreExports(host *exportsHost, entries []appendjournal.Entry, admitted string) error {
	for _, entry := range entries {
		fail := func(err error) error {
			return fmt.Errorf("%w: exports journal record %d: %v", ErrConfig, entry.Seq, err)
		}
		if entry.Kind != exportsRecordKind {
			return fail(errors.New("an unknown record kind"))
		}
		var rec exportRecord
		if err := strictDecode(entry.Body, &rec); err != nil {
			return fail(err)
		}
		if err := host.replay(rec, admitted); err != nil {
			return fail(err)
		}
	}
	return nil
}

func (h *exportsHost) replay(rec exportRecord, admitted string) error {
	if rec.V != exportsRecordVersion || rec.Workspace != admitted {
		return errExportsReplay
	}
	at, err := time.Parse(exportsTimeFormat, rec.At)
	if err != nil || at.Before(h.at) {
		return errExportsReplay
	}
	h.at = at
	actor := exports.Actor{ID: rec.Actor, Kind: exports.KindHuman}
	key := [2]string{rec.Workspace, rec.Export}
	switch rec.Op {
	case exportsOpGenerate:
		profile, err := exportsDecimalProfile()
		if err != nil {
			return err
		}
		if rec.Request == nil || rec.Request.ID != rec.Export || h.meta[key] != nil || rec.Generator != exportsGenerator || rec.Schema != exportsSchema ||
			rec.Profile != profile.ID() || rec.ProfileRevision != profile.Revision() || rec.Export != exportIdentity(rec.Document, rec.DocumentDigest, rec.ReviewDigest) ||
			rec.Request.Submission != rec.Document || rec.Request.Approval != rec.ReviewDigest || !exportRecordTotal(rec) {
			return errExportsReplay
		}
		art, err := h.registry.Generate(rec.Workspace, exportRequestOf(*rec.Request), actor)
		if err != nil || art.Data != rec.Data || art.Inputs != rec.Inputs || !slices.Equal(exportFilesOf(art.Files), rec.Files) {
			return errExportsReplay
		}
		h.remember(rec.Workspace, rec, art)
	case exportsOpConfirm:
		if h.meta[key] == nil {
			return errExportsReplay
		}
		art, err := h.registry.ArtifactOf(rec.Workspace, rec.Export)
		if err != nil || art.Confirmed != nil || art.Data != rec.Data {
			return errExportsReplay
		}
		if _, err := h.registry.Confirm(rec.Workspace, rec.Export, actor); err != nil {
			return errExportsReplay
		}
	default:
		return errExportsReplay
	}
	return nil
}

func exportRecordTotal(rec exportRecord) bool {
	values := []string{}
	for _, l := range rec.Request.Lines {
		values = append(values, l.Net, l.Tax)
	}
	sum, ok := exportSum(values)
	want, known := exportTotalCanonical(rec.DocumentTotal)
	return ok && known && sum == want
}

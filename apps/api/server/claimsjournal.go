package server

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"sync"
	"sync/atomic"

	"github.com/myblueton-sw/hybrid_billing/modules/appendjournal"
	"github.com/myblueton-sw/hybrid_billing/modules/claims"
)

const (
	claimsJournalDir     = "claims"
	claimsJournalName    = "journal"
	recordClaimsSettings = "settings"
	recordClaimsCommand  = "command"
)

var (
	errClaimsTooLarge      = errors.New("the claims record exceeds its maximum encoded size")
	errClaimsReserve       = errors.New("the claims record would enter the journal byte reserve")
	errClaimsUnattributed  = errors.New("a claims write without its command actor and workspace")
	errClaimsJournalFailed = errors.New("the claims journal failed")
)

var claimsOpKinds = map[string]bool{claims.OpEligibility: true, claims.OpEligibilityApproval: true, claims.OpEligibilityWithdrawal: true, claims.OpBatch: true, claims.OpHold: true, claims.OpConfirm: true,
	claims.OpConfirmPinned: true, claims.OpRelease: true, claims.OpReversal: true, claims.OpReversalApproval: true, claims.OpReversalCancel: true, claims.OpExternal: true,
	claims.OpExternalApproval: true, claims.OpConflict: true, claims.OpConflictResolve: true, claims.OpConflictApproval: true, claims.OpDismissal: true, claims.OpDismissalApproval: true}

var claimsReserveKinds = map[string]bool{claims.OpRelease: true, claims.OpReversalCancel: true}

type claimsStoredEntry struct {
	Actor  string          `json:"actor"`
	Reason string          `json:"reason,omitzero"`
	Op     json.RawMessage `json:"op"`
}

type claimsHost struct {
	mu        sync.Mutex
	registry  *claims.Registry
	journal   *appendjournal.Journal
	bound     int64
	reserve   int64
	actor     string
	workspace string
	reason    string
	failed    atomic.Bool
	fault     func(string) bool
}

func encodeClaimsEntry(actor, reason string, op claims.Op) ([]byte, error) {
	inner, err := json.Marshal(op)
	if err != nil {
		return nil, err
	}
	return json.Marshal(claimsStoredEntry{Actor: actor, Reason: reason, Op: inner})
}

func (h *claimsHost) Record(op claims.Op) error {
	switch {
	case h.failed.Load():
		return errClaimsJournalFailed
	case h.actor == "" || h.actor != op.Actor || h.workspace != op.Workspace:
		return fmt.Errorf("%w: %w", claims.ErrNotRecorded, errClaimsUnattributed)
	}
	data, err := encodeClaimsEntry(op.Actor, h.reason, op)
	if err != nil {
		return fmt.Errorf("%w: %w", claims.ErrNotRecorded, err)
	}
	if len(data) > claimsRecordMax {
		return fmt.Errorf("%w: %w", claims.ErrNotRecorded, errClaimsTooLarge)
	}
	limit := h.bound - h.reserve
	if claimsReserveKinds[op.Kind] {
		limit = h.bound
	}
	if h.journal.Size()+int64(len(data))+claimsLineOverhead > limit {
		return fmt.Errorf("%w: %w", claims.ErrNotRecorded, errClaimsReserve)
	}
	if err := h.journal.AppendPlain(recordClaimsCommand, data); err != nil {
		h.failed.Store(true)
		return err
	}
	if h.fault != nil && h.fault("claims-append") {
		h.failed.Store(true)
		return errClaimsJournalFailed
	}
	return nil
}

func (s *Server) claimsUsable() bool {
	h := s.claims
	return h != nil && !h.failed.Load() && !h.registry.Failed()
}

type claimsRead struct {
	ops      []claims.Op
	settings []claimsJournalSettings
}

func decodeClaimsCommand(entry appendjournal.Entry) (claims.Op, error) {
	var stored claimsStoredEntry
	if err := strictDecode(entry.Body, &stored); err != nil {
		return claims.Op{}, err
	}
	op, err := claims.DecodeOp(stored.Op)
	if err != nil {
		return claims.Op{}, errors.New("an operation that does not decode strictly")
	}
	canonical, err := json.Marshal(op)
	switch {
	case err != nil || !bytes.Equal(canonical, stored.Op):
		return claims.Op{}, errors.New("an operation that is not in its canonical form")
	case !claimsOpKinds[op.Kind]:
		return claims.Op{}, errors.New("an unknown operation kind")
	case stored.Actor == "" || stored.Actor != op.Actor:
		return claims.Op{}, errors.New("a command whose actor differs from its operation")
	}
	return op, nil
}

func readClaimsJournal(entries []appendjournal.Entry) (claimsRead, error) {
	read := claimsRead{}
	fail := func(seq uint64, err error) (claimsRead, error) {
		return claimsRead{}, fmt.Errorf("%w: claims journal record %d: %v", ErrConfig, seq, err)
	}
	for index, entry := range entries {
		switch {
		case entry.Kind == recordClaimsSettings:
			var settings claimsJournalSettings
			if err := strictDecode(entry.Body, &settings); err != nil {
				return fail(entry.Seq, err)
			}
			read.settings = append(read.settings, settings)
			continue
		case index == 0:
			return fail(entry.Seq, errors.New("the first record is not the settings record"))
		case entry.Kind != recordClaimsCommand:
			return fail(entry.Seq, errors.New("an unknown record kind"))
		}
		op, err := decodeClaimsCommand(entry)
		if err != nil {
			return fail(entry.Seq, err)
		}
		read.ops = append(read.ops, op)
	}
	return read, nil
}

func (s *Server) openClaimsJournal() (bool, error) {
	if s.claims != nil {
		return false, fmt.Errorf("%w: claims journal: already open", ErrConfig)
	}
	access := s.cfg.Access
	profile, err := claimsDecimalProfile()
	if err != nil {
		return false, fmt.Errorf("%w: claims journal: %w", ErrConfig, err)
	}
	registry, err := claims.NewRegistry(profile, access.claimsLimits(), s.clock)
	if err != nil {
		return false, fmt.Errorf("%w: claims journal: %w", ErrConfig, err)
	}
	journal, entries, err := appendjournal.Open(appendjournal.Options{Dir: filepath.Join(s.cfg.Data, claimsJournalDir), Name: claimsJournalName,
		MaxBytes: int64(access.ClaimsJournalMiB) * mib, DropTorn: true})
	switch {
	case errors.Is(err, appendjournal.ErrLocked):
		return false, fmt.Errorf("%w: claims journal: %w", ErrStart, err)
	case errors.Is(err, appendjournal.ErrFull):
		return false, fmt.Errorf("%w: claims journal: the stored journal exceeds claims_journal_mib", ErrConfig)
	case err != nil:
		return false, fmt.Errorf("%w: claims journal: %w", ErrConfig, err)
	}
	host := &claimsHost{registry: registry, journal: journal, bound: int64(access.ClaimsJournalMiB) * mib, reserve: access.claimsReserveBytes(), fault: s.faulty}
	if torn := journal.Dropped(); torn > 0 {
		s.log.Warn("claims journal: an unconfirmed torn final line was dropped", "bytes", torn)
	}
	if err := s.restoreClaims(host, entries, access); err != nil {
		journal.Close()
		return false, err
	}
	s.claims = host
	return false, nil
}

func (s *Server) restoreClaims(host *claimsHost, entries []appendjournal.Entry, access AccessSettings) error {
	read, err := readClaimsJournal(entries)
	if err != nil {
		return err
	}
	current := access.claimsJournalSettings()
	for _, stored := range read.settings {
		if stored.Profile != current.Profile {
			return fmt.Errorf("%w: claims journal: it was written under the decimal profile %s, not %s; a profile change needs a versioned migration", ErrConfig, stored.Profile, current.Profile)
		}
	}
	if err := host.registry.Restore(read.ops, host); err != nil {
		return fmt.Errorf("%w: claims journal: %w; lowering a limit below what is stored refuses start", ErrConfig, err)
	}
	if n := len(read.settings); n == 0 || read.settings[n-1] != current {
		if n >= claimsSettingsLimit {
			return fmt.Errorf("%w: claims journal: it holds %d settings records, the most the capacity check allows for", ErrConfig, n)
		}
		if err := host.journal.Append(recordClaimsSettings, current); err != nil {
			return fmt.Errorf("%w: claims journal: %w", ErrConfig, err)
		}
	}
	return nil
}

func (s *Server) releaseClaimsJournal() {
	if s.claims != nil {
		s.claims.journal.Close()
		s.claims = nil
	}
}

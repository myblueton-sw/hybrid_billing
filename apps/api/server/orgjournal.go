package server

import (
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"strconv"

	"github.com/myblueton-sw/hybrid_billing/modules/appendjournal"
	"github.com/myblueton-sw/hybrid_billing/modules/commands"
	"github.com/myblueton-sw/hybrid_billing/modules/organizations"
	"github.com/myblueton-sw/hybrid_billing/modules/relationships"
)

const (
	orgJournalDir   = "organizations"
	orgJournalName  = "journal"
	orgJournalBytes = 64 * mib
	orgFormatKind   = "format"
	orgFormat       = "organizations/1"
	orgLineFrame    = 512
)

type orgJournal struct {
	journal *appendjournal.Journal
	failed  bool
	bound   int
}

type orgFormatRecord struct {
	Format string `json:"format"`
}

type orgPartyRecord struct {
	ID     string `json:"id"`
	Kind   string `json:"kind"`
	Parent string `json:"parent,omitzero"`
	Name   string `json:"name"`
}

type orgProfileRecord struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Path      string `json:"path"`
	Issuer    string `json:"issuer"`
	Buyer     string `json:"buyer"`
	Payer     string `json:"payer,omitzero"`
	Recipient string `json:"recipient,omitzero"`
	Currency  string `json:"currency"`
}

type orgSpanRecord struct {
	Target string `json:"target"`
	From   string `json:"from"`
	Until  string `json:"until,omitzero"`
}

type orgTimelineRecord struct {
	Kind    string          `json:"kind"`
	Member  string          `json:"member"`
	Entries []orgSpanRecord `json:"entries"`
}

type orgPlanRecord struct {
	Base      uint64              `json:"base"`
	Digest    string              `json:"digest"`
	Timelines []orgTimelineRecord `json:"timelines"`
}

type orgEntry struct {
	Workspace string            `json:"workspace"`
	Actor     string            `json:"actor"`
	Reason    string            `json:"reason"`
	Party     *orgPartyRecord   `json:"party,omitzero"`
	Profile   *orgProfileRecord `json:"profile,omitzero"`
	Plan      *orgPlanRecord    `json:"plan,omitzero"`
}

func dayRecord(d relationships.Day) string { return d.String() }

func recordDay(text string) (relationships.Day, bool) {
	n, err := strconv.Atoi(text)
	if err != nil || len(text) != 8 {
		return relationships.Day{}, false
	}
	d, err := relationships.NewDay(n/10000, n/100%100, n%100)
	return d, err == nil
}

func timelineRecords(timelines []relationships.Timeline) []orgTimelineRecord {
	out := make([]orgTimelineRecord, 0, len(timelines))
	for _, line := range timelines {
		made := orgTimelineRecord{Kind: string(line.Kind), Member: line.Member, Entries: []orgSpanRecord{}}
		for _, entry := range line.Entries {
			span := orgSpanRecord{Target: entry.Target, From: dayRecord(entry.Interval.Start())}
			if end, bounded := entry.Interval.End(); bounded {
				span.Until = dayRecord(end)
			}
			made.Entries = append(made.Entries, span)
		}
		out = append(out, made)
	}
	return out
}

func recordTimelines(records []orgTimelineRecord) ([]relationships.Timeline, error) {
	out := make([]relationships.Timeline, 0, len(records))
	for _, line := range records {
		made := relationships.Timeline{Kind: relationships.Kind(line.Kind), Member: line.Member}
		for _, span := range line.Entries {
			from, ok := recordDay(span.From)
			if !ok {
				return nil, errors.New("a plan entry has no valid start")
			}
			interval := relationships.From(from)
			if span.Until != "" {
				until, ok := recordDay(span.Until)
				if !ok {
					return nil, errors.New("a plan entry has no valid end")
				}
				interval = relationships.Between(from, until)
			}
			made.Entries = append(made.Entries, relationships.Entry{Target: span.Target, Interval: interval})
		}
		out = append(out, made)
	}
	return out, nil
}

func (s *Server) openOrgJournal() (bool, error) {
	if s.orgLabels == nil {
		s.orgLabels = map[string]string{}
	}
	journal, entries, err := appendjournal.Open(appendjournal.Options{Dir: filepath.Join(s.cfg.Data, orgJournalDir), Name: orgJournalName, MaxBytes: orgJournalBytes})
	if errors.Is(err, appendjournal.ErrLocked) {
		return false, fmt.Errorf("%w: organizations journal: %w", ErrStart, err)
	}
	if err != nil {
		return false, fmt.Errorf("%w: organizations journal: %w", ErrConfig, err)
	}
	if len(entries) == 0 {
		err = journal.Append(orgFormatKind, orgFormatRecord{Format: orgFormat})
	} else {
		var format orgFormatRecord
		if entries[0].Kind != orgFormatKind || strictDecode(entries[0].Body, &format) != nil || format.Format != orgFormat {
			err = errors.New("record 1 is not a known format")
		}
	}
	for _, entry := range entries[min(1, len(entries)):] {
		if err != nil {
			break
		}
		var record orgEntry
		if entry.Kind != recordOp {
			err = fmt.Errorf("record %d: an unknown record kind", entry.Seq)
		} else if err = strictDecode(entry.Body, &record); err == nil {
			err = s.replayOrg(entry.Seq, record)
		}
		if err != nil {
			err = fmt.Errorf("record %d: %w", entry.Seq, err)
		}
	}
	if err != nil {
		journal.Close()
		return false, fmt.Errorf("%w: organizations journal: %v", ErrConfig, err)
	}
	s.orgBook = &orgJournal{journal: journal, bound: appendjournal.MaxLine - orgLineFrame}
	return false, nil
}

func (s *Server) replayOrg(seq uint64, record orgEntry) error {
	ws := record.Workspace
	if ws != s.bootWorkspace || record.Actor == "" || record.Reason == "" {
		return errors.New("a record names another workspace or no actor or reason")
	}
	switch {
	case record.Party != nil && record.Profile == nil && record.Plan == nil:
		p := record.Party
		if _, err := s.orgs.PutParty(p.party(ws), 0); err != nil {
			return err
		}
		s.orgLabels[planKey(ws, p.ID)] = p.Name
	case record.Profile != nil && record.Party == nil && record.Plan == nil:
		if _, err := s.orgs.PutBillingProfile(record.Profile.profile(ws), 0); err != nil {
			return err
		}
		s.orgLabels[planKey(ws, record.Profile.ID)] = record.Profile.Name
	case record.Plan != nil && record.Party == nil && record.Profile == nil:
		return s.replayPlan(seq, ws, *record.Plan)
	default:
		return errors.New("a record holds no single change")
	}
	return nil
}

func (s *Server) replayPlan(seq uint64, ws string, plan orgPlanRecord) error {
	timelines, err := recordTimelines(plan.Timelines)
	if err != nil {
		return err
	}
	id := "journal-" + strconv.FormatUint(seq, 10)
	if err := s.rels.Draft(ws, id, plan.Base); err != nil {
		return err
	}
	size := max(s.relLimits.TimelinesPerChunk, 1)
	chunks := 0
	for start := 0; start < len(timelines); start += size {
		if err := s.rels.AddChunk(ws, id, chunks, timelines[start:min(len(timelines), start+size)]); err != nil {
			return err
		}
		chunks++
	}
	preview, err := s.rels.Seal(ws, id, chunks)
	if err != nil {
		return err
	}
	if hex.EncodeToString(preview.Digest[:]) != plan.Digest {
		return errors.New("the replayed plan differs from the recorded digest")
	}
	_, err = s.rels.Activate(ws, id, preview.Digest, plan.Base)
	return err
}

func (p *orgPartyRecord) party(ws string) organizations.Party {
	return organizations.Party{ID: p.ID, WorkspaceID: ws, Kind: organizations.PartyKind(p.Kind), ParentID: p.Parent, State: organizations.Active}
}

func (p *orgProfileRecord) profile(ws string) organizations.BillingProfile {
	return organizations.BillingProfile{ID: p.ID, WorkspaceID: ws, IssuerID: p.Issuer, BuyerID: p.Buyer, PayerID: p.Payer, RecipientID: p.Recipient,
		Path: organizations.IssuancePath(p.Path), Currency: p.Currency, State: organizations.Active}
}

func (s *Server) orgWritable() error {
	if s.orgBook == nil || s.orgBook.failed {
		return refuse(commands.DependencyUnavailable)
	}
	return nil
}

func (s *Server) recordOrg(entry orgEntry, oversize commands.Code) error {
	if err := s.orgWritable(); err != nil {
		return err
	}
	encoded, err := json.Marshal(entry)
	if err != nil || len(encoded) > s.orgBook.bound {
		return refuse(oversize)
	}
	if s.faulty("organizations-journal") {
		err = appendjournal.ErrClosed
	} else {
		err = s.orgBook.journal.Append(recordOp, json.RawMessage(encoded))
	}
	switch {
	case err == nil:
		return nil
	case errors.Is(err, appendjournal.ErrInvalid):
		return refuse(oversize)
	case errors.Is(err, appendjournal.ErrFull):
		s.log.Error("organizations_journal_full", "workspace", entry.Workspace)
		return refuse(commands.DependencyUnavailable)
	}
	s.orgBook.failed = true
	s.log.Error("organizations_journal_failed", "workspace", entry.Workspace)
	return refuse(commands.DependencyUnavailable)
}

func (s *Server) orgApplyFailed(ws string) error {
	s.orgBook.failed = true
	s.log.Error("organizations_apply_failed", "workspace", ws)
	return refuse(commands.DependencyUnavailable)
}

func (s *Server) releaseOrgJournal() {
	if s.orgBook != nil {
		s.orgBook.journal.Close()
		s.orgBook = nil
	}
}

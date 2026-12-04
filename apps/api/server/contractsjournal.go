package server

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"

	"github.com/myblueton-sw/hybrid_billing/modules/appendjournal"
	"github.com/myblueton-sw/hybrid_billing/modules/contracts"
	"github.com/myblueton-sw/hybrid_billing/modules/organizations"
)

const (
	contractJournalDir     = "contracts"
	contractJournalName    = "journal"
	recordContractSettings = "settings"
	recordContractCommand  = "command"
	contractLineOverhead   = 256
	contractBatchBase      = 1 << 10
	contractBatchPerEvent  = 512
	contractVoidMaximum    = 2 << 10
	contractSmallMaximum   = 2 << 10
	contractEvidenceMax    = 4 << 10
	contractStartMaximum   = 4 << 10
	contractTermsMaximum   = 24 << 10
	contractModuleFloor    = 4 << 10
	contractFixedBytes     = 1 << 20
	contractSettingsMax    = 512
	contractSettingsLimit  = 1024
)

var (
	errContractTooLarge      = errors.New("the contract record exceeds its maximum encoded size")
	errContractReserve       = errors.New("the contract record would enter the journal byte reserve")
	errContractUnattributed  = errors.New("a contract write without an actor and reason")
	errContractJournalFailed = errors.New("the contracts journal failed")
)

type contractJournalSettings struct {
	Workspaces        int `json:"workspaces"`
	Contracts         int `json:"contracts"`
	Writes            int `json:"writes"`
	Reserve           int `json:"reserve"`
	Batch             int `json:"batch"`
	Proposals         int `json:"proposals"`
	JournalMiB        int `json:"journal_mib"`
	JournalReserveMiB int `json:"journal_reserve_mib"`
}

type contractRecord struct {
	Name    string `json:"name"`
	Profile string `json:"profile"`
}

type componentRecord struct {
	ID             string `json:"id"`
	Kind           string `json:"kind"`
	Responsible    string `json:"responsible,omitzero"`
	SellerBillable bool   `json:"seller_billable,omitzero"`
}

type revisionRecord struct {
	Contract    string            `json:"contract"`
	Revision    uint64            `json:"revision"`
	Workspace   string            `json:"workspace"`
	ProviderRef string            `json:"provider_ref"`
	Customer    string            `json:"customer"`
	Seller      string            `json:"seller,omitzero"`
	Path        string            `json:"path"`
	Components  []componentRecord `json:"components"`
}

type contractEntry struct {
	Actor     string           `json:"actor"`
	Reason    string           `json:"reason"`
	Op        *contracts.Op    `json:"op,omitzero"`
	Contract  *contractRecord  `json:"contract,omitzero"`
	Revisions []revisionRecord `json:"revisions,omitzero"`
	Proposal  *proposalRecord  `json:"proposal,omitzero"`
}

type contractJournal struct {
	journal *appendjournal.Journal
	bound   int64
	reserve int64
	batch   int
	next    *contractEntry
	failed  bool
}

func (s AccessSettings) contractJournalSettings() contractJournalSettings {
	return contractJournalSettings{Workspaces: s.ContractWorkspaces, Contracts: s.ContractContracts, Writes: s.ContractWrites, Reserve: s.ContractReserve,
		Batch: s.ContractBatch, Proposals: s.ContractProposals, JournalMiB: s.ContractJournalMiB,
		JournalReserveMiB: s.ContractJournalReserveMiB}
}

func contractBatchMaximum(batch int) int64 {
	return contractBatchBase + int64(batch)*contractBatchPerEvent
}

func contractModuleRecord(batch int) int64 {
	return max(contractBatchMaximum(batch), contractModuleFloor) + contractLineOverhead
}

func (s AccessSettings) contractError() string {
	contracts := int64(s.ContractWorkspaces) * int64(s.ContractContracts)
	module := contractModuleRecord(s.ContractBatch)
	proposal := int64(contractTermsMaximum + contractLineOverhead)
	reserve := int64(s.ContractJournalReserveMiB) * mib
	switch {
	case reserve < contracts*int64(s.ContractReserve)*module:
		return "contract_journal_reserve_mib"
	case contracts*(int64(s.ContractWrites+s.ContractReserve)*module+int64(s.ContractProposals)*proposal)+contractFixedBytes+reserve > int64(s.ContractJournalMiB)*mib:
		return "contract_journal_mib"
	}
	return ""
}

func revisionRecordOf(revision organizations.ContractRevision) revisionRecord {
	record := revisionRecord{Contract: revision.ContractID, Revision: revision.Revision, Workspace: revision.WorkspaceID, ProviderRef: revision.ProviderRef,
		Customer: revision.CustomerID, Seller: revision.SellerID, Path: string(revision.Path), Components: []componentRecord{}}
	for _, c := range revision.Components {
		record.Components = append(record.Components, componentRecord{ID: c.ID, Kind: string(c.Kind), Responsible: c.ProviderPaymentResponsibleID, SellerBillable: c.SellerBillable})
	}
	return record
}

func (r revisionRecord) revision() organizations.ContractRevision {
	revision := organizations.ContractRevision{ContractID: r.Contract, Revision: r.Revision, WorkspaceID: r.Workspace, ProviderRef: r.ProviderRef,
		CustomerID: r.Customer, SellerID: r.Seller, Path: organizations.TransactionPath(r.Path)}
	for _, c := range r.Components {
		revision.Components = append(revision.Components, organizations.Component{ID: c.ID, Kind: organizations.ComponentKind(c.Kind),
			ProviderPaymentResponsibleID: c.Responsible, SellerBillable: c.SellerBillable})
	}
	return revision
}

func (j *contractJournal) maximum(entry contractEntry) int {
	switch {
	case len(entry.Revisions) > 0, entry.Proposal != nil && entry.Proposal.Terms != nil:
		return contractTermsMaximum
	case entry.Contract != nil, entry.Proposal != nil && (entry.Proposal.contents() > 0 || entry.Op != nil):
		return contractStartMaximum
	case entry.Op == nil:
		return contractSmallMaximum
	}
	switch entry.Op.Record.Kind {
	case contracts.WriteBatch:
		return int(contractBatchMaximum(j.batch))
	case contracts.WriteVoid:
		return contractVoidMaximum
	case contracts.WriteEvidence:
		return contractEvidenceMax
	}
	return contractSmallMaximum
}

func reservable(entry contractEntry) bool {
	if entry.Op == nil || entry.Contract != nil || len(entry.Revisions) > 0 || entry.Proposal != nil {
		return false
	}
	record := entry.Op.Record
	switch record.Kind {
	case contracts.WriteVoid, contracts.WriteReopen:
		return true
	case contracts.WriteEvidence:
		return record.Evidence.Kind == contracts.Missing
	case contracts.WriteBatch:
		if len(record.Withdrawals) > 0 || len(record.Events) == 0 {
			return false
		}
		for _, event := range record.Events {
			if event.Kind != contracts.End && event.Kind != contracts.Suspend {
				return false
			}
		}
		return true
	}
	return false
}

func (j *contractJournal) Record(op contracts.Op) error {
	switch {
	case j.failed:
		return errContractJournalFailed
	case j.next == nil:
		return errContractUnattributed
	}
	entry := *j.next
	entry.Op = &op
	return j.append(entry)
}

func encodeContractEntry(entry contractEntry) ([]byte, error) {
	var buffer bytes.Buffer
	encoder := json.NewEncoder(&buffer)
	encoder.SetEscapeHTML(false)
	if err := encoder.Encode(entry); err != nil {
		return nil, err
	}
	return bytes.TrimSuffix(buffer.Bytes(), []byte("\n")), nil
}

func (j *contractJournal) append(entry contractEntry) error {
	encoded, err := encodeContractEntry(entry)
	if err != nil {
		return err
	}
	if len(encoded) > j.maximum(entry) {
		return fmt.Errorf("%w: %w", contracts.ErrNotRecorded, errContractTooLarge)
	}
	if !reservable(entry) && j.journal.Size()+int64(len(encoded))+contractLineOverhead > j.bound-j.reserve {
		return fmt.Errorf("%w: %w", contracts.ErrNotRecorded, errContractReserve)
	}
	return j.journal.AppendPlain(recordContractCommand, encoded)
}

func (s *Server) contractsUnavailable() bool {
	return s.lifecycles == nil || s.lifecycles.Failed() || s.contractLog != nil && s.contractLog.failed
}

func (s *Server) failContracts() {
	if s.contractLog != nil {
		s.contractLog.failed = true
	}
}

func (s *Server) checkContractEntry(entry contractEntry, workspace, id string) error {
	revisions := []organizations.ContractRevision{}
	for _, record := range entry.Revisions {
		if record.Workspace != workspace || record.Contract != id {
			return fmt.Errorf("a revision of %s in a write of %s", record.Contract, id)
		}
		revisions = append(revisions, record.revision())
	}
	if err := s.orgs.CheckContractRevisions(revisions...); err != nil {
		return fmt.Errorf("the revisions of %s do not apply: %w", id, err)
	}
	if entry.Contract != nil {
		if _, _, err := s.orgs.BillingProfile(workspace, entry.Contract.Profile); err != nil {
			return fmt.Errorf("the billing profile %s of %s does not exist: %w", entry.Contract.Profile, id, err)
		}
	}
	return nil
}

func (s *Server) contractWrite(workspace, id, write string, entry contractEntry, call func() error) error {
	if err := s.checkContractEntry(entry, workspace, id); err != nil {
		return err
	}
	if s.contractLog != nil {
		s.contractLog.next = &entry
		defer func() { s.contractLog.next = nil }()
	}
	if err := call(); err != nil {
		return err
	}
	if err := s.applyContractEntry(entry, workspace, id, write); err != nil {
		s.failContracts()
		return fmt.Errorf("%w: %w", contracts.ErrJournal, err)
	}
	return nil
}

func (s *Server) contractAppend(entry contractEntry, workspace, id string) error {
	if err := s.checkContractEntry(entry, workspace, id); err != nil {
		return fmt.Errorf("%w: %w", contracts.ErrState, err)
	}
	if s.faulty("contract-append") {
		s.failContracts()
		return contracts.ErrJournal
	}
	if s.contractLog != nil {
		if s.contractLog.failed {
			return contracts.ErrJournal
		}
		if err := s.contractLog.append(entry); err != nil {
			if errors.Is(err, contracts.ErrNotRecorded) {
				return err
			}
			s.failContracts()
			return fmt.Errorf("%w: %w", contracts.ErrJournal, err)
		}
	}
	if err := s.applyContractEntry(entry, workspace, id, ""); err != nil || s.faulty("contract-apply") {
		s.failContracts()
		return fmt.Errorf("%w: %v", contracts.ErrJournal, err)
	}
	return nil
}

func (s *Server) applyContractEntry(entry contractEntry, workspace, id, write string) error {
	for _, record := range entry.Revisions {
		if err := s.orgs.AppendContractRevision(record.revision()); err != nil {
			return fmt.Errorf("revision %d of %s does not apply: %w", record.Revision, record.Contract, err)
		}
	}
	if entry.Contract != nil {
		if _, _, err := s.orgs.BillingProfile(workspace, entry.Contract.Profile); err != nil {
			return fmt.Errorf("the billing profile %s of %s does not exist: %w", entry.Contract.Profile, id, err)
		}
		cycle := contracts.Monthly
		if entry.Op != nil && entry.Op.Record.Policy != nil {
			cycle = entry.Op.Record.Policy.Cycle
		}
		s.contracts.byKey[planKey(workspace, id)] = &contractMeta{workspace: workspace, id: id, name: entry.Contract.Name,
			profile: entry.Contract.Profile, timezone: "UTC", cycle: string(cycle)}
	}
	if write != "" {
		s.contracts.note(workspace, id, write, entry.Actor, entry.Reason)
	}
	if entry.Proposal != nil {
		s.contracts.decide(entry.Actor, *entry.Proposal)
	}
	return nil
}

type contractReplay struct {
	ops       []contracts.Op
	settings  *contractJournalSettings
	commands  int
	settingsN int
}

func (s *Server) replayContractEntries(entries []appendjournal.Entry) (contractReplay, error) {
	read := contractReplay{}
	seeding := true
	for _, entry := range entries {
		var err error
		switch {
		case entry.Kind == recordContractSettings:
			var settings contractJournalSettings
			err = strictDecode(entry.Body, &settings)
			read.settings = &settings
			read.settingsN++
		case entry.Kind != recordContractCommand:
			err = errors.New("an unknown record kind")
		case read.settings == nil:
			err = errors.New("a command before the settings record")
		default:
			var command contractEntry
			err = strictDecode(entry.Body, &command)
			if err == nil {
				err = s.replayContractEntry(command, seeding)
			}
			seeding = seeding && command.Actor == contractSeedActor
			if err == nil && command.Op != nil {
				read.ops = append(read.ops, *command.Op)
			}
			read.commands++
		}
		if err != nil {
			return contractReplay{}, fmt.Errorf("%w: contracts journal record %d: %v", ErrConfig, entry.Seq, err)
		}
	}
	return read, nil
}

func (s *Server) replayContractEntry(entry contractEntry, seeding bool) error {
	op := entry.Op
	switch {
	case entry.Actor == "":
		return errors.New("a command without an actor")
	case entry.Contract != nil && (op == nil || op.Record.Sequence != 1):
		return errors.New("contract metadata outside the contract's first write")
	case op != nil && op.Record.Sequence == 1 && entry.Contract == nil:
		return fmt.Errorf("the first write of %s carries no metadata", op.Contract)
	case op != nil && op.Record.Sequence > 1 && s.contracts.get(op.Workspace, op.Contract) == nil:
		return fmt.Errorf("a write of %s before its first write", op.Contract)
	case op != nil && entry.Proposal != nil && !entry.Proposal.amendsLifecycle():
		return fmt.Errorf("a proposal decision in a lifecycle write of %s", op.Contract)
	case op == nil && entry.Proposal == nil:
		return errors.New("a command without a lifecycle write or a proposal decision")
	}
	if entry.Actor == contractSeedActor && (!seeding || entry.Reason != contractSeedReason || entry.Proposal != nil) {
		return errors.New("a seed write outside the seed batch")
	}
	if entry.Proposal != nil {
		return s.replayProposal(entry)
	}
	if err := proposalLessReplays(entry); err != nil {
		return err
	}
	for _, revision := range entry.Revisions {
		if revision.Workspace != op.Workspace || revision.Contract != op.Contract {
			return fmt.Errorf("a revision of %s in a write of %s", revision.Contract, op.Contract)
		}
	}
	return s.applyContractEntry(entry, op.Workspace, op.Contract, op.Record.Write)
}

func proposalLessReplays(entry contractEntry) error {
	record := entry.Op.Record
	if entry.Actor == contractSeedActor {
		if record.Kind == contracts.WriteEvidence || record.Kind == contracts.WriteSettle || record.Kind == contracts.WriteBatch && record.Sequence == 1 {
			return nil
		}
		return fmt.Errorf("a %s write of %s at %d that the seed batch never writes", record.Kind, entry.Op.Contract, record.Sequence)
	}
	switch {
	case record.Kind == contracts.WriteSettle:
		return fmt.Errorf("a settlement of %s by %s without an approved proposal", entry.Op.Contract, entry.Actor)
	case record.Kind == contracts.WritePolicy:
		return fmt.Errorf("a policy version of %s by %s without an approved proposal", entry.Op.Contract, entry.Actor)
	case record.Sequence == 1:
		return fmt.Errorf("a start of %s by %s without an approved proposal", entry.Op.Contract, entry.Actor)
	case changes(record):
		return fmt.Errorf("a terms change of %s by %s without an approved proposal", entry.Op.Contract, entry.Actor)
	}
	return nil
}

func changes(record contracts.Record) bool {
	for _, event := range record.Events {
		if event.Kind == contracts.Change {
			return true
		}
	}
	return false
}

func contractLimitSetting(limit string) string {
	switch limit {
	case contracts.LimitWorkspaces:
		return "contract_workspaces"
	case contracts.LimitContracts:
		return "contract_contracts"
	case contracts.LimitWrites:
		return "contract_writes and contract_reserve"
	}
	return "contract_batch"
}

func (s *Server) openContractJournal(seed bool) error {
	access := s.cfg.Access
	journal, entries, err := appendjournal.Open(appendjournal.Options{Dir: filepath.Join(s.cfg.Data, contractJournalDir), Name: contractJournalName,
		MaxBytes: int64(access.ContractJournalMiB) * mib})
	switch {
	case errors.Is(err, appendjournal.ErrLocked):
		return fmt.Errorf("%w: contracts journal: %w", ErrStart, err)
	case errors.Is(err, appendjournal.ErrFull):
		return fmt.Errorf("%w: contracts journal: the stored journal exceeds contract_journal_mib", ErrConfig)
	case err != nil:
		return fmt.Errorf("%w: contracts journal: %w", ErrConfig, err)
	}
	log := &contractJournal{journal: journal, bound: int64(access.ContractJournalMiB) * mib, reserve: int64(access.ContractJournalReserveMiB) * mib,
		batch: access.ContractBatch}
	s.contractLog = log
	if err := s.restoreContracts(log, entries, seed); err != nil {
		journal.Close()
		s.contractLog, s.contracts = nil, newContractStore()
		return err
	}
	return nil
}

func (s *Server) restoreContracts(log *contractJournal, entries []appendjournal.Entry, seed bool) error {
	if len(entries) > 0 && entries[0].Kind != recordContractSettings {
		return fmt.Errorf("%w: contracts journal: the first record is not the settings record", ErrConfig)
	}
	read, err := s.replayContractEntries(entries)
	if err != nil {
		return err
	}
	if err := s.lifecycles.Restore(read.ops, log); err != nil {
		var over *contracts.LimitError
		if errors.As(err, &over) {
			return fmt.Errorf("%w: contracts journal: %s holds more than the setting allows; lowering a limit below what is stored refuses start: %s", ErrConfig, over.Detail,
				contractLimitSetting(over.Limit))
		}
		return fmt.Errorf("%w: contracts journal: %w", ErrConfig, err)
	}
	if setting, detail := s.contracts.over(s.cfg.Access); setting != "" {
		return fmt.Errorf("%w: contracts journal: %s holds more than the setting allows; lowering a limit below what is stored refuses start: %s", ErrConfig, detail, setting)
	}
	current := s.cfg.Access.contractJournalSettings()
	if read.settings == nil || *read.settings != current {
		if read.settingsN >= contractSettingsLimit {
			return fmt.Errorf("%w: contracts journal: it holds %d settings records, the most the capacity check allows for", ErrConfig, read.settingsN)
		}
		if err := log.journal.Append(recordContractSettings, current); err != nil {
			return fmt.Errorf("%w: contracts journal: %w", ErrConfig, err)
		}
	}
	if seed && read.commands == 0 {
		return s.seedContracts()
	}
	return nil
}

func (s *Server) releaseContractJournal() {
	if s.contractLog != nil {
		s.contractLog.journal.Close()
		s.contractLog = nil
	}
}

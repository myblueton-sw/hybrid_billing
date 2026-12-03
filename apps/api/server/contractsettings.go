package server

import "github.com/myblueton-sw/hybrid_billing/modules/contracts"

var contractSettings = []AccessSetting{
	{"contract_workspaces", "contract-workspaces", "workspaces", 1, 1, 4096, func(s *AccessSettings) *int { return &s.ContractWorkspaces }},
	{"contract_contracts", "contract-contracts", "contracts per workspace", 200, 1, 100000, func(s *AccessSettings) *int { return &s.ContractContracts }},
	{"contract_writes", "contract-writes", "writes per contract", 200, 10, 100000, func(s *AccessSettings) *int { return &s.ContractWrites }},
	{"contract_reserve", "contract-reserve", "stopping writes per contract", 20, 1, 1000, func(s *AccessSettings) *int { return &s.ContractReserve }},
	{"contract_batch", "contract-batch", "events per write", 8, 1, 64, func(s *AccessSettings) *int { return &s.ContractBatch }},
	{"contract_revisions", "contract-revisions", "term revisions per contract", 20, 1, 1000, func(s *AccessSettings) *int { return &s.ContractRevisions }},
	{"contract_proposals", "contract-proposals", "proposals per contract", 20, 1, 1000, func(s *AccessSettings) *int { return &s.ContractProposals }},
	{"contract_journal_mib", "contract-journal-mib", "MiB", 512, 1, 4096, func(s *AccessSettings) *int { return &s.ContractJournalMiB }},
	{"contract_journal_reserve_mib", "contract-journal-reserve-mib", "MiB", 24, 1, 1024, func(s *AccessSettings) *int { return &s.ContractJournalReserveMiB }},
}

func ContractSettingList() []AccessSetting {
	return append([]AccessSetting(nil), contractSettings...)
}

func (s AccessSettings) contractLimits() contracts.Limits {
	return contracts.Limits{Workspaces: s.ContractWorkspaces, Contracts: s.ContractContracts, Writes: s.ContractWrites, Reserve: s.ContractReserve, Batch: s.ContractBatch}
}

func ContractLimits() contracts.Limits { return DefaultAccessSettings().contractLimits() }

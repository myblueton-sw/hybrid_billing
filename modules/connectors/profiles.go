package connectors

import (
	"sort"
	"time"
)

type RevisionRule string

const (
	RevisionFixture   RevisionRule = "fixture"
	RevisionStated    RevisionRule = "source_stated"
	RevisionUndecided RevisionRule = "undecided"
)

func (r RevisionRule) known() bool {
	return r == RevisionFixture || r == RevisionStated || r == RevisionUndecided
}

const (
	StageSetup     = "setup"
	StageWriter    = "export_writer"
	StageCollector = "collector_reader"
)

type ProfileEvidence struct {
	ProductVersion       string
	ContractType         string
	AccountRole          string
	Scope                string
	RelationshipFrom     time.Time
	RelationshipTo       time.Time
	Region               string
	SourceKind           Kind
	FocusDataset         string
	FocusVersion         string
	PermissionStage      string
	Coverage             string
	DataAsOf             time.Time
	SourceDocumentAccess string
	Quota                string
	EstimatedCostBasis   string
	EvidenceRef          string
	CheckedAt            time.Time
	NextReview           time.Time
}

type Profile struct {
	ID           string
	Provider     string
	Mode         Mode
	Revision     RevisionRule
	AccountRoles []string
	SetupRoles   []string
	Contracts    []string
	Kinds        []Kind
	Alternative  string
	AsOfPlanning bool
	Evidence     ProfileEvidence
}

const (
	SyntheticProfile        = "sourcesim-v1"
	VCenterSyntheticProfile = "vcentersim-v1"
)

func planned(id, provider, alternative string, contracts, roles, setup []string, kinds ...Kind) Profile {
	return Profile{ID: id, Provider: provider, Mode: ModeProvider, Revision: RevisionUndecided, AccountRoles: roles, SetupRoles: setup, Contracts: contracts, Kinds: kinds,
		Alternative: alternative, AsOfPlanning: true}
}

func builtIn() []Profile {
	return []Profile{
		{ID: SyntheticProfile, Provider: "synthetic-cloud", Mode: ModeSynthetic, Revision: RevisionFixture, AccountRoles: []string{"payer", "member"}, Contracts: []string{"direct"},
			Kinds: []Kind{ProviderOriginal}, Alternative: "approved_file_import"},
		{ID: VCenterSyntheticProfile, Provider: VCenterSimulatorProvider, Mode: ModeSynthetic, Revision: RevisionFixture, AccountRoles: []string{"vcenter"}, Contracts: []string{"synthetic"},
			Kinds: []Kind{SourceHistory}, Alternative: "approved_local_aggregate"},
		planned("aws-planning", "aws", "upper_party_or_existing_file", []string{"direct", "partner", "distributor"},
			[]string{"management", "payer", "member", "billing_transfer_source", "billing_transfer_recipient"}, nil, ProviderOriginal, ProForma, DistributorSales),
		planned("azure-planning", "azure", "approved_partner_file", []string{"ea", "mca", "csp_direct", "csp_indirect", "payg"},
			[]string{"ea_enrollment", "ea_department", "ea_account", "mca_billing_account", "mca_billing_profile", "mca_invoice_section", "csp_mpa_profile", "csp_customer"},
			[]string{"export_managed_identity"}, ProviderOriginal, ProForma),
		planned("gcp-planning", "gcp", "approved_file_import", []string{"direct", "reseller"},
			[]string{"billing_account", "project", "organization", "reseller_parent", "reseller_subaccount"}, []string{"billing_account_costs_manager"}, ProviderOriginal, ProForma),
		planned("oci-planning", "oci", "approved_file_import", []string{"direct", "partner"}, []string{"tenancy", "parent", "child", "subscription"}, nil, ProviderOriginal),
		planned("alibaba-planning", "alibaba", "provider_confirmation_or_file", []string{"direct", "reseller", "financial_trusteeship"}, []string{"uid", "reseller_uid"}, nil,
			ProviderOriginal, DistributorSales),
		planned("vmware-planning", "vmware", "approved_local_aggregate", []string{"on_premises"}, []string{"vcenter", "approved_endpoint"}, nil, ProviderOriginal),
		planned("hawkeye-planning", "hawkeye", "full_export_manifest", []string{"internal"}, []string{"eligible_statement"}, nil, ProviderOriginal),
		planned("tokenmeter-planning", "tokenmeter", "full_export_manifest", []string{"internal"}, []string{"eligible_statement"}, nil, ProviderOriginal),
	}
}

func allIDs(ids []string) bool {
	seen := map[string]bool{}
	for _, id := range ids {
		if !validID(id) || seen[id] {
			return false
		}
		seen[id] = true
	}
	return true
}

func (p Profile) valid() bool {
	if !validID(p.ID) || !validID(p.Provider) || !p.Mode.known() || !p.Revision.known() || !validID(p.Alternative) || len(p.AccountRoles) == 0 || len(p.Contracts) == 0 || len(p.Kinds) == 0 {
		return false
	}
	if !allIDs(p.AccountRoles) || !allIDs(p.SetupRoles) || !allIDs(p.Contracts) {
		return false
	}
	kinds := map[Kind]bool{}
	for _, kind := range p.Kinds {
		if !kind.collected() || kinds[kind] {
			return false
		}
		kinds[kind] = true
	}
	return true
}

func (p Profile) copied() Profile {
	p.AccountRoles = append([]string(nil), p.AccountRoles...)
	p.SetupRoles = append([]string(nil), p.SetupRoles...)
	p.Contracts = append([]string(nil), p.Contracts...)
	p.Kinds = append([]Kind(nil), p.Kinds...)
	return p
}

func catalog(extra []Profile) (map[string]Profile, bool) {
	profiles := map[string]Profile{}
	for _, given := range append(builtIn(), extra...) {
		if !given.valid() || profiles[given.ID].ID != "" {
			return nil, false
		}
		profiles[given.ID] = given.copied()
	}
	return profiles, true
}

func listed[T comparable](values []T, value T) bool {
	for _, held := range values {
		if held == value {
			return true
		}
	}
	return false
}

func (r *Registry) Profiles() ([]Profile, error) {
	defer r.leave()
	if !r.enter() {
		return nil, ErrInvalid
	}
	shown := make([]Profile, 0, len(r.profiles))
	for _, held := range r.profiles {
		shown = append(shown, held.copied())
	}
	sort.Slice(shown, func(i, j int) bool { return shown[i].ID < shown[j].ID })
	return shown, nil
}

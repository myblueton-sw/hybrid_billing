package server

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"github.com/myblueton-sw/hybrid_billing/modules/focusread"
	"log/slog"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/myblueton-sw/hybrid_billing/modules/contracts"
	"github.com/myblueton-sw/hybrid_billing/modules/intake"
	"github.com/myblueton-sw/hybrid_billing/modules/normalize"
	"github.com/myblueton-sw/hybrid_billing/modules/normalizeinputs"
	"github.com/myblueton-sw/hybrid_billing/modules/organizations"
	"github.com/myblueton-sw/hybrid_billing/modules/pricingpolicy"
	"github.com/myblueton-sw/hybrid_billing/modules/rating"
	"github.com/myblueton-sw/hybrid_billing/modules/sourcefile"
	"github.com/myblueton-sw/hybrid_billing/packages/primitives/decimal"
)

type normalizedClass struct {
	Source string
	Class  rating.Class
}

type normalizedBinding struct {
	SourceMode       string
	SourceVersion    string
	ID               string
	Version          string
	Provider         string
	Scope            string
	Period           string
	MappingRevision  uint64
	Contract         string
	ContractRevision uint64
	BillingProfile   string
	BillingRevision  uint64
	From             string
	To               string
	Class            string
	Classes          []normalizedClass
	Quantity         string
	SKU              string
	Service          string
	Group            string
	Profile          decimal.ProfileSpec
	Limits           rating.Limits
	Policy           rating.Policy
	Usage            string `json:",omitempty"`
	Outcome          string `json:",omitempty"`
}

type normalizedRowOrigin struct {
	Key      normalize.RowKey
	Chunk    int
	Position int
	Digest   string
	Line     string
}

type normalizedOrigin struct {
	CaptureAuthor    string                    `json:",omitempty"`
	InputEligibility *candidateInputProvenance `json:",omitempty"`
	Pricing          *pricingpolicy.Record
	Source           candidateSource
	Lifecycle        candidateLifecycle
	Binding          normalizedBinding
	Run              string
	Mapping          normalize.MappingKey
	MappingRevision  uint64
	Manifest         uint64
	Profile          string
	ProfileRevision  string
	WindowFrom       string
	WindowTo         string
	TargetDigest     string
	MappingDigest    string
	Contract         organizations.ContractRevision
	BillingProfile   organizations.BillingProfile
	Document         organizations.DocumentKey
	Rows             []normalizedRowOrigin
}

type normalizedCharges struct {
	captureBindings map[[2]string][]byte
	pricingPolicies *pricingpolicy.Registry
	intake          *intake.Registry
	sourceProfile   decimal.Profile
	profileSpec     decimal.ProfileSpec
	sourceChunk     int
	inputLimits     intake.Limits
	restored        map[[2]string]bool
	files           *sourcefile.Checker
	logger          *slog.Logger
	sources         map[[2]string]*sourceAssembly
	sourceArtifacts map[[2]string][2]string
	lifecycles      *contracts.Registry
	domain          *sync.RWMutex
	normal          *normalize.Registry
	orgs            *organizations.Registry
	target          normalize.Target
	focus           focusSource
	usage15         focusSource
	usageRow15      func(string, []*string) error
	page            int
	candidates      chargeCandidates
	keeper          sourceKeeper
	limits          normalize.Limits
	links           *chargeLinks
	linkIndex       *chargeLinkIndex
	normalSpec      decimal.ProfileSpec
	restoredRuns    map[[2]string]bool
}

type sourceKeeper interface {
	keepSource(spec intake.Spec, body []byte) (string, error)
	holdsSource(workspace, id, digest string, size int64) bool
	keepManifest(subject intake.Subject, number uint64) error
}

func newNormalizedCharges(orgs *organizations.Registry, lifecycles *contracts.Registry, domain *sync.RWMutex, limits normalize.Limits, inputLimits intake.Limits, files *sourcefile.Checker, spec decimal.ProfileSpec, target normalize.Target, clock func() time.Time) (*normalizedCharges, error) {
	return newNormalizedChargesWith(orgs, lifecycles, domain, limits, inputLimits, files, spec, spec, target, clock)
}

func newNormalizedChargesWith(orgs *organizations.Registry, lifecycles *contracts.Registry, domain *sync.RWMutex, limits normalize.Limits, inputLimits intake.Limits, files *sourcefile.Checker, spec, normalSpec decimal.ProfileSpec, target normalize.Target, clock func() time.Time) (*normalizedCharges, error) {
	if orgs == nil || lifecycles == nil || domain == nil || files == nil {
		return nil, errCandidateInvalid
	}
	profile, err := decimal.NewProfile(spec)
	if err != nil {
		return nil, err
	}
	normalProfile, err := decimal.NewProfile(normalSpec)
	if err != nil {
		return nil, err
	}
	normal, err := normalize.NewRegistry(limits, normalProfile, clock)
	if err != nil {
		return nil, err
	}
	if err := normal.DeclareTarget(target); err != nil {
		return nil, err
	}
	target.Fields = append([]normalize.Field(nil), target.Fields...)
	page := candidatePage(limits)
	if inputLimits.Page != page || inputLimits.ChunkRecords < limits.ChunkRows {
		return nil, errCandidateInvalid
	}
	inputs, err := intake.NewRegistry(inputLimits, profile, clock)
	if err != nil {
		return nil, err
	}
	links := &chargeLinks{}
	if err := normal.UseInputs(normalizeinputs.Source{Intake: inputs, Page: inputLimits.Page, Link: links.link}); err != nil {
		return nil, err
	}
	return &normalizedCharges{normalSpec: normalSpec, restoredRuns: map[[2]string]bool{}, links: links, linkIndex: newChargeLinkIndex(), limits: limits, normal: normal, orgs: orgs, lifecycles: lifecycles, domain: domain, target: target, page: page, intake: inputs, inputLimits: inputLimits, restored: map[[2]string]bool{}, files: files, sourceProfile: profile, profileSpec: spec, sourceChunk: limits.ChunkRows, sources: make(map[[2]string]*sourceAssembly), sourceArtifacts: make(map[[2]string][2]string)}, nil
}

func normalizedDigest(value any) (string, error) {
	data, err := json.Marshal(value)
	if err != nil {
		return "", err
	}
	hash := sha256.Sum256(data)
	return hex.EncodeToString(hash[:]), nil
}

func (p *normalizedCharges) activeParty(workspace, id string) error {
	party, _, err := p.orgs.Party(workspace, id)
	if err != nil {
		return err
	}
	if party.State != organizations.Active {
		return errCandidateInvalid
	}
	if party.Kind == organizations.InternalUnit {
		parent, _, err := p.orgs.Party(workspace, party.ParentID)
		if err != nil {
			return err
		}
		if parent.Kind != organizations.LegalEntity || parent.State != organizations.Active {
			return errCandidateInvalid
		}
	}
	return nil
}

func (p *normalizedCharges) attribution(workspace string, b normalizedBinding) (organizations.ContractRevision, organizations.BillingProfile, organizations.DocumentKey, error) {
	var contract organizations.ContractRevision
	var profile organizations.BillingProfile
	var key organizations.DocumentKey
	ws, _, err := p.orgs.Workspace(workspace)
	if err != nil {
		return contract, profile, key, err
	}
	if ws.State != organizations.Active {
		return contract, profile, key, errCandidateInvalid
	}
	contract, err = p.orgs.ContractRevision(workspace, b.Contract, b.ContractRevision)
	if err != nil {
		return contract, profile, key, err
	}
	var version uint64
	profile, version, err = p.orgs.BillingProfile(workspace, b.BillingProfile)
	if err != nil {
		return contract, profile, key, err
	}
	if version != b.BillingRevision || profile.State != organizations.Active || profile.WorkspaceID != workspace || contract.WorkspaceID != workspace ||
		contract.CustomerID != profile.BuyerID || contract.SellerID != profile.IssuerID || string(contract.Path) != string(b.Policy.Path) {
		return contract, profile, key, errCandidateInvalid
	}
	for _, id := range []string{profile.BuyerID, profile.IssuerID, profile.PayerID, profile.RecipientID} {
		if id != "" {
			if err := p.activeParty(workspace, id); err != nil {
				return contract, profile, key, err
			}
		}
	}
	key, err = p.orgs.DocumentKey(workspace, b.BillingProfile)
	return contract, profile, key, err
}

func (p *normalizedCharges) fields(b normalizedBinding) (string, map[string]rating.Class, error) {
	if b.SourceMode != "synthetic" || !validRequestID(b.ID) || !validRequestID(b.Version) || len(b.Classes) == 0 || len(b.Classes) > 1000 {
		return "", nil, errCandidateInvalid
	}
	target := p.targetFor(b.SourceVersion)
	cost := bindingCostField(target, string(b.Policy.CostBasis))
	if cost == "" || !fillsRole(target, roleClass, b.Class) || !fillsRole(target, roleCurrency, target.CostCurrency) {
		return "", nil, errCandidateInvalid
	}
	for _, named := range []struct {
		role bindingRole
		name string
	}{{roleSKU, b.SKU}, {roleService, b.Service}, {roleGroup, b.Group}, {roleUsage, b.Usage}, {roleOutcome, b.Outcome}, {roleQuantity, b.Quantity}} {
		if named.name != "" && !fillsRole(target, named.role, named.name) {
			return "", nil, errCandidateInvalid
		}
	}
	for _, rule := range b.Policy.Rules {
		if rule.Level == rating.SKU && b.SKU == "" || rule.Level == rating.Service && b.Service == "" || rule.Level == rating.Group && b.Group == "" {
			return "", nil, errCandidateInvalid
		}
		if (rule.Type == rating.UnitPrice || rule.Type == rating.Graduated || rule.Type == rating.Volume) && b.Quantity == "" {
			return "", nil, errCandidateInvalid
		}
		for _, inclusion := range rule.Includes {
			if inclusion.Level == rating.SKU && b.SKU == "" || inclusion.Level == rating.Service && b.Service == "" {
				return "", nil, errCandidateInvalid
			}
		}
	}
	if len(b.Policy.Aliases) > 0 && b.SKU == "" {
		return "", nil, errCandidateInvalid
	}
	classes := make(map[string]rating.Class)
	for _, entry := range b.Classes {
		if !validRequestID(entry.Source) || classes[entry.Source] != "" {
			return "", nil, errCandidateInvalid
		}
		switch entry.Class {
		case rating.CSPUsage, rating.ServiceFee, rating.Licence, rating.Other:
		default:
			return "", nil, errCandidateInvalid
		}
		classes[entry.Source] = entry.Class
	}
	return cost, classes, nil
}

func (p *normalizedCharges) capture(workspace, runID, candidateID string, b normalizedBinding) (chargeCandidate, error) {
	p.domain.Lock()
	defer p.domain.Unlock()
	return p.captureLocked(workspace, runID, candidateID, b)
}

func (p *normalizedCharges) captureLocked(workspace, runID, candidateID string, b normalizedBinding) (chargeCandidate, error) {
	return p.captureBoundLocked(workspace, runID, candidateID, b, nil)
}

func (p *normalizedCharges) captureBoundLocked(workspace, runID, candidateID string, b normalizedBinding, pricing *pricingpolicy.Record) (chargeCandidate, error) {
	return p.captureEvidenceLocked(workspace, runID, candidateID, b, pricing, nil, "")
}

func (p *normalizedCharges) captureEvidenceLocked(workspace, runID, candidateID string, b normalizedBinding, pricing *pricingpolicy.Record, eligibility *candidateInputProvenance, author string) (chargeCandidate, error) {
	input, err := p.prepareEvidenceInputLocked(workspace, runID, candidateID, b, pricing, eligibility, author)
	if err != nil {
		return chargeCandidate{}, err
	}
	return p.candidates.capture(input)
}

func (p *normalizedCharges) prepareEvidenceInputLocked(workspace, runID, candidateID string, b normalizedBinding, pricing *pricingpolicy.Record, eligibility *candidateInputProvenance, author string) (chargeInput, error) {
	if b.Provider == focusread.ProviderAWS {
		return chargeInput{}, errCandidateInvalid
	}
	cost, classes, err := p.fields(b)
	if err != nil {
		return chargeInput{}, err
	}
	target := p.targetFor(b.SourceVersion)
	run, err := p.normal.Run(workspace, runID)
	if err != nil {
		return chargeInput{}, err
	}
	if run.Model != normalize.CostModel || run.State != normalize.Closed || run.Spec.Rows < 1 || run.Spec.Rows > 1000 || run.Checked != run.Spec.Rows || run.Normal != run.Spec.Rows || run.Errors != 0 || run.Quarantined != 0 || run.Contradiction != 0 ||
		run.Format == nil || !normalize.FormatAccepted(run.Format.Result) || run.Billing == nil || run.Billing.Result != normalize.Ready ||
		run.Spec.Mapping.Provider != b.Provider || run.Spec.Mapping.SourceVersion != b.SourceVersion || run.Spec.Mapping.Target != target.ID || run.Spec.Revision != b.MappingRevision ||
		run.Spec.Input.Scope != b.Scope || run.Spec.Input.Period != b.Period || run.Spec.Input.Manifest == 0 || run.Spec.Window == nil {
		return chargeInput{}, errCandidateInvalid
	}
	from, e1 := time.Parse(time.DateOnly, b.From)
	to, e2 := time.Parse(time.DateOnly, b.To)
	if e1 != nil || e2 != nil || from.After(to) || to.AddDate(0, 0, 1).Year() > 9999 || !run.Spec.Window.From.Equal(from) || !run.Spec.Window.To.Equal(to.AddDate(0, 0, 1)) {
		return chargeInput{}, errCandidateInvalid
	}
	revision, err := p.normal.Revision(run.Spec.Mapping, run.Spec.Revision)
	if err != nil {
		return chargeInput{}, err
	}
	contract, profile, document, err := p.attribution(workspace, b)
	if err != nil {
		return chargeInput{}, err
	}
	lifecycle, err := p.lifecycleCoverage(workspace, b)
	if err != nil {
		return chargeInput{}, err
	}
	source, err := p.runSource(workspace, runID, run, cost)
	if err != nil {
		return chargeInput{}, err
	}
	if _, err := p.normal.Recheck(workspace, runID); errors.Is(err, normalize.ErrRejected) {
		return chargeInput{}, errCandidateConflict
	} else if err != nil {
		return chargeInput{}, err
	}
	counted, err := p.normal.Effective(workspace, normalize.CountKey{Provider: run.Spec.Mapping.Provider, Scope: run.Spec.Input.Scope, Period: run.Spec.Input.Period, Target: run.Spec.Mapping.Target})
	if err != nil {
		return chargeInput{}, err
	}
	if counted.Run != runID || !counted.Usable {
		return chargeInput{}, errCandidateConflict
	}
	origin := normalizedOrigin{CaptureAuthor: author, InputEligibility: eligibility, Pricing: pricing, Source: source, Lifecycle: lifecycle, Binding: b, Run: runID, Mapping: run.Spec.Mapping, MappingRevision: run.Spec.Revision, Manifest: run.Spec.Input.Manifest,
		Profile: run.ProfileID, ProfileRevision: run.ProfileRevision, WindowFrom: run.Spec.Window.From.UTC().Format(time.RFC3339Nano), WindowTo: run.Spec.Window.To.UTC().Format(time.RFC3339Nano), Contract: contract, BillingProfile: profile, Document: document}
	origin.TargetDigest, err = normalizedDigest(target)
	if err != nil {
		return chargeInput{}, err
	}
	origin.MappingDigest, err = normalizedDigest(revision)
	if err != nil {
		return chargeInput{}, err
	}
	input := chargeInput{SourceMode: b.SourceMode, Workspace: workspace, ID: candidateID, Customer: contract.CustomerID, Entity: document.IssuerLegalEntityID, From: b.From, To: b.To, Profile: b.Profile, Limits: b.Limits, Policy: b.Policy}
	seen := make(map[normalize.RowKey]bool)
	sourced := make(map[normalize.RowKey]bool)
	for _, row := range source.Rows {
		sourced[normalize.RowKey{Kind: normalize.KeyKind(row.Kind), Document: row.Document, Key: row.Key}] = true
	}
	for after := 0; after < run.Spec.Rows; {
		page, err := p.normal.Rows(workspace, runID, after, p.page)
		if err != nil {
			return chargeInput{}, err
		}
		if !normalize.FormatAccepted(page.Format.Result) || page.Billing.Result != normalize.Ready || len(page.Rows) == 0 || len(page.Rows) > p.page || after+len(page.Rows) > run.Spec.Rows {
			return chargeInput{}, errCandidateInvalid
		}
		for _, row := range page.Rows {
			if seen[row.Key] || !sourced[row.Key] || len(row.Lacking) != 0 {
				return chargeInput{}, errCandidateInvalid
			}
			seen[row.Key] = true
			for name, cell := range row.Cells {
				if !utf8.ValidString(name) || !utf8.ValidString(cell.Text) {
					return chargeInput{}, errCandidateInvalid
				}
			}
			value := func(name string) (string, bool) {
				if name == "" {
					return "", true
				}
				cell, ok := row.Cells[name]
				return cell.Text, ok && cell.State == normalize.Value
			}
			values := make([]string, 9)
			for i, field := range []string{b.Class, cost, target.CostCurrency, b.Quantity, b.SKU, b.Service, b.Group, b.Usage, b.Outcome} {
				text, ok := value(field)
				if !ok || i >= 7 && field != "" && text == "" {
					return chargeInput{}, errCandidateInvalid
				}
				values[i] = text
			}
			if classes[values[0]] == "" || values[2] != b.Policy.Currency || !focusUnitsFollowCost(b.SourceVersion, values[1], values[3]) {
				return chargeInput{}, errCandidateInvalid
			}
			identity := struct {
				Schema, Workspace, Provider, Scope, Period string
				Key                                        normalize.RowKey
			}{"hb_normalized_line_v1", workspace, b.Provider, b.Scope, b.Period, row.Key}
			id, err := normalizedDigest(identity)
			if err != nil {
				return chargeInput{}, err
			}
			rowDigest, err := normalizedDigest(row)
			if err != nil {
				return chargeInput{}, err
			}
			input.Lines = append(input.Lines, rating.Line{ID: id, Class: classes[values[0]], Cost: values[1], Currency: values[2], Quantity: values[3], SKU: values[4], Service: values[5], Group: values[6], Usage: values[7], Outcome: values[8]})
			origin.Rows = append(origin.Rows, normalizedRowOrigin{Key: row.Key, Chunk: row.Chunk, Position: row.Position, Digest: rowDigest, Line: id})
		}
		after += len(page.Rows)
	}
	input.Normalized = origin
	provenance, err := normalizedDigest(origin)
	if err != nil {
		return chargeInput{}, err
	}
	input.Sources = []chargeSource{{ID: runID, Revision: b.Version, Digest: provenance}}
	return input, nil
}

func (p *normalizedCharges) sourceAmount(text string) (string, error) {
	value, err := decimal.Parse(p.sourceProfile, text)
	if err != nil {
		return "", err
	}
	return value.String(), nil
}

func (p *normalizedCharges) productNames(workspace string, in chargeInput, remaining *int, layer *explainLayer) map[string]string {
	o := in.Normalized
	if p == nil || p.normal == nil || p.page < 1 || workspace == "" || workspace != in.Workspace ||
		o.Run == "" || !focusVersion(o.Mapping.SourceVersion) || o.Mapping.Provider != o.Binding.Provider ||
		len(o.Rows) == 0 || len(o.Rows) != len(in.Lines) || len(o.Rows) > *remaining {
		return nil
	}
	*remaining -= len(o.Rows)
	names := make(map[string]string)
	var provider string
	var mixed bool
	var services []string
	listed := map[string]bool{}
	seen := make(map[string]bool)
	for offset := 0; offset < len(o.Rows); {
		page, err := p.normal.Rows(workspace, o.Run, offset, min(p.page, len(o.Rows)-offset))
		if err != nil || len(page.Rows) == 0 || len(page.Rows) > len(o.Rows)-offset || !normalize.FormatAccepted(page.Format.Result) || page.Billing.Result != normalize.Ready {
			return nil
		}
		for _, row := range page.Rows {
			ref := o.Rows[offset]
			if ref.Line == "" || seen[ref.Line] || in.Lines[offset].ID != ref.Line || row.Key != ref.Key || row.Chunk != ref.Chunk || row.Position != ref.Position {
				return nil
			}
			seen[ref.Line] = true
			offset++
			if digest, err := normalizedDigest(row); err != nil || digest != ref.Digest {
				return nil
			}
			label := func(key string) string {
				cell := row.Cells[key]
				if cell.State != normalize.Value || len(cell.Text) > 256 || !utf8.ValidString(cell.Text) {
					return ""
				}
				for _, r := range cell.Text {
					if unicode.IsControl(r) || unicode.Is(unicode.Cf, r) {
						return ""
					}
				}
				return cell.Text
			}
			name := label("service_name")
			if name != "" {
				names[ref.Line] = name
				if !listed[name] {
					services = append(services, name)
					listed[name] = true
				}
			}
			current := label("service_provider_name")
			if current == "" && o.Mapping.SourceVersion == focusExport {
				current = label("provider_name_legacy")
			}
			if current == "" || (provider != "" && provider != current) {
				mixed = true
			}
			provider = current
		}
	}
	if layer != nil {
		if !mixed {
			layer.ProviderName = provider
		}
		layer.Services = services
	}
	return names
}

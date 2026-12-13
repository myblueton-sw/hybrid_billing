package server

import (
	"encoding/json"
	"errors"
	"math/big"
	"strconv"
	"sync"
	"time"

	"github.com/myblueton-sw/hybrid_billing/modules/commands"
	"github.com/myblueton-sw/hybrid_billing/modules/fx"
	"github.com/myblueton-sw/hybrid_billing/modules/normalize"
	"github.com/myblueton-sw/hybrid_billing/modules/pricingpolicy"
	"github.com/myblueton-sw/hybrid_billing/modules/rating"
)

const (
	chargeFXSchema = "hb_charge_candidate_v9"

	fxCaptureUnavailable = "fx_unavailable"
	fxCaptureFormula     = "fx_with_formula"
	fxCaptureAmbiguous   = "fx_snapshot_ambiguous"
	fxCaptureNoSnapshot  = "fx_snapshot_not_released"
	fxCaptureHeld        = "fx_line_held"
	fxCaptureUnconverted = "fx_not_converted"
	fxCaptureSnapshot    = "fx_snapshot"
	sourceCurrencyMixed  = "source_currency_mixed"
)

var errSourceCurrencyMixed = errors.New("the pricing scope's source runs are in several currencies")

type fxCaptureError struct {
	code   commands.Code
	reason string
}

func (e *fxCaptureError) Error() string { return "fx capture refused: " + e.reason }

func fxRefusal(code commands.Code, reason string) error {
	return &fxCaptureError{code: code, reason: reason}
}

type fxBinding struct {
	Snapshot      string
	Digest        string
	ContentDigest string
	Corrects      string `json:",omitempty"`
}

type fxCaptureResult struct {
	Currency string
	Total    string
	Charges  fx.Charges
}

type candidateFX interface {
	bind(in chargeInput) (*fxBinding, error)
	convert(in chargeInput, result rating.Result) (*fxCaptureResult, error)
	recorded(in chargeInput, result rating.Result) (*fxCaptureResult, error)
	current(in chargeInput) error
	corrected(workspace, request string) string
}

type fxCandidates struct{ s *Server }

func fxConverts(in chargeInput) bool {
	target := in.Normalized.BillingProfile.Currency
	return target != "" && target != in.Policy.Currency
}

func (s *chargeCandidates) bindFX(in chargeInput) (*fxBinding, error) {
	if !fxConverts(in) {
		if in.FX != nil {
			return nil, fxRefusal(commands.PrerequisiteFailed, fxCorrectionUnconverted)
		}
		return nil, nil
	}
	if s.fx == nil {
		return nil, fxRefusal(commands.PrerequisiteFailed, fxCaptureUnavailable)
	}
	return s.fx.bind(in)
}

func fxCaptureNeed(in chargeInput, offset int) fx.Need {
	parts := []string{fx.UseBilling, in.Policy.Currency, in.Normalized.BillingProfile.Currency, in.Customer, in.Normalized.Binding.Contract, in.To}
	return fx.Need{ID: fxNeedID(parts), Purpose: parts[0], Source: parts[1], Target: parts[2], Customer: parts[3], Contract: parts[4], Date: parts[5], Offset: offset}
}

func (f fxCandidates) registry(workspace string) (*fx.Registry, error) {
	s := f.s
	if s.fxUnavailable() || workspace != s.bootWorkspace {
		return nil, fxRefusal(commands.PrerequisiteFailed, fxCaptureUnavailable)
	}
	return s.fx.registry, nil
}

func fxHolds(snap fx.Snapshot, need fx.Need) bool {
	held := false
	for _, entry := range snap.Entries {
		held = held || entry.Need == need
	}
	return held && !fxMixed(snap)
}

func (f fxCandidates) usable(snap fx.Snapshot, need fx.Need) bool {
	return fxHolds(snap, need) && snap.State == fx.SnapshotReleased
}

func (f fxCandidates) current(in chargeInput) error { return f.s.fxCandidateUsable(in) }

func (f fxCandidates) bind(in chargeInput) (*fxBinding, error) {
	registry, err := f.registry(in.Workspace)
	if err != nil {
		return nil, err
	}
	if len(in.Formulas) > 0 {
		return nil, fxRefusal(commands.PrerequisiteFailed, fxCaptureFormula)
	}
	if in.FX != nil && in.FX.Corrects != "" {
		return f.original(in)
	}
	need := fxCaptureNeed(in, registry.Offset())
	var found *fx.Snapshot
	for after := ""; ; {
		page, err := registry.Snapshots(in.Workspace, after, f.s.cfg.Access.FXPage)
		if err != nil {
			return nil, err
		}
		for _, listed := range page {
			if listed.State != fx.SnapshotReleased {
				continue
			}
			snap, err := registry.Snapshot(in.Workspace, listed.ID)
			if err != nil {
				return nil, err
			}
			if !f.usable(snap, need) {
				continue
			}
			if found != nil {
				return nil, fxRefusal(commands.PrerequisiteFailed, fxCaptureAmbiguous)
			}
			found = &snap
		}
		if len(page) < f.s.cfg.Access.FXPage {
			break
		}
		after = page[len(page)-1].ID
	}
	if found == nil {
		return nil, fxRefusal(commands.EvidenceStale, fxCaptureNoSnapshot)
	}
	if !f.s.fxFeedTrusted() && fxUsesUnapprovedFeed(*found) {
		return nil, fxRefusal(commands.PrerequisiteFailed, fxUnapproved)
	}
	return &fxBinding{Snapshot: found.ID, Digest: found.Digest, ContentDigest: found.ContentDigest}, nil
}

func sameAmount(a, b string) bool {
	x, okX := new(big.Rat).SetString(a)
	y, okY := new(big.Rat).SetString(b)
	return okX && okY && x.Cmp(y) == 0
}

func (f fxCandidates) convert(in chargeInput, result rating.Result) (*fxCaptureResult, error) {
	return f.conversion(in, result, fxUse(in.FX))
}

func (f fxCandidates) recorded(in chargeInput, result rating.Result) (*fxCaptureResult, error) {
	out, err := f.conversion(in, result, fx.UseCorrection)
	if err != nil {
		return nil, err
	}
	out.Charges.Use = fxUse(in.FX)
	return out, nil
}

func (f fxCandidates) conversion(in chargeInput, result rating.Result, use string) (*fxCaptureResult, error) {
	registry, err := f.registry(in.Workspace)
	if err != nil {
		return nil, err
	}
	if in.FX == nil || !fxConverts(in) || len(in.Formulas) > 0 || result.Currency != in.Policy.Currency {
		return nil, errCandidateInvalid
	}
	snap, err := registry.Snapshot(in.Workspace, in.FX.Snapshot)
	if err != nil || snap.Digest != in.FX.Digest || snap.ContentDigest != in.FX.ContentDigest {
		return nil, fxRefusal(commands.EvidenceStale, fxCaptureNoSnapshot)
	}
	need := fxCaptureNeed(in, registry.Offset())
	if !fxHolds(snap, need) || use == fx.UseBilling && !f.usable(snap, need) {
		return nil, fxRefusal(commands.EvidenceStale, fxCaptureNoSnapshot)
	}
	if !f.s.fxFeedTrusted() && fxUsesUnapprovedFeed(snap) {
		return nil, fxRefusal(commands.PrerequisiteFailed, fxUnapproved)
	}
	lines := make([]fx.Line, 0, len(result.Charges))
	for index, charge := range result.Charges {
		lines = append(lines, fx.Line{ID: "charge-" + strconv.Itoa(index+1), Need: need.ID, Amount: charge.Amount, Currency: result.Currency, State: fx.StateSource})
	}
	charges, err := registry.ConvertCharges(in.Workspace, snap.ID, use, lines)
	switch {
	case errors.Is(err, fx.ErrRejected), errors.Is(err, fx.ErrNotFound):
		return nil, fxRefusal(commands.EvidenceStale, fxCaptureNoSnapshot)
	case err != nil:
		return nil, fxRefusal(commands.PrerequisiteFailed, fxCaptureUnconverted)
	case charges.Held > 0:
		return nil, fxRefusal(commands.PrerequisiteFailed, fxCaptureHeld)
	case charges.Digest != in.FX.Digest || charges.ContentDigest != in.FX.ContentDigest:
		return nil, fxRefusal(commands.EvidenceStale, fxCaptureNoSnapshot)
	case len(charges.Groups) != 1 || charges.Groups[0].Need != need.ID || charges.Groups[0].Currency != need.Target || !sameAmount(charges.Groups[0].Source, result.Total):
		return nil, fxRefusal(commands.PrerequisiteFailed, fxCaptureUnconverted)
	}
	for _, line := range charges.Lines {
		if line.Kind != fx.ResultConverted {
			return nil, fxRefusal(commands.PrerequisiteFailed, fxCaptureUnconverted)
		}
	}
	return &fxCaptureResult{Currency: charges.Groups[0].Currency, Total: charges.Groups[0].Total, Charges: charges}, nil
}

func validFXBinding(b *fxBinding) bool {
	return b == nil || validRequestID(b.Snapshot) && len(b.Digest) == 64 && len(b.ContentDigest) == 64 && (b.Corrects == "" || validRequestID(b.Corrects))
}

func fxPeriodOverlaps(b normalizedBinding, from, to time.Time) bool {
	first, e1 := time.Parse(time.DateOnly, b.From)
	last, e2 := time.Parse(time.DateOnly, b.To)
	return e1 == nil && e2 == nil && first.Before(to) && last.AddDate(0, 0, 1).After(from)
}

type chargeLinkFact struct {
	Run      string
	From, To time.Time
}

type chargeLinkIndex struct {
	mu    sync.Mutex
	links map[pricingpolicy.Scope][]chargeLinkFact
}

func newChargeLinkIndex() *chargeLinkIndex {
	return &chargeLinkIndex{links: map[pricingpolicy.Scope][]chargeLinkFact{}}
}

func (x *chargeLinkIndex) reset(links []pricingpolicy.BindingLink) {
	if x == nil {
		return
	}
	x.mu.Lock()
	defer x.mu.Unlock()
	x.links = map[pricingpolicy.Scope][]chargeLinkFact{}
	for _, link := range links {
		x.links[link.Scope] = append(x.links[link.Scope], chargeLinkFact{Run: link.Run, From: link.From, To: link.To})
	}
}

func (x *chargeLinkIndex) add(link pricingpolicy.BindingLink) {
	if x == nil {
		return
	}
	x.mu.Lock()
	defer x.mu.Unlock()
	x.links[link.Scope] = append(x.links[link.Scope], chargeLinkFact{Run: link.Run, From: link.From, To: link.To})
}

func (x *chargeLinkIndex) of(scope pricingpolicy.Scope) []chargeLinkFact {
	if x == nil {
		return nil
	}
	x.mu.Lock()
	defer x.mu.Unlock()
	return append([]chargeLinkFact(nil), x.links[scope]...)
}

func (p *normalizedCharges) rebuildLinkIndex(workspaces []string) error {
	if p.pricingPolicies == nil {
		p.linkIndex.reset(nil)
		return nil
	}
	seen := map[string]bool{}
	var all []pricingpolicy.BindingLink
	for _, workspace := range workspaces {
		if seen[workspace] {
			continue
		}
		seen[workspace] = true
		links, err := p.pricingPolicies.Links(workspace)
		if err != nil {
			return err
		}
		all = append(all, links...)
	}
	p.linkIndex.reset(all)
	return nil
}

func (p *normalizedCharges) linkedSourceCurrencies(scope pricingpolicy.Scope, from, to time.Time, found map[string]bool) error {
	for _, fact := range p.linkIndex.of(scope) {
		if !fact.From.Before(to) || !from.Before(fact.To) {
			continue
		}
		view, err := p.normal.Run(scope.Workspace, fact.Run)
		if errors.Is(err, normalize.ErrNotFound) {
			continue
		}
		if err != nil {
			return err
		}
		spec := view.Spec
		effective, err := p.normal.Effective(scope.Workspace, normalize.CountKey{Provider: spec.Mapping.Provider, Scope: spec.Input.Scope, Period: spec.Input.Period, Target: spec.Mapping.Target})
		if err != nil {
			return err
		}
		if effective.Run != fact.Run || (effective.Standing != normalize.Counted && effective.Standing != normalize.OriginalsUnavailable) {
			continue
		}
		field := ""
		for _, candidate := range p.targetFor(view.Spec.Mapping.SourceVersion).Fields {
			if candidate.Kind == normalize.Cost && candidate.Cost == normalize.Billed {
				if field != "" {
					return errCandidateInvalid
				}
				field = candidate.Name
			}
		}
		if field == "" {
			return errCandidateInvalid
		}
		for currency := range view.Spec.Expected[field] {
			found[currency] = true
		}
	}
	return nil
}

func (p *normalizedCharges) scopeSourceCurrency(scope pricingpolicy.Scope, from, to time.Time, fallback string) (string, error) {
	found := map[string]bool{}
	for key, body := range p.captureBindings {
		if key[0] != scope.Workspace {
			continue
		}
		var owned candidateCaptureBinding
		if err := json.Unmarshal(body, &owned); err != nil {
			return "", err
		}
		if owned.Scope != scope || !fxPeriodOverlaps(owned.Binding, from, to) {
			continue
		}
		held := p.sources[[2]string{scope.Workspace, owned.SourceRun}]
		if held == nil {
			continue
		}
		var packet sourcePacket
		if err := json.Unmarshal(held.Packet, &packet); err != nil {
			return "", err
		}
		for currency := range packet.Run.Expected[packet.CostField] {
			found[currency] = true
		}
	}
	if err := p.linkedSourceCurrencies(scope, from, to, found); err != nil {
		return "", err
	}
	switch len(found) {
	case 0:
		return fallback, nil
	case 1:
		for currency := range found {
			return currency, nil
		}
	}
	return "", errSourceCurrencyMixed
}

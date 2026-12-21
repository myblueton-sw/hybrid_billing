package server

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"reflect"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/myblueton-sw/hybrid_billing/modules/commands"
	"github.com/myblueton-sw/hybrid_billing/modules/pricingpolicy"
	"github.com/myblueton-sw/hybrid_billing/modules/rating"
	"github.com/myblueton-sw/hybrid_billing/packages/primitives/decimal"
)

const (
	candidateBytes      = 1 << 20
	chargeBillingSchema = "hb_charge_candidate_v10"
)

var (
	errCandidateLive     = errors.New("charge candidate period has a live candidate")
	errCandidateInvalid  = errors.New("invalid charge candidate")
	errCandidateConflict = errors.New("charge candidate identity conflict")
	errCandidateLimit    = errors.New("charge candidate limit exceeded")
	errCandidateMissing  = errors.New("charge candidate not found")
)

type chargeSource struct {
	ID       string
	Revision string
	Digest   string
}

type chargeInput struct {
	SourceMode string
	Normalized normalizedOrigin
	Workspace  string
	ID         string
	Customer   string
	Entity     string
	From       string
	To         string
	Sources    []chargeSource
	Profile    decimal.ProfileSpec
	Limits     rating.Limits
	Policy     rating.Policy
	Lines      []rating.Line
	Formulas   []chargeFormula    `json:",omitempty"`
	FX         *fxBinding         `json:",omitempty"`
	Period     *rating.Period     `json:",omitempty"`
	Template   *pricingpolicy.Ref `json:",omitempty"`
	Binding    *chargeBindingUse  `json:",omitempty"`
}

type chargeBindingUse struct {
	Binding  pricingpolicy.Ref
	Run      string
	Account  string
	From, To string
}

type candidateUse struct {
	contract, profile, from, to, run, policy string
	priced                                   bool
	snapshot                                 string
	corrects                                 string
}

type chargeEnvelope struct {
	Schema   string
	Input    chargeInput
	Result   rating.Result
	FXResult *fxCaptureResult `json:",omitempty"`
}

type chargeCandidate struct {
	Envelope chargeEnvelope
	Digest   string
}

type chargeRecord struct {
	input    []byte
	envelope []byte
	digest   string
	use      candidateUse
}

type chargeCandidates struct {
	mu       sync.Mutex
	records  map[[2]string]chargeRecord
	formulas candidateFormulas
	fx       candidateFX
	retired  func(workspace, snapshot string) bool
	billing  func(in chargeInput, envelope []byte) error
}

func candidateText(v reflect.Value, remaining *int) bool {
	switch v.Kind() {
	case reflect.String:
		if v.Len() > *remaining || !utf8.ValidString(v.String()) {
			return false
		}
		*remaining -= v.Len()
		return true
	case reflect.Pointer:
		if !v.IsNil() {
			return candidateText(v.Elem(), remaining)
		}
	case reflect.Struct:
		if v.Type() == reflect.TypeOf(time.Time{}) {
			return true
		}
		for i := 0; i < v.NumField(); i++ {
			if !candidateText(v.Field(i), remaining) {
				return false
			}
		}
	case reflect.Slice:
		for i := 0; i < v.Len(); i++ {
			if !candidateText(v.Index(i), remaining) {
				return false
			}
		}
	}
	return true
}

func candidateForm(in chargeInput) bool {
	if in.SourceMode != "synthetic" {
		return false
	}
	for _, id := range []string{in.Workspace, in.ID, in.Customer, in.Entity, in.Profile.ID, in.Profile.Revision} {
		if !validRequestID(id) {
			return false
		}
	}
	from, e1 := time.Parse(time.DateOnly, in.From)
	to, e2 := time.Parse(time.DateOnly, in.To)
	if e1 != nil || e2 != nil || from.Format(time.DateOnly) != in.From || to.Format(time.DateOnly) != in.To || from.After(to) {
		return false
	}
	if len(in.Sources) < 1 || len(in.Sources) > 1000 || len(in.Lines) < 1 || len(in.Lines) > 1000 || len(in.Policy.Rules) > 1000 || len(in.Policy.Eligible) > 4 {
		return false
	}
	p := in.Profile
	for _, n := range []int{p.InputIntegerDigits, p.InputScale, p.ResultIntegerDigits, p.ResultScale, p.IntermediateDigits, in.Limits.Intermediate} {
		if n < 1 || n > 80 {
			return false
		}
	}
	for _, n := range []int{in.Limits.Rules, in.Limits.Tiers, in.Limits.Discounts, in.Limits.Lines} {
		if n < 1 || n > 1000 {
			return false
		}
	}
	for _, rule := range in.Policy.Rules {
		if len(rule.Tiers) > 1000 || len(rule.Discounts) > 1000 {
			return false
		}
	}
	seen := make(map[string]bool)
	for _, source := range in.Sources {
		if !validRequestID(source.ID) || !validRequestID(source.Revision) || seen[source.ID] || len(source.Digest) != 64 {
			return false
		}
		for _, c := range source.Digest {
			if !(c >= '0' && c <= '9' || c >= 'a' && c <= 'f') {
				return false
			}
		}
		seen[source.ID] = true
	}
	remaining := candidateBytes
	return candidateText(reflect.ValueOf(in), &remaining)
}

func decodeCandidate(record chargeRecord) (chargeCandidate, error) {
	var out chargeCandidate
	if err := json.Unmarshal(record.envelope, &out.Envelope); err != nil {
		return chargeCandidate{}, err
	}
	out.Digest = record.digest
	return out, nil
}

func (s *chargeCandidates) capture(in chargeInput) (chargeCandidate, error) {
	for _, rule := range in.Policy.Rules {
		if rule.Type == rating.MonthlyFee && (in.Binding == nil || in.Normalized.Pricing == nil) {
			return chargeCandidate{}, errCandidateInvalid
		}
	}
	if !candidateForm(in) || !validCandidateInput(in) || !validFXBinding(in.FX) || fxConverts(in) != (in.FX != nil) || in.FX != nil && len(in.Formulas) > 0 {
		return chargeCandidate{}, errCandidateInvalid
	}
	encoded, err := json.Marshal(in)
	if err != nil {
		return chargeCandidate{}, err
	}
	if len(encoded) > candidateBytes {
		return chargeCandidate{}, errCandidateLimit
	}
	var copied chargeInput
	if err := json.Unmarshal(encoded, &copied); err != nil {
		return chargeCandidate{}, err
	}
	key := [2]string{copied.Workspace, copied.ID}
	s.mu.Lock()
	defer s.mu.Unlock()
	if prior, found := s.records[key]; found {
		if !bytes.Equal(prior.input, encoded) {
			return chargeCandidate{}, errCandidateConflict
		}
		return decodeCandidate(prior)
	}
	if len(s.records) >= 1000 {
		return chargeCandidate{}, errCandidateLimit
	}
	schema := candidateSchema(copied)
	if ratingMembers(copied) && schema != chargeBillingSchema || schema == chargeBillingSchema && !billingUse(copied) {
		return chargeCandidate{}, errCandidateInvalid
	}
	if poolShares(copied) {
		return chargeCandidate{}, errCandidateInvalid
	}
	result, err := rateCandidateInput(copied, s.formulas)
	if err != nil {
		return chargeCandidate{}, err
	}
	if schema == chargeBillingSchema {
		if err := billingResult(copied, result); err != nil {
			return chargeCandidate{}, err
		}
	}
	if copied.Normalized.Pricing != nil && (!result.NoRuleHeld || len(result.Excluded) != 0) {
		return chargeCandidate{}, errCandidateInvalid
	}
	if len(result.Basis) > 0 && schema != chargeBillingSchema {
		return chargeCandidate{}, errCandidateInvalid
	}
	var converted *fxCaptureResult
	if copied.FX != nil {
		if s.fx == nil {
			return chargeCandidate{}, fxRefusal(commands.PrerequisiteFailed, fxCaptureUnavailable)
		}
		if converted, err = s.fx.convert(copied, result); err != nil {
			return chargeCandidate{}, err
		}
	}
	envelope, err := json.Marshal(chargeEnvelope{Schema: schema, Input: copied, Result: result, FXResult: converted})
	if err != nil {
		return chargeCandidate{}, err
	}
	if len(envelope) > candidateBytes {
		return chargeCandidate{}, errCandidateLimit
	}
	hash := sha256.Sum256(envelope)
	record := chargeRecord{input: encoded, envelope: envelope, digest: hex.EncodeToString(hash[:]), use: candidateUse{contract: copied.Normalized.Binding.Contract, profile: copied.Normalized.Binding.BillingProfile,
		from: copied.From, to: copied.To, run: copied.Normalized.Run}}
	if copied.FX != nil {
		record.use.snapshot, record.use.corrects = copied.FX.Snapshot, copied.FX.Corrects
	}
	if copied.Normalized.Pricing != nil {
		record.use.policy, record.use.priced = copied.Normalized.Pricing.Proposal.ID, true
	}
	out, err := decodeCandidate(record)
	if err != nil {
		return chargeCandidate{}, err
	}
	if s.records == nil {
		s.records = make(map[[2]string]chargeRecord)
	}
	s.records[key] = record
	return out, nil
}

func rateCandidateInput(in chargeInput, formulas candidateFormulas) (rating.Result, error) {
	if slices.Equal(in.Policy.Sellable, []string{"Used"}) {
		b := in.Normalized.Binding
		if in.Binding == nil || in.Normalized.Pricing == nil || b.SourceVersion != focusExport || b.Outcome != "commitment_discount_status" ||
			b.Class != "charge_category" || len(b.Classes) != 1 || b.Classes[0].Source != "Usage" || b.Classes[0].Class != "csp_usage" {
			return rating.Result{}, errCandidateInvalid
		}
	}
	profile, err := decimal.NewProfile(in.Profile)
	if err != nil {
		return rating.Result{}, err
	}
	var compiled *rating.Compiled
	if len(in.Formulas) == 0 {
		compiled, err = rating.Compile(profile, in.Limits, in.Policy)
	} else {
		if formulas == nil {
			return rating.Result{}, errFormulaUnavailable
		}
		revisions, rerr := formulas.revisions(in.Workspace, profile, in.Formulas)
		if rerr != nil {
			return rating.Result{}, rerr
		}
		compiled, err = rating.CompileWith(profile, in.Limits, in.Policy, revisions)
	}
	if err != nil {
		return rating.Result{}, err
	}
	if in.Period != nil {
		return compiled.RateIn(*in.Period, in.Lines)
	}
	return compiled.Rate(in.Lines)
}

func (s *chargeCandidates) read(workspace, id string) (chargeCandidate, error) {
	if !validRequestID(workspace) || !validRequestID(id) {
		return chargeCandidate{}, errCandidateInvalid
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	record, found := s.records[[2]string{workspace, id}]
	if !found {
		return chargeCandidate{}, errCandidateMissing
	}
	return decodeCandidate(record)
}

func candidateSchema(in chargeInput) string {
	if in.Period != nil || in.Template != nil || in.Binding != nil {
		return chargeBillingSchema
	}
	if in.FX != nil {
		return chargeFXSchema
	}
	if len(in.Formulas) > 0 {
		return chargeFormulaSchema
	}
	if in.Normalized.CaptureAuthor != "" {
		return "hb_charge_candidate_v7"
	}
	if in.Normalized.InputEligibility != nil {
		return "hb_charge_candidate_v6"
	}
	return "hb_charge_candidate_v5"
}

func poolShares(in chargeInput) bool {
	if slices.Contains(in.Policy.Eligible, rating.PoolShare) {
		return true
	}
	for _, rule := range in.Policy.Rules {
		if slices.Contains(rule.BasisClasses, rating.PoolShare) {
			return true
		}
	}
	for _, line := range in.Lines {
		if line.Class == rating.PoolShare {
			return true
		}
	}
	return false
}

func billingPolicyMembers(policy rating.Policy) bool {
	if len(policy.Aliases) > 0 || len(policy.Sellable) > 0 {
		return true
	}
	for _, rule := range policy.Rules {
		if len(rule.Includes) > 0 || rule.From != "" || rule.To != "" || rule.Type == rating.BasisFee || len(rule.BasisClasses) > 0 {
			return true
		}
	}
	return false
}

func ratingMembers(in chargeInput) bool {
	if billingPolicyMembers(in.Policy) {
		return true
	}
	for _, line := range in.Lines {
		if line.Outcome != "" || line.Usage != "" {
			return true
		}
	}
	return false
}

const (
	billingCredit    = "credit_without_usage"
	billingFlat      = "flat_without_lines"
	billingPeriod    = "billing_period"
	billingQuarterly = "quarterly_cycle"
	billingRuns      = "several_runs"
	billingSellable  = "sellable_missing"
	billingQuanta    = "fx_currency_quanta"
	billingTemplate  = "template_revoked"
	billingInForce   = "binding_not_in_force"
	billingLink      = "link_missing"
	billingFields    = "binding_fields"
	billingFX        = "fx_with_v10"
	billingFormula   = "formula_with_v10"
)

type billingRefusal struct {
	code    commands.Code
	reasons []string
}

func (e *billingRefusal) Error() string {
	return "charge capture refused: " + string(e.code) + " " + strings.Join(e.reasons, ",")
}

func billingRefused(reasons ...string) error {
	return &billingRefusal{code: commands.PrerequisiteFailed, reasons: reasons}
}

func billingUse(in chargeInput) bool {
	b, use, pricing := in.Normalized.Binding, in.Binding, in.Normalized.Pricing
	if in.Period == nil || use == nil || pricing == nil || in.FX != nil && (in.FX.Corrects != "" || !fxConverts(in)) || len(in.Formulas) > 0 || !validRequestID(use.Binding.ID) || use.Binding.Number < 1 || len(use.Binding.Digest) != 64 {
		return false
	}
	last, err := time.Parse(time.DateOnly, in.To)
	if err != nil || in.Period.From != in.From || in.Period.To != last.AddDate(0, 0, 1).Format(time.DateOnly) || use.From != in.Period.From || use.To != in.Period.To {
		return false
	}
	if use.Run != in.Normalized.Run || use.Account != b.Scope || use.Binding.ID != b.ID || pricing.Proposal.Kind != pricingpolicy.KindPolicy {
		return false
	}
	return reflect.DeepEqual(in.Template, pricing.Proposal.Template)
}

func billingResult(in chargeInput, result rating.Result) error {
	if !result.NoRuleHeld || len(result.Excluded) != 0 {
		var reasons []string
		for _, count := range result.Exclusions {
			reasons = append(reasons, count.Reason)
		}
		return billingRefused(reasons...)
	}
	if in.Normalized.Binding.Usage == "" {
		for _, charge := range result.Charges {
			if charge.Kind == rating.PassedAtCost {
				return billingRefused(billingCredit)
			}
		}
	}
	traced := map[string]bool{}
	for _, trace := range result.Traces {
		traced[trace.Rule] = true
	}
	for _, rule := range in.Policy.Rules {
		if rule.Type == rating.Flat && !traced[rule.ID] && (rule.From == "" || rule.From < in.Period.To) && (rule.To == "" || in.Period.From < rule.To) {
			return billingRefused(billingFlat)
		}
	}
	return nil
}

func (s *chargeCandidates) correcting(workspace, request string) []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	var ids []string
	for key, record := range s.records {
		if key[0] == workspace && record.use.corrects == request {
			ids = append(ids, key[1])
		}
	}
	return ids
}

func (s *chargeCandidates) live(workspace, contract, profile, from, to string, except []string, runs map[string]bool, policies *pricingpolicy.Registry) (bool, error) {
	var matched []candidateUse
	s.mu.Lock()
	retired := s.retired
	for key, record := range s.records {
		use := record.use
		if key[0] != workspace || slices.Contains(except, key[1]) || use.contract != contract || profile != "" && use.profile != profile || runs != nil && !runs[use.run] || use.from > to || from > use.to {
			continue
		}
		matched = append(matched, use)
	}
	s.mu.Unlock()
	for _, use := range matched {
		current, err := candidateLive(workspace, use, retired, policies.Record)
		if err != nil || current {
			return current, err
		}
	}
	return false, nil
}

func candidateLive(workspace string, use candidateUse, retired func(workspace, snapshot string) bool, policy func(workspace, id string) (pricingpolicy.Record, error)) (bool, error) {
	if use.snapshot != "" && retired != nil && retired(workspace, use.snapshot) {
		return false, nil
	}
	if !use.priced {
		return true, nil
	}
	record, err := policy(workspace, use.policy)
	if err != nil && !errors.Is(err, pricingpolicy.ErrNotFound) {
		return false, err
	}
	return err != nil || record.State != pricingpolicy.Revoked && (record.Until.IsZero() || use.to < record.Until.UTC().Format(time.DateOnly)), nil
}

func notSoldFields(in chargeInput, result rating.Result, fields map[string]string) error {
	fields["not_sold_lines"] = strconv.Itoa(len(result.NotSold))
	if len(result.NotSold) == 0 {
		return nil
	}
	profile, err := decimal.NewProfile(in.Profile)
	if err != nil {
		return err
	}
	unsold := map[string]bool{}
	for _, line := range result.NotSold {
		unsold[line.Line] = true
	}
	for _, netted := range result.Netted {
		if unsold[netted.Into] {
			unsold[netted.Line] = true
		}
	}
	totals := map[string]decimal.Decimal{}
	for _, line := range in.Lines {
		if !unsold[line.ID] {
			continue
		}
		cost, err := decimal.Parse(profile, line.Cost)
		if err != nil {
			return err
		}
		if prior, ok := totals[line.Currency]; ok {
			if cost, err = decimal.Add(profile, prior, cost); err != nil {
				return err
			}
		}
		totals[line.Currency] = cost
	}
	var parts []string
	for currency, total := range totals {
		parts = append(parts, currency+":"+total.String())
	}
	sort.Strings(parts)
	fields["not_sold_cost"] = strings.Join(parts, ",")
	return nil
}

func inclusionOverlap(spec pricingpolicy.Spec) bool {
	profile, err := decimal.NewProfile(spec.Profile)
	if err != nil {
		return false
	}
	_, err = rating.Compile(profile, spec.Limits, spec.Policy)
	return errors.Is(err, rating.ErrInclusionOverlap)
}

func candidateAmount(profileName decimal.ProfileSpec, value string) (string, bool, error) {
	profile, err := decimal.NewProfile(profileName)
	if err != nil {
		return "", false, err
	}
	parsed, err := decimal.Parse(profile, value)
	if err != nil {
		return "", false, errCandidateInvalid
	}
	return parsed.String(), parsed.Sign() < 0, nil
}

func candidateAmountAdd(profileName decimal.ProfileSpec, a, b string) (string, error) {
	profile, err := decimal.NewProfile(profileName)
	if err != nil {
		return "", err
	}
	x, e1 := decimal.Parse(profile, a)
	y, e2 := decimal.Parse(profile, b)
	if e1 != nil || e2 != nil {
		return "", errCandidateInvalid
	}
	out, err := decimal.Add(profile, x, y)
	if err != nil {
		return "", err
	}
	return out.String(), nil
}

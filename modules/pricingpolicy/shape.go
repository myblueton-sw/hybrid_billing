package pricingpolicy

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"reflect"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/myblueton-sw/hybrid_billing/modules/rating"
	"github.com/myblueton-sw/hybrid_billing/packages/primitives/decimal"
)

func validID(s string) bool {
	if len(s) < 1 || len(s) > 128 {
		return false
	}
	for _, c := range s {
		if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || strings.ContainsRune("._:-", c)) {
			return false
		}
	}
	return true
}
func validDigest(s string) bool {
	if len(s) != 64 {
		return false
	}
	_, err := hex.DecodeString(s)
	return err == nil && strings.ToLower(s) == s
}
func validReason(s string) bool {
	if !utf8.ValidString(s) || len(s) > 1024 || strings.TrimSpace(s) == "" {
		return false
	}
	for _, c := range s {
		if c < 32 || c == 127 {
			return false
		}
	}
	return true
}
func instant(t time.Time) bool {
	_, offset := t.Zone()
	return !t.IsZero() && t.Year() >= 1 && t.Year() <= 9999 && offset == 0
}
func interval(from, to time.Time) bool { return instant(from) && instant(to) && from.Before(to) }
func validScope(s Scope) bool {
	return validID(s.Workspace) && validID(s.Customer) && validID(s.Entity) && validID(s.Contract) && validID(s.BillingProfile)
}
func validTarget(t Target) bool {
	return t.ContractRevision > 0 && t.BillingRevision > 0 && len(t.Currency) == 3 && t.Currency[0] >= 'A' && t.Currency[0] <= 'Z' && t.Currency[1] >= 'A' && t.Currency[1] <= 'Z' && t.Currency[2] >= 'A' && t.Currency[2] <= 'Z' && (t.Path == rating.Direct || t.Path == rating.Resale) && validDigest(t.Fingerprint)
}
func bounded(v reflect.Value, left *int) bool {
	switch v.Kind() {
	case reflect.String:
		if v.Len() > *left || !utf8.ValidString(v.String()) {
			return false
		}
		*left -= v.Len()
	case reflect.Struct:
		if v.Type() == reflect.TypeOf(time.Time{}) {
			return true
		}
		for i := 0; i < v.NumField(); i++ {
			if !bounded(v.Field(i), left) {
				return false
			}
		}
	case reflect.Slice:
		for i := 0; i < v.Len(); i++ {
			if !bounded(v.Index(i), left) {
				return false
			}
		}
	case reflect.Pointer:
		return v.IsNil() || bounded(v.Elem(), left)
	}
	return true
}
func form(s Spec) bool {
	if s.Mode != "synthetic" || !validScope(s.Scope) || !interval(s.From, s.To) || !validID(s.Profile.ID) || !validID(s.Profile.Revision) || len(s.Policy.Rules) < 1 || len(s.Policy.Rules) > 1000 || len(s.Policy.Eligible) > 4 {
		return false
	}
	for _, n := range []int{s.Profile.InputIntegerDigits, s.Profile.InputScale, s.Profile.ResultIntegerDigits, s.Profile.ResultScale, s.Profile.IntermediateDigits, s.Limits.Intermediate} {
		if n < 1 || n > 80 {
			return false
		}
	}
	for _, n := range []int{s.Limits.Rules, s.Limits.Tiers, s.Limits.Discounts, s.Limits.Lines} {
		if n < 1 || n > 1000 {
			return false
		}
	}
	tiers, discounts := 0, 0
	for _, r := range s.Policy.Rules {
		tiers += len(r.Tiers)
		discounts += len(r.Discounts)
		if tiers > 1000 || discounts > 1000 {
			return false
		}
	}
	left := MaxBytes
	return bounded(reflect.ValueOf(s), &left)
}
func digest(p Proposal) (string, error) {
	data, err := json.Marshal(p)
	if err != nil || len(data) > MaxBytes {
		return "", ErrInvalid
	}
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:]), nil
}
func compile(s Spec, formulas Formulas) error {
	profile, err := decimal.NewProfile(s.Profile)
	if err != nil {
		return ErrInvalid
	}
	bound := false
	for _, rule := range s.Policy.Rules {
		bound = bound || rule.Formula != nil
	}
	if !bound || formulas == nil {
		_, err = rating.Compile(profile, s.Limits, s.Policy)
	} else {
		revisions, rerr := formulas.Revisions(s.Scope.Workspace, profile, s.Policy)
		if rerr != nil {
			return rerr
		}
		_, err = rating.CompileWith(profile, s.Limits, s.Policy, revisions)
	}
	if err != nil {
		return ErrInvalid
	}
	return nil
}

func ValidateSpec(s Spec) error { return ValidateSpecWith(s, nil) }

func ValidateSpecWith(s Spec, formulas Formulas) error {
	if !form(s) {
		return ErrInvalid
	}
	return compile(s, formulas)
}
func clone(in Record) Record {
	out := in
	out.Proposal.Spec.From = in.Proposal.Spec.From.UTC()
	out.Proposal.Spec.To = in.Proposal.Spec.To.UTC()
	policy := &out.Proposal.Spec.Policy
	policy.Eligible = append([]rating.Class(nil), policy.Eligible...)
	policy.Rules = append([]rating.Rule(nil), policy.Rules...)
	for i := range policy.Rules {
		policy.Rules[i].Tiers = append([]rating.Tier(nil), policy.Rules[i].Tiers...)
		policy.Rules[i].Discounts = append([]rating.Discount(nil), policy.Rules[i].Discounts...)
	}
	if in.Approval != nil {
		d := *in.Approval
		out.Approval = &d
	}
	if in.Revocation != nil {
		d := *in.Revocation
		out.Revocation = &d
	}
	policy.Aliases = append([]rating.Alias(nil), policy.Aliases...)
	policy.Sellable = append([]string(nil), policy.Sellable...)
	for i := range policy.Rules {
		policy.Rules[i].BasisClasses = append([]rating.Class(nil), policy.Rules[i].BasisClasses...)
		policy.Rules[i].Includes = append([]rating.Inclusion(nil), policy.Rules[i].Includes...)
		if in.Proposal.Spec.Policy.Rules[i].Formula != nil {
			f := *in.Proposal.Spec.Policy.Rules[i].Formula
			policy.Rules[i].Formula = &f
		}
	}
	if in.Proposal.Supersedes != nil {
		ref := *in.Proposal.Supersedes
		out.Proposal.Supersedes = &ref
	}
	if in.Proposal.Template != nil {
		ref := *in.Proposal.Template
		out.Proposal.Template = &ref
	}
	if in.Proposal.Binding != nil {
		out.Proposal.Binding = in.Proposal.Binding.copied()
	}
	if in.Proposal.Guards != nil {
		out.Proposal.Guards = in.Proposal.Guards.copied()
	}
	if in.SupersededBy != nil {
		ref := *in.SupersededBy
		out.SupersededBy = &ref
	}
	return out
}

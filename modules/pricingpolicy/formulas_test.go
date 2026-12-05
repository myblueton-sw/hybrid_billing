package pricingpolicy

import (
	"errors"
	"testing"

	"github.com/myblueton-sw/hybrid_billing/modules/rating"
	"github.com/myblueton-sw/hybrid_billing/packages/primitives/decimal"
)

var errUnbound = errors.New("unbound")

type testFormulas struct {
	err   error
	calls int
}

func (f *testFormulas) Revisions(workspace string, _ decimal.Profile, policy rating.Policy) ([]rating.FormulaRevision, error) {
	f.calls++
	if workspace != "ws" || len(policy.Rules) != 1 || policy.Rules[0].Formula == nil {
		return nil, ErrInvalid
	}
	return nil, f.err
}

func TestFormulaRulesAreBoundThroughTheFormulasPort(t *testing.T) {
	f := setup(t)
	if err := f.r.UseFormulas(nil); !errors.Is(err, ErrInvalid) {
		t.Fatal("a nil port", err)
	}
	var typed *testFormulas
	if err := f.r.UseFormulas(typed); !errors.Is(err, ErrInvalid) {
		t.Fatal("a typed nil port", err)
	}
	bound := f.spec
	bound.Policy.Rules = []rating.Rule{{ID: "pool", Level: rating.Default, Type: rating.Formula, Formula: &rating.FormulaRef{Set: "set", Target: "price", Revision: 1, Digest: "d"}}}
	if _, err := f.r.Propose("unported", "maker", "Synthetic policy", bound); !errors.Is(err, ErrInvalid) {
		t.Fatal("a formula rule without a port", err)
	}
	formulas := &testFormulas{err: errUnbound}
	if err := f.r.UseFormulas(formulas); err != nil {
		t.Fatal(err)
	}
	if err := f.r.UseFormulas(&testFormulas{}); !errors.Is(err, ErrConflict) {
		t.Fatal("a second port", err)
	}
	if _, err := f.r.Propose("unbound", "maker", "Synthetic policy", bound); !errors.Is(err, errUnbound) {
		t.Fatal("the port refusal is not returned", err)
	}
	if err := ValidateSpecWith(bound, formulas); !errors.Is(err, errUnbound) || ValidateSpec(bound) == nil {
		t.Fatal("validation", err)
	}
	formulas.err = nil
	if _, err := f.r.Propose("bound", "maker", "Synthetic policy", bound); !errors.Is(err, ErrInvalid) {
		t.Fatal("no revision for the rule must not compile", err)
	}
	plain := f.propose(t, "plain")
	calls := formulas.calls
	formulas.err = errUnbound
	if _, err := f.r.Approve("ws", "plain", plain.Digest, "checker", "Synthetic approval"); err != nil || formulas.calls != calls {
		t.Fatal("a policy without a formula rule asked the port", err)
	}
}

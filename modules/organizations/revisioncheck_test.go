package organizations

import (
	"errors"
	"testing"
)

func TestCheckingARevisionAnswersAsAppendingWithoutStoring(t *testing.T) {
	usage := func(responsible string, billable bool) Component {
		return Component{ID: "usage", Kind: ProviderCharge, ProviderPaymentResponsibleID: responsible, SellerBillable: billable}
	}
	fee := Component{ID: "managed-service", Kind: SellerService}
	other := revision(Direct, "", usage("customer-a", false))
	other.CustomerID = "customer-b"
	foreign := revision(Direct, "", usage("customer-a", false))
	foreign.WorkspaceID = "w-none"
	for _, candidate := range []ContractRevision{
		revision(Direct, "seller", usage("customer-a", false), fee), revision(Resale, "seller", usage("seller", true), fee),
		revision(Direct, "seller", usage("customer-a", true)), revision(Resale, "", usage("customer-a", false)), revision(Resale, "seller", usage("agent", false)),
		revision(Direct, "seller"), revision("barter", "seller", usage("seller", false)), revision(Resale, "foreign", usage("foreign", true)), other, foreign,
	} {
		checked := seeded(t, ProfileMSP)
		appended := seeded(t, ProfileMSP)
		got, want := checked.CheckContractRevisions(candidate), appended.AppendContractRevision(candidate)
		if !errors.Is(got, want) || (got == nil) != (want == nil) {
			t.Errorf("%+v: check %v, append %v", candidate, got, want)
		}
		if _, err := checked.ContractRevision(candidate.WorkspaceID, candidate.ContractID, 1); !errors.Is(err, ErrNotFound) {
			t.Errorf("a check stored %+v", candidate)
		}
	}
}

func TestCheckingSeveralRevisionsChainsThemInOrder(t *testing.T) {
	r := seeded(t, ProfileMSP)
	first := revision(Resale, "seller", Component{ID: "usage", Kind: ProviderCharge, ProviderPaymentResponsibleID: "seller", SellerBillable: true})
	second := first
	second.Revision = 2
	changed := second
	changed.ProviderRef = "provider-y"
	cases := []struct {
		name      string
		revisions []ContractRevision
		want      error
	}{
		{"one", []ContractRevision{first}, nil},
		{"two in order", []ContractRevision{first, second}, nil},
		{"the second alone", []ContractRevision{second}, ErrConflict},
		{"the first twice", []ContractRevision{first, first}, ErrConflict},
		{"a second with another provider reference", []ContractRevision{first, changed}, ErrInvalid},
		{"none", nil, nil},
	}
	for _, c := range cases {
		if err := r.CheckContractRevisions(c.revisions...); !errors.Is(err, c.want) || (err == nil) != (c.want == nil) {
			t.Errorf("%s: %v want %v", c.name, err, c.want)
		}
	}
	if err := r.AppendContractRevision(first); err != nil {
		t.Fatal(err)
	}
	if err := r.CheckContractRevisions(second); err != nil {
		t.Errorf("a next revision after the stored one: %v", err)
	}
	if err := r.CheckContractRevisions(first); !errors.Is(err, ErrConflict) {
		t.Errorf("a stored number again: %v", err)
	}
}

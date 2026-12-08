package server

import (
	"errors"
	"testing"

	"github.com/myblueton-sw/hybrid_billing/modules/normalize"
)

func TestOnlyAnInstallationAdministratorDeclaresSyntheticMappings(t *testing.T) {
	f := setup(t, SeedSample).ready()
	p := f.s.chargeProducer
	key := normalize.MappingKey{Provider: "sample-provider-01", SourceVersion: syntheticCloud, Target: p.target.ID}
	entries := syntheticCloudEntries(p.target)
	if _, err := f.s.declareMapping(SampleMember, key, 0, entries, nil); !errors.Is(err, errMappingDenied) {
		t.Fatal("a member declared", err)
	}
	for _, blocked := range []normalize.MappingKey{
		{Provider: "aws", SourceVersion: syntheticCloud, Target: p.target.ID},
		{Provider: "sample-provider-01", SourceVersion: "focus-1.2-export", Target: p.target.ID},
		{Provider: "sample-provider-01", SourceVersion: syntheticSources, Target: p.target.ID},
	} {
		if _, err := f.s.declareMapping(SampleAdmin, blocked, 0, entries, nil); !errors.Is(err, errMappingBlocked) {
			t.Fatal("a real or legacy mapping declared", blocked, err)
		}
	}
	bare := append([]normalize.Entry(nil), entries...)
	bare[0].Meaning, bare[0].Unit, bare[0].Sign, bare[0].SourceRef = "", "", "", ""
	if _, err := f.s.declareMapping(SampleAdmin, key, 0, bare, nil); !errors.Is(err, normalize.ErrRejected) {
		t.Fatal("a cost entry without meaning", err)
	}
	number, err := f.s.declareMapping(SampleAdmin, key, 0, entries, nil)
	if err != nil || number != 1 {
		t.Fatal(number, err)
	}
	view, err := p.normal.Revision(key, 1)
	if err != nil || view.Entries[0].Meaning != "synthetic-cloud-billed" || view.Entries[0].Unit != "currency-amount" || view.Entries[0].SourceRef != "synthetic-cloud:billed" {
		t.Fatalf("%+v %v", view.Entries[0], err)
	}
}

func TestAWorkspaceAdoptsAMappingThroughTwoEntitledPersons(t *testing.T) {
	f := setup(t, SeedSample).ready()
	p := f.s.chargeProducer
	key := normalize.MappingKey{Provider: "sample-provider-01", SourceVersion: syntheticCloud, Target: p.target.ID}
	if _, err := f.s.declareMapping(SampleAdmin, key, 0, syntheticCloudEntries(p.target), nil); err != nil {
		t.Fatal(err)
	}
	if _, err := f.s.proposeMappingAdoption(SampleMember, SampleWorkspace, key, 1); !errors.Is(err, errMappingDenied) {
		t.Fatal("a person without the right proposed", err)
	}
	if _, err := f.s.proposeMappingAdoption(SampleAdmin, "elsewhere", key, 1); !errors.Is(err, errMappingDenied) {
		t.Fatal("another workspace", err)
	}
	if _, err := f.s.proposeMappingAdoption(SampleAdmin, SampleWorkspace, key, 1); err != nil {
		t.Fatal(err)
	}
	if _, err := f.s.approveMappingAdoption(SampleAdmin, SampleWorkspace, key, 1); !errors.Is(err, normalize.ErrRejected) {
		t.Fatal("self-approval", err)
	}
	if _, err := f.s.approveMappingAdoption(SampleMember, SampleWorkspace, key, 1); !errors.Is(err, normalize.ErrRejected) {
		t.Fatal("an approver without the right", err)
	}
	if adopted, _, err := p.normal.Adoption(SampleWorkspace, key); err != nil || adopted != nil {
		t.Fatal("adopted before approval", adopted, err)
	}
	adopted, err := f.s.approveMappingAdoption(SampleAdmin2, SampleWorkspace, key, 1)
	if err != nil || adopted.State != normalize.AdoptionAdopted || adopted.Proposer != SampleAdmin || adopted.Approver != SampleAdmin2 {
		t.Fatalf("%+v %v", adopted, err)
	}
	legacy := normalize.MappingKey{Provider: key.Provider, SourceVersion: syntheticSources, Target: p.target.ID}
	held, _, err := p.normal.Adoption(SampleWorkspace, legacy)
	if err != nil || held == nil || held.Revision != 1 || held.Proposer != SampleAdmin || held.Approver != SampleAdmin2 {
		t.Fatalf("the sample mapping is adopted by two sample persons: %+v %v", held, err)
	}
}

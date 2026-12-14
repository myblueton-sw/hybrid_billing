package server

import (
	"errors"
	"testing"

	"github.com/myblueton-sw/hybrid_billing/modules/gate"
)

func TestCorrectionRequestsAreCountedForTheirRequester(t *testing.T) {
	f := setup(t, SeedSample).ready()
	f.s.domain.Lock()
	defer f.s.domain.Unlock()
	h := f.s.corrections
	if h == nil {
		t.Fatal("the sample seed opens the corrections host")
	}
	sp := h.space(SampleWorkspace)
	sp.entries["c-requested"] = &correctionEntry{request: correctionRecord{Actor: SampleAdmin}, state: correctionStateRequested}
	sp.entries["c-applied"] = &correctionEntry{request: correctionRecord{Actor: SampleAdmin}, state: correctionStateApplied}
	sp.entries["c-withdrawn"] = &correctionEntry{request: correctionRecord{Actor: SampleAdmin2}, state: correctionStateWithdrawn}
	tally, err := correctionRequestTally(f.s)
	if err != nil || len(tally) != 1 || tally[SampleAdmin] != 1 {
		t.Fatal(tally, err)
	}
	f.s.fault = func(at string) bool { return at == "corrections-impact" }
	_, faulted := correctionRequestTally(f.s)
	f.s.fault = nil
	if !errors.Is(faulted, gate.ErrUnavailable) {
		t.Fatal(faulted)
	}
	if correctionProposalStores[0].rechecked {
		t.Fatal("approval does not recheck the requester's right")
	}
}

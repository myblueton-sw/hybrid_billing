package server

import (
	"testing"
	"time"

	"github.com/myblueton-sw/hybrid_billing/modules/contracts"
)

type discardContracts struct{}

func (discardContracts) Record(contracts.Op) error { return nil }

func restoredRegistry(limits contracts.Limits, clock func() time.Time) (*contracts.Registry, error) {
	registry, err := contracts.NewRegistry(limits, clock)
	if err != nil {
		return nil, err
	}
	return registry, registry.Restore(nil, discardContracts{})
}

func restoredLifecycles(t testing.TB, limits contracts.Limits, clock func() time.Time) *contracts.Registry {
	t.Helper()
	registry, err := restoredRegistry(limits, clock)
	if err != nil {
		t.Fatal(err)
	}
	return registry
}

func testContractWrite(s *Server, call func() error) error {
	return s.contractWrite("", "", "", contractEntry{Actor: "test", Reason: "test"}, call)
}

package server

import (
	"math/big"
	"strings"
	"time"

	"github.com/myblueton-sw/hybrid_billing/modules/rating"
	"github.com/myblueton-sw/hybrid_billing/modules/vmhistory"
)

const (
	vmEnergySKU          = "vm.energy_kwh"
	vmMicrojoulesPerStep = 3600000
	vmQuantumDigits      = 6
)

type VMStatementLine struct {
	Line      rating.Line
	Remainder string
}

func (s *Server) vmUseCheck(workspace, source string) vmhistory.UseCheck {
	return func(record string, stated vmhistory.Attribution) string {
		held, active := s.energyUse.ledger.ActiveFor(workspace, source, vmConsumer(record))
		switch {
		case !active:
			return vmhistory.UsePending
		case !vmUseMatches(held.Use, vmhistory.RecordRef{Source: source, ID: record, State: vmhistory.AttributionRecorded, Attribution: stated}):
			return vmhistory.EnergyStale
		}
		return ""
	}
}

func (s *Server) vmStatementDraft(workspace, source, organization string, from, to time.Time) (vmhistory.Statement, error) {
	s.domain.RLock()
	defer s.domain.RUnlock()
	if s.vmHistory == nil || s.energyUse == nil {
		return vmhistory.Statement{}, vmhistory.ErrUnavailable
	}
	return s.vmHistory.registry.DraftStatement(workspace, source, organization, from, to, s.vmUseCheck(workspace, source))
}

func (s *Server) vmStatementSeal(workspace, source, id string, stated vmhistory.Statement, actor string) (vmhistory.StatementView, error) {
	s.domain.Lock()
	defer s.domain.Unlock()
	if s.vmHistory == nil || s.energyUse == nil {
		return vmhistory.StatementView{}, vmhistory.ErrUnavailable
	}
	return s.vmHistory.registry.SealStatement(workspace, source, id, stated, actor, s.vmUseCheck(workspace, source))
}

func vmKilowattHours(microjoules string) (string, string, bool) {
	total, formed := new(big.Int).SetString(microjoules, 10)
	if !formed || total.Sign() < 0 {
		return "", "", false
	}
	steps, remainder := new(big.Int).QuoRem(total, big.NewInt(vmMicrojoulesPerStep), new(big.Int))
	digits := steps.String()
	if len(digits) <= vmQuantumDigits {
		digits = strings.Repeat("0", vmQuantumDigits+1-len(digits)) + digits
	}
	whole, fraction := digits[:len(digits)-vmQuantumDigits], strings.TrimRight(digits[len(digits)-vmQuantumDigits:], "0")
	if fraction == "" {
		return whole, remainder.String(), true
	}
	return whole + "." + fraction, remainder.String(), true
}

func vmStatementLine(view vmhistory.StatementView, currency string) (VMStatementLine, error) {
	quantity, remainder, formed := vmKilowattHours(view.Statement.Microjoules)
	if !formed || view.ID == "" {
		return VMStatementLine{}, vmhistory.ErrInvalid
	}
	return VMStatementLine{Line: rating.Line{ID: view.ID, Class: rating.Other, SKU: vmEnergySKU, Quantity: quantity, Currency: currency}, Remainder: remainder}, nil
}

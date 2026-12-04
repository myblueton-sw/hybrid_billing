package server

import (
	"errors"
	"strconv"
	"strings"
	"time"

	"github.com/myblueton-sw/hybrid_billing/modules/commands"
	"github.com/myblueton-sw/hybrid_billing/modules/energyuse"
	"github.com/myblueton-sw/hybrid_billing/modules/gate"
)

const (
	vmFamilyAttribution = "attribution"
	vmFamilyEnergy      = "energy"

	vmRecord  = "record"
	vmTake    = "take"
	vmRelease = "release"

	vmRecordedState = "recorded"
	vmTakenState    = "taken"
	vmReleasedState = "released"
)

func vmBillingFamily(family string) bool {
	return family == vmFamilyStatement || family == vmFamilyAttribution || family == vmFamilyEnergy
}

func vmBillingFields(family, step string) []commands.Field {
	id := func(name string) commands.Field { return commands.Field{Name: name, Type: commands.ID, Required: true} }
	switch {
	case family == vmFamilyAttribution:
		return []commands.Field{id("record"), id("host"), id("day")}
	case step == vmTake:
		return []commands.Field{id("record"), {Name: "digest", Type: commands.Text, Required: true}}
	}
	return []commands.Field{id("use")}
}

func (s *Server) vmBillingDefinitions(define func(family, step string, right gate.Action, refusals []commands.Code, fields []commands.Field) commands.Definition) []commands.Definition {
	return []commands.Definition{
		define(vmFamilyAttribution, vmRecord, gate.RecordVMBilling, nil, vmBillingFields(vmFamilyAttribution, vmRecord)),
		define(vmFamilyEnergy, vmTake, gate.RecordVMBilling, []commands.Code{commands.EvidenceStale}, vmBillingFields(vmFamilyEnergy, vmTake)),
		define(vmFamilyEnergy, vmRelease, gate.RecordVMBilling, nil, vmBillingFields(vmFamilyEnergy, vmRelease)),
	}
}

func mapVMBilling(err error) error {
	switch {
	case err == nil:
		return nil
	case errors.Is(err, energyuse.ErrInvalid):
		return refuse(commands.InvalidRequest)
	case errors.Is(err, energyuse.ErrJournal), errors.Is(err, energyuse.ErrCoverage):
		return refuse(commands.DependencyUnavailable)
	case errors.Is(err, energyuse.ErrLimit), errors.Is(err, energyuse.ErrCapacity):
		return refuse(commands.PrerequisiteFailed)
	case errors.Is(err, energyuse.ErrConflict):
		return refuse(commands.RevisionConflict)
	case errors.Is(err, energyuse.ErrNotFound), errors.Is(err, energyuse.ErrRejected):
		return refuse(commands.InvalidStage)
	}
	return mapVMHistory(err)
}

func vmBareCode(err error) string {
	var failed *commands.Failure
	if errors.As(mapVMBilling(err), &failed) {
		return string(failed.Code)
	}
	return string(commands.DependencyUnavailable)
}

func vmUseFields(view energyuse.UseView) map[string]string {
	return map[string]string{"use": view.ID, "record": view.Use.Consumer.ID, "host": view.Use.Host, "from": view.Use.From.Format(time.RFC3339),
		"to": view.Use.To.Format(time.RFC3339), "microjoules": view.Use.Microjoules}
}

func (s *Server) vmBilling(ctx commands.Context, family, step string) (map[string]string, error) {
	source := strings.TrimPrefix(ctx.Target, vmSourceTarget)
	switch {
	case family == vmFamilyAttribution:
		return s.vmAttributionRecord(ctx, source)
	case step == vmTake:
		return s.vmEnergyTakeCommand(ctx, source)
	}
	return s.vmEnergyReleaseCommand(ctx, source)
}

func (s *Server) vmAttributionRecord(ctx commands.Context, source string) (map[string]string, error) {
	f := ctx.Fields
	got, err := s.vmRecordAttributionHeld(ctx.Workspace, source, f["record"], f["host"], f["day"], ctx.User)
	if err != nil {
		return nil, mapVMBilling(err)
	}
	a := got.view.Attribution
	fields := map[string]string{"state": vmRecordedState, "record": got.view.ID, "host": a.Host, "day": a.Day, "revision": strconv.Itoa(a.Revision), "energy": a.Energy,
		"use_expected": strconv.FormatBool(a.UseExpected), "digest": vmDigest(a)}
	switch {
	case got.taken != nil:
		fields["state"], fields["use_refused"] = vmUsePending, vmBareCode(got.taken)
		s.log.Warn("vm_energy_use_pending", "source", source, "record", got.view.ID, "refused", fields["use_refused"], "user", ctx.User)
	case a.UseExpected:
		fields["use"] = got.use.ID
	}
	return fields, nil
}

func (s *Server) vmEnergyTakeCommand(ctx commands.Context, source string) (map[string]string, error) {
	records, err := s.vmRegistry().Records(ctx.Workspace)
	if err != nil {
		return nil, mapVMBilling(err)
	}
	for _, record := range records {
		if record.Source != source || record.ID != ctx.Fields["record"] {
			continue
		}
		if vmDigest(record.Attribution) != ctx.Fields["digest"] {
			return nil, refuse(commands.EvidenceStale)
		}
		view, err := s.vmEnergyTakeHeld(ctx.Workspace, source, record.ID, record.Attribution, ctx.User)
		if err != nil {
			return nil, mapVMBilling(err)
		}
		fields := vmUseFields(view)
		fields["state"] = vmTakenState
		return fields, nil
	}
	return nil, refuse(commands.InvalidStage)
}

func (s *Server) vmEnergyReleaseCommand(ctx commands.Context, source string) (map[string]string, error) {
	held, err := s.energyUse.ledger.UseOf(ctx.Workspace, ctx.Fields["use"])
	switch {
	case errors.Is(err, energyuse.ErrNotFound), err == nil && held.Use.Source != source:
		return nil, refuse(commands.InvalidStage)
	case err != nil:
		return nil, mapVMBilling(err)
	}
	entitled := func(actor string) bool { return s.holdsRight(actor, gate.RecordVMBilling, s.clock()) }
	view, err := s.vmEnergyReleaseHeld(ctx.Workspace, held.ID, ctx.User, entitled)
	if err != nil {
		return nil, mapVMBilling(err)
	}
	fields := vmUseFields(view)
	fields["state"] = vmReleasedState
	return fields, nil
}

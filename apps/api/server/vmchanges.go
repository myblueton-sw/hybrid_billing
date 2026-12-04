package server

import (
	"errors"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/myblueton-sw/hybrid_billing/modules/commands"
	"github.com/myblueton-sw/hybrid_billing/modules/vmhistory"
)

func vmNumber(f map[string]string, name string, least int) (int, error) {
	value, err := strconv.Atoi(f[name])
	if err != nil || value < least {
		return 0, refuse(commands.InvalidRequest, name)
	}
	return value, nil
}

func vmZoneFields(view vmhistory.ZoneView) map[string]string {
	return map[string]string{"state": string(view.State), "number": strconv.Itoa(view.Number), "zone": view.Change.Zone, "from": view.Change.From.Format(time.RFC3339),
		"digest": vmDigest(view.Change), "proposer": view.Proposer}
}

func (s *Server) vmPendingZone(workspace string, number int) (vmhistory.ZoneView, bool, error) {
	zones, err := s.vmRegistry().Zones(workspace)
	if err != nil {
		return vmhistory.ZoneView{}, false, mapVMHistory(err)
	}
	for _, view := range zones {
		if view.State == vmhistory.ZoneProposed && view.Number == number {
			return view, true, nil
		}
	}
	return vmhistory.ZoneView{}, false, nil
}

func (s *Server) vmZone(ctx commands.Context, step string) (map[string]string, error) {
	r := s.vmRegistry()
	if step == vmPropose {
		from, err := vmInstant(ctx.Fields, "from")
		if err != nil {
			return nil, err
		}
		view, err := r.ProposeZone(ctx.Workspace, vmhistory.ZoneChange{Zone: ctx.Fields["zone"], From: from}, ctx.User)
		if errors.Is(err, vmhistory.ErrInvalid) {
			return nil, refuse(commands.InvalidRequest, "from", "zone")
		}
		if err != nil {
			return nil, mapVMHistory(err)
		}
		return vmZoneFields(view), nil
	}
	number, err := vmNumber(ctx.Fields, "number", 2)
	if err != nil {
		return nil, err
	}
	pending, found, err := s.vmPendingZone(ctx.Workspace, number)
	switch {
	case err != nil:
		return nil, err
	case !found:
		return nil, refuse(commands.InvalidStage)
	}
	fields := vmZoneFields(pending)
	if step == vmWithdraw {
		if err := r.WithdrawZone(ctx.Workspace, number, ctx.User); err != nil {
			return nil, mapVMHistory(err)
		}
		fields["state"] = string(vmhistory.ProposalWithdrawn)
		return fields, nil
	}
	switch {
	case pending.Proposer == ctx.User:
		return nil, refuse(commands.SelfApprovalDenied)
	case fields["digest"] != ctx.Fields["digest"]:
		return nil, refuse(commands.ApprovalStale)
	}
	entitled := s.vmEntitled(ctx.Workspace)
	if !entitled(pending.Proposer) {
		if _, err := r.CloseZone(ctx.Workspace, number, ctx.User, entitled); err != nil {
			return nil, mapVMApproval(err)
		}
		return vmClosed(fields), nil
	}
	view, err := r.ApproveZone(ctx.Workspace, number, ctx.User, entitled)
	if err != nil {
		return nil, mapVMApproval(err)
	}
	fields["state"], fields["approver"] = string(view.State), view.Approver
	return fields, nil
}

func vmProfileStated(base vmhistory.Profile, f map[string]string) (vmhistory.Profile, []string, error) {
	stated, given := base, []string{}
	for _, name := range vmProfileKnobs {
		if f[name] != "" {
			given = append(given, name)
		}
	}
	sort.Strings(given)
	if f["energy_charge"] != "" {
		stated.EnergyCharge = f["energy_charge"]
	}
	if f["boundary_rule"] != "" {
		stated.BoundaryRule = f["boundary_rule"]
	}
	for name, target := range map[string]*int64{"still_seconds": &stated.StillSeconds} {
		if f[name] == "" {
			continue
		}
		value, err := strconv.ParseInt(f[name], 10, 64)
		if err != nil || value < 1 {
			return vmhistory.Profile{}, nil, refuse(commands.InvalidRequest, name)
		}
		*target = value
	}
	for name, target := range map[string]*int{"redundant_tolerance_bp": &stated.RedundantToleranceBP, "seal_after_hours": &stated.SealAfterHours} {
		if f[name] == "" {
			continue
		}
		value, err := vmNumber(f, name, 0)
		if err != nil {
			return vmhistory.Profile{}, nil, err
		}
		*target = value
	}
	return stated, given, nil
}

func vmProfileFields(view vmhistory.ProfileView) map[string]string {
	return map[string]string{"state": string(view.State), "version": strconv.Itoa(view.Version), "digest": vmDigest(view.Profile), "proposer": view.Proposer,
		"energy_charge": view.Profile.EnergyCharge}
}

func (s *Server) vmProfile(ctx commands.Context, step string) (map[string]string, error) {
	r := s.vmRegistry()
	if ctx.Workspace != s.bootWorkspace {
		return nil, refuse(commands.PermissionDenied)
	}
	if step == vmPropose {
		base, err := vmNumber(ctx.Fields, "base", 1)
		if err != nil {
			return nil, err
		}
		held, err := r.ProfileVersion(base)
		if err != nil || held.State == vmhistory.ProfileProposed {
			return nil, refuse(commands.InvalidStage)
		}
		stated, given, err := vmProfileStated(held.Profile, ctx.Fields)
		if err != nil {
			return nil, err
		}
		view, err := r.ProposeProfile(base, stated, ctx.User)
		if errors.Is(err, vmhistory.ErrInvalid) {
			return nil, refuse(commands.InvalidRequest, given...)
		}
		if err != nil {
			return nil, mapVMHistory(err)
		}
		return vmProfileFields(view), nil
	}
	number, err := vmNumber(ctx.Fields, "version", 2)
	if err != nil {
		return nil, err
	}
	pending, err := r.PendingProfile()
	switch {
	case errors.Is(err, vmhistory.ErrNotFound), err == nil && pending.Version != number:
		return nil, refuse(commands.InvalidStage)
	case err != nil:
		return nil, mapVMHistory(err)
	}
	fields := vmProfileFields(pending)
	if step == vmWithdraw {
		if err := r.WithdrawProfile(number, ctx.User); err != nil {
			return nil, mapVMHistory(err)
		}
		fields["state"] = string(vmhistory.ProposalWithdrawn)
		return fields, nil
	}
	switch {
	case pending.Proposer == ctx.User:
		return nil, refuse(commands.SelfApprovalDenied)
	case fields["digest"] != ctx.Fields["digest"]:
		return nil, refuse(commands.ApprovalStale)
	}
	entitled := s.vmEntitled(ctx.Workspace)
	if !entitled(pending.Proposer) {
		if _, err := r.CloseProfile(number, ctx.User, entitled); err != nil {
			return nil, mapVMApproval(err)
		}
		return vmClosed(fields), nil
	}
	view, err := r.ApproveProfile(number, ctx.User, entitled)
	if err != nil {
		return nil, mapVMApproval(err)
	}
	fields["state"], fields["approver"] = string(view.State), view.Approver
	return fields, nil
}

func (s *Server) vmSeal(ctx commands.Context) (map[string]string, error) {
	r := s.vmRegistry()
	f := ctx.Fields
	source := strings.TrimPrefix(ctx.Target, vmSourceTarget)
	from, err := vmInstant(f, "from")
	if err != nil {
		return nil, err
	}
	to, err := vmInstant(f, "to")
	if err != nil {
		return nil, err
	}
	used := s.vmUseCheck(ctx.Workspace, source)
	draft, err := r.DraftStatement(ctx.Workspace, source, f["organization"], from, to, used)
	if err != nil {
		return nil, mapVMHistory(err)
	}
	if vmDigest(draft) != f["digest"] {
		return nil, refuse(commands.EvidenceStale)
	}
	view, err := r.SealStatement(ctx.Workspace, source, f["statement"], draft, ctx.User, used)
	if err != nil {
		return nil, mapVMHistory(err)
	}
	return map[string]string{"state": vmSealed, "statement": view.ID, "organization": view.Statement.Organization, "microjoules": view.Statement.Microjoules,
		"citations": strconv.Itoa(len(view.Statement.Citations)), "exclusions": strconv.Itoa(len(view.Statement.Excluded)), "digest": vmDigest(view.Statement)}, nil
}

package server

import (
	"errors"
	"strconv"
	"strings"
	"time"

	"github.com/myblueton-sw/hybrid_billing/modules/commands"
	"github.com/myblueton-sw/hybrid_billing/modules/gate"
	"github.com/myblueton-sw/hybrid_billing/modules/identity"
	"github.com/myblueton-sw/hybrid_billing/modules/reconcile"
)

const (
	reconcileCommand   = "reconciliation."
	reconcileTarget    = "reconciliation"
	reconcileRunTarget = "reconciliation-run:"
	reconcileInput     = "intake-document"
	internalComputed   = "computed"
	internalPending    = "pending"

	reconcileOpenKind     = "reconciliation_open"
	reconcileLineAddKind  = "reconciliation_line_add"
	reconcileLineCheck    = "reconciliation_line_check"
	reconcileCloseKind    = "reconciliation_close"
	reconcileCompleteKind = "reconciliation_complete"
)

var reconcileRights = map[string]gate.Action{
	reconcileOpenKind: gate.RunReconciliation, reconcileCloseKind: gate.RunReconciliation, reconcileCompleteKind: gate.RunReconciliation,
	reconcileLineAddKind: gate.ExplainDifferences, reconcileLineCheck: gate.ExplainDifferences,
	reconcileVoidPropose: gate.ApproveReconciliation, reconcileVoidApprove: gate.ApproveReconciliation, reconcileVoidWithdraw: gate.ApproveReconciliation,
	reconcileCorrectPropose: gate.ApproveReconciliation, reconcileCorrectApprove: gate.ApproveReconciliation, reconcileCorrectWithdraw: gate.ApproveReconciliation,
	reconcileProfilePropose: gate.ApproveReconciliation, reconcileProfileApprove: gate.ApproveReconciliation, reconcileProfileWithdraw: gate.ApproveReconciliation,
}

var reconcileCategories = []string{string(reconcile.Tax), string(reconcile.Support), string(reconcile.Credit), string(reconcile.CommitmentPurchase), string(reconcile.Marketplace)}

type reconcileHandler struct {
	s    *Server
	kind string
}

func (h reconcileHandler) Resolve(workspace, target string) (commands.Target, commands.Resolution) {
	r := h.s.reconciliation
	if r == nil || r.Failed() {
		return commands.Target{}, commands.Unavailable
	}
	if reconcileCollection(h.kind) {
		if target != reconcileTarget {
			return commands.Target{}, commands.NotFound
		}
		return commands.Target{Revision: h.s.Revision()}, commands.Found
	}
	id, ok := strings.CutPrefix(target, reconcileRunTarget)
	if !ok {
		return commands.Target{}, commands.NotFound
	}
	_, err := r.Run(workspace, id)
	switch {
	case err == nil, errors.Is(err, reconcile.ErrEvicted):
		return commands.Target{Revision: h.s.Revision(), Key: id}, commands.Found
	case errors.Is(err, reconcile.ErrJournal):
		return commands.Target{}, commands.Unavailable
	}
	return commands.Target{}, commands.NotFound
}

func mapReconcile(err error) error {
	switch {
	case err == nil:
		return nil
	case errors.Is(err, reconcile.ErrJournal), errors.Is(err, reconcile.ErrNoDocuments), errors.Is(err, reconcile.ErrNoCounted), errors.Is(err, reconcile.ErrNoEvidence):
		return refuse(commands.DependencyUnavailable)
	case errors.Is(err, reconcile.ErrInvalid):
		return refuse(commands.InvalidRequest)
	case errors.Is(err, reconcile.ErrSyncRows):
		return refuse(commands.InvalidStage)
	case errors.Is(err, reconcile.ErrLimit):
		return refuse(commands.PrerequisiteFailed)
	case errors.Is(err, reconcile.ErrConflict):
		return refuse(commands.RevisionConflict)
	case errors.Is(err, reconcile.ErrEvicted), errors.Is(err, reconcile.ErrScopeUndetermined), errors.Is(err, reconcile.ErrRejected), errors.Is(err, reconcile.ErrNotFound):
		return refuse(commands.InvalidStage)
	}
	return refuse(commands.DependencyUnavailable)
}

var internalRefusals = []struct {
	err  error
	code string
}{
	{reconcile.ErrRunNotCounted, "run_not_counted"}, {reconcile.ErrCountedConflict, "counted_conflict"}, {reconcile.ErrInputsUnavailable, "inputs_unavailable"},
	{reconcile.ErrInputSuperseded, "input_superseded"}, {reconcile.ErrSumOutside, "sum_outside_profile"}, {reconcile.ErrCurrencyAbsent, "internal_currency_absent"},
	{reconcile.ErrSyncRows, "sync_rows_exceeded"},
}

func reconcileReason(err error) string {
	for _, known := range internalRefusals {
		if errors.Is(err, known.err) {
			return known.code
		}
	}
	return "refused"
}

func (h reconcileHandler) Apply(ctx commands.Context) (commands.Outcome, error) {
	s := h.s
	switch {
	case len(ctx.Rationale) > maxRationale:
		return commands.Outcome{}, refuse(commands.InvalidRequest)
	case ctx.Client != ConsoleClient, s.answer.Kind() != identity.Human:
		return commands.Outcome{}, refuse(commands.PermissionDenied)
	case s.reconciliation == nil:
		return commands.Outcome{}, refuse(commands.DependencyUnavailable)
	}
	var fields map[string]string
	var err error
	switch {
	case h.kind == reconcileOpenKind:
		fields, err = s.openReconciliation(ctx)
	case reconcileTwoPerson(h.kind):
		fields, err = s.reconcileApproval(ctx, h.kind)
	default:
		fields, err = s.reconcileRunCommand(ctx, h.kind, strings.TrimPrefix(ctx.Target, reconcileRunTarget))
	}
	if err != nil {
		return commands.Outcome{}, err
	}
	return commands.Outcome{ResultRevision: s.Next(), BusinessState: fields["state"], Fields: fields}, nil
}

func (s *Server) openReconciliation(ctx commands.Context) (map[string]string, error) {
	f := ctx.Fields
	revision, err := strconv.Atoi(f["revision"])
	if err != nil || revision < 1 {
		return nil, refuse(commands.InvalidRequest, "revision")
	}
	spec := reconcile.RunSpec{WorkspaceID: ctx.Workspace, ID: f["run"], Basis: reconcile.ProviderDocument, Issuer: f["issuer"], Account: f["account"], Document: f["document"],
		Revision: revision, Currency: f["currency"], Input: reconcileInput, Parts: 1, Rounding: "0"}
	r := s.reconciliation
	state, err := r.OpenDocument(spec, f["period"])
	if err != nil {
		return nil, mapReconcile(err)
	}
	fields := map[string]string{"run": spec.ID, "state": string(state), "internal": internalComputed}
	if state == reconcile.Open {
		if _, err := r.ComputeInternal(ctx.Workspace, spec.ID); err != nil {
			if errors.Is(err, reconcile.ErrJournal) {
				return nil, mapReconcile(err)
			}
			fields["internal"], fields["internal_refusal"] = internalPending, reconcileReason(err)
		}
	}
	if view, err := r.Run(ctx.Workspace, spec.ID); err == nil {
		fields["total"], fields["state"] = view.Spec.Total, string(view.State)
	}
	if version, err := r.RunProfile(ctx.Workspace, spec.ID); err == nil {
		fields["profile"] = strconv.Itoa(version)
	}
	s.log.Info("reconciliation_open", "run", spec.ID, "internal", fields["internal"], "user", ctx.User)
	return fields, nil
}

func (s *Server) reconcileRunCommand(ctx commands.Context, kind, id string) (map[string]string, error) {
	r := s.reconciliation
	f := ctx.Fields
	fields := map[string]string{"run": id}
	var state reconcile.State
	var err error
	switch kind {
	case reconcileLineAddKind:
		state, err = r.Explain(ctx.Workspace, id, reconcile.Line{ID: f["line"], Category: reconcile.Category(f["category"]), Amount: f["amount"], Currency: f["currency"],
			ItemType: reconcile.ItemType(f["item_type"]), Item: f["item"], Evidence: f["evidence"]})
		fields["line"] = f["line"]
	case reconcileLineCheck:
		var check reconcile.LineCheck
		check, err = r.CheckLine(ctx.Workspace, id, f["line"])
		state, fields["line"], fields["checked_amount"] = "checked", f["line"], check.Amount
	case reconcileCloseKind:
		state, fields["verdict"], err = r.Close(ctx.Workspace, id)
	default:
		state, err = r.Complete(ctx.Workspace, id)
	}
	if err != nil {
		return nil, mapReconcile(err)
	}
	fields["state"] = string(state)
	s.log.Info("reconciliation_command", "kind", kind, "run", id, "user", ctx.User)
	return fields, nil
}

func (s *Server) reconcileDefinitions() []commands.Definition {
	declare := func(kind string, refusals []commands.Code, f ...commands.Field) commands.Definition {
		return commands.Definition{ID: reconcileCommand + kind, Permission: commands.Permission{Action: reconcileRights[kind], Kind: gate.InstallationKind},
			Mutating: true, Rationale: true, Fields: f, Refusals: refusals, Handler: reconcileHandler{s: s, kind: kind}}
	}
	define := func(kind string, f ...commands.Field) commands.Definition { return declare(kind, nil, f...) }
	id := func(name string) commands.Field { return commands.Field{Name: name, Type: commands.ID, Required: true} }
	enum := func(name string, values ...string) commands.Field {
		return commands.Field{Name: name, Type: commands.Enum, Required: true, Values: values}
	}
	return append([]commands.Definition{
		define(reconcileOpenKind, id("run"), id("issuer"), id("account"), id("document"), commands.Field{Name: "revision", Type: commands.Integer, Required: true},
			id("currency"), id("period")),
		define(reconcileLineAddKind, id("line"), enum("category", reconcileCategories...), commands.Field{Name: "amount", Type: commands.Decimal, Required: true},
			id("currency"), enum("item_type", string(reconcile.DocumentLine)), id("item"), id("evidence")),
		define(reconcileLineCheck, id("line")),
		define(reconcileCloseKind),
		define(reconcileCompleteKind),
	}, s.reconcileApprovalDefinitions(declare)...)
}

var activationReconcileRights = []gate.Action{gate.RunReconciliation}

func (s *Server) grantReconcile(user string, now time.Time, rights ...gate.Action) error {
	if len(rights) == 0 {
		rights = gate.ReconcileRights()
	}
	if s.faulty("reconcile-grant") {
		return errPartial
	}
	scope := gate.Scope{WorkspaceID: s.Workspace(), Customer: gate.All(), LegalEntity: gate.All(), Contract: gate.All()}
	validity := gate.Validity{NotBefore: now, NotAfter: now.Add(installationGrants)}
	steps := []func() error{}
	for _, right := range rights {
		terms := gate.Terms{Action: right, Kind: gate.InstallationKind, Period: gate.AnyPeriod(), Scope: scope}
		steps = append(steps, func() error {
			if err := s.admin.AddGrant(gate.Grant{ID: "reconcile-" + string(right) + "-console", ClientID: ConsoleClient, Terms: terms, Validity: validity}); !errors.Is(err, gate.ErrConflict) {
				return err
			}
			return nil
		}, func() error {
			return s.admin.AddGrant(gate.Grant{ID: "reconcile-" + string(right) + "-" + user, SubjectID: user, Terms: terms, Validity: validity})
		})
	}
	return run(steps...)
}

func (s *Server) seedReconcileGrants(now time.Time) error {
	return run(func() error { return s.grantReconcile(SampleAdmin, now) }, func() error { return s.grantReconcile(SampleAdmin2, now) })
}

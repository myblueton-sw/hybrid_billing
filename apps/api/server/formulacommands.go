package server

import (
	"errors"
	"strconv"
	"strings"
	"time"

	"github.com/myblueton-sw/hybrid_billing/modules/commands"
	"github.com/myblueton-sw/hybrid_billing/modules/formula"
	"github.com/myblueton-sw/hybrid_billing/modules/gate"
	"github.com/myblueton-sw/hybrid_billing/modules/identity"
)

const (
	formulaCommand     = "formula."
	formulaTarget      = "formulas"
	formulaParse       = "parse"
	formulaDraft       = "draft"
	formulaCheck       = "check"
	formulaWithdraw    = "withdraw"
	formulaImpactStart = "impact_start"
	formulaParsed      = "parsed"
	formulaSyntax      = "syntax_error"
)

var formulaCommandOrder = []string{formulaParse, formulaDraft, formulaCheck, formulaImpactStart, formulaRequestApproval, formulaApprove, formulaReject, formulaActivate, formulaWithdraw}

var formulaWithdrawals = []string{"mistake", "replaced", "refused", "stopped"}

type formulaHandler struct {
	s    *Server
	kind string
}

func formulaFields(kind string) []commands.Field {
	text := commands.Field{Name: "text", Type: commands.Text, Required: true}
	set := commands.Field{Name: "set", Type: commands.ID, Required: true}
	revision := commands.Field{Name: "revision", Type: commands.Integer, Required: true}
	subject := commands.Field{Name: "subject_digest", Type: commands.Text, Required: true}
	switch kind {
	case formulaParse:
		return []commands.Field{text}
	case formulaDraft:
		return []commands.Field{set, revision, text}
	case formulaCheck:
		return []commands.Field{set, revision}
	case formulaImpactStart:
		return []commands.Field{set, revision, {Name: "expected_epoch", Type: commands.Integer, Required: true}}
	case formulaRequestApproval, formulaApprove:
		return []commands.Field{set, revision, subject}
	case formulaReject:
		return []commands.Field{set, revision, subject, {Name: "reason", Type: commands.Enum, Required: true, Values: formulaRejections}}
	case formulaActivate:
		return []commands.Field{set, revision, subject, {Name: "expected_epoch", Type: commands.Integer, Required: true}, {Name: "effective_from", Type: commands.Text, Required: true}}
	}
	return []commands.Field{set, revision, {Name: "reason", Type: commands.Enum, Required: true, Values: formulaWithdrawals}}
}

func (s *Server) formulaDefinitions() []commands.Definition {
	out := []commands.Definition{}
	for _, kind := range formulaCommandOrder {
		mutating, action, refusals := kind != formulaParse, gate.AuthorFormulas, []commands.Code(nil)
		switch kind {
		case formulaImpactStart:
			action = gate.RunFormulaImpact
		case formulaRequestApproval:
			action, refusals = gate.RunFormulaImpact, []commands.Code{commands.EvidenceStale}
		case formulaApprove, formulaReject:
			action, refusals = gate.ApproveFormulaChanges, []commands.Code{commands.EvidenceStale, commands.SelfApprovalDenied}
		case formulaActivate:
			action, refusals = gate.ActivateFormulas, []commands.Code{commands.EvidenceStale, commands.SelfApprovalDenied}
		}
		out = append(out, commands.Definition{ID: formulaCommand + kind, Permission: commands.Permission{Action: action, Kind: gate.InstallationKind},
			Mutating: mutating, Rationale: mutating, Fields: formulaFields(kind), Refusals: refusals, Handler: formulaHandler{s: s, kind: kind}})
	}
	return out
}

func (h formulaHandler) Resolve(workspace, target string) (commands.Target, commands.Resolution) {
	s := h.s
	switch {
	case workspace != s.bootWorkspace || target != formulaTarget:
		return commands.Target{}, commands.NotFound
	case s.formula == nil:
		return commands.Target{}, commands.Unavailable
	}
	return commands.Target{Revision: s.Revision(), Key: formulaTarget}, commands.Found
}

func mapFormula(err error) error {
	var named *commands.Failure
	switch {
	case err == nil:
		return nil
	case errors.As(err, &named):
		return err
	case errors.Is(err, formula.ErrInvalid):
		return refuse(commands.InvalidRequest)
	case errors.Is(err, formula.ErrNotFound):
		return refuse(commands.InvalidStage)
	case errors.Is(err, formula.ErrConflict):
		return refuse(commands.RevisionConflict)
	case errors.Is(err, formula.ErrRejected), errors.Is(err, formula.ErrLimit), errors.Is(err, formula.ErrNotRecorded), errors.Is(err, formula.ErrAmount):
		return refuse(commands.PrerequisiteFailed)
	}
	return refuse(commands.DependencyUnavailable)
}

func (h formulaHandler) Apply(ctx commands.Context) (commands.Outcome, error) {
	s := h.s
	switch {
	case h.kind != formulaParse && !contractRationale(ctx.Rationale):
		return commands.Outcome{}, refuse(commands.InvalidRequest, "rationale")
	case ctx.Client != ConsoleClient, s.answer.Kind() != identity.Human:
		return commands.Outcome{}, refuse(commands.PermissionDenied)
	case s.formula == nil || s.formula.failed || s.formula.registry.Failed():
		return commands.Outcome{}, refuse(commands.DependencyUnavailable)
	}
	if h.kind == formulaParse {
		return h.parse(ctx)
	}
	write := h.write
	switch h.kind {
	case formulaImpactStart:
		write = h.startImpact
	case formulaRequestApproval:
		write = h.requestApproval
	case formulaApprove, formulaReject:
		write = h.decide
	case formulaActivate:
		write = h.activate
	}
	fields, err := write(ctx)
	if err != nil {
		return commands.Outcome{}, mapFormula(err)
	}
	s.log.Info("formula_command", "kind", h.kind, "set", fields["set"], "revision", fields["revision"], "state", fields["state"], "user", ctx.User)
	return commands.Outcome{ResultRevision: s.Next(), BusinessState: fields["state"], Fields: fields}, nil
}

func (h formulaHandler) prepare(ctx commands.Context) (formula.Preview, *formula.SyntaxError, error) {
	s := h.s
	preview, failure, err := formula.Prepare(s.formula.profile, s.cfg.Access.formulaLimits().Limits, s.cfg.Access.FormulaTextBytes, ctx.Fields["text"])
	if failure != nil {
		s.log.Info("formula_syntax", "kind", h.kind, "code", failure.Code, "offset", failure.Offset, "user", ctx.User)
	}
	return preview, failure, err
}

func findingsText(found []formula.Finding, limit int) string {
	parts := []string{}
	size := 0
	for _, finding := range found {
		part := finding.Code
		if finding.Formula != "" {
			part += ":" + finding.Formula
		}
		if size+len(part)+1 > limit {
			break
		}
		parts = append(parts, part)
		size += len(part) + 1
	}
	return strings.Join(parts, ",")
}

func (h formulaHandler) parse(ctx commands.Context) (commands.Outcome, error) {
	preview, failure, err := h.prepare(ctx)
	switch {
	case err != nil:
		return commands.Outcome{}, refuse(commands.DependencyUnavailable)
	case failure != nil:
		return commands.Outcome{Fields: map[string]string{"outcome": formulaSyntax, "syntax_code": failure.Code, "syntax_offset": strconv.Itoa(failure.Offset)}}, nil
	}
	return commands.Outcome{Fields: map[string]string{"outcome": formulaParsed, "print": preview.Print, "digest": preview.Digest,
		"findings": findingsText(preview.Findings, formula.MaxTextBytes), "findings_count": strconv.Itoa(len(preview.Findings))}}, nil
}

func (h formulaHandler) write(ctx commands.Context) (map[string]string, error) {
	s, f, user, workspace := h.s, ctx.Fields, ctx.User, ctx.Workspace
	number, err := strconv.Atoi(f["revision"])
	if err != nil || number < 1 {
		return nil, refuse(commands.InvalidRequest, "revision")
	}
	var view formula.RevisionView
	switch h.kind {
	case formulaDraft:
		preview, failure, err := h.prepare(ctx)
		switch {
		case failure != nil, err != nil:
			return nil, refuse(commands.InvalidRequest, "text")
		case len(preview.Findings) > 0 && preview.Digest == "":
			return nil, refuse(commands.PrerequisiteFailed, "text")
		}
		err = s.formulaWrite(user, ctx.Rationale, func(r *formula.Registry) (err error) {
			view, err = r.Draft(workspace, f["set"], number, user, preview.Set)
			return err
		})
		if err != nil {
			return nil, err
		}
	case formulaCheck:
		if err := s.formulaWrite(user, ctx.Rationale, func(r *formula.Registry) (err error) {
			view, err = r.RunCheck(workspace, f["set"], number, user)
			return err
		}); err != nil {
			return nil, err
		}
	default:
		current, err := s.formula.registry.Revision(workspace, f["set"], number)
		if err == nil && current.State == formula.StateActive && !s.holdsRight(user, gate.ActivateFormulas, ctx.At) {
			return nil, refuse(commands.PermissionDenied)
		}
		if err := s.formulaWrite(user, ctx.Rationale, func(r *formula.Registry) (err error) {
			view, err = r.Withdraw(workspace, f["set"], number, user, f["reason"])
			return err
		}); err != nil {
			return nil, err
		}
	}
	active, _ := s.formula.registry.Active(workspace, f["set"])
	return map[string]string{"set": f["set"], "revision": strconv.Itoa(view.Number), "state": view.State, "digest": view.Digest, "epoch": strconv.Itoa(active.Epoch),
		"findings": findingsText(view.Findings, formula.MaxTextBytes), "findings_count": strconv.Itoa(len(view.Findings))}, nil
}

func (s *Server) formulaViewerRights(user string, now time.Time) map[string]bool {
	rights := map[string]bool{}
	for _, right := range gate.FormulaRights() {
		rights[string(right)] = s.holdsRight(user, right, now)
	}
	return rights
}

func (s *Server) grantFormulas(user string, now time.Time) error {
	scope := gate.Scope{WorkspaceID: s.Workspace(), Customer: gate.All(), LegalEntity: gate.All(), Contract: gate.All()}
	validity := gate.Validity{NotBefore: now, NotAfter: now.Add(installationGrants)}
	steps := []func() error{}
	for _, right := range gate.FormulaRights() {
		terms := gate.Terms{Action: right, Kind: gate.InstallationKind, Period: gate.AnyPeriod(), Scope: scope}
		steps = append(steps, func() error {
			if err := s.admin.AddGrant(gate.Grant{ID: "formula-" + string(right) + "-console", ClientID: ConsoleClient, Terms: terms, Validity: validity}); !errors.Is(err, gate.ErrConflict) {
				return err
			}
			return nil
		}, func() error {
			return s.admin.AddGrant(gate.Grant{ID: "formula-" + string(right) + "-" + user, SubjectID: user, Terms: terms, Validity: validity})
		})
	}
	return run(steps...)
}

func (s *Server) seedFormulaGrants(now time.Time) error {
	return run(func() error { return s.grantFormulas(SampleAdmin, now) }, func() error { return s.grantFormulas(SampleAdmin2, now) })
}

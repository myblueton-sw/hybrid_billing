package server

import (
	"errors"
	"strconv"
	"strings"
	"time"

	"github.com/myblueton-sw/hybrid_billing/modules/commands"
	"github.com/myblueton-sw/hybrid_billing/modules/fx"
	"github.com/myblueton-sw/hybrid_billing/modules/gate"
	"github.com/myblueton-sw/hybrid_billing/modules/identity"
)

const (
	fxCommand  = "fx."
	fxTarget   = "fx"
	fxRecorded = "recorded"

	fxObservationRecord  = "observation_record"
	fxObservationApprove = "observation_approve"
	fxObservationVoid    = "observation_void"
	fxVoidApprove        = "void_approve"
	fxCalendarRecord     = "calendar_record"
	fxCalendarApprove    = "calendar_approve"
	fxPolicyRecord       = "policy_record"
	fxPolicyWithdraw     = "policy_withdraw"
	fxQuantaSet          = "quanta_set"
	fxOffsetSet          = "offset_set"
	fxFeedConfigure      = "feed_configure"
	fxFeedRun            = "feed_run"
)

var fxCommandRights = map[string]gate.Action{
	fxObservationRecord: gate.MaintainFXRates, fxObservationApprove: gate.ApproveFXRates, fxObservationVoid: gate.MaintainFXRates, fxVoidApprove: gate.ApproveFXRates,
	fxCalendarRecord: gate.MaintainFXRates, fxCalendarApprove: gate.ApproveFXRates, fxPolicyRecord: gate.AuthorFXPolicies, fxPolicyWithdraw: gate.AuthorFXPolicies,
	fxQuantaSet: gate.AdministerInstallation, fxOffsetSet: gate.AdministerInstallation, fxFeedConfigure: gate.MaintainFXRates, fxFeedRun: gate.MaintainFXRates,
	fxPolicyRequestApproval: gate.AuthorFXPolicies, fxPolicyApprove: gate.ApproveFXChanges, fxPolicyReject: gate.ApproveFXChanges, fxPolicyActivate: gate.ActivateFX,
	fxSnapshotPrepare: gate.AuthorFXPolicies, fxSnapshotCheck: gate.AuthorFXPolicies, fxSnapshotRequestApproval: gate.AuthorFXPolicies,
	fxSnapshotApprove: gate.ApproveFXChanges, fxSnapshotReject: gate.ApproveFXChanges, fxSnapshotRelease: gate.ActivateFX, fxSnapshotWithdraw: gate.ActivateFX,
	fxPostingRecord: gate.ActivateFX,
}

var fxCommandOrder = []string{fxObservationRecord, fxObservationApprove, fxObservationVoid, fxVoidApprove, fxCalendarRecord, fxCalendarApprove, fxPolicyRecord,
	fxPolicyWithdraw, fxQuantaSet, fxOffsetSet, fxFeedConfigure, fxFeedRun, fxPolicyRequestApproval, fxPolicyApprove, fxPolicyReject, fxPolicyActivate,
	fxSnapshotPrepare, fxSnapshotCheck, fxSnapshotRequestApproval, fxSnapshotApprove, fxSnapshotReject, fxSnapshotRelease, fxSnapshotWithdraw, fxPostingRecord}

type fxHandler struct {
	s    *Server
	kind string
}

func fxFields(kind string) []commands.Field {
	id := func(name string, required bool) commands.Field {
		return commands.Field{Name: name, Type: commands.ID, Required: required}
	}
	integer := func(name string, required bool) commands.Field {
		return commands.Field{Name: name, Type: commands.Integer, Required: required}
	}
	number := func(name string) commands.Field { return commands.Field{Name: name, Type: commands.Decimal} }
	enum := func(name string, required bool, values ...string) commands.Field {
		return commands.Field{Name: name, Type: commands.Enum, Required: required, Values: values}
	}
	key := []commands.Field{id("source", true), id("series", true), id("base", true), id("quote", true), id("date", true), integer("revision", true)}
	switch kind {
	case fxObservationRecord:
		return append(key, integer("unit", true), commands.Field{Name: "value", Type: commands.Decimal, Required: true}, enum("origin", true, fx.OriginManual, fx.OriginFile),
			id("evidence", true))
	case fxObservationVoid:
		return append(key, id("evidence", true), enum("reason", true, "duplicate", "mistake", "source_withdrew"))
	case fxObservationApprove, fxVoidApprove:
		return key
	case fxCalendarRecord:
		return []commands.Field{id("calendar", true), integer("revision", true), id("from", true), id("to", true), {Name: "weekend", Type: commands.Text},
			{Name: "holidays", Type: commands.Text}, id("evidence", true)}
	case fxCalendarApprove:
		return []commands.Field{id("calendar", true), integer("revision", true)}
	case fxPolicyRecord:
		return []commands.Field{id("policy", true), enum("level", true, fx.LevelContract, fx.LevelCustomer, fx.LevelMSP), id("key", false),
			enum("purpose", true, "accounting", "billing", "display"), id("source", true), id("target", true), integer("version", true), id("effective", true),
			enum("method", true, fx.MethodDated, fx.MethodDefaultAllowed, fx.MethodEnded, fx.MethodFixed, fx.MethodMonthlyAverage), integer("unit", false), number("value"),
			id("evidence", false), id("rate_source", false), id("series", false), enum("construction", false, fx.ConstructionCross, fx.ConstructionDirect, fx.ConstructionInverse),
			id("pivot", false), enum("rule", false, fx.RuleHold, fx.RulePreviousBusinessDay), integer("max_days", false), enum("month", false, fx.MonthPrevious, fx.MonthSame),
			enum("averaging", false, fx.AveragingBusinessDays), number("spread"), number("fee"), integer("quote_scale", false), id("quote_mode", false), number("tolerance"),
			number("quantum"), id("amount_mode", false), id("calendar", false)}
	case fxPolicyWithdraw:
		return []commands.Field{id("policy", true), integer("version", true), enum("reason", true, "mistake", "replaced")}
	case fxQuantaSet:
		return []commands.Field{{Name: "currency_quanta", Type: commands.Text, Required: true}}
	case fxFeedConfigure:
		return []commands.Field{id("source", true), id("series", true), id("calendar", true), {Name: "pairs", Type: commands.Text, Required: true}}
	case fxFeedRun:
		return nil
	case fxPolicyRequestApproval, fxPolicyApprove, fxPolicyActivate:
		return []commands.Field{id("policy", true), integer("version", true), id("digest", true)}
	case fxPolicyReject:
		return []commands.Field{id("policy", true), integer("version", true), id("digest", true), enum("reason", true, fxRejections...)}
	case fxSnapshotPrepare:
		return []commands.Field{id("snapshot", true), {Name: "needs", Type: commands.Text, Required: true}}
	case fxSnapshotCheck:
		return []commands.Field{id("snapshot", true)}
	case fxSnapshotRequestApproval, fxSnapshotApprove, fxSnapshotRelease:
		return []commands.Field{id("snapshot", true), id("digest", true)}
	case fxSnapshotReject:
		return []commands.Field{id("snapshot", true), id("digest", true), enum("reason", true, fxRejections...)}
	case fxSnapshotWithdraw:
		return []commands.Field{id("snapshot", true), enum("reason", true, "mistake", "replaced", "stopped")}
	case fxPostingRecord:
		return []commands.Field{id("document", true), id("snapshot", true)}
	}
	return []commands.Field{integer("offset_minutes", true)}
}

func (s *Server) fxDefinitions() []commands.Definition {
	out := []commands.Definition{}
	for _, kind := range fxCommandOrder {
		var refusals []commands.Code
		switch kind {
		case fxObservationApprove, fxVoidApprove, fxCalendarApprove:
			refusals = []commands.Code{commands.SelfApprovalDenied}
		case fxPolicyRequestApproval, fxPolicyApprove, fxPolicyReject, fxPolicyActivate, fxSnapshotRequestApproval, fxSnapshotApprove, fxSnapshotReject, fxSnapshotRelease:
			refusals = []commands.Code{commands.SelfApprovalDenied, commands.EvidenceStale}
		case fxPostingRecord:
			refusals = []commands.Code{commands.EvidenceStale}
		}
		out = append(out, commands.Definition{ID: fxCommand + kind, Permission: commands.Permission{Action: fxCommandRights[kind], Kind: gate.InstallationKind},
			Mutating: true, Rationale: true, Fields: fxFields(kind), Refusals: refusals, Handler: fxHandler{s: s, kind: kind}})
	}
	return out
}

func (h fxHandler) Resolve(workspace, target string) (commands.Target, commands.Resolution) {
	s := h.s
	switch {
	case workspace != s.bootWorkspace || target != fxTarget:
		return commands.Target{}, commands.NotFound
	case s.fxUnavailable():
		return commands.Target{}, commands.Unavailable
	}
	return commands.Target{Revision: s.Revision(), Key: fxTarget}, commands.Found
}

func mapFX(err error) error {
	switch {
	case err == nil:
		return nil
	case errors.Is(err, fx.ErrInvalid):
		return refuse(commands.InvalidRequest)
	case errors.Is(err, fx.ErrNotFound):
		return refuse(commands.InvalidStage)
	case errors.Is(err, fx.ErrConflict):
		return refuse(commands.RevisionConflict)
	case errors.Is(err, fx.ErrDeviates), errors.Is(err, fx.ErrRejected), errors.Is(err, fx.ErrLimit), errors.Is(err, fx.ErrNotRecorded):
		return refuse(commands.PrerequisiteFailed)
	}
	return refuse(commands.DependencyUnavailable)
}

func fxNumber(f map[string]string, name string) (int, error) {
	if f[name] == "" {
		return 0, nil
	}
	n, err := strconv.Atoi(f[name])
	if err != nil {
		return 0, refuse(commands.InvalidRequest, name)
	}
	return n, nil
}

func fxNumbers(f map[string]string, names ...string) ([]int, error) {
	out := make([]int, len(names))
	for index, name := range names {
		n, err := fxNumber(f, name)
		if err != nil {
			return nil, err
		}
		out[index] = n
	}
	return out, nil
}

func fxKeyOf(f map[string]string) fx.Key {
	return fx.Key{Source: f["source"], Series: f["series"], Base: f["base"], Quote: f["quote"], Date: f["date"]}
}

func fxList(text string) []string {
	if text == "" {
		return nil
	}
	return strings.Split(text, ",")
}

func (h fxHandler) Apply(ctx commands.Context) (commands.Outcome, error) {
	s := h.s
	switch {
	case len(ctx.Rationale) > maxRationale:
		return commands.Outcome{}, refuse(commands.InvalidRequest)
	case ctx.Client != ConsoleClient, s.answer.Kind() != identity.Human:
		return commands.Outcome{}, refuse(commands.PermissionDenied)
	case s.fxUnavailable():
		return commands.Outcome{}, refuse(commands.DependencyUnavailable)
	}
	fields, err := h.write(ctx)
	if found := (*fx.Deviation)(nil); errors.As(err, &found) {
		s.log.Info("fx_finding", "finding", "deviates_from_reference", "source", found.Source, "command", h.kind, "user", ctx.User)
	}
	if err != nil {
		if _, named := err.(*commands.Failure); !named {
			err = mapFX(err)
		}
		return commands.Outcome{}, err
	}
	s.log.Info("fx_command", "kind", h.kind, "state", fields["state"], "user", ctx.User)
	s.wakeFXRecheck()
	return commands.Outcome{ResultRevision: s.Next(), BusinessState: fields["state"], Fields: fields}, nil
}

func (h fxHandler) write(ctx commands.Context) (map[string]string, error) {
	s, f, user, workspace := h.s, ctx.Fields, ctx.User, ctx.Workspace
	registry := s.fx.registry
	as := func(write func() error) error { return s.fx.recorder.as(user, ctx.Rationale, write) }
	switch h.kind {
	case fxObservationRecord, fxObservationApprove, fxObservationVoid, fxVoidApprove:
		return h.observation(ctx)
	case fxCalendarRecord, fxCalendarApprove:
		return h.calendar(ctx)
	case fxPolicyRecord:
		return h.policy(ctx)
	case fxPolicyRequestApproval, fxPolicyApprove, fxPolicyReject, fxPolicyActivate:
		return h.policyApproval(ctx)
	case fxSnapshotPrepare, fxSnapshotCheck, fxSnapshotRequestApproval, fxSnapshotApprove, fxSnapshotReject, fxSnapshotRelease, fxSnapshotWithdraw:
		return h.snapshot(ctx)
	case fxPostingRecord:
		return h.posting(ctx)
	case fxPolicyWithdraw:
		version, err := fxNumber(f, "version")
		if err != nil {
			return nil, err
		}
		var view fx.VersionView
		err = as(func() (err error) {
			view, err = registry.WithdrawPolicyVersion(workspace, f["policy"], version, user, f["reason"])
			return err
		})
		return map[string]string{"state": "withdrawn", "policy": f["policy"], "version": strconv.Itoa(view.Version)}, err
	case fxQuantaSet:
		table, ok := parseFXQuanta(f["currency_quanta"])
		if !ok {
			return nil, refuse(commands.InvalidRequest, "currency_quanta")
		}
		err := as(func() error { return registry.SetQuanta(table) })
		return map[string]string{"state": fxRecorded, "currency_quanta": fxQuantaText(registry.Quanta())}, err
	case fxFeedConfigure:
		pairs := fxList(f["pairs"])
		if len(pairs) > s.cfg.Access.FXFetchPairs {
			return nil, refuse(commands.InvalidRequest, "pairs")
		}
		var plan fx.FeedPlan
		err := as(func() (err error) {
			plan, err = registry.SetFeedPlan(workspace, fx.FeedPlan{Source: f["source"], Series: f["series"], Calendar: f["calendar"], Pairs: pairs})
			return err
		})
		return map[string]string{"state": fxRecorded, "source": plan.Source, "series": plan.Series, "calendar": plan.Calendar, "pairs": strings.Join(plan.Pairs, ",")}, err
	case fxFeedRun:
		if s.fx.provider == nil {
			return nil, refuse(commands.PrerequisiteFailed)
		}
		s.wakeFXFetch()
		return map[string]string{"state": "woken"}, nil
	}
	offset, err := fxNumber(f, "offset_minutes")
	if err != nil || offset < fxOffsetLow || offset > fxOffsetHigh {
		return nil, refuse(commands.InvalidRequest, "offset_minutes")
	}
	err = as(func() error { return registry.SetOffset(offset) })
	return map[string]string{"state": fxRecorded, "offset_minutes": strconv.Itoa(offset)}, err
}

func fxRevisionFields(view fx.RevisionView) map[string]string {
	return map[string]string{"state": view.State, "revision": strconv.Itoa(view.Revision), "unit": strconv.Itoa(view.Unit), "value": view.Value, "recorder": view.Recorder}
}

func (h fxHandler) observation(ctx commands.Context) (map[string]string, error) {
	s, f, user, workspace := h.s, ctx.Fields, ctx.User, ctx.Workspace
	registry, bound, key := s.fx.registry, s.cfg.Access.fxBound(), fxKeyOf(f)
	number, err := fxNumber(f, "revision")
	if err != nil {
		return nil, err
	}
	var view fx.RevisionView
	as := func(write func() (fx.RevisionView, error)) error {
		return s.fx.recorder.as(user, ctx.Rationale, func() (err error) { view, err = write(); return err })
	}
	switch h.kind {
	case fxObservationRecord:
		unit, err := fxNumber(f, "unit")
		if err != nil {
			return nil, err
		}
		in := fx.ObservationInput{Key: key, Revision: number, Unit: unit, Value: f["value"], Origin: f["origin"], Evidence: f["evidence"], Recorder: user}
		err = as(func() (fx.RevisionView, error) { return registry.RecordBoundedObservation(workspace, in, bound) })
		return fxRevisionFields(view), err
	case fxObservationVoid:
		err = as(func() (fx.RevisionView, error) {
			return registry.VoidObservation(workspace, key, number, user, f["evidence"], f["reason"])
		})
		return fxRevisionFields(view), err
	}
	revisions, err := registry.Observation(workspace, key)
	switch {
	case err != nil:
		return nil, err
	case number < 1 || number > len(revisions):
		return nil, fx.ErrNotFound
	}
	rev := revisions[number-1]
	if h.kind == fxObservationApprove {
		if rev.Recorder == user {
			return nil, refuse(commands.SelfApprovalDenied)
		}
		err = as(func() (fx.RevisionView, error) {
			return registry.ApproveBoundedObservation(workspace, key, number, user, ctx.Operation, bound)
		})
		return fxRevisionFields(view), err
	}
	if rev.Void != nil && rev.Void.Voider == user {
		return nil, refuse(commands.SelfApprovalDenied)
	}
	err = as(func() (fx.RevisionView, error) {
		return registry.RecordVoidApproval(workspace, key, number, user, ctx.Operation)
	})
	return fxRevisionFields(view), err
}

func (h fxHandler) calendar(ctx commands.Context) (map[string]string, error) {
	s, f, user, workspace := h.s, ctx.Fields, ctx.User, ctx.Workspace
	registry, id := s.fx.registry, f["calendar"]
	number, err := fxNumber(f, "revision")
	if err != nil {
		return nil, err
	}
	var view fx.CalendarRevisionView
	as := func(write func() (fx.CalendarRevisionView, error)) error {
		return s.fx.recorder.as(user, ctx.Rationale, func() (err error) { view, err = write(); return err })
	}
	fields := func() map[string]string {
		return map[string]string{"state": view.State, "calendar": id, "revision": strconv.Itoa(view.Revision), "author": view.Author}
	}
	if h.kind == fxCalendarRecord {
		weekend := []int{}
		for _, text := range fxList(f["weekend"]) {
			day, err := strconv.Atoi(text)
			if err != nil || strconv.Itoa(day) != text {
				return nil, refuse(commands.InvalidRequest, "weekend")
			}
			weekend = append(weekend, day)
		}
		in := fx.CalendarInput{Revision: number, From: f["from"], To: f["to"], Weekend: weekend, Holidays: fxList(f["holidays"]), Evidence: f["evidence"], Author: user}
		err = as(func() (fx.CalendarRevisionView, error) { return registry.RecordCalendarRevision(workspace, id, in) })
		return fields(), err
	}
	found, err := registry.Calendar(workspace, id)
	switch {
	case err != nil:
		return nil, err
	case number < 1 || number > len(found.Revisions):
		return nil, fx.ErrNotFound
	case found.Revisions[number-1].Author == user:
		return nil, refuse(commands.SelfApprovalDenied)
	}
	err = as(func() (fx.CalendarRevisionView, error) {
		return registry.RecordCalendarApproval(workspace, id, number, []string{user}, ctx.Operation)
	})
	return fields(), err
}

func (h fxHandler) policy(ctx commands.Context) (map[string]string, error) {
	s, f, user, workspace := h.s, ctx.Fields, ctx.User, ctx.Workspace
	numbers, err := fxNumbers(f, "version", "unit", "max_days", "quote_scale")
	if err != nil {
		return nil, err
	}
	attrs := fx.PolicyAttributes{Level: f["level"], Key: f["key"], Purpose: f["purpose"], Source: f["source"], Target: f["target"]}
	in := fx.VersionInput{Version: numbers[0], Effective: f["effective"], Author: user, Method: f["method"], Unit: numbers[1], Value: f["value"], Evidence: f["evidence"],
		RateSource: f["rate_source"], Series: f["series"], Construction: f["construction"], Pivot: f["pivot"], Rule: f["rule"], MaxDays: numbers[2], Month: f["month"],
		Averaging: f["averaging"], Spread: f["spread"], Fee: f["fee"], QuoteScale: numbers[3], QuoteMode: f["quote_mode"], Tolerance: f["tolerance"], Quantum: f["quantum"],
		AmountMode: f["amount_mode"], Calendar: f["calendar"]}
	if in.Method == fx.MethodFixed || in.Method == fx.MethodDated || in.Method == fx.MethodMonthlyAverage {
		in.Order = fx.Order
	}
	var view fx.VersionView
	err = s.fx.recorder.as(user, ctx.Rationale, func() (err error) {
		view, err = s.fx.registry.RecordPolicyVersion(workspace, f["policy"], attrs, in)
		return err
	})
	return map[string]string{"state": view.State, "policy": f["policy"], "version": strconv.Itoa(view.Version), "digest": view.Digest}, err
}

func (s *Server) grantFX(user string, now time.Time) error {
	scope := gate.Scope{WorkspaceID: s.Workspace(), Customer: gate.All(), LegalEntity: gate.All(), Contract: gate.All()}
	validity := gate.Validity{NotBefore: now, NotAfter: now.Add(installationGrants)}
	steps := []func() error{}
	for _, right := range gate.FXRights() {
		terms := gate.Terms{Action: right, Kind: gate.InstallationKind, Period: gate.AnyPeriod(), Scope: scope}
		steps = append(steps, func() error {
			if err := s.admin.AddGrant(gate.Grant{ID: "fx-" + string(right) + "-console", ClientID: ConsoleClient, Terms: terms, Validity: validity}); !errors.Is(err, gate.ErrConflict) {
				return err
			}
			return nil
		}, func() error {
			return s.admin.AddGrant(gate.Grant{ID: "fx-" + string(right) + "-" + user, SubjectID: user, Terms: terms, Validity: validity})
		})
	}
	return run(steps...)
}

func (s *Server) seedFXGrants(now time.Time) error {
	return run(func() error { return s.grantFX(SampleAdmin, now) }, func() error { return s.grantFX(SampleAdmin2, now) })
}

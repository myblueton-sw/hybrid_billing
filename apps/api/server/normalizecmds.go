package server

import (
	"bytes"
	"errors"
	"github.com/myblueton-sw/hybrid_billing/modules/focusread"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/myblueton-sw/hybrid_billing/modules/commands"
	"github.com/myblueton-sw/hybrid_billing/modules/evidence"
	"github.com/myblueton-sw/hybrid_billing/modules/evidencelink"
	"github.com/myblueton-sw/hybrid_billing/modules/gate"
	"github.com/myblueton-sw/hybrid_billing/modules/identity"
	"github.com/myblueton-sw/hybrid_billing/modules/intake"
	"github.com/myblueton-sw/hybrid_billing/modules/normalize"
	"github.com/myblueton-sw/hybrid_billing/modules/onboarding"
	"github.com/myblueton-sw/hybrid_billing/modules/sourcefile"
)

const (
	normalizeCommand     = "normalization."
	normalizeTarget      = "normalization"
	normalizeRunTarget   = "normalization-run:"
	sourceRolesTarget    = "source-roles"
	normalizeHuman       = "human"
	normalizeService     = "service"
	normalizePeriodShape = "2006-01"

	mappingDeclareKind       = "mapping_declare"
	mappingAdoptProposeKind  = "mapping_adopt_propose"
	mappingAdoptApproveKind  = "mapping_adopt_approve"
	mappingAdoptWithdrawKind = "mapping_adopt_withdraw"
	normalizationRunKind     = "normalization_run"
	normalizationCloseKind   = "normalization_close"
	normalizationAbandonKind = "normalization_abandon"
	normalizationDiscardKind = "normalization_discard"
	replaceProposeKind       = "normalized_run_replace_propose"
	replaceApproveKind       = "normalized_run_replace_approve"
	replaceWithdrawKind      = "normalized_run_replace_withdraw"
	sourceRoleGrantKind      = "source_role_grant"
	sourceRoleWithdrawKind   = "source_role_withdraw"
)

var normalizeRights = map[string]gate.Action{
	mappingDeclareKind: gate.DeclareMappings, mappingAdoptProposeKind: gate.AdoptMappings, mappingAdoptApproveKind: gate.AdoptMappings, mappingAdoptWithdrawKind: gate.AdoptMappings,
	normalizationRunKind: gate.RunNormalization, normalizationCloseKind: gate.RunNormalization, normalizationAbandonKind: gate.RunNormalization, normalizationDiscardKind: gate.RunNormalization,
	replaceProposeKind: gate.ReplaceNormalizedRuns, replaceApproveKind: gate.ReplaceNormalizedRuns, replaceWithdrawKind: gate.ReplaceNormalizedRuns,
	sourceRoleGrantKind: gate.AdministerSourceRoles, sourceRoleWithdrawKind: gate.AdministerSourceRoles,
}

var normalizeTargets = map[string]string{
	mappingDeclareKind: normalizeTarget, mappingAdoptProposeKind: normalizeTarget, mappingAdoptApproveKind: normalizeTarget, mappingAdoptWithdrawKind: normalizeTarget,
	normalizationRunKind: normalizeTarget, normalizationCloseKind: normalizeRunTarget, normalizationAbandonKind: normalizeRunTarget, normalizationDiscardKind: normalizeRunTarget,
	replaceProposeKind: normalizeRunTarget, replaceApproveKind: normalizeRunTarget, replaceWithdrawKind: normalizeRunTarget,
	sourceRoleGrantKind: sourceRolesTarget, sourceRoleWithdrawKind: sourceRolesTarget,
}

type normalizeHandler struct {
	s    *Server
	kind string
}

func (h normalizeHandler) Resolve(workspace, target string) (commands.Target, commands.Resolution) {
	s := h.s
	if s.chargeProducer == nil {
		return commands.Target{}, commands.NotFound
	}
	found := false
	switch normalizeTargets[h.kind] {
	case normalizeTarget, sourceRolesTarget:
		found = target == normalizeTargets[h.kind]
	case normalizeRunTarget:
		if id, ok := strings.CutPrefix(target, normalizeRunTarget); ok {
			_, err := s.chargeProducer.normal.Run(workspace, id)
			found = err == nil
		}
	}
	if !found {
		return commands.Target{}, commands.NotFound
	}
	return commands.Target{Revision: s.Revision()}, commands.Found
}

func mapNormalize(err error) error {
	codes := map[error]string{normalize.ErrSubjectMismatch: normalize.SubjectMismatch, normalize.ErrManifestNotLatest: normalize.ManifestNotLatest,
		normalize.ErrOriginalsUnavailable: normalize.OriginalsUnavailable, normalize.ErrRecordMismatch: normalize.RecordMismatch,
		normalize.ErrCollectionNotCountable: normalize.CollectionNotCountable, normalize.ErrInputsUnavailable: normalize.InputsUnavailable}
	for known, code := range codes {
		if errors.Is(err, known) {
			return refuse(commands.InvalidStage, code)
		}
	}
	switch {
	case err == nil:
		return nil
	case errors.Is(err, errMappingDenied), errors.Is(err, errRoleDenied):
		return refuse(commands.PermissionDenied)
	case errors.Is(err, errMappingBlocked):
		return refuse(commands.InvalidRequest, "source_version")
	case errors.Is(err, errRoleAssistant):
		return refuse(commands.InvalidRequest, "holder_kind")
	case errors.Is(err, errRolesStopped):
		return refuse(commands.DependencyUnavailable)
	case errors.Is(err, normalize.ErrEvicted):
		return refuse(commands.InvalidStage, "evicted")
	case errors.Is(err, normalize.ErrConflict):
		return refuse(commands.ApprovalStale)
	case errors.Is(err, normalize.ErrInvalid), errors.Is(err, onboarding.ErrInvalid):
		return refuse(commands.InvalidRequest)
	case errors.Is(err, normalize.ErrLimit), errors.Is(err, onboarding.ErrLimit):
		return refuse(commands.PrerequisiteFailed)
	case errors.Is(err, normalize.ErrNotFound), errors.Is(err, normalize.ErrRejected), errors.Is(err, onboarding.ErrNotFound), errors.Is(err, onboarding.ErrRejected),
		errors.Is(err, onboarding.ErrConflict):
		return refuse(commands.InvalidStage)
	}
	return refuse(commands.DependencyUnavailable)
}

func (h normalizeHandler) Apply(ctx commands.Context) (commands.Outcome, error) {
	s := h.s
	switch {
	case len(ctx.Rationale) > maxRationale:
		return commands.Outcome{}, refuse(commands.InvalidRequest)
	case ctx.Client != ConsoleClient, s.answer.Kind() != identity.Human:
		return commands.Outcome{}, refuse(commands.PermissionDenied)
	}
	var fields map[string]string
	var err error
	switch h.kind {
	case mappingDeclareKind:
		fields, err = s.declareMappingCommand(ctx)
	case mappingAdoptProposeKind, mappingAdoptApproveKind, mappingAdoptWithdrawKind:
		fields, err = s.adoptionCommand(ctx, h.kind)
	case normalizationRunKind:
		fields, err = s.runNormalization(ctx)
	case normalizationCloseKind, normalizationAbandonKind, normalizationDiscardKind:
		fields, err = s.runCommand(ctx, h.kind)
	case replaceProposeKind, replaceApproveKind, replaceWithdrawKind:
		fields, err = s.replacementCommand(ctx, h.kind)
	default:
		fields, err = s.sourceRoleCommand(ctx, h.kind)
	}
	if err != nil {
		return commands.Outcome{}, err
	}
	return commands.Outcome{ResultRevision: s.Next(), BusinessState: fields["state"], Fields: fields}, nil
}

func (s *Server) mappingKeyOf(ctx commands.Context) normalize.MappingKey {
	return normalize.MappingKey{Provider: ctx.Fields["provider"], SourceVersion: ctx.Fields["source_version"], Target: s.chargeProducer.targetFor(ctx.Fields["source_version"]).ID}
}

func (s *Server) declareMappingCommand(ctx commands.Context) (map[string]string, error) {
	expected, err := strconv.ParseUint(ctx.Fields["expected"], 10, 64)
	if err != nil {
		return nil, refuse(commands.InvalidRequest, "expected")
	}
	ignored, ok := s.chargeProducer.ignorable(ctx.Fields["source_version"], ctx.Fields["ignored_columns"])
	if !ok {
		return nil, refuse(commands.InvalidRequest, "ignored_columns")
	}
	number, err := s.declareMapping(ctx.User, s.mappingKeyOf(ctx), expected, s.chargeProducer.declaredEntries(ctx.Fields["source_version"]), ignored)
	if err != nil {
		return nil, mapNormalize(err)
	}
	s.log.Info("normalize_mapping_declared", "provider", ctx.Fields["provider"], "source_version", ctx.Fields["source_version"], "revision", number, "user", ctx.User)
	return map[string]string{"state": "declared", "revision": strconv.FormatUint(number, 10)}, nil
}

func (s *Server) adoptionCommand(ctx commands.Context, kind string) (map[string]string, error) {
	key := s.mappingKeyOf(ctx)
	revision, err := strconv.ParseUint(ctx.Fields["revision"], 10, 64)
	if err != nil || revision == 0 {
		return nil, refuse(commands.InvalidRequest, "revision")
	}
	fields := map[string]string{"revision": strconv.FormatUint(revision, 10)}
	switch kind {
	case mappingAdoptProposeKind:
		view, err := s.proposeMappingAdoption(ctx.User, ctx.Workspace, key, revision)
		if err != nil {
			return nil, mapNormalize(err)
		}
		fields["state"] = string(view.State)
	case mappingAdoptApproveKind:
		_, pending, err := s.chargeProducer.normal.Adoption(ctx.Workspace, key)
		if err != nil {
			return nil, mapNormalize(err)
		}
		if pending != nil && pending.Revision == revision && pending.Proposer == ctx.User {
			return nil, refuse(commands.SelfApprovalDenied)
		}
		view, err := s.approveMappingAdoption(ctx.User, ctx.Workspace, key, revision)
		if errors.Is(err, normalize.ErrRejected) {
			return nil, refuse(commands.ApprovalStale, blockedLostRight)
		}
		if err != nil {
			return nil, mapNormalize(err)
		}
		fields["state"], fields["proposer"] = string(view.State), view.Proposer
	default:
		if err := s.withdrawMappingAdoption(ctx.User, ctx.Workspace, key, revision); err != nil {
			return nil, mapNormalize(err)
		}
		fields["state"] = "withdrawn"
	}
	s.log.Info("normalize_mapping_adoption", "kind", kind, "provider", key.Provider, "source_version", key.SourceVersion, "revision", revision, "user", ctx.User)
	return fields, nil
}

func parseSums(text string) (map[string]string, bool) {
	out := map[string]string{}
	if strings.TrimSpace(text) == "" {
		return nil, true
	}
	for _, entry := range strings.Split(text, ";") {
		currency, amount, ok := strings.Cut(entry, "=")
		if _, twice := out[currency]; !ok || twice || currency == "" || amount == "" {
			return nil, false
		}
		out[currency] = amount
	}
	return out, true
}

func (s *Server) manifestRows(workspace string, at intake.Subject, number uint64, expect sourcefile.Expect) ([]normalize.Row, error) {
	p := s.chargeProducer
	view, err := p.intake.Manifest(at, number)
	if err != nil {
		return nil, mapIntake(err)
	}
	if view.Records > s.cfg.Access.NormalizeSyncRows {
		return nil, refuse(commands.InvalidStage, "run_too_large_for_sync")
	}
	var records []intake.ManifestRecord
	for len(records) < view.Records {
		page, err := p.intake.Records(at, number, len(records), p.inputLimits.Page)
		if err != nil || len(page) == 0 {
			return nil, refuse(commands.DependencyUnavailable)
		}
		records = append(records, page...)
	}
	byArtifact := map[string]map[string]intake.ManifestRecord{}
	var artifacts []string
	for _, record := range records {
		if byArtifact[record.Artifact] == nil {
			byArtifact[record.Artifact] = map[string]intake.ManifestRecord{}
			artifacts = append(artifacts, record.Artifact)
		}
		byArtifact[record.Artifact][record.Locator] = record
	}
	sort.Strings(artifacts)
	total := int64(0)
	for _, id := range artifacts {
		stored, err := p.intake.Artifact(workspace, id)
		if err != nil {
			return nil, mapIntake(err)
		}
		total += stored.Spec.Size
	}
	if total > int64(s.cfg.Access.NormalizeSyncMiB)*mib {
		return nil, refuse(commands.InvalidStage, "run_too_large_for_sync")
	}
	var rows []normalize.Row
	for _, id := range artifacts {
		stored, err := p.intake.Artifact(workspace, id)
		if err != nil {
			return nil, mapIntake(err)
		}
		if at.Provider == focusread.ProviderAWS && !s.currentAWSArtifact(at, stored.Spec) {
			return nil, refuse(commands.InvalidStage, normalize.RecordMismatch)
		}
		if (stored.Spec.Profile == usageProfile15) != (expect.Profile.ID() == usageProfile15) {
			return nil, refuse(commands.InvalidStage, normalize.RecordMismatch)
		}
		if stored.Spec.Role != intake.Original {
			return nil, refuse(commands.PrerequisiteFailed, "derived_rows_unsupported")
		}
		held, err := s.preserve.registry.Artifact(workspace, id)
		if err != nil || held.Spec.Kind != evidence.SourceOriginal || held.Spec.Digest != stored.Spec.Bytes {
			return nil, refuse(commands.InvalidStage, normalize.OriginalsUnavailable)
		}
		data, err := s.preserve.bytesOf(held)
		if err != nil || evidencelink.Digest(data) != stored.Spec.Bytes {
			return nil, refuse(commands.InvalidStage, normalize.OriginalsUnavailable)
		}
		expect.AdmitUnscanned = slices.Contains(stored.Spec.Evaluation, intake.EvaluationUnscanned)
		checked, err := p.checkFile(workspace, id, bytes.NewReader(data), expect)
		if err != nil {
			return nil, refuse(commands.InvalidStage, "original_refused")
		}
		parsed := checked.Rows()
		checked.Wipe()
		if expect.Profile.ID() == usageProfile15 && !p.validUsage15(at, parsed) {
			return nil, refuse(commands.InvalidStage, normalize.RecordMismatch)
		}
		if len(parsed) != len(byArtifact[id]) {
			return nil, refuse(commands.InvalidStage, normalize.RecordMismatch)
		}
		for _, row := range parsed {
			record, found := byArtifact[id][row.Locator]
			if !found {
				return nil, refuse(commands.InvalidStage, normalize.RecordMismatch)
			}
			cells := map[string]normalize.Cell{}
			for name, cell := range row.Cells {
				cells[name] = normalize.Cell{Text: cell.Text, Null: cell.Null}
			}
			rows = append(rows, normalize.Row{Key: normalize.RowKey{Kind: normalize.KeyKind(record.Kind), Document: record.Document, Key: record.Key}, Digest: record.Digest, Cells: cells})
		}
	}
	return rows, nil
}

func (s *Server) runNormalization(ctx commands.Context) (map[string]string, error) {
	p := s.chargeProducer
	f := ctx.Fields
	key := s.mappingKeyOf(ctx)
	number, err := strconv.ParseUint(f["manifest"], 10, 64)
	if err != nil || number == 0 {
		return nil, refuse(commands.InvalidRequest, "manifest")
	}
	expected, ok := parseSums(f["expected"])
	if !ok {
		return nil, refuse(commands.InvalidRequest, "expected")
	}
	adopted, _, err := p.normal.Adoption(ctx.Workspace, key)
	if err != nil {
		return nil, mapNormalize(err)
	}
	if adopted == nil {
		return nil, refuse(commands.InvalidStage, "mapping_not_adopted")
	}
	revision, err := p.normal.Revision(key, adopted.Revision)
	if err != nil {
		return nil, mapNormalize(err)
	}
	allow, ignore := mappedColumns(revision), ignoredColumns(revision)
	cost, currency := f["cost_field"], f["currency_field"]
	profile, _ := p.profileFor(key.SourceVersion)
	expect := sourcefile.Expect{Layout: sourcefile.Cells, Allow: func(name string) bool { return allow[name] }, Ignore: func(name string) bool { return ignore[name] },
		Required: []string{cost, currency}, Amount: cost, Currency: currency, Profile: profile}
	at := intake.Subject{WorkspaceID: ctx.Workspace, Provider: key.Provider, Scope: f["scope"], Period: f["period"]}
	if key.Provider == focusread.ProviderAWS && (s.cfg.Seed != SeedNone || key.SourceVersion != focusExport || cost != focusCostField || currency != focusCurrency || len(ignore) > 0) {
		return nil, refuse(commands.InvalidRequest, "source_version")
	}
	if key.SourceVersion == focusUsage15 && (cost != "BilledCost" || currency != "BillingCurrency" || s.cfg.Seed != SeedSample) {
		return nil, refuse(commands.InvalidRequest, "source_version")
	}
	if s.usageVersionConflict(at, key.SourceVersion == focusUsage15) {
		return nil, refuse(commands.InvalidStage, normalize.RecordMismatch)
	}
	rows, err := s.manifestRows(ctx.Workspace, at, number, expect)
	if err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return nil, refuse(commands.InvalidStage, "no_rows")
	}
	spec := normalize.RunSpec{WorkspaceID: ctx.Workspace, ID: f["run"], Mapping: key, Revision: adopted.Revision, Input: normalize.Input{Scope: at.Scope, Period: at.Period, Manifest: number},
		Rows: len(rows), Chunks: (len(rows) + p.limits.ChunkRows - 1) / p.limits.ChunkRows, Opener: ctx.User}
	target := p.targetFor(key.SourceVersion)
	if target.PeriodStart != "" {
		month, err := time.Parse(normalizePeriodShape, at.Period)
		if err != nil {
			return nil, refuse(commands.InvalidRequest, "period")
		}
		spec.Window = &normalize.Window{From: month, To: month.AddDate(0, 1, 0)}
	}
	if expected != nil {
		spec.Expected = map[string]map[string]string{billingCost(target): expected}
	}
	state, err := p.normal.Open(spec)
	if err != nil {
		return nil, mapNormalize(err)
	}
	if state == normalize.Open {
		for chunk, after := 1, 0; after < len(rows); chunk++ {
			end := min(after+p.limits.ChunkRows, len(rows))
			if _, err := p.normal.Check(ctx.Workspace, spec.ID, chunk, rows[after:end]); err != nil {
				return nil, mapNormalize(err)
			}
			after = end
		}
	}
	fields, err := s.closeRun(ctx.Workspace, spec.ID)
	if err != nil {
		return nil, err
	}
	s.log.Info("normalize_run", "run", spec.ID, "manifest", number, "rows", len(rows), "state", fields["state"], "user", ctx.User)
	return fields, nil
}

func (s *Server) closeRun(workspace, id string) (map[string]string, error) {
	p := s.chargeProducer
	state, reasons, err := p.normal.Close(workspace, id)
	if err != nil {
		if len(reasons) > 0 {
			return nil, refuse(commands.InvalidStage, reasons...)
		}
		return nil, mapNormalize(err)
	}
	view, err := p.normal.Run(workspace, id)
	if err != nil {
		return nil, mapNormalize(err)
	}
	fields := map[string]string{"state": string(state), "run": id}
	if view.Format != nil && view.Billing != nil {
		fields["format"], fields["billing"] = view.Format.Result, view.Billing.Result
	}
	standing, err := p.normal.Standing(workspace, id)
	if err == nil {
		fields["standing"] = string(standing)
	}
	return fields, nil
}

func (s *Server) runCommand(ctx commands.Context, kind string) (map[string]string, error) {
	p := s.chargeProducer
	id := strings.TrimPrefix(ctx.Target, normalizeRunTarget)
	switch kind {
	case normalizationCloseKind:
		return s.closeRun(ctx.Workspace, id)
	case normalizationAbandonKind:
		if err := p.normal.Abandon(ctx.Workspace, id, normalize.AbandonedBy); err != nil {
			return nil, mapNormalize(err)
		}
		return map[string]string{"state": string(normalize.Abandoned), "run": id}, nil
	}
	if err := p.normal.Discard(ctx.Workspace, id, normalize.DiscardReason(ctx.Fields["reason"])); err != nil {
		return nil, mapNormalize(err)
	}
	s.log.Info("normalize_run_discarded", "run", id, "reason", ctx.Fields["reason"], "user", ctx.User)
	return map[string]string{"state": string(normalize.Discarded), "run": id}, nil
}

func (s *Server) countKeyOfRun(workspace, id string) (normalize.CountKey, error) {
	run, err := s.chargeProducer.normal.Run(workspace, id)
	if err != nil {
		return normalize.CountKey{}, mapNormalize(err)
	}
	return normalize.CountKey{Provider: run.Spec.Mapping.Provider, Scope: run.Spec.Input.Scope, Period: run.Spec.Input.Period, Target: run.Spec.Mapping.Target}, nil
}

func (s *Server) mayReplace(user, workspace string) bool {
	return workspace == s.bootWorkspace && s.holdsRight(user, gate.ReplaceNormalizedRuns, s.clock())
}

func (s *Server) replacementCommand(ctx commands.Context, kind string) (map[string]string, error) {
	normal := s.chargeProducer.normal
	id := strings.TrimPrefix(ctx.Target, normalizeRunTarget)
	key, err := s.countKeyOfRun(ctx.Workspace, id)
	if err != nil {
		return nil, err
	}
	switch kind {
	case replaceProposeKind:
		if err := normal.ProposeReplacement(ctx.Workspace, key, id, ctx.User); err != nil {
			return nil, mapNormalize(err)
		}
		return map[string]string{"state": "pending", "run": id}, nil
	case replaceWithdrawKind:
		if err := normal.WithdrawReplacement(ctx.Workspace, key, id, ctx.User); err != nil {
			return nil, mapNormalize(err)
		}
		return map[string]string{"state": "withdrawn", "run": id}, nil
	}
	run, proposer, pending, err := normal.Replacement(ctx.Workspace, key)
	switch {
	case err != nil:
		return nil, mapNormalize(err)
	case !pending || run != id:
		return nil, refuse(commands.InvalidStage)
	case proposer == ctx.User:
		return nil, refuse(commands.SelfApprovalDenied)
	}
	if opened, err := normal.Run(ctx.Workspace, id); err != nil {
		return nil, mapNormalize(err)
	} else if opened.Spec.Opener == ctx.User {
		return nil, refuse(commands.SelfApprovalDenied, "run_opener")
	}
	err = normal.ApproveReplacement(ctx.Workspace, key, id, ctx.User, func(actor string) bool { return s.mayReplace(actor, ctx.Workspace) })
	if errors.Is(err, normalize.ErrRejected) {
		return nil, refuse(commands.ApprovalStale, blockedLostRight)
	}
	if err != nil {
		return nil, mapNormalize(err)
	}
	s.log.Info("normalize_run_replaced", "run", id, "proposer", proposer, "user", ctx.User)
	return map[string]string{"state": "counted", "run": id, "proposer": proposer}, nil
}

func (s *Server) sourceRoleCommand(ctx commands.Context, kind string) (map[string]string, error) {
	f := ctx.Fields
	role := onboarding.Role(f["role"])
	var err error
	if kind == sourceRoleGrantKind {
		err = s.grantSourceRole(ctx.User, normalizeHuman, ctx.Workspace, f["connection"], f["provider"], role, f["holder"], f["holder_kind"])
	} else {
		err = s.withdrawSourceRole(ctx.User, normalizeHuman, ctx.Workspace, f["connection"], role)
	}
	if err != nil {
		return nil, mapNormalize(err)
	}
	s.log.Info("source_role_changed", "kind", kind, "connection", f["connection"], "role", string(role), "user", ctx.User)
	state := "granted"
	if kind == sourceRoleWithdrawKind {
		state = "withdrawn"
	}
	return map[string]string{"state": state, "connection": f["connection"], "role": string(role)}, nil
}

func (s *Server) normalizeDefinitions() []commands.Definition {
	define := func(kind string, refusals []commands.Code, f ...commands.Field) commands.Definition {
		return commands.Definition{ID: normalizeCommand + kind, Permission: commands.Permission{Action: normalizeRights[kind], Kind: gate.InstallationKind},
			Mutating: true, Rationale: true, Fields: f, Refusals: refusals, Handler: normalizeHandler{s: s, kind: kind}}
	}
	id := func(name string) commands.Field { return commands.Field{Name: name, Type: commands.ID, Required: true} }
	integer := func(name string) commands.Field {
		return commands.Field{Name: name, Type: commands.Integer, Required: true}
	}
	enum := func(name string, values ...string) commands.Field {
		return commands.Field{Name: name, Type: commands.Enum, Required: true, Values: values}
	}
	text := func(name string) commands.Field { return commands.Field{Name: name, Type: commands.Text} }
	approvals := []commands.Code{commands.SelfApprovalDenied, commands.ApprovalStale}
	mapping := []commands.Field{id("provider"), id("source_version"), integer("revision")}
	roles := []string{string(onboarding.Setup), string(onboarding.ExportWriter), string(onboarding.CollectorReader)}
	return []commands.Definition{
		define(mappingDeclareKind, []commands.Code{commands.ApprovalStale}, id("provider"), enum("source_version", syntheticCloud, focusExport, focusUsage15), integer("expected"),
			text("ignored_columns")),
		define(mappingAdoptProposeKind, nil, mapping...),
		define(mappingAdoptApproveKind, approvals, mapping...),
		define(mappingAdoptWithdrawKind, nil, mapping...),
		define(normalizationRunKind, []commands.Code{commands.ApprovalStale}, id("run"), id("provider"), id("source_version"), id("scope"), id("period"), integer("manifest"),
			id("cost_field"), id("currency_field"), text("expected")),
		define(normalizationCloseKind, nil),
		define(normalizationAbandonKind, nil),
		define(normalizationDiscardKind, nil, enum("reason", string(normalize.DiscardSuperseded), string(normalize.WrongInput), string(normalize.DiscardedBy))),
		define(replaceProposeKind, nil),
		define(replaceApproveKind, approvals),
		define(replaceWithdrawKind, nil),
		define(sourceRoleGrantKind, nil, id("connection"), id("provider"), enum("role", roles...), id("holder"), enum("holder_kind", normalizeHuman, normalizeService)),
		define(sourceRoleWithdrawKind, nil, id("connection"), enum("role", roles...)),
	}
}

func (s *Server) grantNormalize(user string, now time.Time) error {
	scope := gate.Scope{WorkspaceID: s.Workspace(), Customer: gate.All(), LegalEntity: gate.All(), Contract: gate.All()}
	validity := gate.Validity{NotBefore: now, NotAfter: now.Add(installationGrants)}
	steps := []func() error{}
	for _, right := range gate.NormalizeRights() {
		terms := gate.Terms{Action: right, Kind: gate.InstallationKind, Period: gate.AnyPeriod(), Scope: scope}
		steps = append(steps, func() error {
			if err := s.admin.AddGrant(gate.Grant{ID: "normalize-" + string(right) + "-console", ClientID: ConsoleClient, Terms: terms, Validity: validity}); !errors.Is(err, gate.ErrConflict) {
				return err
			}
			return nil
		}, func() error {
			return s.admin.AddGrant(gate.Grant{ID: "normalize-" + string(right) + "-" + user, SubjectID: user, Terms: terms, Validity: validity})
		})
	}
	return run(steps...)
}

func (s *Server) seedNormalizeGrants(now time.Time) error {
	return run(func() error { return s.grantNormalize(SampleAdmin, now) }, func() error { return s.grantNormalize(SampleAdmin2, now) })
}

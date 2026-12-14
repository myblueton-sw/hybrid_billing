package server

import (
	"strconv"

	"github.com/myblueton-sw/hybrid_billing/modules/commands"
	"github.com/myblueton-sw/hybrid_billing/modules/exports"
	"github.com/myblueton-sw/hybrid_billing/modules/gate"
	"github.com/myblueton-sw/hybrid_billing/modules/identity"
)

const (
	exportCommandGenerate = "export.generate"
	exportCommandConfirm  = "export.confirm"
)

type exportGenerateHandler struct{ s *Server }

type exportConfirmHandler struct{ s *Server }

func (s *Server) exportDefinitions() []commands.Definition {
	return []commands.Definition{
		{ID: exportCommandGenerate, Permission: commands.Permission{Action: gate.OperateClosing, Kind: gate.InstallationKind}, Mutating: true, Rationale: true,
			Fields: []commands.Field{{Name: "document_digest", Type: commands.ID, Required: true}}, Refusals: []commands.Code{commands.EvidenceStale}, Reasons: exportsReasons,
			Handler: exportGenerateHandler{s: s}},
		{ID: exportCommandConfirm, Permission: commands.Permission{Action: gate.ApproveClosing, Kind: gate.InstallationKind}, Mutating: true, Rationale: true,
			Fields: []commands.Field{{Name: "data_digest", Type: commands.ID, Required: true}}, Refusals: []commands.Code{commands.EvidenceStale, commands.SelfApprovalDenied},
			Reasons: exportsReasons, Handler: exportConfirmHandler{s: s}},
	}
}

func (h exportGenerateHandler) Resolve(workspace, target string) (commands.Target, commands.Resolution) {
	s := h.s
	if workspace != s.bootWorkspace || !closingID(target) {
		return commands.Target{}, commands.NotFound
	}
	if !s.exportsUsable() || !s.closingUsable() {
		return commands.Target{}, commands.Unavailable
	}
	if s.cfg.Seed != SeedSample {
		return commands.Target{Revision: s.Revision(), Key: target}, commands.Found
	}
	a := s.financialIssuance
	if a == nil {
		return commands.Target{}, commands.NotFound
	}
	if owned, ok := a.drafts[target]; !ok || owned.Workspace != workspace {
		return commands.Target{}, commands.NotFound
	}
	return commands.Target{Revision: s.Revision(), Key: target}, commands.Found
}

func (h exportGenerateHandler) Apply(ctx commands.Context) (commands.Outcome, error) {
	s := h.s
	host := s.exportFiles
	if !s.exportsUsable() || !s.closingUsable() {
		return commands.Outcome{}, refuse(commands.DependencyUnavailable)
	}
	if s.answer.Kind() != identity.Human {
		return commands.Outcome{}, refuse(commands.PermissionDenied)
	}
	a := s.financialIssuance
	if s.cfg.Seed != SeedSample || a == nil {
		return commands.Outcome{}, refuse(commands.UnsupportedCapability)
	}
	ws, id, user := ctx.Workspace, ctx.Target, ctx.User
	owned, ok := a.drafts[id]
	if !ok || owned.Workspace != ws {
		return commands.Outcome{}, refuse(commands.PermissionDenied)
	}
	origin, err := draftOriginSource(owned)
	if err != nil {
		return commands.Outcome{}, refuse(commands.EvidenceStale)
	}
	period, contract := origin.Basis.Period, origin.Basis.Contract.ContractID
	cycle := closingCyclePrefix + period
	if s.closingCycleSeq(ws, cycle) == 0 {
		return commands.Outcome{}, refuse(commands.PrerequisiteFailed, reasonIssueNotRecorded)
	}
	if err := s.issuedDocument(ws, user, cycle, period, contract, id, ctx.Fields["document_digest"]); err != nil {
		return commands.Outcome{}, err
	}
	recorded, err := s.issueRecorded(ws, cycle, period, contract, id)
	if err != nil {
		return commands.Outcome{}, err
	}
	if !recorded {
		return commands.Outcome{}, refuse(commands.PrerequisiteFailed, reasonIssueNotRecorded)
	}
	p, err := a.retainedDraft(ws, id)
	if err != nil {
		return commands.Outcome{}, err
	}
	src, err := s.exportSourceOf(ws, p, origin)
	if err != nil {
		return commands.Outcome{}, err
	}
	key := [2]string{ws, src.record.ID}
	if host.meta[key] != nil {
		art, err := host.registry.ArtifactOf(ws, src.record.ID)
		if err != nil {
			return commands.Outcome{}, refuse(commands.DependencyUnavailable)
		}
		return s.exportGenerated(art, host.meta[key], "existing")
	}
	profile, err := exportsDecimalProfile()
	if err != nil {
		return commands.Outcome{}, err
	}
	rec := exportRecord{V: exportsRecordVersion, Op: exportsOpGenerate, Workspace: ws, Actor: user, At: exportsAtBound, Rationale: ctx.Rationale,
		Export: src.record.ID, Document: id, DocumentDigest: src.digest, ReviewDigest: src.review, DocumentTotal: src.total, Contract: src.contract,
		Request: &src.record, Generator: exportsGenerator, Schema: exportsSchema, Profile: profile.ID(), ProfileRevision: profile.Revision(),
		Data: placeholderDigest(), Inputs: placeholderDigest(), Files: exportPlaceholderFiles(src.record.ID)}
	fits, err := host.fits(rec, ws, true)
	if err != nil || !fits {
		return commands.Outcome{}, refuse(commands.PrerequisiteFailed, reasonExportLimit)
	}
	rec.At = host.stamp(s.clock()).Format(exportsTimeFormat)
	art, err := host.registry.Generate(ws, src.request, exports.Actor{ID: user, Kind: exports.KindHuman})
	if err != nil {
		return commands.Outcome{}, exportsRefusal(err)
	}
	rec.Data, rec.Inputs, rec.Files = art.Data, art.Inputs, exportFilesOf(art.Files)
	if err := host.append(rec); err != nil {
		s.log.Error("exports journal append failed", "export", rec.Export, "error", err)
		return commands.Outcome{}, refuse(commands.DependencyUnavailable)
	}
	host.remember(ws, rec, art)
	s.log.Info("export_generated", "export", rec.Export, "document", id, "user", user)
	return s.exportGenerated(art, host.meta[key], "generated")
}

func placeholderDigest() string { return exportPlaceholderFiles("")[0].SHA256 }

func (s *Server) exportGenerated(art exports.Artifact, m *exportMeta, outcome string) (commands.Outcome, error) {
	totals, ok := exportTotals(art)
	if !ok {
		return commands.Outcome{}, refuse(commands.DependencyUnavailable)
	}
	fields := map[string]string{"export": art.Request.ID, "outcome": outcome, "state": exportStateOf(art), "document": m.document, "currency": art.Request.Spec.Currency,
		"net": totals.net, "tax": totals.tax, "total": totals.total, "rows": strconv.Itoa(len(art.Request.Spec.Lines)), "data_digest": art.Data}
	for _, f := range art.Files {
		fields[exportFileRole(art.Request.ID, f.Name)+"_digest"] = f.Digest
	}
	return commands.Outcome{ResultRevision: s.Next(), BusinessState: exportStateOf(art), Fields: fields}, nil
}

func exportFileRole(id, name string) string {
	switch name {
	case id + ".xlsx":
		return "xlsx"
	case id + ".detail.csv":
		return "detail"
	}
	return "machine"
}

func exportStateOf(art exports.Artifact) string {
	if art.Confirmed != nil {
		return exportsStateConfirmed
	}
	return exportsStateAwaiting
}

func (h exportConfirmHandler) Resolve(workspace, target string) (commands.Target, commands.Resolution) {
	s := h.s
	if workspace != s.bootWorkspace || !closingID(target) {
		return commands.Target{}, commands.NotFound
	}
	if !s.exportsUsable() {
		return commands.Target{}, commands.Unavailable
	}
	if s.exportFiles.meta[[2]string{workspace, target}] == nil {
		return commands.Target{}, commands.NotFound
	}
	return commands.Target{Revision: s.Revision(), Key: target}, commands.Found
}

func (h exportConfirmHandler) Apply(ctx commands.Context) (commands.Outcome, error) {
	s := h.s
	host := s.exportFiles
	if !s.exportsUsable() || !s.closingUsable() {
		return commands.Outcome{}, refuse(commands.DependencyUnavailable)
	}
	if s.answer.Kind() != identity.Human {
		return commands.Outcome{}, refuse(commands.PermissionDenied)
	}
	ws, id, user := ctx.Workspace, ctx.Target, ctx.User
	m := host.meta[[2]string{ws, id}]
	art, err := host.registry.ArtifactOf(ws, id)
	if m == nil || err != nil {
		return commands.Outcome{}, refuse(commands.PermissionDenied)
	}
	if ctx.Fields["data_digest"] != art.Data {
		return commands.Outcome{}, refuse(commands.EvidenceStale)
	}
	if art.Confirmed != nil {
		if art.Confirmed.Actor == user {
			return exportConfirmed(s, art), nil
		}
		return commands.Outcome{}, refuse(commands.PrerequisiteFailed, reasonExportConfirmed)
	}
	if art.Volatile.Actor == user {
		return commands.Outcome{}, refuse(commands.SelfApprovalDenied)
	}
	state, err := s.exportDocumentState(ws, m, art.Request.Spec.Period)
	if err != nil {
		return commands.Outcome{}, refuse(commands.DependencyUnavailable)
	}
	switch state {
	case exportsDocUnavailable:
		return commands.Outcome{}, refuse(commands.PrerequisiteFailed, reasonDocumentUnavailable)
	case exportsDocNotCurrent:
		return commands.Outcome{}, refuse(commands.PrerequisiteFailed, reasonDocumentNotCurrent)
	}
	rec := exportRecord{V: exportsRecordVersion, Op: exportsOpConfirm, Workspace: ws, Actor: user, At: exportsAtBound, Rationale: ctx.Rationale, Export: id, Data: art.Data}
	fits, err := host.fits(rec, ws, false)
	if err != nil || !fits {
		return commands.Outcome{}, refuse(commands.PrerequisiteFailed, reasonExportLimit)
	}
	rec.At = host.stamp(s.clock()).Format(exportsTimeFormat)
	confirmed, err := host.registry.Confirm(ws, id, exports.Actor{ID: user, Kind: exports.KindHuman})
	if err != nil {
		return commands.Outcome{}, exportsRefusal(err)
	}
	if err := host.append(rec); err != nil {
		s.log.Error("exports journal append failed", "export", id, "error", err)
		return commands.Outcome{}, refuse(commands.DependencyUnavailable)
	}
	s.log.Info("export_confirmed", "export", id, "user", user)
	return exportConfirmed(s, confirmed), nil
}

func exportConfirmed(s *Server, art exports.Artifact) commands.Outcome {
	return commands.Outcome{ResultRevision: s.Next(), BusinessState: exportsStateConfirmed, Fields: map[string]string{"export": art.Request.ID, "state": exportsStateConfirmed,
		"confirmed_by": art.Confirmed.Actor, "confirmed_at": art.Confirmed.At.Format(exportsTimeFormat), "data_digest": art.Data}}
}

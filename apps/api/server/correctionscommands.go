package server

import (
	"errors"
	"reflect"

	"github.com/myblueton-sw/hybrid_billing/modules/commands"
	"github.com/myblueton-sw/hybrid_billing/modules/corrections"
	"github.com/myblueton-sw/hybrid_billing/modules/gate"
	"github.com/myblueton-sw/hybrid_billing/modules/identity"
)

const correctionCommand = "correction."

var correctionCommandOrder = []string{recordCorrectionRequest, recordCorrectionApprove, recordCorrectionWithdraw}

var correctionReasons = []string{reasonCorrectionApplied, reasonCorrectionPending, reasonCreditUsed, reasonDocumentNotEvidence, reasonDocumentNotIssued, "limit",
	reasonLineExceeds, reasonLineUnknown, reasonNotRequested, reasonNotRequester, reasonOriginalReplaced, reasonReplacementInUse, reasonReplacementMismatch,
	reasonReplacementCurrent, reasonReplacementIssued, reasonRunNotClosed, reasonScaleMismatch}

var correctionSeparation = map[string]string{
	correctionCommand + recordCorrectionApprove:  "approve by another member with approve_closing and issuance draft inspect; the approver must not be the requester, the approver of the original document, or the submitter or approver of the replacement (self_approval_denied); approval records the credit note and the replacement link in one record",
	correctionCommand + recordCorrectionWithdraw: "only the requester withdraws a requested correction (not_requester)",
}

var correctionBodies = map[string]string{
	correctionCommand + recordCorrectionRequest: `lines (kind credit only): JSON array of {"line":index into the original's lines,"amount":decimal greater than zero with at most the original's scale}, 1 to 200 entries, no repeated index; a reissue sends replacement and replacement_digest and no lines`,
}

var correctionRights = map[string]gate.Action{recordCorrectionRequest: gate.OperateClosing, recordCorrectionApprove: gate.ApproveClosing, recordCorrectionWithdraw: gate.OperateClosing}

var correctionModuleReasons = []string{corrections.ReasonLateSource, corrections.ReasonRetroactive, corrections.ReasonQuantityError, corrections.ReasonPriceError, corrections.ReasonOther}

type correctionHandler struct {
	s    *Server
	kind string
}

type correctionLineField struct {
	Line   int    `json:"line"`
	Amount string `json:"amount"`
}

func correctionFields(kind string) []commands.Field {
	switch kind {
	case recordCorrectionRequest:
		return []commands.Field{{Name: "original", Type: commands.ID, Required: true}, {Name: "original_digest", Type: commands.ID, Required: true},
			{Name: "kind", Type: commands.Enum, Required: true, Values: []string{correctionKindCredit, correctionKindReissue}},
			{Name: "reason", Type: commands.Enum, Required: true, Values: correctionModuleReasons}, {Name: "evidence", Type: commands.ID, Required: true},
			{Name: "lines", Type: commands.Text}, {Name: "replacement", Type: commands.ID}, {Name: "replacement_digest", Type: commands.ID}}
	case recordCorrectionApprove:
		return []commands.Field{{Name: "digest", Type: commands.ID, Required: true}}
	}
	return []commands.Field{}
}

func (s *Server) correctionDefinitions() []commands.Definition {
	out := []commands.Definition{}
	for _, kind := range correctionCommandOrder {
		var refusals []commands.Code
		switch kind {
		case recordCorrectionRequest:
			refusals = []commands.Code{commands.EvidenceStale}
		case recordCorrectionApprove:
			refusals = []commands.Code{commands.SelfApprovalDenied, commands.EvidenceStale}
		}
		out = append(out, commands.Definition{ID: correctionCommand + kind, Permission: commands.Permission{Action: correctionRights[kind], Kind: gate.InstallationKind},
			Mutating: true, Rationale: true, Fields: correctionFields(kind), Refusals: refusals, Reasons: correctionReasons, Handler: correctionHandler{s: s, kind: kind}})
	}
	return out
}

func (h correctionHandler) Resolve(workspace, target string) (commands.Target, commands.Resolution) {
	s := h.s
	if workspace != s.bootWorkspace || !validRequestID(target) || len(target) > correctionIDMax {
		return commands.Target{}, commands.NotFound
	}
	if !s.correctionsUsable() {
		return commands.Target{}, commands.Unavailable
	}
	if h.kind != recordCorrectionRequest && s.corrections.entry(workspace, target) == nil {
		return commands.Target{}, commands.NotFound
	}
	return commands.Target{Revision: s.Revision(), Key: target}, commands.Found
}

func (h correctionHandler) Apply(ctx commands.Context) (commands.Outcome, error) {
	s := h.s
	if !s.correctionsUsable() {
		return commands.Outcome{}, refuse(commands.DependencyUnavailable)
	}
	if s.answer.Kind() != identity.Human {
		return commands.Outcome{}, refuse(commands.PermissionDenied)
	}
	host := s.corrections
	rec := correctionRecord{V: correctionRecordVersion, Op: h.kind, Workspace: ctx.Workspace, Actor: ctx.User, Rationale: ctx.Rationale, ID: ctx.Target}
	var e *correctionEntry
	var err error
	repeat := false
	switch h.kind {
	case recordCorrectionRequest:
		e, repeat, err = h.request(ctx, &rec)
	case recordCorrectionApprove:
		e, repeat, err = h.approve(ctx, &rec)
	case recordCorrectionWithdraw:
		e, repeat, err = h.withdraw(ctx, &rec)
	}
	if err != nil {
		if host.failed {
			s.log.Error("corrections_journal_failed", "kind", h.kind, "error", err.Error())
			return commands.Outcome{}, refuse(commands.DependencyUnavailable)
		}
		var failure *commands.Failure
		if errors.As(err, &failure) {
			return commands.Outcome{}, err
		}
		return commands.Outcome{}, refuse(commands.DependencyUnavailable)
	}
	if !repeat {
		if err := host.append(rec); err != nil {
			s.log.Error("corrections_journal_failed", "kind", h.kind, "error", err.Error())
			return commands.Outcome{}, refuse(commands.DependencyUnavailable)
		}
		s.log.Info("correction_command", "kind", h.kind, "target", ctx.Target, "state", e.state, "user", ctx.User)
	}
	return commands.Outcome{ResultRevision: s.Next(), BusinessState: e.state, Fields: correctionOutcome(e)}, nil
}

func correctionOutcome(e *correctionEntry) map[string]string {
	fields := map[string]string{"correction": e.request.ID, "state": e.state, "kind": e.request.Kind, "original": e.request.Original.Draft, "target": e.target,
		"difference": e.difference, "digest": e.digest}
	if e.credit != nil {
		fields["credit_note"], fields["credit_total"] = e.credit.ID, e.credit.Total
	}
	if e.request.Replacement != nil {
		fields["replacement"] = e.request.Replacement.Draft
	}
	return fields
}

func (h correctionHandler) stamp(rec *correctionRecord) {
	host := h.s.corrections
	now := h.s.clock().UTC().Round(0)
	if now.Before(host.at) {
		now = host.at
	}
	host.at = now
	rec.At = now.Format(correctionTimeFormat)
}

func correctionLines(text string) ([]correctionLineRecord, bool) {
	var given []correctionLineField
	if !costPoolJSON(text, &given) {
		return nil, false
	}
	out := []correctionLineRecord{}
	for _, line := range given {
		out = append(out, correctionLineRecord{Line: line.Line, Amount: line.Amount})
	}
	return out, true
}

func (h correctionHandler) request(ctx commands.Context, rec *correctionRecord) (*correctionEntry, bool, error) {
	host, f := h.s.corrections, ctx.Fields
	rec.Kind, rec.Reason, rec.Evidence = f["kind"], f["reason"], f["evidence"]
	switch rec.Kind {
	case correctionKindCredit:
		if f["lines"] == "" || f["replacement"] != "" || f["replacement_digest"] != "" {
			return nil, false, refuse(commands.InvalidRequest, "lines")
		}
		lines, ok := correctionLines(f["lines"])
		if !ok || len(lines) == 0 || len(lines) > correctionLinesMax {
			return nil, false, refuse(commands.InvalidRequest, "lines")
		}
		rec.Lines = lines
	case correctionKindReissue:
		if f["lines"] != "" || f["replacement"] == "" || f["replacement_digest"] == "" {
			return nil, false, refuse(commands.InvalidRequest, "replacement")
		}
	}
	if e := host.entry(ctx.Workspace, ctx.Target); e != nil {
		r := e.request
		same := r.Actor == ctx.User && r.Kind == rec.Kind && r.Reason == rec.Reason && r.Evidence == rec.Evidence && r.Original.Draft == f["original"] &&
			r.Original.DraftDigest == f["original_digest"] && correctionDraftOf(r.Replacement) == f["replacement"] && correctionDigestOf(r.Replacement) == f["replacement_digest"] &&
			reflect.DeepEqual(r.Lines, rec.Lines)
		if !same {
			return nil, false, refuse(commands.InvalidStage)
		}
		return e, true, nil
	}
	original, issued, err := host.live.document(ctx.Workspace, ctx.User, f["original"])
	if err != nil {
		return nil, false, err
	}
	if original.DraftDigest != f["original_digest"] {
		return nil, false, refuse(commands.EvidenceStale)
	}
	if !issued {
		return nil, false, correctionRefuse(reasonDocumentNotIssued)
	}
	if st := host.space(ctx.Workspace).docs[original.Draft]; st == nil || st.depth == 0 {
		reason, err := host.live.root(ctx.Workspace, original)
		if err != nil {
			return nil, false, err
		}
		if reason != "" {
			return nil, false, correctionRefuse(reason)
		}
	}
	rec.Original = &original
	if rec.Kind == correctionKindReissue {
		replacement, err := h.replacement(ctx.Workspace, ctx.User, f["replacement"], f["replacement_digest"], nil)
		if err != nil {
			return nil, false, err
		}
		rec.Replacement = &replacement
		if original.TaxBasis != nil {
			st := host.space(ctx.Workspace).docs[original.Draft]
			if st == nil {
				st = newCorrectionDocState(original, original.Draft, 0)
			}
			rec.Reversal = st.creditReversal()
		}
	}
	h.stamp(rec)
	if original.TaxBasis != nil && original.TaxBasis.External != "" {
		proof, ok := host.creditEvidence(*rec)
		if !ok {
			return nil, false, refuse(commands.EvidenceStale)
		}
		rec.ERPProof = &proof
	}
	if _, err := encodeCorrectionRecord(*rec); err != nil {
		return nil, false, refuse(commands.InvalidRequest)
	}
	e, err := host.apply(*rec, false)
	return e, false, err
}

func (h correctionHandler) replacement(workspace, actor, id, digest string, recorded *correctionDoc) (correctionDoc, error) {
	host := h.s.corrections
	r, issued, err := host.live.document(workspace, actor, id)
	if err != nil {
		return correctionDoc{}, err
	}
	if r.DraftDigest != digest || recorded != nil && !reflect.DeepEqual(r, *recorded) {
		return correctionDoc{}, refuse(commands.EvidenceStale)
	}
	if !issued {
		return correctionDoc{}, correctionRefuse(reasonReplacementIssued)
	}
	current, err := host.live.current(workspace, r)
	if err != nil {
		return correctionDoc{}, err
	}
	if !current {
		return correctionDoc{}, correctionRefuse(reasonReplacementCurrent)
	}
	used, err := host.live.evidence(workspace, r)
	if err != nil {
		return correctionDoc{}, err
	}
	if used {
		return correctionDoc{}, correctionRefuse(reasonReplacementInUse)
	}
	return r, nil
}

func (h correctionHandler) approve(ctx commands.Context, rec *correctionRecord) (*correctionEntry, bool, error) {
	host := h.s.corrections
	e := host.entry(ctx.Workspace, ctx.Target)
	rec.Digest = ctx.Fields["digest"]
	switch {
	case e.state == correctionStateApplied && e.approver == ctx.User && e.digest == rec.Digest:
		return e, true, nil
	case e.state == correctionStateApplied:
		return nil, false, correctionRefuse(reasonCorrectionApplied)
	case e.state != correctionStateRequested:
		return nil, false, correctionRefuse(reasonNotRequested)
	case !correctionSeparated(e, ctx.User):
		return nil, false, refuse(commands.SelfApprovalDenied)
	case rec.Digest != e.digest:
		return nil, false, refuse(commands.EvidenceStale)
	}
	recorded := *e.request.Original
	original, issued, err := host.live.document(ctx.Workspace, ctx.User, recorded.Draft)
	if err != nil {
		return nil, false, err
	}
	if !issued {
		return nil, false, correctionRefuse(reasonDocumentNotIssued)
	}
	if !reflect.DeepEqual(original, recorded) {
		return nil, false, refuse(commands.EvidenceStale)
	}
	if st := host.spaces[ctx.Workspace].docs[recorded.Draft]; st != nil && st.depth == 0 {
		reason, err := host.live.root(ctx.Workspace, original)
		if err != nil {
			return nil, false, err
		}
		if reason != "" {
			return nil, false, correctionRefuse(reasonDocumentNotEvidence)
		}
	}
	if r := e.request.Replacement; r != nil {
		if _, err := h.replacement(ctx.Workspace, ctx.User, r.Draft, r.DraftDigest, r); err != nil {
			return nil, false, err
		}
	}
	h.stamp(rec)
	e, err = host.apply(*rec, false)
	if err != nil {
		return nil, false, err
	}
	rec.Credit = e.credit
	return e, false, nil
}

func (h correctionHandler) withdraw(ctx commands.Context, rec *correctionRecord) (*correctionEntry, bool, error) {
	host := h.s.corrections
	e := host.entry(ctx.Workspace, ctx.Target)
	if e.state == correctionStateWithdrawn && e.request.Actor == ctx.User {
		return e, true, nil
	}
	h.stamp(rec)
	e, err := host.apply(*rec, false)
	return e, false, err
}

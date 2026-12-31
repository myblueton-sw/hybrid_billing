package server

import (
	"encoding/json"
	"errors"
	"github.com/myblueton-sw/hybrid_billing/modules/adjustments"
	"maps"
	"regexp"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/myblueton-sw/hybrid_billing/modules/appendjournal"
	"github.com/myblueton-sw/hybrid_billing/modules/commands"
	"github.com/myblueton-sw/hybrid_billing/modules/gate"
	"github.com/myblueton-sw/hybrid_billing/modules/identity"
)

type adjustmentHandler struct {
	s  *Server
	op string
}

var adjustmentFields = map[string][]commands.Field{
	"retire_request": {{Name: "subject", Type: commands.ID, Required: true}, {Name: "request", Type: commands.ID, Required: true}},
	"retire_approve": {{Name: "subject", Type: commands.ID, Required: true}, {Name: "request", Type: commands.ID, Required: true}, {Name: "request_digest", Type: commands.ID, Required: true}},
	"retire_cancel":  {{Name: "subject", Type: commands.ID, Required: true}, {Name: "request", Type: commands.ID, Required: true}, {Name: "request_digest", Type: commands.ID, Required: true}},
	"open":           {{Name: "candidate", Type: commands.ID, Required: true}, {Name: "candidate_digest", Type: commands.ID, Required: true}, {Name: "replaces", Type: commands.ID}, {Name: "replaces_subject", Type: commands.ID}},
	"add":            {{Name: "revision", Type: commands.ID, Required: true}, {Name: "alias", Type: commands.Text}, {Name: "input_rate", Type: commands.Text}, {Name: "input_basis", Type: commands.Enum, Values: []string{"percent", "scope", "base_line", "base_scope"}}, {Name: "entry", Type: commands.ID, Required: true}, {Name: "kind", Type: commands.Enum, Values: []string{"fixed", "target_total", "quantity"}, Required: true}, {Name: "line", Type: commands.ID}, {Name: "amount", Type: commands.Text}, {Name: "target", Type: commands.Text}, {Name: "reason", Type: commands.Enum, Values: []string{"source_error", "contract_term", "goodwill", "rounding", "measurement", "other"}, Required: true}, {Name: "evidence", Type: commands.Text, Required: true}, {Name: "finding", Type: commands.ID}, {Name: "from", Type: commands.ID}, {Name: "to", Type: commands.ID}},
	"remove":         {{Name: "revision", Type: commands.ID, Required: true}, {Name: "entry", Type: commands.ID, Required: true}},
	"submit":         {{Name: "revision", Type: commands.ID, Required: true}, {Name: "digest", Type: commands.ID, Required: true}},
	"release":        {{Name: "revision", Type: commands.ID, Required: true}, {Name: "subject", Type: commands.ID, Required: true}},
	"withdraw":       {{Name: "revision", Type: commands.ID, Required: true}},
	"decline":        {{Name: "revision", Type: commands.ID, Required: true}},
}

var adjustmentRate = regexp.MustCompile(`^(0|[1-9][0-9]{0,29})([.][0-9]{1,4})?$`)

func validEntryMetadata(f map[string]string) bool {
	if alias, ok := f["alias"]; ok {
		if alias == "" || !utf8.ValidString(alias) || utf8.RuneCountInString(alias) > 48 || alias != strings.TrimSpace(alias) || strings.IndexFunc(alias, func(c rune) bool { return !unicode.IsPrint(c) }) >= 0 {
			return false
		}
	}
	rate, hasRate := f["input_rate"]
	basis, hasBasis := f["input_basis"]
	if !hasRate && !hasBasis {
		return true
	}
	if f["kind"] != "fixed" || !adjustmentRate.MatchString(rate) || strings.Trim(rate, "0.") == "" || (basis != "percent" && basis != "scope" && basis != "base_line" && basis != "base_scope") {
		return false
	}
	id := f["entry"]
	if strings.HasPrefix(id, "discount-ri-") || strings.HasPrefix(id, "discount-sp-") {
		return (basis == "percent" || basis == "base_line") && strings.HasPrefix(f["amount"], "-")
	}
	return strings.HasPrefix(id, "discount-general-") && strings.HasPrefix(f["amount"], "-") || strings.HasPrefix(id, "once-") && !strings.HasPrefix(f["amount"], "-")
}

func validAdjustmentFields(op string, f map[string]string) bool {
	if op == "add" && !validEntryMetadata(f) {
		return false
	}
	fields, ok := adjustmentFields[op]
	if !ok {
		return false
	}
	count := 0
	for _, field := range fields {
		if field.Required && f[field.Name] == "" {
			return false
		}
		if _, found := f[field.Name]; found {
			count++
		}
	}
	return count == len(f)
}
func (s *Server) adjustmentDefinitions() []commands.Definition {
	out := []commands.Definition{}
	for _, op := range []string{"open", "add", "remove", "submit", "release", "withdraw", "decline", "retire_request", "retire_approve", "retire_cancel"} {
		right := gate.OperateClosing
		codes := []commands.Code{commands.EvidenceStale}
		if op == "release" || op == "decline" || op == "retire_approve" {
			right = gate.ApproveClosing
			codes = append(codes, commands.SelfApprovalDenied)
		}
		out = append(out, commands.Definition{ID: "adjustment." + op, Permission: commands.Permission{Action: right, Kind: gate.InstallationKind}, Mutating: true, Rationale: true, Fields: adjustmentFields[op], Refusals: codes, Reasons: strings.Fields(adjustmentReasons[op]), Handler: adjustmentHandler{s, op}})
	}
	return out
}
func (h adjustmentHandler) Resolve(ws, id string) (commands.Target, commands.Resolution) {
	if ws != h.s.bootWorkspace || !validRequestID(id) || len(id) > 100 {
		return commands.Target{}, commands.NotFound
	}
	if !h.s.adjustments.usable() {
		return commands.Target{}, commands.Unavailable
	}
	if h.op != "open" && h.s.adjustments.entry(ws, id) == nil {
		return commands.Target{}, commands.NotFound
	}
	return commands.Target{Revision: h.s.Revision(), Key: id}, commands.Found
}
func (e *adjustmentHistory) repeat(r adjustmentRecord) map[string]string {
	for i, prior := range e.records {
		if prior.Op == r.Op && prior.Actor == r.Actor && prior.Rationale == r.Rationale && maps.Equal(prior.Fields, r.Fields) {
			return maps.Clone(e.results[i])
		}
	}
	return nil
}
func (h adjustmentHandler) Apply(ctx commands.Context) (commands.Outcome, error) {
	s := h.s
	if !s.adjustments.usable() {
		return commands.Outcome{}, refuse(commands.DependencyUnavailable)
	}
	if s.answer.Kind() != identity.Human || ctx.Workspace != s.bootWorkspace {
		return commands.Outcome{}, refuse(commands.PermissionDenied)
	}
	r := adjustmentRecord{V: 1, Workspace: ctx.Workspace, ID: ctx.Target, Op: h.op, Actor: ctx.User, At: s.clock().UTC().Round(0), Rationale: ctx.Rationale, Fields: maps.Clone(ctx.Fields)}
	if r.At.Before(s.adjustments.at) {
		r.At = s.adjustments.at
	}
	result, err := s.runAdjustment(r)
	if err != nil {
		return commands.Outcome{}, err
	}
	return commands.Outcome{BusinessState: result["state"], ResultRevision: s.Next(), Fields: result}, nil
}
func (s *Server) runAdjustment(r adjustmentRecord) (map[string]string, error) {
	h := s.adjustments
	ws, id, op, f := r.Workspace, r.ID, r.Op, r.Fields
	if !validAdjustmentFields(op, f) {
		return nil, refuse(commands.InvalidRequest)
	}
	e := h.entry(ws, id)
	if e != nil {
		if got := e.repeat(r); got != nil {
			return got, nil
		}
		if op == "open" {
			return nil, refuse(commands.InvalidStage)
		}
		if op == "release" && e.view.State == adjustments.StateReleased {
			return nil, correctionRefuse("already_released")
		}
		for _, prior := range e.records {
			if prior.Op == op && (op == "add" && prior.Fields["entry"] == f["entry"] || op == "submit" && prior.Actor == r.Actor && prior.Fields["revision"] == f["revision"] || op == "remove" && prior.Fields["entry"] == f["entry"] && prior.Fields["revision"] == f["revision"]) {
				return nil, refuse(commands.InvalidStage)
			}
		}
	} else if op != "open" {
		return nil, refuse(commands.PermissionDenied)
	}
	if op == "add" && !currentRateBasis(f) {
		return nil, refuse(commands.InvalidRequest)
	}
	if op == "add" && f["line"] == monthlyDocumentLine {
		return nil, correctionRefuse("line_unknown")
	}
	if strings.HasPrefix(op, "retire_") {
		return s.resolveAdjustment(e, r)
	}
	if op != "withdraw" && op != "decline" {
		run, digest := f["candidate"], f["candidate_digest"]
		if e != nil {
			v := e.view
			run, digest = v.Draft.Base.Run, v.Draft.Base.Digest
			rev, err := strconv.Atoi(f["revision"])
			if err != nil || rev <= 0 || strconv.Itoa(rev) != f["revision"] {
				return nil, refuse(commands.InvalidRequest)
			}
			if op == "submit" {
				check := adjustmentCheck(v, rev, f["digest"])
				r.Check = &check
			}
			if op == "release" {
				q, err := e.releaseInput(r)
				if err != nil {
					return nil, err
				}
				a := q.Approvers[0]
				if err := h.registry.Ready(ws, id, q, a); err != nil {
					return nil, adjustmentFailure(err, op)
				}
				if e.involved(r.Actor) {
					return nil, refuse(commands.SelfApprovalDenied)
				}
			}
		}
		c, err := s.adjustmentCandidate(ws, run, digest)
		if err != nil {
			return nil, err
		}
		if e != nil {
			if err := s.checkReplacement(ws, e.view.Draft, e.records[0].Fields); err != nil {
				return nil, err
			}
		}
		if op == "open" || op == "release" {
			if s.adjustmentPrepared(ws, c) || s.selfReserved(ws, c) {
				return nil, correctionRefuse("base_consumed")
			}
			c = s.replayERP(c)
			if c.Digest != digest {
				return nil, refuse(commands.EvidenceStale)
			}
		}
		if op == "release" {
			if err := s.adjustmentPreflight(ws, e, c); err != nil {
				return nil, err
			}
			r.Proof = e.proof()
		}
		if op == "open" {
			r.Draft, err = adjustmentDraft(id, c)
			if err != nil {
				return nil, err
			}
			if err := s.checkReplacement(ws, *r.Draft, f); err != nil {
				return nil, err
			}
			r.Profile = c.Envelope.Input.Normalized.Binding.BillingProfile
			if fx := c.Envelope.Input.FX; fx != nil {
				r.Snapshot = fx.Snapshot
			}
		}
	}
	return s.persistAdjustment(r)
}
func (s *Server) persistAdjustment(r adjustmentRecord) (map[string]string, error) {
	h := s.adjustments
	data, err := json.Marshal(r)
	reserve := h.pending
	switch r.Op {
	case "open":
		reserve++
	case "withdraw", "decline", "release":
		reserve--
	}
	for _, e := range h.entries {
		if e.active() {
			reserve += 2
			if e.retirement != nil {
				reserve--
			}
		}
	}
	switch r.Op {
	case "release":
		reserve += 2
	case "retire_cancel":
		reserve++
	case "retire_request":
		if h.entry(r.Workspace, r.ID).retirement == nil {
			reserve--
		}
	case "retire_approve":
		reserve--
	}
	if err != nil || len(data) > appendjournal.MaxLine-256 || h.journal.Size()+int64(len(data)+256+reserve*8192) > 64*mib {
		return nil, correctionRefuse("limit")
	}
	v, err := h.apply(r)
	if err != nil {
		var failure *commands.Failure
		if errors.As(err, &failure) {
			return nil, err
		}
		return nil, adjustmentFailure(err, r.Op)
	}
	if s.faulty("adjustments-append") || h.journal.AppendPlain(r.Op, data) != nil {
		h.failed = true
		return nil, refuse(commands.DependencyUnavailable)
	}
	return maps.Clone(h.remember(r, v)), nil
}

var adjustmentReasons = map[string]string{
	"retire_request": "limit", "retire_approve": "limit", "retire_cancel": "limit",
	"open":     "base_consumed candidate_mismatch candidate_not_current contract_waived document_issued fx_unsupported limit negative_quantity nonpositive_line run_closed scale_unsupported target_missing",
	"add":      "candidate_not_current contract_waived document_issued limit line_required line_unknown negative_total no_unit_price nonpositive_line outside_period released run_closed scale_unsupported target_missing withdrawn zero_difference",
	"remove":   "candidate_not_current contract_waived document_issued entry_removed entry_unknown limit negative_total nonpositive_line released run_closed target_missing withdrawn",
	"submit":   "candidate_not_current contract_waived document_issued limit negative_total nothing_to_adjust released run_closed target_missing withdrawn zero_difference",
	"release":  "already_released base_consumed candidate_not_current contract_waived document_issued document_path_unavailable limit negative_total not_submitted nothing_to_adjust run_closed scale_unsupported target_missing withdrawn zero_difference",
	"withdraw": "limit not_opener released withdrawn",
	"decline":  "limit released withdrawn",
}

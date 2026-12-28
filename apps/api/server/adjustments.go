package server

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"time"

	"github.com/myblueton-sw/hybrid_billing/modules/adjustments"
	"github.com/myblueton-sw/hybrid_billing/modules/appendjournal"
	"github.com/myblueton-sw/hybrid_billing/modules/commands"
)

type adjustmentRecord struct {
	Proof                               *adjustmentProof `json:",omitempty"`
	V                                   int
	Op, Workspace, ID, Actor, Rationale string
	At                                  time.Time
	Fields                              map[string]string
	Draft                               *adjustments.Draft `json:",omitempty"`
	Profile, Snapshot                   string             `json:",omitempty"`
	Check                               *adjustments.Check `json:",omitempty"`
}
type adjustmentKey struct{ workspace, id string }
type adjustmentHistory struct {
	resolution, replacedBy string
	retirement             *adjustmentRecord
	view                   adjustments.View
	records                []adjustmentRecord
	results                []map[string]string
}
type adjustmentHost struct {
	journal  *appendjournal.Journal
	registry *adjustments.Registry
	entries  map[adjustmentKey]*adjustmentHistory
	at       time.Time
	failed   bool
	pending  int
}

func (h *adjustmentHost) usable() bool { return h != nil && !h.failed }
func (h *adjustmentHost) entry(ws, id string) *adjustmentHistory {
	return h.entries[adjustmentKey{ws, id}]
}

func adjustmentHash(parts ...string) string {
	b, _ := json.Marshal(parts)
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}
func adjustmentState(v adjustments.View) string {
	if v.State == adjustments.StateOpen && v.Check != nil && v.Check.Check.Revision == v.Revision && v.Check.Check.Digest == v.Digest {
		return "submitted"
	}
	return v.State
}
func adjustmentResult(v adjustments.View) map[string]string {
	return map[string]string{"adjustment": v.Draft.ID, "revision": strconv.Itoa(v.Revision), "state": adjustmentState(v), "digest": v.Digest, "subject": v.Subject, "source": v.Source, "adjustment_total": v.Adjustment, "total": v.Total, "gross": v.Gross, "currency": v.Draft.Base.Currency}
}
func (e *adjustmentHistory) involved(actor string) bool {
	for _, r := range e.records {
		if r.Actor == actor {
			return true
		}
	}
	return false
}
func adjustmentFailure(err error, op string) error {
	var r adjustments.Refusal
	switch {
	case err == nil:
		return nil
	case errors.Is(err, adjustments.ErrInvalid):
		return refuse(commands.InvalidRequest)
	case errors.Is(err, adjustments.ErrConflict):
		return refuse(commands.InvalidStage)
	case errors.Is(err, adjustments.ErrLimit):
		return correctionRefuse("limit")
	case errors.Is(err, adjustments.ErrNotFound):
		if op == "remove" {
			return correctionRefuse("entry_unknown")
		}
		if op == "add" {
			return correctionRefuse("line_unknown")
		}
		return refuse(commands.PermissionDenied)
	case errors.As(err, &r):
		switch r.Reason {
		case "self_approval":
			return refuse(commands.SelfApprovalDenied)
		case "not_validated":
			return correctionRefuse("not_submitted")
		case "digest_changed", "stale_revision", "base_changed":
			return refuse(commands.EvidenceStale)
		case "ai_not_allowed", "final_mismatch":
			return refuse(commands.InternalError)
		default:
			return correctionRefuse(r.Reason)
		}
	}
	return refuse(commands.DependencyUnavailable)
}

func adjustmentCheck(v adjustments.View, rev int, digest string) adjustments.Check {
	b := v.Draft.Base
	return adjustments.Check{Revision: rev, Digest: digest, Tax: adjustmentHash("adjustment_tax_v1", b.Digest, "net_only"), Allocation: adjustmentHash("adjustment_allocation_v1", b.Run, b.Digest), TaxAmount: "0", Final: v.Total}
}
func (h *adjustmentHost) apply(r adjustmentRecord) (adjustments.View, error) {
	ws, id, f := r.Workspace, r.ID, r.Fields
	actor := adjustments.Actor{ID: r.Actor, Kind: adjustments.KindHuman}
	e := h.entry(ws, id)
	bad := func() (adjustments.View, error) { return adjustments.View{}, refuse(commands.InvalidRequest) }
	if r.V != 1 || !validRequestID(id) || len(id) > 100 || !validRequestID(ws) || !validRequestID(r.Actor) || strings.TrimSpace(r.Rationale) == "" || r.At.IsZero() || r.At.Before(h.at) || r.At.Location() != time.UTC {
		return bad()
	}
	if (r.Op == "open") != (e == nil) || (r.Op == "open") != (r.Draft != nil) || (r.Op == "submit") != (r.Check != nil) {
		return bad()
	}
	if (r.Op == "release") != (r.Proof != nil) {
		return bad()
	}
	h.at = r.At
	if r.Op == "open" {
		d := *r.Draft
		if d.ID != id || d.Base.Issued || d.Base.Run != f["candidate"] || d.Base.Digest != f["candidate_digest"] || r.Profile == "" || !validAdjustmentDraft(d) {
			return bad()
		}
		if err := h.replacement(ws, d, f); err != nil {
			return adjustments.View{}, err
		}
		d.Lines = append([]adjustments.SourceLine(nil), d.Lines...)
		for i := range d.Lines {
			if d.Lines[i].Quantity == "" {
				d.Lines[i].Quantity = "0"
			}
		}
		return h.registry.Open(ws, d, actor)
	}
	if strings.HasPrefix(r.Op, "retire_") {
		return e.view, e.checkRetire(r)
	}
	rev, err := strconv.Atoi(f["revision"])
	if err != nil || rev < 1 || strconv.Itoa(rev) != f["revision"] || r.Profile != "" || r.Snapshot != "" {
		return bad()
	}
	v := e.view
	switch r.Op {
	case "add":
		a := adjustments.Entry{ID: f["entry"], Kind: f["kind"], Line: f["line"], Amount: f["amount"], Target: f["target"], Evidence: strings.Split(f["evidence"], ","), Reason: f["reason"], Finding: f["finding"], From: f["from"], To: f["to"]}
		if a.From == "" {
			a.From = v.Draft.From
		}
		if a.To == "" {
			a.To = v.Draft.To
		}
		if a.Line == "" {
			return adjustments.View{}, correctionRefuse("line_required")
		}
		if a.Kind == adjustments.EntryQuantity {
			return adjustments.View{}, correctionRefuse("no_unit_price")
		}
		if !matchesBaseRate(v, a, f) {
			return adjustments.View{}, refuse(commands.InvalidRequest)
		}
		if err := adjustmentAmounts(v, a, ""); err != nil {
			return adjustments.View{}, err
		}
		return h.registry.Add(ws, id, rev, a, actor)
	case "remove":
		if err := adjustmentAmounts(v, adjustments.Entry{}, f["entry"]); err != nil {
			return adjustments.View{}, err
		}
		return h.registry.Remove(ws, id, rev, f["entry"], actor)
	case "submit":
		if v.State != adjustments.StateOpen {
			return adjustments.View{}, correctionRefuse(v.State)
		}
		if *r.Check != adjustmentCheck(v, rev, f["digest"]) {
			return bad()
		}
		return h.registry.Validate(ws, id, *r.Check, adjustments.Actor{ID: "adjustment-check", Kind: adjustments.KindSystem})
	case "release":
		q, err := e.releaseInput(r)
		if err != nil {
			return adjustments.View{}, err
		}
		old := h.active(ws, v.Draft.Contract, v.Draft.From[:7])
		link := e.records[0].Fields
		if err := h.replacement(ws, v.Draft, link); err != nil {
			return adjustments.View{}, err
		}
		if old != nil && old.view.Draft.ID != link["replaces"] {
			return adjustments.View{}, correctionRefuse("document_path_unavailable")
		}
		if !reflect.DeepEqual(r.Proof, e.proof()) {
			return bad()
		}
		if _, err = h.registry.Release(ws, id, q, actor); err != nil {
			return adjustments.View{}, err
		}
		return h.registry.Of(ws, id)
	case "withdraw", "decline":
		if r.Op == "withdraw" && v.Opener.ID != r.Actor {
			return adjustments.View{}, correctionRefuse("not_opener")
		}
		if r.Op == "decline" && e.involved(r.Actor) {
			return adjustments.View{}, refuse(commands.SelfApprovalDenied)
		}
		if v.State != adjustments.StateOpen {
			return adjustments.View{}, correctionRefuse(v.State)
		}
		if rev != v.Revision {
			return adjustments.View{}, refuse(commands.EvidenceStale)
		}
		return h.registry.Withdraw(ws, id, actor)
	}
	return bad()
}

func (h *adjustmentHost) remember(r adjustmentRecord, v adjustments.View) map[string]string {
	k := adjustmentKey{r.Workspace, r.ID}
	e := h.entries[k]
	if e == nil {
		e = &adjustmentHistory{}
		h.entries[k] = e
		h.pending++
	}
	if e.view.State == adjustments.StateOpen && v.State != adjustments.StateOpen {
		h.pending--
	}
	result := adjustmentResult(v)
	e.view = v
	e.records = append(e.records, r)
	result["subject"] = e.subject(v.Subject)
	switch r.Op {
	case "release":
		result["approver"] = r.Actor
		result["released_at"] = correctionTime(r.At)
		if old := h.entry(r.Workspace, e.records[0].Fields["replaces"]); old != nil {
			old.resolution = "replaced"
			old.replacedBy = r.ID
			old.retirement = nil
		}
	case "retire_request":
		e.retirement = &r
		result["request_digest"] = e.retireDigest(r)
		result["state"] = "retirement_pending"
	case "retire_cancel":
		e.retirement = nil
	case "retire_approve":
		e.retirement = nil
		e.resolution = "retired"
		result["state"] = "retired"
	}
	e.results = append(e.results, result)
	return result
}
func newAdjustmentHost(j *appendjournal.Journal, records []appendjournal.Entry) (*adjustmentHost, error) {
	h := &adjustmentHost{journal: j, entries: map[adjustmentKey]*adjustmentHistory{}}
	limits := adjustments.Limits{Workspaces: 64, Drafts: 10000, Lines: 100, Entries: 100, Evidence: 8}
	spec := candidateProfile()
	profile, err := claimsDecimalProfile()
	if err != nil {
		return nil, err
	}
	h.registry, err = adjustments.NewRegistry(profile, limits, func() time.Time { return h.at })
	if err != nil {
		return nil, err
	}
	settings, _ := json.Marshal(struct {
		V       int
		Limits  adjustments.Limits
		Profile any
	}{1, limits, spec})
	if len(records) == 0 {
		return h, j.AppendPlain("settings", settings)
	}
	if records[0].Kind != "settings" || !bytes.Equal(records[0].Body, settings) {
		return nil, ErrConfig
	}
	for _, entry := range records[1:] {
		var r adjustmentRecord
		if strictDecode(entry.Body, &r) != nil || r.Op != entry.Kind || len(entry.Body) > appendjournal.MaxLine-256 {
			return nil, ErrConfig
		}
		raw, _ := json.Marshal(r)
		if !bytes.Equal(raw, entry.Body) || !validAdjustmentFields(r.Op, r.Fields) {
			return nil, ErrConfig
		}
		if e := h.entry(r.Workspace, r.ID); e != nil && e.repeat(r) != nil {
			return nil, ErrConfig
		}
		v, err := h.apply(r)
		if err != nil {
			return nil, ErrConfig
		}
		h.remember(r, v)
	}
	return h, nil
}
func (s *Server) openAdjustmentJournal() (bool, error) {
	if s.adjustments != nil {
		return false, ErrConfig
	}
	j, records, err := appendjournal.Open(appendjournal.Options{Dir: filepath.Join(s.cfg.Data, "adjustments"), Name: "journal", MaxBytes: 64 * mib, DropTorn: true})
	if errors.Is(err, appendjournal.ErrLocked) {
		return false, fmt.Errorf("%w: adjustments: %w", ErrStart, err)
	}
	if err != nil {
		return false, fmt.Errorf("%w: adjustments: %w", ErrConfig, err)
	}
	h, err := newAdjustmentHost(j, records)
	if err != nil {
		j.Close()
		return false, fmt.Errorf("%w: adjustments: %w", ErrConfig, err)
	}
	s.adjustments = h
	return false, nil
}

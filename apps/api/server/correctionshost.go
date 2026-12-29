package server

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"path/filepath"
	"strings"
	"time"

	"github.com/myblueton-sw/hybrid_billing/modules/appendjournal"
	"github.com/myblueton-sw/hybrid_billing/modules/commands"
	"github.com/myblueton-sw/hybrid_billing/modules/corrections"
	"github.com/myblueton-sw/hybrid_billing/modules/issuance"
)

const (
	correctionJournalDir      = "corrections"
	correctionJournalName     = "journal"
	recordCorrectionSettings  = "settings"
	recordCorrectionRequest   = "request"
	recordCorrectionApprove   = "approve"
	recordCorrectionWithdraw  = "withdraw"
	correctionRecordVersion   = 1
	correctionJournalMiB      = 64
	correctionSettingsLimit   = 64
	correctionRecordMax       = appendjournal.MaxLine - 256
	correctionKindCredit      = "credit"
	correctionKindReissue     = "reissue"
	correctionStateRequested  = "requested"
	correctionStateApplied    = "applied"
	correctionStateWithdrawn  = "withdrawn"
	correctionTimeFormat      = time.RFC3339Nano
	correctionIDMax           = 100
	correctionLinesMax        = 200
	correctionDigits          = 30
	correctionCreditPrefix    = "cn-"
	correctionDigestLabel     = "correction_request_v1"
	reasonCorrectionApplied   = "correction_applied"
	reasonCorrectionPending   = "correction_pending"
	reasonCreditUsed          = "credit_used"
	reasonDocumentNotEvidence = "document_not_evidence"
	reasonLineExceeds         = "line_exceeds_remaining"
	reasonLineUnknown         = "line_unknown"
	reasonNotRequested        = "not_requested"
	reasonNotRequester        = "not_requester"
	reasonOriginalReplaced    = "original_replaced"
	reasonReplacementInUse    = "replacement_in_use"
	reasonReplacementMismatch = "replacement_mismatch"
	reasonReplacementCurrent  = "replacement_not_current"
	reasonReplacementIssued   = "replacement_not_issued"
	reasonRunNotClosed        = "run_not_closed"
	reasonScaleMismatch       = "scale_mismatch"
)

var correctionLimits = corrections.Limits{Workspaces: 64, Corrections: 10000, Records: 10000}

var correctionChainMax = 20

var errCorrectionFailed = errors.New("the corrections journal failed")

type correctionJournalSettings struct {
	Workspaces  int `json:"workspaces"`
	Corrections int `json:"corrections"`
	Records     int `json:"records"`
	Lines       int `json:"lines"`
	Chain       int `json:"chain"`
	JournalMiB  int `json:"journal_mib"`
}

func currentCorrectionSettings() correctionJournalSettings {
	l := correctionLimits
	return correctionJournalSettings{Workspaces: l.Workspaces, Corrections: l.Corrections, Records: l.Records, Lines: correctionLinesMax, Chain: correctionChainMax, JournalMiB: correctionJournalMiB}
}

type correctionDocLine struct {
	Amount string `json:"amount"`
	Tax    bool   `json:"tax,omitempty"`
}

type correctionDoc struct {
	TaxBasis        *creditBasis        `json:"tax_basis,omitempty"`
	Draft           string              `json:"draft"`
	DraftDigest     string              `json:"draft_digest"`
	Kind            string              `json:"kind"`
	Customer        string              `json:"customer"`
	Entity          string              `json:"entity"`
	Contract        string              `json:"contract"`
	Currency        string              `json:"currency"`
	Scale           int                 `json:"scale"`
	Total           string              `json:"total"`
	Lines           []correctionDocLine `json:"lines"`
	Submitter       string              `json:"submitter"`
	Approver        string              `json:"approver"`
	Period          string              `json:"period"`
	Candidate       string              `json:"candidate"`
	CandidateDigest string              `json:"candidate_digest"`
	FXSnapshot      string              `json:"fx_snapshot,omitempty"`
}

type correctionLineRecord struct {
	Line   int    `json:"line"`
	Amount string `json:"amount"`
	Tax    bool   `json:"tax,omitempty"`
}

type correctionCredit struct {
	ID    string                 `json:"id"`
	Total string                 `json:"total"`
	Lines []correctionLineRecord `json:"lines"`
}

type correctionRecord struct {
	Reversal    []correctionLineRecord `json:"reversal,omitempty"`
	ERPProof    *creditProof           `json:"erp_proof,omitempty"`
	V           int                    `json:"v"`
	Op          string                 `json:"op"`
	Workspace   string                 `json:"workspace"`
	Actor       string                 `json:"actor"`
	At          string                 `json:"at"`
	Rationale   string                 `json:"rationale,omitempty"`
	ID          string                 `json:"id"`
	Kind        string                 `json:"kind,omitempty"`
	Reason      string                 `json:"reason,omitempty"`
	Evidence    string                 `json:"evidence,omitempty"`
	Original    *correctionDoc         `json:"original,omitempty"`
	Lines       []correctionLineRecord `json:"lines,omitempty"`
	Replacement *correctionDoc         `json:"replacement,omitempty"`
	Digest      string                 `json:"digest,omitempty"`
	Credit      *correctionCredit      `json:"credit,omitempty"`
}

type correctionEntry struct {
	request      correctionRecord
	state        string
	requested    time.Time
	digest       string
	moduleDigest string
	module       bool
	target       string
	difference   string
	approver     string
	approved     time.Time
	withdrawn    time.Time
	credit       *correctionCredit
}

type correctionDocState struct {
	doc        correctionDoc
	credited   []*big.Int
	credits    []string
	creditUsed bool
	replacedBy string
	replacedIn string
	open       string
	root       string
	depth      int
}

type correctionSpace struct {
	entries      map[string]*correctionEntry
	order        []string
	docs         map[string]*correctionDocState
	credits      map[string]issuance.Snapshot
	replacements map[string]string
}

type correctionHost struct {
	lookupCredit func(workspace, external, evidence, digest string) (creditProof, error)
	registry     *corrections.Registry
	journal      *appendjournal.Journal
	at           time.Time
	spaces       map[string]*correctionSpace
	live         correctionLive
	failed       bool
	fault        func(string) bool
}

type correctionDocuments struct {
	h *correctionHost
}

func (d correctionDocuments) DocumentOf(workspace, id string) (issuance.DocumentView, error) {
	sp := d.h.spaces[workspace]
	if sp == nil {
		return issuance.DocumentView{}, issuance.ErrNotFound
	}
	if snap, ok := sp.credits[id]; ok {
		return issuance.DocumentView{Snapshot: snap}, nil
	}
	if st := sp.docs[id]; st != nil {
		return issuance.DocumentView{Snapshot: correctionSnapshot(workspace, st.doc, "")}, nil
	}
	return issuance.DocumentView{}, issuance.ErrNotFound
}

func (d correctionDocuments) CreditsOf(workspace, id string) ([]string, error) {
	sp := d.h.spaces[workspace]
	if sp == nil || sp.docs[id] == nil {
		return nil, issuance.ErrNotFound
	}
	return append([]string{}, sp.docs[id].credits...), nil
}

func correctionSnapshot(workspace string, doc correctionDoc, original string) issuance.Snapshot {
	return issuance.Snapshot{Workspace: workspace, Draft: issuance.Draft{ID: doc.Draft, Kind: doc.Kind, Customer: doc.Customer, Entity: doc.Entity, Contract: doc.Contract,
		Currency: doc.Currency, Scale: doc.Scale, Total: doc.Total, Original: original}, Approver: doc.Approver, Submitter: doc.Submitter}
}

func newCorrectionHost(journal *appendjournal.Journal, live correctionLive, fault func(string) bool) (*correctionHost, error) {
	h := &correctionHost{journal: journal, spaces: map[string]*correctionSpace{}, live: live, fault: fault}
	registry, err := corrections.NewRegistry(corrections.Config{Documents: correctionDocuments{h: h}}, correctionLimits, func() time.Time { return h.at })
	if err != nil {
		return nil, err
	}
	h.registry = registry
	return h, nil
}

func (h *correctionHost) usable() bool { return h != nil && !h.failed }

func (s *Server) correctionsUsable() bool { return s.corrections.usable() }

func (h *correctionHost) space(workspace string) *correctionSpace {
	sp := h.spaces[workspace]
	if sp == nil {
		sp = &correctionSpace{entries: map[string]*correctionEntry{}, docs: map[string]*correctionDocState{}, credits: map[string]issuance.Snapshot{}, replacements: map[string]string{}}
		h.spaces[workspace] = sp
	}
	return sp
}

func (h *correctionHost) entry(workspace, id string) *correctionEntry {
	if sp := h.spaces[workspace]; sp != nil {
		return sp.entries[id]
	}
	return nil
}

func correctionRefuse(reason string) error { return refuse(commands.PrerequisiteFailed, reason) }

func correctionParse(text string, scale int) (*big.Int, bool) {
	whole, fraction, dotted := strings.Cut(text, ".")
	if whole == "" || dotted && fraction == "" || len(whole)+len(fraction) > correctionDigits || len(whole) > 1 && whole[0] == '0' {
		return nil, false
	}
	for _, part := range []string{whole, fraction} {
		for index := 0; index < len(part); index++ {
			if part[index] < '0' || part[index] > '9' {
				return nil, false
			}
		}
	}
	fraction = strings.TrimRight(fraction, "0")
	if len(fraction) > scale {
		return nil, false
	}
	value, ok := new(big.Int).SetString(whole+fraction+strings.Repeat("0", scale-len(fraction)), 10)
	return value, ok
}

func correctionCanonical(text string) bool {
	_, fraction, dotted := strings.Cut(text, ".")
	if dotted && strings.HasSuffix(fraction, "0") {
		return false
	}
	_, ok := correctionParse(text, len(fraction))
	return ok
}

func correctionFormat(value *big.Int, scale int) string {
	sign, digits := "", new(big.Int).Abs(value).String()
	if value.Sign() < 0 {
		sign = "-"
	}
	for len(digits) <= scale {
		digits = "0" + digits
	}
	whole, fraction := digits[:len(digits)-scale], strings.TrimRight(digits[len(digits)-scale:], "0")
	if fraction == "" {
		return sign + whole
	}
	return sign + whole + "." + fraction
}

func correctionPeriod(period string) (corrections.Period, bool) {
	start, err := time.Parse("2006-01", period)
	if err != nil || start.Format("2006-01") != period {
		return corrections.Period{}, false
	}
	return corrections.Period{From: start.Format(time.DateOnly), To: start.AddDate(0, 1, -1).Format(time.DateOnly)}, true
}

func (st *correctionDocState) remaining(line int) *big.Int {
	amount, _ := correctionParse(st.doc.Lines[line].Amount, st.doc.Scale)
	return amount.Sub(amount, st.credited[line])
}

func (st *correctionDocState) effective() *big.Int {
	total := new(big.Int)
	for index := range st.doc.Lines {
		total.Add(total, st.remaining(index))
	}
	return total
}

func newCorrectionDocState(doc correctionDoc, root string, depth int) *correctionDocState {
	st := &correctionDocState{doc: doc, root: root, depth: depth}
	for range doc.Lines {
		st.credited = append(st.credited, new(big.Int))
	}
	return st
}

func validCorrectionDoc(d *correctionDoc) bool {
	if d == nil || !validRequestID(d.Draft) || len(d.Lines) == 0 || len(d.Lines) > correctionLinesMax || d.Scale < 0 || d.Scale > 8 || !correctionCanonical(d.Total) {
		return false
	}
	total, ok := correctionParse(d.Total, d.Scale)
	if !ok {
		return false
	}
	sum := new(big.Int)
	for _, line := range d.Lines {
		amount, ok := correctionParse(line.Amount, d.Scale)
		if !ok || !correctionCanonical(line.Amount) {
			return false
		}
		sum.Add(sum, amount)
	}
	return sum.Cmp(total) == 0
}

func correctionRequestDigest(workspace string, rec correctionRecord, moduleDigest string) (string, error) {
	if rec.Original.TaxBasis != nil {
		return creditDigest(rec, moduleDigest)
	}
	body, err := json.Marshal(struct {
		Label, Workspace, Module, Kind, Original, Replacement, ReplacementDigest string
		Lines                                                                    []correctionLineRecord
	}{correctionDigestLabel, workspace, moduleDigest, rec.Kind, rec.Original.DraftDigest, correctionDraftOf(rec.Replacement), correctionDigestOf(rec.Replacement), rec.Lines})
	if err != nil {
		return "", err
	}
	return approvalHash(string(body)), nil
}

func correctionDraftOf(d *correctionDoc) string {
	if d == nil {
		return ""
	}
	return d.Draft
}

func correctionDigestOf(d *correctionDoc) string {
	if d == nil {
		return ""
	}
	return d.DraftDigest
}

func (h *correctionHost) applyRequest(rec correctionRecord) (*correctionEntry, error) {
	at, err := time.Parse(correctionTimeFormat, rec.At)
	if err != nil || !validCorrectionDoc(rec.Original) || rec.Replacement != nil && !validCorrectionDoc(rec.Replacement) {
		return nil, refuse(commands.InvalidRequest)
	}
	period, ok := correctionPeriod(rec.Original.Period)
	if !ok {
		return nil, refuse(commands.InvalidRequest)
	}
	sp := h.space(rec.Workspace)
	if len(sp.entries) >= correctionLimits.Corrections {
		return nil, correctionRefuse("limit")
	}
	st := sp.docs[rec.Original.Draft]
	if st != nil && (st.doc.DraftDigest != rec.Original.DraftDigest || st.doc.Candidate != rec.Original.Candidate || st.doc.CandidateDigest != rec.Original.CandidateDigest) {
		return nil, refuse(commands.EvidenceStale)
	}
	if st == nil {
		st = newCorrectionDocState(*rec.Original, rec.Original.Draft, 0)
	}
	switch {
	case sp.replacements[st.doc.Draft] != "" && st.depth == 0:
		return nil, correctionRefuse(reasonReplacementInUse)
	case st.replacedBy != "":
		return nil, correctionRefuse(reasonOriginalReplaced)
	case st.open != "":
		return nil, correctionRefuse(reasonCorrectionPending)
	case rec.Kind == correctionKindCredit && st.creditUsed && st.doc.TaxBasis == nil:
		return nil, correctionRefuse(reasonCreditUsed)
	}
	effective := st.effective()
	target := new(big.Int).Set(effective)
	switch rec.Kind {
	case correctionKindCredit:
		if len(rec.Lines) == 0 || len(rec.Lines) > correctionLinesMax || rec.Replacement != nil {
			return nil, refuse(commands.InvalidRequest, "lines")
		}
		seen := map[int]bool{}
		for _, line := range rec.Lines {
			if line.Line < 0 || line.Line >= len(st.doc.Lines) {
				return nil, correctionRefuse(reasonLineUnknown)
			}
			if seen[line.Line] || line.Tax || !correctionCanonical(line.Amount) {
				return nil, refuse(commands.InvalidRequest, "lines")
			}
			seen[line.Line] = true
			amount, ok := correctionParse(line.Amount, st.doc.Scale)
			if !ok {
				return nil, correctionRefuse(reasonScaleMismatch)
			}
			if amount.Sign() <= 0 {
				return nil, refuse(commands.InvalidRequest, "lines")
			}
			if amount.Cmp(st.remaining(line.Line)) > 0 {
				return nil, correctionRefuse(reasonLineExceeds)
			}
			target.Sub(target, amount)
		}
	case correctionKindReissue:
		if len(rec.Lines) > 0 || rec.Replacement == nil {
			return nil, refuse(commands.InvalidRequest, "replacement")
		}
		if err := h.replacementRule(sp, st, *rec.Replacement, effective); err != nil {
			return nil, err
		}
		target.SetInt64(0)
	default:
		return nil, refuse(commands.InvalidRequest, "kind")
	}
	if !validTaxCredit(sp, st, rec, false) {
		return nil, refuse(commands.EvidenceStale)
	}
	e := &correctionEntry{request: rec, state: correctionStateRequested, requested: at}
	fresh := sp.docs[st.doc.Draft] == nil
	sp.docs[st.doc.Draft] = st
	if target.Cmp(effective) != 0 {
		v, err := h.registry.Request(rec.Workspace, corrections.Correction{ID: rec.ID, Original: rec.Original.Draft, Key: rec.ID, Target: correctionFormat(target, st.doc.Scale),
			Reason: rec.Reason, Evidence: rec.Evidence, Period: period}, corrections.Actor{ID: rec.Actor, Kind: corrections.KindHuman})
		if err != nil {
			if fresh {
				delete(sp.docs, st.doc.Draft)
			}
			return nil, correctionModuleRefusal(err)
		}
		e.module, e.moduleDigest, e.target, e.difference = true, v.Digest, v.Correction.Target, v.Difference
	} else {
		e.target, e.difference = correctionFormat(target, st.doc.Scale), "0"
	}
	if e.digest, err = correctionRequestDigest(rec.Workspace, rec, e.moduleDigest); err != nil {
		h.failed = true
		return nil, refuse(commands.InternalError)
	}
	st.open = rec.ID
	sp.entries[rec.ID] = e
	sp.order = append(sp.order, rec.ID)
	if rec.Replacement != nil {
		sp.replacements[rec.Replacement.Draft] = rec.ID
	}
	return e, nil
}

func (h *correctionHost) replacementRule(sp *correctionSpace, st *correctionDocState, r correctionDoc, effective *big.Int) error {
	o := st.doc
	switch {
	case sp.replacements[r.Draft] != "" || sp.docs[r.Draft] != nil || r.Draft == o.Draft:
		return correctionRefuse(reasonReplacementInUse)
	case r.Contract != o.Contract || r.Customer != o.Customer || r.Entity != o.Entity || r.Currency != o.Currency || r.Scale != o.Scale || r.Period != o.Period || r.FXSnapshot != o.FXSnapshot:
		return correctionRefuse(reasonReplacementMismatch)
	case r.Candidate == o.Candidate && r.CandidateDigest == o.CandidateDigest && effective.Sign() != 0:
		return correctionRefuse(reasonReplacementMismatch)
	case st.depth+1 > correctionChainMax:
		return correctionRefuse("limit")
	}
	return nil
}

func correctionModuleRefusal(err error) error {
	var refusal corrections.Refusal
	switch {
	case errors.As(err, &refusal):
		switch refusal.Reason {
		case corrections.RefusalSelfApproval:
			return refuse(commands.SelfApprovalDenied)
		case corrections.RefusalDigestChanged, corrections.RefusalBaseChanged:
			return refuse(commands.EvidenceStale)
		case corrections.RefusalPending:
			return correctionRefuse(reasonCorrectionPending)
		case corrections.RefusalScale:
			return correctionRefuse(reasonScaleMismatch)
		case corrections.RefusalNotRequested:
			return correctionRefuse(reasonNotRequested)
		case corrections.RefusalClosed:
			return correctionRefuse(reasonCorrectionApplied)
		case corrections.RefusalAINotAllowed, corrections.RefusalNotHuman:
			return refuse(commands.PermissionDenied)
		}
		return refuse(commands.InternalError)
	case errors.Is(err, corrections.ErrConflict):
		return refuse(commands.InvalidStage)
	case errors.Is(err, corrections.ErrLimit):
		return correctionRefuse("limit")
	case errors.Is(err, corrections.ErrInvalid):
		return refuse(commands.InvalidRequest)
	}
	return refuse(commands.InternalError)
}

func (h *correctionHost) creditOf(e *correctionEntry, st *correctionDocState) *correctionCredit {
	c := &correctionCredit{ID: correctionCreditPrefix + e.request.ID}
	total := new(big.Int)
	add := func(line int, amount *big.Int) {
		if amount.Sign() > 0 {
			c.Lines = append(c.Lines, correctionLineRecord{Line: line, Amount: correctionFormat(amount, st.doc.Scale), Tax: st.doc.Lines[line].Tax})
			total.Add(total, amount)
		}
	}
	if e.request.Kind == correctionKindCredit {
		lines := append([]correctionLineRecord(nil), e.request.Lines...)
		for i := 1; i < len(lines); i++ {
			for j := i; j > 0 && lines[j].Line < lines[j-1].Line; j-- {
				lines[j], lines[j-1] = lines[j-1], lines[j]
			}
		}
		for _, line := range lines {
			amount, _ := correctionParse(line.Amount, st.doc.Scale)
			add(line.Line, amount)
		}
	} else {
		for index := range st.doc.Lines {
			add(index, st.remaining(index))
		}
	}
	if total.Sign() == 0 {
		return nil
	}
	c.Total = correctionFormat(total, st.doc.Scale)
	return c
}

func correctionSeparated(e *correctionEntry, actor string) bool {
	if actor == e.request.Actor || actor == e.request.Original.Approver {
		return false
	}
	if r := e.request.Replacement; r != nil && (actor == r.Submitter || actor == r.Approver) {
		return false
	}
	return true
}

func (h *correctionHost) applyApprove(rec correctionRecord, replay bool) (*correctionEntry, error) {
	sp := h.spaces[rec.Workspace]
	e := h.entry(rec.Workspace, rec.ID)
	at, err := time.Parse(correctionTimeFormat, rec.At)
	if e == nil || err != nil {
		return nil, refuse(commands.PermissionDenied)
	}
	switch {
	case e.state == correctionStateApplied:
		return nil, correctionRefuse(reasonCorrectionApplied)
	case e.state != correctionStateRequested:
		return nil, correctionRefuse(reasonNotRequested)
	case !correctionSeparated(e, rec.Actor):
		return nil, refuse(commands.SelfApprovalDenied)
	case rec.Digest != e.digest:
		return nil, refuse(commands.EvidenceStale)
	}
	st := sp.docs[e.request.Original.Draft]
	if st == nil || st.open != rec.ID || !validTaxCredit(sp, st, e.request, true) || !replay && !h.currentCredit(e.request) {
		return nil, refuse(commands.EvidenceStale)
	}
	credit := h.creditOf(e, st)
	if replay {
		recorded, _ := json.Marshal(rec.Credit)
		computed, _ := json.Marshal(credit)
		if !bytes.Equal(recorded, computed) {
			return nil, errors.New("the recorded credit differs from the recomputed credit")
		}
	}
	actor := corrections.Actor{ID: rec.Actor, Kind: corrections.KindHuman}
	if e.module {
		if _, err := h.registry.Approve(rec.Workspace, rec.ID, e.moduleDigest, actor); err != nil {
			return nil, correctionModuleRefusal(err)
		}
		if credit == nil {
			h.failed = true
			return nil, refuse(commands.InternalError)
		}
		snap := correctionSnapshot(rec.Workspace, st.doc, st.doc.Draft)
		snap.Draft.ID, snap.Draft.Total, snap.Approver, snap.Issuer, snap.IssuerKind = credit.ID, credit.Total, rec.Actor, rec.Actor, issuance.KindHuman
		if st.doc.TaxBasis != nil {
			for _, l := range credit.Lines {
				snap.Draft.Lines = append(snap.Draft.Lines, issuance.Line{Amount: l.Amount, Tax: l.Tax})
			}
		}
		sp.credits[credit.ID] = snap
		st.credits = append(st.credits, credit.ID)
		if err := h.applyFault(replay); err == nil {
			_, err = h.registry.Apply(rec.Workspace, rec.ID, credit.ID, actor)
			if err != nil {
				return nil, h.rollback(sp, st, credit.ID, err)
			}
		} else {
			return nil, h.rollback(sp, st, credit.ID, err)
		}
	} else if credit != nil {
		h.failed = true
		return nil, refuse(commands.InternalError)
	}
	if credit != nil {
		for _, line := range credit.Lines {
			amount, _ := correctionParse(line.Amount, st.doc.Scale)
			st.credited[line.Line].Add(st.credited[line.Line], amount)
		}
	}
	if e.request.Kind == correctionKindCredit {
		st.creditUsed = true
	}
	if r := e.request.Replacement; r != nil {
		st.replacedBy, st.replacedIn = r.Draft, e.request.ID
		sp.docs[r.Draft] = newCorrectionDocState(*r, st.root, st.depth+1)
	}
	st.open = ""
	e.state, e.approver, e.approved, e.credit = correctionStateApplied, rec.Actor, at, credit
	return e, nil
}

func (h *correctionHost) applyFault(replay bool) error {
	if !replay && h.fault != nil && h.fault("corrections-apply") {
		return errCorrectionFailed
	}
	return nil
}

func (h *correctionHost) rollback(sp *correctionSpace, st *correctionDocState, credit string, err error) error {
	delete(sp.credits, credit)
	st.credits = st.credits[:len(st.credits)-1]
	h.failed = true
	return fmt.Errorf("%w: %v", errCorrectionFailed, err)
}

func (h *correctionHost) applyWithdraw(rec correctionRecord) (*correctionEntry, error) {
	sp := h.spaces[rec.Workspace]
	e := h.entry(rec.Workspace, rec.ID)
	at, err := time.Parse(correctionTimeFormat, rec.At)
	if e == nil || err != nil {
		return nil, refuse(commands.PermissionDenied)
	}
	switch {
	case e.state == correctionStateApplied:
		return nil, correctionRefuse(reasonCorrectionApplied)
	case e.state != correctionStateRequested:
		return nil, correctionRefuse(reasonNotRequested)
	case rec.Actor != e.request.Actor:
		return nil, correctionRefuse(reasonNotRequester)
	}
	if e.module {
		if _, err := h.registry.Withdraw(rec.Workspace, rec.ID, corrections.Actor{ID: rec.Actor, Kind: corrections.KindHuman}); err != nil {
			return nil, correctionModuleRefusal(err)
		}
	}
	sp.docs[e.request.Original.Draft].open = ""
	if r := e.request.Replacement; r != nil {
		delete(sp.replacements, r.Draft)
	}
	e.state, e.withdrawn = correctionStateWithdrawn, at
	return e, nil
}

func (h *correctionHost) apply(rec correctionRecord, replay bool) (*correctionEntry, error) {
	if at, err := time.Parse(correctionTimeFormat, rec.At); err == nil {
		h.at = at
	}
	switch rec.Op {
	case recordCorrectionRequest:
		if !replay && !h.currentCredit(rec) {
			return nil, refuse(commands.EvidenceStale)
		}
		return h.applyRequest(rec)
	case recordCorrectionApprove:
		return h.applyApprove(rec, replay)
	case recordCorrectionWithdraw:
		return h.applyWithdraw(rec)
	}
	return nil, refuse(commands.InvalidRequest)
}

func encodeCorrectionRecord(rec correctionRecord) ([]byte, error) {
	data, err := json.Marshal(rec)
	if err != nil {
		return nil, err
	}
	if len(data) > correctionRecordMax {
		return nil, errors.New("the correction record exceeds its maximum encoded size")
	}
	return data, nil
}

func decodeCorrectionRecord(body []byte) (correctionRecord, error) {
	var rec correctionRecord
	if err := strictDecode(body, &rec); err != nil {
		return correctionRecord{}, err
	}
	if rec.V != correctionRecordVersion {
		return correctionRecord{}, errors.New("a record without its version")
	}
	canonical, err := encodeCorrectionRecord(rec)
	if err != nil || !bytes.Equal(canonical, body) {
		return correctionRecord{}, errors.New("a record that is not in its canonical form")
	}
	return rec, nil
}

func (h *correctionHost) append(rec correctionRecord) error {
	if h.failed {
		return errCorrectionFailed
	}
	data, err := encodeCorrectionRecord(rec)
	if err != nil {
		h.failed = true
		return err
	}
	if err := h.journal.AppendPlain(rec.Op, data); err != nil {
		h.failed = true
		return err
	}
	if h.fault != nil && h.fault("corrections-append") {
		h.failed = true
		return errCorrectionFailed
	}
	return nil
}

func (s *Server) openCorrectionJournal() (bool, error) {
	if s.corrections != nil {
		return false, fmt.Errorf("%w: corrections journal: already open", ErrConfig)
	}
	journal, entries, err := appendjournal.Open(appendjournal.Options{Dir: filepath.Join(s.cfg.Data, correctionJournalDir), Name: correctionJournalName,
		MaxBytes: correctionJournalMiB * mib, DropTorn: true})
	switch {
	case errors.Is(err, appendjournal.ErrLocked):
		return false, fmt.Errorf("%w: corrections journal: %w", ErrStart, err)
	case errors.Is(err, appendjournal.ErrFull):
		return false, fmt.Errorf("%w: corrections journal: the stored journal exceeds %d MiB", ErrConfig, correctionJournalMiB)
	case err != nil:
		return false, fmt.Errorf("%w: corrections journal: %w", ErrConfig, err)
	}
	host, err := newCorrectionHost(journal, serverCorrectionLive{s: s}, s.faulty)
	if err != nil {
		journal.Close()
		return false, fmt.Errorf("%w: corrections journal: %w", ErrConfig, err)
	}
	if torn := journal.Dropped(); torn > 0 {
		s.log.Warn("corrections journal: an unconfirmed torn final line was dropped", "bytes", torn)
	}
	if err := restoreCorrections(host, entries); err != nil {
		journal.Close()
		return false, err
	}
	s.corrections = host
	return false, nil
}

func restoreCorrections(host *correctionHost, entries []appendjournal.Entry) error {
	settings := []correctionJournalSettings{}
	for index, entry := range entries {
		fail := func(err error) error {
			return fmt.Errorf("%w: corrections journal record %d: %v", ErrConfig, entry.Seq, err)
		}
		switch {
		case entry.Kind == recordCorrectionSettings:
			var stored correctionJournalSettings
			if err := strictDecode(entry.Body, &stored); err != nil {
				return fail(err)
			}
			settings = append(settings, stored)
			continue
		case index == 0:
			return fail(errors.New("the first record is not the settings record"))
		case entry.Kind != recordCorrectionRequest && entry.Kind != recordCorrectionApprove && entry.Kind != recordCorrectionWithdraw:
			return fail(errors.New("an unknown record kind"))
		}
		rec, err := decodeCorrectionRecord(entry.Body)
		if err != nil {
			return fail(err)
		}
		if rec.Op != entry.Kind {
			return fail(errors.New("a record whose operation differs from its kind"))
		}
		if _, err := host.apply(rec, true); err != nil {
			return fail(err)
		}
		if host.failed {
			return fail(errCorrectionFailed)
		}
	}
	current := currentCorrectionSettings()
	if n := len(settings); n == 0 || settings[n-1] != current {
		if n >= correctionSettingsLimit {
			return fmt.Errorf("%w: corrections journal: it holds %d settings records", ErrConfig, n)
		}
		if err := host.journal.Append(recordCorrectionSettings, current); err != nil {
			return fmt.Errorf("%w: corrections journal: %w", ErrConfig, err)
		}
	}
	return nil
}

func (s *Server) releaseCorrectionJournal() {
	if s.corrections != nil {
		s.corrections.journal.Close()
		s.corrections = nil
	}
}

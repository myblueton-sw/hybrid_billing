package server

import (
	"errors"
	"math/big"
	"net/http"
	"slices"
	"sort"
	"time"

	"github.com/myblueton-sw/hybrid_billing/modules/commands"
)

const (
	correctionReadPeriod   = "period"
	correctionReadOriginal = "original"
	correctionReadAfter    = "after"
	correctionReadPage     = 100
)

var errCorrectionNotFound = errors.New("no such correction in this workspace")

type correctionCreditRead struct {
	ID    string                 `json:"id"`
	Total string                 `json:"total"`
	Dated string                 `json:"dated"`
	Lines []correctionLineRecord `json:"lines"`
}

type correctionReplacementRead struct {
	Draft string `json:"draft"`
	Total string `json:"total"`
}

type correctionRowRead struct {
	ID          string                     `json:"id"`
	Kind        string                     `json:"kind"`
	State       string                     `json:"state"`
	Original    string                     `json:"original"`
	Contract    string                     `json:"contract"`
	Customer    string                     `json:"customer"`
	Period      string                     `json:"period"`
	Currency    string                     `json:"currency"`
	Reason      string                     `json:"reason"`
	Evidence    string                     `json:"evidence"`
	Difference  string                     `json:"difference"`
	Target      string                     `json:"target"`
	Lines       []correctionLineRecord     `json:"lines"`
	CreditNote  *correctionCreditRead      `json:"credit_note"`
	Replacement *correctionReplacementRead `json:"replacement"`
	Requester   string                     `json:"requester"`
	RequestedAt string                     `json:"requested_at"`
	Approver    string                     `json:"approver"`
	ApprovedAt  string                     `json:"approved_at"`
	WithdrawnAt string                     `json:"withdrawn_at"`
	Digest      string                     `json:"digest"`
}

type correctionChainDocRead struct {
	Draft      string `json:"draft"`
	Total      string `json:"total"`
	Credited   string `json:"credited"`
	Effective  string `json:"effective"`
	ReplacedBy string `json:"replaced_by"`
}

type correctionChainRead struct {
	Root      string                   `json:"root"`
	Head      string                   `json:"head"`
	Currency  string                   `json:"currency"`
	Documents []correctionChainDocRead `json:"documents"`
	Open      string                   `json:"open"`
}

type correctionTotalRead struct {
	Currency string `json:"currency"`
	Invoiced string `json:"invoiced"`
	Reissued string `json:"reissued"`
	Credited string `json:"credited"`
	Net      string `json:"net"`
}

type correctionListRead struct {
	Corrections []correctionRowRead   `json:"corrections"`
	Chains      []correctionChainRead `json:"chains"`
	Totals      []correctionTotalRead `json:"totals"`
	Suggested   []string              `json:"suggested"`
	Unlinked    []string              `json:"unlinked"`
	Partial     bool                  `json:"partial"`
	Next        string                `json:"next"`
}

type correctionDetailRead struct {
	Correction correctionRowRead `json:"correction"`
}

func (s *Server) correctionRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/corrections", s.correctionRead(false))
	mux.HandleFunc("GET /api/v1/corrections/{id}", s.correctionRead(true))
}

func correctionTime(at time.Time) string {
	if at.IsZero() {
		return ""
	}
	return at.Format(time.RFC3339Nano)
}

func correctionRowOf(e *correctionEntry) correctionRowRead {
	o := e.request.Original
	row := correctionRowRead{ID: e.request.ID, Kind: e.request.Kind, State: e.state, Original: o.Draft, Contract: o.Contract, Customer: o.Customer, Period: o.Period,
		Currency: o.Currency, Reason: e.request.Reason, Evidence: e.request.Evidence, Difference: e.difference, Target: e.target, Lines: append([]correctionLineRecord{}, e.request.Lines...),
		Requester: e.request.Actor, RequestedAt: correctionTime(e.requested), Approver: e.approver, ApprovedAt: correctionTime(e.approved), WithdrawnAt: correctionTime(e.withdrawn), Digest: e.digest}
	if e.credit != nil {
		row.CreditNote = &correctionCreditRead{ID: e.credit.ID, Total: e.credit.Total, Dated: e.approved.Format(time.DateOnly), Lines: append([]correctionLineRecord{}, e.credit.Lines...)}
	}
	if r := e.request.Replacement; r != nil {
		row.Replacement = &correctionReplacementRead{Draft: r.Draft, Total: r.Total}
	}
	return row
}

func (h *correctionHost) chain(sp *correctionSpace, root string) correctionChainRead {
	st := sp.docs[root]
	out := correctionChainRead{Root: root, Currency: st.doc.Currency, Documents: []correctionChainDocRead{}}
	for st != nil {
		credited := new(big.Int)
		for _, amount := range st.credited {
			credited.Add(credited, amount)
		}
		out.Documents = append(out.Documents, correctionChainDocRead{Draft: st.doc.Draft, Total: st.doc.Total, Credited: correctionFormat(credited, st.doc.Scale),
			Effective: correctionFormat(st.effective(), st.doc.Scale), ReplacedBy: st.replacedBy})
		out.Head = st.doc.Draft
		if st.open != "" {
			out.Open = st.open
		}
		if st.replacedBy == "" {
			break
		}
		st = sp.docs[st.replacedBy]
	}
	return out
}

func correctionTotals(sp *correctionSpace, chains []correctionChainRead) []correctionTotalRead {
	type sums struct {
		invoiced, reissued, credited, net *big.Int
		scale                             int
	}
	by := map[string]*sums{}
	for _, c := range chains {
		for _, d := range c.Documents {
			scale := sp.docs[d.Draft].doc.Scale
			if t := by[c.Currency]; t == nil {
				by[c.Currency] = &sums{invoiced: new(big.Int), reissued: new(big.Int), credited: new(big.Int), net: new(big.Int), scale: scale}
			} else if scale > t.scale {
				t.scale = scale
			}
		}
	}
	for _, c := range chains {
		t := by[c.Currency]
		for index, d := range c.Documents {
			st := sp.docs[d.Draft]
			up := func(v *big.Int) *big.Int { return new(big.Int).Mul(v, correctionPow(t.scale, st.doc.Scale)) }
			total, _ := correctionParse(st.doc.Total, st.doc.Scale)
			if index == 0 {
				t.invoiced.Add(t.invoiced, up(total))
			} else {
				t.reissued.Add(t.reissued, up(total))
			}
			for _, amount := range st.credited {
				t.credited.Add(t.credited, up(amount))
			}
			if index == len(c.Documents)-1 {
				t.net.Add(t.net, up(st.effective()))
			}
		}
	}
	out := []correctionTotalRead{}
	for currency, t := range by {
		out = append(out, correctionTotalRead{Currency: currency, Invoiced: correctionFormat(t.invoiced, t.scale), Reissued: correctionFormat(t.reissued, t.scale),
			Credited: correctionFormat(t.credited, t.scale), Net: correctionFormat(t.net, t.scale)})
	}
	sort.Slice(out, func(a, b int) bool { return out[a].Currency < out[b].Currency })
	return out
}

func correctionPow(to, from int) *big.Int {
	if to <= from {
		return big.NewInt(1)
	}
	return new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(to-from)), nil)
}

func (s *Server) correctionList(workspace string, r *http.Request) (correctionListRead, error) {
	query := r.URL.Query()
	period, original, after := query.Get(correctionReadPeriod), query.Get(correctionReadOriginal), query.Get(correctionReadAfter)
	if (period == "") == (original == "") {
		return correctionListRead{}, errBadCorrectionQuery
	}
	if _, ok := correctionPeriod(period); period != "" && !ok {
		return correctionListRead{}, errBadCorrectionQuery
	}
	h := s.corrections
	sp := h.spaces[workspace]
	out := correctionListRead{Corrections: []correctionRowRead{}, Chains: []correctionChainRead{}, Totals: []correctionTotalRead{}, Suggested: []string{}, Unlinked: []string{}}
	rows := []*correctionEntry{}
	roots := []string{}
	if sp != nil {
		for _, id := range sp.order {
			e := sp.entries[id]
			if period != "" && e.request.Original.Period == period || original != "" && e.request.Original.Draft == original {
				rows = append(rows, e)
			}
		}
		for draft, st := range sp.docs {
			if st.depth == 0 && (period != "" && st.doc.Period == period || original != "" && h.inChain(sp, draft, original)) {
				roots = append(roots, draft)
			}
		}
	}
	sort.Strings(roots)
	if original != "" && len(rows) == 0 && len(roots) == 0 {
		return correctionListRead{}, errCorrectionNotFound
	}
	if period != "" && len(rows) == 0 && len(roots) == 0 && !s.correctionPeriodKnown(workspace, period) {
		return correctionListRead{}, errCorrectionNotFound
	}
	start := 0
	if after != "" {
		index := slices.IndexFunc(rows, func(e *correctionEntry) bool { return e.request.ID == after })
		if index < 0 {
			return correctionListRead{}, errBadCorrectionQuery
		}
		start = index + 1
	}
	end := min(start+correctionReadPage, len(rows))
	for _, e := range rows[start:end] {
		out.Corrections = append(out.Corrections, correctionRowOf(e))
	}
	if end < len(rows) {
		out.Next = rows[end-1].request.ID
	}
	for _, root := range roots {
		out.Chains = append(out.Chains, h.chain(sp, root))
	}
	if sp != nil {
		out.Totals = correctionTotals(sp, out.Chains)
	}
	if period != "" {
		out.Suggested, out.Unlinked, out.Partial = s.correctionDerived(workspace, period, sp)
	}
	return out, nil
}

var errBadCorrectionQuery = errors.New("a malformed corrections query")

func (h *correctionHost) inChain(sp *correctionSpace, root, draft string) bool {
	for st := sp.docs[root]; st != nil; st = sp.docs[st.replacedBy] {
		if st.doc.Draft == draft {
			return true
		}
		if st.replacedBy == "" {
			break
		}
	}
	return false
}

func (s *Server) correctionPeriodKnown(workspace, period string) bool {
	if !s.closingUsable() {
		return false
	}
	_, err := s.closing.registry.CycleOf(workspace, closingCyclePrefix+period)
	return err == nil
}

func (s *Server) correctionDerived(workspace, period string, sp *correctionSpace) ([]string, []string, bool) {
	suggested, unlinked := []string{}, []string{}
	if !s.closingUsable() {
		return suggested, unlinked, true
	}
	cycle := closingCyclePrefix + period
	c := s.closing.close(workspace, cycle)
	if c == nil || c.State != closingCloseClosed {
		return suggested, unlinked, false
	}
	for _, customer := range c.Customers {
		_, current, _, err := s.billRunTargetCandidates(workspace, customer.Contract, period)
		if err != nil {
			return []string{}, []string{}, true
		}
		if billRunChangedAfterClose(c, customer.Contract, current) {
			suggested = append(suggested, customer.Contract)
		}
	}
	a := s.financialIssuance
	if a == nil {
		return suggested, unlinked, false
	}
	for id, p := range a.drafts {
		if p.Workspace != workspace {
			continue
		}
		source, err := draftOriginSource(p)
		if err != nil || source.Basis.Period != period {
			continue
		}
		observed, err := a.retainedDraft(workspace, id)
		if err != nil {
			continue
		}
		o := a.observeDraft(observed)
		if !o.HasReview || o.Review.State != billRunIssuedReview || o.Module != billRunIssuedModule {
			continue
		}
		if sp != nil && (sp.docs[id] != nil || sp.replacements[id] != "") {
			continue
		}
		used, err := serverCorrectionLive{s: s}.evidence(workspace, correctionDoc{Draft: id, Contract: source.Basis.Contract.ContractID, Period: period})
		if err != nil {
			return []string{}, []string{}, true
		}
		if !used {
			unlinked = append(unlinked, id)
		}
	}
	sort.Strings(suggested)
	sort.Strings(unlinked)
	return suggested, unlinked, false
}

func correctionQueryAllowed(r *http.Request, detail bool) bool {
	for name, values := range r.URL.Query() {
		if detail || len(values) != 1 || values[0] == "" || name != correctionReadPeriod && name != correctionReadOriginal && name != correctionReadAfter {
			return false
		}
	}
	return true
}

func (s *Server) correctionRead(detail bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		request := r.Header.Get("X-Request-Id")
		s.domain.Lock()
		defer s.domain.Unlock()
		found, ok := s.lookup(r)
		if !ok {
			failCode(w, commands.Unauthenticated, request)
			return
		}
		if !sameToken(r.Header.Get(csrfHeader), found.csrf) {
			fail(w, http.StatusForbidden, CodeCSRF, request)
			return
		}
		answer, code := s.access(found)
		if code != "" {
			failCode(w, code, request)
			return
		}
		if code := s.closingReadAllowed(answer); code != "" {
			failCode(w, code, request)
			return
		}
		if !correctionQueryAllowed(r, detail) {
			failCode(w, commands.InvalidRequest, request)
			return
		}
		if !s.correctionsUsable() {
			failCode(w, commands.DependencyUnavailable, request)
			return
		}
		workspace := answer.Workspace()
		var body any
		var err error
		if detail {
			e := s.corrections.entry(workspace, r.PathValue("id"))
			if e == nil {
				err = errCorrectionNotFound
			} else {
				body = correctionDetailRead{Correction: correctionRowOf(e)}
			}
		} else {
			body, err = s.correctionList(workspace, r)
		}
		switch {
		case errors.Is(err, errCorrectionNotFound):
			failCode(w, commands.UnsupportedCommand, request)
		case errors.Is(err, errBadCorrectionQuery):
			failCode(w, commands.InvalidRequest, request)
		case err != nil:
			failCode(w, commands.DependencyUnavailable, request)
		default:
			writeJSON(w, http.StatusOK, request, body)
		}
	}
}

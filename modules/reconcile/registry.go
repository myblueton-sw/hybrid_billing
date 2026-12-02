package reconcile

import (
	"strconv"
	"strings"
	"time"
)

type part struct {
	stated Part
	print  string
	amount *number
}

type line struct {
	stated Line
	print  string
	amount *number
	check  *LineCheck
}

type run struct {
	spec      RunSpec
	print     string
	subject   string
	document  string
	total     *number
	rounding  *number
	cost      *number
	state     State
	wasClosed bool
	parts     map[string]*part
	sources   map[string]bool
	lines     map[string]*line
	rounded   bool
	partIDs   []string
	lineIDs   []string
	internal  *number
	explained *number
	sums      map[Category]*number
	counts    map[Category]int
	residual  *number
	verdict   string
	reason    VoidReason
	version   int
	replaced  bool
	closes    []CloseRecord
	link      *DocumentLink
	counted   *CountedLink
	billing   *billing
	pool      *PoolBalance
	opened    time.Time
	changed   time.Time
}

func join(fields ...string) string {
	var out strings.Builder
	for _, field := range fields {
		out.WriteString(strconv.Itoa(len(field)))
		out.WriteByte(':')
		out.WriteString(field)
	}
	return out.String()
}

func (s Subject) key() (string, string, bool) {
	none := s.Customer == "" && s.Period == "" && s.Charge == "" && s.Pool == ""
	bare := s.Issuer == "" && s.Account == "" && s.Document == "" && s.Revision == 0
	switch s.Basis {
	case ProviderDocument:
		if !none || !validID(s.Issuer) || !validID(s.Account) || !validID(s.Document) || s.Revision < 1 || s.Revision > maxRevision || !validCurrency(s.Currency) {
			return "", "", false
		}
		document := join(s.Issuer, s.Account, s.Document)
		return join(string(s.Basis), document, strconv.Itoa(s.Revision), s.Currency), document, true
	case IndependentPrice:
		if !bare || s.Currency != "" || s.Pool != "" || !validID(s.Customer) || !validID(s.Period) || !validID(s.Charge) {
			return "", "", false
		}
		return join(string(s.Basis), s.Customer, s.Period, s.Charge), "", true
	case InternalCost:
		if !bare || s.Currency != "" || s.Charge != "" || !validID(s.Customer) || !validID(s.Period) || !validID(s.Pool) {
			return "", "", false
		}
		return join(string(s.Basis), s.Customer, s.Period, s.Pool), "", true
	}
	return "", "", false
}

func (r *Registry) shape(s RunSpec) (*run, bool) {
	subject := Subject{Basis: s.Basis, Issuer: s.Issuer, Account: s.Account, Document: s.Document, Revision: s.Revision, Currency: s.Currency, Customer: s.Customer, Period: s.Period, Charge: s.Charge, Pool: s.Pool}
	if s.Basis != ProviderDocument {
		subject.Currency = ""
	}
	key, document, formed := subject.key()
	if !formed || !validID(s.WorkspaceID) || !validID(s.ID) {
		return nil, false
	}
	made := &run{spec: s, subject: key, document: document}
	prints := []string{s.ID, key}
	switch s.Basis {
	case ProviderDocument:
		if s.QuantityComplete || s.QuantityEvidence != "" || s.PriceEvidence != "" || s.Cost != "" || s.CostEvidence != "" || s.PoolEvidence != "" || s.AllocationEvidence != "" {
			return nil, false
		}
		total, parsed := parse(r.profile, s.Total)
		rounding, bounded := parse(r.profile, s.Rounding)
		if !parsed || !bounded || rounding.sign() < 0 || !validID(s.Input) || s.Parts < 1 {
			return nil, false
		}
		made.total, made.rounding = total, rounding
		made.spec.Total, made.spec.Rounding = total.text(), rounding.text()
		prints = append(prints, total.text(), s.Input, strconv.Itoa(s.Parts), rounding.text())
	case IndependentPrice:
		if s.Total != "" || s.Input != "" || s.Parts != 0 || s.Rounding != "" || s.PoolEvidence != "" || s.AllocationEvidence != "" || !validID(s.QuantityEvidence) || !validID(s.PriceEvidence) {
			return nil, false
		}
		if s.Cost != "" || s.Currency != "" || s.CostEvidence != "" {
			cost, parsed := parse(r.profile, s.Cost)
			if !parsed || cost.sign() < 0 || !validCurrency(s.Currency) || !validID(s.CostEvidence) {
				return nil, false
			}
			made.cost, made.spec.Cost = cost, cost.text()
			prints = append(prints, cost.text(), s.Currency, s.CostEvidence)
		}
		prints = append(prints, strconv.FormatBool(s.QuantityComplete), s.QuantityEvidence, s.PriceEvidence)
	case InternalCost:
		if s.Total != "" || s.Input != "" || s.Parts != 0 || s.Rounding != "" || s.QuantityComplete || s.QuantityEvidence != "" || s.PriceEvidence != "" || s.CostEvidence != "" {
			return nil, false
		}
		cost, parsed := parse(r.profile, s.Cost)
		if !parsed || cost.sign() < 0 || !validCurrency(s.Currency) || !validID(s.PoolEvidence) || !validID(s.AllocationEvidence) {
			return nil, false
		}
		made.cost, made.spec.Cost = cost, cost.text()
		prints = append(prints, cost.text(), s.Currency, s.PoolEvidence, s.AllocationEvidence)
	}
	made.print = join(prints...)
	return made, true
}

func (ws *workspace) superseded(held *run) bool {
	return held.spec.Basis == ProviderDocument && (held.replaced || held.spec.Revision < ws.highest[held.document])
}

func (held *run) names(stated Line) string {
	if stated.ItemType == DocumentLine {
		return join(string(stated.ItemType), held.document, strconv.Itoa(held.spec.Revision), stated.Item)
	}
	return join(string(stated.ItemType), stated.Item)
}

func (ws *workspace) release(held *run) {
	for _, made := range held.lines {
		if made.stated.Category != Rounding && ws.items[held.names(made.stated)] == held {
			delete(ws.items, held.names(made.stated))
		}
	}
}

func (r *Registry) Open(spec RunSpec) (State, error) {
	return r.open(spec, nil)
}

func (r *Registry) open(spec RunSpec, link *DocumentLink) (State, error) {
	at, err := r.tick()
	if err != nil {
		return "", err
	}
	made, formed := r.shape(spec)
	if !formed {
		return "", ErrInvalid
	}
	if r.linkedOnly && (spec.Basis != ProviderDocument || link == nil) {
		return "", ErrLinkRequired
	}
	if spec.Basis == ProviderDocument && !r.replaying.Load() && r.onPremises(spec.Issuer) {
		return "", ErrOnPremises
	}
	if link != nil {
		if spec.Basis != ProviderDocument || !link.valid() {
			return "", ErrInvalid
		}
		made.print = join(made.print, link.print())
	}
	if spec.Parts > r.limits.Parts {
		return "", ErrLimit
	}
	rounded := false
	if spec.Basis == ProviderDocument {
		bound := r.rounding[spec.Currency]
		rounded = made.rounding.sign() > 0 && (bound == nil || made.rounding.exceeds(bound))
	}
	r.pmu.RLock()
	_, unscoped := r.scoped(spec.Basis)
	r.pmu.RUnlock()
	reserved := reserve(&r.runs, int64(r.limits.TotalRuns))
	kept := false
	defer func() {
		if reserved && !kept {
			r.runs.Add(-1)
		}
	}()
	ws := r.space(spec.WorkspaceID)
	if ws == nil {
		if unscoped != nil {
			return "", unscoped
		}
		if rounded {
			return "", ErrRejected
		}
		if !reserved {
			return "", ErrLimit
		}
		if ws, err = r.admit(spec.WorkspaceID); err != nil {
			return "", err
		}
	}
	ws.mu.Lock()
	defer ws.mu.Unlock()
	if held := ws.runs[spec.ID]; held != nil {
		if held.print != made.print {
			return "", ErrConflict
		}
		return held.state, nil
	}
	if _, gone := ws.gone[spec.ID]; gone {
		return "", ErrEvicted
	}
	r.pmu.RLock()
	defer r.pmu.RUnlock()
	number, err := r.scoped(spec.Basis)
	if err != nil {
		return "", err
	}
	if ws.subjects[made.subject] != nil || ws.retired[made.subject] != "" {
		return "", ErrConflict
	}
	if spec.Basis == ProviderDocument && (spec.Revision < ws.highest[made.document] || rounded) {
		return "", ErrRejected
	}
	if !reserved || len(ws.runs) >= r.limits.Runs {
		return "", ErrLimit
	}
	made.state, made.version, made.opened, made.changed, made.link = Open, number, at, at, link
	made.parts, made.sources, made.lines = map[string]*part{}, map[string]bool{}, map[string]*line{}
	if spec.Basis != ProviderDocument {
		made.state, made.wasClosed = Closed, true
	} else {
		if spec.Revision > ws.highest[made.document] {
			ws.highest[made.document] = spec.Revision
			for _, earlier := range ws.byDoc[made.document] {
				earlier.replaced = true
				ws.release(earlier)
			}
		}
		ws.byDoc[made.document] = append(ws.byDoc[made.document], made)
	}
	ws.runs[spec.ID] = made
	ws.subjects[made.subject] = made
	kept = true
	if err := r.note(Op{Kind: OpOpen, At: at, Version: number, Spec: &spec, Document: link}); err != nil {
		return "", err
	}
	return made.state, nil
}

func (r *Registry) writable(ws *workspace, held *run, currency string) bool {
	return held.state == Open && !ws.superseded(held) && currency == held.spec.Currency
}

func (r *Registry) Post(workspaceID, id string, stated Part) (State, error) {
	return r.post(workspaceID, id, stated, nil)
}

func (r *Registry) post(workspaceID, id string, stated Part, counted *CountedLink) (State, error) {
	at, err := r.tick()
	if err != nil {
		return "", err
	}
	if !validID(workspaceID) || !validID(id) || !validID(stated.ID) || !validCurrency(stated.Currency) || !stated.Kind.known() || !validID(stated.Source) {
		return "", ErrInvalid
	}
	amount, parsed := parse(r.profile, stated.Amount)
	if !parsed {
		return "", ErrInvalid
	}
	ws := r.locked(workspaceID)
	if ws == nil {
		return "", ErrNotFound
	}
	defer ws.mu.Unlock()
	held := ws.runs[id]
	if held == nil {
		return "", ws.missing(id)
	}
	print := join(stated.ID, amount.text(), stated.Currency, string(stated.Kind), stated.Source)
	if counted != nil {
		print = join(print, counted.print())
	}
	if earlier := held.parts[stated.ID]; earlier != nil {
		if earlier.print != print {
			return "", ErrConflict
		}
		return held.state, nil
	}
	if held.sources[stated.Source] {
		return "", ErrConflict
	}
	if !r.writable(ws, held, stated.Currency) || held.wasClosed || stated.Kind != Billed || len(held.parts) >= held.spec.Parts || (counted == nil) != (held.link == nil) {
		return "", ErrRejected
	}
	stated.Amount = amount.text()
	held.parts[stated.ID] = &part{stated: stated, print: print, amount: amount}
	held.sources[stated.Source] = true
	held.counted = counted
	if err := r.note(Op{Kind: OpPost, At: at, Workspace: workspaceID, ID: id, Part: &stated, Counted: counted}); err != nil {
		return "", err
	}
	return held.state, nil
}

func (r *Registry) Explain(workspaceID, id string, stated Line) (State, error) {
	at, err := r.tick()
	if err != nil {
		return "", err
	}
	if !validID(workspaceID) || !validID(id) || !validID(stated.ID) || !stated.Category.known() || !validCurrency(stated.Currency) || !validID(stated.Evidence) {
		return "", ErrInvalid
	}
	amount, parsed := parse(r.profile, stated.Amount)
	if !parsed || amount.sign() == 0 {
		return "", ErrInvalid
	}
	if stated.Category == Rounding {
		if stated.ItemType != "" || stated.Item != "" {
			return "", ErrInvalid
		}
	} else if (stated.ItemType != DocumentLine && stated.ItemType != InternalItem) || !validID(stated.Item) {
		return "", ErrInvalid
	}
	ws := r.locked(workspaceID)
	if ws == nil {
		return "", ErrNotFound
	}
	defer ws.mu.Unlock()
	held := ws.runs[id]
	if held == nil {
		return "", ws.missing(id)
	}
	print := join(stated.ID, string(stated.Category), amount.text(), stated.Currency, string(stated.ItemType), stated.Item, stated.Evidence)
	if earlier := held.lines[stated.ID]; earlier != nil {
		if earlier.print != print {
			return "", ErrConflict
		}
		return held.state, nil
	}
	if !r.writable(ws, held, stated.Currency) {
		return "", ErrRejected
	}
	if stated.Category == Rounding {
		if held.rounded || amount.exceeds(held.rounding) {
			return "", ErrRejected
		}
	} else if ws.items[held.names(stated)] != nil {
		return "", ErrRejected
	}
	if len(held.lines) >= r.limits.Lines {
		return "", ErrLimit
	}
	stated.Amount = amount.text()
	held.lines[stated.ID] = &line{stated: stated, print: print, amount: amount}
	if stated.Category == Rounding {
		held.rounded = true
	} else {
		ws.items[held.names(stated)] = held
	}
	if err := r.note(Op{Kind: OpExplain, At: at, Workspace: workspaceID, ID: id, Line: &stated}); err != nil {
		return "", err
	}
	return held.state, nil
}

func (r *Registry) Close(workspaceID, id string) (State, string, error) {
	at, err := r.tick()
	if err != nil {
		return "", "", err
	}
	if !validID(workspaceID) || !validID(id) {
		return "", "", ErrInvalid
	}
	ws := r.locked(workspaceID)
	if ws == nil {
		return "", "", ErrNotFound
	}
	defer ws.mu.Unlock()
	held := ws.runs[id]
	if held == nil {
		return "", "", ws.missing(id)
	}
	if held.wasClosed && held.state != Open {
		return held.state, held.verdict, nil
	}
	if held.state != Open || ws.superseded(held) || len(held.parts) != held.spec.Parts {
		return "", "", ErrRejected
	}
	held.internal, held.explained = zero(), zero()
	held.sums, held.counts = map[Category]*number{}, map[Category]int{}
	for _, posted := range held.parts {
		held.internal.add(posted.amount, 1)
	}
	for _, made := range held.lines {
		if held.sums[made.stated.Category] == nil {
			held.sums[made.stated.Category] = zero()
		}
		held.sums[made.stated.Category].add(made.amount, 1)
		held.counts[made.stated.Category]++
		held.explained.add(made.amount, 1)
	}
	held.residual = held.total.copy()
	held.residual.add(held.internal, -1)
	held.residual.add(held.explained, -1)
	held.verdict = Unexplained
	if held.residual.sign() == 0 {
		held.verdict = Explained
	}
	held.state, held.wasClosed, held.changed = Closed, true, at
	held.closes = append(held.closes, CloseRecord{At: at, Verdict: held.verdict, Lines: len(held.lines), Explained: held.explained.text(), Residual: held.residual.text()})
	if err := r.note(Op{Kind: OpClose, At: at, Workspace: workspaceID, ID: id}); err != nil {
		return "", "", err
	}
	return held.state, held.verdict, nil
}

func (r *Registry) Void(workspaceID, id string, reason VoidReason) error {
	at, err := r.tick()
	if err != nil {
		return err
	}
	if !validID(workspaceID) || !validID(id) || !reason.known() {
		return ErrInvalid
	}
	ws := r.locked(workspaceID)
	if ws == nil {
		return ErrNotFound
	}
	defer ws.mu.Unlock()
	held := ws.runs[id]
	if held == nil {
		return ws.missing(id)
	}
	if held.state == Voided {
		if held.reason != reason {
			return ErrConflict
		}
		return nil
	}
	held.state, held.reason, held.changed = Voided, reason, at
	delete(ws.subjects, held.subject)
	ws.release(held)
	return r.note(Op{Kind: OpVoid, At: at, Workspace: workspaceID, ID: id, Void: reason})
}

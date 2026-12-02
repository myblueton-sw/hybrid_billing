package reconcile

import "sort"

const (
	RefusedSealed     = "sealed_bundle"
	RefusedCited      = "cited_by_sealed_bundle"
	RefusedLinked     = "billing_linked"
	RefusedPool       = "pool_balanced"
	RefusedOpen       = "run_open"
	RefusedSuperseded = Superseded
	RefusedEvicted    = "evicted"
)

var blockErrors = map[string]error{RefusedSealed: ErrSealedBundle, RefusedLinked: ErrBillingLinked, RefusedPool: ErrPoolHeld, RefusedOpen: ErrRejected,
	RefusedSuperseded: ErrRejected}

type Refusals struct {
	Void       []string
	Correction []string
}

type Blocker struct {
	Run      string
	Revision int
	Evicted  bool
	Reasons  []string
}

type Blockers struct {
	Total int
	Runs  []Blocker
}

func (held *run) voidReasons() []string {
	var out []string
	if held.sealed() {
		out = append(out, RefusedSealed)
	}
	if held.billing != nil {
		out = append(out, RefusedLinked)
	}
	if held.pool != nil {
		out = append(out, RefusedPool)
	}
	return out
}

func (held *run) correctionReasons(from int) []string {
	var out []string
	if held.sealed() {
		out = append(out, RefusedSealed)
	}
	if held.billing != nil {
		out = append(out, RefusedLinked)
	}
	if held.state == Open {
		out = append(out, RefusedOpen)
	}
	if held.spec.Revision < from {
		out = append(out, RefusedSuperseded)
	}
	return out
}

func (r *Registry) citation(workspaceID string, artifacts []string) []string {
	box := r.bundles.Load()
	if box == nil {
		return nil
	}
	switch box.citing(workspaceID, artifacts) {
	case nil:
		return nil
	case ErrSealedBundle:
		return []string{RefusedCited}
	}
	return []string{InputsUnavailable}
}

func (r *Registry) Refusals(workspaceID, id string) (Refusals, error) {
	if _, err := r.tick(); err != nil {
		return Refusals{}, err
	}
	if !validID(workspaceID) || !validID(id) {
		return Refusals{}, ErrInvalid
	}
	ws := r.locked(workspaceID)
	if ws == nil {
		return Refusals{}, ErrNotFound
	}
	held := ws.runs[id]
	if held == nil {
		defer ws.mu.Unlock()
		return Refusals{}, ws.missing(id)
	}
	var void, correction, billed []string
	if held.state == Voided {
		void = []string{IsVoided}
	} else if held.spec.Basis == ProviderDocument {
		correction = held.correctionReasons(ws.highest[held.document])
		if held.billing != nil {
			billed = []string{held.billing.artifact}
		}
	}
	void = append(void, held.voidReasons()...)
	cited := held.artifacts()
	ws.mu.Unlock()
	out := Refusals{Void: append(r.citation(workspaceID, cited), void...), Correction: correction}
	if len(billed) > 0 {
		out.Correction = append(r.citation(workspaceID, billed), correction...)
	}
	return out, nil
}

func (r *Registry) CorrectionBlockers(workspaceID, issuer, account, document string) (Blockers, error) {
	if _, err := r.tick(); err != nil {
		return Blockers{}, err
	}
	if !validID(workspaceID) || !validID(issuer) || !validID(account) || !validID(document) {
		return Blockers{}, ErrInvalid
	}
	ws := r.locked(workspaceID)
	if ws == nil {
		return Blockers{}, ErrNotFound
	}
	name := join(issuer, account, document)
	if ws.highest[name] == 0 {
		ws.mu.Unlock()
		return Blockers{}, ErrNotFound
	}
	var found []Blocker
	billed := map[int]string{}
	for _, held := range ws.byDoc[name] {
		if held.state == Voided {
			continue
		}
		if reasons := held.correctionReasons(ws.highest[name]); len(reasons) > 0 {
			if held.billing != nil {
				billed[len(found)] = held.billing.artifact
			}
			found = append(found, Blocker{Run: held.spec.ID, Revision: held.spec.Revision, Reasons: reasons})
		}
	}
	for _, id := range ws.buried[name] {
		if stone := ws.gone[id]; stone.State != Voided {
			found = append(found, Blocker{Run: id, Revision: stone.Subject.Revision, Evicted: true, Reasons: []string{RefusedEvicted}})
		}
	}
	ws.mu.Unlock()
	for index, artifact := range billed {
		found[index].Reasons = append(r.citation(workspaceID, []string{artifact}), found[index].Reasons...)
	}
	sort.Slice(found, func(i, j int) bool {
		if found[i].Revision != found[j].Revision {
			return found[i].Revision < found[j].Revision
		}
		return found[i].Run < found[j].Run
	})
	out := Blockers{Total: len(found)}
	if len(found) > r.limits.Listed {
		found = found[:r.limits.Listed]
	}
	out.Runs = found
	return out, nil
}

func (r *Registry) RunBilling(workspaceID, id string) (*BillingLink, error) {
	if _, err := r.tick(); err != nil {
		return nil, err
	}
	if !validID(workspaceID) || !validID(id) {
		return nil, ErrInvalid
	}
	ws := r.locked(workspaceID)
	if ws == nil {
		return nil, ErrNotFound
	}
	defer ws.mu.Unlock()
	held := ws.runs[id]
	if held == nil {
		return nil, ws.missing(id)
	}
	if held.billing == nil {
		return nil, nil
	}
	made := held.billingView()
	return &made, nil
}

package contracts

func GraceUntil(versions []Policy, end Day) (Day, bool) {
	policy, held := PolicyOn(versions, end)
	if !held {
		return Day{}, false
	}
	until, err := end.Add(policy.GraceDays)
	return until, err == nil
}

func (found *contract) settleRefusal(asOf Day) error {
	if found.state != PendingFinal {
		return ErrState
	}
	if found.open() {
		return ErrRejected
	}
	last, over := ended(found.holding(found.sequence))
	if !over {
		return nil
	}
	if len(found.evidence) == 0 {
		return ErrRejected
	}
	latest := found.evidence[len(found.evidence)-1]
	until, graced := GraceUntil(found.versions(found.sequence), last)
	if latest.evidence.Kind != Secured || latest.sequence <= found.entered || latest.sequence <= found.batch ||
		latest.evidence.CoveredUntil.Before(last) || !graced || asOf.Before(until) {
		return ErrRejected
	}
	return nil
}

func (r *Registry) SettleCheck(workspace, id string, expected uint64, asOf Day) error {
	if r != nil {
		r.mu.Lock()
		defer r.mu.Unlock()
	}
	found, err := r.at(workspace, id, 0)
	switch {
	case err != nil:
		return err
	case r.failed:
		return ErrJournal
	case !asOf.Valid():
		return ErrInvalid
	case expected != found.sequence:
		return ErrConflict
	}
	if err := found.settleRefusal(asOf); err != nil {
		return err
	}
	if !r.room(found, false) {
		return ErrLimit
	}
	return nil
}

func (r *Registry) Settle(workspace, id string, expected uint64, write string, asOf Day) (Outcome, error) {
	record := Record{Write: write, Kind: WriteSettle, AsOf: asOf}
	if r != nil {
		r.mu.Lock()
		defer r.mu.Unlock()
	}
	found, outcome, replay, err := r.begin(workspace, id, expected, record)
	if err != nil || replay {
		return outcome, err
	}
	now := r.now()
	if !asOf.Valid() {
		return Outcome{}, ErrInvalid
	}
	if found == nil {
		return Outcome{}, ErrNotFound
	}
	if err := found.settleRefusal(asOf); err != nil {
		return Outcome{}, err
	}
	if !r.room(found, false) {
		return Outcome{}, ErrLimit
	}
	if err := r.note(workspace, id, found, record, Settled, now); err != nil {
		return Outcome{}, err
	}
	return r.commit(workspace, found, record, Settled, now), nil
}

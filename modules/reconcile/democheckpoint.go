package reconcile

import "github.com/myblueton-sw/hybrid_billing/internal/demostate"

func (r *Registry) DemoCheckpoint(c *demostate.Codec, scope string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.pmu.Lock()
	defer r.pmu.Unlock()
	for _, ws := range r.workspaces {
		ws.mu.Lock()
		defer ws.mu.Unlock()
	}
	if err := c.Fields(func(x any) []any {
		switch v := x.(type) {
		case *workspace:
			return []any{&v.runs, &v.subjects, &v.highest, &v.byDoc, &v.items, &v.balanced, &v.pending, &v.history, &v.gone, &v.buried, &v.retired, &v.voids, &v.decided}
		case *part:
			return []any{&v.stated, &v.print, &v.amount}
		case *line:
			return []any{&v.stated, &v.print, &v.amount, &v.check}
		case *run:
			return []any{&v.spec, &v.print, &v.subject, &v.document, &v.total, &v.rounding, &v.cost, &v.state, &v.wasClosed, &v.parts, &v.sources, &v.lines, &v.rounded, &v.partIDs, &v.lineIDs, &v.internal, &v.explained, &v.sums, &v.counts, &v.residual, &v.verdict, &v.reason, &v.version, &v.replaced, &v.closes, &v.link, &v.counted, &v.billing, &v.pool, &v.opened, &v.changed}
		case *number:
			return []any{&v.coefficient, &v.scale}
		case *billing:
			return []any{&v.customer, &v.period, &v.artifact, &v.bundles, &v.linked}
		case *correction:
			return []any{&v.stated, &v.proposer, &v.approver, &v.closer, &v.voided, &v.proposed, &v.decided}
		case *voidProposal:
			return []any{&v.run, &v.reason, &v.proposer, &v.approver, &v.closer, &v.proposed, &v.decided}
		case *version:
			return []any{&v.number, &v.profile, &v.installed, &v.proposer, &v.approver, &v.proposed, &v.decided}
		}
		return nil
	}, &r.now, &r.workspaces, &r.versions, &r.pending); err != nil {
		return err
	}
	for k := range r.workspaces {
		if k != scope {
			return demostate.ErrInvalid
		}
	}
	if c.Reading() {
		var n int64
		for _, w := range r.workspaces {
			n += int64(len(w.runs))
		}
		r.runs.Store(n)
	}
	return nil
}

package receivables

import "github.com/myblueton-sw/hybrid_billing/internal/demostate"

func (r *Registry) DemoCheckpoint(c *demostate.Codec, workspace string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if err := c.Fields(func(x any) []any {
		switch v := x.(type) {
		case *term:
			return []any{&v.view}
		case *binding:
			return []any{&v.original, &v.view, &v.location, &v.issued}
		case *document:
			return []any{&v.view, &v.binding, &v.amount, &v.location, &v.extensions, &v.allocations, &v.reversals, &v.holds}
		case *extension:
			return []any{&v.view, &v.doc}
		case *allocation:
			return []any{&v.view, &v.doc, &v.amount, &v.reversal}
		case *reversal:
			return []any{&v.view, &v.alloc}
		case *hold:
			return []any{&v.view, &v.doc}
		case *space:
			return []any{&v.terms, &v.bindings, &v.contracts, &v.documents, &v.extensions, &v.allocations, &v.reversals, &v.holds, &v.confirmations}
		}
		return nil
	}, &r.now, &r.workspaces); err != nil {
		return err
	}
	for k := range r.workspaces {
		if k != workspace {
			return demostate.ErrInvalid
		}
	}
	return nil
}

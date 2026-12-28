package protected

import "github.com/myblueton-sw/hybrid_billing/internal/demostate"

func (r *Registry) DemoCheckpoint(c *demostate.Codec, workspace string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if err := c.Fields(func(x any) []any {
		switch v := x.(type) {
		case *change:
			return []any{&v.view, &v.approved}
		case *key:
			return []any{&v.subject, &v.field}
		case *space:
			return []any{&v.revision, &v.active, &v.pending, &v.dropped, &v.history, &v.channels, &v.holders, &v.changes, &v.byField}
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

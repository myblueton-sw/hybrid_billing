package approvals

import "github.com/myblueton-sw/hybrid_billing/internal/demostate"

func (r *Registry) DemoCheckpoint(c *demostate.Codec, workspace string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if err := c.Fields(func(x any) []any {
		switch v := x.(type) {
		case *authority:
			return []any{&v.view, &v.limit}
		case *entry:
			return []any{&v.e, &v.amount}
		case *request:
			return []any{&v.view, &v.amount, &v.entries, &v.excluded, &v.approvers, &v.deciders, &v.executed}
		case *execution:
			return []any{&v.view, &v.req}
		case *space:
			return []any{&v.admins, &v.proposals, &v.policies, &v.authorities, &v.requests, &v.targets, &v.executions, &v.keys}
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

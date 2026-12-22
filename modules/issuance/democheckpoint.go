package issuance

import "github.com/myblueton-sw/hybrid_billing/internal/demostate"

func (r *Registry) DemoCheckpoint(c *demostate.Codec, workspace string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if err := c.Fields(func(x any) []any {
		switch v := x.(type) {
		case *kind:
			return []any{&v.view}
		case *series:
			return []any{&v.view, &v.numbers}
		case *draft:
			return []any{&v.revisions, &v.current, &v.reserved, &v.cancelled, &v.document}
		case *document:
			return []any{&v.view, &v.file, &v.token, &v.running, &v.credits}
		case *space:
			return []any{&v.kinds, &v.series, &v.byKind, &v.prefixes, &v.drafts, &v.documents, &v.external, &v.numbers}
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

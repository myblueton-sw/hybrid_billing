package erpledger

import "github.com/myblueton-sw/hybrid_billing/internal/demostate"

func (r *Registry) DemoCheckpoint(c *demostate.Codec, workspace string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if err := c.Fields(func(x any) []any {
		switch v := x.(type) {
		case *amounts:
			return []any{&v.net, &v.tax, &v.quantity}
		case *submission:
			return []any{&v.view, &v.lines, &v.conn}
		case *connection:
			return []any{&v.view, &v.caps}
		case *mappingKey:
			return []any{&v.connection, &v.kind, &v.platform}
		case *surveyKey:
			return []any{&v.connection, &v.customer, &v.period}
		case *space:
			return []any{&v.connections, &v.mappings, &v.mappingCount, &v.anchors, &v.anchorAuthor, &v.covering, &v.surveys, &v.submissions, &v.bySource, &v.externals, &v.documents, &v.observations, &v.orphans, &v.orphanSeen}
		case *link:
			return []any{&v.view, &v.values, &v.sub}
		case *document:
			return []any{&v.view, &v.conn, &v.rows, &v.links, &v.author, &v.at}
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

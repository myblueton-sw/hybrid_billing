package inputreview

import "github.com/myblueton-sw/hybrid_billing/internal/demostate"

func (r *Registry) DemoCheckpoint(c *demostate.Codec, workspace string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if err := c.Fields(nil, &r.now, &r.records, &r.publications); err != nil {
		return err
	}
	for k, v := range r.records {
		if k[0] != workspace || v.Evidence.Scope.Workspace != workspace {
			return demostate.ErrInvalid
		}
	}
	for k := range r.publications {
		if k.Workspace != workspace {
			return demostate.ErrInvalid
		}
	}
	return nil
}

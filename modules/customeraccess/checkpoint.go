package customeraccess

import (
	"context"
	"reflect"
)

type Checkpoint struct {
	store        *Store
	action       Action
	installation string
	workspace    string
	subject      string
	epoch        uint64
	selection    Selection
	stamp        authorityStamp
}

func (s *Service) Capture(ctx context.Context, request Selection) (*Checkpoint, error) {
	if ctx == nil || s == nil || s.store == nil || !s.validSelection(request) {
		return nil, ErrDenied
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	request = copySelection(request)
	admitted, err := s.admit(ctx)
	if err != nil {
		return nil, ErrDenied
	}
	if err := admitted.confirm(); err != nil {
		return nil, err
	}
	s.store.mu.RLock()
	stamp, err := s.store.authorize(admitted, request, s.action)
	s.store.mu.RUnlock()
	if err != nil {
		return nil, err
	}
	if err := admitted.confirm(); err != nil {
		return nil, err
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return &Checkpoint{store: s.store, action: s.action, installation: admitted.installation, workspace: admitted.workspace, subject: admitted.subject, epoch: admitted.epoch, selection: request, stamp: stamp}, nil
}

func (c *Checkpoint) matches(s *Service, admitted Admitted, request Selection, stamp authorityStamp) bool {
	return c.store == s.store && c.action == s.action && c.installation == admitted.installation && c.workspace == admitted.workspace && c.subject == admitted.subject && c.epoch == admitted.epoch && reflect.DeepEqual(c.selection, request) && c.stamp.equals(stamp)
}

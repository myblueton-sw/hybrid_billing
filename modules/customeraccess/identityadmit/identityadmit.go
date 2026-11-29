package identityadmit

import (
	"errors"

	ca "github.com/myblueton-sw/hybrid_billing/modules/customeraccess"
	"github.com/myblueton-sw/hybrid_billing/modules/customeraccess/internal/seal"
	"github.com/myblueton-sw/hybrid_billing/modules/identity"
)

type Binding struct {
	boundary *identity.Boundary
	source   *source
	key      seal.Key
}

type source struct {
	view *identity.Subjects
	key  seal.Key
}

func New(registry *identity.Registry) *Binding {
	if registry == nil || registry.Clock() == nil {
		return nil
	}
	key := seal.NewKey()
	src := &source{view: registry.Subjects(), key: key}
	if !key.Bind(src) {
		return nil
	}
	return &Binding{boundary: registry.Boundary(), source: src, key: key}
}

func (b *Binding) Source() ca.SubjectSource {
	if b == nil || b.source == nil {
		return nil
	}
	return b.source
}

func (b *Binding) Admit(answer identity.Answer) (ca.Admitted, error) {
	if b == nil || b.boundary == nil || !b.key.Valid() {
		return ca.Admitted{}, ca.ErrUnavailable
	}
	if err := b.boundary.Recheck(answer); errors.Is(err, identity.ErrUnavailable) {
		return ca.Admitted{}, ca.ErrUnavailable
	} else if err != nil {
		return ca.Admitted{}, ca.ErrDenied
	}
	if answer.Kind() != identity.Human {
		return ca.Admitted{}, ca.ErrDenied
	}
	boundary := b.boundary
	return ca.Admit(seal.New(b.key), answer.Installation(), answer.Workspace(), answer.User(), answer.Epoch(), answer.NotAfter(), func() error {
		return boundary.Recheck(answer)
	})
}

func (s *source) Subject(id string) (string, bool, uint64, bool) {
	kind, state, epoch, found := s.view.Subject(id)
	if !found {
		return "", false, 0, false
	}
	switch kind {
	case identity.Human:
		return "human", state == identity.Active, epoch, true
	case identity.Service:
		return "service", state == identity.Active, epoch, true
	default:
		return "", false, 0, false
	}
}

func (s *source) Member(workspace, id string) (uint64, bool) { return s.view.Member(workspace, id) }

func (s *source) Generation() uint64 { return s.view.Generation() }

func (s *source) Key() seal.Key { return s.key }

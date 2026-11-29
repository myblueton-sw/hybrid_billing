package customeraccess_test

import (
	"sync"

	"github.com/myblueton-sw/hybrid_billing/modules/customeraccess/internal/seal"
)

type fakeUser struct {
	kind   string
	active bool
	epoch  uint64
	member bool
	joined uint64
}

type fakeSource struct {
	mu         sync.Mutex
	key        seal.Key
	users      map[string]fakeUser
	generation uint64
	during     func()
}

func newSource() *fakeSource {
	s := &fakeSource{key: seal.NewKey(), users: map[string]fakeUser{}, generation: 1}
	s.key.Bind(s)
	return s
}

func (s *fakeSource) Subject(id string) (string, bool, uint64, bool) {
	s.mu.Lock()
	found, ok := s.users[id]
	during := s.during
	s.during = nil
	s.mu.Unlock()
	if during != nil {
		during()
	}
	if !ok {
		return "", false, 0, false
	}
	return found.kind, found.active, found.epoch, true
}

func (s *fakeSource) Member(workspace, id string) (uint64, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	found, ok := s.users[id]
	if !ok || !found.active || workspace != "workspace-a" || !found.member {
		return 0, false
	}
	return found.joined, true
}

func (s *fakeSource) Generation() uint64 {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.generation
}

func (s *fakeSource) Key() seal.Key { return s.key }

func (s *fakeSource) human(id string) {
	s.change(id, func(u *fakeUser) { *u = fakeUser{kind: "human", active: true, epoch: 1, member: true, joined: 1} })
}

func (s *fakeSource) change(id string, apply func(*fakeUser)) {
	s.mu.Lock()
	defer s.mu.Unlock()
	found := s.users[id]
	apply(&found)
	s.users[id] = found
	s.generation++
}

func (s *fakeSource) setGeneration(generation uint64) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.generation = generation
}

func (s *fakeSource) duringNextSubject(hook func()) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.during = hook
}

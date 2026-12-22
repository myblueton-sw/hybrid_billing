package server

import (
	"slices"
	"time"

	"github.com/myblueton-sw/hybrid_billing/modules/accesshistory"
)

type loginChoice struct {
	login, user, pre  string
	generation, epoch uint64
	at                time.Time
	spaces            []string
}

type choiceBody struct {
	Token  string   `json:"selection_token"`
	Spaces []string `json:"workspaces"`
}

func (s *Server) loginOptions(login string, at time.Time) (string, uint64, []string) {
	resolved, err := s.identity.Boundary().Resolve(LoginTriple(login))
	if err != nil {
		return "", 0, nil
	}
	var pending invite
	if i, ok := s.dir.invitation(login, s.clock()); ok && !s.held() {
		pending = i
	}
	roles, epoch := s.identity.Subjects().LoginMemberships(resolved.User, s.bootWorkspace, pending.id, pending.verifier)
	var spaces []string
	for id, role := range roles {
		if validWorkspace(id) && s.loginPolicy(resolved.User, id, role, at) == nil {
			spaces = append(spaces, id)
		}
	}
	slices.Sort(spaces)
	return resolved.User, epoch, spaces
}

const choiceTTL = 2 * time.Minute

func (s *Server) passwordLogin(login, workspace, pre string, secure bool, generation uint64) (signInResult, *choiceBody) {
	s.domain.Lock()
	defer s.domain.Unlock()
	now := s.clock()
	if s.dir.generations[login] != generation {
		return signInResult{refusal: accesshistory.ReasonCredentials}, nil
	}
	if workspace == "" {
		user, epoch, spaces := s.loginOptions(login, now)
		switch len(spaces) {
		case 0:
			return signInResult{refusal: accesshistory.ReasonAccess}, nil
		case 1:
			workspace = spaces[0]
		default:
			return signInResult{}, s.issueChoice(loginChoice{login: login, user: user, epoch: epoch, generation: generation, pre: pre, at: now, spaces: spaces})
		}
	}
	return s.signInLocked(login, workspace, secure, generation, now), nil
}

func (s *Server) issueChoice(c loginChoice) *choiceBody {
	if s.loginChoices == nil {
		s.loginChoices = make(map[string]loginChoice)
	}
	for k, v := range s.loginChoices {
		if !c.at.Before(v.at.Add(choiceTTL)) || v.pre == c.pre {
			delete(s.loginChoices, k)
		}
	}
	if len(s.loginChoices) >= 128 {
		return nil
	}
	token := encode(random(tokenBytes))
	s.loginChoices[token] = c
	return &choiceBody{Token: token, Spaces: c.spaces}
}

func (s *Server) completeChoice(token, pre, workspace string, secure bool) (string, signInResult) {
	s.domain.Lock()
	defer s.domain.Unlock()
	denied := signInResult{refusal: accesshistory.ReasonCredentials}
	c, ok := s.loginChoices[token]
	if !ok || !sameToken(c.pre, pre) {
		return "", denied
	}
	delete(s.loginChoices, token)
	now := s.clock()
	if now.Before(c.at) || !now.Before(c.at.Add(choiceTTL)) || s.dir.generations[c.login] != c.generation || !slices.Contains(c.spaces, workspace) {
		return c.login, denied
	}
	user, epoch, spaces := s.loginOptions(c.login, c.at)
	if user != c.user || epoch != c.epoch || !slices.Contains(spaces, workspace) {
		return c.login, denied
	}
	return c.login, s.signInLocked(c.login, workspace, secure, c.generation, c.at)
}

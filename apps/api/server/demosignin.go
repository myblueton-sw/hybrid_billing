package server

import (
	"net/http"

	"github.com/myblueton-sw/hybrid_billing/modules/commands"
)

const demoPasswordBytes = 18

type demoLogin struct {
	Login    string `json:"login"`
	Password string `json:"password"`
}

func (s *Server) demoSignIn() bool { return s.cfg.Seed == SeedSample && s.cfg.DemoGrants }

func demoLogins() []string { return []string{AdminLogin, Admin2Login, Admin3Login} }

func (s *Server) seedDemoPasswords() error {
	if !s.demoSignIn() {
		return nil
	}
	s.demo = nil
	logins := demoLogins()
	if s.issuanceRoles() {
		logins = append(logins, replayRequestLogin, replayVerifyLogin, replayReviewLogin)
	}
	if s.issuanceDemo() || s.cfg.PortalPublication == "@sample" || s.cfg.PortalPublication == sampleReissues {
		logins = append(logins, MemberLogin)
		if s.replayAccess() {
			for _, m := range replayRecipients[1:] {
				logins = append(logins, m.login)
			}
		}
	}
	for _, login := range logins {
		password := encode(random(demoPasswordBytes))
		record, err := s.passwords.Hash(LoginKey(login), password)
		if err != nil {
			return err
		}
		if err := s.passwords.Put(LoginKey(login), record); err != nil {
			return err
		}
		s.demo = append(s.demo, demoLogin{Login: login, Password: password})
	}
	return nil
}

func (s *Server) readDemoSignIn(w http.ResponseWriter, r *http.Request) {
	request := r.Header.Get("X-Request-Id")
	if r.Header.Get(clientHeader) != ConsoleClient {
		fail(w, http.StatusForbidden, CodeOrigin, request)
		return
	}
	s.domain.RLock()
	logins := append([]demoLogin{}, s.demo...)
	s.domain.RUnlock()
	if !s.demoSignIn() || len(logins) == 0 {
		failCode(w, commands.UnsupportedCommand, request)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, request, map[string]any{"workspace": SampleWorkspace, "accounts": logins})
}

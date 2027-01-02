package server

import (
	"errors"
	"net/http"
	"net/mail"
	"os"
	"path/filepath"
	"strings"

	"github.com/myblueton-sw/hybrid_billing/modules/commands"
)

const signupMarker = ".local-signup"

func signupConfig(cfg Config) bool {
	if cfg.Seed != SeedNone || cfg.AWSCostAccount != "" || cfg.PortalPublication != "" || len(cfg.Readers) != 0 || len(cfg.Origins) != 1 || cfg.DemoGrants || cfg.PersistDemo {
		return false
	}
	host, ok := cutScheme(cfg.Origins[0])
	return ok && Loopback(host)
}

func (s *Server) prepareData() error {
	dir := s.cfg.Data
	marker := filepath.Join(dir, signupMarker)
	if s.cfg.LocalSignup {
		if err := os.Mkdir(dir, 0700); err != nil {
			return ErrConfig
		}
		if err := writeExclusive(marker, []byte("local\n")); err != nil {
			return err
		}
	} else if _, err := os.Lstat(marker); !errors.Is(err, os.ErrNotExist) {
		return ErrConfig
	}
	return checkData(dir)
}

func (s *Server) signupOpen() bool {
	return s.cfg.LocalSignup && s.boot.live && s.clock().Before(s.boot.expires) && !s.held()
}

func (s *Server) signup(w http.ResponseWriter, r *http.Request) {
	request := r.Header.Get("X-Request-Id")
	if !Loopback(r.RemoteAddr) {
		fail(w, http.StatusForbidden, CodeOrigin, request)
		return
	}
	body, ok := s.unauthenticated(w, r, "email", "password")
	if !ok {
		return
	}
	s.domain.RLock()
	open := s.signupOpen()
	s.domain.RUnlock()
	if !open {
		fail(w, http.StatusConflict, "signup_closed", request)
		return
	}
	email := strings.TrimSpace(body["email"])
	address, err := mail.ParseAddress(email)
	if err != nil || address.Address != email || address.Name != "" || len(email) > 200 {
		failCode(w, commands.InvalidRequest, request)
		return
	}
	body["login"], body["email"] = email, email
	switch code := s.activate(r.Context(), body, true); code {
	case "":
		s.limit.refund()
		headers(w, request)
		w.WriteHeader(http.StatusNoContent)
	case CodeLinkInvalid:
		fail(w, http.StatusConflict, "signup_closed", request)
	case string(commands.DependencyUnavailable):
		failCode(w, commands.DependencyUnavailable, request)
	default:
		fail(w, http.StatusUnprocessableEntity, code, request)
	}
}

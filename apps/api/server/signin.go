package server

import (
	"context"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/myblueton-sw/hybrid_billing/modules/accesshistory"
	"github.com/myblueton-sw/hybrid_billing/modules/authpolicy"
	"github.com/myblueton-sw/hybrid_billing/modules/commands"
	"github.com/myblueton-sw/hybrid_billing/modules/gate"
	"github.com/myblueton-sw/hybrid_billing/modules/identity"
	"github.com/myblueton-sw/hybrid_billing/modules/passwords"
)

const (
	PresessionCookie = "hb_presession"
	presessionPath   = "/api/v1/auth"
	presessionAge    = 10 * time.Minute
	CodeLinkInvalid  = "link_invalid"
	CodePasswordForm = "password_form"
	limiterCapacity  = 30
	limiterRefill    = 2 * time.Second
	derivations      = 4
	setLinkValidity  = 7 * 24 * time.Hour
)

type limiter struct {
	mu     sync.Mutex
	tokens int
	last   time.Time
}

func (l *limiter) take(now time.Time) (bool, time.Duration) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.last.IsZero() {
		l.tokens, l.last = limiterCapacity, now
	}
	gained := max(0, int(now.Sub(l.last)/limiterRefill))
	l.tokens = min(limiterCapacity, l.tokens+gained)
	l.last = l.last.Add(time.Duration(gained) * limiterRefill)
	if l.tokens == 0 {
		return false, l.last.Add(limiterRefill).Sub(now)
	}
	l.tokens--
	return true, 0
}

func (l *limiter) refund() {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.tokens = min(limiterCapacity, l.tokens+1)
}

type activation struct {
	verifier identity.Verifier
	expires  time.Time
	live     bool
	file     string
}

func NormalizeLogin(login string) (string, bool) {
	if !utf8.ValidString(login) || len(login) < 3 || len(login) > 200 {
		return "", false
	}
	out := []byte(login)
	for _, r := range login {
		if r < 0x20 || r == 0x7f || r >= 0x80 && r < 0xa0 {
			return "", false
		}
	}
	for i, c := range out {
		if c >= 'A' && c <= 'Z' {
			out[i] = c + 'a' - 'A'
		}
	}
	return string(out), true
}

func LoginTriple(login string) identity.Triple {
	return identity.Triple{Connection: PasswordLink, Issuer: Installation, Subject: login}
}

func LoginKey(login string) passwords.Key { return passwords.Key{Issuer: Installation, Subject: login} }

func decodeStrings(r io.Reader, allowed ...string) (map[string]string, error) {
	d := json.NewDecoder(r)
	if err := expectDelim(d, '{'); err != nil {
		return nil, err
	}
	out := map[string]string{}
	for d.More() {
		name, err := stringValue(d)
		if err != nil {
			return nil, err
		}
		if _, dup := out[name]; dup || !contains(allowed, name) {
			return nil, errShape
		}
		if out[name], err = stringValue(d); err != nil {
			return nil, err
		}
	}
	if err := expectDelim(d, '}'); err != nil {
		return nil, err
	}
	if _, err := d.Token(); err != io.EOF {
		if tooLarge(err) {
			return nil, err
		}
		return nil, errShape
	}
	return out, nil
}

func contains(list []string, v string) bool {
	for _, item := range list {
		if item == v {
			return true
		}
	}
	return false
}

func (s *Server) presession(w http.ResponseWriter, r *http.Request) {
	request := r.Header.Get("X-Request-Id")
	if r.Header.Get(clientHeader) != ConsoleClient {
		fail(w, http.StatusForbidden, CodeOrigin, request)
		return
	}
	token := encode(random(tokenBytes))
	path := presessionPath
	if s.cfg.AWSCostAccount != "" {
		path = ownerPath + "/v1/auth"
	}
	http.SetCookie(w, &http.Cookie{Name: PresessionCookie, Value: token, Path: path, HttpOnly: true, SameSite: http.SameSiteStrictMode,
		Secure: r.TLS != nil, MaxAge: int(presessionAge / time.Second)})
	writeJSON(w, http.StatusOK, request, map[string]string{"csrf_token": token})
}

func preChecked(r *http.Request) bool {
	c, err := r.Cookie(PresessionCookie)
	header := r.Header.Get(csrfHeader)
	return err == nil && header != "" && subtle.ConstantTimeCompare([]byte(c.Value), []byte(header)) == 1
}

func (s *Server) unauthenticated(w http.ResponseWriter, r *http.Request, allowed ...string) (map[string]string, bool) {
	request := r.Header.Get("X-Request-Id")
	if !preChecked(r) {
		fail(w, http.StatusForbidden, CodeCSRF, request)
		return nil, false
	}
	body, err := decodeStrings(r.Body, allowed...)
	if err != nil {
		if tooLarge(err) {
			fail(w, http.StatusRequestEntityTooLarge, CodeBodyTooLarge, request)
		} else {
			failCode(w, commands.InvalidRequest, request)
		}
		return nil, false
	}
	if ok, wait := s.limit.take(s.clock()); !ok {
		w.Header().Set("Retry-After", retryAfter(wait))
		writeJSON(w, http.StatusTooManyRequests, request, errorBody{Code: string(commands.RateLimited), Retry: true, NextAction: string(commands.NextRetry),
			RequestID: request, RetryAfterMS: retryMillis(wait)})
		return nil, false
	}
	return body, true
}

func retryMillis(wait time.Duration) int64 {
	return int64((wait + time.Millisecond - 1) / time.Millisecond)
}

func retryAfter(wait time.Duration) string {
	return strconv.FormatInt(int64((wait+time.Second-1)/time.Second), 10)
}

func (s *Server) derive(ctx context.Context, work func()) bool {
	if ctx.Err() != nil {
		return false
	}
	select {
	case s.slots <- struct{}{}:
	case <-ctx.Done():
		return false
	}
	defer func() { <-s.slots }()
	work()
	return true
}

type loginBody struct {
	User      string `json:"user"`
	Workspace string `json:"workspace"`
	Role      string `json:"role"`
	Login     string `json:"login"`
	CSRF      string `json:"csrf_token"`
}

func (s *Server) login(w http.ResponseWriter, r *http.Request) {
	request := r.Header.Get("X-Request-Id")
	body, ok := s.unauthenticated(w, r, "workspace", "login", "password", "selection_token")
	if !ok {
		return
	}
	workspace, explicit := body["workspace"]
	if token, selecting := body["selection_token"]; selecting {
		if len(body) != 2 || !validWorkspace(workspace) || token == "" {
			failCode(w, commands.InvalidRequest, request)
			return
		}
		login, got := s.completeChoice(token, r.Header.Get(csrfHeader), workspace, r.TLS != nil)
		s.writeLogin(w, r, login, got)
		return
	}
	login, valid := NormalizeLogin(body["login"])
	if !valid || (explicit && !validWorkspace(workspace)) {
		failCode(w, commands.InvalidRequest, request)
		return
	}
	s.domain.RLock()
	generation := s.dir.generations[login]
	s.domain.RUnlock()
	var result string
	if !s.derive(r.Context(), func() { result = s.passwords.Verify(LoginKey(login), body["password"]) }) {
		failCode(w, commands.DependencyUnavailable, request)
		return
	}
	if result != passwords.ResultOK {
		failCode(w, commands.Unauthenticated, request)
		reason := accesshistory.ReasonWrongPass
		if result == passwords.ResultLocked {
			reason = accesshistory.ReasonLocked
		}
		s.recordRefused(s.historyUser(login), reason, r)
		return
	}
	got, choice := s.passwordLogin(login, workspace, r.Header.Get(csrfHeader), r.TLS != nil, generation)
	if choice != nil {
		writeJSON(w, http.StatusOK, request, choice)
		return
	}
	s.writeLogin(w, r, login, got)
}

func (s *Server) writeLogin(w http.ResponseWriter, r *http.Request, login string, got signInResult) {
	request := r.Header.Get("X-Request-Id")
	if !got.ok && (got.refusal == "" || s.sessions.overflowed(login)) {
		failCode(w, commands.DependencyUnavailable, request)
		return
	}
	if !got.ok {
		failCode(w, commands.Unauthenticated, request)
		s.recordRefused(s.historyUser(login), got.refusal, r)
		return
	}
	s.limit.refund()
	if s.cfg.AWSCostAccount != "" {
		if !s.pairLogin(w, r, got) {
			s.rollbackOpened(got.verifier, true)
			failCode(w, commands.DependencyUnavailable, request)
			return
		}
	} else {
		if s.demoSignIn() && r.Header.Get("Sec-Fetch-Site") == "same-origin" {
			s.sessions.mu.Lock()
			if active := s.sessions.byID[got.verifier]; active != nil {
				active.directDemo = true
			}
			s.sessions.mu.Unlock()
		}
		http.SetCookie(w, got.cookie)
		writeJSON(w, http.StatusOK, request, loginBody{User: got.answer.User(), Workspace: got.answer.Workspace(), Role: string(got.answer.Role()), Login: login, CSRF: got.csrf})
	}
	s.recordSignedIn(got.answer.User(), got.answer.Workspace(), got.verifier, r)
}

type signInResult struct {
	cookie   *http.Cookie
	answer   identity.Answer
	csrf     string
	verifier identity.Verifier
	refusal  string
	ok       bool
}

func (s *Server) historyUser(login string) string {
	s.domain.RLock()
	defer s.domain.RUnlock()
	user, _ := s.dir.userOf(login)
	return user
}

func (s *Server) signIn(login, workspace string, secure bool, generation uint64) (*http.Cookie, identity.Answer, string, bool) {
	got := s.signInOutcome(login, workspace, secure, generation)
	return got.cookie, got.answer, got.csrf, got.ok
}

func validWorkspace(id string) bool {
	if id == "" || len(id) > 128 {
		return false
	}
	for i := 0; i < len(id); i++ {
		c := id[i]
		if !(c >= 'A' && c <= 'Z' || c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || c == '.' || c == '_' || c == ':' || c == '-') {
			return false
		}
	}
	return true
}

func (s *Server) signInOutcome(login, workspace string, secure bool, generation uint64) signInResult {
	s.domain.Lock()
	defer s.domain.Unlock()
	return s.signInLocked(login, workspace, secure, generation, s.clock())
}

func (s *Server) signInLocked(login, workspace string, secure bool, generation uint64, at time.Time) signInResult {
	if s.dir.generations[login] != generation {
		return signInResult{refusal: accesshistory.ReasonCredentials}
	}
	if s.sweepRoles() {
		s.counter++
	}
	now := s.clock()
	s.sessions.prune(now.Add(-sessionAbsolute))
	cookie, csrf, v, err := s.openSession(LoginTriple(login), workspace, secure)
	if err != nil {
		return signInResult{refusal: accesshistory.ReasonSessionFail}
	}
	accepted := workspace == s.bootWorkspace && !s.held() && s.acceptPending(login, v, now)
	answer, err := s.identity.Boundary().Access(v, workspace)
	if err == nil {
		err = s.loginPolicy(answer.User(), workspace, answer.Role(), at)
		if err == nil && at.Before(now) {
			s.sessions.reauthenticated(v, at)
		}
	}
	if err != nil {
		s.rollbackOpened(v, true)
		if accepted {
			s.counter++
		}
		return signInResult{refusal: accesshistory.ReasonAccess}
	}
	if _, idle, peekErr := s.identity.Boundary().Peek(v, workspace); peekErr == nil {
		s.sessions.touch(v, idle)
	}
	s.counter++
	return signInResult{cookie: cookie, answer: answer, csrf: csrf, verifier: v, ok: true}
}

func (s *Server) logout(w http.ResponseWriter, r *http.Request) {
	request := r.Header.Get("X-Request-Id")
	clear := &http.Cookie{Name: CookieName, Value: "", Path: CookiePath, HttpOnly: true, SameSite: http.SameSiteStrictMode, MaxAge: -1}
	found, ok := s.sessionFromCookie(r)
	if ok {
		if !sameToken(r.Header.Get(csrfHeader), found.csrf) {
			fail(w, http.StatusForbidden, CodeCSRF, request)
			return
		}
		s.domain.Lock()
		s.logoutSession(found)
		s.counter++
		s.domain.Unlock()
	}
	http.SetCookie(w, clear)
	headers(w, request)
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) activating(token string) bool {
	if s.cfg.LocalSignup || !s.boot.live || !s.clock().Before(s.boot.expires) {
		return false
	}
	raw, err := decodeToken(token)
	v := verifierOf(raw)
	return err == nil && subtle.ConstantTimeCompare(v[:], s.boot.verifier[:]) == 1
}

func decodeToken(token string) ([]byte, error) {
	raw, err := base64.RawURLEncoding.DecodeString(token)
	if err != nil || len(raw) != tokenBytes {
		return nil, errShape
	}
	return raw, nil
}

func (s *Server) peek(w http.ResponseWriter, r *http.Request) {
	request := r.Header.Get("X-Request-Id")
	body, ok := s.unauthenticated(w, r, "token")
	if !ok {
		return
	}
	s.domain.RLock()
	defer s.domain.RUnlock()
	if s.activating(body["token"]) {
		s.limit.refund()
		writeJSON(w, http.StatusOK, request, map[string]string{"purpose": "activate"})
		return
	}
	link, err := s.passwords.Peek(body["token"])
	if err != nil {
		fail(w, http.StatusUnprocessableEntity, CodeLinkInvalid, request)
		return
	}
	s.limit.refund()
	writeJSON(w, http.StatusOK, request, map[string]string{"purpose": link.Purpose, "login": link.Key.Subject})
}

func (s *Server) redeem(w http.ResponseWriter, r *http.Request) {
	request := r.Header.Get("X-Request-Id")
	body, ok := s.unauthenticated(w, r, "token", "password", "login", "email")
	if !ok {
		return
	}
	s.domain.RLock()
	activate := s.activating(body["token"])
	refused := s.held() && (activate || !s.resetLink(body["token"]))
	s.domain.RUnlock()
	var code string
	switch {
	case refused:
		code = string(commands.DependencyUnavailable)
	case activate:
		code = s.activate(r.Context(), body, false)
	default:
		code = s.setPassword(r.Context(), body)
	}
	switch code {
	case "":
		s.limit.refund()
		headers(w, request)
		w.WriteHeader(http.StatusNoContent)
	case string(commands.DependencyUnavailable):
		failCode(w, commands.DependencyUnavailable, request)
	default:
		fail(w, http.StatusUnprocessableEntity, code, request)
	}
}

func (s *Server) resetLink(token string) bool {
	link, err := s.passwords.Peek(token)
	return err != nil || link.Purpose == passwords.PurposeReset
}

func (s *Server) setPassword(ctx context.Context, body map[string]string) string {
	token := body["token"]
	s.domain.RLock()
	link, err := s.passwords.Reserve(token)
	s.domain.RUnlock()
	if err != nil {
		return CodeLinkInvalid
	}
	defer s.passwords.Release(token, link.Hold)
	var record passwords.Record
	if !s.derive(ctx, func() { record, err = s.passwords.Hash(link.Key, body["password"]) }) {
		return string(commands.DependencyUnavailable)
	}
	if err != nil {
		return CodePasswordForm
	}
	if s.pause != nil {
		s.pause()
	}
	s.domain.Lock()
	defer s.domain.Unlock()
	if s.sweepRoles() {
		s.counter++
	}
	login := link.Key.Subject
	if link.Purpose != passwords.PurposeReset && s.held() {
		return string(commands.DependencyUnavailable)
	}
	if link.Purpose == passwords.PurposeReset && !s.resettable(login) {
		return CodeLinkInvalid
	}
	if user, known := s.dir.userOf(login); known && link.Purpose != passwords.PurposeReset && !s.sampleIdentity(user) {
		if s.incarnation(user) != nil {
			return string(commands.DependencyUnavailable)
		}
	}
	if _, err := s.passwords.Commit(token, record); err != nil {
		return CodeLinkInvalid
	}
	s.counter++
	s.dir.dropLink(login)
	if link.Purpose == passwords.PurposeReset {
		s.dir.generations[login]++
		s.endSessions(login, accesshistory.CausePasswordReset)
		return ""
	}
	if v, err := s.probe(login); err == nil {
		s.acceptPending(login, v, s.clock())
		s.endProbe(v)
	}
	return ""
}

func (s *Server) resettable(login string) bool {
	v, err := s.probe(login)
	if err != nil {
		return false
	}
	defer s.endProbe(v)
	answer, err := s.identity.Boundary().Access(v, s.bootWorkspace)
	return err != nil || answer.Role() != identity.Administrator
}

func (s *Server) activate(ctx context.Context, body map[string]string, signup bool) string {
	login, ok := NormalizeLogin(body["login"])
	email := body["email"]
	if !ok || email == "" || len(email) > 254 || !strings.Contains(email, "@") {
		return CodePasswordForm
	}
	var record passwords.Record
	var err error
	if !s.derive(ctx, func() { record, err = s.passwords.Hash(LoginKey(login), body["password"]) }) {
		return string(commands.DependencyUnavailable)
	}
	if err != nil {
		return CodePasswordForm
	}
	if s.pause != nil {
		s.pause()
	}
	s.domain.Lock()
	defer s.domain.Unlock()
	if signup && !s.signupOpen() || !signup && !s.activating(body["token"]) {
		return CodeLinkInvalid
	}
	if s.held() {
		return string(commands.DependencyUnavailable)
	}
	if s.incarnation(s.bootUser) != nil {
		return string(commands.DependencyUnavailable)
	}
	if err := s.identity.Boundary().Bootstrap(s.boot.verifier, s.bootUser, LoginTriple(login), email); err != nil {
		return CodeLinkInvalid
	}
	_ = s.passwords.Put(LoginKey(login), record)
	s.dir.add(s.bootUser, login, email)
	if err := s.grantInstallation(s.bootUser, s.clock()); err != nil {
		s.log.Error("installation grant failed at activation")
	}
	if err := s.grantTrust(s.bootUser, s.clock()); err != nil {
		s.log.Error("trust grant failed at activation")
	}
	if err := s.grantBulk(s.bootUser, s.clock()); err != nil {
		s.log.Error("bulk revocation grant failed at activation")
	}
	if err := s.grantIntegration(s.bootUser, gate.IntegrationRights(), s.clock()); errors.Is(err, errRollback) {
		s.log.Error("integration grants rolled back incompletely")
	} else if err != nil {
		s.log.Error("integration grants failed at activation")
	}
	if s.cfg.AWSCostAccount != "" && s.seedReaderGrants(s.clock(), s.bootUser) != nil {
		s.log.Error("cost reader grant failed at activation")
	}
	s.activationBundles(s.bootUser, s.clock())
	s.boot.live = false
	if !signup {
		_ = os.Remove(s.boot.file)
	}
	s.counter++
	return ""
}

func (s *Server) loginPolicy(user, workspace string, role identity.Role, now time.Time) error {
	var err error
	_, err = s.policy.Evaluate(authpolicy.Principal{User: user, Workspace: workspace, Role: string(role), Kind: authpolicy.KindHuman},
		authpolicy.Authentication{Method: authpolicy.MethodPassword, At: now}, "")
	var refusal authpolicy.Refusal
	if errors.As(err, &refusal) && refusal.Reason == authpolicy.ReasonNoPolicy && workspace == s.bootWorkspace && role == identity.Administrator {
		err = nil
	}
	return err
}

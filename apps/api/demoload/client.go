package demoload

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"strconv"
	"strings"
	"time"
)

const (
	clientHeader     = "X-HB-Client"
	consoleClient    = "console"
	csrfHeader       = "X-CSRF-Token"
	originRefused    = "origin_refused"
	stepUpRequired   = "reauthentication_required"
	revisionConflict = "revision_conflict"
	rateLimited      = "rate_limited"
	limitedTries     = 30
	limitedPause     = 100 * time.Millisecond
	rationale        = "demo data load"
	maxReply         = 4 << 20
)

type reply struct {
	Status   int
	Code     string
	State    string
	Fields   map[string]any
	Revision string
	body     map[string]any
}

func (r reply) field(name string) string {
	if v, ok := r.Fields[name]; ok {
		return fmt.Sprint(v)
	}
	return ""
}

func (r reply) retryAfter() time.Duration {
	ms, err := strconv.Atoi(fmt.Sprint(r.body["retry_after_ms"]))
	if err != nil {
		return limitedPause
	}
	return min(max(time.Duration(ms)*time.Millisecond, limitedPause), time.Second)
}

func (r reply) failure() string {
	detail := fmt.Sprint(r.Status)
	if r.Code != "" {
		detail += " " + r.Code
	}
	if reasons, ok := r.body["fields"].([]any); ok && len(reasons) > 0 {
		detail += fmt.Sprint(" ", reasons)
	}
	return detail
}

type api struct {
	base   *url.URL
	origin string
	http   *http.Client
	pause  func(time.Duration)
	ctx    context.Context
}

type user struct {
	api      *api
	login    string
	password string
	csrf     string
	jar      http.CookieJar
}

func newAPI(base *url.URL, client *http.Client) *api {
	if client == nil {
		client = &http.Client{Timeout: 60 * time.Second}
	}
	return &api{base: base, http: client, pause: time.Sleep, ctx: context.Background()}
}

func newID() string {
	b := make([]byte, 12)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	return hex.EncodeToString(b)
}

func (a *api) send(jar http.CookieJar, csrf, method, path string, body io.Reader, contentType string) (reply, error) {
	if a.ctx.Err() != nil {
		return reply{}, context.Cause(a.ctx)
	}
	req, err := http.NewRequestWithContext(a.ctx, method, a.base.Scheme+"://"+a.base.Host+path, body)
	if err != nil {
		return reply{}, err
	}
	req.Header.Set(clientHeader, consoleClient)
	req.Header.Set("X-Request-Id", newID())
	if csrf != "" {
		req.Header.Set(csrfHeader, csrf)
	}
	if method != http.MethodGet {
		req.Header.Set("Origin", a.origin)
		req.Header.Set("Content-Type", contentType)
	}
	c := *a.http
	c.Jar = jar
	res, err := c.Do(req)
	if err != nil {
		return reply{}, err
	}
	defer res.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(res.Body, maxReply))
	if err != nil {
		return reply{}, err
	}
	out := reply{Status: res.StatusCode}
	if len(raw) > 0 {
		if err := json.Unmarshal(raw, &out.body); err != nil {
			return reply{}, fmt.Errorf("%s %s answered %d with a body that is not a JSON object", method, path, res.StatusCode)
		}
		out.Code, _ = out.body["code"].(string)
		out.State, _ = out.body["business_state"].(string)
		out.Fields, _ = out.body["fields"].(map[string]any)
		out.Revision, _ = out.body["revision"].(string)
	}
	return out, nil
}

func (a *api) demoAccounts() (string, []demoAccount, error) {
	got, err := a.send(nil, "", http.MethodGet, "/api/v1/auth/demo", nil, "")
	if err != nil {
		return "", nil, err
	}
	if got.Status != http.StatusOK {
		return "", nil, fmt.Errorf("the API offers no demo sign-in (%s); start hb-api with the sample seed", got.failure())
	}
	workspace, _ := got.body["workspace"].(string)
	list, _ := got.body["accounts"].([]any)
	var accounts []demoAccount
	for _, item := range list {
		row, _ := item.(map[string]any)
		login, _ := row["login"].(string)
		password, _ := row["password"].(string)
		if login != "" && password != "" {
			accounts = append(accounts, demoAccount{login: login, password: password})
		}
	}
	return workspace, accounts, nil
}

type demoAccount struct{ login, password string }

func (a *api) signIn(workspace string, account demoAccount, origins []string) (*user, error) {
	for _, origin := range origins {
		a.origin = origin
		jar, err := cookiejar.New(nil)
		if err != nil {
			return nil, err
		}
		pre, err := a.send(jar, "", http.MethodGet, "/api/v1/auth/csrf", nil, "")
		if err != nil {
			return nil, err
		}
		csrf, _ := pre.body["csrf_token"].(string)
		if pre.Status != http.StatusOK || csrf == "" {
			return nil, fmt.Errorf("sign-in preparation for %s: %s", account.login, pre.failure())
		}
		body, _ := json.Marshal(map[string]string{"workspace": workspace, "login": account.login, "password": account.password})
		got, err := a.send(jar, csrf, http.MethodPost, "/api/v1/auth/login", bytes.NewReader(body), "application/json")
		if err != nil {
			return nil, err
		}
		if got.Code == originRefused && len(origins) > 1 {
			continue
		}
		session, _ := got.body["csrf_token"].(string)
		if got.Status != http.StatusOK || session == "" {
			return nil, fmt.Errorf("sign-in for %s: %s", account.login, got.failure())
		}
		return &user{api: a, login: account.login, password: account.password, csrf: session, jar: jar}, nil
	}
	return nil, errors.New("the API refused every loopback console origin; pass -origin with the API's -console-origin value")
}

func (u *user) short() string { return strings.TrimSuffix(u.login, "@example.invalid") }

func (u *user) get(path string) (reply, error) {
	return u.api.send(u.jar, u.csrf, http.MethodGet, path, nil, "")
}

func (u *user) revision() (string, error) {
	got, err := u.get("/api/v1/identity/users")
	if err != nil {
		return "", err
	}
	if got.Status != http.StatusOK || got.Revision == "" {
		return "", fmt.Errorf("reading the current revision as %s: %s", u.login, got.failure())
	}
	return got.Revision, nil
}

func (u *user) reauthenticate() error {
	body, _ := json.Marshal(map[string]string{"password": u.password})
	got, err := u.api.send(u.jar, u.csrf, http.MethodPost, "/api/v1/me/reauthenticate", bytes.NewReader(body), "application/json")
	if err != nil {
		return err
	}
	if got.Status != http.StatusNoContent {
		return fmt.Errorf("step-up for %s: %s", u.login, got.failure())
	}
	return nil
}

func (u *user) read(command, target string, fields map[string]string) (reply, error) {
	for attempt := 0; ; attempt++ {
		body, _ := json.Marshal(map[string]any{"request_id": newID(), "target_id": target, "body": fields})
		got, err := u.api.send(u.jar, u.csrf, http.MethodPost, "/api/v1/commands/"+command, bytes.NewReader(body), "application/json")
		if err != nil || got.Code != rateLimited || attempt >= limitedTries {
			return got, err
		}
		u.api.pause(got.retryAfter())
	}
}

func (u *user) command(command, target string, fields map[string]string, withRationale bool) (reply, error) {
	return u.retrying(func(revision string) (reply, error) {
		envelope := map[string]any{"request_id": newID(), "target_id": target, "idempotency_key": newID(), "expected_revision": revision, "body": fields}
		if withRationale {
			envelope["rationale"] = rationale
		}
		body, _ := json.Marshal(envelope)
		return u.api.send(u.jar, u.csrf, http.MethodPost, "/api/v1/commands/"+command, bytes.NewReader(body), "application/json")
	})
}

func (u *user) upload(fields url.Values, file []byte) (reply, error) {
	return u.retrying(func(revision string) (reply, error) {
		q := url.Values{}
		for name, values := range fields {
			q[name] = append([]string(nil), values...)
		}
		q.Set("request_id", newID())
		q.Set("idempotency_key", newID())
		q.Set("expected_revision", revision)
		q.Set("rationale", rationale)
		return u.api.send(u.jar, u.csrf, http.MethodPost, "/api/v1/intake/uploads?"+q.Encode(), bytes.NewReader(file), "application/octet-stream")
	})
}

func (u *user) retrying(call func(revision string) (reply, error)) (reply, error) {
	steppedUp, limited := false, 0
	for attempt := 0; ; attempt++ {
		revision, err := u.revision()
		if err != nil {
			return reply{}, err
		}
		got, err := call(revision)
		if err != nil {
			return reply{}, err
		}
		switch {
		case got.Code == stepUpRequired && !steppedUp:
			if err := u.reauthenticate(); err != nil {
				return reply{}, err
			}
			steppedUp = true
		case got.Code == revisionConflict && attempt-limited < 2:
		case got.Code == rateLimited && limited < limitedTries:
			limited++
			u.api.pause(got.retryAfter())
		default:
			return got, nil
		}
	}
}

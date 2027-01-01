package server

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/myblueton-sw/hybrid_billing/apps/api/demoload"
	"github.com/myblueton-sw/hybrid_billing/modules/commands"
	"github.com/myblueton-sw/hybrid_billing/modules/identity"
)

type scheduleAction struct {
	Action   string          `json:"action"`
	Provider string          `json:"provider"`
	Revision *int            `json:"revision"`
	Pin      string          `json:"pin"`
	Query    json.RawMessage `json:"query,omitempty"`
}

const chargeProfileHash = "8243cfe430a06c19fd9a1cc555c6de94e1b4000ae3460ad14addfbafeca15b25"

type scheduleJob struct {
	Profiles string `json:"profiles"`
	scheduleAction
	Catalog   map[string]string              `json:"catalog"`
	Rows      map[string][]map[string]string `json:"rows,omitempty"`
	Data      string                         `json:"data"`
	Workspace string                         `json:"workspace"`
	Primary   string                         `json:"primary"`
	Demo      bool                           `json:"demo"`
}

func scheduleConfig(c Config) bool {
	if c.SchedulePython == "" && c.ScheduleScript == "" {
		return true
	}
	return filepath.IsAbs(c.SchedulePython) && filepath.IsAbs(c.ScheduleScript) && (c.Seed == SeedSample || c.Seed == SeedNone)
}

func (s *Server) scheduleCommand(ctx context.Context, a scheduleAction) ([]byte, error) {
	job := scheduleJob{scheduleAction: a, Profiles: chargeProfileHash, Data: s.cfg.Data, Workspace: s.bootWorkspace, Primary: s.cfg.AWSCostAccount, Demo: s.cfg.Seed == SeedSample, Catalog: map[string]string{}, Rows: map[string][]map[string]string{}}
	for _, p := range demoload.FocusProfiles() {
		job.Catalog[p.ID] = p.Cadence
		if !job.Demo || a.Action != "tick" {
			continue
		}
		d, e := p.Delivery(1)
		if e != nil {
			return nil, e
		}
		rows, e := p.Verify(d)
		if e != nil {
			return nil, e
		}
		cols := p.Columns()
		for _, values := range rows {
			item := map[string]string{}
			for i, col := range cols {
				item[col.Name] = values[i]
			}
			job.Rows[p.ID] = append(job.Rows[p.ID], item)
		}
	}
	raw, e := json.Marshal(job)
	if e != nil {
		return nil, e
	}
	cmd := exec.CommandContext(ctx, s.cfg.SchedulePython, "-I", s.cfg.ScheduleScript)
	for _, entry := range os.Environ() {
		key, _, _ := strings.Cut(entry, "=")
		if key == "HB_PRODUCT_DEADLINE_MS" {
			continue
		}
		if key == "SYSTEMROOT" || key == "SystemRoot" || key == "WINDIR" || !job.Demo && (strings.HasPrefix(key, "HB_SCHEDULE_") || key == "HOME" || key == "USERPROFILE" || key == "GOOGLE_APPLICATION_CREDENTIALS") {
			cmd.Env = append(cmd.Env, entry)
		}
	}
	if deadline, ok := ctx.Deadline(); ok && job.Action == "scenario" {
		cmd.Env = append(cmd.Env, "HB_PRODUCT_DEADLINE_MS="+strconv.FormatInt(deadline.UnixMilli(), 10))
	}
	cmd.Env = append(cmd.Env, "PYTHONUTF8=1")
	cmd.Stdin = bytes.NewReader(raw)
	cmd.WaitDelay = 2 * time.Second
	return cmd.Output()
}

func (s *Server) startSchedule() {
	if s.cfg.SchedulePython == "" || s.manual {
		return
	}
	s.workers.Add(1)
	go func() {
		defer s.workers.Done()
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		go func() {
			select {
			case <-s.stop:
				cancel()
			case <-ctx.Done():
			}
		}()
		interval := 15 * time.Second
		if s.cfg.Seed == SeedSample {
			interval = 2 * time.Second
		}
		every(interval, s.stop, nil, func() {
			if s.checkpoint != nil && s.checkpoint.failed.Load() {
				return
			}
			if _, err := os.Stat(filepath.Join(s.cfg.Data, "focus-schedule")); err != nil {
				if _, err := os.Stat(filepath.Join(s.cfg.Data, "focus-approved")); err != nil {
					return
				}
			}
			if ctx.Err() != nil {
				return
			}
			run, end := scheduleDeadline(ctx, scheduleTick)
			defer end()
			if _, err := s.scheduleCommand(run, scheduleAction{Action: "tick"}); err != nil && ctx.Err() == nil {
				s.log.Error("FOCUS schedule unavailable")
			}
		})
	}()
}

func (s *Server) scheduleAuthorized(r *http.Request) bool {
	if r.Header.Get(clientHeader) != ConsoleClient || r.Header.Get("Sec-Fetch-Site") != "same-origin" || r.URL.RawQuery != "" {
		return false
	}
	token := r.Header.Get(csrfHeader)
	if token == "" {
		return false
	}
	var paired string
	if s.cfg.AWSCostAccount != "" {
		if r.Header.Get("X-HB-Local-Client") != "1" {
			return false
		}
		owner, err := r.Cookie(ownerCookie)
		sample, e := r.Cookie(CookieName)
		if err != nil || e != nil {
			return false
		}
		var current sessionBody
		if _, e = sampleRequest(r.Context(), "session", nil, sample, "", &current); e != nil || current.User != SampleAdmin || current.Workspace != SampleWorkspace || current.Role != string(identity.Administrator) || !sameToken(token, current.CSRF) {
			return false
		}
		paired = sample.Value
		r = r.Clone(r.Context())
		r.Header.Del("Cookie")
		r.AddCookie(&http.Cookie{Name: CookieName, Value: owner.Value})
	} else if s.cfg.Seed != SeedNone && !s.demoSignIn() {
		return false
	}
	s.domain.RLock()
	defer s.domain.RUnlock()
	found, ok := s.lookup(r)
	if !ok {
		return false
	}
	if s.cfg.AWSCostAccount != "" {
		if paired == "" || found.sampleBinding != verifierOf([]byte(paired)) {
			return false
		}
	} else if s.cfg.Seed == SeedNone {
		if found.directDemo || found.workspace != EmptyWorkspace || !sameToken(found.csrf, token) {
			return false
		}
	} else if found.alternateSample || !found.directDemo || !sameToken(found.csrf, token) || found.workspace != SampleWorkspace {
		return false
	}
	answer, code := s.access(found)
	return code == "" && (r.Method != http.MethodPost || !s.held()) && answer.Workspace() == s.bootWorkspace && answer.Role() == identity.Administrator && ((s.cfg.Seed == SeedSample && answer.User() == SampleAdmin) || (s.cfg.Seed != SeedSample && answer.User() == s.bootUser))
}

func (s *Server) focusSchedule(w http.ResponseWriter, r *http.Request) {
	req := r.Header.Get("X-Request-Id")
	w.Header().Set("Cache-Control", "no-store")
	a := scheduleAction{Action: "view"}
	if strings.HasSuffix(r.URL.Path, "/costs") {
		a.Action = "costs"
	}
	upload := strings.HasSuffix(r.URL.Path, "/scenario")
	if strings.HasSuffix(r.URL.Path, "/query") || upload {
		limit := 16384
		if upload {
			if !s.scheduleAuthorized(r) {
				failCode(w, commands.PermissionDenied, req)
				return
			}
			limit = maxBodyBytes
		}
		b, err := io.ReadAll(io.LimitReader(r.Body, int64(limit+1)))
		dec := json.NewDecoder(bytes.NewReader(b))
		if r.Method != http.MethodPost || err != nil || len(b) > limit || !uniqueJSONKeys(dec, 0) || dec.Decode(new(any)) != io.EOF || !bytes.HasPrefix(bytes.TrimSpace(b), []byte("{")) {
			fail(w, 400, "request_invalid", req)
			return
		}
		a.Action = "query"
		if upload {
			a.Action = "scenario"
		}
		a.Query = b
	} else if r.Method == http.MethodPost {
		b, err := io.ReadAll(io.LimitReader(r.Body, 513))
		dec := json.NewDecoder(bytes.NewReader(b))
		if err != nil || len(b) > 512 || !uniqueJSONKeys(dec, 0) || dec.Decode(new(any)) != io.EOF || strictDecode(b, &a) != nil || a.Query != nil {
			fail(w, 400, "request_invalid", req)
			return
		}
		provider, alias, named := strings.Cut(a.Provider, "--")
		_, known := sourceProfile(provider)
		if named && (alias == "" || len(alias) > 32 || strings.Trim(alias, "abcdefghijklmnopqrstuvwxyz0123456789") != "") {
			known = false
		}
		if !known || a.Revision == nil || *a.Revision < 0 || len(a.Pin) != 64 || strings.Trim(a.Pin, "0123456789abcdef") != "" || !(a.Action == "start" || a.Action == "run" || a.Action == "pause" || s.cfg.Seed == SeedSample && (a.Action == "partial" || a.Action == "large")) {
			fail(w, 400, "request_invalid", req)
			return
		}
	}
	if !s.scheduleAuthorized(r) {
		failCode(w, commands.PermissionDenied, req)
		return
	}
	if s.cfg.SchedulePython == "" {
		writeJSON(w, 200, req, map[string]bool{"inactive": true})
		return
	}
	ctx, stop := scheduleDeadline(r.Context(), scheduleHTTP)
	defer stop()
	r = r.WithContext(ctx)
	select {
	case s.scheduleSlots <- struct{}{}:
	default:
		select {
		case s.scheduleSlots <- struct{}{}:
		case <-ctx.Done():
			failCode(w, commands.DependencyUnavailable, req)
			return
		}
		if !s.scheduleAuthorized(r) {
			<-s.scheduleSlots
			failCode(w, commands.PermissionDenied, req)
			return
		}
	}
	defer func() { <-s.scheduleSlots }()
	data, err := s.scheduleCommand(ctx, a)
	if err != nil || !json.Valid(data) || len(data) > 8<<20 {
		var exit *exec.ExitError
		if errors.As(err, &exit) && exit.ExitCode() == 3 {
			fail(w, 409, "state_changed", req)
			return
		}
		if errors.As(err, &exit) && exit.ExitCode() == 2 {
			fail(w, 400, "request_invalid", req)
			return
		}
		failCode(w, commands.DependencyUnavailable, req)
		return
	}
	if (a.Action == "query" || upload) && !s.scheduleAuthorized(r) {
		failCode(w, commands.PermissionDenied, req)
		return
	}
	writeJSON(w, 200, req, json.RawMessage(data))
}

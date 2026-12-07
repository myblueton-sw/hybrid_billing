package server

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"sort"
	"sync"
	"time"

	"github.com/myblueton-sw/hybrid_billing/apps/api/demoload"
	"github.com/myblueton-sw/hybrid_billing/modules/commands"
	"github.com/myblueton-sw/hybrid_billing/modules/identity"
)

const (
	demoLoadPath    = "/api/v1/demo/load"
	demoLoadIdle    = "idle"
	demoLoadRunning = "running"
	demoLoadDone    = "done"
	demoLoadFailed  = "failed"
	demoLoadSteps   = 64
)

type demoLoadStep struct {
	Status string `json:"status"`
	Text   string `json:"text"`
}

type demoLoadJob struct {
	mu    sync.Mutex
	state string
	steps []demoLoadStep
}

type demoLoadView struct {
	State string         `json:"state"`
	Steps []demoLoadStep `json:"steps"`
}

var errDemoLoadStopped = errors.New("the API is stopping")

func (j *demoLoadJob) view() demoLoadView {
	j.mu.Lock()
	defer j.mu.Unlock()
	state := j.state
	if state == "" {
		state = demoLoadIdle
	}
	return demoLoadView{State: state, Steps: append([]demoLoadStep{}, j.steps...)}
}

func (j *demoLoadJob) add(status, text string) {
	j.mu.Lock()
	defer j.mu.Unlock()
	if len(j.steps) < demoLoadSteps {
		j.steps = append(j.steps, demoLoadStep{Status: status, Text: text})
	}
}

func (j *demoLoadJob) finish(state string) {
	j.mu.Lock()
	defer j.mu.Unlock()
	j.state = state
}

func (s *Server) demoLoadCaller(w http.ResponseWriter, r *http.Request) bool {
	request := r.Header.Get("X-Request-Id")
	if !s.demoSignIn() {
		failCode(w, commands.UnsupportedCommand, request)
		return false
	}
	if r.Header.Get(clientHeader) != ConsoleClient {
		fail(w, http.StatusForbidden, CodeOrigin, request)
		return false
	}
	s.domain.Lock()
	_, answer, ok := s.self(w, r)
	s.domain.Unlock()
	if !ok {
		return false
	}
	if answer.Workspace() != SampleWorkspace || answer.Role() != identity.Administrator {
		failCode(w, commands.PermissionDenied, request)
		return false
	}
	return true
}

func (s *Server) readDemoLoad(w http.ResponseWriter, r *http.Request) {
	if !s.demoLoadCaller(w, r) {
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, r.Header.Get("X-Request-Id"), s.demoLoad.view())
}

func (s *Server) startDemoLoad(w http.ResponseWriter, r *http.Request) {
	if !s.demoLoadCaller(w, r) {
		return
	}
	request := r.Header.Get("X-Request-Id")
	j := &s.demoLoad
	j.mu.Lock()
	start := j.state == "" || j.state == demoLoadIdle || j.state == demoLoadFailed
	if start {
		select {
		case <-s.stop:
			j.mu.Unlock()
			failCode(w, commands.DependencyUnavailable, request)
			return
		default:
		}
		j.state, j.steps = demoLoadRunning, nil
		s.workers.Add(1)
	}
	j.mu.Unlock()
	if start {
		s.log.Info("demo_load_started")
		go s.runDemoLoad()
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusAccepted, request, j.view())
}

func (s *Server) boundHost() string {
	s.hostMu.RLock()
	defer s.hostMu.RUnlock()
	hosts := make([]string, 0, len(s.hosts))
	for h := range s.hosts {
		hosts = append(hosts, h)
	}
	sort.Strings(hosts)
	for _, h := range hosts {
		if h[0] != 'l' {
			return h
		}
	}
	if len(hosts) > 0 {
		return hosts[0]
	}
	return ""
}

type handlerTransport struct {
	h    http.Handler
	stop <-chan struct{}
}

func (t handlerTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	select {
	case <-t.stop:
		return nil, errDemoLoadStopped
	default:
	}
	rec := httptest.NewRecorder()
	r = r.Clone(r.Context())
	r.RequestURI = r.URL.RequestURI()
	r.RemoteAddr = "127.0.0.1:0"
	t.h.ServeHTTP(rec, r)
	return rec.Result(), nil
}

func (s *Server) runDemoLoad() {
	defer s.workers.Done()
	j := &s.demoLoad
	state := demoLoadDone
	defer func() {
		if v := recover(); v != nil {
			s.log.Error("demo_load_panic")
			j.add("fail", "the loader stopped unexpectedly")
			state = demoLoadFailed
		}
		s.log.Info("demo_load_finished", "state", state)
		j.finish(state)
	}()
	base, err := url.Parse("http://" + s.boundHost())
	if err == nil {
		client := &http.Client{Transport: handlerTransport{h: s.Handler(), stop: s.stop}, Timeout: 2 * time.Minute}
		err = demoload.Run(demoload.Options{Base: base, Origins: s.cfg.Origins[:1], Client: client, Today: s.clock(), Step: j.add})
	}
	if err != nil && !errors.Is(err, demoload.ErrAlreadyLoaded) {
		j.add("fail", err.Error())
		state = demoLoadFailed
	}
}

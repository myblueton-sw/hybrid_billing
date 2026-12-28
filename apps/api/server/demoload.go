package server

import (
	"context"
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
	demoLoadSteps   = 160
)

type demoLoadStep struct {
	Status string `json:"status"`
	Text   string `json:"text"`
}

type demoLoadJob struct {
	setupERP func(time.Time) error
	started  time.Time
	mu       sync.Mutex
	state    string
	steps    []demoLoadStep
	retry    bool
	closing  bool
}

type demoLoadView struct {
	Replay []demoload.ReplayRow `json:"replay,omitempty"`
	Period string               `json:"period,omitempty"`
	State  string               `json:"state"`
	Steps  []demoLoadStep       `json:"steps"`
}

var errDemoLoadStopped = errors.New("the API is stopping")

const (
	demoLoadPartly  = "demo data was partly loaded by an earlier run; restart the demo server with a new data directory"
	demoLoadEarlier = "this start holds earlier demo data, not the multi-cloud demo data set; restart the demo server with a new data directory"
)

func (j *demoLoadJob) close() {
	j.mu.Lock()
	defer j.mu.Unlock()
	j.closing = true
}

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

func (s *Server) demoLoadCaller(w http.ResponseWriter, r *http.Request) (string, bool) {
	request := r.Header.Get("X-Request-Id")
	if !s.demoSignIn() {
		failCode(w, commands.UnsupportedCommand, request)
		return "", false
	}
	if r.Header.Get(clientHeader) != ConsoleClient {
		fail(w, http.StatusForbidden, CodeOrigin, request)
		return "", false
	}
	s.domain.RLock()
	_, answer, ok := s.self(w, r)
	s.domain.RUnlock()
	if !ok {
		return "", false
	}
	if answer.Workspace() != SampleWorkspace || answer.Role() != identity.Administrator {
		failCode(w, commands.PermissionDenied, request)
		return "", false
	}
	return answer.User(), true
}

func (s *Server) readDemoLoad(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.demoLoadCaller(w, r); !ok {
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	view := s.demoLoad.view()
	if s.cfg.replay != nil && view.State == demoLoadDone {
		d, rows, err := s.cfg.replay.Project(s.demoLoad.started)
		if err != nil {
			failCode(w, commands.DependencyUnavailable, r.Header.Get("X-Request-Id"))
			return
		}
		view.Replay = rows
		view.Period = d.Chargeable().Format("2006-01")
	}
	writeJSON(w, http.StatusOK, r.Header.Get("X-Request-Id"), view)
}

func (s *Server) startDemoLoad(w http.ResponseWriter, r *http.Request) {
	user, ok := s.demoLoadCaller(w, r)
	if !ok {
		return
	}
	request := r.Header.Get("X-Request-Id")
	s.domain.Lock()
	defer s.domain.Unlock()
	j := &s.demoLoad
	j.mu.Lock()
	start := j.state == "" || j.state == demoLoadIdle || j.state == demoLoadFailed
	if start {
		if j.closing {
			j.mu.Unlock()
			failCode(w, commands.DependencyUnavailable, request)
			return
		}
		if s.checkpoint != nil {
			s.checkpoint.prior = map[string]bool{}
			for _, a := range s.chargeProducer.intake.StoredArtifacts() {
				s.checkpoint.prior[a.ID] = true
			}
		}
		j.started = s.clock()
		j.retry = j.state == demoLoadFailed
		j.state, j.steps = demoLoadRunning, nil
		s.workers.Add(1)
	}
	j.mu.Unlock()
	if start {
		s.log.Info("demo_load_started", "user", user)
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

type demoLoaderKey struct{}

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
	r = r.Clone(context.WithValue(r.Context(), demoLoaderKey{}, true))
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
		state = s.finishDemoLoad(state)
		s.log.Info("demo_load_finished", "state", state)
		j.finish(state)
	}()
	base, err := url.Parse("http://" + s.boundHost())
	if err == nil {
		client := &http.Client{Transport: handlerTransport{h: s.Handler(), stop: s.stop}, Timeout: 2 * time.Minute}
		stopped, stop := context.WithCancelCause(context.Background())
		ctx, cancel := context.WithTimeoutCause(stopped, demoload.LoadBudget, demoload.ErrOverBudget)
		go func() {
			select {
			case <-s.stop:
				stop(errDemoLoadStopped)
			case <-ctx.Done():
			}
		}()
		o := demoload.Options{Base: base, Origins: s.cfg.Origins[:1], Client: client, Replay: s.cfg.replay, Today: j.started, Step: j.add, Context: ctx}
		s.demoFocusOptions(ctx, &o)
		err = demoload.Run(o)
		cancel()
		stop(nil)
	}
	j.mu.Lock()
	retry := j.retry
	j.mu.Unlock()
	switch {
	case (errors.Is(err, demoload.ErrAlreadyLoaded) || errors.Is(err, demoload.ErrEarlierLoad)) && retry, errors.Is(err, demoload.ErrPartlyLoaded):
		j.add("fail", demoLoadPartly)
		state = demoLoadFailed
	case errors.Is(err, demoload.ErrEarlierLoad):
		j.add("fail", demoLoadEarlier)
		state = demoLoadFailed
	case err != nil && !errors.Is(err, demoload.ErrAlreadyLoaded):
		j.add("fail", err.Error())
		state = demoLoadFailed
	case j.setupERP != nil:
		if err := j.setupERP(j.started); err != nil {
			j.add("fail", "Unable to prepare synthetic ERP mappings and surveys")
			state = demoLoadFailed
		}
	}
}

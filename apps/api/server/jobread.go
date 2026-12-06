package server

import (
	"net/http"
	"sort"
	"time"

	"github.com/myblueton-sw/hybrid_billing/modules/commands"
	"github.com/myblueton-sw/hybrid_billing/modules/gate"
	"github.com/myblueton-sw/hybrid_billing/modules/jobs"
)

var jobTaskStates = []jobs.TaskState{jobs.Pending, jobs.Leased, jobs.TaskSucceeded, jobs.TaskFailed, jobs.Unknown, jobs.TaskCancelled}

type jobTaskRow struct {
	ID         string `json:"task_id"`
	State      string `json:"state"`
	Attempts   int    `json:"attempts"`
	Repeatable bool   `json:"repeatable"`
	Open       bool   `json:"open"`
	Code       string `json:"code,omitempty"`
	Outcome    string `json:"outcome,omitempty"`
	NotBefore  string `json:"not_before,omitempty"`
	Expiry     string `json:"lease_expiry,omitempty"`
}

type jobTransitionRow struct {
	Revision uint64 `json:"revision"`
	At       string `json:"at"`
	Task     string `json:"task_id,omitempty"`
	Event    string `json:"event"`
	State    string `json:"state"`
}

type jobReadBody struct {
	JobID           string             `json:"job_id"`
	Type            string             `json:"type"`
	StartedBy       string             `json:"started_by"`
	State           string             `json:"state"`
	Reason          string             `json:"reason,omitempty"`
	Cancel          string             `json:"cancel,omitempty"`
	Cancellable     bool               `json:"cancellable"`
	Revision        uint64             `json:"revision"`
	Counts          map[string]int     `json:"counts"`
	Unknown         int                `json:"unknown_tasks"`
	Overdue         int                `json:"overdue_leases"`
	CreatedAt       string             `json:"created_at"`
	AgeSeconds      int64              `json:"age_seconds"`
	QueueTarget     int                `json:"queue_delay_target_seconds"`
	OverQueueTarget bool               `json:"over_queue_delay_target"`
	RetentionFull   bool               `json:"retention_full"`
	Attention       bool               `json:"attention"`
	Tasks           []jobTaskRow       `json:"tasks"`
	Transitions     []jobTransitionRow `json:"transitions"`
	ServerTime      string             `json:"server_time"`
}

func stampIf(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return stamp(t)
}

func (s *Server) jobBody(v jobs.JobView, k jobKind, log []jobs.Transition, retention jobs.RetentionView, now time.Time) jobReadBody {
	body := jobReadBody{JobID: v.ID, Type: v.Type, StartedBy: k.startedBy, State: string(v.State), Reason: string(v.Reason), Cancel: string(v.Cancel),
		Cancellable: k.limits.Cancellable, Revision: v.Revision, Counts: map[string]int{}, Unknown: v.Attention, Overdue: v.Overdue,
		QueueTarget: s.cfg.Access.JobQueueDelaySeconds, RetentionFull: retention.Full, Tasks: []jobTaskRow{}, Transitions: []jobTransitionRow{}, ServerTime: stamp(now)}
	for _, state := range jobTaskStates {
		body.Counts[string(state)] = v.Counts[state]
	}
	for _, t := range v.Tasks {
		row := jobTaskRow{ID: t.ID, State: string(t.State), Attempts: t.Attempts, Repeatable: t.Repeatable, Open: t.Open, Code: t.Code,
			NotBefore: stampIf(t.NotBefore), Expiry: stampIf(t.Expiry)}
		if k.outcomes {
			row.Outcome = t.Checkpoint
		}
		body.Tasks = append(body.Tasks, row)
	}
	for _, t := range log {
		body.Transitions = append(body.Transitions, jobTransitionRow{Revision: t.Revision, At: stamp(t.At), Task: t.Task, Event: string(t.Event), State: string(t.State)})
	}
	if len(log) > 0 {
		body.CreatedAt = stamp(log[0].At)
		body.AgeSeconds = int64(now.Sub(log[0].At) / time.Second)
	}
	body.OverQueueTarget = v.State == jobs.Queued && body.AgeSeconds > int64(body.QueueTarget)
	body.Attention = body.Unknown > 0 || body.Overdue > 0 || body.OverQueueTarget || body.RetentionFull
	return body
}

func (s *Server) readJob(w http.ResponseWriter, r *http.Request) {
	request := r.Header.Get("X-Request-Id")
	s.domain.RLock()
	defer s.domain.RUnlock()
	_, answer, ok := s.admitted(w, r)
	if !ok {
		return
	}
	workspace, id := answer.Workspace(), r.PathValue("id")
	v, err := s.jobs.Job(workspace, id)
	k, known := s.jobKindTable[v.Type]
	if err != nil || !known {
		failCode(w, commands.UnsupportedCommand, request)
		return
	}
	decision := s.gate.Decide(gate.Answer(answer), ConsoleClient, gate.Request{Action: k.action, Kind: gate.InstallationKind, Resource: gate.Resource{WorkspaceID: workspace}})
	if !decision.Allowed {
		code := commands.PermissionDenied
		if decision.Code == gate.AuthorityUnavailable {
			code = commands.AuthorityUnavailable
		}
		failCode(w, code, request)
		return
	}
	log, err := s.jobs.Transitions(workspace, id)
	retention, rerr := s.jobs.Retention(workspace)
	if err != nil || rerr != nil {
		failCode(w, commands.DependencyUnavailable, request)
		return
	}
	writeJSON(w, http.StatusOK, request, s.jobBody(v, k, log, retention, s.clock()))
}

func (s *Server) jobReadPath() map[string]any {
	actions := map[string]string{}
	kinds := []string{}
	for name, k := range s.jobKindTable {
		actions[name] = string(k.action)
		kinds = append(kinds, name)
	}
	sort.Strings(kinds)
	return map[string]any{"get": map[string]any{"operationId": "jobs.read", "parameters": []any{map[string]any{"name": "id", "in": "path", "required": true, "schema": map[string]any{"type": "string"}}},
		"x-admission": []string{string(gate.AdministerInstallation)}, "x-kind-actions": actions, "x-kinds": kinds,
		"x-never": []string{"token", "worker", "input", "checkpoint"}, "x-scope": "the caller's workspace only; another workspace's job or a missing job is 404",
		"responses": map[string]any{"200": map[string]any{"description": "state, reason, counts, unknown tasks, overdue leases, age against the queue delay target, retention, tasks and transitions; fx_recheck tasks are named by their snapshot and carry the outcome cleared, stale or skipped"},
			"401": readCodes(readError(commands.Unauthenticated), string(commands.Unauthenticated)),
			"403": readCodes(readError(commands.PermissionDenied), CodeCSRF, string(commands.PermissionDenied)),
			"404": readCodes(readError(commands.UnsupportedCommand), string(commands.UnsupportedCommand)),
			"503": readCodes(readError(commands.DependencyUnavailable), string(commands.AuthorityUnavailable), string(commands.DependencyUnavailable))}}}
}

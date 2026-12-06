package server

import (
	"errors"
	"strconv"
	"strings"
	"time"

	"github.com/myblueton-sw/hybrid_billing/modules/commands"
	"github.com/myblueton-sw/hybrid_billing/modules/gate"
	"github.com/myblueton-sw/hybrid_billing/modules/identity"
	"github.com/myblueton-sw/hybrid_billing/modules/jobs"
)

const (
	jobCommand         = "jobs."
	jobTarget          = "job:"
	resolutionTarget   = "job-resolution:"
	jobCancelKind      = "cancel"
	resolveProposeKind = "resolution_propose"
	resolveApproveKind = "resolution_approve"
	resolutionsKept    = 1000

	resolutionPending  = "pending"
	resolutionApproved = "approved"
	resolutionStale    = "stale"
	resolutionClosed   = "closed"
	resolutionProposed = "proposed"
)

type jobKind struct {
	limits     jobs.KindLimits
	action     gate.Action
	startedBy  string
	keyedInput bool
	scheduled  bool
	outcomes   bool
}

func jobKindTable() map[string]jobKind {
	return map[string]jobKind{
		cleanupKind: {limits: jobs.KindLimits{PerType: 1, PerWorkspace: 1, Batch: 1, Workers: []string{cleanupWorker}, Repeatable: true, Cancellable: false},
			action: gate.RevokeAccessInBulk, startedBy: "bulk_revocation.execute"},
		reconcileKind: reconcileKindEntry(),
		collectKind:   collectKindEntry(),
		vmCollectKind: vmCollectKindEntry(),
		formulaImpactKind: {limits: jobs.KindLimits{PerType: 2, PerWorkspace: 1, Batch: 1, Workers: []string{formulaImpactWorker}, Repeatable: false, Cancellable: true},
			action: gate.RunFormulaImpact, startedBy: formulaCommand + formulaImpactStart},
		fxFetchKind:   fxFetchKindEntry(),
		fxRecheckKind: fxRecheckKindEntry(),
	}
}

type jobResolution struct {
	id         string
	workspace  string
	job        string
	task       string
	token      uint64
	resolution jobs.Resolution
	proposer   string
	approver   string
	rationale  string
	state      string
}

type resolutionBook struct {
	records map[string]*jobResolution
	order   []string
	counter uint64
}

func newResolutionBook() *resolutionBook {
	return &resolutionBook{records: map[string]*jobResolution{}}
}

func (b *resolutionBook) add(r *jobResolution) {
	b.counter++
	r.id = strconv.FormatUint(b.counter, 10)
	b.records[r.id] = r
	b.order = append(b.order, r.id)
	for len(b.order) > resolutionsKept {
		index := -1
		for at, id := range b.order {
			if b.records[id].state != resolutionPending {
				index = at
				break
			}
		}
		if index < 0 {
			return
		}
		delete(b.records, b.order[index])
		b.order = append(b.order[:index:index], b.order[index+1:]...)
	}
}

func (b *resolutionBook) open(workspace, job, task string, token uint64) *jobResolution {
	var found *jobResolution
	for _, id := range b.order {
		r := b.records[id]
		if r.state != resolutionPending || r.workspace != workspace || r.job != job || r.task != task {
			continue
		}
		if r.token != token {
			r.state = resolutionStale
			continue
		}
		found = r
	}
	return found
}

func (b *resolutionBook) of(target string) *jobResolution {
	id, ok := strings.CutPrefix(target, resolutionTarget)
	if !ok {
		return nil
	}
	return b.records[id]
}

type jobHandler struct {
	s    *Server
	kind string
}

func (h jobHandler) Resolve(workspace, target string) (commands.Target, commands.Resolution) {
	s := h.s
	found := false
	if h.kind == resolveApproveKind {
		r := s.resolutions.of(target)
		found = r != nil && r.workspace == workspace
	} else if id, ok := strings.CutPrefix(target, jobTarget); ok {
		_, err := s.jobs.Job(workspace, id)
		found = err == nil
	}
	if !found {
		return commands.Target{}, commands.NotFound
	}
	return commands.Target{Revision: s.Revision()}, commands.Found
}

func (s *Server) kindRight(workspace, kind string) (jobKind, error) {
	k, known := s.jobKindTable[kind]
	if !known {
		return k, refuse(commands.PermissionDenied)
	}
	d := s.gate.Decide(s.answer, ConsoleClient, gate.Request{Action: k.action, Kind: gate.InstallationKind, Resource: gate.Resource{WorkspaceID: workspace}})
	switch {
	case d.Allowed:
		return k, nil
	case d.Code == gate.AuthorityUnavailable:
		return k, refuse(commands.AuthorityUnavailable)
	}
	return k, refuse(commands.PermissionDenied)
}

func (s *Server) cancelJob(ctx commands.Context) (integrationResult, error) {
	id := strings.TrimPrefix(ctx.Target, jobTarget)
	v, err := s.jobs.Job(ctx.Workspace, id)
	if err != nil {
		return integrationResult{}, refuse(commands.InvalidStage)
	}
	k, err := s.kindRight(ctx.Workspace, v.Type)
	switch {
	case err != nil:
		return integrationResult{}, err
	case !k.limits.Cancellable:
		return integrationResult{}, refuse(commands.NotCancellable)
	}
	repeat := v.Cancel == jobs.Requested
	if err := s.jobs.Cancel(ctx.Workspace, id, jobs.Requested); err != nil {
		return integrationResult{}, refuse(commands.InvalidStage)
	}
	after, err := s.jobs.Job(ctx.Workspace, id)
	if err != nil {
		return integrationResult{}, refuse(commands.InternalError)
	}
	fields := map[string]string{"job": id, "target": ctx.Target}
	if repeat {
		fields["repeat"] = "true"
	}
	s.log.Info("job_cancel_requested", "job", id, "kind", v.Type, "user", ctx.User, "repeat", repeat)
	return integrationResult{state: string(after.State), fields: fields}, nil
}

func (s *Server) proposeResolution(ctx commands.Context) (integrationResult, error) {
	id := strings.TrimPrefix(ctx.Target, jobTarget)
	v, err := s.jobs.Job(ctx.Workspace, id)
	if err != nil {
		return integrationResult{}, refuse(commands.InvalidStage)
	}
	k, err := s.kindRight(ctx.Workspace, v.Type)
	if err != nil {
		return integrationResult{}, err
	}
	name, resolution := ctx.Fields["task"], jobs.Resolution(ctx.Fields["resolution"])
	var task *jobs.TaskView
	for index := range v.Tasks {
		if v.Tasks[index].ID == name {
			task = &v.Tasks[index]
		}
	}
	switch {
	case task == nil:
		return integrationResult{}, refuse(commands.InvalidRequest, "task")
	case task.State != jobs.Unknown:
		return integrationResult{}, refuse(commands.InvalidStage)
	case resolution == jobs.ResolveRetry && !task.Repeatable && !k.keyedInput:
		return integrationResult{}, refuse(commands.RetryNotSafe)
	case s.resolutions.open(ctx.Workspace, id, name, task.Token) != nil:
		return integrationResult{}, refuse(commands.InvalidStage)
	}
	r := &jobResolution{workspace: ctx.Workspace, job: id, task: name, token: task.Token, resolution: resolution, proposer: ctx.User, rationale: ctx.Rationale,
		state: resolutionPending}
	s.resolutions.add(r)
	s.log.Info("job_resolution_proposed", "job", id, "task", name, "resolution", string(resolution), "user", ctx.User)
	return integrationResult{state: resolutionProposed, fields: map[string]string{"proposal": r.id, "target": resolutionTarget + r.id, "job": id, "task": name}}, nil
}

func (s *Server) approveResolution(ctx commands.Context) (integrationResult, error) {
	r := s.resolutions.of(ctx.Target)
	switch {
	case r.state != resolutionPending:
		return integrationResult{}, refuse(commands.InvalidStage)
	case r.proposer == ctx.User:
		return integrationResult{}, refuse(commands.SelfApprovalDenied)
	}
	v, err := s.jobs.Job(r.workspace, r.job)
	if err != nil {
		r.state = resolutionStale
		return integrationResult{}, refuse(commands.ApprovalStale)
	}
	if _, err := s.kindRight(r.workspace, v.Type); err != nil {
		return integrationResult{}, err
	}
	gone, err := s.starterCheck(r.proposer, gate.ResolveJobOutcome)
	if err != nil {
		return integrationResult{}, err
	}
	if gone {
		r.state = resolutionClosed
		return closedResult(ctx.Target), nil
	}
	report, err := s.jobs.Resolve(r.workspace, r.job, r.task, r.token, r.resolution)
	switch {
	case errors.Is(err, jobs.ErrStale), errors.Is(err, jobs.ErrNotFound):
		r.state = resolutionStale
		return integrationResult{}, refuse(commands.ApprovalStale)
	case err != nil:
		r.state = resolutionStale
		return integrationResult{}, refuse(commands.InvalidStage)
	}
	r.state, r.approver = resolutionApproved, ctx.User
	s.log.Info("job_resolution_approved", "job", r.job, "task", r.task, "resolution", string(r.resolution), "proposer", r.proposer, "user", ctx.User)
	return integrationResult{state: string(report.State), fields: map[string]string{"proposal": r.id, "job": r.job, "task": r.task, "resolution": string(r.resolution),
		"target": ctx.Target}}, nil
}

func (h jobHandler) Apply(ctx commands.Context) (commands.Outcome, error) {
	s := h.s
	switch {
	case len(ctx.Rationale) > maxRationale:
		return commands.Outcome{}, refuse(commands.InvalidRequest)
	case ctx.Client != ConsoleClient, s.answer.Kind() != identity.Human:
		return commands.Outcome{}, refuse(commands.PermissionDenied)
	}
	var result integrationResult
	var err error
	switch h.kind {
	case jobCancelKind:
		result, err = s.cancelJob(ctx)
	case resolveProposeKind:
		result, err = s.proposeResolution(ctx)
	default:
		result, err = s.approveResolution(ctx)
	}
	if err != nil {
		return commands.Outcome{}, err
	}
	return commands.Outcome{ResultRevision: s.Next(), BusinessState: result.state, Fields: result.fields}, nil
}

func (s *Server) jobDefinitions() []commands.Definition {
	define := func(kind string, right gate.Action, refusals []commands.Code, f ...commands.Field) commands.Definition {
		return commands.Definition{ID: jobCommand + kind, Permission: commands.Permission{Action: right, Kind: gate.InstallationKind}, Mutating: true, Rationale: true,
			Fields: f, Refusals: refusals, Handler: jobHandler{s: s, kind: kind}}
	}
	resolutions := []string{string(jobs.ResolveSucceeded), string(jobs.ResolveFailed), string(jobs.ResolveRetry)}
	return []commands.Definition{
		define(jobCancelKind, gate.CancelJob, []commands.Code{commands.NotCancellable}),
		define(resolveProposeKind, gate.ResolveJobOutcome, []commands.Code{commands.RetryNotSafe}, commands.Field{Name: "task", Type: commands.ID, Required: true},
			commands.Field{Name: "resolution", Type: commands.Enum, Required: true, Values: resolutions}),
		define(resolveApproveKind, gate.ResolveJobOutcome, []commands.Code{commands.SelfApprovalDenied, commands.ApprovalStale}),
	}
}

func (s *Server) grantJobs(user string, now time.Time) error {
	if s.faulty("job-grant") {
		return errPartial
	}
	scope := gate.Scope{WorkspaceID: s.Workspace(), Customer: gate.All(), LegalEntity: gate.All(), Contract: gate.All()}
	validity := gate.Validity{NotBefore: now, NotAfter: now.Add(installationGrants)}
	steps := []func() error{}
	for _, right := range gate.JobRights() {
		terms := gate.Terms{Action: right, Kind: gate.InstallationKind, Period: gate.AnyPeriod(), Scope: scope}
		steps = append(steps, func() error {
			if err := s.admin.AddGrant(gate.Grant{ID: "job-" + string(right) + "-console", ClientID: ConsoleClient, Terms: terms, Validity: validity}); !errors.Is(err, gate.ErrConflict) {
				return err
			}
			return nil
		}, func() error {
			return s.admin.AddGrant(gate.Grant{ID: "job-" + string(right) + "-" + user, SubjectID: user, Terms: terms, Validity: validity})
		})
	}
	return run(steps...)
}

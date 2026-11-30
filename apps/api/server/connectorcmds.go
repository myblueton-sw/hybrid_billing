package server

import (
	"encoding/base64"
	"encoding/hex"
	"errors"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/myblueton-sw/hybrid_billing/modules/commands"
	"github.com/myblueton-sw/hybrid_billing/modules/connectors"
	"github.com/myblueton-sw/hybrid_billing/modules/gate"
	"github.com/myblueton-sw/hybrid_billing/modules/identity"
	"github.com/myblueton-sw/hybrid_billing/modules/trust"
)

const (
	connectorCommand        = "connectors."
	connectorsTarget        = "connectors"
	bindingTarget           = "connector-binding:"
	collectionTarget        = "collection:"
	connectorProposalTarget = "connector-proposal:"
	sourceConnTarget        = "source-connection:"
	sourceKeyTarget         = "source-key:"
	connectorPending        = "pending"
	connectorApproved       = "approved"
	connectorsOpen          = 1000

	declareKind          = "capability_declare"
	bindProposeKind      = "binding_propose"
	bindApproveKind      = "binding_approve"
	bindRetireKind       = "binding_retire"
	runKind              = "collection_run"
	resumeKind           = "collection_resume"
	abandonKind          = "collection_abandon"
	adoptProposeKind     = "collection_adopt_propose"
	adoptApproveKind     = "collection_adopt_approve"
	retireProposeKind    = "collection_retire_propose"
	retireApproveKind    = "collection_retire_approve"
	correctProposeKind   = "source_revision_correct_propose"
	correctApproveKind   = "source_revision_correct_approve"
	trustProposeKind     = "source_connection_propose"
	trustApproveKind     = "source_connection_approve"
	trustRevokeKind      = "source_connection_revoke"
	keyAddKind           = "source_key_add"
	keyApproveKind       = "source_key_approve"
	keyRetireKind        = "source_key_retire"
	holdKind             = "collection_hold"
	releaseKind          = "collection_release"
	connectorsKept       = 1000
	verificationBlocked  = "provider_verification_blocked"
	connectorTimeFormat  = time.RFC3339Nano
	connectorPublicBytes = 32
)

var connectorRights = map[string]gate.Action{
	declareKind: gate.AdministerConnectors, bindProposeKind: gate.AdministerConnectors, bindApproveKind: gate.AdministerConnectors, bindRetireKind: gate.AdministerConnectors,
	trustProposeKind: gate.AdministerConnectors, trustApproveKind: gate.AdministerConnectors, trustRevokeKind: gate.AdministerConnectors,
	keyAddKind: gate.AdministerConnectors, keyApproveKind: gate.AdministerConnectors, keyRetireKind: gate.AdministerConnectors,
	runKind: gate.OperateCollections, resumeKind: gate.OperateCollections, abandonKind: gate.OperateCollections, adoptProposeKind: gate.OperateCollections,
	retireProposeKind: gate.OperateCollections, correctProposeKind: gate.OperateCollections,
	adoptApproveKind: gate.ApproveCollectionCount, retireApproveKind: gate.ApproveCollectionCount, correctApproveKind: gate.ApproveCollectionCount,
	holdKind: gate.OperateCollections, releaseKind: gate.ApproveCollectionCount,
}

var connectorTargets = map[string]string{
	declareKind: connectorsTarget, bindProposeKind: connectorsTarget, runKind: connectorsTarget, trustProposeKind: connectorsTarget,
	bindApproveKind: connectorProposalTarget, adoptApproveKind: connectorProposalTarget, retireApproveKind: connectorProposalTarget,
	bindRetireKind: bindingTarget, trustApproveKind: sourceConnTarget, trustRevokeKind: sourceConnTarget, keyAddKind: sourceConnTarget,
	keyApproveKind: sourceKeyTarget, keyRetireKind: sourceKeyTarget,
	resumeKind: collectionTarget, abandonKind: collectionTarget, adoptProposeKind: collectionTarget, retireProposeKind: collectionTarget,
	correctProposeKind: collectionTarget, correctApproveKind: collectionTarget, holdKind: collectionTarget, releaseKind: collectionTarget,
}

type connectorProposal struct {
	id        string
	workspace string
	kind      string
	subject   string
	proposer  string
	state     string
	binding   connectors.Binding
	pointer   uint64
	retire    connectors.RetireReason
}

type connectorBook struct {
	records map[string]*connectorProposal
	counter uint64
}

func (b *connectorBook) order() []string {
	ids := make([]string, 0, len(b.records))
	for id := range b.records {
		ids = append(ids, id)
	}
	sort.Slice(ids, func(i, j int) bool {
		left, _ := strconv.ParseUint(ids[i], 10, 64)
		right, _ := strconv.ParseUint(ids[j], 10, 64)
		return left < right
	})
	return ids
}

func newConnectorBook() *connectorBook {
	return &connectorBook{records: map[string]*connectorProposal{}}
}

func (b *connectorBook) add(p *connectorProposal) bool {
	open := 0
	for _, held := range b.records {
		if held.state == connectorPending {
			open++
		}
	}
	if open >= connectorsOpen {
		return false
	}
	b.counter++
	p.id, p.state = strconv.FormatUint(b.counter, 10), connectorPending
	b.records[p.id] = p
	for _, id := range b.order() {
		if len(b.records) <= connectorsKept {
			break
		}
		if b.records[id].state != connectorPending {
			delete(b.records, id)
		}
	}
	return true
}

type connectorHandler struct {
	s    *Server
	kind string
}

func (s *Server) connectorProposalOf(workspace, target string) (*connectorProposal, bool) {
	id, ok := strings.CutPrefix(target, connectorProposalTarget)
	if !ok {
		return nil, false
	}
	p := s.connectorBook.records[id]
	return p, p != nil && p.workspace == workspace
}

func sourceKeyParts(target string) (string, string, bool) {
	rest, ok := strings.CutPrefix(target, sourceKeyTarget)
	if !ok {
		return "", "", false
	}
	return strings.Cut(rest, "::")
}

func (h connectorHandler) Resolve(workspace, target string) (commands.Target, commands.Resolution) {
	s := h.s
	found := false
	switch connectorTargets[h.kind] {
	case connectorsTarget:
		found = target == connectorsTarget
	case connectorProposalTarget:
		_, found = s.connectorProposalOf(workspace, target)
	case bindingTarget:
		if connection, ok := strings.CutPrefix(target, bindingTarget); ok {
			_, err := s.connectors.BindingOf(workspace, connection)
			found = err == nil
		}
	case collectionTarget:
		if id, ok := strings.CutPrefix(target, collectionTarget); ok {
			_, err := s.connectors.Collection(workspace, id)
			found = err == nil
		}
	case sourceConnTarget:
		if id, ok := strings.CutPrefix(target, sourceConnTarget); ok {
			_, err := s.sourceTrust.ConnectionOf(workspace, id)
			found = err == nil
		}
	case sourceKeyTarget:
		if connection, _, ok := sourceKeyParts(target); ok {
			_, err := s.sourceTrust.ConnectionOf(workspace, connection)
			found = err == nil
		}
	}
	if !found {
		return commands.Target{}, commands.NotFound
	}
	return commands.Target{Revision: s.Revision()}, commands.Found
}

func mapConnector(err error) error {
	var refusal connectors.Refusal
	switch {
	case err == nil:
		return nil
	case errors.As(err, &refusal) && refusal.Reason == connectors.ReasonSelfApproval:
		return refuse(commands.SelfApprovalDenied)
	case errors.As(err, &refusal) && (refusal.Reason == connectors.ReasonAINotAllowed || refusal.Reason == connectors.ReasonNotHuman):
		return refuse(commands.PermissionDenied)
	case errors.As(err, &refusal) && (refusal.Reason == connectors.ReasonFromNotCurrent || refusal.Reason == connectors.ReasonProposalChanged):
		return refuse(commands.ApprovalStale, refusal.Reason)
	case errors.As(err, &refusal):
		return refuse(commands.InvalidStage, refusal.Reason)
	case errors.Is(err, connectors.ErrInvalid):
		return refuse(commands.InvalidRequest)
	case errors.Is(err, connectors.ErrNotFound), errors.Is(err, connectors.ErrConflict), errors.Is(err, connectors.ErrRejected):
		return refuse(commands.InvalidStage)
	case errors.Is(err, connectors.ErrLimit):
		return refuse(commands.PrerequisiteFailed)
	}
	return refuse(commands.DependencyUnavailable)
}

func mapSourceTrust(err error) error {
	var refusal trust.Refusal
	switch {
	case err == nil:
		return nil
	case errors.As(err, &refusal) && refusal.Reason == trust.ReasonSelfApproval:
		return refuse(commands.SelfApprovalDenied)
	case errors.As(err, &refusal) && (refusal.Reason == trust.ReasonAINotAllowed || refusal.Reason == trust.ReasonNotHuman):
		return refuse(commands.PermissionDenied)
	case errors.As(err, &refusal) && refusal.Reason == trust.ReasonProposalChanged:
		return refuse(commands.ApprovalStale, refusal.Reason)
	case errors.As(err, &refusal):
		return refuse(commands.InvalidStage, refusal.Reason)
	case errors.Is(err, trust.ErrInvalid):
		return refuse(commands.InvalidRequest)
	case errors.Is(err, trust.ErrNotFound), errors.Is(err, trust.ErrConflict):
		return refuse(commands.InvalidStage)
	case errors.Is(err, trust.ErrLimit):
		return refuse(commands.PrerequisiteFailed)
	}
	return refuse(commands.DependencyUnavailable)
}

func connectorStamp(fields map[string]string, name string) (time.Time, error) {
	if fields[name] == "" {
		return time.Time{}, nil
	}
	at, err := time.Parse(connectorTimeFormat, fields[name])
	if err != nil {
		return time.Time{}, refuse(commands.InvalidRequest, name)
	}
	return at, nil
}

func connectorNumber(fields map[string]string, name string) (uint64, error) {
	value, err := strconv.ParseUint(fields[name], 10, 64)
	if err != nil || value == 0 {
		return 0, refuse(commands.InvalidRequest, name)
	}
	return value, nil
}

func (h connectorHandler) Apply(ctx commands.Context) (commands.Outcome, error) {
	s := h.s
	switch {
	case len(ctx.Rationale) > maxRationale:
		return commands.Outcome{}, refuse(commands.InvalidRequest)
	case ctx.Client != ConsoleClient, s.answer.Kind() != identity.Human:
		return commands.Outcome{}, refuse(commands.PermissionDenied)
	}
	var fields map[string]string
	var err error
	switch connectorTargets[h.kind] {
	case connectorsTarget:
		fields, err = s.connectorNew(ctx, h.kind)
	case connectorProposalTarget:
		fields, err = s.connectorApprove(ctx, h.kind)
	case collectionTarget:
		fields, err = s.connectorCollection(ctx, h.kind)
	default:
		fields, err = s.connectorTrust(ctx, h.kind)
	}
	if err != nil {
		return commands.Outcome{}, err
	}
	outcome := commands.Outcome{ResultRevision: s.Next(), BusinessState: fields["state"], Fields: fields}
	if h.kind == runKind {
		outcome = commands.Outcome{Accepted: true, JobID: fields["job"], Fields: fields}
	}
	return outcome, nil
}

func (s *Server) connectorNew(ctx commands.Context, kind string) (map[string]string, error) {
	switch kind {
	case declareKind:
		return s.declareCapability(ctx)
	case bindProposeKind:
		return s.proposeBinding(ctx)
	case runKind:
		return s.startCollection(ctx)
	}
	return s.proposeSourceConnection(ctx)
}

func (s *Server) declareCapability(ctx commands.Context) (map[string]string, error) {
	f := ctx.Fields
	state := connectors.Support(f["state"])
	if state == connectors.Verified {
		return nil, refuse(commands.UnsupportedCapability, verificationBlocked)
	}
	stated := connectors.Capability{Provider: f["provider"], Version: f["version"], Operation: connectors.Operation(f["operation"]), Kind: connectors.Kind(f["kind"]),
		Condition: connectors.Condition{Contract: f["contract"], Region: f["region"], Source: f["source"]}, State: state, Reason: f["reason"], Alternative: f["alternative"]}
	if state != connectors.Unsupported {
		checked, err := connectorStamp(f, "checked_at")
		if err != nil {
			return nil, err
		}
		until, err := connectorStamp(f, "valid_until")
		if err != nil {
			return nil, err
		}
		stated.Evidence = connectors.Evidence{Level: connectors.Level(f["evidence_level"]), Reference: f["evidence_reference"], Verifier: f["evidence_verifier"],
			ProductVersion: f["product_version"], CheckedAt: checked, ValidUntil: until}
	}
	revision, err := s.connectors.Declare(stated)
	if err != nil {
		return nil, mapConnector(err)
	}
	s.log.Info("connector_capability_declared", "provider", stated.Provider, "version", stated.Version, "state", string(state), "user", ctx.User)
	return map[string]string{"state": string(state), "revision": strconv.FormatUint(revision, 10), "provider": stated.Provider}, nil
}

func bindingFrom(f map[string]string) (connectors.Binding, error) {
	from, err := connectorStamp(f, "from")
	if err != nil {
		return connectors.Binding{}, err
	}
	to, err := connectorStamp(f, "to")
	if err != nil {
		return connectors.Binding{}, err
	}
	b := connectors.Binding{Connection: f["connection"], TrustConnection: f["trust_connection"], Provider: f["provider"], Mode: connectors.Mode(f["mode"]),
		Profile: f["profile"], Condition: connectors.Condition{Contract: f["contract"], Region: f["region"], Source: f["source"]}, SourceAccount: f["source_account"],
		AccountRole: f["account_role"], Credential: f["credential"], Scopes: strings.Split(f["scopes"], ","), From: from, To: to}
	if f["members"] == "" {
		return b, nil
	}
	for _, entry := range strings.Split(f["members"], ",") {
		scope, period, ok := strings.Cut(entry, "@")
		start, end, both := strings.Cut(period, "/")
		memberFrom, fromErr := time.Parse(connectorTimeFormat, start)
		memberTo, toErr := time.Parse(connectorTimeFormat, end)
		if !ok || !both || fromErr != nil || toErr != nil {
			return connectors.Binding{}, refuse(commands.InvalidRequest, "members")
		}
		b.Members = append(b.Members, connectors.Member{Scope: scope, From: memberFrom, To: memberTo})
	}
	return b, nil
}

func (s *Server) proposeBinding(ctx commands.Context) (map[string]string, error) {
	b, err := bindingFrom(ctx.Fields)
	if err != nil {
		return nil, err
	}
	if _, err := s.connectors.BindingOf(ctx.Workspace, b.Connection); err == nil {
		return nil, refuse(commands.InvalidStage)
	}
	p := &connectorProposal{workspace: ctx.Workspace, kind: bindApproveKind, subject: b.Connection, proposer: ctx.User, binding: b}
	if !s.connectorBook.add(p) {
		return nil, refuse(commands.PrerequisiteFailed)
	}
	s.log.Info("connector_binding_proposed", "connection", b.Connection, "provider", b.Provider, "user", ctx.User)
	return map[string]string{"state": connectorPending, "proposal": p.id, "target": connectorProposalTarget + p.id, "connection": b.Connection}, nil
}

func (s *Server) connectorApprove(ctx commands.Context, kind string) (map[string]string, error) {
	p, found := s.connectorProposalOf(ctx.Workspace, ctx.Target)
	switch {
	case !found || p.kind != kind:
		return nil, refuse(commands.InvalidStage)
	case p.state != connectorPending:
		return nil, refuse(commands.ApprovalStale)
	case p.proposer == ctx.User:
		return nil, refuse(commands.SelfApprovalDenied)
	}
	right := gate.AdministerConnectors
	if kind != bindApproveKind {
		right = gate.OperateCollections
	}
	gone, err := s.starterCheck(p.proposer, right)
	if err != nil {
		return nil, err
	}
	if gone {
		p.state = connectorStale
		s.log.Info("connector_proposal_closed", "proposal", p.id, "reason", blockedLostRight, "proposer", p.proposer, "user", ctx.User)
		return nil, refuse(commands.ApprovalStale)
	}
	if kind != bindApproveKind && !s.pointerHolds(ctx.Workspace, p) {
		p.state = connectorStale
		return nil, refuse(commands.ApprovalStale)
	}
	switch kind {
	case bindApproveKind:
		_, err = s.connectors.Bind(ctx.Workspace, p.binding)
		if err == nil {
			s.bindingPeople[[2]string{ctx.Workspace, p.binding.Connection}] = [2]string{p.proposer, ctx.User}
		}
	case adoptApproveKind:
		err = s.connectors.Adopt(ctx.Workspace, p.subject, p.pointer)
	case retireApproveKind:
		err = s.connectors.Retire(ctx.Workspace, p.subject, p.retire)
	}
	if err != nil {
		return nil, mapConnector(err)
	}
	p.state = connectorApproved
	s.log.Info("connector_proposal_approved", "proposal", p.id, "kind", kind, "proposer", p.proposer, "user", ctx.User)
	return map[string]string{"state": connectorApproved, "proposal": p.id, "subject": p.subject}, nil
}

const connectorStale = "stale"

func (s *Server) pointerHolds(workspace string, p *connectorProposal) bool {
	view, err := s.connectors.Collection(workspace, p.subject)
	if err != nil {
		return false
	}
	effective, err := s.connectors.Effective(view.Subject)
	return err == nil && effective.Pointer == p.pointer
}

func (s *Server) connectorCollection(ctx commands.Context, kind string) (map[string]string, error) {
	id := strings.TrimPrefix(ctx.Target, collectionTarget)
	view, err := s.connectors.Collection(ctx.Workspace, id)
	if err != nil {
		return nil, mapConnector(err)
	}
	actor := connectors.Actor{ID: ctx.User, Kind: connectors.ActorHuman}
	result := map[string]string{"collection": id}
	switch kind {
	case resumeKind:
		err = s.connectors.Resume(ctx.Workspace, id, view.Interruption)
	case abandonKind:
		err = s.connectors.Abandon(ctx.Workspace, id, connectors.ByOperator)
	case holdKind:
		err = s.connectors.Hold(ctx.Workspace, id, actor)
	case releaseKind:
		err = s.connectors.ReleaseHold(ctx.Workspace, id, actor)
	case adoptProposeKind, retireProposeKind:
		effective, readErr := s.connectors.Effective(view.Subject)
		if readErr != nil || view.State != connectors.Completed {
			return nil, refuse(commands.InvalidStage)
		}
		p := &connectorProposal{workspace: ctx.Workspace, kind: adoptApproveKind, subject: id, proposer: ctx.User, pointer: effective.Pointer}
		if kind == retireProposeKind {
			p.kind, p.retire = retireApproveKind, connectors.RetireReason(ctx.Fields["reason"])
		}
		if !s.connectorBook.add(p) {
			return nil, refuse(commands.PrerequisiteFailed)
		}
		result["proposal"], result["target"], result["state"] = p.id, connectorProposalTarget+p.id, connectorPending
		return result, nil
	case correctProposeKind:
		from, fromErr := connectorNumber(ctx.Fields, "from")
		to, toErr := connectorNumber(ctx.Fields, "to")
		if fromErr != nil || toErr != nil {
			return nil, errors.Join(fromErr, toErr)
		}
		var proposed connectors.CorrectionView
		proposed, err = s.connectors.ProposeRevisionCorrection(view.Subject, from, to, ctx.Rationale, actor)
		result["proposal"] = strconv.FormatUint(proposed.Proposal, 10)
	case correctApproveKind:
		proposal, numberErr := connectorNumber(ctx.Fields, "proposal")
		if numberErr != nil {
			return nil, numberErr
		}
		_, err = s.connectors.ApproveRevisionCorrection(view.Subject, proposal, actor)
	}
	if err != nil {
		return nil, mapConnector(err)
	}
	after, _ := s.connectors.Collection(ctx.Workspace, id)
	result["state"] = string(after.State)
	s.log.Info("connector_collection_changed", "collection", id, "kind", kind, "user", ctx.User)
	return result, nil
}

func (s *Server) proposeSourceConnection(ctx commands.Context) (map[string]string, error) {
	raw, err := hex.DecodeString(ctx.Fields["fingerprint"])
	if err != nil || len(raw) != len(trust.Fingerprint{}) {
		return nil, refuse(commands.InvalidRequest, "fingerprint")
	}
	view, err := s.sourceTrust.ProposeConnection(ctx.Workspace, trust.Connection{ID: ctx.Fields["connection"], Fingerprints: []trust.Fingerprint{trust.Fingerprint(raw)},
		Endpoints: []string{endpointPush, endpointFiles}}, trust.Actor{ID: ctx.User, Kind: trust.KindHuman})
	if err != nil {
		return nil, mapSourceTrust(err)
	}
	return map[string]string{"state": view.State, "proposal": strconv.Itoa(view.Proposal), "target": sourceConnTarget + ctx.Fields["connection"]}, nil
}

func (s *Server) connectorTrust(ctx commands.Context, kind string) (map[string]string, error) {
	actor := trust.Actor{ID: ctx.User, Kind: trust.KindHuman}
	if kind == bindRetireKind {
		connection := strings.TrimPrefix(ctx.Target, bindingTarget)
		view, err := s.connectors.RetireBinding(ctx.Workspace, connection)
		if err != nil {
			return nil, mapConnector(err)
		}
		s.log.Info("connector_binding_retired", "connection", connection, "user", ctx.User)
		return map[string]string{"state": "retired", "connection": view.Binding.Connection}, nil
	}
	connection := strings.TrimPrefix(ctx.Target, sourceConnTarget)
	version := ""
	if kind == keyApproveKind || kind == keyRetireKind {
		connection, version, _ = sourceKeyParts(ctx.Target)
	}
	state, err := "", error(nil)
	switch kind {
	case trustApproveKind:
		proposal, numberErr := connectorNumber(ctx.Fields, "proposal")
		if numberErr != nil {
			return nil, numberErr
		}
		var view trust.ConnectionView
		view, err = s.sourceTrust.ApproveConnection(ctx.Workspace, connection, int(proposal), actor)
		state = view.State
	case trustRevokeKind:
		var view trust.ConnectionView
		view, err = s.sourceTrust.RevokeConnection(ctx.Workspace, connection, actor)
		state = view.State
	case keyAddKind:
		public, decodeErr := base64.StdEncoding.DecodeString(ctx.Fields["public_key"])
		from, fromErr := connectorStamp(ctx.Fields, "not_before")
		to, toErr := connectorStamp(ctx.Fields, "not_after")
		if decodeErr != nil || len(public) != connectorPublicBytes || fromErr != nil || toErr != nil {
			return nil, refuse(commands.InvalidRequest, "public_key")
		}
		var view trust.KeyView
		view, err = s.sourceTrust.AddKey(ctx.Workspace, connection, trust.Key{Version: ctx.Fields["version"], Public: public, NotBefore: from, NotAfter: to}, actor)
		state, version = view.State, ctx.Fields["version"]
	case keyApproveKind:
		var view trust.KeyView
		view, err = s.sourceTrust.ApproveKey(ctx.Workspace, connection, version, actor)
		state = view.State
	case keyRetireKind:
		var view trust.KeyView
		view, err = s.sourceTrust.RetireKey(ctx.Workspace, connection, version, actor)
		state = view.State
	}
	if err != nil {
		return nil, mapSourceTrust(err)
	}
	s.log.Info("source_trust_changed", "connection", connection, "version", version, "kind", kind, "user", ctx.User)
	fields := map[string]string{"state": state, "connection": connection}
	if version != "" {
		fields["version"], fields["target"] = version, sourceKeyTarget+connection+"::"+version
	}
	return fields, nil
}

func (s *Server) connectorDefinitions() []commands.Definition {
	define := func(kind string, refusals []commands.Code, f ...commands.Field) commands.Definition {
		return commands.Definition{ID: connectorCommand + kind, Permission: commands.Permission{Action: connectorRights[kind], Kind: gate.InstallationKind},
			Mutating: true, Rationale: true, Fields: f, Refusals: refusals, Handler: connectorHandler{s: s, kind: kind}}
	}
	id := func(name string, required bool) commands.Field {
		return commands.Field{Name: name, Type: commands.ID, Required: required}
	}
	text := func(name string, required bool) commands.Field {
		return commands.Field{Name: name, Type: commands.Text, Required: required}
	}
	at := func(name string, required bool) commands.Field {
		return commands.Field{Name: name, Type: commands.Timestamp, Required: required}
	}
	enum := func(name string, values ...string) commands.Field {
		return commands.Field{Name: name, Type: commands.Enum, Required: true, Values: values}
	}
	integer := func(name string) commands.Field {
		return commands.Field{Name: name, Type: commands.Integer, Required: true}
	}
	approvals := []commands.Code{commands.SelfApprovalDenied, commands.ApprovalStale}
	operations := []string{string(connectors.FetchCosts), string(connectors.FetchInvoices), string(connectors.Discover), string(connectors.ValidateConnection), string(connectors.Checkpoint)}
	kinds := []string{string(connectors.ProviderOriginal), string(connectors.ProForma), string(connectors.DistributorSales), string(connectors.NoKind)}
	return []commands.Definition{
		define(declareKind, nil, id("provider", true), id("version", true), enum("operation", operations...), enum("kind", kinds...),
			id("contract", true), id("region", true), id("source", true),
			enum("state", string(connectors.Simulated), string(connectors.Limited), string(connectors.Unsupported), string(connectors.Verified)),
			id("reason", false), id("alternative", false), id("evidence_level", false), id("evidence_reference", false), id("evidence_verifier", false), id("product_version", false),
			at("checked_at", false), at("valid_until", false)),
		define(bindProposeKind, nil, id("connection", true), id("trust_connection", false), id("provider", true), enum("mode", string(connectors.ModeProvider), string(connectors.ModeSynthetic)),
			id("profile", true), id("contract", true), id("region", true), id("source", true), id("source_account", true), id("account_role", true), id("credential", true),
			text("scopes", true), text("members", false), at("from", true), at("to", false)),
		define(bindApproveKind, approvals),
		define(bindRetireKind, nil),
		define(runKind, nil, id("connection", true), id("scope", true), enum("operation", string(connectors.FetchCosts), string(connectors.FetchInvoices)),
			enum("kind", kinds[:3]...), at("period_start", true), at("period_end", true)),
		define(resumeKind, nil),
		define(abandonKind, nil),
		define(adoptProposeKind, nil),
		define(adoptApproveKind, approvals),
		define(retireProposeKind, nil, enum("reason", string(connectors.RetireConflict), string(connectors.CapabilityWithdrew), string(connectors.WrongSource), string(connectors.RetireByOperator))),
		define(retireApproveKind, approvals),
		define(correctProposeKind, nil, integer("from"), integer("to")),
		define(correctApproveKind, approvals, integer("proposal")),
		define(trustProposeKind, nil, id("connection", true), text("fingerprint", true)),
		define(trustApproveKind, approvals, integer("proposal")),
		define(trustRevokeKind, nil),
		define(keyAddKind, nil, id("version", true), text("public_key", true), at("not_before", true), at("not_after", true)),
		define(keyApproveKind, approvals),
		define(keyRetireKind, nil),
		define(holdKind, nil),
		define(releaseKind, nil),
	}
}

func (s *Server) grantConnectors(user string, now time.Time) error {
	if s.faulty("connector-grant") {
		return errPartial
	}
	scope := gate.Scope{WorkspaceID: s.Workspace(), Customer: gate.All(), LegalEntity: gate.All(), Contract: gate.All()}
	validity := gate.Validity{NotBefore: now, NotAfter: now.Add(installationGrants)}
	steps := []func() error{}
	for _, right := range gate.ConnectorRights() {
		terms := gate.Terms{Action: right, Kind: gate.InstallationKind, Period: gate.AnyPeriod(), Scope: scope}
		steps = append(steps, func() error {
			if err := s.admin.AddGrant(gate.Grant{ID: "connector-" + string(right) + "-console", ClientID: ConsoleClient, Terms: terms, Validity: validity}); !errors.Is(err, gate.ErrConflict) {
				return err
			}
			return nil
		}, func() error {
			return s.admin.AddGrant(gate.Grant{ID: "connector-" + string(right) + "-" + user, SubjectID: user, Terms: terms, Validity: validity})
		})
	}
	return run(steps...)
}

func (s *Server) seedConnectorGrants(now time.Time) error {
	return run(func() error { return s.grantConnectors(SampleAdmin, now) }, func() error { return s.grantConnectors(SampleAdmin2, now) })
}

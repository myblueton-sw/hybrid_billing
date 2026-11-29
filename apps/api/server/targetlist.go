package server

import (
	"errors"
	"net/url"
	"strconv"
	"strings"

	"github.com/myblueton-sw/hybrid_billing/modules/commands"
	"github.com/myblueton-sw/hybrid_billing/modules/gate"
	"github.com/myblueton-sw/hybrid_billing/modules/identity"
	"github.com/myblueton-sw/hybrid_billing/modules/targetlists"
)

const (
	targetListTarget = "target-lists"
	areaUsers        = "identity.users"
)

type targetMatch struct {
	filter []targetlists.Term
	ids    []string
	basis  string
	bound  int
}

type listedTarget struct {
	ID      string `json:"id"`
	Login   string `json:"login"`
	State   string `json:"state"`
	Reason  string `json:"excluded_reason"`
	Exclude bool   `json:"excluded"`
}

type targetArea struct {
	name    string
	allowed func(s *Server, answer gate.Answer, workspace string) bool
	match   func(s *Server, actor identity.Verifier, fields map[string]string) (targetMatch, error)
	basis   func(s *Server) string
	visible func(s *Server, actor identity.Verifier, ids []string) (map[string]listedTarget, error)
}

func targetAreaTable() map[string]targetArea {
	return map[string]targetArea{areaUsers: {name: areaUsers, allowed: usersAreaAllowed, match: usersAreaMatch, basis: (*Server).listVersion, visible: usersAreaVisible}}
}

func (s *Server) targetAreas() map[string]targetArea { return s.areas }

func usersAreaAllowed(s *Server, answer gate.Answer, workspace string) bool {
	if workspace != s.bootWorkspace {
		return false
	}
	for _, action := range []gate.Action{gate.AdministerInstallation, gate.RevokeAccessInBulk} {
		if !s.gate.Decide(answer, ConsoleClient, gate.Request{Action: action, Kind: gate.InstallationKind, Resource: gate.Resource{WorkspaceID: workspace}}).Allowed {
			return false
		}
	}
	return true
}

func usersAreaMatch(s *Server, actor identity.Verifier, fields map[string]string) (targetMatch, error) {
	values := url.Values{}
	for _, name := range matchingFields {
		if value, given := fields[name]; given {
			values.Set(name, value)
		}
	}
	query, code, field := parseUsersQuery(values)
	switch code {
	case commands.UnsupportedCapability:
		return targetMatch{}, commands.Fail(code)
	case commands.InvalidRequest:
		return targetMatch{}, commands.Fail(code, field)
	}
	walk := s.matchWalk(actor, query.filter, s.clock(), 0)
	complete, err := walk.all(s.dir.order, s.dir.departed)
	if err != nil {
		return targetMatch{}, mapIdentity(err)
	}
	if !complete || len(walk.matched) > walk.limit {
		return targetMatch{}, targetlists.ErrTooMany
	}
	terms := []targetlists.Term{}
	for _, t := range query.filter.terms() {
		terms = append(terms, targetlists.Term{Key: t.Key, Value: t.Value})
	}
	return targetMatch{filter: terms, ids: walk.matched, basis: s.listVersion(), bound: walk.limit}, nil
}

func usersAreaVisible(s *Server, actor identity.Verifier, ids []string) (map[string]listedTarget, error) {
	out := map[string]listedTarget{}
	now := s.clock()
	for len(ids) > 0 {
		size := min(len(ids), identity.PeopleLimit)
		found, err := s.people(actor, ids[:size])
		if err != nil {
			return nil, err
		}
		for id, p := range found {
			if p.User.Kind == identity.Human {
				row := s.row(p.User, p.Member, now)
				out[id] = listedTarget{ID: id, Login: row.Login, State: row.State}
			}
		}
		ids = ids[size:]
	}
	return out, nil
}

func targetListError(err error) error {
	var failure *commands.Failure
	switch {
	case errors.As(err, &failure):
		return err
	case errors.Is(err, targetlists.ErrNotFound):
		return commands.Fail(commands.InvalidStage)
	case errors.Is(err, targetlists.ErrChanged):
		return commands.Fail(commands.RevisionConflict)
	case errors.Is(err, targetlists.ErrTooMany), errors.Is(err, targetlists.ErrOpen), errors.Is(err, targetlists.ErrCapacity), errors.Is(err, targetlists.ErrEmpty):
		return commands.Fail(commands.PrerequisiteFailed)
	case errors.Is(err, targetlists.ErrInvalid):
		return commands.Fail(commands.InvalidRequest, "ids")
	}
	return mapIdentity(err)
}

type targetListCommand struct {
	s     *Server
	apply func(*Server, targetArea, commands.Context) (commands.Outcome, error)
}

func (h targetListCommand) Resolve(workspace, target string) (commands.Target, commands.Resolution) {
	if target != targetListTarget && !strings.HasPrefix(target, targetlists.Prefix) {
		return commands.Target{}, commands.NotFound
	}
	return commands.Target{Revision: h.s.Revision()}, commands.Found
}

func (h targetListCommand) Apply(ctx commands.Context) (commands.Outcome, error) {
	s := h.s
	if len(ctx.Rationale) > maxRationale {
		return commands.Outcome{}, commands.Fail(commands.InvalidRequest)
	}
	area, known := s.targetAreas()[ctx.Fields["area"]]
	if !known {
		return commands.Outcome{}, commands.Fail(commands.InvalidRequest, "area")
	}
	if !area.allowed(s, s.answer, ctx.Workspace) {
		return commands.Outcome{}, commands.Fail(commands.PermissionDenied)
	}
	return h.apply(s, area, ctx)
}

func listFields(v targetlists.View) map[string]string {
	return map[string]string{"target_list": v.ID, "digest": v.Digest, "matched": strconv.Itoa(v.Matched), "excluded": strconv.Itoa(v.Excluded), "basis": v.Basis,
		"fixed_at": stamp(v.FixedAt), "expires_at": stamp(v.ExpiresAt), "state": v.State}
}

func fixTargetList(s *Server, area targetArea, ctx commands.Context) (commands.Outcome, error) {
	if ctx.Target != targetListTarget {
		return commands.Outcome{}, commands.Fail(commands.InvalidRequest, "target")
	}
	seen, err := strconv.Atoi(ctx.Fields["seen_count"])
	if err != nil || seen < 0 || strconv.Itoa(seen) != ctx.Fields["seen_count"] {
		return commands.Outcome{}, commands.Fail(commands.InvalidRequest, "seen_count")
	}
	found, err := area.match(s, s.caller, ctx.Fields)
	if err != nil {
		return commands.Outcome{}, targetListError(err)
	}
	v, err := s.targets.Fix(targetlists.Fix{Area: area.name, Workspace: ctx.Workspace, Owner: ctx.User, Filter: found.filter, Basis: found.basis,
		Revision: s.Revision(), Targets: found.ids, FixedAt: s.clock(), Bound: found.bound})
	if err != nil {
		return commands.Outcome{}, targetListError(err)
	}
	fields := listFields(v)
	fields["basis_changed"] = strconv.FormatBool(found.basis != ctx.Fields["seen_basis"])
	fields["count_changed"] = strconv.FormatBool(v.Matched != seen)
	keys := []string{}
	for _, t := range found.filter {
		keys = append(keys, t.Key)
		fields["filter."+t.Key] = t.Value
	}
	s.log.Info("target_list_fixed", "target_list", v.ID, "area", area.name, "matched", v.Matched, "filters", strings.Join(keys, ","))
	return commands.Outcome{ResultRevision: s.Next(), BusinessState: targetlists.Open, Fields: fields}, nil
}

func changeTargetList(exclude bool) func(*Server, targetArea, commands.Context) (commands.Outcome, error) {
	return func(s *Server, area targetArea, ctx commands.Context) (commands.Outcome, error) {
		ids := strings.Split(ctx.Fields["ids"], "\n")
		change := s.targets.Include
		if exclude {
			change = s.targets.Exclude
		}
		v, err := change(area.name, ctx.Workspace, ctx.User, ctx.Target, ctx.Fields["digest"], ids)
		if err != nil {
			return commands.Outcome{}, targetListError(err)
		}
		return commands.Outcome{ResultRevision: s.Next(), BusinessState: v.State, Fields: listFields(v)}, nil
	}
}

func discardTargetList(s *Server, area targetArea, ctx commands.Context) (commands.Outcome, error) {
	v, err := s.targets.Discard(area.name, ctx.Workspace, ctx.User, ctx.Target)
	if err != nil {
		return commands.Outcome{}, targetListError(err)
	}
	s.log.Info("target_list_discarded", "target_list", v.ID, "area", area.name)
	return commands.Outcome{ResultRevision: s.Next(), BusinessState: targetlists.Discarded, Fields: map[string]string{"target_list": v.ID}}, nil
}

func (s *Server) targetListDefinitions() []commands.Definition {
	permission := commands.Permission{Action: gate.RevokeAccessInBulk, Kind: gate.InstallationKind}
	areas := []string{areaUsers}
	area := commands.Field{Name: "area", Type: commands.Enum, Values: areas, Required: true}
	define := func(id string, fields []commands.Field, apply func(*Server, targetArea, commands.Context) (commands.Outcome, error)) commands.Definition {
		return commands.Definition{ID: id, Permission: permission, Mutating: true, Rationale: true, Fields: append([]commands.Field{area}, fields...), Handler: targetListCommand{s: s, apply: apply}}
	}
	fix := append(matchingDefinition(), commands.Field{Name: "seen_basis", Type: commands.Text, Required: true}, commands.Field{Name: "seen_count", Type: commands.Text, Required: true})
	change := []commands.Field{{Name: "digest", Type: commands.Text, Required: true}, {Name: "ids", Type: commands.Text, Required: true}}
	return []commands.Definition{
		define("target_list.fix", fix, fixTargetList),
		define("target_list.exclude", change, changeTargetList(true)),
		define("target_list.include", change, changeTargetList(false)),
		define("target_list.discard", nil, discardTargetList),
	}
}

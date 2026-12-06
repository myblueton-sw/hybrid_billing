package server

import (
	"unicode"
	"unicode/utf8"

	"github.com/myblueton-sw/hybrid_billing/modules/commands"
	"github.com/myblueton-sw/hybrid_billing/modules/gate"
	"github.com/myblueton-sw/hybrid_billing/modules/identity"
	"github.com/myblueton-sw/hybrid_billing/modules/organizations"
	"github.com/myblueton-sw/hybrid_billing/modules/relationships"
)

const (
	orgCommandPrefix  = "organization."
	orgTarget         = "organizations"
	partyCreateKind   = "party_create"
	profileCreateKind = "billing_profile_create"
	orgNameBytes      = 120
)

type orgCommand struct {
	s    *Server
	kind string
}

func validOrgName(name string) bool {
	if name == "" || len(name) > orgNameBytes || !utf8.ValidString(name) {
		return false
	}
	for _, r := range name {
		if unicode.IsControl(r) {
			return false
		}
	}
	return true
}

func validCurrencyCode(code string) bool {
	if len(code) != 3 {
		return false
	}
	for i := 0; i < 3; i++ {
		if code[i] < 'A' || code[i] > 'Z' {
			return false
		}
	}
	return true
}

func (h orgCommand) Resolve(workspace, target string) (commands.Target, commands.Resolution) {
	if workspace != h.s.bootWorkspace || target != orgTarget {
		return commands.Target{}, commands.NotFound
	}
	return commands.Target{Revision: h.s.Revision()}, commands.Found
}

func (h orgCommand) Apply(ctx commands.Context) (commands.Outcome, error) {
	s := h.s
	switch {
	case len(ctx.Rationale) > maxRationale:
		return commands.Outcome{}, refuse(commands.InvalidRequest)
	case ctx.Client != ConsoleClient, s.answer.Kind() != identity.Human:
		return commands.Outcome{}, refuse(commands.PermissionDenied)
	}
	if err := s.orgWritable(); err != nil {
		return commands.Outcome{}, err
	}
	if !validOrgName(ctx.Fields["name"]) {
		return commands.Outcome{}, refuse(commands.InvalidRequest, "name")
	}
	id := ctx.Fields["id"]
	if used, err := s.orgIDUsed(ctx.Workspace, id); err != nil {
		return commands.Outcome{}, refuse(commands.DependencyUnavailable)
	} else if used {
		return commands.Outcome{}, refuse(commands.InvalidStage)
	}
	entry := orgEntry{Workspace: ctx.Workspace, Actor: ctx.User, Reason: ctx.Rationale}
	var err error
	if h.kind == partyCreateKind {
		entry.Party, err = s.partyRecord(ctx)
	} else {
		entry.Profile, err = s.profileRecord(ctx)
	}
	if err != nil {
		return commands.Outcome{}, err
	}
	if err := s.recordOrg(entry, commands.InvalidRequest); err != nil {
		return commands.Outcome{}, err
	}
	switch {
	case s.faulty("organizations-apply"):
		err = organizations.ErrInvalid
	case h.kind == partyCreateKind:
		_, err = s.orgs.PutParty(entry.Party.party(ctx.Workspace), 0)
	default:
		_, err = s.orgs.PutBillingProfile(entry.Profile.profile(ctx.Workspace), 0)
	}
	if err != nil {
		return commands.Outcome{}, s.orgApplyFailed(ctx.Workspace)
	}
	s.orgLabels[planKey(ctx.Workspace, id)] = ctx.Fields["name"]
	s.log.Info("organization_created", "kind", h.kind, "id", id, "user", ctx.User)
	return commands.Outcome{ResultRevision: s.Next(), BusinessState: "created", Fields: map[string]string{"id": id}}, nil
}

func (s *Server) orgIDUsed(ws, id string) (bool, error) {
	if _, _, err := s.orgs.Party(ws, id); err == nil {
		return true, nil
	}
	if _, _, err := s.orgs.BillingProfile(ws, id); err == nil {
		return true, nil
	}
	active, err := s.activeRevision(ws)
	if err != nil {
		return false, err
	}
	return s.knownIn(ws, active, func(_ relationships.Kind, line relationships.Timeline) bool {
		if line.Member == id {
			return true
		}
		for _, entry := range line.Entries {
			if entry.Target == id {
				return true
			}
		}
		return false
	}, relationKinds...)
}

func (s *Server) partyRecord(ctx commands.Context) (*orgPartyRecord, error) {
	f := ctx.Fields
	kind := organizations.PartyKind(f["kind"])
	switch {
	case kind == organizations.LegalEntity && f["parent"] != "":
		return nil, refuse(commands.InvalidRequest, "parent")
	case kind == organizations.InternalUnit:
		parent, _, err := s.orgs.Party(ctx.Workspace, f["parent"])
		if err != nil || parent.Kind != organizations.LegalEntity || parent.State != organizations.Active {
			return nil, refuse(commands.InvalidRequest, "parent")
		}
	}
	return &orgPartyRecord{ID: f["id"], Kind: string(kind), Parent: f["parent"], Name: f["name"]}, nil
}

func (s *Server) profileFields(ws string, f map[string]string) []string {
	party := func(id string) (organizations.Party, bool) {
		found, _, err := s.orgs.Party(ws, id)
		return found, err == nil && found.State == organizations.Active
	}
	entity := func(id string) bool {
		found, ok := party(id)
		return ok && found.Kind == organizations.LegalEntity
	}
	bad := []string{}
	external := f["path"] == string(organizations.ExternalInvoice)
	issuer, issuerOK := party(f["issuer"])
	buyer, buyerOK := party(f["buyer"])
	if !issuerOK || (external && issuer.Kind != organizations.LegalEntity) {
		bad = append(bad, "issuer")
	}
	if !buyerOK || (external && buyer.Kind != organizations.LegalEntity) || f["buyer"] == f["issuer"] {
		bad = append(bad, "buyer")
	} else if !external && issuerOK && entityOf(issuer) != entityOf(buyer) {
		bad = append(bad, "buyer")
	}
	switch {
	case external && (!entity(f["payer"]) || f["payer"] == f["issuer"]), !external && f["payer"] != "":
		bad = append(bad, "payer")
	}
	switch {
	case external && f["recipient"] != "" && (!entity(f["recipient"]) || f["recipient"] == f["issuer"]), !external && f["recipient"] != "":
		bad = append(bad, "recipient")
	}
	return bad
}

func entityOf(p organizations.Party) string {
	if p.Kind == organizations.LegalEntity {
		return p.ID
	}
	return p.ParentID
}

func (s *Server) profileRecord(ctx commands.Context) (*orgProfileRecord, error) {
	f := ctx.Fields
	if !validCurrencyCode(f["currency"]) {
		return nil, refuse(commands.InvalidRequest, "currency")
	}
	for _, name := range []string{"payer", "recipient"} {
		if f[name] != "" && !validWorkspace(f[name]) {
			return nil, refuse(commands.InvalidRequest, name)
		}
	}
	if bad := s.profileFields(ctx.Workspace, f); len(bad) > 0 {
		return nil, refuse(commands.InvalidRequest, bad...)
	}
	return &orgProfileRecord{ID: f["id"], Name: f["name"], Path: f["path"], Issuer: f["issuer"], Buyer: f["buyer"], Payer: f["payer"], Recipient: f["recipient"], Currency: f["currency"]}, nil
}

func (s *Server) organizationDefinitions() []commands.Definition {
	permission := commands.Permission{Action: gate.AdministerInstallation, Kind: gate.InstallationKind}
	id := func(name string) commands.Field { return commands.Field{Name: name, Type: commands.ID, Required: true} }
	text := func(name string, required bool) commands.Field {
		return commands.Field{Name: name, Type: commands.Text, Required: required}
	}
	enum := func(name string, values ...string) commands.Field {
		return commands.Field{Name: name, Type: commands.Enum, Required: true, Values: values}
	}
	define := func(kind string, fields ...commands.Field) commands.Definition {
		return commands.Definition{ID: orgCommandPrefix + kind, Permission: permission, Mutating: true, Rationale: true, Fields: fields, Handler: orgCommand{s: s, kind: kind}}
	}
	return []commands.Definition{
		define(partyCreateKind, id("id"), enum("kind", string(organizations.LegalEntity), string(organizations.InternalUnit)), text("parent", false), text("name", true)),
		define(profileCreateKind, id("id"), text("name", true), enum("path", string(organizations.ExternalInvoice), string(organizations.InternalChargeback)),
			id("issuer"), id("buyer"), text("payer", false), text("recipient", false), text("currency", true)),
	}
}

const attributeKind = "attribute_account"

func (s *Server) checkAttribution(ws string, _ uint64, _ relationships.Kind, c planChange) error {
	used, err := s.orgIDUsed(ws, c.Member)
	if err != nil {
		return err
	}
	if used {
		return refuse(commands.InvalidRequest, "member")
	}
	target, _, err := s.orgs.Party(ws, c.Target)
	if err != nil || target.Kind != organizations.LegalEntity || target.State != organizations.Active {
		return refuse(commands.InvalidRequest, "target")
	}
	return nil
}

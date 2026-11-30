package connectors

import (
	"errors"
	"testing"
	"time"

	"github.com/myblueton-sw/hybrid_billing/modules/trust"
)

var azureProfile = Profile{ID: "azure-test", Provider: "azure", Mode: ModeProvider, Revision: RevisionStated, AccountRoles: []string{"payer"}, Contracts: []string{"direct"},
	Kinds: []Kind{ProviderOriginal}, Alternative: "partner-file"}

func unfit(t *testing.T, name string, err error, reason string, answer Answer, alternative string) {
	t.Helper()
	var got Refusal
	if !errors.As(err, &got) || got != (Refusal{Reason: reason, Answer: answer, Alternative: alternative}) {
		t.Errorf("%s: %v %+v; want %s %s %s", name, err, got, reason, answer, alternative)
	}
}

func openBound(t *testing.T, config Config) (bench, *trust.Registry) {
	t.Helper()
	ledger := trusted(t, "w1", "w2")
	config.Trust = ledger
	config.Profiles = []Profile{awsProfile, azureProfile}
	return openWith(t, config), ledger
}

func TestBindingRefusals(t *testing.T) {
	allowing := simulating
	allowing.AllowVerified = true
	b, ledger := openBound(t, allowing)
	b.ok("verified", second(b.r.Declare(verified(FetchCosts, ProviderOriginal))))
	lone := trust.Connection{ID: "trust-2", Fingerprints: []trust.Fingerprint{{9}}, Endpoints: []string{"sources.push"}}
	proposal, _ := ledger.ProposeConnection("w2", lone, ann)
	if _, err := ledger.ApproveConnection("w2", "trust-2", proposal.Proposal, bob); err != nil {
		t.Fatal(err)
	}
	pending := trust.Connection{ID: "trust-3", Fingerprints: []trust.Fingerprint{{10}}, Endpoints: []string{"sources.push"}}
	if _, err := ledger.ProposeConnection("w1", pending, ann); err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		name   string
		change func(*Binding)
		reason string
	}{
		{"a provider binding without a trust connection", func(c *Binding) { c.TrustConnection = "" }, ReasonTrustUnapproved},
		{"a trust connection that is only proposed", func(c *Binding) { c.TrustConnection = "trust-3" }, ReasonTrustUnapproved},
		{"a trust connection of another workspace", func(c *Binding) { c.TrustConnection = "trust-2" }, ReasonTrustUnapproved},
		{"a trust connection that does not exist", func(c *Binding) { c.TrustConnection = "trust-9" }, ReasonTrustUnapproved},
		{"an unknown profile", func(c *Binding) { c.Profile = "aws-v9" }, ReasonUnknownProfile},
		{"a profile of another provider", func(c *Binding) { c.Profile = "azure-test" }, ReasonProfileMismatch},
		{"a profile of the other mode", func(c *Binding) { c.Profile = SyntheticProfile }, ReasonProfileMismatch},
		{"a root credential", func(c *Binding) { c.Credential = "root" }, ReasonBroadCredential},
		{"a root key", func(c *Binding) { c.Credential = "aws-root-key" }, ReasonBroadCredential},
		{"an administrator credential", func(c *Binding) { c.Credential = "AdministratorAccess" }, ReasonBroadCredential},
		{"a billing administrator", func(c *Binding) { c.Credential = "billing_account_administrator" }, ReasonBroadCredential},
		{"an owner", func(c *Binding) { c.Credential = "Owner" }, ReasonBroadCredential},
		{"full access", func(c *Binding) { c.Credential = "s3-FullAccess" }, ReasonBroadCredential},
		{"a member that starts before the parent", func(c *Binding) {
			c.Members = []Member{{Scope: "member-a", From: relation.Add(-time.Hour), To: october}}
		}, ReasonMemberOutside},
		{"a member that ends after a parent that ends", func(c *Binding) {
			c.To = october
			c.Members = []Member{{Scope: "member-a", From: relation, To: october.Add(time.Hour)}}
		}, ReasonMemberOutside},
	}
	for index, c := range cases {
		stated := awsBinding()
		stated.Connection = "conn-r" + string(rune('a'+index))
		c.change(&stated)
		refused(t, c.name, second(b.r.Bind("w1", stated)), c.reason)
	}
	undecided := awsBinding()
	undecided.Connection, undecided.Profile = "conn-planning", "aws-planning"
	unfit(t, "a profile whose revision rule is undecided", second(b.r.Bind("w1", undecided)), ReasonRevisionUndecided, AnswerUnsupported, "upper_party_or_existing_file")
	withTrust := simBinding()
	withTrust.Connection, withTrust.TrustConnection = "conn-s1", "trust-1"
	refused(t, "a synthetic binding with a trust connection", second(b.r.Bind("w1", withTrust)), ReasonTrustOnSynthetic)
	for name, change := range map[string]func(*Binding){
		"no connection": func(c *Binding) { c.Connection = "" }, "a connection that is an address": func(c *Binding) { c.Connection = "https://x" },
		"no provider": func(c *Binding) { c.Provider = "" }, "an unknown mode": func(c *Binding) { c.Mode = "sandbox" }, "no profile": func(c *Binding) { c.Profile = "" },
		"no condition": func(c *Binding) { c.Condition = Condition{} }, "no source account": func(c *Binding) { c.SourceAccount = "" },
		"no account role": func(c *Binding) { c.AccountRole = "" }, "no credential": func(c *Binding) { c.Credential = "" },
		"a trust connection that is text": func(c *Binding) { c.TrustConnection = "trust one" }, "no scope": func(c *Binding) { c.Scopes = nil },
		"a scope twice": func(c *Binding) { c.Scopes = []string{"payer-1", "payer-1"} }, "no start": func(c *Binding) { c.From = time.Time{} },
		"an end before the start":   func(c *Binding) { c.To = c.From.Add(-time.Hour) },
		"a member with no period":   func(c *Binding) { c.Members = []Member{{Scope: "member-a"}} },
		"a member with no end":      func(c *Binding) { c.Members = []Member{{Scope: "member-a", From: relation}} },
		"a member that is a parent": func(c *Binding) { c.Members = []Member{{Scope: "payer-1", From: relation, To: october}} },
		"a member twice": func(c *Binding) {
			c.Members = []Member{{Scope: "member-a", From: relation, To: october}, {Scope: "member-a", From: relation, To: october}}
		},
	} {
		stated := awsBinding()
		stated.Connection = "conn-invalid"
		change(&stated)
		b.no(name, second(b.r.Bind("w1", stated)), ErrInvalid)
	}
	b.no("a binding in a workspace that is text", second(b.r.Bind("w 1", awsBinding())), ErrInvalid)
	if view, err := b.r.Bind("w1", awsBinding()); err != nil || view.Retired || !view.Bound.Equal(start) || len(view.Hash) != 64 {
		t.Errorf("the same binding again: %+v %v", view, err)
	}
	shifted := awsBinding()
	shifted.From = relation.In(time.FixedZone("KST", 9*3600))
	b.ok("the same instant in another zone", second(b.r.Bind("w1", shifted)))
	changed := awsBinding()
	changed.Scopes = []string{"payer-1"}
	b.no("another binding of the same connection", second(b.r.Bind("w1", changed)), ErrConflict)
	azure := awsBinding()
	azure.Provider, azure.Profile = "azure", "azure-test"
	refused(t, "a second provider on one connection", second(b.r.Bind("w1", azure)), ReasonSecondProvider)
	azure.Connection = "conn-azure"
	refused(t, "a second provider on one trust connection", second(b.r.Bind("w1", azure)), ReasonSecondProvider)
	sameTrust := awsBinding()
	sameTrust.Connection = "conn-2"
	b.ok("a second connection of the same provider on one trust connection", second(b.r.Bind("w1", sameTrust)))
	b.ok("the second provider on a trust connection of its own workspace", second(b.r.Bind("w2", func() Binding { a := azure; a.TrustConnection = "trust-2"; return a }())))
	if _, err := b.r.BindingOf("w2", "conn-2"); !errors.Is(err, ErrNotFound) {
		t.Errorf("a binding read from another workspace: %v", err)
	}
	b.no("a start in another workspace on a connection bound only here", b.r.Start(func() Spec { s := files("o1", 1); s.WorkspaceID, s.Connection = "w2", "conn-2"; return s }()), ErrNotFound)
	b.ok("a start on the second connection", b.r.Start(func() Spec { s := files("c2", 1); s.Connection = "conn-2"; return s }()))
	retired, err := b.r.RetireBinding("w1", "conn-2")
	if err != nil || !retired.Retired || !retired.RetiredAt.Equal(start) {
		t.Errorf("a retirement: %+v %v", retired, err)
	}
	b.ok("a retirement again", second(b.r.RetireBinding("w1", "conn-2")))
	refused(t, "a start on a retired binding", b.r.Start(func() Spec { s := files("c3", 1); s.Connection = "conn-2"; return s }()), ReasonBindingRetired)
	refused(t, "a retired binding bound again", second(b.r.Bind("w1", sameTrust)), ReasonBindingRetired)
	b.no("the retirement of a binding in another workspace", second(b.r.RetireBinding("w2", "conn-2")), ErrNotFound)
	if view := b.view("c2"); view.State != Collecting {
		t.Errorf("a retirement changed a running collection, which the runner of step 4 abandons: %s", view.State)
	}
	if _, err := ledger.RevokeConnection("w1", "trust-1", ann); err != nil {
		t.Fatal(err)
	}
	refused(t, "a start after the trust connection was revoked", b.r.Start(files("after-revoke", 1)), ReasonTrustUnapproved)
	b.ok("simulated", second(b.r.Declare(simulated(FetchCosts, ProviderOriginal))))
	b.ok("a synthetic start needs no trust connection", b.r.Start(synthetic("sim-after-revoke", "w1")))
}

func TestProviderBindingsNeedATrustRegistry(t *testing.T) {
	now := start
	config := simulating
	config.Trust, config.Profiles = nil, []Profile{awsProfile}
	registry, err := NewRegistry(testLimits, func() time.Time { return now }, config)
	if err != nil {
		t.Fatal(err)
	}
	refused(t, "a provider binding with no trust registry", second(registry.Bind("w1", awsBinding())), ReasonTrustUnapproved)
	if _, err := registry.Bind("w1", simBinding()); err != nil {
		t.Errorf("a synthetic binding with no trust registry: %v", err)
	}
	unregistered := simulating
	unregistered.Simulators = map[string]string{}
	empty, _ := NewRegistry(testLimits, func() time.Time { return now }, unregistered)
	refused(t, "a synthetic binding with no simulator", second(empty.Bind("w1", simBinding())), ReasonUnregistered)
}

func TestFitRefusalsAtStart(t *testing.T) {
	b, _ := openBound(t, Config{AllowVerified: true, Validity: 90 * day, SubjectKey: KeySource, ValidateAttempts: 3})
	b.ok("verified", second(b.r.Declare(verified(FetchCosts, ProviderOriginal))))
	b.ok("simulated", second(b.r.Declare(simulated(FetchCosts, ProviderOriginal))))
	bounded := awsBinding()
	bounded.Connection, bounded.To = "conn-bounded", october.AddDate(0, 1, 0)
	bounded.Members = []Member{{Scope: "member-a", From: october, To: october.AddDate(0, 1, 0)}}
	b.ok("a bounded binding", second(b.r.Bind("w1", bounded)))
	at := func(id, connection, scope string, from time.Time, months int) Spec {
		spec := files(id, 1)
		spec.Connection, spec.ScopeID, spec.PeriodStart, spec.PeriodEnd = connection, scope, from, from.AddDate(0, months, 0)
		return spec
	}
	b.ok("the last month of the relationship", b.r.Start(at("in", "conn-bounded", "payer-1", october, 1)))
	b.ok("a member within its membership", b.r.Start(at("member", "conn-bounded", "member-a", october, 1)))
	for name, spec := range map[string]Spec{
		"a period before the relationship":                 at("early", "conn-bounded", "payer-1", relation.AddDate(0, -1, 0), 1),
		"a period that overruns its end":                   at("late", "conn-bounded", "payer-1", october, 2),
		"a member before its membership":                   at("m-early", "conn-bounded", "member-a", october.AddDate(0, -1, 0), 1),
		"a period that starts before an open relationship": at("p-early", "conn-1", "payer-1", relation.Add(-time.Hour), 1),
	} {
		unfit(t, name, b.r.Start(spec), ReasonOutsideRelationship, AnswerUnsupported, "file-import")
	}
	unfit(t, "a scope that is not bound", b.r.Start(at("unbound", "conn-1", "payer-77", october, 1)), ReasonScopeUnbound, AnswerUnsupported, "file-import")
	for index, change := range []func(*Binding){
		func(c *Binding) { c.AccountRole = "management" }, func(c *Binding) { c.Credential = StageSetup }, func(c *Binding) { c.Credential = StageWriter },
	} {
		stated := awsBinding()
		stated.Connection = "conn-role-" + string(rune('a'+index))
		change(&stated)
		b.ok("a binding of another role", second(b.r.Bind("w1", stated)))
		unfit(t, "a wrong role", b.r.Start(at("role-"+string(rune('a'+index)), stated.Connection, "payer-1", october, 1)), ReasonWrongRole, AnswerLimited, "file-import")
	}
	contract := awsBinding()
	contract.Connection, contract.Condition.Contract = "conn-partner", "partner"
	b.ok("a binding under another contract", second(b.r.Bind("w1", contract)))
	unfit(t, "a wrong contract", b.r.Start(at("partner", "conn-partner", "payer-1", october, 1)), ReasonWrongContract, AnswerUnsupported, "file-import")
	forma := synthetic("forma", "w1")
	forma.Kind = ProForma
	unfit(t, "a wrong source kind", b.r.Start(forma), ReasonWrongSourceKind, AnswerUnsupported, "approved_file_import")
	if _, err := b.r.Collection("w1", "partner"); !errors.Is(err, ErrNotFound) {
		t.Errorf("a refused start left a collection: %v", err)
	}
}

func TestSetupRolesOfAProfileAreNotCollectorRoles(t *testing.T) {
	setup := awsProfile
	setup.ID, setup.SetupRoles = "aws-setup", []string{"billing_costs_manager"}
	config := simulating
	config.AllowVerified = true
	b := openWith(t, func() Config { c := configured(t, config); c.Profiles = []Profile{awsProfile, setup}; return c }())
	b.ok("verified", second(b.r.Declare(verified(FetchCosts, ProviderOriginal))))
	stated := awsBinding()
	stated.Connection, stated.Profile, stated.Credential = "conn-setup", "aws-setup", "billing_costs_manager"
	b.ok("a binding with a setup role", second(b.r.Bind("w1", stated)))
	spec := files("setup", 1)
	spec.Connection = "conn-setup"
	unfit(t, "a setup role used to collect", b.r.Start(spec), ReasonWrongRole, AnswerLimited, "file-import")
}

func TestTheSubjectKey(t *testing.T) {
	for _, key := range []SubjectKey{KeySource, KeyConnection} {
		config := simulating
		config.SubjectKey = key
		b := openWith(t, config)
		b.ok("simulated", second(b.r.Declare(simulated(FetchCosts, ProviderOriginal))))
		another := simBinding()
		another.Connection = "conn-sim-2"
		if _, err := b.r.Bind("w1", another); err != nil {
			t.Fatal(err)
		}
		first, other := synthetic("one", "w1"), synthetic("two", "w1")
		other.Connection = "conn-sim-2"
		b.ok("one", b.r.Start(first))
		b.ok("two", b.r.Start(other))
		shared := b.about(first) == b.about(other)
		if shared != (key == KeySource) {
			t.Errorf("%s: two connections of one source share a subject: %v", key, shared)
		}
		if b.view("one").Spec.Connection != "conn-sim" || b.view("two").Spec.Connection != "conn-sim-2" {
			t.Errorf("%s: the connection is not kept on the collection", key)
		}
		about := b.about(first)
		switched := about
		switched.Connection = map[SubjectKey]string{KeySource: "conn-sim", KeyConnection: ""}[key]
		if _, err := b.r.Effective(switched); !errors.Is(err, ErrInvalid) {
			t.Errorf("%s: a subject of the other key: %v", key, err)
		}
		local := about
		local.PeriodStart, local.PeriodEnd = about.PeriodStart.In(time.FixedZone("KST", 9*3600)), about.PeriodEnd.In(time.FixedZone("KST", 9*3600))
		if view, err := b.r.Effective(local); err != nil || view.Known != 1 {
			t.Errorf("%s: the same period in another zone: %+v %v", key, view, err)
		}
	}
}

func TestValidationIsCachedAndBounded(t *testing.T) {
	config := simulating
	config.ValidateAttempts = 2
	b, ledger := openBound(t, config)
	first, err := b.r.Validate("w1", "conn-1", false)
	binding, _ := b.r.BindingOf("w1", "conn-1")
	if err != nil || !first.Fits || first.Attempts != 1 || first.Hash != binding.Hash || !first.At.Equal(start) {
		t.Errorf("a first validation: %+v %v", first, err)
	}
	if cached, err := b.r.Validate("w1", "conn-1", false); err != nil || cached != first {
		t.Errorf("a cached validation: %+v %v", cached, err)
	}
	if again, err := b.r.Validate("w1", "conn-1", true); err != nil || again.Attempts != 2 {
		t.Errorf("a repeated validation: %+v %v", again, err)
	}
	result, err := b.r.Validate("w1", "conn-1", true)
	refused(t, "a validation repeated beyond the setting", err, ReasonValidationRepeated)
	if result.Attempts != 2 {
		t.Errorf("a refused repetition changed the result: %+v", result)
	}
	if cached, err := b.r.Validate("w1", "conn-1", false); err != nil || cached.Attempts != 2 {
		t.Errorf("the cached result after the refusal: %+v %v", cached, err)
	}
	b.pass(day)
	if next, err := b.r.Validate("w1", "conn-1", true); err != nil || next.Attempts != 1 {
		t.Errorf("a validation on the next day: %+v %v", next, err)
	}
	proposal, _ := ledger.ProposeConnection("w1", trust.Connection{ID: "trust-1", Fingerprints: []trust.Fingerprint{{1}, {7}}, Endpoints: []string{"sources.push"}}, ann)
	if _, err := ledger.ApproveConnection("w1", "trust-1", proposal.Proposal, bob); err != nil {
		t.Fatal(err)
	}
	if changed, err := b.r.Validate("w1", "conn-1", false); err != nil || changed.Hash == first.Hash || changed.Attempts != 1 {
		t.Errorf("a validation after the trust connection changed: %+v %v", changed, err)
	}
	role := awsBinding()
	role.Connection, role.AccountRole = "conn-role", "management"
	b.ok("a binding of a wrong role", second(b.r.Bind("w1", role)))
	if wrong, err := b.r.Validate("w1", "conn-role", false); err != nil || wrong.Fits || wrong.Refusal != (Refusal{Reason: ReasonWrongRole, Answer: AnswerLimited, Alternative: "file-import"}) {
		t.Errorf("a validation of a wrong role: %+v %v", wrong, err)
	}
	if _, err := b.r.Validate("w2", "conn-role", false); !errors.Is(err, ErrNotFound) {
		t.Errorf("a validation from another workspace: %v", err)
	}
	if _, err := ledger.RevokeConnection("w1", "trust-1", ann); err != nil {
		t.Fatal(err)
	}
	if revoked, err := b.r.Validate("w1", "conn-1", false); err != nil || revoked.Fits || revoked.Refusal.Reason != ReasonTrustUnapproved {
		t.Errorf("a validation after revocation: %+v %v", revoked, err)
	}
}

func TestBuiltInProfiles(t *testing.T) {
	b := openWith(t, simulating)
	profiles, err := b.r.Profiles()
	if err != nil {
		t.Fatal(err)
	}
	seen := map[string]Profile{}
	for _, profile := range profiles {
		seen[profile.ID] = profile
	}
	for _, id := range []string{"aws-planning", "azure-planning", "gcp-planning", "oci-planning", "alibaba-planning", "vmware-planning", "hawkeye-planning", "tokenmeter-planning"} {
		profile, known := seen[id]
		if !known || profile.Revision != RevisionUndecided || !profile.AsOfPlanning || profile.Mode != ModeProvider || profile.Evidence.EvidenceRef != "" {
			t.Errorf("%s: %+v", id, profile)
			continue
		}
		stated := awsBinding()
		stated.Connection, stated.Provider, stated.Profile, stated.AccountRole = "conn-"+id, profile.Provider, id, profile.AccountRoles[0]
		unfit(t, id+" activated", second(b.r.Bind("w1", stated)), ReasonRevisionUndecided, AnswerUnsupported, profile.Alternative)
	}
	if synthetic := seen[SyntheticProfile]; synthetic.Mode != ModeSynthetic || synthetic.Revision != RevisionFixture || synthetic.AsOfPlanning {
		t.Errorf("the synthetic profile: %+v", synthetic)
	}
	profiles[0].AccountRoles[0] = "changed"
	again, _ := b.r.Profiles()
	if again[0].AccountRoles[0] == "changed" {
		t.Errorf("a caller changed a profile")
	}
	var none *Registry
	for name, err := range map[string]error{
		"bind": second(none.Bind("w1", awsBinding())), "binding": second(none.BindingOf("w1", "conn-1")), "retire": second(none.RetireBinding("w1", "conn-1")),
		"validate": second(none.Validate("w1", "conn-1", false)), "subject": second(none.SubjectOf(files("a", 1))), "profiles": second(none.Profiles()),
	} {
		if !errors.Is(err, ErrInvalid) {
			t.Errorf("%s on a registry that is not built: %v", name, err)
		}
	}
}

func TestRecheckAndAdmissible(t *testing.T) {
	b, ledger := openBound(t, simulating)
	b.ok("a standing binding", b.r.Recheck("w1", "conn-1"))
	b.no("an unbound connection", b.r.Recheck("w1", "conn-9"), ErrNotFound)
	b.no("a binding of another workspace", b.r.Recheck("w3", "conn-1"), ErrNotFound)
	b.ok("a fitting spec", b.r.Admissible(files("a", 1)))
	unbound := files("a", 1)
	unbound.ScopeID = "payer-77"
	unfit(t, "a scope that is not bound", b.r.Admissible(unbound), ReasonScopeUnbound, AnswerUnsupported, "file-import")
	b.no("a malformed spec", b.r.Admissible(Spec{}), ErrInvalid)
	if _, err := ledger.RevokeConnection("w1", "trust-1", ann); err != nil {
		t.Fatal(err)
	}
	refused(t, "a revoked trust connection", b.r.Recheck("w1", "conn-1"), ReasonTrustUnapproved)
	b.ok("retire", second(b.r.RetireBinding("w1", "conn-sim")))
	refused(t, "a retired binding", b.r.Recheck("w1", "conn-sim"), ReasonBindingRetired)
	if _, err := b.r.Collection("w1", "a"); !errors.Is(err, ErrNotFound) {
		t.Errorf("an admissibility check started a collection: %v", err)
	}
	if !BindingRetired.known() {
		t.Errorf("binding_retired is not an abandon reason")
	}
}

func TestFitsData(t *testing.T) {
	b, ledger := openBound(t, simulating)
	bounded := awsBinding()
	bounded.Connection, bounded.From, bounded.To = "conn-bounded", october, october.AddDate(0, 2, 0)
	bounded.Members = []Member{{Scope: "member-a", From: october.AddDate(0, 1, 0), To: october.AddDate(0, 2, 0)}}
	b.ok("bind", second(b.r.Bind("w1", bounded)))
	day := 24 * time.Hour
	end := october.AddDate(0, 2, 0)
	for name, c := range map[string]struct {
		scope      string
		start, end time.Time
		reason     string
	}{
		"the first instant":              {"payer-1", october, october, ""},
		"the last day":                   {"payer-1", end.Add(-day), end, ""},
		"before the relationship":        {"payer-1", october.Add(-time.Hour), october.Add(time.Hour), ReasonOutsideRelationship},
		"past the relationship":          {"payer-1", end.Add(-time.Hour), end.Add(time.Hour), ReasonOutsideRelationship},
		"a member within its membership": {"member-a", october.AddDate(0, 1, 0), end, ""},
		"a member before its membership": {"member-a", october, october.Add(day), ReasonOutsideRelationship},
		"a scope that is not bound":      {"payer-77", october, october.Add(day), ReasonScopeUnbound},
	} {
		err := b.r.FitsData("w1", "conn-bounded", c.scope, c.start, c.end)
		if c.reason == "" {
			b.ok(name, err)
			continue
		}
		unfit(t, name, err, c.reason, AnswerUnsupported, "file-import")
	}
	b.no("another workspace", b.r.FitsData("w2", "conn-bounded", "payer-1", october, october), ErrNotFound)
	b.no("an end before the start", b.r.FitsData("w1", "conn-bounded", "payer-1", october, october.Add(-time.Hour)), ErrInvalid)
	if _, err := ledger.RevokeConnection("w1", "trust-1", ann); err != nil {
		t.Fatal(err)
	}
	refused(t, "a revoked trust connection", b.r.FitsData("w1", "conn-bounded", "payer-1", october, october), ReasonTrustUnapproved)
}

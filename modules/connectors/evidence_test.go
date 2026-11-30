package connectors

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"math/rand"
	"strings"
	"testing"
	"time"
)

const day = 24 * time.Hour

var (
	fixtureDigest = fmt.Sprintf("%x", sha256.Sum256([]byte("sourcesim-v1 fixture")))
	otherDigest   = fmt.Sprintf("%x", sha256.Sum256([]byte("another fixture")))
	simulating    = Config{Simulators: map[string]string{"synthetic-cloud": fixtureDigest}, Validity: 90 * day}
)

func openWith(t testing.TB, config Config) bench {
	t.Helper()
	now := start
	registry, err := NewRegistry(testLimits, func() time.Time { return now }, config)
	if err != nil {
		t.Fatal(err)
	}
	return bench{t: t, r: registry, now: &now}
}

func simulated(operation Operation, kind Kind) Capability {
	return Capability{Provider: "synthetic-cloud", Version: "sourcesim-v1", Operation: operation, Kind: kind, Condition: usEast, State: Simulated,
		Evidence: Evidence{Level: LevelSimulated, Reference: fixtureDigest, Verifier: SimulatorVerifier, ProductVersion: "sourcesim-v1", CheckedAt: start, ValidUntil: start.Add(90 * day)}}
}

func synthetic(id, workspace string) Spec {
	spec := files(id, 1)
	spec.Subject.WorkspaceID, spec.Subject.ConnectionID = workspace, "conn-sim"
	spec.Provider, spec.Version, spec.Mode = "synthetic-cloud", "sourcesim-v1", ModeSynthetic
	return spec
}

func refused(t *testing.T, name string, err error, reason string) {
	t.Helper()
	var got Refusal
	if !errors.As(err, &got) || got.Reason != reason || !errors.Is(err, ErrRejected) {
		t.Errorf("%s: %v; want the refusal %s", name, err, reason)
	}
}

func (b bench) complete(workspace, id string) error {
	b.t.Helper()
	b.ok("manifest "+id, second(b.r.DeclareManifest(workspace, id, SourceListed, parts(1))))
	b.ok("part "+id, second(b.r.ReceivePart(workspace, id, parts(1)[0])))
	return second(b.r.Complete(workspace, id))
}

func TestTheConfigurationIsFixedAndChecked(t *testing.T) {
	for name, config := range map[string]Config{
		"no validity": {}, "a validity below one day": {Validity: day - time.Nanosecond}, "a validity over 3650 days": {Validity: 3650*day + time.Nanosecond},
		"a simulator that is text":       {Simulators: map[string]string{"synthetic cloud": fixtureDigest}, Validity: day},
		"a simulator digest too short":   {Simulators: map[string]string{"synthetic-cloud": fixtureDigest[:63]}, Validity: day},
		"a simulator digest in capitals": {Simulators: map[string]string{"synthetic-cloud": strings.ToUpper(fixtureDigest)}, Validity: day},
		"a simulator without a digest":   {Simulators: map[string]string{"synthetic-cloud": ""}, Validity: day},
	} {
		if _, err := NewRegistry(testLimits, time.Now, config); !errors.Is(err, ErrInvalid) {
			t.Errorf("%s: %v", name, err)
		}
	}
	for name, validity := range map[string]time.Duration{"the minimum": MinValidity, "the maximum": MaxValidity} {
		if _, err := NewRegistry(testLimits, time.Now, Config{Validity: validity}); err != nil {
			t.Errorf("%s validity: %v", name, err)
		}
	}
	given := map[string]string{"synthetic-cloud": fixtureDigest}
	b := openWith(t, Config{Simulators: given, Validity: 90 * day})
	given["synthetic-cloud"], given["aws"] = otherDigest, otherDigest
	b.ok("the registered digest after the caller changed its map", second(b.r.Declare(simulated(FetchCosts, ProviderOriginal))))
	aws := simulated(FetchCosts, ProviderOriginal)
	aws.Provider, aws.Evidence.Reference = "aws", otherDigest
	refused(t, "a simulator added to the caller's map after the build", second(b.r.Declare(aws)), ReasonUnregistered)
}

func TestEvidenceRefusals(t *testing.T) {
	b := openWith(t, simulating)
	b.ok("a simulated capability", second(b.r.Declare(simulated(FetchCosts, ProviderOriginal))))
	b.ok("a limited capability with sandbox evidence", second(b.r.Declare(Capability{Provider: "aws", Version: "v1", Operation: FetchCosts, Kind: ProviderOriginal, Condition: usEast, State: Limited, Reason: "partial-tags", Evidence: sandbox("diag-1")})))
	refused(t, "a verified capability while verification is off", second(b.r.Declare(verified(FetchCosts, ProForma))), ReasonVerificationDisabled)
	for name, change := range map[string]func(*Capability){
		"a provider not registered as a simulator": func(c *Capability) { c.Provider = "aws" },
	} {
		stated := simulated(FetchInvoices, ProviderOriginal)
		change(&stated)
		refused(t, name, second(b.r.Declare(stated)), ReasonUnregistered)
	}
	cases := []struct {
		name   string
		change func(*Capability)
		reason string
	}{
		{"another digest", func(c *Capability) { c.Evidence.Reference = otherDigest }, ReasonDigestMismatch},
		{"a reference that is not a digest", func(c *Capability) { c.Evidence.Reference = "fixture-1" }, ReasonDigestMismatch},
		{"another verifier", func(c *Capability) { c.Evidence.Verifier = "operator-1" }, ReasonVerifierMismatch},
		{"the simulator vouching for sandbox evidence", func(c *Capability) {
			c.Provider, c.State, c.Reason, c.Evidence = "aws", Limited, "partial", sandbox("diag-1")
			c.Evidence.Verifier = SimulatorVerifier
		}, ReasonVerifierMismatch},
		{"evidence checked after now", func(c *Capability) { c.Evidence.CheckedAt = start.Add(time.Second) }, ReasonCheckedLater},
		{"evidence valid until now", func(c *Capability) { c.Evidence.CheckedAt, c.Evidence.ValidUntil = start.Add(-day), start }, ReasonEvidenceExpired},
		{"evidence valid until the past", func(c *Capability) { c.Evidence.CheckedAt, c.Evidence.ValidUntil = start.Add(-2*day), start.Add(-day) }, ReasonEvidenceExpired},
		{"a validity over the setting", func(c *Capability) { c.Evidence.ValidUntil = start.Add(90*day + time.Nanosecond) }, ReasonValidityExceeded},
	}
	for _, c := range cases {
		stated := simulated(FetchInvoices, ProviderOriginal)
		c.change(&stated)
		refused(t, c.name, second(b.r.Declare(stated)), c.reason)
	}
	exact := simulated(FetchInvoices, ProviderOriginal)
	exact.Evidence.CheckedAt, exact.Evidence.ValidUntil = start, start.Add(90*day)
	b.ok("a validity equal to the setting", second(b.r.Declare(exact)))
	for name, change := range map[string]func(*Capability){
		"simulated with sandbox evidence": func(c *Capability) { c.Evidence.Level = LevelSandbox },
		"limited with simulated evidence": func(c *Capability) { c.State, c.Reason = Limited, "partial" },
		"an unknown level":                func(c *Capability) { c.Evidence.Level = "declared" },
		"no verifier":                     func(c *Capability) { c.Evidence.Verifier = "" },
		"no product version":              func(c *Capability) { c.Evidence.ProductVersion = "" },
		"no check time":                   func(c *Capability) { c.Evidence.CheckedAt = time.Time{} },
		"a validity that ends at the check": func(c *Capability) {
			c.Evidence.ValidUntil = c.Evidence.CheckedAt
		},
		"simulated with a reason":       func(c *Capability) { c.Reason = "x" },
		"simulated with an alternative": func(c *Capability) { c.Alternative = "x" },
		"unsupported with evidence":     func(c *Capability) { c.State, c.Reason = Unsupported, "x" },
	} {
		stated := simulated(FetchCosts, ProForma)
		change(&stated)
		b.no(name, second(b.r.Declare(stated)), ErrInvalid)
	}
	*b.now = start.Add(time.Hour)
	b.r.Permit("aws", "v1", FetchCosts, ProviderOriginal, usEast)
	*b.now = start
	later := simulated(FetchCosts, ProForma)
	refused(t, "a declaration while the clock went back", second(b.r.Declare(later)), ReasonClockBack)
	*b.now = start.Add(2 * time.Hour)
	b.ok("a declaration after the clock caught up", second(b.r.Declare(later)))
	if revision, err := b.r.Declare(simulated(FetchCosts, ProviderOriginal)); err != nil || revision != 1 {
		t.Errorf("the same simulated declaration again: %d %v", revision, err)
	}
	local := simulated(FetchCosts, ProviderOriginal)
	local.Evidence.CheckedAt = start.In(time.FixedZone("KST", 9*3600))
	if revision, err := b.r.Declare(local); err != nil || revision != 1 {
		t.Errorf("the same instant in another zone is not a new declaration: %d %v", revision, err)
	}
}

func TestSimulatedNeverAnswersAllowedAndExpires(t *testing.T) {
	b := openWith(t, simulating)
	b.ok("simulated", second(b.r.Declare(simulated(FetchCosts, ProviderOriginal))))
	if answer, _ := b.r.Permit("synthetic-cloud", "sourcesim-v1", FetchCosts, ProviderOriginal, usEast); answer != (Permission{Answer: AnswerSimulated, Revision: 1}) {
		t.Errorf("a simulated capability: %+v", answer)
	}
	b.ok("a synthetic start", b.r.Start(synthetic("s1", "w1")))
	b.ok("a second synthetic start", b.r.Start(synthetic("s2", "w1")))
	b.ok("loss", b.r.AccessLost("w1", "s2", 1, PermissionWithdrawn))
	view := b.view("s1")
	if view.Mode != ModeSynthetic || view.Capability != 1 {
		t.Errorf("a synthetic collection: %+v", view)
	}
	*b.now = start.Add(90 * day)
	if answer, _ := b.r.Permit("synthetic-cloud", "sourcesim-v1", FetchCosts, ProviderOriginal, usEast); answer != (Permission{Answer: Expired, Revision: 1}) {
		t.Errorf("an expired capability: %+v", answer)
	}
	b.no("a resumption after expiry", b.r.Resume("w1", "s2", 1), ErrRejected)
	if got := b.complete("w1", "s1"); !errors.Is(got, ErrRejected) {
		t.Errorf("a completion after expiry: %v", got)
	}
	if missing, _ := b.r.Complete("w1", "s1"); len(missing) != 1 || missing[0].What != GapCapability {
		t.Errorf("an expiry is a capability gap: %+v", missing)
	}
	b.no("a start after expiry", b.r.Start(synthetic("s3", "w1")), ErrRejected)
	renewed := simulated(FetchCosts, ProviderOriginal)
	renewed.Evidence.CheckedAt, renewed.Evidence.ValidUntil = start.Add(90*day), start.Add(180*day)
	if revision, err := b.r.Declare(renewed); err != nil || revision != 2 {
		t.Errorf("a renewal: %d %v", revision, err)
	}
	b.no("a resumption after a renewal, like after a re-declaration", b.r.Resume("w1", "s2", 1), ErrRejected)
	b.no("a completion after a renewal, like after a re-declaration", second(b.r.Complete("w1", "s1")), ErrRejected)
	b.ok("a new start under the renewal", b.r.Start(synthetic("s4", "w1")))
	b.ok("its completion", b.complete("w1", "s4"))
	effective, err := b.r.Effective(synthetic("s4", "w1").Subject)
	if err != nil || effective.Collection == nil || effective.Collection.Spec.ID != "s4" || effective.Mode != ModeSynthetic || effective.Countable {
		t.Errorf("a completed synthetic collection is never countable: %+v %v", effective, err)
	}
	if b.view("s4").Mode != ModeSynthetic {
		t.Errorf("the mode of a synthetic collection is not shown")
	}
}

func TestModesNeverCross(t *testing.T) {
	b := openWith(t, Config{Simulators: map[string]string{"synthetic-cloud": fixtureDigest}, AllowVerified: true, Validity: 90 * day})
	b.ok("simulated", second(b.r.Declare(simulated(FetchCosts, ProviderOriginal))))
	b.ok("verified", second(b.r.Declare(verified(FetchCosts, ProviderOriginal))))
	other := synthetic("x", "w2")
	other.Subject.ScopeID = "elsewhere"
	b.ok("a collection so that the second workspace exists", b.r.Start(other))
	for _, workspace := range []string{"w1", "w2"} {
		asProvider := synthetic("p-"+workspace, workspace)
		asProvider.Mode = ModeProvider
		b.no("a provider-mode collection under a simulated capability in "+workspace, b.r.Start(asProvider), ErrRejected)
		asSynthetic := files("q-"+workspace, 1)
		asSynthetic.Subject.WorkspaceID, asSynthetic.Mode = workspace, ModeSynthetic
		b.no("a synthetic collection under a verified capability in "+workspace, b.r.Start(asSynthetic), ErrRejected)
		b.no("an unknown mode in "+workspace, b.r.Start(func() Spec { s := synthetic("m-"+workspace, workspace); s.Mode = "sandbox"; return s }()), ErrInvalid)
	}
	b.ok("a synthetic collection", b.r.Start(synthetic("s1", "w1")))
	b.ok("a provider collection", b.r.Start(files("p1", 1)))
	sameConnection := synthetic("s2", "w1")
	sameConnection.Subject.ConnectionID = "conn-1"
	b.no("a synthetic collection on a provider connection", b.r.Start(sameConnection), ErrConflict)
	sameConnection = files("p2", 1)
	sameConnection.Subject.ConnectionID = "conn-sim"
	b.no("a provider collection on a synthetic connection", b.r.Start(sameConnection), ErrConflict)
	sameProvider := verified(FetchCosts, ProviderOriginal)
	sameProvider.Provider = "synthetic-cloud"
	b.ok("a verified capability of the simulator's provider", second(b.r.Declare(sameProvider)))
	sameConnection = synthetic("p3", "w1")
	sameConnection.Version, sameConnection.Mode = "v1", ModeProvider
	b.no("the same provider in provider mode on a synthetic connection", b.r.Start(sameConnection), ErrConflict)
	b.ok("the synthetic collection completes", b.complete("w1", "s1"))
	b.ok("the provider collection completes", b.complete("w1", "p1"))
	real, _ := b.r.Effective(files("p1", 1).Subject)
	fake, _ := b.r.Effective(synthetic("s1", "w1").Subject)
	if !real.Countable || real.Mode != ModeProvider || fake.Countable || fake.Mode != ModeSynthetic {
		t.Errorf("countable: provider %+v synthetic %+v", real, fake)
	}
}

func TestCompletionDoesNotLeakAcrossWorkspaces(t *testing.T) {
	b := openWith(t, simulating)
	b.ok("simulated", second(b.r.Declare(simulated(FetchCosts, ProviderOriginal))))
	for _, id := range []string{"a", "b"} {
		spec := synthetic(id, "w1")
		spec.Subject.ScopeID = "scope-" + id
		b.ok("start "+id, b.r.Start(spec))
		b.ok("complete "+id, b.complete("w1", id))
	}
	theirs := synthetic("a", "w2")
	b.ok("their start", b.r.Start(theirs))
	b.ok("their completion", b.complete("w2", "a"))
	ours, _ := b.r.Collection("w1", "b")
	mine, _ := b.r.Collection("w2", "a")
	if ours.Completion != 2 || mine.Completion != 1 {
		t.Errorf("completions: ours %d theirs %d", ours.Completion, mine.Completion)
	}
}

func TestNothingIsAllowedWithoutVerification(t *testing.T) {
	random := rand.New(rand.NewSource(185))
	b := openWith(t, simulating)
	providers := []string{"aws", "synthetic-cloud"}
	states := []Support{Verified, Simulated, Limited, Unsupported}
	for step := 0; step < 2000; step++ {
		stated := simulated([]Operation{FetchCosts, FetchInvoices}[random.Intn(2)], []Kind{ProviderOriginal, ProForma}[random.Intn(2)])
		stated.Provider, stated.State = providers[random.Intn(2)], states[random.Intn(4)]
		stated.Evidence.CheckedAt, stated.Evidence.ValidUntil = b.now.Add(-time.Hour), b.now.Add(30*day)
		switch stated.State {
		case Verified, Limited:
			checked, until := stated.Evidence.CheckedAt, stated.Evidence.ValidUntil
			stated.Evidence = sandbox("e")
			stated.Evidence.CheckedAt, stated.Evidence.ValidUntil = checked, until
			if stated.State == Limited {
				stated.Reason = "partial"
			}
		case Unsupported:
			stated.Reason, stated.Evidence = "no-api", Evidence{}
		}
		if random.Intn(3) == 0 {
			stated.Evidence.ValidUntil = b.now.Add(time.Duration(1+random.Intn(48)) * time.Hour)
		}
		_, err := b.r.Declare(stated)
		if stated.State == Verified {
			refused(t, "a verified declaration", err, ReasonVerificationDisabled)
		}
		spec := synthetic(fmt.Sprintf("c%d", step), "w1")
		spec.Provider, spec.Version, spec.Subject.Operation, spec.Subject.Kind = stated.Provider, stated.Version, stated.Operation, stated.Kind
		spec.Subject.ConnectionID, spec.Mode = "conn-"+stated.Provider, ModeProvider
		b.no("a provider-mode start", b.r.Start(spec), ErrRejected)
		for _, provider := range providers {
			for _, operation := range []Operation{FetchCosts, FetchInvoices} {
				for _, kind := range []Kind{ProviderOriginal, ProForma} {
					if answer, _ := b.r.Permit(provider, "sourcesim-v1", operation, kind, usEast); answer.Answer == Allowed {
						t.Fatalf("step %d: %s %s %s answered allowed", step, provider, operation, kind)
					}
				}
			}
		}
		b.pass(time.Duration(random.Intn(6)) * time.Hour)
	}
}

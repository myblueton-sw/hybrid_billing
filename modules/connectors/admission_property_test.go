package connectors

import (
	"fmt"
	"math/rand"
	"testing"
	"time"
)

type admissionCapability struct {
	stated   Capability
	revision uint64
}

type admissionCollection struct {
	spec       Spec
	provider   string
	mode       Mode
	capability uint64
	evidence   string
	state      State
	losses     uint64
	resumed    uint64
}

type admissionModel struct {
	config       Config
	now          time.Time
	capabilities map[capKey]*admissionCapability
	collections  map[string]*admissionCollection
}

func (m *admissionModel) answer(key capKey) Permission {
	held := m.capabilities[key]
	if held == nil {
		return Permission{Answer: Unknown}
	}
	answer := Unknown
	switch held.stated.State {
	case Verified:
		if m.config.AllowVerified {
			answer = Allowed
		}
	case Simulated:
		answer = AnswerSimulated
	case Limited:
		answer = AnswerLimited
	case Unsupported:
		answer = AnswerUnsupported
	}
	if held.stated.State != Unsupported && !m.now.Before(held.stated.Evidence.ValidUntil) {
		answer = Expired
	}
	return Permission{Answer: answer, Reason: held.stated.Reason, Revision: held.revision}
}

func (m *admissionModel) admits(c *admissionCollection) bool {
	answer := m.answer(keyOf(Capability{Provider: c.provider, Version: c.spec.Version, Operation: c.spec.Operation, Kind: c.spec.Kind, Condition: usEast}))
	allowed := answer.Answer == Allowed && answer.Revision == c.capability && c.mode == ModeProvider
	simulated := answer.Answer == AnswerSimulated && answer.Revision == c.capability && c.mode == ModeSynthetic && m.config.Simulators[c.provider] == c.evidence && c.evidence != ""
	return allowed || simulated
}

func (m *admissionModel) declare(stated Capability) bool {
	evidence := stated.Evidence
	switch {
	case stated.State == Verified && !m.config.AllowVerified:
		return false
	case stated.State == Unsupported:
	case stated.State == Simulated && (m.config.Simulators[stated.Provider] == "" || evidence.Reference != m.config.Simulators[stated.Provider]):
		return false
	case (stated.State == Simulated) != (evidence.Verifier == SimulatorVerifier):
		return false
	case evidence.CheckedAt.After(m.now) || !evidence.ValidUntil.After(m.now) || evidence.ValidUntil.Sub(evidence.CheckedAt) > m.config.Validity:
		return false
	}
	key := keyOf(stated)
	held := m.capabilities[key]
	switch {
	case held == nil:
		m.capabilities[key] = &admissionCapability{stated: stated, revision: 1}
	case held.stated != stated:
		held.stated = stated
		held.revision++
	}
	return true
}

func randomCapability(random *rand.Rand, now time.Time) Capability {
	stated := Capability{Provider: []string{"aws", "synthetic-cloud"}[random.Intn(2)], Version: "v1", Operation: []Operation{FetchCosts, FetchInvoices}[random.Intn(2)],
		Kind: []Kind{ProviderOriginal, ProForma}[random.Intn(2)], Condition: usEast, State: []Support{Verified, Simulated, Simulated, Limited, Unsupported}[random.Intn(5)]}
	checked := now.Add(-time.Duration(random.Intn(72)) * time.Hour)
	if random.Intn(15) == 0 {
		checked = now.Add(time.Hour)
	}
	stated.Evidence = Evidence{Level: LevelSandbox, Reference: fmt.Sprintf("diag-%d", random.Intn(2)), Verifier: "operator-1", ProductVersion: "v1", CheckedAt: checked,
		ValidUntil: checked.Add(time.Duration(1+random.Intn(100)) * day)}
	switch stated.State {
	case Simulated:
		stated.Evidence.Level, stated.Evidence.Reference, stated.Evidence.Verifier = LevelSimulated, fixtureDigest, SimulatorVerifier
		if random.Intn(6) == 0 {
			stated.Evidence.Reference = otherDigest
		}
	case Limited:
		stated.Reason = "partial"
	case Unsupported:
		stated.Reason, stated.Evidence = "no-api", Evidence{}
	}
	if stated.State != Unsupported && random.Intn(8) == 0 {
		stated.Evidence.Verifier = map[bool]string{true: "operator-1", false: SimulatorVerifier}[stated.State == Simulated]
	}
	return stated
}

func TestTheAdmissionRuleHoldsInStartResumeAndComplete(t *testing.T) {
	random := rand.New(rand.NewSource(1851))
	limits := Limits{Capabilities: 16, Collections: 4000, Parts: 2, Pages: 2, MaxBytes: 1 << 40, MaxRows: 1 << 30, MaxWait: time.Hour}
	reached := map[string]int{}
	for round := 0; round < 60; round++ {
		config := configured(t, Config{AllowVerified: round%3 == 0, Validity: 90 * day, SubjectKey: KeySource, ValidateAttempts: 3})
		now := start
		registry, err := NewRegistry(limits, func() time.Time { return now }, config)
		if err != nil {
			t.Fatal(err)
		}
		bench{t: t, r: registry, now: &now}.bindAll()
		m := &admissionModel{config: config, now: now, capabilities: map[capKey]*admissionCapability{}, collections: map[string]*admissionCollection{}}
		ids := []string{}
		for step := 0; step < 300; step++ {
			var err error
			accepted, kind := false, ""
			switch choice := random.Intn(20); {
			case choice < 5:
				kind = "declare"
				stated := randomCapability(random, now)
				_, err = registry.Declare(stated)
				accepted = m.declare(stated)
			case choice < 10:
				stated := randomCapability(random, now)
				mode := []Mode{ModeProvider, ModeSynthetic}[random.Intn(2)]
				kind = "start " + string(mode)
				id := fmt.Sprintf("c%d", len(ids))
				spec := files(id, 1)
				spec.Operation, spec.Kind, spec.Version = stated.Operation, stated.Kind, stated.Version
				stated.Provider = "aws"
				if mode == ModeSynthetic {
					spec.Connection, spec.Kind, stated.Provider, stated.Kind = "conn-sim", ProviderOriginal, "synthetic-cloud", ProviderOriginal
				}
				made := &admissionCollection{spec: spec, provider: stated.Provider, mode: mode, state: Collecting}
				key := keyOf(stated)
				made.capability = m.answer(key).Revision
				if held := m.capabilities[key]; held != nil {
					made.evidence = held.stated.Evidence.Reference
				}
				err = registry.Start(spec)
				accepted = m.admits(made)
				if accepted {
					m.collections[id] = made
					ids = append(ids, id)
					registry.DeclareManifest("w1", id, SourceListed, parts(1))
					registry.ReceivePart("w1", id, parts(1)[0])
				}
			case choice < 13 && len(ids) > 0:
				held := m.collections[ids[random.Intn(len(ids))]]
				kind = "complete " + string(held.mode)
				_, err = registry.Complete("w1", held.spec.ID)
				switch held.state {
				case Completed:
					accepted = true
				case Collecting:
					accepted = m.admits(held)
				}
				if accepted {
					held.state = Completed
				}
			case choice < 15 && len(ids) > 0:
				held := m.collections[ids[random.Intn(len(ids))]]
				kind = "lost"
				err = registry.AccessLost("w1", held.spec.ID, held.losses+1, PermissionWithdrawn)
				accepted = held.state == Collecting
				if accepted {
					held.state, held.losses = Interrupted, held.losses+1
				}
			case choice < 18 && len(ids) > 0:
				held := m.collections[ids[random.Intn(len(ids))]]
				kind = "resume " + string(held.mode)
				if held.losses == 0 {
					continue
				}
				err = registry.Resume("w1", held.spec.ID, held.losses)
				accepted = held.losses <= held.resumed || (held.state == Interrupted && m.admits(held))
				if accepted && held.losses > held.resumed {
					held.state, held.resumed = Collecting, held.losses
				}
			default:
				kind = "pass"
				now = now.Add(time.Duration(random.Intn(240)) * time.Hour)
				m.now = now
				_, err = registry.Permit("aws", "v1", FetchCosts, ProviderOriginal, usEast)
				accepted = true
			}
			if kind == "" {
				continue
			}
			if (err == nil) != accepted {
				t.Fatalf("round %d step %d: %s ended with %v; the rule says accepted=%v", round, step, kind, err, accepted)
			}
			reached[fmt.Sprintf("%s %v", kind, accepted)]++
			for _, provider := range []string{"aws", "synthetic-cloud"} {
				for _, operation := range []Operation{FetchCosts, FetchInvoices} {
					for _, kind := range []Kind{ProviderOriginal, ProForma} {
						got, _ := registry.Permit(provider, "v1", operation, kind, usEast)
						want := m.answer(capKey{provider, "v1", operation, kind, usEast})
						if got.Answer != want.Answer || got.Revision != want.Revision {
							t.Fatalf("round %d step %d: %s %s %s answered %+v; the model says %+v", round, step, provider, operation, kind, got, want)
						}
						if got.Answer == Allowed && !config.AllowVerified {
							t.Fatalf("round %d step %d: allowed without verification", round, step)
						}
					}
				}
			}
			for _, id := range ids {
				view, _ := registry.Collection("w1", id)
				held := m.collections[id]
				if view.State != held.state || view.Mode != held.mode {
					t.Fatalf("round %d step %d: %s is %s/%s; the model says %s/%s", round, step, id, view.State, view.Mode, held.state, held.mode)
				}
				if view.Mode == ModeProvider && !config.AllowVerified {
					t.Fatalf("round %d step %d: a provider-mode collection exists without verification", round, step)
				}
				if effective, err := registry.Effective(view.Subject); err == nil && effective.Countable {
					reached["countable"]++
					counted := effective.Collection
					if effective.Mode != ModeProvider || !config.AllowVerified || effective.Present.Answer != Allowed || effective.Present.Revision != counted.Capability ||
						!m.admits(m.collections[counted.Spec.ID]) && m.collections[counted.Spec.ID].state != Completed {
						t.Fatalf("round %d step %d: %+v counts outside the B1 predicate", round, step, effective)
					}
				}
				if effective, err := registry.Effective(view.Subject); err == nil && effective.Countable && effective.Mode == ModeSynthetic {
					t.Fatalf("round %d step %d: a synthetic subject counts", round, step)
				}
			}
		}
	}
	for _, name := range []string{"declare true", "declare false", "start synthetic true", "start synthetic false", "start provider true", "start provider false",
		"complete synthetic true", "complete synthetic false", "complete provider true", "complete provider false", "resume synthetic true", "resume synthetic false",
		"resume provider true", "resume provider false", "countable"} {
		if reached[name] < 10 {
			t.Errorf("%s was reached %d times", name, reached[name])
		}
	}
	t.Logf("%v", reached)
}

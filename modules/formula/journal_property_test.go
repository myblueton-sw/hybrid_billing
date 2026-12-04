package formula

import (
	"errors"
	"math/rand"
	"testing"
	"time"
)

func TestEveryPrefixOfAJournalRestoresTheStateAtThatPoint(t *testing.T) {
	random := rand.New(rand.NewSource(2079))
	met := map[string]int{}
	for round := 0; round < 250; round++ {
		r, clock, recorder := journaled(t, journalLimits())
		run := drive(t, random, r, clock, recorder, 60)
		ops := recorder.ops(t)
		for index, end := range run.batches {
			again, err := restored(t, journalLimits(), ops[:end])
			if err != nil {
				t.Fatalf("round %d: the prefix of %d records: %v", round, end, err)
			}
			if snapshot(t, again) != run.snapshots[index] {
				t.Fatalf("round %d: the prefix of %d records restores another state\n%s\n%s", round, end, snapshot(t, again), run.snapshots[index])
			}
			met["prefixes"]++
			if index > 0 && end-run.batches[index-1] > 1 {
				if _, err := restored(t, journalLimits(), ops[:end-1]); !errors.Is(err, ErrJournal) {
					t.Fatalf("round %d: an impact without its last part restores: %v", round, err)
				}
				met["cut impacts"]++
			}
		}
		for operation, count := range run.met {
			met[operation] += count
		}
	}
	t.Logf("met %v", met)
	for _, name := range []string{"draft", "check", "impact", "approval", "reset", "activate", "withdraw", "impact in parts", "cut impacts"} {
		if met[name] < 40 {
			t.Fatalf("met %v", met)
		}
	}
}

type forgery struct {
	name  string
	fits  func(ops []Op, index int) bool
	apply func(ops []Op, index int) []Op
}

func forgeries() []forgery {
	kindIs := func(kinds ...string) func([]Op, int) bool {
		return func(ops []Op, index int) bool {
			for _, wanted := range kinds {
				if ops[index].Kind == wanted {
					return true
				}
			}
			return false
		}
	}
	return []forgery{
		{"a changed content digest", kindIs(OpDraft), func(ops []Op, index int) []Op { ops[index].Digest = digestA; return ops }},
		{"a changed print", kindIs(OpDraft), func(ops []Op, index int) []Op {
			ops[index].Print = Print(plain("9"))
			return ops
		}},
		{"recorded limits that are not valid", kindIs(OpCheck), func(ops []Op, index int) []Op {
			limits := *ops[index].Limits
			limits.Depth = 0
			ops[index].Limits = &limits
			return ops
		}},
		{"a changed check outcome", kindIs(OpCheck), func(ops []Op, index int) []Op {
			outcome := *ops[index].Check
			outcome.State = map[string]string{StateChecked: StateCheckFailed, StateCheckFailed: StateChecked}[outcome.State]
			ops[index].Check = &outcome
			return ops
		}},
		{"changed check findings", kindIs(OpCheck), func(ops []Op, index int) []Op {
			outcome := *ops[index].Check
			outcome.Findings++
			outcome.FindingsDigest = digestA
			ops[index].Check = &outcome
			return ops
		}},
		{"a changed subject", kindIs(OpImpact), func(ops []Op, index int) []Op {
			header := *ops[index].Impact
			header.Subject = digestA
			ops[index].Impact = &header
			return ops
		}},
		{"a changed delta", kindIs(OpImpactPart), func(ops []Op, index int) []Op {
			part := *ops[index].Part
			part.Differences = append([]DifferenceRecord{}, part.Differences...)
			part.Differences[0].Baseline = "11"
			ops[index].Part = &part
			return ops
		}},
		{"a missing part", kindIs(OpImpactPart), func(ops []Op, index int) []Op { return append(ops[:index:index], ops[index+1:]...) }},
		{"reordered parts", func(ops []Op, index int) bool {
			return ops[index].Kind == OpImpactPart && index+1 < len(ops) && ops[index+1].Kind == OpImpactPart
		}, func(ops []Op, index int) []Op {
			ops[index], ops[index+1] = ops[index+1], ops[index]
			return ops
		}},
		{"a part of another revision", kindIs(OpImpactPart), func(ops []Op, index int) []Op { ops[index].Revision++; return ops }},
		{"a part count too large", kindIs(OpImpact), func(ops []Op, index int) []Op {
			header := *ops[index].Impact
			header.Parts = 1 + maxSubjects/PartSize
			ops[index].Impact = &header
			return ops
		}},
		{"activation by the author", kindIs(OpActivate), func(ops []Op, index int) []Op {
			for _, earlier := range ops[:index] {
				if earlier.Kind == OpDraft && earlier.Workspace == ops[index].Workspace && earlier.Set == ops[index].Set && earlier.Revision == ops[index].Revision {
					ops[index].Actor = earlier.Actor
				}
			}
			return ops
		}},
		{"an approval by the requester", kindIs(OpApproval), func(ops []Op, index int) []Op {
			approval := *ops[index].Approval
			approval.Approvers = []string{"requester"}
			ops[index].Approval = &approval
			return ops
		}},
		{"another check actor", kindIs(OpCheck), func(ops []Op, index int) []Op { ops[index].Actor = "w s"; return ops }},
		{"another workspace", func(ops []Op, index int) bool { return ops[index].Sequence > 1 && ops[index].Kind != OpImpactPart }, func(ops []Op, index int) []Op {
			ops[index].Workspace = "ws3"
			return ops
		}},
		{"another sequence", func(ops []Op, index int) bool { return ops[index].Kind != OpImpactPart }, func(ops []Op, index int) []Op {
			ops[index].Sequence++
			return ops
		}},
		{"time going backwards", func(ops []Op, index int) bool { return index > 0 && ops[index].Kind != OpImpactPart }, func(ops []Op, index int) []Op {
			ops[index].At = ops[index-1].At.Add(-time.Second)
			return ops
		}},
		{"a time in another zone", func(ops []Op, index int) bool { return ops[index].Kind != OpImpactPart }, func(ops []Op, index int) []Op {
			ops[index].At = ops[index].At.In(time.FixedZone("KST", 9*3600))
			return ops
		}},
		{"a repeated record", func(ops []Op, index int) bool { return ops[index].Kind != OpImpact && ops[index].Kind != OpImpactPart }, func(ops []Op, index int) []Op {
			return append(ops[:index+1:index+1], ops[index:]...)
		}},
		{"another format", func([]Op, int) bool { return true }, func(ops []Op, index int) []Op { ops[index].Format = "formula_op_v0"; return ops }},
		{"an unknown kind", func(ops []Op, index int) bool { return ops[index].Kind != OpImpactPart }, func(ops []Op, index int) []Op {
			ops[index].Kind = "approve"
			return ops
		}},
		{"another effective date", kindIs(OpActivate), func(ops []Op, index int) []Op { ops[index].Effective = "2026-11-12"; return ops }},
		{"a withdrawal marked the other way", kindIs(OpWithdraw), func(ops []Op, index int) []Op { ops[index].WasActive = !ops[index].WasActive; return ops }},
	}
}

func TestForgedOrCorruptedRecordsAreRefused(t *testing.T) {
	random := rand.New(rand.NewSource(2080))
	met := map[string]int{}
	for round := 0; round < 100; round++ {
		r, clock, recorder := journaled(t, journalLimits())
		drive(t, random, r, clock, recorder, 60)
		original := recorder.ops(t)
		if _, err := restored(t, journalLimits(), original); err != nil {
			t.Fatalf("round %d: the journal itself: %v", round, err)
		}
		for _, forged := range forgeries() {
			candidates := []int{}
			for index := range original {
				if forged.fits(original, index) {
					candidates = append(candidates, index)
				}
			}
			if len(candidates) == 0 {
				continue
			}
			index := candidates[random.Intn(len(candidates))]
			ops := forged.apply(append([]Op{}, original...), index)
			again, err := restored(t, journalLimits(), ops)
			if !errors.Is(err, ErrJournal) || !again.Failed() {
				t.Fatalf("round %d: %s at record %d restores: %v", round, forged.name, index+1, err)
			}
			if _, err := again.Draft("ws", "late", 1, "author", plain("2")); !errors.Is(err, ErrJournal) {
				t.Fatalf("round %d: a write after a failed restore: %v", round, err)
			}
			met[forged.name]++
		}
	}
	t.Logf("met %v", met)
	for _, forged := range forgeries() {
		if met[forged.name] < 20 {
			t.Fatalf("met %v", met)
		}
	}
}

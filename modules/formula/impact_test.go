package formula

import (
	"fmt"
	"math/big"
	"math/rand"
	"strings"
	"testing"
	"time"
)

func TestAnImpactIsJudgedBeforeItIsRecorded(t *testing.T) {
	r, _ := open(t)
	checked(t, r, 1, "2")
	changed := func(i *Impact) *Difference { return &i.Differences[0] }
	without := func(i *Impact) *Difference { return &i.Differences[len(i.Differences)-1] }
	cases := map[string]func(*Impact){
		"manifest":                  func(i *Impact) { i.Manifest = "" },
		"manifest digest":           func(i *Impact) { i.ManifestDigest = strings.ToUpper(digestA) },
		"epoch":                     func(i *Impact) { i.Epoch = -1 },
		"coverage":                  func(i *Impact) { i.Coverage = "all" },
		"evaluated":                 func(i *Impact) { i.Evaluated = maxCount + 1 },
		"changed above evaluated":   func(i *Impact) { i.Evaluated = 4 },
		"result digest":             func(i *Impact) { i.ResultDigest = "" },
		"result digest short":       func(i *Impact) { i.ResultDigest = digestB[1:] },
		"currency":                  func(i *Impact) { i.Currency = "usd" },
		"currency empty":            func(i *Impact) { i.Currency = "" },
		"requester":                 func(i *Impact) { i.Requester = "a b" },
		"absolute empty":            func(i *Impact) { i.Absolute = "" },
		"absolute another sum":      func(i *Impact) { i.Absolute = "11" },
		"absolute unreadable":       func(i *Impact) { i.Absolute = "1e1" },
		"absolute signed":           func(i *Impact) { i.Absolute = "-10" },
		"a changed count":           func(i *Impact) { i.Changed = 3 },
		"a without count":           func(i *Impact) { i.WithoutValue = 0 },
		"a failed count":            func(i *Impact) { i.Failed = 2 },
		"counts above evaluated":    func(i *Impact) { i.Evaluated = 5 },
		"a subject":                 func(i *Impact) { changed(i).Subject = "" },
		"a subject twice":           func(i *Impact) { i.Differences[1].Subject = i.Differences[0].Subject },
		"a subject digest":          func(i *Impact) { changed(i).SubjectDigest = "abc" },
		"a state":                   func(i *Impact) { changed(i).State = "unchanged" },
		"a baseline":                func(i *Impact) { changed(i).Baseline = "" },
		"a baseline beyond":         func(i *Impact) { changed(i).Baseline = "1.0000001" },
		"a new amount":              func(i *Impact) { changed(i).New = "" },
		"a delta":                   func(i *Impact) { changed(i).Delta = "" },
		"a delta that does not add": func(i *Impact) { changed(i).Delta = "2" },
		"a zero delta":              func(i *Impact) { changed(i).New, changed(i).Delta, i.Absolute = "10", "0", "9" },
		"an unknown state that adds up": func(i *Impact) {
			changed(i).State, changed(i).New, changed(i).Delta, i.Changed, i.Absolute = "unchanged", "", "", 3, "9"
		},
		"a baseline without value":   func(i *Impact) { without(i).Baseline = "" },
		"a baseline of a failure":    func(i *Impact) { i.Differences[5].Baseline = "x" },
		"a new amount without value": func(i *Impact) { without(i).New = "10" },
		"a delta without value":      func(i *Impact) { without(i).Delta = "0" },
		"a without state as changed": func(i *Impact) { without(i).State = DifferenceChanged },
		"a failed state as without":  func(i *Impact) { i.Differences[5].State = DifferenceWithout },
	}
	for name, change := range cases {
		impact := counted(0, 4, 1, 1)
		change(&impact)
		if _, err := r.RecordImpact("ws", "set", 1, "worker", impact); kind(err) != "invalid" {
			t.Errorf("%s: %v", name, err)
		}
	}
	if _, err := r.RecordImpact("ws", "set", 1, "worker", counted(0, 4, 1, 1)); err != nil {
		t.Fatalf("the base impact: %v", err)
	}
	for name, request := range map[string][4]string{
		"workspace": {"w s", "set", "worker", "invalid"}, "set": {"ws", "", "worker", "invalid"}, "actor": {"ws", "set", "", "invalid"},
		"unknown set": {"ws", "none", "worker", "not_found"}, "another workspace": {"other", "set", "worker", "not_found"},
	} {
		if _, err := r.RecordImpact(request[0], request[1], 1, request[2], full(0)); kind(err) != request[3] {
			t.Errorf("%s: %v", name, err)
		}
	}
	if _, err := r.RecordImpact("ws", "none", 1, "worker", Impact{}); kind(err) != "invalid" {
		t.Fatalf("form before the lookup: %v", err)
	}
}

func TestTheDifferencesAreBoundedBeforeTheyAreRead(t *testing.T) {
	r, _ := open(t)
	checked(t, r, 1, "2")
	at := counted(0, 10, 0, 0)
	if _, err := r.RecordImpact("ws", "set", 1, "worker", at); err != nil {
		t.Fatalf("at the limit: %v", err)
	}
	beyond := counted(0, 11, 0, 0)
	if _, err := r.RecordImpact("ws", "set", 1, "worker", beyond); kind(err) != "limit" {
		t.Fatalf("beyond the limit: %v", err)
	}
	beyond.Differences[3].Delta = "nonsense"
	if _, err := r.RecordImpact("ws", "set", 1, "worker", beyond); kind(err) != "limit" {
		t.Fatalf("beyond the limit with a malformed entry: %v", err)
	}
	beyond.Manifest = ""
	if _, err := r.RecordImpact("ws", "set", 1, "worker", beyond); kind(err) != "invalid" {
		t.Fatalf("a malformed header before the limit: %v", err)
	}
}

func recordedLimits() string {
	return printed("formula_recorded_limits_v1", "synthetic", "7", "6", "6", "15", "4", "30", "4", "1000")
}

func TestAnImpactIsRecordedWithItsActorAndSubject(t *testing.T) {
	clock := &testClock{now: start}
	limits := registryLimits()
	limits.History = 3
	r, err := NewRegistry(testProfile(t), limits, clock.read)
	if err != nil {
		t.Fatal(err)
	}
	checked(t, r, 1, "2")
	impact := counted(0, 2, 1, 0)
	impact.Differences[0].New, impact.Differences[0].Delta = "7.5", "-2.5"
	impact.Absolute = "4.5"
	clock.add(time.Minute)
	view, err := r.RecordImpact("ws", "set", 1, "worker", impact)
	if err != nil || view.State != "impact_recorded" || view.Impact.RecordedBy != "worker" || !view.Impact.At.Equal(start.Add(time.Minute)) ||
		!sameImpact(view.Impact.Impact, impact) || view.Limits != testLimits() || view.ProfileID != "synthetic" || view.ProfileRevision != "7" {
		t.Fatalf("%v %+v", err, view)
	}
	want := printed("formula_approval_subject_v2", "ws", "set", "1", view.Digest, "m-1", digestA, "0", "full", "10", "2", "1", "0",
		digestB, "USD", "4.5", "requester", recordedLimits(), "3",
		"c-1", digestA, "changed", "10", "7.5", "-2.5",
		"c-2", digestA, "changed", "10", "12", "2",
		"w-1", digestA, "without_value", "10", "", "")
	if view.Impact.Subject != want {
		t.Fatalf("subject %s", view.Impact.Subject)
	}
	legacy := printed("formula_approval_subject_v1", "ws", "set", "1", view.Digest, "m-1", digestA, "0", "full", "10", "2", "1", "0")
	if legacy == want {
		t.Fatal("a v1 subject matches")
	}
	view.Impact.Impact.Differences[0].Delta = "changed"
	impact.Differences[1].Delta = "changed"
	if now, _ := r.Revision("ws", "set", 1); now.Impact.Impact.Differences[0].Delta != "-2.5" || now.Impact.Impact.Differences[1].Delta != "2" {
		t.Fatal("the registry shares its differences")
	}
	before, _ := r.Active("ws", "set")
	impact.Differences[1].Delta = "2"
	if again, err := r.RecordImpact("ws", "set", 1, "worker", impact); err != nil || !again.Impact.At.Equal(start.Add(time.Minute)) {
		t.Fatalf("an identical repeat: %v", err)
	}
	if _, err := r.RecordImpact("ws", "set", 1, "another", impact); kind(err) != "conflict" {
		t.Fatalf("the same impact from another actor: %v", err)
	}
	if after, _ := r.Active("ws", "set"); after.Sequence != before.Sequence {
		t.Fatal("a repeat wrote")
	}
	other := impact
	other.Requester = "someone"
	if moved, err := r.RecordImpact("ws", "set", 1, "worker", other); err != nil || len(moved.History) != 1 || moved.Impact.Impact.Requester != "someone" {
		t.Fatalf("another requester is another impact: %v", err)
	}
	renamed := copyImpact(other)
	renamed.Differences[2].Subject = "w-9"
	if moved, err := r.RecordImpact("ws", "set", 1, "worker", renamed); err != nil || len(moved.History) != 2 || moved.Impact.Impact.Differences[2].Subject != "w-9" {
		t.Fatalf("another entry is another impact: %v", err)
	}
	replaced, err := r.RecordImpact("ws", "set", 1, "worker", full(0))
	if err != nil || len(replaced.History) != 3 || replaced.History[0].Impact.Differences != nil || replaced.History[0].Impact.Changed != 2 ||
		replaced.History[0].Subject != want || replaced.History[0].RecordedBy != "worker" || len(replaced.Impact.Impact.Differences) != 4 {
		t.Fatalf("a replaced impact keeps its counts and subject only: %v %+v", err, replaced)
	}
}

func TestTheSubjectFollowsEveryRecordedField(t *testing.T) {
	limits := recordedLimits()
	base := subjectDigest("ws", "set", 1, digestA, limits, full(0))
	changes := map[string]func(*Impact){
		"result digest":       func(i *Impact) { i.ResultDigest = digestA },
		"currency":            func(i *Impact) { i.Currency = "KRW" },
		"absolute":            func(i *Impact) { i.Absolute = "10.0" },
		"requester":           func(i *Impact) { i.Requester = "other" },
		"a subject":           func(i *Impact) { i.Differences[0].Subject = "x" },
		"a subject digest":    func(i *Impact) { i.Differences[0].SubjectDigest = digestB },
		"a state":             func(i *Impact) { i.Differences[0].State = DifferenceFailed },
		"a baseline":          func(i *Impact) { i.Differences[0].Baseline = "10.0" },
		"a new amount":        func(i *Impact) { i.Differences[0].New = "11.0" },
		"a delta":             func(i *Impact) { i.Differences[0].Delta = "1.0" },
		"the order":           func(i *Impact) { i.Differences[0], i.Differences[1] = i.Differences[1], i.Differences[0] },
		"one difference less": func(i *Impact) { i.Differences = i.Differences[:3] },
	}
	seen := map[string]string{base: "the base"}
	for name, change := range changes {
		impact := full(0)
		change(&impact)
		got := subjectDigest("ws", "set", 1, digestA, limits, impact)
		if earlier, ok := seen[got]; ok {
			t.Errorf("%s has the subject of %s", name, earlier)
		}
		seen[got] = name
	}
	for name, other := range map[string]Limits{
		"rows": {Variables: 6, Formulas: 6, Nodes: 15, Depth: 4, Digits: 30, Rows: 5, Work: 1000},
		"work": {Variables: 6, Formulas: 6, Nodes: 15, Depth: 4, Digits: 30, Rows: 4, Work: 1001},
	} {
		if subjectDigest("ws", "set", 1, digestA, limitsDigest("synthetic", "7", other), full(0)) == base {
			t.Errorf("%s leaves the subject", name)
		}
	}
	if subjectDigest("ws", "set", 1, digestA, limitsDigest("other", "7", testLimits()), full(0)) == base ||
		subjectDigest("ws", "set", 1, digestA, limitsDigest("synthetic", "8", testLimits()), full(0)) == base {
		t.Fatal("the profile leaves the subject")
	}
	if limitsDigest("synthetic", "7", testLimits()) != limits {
		t.Fatal("the recorded limits are not printed by hand")
	}
}

func TestARecordedLimitStaysWithTheRevision(t *testing.T) {
	r, _ := open(t)
	checked(t, r, 1, "2")
	view, _ := r.Revision("ws", "set", 1)
	drafted(t, r, 2, "3")
	draft, _ := r.Revision("ws", "set", 2)
	if view.Limits != testLimits() || draft.Limits != (Limits{}) || draft.ProfileID != "" {
		t.Fatalf("%+v %+v", view.Limits, draft)
	}
	r.limits.Rows, r.limits.Work = 2, 500
	checked(t, r, 3, "4")
	later, _ := r.Revision("ws", "set", 3)
	if later.Limits.Rows != 2 || later.Limits.Work != 500 {
		t.Fatalf("%+v", later.Limits)
	}
	if again, _ := r.RunCheck("ws", "set", 1, "checker"); again.Limits != testLimits() {
		t.Fatalf("a repeated check moved the limits: %+v", again.Limits)
	}
	first, _ := r.RecordImpact("ws", "set", 1, "worker", full(0))
	third, _ := r.RecordImpact("ws", "set", 3, "worker", full(0))
	if first.Impact.Subject != subjectDigest("ws", "set", 1, first.Digest, recordedLimits(), full(0)) ||
		third.Impact.Subject == subjectDigest("ws", "set", 3, third.Digest, recordedLimits(), full(0)) {
		t.Fatal("the subject does not carry the limits each revision was checked under")
	}
}

func TestADraftWhosePrintIsTooLongIsRefused(t *testing.T) {
	clock := &testClock{now: start}
	limits := registryLimits()
	limits.TextBytes = MinTextBytes
	r, err := NewRegistry(testProfile(t), limits, clock.read)
	if err != nil {
		t.Fatal(err)
	}
	sized := func(size int) Set {
		set := plain("2")
		padding := size - len(Print(set)) - len("variable v number;\n")
		set.Variables = append(set.Variables, decl("v"+strings.Repeat("x", padding), number))
		if len(Print(set)) != size {
			t.Fatalf("a print of %d bytes", len(Print(set)))
		}
		return set
	}
	if _, err := r.Draft("ws", "set", 1, "author", sized(MinTextBytes)); err != nil {
		t.Fatalf("at the limit: %v", err)
	}
	if _, err := r.Draft("ws", "set", 2, "author", sized(MinTextBytes+1)); kind(err) != "limit" {
		t.Fatalf("beyond the limit: %v", err)
	}
	if _, err := r.Revision("ws", "set", 2); kind(err) != "not_found" {
		t.Fatal("a refused draft was stored")
	}
}

func TestDifferencesAgainstAnExactReference(t *testing.T) {
	random := rand.New(rand.NewSource(2078))
	texts := []string{"0", "1", "-1", "0.5", "-0.25", "123.456789", "-99999.999999", "7", "1000000", "0.000001", "-3.3"}
	met := map[string]int{}
	for round := 0; round < 5000; round++ {
		impact := Impact{Manifest: "m-1", ManifestDigest: digestA, Coverage: CoverageFull, ResultDigest: digestB, Currency: "USD", Requester: "requester"}
		total := new(big.Rat)
		for index := 0; index < random.Intn(8); index++ {
			baseline, after := texts[random.Intn(len(texts))], texts[random.Intn(len(texts))]
			left, _ := new(big.Rat).SetString(baseline)
			right, _ := new(big.Rat).SetString(after)
			delta := new(big.Rat).Sub(right, left)
			difference := Difference{Subject: fmt.Sprintf("s-%d", index), SubjectDigest: digestA, Baseline: baseline}
			switch {
			case delta.Sign() == 0 || random.Intn(5) == 0:
				difference.State = []string{DifferenceWithout, DifferenceFailed}[random.Intn(2)]
				if difference.State == DifferenceWithout {
					impact.WithoutValue++
				} else {
					impact.Failed++
				}
			default:
				difference.State, difference.New, difference.Delta = DifferenceChanged, after, decimalText(delta)
				impact.Changed++
				total.Add(total, new(big.Rat).Abs(delta))
			}
			impact.Differences = append(impact.Differences, difference)
		}
		impact.Evaluated = len(impact.Differences) + random.Intn(3)
		impact.Absolute = decimalText(total)
		want := "ok"
		switch random.Intn(4) {
		case 0:
			shift, _ := new(big.Rat).SetString([]string{"0.000001", "1", "-0.5"}[random.Intn(3)])
			impact.Absolute = decimalText(new(big.Rat).Add(total, shift))
			want = "invalid"
		case 1:
			if impact.Changed > 0 {
				for index := range impact.Differences {
					if impact.Differences[index].State == DifferenceChanged {
						moved, _ := new(big.Rat).SetString(impact.Differences[index].Delta)
						impact.Differences[index].Delta = decimalText(moved.Neg(moved))
						break
					}
				}
				want = "invalid"
			}
		}
		r, _ := open(t)
		checked(t, r, 1, "2")
		_, err := r.RecordImpact("ws", "set", 1, "worker", impact)
		if kind(err) != want {
			t.Fatalf("round %d: %v, the reference %s\n%+v", round, err, want, impact)
		}
		met[want]++
		if impact.Changed > 0 {
			met["with changes"]++
		}
	}
	t.Logf("met %v", met)
	if met["ok"] < 2000 || met["invalid"] < 1500 || met["with changes"] < 3000 {
		t.Fatalf("met %v", met)
	}
}

func decimalText(value *big.Rat) string {
	text := value.FloatString(6)
	text = strings.TrimRight(strings.TrimRight(text, "0"), ".")
	if text == "-0" {
		return "0"
	}
	return text
}

func TestAnImpactBeyondTheProfileIsRefusedWithItsOwnReason(t *testing.T) {
	limits := registryLimits()
	limits.Subjects = 200
	r, err := NewRegistry(testProfile(t), limits, func() time.Time { return start })
	if err != nil {
		t.Fatal(err)
	}
	checked(t, r, 1, "2")
	wide := func(count int, delta string) Impact {
		impact := counted(0, 0, 0, 0)
		impact.Changed, impact.Evaluated = count, count
		for index := 0; index < count; index++ {
			impact.Differences = append(impact.Differences, Difference{Subject: fmt.Sprintf("s-%d", index), SubjectDigest: digestA, State: DifferenceChanged,
				Baseline: "0", New: delta, Delta: delta})
		}
		impact.Absolute = "1"
		return impact
	}
	sum := wide(101, "999999999999")
	near := wide(100, "999999999999")
	near.Absolute = "99999999999900"
	absolute := counted(0, 4, 0, 0)
	absolute.Absolute = "1000000000000"
	for name, each := range map[string]struct {
		impact Impact
		want   string
	}{
		"a sum beyond the result bound":                            {sum, "amount"},
		"an absolute beyond the input bound":                       {absolute, "amount"},
		"a delta beyond the input bound":                           {wide(1, "1999999999998"), "invalid"},
		"a sum within the result bound but beyond the input bound": {near, "amount"},
	} {
		_, err := r.RecordImpact("ws", "set", 1, "worker", each.impact)
		if kind(err) != each.want || each.want == "amount" && err.Error() != "an impact amount or the sum of its differences exceeds the profile's bounds" {
			t.Errorf("%s: %v", name, err)
		}
	}
	if view, _ := r.Revision("ws", "set", 1); view.State != StateChecked {
		t.Fatal("nothing is recorded")
	}
}

func TestTheWorkspaceBound(t *testing.T) {
	limits := registryLimits()
	limits.Workspaces = 2
	r, err := NewRegistry(testProfile(t), limits, func() time.Time { return start })
	if err != nil {
		t.Fatal(err)
	}
	for _, workspace := range []string{"ws1", "ws2"} {
		if _, err := r.Draft(workspace, "set", 1, "author", plain("2")); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := r.Draft("ws3", "set", 1, "author", plain("2")); kind(err) != "limit" {
		t.Fatalf("a third workspace: %v", err)
	}
	if _, err := r.Draft("ws1", "other", 1, "author", plain("2")); err != nil {
		t.Fatalf("another set in a known workspace: %v", err)
	}
}

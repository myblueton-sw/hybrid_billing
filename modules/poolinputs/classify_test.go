package poolinputs

import (
	"errors"
	"fmt"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/myblueton-sw/hybrid_billing/modules/sharedpool"
	"github.com/myblueton-sw/hybrid_billing/packages/primitives/decimal"
)

func steps(result Result) string {
	var parts []string
	for _, step := range result.Steps {
		parts = append(parts, string(step.Kind)+"="+step.Amount+"/"+strings.Repeat("|", step.Lines))
	}
	return strings.Join(parts, " ")
}

func TestTheFirstClaimWinsInTheFixedOrder(t *testing.T) {
	w := newWorld(t,
		line("l01", "acct-a", "10", cells{"service": "db", "team": "blue", "category": "network"}),
		line("l02", "acct-a", "1.5", cells{"service": "cache"}),
		line("l03", "acct-a", "2", cells{"service": "other", "team": "blue", "category": "compute"}),
		line("l04", "acct-a", "3", cells{"team": "<null>", "category": "network", "pricing": "reserved"}),
		line("l05", "acct-a", "4", cells{"category": "compute", "pricing": "reserved"}),
		line("l06", "acct-a", "5", cells{"pricing": "reserved"}),
		line("l07", "acct-a", "6", cells{"service": "DB", "team": "Blue", "category": "Network", "pricing": "reserve"}),
		line("l08", "acct-a", "7", cells{"service": "<null>"}),
		line("l09", "acct-a", "0.25", cells{"service": "db"}),
		line("l10", "acct-b", "100", cells{"service": "db"}),
	)
	result, err := classified(t, inputs(), w)
	if err != nil {
		t.Fatal(err)
	}
	if got := steps(result); got != "direct=11.75/||| tag=2/| ratio=3/| usage=4/| reservation=5/| common=13/||" {
		t.Fatal(got)
	}
	if result.Amount != "38.75" || result.Outside != 1 || result.Held || len(result.Findings) != 0 {
		t.Fatalf("%+v", result)
	}
	if !reflect.DeepEqual(result.Direct, []TargetAmount{{"org-1", "10.25"}, {"org-2", "1.5"}}) || !reflect.DeepEqual(result.Tag, []TargetAmount{{"org-3", "2"}}) {
		t.Fatalf("%+v %+v", result.Direct, result.Tag)
	}
	for index, step := range result.Steps {
		if step.Kind != order[index] || len(step.Digest) != 64 {
			t.Fatalf("%+v", step)
		}
	}
}

func TestTheKindsAreTheSharedPoolKinds(t *testing.T) {
	shared := []sharedpool.StepKind{sharedpool.Direct, sharedpool.Tag, sharedpool.Ratio, sharedpool.Usage, sharedpool.Reservation, sharedpool.Common}
	for index, kind := range order {
		if string(kind) != string(shared[index]) {
			t.Fatal(kind, shared[index])
		}
	}
}

func TestAZeroStepIsOmittedAndItsWeightsWithIt(t *testing.T) {
	result, err := classified(t, inputs(), newWorld(t,
		line("l1", "acct-a", "0", cells{"service": "db"}),
		line("l2", "acct-a", "0.00", cells{"team": "blue"}),
		line("l3", "acct-a", "5", nil),
	))
	if err != nil || steps(result) != "common=5/|" || result.Direct != nil || result.Tag != nil || result.Amount != "5" {
		t.Fatalf("%+v %v", result, err)
	}
	result, err = classified(t, inputs(), newWorld(t, line("l1", "acct-a", "0", nil), line("l2", "acct-b", "9", nil)))
	if err != nil || result.Steps != nil || result.Amount != "0" || result.Outside != 1 {
		t.Fatalf("%+v %v", result, err)
	}
}

func TestHoldsNameEveryLineAndNothingIsNetted(t *testing.T) {
	cross := cells{"start": "2026-06-14T12:00:00Z", "end": "2026-06-15T00:00:01Z"}
	result, err := classified(t, inputs(), newWorld(t,
		line("plus", "acct-a", "5", nil),
		line("minus", "acct-a", "-5", nil),
		line("null", "acct-a", "<null>", nil),
		line("absent", "acct-a", "<absent>", nil),
		line("joins", "acct-j", "3", cross),
		line("text", "acct-a", "five", nil),
		line("no-account", "<null>", "1", nil),
		line("no-currency", "acct-a", "1", cells{"currency": "<null>"}),
		line("backwards", "acct-a", "1", cells{"end": "2026-05-01T00:00:00Z"}),
		line("bad-time", "acct-a", "1", cells{"start": "June"}),
		line("no-start", "acct-a", "1", cells{"start": "<null>"}),
		line("no-end", "acct-a", "1", cells{"end": "<absent>"}),
		Line{ID: "null-account-text", Cells: map[string]Cell{"account": {Null: true, Text: "acct-a"}, "start": {Text: "2026-06-01T00:00:00Z"}, "end": {Text: "2026-06-02T00:00:00Z"}, "cost": {Text: "1"}, "currency": {Text: "KRW"}}},
		line("too-fine", "acct-a", "1.00001", nil),
		line("elsewhere", "acct-m", "3", cross),
		line("other-currency-outside", "acct-b", "1", cells{"currency": "USD"}),
		line("negative-outside", "acct-b", "-1", nil),
	))
	if err != nil || !result.Held || result.Steps != nil || result.Amount != "" || result.Outside != 3 {
		t.Fatalf("%+v %v", result, err)
	}
	wanted := []Finding{{"absent", CostMissing}, {"null", CostMissing}, {"minus", CostNegative}, {"backwards", LineUnreadable}, {"bad-time", LineUnreadable},
		{"no-account", LineUnreadable}, {"no-currency", LineUnreadable}, {"no-end", LineUnreadable}, {"no-start", LineUnreadable}, {"null-account-text", LineUnreadable}, {"text", LineUnreadable}, {"too-fine", LineUnreadable}, {"joins", MembershipSplit}}
	if !reflect.DeepEqual(result.Findings, wanted) {
		t.Fatalf("%+v", result.Findings)
	}
}

func TestMembershipIsJudgedOnTheChargeStartDay(t *testing.T) {
	at := func(start, end string) cells { return cells{"start": start, "end": end} }
	for name, c := range map[string]struct {
		cells  cells
		inside bool
		held   bool
	}{
		"the day before joining":         {at("2026-06-14T00:00:00Z", "2026-06-15T00:00:00Z"), false, false},
		"the joining day":                {at("2026-06-15T00:00:00Z", "2026-06-15T23:59:59Z"), true, false},
		"an instant line on the day":     {at("2026-06-15T08:00:00Z", "2026-06-15T08:00:00Z"), true, false},
		"an instant line the day before": {at("2026-06-14T23:59:59Z", "2026-06-14T23:59:59Z"), false, false},
		"across the joining day":         {at("2026-06-14T23:00:00Z", "2026-06-15T01:00:00Z"), false, true},
		"an offset ending at midnight":   {at("2026-06-15T08:00:00+09:00", "2026-06-15T09:00:00+09:00"), false, false},
		"an offset crossing midnight":    {at("2026-06-15T08:00:00+09:00", "2026-06-15T09:00:01+09:00"), false, true},
		"an offset after the change":     {at("2026-06-15T10:00:00+09:00", "2026-06-15T11:00:00+09:00"), true, false},
	} {
		result, err := classified(t, inputs(), newWorld(t, line("l", "acct-j", "2", c.cells)))
		if err != nil || result.Held != c.held || (result.Amount == "2") != c.inside || (result.Outside == 1) != (!c.inside && !c.held) {
			t.Errorf("%s: %+v %v", name, result, err)
		}
	}
}

func TestAnotherCurrencyInThePoolIsRefused(t *testing.T) {
	result, err := classified(t, inputs(), newWorld(t,
		line("l1", "acct-a", "1", cells{"currency": "USD"}),
		line("l2", "acct-a", "-1", nil),
	))
	want(t, err, ErrCurrencyMismatch, "a dollar line")
	if !reflect.DeepEqual(result.Findings, []Finding{{"l2", CostNegative}, {"l1", CurrencyMismatch}}) || result.Steps != nil {
		t.Fatalf("%+v", result)
	}
}

func TestTheQuantumIsNoCoarserThanTheFinestLine(t *testing.T) {
	for _, c := range []struct {
		quantum string
		costs   []string
		fine    bool
	}{
		{"0.01", []string{"1.50", "2"}, true},
		{"0.1", []string{"1.50", "2.0000"}, true},
		{"0.1", []string{"1.25"}, false},
		{"0.05", []string{"0.1", "3"}, true},
		{"0.05", []string{"0.15"}, false},
		{"0.5", []string{"1.5"}, false},
		{"1", []string{"7", "3.000"}, true},
		{"2", []string{"4"}, false},
		{"0.0001", []string{"0.0001"}, true},
		{"0.0025", []string{"0.01", "0.02"}, true},
		{"0.0003", []string{"0.01"}, false},
		{"10", []string{"0", "0.0"}, false},
		{"1", []string{"0"}, true},
	} {
		in := inputs()
		in.Quantum = c.quantum
		var lines []Line
		for index, cost := range c.costs {
			lines = append(lines, line(string(rune('a'+index)), "acct-a", cost, nil))
		}
		_, err := classified(t, in, newWorld(t, lines...))
		if (err == nil) != c.fine || err != nil && !strings.Contains(err.Error(), AmountNotQuantized) {
			t.Errorf("%s over %v: %v", c.quantum, c.costs, err)
		}
	}
	for _, quantum := range []string{"0", "-1", "x", "0.00001"} {
		in := inputs()
		in.Quantum = quantum
		batch, err := Load("ws1", in, newWorld(t), newWorld(t), limits)
		if err != nil {
			t.Fatal(err)
		}
		_, err = Classify(profileOf(t), in, batch, limits)
		want(t, err, ErrInvalid, "quantum "+quantum)
	}
}

func TestAStatedAmountMustEqualTheClassifiedSum(t *testing.T) {
	w := newWorld(t, line("l1", "acct-a", "10.5", nil), line("l2", "acct-a", "2", cells{"service": "db"}))
	for stated, fine := range map[string]bool{"": true, "12.5": true, "12.50": true, "12.49": false, "12.51": false, "x": false, "-12.5": false} {
		in := inputs()
		in.Amount = stated
		result, err := classified(t, in, w)
		if fine && (err != nil || result.Amount != "12.5") || !fine && !errors.Is(err, ErrStepsDoNotAddUp) {
			t.Errorf("%q: %+v %v", stated, result, err)
		}
	}
}

func TestTheStepDigestCoversLineIDsAndAmountsByValue(t *testing.T) {
	base := func(cost, id string) string {
		result, err := classified(t, inputs(), newWorld(t, line(id, "acct-a", cost, nil), line("z", "acct-a", "1", nil)))
		if err != nil {
			t.Fatal(err)
		}
		return result.Steps[0].Digest
	}
	if base("1.50", "a") != base("1.5", "a") {
		t.Fatal("trailing zeros change the digest")
	}
	if base("1.5", "a") == base("1.51", "a") || base("1.5", "a") == base("1.5", "b") {
		t.Fatal("the digest misses an amount or a line")
	}
	pinned, _ := classified(t, inputs(), newWorld(t, line("a", "acct-a", "1.50", nil), line("b", "acct-a", "2", cells{"service": "db"})))
	if digest(Common, nil) != "a277bcf5f99cd890b82b3b5c86762c9e5070a3cf5baaff5c0fd454609c339b15" ||
		pinned.Steps[0].Digest != "5a22148f00da155e163026600d9a4e05c273bc4f2c9a3ca801708ca92ce650f7" ||
		pinned.Steps[1].Digest != "dfcfa9a966da5b41c0d93ee57e07b6b3683f7ab94e5ecb8fedd7de84f47f3753" {
		t.Fatal("the line digest format moved", pinned.Steps)
	}
	one, _ := classified(t, inputs(), newWorld(t, line("a", "acct-a", "1", cells{"service": "db"})))
	two, _ := classified(t, inputs(), newWorld(t, line("a", "acct-a", "1", nil)))
	if one.Steps[0].Digest == two.Steps[0].Digest {
		t.Fatal("the digest does not name its step")
	}
}

func TestClassifyRefusesABatchOutOfContract(t *testing.T) {
	profile := profileOf(t)
	good := []Line{line("l1", "acct-a", "1", nil)}
	batch, err := Load("ws1", inputs(), newWorld(t, good...), newWorld(t), limits)
	if err != nil {
		t.Fatal(err)
	}
	broken := inputs()
	broken.Pool = ""
	for name, c := range map[string]func() (Result, error){
		"no membership": func() (Result, error) {
			return Classify(profile, inputs(), Batch{Lines: good}, limits)
		},
		"an empty segment list": func() (Result, error) {
			return Classify(profile, inputs(), Batch{Lines: good, Members: bent(batch.Members, func([]Segment) []Segment { return []Segment{} })}, limits)
		},
		"a gap in the segments": func() (Result, error) {
			return Classify(profile, inputs(), Batch{Lines: good, Members: bent(batch.Members, func(s []Segment) []Segment {
				return []Segment{{From: s[0].From.Add(day), Until: s[0].Until, Pool: s[0].Pool}}
			})}, limits)
		},
		"a duplicate line": func() (Result, error) {
			return Classify(profile, inputs(), Batch{Lines: append(good, good...), Members: batch.Members}, limits)
		},
		"a line without an ID": func() (Result, error) {
			return Classify(profile, inputs(), Batch{Lines: []Line{{Cells: good[0].Cells}}, Members: batch.Members}, limits)
		},
		"too many lines": func() (Result, error) {
			return Classify(profile, inputs(), Batch{Lines: append(good, line("l2", "acct-a", "1", nil)), Members: batch.Members}, Limits{Lines: 1, Page: 1, Map: 8})
		},
		"no line limit": func() (Result, error) { return Classify(profile, bare(), batch, Limits{Page: 1, Map: 1}) },
		"bad inputs":    func() (Result, error) { return Classify(profile, broken, batch, limits) },
	} {
		_, err := c()
		want(t, err, ErrInvalid, name)
	}
	if _, err := Classify(profile, inputs(), batch, Limits{Lines: 1, Page: 1, Map: 8}); err != nil {
		t.Fatal("exactly the line limit", err)
	}
	narrow, err := decimal.NewProfile(decimal.ProfileSpec{ID: "narrow", Revision: "1", InputIntegerDigits: 12, InputScale: 4, ResultIntegerDigits: 12, ResultScale: 4, IntermediateDigits: 40})
	if err != nil {
		t.Fatal(err)
	}
	large := Batch{Lines: []Line{line("l1", "acct-a", "999999999999", nil), line("l2", "acct-a", "1", cells{"service": "db"})}, Members: batch.Members}
	_, err = Classify(narrow, inputs(), large, limits)
	want(t, err, ErrLimit, "a pool amount beyond the profile")
	large.Lines[1].Cells["service"] = Cell{Null: true}
	_, err = Classify(narrow, inputs(), large, limits)
	want(t, err, ErrLimit, "a step amount beyond the profile")
	_, err = Classify(decimal.Profile{}, inputs(), batch, limits)
	want(t, err, ErrInvalid, "no profile")
}

func TestInputsAreValidated(t *testing.T) {
	for name, change := range map[string]func(*Inputs){
		"no pool":                func(in *Inputs) { in.Pool = "" },
		"no revision":            func(in *Inputs) { in.Revision = "" },
		"no count key":           func(in *Inputs) { in.CountKey = "" },
		"no run":                 func(in *Inputs) { in.Run = "" },
		"no manifest":            func(in *Inputs) { in.Manifest = "" },
		"no currency":            func(in *Inputs) { in.Currency = "" },
		"no quantum":             func(in *Inputs) { in.Quantum = "" },
		"no account field":       func(in *Inputs) { in.Fields.Account = "" },
		"no start field":         func(in *Inputs) { in.Fields.ChargeStart = "" },
		"no end field":           func(in *Inputs) { in.Fields.ChargeEnd = "" },
		"no cost field":          func(in *Inputs) { in.Fields.Cost = "" },
		"no currency field":      func(in *Inputs) { in.Fields.Currency = "" },
		"a direct map, no field": func(in *Inputs) { in.Fields.Direct = "" },
		"a tag map, no field":    func(in *Inputs) { in.Fields.Tag = "" },
		"an empty map value":     func(in *Inputs) { in.Direct[""] = "org-1" },
		"an empty map target":    func(in *Inputs) { in.Tag["red"] = "" },
		"a spaced target":        func(in *Inputs) { in.Tag["red"] = "org 1" },
		"a long value":           func(in *Inputs) { in.Direct[strings.Repeat("v", 129)] = "org-1" },
		"too many entries": func(in *Inputs) {
			in.Direct = map[string]string{"1": "o", "2": "o", "3": "o", "4": "o", "5": "o", "6": "o", "7": "o", "8": "o", "9": "o"}
		},
		"a selector with no value": func(in *Inputs) { in.Ratio.Value = "" },
		"a selector with no field": func(in *Inputs) { in.Usage.Field = "" },
		"a long selector value":    func(in *Inputs) { in.Reservation.Value = strings.Repeat("v", 129) },
		"a control character":      func(in *Inputs) { in.Pool = "pool\x00" },
		"a long identifier":        func(in *Inputs) { in.Pool = strings.Repeat("p", 129) },
	} {
		in := inputs()
		change(&in)
		_, err := Load("ws1", in, newWorld(t), newWorld(t), limits)
		want(t, err, ErrInvalid, name)
	}
	in := inputs()
	in.Fields.Direct, in.Fields.Tag, in.Direct, in.Tag, in.Ratio, in.Usage, in.Reservation = "", "", nil, nil, Selector{}, Selector{}, Selector{}
	result, err := classified(t, in, newWorld(t, line("l1", "acct-a", "4", cells{"service": "db", "team": "blue", "category": "network"})))
	if err != nil || steps(result) != "common=4/|" {
		t.Fatalf("a version with common only: %+v %v", result, err)
	}
	in = inputs()
	in.Direct[strings.Repeat("v", 128)] = strings.Repeat("o", 128)
	in.Ratio.Value = strings.Repeat("v", 128)
	for index := len(in.Direct); index < limits.Map; index++ {
		in.Direct[fmt.Sprint(index)] = "org-1"
	}
	if _, err := Load("ws1", in, newWorld(t), newWorld(t), limits); err != nil {
		t.Fatal("the longest names", err)
	}
}

func TestTheSourceHasNoComments(t *testing.T) {
	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	scanned := 0
	for _, name := range files {
		if strings.HasSuffix(name, "_test.go") {
			continue
		}
		body, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		parsed, err := parser.ParseFile(token.NewFileSet(), name, body, parser.ParseComments)
		if err != nil || len(parsed.Comments) != 0 {
			t.Fatalf("%s: %v, %d comments", name, err, len(parsed.Comments))
		}
		for _, spec := range parsed.Imports {
			for _, banned := range []string{"modules/normalize", "modules/vmhistory", "modules/relationships", "modules/sharedpool", "math/rand"} {
				if strings.Contains(spec.Path.Value, banned) {
					t.Fatalf("%s imports %s", name, spec.Path.Value)
				}
			}
		}
		if strings.Contains(string(body), "time.Now") || strings.Contains(string(body), "float") {
			t.Fatalf("%s reads the clock or uses floats", name)
		}
		scanned++
	}
	if scanned != 4 {
		t.Fatalf("scanned %d source files", scanned)
	}
}

func bent(members map[Span][]Segment, change func([]Segment) []Segment) map[Span][]Segment {
	out := map[Span][]Segment{}
	for span, segments := range members {
		out[span] = change(append([]Segment(nil), segments...))
	}
	return out
}

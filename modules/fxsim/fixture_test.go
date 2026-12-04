package fxsim

import (
	"context"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/myblueton-sw/hybrid_billing/modules/fx"
)

const pinnedFixture = "c7d9d37a46be65151bd7555fbd0292bbd2cd77ba3f84d67aa6023c356704142e"

func TestTheFixtureDigestIsPinned(t *testing.T) {
	if got := Fixture(); got != pinnedFixture {
		t.Errorf("the fixture digest is %s; a fixture or generator change needs a reviewed change of pinnedFixture and a new generator label", got)
	}
	if build().digest != Fixture() {
		t.Error("the fixture is not deterministic")
	}
}

func TestTheFixtureCoversItsBusinessDays(t *testing.T) {
	f := loaded()
	if len(f.days) != 59 || f.days[0] != "2025-01-02" || f.days[len(f.days)-1] != "2025-03-31" || len(f.rates) != 4*59 {
		t.Fatalf("%d days from %s to %s, %d rates", len(f.days), f.days[0], f.days[len(f.days)-1], len(f.rates))
	}
	for _, closed := range []string{"2025-01-01", "2025-01-04", "2025-01-05", "2025-01-28", "2025-01-29", "2025-01-30", "2025-03-03"} {
		if _, open := f.rates[[3]string{"USD", "KRW", closed}]; open {
			t.Errorf("%s has a rate", closed)
		}
	}
	samples := map[[3]string]string{
		{"USD", "KRW", "2025-01-02"}: "1437.5", {"JPY", "KRW", "2025-01-02"}: "928.5", {"KRW", "USD", "2025-01-02"}: "0.687605", {"EUR", "USD", "2025-01-02"}: "1",
		{"USD", "KRW", "2025-01-03"}: "1446.75", {"EUR", "USD", "2025-01-03"}: "1.0259",
	}
	for at, want := range samples {
		if got := f.rates[at]; got.value != want {
			t.Errorf("%v: %+v", at, got)
		}
	}
	for _, c := range []struct {
		coefficient int64
		scale       int
		want        string
	}{{145000, 2, "1450"}, {144975, 2, "1449.75"}, {144970, 2, "1449.7"}, {5, 6, "0.000005"}, {10000, 4, "1"}, {7, 0, "7"}, {689655, 6, "0.689655"}} {
		if got := canonical(c.coefficient, c.scale); got != c.want || !positiveCanonical(got) {
			t.Errorf("%d at %d: %s", c.coefficient, c.scale, got)
		}
	}
}

func TestEveryFixtureValueIsFetchedAndResolved(t *testing.T) {
	r := registry(t)
	s := simulator(t)
	f := loaded()
	needs := []fx.Need{}
	for _, p := range series {
		for _, d := range f.days {
			view := fetchAndRecord(t, r, s, ask(p.Base, p.Quote, d), 1)
			stored := f.rates[[3]string{p.Base, p.Quote, d}]
			if view.Outcome != fx.OutcomeFetched || view.Value != stored.value || view.Unit != stored.unit || view.Revision != 1 {
				t.Fatalf("%s/%s %s: %+v, the fixture %+v", p.Base, p.Quote, d, view, stored)
			}
		}
	}
	for index, d := range f.days {
		needs = append(needs,
			fx.Need{ID: fmt.Sprintf("usd%d", index), Purpose: "billing", Source: "USD", Target: "KRW", Customer: "cust-1", Contract: "con-1", Date: d},
			fx.Need{ID: fmt.Sprintf("jpy%d", index), Purpose: "billing", Source: "JPY", Target: "KRW", Customer: "cust-1", Contract: "con-1", Date: d},
			fx.Need{ID: fmt.Sprintf("eur%d", index), Purpose: "billing", Source: "EUR", Target: "KRW", Customer: "cust-1", Contract: "con-1", Date: d},
			fx.Need{ID: fmt.Sprintf("inv%d", index), Purpose: "billing", Source: "USD", Target: "KRW", Customer: "cust-1", Contract: "con-inv", Date: d})
	}
	snap, err := r.Prepare("ws", "all", "preparer", needs)
	if err != nil {
		t.Fatal(err)
	}
	if snap.Held != 0 {
		for _, e := range snap.Entries {
			if e.Kind != fx.EntryRate {
				t.Fatalf("%s held %s", e.Need.ID, e.Reason)
			}
		}
	}
	weekend := fx.Need{ID: "sat", Purpose: "billing", Source: "EUR", Target: "KRW", Customer: "cust-1", Contract: "con-1", Date: "2025-02-15"}
	e := entry(t, r, "sat", weekend.Contract, weekend.Source, weekend.Target, weekend.Date)
	if e.Kind != fx.EntryRate || e.DateUsed != "2025-02-14" || len(e.Observations) != 2 {
		t.Fatalf("a cross on a Saturday: %+v", e)
	}
}

func TestTheSameRequestsGiveTheSameAnswers(t *testing.T) {
	plan := []Fault{
		{Base: "USD", Quote: "KRW", Date: day, Kind: FaultTimeout, Calls: 2},
		{Base: "JPY", Quote: "KRW", Date: day, Kind: FaultChanged, Value: "930.5"},
		{Base: "EUR", Quote: "USD", Date: day, Kind: FaultWrongPair},
		{Base: "KRW", Quote: "USD", Date: day, Kind: FaultNotPublished, Calls: 1},
	}
	run := func() string {
		s := simulator(t, plan...)
		parts := []string{}
		for round := 0; round < 3; round++ {
			for _, p := range series {
				for _, d := range []string{"2025-02-11", day, "2025-02-15"} {
					response, err := s.Fetch(context.Background(), ask(p.Base, p.Quote, d))
					parts = append(parts, fmt.Sprintf("%+v %s", response, fx.FailureKind(err)))
				}
			}
		}
		return strings.Join(parts, "\n")
	}
	first := run()
	if second := run(); second != first {
		t.Fatalf("two runs differ:\n%s\n---\n%s", first, second)
	}
	for _, want := range []string{"timeout", "Value:930.5", "Base:USD Quote:EUR", "Published:false"} {
		if !strings.Contains(first, want) {
			t.Errorf("the run lacks %s", want)
		}
	}
}

func TestConcurrentFetchesCountEveryCall(t *testing.T) {
	s := simulator(t, Fault{Base: "USD", Quote: "KRW", Date: day, Kind: FaultTimeout, Calls: 10})
	var wait sync.WaitGroup
	kinds := make([]string, 40)
	for index := range kinds {
		wait.Add(1)
		go func() {
			defer wait.Done()
			_, err := s.Fetch(context.Background(), ask("USD", "KRW", day))
			kinds[index] = fx.FailureKind(err)
		}()
	}
	wait.Wait()
	timeouts := 0
	for _, kind := range kinds {
		if kind == fx.FailureTimeout {
			timeouts++
		}
	}
	if timeouts != 10 || s.Calls() != 40 {
		t.Fatalf("%d timeouts in %d calls", timeouts, s.Calls())
	}
}

func TestTheSourceReachesNoNetworkFileOrClock(t *testing.T) {
	files, err := filepath.Glob("*.go")
	if err != nil || len(files) < 5 {
		t.Fatalf("%v %v", files, err)
	}
	for _, name := range files {
		fileSet := token.NewFileSet()
		file, err := parser.ParseFile(fileSet, name, nil, parser.ParseComments)
		if err != nil {
			t.Fatal(err)
		}
		if lines := fileSet.File(file.Pos()).LineCount(); lines > 1500 {
			t.Errorf("%s has %d lines", name, lines)
		}
		if len(file.Comments) > 0 {
			t.Errorf("%s has a comment", name)
		}
		for _, spec := range file.Imports {
			path := strings.Trim(spec.Path.Value, `"`)
			if path == "net" || strings.HasPrefix(path, "net/") || path == "os" || strings.HasPrefix(path, "os/") || path == "syscall" || path == "unsafe" ||
				path == "crypto/tls" || path == "plugin" || path == "embed" || path == "math/rand" || strings.HasPrefix(path, "math/rand/") {
				t.Errorf("%s imports %s", name, path)
			}
		}
		ast.Inspect(file, func(node ast.Node) bool {
			if selector, ok := node.(*ast.SelectorExpr); ok {
				if pkg, ok := selector.X.(*ast.Ident); ok && pkg.Name == "time" {
					switch selector.Sel.Name {
					case "Now", "Since", "Until", "Sleep", "After", "AfterFunc", "Tick", "NewTimer", "NewTicker":
						t.Errorf("%s calls time.%s", name, selector.Sel.Name)
					}
				}
			}
			return true
		})
	}
}

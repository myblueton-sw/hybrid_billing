package fx

import (
	"errors"
	"fmt"
	"math/big"
	"strings"
	"testing"
)

func charges(t testing.TB, r *Registry, id, use string, lines ...Line) Charges {
	t.Helper()
	out, err := r.ConvertCharges("ws", id, use, lines)
	if err != nil {
		t.Fatalf("convert charges %s %s: %v", id, use, err)
	}
	return out
}

func groups(out Charges) string {
	parts := []string{}
	for _, g := range out.Groups {
		parts = append(parts, fmt.Sprintf("%s %s lines %d source %s amounts %s once %s difference %s fees %s once %s difference %s total %s",
			g.Need, g.Currency, g.Lines, g.Source, g.Amounts, g.AmountOnce, g.AmountDifference, g.Fees, g.FeeOnce, g.FeeDifference, g.Total))
	}
	return strings.Join(parts, "; ")
}

func rated(out Charges) string {
	parts := []string{}
	for _, l := range out.Lines {
		if l.Rate == nil {
			parts = append(parts, l.Line+":"+l.Need+":none")
			continue
		}
		parts = append(parts, fmt.Sprintf("%s:%s:%s/%s/v%d %s %s/%s/%s %s per %d sales %s fee %s quantum %s %s", l.Line, l.Need, l.Rate.Level, l.Rate.Policy, l.Rate.Version,
			l.Rate.Method, l.Rate.Date, l.Rate.DateUsed, l.Rate.Month, l.Rate.QuotedRate, l.Rate.Unit, l.Rate.SalesRate, l.Rate.Fee, l.Rate.Quantum, l.Rate.AmountMode))
	}
	return strings.Join(parts, "; ")
}

func TestTheChargeFiguresOfTheAcceptance(t *testing.T) {
	r := usdWorld(t)
	prepare(t, r, "run-1", need("n", "USD", "KRW", "2026-11-10"))
	first := charges(t, r, "run-1", UseBilling, line("l1", "n", "900", "USD", StateSource))
	if got := groups(first); got != "n KRW lines 1 source 900 amounts 1215000 once 1215000 difference 0 fees 0 once 0 difference 0 total 1215000" {
		t.Fatalf("900 at 1350: %s", got)
	}
	feed(t, r, key("USD", "KRW", "2026-11-10"), 2, 1, "1360")
	prepare(t, r, "run-2", need("n", "USD", "KRW", "2026-11-10"))
	second := charges(t, r, "run-2", UseBilling, line("l1", "n", "900", "USD", StateSource))
	if got := groups(second); got != "n KRW lines 1 source 900 amounts 1224000 once 1224000 difference 0 fees 0 once 0 difference 0 total 1224000" {
		t.Fatalf("900 at 1360: %s", got)
	}
	if second.Use != UseBilling || second.Snapshot != "run-2" || first.ContentDigest == second.ContentDigest {
		t.Fatalf("result: %+v", second)
	}
	if _, err := r.ConvertCharges("ws", "run-1", UseBilling, []Line{line("l1", "n", "900", "USD", StateSource)}); kind(err) != "rejected" {
		t.Fatalf("billing from a marked snapshot: %v", err)
	}
	if again := charges(t, r, "run-1", UseCorrection, line("l1", "n", "900", "USD", StateSource)); groups(again) != groups(first) {
		t.Fatalf("a correction took another rate: %s", groups(again))
	}
}

func TestEachLineNamesItsRate(t *testing.T) {
	r, _ := open(t)
	if err := r.SetQuanta(map[string]string{"KRW": "1", "USD": "1"}); err != nil {
		t.Fatal(err)
	}
	policyVersion(t, r, "jpy", attrs(LevelContract, "con-1", "JPY", "KRW"), dated(1, "2026-01-01", ConstructionDirect))
	policyVersion(t, r, "krw-usd", attrs(LevelContract, "con-1", "KRW", "USD"), dated(1, "2026-01-01", ConstructionInverse))
	feed(t, r, key("JPY", "KRW", "2026-11-10"), 1, 100, "905.25")
	feed(t, r, key("JPY", "KRW", "2026-11-11"), 1, 100, "910")
	feed(t, r, key("USD", "KRW", "2026-11-10"), 1, 1, "1350")
	prepare(t, r, "run", need("oct", "JPY", "KRW", "2026-11-10"), need("nov", "JPY", "KRW", "2026-11-11"), need("usd", "KRW", "USD", "2026-11-10"))
	out := charges(t, r, "run", UseBilling, line("a", "oct", "1000", "JPY", StateSource), line("b", "nov", "1000", "JPY", StateSource),
		line("c", "usd", "1350000", "KRW", StateSource), line("d", "oct", "5", "KRW", StateAlreadyInTarget))
	if got := rated(out); got != "a:oct:contract/jpy/v1 dated 2026-11-10// 3621/4 per 100 sales 3621/400 fee 0 quantum 1 half_even; "+
		"b:nov:contract/jpy/v1 dated 2026-11-11// 910 per 100 sales 91/10 fee 0 quantum 1 half_even; "+
		"c:usd:contract/krw-usd/v1 dated 2026-11-10// 1350 per 1 sales 1/1350 fee 0 quantum 1 half_even; d:oct:none" {
		t.Fatalf("rates: %s", got)
	}
	if got := groups(out); got != "nov KRW lines 1 source 1000 amounts 9100 once 9100 difference 0 fees 0 once 0 difference 0 total 9100; "+
		"oct KRW lines 1 source 1000 amounts 9052 once 9052 difference 0 fees 0 once 0 difference 0 total 9052; "+
		"usd USD lines 1 source 1350000 amounts 1000 once 1000 difference 0 fees 0 once 0 difference 0 total 1000" {
		t.Fatalf("groups: %s", got)
	}
}

func feeWorld(t testing.TB, mode string) *Registry {
	t.Helper()
	r, _ := open(t)
	v := dated(1, "2026-01-01", ConstructionDirect)
	v.Fee, v.QuoteScale, v.AmountMode = "0.1", 1, mode
	policyVersion(t, r, "usd", attrs(LevelContract, "con-1", "USD", "KRW"), v)
	feed(t, r, key("USD", "KRW", "2026-11-10"), 1, 1, "1350.5")
	prepare(t, r, "run", need("n", "USD", "KRW", "2026-11-10"))
	return r
}

func TestTheRoundingDifferencesWorkedByHand(t *testing.T) {
	r := feeWorld(t, "half_up")
	out := charges(t, r, "run", UseBilling, line("a", "n", "0.333", "USD", StateSource), line("b", "n", "0.333", "USD", StateSource), line("c", "n", "0.333", "USD", StateSource))
	if got := shown(out.Result); got != "a=450 KRW fee 45 total 495 quoted 450; b=450 KRW fee 45 total 495 quoted 450; c=450 KRW fee 45 total 495 quoted 450" {
		t.Fatalf("lines: %s", got)
	}
	if got := groups(out); got != "n KRW lines 3 source 999/1000 amounts 1350 once 1349 difference 1 fees 135 once 135 difference 0 total 1485" {
		t.Fatalf("amount difference: %s", got)
	}
	if g := out.Groups[0]; g.Exact != "2698299/2000" || g.ExactFee != "2698299/20000" {
		t.Fatalf("exact totals: %+v", g)
	}
	out = charges(t, r, "run", UseBilling, line("a", "n", "0.0038", "USD", StateSource), line("b", "n", "0.0038", "USD", StateSource), line("c", "n", "0.0038", "USD", StateSource))
	if got := groups(out); got != "n KRW lines 3 source 57/5000 amounts 15 once 15 difference 0 fees 3 once 2 difference 1 total 18" {
		t.Fatalf("fee difference: %s", got)
	}
}

func TestACreditRoundsByTheMode(t *testing.T) {
	for mode, want := range map[string]string{
		"floor":   "a=449 KRW fee 44 total 493 quoted 449; b=-450 KRW fee -45 total -495 quoted -450|n KRW lines 2 source 0 amounts -1 once 0 difference -1 fees -1 once 0 difference -1 total -2",
		"ceiling": "a=450 KRW fee 45 total 495 quoted 450; b=-449 KRW fee -44 total -493 quoted -449|n KRW lines 2 source 0 amounts 1 once 0 difference 1 fees 1 once 0 difference 1 total 2",
	} {
		r := feeWorld(t, mode)
		out := charges(t, r, "run", UseBilling, line("a", "n", "0.333", "USD", StateSource), line("b", "n", "-0.333", "USD", StateSource))
		if got := shown(out.Result) + "|" + groups(out); got != want {
			t.Errorf("%s: %s", mode, got)
		}
	}
}

func TestTheSelfCheckBoundsEachDifference(t *testing.T) {
	for lines := 1; lines <= 4; lines++ {
		for difference, want := range map[int]bool{lines: true, -lines: true, lines + 1: false, -lines - 1: false, 0: true} {
			if bounded(big.NewInt(int64(difference)), lines) != want {
				t.Errorf("%d against %d lines", difference, lines)
			}
		}
	}
	r := feeWorld(t, "half_up")
	st := r.workspaces["ws"].snapshots["run"]
	made := func(amounts, fees int64) *sum {
		_, value, _ := r.number("0.999")
		return &sum{lines: 3, source: value, amounts: big.NewInt(amounts), fees: big.NewInt(fees), rated: st.rates[0], entry: st.snapshot.Entries[0]}
	}
	for name, c := range map[string]struct {
		amounts, fees int64
		want          string
	}{
		"amounts at the bound":    {1349 + 3, 135, "ok"},
		"amounts above the bound": {1349 + 4, 135, "self_check"},
		"amounts below the bound": {1349 - 4, 135, "self_check"},
		"fees at the bound":       {1350, 135 - 3, "ok"},
		"fees above the bound":    {1350, 135 + 4, "self_check"},
		"fees below the bound":    {1350, 135 - 4, "self_check"},
	} {
		_, err := r.group("n", made(c.amounts, c.fees))
		got := kind(err)
		if errors.Is(err, ErrSelfCheck) {
			got = "self_check"
		}
		if got != c.want {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestTheUseDecidesWhichSnapshotConverts(t *testing.T) {
	r := usdWorld(t)
	n := need("n", "USD", "KRW", "2026-11-10")
	l := []Line{line("a", "n", "1", "USD", StateSource)}
	if _, err := ready(r).Prepare("ws", "prepared", "preparer", []Need{n}); err != nil {
		t.Fatal(err)
	}
	if _, err := r.Prepare("ws", "dropped", "preparer", []Need{n}); err != nil {
		t.Fatal(err)
	}
	if _, err := r.WithdrawSnapshot("ws", "dropped", "boss", "mistake"); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"pending", "stale", "withdrawn"} {
		prepare(t, r, id, n)
	}
	if _, err := r.WithdrawSnapshot("ws", "withdrawn", "boss", "replaced"); err != nil {
		t.Fatal(err)
	}
	feed(t, r, key("USD", "KRW", "2026-11-10"), 2, 1, "1360")
	check, err := r.Recheck("ws", "stale")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := r.MarkStale("ws", "stale", check.Mark, check.Changed); err != nil {
		t.Fatal(err)
	}
	prepare(t, r, "fresh", n)
	for id, want := range map[string][2]string{
		"fresh": {"ok", "ok"}, "prepared": {"rejected", "rejected"}, "dropped": {"rejected", "rejected"},
		"pending": {"rejected", "ok"}, "stale": {"rejected", "ok"}, "withdrawn": {"rejected", "ok"}, "missing": {"not_found", "not_found"},
	} {
		for position, use := range []string{UseBilling, UseCorrection} {
			if _, err := r.ConvertCharges("ws", id, use, l); kind(err) != want[position] {
				t.Errorf("%s %s: %v", use, id, err)
			}
		}
	}
	for name, c := range map[string]struct {
		use   string
		lines []Line
		want  string
	}{
		"an unknown use":         {"display", l, "invalid"},
		"no use":                 {"", l, "invalid"},
		"an unknown need":        {UseBilling, []Line{line("a", "x", "1", "USD", StateSource)}, "not_found"},
		"accounting of billing":  {UseAccounting, l, "rejected"},
		"another currency":       {UseBilling, []Line{line("a", "n", "1", "EUR", StateSource)}, "rejected"},
		"a repeated line":        {UseBilling, []Line{l[0], l[0]}, "invalid"},
		"too many lines":         {UseBilling, make([]Line, 9), "limit"},
		"a malformed amount":     {UseBilling, []Line{line("a", "n", "1.2.3", "USD", StateSource)}, "invalid"},
		"an unknown line state":  {UseBilling, []Line{line("a", "n", "1", "USD", "rated")}, "invalid"},
		"a line in the target":   {UseBilling, []Line{line("a", "n", "1", "KRW", StateSource)}, "rejected"},
		"target already reached": {UseBilling, []Line{line("a", "n", "1", "KRW", StateAlreadyInTarget)}, "ok"},
	} {
		if _, err := r.ConvertCharges("ws", "fresh", c.use, c.lines); kind(err) != c.want {
			t.Errorf("%s: %v", name, err)
		}
	}
	if _, err := r.ConvertCharges("ws", "stale", UseCorrection, []Line{line("a", "n", "1", "USD", StateSource)}); err != nil {
		t.Fatal(err)
	}
}

func TestAccountingConvertsOnlyAccountingNeeds(t *testing.T) {
	r := usdWorld(t)
	books := attrs(LevelContract, "con-1", "USD", "KRW")
	books.Purpose = "accounting"
	policyVersion(t, r, "books", books, dated(1, "2026-01-01", ConstructionDirect))
	n := need("n", "USD", "KRW", "2026-11-10")
	n.Purpose = "accounting"
	prepare(t, r, "books", n, need("b", "USD", "KRW", "2026-11-10"))
	out := charges(t, r, "books", UseAccounting, line("a", "n", "900", "USD", StateSource))
	if got := groups(out); got != "n KRW lines 1 source 900 amounts 1215000 once 1215000 difference 0 fees 0 once 0 difference 0 total 1215000" || out.Lines[0].Rate.Policy != "books" {
		t.Fatalf("accounting: %s %+v", got, out.Lines[0].Rate)
	}
	for use, lines := range map[string][]Line{
		UseBilling:    {line("a", "n", "900", "USD", StateSource)},
		UseCorrection: {line("a", "n", "900", "USD", StateSource)},
		UseAccounting: {line("a", "n", "900", "USD", StateSource), line("c", "b", "900", "USD", StateSource)},
	} {
		if _, err := r.ConvertCharges("ws", "books", use, lines); kind(err) != "rejected" {
			t.Errorf("%s across purposes: %v", use, err)
		}
	}
}

func TestHeldLinesWaitForANewSnapshot(t *testing.T) {
	r := usdWorld(t)
	asOfSetup(r, func() {
		v := dated(2, "2026-11-11", ConstructionDirect)
		if _, err := r.RecordPolicyVersion("ws", "usd", attrs(LevelContract, "con-1", "USD", "KRW"), v); err != nil {
			t.Fatal(err)
		}
	})
	feed(t, r, key("USD", "KRW", "2026-11-12"), 1, 1, "1351")
	snap := prepare(t, r, "run", need("n", "USD", "KRW", "2026-11-10"), need("m", "USD", "KRW", "2026-11-12"))
	if snap.State != SnapshotReleased || snap.Held != 1 {
		t.Fatalf("snapshot: %s %d %s", snap.State, snap.Held, entryOf(snap))
	}
	out := charges(t, r, "run", UseBilling, line("a", "n", "900", "USD", StateSource), line("b", "m", "900", "USD", StateSource), line("c", "m", "1", "USD", StateSource))
	if got := shown(out.Result); got != "a=1215000 KRW fee 0 total 1215000 quoted 1215000; b:held:awaiting_approval; c:held:awaiting_approval" {
		t.Fatalf("lines: %s", got)
	}
	if out.Held != 2 || len(out.Groups) != 1 || out.Groups[0].Need != "n" || out.Lines[1].Rate != nil || out.Lines[1].Amount != "" || out.Lines[2].Total != "" {
		t.Fatalf("held lines: %+v", out)
	}
	approveVersion(t, r, "usd", 2)
	if _, err := r.ConvertCharges("ws", "run", UseBilling, []Line{line("b", "m", "900", "USD", StateSource)}); kind(err) != "rejected" {
		t.Fatalf("a held line after the approval: %v", err)
	}
	if again := charges(t, r, "run", UseCorrection, line("b", "m", "900", "USD", StateSource)); again.Held != 1 || len(again.Groups) != 0 {
		t.Fatalf("a correction converted a held line: %+v", again)
	}
	prepare(t, r, "next", need("m", "USD", "KRW", "2026-11-12"))
	if got := groups(charges(t, r, "next", UseBilling, line("b", "m", "900", "USD", StateSource))); got != "m KRW lines 1 source 900 amounts 1215900 once 1215900 difference 0 fees 0 once 0 difference 0 total 1215900" {
		t.Fatalf("the new snapshot: %s", got)
	}
}

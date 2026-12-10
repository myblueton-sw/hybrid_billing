package demoload

import (
	"strings"
	"testing"
	"time"
)

func TestTheLoaderAcceptsOnlyLoopbackAddresses(t *testing.T) {
	for _, raw := range []string{"http://127.0.0.1:8820", "http://localhost:8820", "http://[::1]:8820/"} {
		if _, err := LoopbackURL(raw); err != nil {
			t.Errorf("%s: %v", raw, err)
		}
	}
	for _, raw := range []string{"https://127.0.0.1:8820", "http://192.0.2.10:8820", "http://example.invalid:8820", "http://127.0.0.1:8820/api", "http://user@127.0.0.1:8820", "127.0.0.1:8820"} {
		if _, err := LoopbackURL(raw); err == nil {
			t.Errorf("%s was accepted", raw)
		}
	}
}

func TestExactSumKeepsEveryDigit(t *testing.T) {
	for in, want := range map[string]string{"0.300001,-0.100001": "0.2", "-1,0.5": "-0.5", "1.10,2": "3.1", "0.5,-0.5": "0", "-0.000000000000000001": "-0.000000000000000001"} {
		if got, err := exactSum(strings.Split(in, ",")); err != nil || got != want {
			t.Errorf("%s: %s %v, want %s", in, got, err, want)
		}
	}
	for _, bad := range []string{"1e3", "0x10", "", "1.", ".5"} {
		if _, err := exactSum([]string{bad}); err == nil {
			t.Errorf("%q was summed", bad)
		}
	}
}

func TestParseFixtureRefusesMixedScopesAndMidMonthPeriods(t *testing.T) {
	d, err := BuildDataset(time.Date(2026, 12, 10, 0, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatal(err)
	}
	raw := string(d.Files[0].Raw)
	lines := strings.Split(strings.TrimSpace(raw), "\n")
	two := strings.Join(append(lines[:2:2], strings.Replace(lines[2], syntheticAccount+",", "999999999999,", 1)), "\n") + "\n"
	if _, err := parseFixture([]byte(two)); err == nil || !strings.Contains(err.Error(), "BillingAccountId") {
		t.Fatalf("two accounts: %v", err)
	}
	mid := strings.ReplaceAll(raw, ",2026-10-01T00:00:00Z,2026-11-01T00:00:00Z,", ",2026-10-02T00:00:00Z,2026-11-01T00:00:00Z,")
	if _, err := parseFixture([]byte(mid)); err == nil {
		t.Fatal("a period that does not start on the first day was accepted")
	}
}

func TestRunRefusesMissingOptions(t *testing.T) {
	base, _ := LoopbackURL("http://127.0.0.1:1")
	step := func(string, string) {}
	if err := Run(Options{Base: base, Today: time.Date(2026, 12, 15, 0, 0, 0, 0, time.UTC), Step: step}); err == nil {
		t.Error("a run without an origin was accepted")
	}
	if err := Run(Options{Origins: ConsoleOrigins, Step: step}); err == nil {
		t.Error("a run without an address was accepted")
	}
	if err := Remote(RemoteOptions{Base: base, Origins: ConsoleOrigins}); err == nil {
		t.Error("a remote run without a step reporter was accepted")
	}
	other, _ := LoopbackURL("http://127.0.0.1:1")
	other.Host = "192.0.2.10:8820"
	if err := Remote(RemoteOptions{Base: other, Origins: ConsoleOrigins, Step: step}); err == nil {
		t.Error("a remote run on a non-loopback address was accepted")
	}
}

func TestTheChargeableMonthIsTheFirstMonthAfterToday(t *testing.T) {
	for _, c := range []struct {
		today time.Time
		want  string
	}{
		{time.Date(2027, 3, 15, 12, 0, 0, 0, time.UTC), "2027-04"},
		{time.Date(2027, 1, 31, 23, 59, 0, 0, time.UTC), "2027-02"},
		{time.Date(2027, 12, 10, 0, 0, 0, 0, time.UTC), "2028-01"},
		{time.Date(2026, 12, 31, 23, 0, 0, 0, time.UTC), "2027-01"},
		{time.Date(2027, 5, 1, 0, 0, 0, 0, time.UTC), "2027-06"},
	} {
		d, err := BuildDataset(c.today)
		if err != nil {
			t.Fatal(err)
		}
		if got := d.Chargeable().Format("2006-01"); got != c.want || !d.Chargeable().After(c.today) {
			t.Errorf("%s: %s, want %s", c.today, got, c.want)
		}
	}
}

package demoload

import (
	"bytes"
	"os"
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

func TestTheBuiltInFixtureIsTheTestedDemoFile(t *testing.T) {
	tested, err := os.ReadFile("../../../tests/fixtures/focus/demo-1.2-2027-01.csv")
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(DemoFixture(), tested) {
		t.Fatal("the built-in fixture differs from tests/fixtures/focus/demo-1.2-2027-01.csv")
	}
}

func TestTheDemoFixtureGivesItsScopeAndExactTotal(t *testing.T) {
	raw := DemoFixture()
	fx, err := parseFixture(raw)
	if err != nil {
		t.Fatal(err)
	}
	if fx.account != "synthetic-account-a" || fx.currency != "USD" || fx.label() != "2027-01" || fx.nextMonth() != "2027-02-01" || fx.total != "0.200000000000000001" || fx.rows != 3 {
		t.Fatalf("%+v", fx)
	}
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
	two := strings.Replace(string(raw), "synthetic-account-a,synthetic-sub-a,USD,2027-01-01T00:00:00Z,2027-02-01T00:00:00Z,2027-01-01T00:00:00Z,2027-01-02T00:00:00Z,Usage,,SyntheticCompute,Compute,,synthetic-sku-fine",
		"synthetic-account-b,synthetic-sub-a,USD,2027-01-01T00:00:00Z,2027-02-01T00:00:00Z,2027-01-01T00:00:00Z,2027-01-02T00:00:00Z,Usage,,SyntheticCompute,Compute,,synthetic-sku-fine", 1)
	if _, err := parseFixture([]byte(two)); err == nil || !strings.Contains(err.Error(), "BillingAccountId") {
		t.Fatalf("two accounts: %v", err)
	}
	mid := strings.ReplaceAll(string(raw), ",2027-01-01T00:00:00Z,2027-02-01T00:00:00Z,", ",2027-01-02T00:00:00Z,2027-02-01T00:00:00Z,")
	if _, err := parseFixture([]byte(mid)); err == nil {
		t.Fatal("a period that does not start on the first day was accepted")
	}
}

func TestRunRefusesAStartedPeriodAndMissingOptions(t *testing.T) {
	base, _ := LoopbackURL("http://127.0.0.1:1")
	step := func(string, string) {}
	for _, day := range []time.Time{time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC), time.Date(2027, 3, 4, 5, 0, 0, 0, time.UTC)} {
		if err := Run(Options{Base: base, Origins: ConsoleOrigins, Fixture: DemoFixture(), Today: day, Step: step}); err == nil || !strings.Contains(err.Error(), "must start after today") {
			t.Errorf("%s: %v", day, err)
		}
	}
	if err := Run(Options{Base: base, Today: time.Date(2026, 12, 15, 0, 0, 0, 0, time.UTC), Step: step}); err == nil {
		t.Error("a run without an origin was accepted")
	}
}

func TestTheBuiltInFixtureMovesToTheFirstMonthAfterToday(t *testing.T) {
	for _, c := range []struct {
		today                      time.Time
		label, start, end, nextDay string
	}{
		{time.Date(2027, 3, 15, 12, 0, 0, 0, time.UTC), "2027-04", "2027-04-01T00:00:00Z", "2027-05-01T00:00:00Z", "2027-04-02T00:00:00Z"},
		{time.Date(2027, 1, 31, 23, 59, 0, 0, time.UTC), "2027-02", "2027-02-01T00:00:00Z", "2027-03-01T00:00:00Z", "2027-02-02T00:00:00Z"},
		{time.Date(2027, 12, 10, 0, 0, 0, 0, time.UTC), "2028-01", "2028-01-01T00:00:00Z", "2028-02-01T00:00:00Z", "2028-01-02T00:00:00Z"},
		{time.Date(2026, 12, 31, 23, 0, 0, 0, time.UTC), "2027-01", "2027-01-01T00:00:00Z", "2027-02-01T00:00:00Z", "2027-01-02T00:00:00Z"},
		{time.Date(2027, 5, 1, 0, 0, 0, 0, time.UTC), "2027-06", "2027-06-01T00:00:00Z", "2027-07-01T00:00:00Z", "2027-06-02T00:00:00Z"},
		{time.Date(2026, 11, 16, 9, 0, 0, 0, time.UTC), "2026-12", "2026-12-01T00:00:00Z", "2027-01-01T00:00:00Z", "2026-12-02T00:00:00Z"},
	} {
		raw := ShiftedFixture(c.today)
		fx, err := parseFixture(raw)
		if err != nil {
			t.Fatalf("%s: %v", c.today, err)
		}
		if fx.label() != c.label || fx.total != "0.200000000000000001" || fx.rows != 3 || fx.account != "synthetic-account-a" || !fx.period.After(c.today.Truncate(24*time.Hour)) {
			t.Errorf("%s: %+v", c.today, fx)
		}
		for _, row := range strings.Split(strings.TrimSpace(string(raw)), "\n")[1:] {
			if !strings.Contains(row, ","+c.start+","+c.end+","+c.start+","+c.nextDay+",") {
				t.Errorf("%s: row %s", c.today, row)
			}
		}
		if strings.Count(string(raw), "T00:00:00Z") != strings.Count(string(DemoFixture()), "T00:00:00Z") {
			t.Errorf("%s: date count changed", c.today)
		}
	}
	if !bytes.Equal(DemoFixture(), demoFixture) {
		t.Fatal("shifting changed the embedded bytes")
	}
}

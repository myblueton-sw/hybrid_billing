package commitment

import (
	"errors"
	"strings"
	"testing"
)

type fakeCompleteness struct {
	answers map[string]CompletenessAnswer
	fail    bool
	asked   []string
}

func (f *fakeCompleteness) Effective(workspace, countKey string) (CompletenessAnswer, error) {
	f.asked = append(f.asked, workspace+"/"+countKey)
	if f.fail {
		return CompletenessAnswer{}, errors.New("down")
	}
	return f.answers[workspace+"/"+countKey], nil
}

type fakeReconciliation struct {
	answers map[string]ReconcileAnswer
	fail    bool
	asked   []string
}

func (f *fakeReconciliation) Ready(workspace, provider, payer, month, currency string) (ReconcileAnswer, error) {
	key := strings.Join([]string{workspace, provider, payer, month, currency}, "/")
	f.asked = append(f.asked, key)
	if f.fail {
		return ReconcileAnswer{}, errors.New("down")
	}
	return f.answers[key], nil
}

type fakeUsage struct {
	answers map[string]UsageAnswer
	fail    bool
	asked   []string
	limits  []int
	during  func()
}

func (f *fakeUsage) Rows(workspace, provider, payer, month string, limit int) (UsageAnswer, error) {
	if f.during != nil {
		during := f.during
		f.during = nil
		during()
	}
	key := strings.Join([]string{workspace, provider, payer, month}, "/")
	f.asked = append(f.asked, key)
	f.limits = append(f.limits, limit)
	if f.fail {
		return UsageAnswer{}, errors.New("down")
	}
	return f.answers[key], nil
}

func TestTheCompletenessPortAnswerIsFormedAndScoped(t *testing.T) {
	r := open(t)
	fake := &fakeCompleteness{answers: map[string]CompletenessAnswer{
		"ws/count-1":    {Found: true, Counted: true, Usable: true, Run: "run-1", Manifest: "m-1"},
		"ws/count-2":    {Found: true, Counted: true, Usable: false, Run: "run-2", Manifest: "m-2"},
		"ws/broken":     {Found: true, Counted: true, Usable: true, Run: "", Manifest: "m-1"},
		"ws/unlisted":   {Found: true, Counted: true, Usable: true, Run: "run-1", Manifest: ""},
		"ws/ghost":      {Found: false, Run: "run-9"},
		"other/count-1": {Found: true, Counted: true, Usable: true, Run: "run-x", Manifest: "m-x"},
	}}
	ports := Ports{Completeness: fake}
	got, err := r.askCompleteness(ports, "ws", "count-1")
	if err != nil || got.Run != "run-1" || !got.Usable {
		t.Fatalf("count-1: %+v %v", got, err)
	}
	if got, err := r.askCompleteness(ports, "ws", "count-2"); err != nil || got.Usable {
		t.Fatalf("an unusable run is answered, not hidden: %+v %v", got, err)
	}
	if got, err := r.askCompleteness(ports, "ws", "absent"); err != nil || got.Found {
		t.Fatalf("absent: %+v %v", got, err)
	}
	for _, key := range []string{"broken", "unlisted", "ghost"} {
		if _, err := r.askCompleteness(ports, "ws", key); !errors.Is(err, ErrUnavailable) {
			t.Fatalf("%s: %v", key, err)
		}
	}
	if got, err := r.askCompleteness(ports, "other", "count-1"); err != nil || got.Run != "run-x" {
		t.Fatalf("the workspace is passed: %+v %v", got, err)
	}
	fake.asked = nil
	fake.fail = true
	if _, err := r.askCompleteness(ports, "ws", "count-1"); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("down: %v", err)
	}
	if _, err := r.askCompleteness(Ports{}, "ws", "count-1"); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("no port: %v", err)
	}
	if _, err := r.askCompleteness(ports, "", "count-1"); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("no workspace: %v", err)
	}
	for _, asked := range fake.asked {
		if !strings.HasPrefix(asked, "ws/") {
			t.Fatalf("asked outside the workspace: %s", asked)
		}
	}
}

func TestTheReconciliationPortAnswerIsFormed(t *testing.T) {
	r := open(t)
	key := "ws/aws/payer-1/2026-03/USD"
	fake := &fakeReconciliation{answers: map[string]ReconcileAnswer{}}
	ports := Ports{Reconciliation: fake}
	ask := func() (ReconcileAnswer, error) {
		return r.askReconciliation(ports, "ws", "aws", "payer-1", "2026-03", "USD")
	}
	fake.answers[key] = ReconcileAnswer{Ready: true, Runs: []ReconcileRun{{ID: "rc-2", Verdict: "matched"}, {ID: "rc-1", Verdict: "matched"}},
		PurchaseLines: []PurchaseLine{{Category: "commitment_purchase", Amount: "1199.990", Currency: "USD"}}}
	got, err := ask()
	if err != nil || got.Runs[0].ID != "rc-1" || got.PurchaseLines[0].Amount != "1199.99" {
		t.Fatalf("formed: %+v %v", got, err)
	}
	fake.answers[key] = ReconcileAnswer{}
	if got, err := ask(); err != nil || got.Ready || got.Runs == nil || got.PurchaseLines == nil {
		t.Fatalf("not ready: %+v %v", got, err)
	}
	for i, bad := range []ReconcileAnswer{
		{Ready: true},
		{Ready: true, Runs: []ReconcileRun{{ID: "rc-1", Verdict: "matched"}, {ID: "rc-1", Verdict: "matched"}}},
		{Ready: true, Runs: []ReconcileRun{{ID: "rc-1"}}},
		{Ready: true, Runs: []ReconcileRun{{ID: "rc-1", Verdict: "matched"}}, PurchaseLines: []PurchaseLine{{Category: "commitment_purchase", Amount: "", Currency: "USD"}}},
		{Ready: true, Runs: []ReconcileRun{{ID: "rc-1", Verdict: "matched"}}, PurchaseLines: []PurchaseLine{{Category: "commitment_purchase", Amount: "-1", Currency: "USD"}}},
		{Ready: true, Runs: []ReconcileRun{{ID: "rc-1", Verdict: "matched"}}, PurchaseLines: []PurchaseLine{{Category: "commitment_purchase", Amount: "1", Currency: "usd"}}},
		{Ready: true, Runs: []ReconcileRun{{ID: "rc-1", Verdict: "matched"}}, PurchaseLines: []PurchaseLine{{Amount: "1", Currency: "USD"}}},
	} {
		fake.answers[key] = bad
		if _, err := ask(); !errors.Is(err, ErrUnavailable) {
			t.Fatalf("bad %d: %v", i, err)
		}
	}
	fake.fail = true
	if _, err := ask(); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("down: %v", err)
	}
	if _, err := r.askReconciliation(ports, "ws", "aws", "payer-1", "2026-03", "usd"); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("currency: %v", err)
	}
	if _, err := r.askReconciliation(Ports{}, "ws", "aws", "payer-1", "2026-03", "USD"); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("no port: %v", err)
	}
	for _, asked := range fake.asked {
		if asked != key {
			t.Fatalf("asked %s", asked)
		}
	}
}

func TestTheUsagePortNeverReadsAMissingCostAsZero(t *testing.T) {
	r := open(t)
	key := "ws/aws/payer-1/2026-03"
	fake := &fakeUsage{answers: map[string]UsageAnswer{}}
	ports := Ports{Usage: fake}
	ask := func() (UsageRows, error) { return r.askUsage(ports, "ws", "aws", "payer-1", "2026-03") }
	fake.answers[key] = UsageAnswer{CountKey: "count-u", Run: "run-u", Manifest: "m-u", Rows: []UsageRow{
		{Key: "u-2", ListCost: "", Commitment: "ri-1"},
		{Key: "u-1", ListCost: "10.50", Commitment: "ri-1"},
		{Key: "u-3", ListCost: "0", Commitment: ""},
	}}
	got, err := ask()
	if err != nil {
		t.Fatal(err)
	}
	if got.Rows[0].Key != "u-1" || got.Rows[0].ListCost != "10.5" || got.Rows[1].ListCost != "" || got.Rows[2].ListCost != "0" {
		t.Fatalf("rows: %+v", got.Rows)
	}
	if strings.Join(got.NotProvided, ",") != "u-2" || strings.Join(got.Unreferenced, ",") != "u-3" || got.CountKey != "count-u" || got.Run != "run-u" || got.Manifest != "m-u" {
		t.Fatalf("answer: %+v", got)
	}
	fake.answers[key] = UsageAnswer{CountKey: "count-u", Run: "run-u", Manifest: "m-u"}
	if got, err := ask(); err != nil || got.Rows == nil || got.NotProvided == nil || got.Unreferenced == nil {
		t.Fatalf("no rows: %+v %v", got, err)
	}
	for i, bad := range []UsageAnswer{
		{Run: "run-u", Manifest: "m-u"},
		{CountKey: "count-u", Manifest: "m-u"},
		{CountKey: "count-u", Run: "run-u"},
		{CountKey: "count-u", Run: "run-u", Manifest: "m-u", Rows: []UsageRow{{Key: "u-1", ListCost: "1"}, {Key: "u-1", ListCost: "2"}}},
		{CountKey: "count-u", Run: "run-u", Manifest: "m-u", Rows: []UsageRow{{Key: "", ListCost: "1"}}},
		{CountKey: "count-u", Run: "run-u", Manifest: "m-u", Rows: []UsageRow{{Key: "u-1", ListCost: "-1"}}},
		{CountKey: "count-u", Run: "run-u", Manifest: "m-u", Rows: []UsageRow{{Key: "u-1", ListCost: "x"}}},
		{CountKey: "count-u", Run: "run-u", Manifest: "m-u", Rows: []UsageRow{{Key: "u-1", ListCost: "1", Commitment: "bad id"}}},
	} {
		fake.answers[key] = bad
		if _, err := ask(); !errors.Is(err, ErrUnavailable) {
			t.Fatalf("bad %d: %v", i, err)
		}
	}
	fake.answers[key] = UsageAnswer{CountKey: "count-u", Run: "run-u", Manifest: "m-u", Truncated: true}
	if _, err := ask(); !errors.Is(err, ErrLimit) {
		t.Fatalf("truncated: %v", err)
	}
	if fake.limits[0] != defaultUsageRows {
		t.Fatalf("limit passed: %v", fake.limits)
	}
	fake.fail = true
	if _, err := ask(); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("down: %v", err)
	}
	if _, err := r.askUsage(Ports{}, "ws", "aws", "payer-1", "2026-03"); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("no port: %v", err)
	}
	if _, err := r.askUsage(ports, "ws", "aws", "payer-1", "2026-13"); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("month: %v", err)
	}
	for _, asked := range fake.asked {
		if asked != key {
			t.Fatalf("asked %s", asked)
		}
	}
}

func TestTheUsageRowsLimitIsEnforcedOnTheAnswer(t *testing.T) {
	limits := testLimits()
	limits.UsageRows = 2
	r, err := NewRegistry(testProfile(t), limits, (&testClock{now: start}).read)
	if err != nil {
		t.Fatal(err)
	}
	fake := &fakeUsage{answers: map[string]UsageAnswer{"ws/aws/payer-1/2026-03": {CountKey: "c", Run: "r", Manifest: "m",
		Rows: []UsageRow{{Key: "u-1", ListCost: "1"}, {Key: "u-2", ListCost: "1"}, {Key: "u-3", ListCost: "1"}}}}}
	if _, err := r.askUsage(Ports{Usage: fake}, "ws", "aws", "payer-1", "2026-03"); !errors.Is(err, ErrLimit) {
		t.Fatalf("over the limit: %v", err)
	}
	if fake.limits[0] != 2 {
		t.Fatalf("limit passed: %v", fake.limits)
	}
	limits.UsageRows = -1
	if _, err := NewRegistry(testProfile(t), limits, (&testClock{now: start}).read); err == nil {
		t.Fatal("negative usage rows limit accepted")
	}
}

func TestTheInputAndPortSourcesHaveNoFloatingPointOrComments(t *testing.T) {
	for _, file := range []string{"inputs.go", "ports.go", "snapshot.go", "prepare.go", "release.go", "dismissal.go"} {
		body := readSource(file)
		if body == "" {
			t.Fatalf("%s not read", file)
		}
		for _, word := range []string{"float", "Float", "big.Rat", "//", "/*", "1e"} {
			if strings.Contains(body, word) {
				t.Errorf("%s contains %q", file, word)
			}
		}
	}
}

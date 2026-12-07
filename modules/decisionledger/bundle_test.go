package decisionledger

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"slices"
	"strings"
	"testing"
	"time"
)

func bundleSamples() map[string]Decision {
	ws := "sample-workspace"
	return map[string]Decision{
		BundleIssueIntent: {Workspace: ws, Decision: BundleIssueIntent, Target: "bundle-1", RequestedBy: "user-a", Bundle: BundleApprover, Recipient: "user-b",
			Grants: []string{"bundle-1-confirm_input-user-b", "bundle-1-confirm_input-console"}, NotBefore: start, NotAfter: start.Add(24 * time.Hour), Origin: BundleOriginGrant},
		BundleIssueConfirmed: {Workspace: ws, Decision: BundleIssueConfirmed, Target: "bundle-1", IntentSequence: 1},
		BundleIssueAborted:   {Workspace: ws, Decision: BundleIssueAborted, Target: "bundle-1", IntentSequence: 1},
	}
}

func TestBundleKindsAreValidatedPerKind(t *testing.T) {
	samples := bundleSamples()
	if len(samples) != len(bundleKinds) || !BundleKind(BundleIssueIntent) || BundleKind(RevokeGrant) || BundleKind(IncreaseIntent) || IdentityKind(BundleIssueIntent) {
		t.Fatalf("%d samples for %d kinds", len(samples), len(bundleKinds))
	}
	for kind, d := range samples {
		rec := lineFor(d)
		rec.Seq = 5
		if !rec.shaped() || rec.format() != FormatV3 {
			t.Errorf("%s sample is not shaped", kind)
		}
	}
	renewal := samples[BundleIssueIntent]
	renewal.Origin, renewal.Renews = BundleOriginRenewal, "bundle-9"
	for name, c := range map[string]struct {
		d  Decision
		ok bool
	}{
		"a renewal":                    {renewal, true},
		"an activation":                {with(samples[BundleIssueIntent], func(d *Decision) { d.Origin = BundleOriginActivation }), true},
		"an unknown bundle":            {with(samples[BundleIssueIntent], func(d *Decision) { d.Bundle = "everything" }), false},
		"no recipient":                 {with(samples[BundleIssueIntent], func(d *Decision) { d.Recipient = "" }), false},
		"no granter":                   {with(samples[BundleIssueIntent], func(d *Decision) { d.RequestedBy = "" }), false},
		"no grants":                    {with(samples[BundleIssueIntent], func(d *Decision) { d.Grants = nil }), false},
		"a repeated grant":             {with(samples[BundleIssueIntent], func(d *Decision) { d.Grants = []string{"g", "g"} }), false},
		"the issue as a grant":         {with(samples[BundleIssueIntent], func(d *Decision) { d.Grants = []string{"bundle-1"} }), false},
		"too many grants":              {with(samples[BundleIssueIntent], func(d *Decision) { d.Grants = manyIDs(BundleGrantLimit + 1) }), false},
		"an empty window":              {with(samples[BundleIssueIntent], func(d *Decision) { d.NotAfter = d.NotBefore }), false},
		"no start":                     {with(samples[BundleIssueIntent], func(d *Decision) { d.NotBefore = time.Time{} }), false},
		"an unknown origin":            {with(samples[BundleIssueIntent], func(d *Decision) { d.Origin = "gift" }), false},
		"a renewal without its issue":  {with(samples[BundleIssueIntent], func(d *Decision) { d.Origin = BundleOriginRenewal }), false},
		"a grant naming a renewal":     {with(samples[BundleIssueIntent], func(d *Decision) { d.Renews = "bundle-9" }), false},
		"a renewal of itself":          {with(renewal, func(d *Decision) { d.Renews = d.Target }), false},
		"a malformed issue":            {with(samples[BundleIssueIntent], func(d *Decision) { d.Target = "bundle-01" }), false},
		"a foreign issue prefix":       {with(samples[BundleIssueIntent], func(d *Decision) { d.Target = "grant-1" }), false},
		"an intent with a version":     {with(samples[BundleIssueIntent], func(d *Decision) { d.TargetVersion = 1 }), false},
		"an intent with a role":        {with(samples[BundleIssueIntent], func(d *Decision) { d.Role = "administrator" }), false},
		"an intent with a request":     {with(samples[BundleIssueIntent], func(d *Decision) { d.Request = "r" }), false},
		"an intent with a sequence":    {with(samples[BundleIssueIntent], func(d *Decision) { d.IntentSequence = 1 }), false},
		"a confirmation with a bundle": {with(samples[BundleIssueConfirmed], func(d *Decision) { d.Bundle = BundleApprover }), false},
		"a confirmation with a user":   {with(samples[BundleIssueConfirmed], func(d *Decision) { d.RequestedBy = "user-a" }), false},
		"a confirmation of nothing":    {with(samples[BundleIssueConfirmed], func(d *Decision) { d.IntentSequence = 0 }), false},
		"a confirmation ahead":         {with(samples[BundleIssueAborted], func(d *Decision) { d.IntentSequence = 5 }), false},
		"a revocation with a bundle":   {with(sample("1"), func(d *Decision) { d.Bundle = BundleApprover }), false},
		"an identity line with grants": {with(identitySamples()[SuspendUser], func(d *Decision) { d.Grants = []string{"g"} }), false},
	} {
		rec := lineFor(c.d)
		rec.Seq = 5
		if rec.shaped() != c.ok {
			t.Errorf("%s: shaped %v", name, !c.ok)
		}
	}
}

func with(d Decision, change func(*Decision)) Decision {
	d.Grants = append([]string(nil), d.Grants...)
	change(&d)
	return d
}

func manyIDs(n int) []string {
	out := []string{}
	for i := 0; i < n; i++ {
		out = append(out, "g-"+strings.Repeat("x", i+1))
	}
	return out
}

func TestBundleLinesRoundTripAndReopen(t *testing.T) {
	o := options(t)
	l := must(t, o)
	commit(t, l, "a")
	samples := bundleSamples()
	intent, err := l.Commit(samples[BundleIssueIntent])
	if err != nil {
		t.Fatal(err)
	}
	confirmed := samples[BundleIssueConfirmed]
	confirmed.IntentSequence = intent.Sequence
	if _, err := l.Commit(confirmed); err != nil {
		t.Fatal(err)
	}
	early := samples[BundleIssueAborted]
	early.IntentSequence = intent.Sequence + 5
	if _, err := l.Commit(early); err == nil {
		t.Error("an abort ahead of its intent was accepted")
	}
	check := func(name string, got []Record) {
		t.Helper()
		if len(got) != 3 {
			t.Fatalf("%s: %d records", name, len(got))
		}
		d := got[1].Decision
		want := samples[BundleIssueIntent]
		if d.Bundle != want.Bundle || d.Recipient != want.Recipient || !slices.Equal(d.Grants, want.Grants) || !d.NotBefore.Equal(want.NotBefore) ||
			!d.NotAfter.Equal(want.NotAfter) || d.Origin != want.Origin || d.RequestedBy != want.RequestedBy || got[2].Decision.IntentSequence != intent.Sequence {
			t.Errorf("%s: %+v", name, got)
		}
		got[1].Decision.Grants[0] = "changed"
	}
	check("live", l.Decisions())
	check("live again", l.Decisions())
	l.Close()
	parts := lines(t, o)
	var head struct {
		V int `json:"v"`
	}
	for i, want := range []int{FormatV1, FormatV1, FormatV3, FormatV3} {
		if json.Unmarshal(bytes.TrimSuffix(parts[i], []byte("\n")), &head) != nil || head.V != want {
			t.Errorf("line %d version %d", i+1, head.V)
		}
	}
	if bytes.Contains(parts[1], []byte(`"bundle"`)) || bytes.Contains(parts[1], []byte(`"grants"`)) {
		t.Error("a revocation line carries bundle fields")
	}
	again := must(t, o)
	check("reopened", again.Decisions())
	again.Close()
	data, _ := os.ReadFile(ledgerPath(o))
	rewrite(t, o, [][]byte{parts[0], parts[1], bytes.Replace(parts[2], []byte(`"v":3`), []byte(`"v":4`), 1)})
	if _, err := Open(o); !errors.Is(err, ErrFormatNewer) {
		t.Errorf("a later bundle line: %v", err)
	}
	rewrite(t, o, [][]byte{data})
}

func TestBundleBatchesKeepTheirGrants(t *testing.T) {
	l := must(t, options(t))
	defer l.Close()
	intent := bundleSamples()[BundleIssueIntent]
	if _, err := l.CommitBatch([]Decision{intent}); err != nil {
		t.Fatal(err)
	}
	if got := l.Decisions(); len(got) != 1 || !slices.Equal(got[0].Decision.Grants, intent.Grants) {
		t.Errorf("%+v", got)
	}
}

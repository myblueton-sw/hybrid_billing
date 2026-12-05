package sharedpool

import (
	"errors"
	"fmt"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/myblueton-sw/hybrid_billing/packages/primitives/decimal"
)

var start = time.Date(2026, 11, 13, 9, 0, 0, 0, time.UTC)

const day = 24 * time.Hour

type testClock struct{ at time.Time }

func (c *testClock) read() time.Time { return c.at }

func (c *testClock) advance(d time.Duration) { c.at = c.at.Add(d) }

func profileOf(t testing.TB, whole, scale, intermediate int) decimal.Profile {
	t.Helper()
	made, err := decimal.NewProfile(decimal.ProfileSpec{ID: "synthetic", Revision: "1", InputIntegerDigits: whole, InputScale: scale, ResultIntegerDigits: whole, ResultScale: scale, IntermediateDigits: intermediate})
	if err != nil {
		t.Fatal(err)
	}
	return made
}

func testLimits() Limits {
	return Limits{Pools: 3, Versions: 6, Runs: 8, Chunks: 4, ChunkWeights: 4, Targets: 8, Page: 4, MaxPeriod: 40 * day, Intermediate: 40}
}

type harness struct {
	t     testing.TB
	r     *Registry
	clock *testClock
}

func newHarness(t testing.TB, change func(*Limits)) *harness {
	t.Helper()
	limits := testLimits()
	if change != nil {
		change(&limits)
	}
	clock := &testClock{at: start}
	r, err := NewRegistry(limits, profileOf(t, 12, 4, 40), clock.read)
	if err != nil {
		t.Fatal(err)
	}
	return &harness{t: t, r: r, clock: clock}
}

func month(number int) (time.Time, time.Time) {
	return time.Date(2026, time.Month(number), 1, 0, 0, 0, 0, time.UTC), time.Date(2026, time.Month(number+1), 1, 0, 0, 0, 0, time.UTC)
}

func capped(version, monthNumber int, amount, capacity string) Spec {
	from, to := month(monthNumber)
	spec := Spec{WorkspaceID: "ws1", Pool: "shared-1", Version: version, Currency: "KRW", PeriodStart: from, PeriodEnd: to, Amount: amount, Quantum: "1", Capacity: capacity, Denominator: ByWeights, ResidualBearer: MSP}
	if capacity != "" {
		spec.Denominator = ByCapacity
	}
	return spec
}

func w(target string, bearer Bearer, weight string) Weight {
	return Weight{Target: target, Bearer: bearer, Weight: weight}
}

var shown = Approval{Approver: "publisher"}

func (h *harness) pool(spec Spec) {
	h.t.Helper()
	if err := h.r.OpenPool(spec, "opener"); err != nil {
		h.t.Fatalf("pool %d: %v", spec.Version, err)
	}
	if len(spec.Steps) == 0 {
		if err := h.r.ApproveVersion(spec.WorkspaceID, spec.Pool, spec.Version, "approver"); err != nil {
			h.t.Fatalf("approve %d: %v", spec.Version, err)
		}
	}
}

func (h *harness) settled(version int, id string, settlement Settlement) (State, error) {
	h.t.Helper()
	if _, err := h.r.ProposeSettle("ws1", "shared-1", version, id, settlement, "proposer"); err != nil {
		return "", err
	}
	return h.r.ApproveSettle("ws1", "shared-1", version, id, "checker")
}

func (h *harness) approved(version int, id string) Approval {
	h.t.Helper()
	digest, err := h.r.Review("ws1", "shared-1", version, id, "reviewer")
	if err != nil {
		h.t.Fatalf("review %s: %v", id, err)
	}
	return Approval{Approver: "reviewer", Digest: digest}
}

func (h *harness) run(version int, id string, purpose Purpose, chunks int) {
	h.t.Helper()
	if state, err := h.r.StartRun("ws1", "shared-1", version, RunSpec{ID: id, Purpose: purpose, Chunks: chunks}, "starter"); err != nil || state != Staging {
		h.t.Fatalf("run %s: %v %v", id, state, err)
	}
}

func (h *harness) stage(version int, id string, position int, weights ...Weight) {
	h.t.Helper()
	if state, err := h.r.StageChunk("ws1", "shared-1", version, id, position, weights, "starter"); err != nil || state != Staging {
		h.t.Fatalf("chunk %d of %s: %v %v", position, id, state, err)
	}
}

func (h *harness) seal(version int, id string) State {
	h.t.Helper()
	state, err := h.r.Seal("ws1", "shared-1", version, id, "starter")
	if err != nil {
		h.t.Fatalf("seal %s: %v", id, err)
	}
	return state
}

func (h *harness) publish(version int, id string) {
	h.t.Helper()
	view := h.view(version, id)
	approval := shown
	switch {
	case view.WasPublished:
		approval = view.Approval
	case view.Purpose == Chargeback:
		approval = h.approved(version, id)
	}
	if state, err := h.r.Publish("ws1", "shared-1", version, id, approval); err != nil || state != Published {
		h.t.Fatalf("publish %s: %v %v", id, state, err)
	}
}

func (h *harness) whole(version int, id string, purpose Purpose, weights ...Weight) {
	h.t.Helper()
	h.run(version, id, purpose, 1)
	h.stage(version, id, 1, weights...)
	if state := h.seal(version, id); state != Sealed {
		h.t.Fatalf("%s is %s", id, state)
	}
	h.publish(version, id)
}

func (h *harness) view(version int, id string) RunView {
	h.t.Helper()
	view, err := h.r.Run("ws1", "shared-1", version, id)
	if err != nil {
		h.t.Fatal(err)
	}
	return view
}

func shareText(shares []Share) string {
	var parts []string
	for _, share := range shares {
		mark := ""
		if share.Residual {
			mark = "/residual"
		}
		step := ""
		if share.Step != "" {
			step = string(share.Step) + "/"
		}
		parts = append(parts, fmt.Sprintf("%s%s=%s(%s/%s%s)", step, share.Target, share.Amount, share.Bearer, share.Weight, mark))
	}
	return strings.Join(parts, " ")
}

func (h *harness) shares(version int, id string) string {
	h.t.Helper()
	var all []Share
	after := ""
	for {
		page, err := h.r.Shares("ws1", "shared-1", version, id, after, h.r.limits.Page)
		if err != nil {
			h.t.Fatal(err)
		}
		all = append(all, page.Items...)
		if !page.More {
			return shareText(all)
		}
		after = page.Items[len(page.Items)-1].Key()
	}
}

func sums(view RunView) string {
	var parts []string
	for class, sum := range view.ByBearer {
		parts = append(parts, fmt.Sprintf("%s=%s", class, sum))
	}
	sort.Strings(parts)
	text := fmt.Sprintf("%s amount=%s denominator=%s", view.State, view.Amount, view.Denominator)
	if view.Residual != "" {
		text += fmt.Sprintf(" residual=%s(%s)", view.Residual, view.ResidualReason)
	}
	return text + " " + strings.Join(parts, " ")
}

func (r *Registry) dump() string {
	r.mu.Lock()
	defer r.mu.Unlock()
	var out []string
	for ws, pools := range r.workspaces {
		for name, home := range pools {
			var charged []string
			for _, held := range home.charged {
				charged = append(charged, fmt.Sprintf("%d/%s", held.home.spec.Version, held.spec.ID))
			}
			sort.Strings(charged)
			out = append(out, fmt.Sprintf("pool %s/%s sequence=%d versions=%d charged=%v", ws, name, home.sequence, len(home.versions), charged))
			for number, held := range home.versions {
				out = append(out, fmt.Sprintf("version %s/%s/%06d %s runs=%d by=%s/%s", ws, name, number, held.print, len(held.runs), held.opener, held.approver))
				for id, made := range held.runs {
					var chunks []string
					for at, part := range made.chunks {
						chunks = append(chunks, fmt.Sprintf("%s/%d:%s", at.step, at.position, part.print))
					}
					sort.Strings(chunks)
					alternative := fmt.Sprintf("%+v/%+v/%+v/%s/%s/%+v/%d", made.pending, made.order, made.review, made.starter, made.withdrawer, made.supersededBy, made.active)
					out = append(out, fmt.Sprintf("run %s/%s/%06d/%s %+v %s judged=%v published=%v %v targets=%d hold=%s sum=%s den=%s alt=%s %+v %s %s %v res=%s/%s %s %s step=%s digest=%s views=%+v totals=%+v", ws, name, number, id, made.spec, made.state, made.judged, made.published, chunks,
						len(made.targets), made.hold, made.weightSum, made.denominator, alternative, made.approval, made.reason, shareText(made.shares), made.byBearer, made.residual, made.residualWhy, made.started.Format(time.RFC3339), made.changed.Format(time.RFC3339), made.holdStep, made.digest, made.views, made.totals))
				}
			}
		}
	}
	for ws, ledger := range r.uses {
		for consumer, taken := range ledger.Consumers {
			for _, use := range taken {
				out = append(out, fmt.Sprintf("use %s/%v %+v", ws, consumer, *use))
			}
		}
		for key, use := range ledger.Keys {
			out = append(out, fmt.Sprintf("key %s/%+v=%v", ws, key, use.Consumer))
		}
		for consumer, actor := range ledger.Proposals {
			out = append(out, fmt.Sprintf("proposal %s/%v=%s", ws, consumer, actor))
		}
	}
	sort.Strings(out)
	return strings.Join(out, "\n")
}

func (h *harness) unchanged(before, what string) {
	h.t.Helper()
	if after := h.r.dump(); after != before {
		h.t.Fatalf("%s wrote:\n%s\n---\n%s", what, before, after)
	}
}

func wantErr(t testing.TB, err, want error, what string) {
	t.Helper()
	if !errors.Is(err, want) {
		t.Fatalf("%s: got %v, want %v", what, err, want)
	}
}

func second[T any](_ T, err error) error { return err }

func alter[T any](base T, apply func(*T)) T {
	apply(&base)
	return base
}

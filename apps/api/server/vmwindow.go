package server

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"strconv"
	"time"

	"github.com/myblueton-sw/hybrid_billing/modules/connectors"
	"github.com/myblueton-sw/hybrid_billing/modules/intake"
	"github.com/myblueton-sw/hybrid_billing/modules/vcentersim"
	"github.com/myblueton-sw/hybrid_billing/modules/vmhistory"
)

const (
	vmDay          = 24 * time.Hour
	vmMarkerExpiry = "window_expired"
)

type vmPlan struct {
	stream     vmhistory.Stream
	from       time.Time
	to         time.Time
	day        time.Time
	collection string
	rebased    bool
}

func (p vmPlan) cursor() string { return p.from.UTC().Format(time.RFC3339) }

func (p vmPlan) next() string {
	if !p.to.Before(p.day.Add(vmDay)) {
		return ""
	}
	return p.to.UTC().Format(time.RFC3339)
}

func (p vmPlan) windowID() string {
	return string(p.stream) + "-" + strconv.FormatInt(p.from.Unix(), 10)
}

func (p vmPlan) artifactID() string {
	return "vmw-" + p.collection + "-" + strconv.FormatInt(p.from.Unix(), 10)
}

func windowSize(stream vmhistory.Stream) time.Duration {
	if stream == vmhistory.StreamInventory {
		return vmInventoryWindow
	}
	return vmQueryWindow
}

func dayCollectionID(connection string, stream vmhistory.Stream, day time.Time, attempt int) string {
	sum := sha256.Sum256([]byte(connection))
	return vmDayPrefix + hex.EncodeToString(sum[:8]) + "-" + string(stream) + "-" + day.UTC().Format("20060102") + "-" + strconv.Itoa(attempt)
}

func ceilDay(at time.Time) time.Time {
	day := at.UTC().Truncate(vmDay)
	if day.Before(at) {
		day = day.Add(vmDay)
	}
	return day
}

type vmFetched struct {
	raw     []byte
	rows    int64
	expired bool
	assets  []vmhistory.SourceAsset
	samples []vmhistory.SourceSample
	records []int
	stop    string
}

func (x *vmRun) stream(ctx context.Context, stream vmhistory.Stream) vmStreamResult {
	got := vmStreamResult{Stream: stream}
	for {
		var plan vmPlan
		x.locked(func() { plan, got.Stopped = x.plan(stream, &got) })
		if got.Stopped != "" {
			return got
		}
		window := x.fetch(ctx, plan)
		if window.stop != "" {
			got.Stopped = window.stop
			return got
		}
		x.locked(func() { got.Stopped = x.apply(plan, window, &got) })
		if got.Stopped != "" {
			return got
		}
	}
}

func (x *vmRun) plan(stream vmhistory.Stream, got *vmStreamResult) (vmPlan, string) {
	s := x.v.s
	registry := s.vmHistory.registry
	from := ceilDay(x.binding.From)
	held, err := registry.CheckpointOf(x.req.Workspace, x.source, stream)
	rebased := false
	switch {
	case err == nil:
		from = held.To
		got.Through = held.To
		if stop := x.finish(held.Collection, got); stop != "" {
			return vmPlan{}, stop
		}
		if day, again := x.recollect(held.Collection); again {
			from = day
		}
		if start := ceilDay(x.binding.From); from.Before(start) {
			from = start
		}
		rebased = !from.Equal(held.To)
	case !errors.Is(err, vmhistory.ErrNotFound):
		return vmPlan{}, vmRegistryRefusal(err).(collectRefusal).Reason
	}
	plan := vmPlan{stream: stream, from: from, to: from.Add(windowSize(stream)), day: from.UTC().Truncate(vmDay), rebased: rebased}
	switch {
	case !x.binding.To.IsZero() && plan.day.Add(vmDay).After(x.binding.To):
		return vmPlan{}, vmOutside
	case plan.to.After(s.clock().Add(-vmWindowLag)):
		return vmPlan{}, vmNotReady
	case !x.v.permitted(x.binding):
		return vmPlan{}, x.v.withdrawn(x.req)
	}
	id, stop := x.dayCollection(plan)
	plan.collection = id
	return plan, stop
}

func (x *vmRun) finish(id string, got *vmStreamResult) string {
	s := x.v.s
	view, err := s.connectors.Collection(x.req.Workspace, id)
	switch {
	case err != nil || view.State != connectors.Collecting && view.State != connectors.Interrupted:
		return ""
	case view.Spec.Connection != x.req.Connection:
		return connectors.ReasonSourceBoundElsewhere
	case !view.Ended:
		return ""
	}
	if view.State == connectors.Interrupted {
		if err := s.connectors.Resume(x.req.Workspace, id, view.Interruption); err != nil {
			return x.resumeRefused(id)
		}
	}
	if _, err := s.connectors.Complete(x.req.Workspace, id); err != nil {
		return vmIncomplete
	}
	got.Days++
	return ""
}

func (x *vmRun) dayCollection(plan vmPlan) (string, string) {
	s := x.v.s
	for attempt := 1; attempt <= vmDayAttempts; attempt++ {
		id := dayCollectionID(x.req.Connection, plan.stream, plan.day, attempt)
		view, err := s.connectors.Collection(x.req.Workspace, id)
		switch {
		case errors.Is(err, connectors.ErrNotFound) && !s.vmShares.room():
			return "", vmCapacity
		case errors.Is(err, connectors.ErrNotFound):
			spec := connectors.Spec{ID: id, WorkspaceID: x.req.Workspace, Connection: x.req.Connection, Operation: connectors.FetchVMHistory, Kind: connectors.SourceHistory,
				ScopeID: string(plan.stream), PeriodStart: plan.day, PeriodEnd: plan.day.Add(vmDay), Version: vcentersim.Version, Revision: 1, Shape: connectors.Pages, Cursor: plan.cursor()}
			if err := s.connectors.Start(spec); err != nil {
				return "", collectFailure(err)
			}
			return id, ""
		case err != nil:
			return "", vmUnavailable
		case view.State == connectors.Abandoned:
		case view.State == connectors.Interrupted:
			if err := s.connectors.Resume(x.req.Workspace, id, view.Interruption); err != nil {
				return "", x.resumeRefused(id)
			}
			return id, ""
		case view.State == connectors.Collecting || view.State == connectors.Completed:
			return id, ""
		default:
			return "", "collection_" + string(view.State)
		}
	}
	return "", vmAbandoned
}

func (x *vmRun) read(ctx context.Context, plan vmPlan, cursor string) ([]byte, string, int, error) {
	window := vmhistory.ReadWindow{Source: x.binding.SourceAccount, From: plan.from, To: plan.to, Cursor: cursor, Limit: vmhistory.MaxReadLimit}
	reader := x.v.reader
	switch plan.stream {
	case vmhistory.StreamInventory:
		got, err := reader.Inventory(ctx, window)
		return got.Raw, got.Next, len(got.Assets), err
	case vmhistory.StreamEvents:
		got, err := reader.Events(ctx, window)
		return got.Raw, got.Next, len(got.Events), err
	}
	got, err := reader.Samples(ctx, window)
	return got.Raw, got.Next, len(got.Samples), err
}

func (x *vmRun) fetch(ctx context.Context, plan vmPlan) vmFetched {
	if plan.stream == vmhistory.StreamSamples && x.retention > 0 && plan.from.Before(x.v.s.clock().Add(-x.retention)) {
		return expiredWindow(x.source, plan)
	}
	out := vmFetched{}
	line := 0
	for cursor, first := "", true; first || cursor != ""; first = false {
		var raw []byte
		var next string
		var items int
		err := x.call(ctx, plan, func() (err error) {
			raw, next, items, err = x.read(ctx, plan, cursor)
			return err
		})
		switch {
		case errors.Is(err, vmhistory.ErrWindowExpired):
			return expiredWindow(x.source, plan)
		case errors.Is(err, vmhistory.ErrWindowOpen):
			return vmFetched{stop: vmNotReady}
		case errors.Is(err, vmhistory.ErrReadAccessLost):
			x.locked(func() {
				view, _ := x.v.s.connectors.Collection(x.req.Workspace, plan.collection)
				_ = x.v.s.connectors.AccessLost(x.req.Workspace, plan.collection, view.Interruption+1, connectors.PermissionWithdrawn)
			})
			return vmFetched{stop: vmAccessLost}
		case err != nil:
			var refusal collectRefusal
			if errors.As(err, &refusal) {
				return vmFetched{stop: refusal.Reason}
			}
			return vmFetched{stop: vmReadFailed}
		}
		if err := out.take(plan.stream, raw, line, items); err != nil {
			return vmFetched{stop: vmReadFailed}
		}
		line += 1 + items
		cursor = next
	}
	return out
}

func (w *vmFetched) take(stream vmhistory.Stream, raw []byte, offset, items int) error {
	lines := bytes.Split(bytes.TrimSuffix(raw, []byte("\n")), []byte("\n"))
	if len(lines) != items+1 {
		return vmhistory.ErrInvalid
	}
	for index, body := range lines[1:] {
		record := offset + index + 2
		switch stream {
		case vmhistory.StreamInventory:
			var item vmhistory.SourceAsset
			if err := json.Unmarshal(body, &item); err != nil {
				return err
			}
			w.assets = append(w.assets, item)
		case vmhistory.StreamSamples:
			var item vmhistory.SourceSample
			if err := json.Unmarshal(body, &item); err != nil {
				return err
			}
			w.samples = append(w.samples, item)
		}
		w.records = append(w.records, record)
	}
	w.raw = append(w.raw, raw...)
	w.rows += int64(items)
	return nil
}

func expiredWindow(source string, plan vmPlan) vmFetched {
	marker, _ := json.Marshal(struct {
		Marker string           `json:"marker"`
		Source string           `json:"source"`
		Stream vmhistory.Stream `json:"stream"`
		From   time.Time        `json:"from"`
		To     time.Time        `json:"to"`
	}{vmMarkerExpiry, source, plan.stream, plan.from.UTC(), plan.to.UTC()})
	return vmFetched{raw: append(marker, '\n'), expired: true}
}

func (x *vmRun) call(ctx context.Context, plan vmPlan, attempt func() error) error {
	s := x.v.s
	c := s.collector
	var lineage string
	x.locked(func() {
		if view, err := s.connectors.Collection(x.req.Workspace, plan.collection); err == nil {
			lineage = lineageOf(view.Subject)
		}
	})
	for {
		if !s.roles.reading(x.req.Workspace, x.req.Connection) {
			return collectRefusal{Reason: collectReaderMissing}
		}
		if err := c.spend(lineage); err != nil {
			return err
		}
		x.locked(func() { s.vmShares.spent(lineage) })
		x.result.Calls++
		if err := x.gate.enter(ctx, c.now, c.sleep); err != nil {
			return err
		}
		err := attempt()
		x.gate.leave()
		if x.req.Extend != nil {
			x.req.Extend()
		}
		var wait vmhistory.ReadThrottle
		if !errors.As(err, &wait) {
			return err
		}
		wait.Wait = min(max(wait.Wait, 0), c.limits.maxWait)
		x.locked(func() { _ = s.connectors.Throttled(x.req.Workspace, plan.collection, wait.Wait) })
		if err := c.sleep(ctx, wait.Wait); err != nil {
			return err
		}
	}
}

func (x *vmRun) standing(plan vmPlan) string {
	s := x.v.s
	if err := s.connectors.Recheck(x.req.Workspace, x.req.Connection); err != nil {
		var refusal connectors.Refusal
		if errors.As(err, &refusal) && refusal.Reason == connectors.ReasonBindingRetired {
			_ = s.connectors.Abandon(x.req.Workspace, plan.collection, connectors.BindingRetired)
		}
		return collectUnbound
	}
	if !x.v.permitted(x.binding) {
		if view, err := s.connectors.Collection(x.req.Workspace, plan.collection); err == nil && view.State == connectors.Collecting {
			_ = s.connectors.AccessLost(x.req.Workspace, plan.collection, view.Interruption+1, connectors.PermissionWithdrawn)
		}
		return collectNotPermit
	}
	view, err := s.connectors.Collection(x.req.Workspace, plan.collection)
	if err != nil || view.State != connectors.Collecting && view.State != connectors.Completed {
		return vmIncomplete
	}
	return ""
}

func (x *vmRun) facts(plan vmPlan, window vmFetched) (vmhistory.Translated, string) {
	registry := x.v.s.vmHistory.registry
	switch plan.stream {
	case vmhistory.StreamInventory:
		return vmhistory.InventoryFacts(window.assets, window.records), ""
	case vmhistory.StreamSamples:
		got, err := registry.SampleFacts(x.req.Workspace, x.source, window.samples, window.records)
		if err != nil {
			return got, vmWindowRefused
		}
		if len(got.Unknown) > 0 {
			held, err := registry.CheckpointOf(x.req.Workspace, x.source, vmhistory.StreamInventory)
			if err != nil || held.To.Before(plan.to) {
				return got, vmInventoryAhead
			}
		}
		return got, ""
	}
	return vmhistory.Translated{}, ""
}

func (x *vmRun) apply(plan vmPlan, window vmFetched, got *vmStreamResult) string {
	s := x.v.s
	if stop := x.standing(plan); stop != "" {
		return stop
	}
	translated, stop := x.facts(plan, window)
	if stop != "" {
		return stop
	}
	if !s.vmShares.room() {
		return vmCapacity
	}
	digest := sha256.Sum256(window.raw)
	checksum := hex.EncodeToString(digest[:])
	artifact := ""
	if !window.expired {
		artifact = plan.artifactID()
		subject := intake.Subject{WorkspaceID: x.req.Workspace, Provider: x.binding.Provider, Scope: string(plan.stream), Period: plan.day.Format(intakeDayPeriod), Purpose: intake.PurposeVMHistory}
		if _, _, err := s.chargeProducer.intake.Register(windowArtifact(subject, artifact, plan.collection, checksum, int64(len(window.raw)))); err != nil {
			if errors.Is(err, intake.ErrLimit) {
				return vmCapacity
			}
			return vmWindowRefused
		}
	}
	stop = x.received(plan, window, translated, artifact, checksum, got)
	if artifact != "" && stop != vmHalted {
		_ = s.chargeProducer.intake.MarkUnavailable(x.req.Workspace, artifact)
	}
	if stop != "" {
		return stop
	}
	got.Windows++
	got.Through = plan.to
	if window.expired {
		got.Expired++
	}
	for reason, count := range translated.Skipped {
		if got.Skipped == nil {
			got.Skipped = map[string]int{}
		}
		got.Skipped[reason] += count
	}
	if x.halted("checkpoint", plan) {
		return vmHalted
	}
	if plan.next() == "" {
		view, err := s.connectors.Collection(x.req.Workspace, plan.collection)
		if err != nil {
			return vmIncomplete
		}
		if view.State == connectors.Collecting {
			if _, err := s.connectors.Complete(x.req.Workspace, plan.collection); err != nil {
				return vmIncomplete
			}
			got.Days++
		}
	}
	return ""
}

func (x *vmRun) received(plan vmPlan, window vmFetched, translated vmhistory.Translated, artifact, checksum string, got *vmStreamResult) string {
	s := x.v.s
	registry := s.vmHistory.registry
	if len(translated.Facts) > 0 {
		changed, err := registry.ApplyWindow(x.req.Workspace, x.source, vmhistory.Window{ID: plan.windowID(), Collection: plan.collection, Artifact: artifact, Facts: translated.Facts})
		if err != nil {
			if refusal := vmRegistryRefusal(err).(collectRefusal); refusal.Reason != vmUnavailable {
				return refusal.Reason
			}
			return vmWindowRefused
		}
		got.Facts += changed
	}
	if x.halted("facts", plan) {
		return vmHalted
	}
	state, err := s.connectors.ReceivePage(x.req.Workspace, plan.collection, plan.cursor(), plan.next(), window.rows, checksum)
	if err != nil || state != connectors.Collecting && state != connectors.Completed {
		return vmIncomplete
	}
	if x.halted("page", plan) {
		return vmHalted
	}
	if _, err := registry.PutCheckpoint(x.req.Workspace, x.source, vmhistory.Checkpoint{Stream: plan.stream, From: plan.from, To: plan.to, Collection: plan.collection,
		Expired: window.expired, Rebased: plan.rebased}); err != nil {
		return vmRegistryRefusal(err).(collectRefusal).Reason
	}
	return ""
}

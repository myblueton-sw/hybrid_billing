package vcentersim

import (
	"bytes"
	"context"
	"encoding/json"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/myblueton-sw/hybrid_billing/modules/connectors"
	"github.com/myblueton-sw/hybrid_billing/modules/vmhistory"
)

const (
	Provider = connectors.VCenterSimulatorProvider
	Version  = connectors.VCenterSyntheticProfile
	Account  = "vcenter-sim-1"
	Verifier = connectors.VCenterSimulatorVerifier

	maxWindow    = day
	cursorPrefix = "p"
)

func Condition() connectors.Condition {
	return connectors.Condition{Contract: "synthetic", Region: "synthetic", Source: Version}
}

func Evidence(checked time.Time, validity time.Duration) connectors.Evidence {
	return connectors.Evidence{Level: connectors.LevelSimulated, Reference: Fixture(), Verifier: Verifier, ProductVersion: Version, CheckedAt: checked, ValidUntil: checked.Add(validity)}
}

func Capabilities(checked time.Time, validity time.Duration) []connectors.Capability {
	return []connectors.Capability{{Provider: Provider, Version: Version, Operation: connectors.FetchVMHistory, Kind: connectors.SourceHistory, Condition: Condition(),
		State: connectors.Simulated, Evidence: Evidence(checked, validity)}}
}

func Streams() []vmhistory.Stream {
	return []vmhistory.Stream{vmhistory.StreamInventory, vmhistory.StreamEvents, vmhistory.StreamSamples}
}

type Simulator struct {
	mu      sync.Mutex
	fixture *fixture
	plan    FaultPlan
	clock   func() time.Time
	calls   int
	counts  map[string]int
}

var _ vmhistory.Reader = (*Simulator)(nil)

func New(plan FaultPlan, clock func() time.Time) (*Simulator, error) {
	if !plan.valid() || clock == nil {
		return nil, vmhistory.ErrInvalid
	}
	held, err := loaded()
	if err != nil {
		return nil, err
	}
	return &Simulator{fixture: held, plan: plan, clock: clock, counts: map[string]int{}}, nil
}

type header struct {
	Version string           `json:"version"`
	Source  string           `json:"source"`
	Stream  vmhistory.Stream `json:"stream"`
	From    time.Time        `json:"from"`
	To      time.Time        `json:"to"`
	Cursor  string           `json:"cursor"`
	Next    string           `json:"next"`
	Items   int              `json:"items"`
}

func (s *Simulator) admit(ctx context.Context, stream vmhistory.Stream, window vmhistory.ReadWindow) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	span := window.To.Sub(window.From)
	if !aligned(window.From, interval) || !aligned(window.To, interval) || span <= 0 || span > maxWindow*time.Second || window.Limit < vmhistory.MinReadLimit || window.Limit > vmhistory.MaxReadLimit {
		return vmhistory.ErrInvalid
	}
	if _, ok := offsetOf(window.Cursor); !ok {
		return vmhistory.ErrInvalid
	}
	switch {
	case window.Source != Account:
		return vmhistory.ErrNotFound
	case window.From.Before(s.fixture.doc.From) || window.To.After(s.fixture.doc.To):
		return vmhistory.ErrNotFound
	case window.To.After(s.clock()):
		return vmhistory.ErrWindowOpen
	}
	if err := s.call(stream, window); err != nil {
		return err
	}
	if s.expired(window) {
		return vmhistory.ErrWindowExpired
	}
	return nil
}

func offsetOf(cursor string) (int, bool) {
	if cursor == "" {
		return 0, true
	}
	parsed, err := strconv.Atoi(strings.TrimPrefix(cursor, cursorPrefix))
	return parsed, err == nil && parsed > 0 && cursorPrefix+strconv.Itoa(parsed) == cursor
}

func page[T any](window vmhistory.ReadWindow, items []T) ([]T, string, error) {
	offset, ok := offsetOf(window.Cursor)
	if !ok || offset > 0 && offset >= len(items) {
		return nil, "", vmhistory.ErrInvalid
	}
	end := min(offset+window.Limit, len(items))
	next := ""
	if end < len(items) {
		next = cursorPrefix + strconv.Itoa(end)
	}
	return append([]T(nil), items[offset:end]...), next, nil
}

func raw[T any](stream vmhistory.Stream, window vmhistory.ReadWindow, next string, items []T) []byte {
	var out bytes.Buffer
	encoder := json.NewEncoder(&out)
	encoder.SetEscapeHTML(false)
	_ = encoder.Encode(header{Version: Version, Source: window.Source, Stream: stream, From: window.From.UTC(), To: window.To.UTC(), Cursor: window.Cursor, Next: next, Items: len(items)})
	for _, item := range items {
		_ = encoder.Encode(item)
	}
	return out.Bytes()
}

func normal(window vmhistory.ReadWindow) vmhistory.ReadWindow {
	window.From, window.To = window.From.UTC(), window.To.UTC()
	return window
}

func (s *Simulator) Inventory(ctx context.Context, window vmhistory.ReadWindow) (vmhistory.InventoryPage, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	window = normal(window)
	if err := s.admit(ctx, vmhistory.StreamInventory, window); err != nil {
		return vmhistory.InventoryPage{}, err
	}
	items, next, err := page(window, s.fixture.inventory(window.To))
	if err != nil {
		return vmhistory.InventoryPage{}, err
	}
	return vmhistory.InventoryPage{Assets: items, Next: next, Raw: raw(vmhistory.StreamInventory, window, next, items)}, nil
}

func (s *Simulator) Events(ctx context.Context, window vmhistory.ReadWindow) (vmhistory.EventPage, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	window = normal(window)
	if err := s.admit(ctx, vmhistory.StreamEvents, window); err != nil {
		return vmhistory.EventPage{}, err
	}
	items, next, err := page(window, s.fixture.events(window.From, window.To))
	if err != nil {
		return vmhistory.EventPage{}, err
	}
	if s.plan.OutOfOrder {
		for left, right := 0, len(items)-1; left < right; left, right = left+1, right-1 {
			items[left], items[right] = items[right], items[left]
		}
	}
	return vmhistory.EventPage{Events: items, Next: next, Raw: raw(vmhistory.StreamEvents, window, next, items)}, nil
}

func (s *Simulator) Samples(ctx context.Context, window vmhistory.ReadWindow) (vmhistory.SamplePage, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	window = normal(window)
	if err := s.admit(ctx, vmhistory.StreamSamples, window); err != nil {
		return vmhistory.SamplePage{}, err
	}
	items, next, err := page(window, s.fixture.samples(window.From, window.To))
	if err != nil {
		return vmhistory.SamplePage{}, err
	}
	return vmhistory.SamplePage{Samples: items, Next: next, Raw: raw(vmhistory.StreamSamples, window, next, items)}, nil
}

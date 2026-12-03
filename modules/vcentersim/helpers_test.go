package vcentersim

import (
	"context"
	"testing"
	"time"

	"github.com/myblueton-sw/hybrid_billing/modules/vmhistory"
)

var (
	september = time.Date(2026, 9, 1, 0, 0, 0, 0, time.UTC)
	october   = time.Date(2026, 10, 1, 0, 0, 0, 0, time.UTC)
	november  = time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC)
	december  = time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	afterward = func() time.Time { return december.Add(time.Hour) }
)

func simulator(t testing.TB, plan FaultPlan) *Simulator {
	t.Helper()
	s, err := New(plan, afterward)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func at(text string) time.Time {
	parsed, err := time.Parse(time.RFC3339, text)
	if err != nil {
		panic(err)
	}
	return parsed
}

func span(from time.Time, hours int) vmhistory.ReadWindow {
	return vmhistory.ReadWindow{Source: Account, From: from, To: from.Add(time.Duration(hours) * time.Hour), Limit: vmhistory.MaxReadLimit}
}

func allSamples(t testing.TB, s *Simulator, window vmhistory.ReadWindow) []vmhistory.SourceSample {
	t.Helper()
	var out []vmhistory.SourceSample
	for {
		got, err := s.Samples(context.Background(), window)
		if err != nil {
			t.Fatalf("samples %v: %v", window, err)
		}
		out = append(out, got.Samples...)
		if got.Next == "" {
			return out
		}
		window.Cursor = got.Next
	}
}

func allEvents(t testing.TB, s *Simulator, window vmhistory.ReadWindow) []vmhistory.SourceEvent {
	t.Helper()
	var out []vmhistory.SourceEvent
	for {
		got, err := s.Events(context.Background(), window)
		if err != nil {
			t.Fatalf("events %v: %v", window, err)
		}
		out = append(out, got.Events...)
		if got.Next == "" {
			return out
		}
		window.Cursor = got.Next
	}
}

func inventoryAt(t testing.TB, s *Simulator, to time.Time) map[string]vmhistory.SourceAsset {
	t.Helper()
	window := span(to.Add(-24*time.Hour), 24)
	out := map[string]vmhistory.SourceAsset{}
	for {
		got, err := s.Inventory(context.Background(), window)
		if err != nil {
			t.Fatalf("inventory at %s: %v", to, err)
		}
		for _, asset := range got.Assets {
			out[asset.ID] = asset
		}
		if got.Next == "" {
			return out
		}
		window.Cursor = got.Next
	}
}

func series(samples []vmhistory.SourceSample, asset, counter string) []vmhistory.SourceSample {
	var out []vmhistory.SourceSample
	for _, sample := range samples {
		if sample.Asset == asset && sample.Counter == counter {
			out = append(out, sample)
		}
	}
	return out
}

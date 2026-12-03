package vcentersim

import (
	"bytes"
	"context"
	"errors"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/myblueton-sw/hybrid_billing/modules/connectors"
	"github.com/myblueton-sw/hybrid_billing/modules/vmhistory"
)

func TestReadRefusalsAreTruthful(t *testing.T) {
	s := simulator(t, FaultPlan{})
	ctx := context.Background()
	good := span(october, 1)
	cancelled, cancel := context.WithCancel(ctx)
	cancel()
	cases := map[string]struct {
		ctx    context.Context
		change func(*vmhistory.ReadWindow)
		want   error
	}{
		"another source":         {ctx, func(w *vmhistory.ReadWindow) { w.Source = "vcenter-real" }, vmhistory.ErrNotFound},
		"an unaligned start":     {ctx, func(w *vmhistory.ReadWindow) { w.From = w.From.Add(time.Second) }, vmhistory.ErrInvalid},
		"an unaligned end":       {ctx, func(w *vmhistory.ReadWindow) { w.To = w.To.Add(-time.Minute) }, vmhistory.ErrInvalid},
		"an empty window":        {ctx, func(w *vmhistory.ReadWindow) { w.To = w.From }, vmhistory.ErrInvalid},
		"a reversed window":      {ctx, func(w *vmhistory.ReadWindow) { w.From, w.To = w.To, w.From }, vmhistory.ErrInvalid},
		"a window over a day":    {ctx, func(w *vmhistory.ReadWindow) { w.To = w.From.Add(24*time.Hour + 5*time.Minute) }, vmhistory.ErrInvalid},
		"a zero limit":           {ctx, func(w *vmhistory.ReadWindow) { w.Limit = 0 }, vmhistory.ErrInvalid},
		"a limit too large":      {ctx, func(w *vmhistory.ReadWindow) { w.Limit = 1001 }, vmhistory.ErrInvalid},
		"a foreign cursor":       {ctx, func(w *vmhistory.ReadWindow) { w.Cursor = "x1" }, vmhistory.ErrInvalid},
		"a cursor past the end":  {ctx, func(w *vmhistory.ReadWindow) { w.Cursor = "p999999" }, vmhistory.ErrInvalid},
		"a zero cursor":          {ctx, func(w *vmhistory.ReadWindow) { w.Cursor = "p0" }, vmhistory.ErrInvalid},
		"a padded cursor":        {ctx, func(w *vmhistory.ReadWindow) { w.Cursor = "p01" }, vmhistory.ErrInvalid},
		"before the fixture":     {ctx, func(w *vmhistory.ReadWindow) { w.From, w.To = september.Add(-time.Hour), september }, vmhistory.ErrNotFound},
		"after the fixture":      {ctx, func(w *vmhistory.ReadWindow) { w.From, w.To = december, december.Add(time.Hour) }, vmhistory.ErrNotFound},
		"a cancelled context":    {cancelled, func(*vmhistory.ReadWindow) {}, context.Canceled},
		"a window not yet ended": {ctx, func(w *vmhistory.ReadWindow) {}, nil},
	}
	for name, c := range cases {
		window := good
		c.change(&window)
		if name == "a cursor past the end" || name == "a zero cursor" || name == "a padded cursor" {
			window.Limit = 1
		}
		_, inventory := s.Inventory(c.ctx, window)
		_, events := s.Events(c.ctx, window)
		_, samples := s.Samples(c.ctx, window)
		for stream, err := range map[string]error{"inventory": inventory, "events": events, "samples": samples} {
			if c.want == nil && err != nil || c.want != nil && !errors.Is(err, c.want) {
				t.Errorf("%s on %s: %v", name, stream, err)
			}
		}
	}
	early, err := New(FaultPlan{}, func() time.Time { return october.Add(30 * time.Minute) })
	if err != nil {
		t.Fatal(err)
	}
	if _, err := early.Samples(ctx, good); !errors.Is(err, vmhistory.ErrWindowOpen) || !errors.Is(err, vmhistory.ErrRejected) {
		t.Errorf("a window that has not ended: %v", err)
	}
	if _, err := New(FaultPlan{}, nil); !errors.Is(err, vmhistory.ErrInvalid) {
		t.Errorf("no clock: %v", err)
	}
	if s.Calls() != 6 {
		t.Errorf("refused requests reached the fault counter: %d calls", s.Calls())
	}
}

func TestPagesChainAndCarryTheirWindow(t *testing.T) {
	s := simulator(t, FaultPlan{})
	ctx := context.Background()
	window := span(october, 2)
	window.Limit = 100
	whole := allSamples(t, s, span(october, 2))
	var joined []vmhistory.SourceSample
	cursors := map[string]bool{}
	for {
		got, err := s.Samples(ctx, window)
		if err != nil {
			t.Fatal(err)
		}
		if len(got.Samples) > 100 || cursors[got.Next] || !connectorsCursor(got.Next) {
			t.Fatalf("page %q: %d samples next %q", window.Cursor, len(got.Samples), got.Next)
		}
		head, _, _ := bytes.Cut(got.Raw, []byte("\n"))
		if !bytes.Contains(head, []byte(`"from":"2026-10-01T00:00:00Z","to":"2026-10-01T02:00:00Z"`)) || bytes.Count(got.Raw, []byte("\n")) != len(got.Samples)+1 {
			t.Fatalf("the raw page does not carry its window: %s", head)
		}
		cursors[got.Next] = true
		joined = append(joined, got.Samples...)
		if got.Next == "" {
			break
		}
		window.Cursor = got.Next
	}
	if len(joined) != len(whole) || len(whole) != 24*27 {
		t.Fatalf("pages %d whole %d", len(joined), len(whole))
	}
	for index := range whole {
		if joined[index] != whole[index] {
			t.Fatalf("page item %d differs", index)
		}
	}
	quiet := []vmhistory.ReadWindow{span(october, 1), span(october.Add(time.Hour), 1)}
	var raws [][]byte
	for _, given := range quiet {
		got, err := s.Events(ctx, given)
		if err != nil || len(got.Events) != 0 || got.Next != "" {
			t.Fatalf("a quiet hour: %+v %v", got, err)
		}
		raws = append(raws, got.Raw)
	}
	if bytes.Equal(raws[0], raws[1]) {
		t.Error("two windows with equal facts share their bytes")
	}
	again, _ := s.Events(ctx, quiet[0])
	if !bytes.Equal(again.Raw, raws[0]) {
		t.Error("the same window read twice gives other bytes")
	}
}

func connectorsCursor(cursor string) bool {
	return cursor == "" || strings.HasPrefix(cursor, "p") && len(cursor) <= 128
}

func TestTheCapabilityAndEvidenceNameTheVCenterSimulator(t *testing.T) {
	checked := october
	made := Capabilities(checked, 90*24*time.Hour)
	if len(made) != 1 {
		t.Fatalf("capabilities %+v", made)
	}
	stated := made[0]
	if stated.Provider != "synthetic-vcenter" || stated.Version != "vcentersim-v1" || stated.Operation != connectors.FetchVMHistory || stated.Kind != connectors.SourceHistory ||
		stated.State != connectors.Simulated || stated.Evidence.Reference != Fixture() || stated.Evidence.Verifier != "system:vcentersim" || stated.Condition != Condition() {
		t.Errorf("the capability %+v", stated)
	}
	registry, err := connectors.NewRegistry(connectors.Limits{Capabilities: 4, Collections: 4, Parts: 4, Pages: 48, MaxBytes: 1 << 30, MaxRows: 1 << 20, MaxWait: time.Hour},
		func() time.Time { return checked }, connectors.Config{Simulators: map[string]string{Provider: Fixture()}, Validity: 90 * 24 * time.Hour, SubjectKey: connectors.KeySource,
			ValidateAttempts: 3})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := registry.Declare(stated); err != nil {
		t.Errorf("the connectors registry refuses the simulator's capability: %v", err)
	}
	binding := connectors.Binding{Connection: "conn-vc", Provider: Provider, Mode: connectors.ModeSynthetic, Profile: connectors.VCenterSyntheticProfile, Condition: Condition(),
		SourceAccount: Account, AccountRole: "vcenter", Credential: connectors.StageCollector, Scopes: []string{"inventory", "events", "samples"}, From: september}
	if _, err := registry.Bind("w1", binding); err != nil {
		t.Fatal(err)
	}
	day := connectors.Spec{ID: "vc-1", WorkspaceID: "w1", Connection: "conn-vc", Operation: connectors.FetchVMHistory, Kind: connectors.SourceHistory, ScopeID: "samples",
		PeriodStart: october, PeriodEnd: october.Add(24 * time.Hour), Version: Version, Revision: 1, Shape: connectors.Pages, Cursor: october.Format(time.RFC3339)}
	if err := registry.Start(day); err != nil {
		t.Errorf("a synthetic day: %v", err)
	}
	if len(Streams()) != 3 || Streams()[0] != vmhistory.StreamInventory {
		t.Errorf("streams %v", Streams())
	}
}

func TestSourceRules(t *testing.T) {
	names, err := filepath.Glob("*.go")
	if err != nil || len(names) == 0 {
		t.Fatal(names, err)
	}
	for _, name := range names {
		data, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		if lines := strings.Count(string(data), "\n"); lines > 1500 {
			t.Fatalf("%s has %d lines", name, lines)
		}
		file, err := parser.ParseFile(token.NewFileSet(), name, data, parser.ParseComments)
		if err != nil {
			t.Fatal(err)
		}
		for _, group := range file.Comments {
			for _, comment := range group.List {
				if !strings.HasPrefix(comment.Text, "//go:") {
					t.Fatalf("%s has a comment: %s", name, comment.Text)
				}
			}
		}
		for _, spec := range file.Imports {
			path := strings.Trim(spec.Path.Value, `"`)
			if path == "net" || strings.HasPrefix(path, "net/") || path == "os/exec" || path == "syscall" || path == "crypto/tls" || path == "unsafe" || path == "os" && !strings.HasSuffix(name, "_test.go") {
				t.Errorf("%s imports %s", name, path)
			}
		}
	}
}

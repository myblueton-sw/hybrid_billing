package server

import (
	"archive/zip"
	"bytes"
	"errors"
	"fmt"
	"log/slog"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/myblueton-sw/hybrid_billing/modules/evidence"
	"github.com/myblueton-sw/hybrid_billing/modules/intake"
	"github.com/myblueton-sw/hybrid_billing/modules/normalize"
	"github.com/myblueton-sw/hybrid_billing/modules/sourcefile"
)

const bodySentinel = "SENTINEL-7f3a9c-BODY-BYTE"

func checkedPacket(t *testing.T, f world, prefix string, change func(map[string]normalize.Cell)) sourcePacket {
	t.Helper()
	p := f.s.chargeProducer
	contract, err := f.s.orgs.ContractRevision(SampleWorkspace, "sample-contract-01", 2)
	f.must(err)
	key := normalize.MappingKey{Provider: contract.ProviderRef, SourceVersion: "synthetic-source-v1", Target: p.target.ID}
	from, to := time.Date(2026, 9, 1, 0, 0, 0, 0, time.UTC), time.Date(2026, 10, 1, 0, 0, 0, 0, time.UTC)
	cells := map[string]normalize.Cell{"billed": {Text: "15"}, "currency": {Text: "USD"}, "start": {Text: from.Format(time.RFC3339)}, "end": {Text: to.Format(time.RFC3339)},
		"class": {Text: "compute"}, "service": {Text: "virtual-machine"}}
	if change != nil {
		change(cells)
	}
	rows := []normalize.Row{{Key: normalize.RowKey{Kind: normalize.EventKeys, Key: prefix + "-line"}, Cells: cells}}
	return sourcePacket{Mode: "synthetic", CostField: "billed", CurrencyField: "currency", Run: normalize.RunSpec{WorkspaceID: SampleWorkspace, ID: prefix + "-run", Mapping: key, Revision: 1,
		Input: normalize.Input{Scope: "sample-acct-01", Period: "2026-09"}, Window: &normalize.Window{From: from, To: to}, Expected: map[string]map[string]string{"billed": {"USD": "15"}}},
		Artifacts: []sourceArtifact{{ID: prefix + "-source", Document: prefix + "-document", Revision: 1, Kind: intake.EventKeys, Sums: map[string]string{"USD": "15"}, Rows: rows}}}
}

func assembleChecked(f world, packet sourcePacket) error {
	f.s.domain.Lock()
	defer f.s.domain.Unlock()
	_, err := f.s.chargeProducer.assembleSourceLocked(packet)
	return err
}

func TestRefusedSourceFilesLeaveNoByteBehind(t *testing.T) {
	var logs bytes.Buffer
	f := setupWith(t, func(c *Config) { c.Log = slog.New(slog.NewJSONHandler(&logs, nil)) })
	p := f.s.chargeProducer
	cases := []struct {
		prefix string
		change func(map[string]normalize.Cell)
		reason string
	}{
		{"unexpected", func(c map[string]normalize.Cell) { c["note"] = normalize.Cell{Text: bodySentinel} }, sourcefile.UnexpectedField},
		{"infected", func(c map[string]normalize.Cell) {
			c["service"] = normalize.Cell{Text: sourcefile.SyntheticSignature + bodySentinel}
		}, sourcefile.ScanInfected},
	}
	for _, test := range cases {
		packet := checkedPacket(t, f, test.prefix, test.change)
		err := assembleChecked(f, packet)
		var refusal sourceRefusal
		if !errors.As(err, &refusal) || !errors.Is(err, errCandidateInvalid) || !strings.Contains(strings.Join(refusal.Reasons, ","), test.reason) {
			t.Fatalf("%s: %v", test.prefix, err)
		}
		if _, err := p.intake.Artifact(SampleWorkspace, test.prefix+"-source"); !errors.Is(err, intake.ErrNotFound) {
			t.Errorf("%s registered in intake: %v", test.prefix, err)
		}
		if _, err := f.s.preserve.registry.Artifact(SampleWorkspace, test.prefix+"-source"); !errors.Is(err, evidence.ErrNotFound) {
			t.Errorf("%s kept as evidence: %v", test.prefix, err)
		}
	}
	for after := 0; ; {
		ids, total, err := f.s.preserve.registry.ArtifactIDs(SampleWorkspace, after, 100)
		f.must(err)
		for _, id := range ids {
			view, err := f.s.preserve.registry.Artifact(SampleWorkspace, id)
			f.must(err)
			data, err := f.s.preserve.bytesOf(view)
			if err == nil && bytes.Contains(data, []byte(bodySentinel)) {
				t.Errorf("evidence %s holds a refused byte", id)
			}
		}
		after += len(ids)
		if len(ids) == 0 || after >= total {
			break
		}
	}
	bundles, _, err := f.s.preserve.registry.BundleIDs(SampleWorkspace, 0, 100)
	f.must(err)
	for _, id := range bundles {
		view, err := f.s.preserve.registry.Bundle(SampleWorkspace, id)
		f.must(err)
		if strings.Contains(fmt.Sprintf("%+v", view), bodySentinel) {
			t.Errorf("bundle %s names a refused byte", id)
		}
	}
	text := logs.String()
	if strings.Contains(text, bodySentinel) || strings.Count(text, "source_file_refused") != 2 || !strings.Contains(text, `"field_count":1,"field_hashes":["`+fieldHashes([]string{"note"})[0]+`"]`) || strings.Contains(text, `"note"`) || !strings.Contains(text, sourcefile.ScanInfected) {
		t.Errorf("logs %s", text)
	}
	refusals := p.files.Refusals(SampleWorkspace)
	if len(refusals) != 2 || strings.Contains(fmt.Sprintf("%+v", refusals), bodySentinel) || refusals[0].Digest == "" || refusals[0].Format != sourcefile.JSON {
		t.Errorf("refusals %+v", refusals)
	}
	if err := assembleChecked(f, checkedPacket(t, f, "clean", nil)); err != nil {
		t.Fatalf("a passing file after refusals: %v", err)
	}
	view, err := f.s.preserve.registry.Artifact(SampleWorkspace, "clean-source")
	stored, _ := p.intake.Artifact(SampleWorkspace, "clean-source")
	if err != nil || view.Spec.Digest != stored.Spec.Bytes || stored.Spec.Scan != intake.Passed || stored.Spec.Bodies != intake.Passed {
		t.Errorf("a passing file %+v %+v %v", view.Spec, stored.Spec, err)
	}
	if stored.Spec.Sender == "" || stored.Spec.Recipient != SampleWorkspace || stored.Spec.OriginalNumber != "clean-document" || stored.Spec.StatedTotals["USD"] != "15" {
		t.Errorf("AR-03 metadata %+v", stored.Spec)
	}
	at := intake.Subject{WorkspaceID: SampleWorkspace, Provider: stored.Spec.Subject.Provider, Scope: "sample-acct-01", Period: "2026-09"}
	records, err := p.intake.Records(at, 1, 0, 10)
	if err != nil || len(records) != 1 || records[0].Locator != "cells:i1" || records[0].Artifact != "clean-source" {
		t.Errorf("located records %+v %v", records, err)
	}
	sheet := `<worksheet><sheetData><row r="1"><c r="A1" t="inlineStr"><is><t>billed</t></is></c><c r="B1" t="inlineStr"><is><t>note</t></is></c></row>` +
		`<row r="2"><c r="A2"><v>1</v></c><c r="B2" t="inlineStr"><is><t>` + bodySentinel + `</t></is></c></row></sheetData></worksheet>`
	var book bytes.Buffer
	writer := zip.NewWriter(&book)
	for name, data := range map[string]string{"[Content_Types].xml": "<Types/>", "xl/worksheets/sheet1.xml": sheet} {
		w, err := writer.Create(name)
		f.must(err)
		_, err = w.Write([]byte(data))
		f.must(err)
	}
	f.must(writer.Close())
	_, err = p.files.Check(bytes.NewReader(book.Bytes()), sourcefile.Expect{WorkspaceID: SampleWorkspace, Layout: sourcefile.Records, Allow: func(name string) bool { return name == "billed" }})
	var workbook *sourcefile.RefusedError
	if !errors.As(err, &workbook) || workbook.Result.Format != sourcefile.XLSX || strings.Contains(err.Error(), bodySentinel) || strings.Contains(fmt.Sprintf("%+v %+v", workbook.Result, p.files.Refusals(SampleWorkspace)), bodySentinel) {
		t.Errorf("a refused workbook %v", err)
	}
	_, before, err := f.s.preserve.registry.ArtifactIDs(SampleWorkspace, 0, 100)
	f.must(err)
	if err := assembleChecked(f, checkedPacket(t, f, "clean", nil)); err != nil {
		t.Fatalf("resending the same file: %v", err)
	}
	_, after, err := f.s.preserve.registry.ArtifactIDs(SampleWorkspace, 0, 100)
	f.must(err)
	again, err := f.s.preserve.registry.Artifact(SampleWorkspace, "clean-source")
	if err != nil || after != before || !reflect.DeepEqual(again, view) {
		t.Errorf("a resent file changed the evidence store: %d %d %+v %v", before, after, again, err)
	}
}

func TestSourceChecksAreLimitedAndNeedAScanner(t *testing.T) {
	f := setupWith(t, func(*Config) {})
	p := f.s.chargeProducer
	limits := DefaultAccessSettings().sourceFileLimits()
	limits.Concurrent = 1
	busy, err := sourcefile.New(limits, sourcefile.Synthetic{}, f.s.clock)
	f.must(err)
	held, err := busy.Check(strings.NewReader("billed\n1\n"), sourcefile.Expect{WorkspaceID: SampleWorkspace, Layout: sourcefile.Records, Allow: func(string) bool { return true }})
	f.must(err)
	p.files = busy
	if err := assembleChecked(f, checkedPacket(t, f, "busy", nil)); !errors.Is(err, errCandidateLimit) || !errors.Is(err, sourcefile.ErrBusy) {
		t.Errorf("a check beyond the concurrent limit: %v", err)
	}
	held.Wipe()
	unscanned, err := sourcefile.New(DefaultAccessSettings().sourceFileLimits(), nil, f.s.clock)
	f.must(err)
	p.files = unscanned
	var refusal sourceRefusal
	if err := assembleChecked(f, checkedPacket(t, f, "unscanned", nil)); !errors.As(err, &refusal) || strings.Join(refusal.Reasons, ",") != sourcefile.ScanNotRun {
		t.Errorf("no scanner: %v", err)
	}
	for _, test := range []struct {
		choice, seed string
		scanning     bool
		err          bool
	}{
		{"", SeedSample, true, false}, {"", SeedNone, false, false}, {IntakeScannerNone, SeedSample, false, false}, {IntakeScannerNone, SeedNone, false, false},
		{IntakeScannerSynthetic, SeedSample, true, false}, {IntakeScannerSynthetic, SeedNone, false, true}, {"clamav", SeedSample, false, true},
	} {
		scanner, err := intakeScanner(test.choice, test.seed)
		if (scanner != nil) != test.scanning || (err != nil) != test.err || test.err && !errors.Is(err, ErrConfig) {
			t.Errorf("%q %s: %v %v", test.choice, test.seed, scanner, err)
		}
	}
	if _, err := New(Config{Data: t.TempDir() + "/d", Seed: SeedNone, IntakeScanner: IntakeScannerSynthetic}); !errors.Is(err, ErrConfig) {
		t.Errorf("a synthetic scanner in operational mode: %v", err)
	}
	operational, err := New(Config{Data: t.TempDir() + "/d", Seed: SeedNone})
	f.must(err)
	if operational.chargeProducer.files.Scanning() {
		t.Error("operational mode scans with the synthetic engine")
	}
	unseeded, err := New(Config{Data: t.TempDir() + "/d", Seed: SeedSample, IntakeScanner: IntakeScannerNone, ServiceCatalog: testServiceCatalog(), Passwords: fastPasswords()})
	f.must(err)
	defer unseeded.Close()
	var seeded sourceRefusal
	if err := unseeded.Start(); !errors.As(err, &seeded) || strings.Join(seeded.Reasons, ",") != sourcefile.ScanNotRun {
		t.Errorf("a sample seed without a scanner: %v", err)
	}
}

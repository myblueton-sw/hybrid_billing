package server

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/myblueton-sw/hybrid_billing/modules/appendjournal"
	"github.com/myblueton-sw/hybrid_billing/modules/fx"
)

func fxPath(f world) string { return filepath.Join(f.s.cfg.Data, fxJournalDir, fxJournalName+".jsonl") }

func (f world) fxGet(a actor, path string) reply {
	f.t.Helper()
	return f.do(http.MethodGet, "/api/v1/fx/"+path, "", func(r *http.Request) {
		r.AddCookie(a.cookie)
		r.Header.Set(csrfHeader, a.csrf)
	})
}

func (f world) fxWrite(write func(r *fx.Registry, ws string) error) {
	f.t.Helper()
	if err := f.s.fx.recorder.as("tester", "test", func() error {
		f.s.fx.recorder.next.basis = &fxReleaseBasis{Provider: FXProviderOff, OwnerDecisions: FXOwnerDecisionsPending}
		return write(f.s.fx.registry, f.s.Workspace())
	}); err != nil {
		f.t.Fatal(err)
	}
}

func fxRecords(t *testing.T, path string) []map[string]json.RawMessage {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	out := []map[string]json.RawMessage{}
	for _, line := range bytes.Split(bytes.TrimSuffix(data, []byte("\n")), []byte("\n")) {
		var record map[string]json.RawMessage
		if err := json.Unmarshal(line, &record); err != nil {
			t.Fatal(err)
		}
		out = append(out, record)
	}
	return out
}

func fxKinds(t *testing.T, path string) map[string]int {
	t.Helper()
	kinds := map[string]int{}
	for _, record := range fxRecords(t, path) {
		var kind string
		_ = json.Unmarshal(record["kind"], &kind)
		kinds[kind]++
		if kind == recordFXCommand {
			var entry fxEntry
			if err := strictDecode(record["body"], &entry); err != nil {
				t.Fatal(err)
			}
			kinds["op "+entry.Op.Kind]++
		}
	}
	return kinds
}

var fxRequestID = regexp.MustCompile(`"request_id":"[^"]*"`)

var fxKey = fx.Key{Source: "bank", Series: "deal", Base: "USD", Quote: "KRW", Date: "2026-11-17"}

func fxNeed(id, date string) fx.Need {
	return fx.Need{ID: id, Purpose: "billing", Source: "USD", Target: "KRW", Customer: "cust-1", Contract: "con-1", Date: date}
}

func fxHistory(f world) {
	f.t.Helper()
	f.fxWrite(func(r *fx.Registry, ws string) error {
		_, err := r.RecordCalendarRevision(ws, "kr", fx.CalendarInput{Revision: 1, From: "2026-01-01", To: "2026-12-31", Weekend: []int{0, 6}, Holidays: []string{"2026-11-09"}, Evidence: "gazette", Author: "clerk"})
		if err == nil {
			_, err = r.RecordCalendarApproval(ws, "kr", 1, []string{"boss"}, "ok")
		}
		version := fx.VersionInput{Version: 1, Effective: "2026-11-16", Author: "author", Method: fx.MethodDated, RateSource: "bank", Series: "deal", Construction: fx.ConstructionDirect,
			Rule: fx.RuleHold, Spread: "0", Fee: "0", QuoteScale: 2, QuoteMode: "half_even", Tolerance: "0.0001", Quantum: "1", AmountMode: "half_even", Order: fx.Order}
		if err == nil {
			_, err = r.RecordPolicyVersion(ws, "usd", fx.PolicyAttributes{Level: fx.LevelContract, Key: "con-1", Purpose: "billing", Source: "USD", Target: "KRW"}, version)
		}
		if err == nil {
			_, err = r.RecordPolicyApproval(ws, "usd", 1, fx.Approvals{Approvers: []string{"boss", "cfo"}, Reference: "ok"})
		}
		f.advance(48 * time.Hour)
		if err == nil {
			_, err = r.RecordFetchOutcome(ws, fx.FetchOutcome{Key: fxKey, Attempt: 1, Outcome: fx.OutcomeFetched, Unit: 1, Value: "1350", Provider: "fxsim", Actor: "fx-fetch"})
		}
		for _, id := range []string{"s", "t", "u", "v"} {
			if err == nil {
				_, err = r.Prepare(ws, id, "preparer", []fx.Need{fxNeed("n", "2026-11-17")})
			}
			if err == nil {
				_, err = r.ReleaseSnapshot(ws, id, "releaser", "ok")
			}
		}
		if err == nil {
			_, err = r.RecordObservation(ws, fx.ObservationInput{Key: fxKey, Revision: 2, Unit: 1, Value: "1351", Origin: fx.OriginManual, Evidence: "doc", Recorder: "clerk"})
		}
		if err == nil {
			_, err = r.RecordObservationApproval(ws, fxKey, 2, "boss", "ok")
		}
		if err == nil {
			_, err = r.WithdrawSnapshot(ws, "t", "boss", "stopped")
		}
		for _, id := range []string{"s", "u"} {
			check, checked := r.Recheck(ws, id)
			switch {
			case err != nil:
			case checked != nil:
				err = checked
			case len(check.Changed) > 0:
				_, err = r.MarkStale(ws, id, check.Mark, check.Changed)
			default:
				_, err = r.ClearRecheck(ws, id, check.Mark)
			}
		}
		if err == nil {
			_, err = r.VoidObservation(ws, fxKey, 2, "clerk", "doc", "mistake")
		}
		if err == nil {
			_, err = r.RecordVoidApproval(ws, fxKey, 2, "boss", "ok")
		}
		earlier := fxKey
		earlier.Date = "2026-11-16"
		for attempt := 1; attempt <= 2; attempt++ {
			if err == nil {
				_, err = r.RecordFetchOutcome(ws, fx.FetchOutcome{Key: earlier, Attempt: attempt, Outcome: fx.OutcomeFailed, Failure: fx.FailureTimeout, Provider: "fxsim", Actor: "fx-fetch"})
			}
			if err == nil && attempt == 1 {
				_, err = r.Prepare(ws, "w", "preparer", []fx.Need{fxNeed("n", "2026-11-16")})
			}
			if err == nil && attempt == 1 {
				_, err = r.ReleaseSnapshot(ws, "w", "releaser", "ok")
			}
		}
		if check, checked := r.Recheck(ws, "w"); err == nil && checked == nil && len(check.Changed) == 0 {
			_, err = r.ClearRecheck(ws, "w", check.Mark)
		} else if err == nil {
			err = fmt.Errorf("the recheck of w: %v %+v", checked, check)
		}
		if err == nil {
			_, err = r.WithdrawPolicyVersion(ws, "usd", 1, "boss", "mistake")
		}
		return err
	})
}

func (f world) fxReads(a actor) string {
	f.t.Helper()
	parts := []string{}
	for _, path := range []string{"status", "snapshots", "snapshots/s", "snapshots/t", "snapshots/u", "snapshots/v", "snapshots/w", "policies/usd", "calendars/kr",
		"observations/bank/deal/USD/KRW/2026-11-17", "observations/bank/deal/USD/KRW/2026-11-12"} {
		got := f.fxGet(a, path)
		parts = append(parts, fmt.Sprintf("%s %d %s", path, got.status, fxRequestID.ReplaceAllString(got.raw, "")))
	}
	return strings.Join(parts, "\n")
}

func TestTheFXJournalFormatIsPinned(t *testing.T) {
	f := setup(t, SeedSample).ready()
	f.fxWrite(func(r *fx.Registry, ws string) error {
		_, err := r.RecordObservation(ws, fx.ObservationInput{Key: fxKey, Revision: 1, Unit: 1, Value: "1350", Origin: fx.OriginManual, Evidence: "doc", Recorder: "clerk"})
		return err
	})
	records := fxRecords(t, fxPath(f))
	want := [][2]string{
		{recordFXFormat, `{"format":"fx_journal_v1","quanta":["EUR:0.01","JPY:1","KRW:1","USD:0.01"],"offset_minutes":0}`},
		{recordFXSettings, `{"keys":100000,"revisions":50,"attempts":5,"policies":1000,"versions":100,"calendars":10,"holidays":200,"needs":1000,"snapshots":1000,"lines":10000,` +
			`"digits":200,"page":100,"journal_mib":256,"journal_reserve_mib":16,"workspaces":1,"manual_deviation_bps":200,"fetch_lookback_days":7,"offset_minutes":0,"currency_quanta":"EUR:0.01,JPY:1,KRW:1,USD:0.01","provider":"off","owner_decisions":"pending"}`},
		{recordFXCommand, `{"actor":"tester","reason":"test","op":{"kind":"observation","at":"2026-11-16T09:00:00Z","workspace":"` + SampleWorkspace +
			`","observation":{"key":{"source":"bank","series":"deal","base":"USD","quote":"KRW","date":"2026-11-17"},"revision":1,"unit":1,"value":"1350","origin":"manual","evidence":"doc","recorder":"clerk"}}}`},
	}
	if len(records) != len(want) {
		t.Fatalf("records %d", len(records))
	}
	for index, w := range want {
		if got := string(records[index]["kind"]); got != `"`+w[0]+`"` || string(records[index]["body"]) != w[1] || string(records[index]["seq"]) != fmt.Sprint(index+1) {
			t.Errorf("record %d: %s %s", index+1, got, records[index]["body"])
		}
	}
}

func TestTheFXJournalRestoresEveryRecordKindAndAPendingMark(t *testing.T) {
	f := setup(t, SeedSample).ready()
	fxHistory(f)
	f.fxWrite(func(r *fx.Registry, ws string) error {
		_, err := r.RecordObservation(ws, fx.ObservationInput{Key: fxKey, Revision: 3, Unit: 1, Value: "1352", Origin: fx.OriginManual, Evidence: "doc", Recorder: "clerk"})
		return err
	})
	g := f.restart(func(c *Config) { c.Access.FXOffsetMinutes, c.Access.FXCurrencyQuanta = 540, "KRW:1,USD:0.01" })
	a := g.as(AdminLogin)
	before := g.fxReads(a)
	kinds := fxKinds(t, fxPath(g))
	for _, kind := range []string{fx.OpObservation, fx.OpObservationApproval, fx.OpVoid, fx.OpVoidApproval, fx.OpFetchOutcome, fx.OpCalendarRevision, fx.OpCalendarApproval,
		fx.OpPolicyVersion, fx.OpPolicyApproval, fx.OpPolicyWithdrawal, fx.OpSnapshotPrepare, fx.OpSnapshotRelease, fx.OpSnapshotWithdrawal, fx.OpRecheckClear,
		fx.OpSnapshotStale, fx.OpQuanta, fx.OpOffset} {
		if kinds["op "+kind] == 0 {
			t.Errorf("no %s record: %v", kind, kinds)
		}
	}
	if kinds[recordFXSettings] != 2 || kinds[recordFXFormat] != 1 {
		t.Fatalf("header records: %v", kinds)
	}
	pending, err := g.s.fx.registry.RecheckPending(g.s.Workspace())
	if err != nil || len(pending) == 0 {
		t.Fatalf("no pending mark: %v %v", pending, err)
	}
	h := g.restart(nil)
	if after := h.fxReads(h.as(AdminLogin)); after != before {
		t.Fatalf("the reads changed over a restart:\n%s\n---\n%s", before, after)
	}
	if again, _ := h.s.fx.registry.RecheckPending(h.s.Workspace()); fmt.Sprint(again) != fmt.Sprint(pending) {
		t.Fatalf("pending marks %v against %v", again, pending)
	}
	if got := fxKinds(t, fxPath(h)); fmt.Sprint(got) != fmt.Sprint(kinds) {
		t.Fatalf("an unchanged restart wrote records: %v", got)
	}
	if !strings.Contains(before, `"currency_quanta":["KRW:1","USD:0.01"],"offset_minutes":540`) {
		t.Fatalf("settings: %s", before)
	}
	if _, err := h.restartWith(func(c *Config) { c.Access.FXSnapshots = 3 }); !errors.Is(err, ErrConfig) {
		t.Fatalf("fx_snapshots below what is stored: %v", err)
	}
}

func TestAChangedCurrencyQuantumMarksItsSnapshotsInTheJournal(t *testing.T) {
	f := setup(t, SeedSample).ready()
	f.fxWrite(func(r *fx.Registry, ws string) error {
		if _, err := r.Prepare(ws, "s", "preparer", []fx.Need{fxNeed("n", "2026-11-16")}); err != nil {
			return err
		}
		_, err := r.ReleaseSnapshot(ws, "s", "releaser", "ok")
		return err
	})
	g := f.restart(func(c *Config) { c.Access.FXCurrencyQuanta = "KRW:0.01,USD:0.01" })
	records := fxRecords(t, fxPath(g))
	var last fxEntry
	if err := strictDecode(records[len(records)-1]["body"], &last); err != nil {
		t.Fatal(err)
	}
	if last.Actor != fxInstallation || last.Reason != "fx_currency_quanta" || last.Op.Kind != fx.OpQuanta || len(last.Op.Marks) != 1 || last.Op.Marks[0].Snapshot != "s" {
		t.Fatalf("the quanta record: %+v", last)
	}
	if snap, _ := g.s.fx.registry.Snapshot(g.s.Workspace(), "s"); snap.State != fx.SnapshotRecheckPending {
		t.Fatalf("state %s", snap.State)
	}
	for name, quanta := range map[string]string{"a lowercase code": "krw:1", "an unknown quantum": "KRW:0.5", "a repeated code": "KRW:1,KRW:1", "empty entry": "KRW:1,"} {
		if _, err := g.restartWith(func(c *Config) { c.Access.FXCurrencyQuanta = quanta }); !errors.Is(err, ErrConfig) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestFXSettingsAtTheirBounds(t *testing.T) {
	base := AccessSettings{}.withDefaults()
	if base.FXNeeds != 1000 || base.FXSnapshots != 1000 || base.FXCurrencyQuanta != FXDefaultQuanta || base.FXOffsetMinutes != 0 || base.validate() != nil {
		t.Fatalf("defaults: %+v %v", base.FXNeeds, base.validate())
	}
	for _, setting := range fxSettings {
		for value, valid := range map[int]bool{setting.Min: true, setting.Max: true, setting.Min - 1: false, setting.Max + 1: false} {
			s := base
			setting.Set(&s, value)
			if setting.Name != "fx_journal_reserve_mib" && setting.Name != "fx_journal_mib" || value > setting.Max || value < setting.Min {
				if err := s.validate(); (err == nil) != valid {
					t.Errorf("%s = %d: %v", setting.Name, value, err)
				}
			}
		}
	}
	for name, change := range map[string]func(*AccessSettings){
		"fx_offset_minutes low":  func(s *AccessSettings) { s.FXOffsetMinutes = -721 },
		"fx_offset_minutes high": func(s *AccessSettings) { s.FXOffsetMinutes = 841 },
		"fx_journal_reserve_mib": func(s *AccessSettings) { s.FXJournalReserveMiB = s.FXJournalMiB },
		"fx_currency_quanta":     func(s *AccessSettings) { s.FXCurrencyQuanta = "KRW" },
		"fx_books_currency":      func(s *AccessSettings) { s.FXBooksCurrency = "GBP" },
		"fx_books_currency case": func(s *AccessSettings) { s.FXBooksCurrency = "eur" },
		"fx_needs capacity":      func(s *AccessSettings) { s.FXNeeds = 1020 },
		"fx_snapshots capacity":  func(s *AccessSettings) { s.FXSnapshots = 3300 },
	} {
		s := base
		change(&s)
		if err := s.fxError(); err == "" {
			t.Errorf("%s accepted", name)
		}
	}
	for text, valid := range map[string]bool{"": false, "KRW:1,KRW:1": false, "KRW:1,": false, "KRW:1,USD:0.01": true, "KRW:0.00001": false, "KRWX:1": false} {
		if _, ok := parseFXQuanta(text); ok != valid {
			t.Errorf("quanta %q: %v", text, ok)
		}
	}
	for _, offset := range []int{-720, 840} {
		s := base
		s.FXOffsetMinutes = offset
		if err := s.validate(); err != nil {
			t.Errorf("offset %d: %v", offset, err)
		}
	}
}

func TestATornFinalFXLineIsDroppedAndReported(t *testing.T) {
	f := setup(t, SeedSample).ready()
	fxHistory(f)
	before := f.fxReads(f.as(AdminLogin))
	f.s.Close()
	path := fxPath(f)
	whole, _ := os.ReadFile(path)
	torn := []byte(`{"seq":99,"prev":"ab`)
	if err := os.WriteFile(path, append(append([]byte{}, whole...), torn...), 0o600); err != nil {
		t.Fatal(err)
	}
	g := f.restart(nil)
	status := g.fxGet(g.as(AdminLogin), "status")
	if fmt.Sprint(status.body["torn_bytes_dropped"]) != fmt.Sprint(len(torn)) || status.body["state"] != "ok" {
		t.Fatalf("status: %s", status.raw)
	}
	if data, _ := os.ReadFile(path); !bytes.Equal(data, whole) {
		t.Fatal("the torn line was not removed from the file")
	}
	after := strings.Replace(g.fxReads(g.as(AdminLogin)), fmt.Sprintf(`"torn_bytes_dropped":%d`, len(torn)), `"torn_bytes_dropped":0`, 1)
	if after != before {
		t.Fatalf("reads after the drop:\n%s\n---\n%s", before, after)
	}
}

func TestADamagedFXJournalRefusesStart(t *testing.T) {
	f := setup(t, SeedSample).ready()
	fxHistory(f)
	f.s.Close()
	path := fxPath(f)
	whole, _ := os.ReadFile(path)
	middle := bytes.Index(whole, []byte(`"value":"1350"`))
	damaged := append([]byte{}, whole...)
	damaged[middle+10] = '9'
	if err := os.WriteFile(path, damaged, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := f.restartWith(nil); !errors.Is(err, ErrConfig) {
		t.Fatalf("a damaged line: %v", err)
	}
	entries := func() []appendjournal.Entry {
		if err := os.WriteFile(path, whole, 0o600); err != nil {
			t.Fatal(err)
		}
		j, entries, err := appendjournal.Open(appendjournal.Options{Dir: filepath.Dir(path), Name: fxJournalName, MaxBytes: 1 << 30})
		if err != nil {
			t.Fatal(err)
		}
		j.Close()
		return entries
	}()
	rewrite := func(change func(kind string, body string) (string, string)) (world, error) {
		dir := filepath.Dir(path)
		if err := os.RemoveAll(dir); err != nil {
			t.Fatal(err)
		}
		j, _, err := appendjournal.Open(appendjournal.Options{Dir: dir, Name: fxJournalName, MaxBytes: 1 << 30})
		if err != nil {
			t.Fatal(err)
		}
		for _, entry := range entries {
			kind, body := change(entry.Kind, string(entry.Body))
			if kind == "" {
				continue
			}
			if err := j.AppendPlain(kind, json.RawMessage(body)); err != nil {
				t.Fatal(err)
			}
		}
		j.Close()
		return f.restartWith(nil)
	}
	g, err := rewrite(func(kind, body string) (string, string) { return kind, body })
	if err != nil {
		t.Fatalf("an unchanged rewrite: %v", err)
	}
	g.s.Close()
	prepared := false
	for name, change := range map[string]func(kind, body string) (string, string){
		"an unknown field": func(kind, body string) (string, string) {
			return kind, strings.Replace(body, `"actor":"tester"`, `"actor":"tester","extra":1`, 1)
		},
		"an unknown kind": func(kind, body string) (string, string) {
			if kind == recordFXSettings {
				return "settings_v2", body
			}
			return kind, body
		},
		"no format record": func(kind, body string) (string, string) {
			if kind == recordFXFormat {
				return "", ""
			}
			return kind, body
		},
		"the format under another kind": func(kind, body string) (string, string) {
			if kind == recordFXFormat {
				return recordFXCommand, body
			}
			return kind, body
		},
		"a command under another kind": func(kind, body string) (string, string) {
			if kind == recordFXCommand {
				return "command_v2", body
			}
			return kind, body
		},
		"a command without an actor": func(kind, body string) (string, string) {
			return kind, strings.Replace(body, `"actor":"tester"`, `"actor":""`, 1)
		},
		"another format": func(kind, body string) (string, string) {
			return kind, strings.Replace(body, FXJournalFormat, "fx_journal_v2", 1)
		},
		"another seed table": func(kind, body string) (string, string) {
			return kind, strings.Replace(body, `"quanta":["EUR:0.01"`, `"quanta":["EUR:1"`, 1)
		},
		"a command before the settings": func(kind, body string) (string, string) {
			if kind == recordFXSettings {
				return "", ""
			}
			return kind, body
		},
		"a changed content digest": func(kind, body string) (string, string) {
			if !prepared && strings.Contains(body, `"kind":"snapshot_prepare"`) {
				prepared = true
				return kind, strings.Replace(body, `"content":"`, `"content":"0`, 1)
			}
			return kind, body
		},
		"a missing mark": func(kind, body string) (string, string) {
			return kind, strings.Replace(body, `,"marks":[{"workspace":"`+SampleWorkspace+`","snapshot":"s","mark":1},`, `,"marks":[`, 1)
		},
	} {
		prepared = false
		if _, err := rewrite(change); !errors.Is(err, ErrConfig) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestTheFXRecorderRefusesBeforeAppendAndFailsOnAnAppendError(t *testing.T) {
	f := setup(t, SeedSample).ready()
	f.fxWrite(func(r *fx.Registry, ws string) error { return r.SetOffset(60) })
	rec := f.s.fx.recorder
	size := rec.journal.Size()
	if err := rec.Record(fx.Op{Kind: fx.OpOffset}); !errors.Is(err, fx.ErrNotRecorded) {
		t.Fatalf("an unattributed record: %v", err)
	}
	fresh := setup(t, SeedSample).ready()
	fresh.s.fx.recorder.bound = 2048
	if err := fresh.s.fx.recorder.as("tester", "test", func() error { return fresh.s.fx.recorder.Record(fx.Op{Kind: fx.OpSnapshotStale, At: start}) }); !errors.Is(err, errFXFull) {
		t.Fatalf("a first record without room for the header: %v", err)
	}
	fresh.s.Close()
	huge := fx.Op{Kind: fx.OpObservationApproval, Reference: strings.Repeat("r", fxRecordBase)}
	if err := rec.as("tester", "test", func() error { return rec.Record(huge) }); !errors.Is(err, fx.ErrNotRecorded) || !errors.Is(err, errFXTooLarge) {
		t.Fatalf("an over-maximum record: %v", err)
	}
	bound, reserve := rec.bound, rec.reserve
	rec.bound, rec.reserve = size+1024, 900
	for kind, want := range map[string]error{fx.OpPolicyVersion: errFXReserve, fx.OpSnapshotWithdrawal: nil, fx.OpRecheckClear: nil} {
		err := rec.as("tester", "test", func() error { return rec.Record(fx.Op{Kind: kind, At: start, Workspace: "w", ID: "x"}) })
		if want == nil && err != nil || want != nil && !errors.Is(err, want) {
			t.Errorf("%s in the reserve: %v", kind, err)
		}
	}
	rec.bound = rec.journal.Size() + 100
	if err := rec.as("tester", "test", func() error { return rec.Record(fx.Op{Kind: fx.OpSnapshotStale, At: start}) }); !errors.Is(err, errFXFull) {
		t.Fatalf("a full journal: %v", err)
	}
	rec.bound, rec.reserve = bound, reserve
	if kinds := fxKinds(t, fxPath(f)); kinds["op "+fx.OpSnapshotWithdrawal] != 1 || kinds["op "+fx.OpRecheckClear] != 1 || kinds["op "+fx.OpPolicyVersion] != 0 {
		t.Fatalf("records: %v", kinds)
	}
	f.s.Close()
	g := setup(t, SeedSample).ready()
	g.fxWrite(func(r *fx.Registry, ws string) error {
		_, err := r.RecordObservation(ws, fx.ObservationInput{Key: fxKey, Revision: 1, Unit: 1, Value: "1350", Origin: fx.OriginManual, Evidence: "doc", Recorder: "clerk"})
		return err
	})
	g.s.fault = func(at string) bool { return at == "fx-append" }
	err := g.s.fx.recorder.as("tester", "test", func() error {
		_, err := g.s.fx.registry.RecordObservationApproval(g.s.Workspace(), fxKey, 1, "boss", "ok")
		return err
	})
	g.s.fault = nil
	if !errors.Is(err, fx.ErrJournal) || !g.s.fxUnavailable() {
		t.Fatalf("an append failure: %v", err)
	}
	if status := g.fxGet(g.as(AdminLogin), "status"); status.body["state"] != "failed_outcome_unknown" {
		t.Fatalf("status: %s", status.raw)
	}
	if err := g.s.fx.recorder.as("tester", "test", func() error { return g.s.fx.registry.SetOffset(60) }); !errors.Is(err, fx.ErrJournal) {
		t.Fatalf("a write after the failure: %v", err)
	}
	h := g.restart(nil)
	if h.s.fxUnavailable() {
		t.Fatal("the restart did not restore")
	}
	if views, _ := h.s.fx.registry.Observation(h.s.Workspace(), fxKey); len(views) != 1 || views[0].State != fx.ObservationAwaiting {
		t.Fatalf("after the restart: %+v", views)
	}
}

func TestFXReadsAdmitInstallationAdministratorsOfTheirWorkspaceOnly(t *testing.T) {
	f := setup(t, SeedSample).ready().restart(func(c *Config) { c.Access.FXWorkspaces = 2 })
	fxHistory(f)
	if err := f.s.fx.recorder.as("tester", "test", func() error {
		_, err := f.s.fx.registry.Prepare("other-workspace", "elsewhere", "preparer", []fx.Need{fxNeed("n", "2026-11-16")})
		return err
	}); err != nil {
		t.Fatal(err)
	}
	f.setPassword(MemberLogin, pw)
	a, m := f.as(AdminLogin), f.as(MemberLogin)
	routes := []string{}
	data, _ := os.ReadFile("boundary.go")
	source, _ := os.ReadFile("fxreads.go")
	for _, line := range strings.Split(string(data)+string(source), "\n") {
		if _, after, found := strings.Cut(line, `"GET /api/v1`); found && strings.HasPrefix(after, "/fx/") {
			routes = append(routes, after[:strings.Index(after, `"`)])
		}
	}
	documented := fxReadPaths()
	doc, err := f.s.Document()
	f.must(err)
	var listed map[string]any
	f.must(json.Unmarshal(doc, &listed))
	if len(routes) != 10 || len(documented) != len(routes) {
		t.Fatalf("routes %v", routes)
	}
	for _, route := range routes {
		if documented[route] == nil || listed["x-reads"].(map[string]any)[route] == nil {
			t.Errorf("%s is not documented", route)
		}
	}
	for _, path := range []string{"status", "snapshots", "snapshots/s", "policies/usd", "calendars/kr", "observations/bank/deal/USD/KRW/2026-11-17", "postings"} {
		if got := f.fxGet(a, path); got.status != http.StatusOK {
			t.Errorf("%s: %d %s", path, got.status, got.raw)
		}
		if got := f.fxGet(m, path); got.status != http.StatusForbidden || got.body["code"] != "permission_denied" {
			t.Errorf("a member reads %s: %d %s", path, got.status, got.raw)
		}
		separator := "?"
		if strings.Contains(path, "?") {
			separator = "&"
		}
		if got := f.fxGet(a, path+separator+"workspace=other-workspace"); got.status != http.StatusUnprocessableEntity {
			t.Errorf("a workspace parameter on %s: %d", path, got.status)
		}
	}
	elsewhere, missing := f.fxGet(a, "snapshots/elsewhere"), f.fxGet(a, "snapshots/missing")
	missing.raw = fxRequestID.ReplaceAllString(missing.raw, "")
	if elsewhere.status != http.StatusNotFound || fxRequestID.ReplaceAllString(elsewhere.raw, "") != missing.raw {
		t.Fatalf("another workspace's snapshot: %d %s against %s", elsewhere.status, elsewhere.raw, missing.raw)
	}
	for _, path := range []string{"policies/missing", "calendars/missing", "observations/bank/deal/USD/KRW/2026-11-12"} {
		if got := f.fxGet(a, path); fxRequestID.ReplaceAllString(got.raw, "") != missing.raw {
			t.Errorf("%s: %s", path, got.raw)
		}
	}
	if got := f.fxGet(a, "snapshots?limit=2"); len(got.body["snapshots"].([]any)) != 2 || got.body["next"] != "t" {
		t.Errorf("a page: %s", got.raw)
	}
	if got := f.fxGet(a, "snapshots?limit=01"); got.status != http.StatusUnprocessableEntity {
		t.Errorf("a padded page size: %s", got.raw)
	}
	if got := f.fxGet(a, "snapshots?limit=101"); got.status != http.StatusUnprocessableEntity {
		t.Errorf("a page above fx_page: %s", got.raw)
	}
	if got := f.fxGet(a, "status"); fmt.Sprint(got.body["workspace"].(map[string]any)["snapshots"]) != "5" {
		t.Errorf("the status counted another workspace: %s", got.raw)
	}
}

func TestFXJournalMeasurements(t *testing.T) {
	f := setup(t, SeedSample).ready()
	needs := []fx.Need{}
	long := strings.Repeat("x", 120)
	for n := range 1000 {
		need := fxNeed(fmt.Sprintf("%s-%04d", long, n), "2026-11-16")
		need.Customer, need.Contract = long+"c", long+"k"
		needs = append(needs, need)
	}
	began := time.Now()
	f.fxWrite(func(r *fx.Registry, ws string) error {
		if _, err := r.Prepare(ws, long, "preparer", needs); err != nil {
			return err
		}
		_, err := r.ReleaseSnapshot(ws, long, "releaser", "ok")
		return err
	})
	release := time.Since(began)
	records := fxRecords(t, fxPath(f))
	prepared := len(records[len(records)-2]["body"])
	if int64(prepared) > fxRecordBase+1000*fxNeedBytes || prepared+fxLineOverhead > appendjournal.MaxLine {
		t.Fatalf("a snapshot record of 1000 long needs takes %d bytes", prepared)
	}
	began = time.Now()
	for n := range 200 {
		key := fxKey
		key.Date = time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC).AddDate(0, 0, n).Format(time.DateOnly)
		f.fxWrite(func(r *fx.Registry, ws string) error {
			_, err := r.RecordObservation(ws, fx.ObservationInput{Key: key, Revision: 1, Unit: 1, Value: "1350", Origin: fx.OriginManual, Evidence: "doc", Recorder: "clerk"})
			return err
		})
	}
	append200 := time.Since(began)
	size := f.s.fx.journal.Size()
	began = time.Now()
	g := f.restart(nil)
	restart := time.Since(began)
	if g.s.fxUnavailable() {
		t.Fatal("the restart did not restore")
	}
	t.Logf("prepare and release of 1000 needs %v, snapshot record %d bytes, 200 durable appends %v (%v each), journal %d bytes, whole restart %v",
		release, prepared, append200, append200/200, size, restart)
}

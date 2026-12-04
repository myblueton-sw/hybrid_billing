package server

import (
	"bytes"
	"errors"
	"strings"
	"testing"

	"github.com/myblueton-sw/hybrid_billing/modules/appendjournal"
	"github.com/myblueton-sw/hybrid_billing/modules/formula"
)

func TestFormulaRestartRestoresEveryRevisionByteForByte(t *testing.T) {
	dir := t.TempDir() + "/data"
	clock := &formulaClock{now: formulaStart}
	s := mustFormulas(t, dir, clock, nil)
	formulaHistory(t, s, clock)
	want := formulaReads(t, s)
	if !strings.Contains(want, `"State":"active"`) || !strings.Contains(want, `"State":"withdrawn"`) {
		t.Fatalf("the history did not reach its states:\n%s", want)
	}
	s.Close()
	entries := formulaEntries(t, dir)
	kinds := []string{}
	for _, entry := range entries {
		kind := entry.Kind
		if entry.Kind == recordFormulaCommand {
			var command formulaEntry
			if err := strictDecode(entry.Body, &command); err != nil || command.Actor == "" || (command.Reason == "") != (command.Op.Kind == formula.OpImpactPart) {
				t.Fatalf("record %d: %v %s", entry.Seq, err, entry.Body)
			}
			kind = command.Op.Kind
		}
		kinds = append(kinds, kind)
	}
	if got := strings.Join(kinds, " "); got != "settings draft check impact impact_part impact_part impact_part approval approval_reset impact impact_part approval activate draft withdraw" {
		t.Fatalf("records: %s", got)
	}
	clock.add(-24 * 3600 * 1e9)
	again := mustFormulas(t, dir, clock, nil)
	got := formulaReads(t, again)
	again.Close()
	if got != want {
		t.Fatalf("the restored registry differs:\n%s\nwant\n%s", got, want)
	}
	if len(formulaEntries(t, dir)) != len(entries) {
		t.Fatal("an unchanged restart appended a record")
	}
}

func TestADamagedFormulaJournalStopsTheStart(t *testing.T) {
	base := t.TempDir() + "/base"
	clock := &formulaClock{now: formulaStart}
	s := mustFormulas(t, base, clock, nil)
	formulaHistory(t, s, clock)
	s.Close()
	entries := formulaEntries(t, base)
	lines := func(data []byte) [][]byte {
		return bytes.SplitAfter(bytes.TrimSuffix(data, []byte("\n")), []byte("\n"))
	}
	cases := map[string]struct {
		damage func(t *testing.T, dir string)
		want   string
	}{
		"a changed byte breaks the hash chain": {func(t *testing.T, dir string) {
			copyFormulaEntries(t, dir, entries)
			rewriteFormulaJournal(t, dir, func(data []byte) []byte {
				return bytes.Replace(data, []byte(`"reason for check"`), []byte(`"reason for chEck"`), 1)
			})
		}, appendjournal.ErrCorrupt.Error()},
		"a dropped final withdraw": {func(t *testing.T, dir string) {
			copyFormulaEntries(t, dir, entries)
			rewriteFormulaJournal(t, dir, func(data []byte) []byte {
				all := lines(data)
				return bytes.Join(all[:len(all)-1], nil)
			})
		}, appendjournal.ErrTruncated.Error()},
		"a torn final line": {func(t *testing.T, dir string) {
			copyFormulaEntries(t, dir, entries)
			rewriteFormulaJournal(t, dir, func(data []byte) []byte { return data[:len(data)-20] })
		}, appendjournal.ErrTruncated.Error()},
		"a removed middle record": {func(t *testing.T, dir string) {
			copyFormulaEntries(t, dir, append(append([]appendjournal.Entry{}, entries[:3]...), entries[4:]...))
		}, "formula journal record 4: an impact part outside its impact"},
		"a command before the settings": {func(t *testing.T, dir string) {
			copyFormulaEntries(t, dir, entries[1:])
		}, "formula journal record 1: the first record is not the settings record"},
		"an unknown record kind": {func(t *testing.T, dir string) {
			copyFormulaEntries(t, dir, append(append([]appendjournal.Entry{}, entries...), appendjournal.Entry{Kind: "note", Body: []byte(`{}`)}))
		}, "formula journal record 16: a discard record without an incomplete impact before it, or an unknown record kind"},
		"a stray discard": {func(t *testing.T, dir string) {
			copyFormulaEntries(t, dir, append(append([]appendjournal.Entry{}, entries...), appendjournal.Entry{Kind: recordFormulaDiscard, Body: []byte(`{"from":4,"records":2}`)}))
		}, "a discard record without an incomplete impact before it"},
		"a command without an actor": {func(t *testing.T, dir string) {
			forged := append([]appendjournal.Entry{}, entries...)
			forged[len(forged)-1].Body = bytes.Replace(forged[len(forged)-1].Body, []byte(`"actor":"actor-withdraw 2"`), []byte(`"actor":""`), 1)
			copyFormulaEntries(t, dir, forged)
		}, "a command without an actor"},
		"a command with an unknown member": {func(t *testing.T, dir string) {
			forged := append([]appendjournal.Entry{}, entries...)
			forged[len(forged)-1].Body = bytes.Replace(forged[len(forged)-1].Body, []byte(`"actor":`), []byte(`"extra":1,"actor":`), 1)
			copyFormulaEntries(t, dir, forged)
		}, "unknown field"},
		"a forged activation by the author": {func(t *testing.T, dir string) {
			forged := append([]appendjournal.Entry{}, entries...)
			forged[12].Body = bytes.Replace(forged[12].Body, []byte(`"actor":"activator"`), []byte(`"actor":"author"`), 1)
			copyFormulaEntries(t, dir, forged)
		}, "the formula journal failed or does not replay"},
	}
	for name, c := range cases {
		dir := t.TempDir() + "/data"
		c.damage(t, dir)
		_, err := startFormulas(t, dir, &formulaClock{now: formulaStart}, nil)
		if !errors.Is(err, ErrConfig) || !strings.Contains(err.Error(), "formula journal") || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func impactRun(t *testing.T) (string, []appendjournal.Entry) {
	t.Helper()
	dir := t.TempDir() + "/run"
	clock := &formulaClock{now: formulaStart}
	s := mustFormulas(t, dir, clock, nil)
	ws := s.Workspace()
	formulaDo(t, s, "draft", func(r *formula.Registry) error { return errOf(r.Draft(ws, "pricing", 1, "author", formulaSet(t, "2"))) })
	formulaDo(t, s, "check", func(r *formula.Registry) error { return errOf(r.RunCheck(ws, "pricing", 1, "checker")) })
	formulaDo(t, s, "impact", func(r *formula.Registry) error {
		return errOf(r.RecordImpact(ws, "pricing", 1, "worker", formulaImpact(0, 600)))
	})
	s.Close()
	entries := formulaEntries(t, dir)
	if len(entries) != 7 {
		t.Fatalf("%d records", len(entries))
	}
	return ws, entries
}

func TestAnIncompleteFinalImpactIsDroppedAndReported(t *testing.T) {
	ws, entries := impactRun(t)
	dir := t.TempDir() + "/data"
	copyFormulaEntries(t, dir, entries[:5])
	logs := &logBuffer{}
	clock := &formulaClock{now: formulaStart}
	s := mustFormulas(t, dir, clock, capturing(logs))
	view, _ := s.formula.registry.Revision(ws, "pricing", 1)
	if view.State != formula.StateChecked || view.Impact != nil || s.formula.dropped == nil || *s.formula.dropped != (formulaDiscard{From: 4, Records: 2}) {
		t.Fatalf("%+v %+v", view, s.formula.dropped)
	}
	if !strings.Contains(logs.String(), "an incomplete impact at the end was dropped") || !strings.Contains(logs.String(), "from=4 records=2") {
		t.Fatalf("not reported: %s", logs.String())
	}
	clock.add(60e9)
	formulaDo(t, s, "impact", func(r *formula.Registry) error {
		return errOf(r.RecordImpact(ws, "pricing", 1, "worker", formulaImpact(0, 3)))
	})
	s.Close()
	kinds := []string{}
	for _, entry := range formulaEntries(t, dir) {
		kinds = append(kinds, entry.Kind)
	}
	if got := strings.Join(kinds, " "); got != "settings command command command command discard command command" {
		t.Fatalf("%s", got)
	}
	again := mustFormulas(t, dir, clock, nil)
	defer again.Close()
	if view, _ := again.formula.registry.Revision(ws, "pricing", 1); view.Impact == nil || len(view.Impact.Impact.Differences) != 3 || again.formula.dropped != nil {
		t.Fatalf("after the discard: %+v", view.Impact)
	}
}

func TestATornFinalPartBecomesAnIncompleteImpactAndIsDiscarded(t *testing.T) {
	ws, entries := impactRun(t)
	dir := t.TempDir() + "/data"
	copyFormulaEntries(t, dir, entries[:5])
	rewriteFormulaJournal(t, dir, func(data []byte) []byte { return append(data, []byte(`{"seq":6,"prev":"`)...) })
	logs := &logBuffer{}
	clock := &formulaClock{now: formulaStart}
	s := mustFormulas(t, dir, clock, capturing(logs))
	view, _ := s.formula.registry.Revision(ws, "pricing", 1)
	if view.State != formula.StateChecked || view.Impact != nil || s.formula.dropped == nil || *s.formula.dropped != (formulaDiscard{From: 4, Records: 2}) {
		t.Fatalf("%+v %+v", view, s.formula.dropped)
	}
	if !strings.Contains(logs.String(), "an unconfirmed torn final line was dropped") || !strings.Contains(logs.String(), "an incomplete impact at the end was dropped") {
		t.Fatalf("not reported: %s", logs.String())
	}
	s.Close()
	kinds := []string{}
	for _, entry := range formulaEntries(t, dir) {
		kinds = append(kinds, entry.Kind)
	}
	if got := strings.Join(kinds, " "); got != "settings command command command command discard" {
		t.Fatalf("%s", got)
	}
	again := mustFormulas(t, dir, clock, nil)
	defer again.Close()
	if again.formula.dropped != nil {
		t.Fatal("the discard was not durable")
	}
}

func TestAnIncompleteImpactBeforeOtherRecordsStopsTheStart(t *testing.T) {
	_, entries := impactRun(t)
	for name, list := range map[string][]appendjournal.Entry{
		"a later command":         append(append([]appendjournal.Entry{}, entries[:5]...), entries[1]),
		"a later settings record": append(append([]appendjournal.Entry{}, entries[:5]...), entries[0]),
		"a discard of another batch": append(append([]appendjournal.Entry{}, entries[:5]...),
			appendjournal.Entry{Kind: recordFormulaDiscard, Body: []byte(`{"from":4,"records":3}`)}),
	} {
		dir := t.TempDir() + "/data"
		copyFormulaEntries(t, dir, list)
		_, err := startFormulas(t, dir, &formulaClock{now: formulaStart}, nil)
		if !errors.Is(err, ErrConfig) || !strings.Contains(err.Error(), "formula journal record") {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestLoweringAFormulaLimitBelowTheJournalRefusesStartNamingIt(t *testing.T) {
	dir := t.TempDir() + "/data"
	clock := &formulaClock{now: formulaStart}
	wide := func(c *Config) {
		c.Access = DefaultAccessSettings()
		c.Access.FormulaWorkspaces, c.Access.FormulaJournalReserveMiB = 2, 16
	}
	s := mustFormulas(t, dir, clock, wide)
	ws := s.Workspace()
	for _, place := range []struct {
		workspace, set string
		revision       int
	}{{ws, "a", 1}, {ws, "a", 2}, {ws, "a", 3}, {ws, "b", 1}, {"other-ws", "a", 1}} {
		formulaDo(t, s, "draft", func(r *formula.Registry) error {
			return errOf(r.Draft(place.workspace, place.set, place.revision, "author", formulaSet(t, "2")))
		})
	}
	formulaDo(t, s, "check", func(r *formula.Registry) error { return errOf(r.RunCheck(ws, "a", 1, "checker")) })
	for _, size := range []int{300, 2, 5} {
		formulaDo(t, s, "impact", func(r *formula.Registry) error {
			return errOf(r.RecordImpact(ws, "a", 1, "worker", formulaImpact(0, size)))
		})
	}
	view, _ := s.formula.registry.Revision(ws, "a", 1)
	grant := formula.Approval{Request: "req-1", RequestDigest: formulaDigestA, Policy: "policy-1", Requester: "requester", Approvers: []string{"approver"},
		Subject: view.Impact.Subject, Amount: "1000"}
	formulaDo(t, s, "approval", func(r *formula.Registry) error { return errOf(r.RecordApproval(ws, "a", 1, grant)) })
	formulaDo(t, s, "reset", func(r *formula.Registry) error { return errOf(r.ResetApproval(ws, "a", 1, "server")) })
	s.Close()
	for _, c := range []struct {
		change  func(*AccessSettings)
		setting string
		holds   string
	}{
		{func(a *AccessSettings) { a.FormulaWorkspaces = 1 }, "formula_workspaces", "2 workspaces"},
		{func(a *AccessSettings) { a.FormulaSets = 1 }, "formula_sets", "2 sets in one workspace"},
		{func(a *AccessSettings) { a.FormulaRevisions = 2 }, "formula_revisions", "3 revisions of one set"},
		{func(a *AccessSettings) { a.FormulaHistory = 2 }, "formula_history", "3 replaced impacts of one revision"},
		{func(a *AccessSettings) { a.FormulaSubjects = 299 }, "formula_impact_subjects", "300 subjects in one impact"},
	} {
		_, err := startFormulas(t, dir, clock, func(cfg *Config) {
			wide(cfg)
			c.change(&cfg.Access)
		})
		if !errors.Is(err, ErrConfig) || !strings.HasSuffix(err.Error(), ": "+c.setting) || !strings.Contains(err.Error(), "it holds "+c.holds) {
			t.Errorf("%s: %v", c.setting, err)
		}
	}
	before := len(formulaEntries(t, dir))
	again := mustFormulas(t, dir, clock, func(cfg *Config) {
		wide(cfg)
		cfg.Access.FormulaSubjects = 300
	})
	again.Close()
	after := formulaEntries(t, dir)
	var settings formulaJournalSettings
	if len(after) != before+1 || strictDecode(after[len(after)-1].Body, &settings) != nil || settings.Subjects != 300 || settings.Profile != "formula-prelaunch" {
		t.Fatalf("the changed settings were not recorded: %s", after[len(after)-1].Body)
	}
}

func TestAChangedFormulaProfileRefusesStartWhileTheJournalHoldsItsChecks(t *testing.T) {
	_, entries := impactRun(t)
	for name, list := range map[string][]appendjournal.Entry{"a draft": entries[:2], "a check": entries[:3]} {
		dir := t.TempDir() + "/data"
		forged := append([]appendjournal.Entry{}, list...)
		for index := range forged {
			forged[index].Body = bytes.ReplaceAll(forged[index].Body, []byte(`"revision":"1"}`), []byte(`"revision":"2"}`))
		}
		copyFormulaEntries(t, dir, forged)
		_, err := startFormulas(t, dir, &formulaClock{now: formulaStart}, nil)
		if !errors.Is(err, ErrConfig) || !strings.HasSuffix(err.Error(), ": formula profile") || !strings.Contains(err.Error(), "profile formula-prelaunch revision 2, the formula profile is formula-prelaunch revision 1") {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestTheSettingsRecordLimitIsExact(t *testing.T) {
	stored := func(count int) string {
		dir := t.TempDir() + "/data"
		list := make([]appendjournal.Entry, 0, count)
		for index := 0; index < count; index++ {
			settings := DefaultAccessSettings().formulaJournalSettings()
			settings.Subjects = 1 + index%2
			body, err := encodeFormulaRecord(settings)
			if err != nil {
				t.Fatal(err)
			}
			list = append(list, appendjournal.Entry{Kind: recordFormulaSettings, Body: body})
		}
		copyFormulaEntries(t, dir, list)
		return dir
	}
	clock := &formulaClock{now: formulaStart}
	dir := stored(formulaSettingsLimit - 1)
	s := mustFormulas(t, dir, clock, nil)
	s.Close()
	if got := len(formulaEntries(t, dir)); got != formulaSettingsLimit {
		t.Fatalf("1,023 records and a change: %d records", got)
	}
	again := mustFormulas(t, dir, clock, nil)
	again.Close()
	if _, err := startFormulas(t, stored(formulaSettingsLimit), clock, nil); !errors.Is(err, ErrConfig) || !strings.Contains(err.Error(), "holds 1024 settings records") {
		t.Fatalf("1,024 records and a change: %v", err)
	}
}

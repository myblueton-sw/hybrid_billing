package commitment

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func TestThePeriodPrintsAreFrozen(t *testing.T) {
	c := commitmentOf("c1", PaymentAll, "100", RecoveryCharged)
	one := []VersionStamp{{Number: 1, Digest: "d"}}
	extended := monthly("c1", "s", "1", "5", credit("k", PartRecurring, "1", "s"), swap(AdjustExchangeOut, "x", "2", "c2"))
	extended.Source = SourceRef{CountKey: "key", Run: "run", Manifest: "man"}
	if got := periodDigest("ws", c, "2026-01", 1, extended, one); got != "283a31c49eb01c12bf0c343644d3839015da483f233ac2925ca3c277110fdbac" {
		t.Fatalf("the v2 period print with a source reference, usage keys, adjustments and a stated value moved: %s", got)
	}
	plain := Facts{Recurring: "1", Amortized: "0", Lines: []Line{used("s", "acct-a", "1", "0", "1")}}
	if got := periodDigest("ws", c, "2026-01", 1, plain, one); got != "52958530ba46dcf31f5807686cb3d316026427776be67d59544c656750f85653" {
		t.Fatalf("the v1 period print moved: %s", got)
	}
}

func TestTheJournalEncodingIsPinned(t *testing.T) {
	_, rec := journey(t)
	digest := sha256.New()
	for _, body := range rec.bodies {
		digest.Write(body)
		digest.Write([]byte("\n"))
	}
	if got := hex.EncodeToString(digest.Sum(nil)); got != "8b7d00113d608bc60b9a7a1fe0f1f4513f6282019f82cfa200588e880e6f6dd8" {
		t.Fatalf("the journal of the journey moved: %s", got)
	}
	ops := rec.ops(t)
	for kind, want := range map[string][]string{
		OpRestale: {`{"kind":"restale","at":"2026-11-13T03:00:00Z","workspace":"ws","actor":"","reason":"normalize_superseded","port_key":"count-1","parts":1}`,
			`{"kind":"part","at":"2026-11-13T03:00:00Z","workspace":"ws","actor":"","part":{"index":1,"lines":[{"stale":{"provider":"aws","payer":"payer-1","month":"2026-03"}}]}}`},
		OpSnapshotRelease: {`{"kind":"snapshot_release","at":"2026-11-13T03:00:00Z","workspace":"ws","actor":"carol","month":"2026-03","number":1,"provider":"aws","payer":"payer-1","digest":"e9bad6c2f865b5d7a9b3f53070e8e0db0a270b60a5bf3f2c3a78a182815693fb","parts":1}`,
			`{"kind":"part","at":"2026-11-13T03:00:00Z","workspace":"ws","actor":"","part":{"index":1,"lines":[{"answer":{"port":"rights","args":["carol","approve_commitment_changes"],"held":true}}]}}`},
		OpRecovery: {`{"kind":"recovery","at":"2026-11-13T03:00:00Z","workspace":"ws","actor":"alice","id":"g1","recovery":{"id":"e1","customer":"A","amount":"100","currency":"USD","evidence":{"kind":"issued_document","reference":"inv-e1"}}}`},
		OpVersion: {`{"kind":"version","at":"2026-11-13T03:00:00Z","workspace":"ws","actor":"alice","id":"g1","version":{"number":2,"from":"2026-02-01","payer":"payer-1","scope":"accounts","end":"2026-12-31","state":"active","author":"alice"},"result":{"digest":"76c97cefa65726e2ab999a3cf8be8d714e8ba679e7fba5512401f8a508baa8b3"},"parts":1}`,
			`{"kind":"part","at":"2026-11-13T03:00:00Z","workspace":"ws","actor":"","part":{"index":1,"lines":[{"account":"acct-a"},{"account":"acct-b"},{"recovered":"A"}]}}`},
		OpCommitment: {`{"kind":"commitment","at":"2026-11-13T03:00:00Z","workspace":"ws","actor":"","commitment":{"id":"c1","provider":"aws","payer_account":"payer-1","kind":"savings_plan","currency":"USD","first":"2026-01","last":"2026-12","payment":"no_upfront","prepaid":"0","quantum":"0.01","recovery":"charged"}}`},
		OpSeal:       {`{"kind":"seal","at":"2026-11-13T03:00:00Z","workspace":"ws","actor":"","id":"c1","month":"2026-03","number":1,"result":{"state":"sealed"}}`},
	} {
		index := headerIndex(t, ops, kind, 0)
		for offset, line := range want {
			if got := string(rec.bodies[index+offset]); got != line {
				t.Errorf("%s record %d:\n got %s\nwant %s", kind, offset, got, line)
			}
		}
	}
}

func TestNewMembersAreOmittedWhenZero(t *testing.T) {
	body, err := json.Marshal(Op{Kind: OpSeal, At: time.Date(2026, 1, 2, 3, 4, 5, 6, time.UTC), Workspace: "ws", Facts: &FactsRecord{Recurring: "1", Amortized: "0"},
		Version: &VersionRecord{}, Input: &InputRecord{}, Result: &ResultRecord{}})
	want := `{"kind":"seal","at":"2026-01-02T03:04:05.000000006Z","workspace":"ws","actor":"","version":{"number":0,"from":"","payer":"","scope":"","end":"","state":"","author":""},` +
		`"facts":{"recurring":"1","amortized":"0"},"input":{"kind":"","provider":"","payer":"","number":0,"from":"","to":"","author":""},"result":{}}`
	if err != nil || string(body) != want {
		t.Fatalf("optional members:\n got %s\nwant %s", body, want)
	}
	line, _ := json.Marshal(PartLine{Line: &LineRecord{Source: "s", Kind: LineUnused, Commitment: "c1", Recurring: "1", Amortized: "0"}})
	if string(line) != `{"line":{"source":"s","kind":"unused","commitment":"c1","recurring":"1","amortized":"0"}}` {
		t.Fatalf("an unused line: %s", line)
	}
}

func TestTheRecordBoundIsComputedFromTheLimits(t *testing.T) {
	if RecordBound() != 333246 || recordBound != boundOf() {
		t.Fatalf("the record bound moved: %d", RecordBound())
	}
	widest := 0
	for _, line := range []PartLine{{Line: &LineRecord{}}, {Answer: &AnswerRecord{}}, {Sale: &SaleRecord{}}} {
		fillLine(&line)
		body, _ := json.Marshal(line)
		widest = max(widest, len(body))
	}
	if RecordBound() < PartSize*widest {
		t.Fatalf("a full part of the widest line does not fit: %d < %d", RecordBound(), PartSize*widest)
	}
}

func fillLine(line *PartLine) {
	switch {
	case line.Line != nil:
		fillValue(line.Line)
	case line.Answer != nil:
		fillValue(line.Answer)
		line.Answer.Args = []string{line.Answer.Port, line.Answer.Port, line.Answer.Port, line.Answer.Port}
	default:
		fillValue(line.Sale)
	}
}

func fillValue(value any) {
	text := strings.Repeat("i", maxIDBytes)
	switch v := value.(type) {
	case *LineRecord:
		*v = LineRecord{Source: text, Kind: text, Commitment: text, Account: text, Recurring: text, Amortized: text, List: text, Usage: text}
	case *AnswerRecord:
		*v = AnswerRecord{Port: text, Held: true, Customer: text, Found: true, Counted: true, Usable: true, Ready: true, CountKey: text, Run: text, Manifest: text, Truncated: true}
	case *SaleRecord:
		*v = SaleRecord{Customer: text, ID: text, Version: text, Method: text, Fee: text, FeeOnUnused: true, Share: text, Mode: text}
	}
}

func TestTheJournalSourceHasNoFloatingPointOrComments(t *testing.T) {
	body := readSource("journal.go")
	if body == "" {
		t.Fatal("journal.go not read")
	}
	for _, word := range []string{"float", "Float", "big.Rat", "//", "/*", "1e"} {
		if strings.Contains(body, word) {
			t.Errorf("journal.go contains %q", word)
		}
	}
}

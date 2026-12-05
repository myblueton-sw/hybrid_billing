package claims

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/myblueton-sw/hybrid_billing/modules/appendjournal"
)

type fileRecorder struct {
	j *appendjournal.Journal
}

func (f fileRecorder) Record(op Op) error { return f.j.Append(op.Kind, op) }

func reopen(t *testing.T, dir string, torn bool) ([]Op, error) {
	t.Helper()
	j, entries, err := appendjournal.Open(appendjournal.Options{Dir: dir, Name: "journal", MaxBytes: 1 << 20, DropTorn: torn})
	if err != nil {
		return nil, err
	}
	defer j.Close()
	ops := []Op{}
	for _, entry := range entries {
		op, err := DecodeOp(entry.Body)
		if err != nil || op.Kind != entry.Kind {
			t.Fatalf("entry %d: %v", entry.Seq, err)
		}
		ops = append(ops, op)
	}
	return ops, nil
}

func TestTornLastRecord(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "claims")
	j, _, err := appendjournal.Open(appendjournal.Options{Dir: dir, Name: "journal", MaxBytes: 1 << 20, DropTorn: true})
	if err != nil {
		t.Fatal(err)
	}
	clock := &testClock{now: start}
	live, _ := NewRegistry(testProfile(t), journalLimits(), clock.read)
	if err := live.Restore(nil, fileRecorder{j}); err != nil {
		t.Fatal(err)
	}
	everyKind(t, live, clock)
	j.Close()
	whole, err := reopen(t, dir, true)
	if err != nil {
		t.Fatal(err)
	}
	again, err := restored(t, journalLimits(), whole)
	if err != nil || dump(again, clock.read()) != dump(live, clock.read()) {
		t.Fatalf("the file journal restores: %v", err)
	}
	torn, _ := json.Marshal(Op{Kind: OpRelease, At: clock.read(), Workspace: "ws", Actor: "runner-1", ID: "x-apr"})
	file, err := os.OpenFile(filepath.Join(dir, "journal.jsonl"), os.O_APPEND|os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	file.Write(append([]byte(`{"seq":99,"prev":"","kind":"release","body":`), torn[:len(torn)/2]...))
	file.Close()
	if _, err := reopen(t, dir, false); !errors.Is(err, appendjournal.ErrTruncated) {
		t.Fatalf("without dropping: %v", err)
	}
	dropped, err := reopen(t, dir, true)
	if err != nil || len(dropped) != len(whole) {
		t.Fatalf("the torn record is dropped: %v %d %d", err, len(dropped), len(whole))
	}
	again, err = restored(t, journalLimits(), dropped)
	if err != nil || dump(again, clock.read()) != dump(live, clock.read()) {
		t.Fatalf("the state before the torn record: %v", err)
	}
	if v, _ := again.Application("ws", "x-apr"); v.State != StateReserved {
		t.Fatalf("the torn release did not happen: %+v", v.State)
	}
}

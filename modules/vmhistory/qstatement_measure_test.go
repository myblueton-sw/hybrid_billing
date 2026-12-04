package vmhistory

import (
	"encoding/json"
	"fmt"
	"os"
	"testing"
	"time"
)

func uuidLike(prefix string, n int) string {
	return fmt.Sprintf("%s%08x-0000-4000-8000-%012x", prefix, n, n)[:36]
}

func TestMeasuredQuantityStatementBytes(t *testing.T) {
	vm, key := uuidLike("a", 1), uuidLike("b", 2)
	from := october
	citation, _ := json.Marshal(QuantityCitation{VM: vm, Key: key, From: from, To: from.Add(day), CPUSeconds: times(64, 31*86400),
		MemoryByteSeconds: times(512*gib, 31*86400), DiskByteSeconds: times(4096*gib, 31*86400)})
	exclusion, _ := json.Marshal(QuantityExclusion{VM: vm, Key: key, From: from, To: from.Add(day), Reasons: []string{AggregateUnapproved}})
	if len(citation) > 300 || len(exclusion) > 200 {
		t.Fatalf("citation %d B, exclusion %d B", len(citation), len(exclusion))
	}
	t.Logf("a citation run with 36-byte identifiers is %d B and an exclusion run %d B; RecordBound holds about %d runs", len(citation)+1, len(exclusion)+1, (RecordBound-RecordFrame-400)/(len(citation)+1))
}

func TestMeasuredQuantitySealTimeAtTheBound(t *testing.T) {
	if os.Getenv("VMHISTORY_MEASURE") == "" {
		t.Skip("set VMHISTORY_MEASURE=1 to build 15,500 approved VM days and time the seal, without the race detector")
	}
	const vms, days = 500, 31
	settings := sceneSettings()
	settings.Limits.Assets, settings.Limits.MaxPeriod = vms+10, 40*day
	settings.JournalBytes, settings.WorkspaceBytes = 1<<32, 1<<31
	s := &scene{orgs: &orgPort{known: map[string][]string{"ws1": {"org-1"}}}, standings: collections{}, settings: settings}
	s.harness, s.journal = journaled(t, settings, s.ports())
	key := uuidLike("c", 3)
	ids := make([]string, vms)
	for n := range vms {
		ids[n] = uuidLike("d", n)
		s.asset(machine(ids[n]))
		s.span(sized(ids[n]+"s", ids[n], -240, 24*days, "4", "16 GiB", "200 GiB", key))
	}
	s.mapKey("map", key, "org-1", october.Add(-10*day), time.Time{})
	built := time.Now()
	s.seal(days, ids...)
	t.Logf("15,500 VM-day aggregates proposed and approved in %s", time.Since(built))
	from, to := october, october.Add(days*day)
	began := time.Now()
	drafted := s.qdraft("org-1", from, to)
	draftTime := time.Since(began)
	began = time.Now()
	if _, err := s.r.SealQuantityStatement("ws1", "vc-1", "q-ref", drafted, "carol"); err != nil {
		t.Fatal(err)
	}
	sealTime := time.Since(began)
	line := s.journal.lines[len(s.journal.lines)-1]
	if len(drafted.Citations) != vms || int64(len(line))+RecordFrame > RecordBound || sealTime > 20*time.Second {
		t.Fatalf("%d citations, %d B, seal %s", len(drafted.Citations), len(line), sealTime)
	}
	t.Logf("at %d VM-days: draft %s, seal %s (draft, compare, claim check and append under the workspace lock); the record is %d B", vms*days, draftTime, sealTime, len(line))
}

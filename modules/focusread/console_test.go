package focusread

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestConsoleCostsBinding(t *testing.T) {
	root := t.TempDir()
	data := filepath.Join(root, "console")
	if e := os.Mkdir(data, 0700); e != nil {
		t.Fatal(e)
	}
	now := time.Date(2027, 1, 14, 12, 0, 0, 0, time.UTC)
	const account = "111122223333"
	req := Request{Workspace: "aws-" + account, SubAccountID: account, Connection: "aws-focus", Period: "2027-01", Export: "fixture", Downloads: filepath.Join(root, "downloads")}
	r := Result{State: Complete, Rows: 1, Revision: 1, ExecutionID: "run"}
	services := []ServiceCost{{Currency: "USD", Service: "Compute", Amount: "-0.001"}, {Currency: "USD", Amount: "-0.001", Total: true}}
	dir := filepath.Join(req.Downloads, req.Workspace, req.Connection, documentDir(req.Export, req.Period))
	if e := os.MkdirAll(dir, 0700); e != nil {
		t.Fatal(e)
	}
	if _, e := revisionFor(dir, r.ExecutionID); e != nil {
		t.Fatal(e)
	}
	publish := func() {
		if e := PublishConsole(data, "workspace", req, r, services, now); e != nil {
			t.Fatal(e)
		}
	}
	publish()
	if got, e := ReadConsole(data, "workspace", account, now); e != nil || got.Services[0].Amount != "-0.001" {
		t.Fatal(e)
	}
	refuse := func(ws, a string, when time.Time) {
		if _, e := ReadConsole(data, ws, a, when); e == nil {
			t.Fatal("unverified read")
		}
	}
	refuse("other", account, now)
	refuse("workspace", "444455556666", now)
	refuse("workspace", account, now.Add(21*time.Minute))
	refuse("workspace", account, now.Add(-time.Minute))
	if e := os.WriteFile(filepath.Join(data, "aws-console.json"), make([]byte, 80), 0600); e != nil {
		t.Fatal(e)
	}
	refuse("workspace", account, now)
	publish()
	if _, e := revisionFor(dir, "new"); e != nil {
		t.Fatal(e)
	}
	refuse("workspace", account, now)
}

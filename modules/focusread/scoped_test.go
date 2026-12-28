package focusread

import (
	"context"
	"testing"
)

func TestScopedReaderIsolation(t *testing.T) {
	ex := buildExport(t, testExec, -1)
	store := &mapStore{objects: ex.objects()}
	req := testRequest(t)
	req.ExpectedExportARN = "wrong"
	if _, err := Read(context.Background(), store, req); err == nil {
		t.Fatal("unexpected export")
	}
	req.ExpectedExportARN = ""
	req.SubAccountID = testAccount
	for i, f := range ex.files {
		rows := "SubAccountId,BilledCost\n" + testAccount + ",2\n"
		if i == 0 {
			rows += testAccount + ",3\n"
		}
		store.objects[f.key] = gz(t, rows)
	}
	r, err := Read(context.Background(), store, req)
	if err != nil || r.State != Complete || r.Rows != 3 {
		t.Fatal(r.State, err)
	}
	req.SubAccountID = "999988887777"
	if _, err := Read(context.Background(), store, req); err == nil {
		t.Fatal("reused another account's data")
	}
	req.Downloads = t.TempDir()
	r, err = Read(context.Background(), store, req)
	if err != nil || r.State != Partial || len(r.Files) != 0 {
		t.Fatal("accepted foreign rows", err)
	}
}

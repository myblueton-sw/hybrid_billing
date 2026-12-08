package sourcefile

import (
	"bytes"
	"reflect"
	"strings"
	"testing"

	"github.com/myblueton-sw/hybrid_billing/modules/intake"
)

func ignoring(names ...string) func(string) bool {
	return func(field string) bool {
		for _, name := range names {
			if name == field {
				return true
			}
		}
		return false
	}
}

func TestIgnoredColumnsAreAdmittedAndDroppedFromRowsWhileUnknownOnesAreRefused(t *testing.T) {
	c, _ := newChecker(t, Synthetic{}, nil)
	e := expect()
	e.Ignore = ignoring("x_Operation", "x_ServiceCode", "billed")
	data := []byte("billed,currency,x_Operation,x_ServiceCode\n1.50,USD,RunInstances,AmazonEC2\n2,EUR,,AmazonS3\n")
	held, err := c.Check(bytes.NewReader(data), e)
	if err != nil {
		t.Fatal(err)
	}
	result, rows := held.Result(), held.Rows()
	if result.Digest != sum(data) || result.Size != int64(len(data)) || !result.Passed() || result.Unscanned {
		t.Fatalf("result %+v", result)
	}
	var kept []byte
	if err := held.Commit(func(body []byte) (string, error) { kept = append([]byte(nil), body...); return sum(body), nil }); err != nil || !bytes.Equal(kept, data) {
		t.Fatalf("the stored original differs from the file: %v", err)
	}
	if len(rows) != 2 {
		t.Fatalf("rows %d", len(rows))
	}
	for _, row := range rows {
		if _, found := row.Cells["x_Operation"]; found || len(row.Cells) != 2 || row.Cells["billed"].Text == "" {
			t.Errorf("an ignored cell reached the rows or a mapped one was dropped: %+v", row.Cells)
		}
	}
	unknown := []byte("billed,currency,x_Operation,x_Unknown\n1,USD,a,b\n")
	if got := refused(t, c, unknown, e); !reflect.DeepEqual(got.Fields, []string{"x_Unknown"}) || !hasReason(got, UnexpectedField) || got.Bodies != intake.Failed {
		t.Errorf("an unknown column beside ignored ones %+v", got)
	}
	if got := refused(t, c, data, expect()); !reflect.DeepEqual(got.Fields, []string{"x_Operation", "x_ServiceCode"}) {
		t.Errorf("without the ignored list the columns are unexpected %+v", got)
	}
	records := []byte(`[{"billed":"1","currency":"USD","x_Operation":"a"}]`)
	if rows := admittedRows(t, c, records, e); len(rows) != 1 || len(rows[0].Cells) != 2 {
		t.Errorf("records %+v", rows)
	}
	cells := Expect{WorkspaceID: "ws1", Layout: Cells, Allow: allowed, Ignore: ignoring("x_Operation")}
	cellRows := []byte(`[{"Key":"k1","Cells":[{"Name":"billed","Text":"1","Null":false},{"Name":"currency","Text":"USD","Null":false},{"Name":"x_Operation","Text":"a","Null":false}]}]`)
	if rows := admittedRows(t, c, cellRows, cells); len(rows) != 1 || len(rows[0].Cells) != 2 {
		t.Errorf("cells %+v", rows)
	}
	if rows := admittedRows(t, c, gzipped(t, data), e); len(rows) != 2 || len(rows[0].Cells) != 2 {
		t.Errorf("gzip %+v", rows)
	}
}

func admittedRows(t *testing.T, c *Checker, data []byte, e Expect) []Row {
	t.Helper()
	held, err := c.Check(bytes.NewReader(data), e)
	if err != nil {
		t.Fatalf("expected admission: %v", err)
	}
	defer held.Wipe()
	return held.Rows()
}

func TestAnUnscannedFileIsAdmittedOnlyWhenTheExpectationSaysSo(t *testing.T) {
	c, _ := newChecker(t, nil, nil)
	if got := refused(t, c, []byte(clean), expect()); got.Scan != intake.NotRun || got.Unscanned || !reflect.DeepEqual(got.Reasons, []string{ScanNotRun}) {
		t.Errorf("without admission the file is refused scan_not_run %+v", got)
	}
	e := expect()
	e.AdmitUnscanned = true
	held, err := c.Check(strings.NewReader(clean), e)
	if err != nil {
		t.Fatal(err)
	}
	got := held.Result()
	held.Wipe()
	if got.Passed() || !got.Admitted() || !got.Unscanned || got.Scan != intake.NotRun || len(got.Reasons) != 0 || got.Digest != sum([]byte(clean)) {
		t.Errorf("admitted unscanned %+v", got)
	}
	if got := refused(t, c, []byte("billed,currency,note\n1,USD,x\n"), e); !hasReason(got, UnexpectedField) || hasReason(got, ScanNotRun) {
		t.Errorf("admission lifts only the scan refusal %+v", got)
	}
	if got := refused(t, c, []byte("billed,billed\n1,2\n"), e); !hasReason(got, SyntaxInvalid) || got.Syntax != intake.Failed {
		t.Errorf("a syntax fault is still refused %+v", got)
	}
	broken, _ := newChecker(t, brokenScanner{}, nil)
	if got := refused(t, broken, []byte(clean), e); !hasReason(got, ScanUnavailable) || got.Unscanned {
		t.Errorf("a failing scanner is not an absent one %+v", got)
	}
	scanning, _ := newChecker(t, Synthetic{}, nil)
	if got := passed(t, scanning, []byte(clean), e); got.Unscanned || got.Scan != intake.Passed {
		t.Errorf("a scanned file never carries the unscanned mark %+v", got)
	}
	if got := refused(t, scanning, []byte("billed,currency\n1,"+SyntheticSignature+"\n"), e); !hasReason(got, ScanInfected) {
		t.Errorf("an infected file %+v", got)
	}
}

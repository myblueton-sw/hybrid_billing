package sourcefile

import (
	"bytes"
	"encoding/csv"
	"errors"
	"fmt"
	"reflect"
	"strconv"
	"strings"
	"testing"

	"github.com/myblueton-sw/hybrid_billing/modules/intake"
	"github.com/myblueton-sw/hybrid_billing/packages/primitives/decimal"
)

func profile(t testing.TB) decimal.Profile {
	t.Helper()
	made, err := decimal.NewProfile(decimal.ProfileSpec{ID: "parse", Revision: "1", InputIntegerDigits: 12, InputScale: 4, ResultIntegerDigits: 14, ResultScale: 4, IntermediateDigits: 40})
	if err != nil {
		t.Fatal(err)
	}
	return made
}

func valued(t testing.TB) Expect {
	return Expect{WorkspaceID: "ws1", Layout: Records, Allow: allowed, Required: []string{"billed", "currency"}, Amount: "billed", Currency: "currency", Profile: profile(t)}
}

type xcell struct {
	ref, kind, value string
}

func sheetXML(cells ...xcell) []byte {
	var out strings.Builder
	out.WriteString(`<?xml version="1.0"?><worksheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main"><sheetData>`)
	for _, cell := range cells {
		switch cell.kind {
		case "inlineStr":
			fmt.Fprintf(&out, `<c r="%s" t="inlineStr"><is><t>%s</t></is></c>`, cell.ref, cell.value)
		case "":
			fmt.Fprintf(&out, `<c r="%s"><v>%s</v></c>`, cell.ref, cell.value)
		default:
			fmt.Fprintf(&out, `<c r="%s" t="%s"><v>%s</v></c>`, cell.ref, cell.kind, cell.value)
		}
	}
	out.WriteString(`</sheetData></worksheet>`)
	return []byte(out.String())
}

func sharedXML(items ...string) []byte {
	var out strings.Builder
	out.WriteString(`<sst>`)
	for _, item := range items {
		fmt.Fprintf(&out, `<si><t>%s</t></si>`, item)
	}
	out.WriteString(`</sst>`)
	return []byte(out.String())
}

const relationBase = "http://schemas.openxmlformats.org/officeDocument/2006/relationships/"

type bookPart struct {
	name   string
	target string
	data   []byte
}

func bookEntries(shared []byte, sheets []bookPart, extra string) []entry {
	var listed, related strings.Builder
	listed.WriteString(`<workbook xmlns:r="` + relationBase[:len(relationBase)-1] + `"><workbookPr/><sheets>`)
	related.WriteString(`<Relationships>`)
	entries := []entry{{name: "[Content_Types].xml", data: []byte("<Types/>")}, {name: "_rels/.rels", data: []byte("<Relationships/>")},
		{name: "xl/styles.xml", data: []byte("<styleSheet/>")}, {name: "xl/theme/theme1.xml", data: []byte("<theme/>")}}
	for index, sheet := range sheets {
		id := "rId" + strconv.Itoa(index+10)
		fmt.Fprintf(&listed, `<sheet name="%s" sheetId="%d" r:id="%s"/>`, sheet.name, index+1, id)
		fmt.Fprintf(&related, `<Relationship Id="%s" Type="%sworksheet" Target="%s"/>`, id, relationBase, sheet.target)
		entries = append(entries, entry{name: "xl/" + strings.TrimPrefix(sheet.target, "/xl/"), data: sheet.data})
	}
	fmt.Fprintf(&related, `<Relationship Id="rId1" Type="%sstyles" Target="styles.xml"/><Relationship Id="rId2" Type="%stheme" Target="/xl/theme/theme1.xml"/>`, relationBase, relationBase)
	if shared != nil {
		fmt.Fprintf(&related, `<Relationship Id="rId3" Type="%ssharedStrings" Target="sharedStrings.xml"/>`, relationBase)
		entries = append(entries, entry{name: "xl/sharedStrings.xml", data: shared})
	}
	listed.WriteString(`</sheets>` + extra + `</workbook>`)
	related.WriteString(`</Relationships>`)
	return append(entries, entry{name: "xl/workbook.xml", data: []byte(listed.String())}, entry{name: "xl/_rels/workbook.xml.rels", data: []byte(related.String())})
}

func workbook(t testing.TB, shared []byte, sheets ...[]byte) []byte {
	t.Helper()
	parts := make([]bookPart, len(sheets))
	for index, sheet := range sheets {
		parts[index] = bookPart{name: "Sheet" + strconv.Itoa(index+1), target: "worksheets/sheet" + strconv.Itoa(index+1) + ".xml", data: sheet}
	}
	return zipped(t, bookEntries(shared, parts, "")...)
}

func heldRows(t testing.TB, c *Checker, data []byte, e Expect) ([]Row, Result) {
	t.Helper()
	held, err := c.Check(bytes.NewReader(data), e)
	if err != nil {
		t.Fatalf("expected a pass: %v", err)
	}
	defer held.Wipe()
	return held.Rows(), held.Result()
}

func TestCSVLocatorsPointBackIntoTheOriginal(t *testing.T) {
	c, _ := newChecker(t, Synthetic{}, nil)
	data := "billed,currency\n\"1.50\",USD\n\"2,\n5\",EUR\n"
	e := valued(t)
	e.Amount = ""
	rows, result := heldRows(t, c, []byte(data), e)
	if result.Syntax != intake.Passed || result.Bodies != intake.Passed || len(rows) != 2 {
		t.Fatalf("%+v %+v", result, rows)
	}
	records, err := csv.NewReader(strings.NewReader(data)).ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	for _, row := range rows {
		for name, cell := range row.Cells {
			var number, column int
			if _, err := fmt.Sscanf(cell.Locator, "csv:r%d:c%d", &number, &column); err != nil || !strings.HasPrefix(cell.Locator, row.Locator+":") {
				t.Fatalf("locator %q", cell.Locator)
			}
			if records[number-1][column-1] != cell.Text || records[0][column-1] != name {
				t.Errorf("%s reads %q, the original holds %q", cell.Locator, cell.Text, records[number-1][column-1])
			}
		}
	}
	if rows[0].Locator != "csv:r2" || rows[1].Locator != "csv:r3" {
		t.Errorf("row locators %s %s", rows[0].Locator, rows[1].Locator)
	}
	rows[0].Cells["billed"] = Cell{Text: "changed"}
	held, _ := c.Check(strings.NewReader(data), e)
	if held.Rows()[0].Cells["billed"].Text != "1.50" {
		t.Error("rows are shared with the caller")
	}
	held.Wipe()
	if held.Rows() == nil || len(held.Rows()) != 0 {
		t.Error("a wiped file still holds rows")
	}
}

func TestJSONLocatorsNameTheLineOrItem(t *testing.T) {
	c, _ := newChecker(t, Synthetic{}, nil)
	lines := "{\"billed\":\"1\",\"currency\":\"USD\"}\n\n{\"billed\":2.5,\"currency\":\"EUR\"}\n"
	rows, _ := heldRows(t, c, []byte(lines), valued(t))
	if len(rows) != 2 || rows[0].Locator != "jsonl:l1" || rows[1].Locator != "jsonl:l3" || rows[1].Cells["billed"].Text != "2.5" {
		t.Errorf("lines %+v", rows)
	}
	items := `[{"billed":"1","currency":"USD"},{"billed":"3","currency":null}]`
	e := valued(t)
	e.Currency = ""
	rows, _ = heldRows(t, c, []byte(items), e)
	if len(rows) != 2 || rows[1].Locator != "json:i2" || !rows[1].Cells["currency"].Null {
		t.Errorf("items %+v", rows)
	}
	cells := Expect{WorkspaceID: "ws1", Layout: Cells, Allow: allowed}
	rows, _ = heldRows(t, c, []byte(`[{"Key":"k1","Cells":[{"Name":"billed","Text":"1","Null":false}]},{"Key":"k2","Cells":[]}]`), cells)
	if len(rows) != 2 || rows[0].Key != "k1" || rows[1].Locator != "cells:i2" || rows[0].Cells["billed"].Locator != "cells:i1" {
		t.Errorf("cells %+v", rows)
	}
	gz := gzipped(t, []byte(lines))
	c, _ = newChecker(t, Synthetic{}, func(l *Limits) { l.MaxRatio = 1000 })
	if rows, _ := heldRows(t, c, gz, valued(t)); rows[0].Locator != "gzip:jsonl:l1" {
		t.Errorf("gzip %+v", rows)
	}
	inZip := zipped(t, entry{name: "a.csv", data: []byte(clean)}, entry{name: "b.csv", data: []byte(clean)})
	if rows, _ := heldRows(t, c, inZip, valued(t)); len(rows) != 4 || rows[2].Locator != "zip:e2:csv:r2" {
		t.Errorf("zip %+v", rows)
	}
}

func TestWorkbookCellsAreReadWithTheirLocators(t *testing.T) {
	c, _ := newChecker(t, Synthetic{}, func(l *Limits) { l.MaxRatio = 1000 })
	first := sheetXML(xcell{"A1", "s", "0"}, xcell{"B1", "inlineStr", "currency"}, xcell{"A2", "", "1.25"}, xcell{"B2", "s", "1"},
		xcell{"B4", "str", "EUR"}, xcell{"A4", "", "7"})
	second := sheetXML(xcell{"C3", "s", "0"}, xcell{"D3", "s", "2"}, xcell{"C5", "n", "2"}, xcell{"D5", "inlineStr", "USD"})
	rows, result := heldRows(t, c, workbook(t, sharedXML("billed", "USD", "currency"), first, second), valued(t))
	if result.Format != XLSX || result.Syntax != intake.Passed || result.Bodies != intake.Passed {
		t.Fatalf("%+v", result)
	}
	want := []Row{
		{Locator: "xlsx:s1:r2", Cells: map[string]Cell{"billed": {Text: "1.25", Locator: "xlsx:s1:A2"}, "currency": {Text: "USD", Locator: "xlsx:s1:B2"}}},
		{Locator: "xlsx:s1:r4", Cells: map[string]Cell{"billed": {Text: "7", Locator: "xlsx:s1:A4"}, "currency": {Text: "EUR", Locator: "xlsx:s1:B4"}}},
		{Locator: "xlsx:s2:r5", Cells: map[string]Cell{"billed": {Text: "2", Locator: "xlsx:s2:C5"}, "currency": {Text: "USD", Locator: "xlsx:s2:D5"}}},
	}
	if !reflect.DeepEqual(rows, want) {
		t.Errorf("rows %+v", rows)
	}
	if columnName(28) != "AB" || columnName(16384) != "XFD" {
		t.Error(columnName(28), columnName(16384))
	}
	if column, row, ok := columnOf("XFD1048576"); !ok || column != 16384 || row != 1048576 {
		t.Error(column, row, ok)
	}
	for _, bad := range []string{"", "A", "1", "A0", "A01", "a1", "XFE1", "A1B"} {
		if _, _, ok := columnOf(bad); ok {
			t.Errorf("%q accepted", bad)
		}
	}
	for _, name := range []string{"Sheet0", "Sheet01", "Sheetx", "sheet1", "Sheet", "Data"} {
		if defaultSheetName(name) {
			t.Errorf("%s accepted", name)
		}
	}
	for target, want := range map[string]string{"worksheets/a.xml": "xl/worksheets/a.xml", "/xl/b.xml": "xl/b.xml", "../c.xml": "c.xml", "../../d.xml": "", "": "", "a\\b": ""} {
		if got, ok := resolvePart(target); got != want || ok != (want != "") {
			t.Errorf("%q resolved to %q %v", target, got, ok)
		}
	}
}

func TestWorkbookAllowlistPassesAndFails(t *testing.T) {
	c, _ := newChecker(t, Synthetic{}, func(l *Limits) { l.MaxRatio = 1000 })
	extra := sheetXML(xcell{"A1", "inlineStr", "billed"}, xcell{"B1", "inlineStr", "currency"}, xcell{"C1", "inlineStr", "note"},
		xcell{"A2", "", "1"}, xcell{"B2", "inlineStr", "USD"}, xcell{"C2", "inlineStr", "SENTINEL"})
	got := refused(t, c, workbook(t, nil, extra), valued(t))
	if got.Bodies != intake.Failed || !reflect.DeepEqual(got.Fields, []string{"note"}) || strings.Contains(fmt.Sprintf("%+v", got), "SENTINEL") {
		t.Errorf("an extra column %+v", got)
	}
	plain := sheetXML(xcell{"A1", "inlineStr", "billed"}, xcell{"B1", "inlineStr", "currency"}, xcell{"A2", "", "1"}, xcell{"B2", "inlineStr", "USD"})
	other := sheetXML(xcell{"A1", "inlineStr", "memo"}, xcell{"A2", "inlineStr", "x"})
	if got := refused(t, c, workbook(t, nil, plain, other), valued(t)); !reflect.DeepEqual(got.Fields, []string{"memo"}) {
		t.Errorf("a second sheet %+v", got)
	}
	cases := map[string]struct {
		sheet  []byte
		reason string
	}{
		"missing":       {sheetXML(xcell{"A1", "inlineStr", "billed"}, xcell{"A2", "", "1"}), MissingField},
		"duplicate":     {sheetXML(xcell{"A1", "inlineStr", "billed"}, xcell{"B1", "inlineStr", "billed"}), SyntaxInvalid},
		"blank header":  {sheetXML(xcell{"A1", "inlineStr", " "}, xcell{"B1", "inlineStr", "billed"}), SyntaxInvalid},
		"headless cell": {sheetXML(xcell{"A1", "inlineStr", "billed"}, xcell{"B1", "inlineStr", "currency"}, xcell{"C2", "", "9"}), SyntaxInvalid},
		"twice":         {sheetXML(xcell{"A1", "inlineStr", "billed"}, xcell{"A1", "inlineStr", "currency"}), SyntaxInvalid},
		"amount":        {sheetXML(xcell{"A1", "inlineStr", "billed"}, xcell{"B1", "inlineStr", "currency"}, xcell{"A2", "e", "#DIV/0!"}, xcell{"B2", "inlineStr", "USD"}), MalformedAmount},
		"currency":      {sheetXML(xcell{"A1", "inlineStr", "billed"}, xcell{"B1", "inlineStr", "currency"}, xcell{"A2", "", "1"}, xcell{"B2", "inlineStr", "usd"}), MalformedCurrency},
		"shared index":  {sheetXML(xcell{"A1", "s", "5"}), SyntaxInvalid},
		"bad reference": {sheetXML(xcell{"1A", "inlineStr", "billed"}), SyntaxInvalid},
		"bad type":      {sheetXML(xcell{"A1", "x", "billed"}), SyntaxInvalid},
		"broken xml":    {[]byte(`<worksheet><sheetData><c r="A1"><v>1`), SyntaxInvalid},
	}
	for name, test := range cases {
		got := refused(t, c, workbook(t, nil, test.sheet), valued(t))
		if !hasReason(got, test.reason) || got.Syntax != intake.Failed {
			t.Errorf("%s: %+v", name, got)
		}
	}
}

func TestParsingIsBounded(t *testing.T) {
	strs := make([]string, 101)
	for index := range strs {
		strs[index] = "s" + strconv.Itoa(index)
	}
	c, _ := newChecker(t, Synthetic{}, func(l *Limits) { l.MaxRatio = 1000 })
	header := sheetXML(xcell{"A1", "inlineStr", "billed"})
	cases := map[string]struct {
		data   []byte
		change func(*Limits)
		reason string
	}{
		"shared strings": {workbook(t, sharedXML(strs...), header), nil, SharedStringsLimit},
		"long shared":    {workbook(t, sharedXML(strings.Repeat("x", 65)), header), nil, CellTooLong},
		"long cell":      {[]byte("billed,currency\n" + strings.Repeat("1", 65) + ",USD\n"), nil, CellTooLong},
		"rows":           {[]byte("billed,currency\n1,USD\n2,USD\n3,USD\n"), func(l *Limits) { l.Rows = 2 }, RowLimit},
		"cells":          {[]byte("billed,currency\n1,USD\n2,USD\n"), func(l *Limits) { l.Cells = 3 }, CellLimit},
		"sheet":          {workbook(t, nil, header), func(l *Limits) { l.SheetBytes = 50 }, SheetLimit},
		"sheet cells":    {workbook(t, nil, sheetXML(xcell{"A1", "inlineStr", "billed"}, xcell{"A2", "", "1"}, xcell{"A3", "", "2"})), func(l *Limits) { l.Cells = 2 }, CellLimit},
		"json cells":     {[]byte(`[{"billed":"1","currency":"USD"},{"billed":"1","currency":"USD"}]`), func(l *Limits) { l.Cells = 3 }, CellLimit},
		"json rows":      {[]byte("{\"billed\":\"1\",\"currency\":\"USD\"}\n{\"billed\":\"1\",\"currency\":\"USD\"}\n"), func(l *Limits) { l.Rows = 1 }, RowLimit},
	}
	for name, test := range cases {
		checker := c
		if test.change != nil {
			checker, _ = newChecker(t, Synthetic{}, func(l *Limits) { l.MaxRatio = 1000; test.change(l) })
		}
		e := valued(t)
		e.Required, e.Amount, e.Currency = nil, "", ""
		got := refused(t, checker, test.data, e)
		if !hasReason(got, test.reason) || got.Syntax == intake.Passed && got.Bodies == intake.Passed {
			t.Errorf("%s: %+v", name, got)
		}
	}
	bomb := make([]xcell, 0, 60)
	for index := 1; index <= 60; index++ {
		bomb = append(bomb, xcell{"A" + strconv.Itoa(index), "s", "0"})
	}
	small, _ := newChecker(t, Synthetic{}, func(l *Limits) { l.MaxRatio = 1000; l.Cells = 50 })
	if got := refused(t, small, workbook(t, sharedXML("billed"), sheetXML(bomb...)), Expect{WorkspaceID: "ws1", Layout: Records, Allow: allowed}); !hasReason(got, CellLimit) {
		t.Errorf("a shared string repeated past the cell limit %+v", got)
	}
}

func TestRequiredFieldsAndValues(t *testing.T) {
	c, _ := newChecker(t, Synthetic{}, nil)
	for name, test := range map[string]struct {
		data   string
		reason string
	}{
		"missing column":   {"billed\n1\n", MissingField},
		"missing key":      {"{\"billed\":\"1\"}\n", MissingField},
		"null amount":      {"{\"billed\":null,\"currency\":\"USD\"}\n", MalformedAmount},
		"amount":           {"billed,currency\n1.2.3,USD\n", MalformedAmount},
		"amount scale":     {"billed,currency\n1.23456,USD\n", MalformedAmount},
		"currency":         {"billed,currency\n1,US\n", MalformedCurrency},
		"missing currency": {"[{\"billed\":\"1\",\"currency\":null}]", MalformedCurrency},
	} {
		got := refused(t, c, []byte(test.data), valued(t))
		if !hasReason(got, test.reason) || got.Syntax != intake.Failed || strings.Contains(fmt.Sprintf("%+v", got), "1.2.3") {
			t.Errorf("%s: %+v", name, got)
		}
	}
	if rows, result := heldRows(t, c, []byte("billed,currency\n -1.5 ,USD\n"), valued(t)); result.Syntax != intake.Passed || rows[0].Cells["billed"].Text != " -1.5 " {
		t.Errorf("a spaced amount %+v %+v", result, rows)
	}
}

func TestNoWorkbookValueReachesAResultErrorOrRefusal(t *testing.T) {
	const sentinel = "SENTINEL-c41d-WORKBOOK"
	c, _ := newChecker(t, Synthetic{}, func(l *Limits) { l.MaxRatio = 1000 })
	cases := map[string][]byte{
		"extra column": workbook(t, sharedXML("billed", "note", sentinel), sheetXML(xcell{"A1", "s", "0"}, xcell{"B1", "s", "1"}, xcell{"A2", "", "1"}, xcell{"B2", "s", "2"})),
		"amount":       workbook(t, nil, sheetXML(xcell{"A1", "inlineStr", "billed"}, xcell{"B1", "inlineStr", "currency"}, xcell{"A2", "inlineStr", sentinel}, xcell{"B2", "inlineStr", "USD"})),
		"currency":     workbook(t, nil, sheetXML(xcell{"A1", "inlineStr", "billed"}, xcell{"B1", "inlineStr", "currency"}, xcell{"A2", "", "1"}, xcell{"B2", "inlineStr", sentinel})),
		"long":         workbook(t, sharedXML(sentinel+strings.Repeat("x", 64)), sheetXML(xcell{"A1", "s", "0"})),
		"infected":     workbook(t, nil, sheetXML(xcell{"A1", "inlineStr", "billed"}, xcell{"A2", "inlineStr", SyntheticSignature + sentinel})),
	}
	for name, data := range cases {
		_, err := c.Check(bytes.NewReader(data), valued(t))
		var refusal *RefusedError
		if !errors.As(err, &refusal) || strings.Contains(err.Error(), sentinel) || strings.Contains(fmt.Sprintf("%#v", refusal.Result), sentinel) {
			t.Errorf("%s: %v", name, err)
		}
	}
	if strings.Contains(fmt.Sprintf("%#v", c.Refusals("ws1")), sentinel) || len(c.Refusals("ws1")) != 3 {
		t.Errorf("refusals %d", len(c.Refusals("ws1")))
	}
}

func TestWorkbookEdgesKeepTheirMeaning(t *testing.T) {
	c, _ := newChecker(t, Synthetic{}, func(l *Limits) { l.MaxRatio = 1000 })
	ruby := []byte(`<sst><si><r><t>bil</t></r><rPh sb="0" eb="1"><t>ビル</t></rPh><r><t>led</t></r></si><si><t>USD</t></si></sst>`)
	data := sheetXML(xcell{"A1", "s", "0"}, xcell{"B1", "inlineStr", "currency"}, xcell{"A2", "", "3"}, xcell{"B2", "s", "1"}, xcell{"D2", "inlineStr", ""})
	empty := sheetXML()
	later := sheetXML(xcell{"A1", "inlineStr", "billed"}, xcell{"B1", "inlineStr", "currency"}, xcell{"A2", "", "4"}, xcell{"B2", "inlineStr", "EUR"})
	book := zipped(t, bookEntries(ruby, []bookPart{{"Sheet1", "worksheets/sheet9.xml", data}, {"Sheet2", "/xl/worksheets/sheet2.xml", empty}, {"Sheet3", "worksheets/sheet1.xml", later}}, "")...)
	rows, result := heldRows(t, c, book, valued(t))
	if result.Syntax != intake.Passed || result.Bodies != intake.Passed || len(rows) != 2 || rows[0].Locator != "xlsx:s1:r2" || rows[1].Locator != "xlsx:s3:r2" || rows[0].Cells["billed"].Text != "3" {
		t.Errorf("%+v %+v", result, rows)
	}
	headed := sheetXML(xcell{"A1", "inlineStr", "billed"}, xcell{"B1", "inlineStr", "currency"}, xcell{"A2", "", "1"}, xcell{"B2", "inlineStr", "USD"}, xcell{"C2", "inlineStr", " "})
	if got := refused(t, c, workbook(t, nil, headed), valued(t)); !hasReason(got, SyntaxInvalid) {
		t.Errorf("a value outside every column %+v", got)
	}
}

func TestWorkbookPartsOutsideTheCheckedSetAreNotPassed(t *testing.T) {
	c, _ := newChecker(t, Synthetic{}, func(l *Limits) { l.MaxRatio = 1000 })
	sheet := sheetXML(xcell{"A1", "inlineStr", "billed"}, xcell{"B1", "inlineStr", "currency"}, xcell{"A2", "", "1"}, xcell{"B2", "inlineStr", "USD"})
	sheets := []bookPart{{"Sheet1", "worksheets/sheet1.xml", sheet}}
	if got := passed(t, c, zipped(t, bookEntries(nil, sheets, "")...), valued(t)); got.Bodies != intake.Passed {
		t.Fatalf("a checked workbook %+v", got)
	}
	extras := map[string]entry{
		"comments":            {name: "xl/comments1.xml", data: []byte("<comments><comment><text><t>note</t></text></comment></comments>")},
		"threaded comments":   {name: "xl/threadedComments/threadedComment1.xml", data: []byte("<ThreadedComments/>")},
		"pivot cache records": {name: "xl/pivotCache/pivotCacheRecords1.xml", data: []byte("<pivotCacheRecords/>")},
		"drawing text box":    {name: "xl/drawings/drawing1.xml", data: []byte("<wsDr><sp><txBody><p><r><t>box</t></r></p></txBody></sp></wsDr>")},
		"custom xml":          {name: "customXml/item1.xml", data: []byte("<item>value</item>")},
		"table":               {name: "xl/tables/table1.xml", data: []byte("<table/>")},
		"document properties": {name: "docProps/core.xml", data: []byte("<coreProperties><creator>someone</creator></coreProperties>")},
		"sheet relations":     {name: "xl/worksheets/_rels/sheet1.xml.rels", data: []byte("<Relationships/>")},
		"unlisted sheet":      {name: "xl/worksheets/sheet2.xml", data: sheet},
		"calculation chain":   {name: "xl/calcChain.xml", data: []byte("<calcChain/>")},
	}
	for name, extra := range extras {
		entries := append(bookEntries(nil, sheets, ""), extra)
		if got := refused(t, c, zipped(t, entries...), valued(t)); !reflect.DeepEqual(got.Reasons, []string{FieldsNotChecked}) || got.Bodies != intake.NotRun || got.Syntax != intake.Passed {
			t.Errorf("%s: %+v", name, got)
		}
	}
	for name, test := range map[string]struct {
		sheets []bookPart
		extra  string
	}{
		"defined names":    {sheets, `<definedNames><definedName name="x">"text"</definedName></definedNames>`},
		"extension list":   {sheets, `<extLst><ext uri="x"><text>value</text></ext></extLst>`},
		"named sheet":      {[]bookPart{{"Invoices 2026", "worksheets/sheet1.xml", sheet}}, ""},
		"sheet text":       {[]bookPart{{"Sheet1", "worksheets/sheet1.xml", append(sheet[:len(sheet)-len("</worksheet>"):len(sheet)-len("</worksheet>")], []byte("<headerFooter><oddHeader>text</oddHeader></headerFooter></worksheet>")...)}}, ""},
		"sheet hyperlinks": {[]bookPart{{"Sheet1", "worksheets/sheet1.xml", append(sheet[:len(sheet)-len("</worksheet>"):len(sheet)-len("</worksheet>")], []byte("<hyperlinks><hyperlink ref=\"A1\"/></hyperlinks></worksheet>")...)}}, ""},
	} {
		if got := refused(t, c, zipped(t, bookEntries(nil, test.sheets, test.extra)...), valued(t)); !reflect.DeepEqual(got.Reasons, []string{FieldsNotChecked}) || got.Bodies != intake.NotRun {
			t.Errorf("%s: %+v", name, got)
		}
	}
	twice := append(bookEntries(nil, sheets, ""), entry{name: "xl/worksheets/sheet1.xml", data: sheet})
	if got := refused(t, c, zipped(t, twice...), valued(t)); !hasReason(got, UnreadableArchive) {
		t.Errorf("a part stored twice %+v", got)
	}
	for name, entries := range map[string][]entry{
		"no workbook":      {{name: "[Content_Types].xml", data: []byte("<Types/>")}, {name: "xl/worksheets/sheet1.xml", data: sheet}},
		"missing relation": append(bookEntries(nil, sheets, "")[:6:6], entry{name: "xl/_rels/workbook.xml.rels", data: []byte("<Relationships/>")}),
		"chart sheet": {{name: "[Content_Types].xml", data: []byte("<Types/>")}, {name: "xl/workbook.xml", data: []byte(`<workbook><sheets><sheet name="Sheet1" id="rId1"/></sheets></workbook>`)},
			{name: "xl/_rels/workbook.xml.rels", data: []byte(`<Relationships><Relationship Id="rId1" Type="` + relationBase + `chartsheet" Target="chartsheets/sheet1.xml"/></Relationships>`)},
			{name: "xl/chartsheets/sheet1.xml", data: []byte("<chartsheet/>")}},
		"missing part": {{name: "[Content_Types].xml", data: []byte("<Types/>")}, {name: "xl/workbook.xml", data: []byte(`<workbook><sheets><sheet name="Sheet1" id="rId1"/></sheets></workbook>`)},
			{name: "xl/_rels/workbook.xml.rels", data: []byte(`<Relationships><Relationship Id="rId1" Type="` + relationBase + `worksheet" Target="worksheets/sheet1.xml"/></Relationships>`)}},
		"twice listed": {{name: "[Content_Types].xml", data: []byte("<Types/>")}, {name: "xl/workbook.xml", data: []byte(`<workbook><sheets><sheet name="Sheet1" id="rId1"/><sheet name="Sheet2" id="rId1"/></sheets></workbook>`)},
			{name: "xl/_rels/workbook.xml.rels", data: []byte(`<Relationships><Relationship Id="rId1" Type="` + relationBase + `worksheet" Target="worksheets/sheet1.xml"/></Relationships>`)},
			{name: "xl/worksheets/sheet1.xml", data: sheet}},
		"duplicate relation": {{name: "[Content_Types].xml", data: []byte("<Types/>")}, {name: "xl/workbook.xml", data: []byte(`<workbook><sheets><sheet name="Sheet1" id="rId1"/></sheets></workbook>`)},
			{name: "xl/_rels/workbook.xml.rels", data: []byte(`<Relationships><Relationship Id="rId1" Type="` + relationBase + `worksheet" Target="worksheets/sheet1.xml"/><Relationship Id="rId1" Type="` + relationBase + `worksheet" Target="worksheets/sheet1.xml"/></Relationships>`)},
			{name: "xl/worksheets/sheet1.xml", data: sheet}},
		"external sheet": {{name: "[Content_Types].xml", data: []byte("<Types/>")}, {name: "xl/workbook.xml", data: []byte(`<workbook><sheets><sheet name="Sheet1" id="rId1"/></sheets></workbook>`)},
			{name: "xl/_rels/workbook.xml.rels", data: []byte(`<Relationships><Relationship Id="rId1" Type="` + relationBase + `worksheet" Target="worksheets/sheet1.xml" TargetMode="External"/></Relationships>`)},
			{name: "xl/worksheets/sheet1.xml", data: sheet}},
		"wrong root": {{name: "[Content_Types].xml", data: []byte("<Types/>")}, {name: "xl/workbook.xml", data: []byte(`<book/>`)}, {name: "xl/_rels/workbook.xml.rels", data: []byte(`<Relationships/>`)}},
		"sheet root": bookEntries(nil, []bookPart{{"Sheet1", "worksheets/sheet1.xml", []byte("<chartsheet/>")}}, ""),
		"sheet id":   {{name: "[Content_Types].xml", data: []byte("<Types/>")}, {name: "xl/workbook.xml", data: []byte(`<workbook><sheets><sheet name="Sheet1"/></sheets></workbook>`)}, {name: "xl/_rels/workbook.xml.rels", data: []byte(`<Relationships/>`)}},
	} {
		if got := refused(t, c, zipped(t, entries...), valued(t)); got.Syntax != intake.Failed {
			t.Errorf("%s: %+v", name, got)
		}
	}
}

func TestWorkbookFormulasAreRefused(t *testing.T) {
	c, _ := newChecker(t, Synthetic{}, func(l *Limits) { l.MaxRatio = 1000 })
	formula := func(ref string) []byte {
		cells := map[string]string{"A2": `<c r="A2"><v>1</v></c>`, "B2": `<c r="B2" t="inlineStr"><is><t>USD</t></is></c>`, "C2": ""}
		cells[ref] = `<c r="` + ref + `" t="str"><f>SUM(Z1:Z9)</f><v>1</v></c>`
		return []byte(`<worksheet><sheetData><row r="1"><c r="A1" t="inlineStr"><is><t>billed</t></is></c><c r="B1" t="inlineStr"><is><t>currency</t></is></c><c r="C1" t="inlineStr"><is><t>billed2</t></is></c></row><row r="2">` +
			cells["A2"] + cells["B2"] + cells["C2"] + `</row></sheetData></worksheet>`)
	}
	e := valued(t)
	e.Allow = func(name string) bool { return name == "billed" || name == "currency" || name == "billed2" }
	for _, ref := range []string{"A2", "B2", "C2"} {
		if got := refused(t, c, workbook(t, nil, formula(ref)), e); !hasReason(got, FormulaCell) || got.Syntax != intake.Failed {
			t.Errorf("a formula in %s: %+v", ref, got)
		}
	}
}

func TestUnreferencedSharedStringsAreNotChecked(t *testing.T) {
	c, _ := newChecker(t, Synthetic{}, func(l *Limits) { l.MaxRatio = 1000 })
	sheet := sheetXML(xcell{"A1", "s", "0"}, xcell{"B1", "s", "1"}, xcell{"A2", "", "1"}, xcell{"B2", "s", "2"})
	if got := passed(t, c, workbook(t, sharedXML("billed", "currency", "USD"), sheet), valued(t)); got.Bodies != intake.Passed {
		t.Errorf("every string referenced %+v", got)
	}
	got := refused(t, c, workbook(t, sharedXML("billed", "currency", "USD", "hidden text"), sheet), valued(t))
	if !reflect.DeepEqual(got.Reasons, []string{FieldsNotChecked}) || got.Bodies != intake.NotRun {
		t.Errorf("an unreferenced string %+v", got)
	}
}

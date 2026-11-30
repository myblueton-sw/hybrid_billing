package sourcefile

import (
	"reflect"
	"testing"

	"github.com/myblueton-sw/hybrid_billing/modules/intake"
)

func document() Expect { return Expect{WorkspaceID: "ws1", Layout: Records, Allow: allowed} }

func unchecked(t testing.TB, c *Checker, data []byte, e Expect) Result {
	t.Helper()
	got := refused(t, c, data, e)
	if !reflect.DeepEqual(got.Reasons, []string{FieldsNotChecked}) || got.Bodies != intake.NotRun || got.Scan != intake.Passed || got.Syntax != intake.Passed {
		t.Fatalf("expected only an unchecked body: %+v", got)
	}
	return got
}

func TestBodiesPassOnlyWhenTheAllowlistRan(t *testing.T) {
	c, _ := newChecker(t, Synthetic{}, func(l *Limits) { l.MaxRatio = 1000 })
	for name, data := range map[string][]byte{
		"pdf":          pdfWith(""),
		"html":         []byte("<html><p>total</p></html>"),
		"svg":          []byte("<svg><rect/></svg>"),
		"empty zip":    zipped(t, entry{name: "dir/"}),
		"pdf in zip":   zipped(t, entry{name: "a.pdf", data: pdfWith("")}),
		"mixed zip":    zipped(t, entry{name: "a.csv", data: []byte(clean)}, entry{name: "b.html", data: []byte("<html></html>")}),
		"html in gzip": gzipped(t, []byte("<html><p>total</p></html>")),
	} {
		if got := unchecked(t, c, data, document()); got.Bodies != intake.NotRun {
			t.Errorf("%s: %+v", name, got)
		}
	}
	got := refused(t, c, zipped(t, entry{name: "a.csv", data: []byte("billed,note\n1,x\n")}, entry{name: "b.html", data: []byte("<html></html>")}), document())
	if got.Bodies != intake.Failed || !hasReason(got, UnexpectedField) || !hasReason(got, FieldsNotChecked) {
		t.Errorf("a found field outranks an unchecked one: %+v", got)
	}
	if got := passed(t, c, []byte(clean), document()); got.Bodies != intake.Passed {
		t.Errorf("a checked file %+v", got)
	}
}

func TestPDFActionsAreFoundIncludingEscapedNamesAndObjectStreams(t *testing.T) {
	c, _ := newChecker(t, Synthetic{}, func(l *Limits) { l.MaxRatio = 1000 })
	if got := unchecked(t, c, pdfWith(pdfStream("/Filter /FlateDecode", deflated(t, []byte("BT /F1 12 Tf (Total) Tj ET")))), document()); got.Format != PDF {
		t.Fatalf("a clean pdf %+v", got)
	}
	cases := map[string]struct {
		data   []byte
		reason string
	}{
		"javascript":        {pdfWith("3 0 obj << /S /JavaScript /JS (app.alert(1)) >> endobj"), PDFJavaScript},
		"hex javascript":    {pdfWith("3 0 obj << /S /J#61vaScript >> endobj"), PDFJavaScript},
		"hex js":            {pdfWith("3 0 obj << /#4A#53 (x) >> endobj"), PDFJavaScript},
		"launch":            {pdfWith("3 0 obj << /S /Launch >> endobj"), PDFLaunch},
		"uri":               {pdfWith("3 0 obj << /S /URI /URI (https://example.invalid) >> endobj"), PDFURI},
		"gotor":             {pdfWith("3 0 obj << /S /GoToR >> endobj"), PDFGoToR},
		"open action":       {pdfWith("3 0 obj << /OpenAction 4 0 R >> endobj"), PDFOpenAction},
		"additional action": {pdfWith("3 0 obj << /AA << >> >> endobj"), PDFAdditionalAction},
		"embedded file":     {pdfWith("3 0 obj << /Type /EmbeddedFile >> endobj"), PDFEmbeddedFile},
		"encrypted":         {pdfWith("trailer << /Encrypt 5 0 R >>"), PDFEncrypted},
		"object stream":     {pdfWith(pdfStream("/Type /ObjStm /Filter /FlateDecode", deflated(t, []byte("4 0 << /S /Launch >>")))), PDFLaunch},
		"escaped in stream": {pdfWith(pdfStream("/Type /ObjStm /Filter /Fl", deflated(t, []byte("4 0 << /S /#4Aava#53cript >>")))), PDFJavaScript},
		"lzw object stream": {pdfWith(pdfStream("/Type /ObjStm /Filter /LZWDecode", []byte("opaque"))), UnscannableStream},
		"two filters":       {pdfWith(pdfStream("/Type /ObjStm /Filter [/ASCIIHexDecode /FlateDecode]", []byte("opaque"))), UnscannableStream},
		"broken flate":      {pdfWith(pdfStream("/Filter /FlateDecode", []byte("not deflate"))), UnscannableStream},
		"cut flate":         {pdfWith(pdfStream("/Filter /FlateDecode", deflated(t, []byte("4 0 << /S /Launch >>"))[:6])), UnscannableStream},
		"no endstream":      {[]byte("%PDF-1.7\n2 0 obj\n<< /Filter /FlateDecode >>\nstream\nabc"), UnscannableStream},
	}
	for name, test := range cases {
		got := refused(t, c, test.data, document())
		if !hasReason(got, test.reason) || got.Scan != intake.Failed || got.Format != PDF {
			t.Errorf("%s: %+v", name, got)
		}
	}
	for name, data := range map[string][]byte{
		"image":           pdfWith(pdfStream("/Subtype /Image /Filter /DCTDecode", []byte{0xff, 0xd8, 0xff})),
		"chained image":   pdfWith(pdfStream("/Subtype /Image /Filter [/ASCIIHexDecode /FlateDecode]", []byte("0a0b>"))),
		"stray endstream": pdfWith("3 0 obj << >> endobj\nendstream\n"),
	} {
		if got := unchecked(t, c, data, document()); got.Format != PDF {
			t.Errorf("%s: %+v", name, got)
		}
	}
	crlf := []byte("%PDF-1.7\n2 0 obj\n<< /Filter /FlateDecode >>\nstream\r\n" + string(deflated(t, []byte("<< /S /URI >>"))) + "\r\nendstream\nendobj\n")
	if got := refused(t, c, crlf, document()); !hasReason(got, PDFURI) {
		t.Errorf("a CRLF stream %+v", got)
	}
	c, _ = newChecker(t, Synthetic{}, func(l *Limits) { l.MaxRatio = 2 })
	bomb := pdfWith(pdfStream("/Filter /FlateDecode", deflated(t, make([]byte, 16000))))
	if got := refused(t, c, bomb, document()); !hasReason(got, RatioExceeded) {
		t.Errorf("an inflating stream %+v", got)
	}
}

func TestMarkupActiveContentIsFound(t *testing.T) {
	c, _ := newChecker(t, Synthetic{}, nil)
	if got := unchecked(t, c, []byte("<html><body><p>Invoice total 10</p><a href=\"https://example.invalid\">x</a></body></html>"), document()); got.Format != HTML {
		t.Fatalf("clean html %+v", got)
	}
	if got := unchecked(t, c, []byte("<html><a href=\"jav&#x161;script:y()\">x</a></html>"), document()); got.Format != HTML {
		t.Fatalf("a wide entity %+v", got)
	}
	if got := unchecked(t, c, []byte("<svg xmlns=\"http://www.w3.org/2000/svg\"><rect width=\"1\"/></svg>"), document()); got.Format != SVG {
		t.Fatalf("clean svg %+v", got)
	}
	cases := map[string]struct {
		data   string
		reason string
		format Format
	}{
		"script":          {"<html><SCRIPT>x()</script></html>", MarkupScript, HTML},
		"iframe":          {"<html><iframe src=x></iframe></html>", MarkupIframe, HTML},
		"object":          {"<html><object data=x></object></html>", MarkupObject, HTML},
		"embed":           {"<html><embed src=x></html>", MarkupEmbed, HTML},
		"event":           {"<html><img src=x onerror=\"y()\"></html>", MarkupEventHandler, HTML},
		"event slash":     {"<html><img/onload=y()></html>", MarkupEventHandler, HTML},
		"url":             {"<html><a href=\"javascript:y()\">x</a></html>", MarkupJavaScriptURL, HTML},
		"url spaced":      {"<html><a href=\" java\tscript:y()\">x</a></html>", MarkupJavaScriptURL, HTML},
		"url entities":    {"<html><a href=\"jav&#x61;script&#58;y()\">x</a></html>", MarkupJavaScriptURL, HTML},
		"url named colon": {"<html><a href=\"javascript&colon;y()\">x</a></html>", MarkupJavaScriptURL, HTML},
		"url upper":       {"<html><a href=\"JaVaScRiPt:y()\">x</a></html>", MarkupJavaScriptURL, HTML},
		"svg onload":      {"<svg onload=\"y()\"></svg>", MarkupEventHandler, SVG},
		"svg xlink":       {"<svg><a xlink:href=\"javascript:y()\"><text>x</text></a></svg>", MarkupJavaScriptURL, SVG},
		"svg script":      {"<svg><script>y()</script></svg>", MarkupScript, SVG},
	}
	for name, test := range cases {
		got := refused(t, c, []byte(test.data), document())
		if !hasReason(got, test.reason) || got.Scan != intake.Failed || got.Format != test.format {
			t.Errorf("%s: %+v", name, got)
		}
	}
}

func TestWorkbookRisksAreFoundAndFieldsWaitForParsing(t *testing.T) {
	c, _ := newChecker(t, Synthetic{}, func(l *Limits) { l.MaxRatio = 1000 })
	types := entry{name: "[Content_Types].xml", data: []byte("<Types/>")}
	sheet := entry{name: "xl/worksheets/sheet1.xml", data: []byte("<worksheet/>")}
	got := refused(t, c, zipped(t, types, sheet), document())
	if got.Format != XLSX || got.Bodies != intake.NotRun || !reflect.DeepEqual(got.Reasons, []string{FieldsNotChecked}) {
		t.Errorf("a plain workbook %+v", got)
	}
	cases := map[string]struct {
		extra  entry
		reason string
	}{
		"macro":      {entry{name: "xl/vbaProject.bin", data: []byte("x")}, WorkbookMacro},
		"link":       {entry{name: "xl/externalLinks/externalLink1.xml", data: []byte("<x/>")}, WorkbookExternalLink},
		"connection": {entry{name: "xl/connections.xml", data: []byte("<x/>")}, WorkbookConnection},
		"embedded":   {entry{name: "xl/embeddings/oleObject1.bin", data: []byte("x")}, WorkbookEmbedded},
		"archive":    {entry{name: "xl/media/image1.png", data: zipped(t, entry{name: "a.csv", data: []byte("x")})}, NestedArchive},
		"target":     {entry{name: "xl/_rels/workbook.xml.rels", data: []byte(`<Relationship Target="https://example.invalid" TargetMode="External"/>`)}, WorkbookExternalTarget},
	}
	for name, test := range cases {
		got := refused(t, c, zipped(t, types, sheet, test.extra), document())
		if !hasReason(got, test.reason) || got.Scan == intake.Passed && got.Syntax == intake.Passed || got.Format != XLSX {
			t.Errorf("%s: %+v", name, got)
		}
	}
}

package server

import (
	"go/ast"
	"go/parser"
	"go/token"
	"math/big"
	"math/rand"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/myblueton-sw/hybrid_billing/modules/appendjournal"
)

func exportUnits(r *rand.Rand, scale int) (string, *big.Int) {
	digits := r.Intn(13)
	whole := big.NewInt(0)
	if digits > 0 {
		whole.Rand(r, new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(digits)), nil))
	}
	if r.Intn(5) == 0 {
		whole.SetInt64(0)
	}
	pow := new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(scale)), nil)
	fraction := big.NewInt(0)
	if scale > 0 && whole.Sign() != 0 {
		fraction.Rand(r, pow)
	}
	units := new(big.Int).Add(new(big.Int).Mul(whole, pow), fraction)
	text := whole.String()
	if scale > 0 && fraction.Sign() != 0 {
		f := fraction.String()
		text += "." + strings.TrimRight(strings.Repeat("0", scale-len(f))+f, "0")
	}
	return text, units
}

func exportShow(units *big.Int, scale int) string {
	text := units.String()
	if scale == 0 {
		return text
	}
	if len(text) <= scale {
		text = strings.Repeat("0", scale-len(text)+1) + text
	}
	return text[:len(text)-scale] + "." + text[len(text)-scale:]
}

func TestExportTotalsAreExactDecimalSums(t *testing.T) {
	r := rand.New(rand.NewSource(534))
	host, err := newExportsHost(nil, exportsJournalBytes, nil)
	if err != nil {
		t.Fatal(err)
	}
	host.at = time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	for n := 0; n < 500; n++ {
		scale := r.Intn(5)
		rows := 1 + r.Intn(exportsLines)
		net, tax := big.NewInt(0), big.NewInt(0)
		lines := []exportLineRecord{}
		for i := 0; i < rows; i++ {
			a, au := exportUnits(r, scale)
			b, bu := exportUnits(r, scale)
			net.Add(net, au)
			tax.Add(tax, bu)
			lines = append(lines, exportLineRecord{Row: "row-" + strconv.Itoa(i), Source: "src", Product: "prod", TaxCode: "VAT", Quantity: "1", Net: a, Tax: b})
		}
		id := exportIdentity("doc-"+strconv.Itoa(n), strings.Repeat("a", 64), strings.Repeat("b", 64))
		request := exportRequestRecord{ID: id, Kind: "settlement", TimeZone: exportsZone, Connection: "conn", Submission: "doc", Approval: strings.Repeat("b", 64), Customer: "cust",
			Period: "2026-11", Currency: "USD", Scale: scale, Lines: lines}
		art, err := host.registry.Generate(SampleWorkspace, exportRequestOf(request), exportActor("u1"))
		if err != nil {
			t.Fatalf("set %d: %v", n, err)
		}
		got, _ := exportTotals(art)
		total := new(big.Int).Add(net, tax)
		if got.net != exportShow(net, scale) || got.tax != exportShow(tax, scale) || got.total != exportShow(total, scale) {
			t.Fatalf("set %d scale %d: %+v want %s %s %s", n, scale, got, exportShow(net, scale), exportShow(tax, scale), exportShow(total, scale))
		}
		if n%50 == 0 {
			host, _ = newExportsHost(nil, exportsJournalBytes, nil)
			host.at = time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
		}
	}
}

func TestExportsSourceAvoidsBinaryFractions(t *testing.T) {
	files, err := filepath.Glob("exports*.go")
	if err != nil {
		t.Fatal(err)
	}
	banned := map[string]bool{"flo" + "at32": true, "flo" + "at64": true}
	calls := map[string]bool{"Parse" + "Flo" + "at": true, "Format" + "Flo" + "at": true}
	seen := 0
	for _, name := range files {
		if strings.HasSuffix(name, "_test.go") {
			continue
		}
		seen++
		parsed, err := parser.ParseFile(token.NewFileSet(), name, nil, parser.ImportsOnly|parser.SkipObjectResolution)
		if err != nil {
			t.Fatal(err)
		}
		for _, spec := range parsed.Imports {
			if spec.Path.Value == `"math"` {
				t.Errorf("%s imports math", name)
			}
		}
		parsed, err = parser.ParseFile(token.NewFileSet(), name, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		ast.Inspect(parsed, func(node ast.Node) bool {
			switch v := node.(type) {
			case *ast.Ident:
				if banned[v.Name] {
					t.Errorf("%s uses %s", name, v.Name)
				}
			case *ast.SelectorExpr:
				if calls[v.Sel.Name] {
					t.Errorf("%s calls %s", name, v.Sel.Name)
				}
			}
			return true
		})
	}
	if seen < 6 {
		t.Fatalf("only %d export source files", seen)
	}
}

func TestExportsCapacityBounds(t *testing.T) {
	host, err := newExportsHost(nil, 4096, nil)
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < exportsPerWorkspace; i++ {
		host.order[SampleWorkspace] = append(host.order[SampleWorkspace], "x"+strconv.Itoa(i))
	}
	if fits, err := host.fits(exportRecord{}, SampleWorkspace, true); err != nil || fits {
		t.Fatal("the 301st export fits")
	}
	nasty := strings.Repeat("\"\\<>&\u2028", exportsTextBytes/10)
	lines := []exportLineRecord{}
	for i := 0; i < exportsLines; i++ {
		lines = append(lines, exportLineRecord{Row: strings.Repeat("r", 100), Source: nasty, Product: nasty, TaxCode: nasty, Quantity: "-999999999999.9999", Net: "-999999999999.9999", Tax: "-999999999999.9999"})
	}
	id := exportIdentity("doc", strings.Repeat("a", 64), strings.Repeat("b", 64))
	big := exportRequestRecord{ID: id, Kind: "settlement", TimeZone: exportsZone, Connection: strings.Repeat("c", 100), Submission: strings.Repeat("d", 100), Approval: strings.Repeat("b", 64),
		Customer: strings.Repeat("e", 100), Period: "2026-11", Currency: "USD", Scale: 4, Lines: lines}
	rec := exportRecord{V: 1, Op: exportsOpGenerate, Workspace: SampleWorkspace, Actor: strings.Repeat("u", 128), At: exportsAtBound, Rationale: strings.Repeat("\x01", 2000), Export: id,
		Document: strings.Repeat("d", 100), DocumentDigest: strings.Repeat("0", 64), ReviewDigest: strings.Repeat("0", 64), DocumentTotal: "-999999999999999999.9999",
		Contract: strings.Repeat("k", 100), Request: &big, Generator: exportsGenerator, Schema: exportsSchema, Profile: "hb-export", ProfileRevision: "1",
		Data: strings.Repeat("0", 64), Inputs: strings.Repeat("0", 64), Files: exportPlaceholderFiles(id)}
	data, err := encodeExportRecord(rec)
	if err != nil || len(data)+exportsLineEnvelope > appendjournal.MaxLine || strings.Contains(string(data), "\n") {
		t.Fatalf("a maximal record takes %d bytes: %v", len(data), err)
	}
}

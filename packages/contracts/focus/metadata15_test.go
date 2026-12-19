package focus

import (
	"slices"
	"testing"
)

func TestMetadata15(t *testing.T) {
	flags, headers := model15(t, true)
	headers[0].Columns = append(headers[0].Columns, "x_Dimension")
	l, err := LayoutFor15(Digest15, flags, headers)
	if err != nil {
		t.Fatal(err)
	}
	const begin = "2026-01-01T00:00:00Z"
	const mid = "2026-02-01T00:00:00Z"
	const end = "2026-03-01T00:00:00Z"
	refs := map[string]Reference15{}
	m := Metadata15{DataGenerator: "Sample", RecencyLastUpdated: end}
	for i, h := range headers {
		id := "instance-" + h.Dataset
		schema := "schema-" + h.Dataset
		r := Reference15{id, schema, i == 0, nil}
		if i == 0 {
			r.ExtensionTypes = map[string]string{"x_Dimension": "String"}
		}
		refs[h.Dataset] = r
		m.DatasetInstance = append(m.DatasetInstance, Instance15{id, "Sample " + h.Dataset, h.Dataset})
		s := Schema15{id, schema, "1.5", begin, nil}
		for j, c := range l.fields[h.Dataset] {
			d := Definition15{ColumnName: h.Columns[j], DataType: c.Kind}
			if c.ID == "Tags" {
				d.ProviderTagPrefixes = []string{}
			}
			if c.ID == "" {
				d.DataType = "String"
			}
			s.ColumnDefinition = append(s.ColumnDefinition, d)
		}
		m.Schema = append(m.Schema, s)
	}
	check := func(valid bool) {
		t.Helper()
		if err := l.CheckMetadata("Sample", refs, m); (err == nil) != valid {
			t.Fatal(valid, err)
		}
	}
	check(true)
	yes, no := true, false
	series := []Sector15{{mid, end, end, &no}, {begin, mid, mid, &yes}}
	m.Recency = []Recency15{{m.DatasetInstance[0].DatasetInstanceID, end, nil, series}, {m.DatasetInstance[1].DatasetInstanceID, mid, &no, nil}}
	check(true)
	if series[0].TimeSectorStart != mid {
		t.Fatal("mutation")
	}
	bad := func(p *string, value string) {
		t.Helper()
		original := *p
		*p = value
		check(false)
		*p = original
	}
	bad(&m.DataGenerator, "Other")
	bad(&m.RecencyLastUpdated, "")
	bad(&m.DatasetInstance[0].DatasetInstanceName, " ")
	bad(&m.DatasetInstance[1].DatasetInstanceID, m.DatasetInstance[0].DatasetInstanceID)
	bad(&m.Schema[0].SchemaID, m.Schema[1].SchemaID)
	bad(&m.Schema[0].FocusVersion, "1.2")
	bad(&m.Schema[0].CreationDate, "2026-02-30T00:00:00Z")
	defs := m.Schema[0].ColumnDefinition
	bad(&defs[0].ColumnName, "Unknown")
	bad(&defs[len(defs)-1].ColumnName, "x_Other")
	bad(&defs[len(defs)-1].DataType, "Decimal")
	bad(&m.Recency[1].DatasetInstanceID, m.Recency[0].DatasetInstanceID)
	bad(&series[1].TimeSectorEnd, end)
	bad(&series[0].TimeSectorLastUpdated, "")
	series[0].TimeSectorComplete = nil
	check(false)
	series[0].TimeSectorComplete = &no
	m.Recency[1].DatasetInstanceComplete = nil
	check(false)
	m.Recency[1].DatasetInstanceComplete = &no
	check(true)
	defs[slices.Index(headers[0].Columns, "Tags")].ProviderTagPrefixes = nil
	check(false)
}

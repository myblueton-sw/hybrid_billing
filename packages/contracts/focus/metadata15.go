package focus

import (
	"errors"
	"slices"
	"strings"
	"unicode/utf8"
)

type Reference15 struct {
	DatasetInstanceID, SchemaID string
	TimeSeries                  bool
	ExtensionTypes              map[string]string
}

type Metadata15 struct {
	DataGenerator, RecencyLastUpdated string
	DatasetInstance                   []Instance15
	Schema                            []Schema15
	Recency                           []Recency15
}
type Instance15 struct {
	DatasetInstanceID, DatasetInstanceName, FocusDatasetID string
}
type Schema15 struct {
	DatasetInstanceID, SchemaID, FocusVersion, CreationDate string
	ColumnDefinition                                        []Definition15
}
type Definition15 struct {
	ColumnName, DataType string
	ProviderTagPrefixes  []string
}
type Recency15 struct {
	DatasetInstanceID, DatasetInstanceLastUpdated string
	DatasetInstanceComplete                       *bool
	TimeSectors                                   []Sector15
}
type Sector15 struct {
	TimeSectorStart, TimeSectorEnd, TimeSectorLastUpdated string
	TimeSectorComplete                                    *bool
}

func metadataText15(v string) bool {
	return len(v) <= 65536 && utf8.ValidString(v) && strings.TrimSpace(v) != ""
}
func instant15(v string) bool {
	return len(v) == 20 && (column15{Kind: "Date/Time"}).valid(v)
}

func (l Layout15) CheckMetadata(generator string, refs map[string]Reference15, m Metadata15) error {
	n := len(l.fields)
	if n == 0 || len(refs) != n || len(m.DatasetInstance) != n || len(m.Schema) != n || len(m.Recency) > n || !metadataText15(generator) || generator != m.DataGenerator || !instant15(m.RecencyLastUpdated) {
		return errors.New("metadata scope mismatch")
	}
	instances := map[string]string{}
	for _, in := range m.DatasetInstance {
		name, id := in.FocusDatasetID, in.DatasetInstanceID
		r, ok := refs[name]
		if !ok || l.fields[name] == nil || !metadataText15(in.DatasetInstanceName) || !metadataText15(id) || id != r.DatasetInstanceID || instances[id] != "" {
			return errors.New("invalid dataset instance")
		}
		instances[id] = name
	}
	schemas, seen := map[string]bool{}, map[string]bool{}
	for _, s := range m.Schema {
		name := instances[s.DatasetInstanceID]
		r := refs[name]
		if name == "" || seen[name] || !metadataText15(s.SchemaID) || schemas[s.SchemaID] || r.SchemaID != s.SchemaID || s.FocusVersion != Version15 || !instant15(s.CreationDate) || !definitions15(l.fields[name], s.ColumnDefinition, r.ExtensionTypes) {
			return errors.New("invalid artifact schema")
		}
		schemas[s.SchemaID], seen[name] = true, true
	}
	reports := map[string]bool{}
	for _, report := range m.Recency {
		name := instances[report.DatasetInstanceID]
		if name == "" || reports[name] || !report.valid(refs[name].TimeSeries) {
			return errors.New("invalid dataset recency")
		}
		reports[name] = true
	}
	return nil
}

func definitions15(fields []column15, defs []Definition15, types map[string]string) bool {
	if len(fields) != len(defs) {
		return false
	}
	extensions := 0
	for i, c := range fields {
		d := defs[i]
		name, kind := c.ID, c.Kind
		if name == "" {
			extensions++
			name = c.extension
			kind = types[name]
			switch kind {
			case "String", "Date/Time", "Decimal", "Object", "Array":
			default:
				return false
			}
		}
		if d.ColumnName != name || d.DataType != kind || name == "Tags" && d.ProviderTagPrefixes == nil {
			return false
		}
		for _, prefix := range d.ProviderTagPrefixes {
			if !metadataText15(prefix) {
				return false
			}
		}
	}
	return extensions == len(types)
}

func (r Recency15) valid(series bool) bool {
	if !instant15(r.DatasetInstanceLastUpdated) {
		return false
	}
	if !series {
		return r.DatasetInstanceComplete != nil && r.TimeSectors == nil
	}
	if r.DatasetInstanceComplete != nil || len(r.TimeSectors) == 0 || len(r.TimeSectors) > 65536 {
		return false
	}
	for _, s := range r.TimeSectors {
		if s.TimeSectorComplete == nil || !instant15(s.TimeSectorStart) || !instant15(s.TimeSectorEnd) || !instant15(s.TimeSectorLastUpdated) || s.TimeSectorStart >= s.TimeSectorEnd {
			return false
		}
	}
	sectors := slices.Clone(r.TimeSectors)
	slices.SortFunc(sectors, func(a, b Sector15) int { return strings.Compare(a.TimeSectorStart, b.TimeSectorStart) })
	for i := 1; i < len(sectors); i++ {
		if sectors[i].TimeSectorStart < sectors[i-1].TimeSectorEnd {
			return false
		}
	}
	return true
}

package focus

import (
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"
)

//go:embed 1.5.json
var v15 []byte

const (
	Version15    = "1.5"
	SpecCommit15 = "09d09ab07fbbb098eea09452222154c5d14eb407"
	Digest15     = "37846a2ebec915d9f78013a792021d3f12978af40d929d061924de306d6a29bb"
)

func Contract15() []byte { return append([]byte(nil), v15...) }

type column15 struct {
	ID, Kind, Level string
	extension       string
	Nullable        bool
	When            []string
}
type dataset15 struct {
	ID, Requires string
	Preview      bool
	Columns      []column15
}
type catalogue15 struct {
	Version, Profile, Commit string
	Conditions               []string
	Datasets                 []dataset15
}
type Header15 struct {
	Version, Dataset string
	Columns          []string
}
type Layout15 struct {
	fields  map[string][]column15
	preview bool
	payable bool
}

func (l Layout15) IncludesPreview() bool { return l.preview }

var (
	extension15 = regexp.MustCompile(`^x_[A-Za-z0-9_]{1,126}$`)
	decimal15   = regexp.MustCompile(`^-?[0-9]{1,20}(\.[0-9]{1,18})?$`)
	currency15  = regexp.MustCompile(`^[A-Z]{3}$`)
)

func catalogue() (catalogue15, error) {
	var c catalogue15
	sum := sha256.Sum256(v15)
	if hex.EncodeToString(sum[:]) != Digest15 || json.Unmarshal(v15, &c) != nil || c.Version != Version15 || c.Commit != SpecCommit15 || c.Profile != "structure-v1" {
		return catalogue15{}, errors.New("invalid contract")
	}
	return c, nil
}

func LayoutFor15(digest string, conditions map[string]bool, headers []Header15) (Layout15, error) {
	c, err := catalogue()
	if err != nil {
		return Layout15{}, err
	}
	if digest != Digest15 || len(headers) > len(c.Datasets) || len(conditions) != len(c.Conditions) {
		return Layout15{}, errors.New("contract or operating model mismatch")
	}
	for _, key := range c.Conditions {
		if _, ok := conditions[key]; !ok {
			return Layout15{}, errors.New("missing condition " + key)
		}
	}
	byName := map[string]Header15{}
	for _, h := range headers {
		if h.Version != Version15 || len(h.Dataset) > 64 || len(h.Columns) > 256 {
			return Layout15{}, errors.New("unsupported dataset header")
		}
		if _, ok := byName[h.Dataset]; ok {
			return Layout15{}, errors.New("duplicate dataset")
		}
		byName[h.Dataset] = h
	}
	l := Layout15{payable: conditions["PayableInvoices"], fields: map[string][]column15{}}
	for _, d := range c.Datasets {
		h, ok := byName[d.ID]
		if !ok {
			if d.Requires == "" || conditions[d.Requires] {
				return Layout15{}, errors.New("missing dataset " + d.ID)
			}
			continue
		}
		delete(byName, d.ID)
		l.preview = l.preview || d.Preview
		fields, err := d.layout(conditions, h.Columns)
		if err != nil {
			return Layout15{}, err
		}
		l.fields[d.ID] = fields
	}
	if len(byName) != 0 {
		return Layout15{}, errors.New("unknown dataset")
	}
	return l, nil
}
func (d dataset15) layout(conditions map[string]bool, names []string) ([]column15, error) {
	known := map[string]column15{}
	for _, col := range d.Columns {
		known[col.ID] = col
	}
	seen := map[string]bool{}
	fields := make([]column15, len(names))
	for i, name := range names {
		if len(name) > 128 || seen[name] {
			return nil, errors.New("invalid or duplicate column")
		}
		seen[name] = true
		col, ok := known[name]
		if !ok && !extension15.MatchString(name) {
			return nil, errors.New("unknown column")
		}
		if !ok {
			col.extension = name
		}
		fields[i] = col
	}
	for _, col := range d.Columns {
		required := col.Level != "Recommended"
		for _, key := range col.When {
			required = required && conditions[key]
		}
		if required && !seen[col.ID] {
			return nil, errors.New("missing " + d.ID + "." + col.ID)
		}
	}
	return fields, nil
}
func (l Layout15) CheckRow(dataset string, cells []*string) error {
	if len(dataset) > 64 {
		return errors.New("unknown dataset")
	}
	fields, ok := l.fields[dataset]
	if !ok || len(cells) != len(fields) {
		return errors.New("dataset or row width mismatch")
	}
	values := map[string]string{}
	size := 0
	for i, p := range cells {
		col := fields[i]
		if p == nil {
			if col.ID != "" && !col.Nullable {
				return errors.New("unexpected null " + col.ID)
			}
			continue
		}
		if len(*p) > 65536 || size+len(*p) > 1048576 || !utf8.ValidString(*p) {
			return errors.New("invalid cell or size limit")
		}
		size += len(*p)
		if col.ID == "" {
			if col.Kind != "" && !col.valid(*p) {
				return errors.New("invalid custom column value")
			}
			continue
		}
		if !col.valid(*p) {
			return errors.New("unsupported value " + col.ID)
		}
		values[col.ID] = *p
	}
	for _, prefix := range []string{"BillingPeriod", "ChargePeriod", "ContractPeriod", "ContractCommitmentPeriod", "SkuPriceEffective"} {
		start, end := values[prefix+"Start"], values[prefix+"End"]
		if start != "" && end != "" && end <= start {
			return errors.New("invalid interval " + prefix)
		}
	}
	if dataset == "CostAndUsage" {
		return costRules15(fields, values)
	}
	return rowRules15(dataset, values)
}
func (c column15) valid(v string) bool {
	switch c.Kind {
	case "String":
		if strings.HasSuffix(c.ID, "Currency") {
			return currency15.MatchString(v)
		}
		return strings.TrimSpace(v) != "" && allowedValue15(c.ID, v)
	case "Date/Time":
		const layout = "2006-01-02T15:04:05Z"
		t, err := time.Parse(layout, v)
		return err == nil && t.Format(layout) == v
	case "Decimal":
		return decimal15.MatchString(v)
	case "Object", "Array":
		raw := strings.TrimSpace(v)
		if raw == "" || c.Kind == "Array" && raw[0] != '[' || c.Kind == "Object" && raw[0] != '{' || !json.Valid([]byte(v)) {
			return false
		}
		d := json.NewDecoder(strings.NewReader(v))
		d.UseNumber()
		return validJSON15(d, 0) && nested15(c.ID, v)
	}
	return false
}
func validJSON15(d *json.Decoder, depth int) bool {
	if depth > 32 {
		return false
	}
	token, err := d.Token()
	if err != nil {
		return false
	}
	if n, ok := token.(json.Number); ok {
		return decimal15.MatchString(n.String())
	}
	delim, container := token.(json.Delim)
	if !container {
		return true
	}
	seen := map[string]bool{}
	for d.More() {
		if delim == '{' {
			key, err := d.Token()
			name, ok := key.(string)
			if err != nil || !ok || seen[name] {
				return false
			}
			seen[name] = true
		}
		if !validJSON15(d, depth+1) {
			return false
		}
	}
	_, err = d.Token()
	return err == nil
}

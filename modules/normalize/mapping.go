package normalize

import (
	"strconv"
	"strings"
	"time"

	"github.com/myblueton-sw/hybrid_billing/packages/primitives/decimal"
)

type target struct {
	stated   Target
	print    string
	index    map[string]int
	currency int
	start    int
	end      int
	bstart   int
	bend     int
	profile  decimal.Profile
	subset   *subsetIndex
}

type revision struct {
	key      MappingKey
	number   uint64
	target   *target
	entries  []Entry
	print    string
	sources  map[string]bool
	complete bool
	partial  []string
	skipped  []string
	gaps     []string
	noCost   bool
	period   bool
	billing  bool
	ignored  []string
	at       time.Time
}

func (v *revision) possible() bool { return len(v.gaps) == 0 && !v.noCost }

func join(fields ...string) string {
	var out strings.Builder
	for _, field := range fields {
		out.WriteString(strconv.Itoa(len(field)))
		out.WriteByte(':')
		out.WriteString(field)
	}
	return out.String()
}

func (r *Registry) DeclareTarget(stated Target) error {
	at, ok := r.now()
	if !ok || !validID(stated.ID) || len(stated.Fields) == 0 || !stated.Model.known() {
		return ErrInvalid
	}
	if len(stated.Fields) > r.limits.Fields {
		return ErrLimit
	}
	made := &target{index: map[string]int{}, currency: -1, start: -1, end: -1, bstart: -1, bend: -1}
	prints := []string{stated.ID, stated.CostCurrency, stated.PeriodStart, stated.PeriodEnd}
	costs := false
	for position, field := range stated.Fields {
		if _, twice := made.index[field.Name]; twice || !validID(field.Name) || !field.Kind.known() {
			return ErrInvalid
		}
		if field.Kind == Cost && !stated.Model.holds(field.Cost) || (field.Kind != Cost && field.Cost != "") {
			return ErrInvalid
		}
		costs = costs || field.Kind == Cost
		made.index[field.Name] = position
		prints = append(prints, field.Name, string(field.Kind), string(field.Cost), strconv.FormatBool(field.Format), strconv.FormatBool(field.Billing))
	}
	named := func(name string, kind Kind) int {
		position, known := made.index[name]
		if !known || stated.Fields[position].Kind != kind {
			return -1
		}
		return position
	}
	if costs || stated.CostCurrency != "" {
		if made.currency = named(stated.CostCurrency, Currency); made.currency < 0 || !costs {
			return ErrInvalid
		}
	}
	if stated.PeriodStart != "" || stated.PeriodEnd != "" {
		made.start, made.end = named(stated.PeriodStart, Time), named(stated.PeriodEnd, Time)
		if made.start < 0 || made.end < 0 || made.start == made.end {
			return ErrInvalid
		}
	}
	if stated.Model == SaleCharge {
		if made.start < 0 || made.currency < 0 || stated.BillingStart != "" || stated.BillingEnd != "" {
			return ErrInvalid
		}
		prints = append(prints, "model", string(stated.Model))
	}
	if stated.BillingStart != "" || stated.BillingEnd != "" {
		made.bstart, made.bend = named(stated.BillingStart, Time), named(stated.BillingEnd, Time)
		if made.bstart < 0 || made.bend < 0 || made.bstart == made.bend || made.start < 0 {
			return ErrInvalid
		}
		if made.bstart == made.start || made.bstart == made.end || made.bend == made.start || made.bend == made.end {
			return ErrInvalid
		}
		prints = append(prints, "billing", stated.BillingStart, stated.BillingEnd)
	}
	if stated.Subset != nil {
		subset, encoded, err := compileSubset(stated, made.index)
		if err != nil {
			return err
		}
		made.subset = subset
		prints = append(prints, "subset", encoded)
	}
	made.print = join(prints...)
	r.defs.Lock()
	defer r.defs.Unlock()
	if stated.Profile != "" {
		profile, known := r.profiles[stated.Profile]
		if !known {
			return ErrInvalid
		}
		made.profile = profile
		made.print = join(made.print, "profile", stated.Profile)
	}
	if held := r.targets[stated.ID]; held != nil {
		if held.print != made.print {
			return ErrConflict
		}
		return nil
	}
	if len(r.targets) >= r.limits.Targets {
		return ErrLimit
	}
	made.stated = stated
	made.stated.Fields = append([]Field(nil), stated.Fields...)
	made.stated.Subset = copySubset(stated.Subset)
	r.targets[stated.ID] = made
	recorded := made.stated
	recorded.Fields = append([]Field(nil), made.stated.Fields...)
	recorded.Subset = copySubset(made.stated.Subset)
	return r.note(Op{Kind: OpTarget, At: at, Target: &recorded})
}

func (r *Registry) arrange(key MappingKey, aim *target, entries []Entry, ignored []string, recorded bool) (*revision, error) {
	if len(entries) != len(aim.stated.Fields) || !validIgnored(ignored) {
		return nil, ErrInvalid
	}
	made := &revision{key: key, target: aim, entries: make([]Entry, len(entries)), sources: map[string]bool{}}
	placed := make([]bool, len(entries))
	for _, entry := range entries {
		position, known := aim.index[entry.Field]
		if !known || placed[position] {
			return nil, ErrInvalid
		}
		placed[position] = true
		if entry.Missing != "" {
			if !entry.Missing.known() || entry.Source != "" || entry.SourceKind != "" || entry.SourceCost != "" || entry.Transform != "" || entry.Power != 0 {
				return nil, ErrInvalid
			}
		} else {
			if !validID(entry.Source) || !entry.SourceKind.known() || (entry.SourceKind == Cost) != (entry.SourceCost.target() || entry.SourceCost == Sale) || (entry.SourceKind != Cost && entry.SourceCost != "") {
				return nil, ErrInvalid
			}
			switch entry.Transform {
			case Copy, Negate:
				if entry.Power != 0 {
					return nil, ErrInvalid
				}
			case Scale:
				if entry.Power == 0 || entry.Power < -12 || entry.Power > 12 {
					return nil, ErrInvalid
				}
			default:
				return nil, ErrInvalid
			}
		}
		switch {
		case recorded && entry.states():
			return nil, ErrInvalid
		case !recorded && entry.states() && (entry.Missing != "" || !entry.stated()):
			return nil, ErrInvalid
		case !recorded && entry.Missing == "" && entry.SourceKind == Cost && !entry.stated():
			return nil, ErrRejected
		}
		made.entries[position] = entry
	}
	declared := map[string]string{}
	mapped := 0
	prints := []string{}
	for position, entry := range made.entries {
		field := aim.stated.Fields[position]
		prints = append(prints, entry.Field, entry.Source, string(entry.SourceKind), string(entry.SourceCost), string(entry.Transform), strconv.Itoa(entry.Power), string(entry.Missing))
		if entry.states() {
			prints = append(prints, "meaning", entry.Meaning, entry.Unit, string(entry.Sign), entry.SourceRef)
		}
		if entry.Missing != "" {
			switch {
			case entry.Missing != NotApplicable:
				made.partial = append(made.partial, field.Name)
			case field.Format || field.Billing:
				return nil, ErrRejected
			default:
				made.skipped = append(made.skipped, field.Name)
			}
			if field.Billing {
				made.gaps = append(made.gaps, field.Name)
			}
			continue
		}
		if entry.SourceKind != field.Kind || entry.SourceCost != field.Cost {
			return nil, ErrRejected
		}
		if entry.Transform != Copy && !field.Kind.numeric() {
			return nil, ErrRejected
		}
		what := string(entry.SourceKind) + "/" + string(entry.SourceCost)
		if earlier, known := declared[entry.Source]; known && earlier != what {
			return nil, ErrRejected
		}
		declared[entry.Source] = what
		made.sources[entry.Source] = true
		mapped++
	}
	maps := func(position int) bool { return position >= 0 && made.entries[position].Missing == "" }
	made.noCost = true
	for position, field := range aim.stated.Fields {
		if field.Kind != Cost {
			continue
		}
		if field.Billing {
			made.noCost = false
		}
		if maps(position) && !maps(aim.currency) {
			return nil, ErrRejected
		}
	}
	if mapped == 0 || maps(aim.start) != maps(aim.end) {
		return nil, ErrRejected
	}
	if aim.bstart >= 0 && (!maps(aim.bstart) || !maps(aim.bend) || !maps(aim.start)) {
		return nil, ErrRejected
	}
	made.period = maps(aim.start)
	made.billing = aim.bstart >= 0
	for _, name := range ignored {
		if made.sources[name] {
			return nil, ErrRejected
		}
	}
	if len(ignored) > 0 {
		made.ignored = append([]string(nil), ignored...)
		prints = append(prints, "ignored_columns")
		prints = append(prints, ignored...)
	}
	made.complete = len(made.partial) == 0
	made.print = join(prints...)
	return made, nil
}

func (r *Registry) DeclareMapping(key MappingKey, expected uint64, entries []Entry) (uint64, error) {
	return r.declare(key, expected, entries, nil, false)
}

func (r *Registry) DeclareMappingIgnoring(key MappingKey, expected uint64, entries []Entry, ignored []string) (uint64, error) {
	return r.declare(key, expected, entries, ignored, false)
}

func (r *Registry) DeclareRecordedMapping(key MappingKey, expected uint64, entries []Entry) (uint64, error) {
	return r.declare(key, expected, entries, nil, true)
}

func (r *Registry) declare(key MappingKey, expected uint64, entries []Entry, ignored []string, recorded bool) (uint64, error) {
	at, ok := r.now()
	if !ok || !key.valid() {
		return 0, ErrInvalid
	}
	r.defs.Lock()
	defer r.defs.Unlock()
	aim := r.targets[key.Target]
	if aim == nil {
		return 0, ErrNotFound
	}
	made, err := r.arrange(key, aim, entries, ignored, recorded)
	if err != nil {
		return 0, err
	}
	held, known := r.mappings[key]
	if len(held) > 0 && held[len(held)-1].print == made.print {
		return uint64(len(held)), nil
	}
	if expected != uint64(len(held)) {
		return 0, ErrConflict
	}
	if !known && len(r.mappings) >= r.limits.Mappings || len(held) >= r.limits.Revisions {
		return 0, ErrLimit
	}
	made.number, made.at = expected+1, at
	r.mappings[key] = append(held, made)
	if err := r.note(Op{Kind: OpMapping, At: at, Key: &key, Expected: expected, Entries: append([]Entry(nil), made.entries...), Recorded: recorded,
		Ignored: append([]string(nil), made.ignored...)}); err != nil {
		return 0, err
	}
	return made.number, nil
}

func (v *revision) view() RevisionView {
	return RevisionView{Key: v.key, Number: v.number, Entries: append([]Entry(nil), v.entries...), Complete: v.complete, Partial: append([]string(nil), v.partial...),
		NotApplicable: append([]string(nil), v.skipped...), BillingPossible: v.possible(), BillingGaps: append([]string(nil), v.gaps...), NoRequiredCost: v.noCost, At: v.at,
		Ignored: append([]string(nil), v.ignored...)}
}

func (r *Registry) Revision(key MappingKey, number uint64) (RevisionView, error) {
	if _, ok := r.now(); !ok || !key.valid() || number < 1 {
		return RevisionView{}, ErrInvalid
	}
	r.defs.RLock()
	defer r.defs.RUnlock()
	held := r.mappings[key]
	if number > uint64(len(held)) {
		return RevisionView{}, ErrNotFound
	}
	return held[number-1].view(), nil
}

func (r *Registry) Latest(key MappingKey) (RevisionView, error) {
	if _, ok := r.now(); !ok || !key.valid() {
		return RevisionView{}, ErrInvalid
	}
	r.defs.RLock()
	defer r.defs.RUnlock()
	held := r.mappings[key]
	if len(held) == 0 {
		return RevisionView{}, ErrNotFound
	}
	return held[len(held)-1].view(), nil
}

func copySubset(s *Subset) *Subset {
	if s == nil {
		return nil
	}
	copied := *s
	copied.Rules = append([]Rule(nil), s.Rules...)
	copied.Products = append([]Product(nil), s.Products...)
	return &copied
}

func (r *Registry) AddProfile(profile decimal.Profile) error {
	if r == nil || !r.built || !profile.Valid() || profile.ID() == r.profile.ID() || !validID(profile.ID()) {
		return ErrInvalid
	}
	r.defs.Lock()
	defer r.defs.Unlock()
	if held, known := r.profiles[profile.ID()]; known {
		if held.Revision() != profile.Revision() {
			return ErrConflict
		}
		return nil
	}
	if r.profiles == nil {
		r.profiles = map[string]decimal.Profile{}
	}
	r.profiles[profile.ID()] = profile
	return nil
}

func (r *Registry) profileOf(aim *target) decimal.Profile {
	if aim == nil || aim.stated.Profile == "" {
		return r.profile
	}
	return aim.profile
}

func (r *Registry) profileFor(key MappingKey) decimal.Profile {
	r.defs.RLock()
	defer r.defs.RUnlock()
	return r.profileOf(r.targets[key.Target])
}

const maxIgnored = 256

func validIgnored(names []string) bool {
	if len(names) > maxIgnored {
		return false
	}
	for index, name := range names {
		if !validID(name) || index > 0 && names[index-1] >= name {
			return false
		}
	}
	return true
}

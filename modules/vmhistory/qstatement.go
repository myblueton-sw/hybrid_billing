package vmhistory

import (
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"slices"
	"sort"
	"strings"
	"time"
)

const (
	OpQuantityStatement = "quantity_statement"

	QuantityUnavailable      = "quantity_unavailable"
	AggregateUnapproved      = "aggregate_unapproved"
	OrganisationSplitInDay   = "organisation_split_in_day"
	QuantityBasisUnsupported = "quantity_basis_unsupported"
	SecondsNotDisjoint       = "seconds_not_disjoint"

	QuantityQuantum       = "0.000001"
	DefaultQuantityVMDays = 15500
	MinQuantityVMDays     = 31
	MaxQuantityVMDays     = 200000
	DefaultEnergyHostDays = 155
	MinEnergyHostDays     = 1
	MaxEnergyHostDays     = 20000

	maxQuantityIDBytes = 120
	maxQuantityDigits  = 40
	quantumDigits      = 6
	allocatedBasis     = "allocated"
)

var (
	ErrQuantityUnavailable      = errors.New(QuantityUnavailable)
	ErrQuantityBasisUnsupported = fmt.Errorf("%w: quantity_basis_unsupported", ErrRejected)

	quantityLineSuffixes = []string{".vcpu", ".memory", ".disk"}
	gibHour              = new(big.Int).Mul(big.NewInt(1<<30), big.NewInt(3600))
	quantitySteps        = big.NewInt(1000000)
)

type QuantityCitation struct {
	VM                string    `json:",omitempty"`
	Key               string    `json:",omitempty"`
	From              time.Time `json:",omitempty"`
	To                time.Time `json:",omitempty"`
	CPUSeconds        string    `json:",omitempty"`
	MemoryByteSeconds string    `json:",omitempty"`
	DiskByteSeconds   string    `json:",omitempty"`
}

type QuantityExclusion struct {
	VM      string    `json:",omitempty"`
	Key     string    `json:",omitempty"`
	From    time.Time `json:",omitempty"`
	To      time.Time `json:",omitempty"`
	Reasons []string  `json:",omitempty"`
}

type QuantityStatement struct {
	Organization      string              `json:",omitempty"`
	From              time.Time           `json:",omitempty"`
	To                time.Time           `json:",omitempty"`
	Quantum           string              `json:",omitempty"`
	CPUSeconds        string              `json:",omitempty"`
	MemoryByteSeconds string              `json:",omitempty"`
	DiskByteSeconds   string              `json:",omitempty"`
	Citations         []QuantityCitation  `json:",omitempty"`
	Excluded          []QuantityExclusion `json:",omitempty"`
}

type QuantityStatementView struct {
	ID        string
	Source    string
	Statement QuantityStatement
	Actor     string
	Sealed    time.Time
}

type QuantityLine struct {
	ID        string
	SKU       string
	Unit      string
	Quantity  string
	Remainder string
}

type qstatement struct {
	id    string
	spec  QuantityStatement
	actor string
	at    time.Time
}

type qclaim struct {
	from, to                  time.Time
	aggregate, key, statement string
}

type citedDay struct {
	vm, key, aggregate string
	from, to           time.Time
	amounts            [3]*big.Int
}

type quantityDraft struct {
	statement QuantityStatement
	days      []citedDay
	temporary bool
}

func (l Limits) quantityVMDays() int {
	if l.QuantityVMDays == 0 {
		return DefaultQuantityVMDays
	}
	return l.QuantityVMDays
}

func (l Limits) energyHostDays() int {
	if l.EnergyHostDays == 0 {
		return DefaultEnergyHostDays
	}
	return l.EnergyHostDays
}

func quantityID(id string) bool { return validID(id) && len(id) <= maxQuantityIDBytes }

func quantityNames(id string) []string {
	out := []string{id}
	for _, suffix := range quantityLineSuffixes {
		out = append(out, id+suffix)
	}
	return out
}

func idTaken(sources map[string]*source, id string) bool {
	names := quantityNames(id)
	for _, home := range sources {
		for held := range home.statements {
			if slices.Contains(names, held) {
				return true
			}
		}
		for held := range home.quantities {
			for _, name := range quantityNames(held) {
				if slices.Contains(names, name) {
					return true
				}
			}
		}
	}
	return false
}

func energyIDTaken(sources map[string]*source, id string) bool {
	for _, home := range sources {
		if home.statements[id] != nil {
			return true
		}
		for held := range home.quantities {
			if slices.Contains(quantityNames(held), id) {
				return true
			}
		}
	}
	return false
}

func quantityAmount(text string) (*big.Int, bool) { return whole(text, maxQuantityDigits) }

func (s QuantityStatement) copied() QuantityStatement {
	made := s
	made.Citations = slices.Clone(s.Citations)
	made.Excluded = make([]QuantityExclusion, len(s.Excluded))
	for index, each := range s.Excluded {
		made.Excluded[index] = each
		made.Excluded[index].Reasons = slices.Clone(each.Reasons)
	}
	if len(made.Excluded) == 0 {
		made.Excluded = nil
	}
	return made
}

func quantityEncoded(s QuantityStatement) string {
	data, _ := json.Marshal(s)
	return string(data)
}

func (s QuantityStatement) asked() bool {
	return validID(s.Organization) && instant(s.From) && instant(s.To) && s.To.After(s.From)
}

func citationAmounts(c QuantityCitation) ([3]*big.Int, bool) {
	var out [3]*big.Int
	for index, text := range []string{c.CPUSeconds, c.MemoryByteSeconds, c.DiskByteSeconds} {
		value, formed := quantityAmount(text)
		if !formed {
			return out, false
		}
		out[index] = value
	}
	return out, true
}

func citedBeforeQuantity(a, b QuantityCitation) bool {
	if a.VM != b.VM {
		return a.VM < b.VM
	}
	if a.Key != b.Key {
		return a.Key < b.Key
	}
	return !b.From.Before(a.To)
}

func (s QuantityStatement) formed() bool {
	if !s.asked() || s.Quantum != QuantityQuantum {
		return false
	}
	totals, held := citationAmounts(QuantityCitation{CPUSeconds: s.CPUSeconds, MemoryByteSeconds: s.MemoryByteSeconds, DiskByteSeconds: s.DiskByteSeconds})
	if !held {
		return false
	}
	sums := [3]*big.Int{new(big.Int), new(big.Int), new(big.Int)}
	for index, each := range s.Citations {
		amounts, formed := citationAmounts(each)
		if !formed || !validID(each.VM) || !validID(each.Key) || !instant(each.From) || !instant(each.To) || !each.To.After(each.From) || each.From.Before(s.From) || each.To.After(s.To) ||
			index > 0 && !citedBeforeQuantity(s.Citations[index-1], each) {
			return false
		}
		for dimension := range sums {
			sums[dimension].Add(sums[dimension], amounts[dimension])
		}
	}
	for _, each := range s.Excluded {
		if !validID(each.VM) || each.Key != "" && !validID(each.Key) || len(each.Reasons) == 0 || !instant(each.From) || !instant(each.To) || !each.To.After(each.From) {
			return false
		}
	}
	for dimension := range sums {
		if sums[dimension].Cmp(totals[dimension]) != 0 {
			return false
		}
	}
	return true
}

type quantityPair struct {
	vm  *asset
	key string
}

func (home *source) mapsTo(key, organization string, from, to time.Time) bool {
	for _, held := range home.keyed[key] {
		if held.state == Live && held.spec.Organization == organization && held.spec.overlaps(from, to) {
			return true
		}
	}
	return false
}

func (home *source) quantityPairs(organization string, from, to time.Time) []quantityPair {
	seen := map[[2]string]bool{}
	var out []quantityPair
	for _, held := range home.spans {
		key := held.spec.Organization
		if held.state != Live || key == "" || held.owner.spec.Kind != VM || !held.spec.From.Before(to) || !from.Before(held.spec.To) || !home.mapsTo(key, organization, from, to) {
			continue
		}
		if id := [2]string{held.owner.spec.ID, key}; !seen[id] {
			seen[id] = true
			out = append(out, quantityPair{vm: held.owner, key: key})
		}
	}
	sort.Slice(out, func(a, b int) bool {
		if out[a].vm.spec.ID != out[b].vm.spec.ID {
			return out[a].vm.spec.ID < out[b].vm.spec.ID
		}
		return out[a].key < out[b].key
	})
	return out
}

func (home *source) touches(pair quantityPair, organization string, each piece) bool {
	keyed := false
	for _, held := range pair.vm.live {
		if held.spec.Organization == pair.key && held.spec.From.Before(each.to) && each.from.Before(held.spec.To) {
			keyed = true
			break
		}
	}
	return keyed && home.mapsTo(pair.key, organization, each.from, each.to)
}

func allocated(p Profile) bool {
	return p.CPUBasis == allocatedBasis && p.MemoryBasis == allocatedBasis
}

func (r *Registry) citable(home *source, held *aggregate, key, organization string) (Entry, []string) {
	result := held.spec.Result
	cfg := result.Configuration
	if cfg.Result != Complete {
		if len(cfg.Reasons) == 0 {
			return Entry{}, []string{cfg.Result}
		}
		return Entry{}, slices.Clone(cfg.Reasons)
	}
	if profile, found := r.profileAt(result.Profile); !found || !allocated(profile) {
		return Entry{}, []string{QuantityBasisUnsupported}
	}
	seconds := int64(0)
	if cfg.None != nil {
		seconds = cfg.None.Seconds
	}
	var found *Entry
	for index, each := range cfg.Entries {
		seconds += each.Seconds
		if each.Organization == key {
			found = &cfg.Entries[index]
		}
	}
	if seconds != cfg.Covered || cfg.Covered != result.Window || cfg.Uncovered != 0 {
		return Entry{}, []string{SecondsNotDisjoint}
	}
	if found == nil {
		return Entry{}, []string{FactsChanged}
	}
	var reasons []string
	for index, dimension := range []Dimension{found.CPU, found.Memory, found.Disk} {
		if _, formed := quantityAmount(dimension.Integral); dimension.NotStatedSeconds != 0 || !formed {
			reasons = append(reasons, []string{CPUNotStated, MemoryNotStated, DiskNotStated}[index])
		}
	}
	if len(reasons) > 0 {
		return Entry{}, reasons
	}
	parts, covered := home.mappedOver(key, held.spec.From, held.spec.To)
	if !covered {
		return Entry{}, []string{OrganisationUnmapped}
	}
	for _, part := range parts {
		if part.organization != organization {
			return Entry{}, []string{OrganisationSplitInDay}
		}
	}
	return *found, nil
}

func (r *Registry) quantityDay(home *source, view DayView, key, organization string) (*aggregate, Entry, []string) {
	switch {
	case view.Aggregate == "" && slices.Contains(view.Result.Configuration.Reasons, AggregateOverlap):
		return nil, Entry{}, []string{AggregateOverlap}
	case view.Aggregate == "":
		return nil, Entry{}, []string{AggregateUnapproved}
	case len(temporaries([]string{view.Standing})) > 0:
		return nil, Entry{}, []string{QuantityUnavailable}
	case view.Standing != "":
		return nil, Entry{}, []string{view.Standing}
	}
	held := home.aggregates[view.Aggregate]
	entry, reasons := r.citable(home, held, key, organization)
	return held, entry, reasons
}

func entryAmounts(entry Entry) [3]*big.Int {
	var out [3]*big.Int
	for index, text := range []string{entry.CPU.Integral, entry.Memory.Integral, entry.Disk.Integral} {
		out[index], _ = quantityAmount(text)
	}
	return out
}

type quantityRun struct {
	cited   bool
	reasons []string
	from    time.Time
	to      time.Time
	amounts [3]*big.Int
}

func (run *quantityRun) joins(cited bool, reasons []string, from time.Time) bool {
	return run != nil && run.cited == cited && run.to.Equal(from) && slices.Equal(run.reasons, reasons)
}

func (r *Registry) draftQuantity(workspaceID, name string, home *source, organization string, from, to time.Time, settings gauge) (quantityDraft, error) {
	pieces, err := r.wholeDays(workspaceID, from, to)
	if err != nil {
		return quantityDraft{}, err
	}
	pairs := home.quantityPairs(organization, from, to)
	count := 0
	for _, pair := range pairs {
		for _, each := range pieces {
			if home.touches(pair, organization, each) {
				count++
			}
		}
	}
	if count > r.limits.quantityVMDays() {
		return quantityDraft{}, ErrLimit
	}
	if err := r.known(workspaceID, organization); err != nil {
		return quantityDraft{}, err
	}
	if active, _ := r.activeProfile(); !allocated(active) {
		return quantityDraft{}, ErrQuantityBasisUnsupported
	}
	out := quantityDraft{statement: QuantityStatement{Organization: organization, From: from, To: to, Quantum: QuantityQuantum}}
	totals := [3]*big.Int{new(big.Int), new(big.Int), new(big.Int)}
	views := map[string][]*DayView{}
	for _, pair := range pairs {
		if views[pair.vm.spec.ID] == nil {
			views[pair.vm.spec.ID] = make([]*DayView, len(pieces))
		}
		var run *quantityRun
		flush := func() {
			switch {
			case run == nil:
			case run.cited:
				out.statement.Citations = append(out.statement.Citations, QuantityCitation{VM: pair.vm.spec.ID, Key: pair.key, From: run.from, To: run.to,
					CPUSeconds: run.amounts[0].String(), MemoryByteSeconds: run.amounts[1].String(), DiskByteSeconds: run.amounts[2].String()})
			default:
				out.statement.Excluded = append(out.statement.Excluded, QuantityExclusion{VM: pair.vm.spec.ID, Key: pair.key, From: run.from, To: run.to, Reasons: run.reasons})
			}
			run = nil
		}
		for index, each := range pieces {
			if !home.touches(pair, organization, each) {
				flush()
				continue
			}
			var held *aggregate
			var entry Entry
			reasons := []string{ZoneStraddled}
			if each.day != "" {
				if views[pair.vm.spec.ID][index] == nil {
					view := r.dayView(workspaceID, name, home, pair.vm, each, settings)
					views[pair.vm.spec.ID][index] = &view
				}
				held, entry, reasons = r.quantityDay(home, *views[pair.vm.spec.ID][index], pair.key, organization)
			}
			cited := len(reasons) == 0
			out.temporary = out.temporary || slices.Equal(reasons, []string{QuantityUnavailable})
			if !run.joins(cited, reasons, each.from) {
				flush()
				run = &quantityRun{cited: cited, reasons: reasons, from: each.from, amounts: [3]*big.Int{new(big.Int), new(big.Int), new(big.Int)}}
			}
			run.to = each.to
			if cited {
				amounts := entryAmounts(entry)
				for dimension := range amounts {
					run.amounts[dimension].Add(run.amounts[dimension], amounts[dimension])
					totals[dimension].Add(totals[dimension], amounts[dimension])
				}
				out.days = append(out.days, citedDay{vm: pair.vm.spec.ID, key: pair.key, aggregate: held.id, from: each.from, to: each.to, amounts: amounts})
			}
		}
		flush()
	}
	out.statement.CPUSeconds, out.statement.MemoryByteSeconds, out.statement.DiskByteSeconds = totals[0].String(), totals[1].String(), totals[2].String()
	return out, nil
}

func (r *Registry) DraftQuantityStatement(workspaceID, name, organization string, from, to time.Time) (QuantityStatement, error) {
	asked := QuantityStatement{Organization: organization, From: from.UTC().Round(0), To: to.UTC().Round(0)}
	if _, built := r.tick(); !built || !validID(workspaceID) || !validID(name) || !asked.asked() {
		return QuantityStatement{}, ErrInvalid
	}
	settings := r.gauge()
	sources, unlock := r.enter(workspaceID)
	defer unlock()
	home := sources[name]
	if home == nil {
		return QuantityStatement{}, ErrNotFound
	}
	drafted, err := r.draftQuantity(workspaceID, name, home, organization, asked.From, asked.To, settings)
	return drafted.statement, err
}

func (home *source) quantityClaimed(days []citedDay) bool {
	for _, each := range days {
		for _, held := range home.qclaims[each.vm] {
			if held.from.Before(each.to) && each.from.Before(held.to) && (held.aggregate != each.aggregate || held.key == each.key) {
				return true
			}
		}
	}
	return false
}

func (home *source) storeQuantity(id string, stated QuantityStatement, days []citedDay, actor string, at time.Time) QuantityStatementView {
	held := &qstatement{id: id, spec: stated.copied(), actor: actor, at: at}
	home.quantities[id] = held
	for _, each := range days {
		home.qclaims[each.vm] = append(home.qclaims[each.vm], qclaim{from: each.from, to: each.to, aggregate: each.aggregate, key: each.key, statement: id})
	}
	return held.view()
}

func (held *qstatement) view() QuantityStatementView {
	return QuantityStatementView{ID: held.id, Statement: held.spec.copied(), Actor: held.actor, Sealed: held.at}
}

func (r *Registry) SealQuantityStatement(workspaceID, name, id string, stated QuantityStatement, actor string) (QuantityStatementView, error) {
	now, built := r.tick()
	if !built || !validID(workspaceID) || !validID(name) || !quantityID(id) || !validID(actor) || !stated.asked() {
		return QuantityStatementView{}, ErrInvalid
	}
	if r.stopped() {
		return QuantityStatementView{}, ErrJournal
	}
	stated = stated.copied()
	stated.From, stated.To = stated.From.UTC().Round(0), stated.To.UTC().Round(0)
	settings := r.gauge()
	sources, unlock := r.enter(workspaceID)
	defer unlock()
	home := sources[name]
	if home == nil {
		return QuantityStatementView{}, ErrNotFound
	}
	if earlier := home.quantities[id]; earlier != nil {
		if earlier.actor != actor || quantityEncoded(earlier.spec) != quantityEncoded(stated) {
			return QuantityStatementView{}, ErrConflict
		}
		return namedQuantity(earlier.view(), name), nil
	}
	if idTaken(sources, id) {
		return QuantityStatementView{}, ErrConflict
	}
	drafted, err := r.draftQuantity(workspaceID, name, home, stated.Organization, stated.From, stated.To, settings)
	switch {
	case err != nil:
		return QuantityStatementView{}, err
	case drafted.temporary:
		return QuantityStatementView{}, ErrQuantityUnavailable
	case quantityEncoded(drafted.statement) != quantityEncoded(stated):
		return QuantityStatementView{}, ErrFactsChanged
	case home.quantityClaimed(drafted.days):
		return QuantityStatementView{}, ErrQuantityClaimed
	}
	op := Op{Kind: OpQuantityStatement, At: now, Workspace: workspaceID, Source: name, ID: id, Actor: actor, Quantity: &drafted.statement}
	if size, err := sizeOf(op); err != nil || size > RecordBound {
		return QuantityStatementView{}, ErrLimit
	}
	if err := r.commit(workspaceID, nil, op); err != nil {
		return QuantityStatementView{}, err
	}
	return namedQuantity(home.storeQuantity(id, drafted.statement, drafted.days, actor, now), name), nil
}

func namedQuantity(view QuantityStatementView, name string) QuantityStatementView {
	view.Source = name
	return view
}

func (r *Registry) tiled(home *source, stated QuantityStatement) ([]citedDay, error) {
	var out []citedDay
	for _, each := range stated.Citations {
		owner := home.assets[each.VM]
		if owner == nil || owner.spec.Kind != VM {
			return nil, errors.New("the quantity statement cites no VM of the source")
		}
		sums := [3]*big.Int{new(big.Int), new(big.Int), new(big.Int)}
		for at := each.From; at.Before(each.To); {
			var held *aggregate
			for _, candidate := range owner.aggregates {
				if candidate.state == AggregateApproved && candidate.spec.From.Equal(at) {
					held = candidate
				}
			}
			if held == nil || held.spec.To.After(each.To) {
				return nil, errors.New("the quantity statement cites days no approved aggregate tiles")
			}
			entry, reasons := r.citable(home, held, each.Key, stated.Organization)
			if len(reasons) > 0 {
				return nil, fmt.Errorf("the quantity statement cites a day that is not citable: %v", reasons)
			}
			amounts := entryAmounts(entry)
			for dimension := range sums {
				sums[dimension].Add(sums[dimension], amounts[dimension])
			}
			out = append(out, citedDay{vm: each.VM, key: each.Key, aggregate: held.id, from: held.spec.From, to: held.spec.To, amounts: amounts})
			at = held.spec.To
		}
		stated, _ := citationAmounts(each)
		for dimension := range sums {
			if sums[dimension].Cmp(stated[dimension]) != 0 {
				return nil, errors.New("the quantity statement states amounts its aggregates do not hold")
			}
		}
	}
	return out, nil
}

func (r *Registry) replayQuantity(op Op) error {
	stated := op.Quantity
	if !validID(op.Workspace) || !validID(op.Source) || !quantityID(op.ID) || !validID(op.Actor) || !stated.formed() {
		return ErrInvalid
	}
	sources, unlock := r.enter(op.Workspace)
	defer unlock()
	home := sources[op.Source]
	switch {
	case home == nil:
		return ErrNotFound
	case idTaken(sources, op.ID):
		return ErrConflict
	}
	days, err := r.tiled(home, *stated)
	if err != nil {
		return err
	}
	if home.quantityClaimed(days) {
		return ErrQuantityClaimed
	}
	home.storeQuantity(op.ID, *stated, days, op.Actor, op.At)
	return nil
}

func (r *Registry) QuantityStatements(workspaceID, name string) ([]QuantityStatementView, error) {
	if _, built := r.tick(); !built || !validID(workspaceID) || !validID(name) {
		return nil, ErrInvalid
	}
	sources, unlock := r.enter(workspaceID)
	defer unlock()
	home := sources[name]
	if home == nil {
		return nil, ErrNotFound
	}
	out := make([]QuantityStatementView, 0, len(home.quantities))
	for _, held := range home.quantities {
		out = append(out, namedQuantity(held.view(), name))
	}
	sort.Slice(out, func(a, b int) bool { return out[a].ID < out[b].ID })
	return out, nil
}

func (r *Registry) QuantityStatementSuperseded(workspaceID, name, id string) ([]bool, error) {
	if _, built := r.tick(); !built || !validID(workspaceID) || !validID(name) || !validID(id) {
		return nil, ErrInvalid
	}
	sources, unlock := r.enter(workspaceID)
	defer unlock()
	home := sources[name]
	if home == nil || home.quantities[id] == nil {
		return nil, ErrNotFound
	}
	citations := home.quantities[id].spec.Citations
	out := make([]bool, len(citations))
	for index, each := range citations {
		for _, held := range home.qclaims[each.VM] {
			if held.statement == id && held.key == each.Key && !held.from.Before(each.From) && !held.to.After(each.To) && home.aggregates[held.aggregate].state != AggregateApproved {
				out[index] = true
			}
		}
	}
	return out, nil
}

func lineQuantity(amount, divisor *big.Int) (string, string) {
	scaled := new(big.Int).Mul(amount, quantitySteps)
	steps, remainder := new(big.Int).QuoRem(scaled, divisor, new(big.Int))
	digits := steps.String()
	if len(digits) <= quantumDigits {
		digits = strings.Repeat("0", quantumDigits+1-len(digits)) + digits
	}
	whole, fraction := digits[:len(digits)-quantumDigits], strings.TrimRight(digits[len(digits)-quantumDigits:], "0")
	if fraction == "" {
		return whole, remainder.String()
	}
	return whole + "." + fraction, remainder.String()
}

func QuantityLines(id string, stated QuantityStatement) ([]QuantityLine, error) {
	if !quantityID(id) || stated.Quantum != QuantityQuantum {
		return nil, ErrInvalid
	}
	amounts, formed := citationAmounts(QuantityCitation{CPUSeconds: stated.CPUSeconds, MemoryByteSeconds: stated.MemoryByteSeconds, DiskByteSeconds: stated.DiskByteSeconds})
	if !formed {
		return nil, ErrInvalid
	}
	skus := []string{"vm.vcpu_hour", "vm.memory_gib_hour", "vm.disk_gib_hour"}
	units := []string{"vCPU-hour", "GiB-hour", "GiB-hour"}
	divisors := []*big.Int{big.NewInt(3600), gibHour, gibHour}
	out := make([]QuantityLine, 0, len(skus))
	for index := range skus {
		quantity, remainder := lineQuantity(amounts[index], divisors[index])
		out = append(out, QuantityLine{ID: id + quantityLineSuffixes[index], SKU: skus[index], Unit: units[index], Quantity: quantity, Remainder: remainder})
	}
	return out, nil
}

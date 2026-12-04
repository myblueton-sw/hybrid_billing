package vmhistory

import (
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"slices"
	"sort"
	"time"
)

const (
	OpStatement = "statement"

	EnergyUnavailable     = "energy_unavailable"
	UsePending            = "use_pending"
	EnergyStale           = "energy_stale"
	EnergyChargeOff       = "energy_charge_off"
	AttributionUnrecorded = "attribution_unrecorded"
	ZoneStraddled         = "zone_change_straddled"
)

var (
	ErrNotWholeDays      = fmt.Errorf("%w: period_not_whole_days", ErrRejected)
	ErrQuantityClaimed   = fmt.Errorf("%w: quantity_claimed", ErrRejected)
	ErrStatementSealed   = fmt.Errorf("%w: statement_sealed", ErrRejected)
	ErrEnergyUnavailable = errors.New(EnergyUnavailable)
	ErrUsePending        = errors.New(UsePending)
)

type UseCheck func(record string, stated Attribution) string

type Citation struct {
	Host        string    `json:",omitempty"`
	Day         string    `json:",omitempty"`
	From        time.Time `json:",omitempty"`
	To          time.Time `json:",omitempty"`
	Record      string    `json:",omitempty"`
	Revision    int       `json:",omitempty"`
	Microjoules string    `json:",omitempty"`
}

type Exclusion struct {
	Host    string    `json:",omitempty"`
	Day     string    `json:",omitempty"`
	From    time.Time `json:",omitempty"`
	To      time.Time `json:",omitempty"`
	Reasons []string  `json:",omitempty"`
}

type Statement struct {
	Organization string      `json:",omitempty"`
	From         time.Time   `json:",omitempty"`
	To           time.Time   `json:",omitempty"`
	Microjoules  string      `json:",omitempty"`
	Citations    []Citation  `json:",omitempty"`
	Excluded     []Exclusion `json:",omitempty"`
}

type StatementView struct {
	ID        string
	Source    string
	Statement Statement
	Actor     string
	Sealed    time.Time
}

type statement struct {
	id      string
	spec    Statement
	actor   string
	at      time.Time
	records int
}

func (s Statement) copied() Statement {
	made := s
	made.Citations = slices.Clone(s.Citations)
	made.Excluded = make([]Exclusion, len(s.Excluded))
	for index, each := range s.Excluded {
		made.Excluded[index] = each
		made.Excluded[index].Reasons = slices.Clone(each.Reasons)
	}
	if len(made.Excluded) == 0 {
		made.Excluded = nil
	}
	return made
}

func encoded(s Statement) string {
	data, _ := json.Marshal(s)
	return string(data)
}

func (s Statement) asked() bool {
	return validID(s.Organization) && instant(s.From) && instant(s.To) && s.To.After(s.From)
}

func (s Statement) formed() bool {
	if !s.asked() {
		return false
	}
	total, held := microWhole(s.Microjoules)
	if !held {
		return false
	}
	sum := new(big.Int)
	for index, each := range s.Citations {
		amount, formed := microWhole(each.Microjoules)
		if !formed || !validID(each.Host) || !validID(each.Record) || each.Revision < 1 || !instant(each.From) || !instant(each.To) || !each.To.After(each.From) ||
			each.From.Before(s.From) || each.To.After(s.To) || index > 0 && !citedBefore(s.Citations[index-1], each) {
			return false
		}
		if _, err := time.Parse(time.DateOnly, each.Day); err != nil {
			return false
		}
		sum.Add(sum, amount)
	}
	for _, each := range s.Excluded {
		if !validID(each.Host) || len(each.Reasons) == 0 || !instant(each.From) || !instant(each.To) || !each.To.After(each.From) {
			return false
		}
	}
	return sum.Cmp(total) == 0
}

func citedBefore(a, b Citation) bool {
	if a.Host != b.Host {
		return a.Host < b.Host
	}
	return !b.From.Before(a.To)
}

func shareOf(a Attribution, organization string) (string, bool) {
	for _, each := range a.Shares {
		if each.Organization == organization {
			return each.Microjoules, true
		}
	}
	return "", false
}

func reasonsOf(blockers []string) []string {
	if len(temporaries(blockers)) > 0 {
		return []string{EnergyUnavailable}
	}
	if len(blockers) == 0 {
		return []string{AttributionUnrecorded}
	}
	return slices.Clone(blockers)
}

func (r *Registry) wholeDays(workspaceID string, from, to time.Time) ([]piece, error) {
	if to.Sub(from) > r.limits.MaxPeriod {
		return nil, ErrLimit
	}
	spans, err := r.spans(workspaceID)
	if err != nil {
		return nil, err
	}
	dateAt := func(at time.Time) time.Time {
		current := spans[0]
		for _, held := range spans {
			if !at.Before(held.from) {
				current = held
			}
		}
		return localDate(at, current.location)
	}
	pieces, err := r.pieces(workspaceID, dateAt(from), dateAt(to.Add(-time.Second)))
	switch {
	case errors.Is(err, ErrUnavailable):
		return nil, err
	case err != nil || len(pieces) == 0:
		return nil, ErrNotWholeDays
	}
	head, tail := pieces[0], pieces[len(pieces)-1]
	if head.day == "" || tail.day == "" || !head.from.Equal(from) || !tail.to.Equal(to) {
		return nil, ErrNotWholeDays
	}
	return pieces, nil
}

func alive(owner *asset, each piece) bool {
	return owner.spec.Kind == Host && owner.spec.Created.Before(each.to) && (owner.spec.Deleted.IsZero() || each.from.Before(owner.spec.Deleted))
}

func (r *Registry) draft(workspaceID, name string, home *source, organization string, from, to time.Time, used UseCheck) (Statement, error) {
	pieces, err := r.wholeDays(workspaceID, from, to)
	if err != nil {
		return Statement{}, err
	}
	profile, _ := r.activeProfile()
	hosts := make([]string, 0, len(home.assets))
	for id, owner := range home.assets {
		if owner.spec.Kind == Host {
			hosts = append(hosts, id)
		}
	}
	sort.Strings(hosts)
	count := 0
	for _, id := range hosts {
		for _, each := range pieces {
			if alive(home.assets[id], each) {
				count++
			}
		}
	}
	if count > r.limits.energyHostDays() {
		return Statement{}, ErrLimit
	}
	out := Statement{Organization: organization, From: from, To: to}
	total := new(big.Int)
	for _, id := range hosts {
		owner := home.assets[id]
		for _, each := range pieces {
			if !alive(owner, each) {
				continue
			}
			left := Exclusion{Host: id, Day: each.day, From: each.from, To: each.to}
			if each.day == "" {
				left.Reasons = []string{ZoneStraddled}
				out.Excluded = append(out.Excluded, left)
				continue
			}
			day := r.attributionDay(workspaceID, name, home, owner, each)
			cited, reasons := r.cite(day, organization, profile, used)
			switch {
			case cited != nil:
				amount, _ := microWhole(cited.Microjoules)
				total.Add(total, amount)
				out.Citations = append(out.Citations, *cited)
			case len(reasons) > 0:
				left.Reasons = reasons
				out.Excluded = append(out.Excluded, left)
			}
		}
	}
	out.Microjoules = total.String()
	return out, nil
}

func (r *Registry) cite(day AttributionDay, organization string, profile Profile, used UseCheck) (*Citation, []string) {
	switch {
	case day.Frozen != nil && len(temporaries(day.Blockers)) > 0:
		return nil, []string{EnergyUnavailable}
	case day.Frozen != nil:
		return nil, []string{EnergyStale}
	case day.Record == nil:
		return nil, reasonsOf(day.Blockers)
	}
	record := day.Record.Attribution
	amount, shared := shareOf(record, organization)
	if !shared {
		return nil, nil
	}
	_, err := usableOf(day, day.Record.ID, record, profile)
	switch {
	case errors.Is(err, ErrChargeOff):
		return nil, []string{EnergyChargeOff}
	case errors.Is(err, ErrRunning) || errors.Is(err, ErrUnavailable):
		return nil, []string{EnergyUnavailable}
	case err != nil:
		return nil, []string{EnergyStale}
	}
	if standing := used(day.Record.ID, record); standing != "" {
		return nil, []string{standing}
	}
	return &Citation{Host: record.Host, Day: record.Day, From: record.From, To: record.To, Record: day.Record.ID, Revision: record.Revision, Microjoules: amount}, nil
}

func (r *Registry) DraftStatement(workspaceID, name, organization string, from, to time.Time, used UseCheck) (Statement, error) {
	asked := Statement{Organization: organization, From: from.UTC().Round(0), To: to.UTC().Round(0)}
	if _, built := r.tick(); !built || !validID(workspaceID) || !validID(name) || used == nil || !asked.asked() {
		return Statement{}, ErrInvalid
	}
	sources, unlock := r.enter(workspaceID)
	defer unlock()
	home := sources[name]
	if home == nil {
		return Statement{}, ErrNotFound
	}
	return r.draft(workspaceID, name, home, organization, asked.From, asked.To, used)
}

func refusalOf(drafted Statement) error {
	pending := false
	for _, each := range drafted.Excluded {
		switch {
		case slices.Contains(each.Reasons, EnergyUnavailable):
			return ErrEnergyUnavailable
		case slices.Contains(each.Reasons, UsePending):
			pending = true
		}
	}
	if pending {
		return ErrUsePending
	}
	return nil
}

func (home *source) claimedBy(organization string, each Citation) bool {
	for _, held := range home.claims[[2]string{each.Host, organization}] {
		if held.From.Before(each.To) && each.From.Before(held.To) {
			return true
		}
	}
	return false
}

func (home *source) claimed(stated Statement) bool {
	for _, each := range stated.Citations {
		if home.claimedBy(stated.Organization, each) {
			return true
		}
	}
	return false
}

func (home *source) storeStatement(id string, stated Statement, actor string, at time.Time) StatementView {
	held := &statement{id: id, spec: stated.copied(), actor: actor, at: at, records: len(home.records)}
	home.statements[id] = held
	for _, each := range stated.Citations {
		key := [2]string{each.Host, stated.Organization}
		home.claims[key] = append(home.claims[key], each)
		home.citing[each.Record]++
	}
	return held.view()
}

func (held *statement) view() StatementView {
	return StatementView{ID: held.id, Statement: held.spec.copied(), Actor: held.actor, Sealed: held.at}
}

func (r *Registry) SealStatement(workspaceID, name, id string, stated Statement, actor string, used UseCheck) (StatementView, error) {
	now, built := r.tick()
	if !built || !validID(workspaceID) || !validID(name) || !validID(id) || !validID(actor) || used == nil || !stated.asked() {
		return StatementView{}, ErrInvalid
	}
	if r.stopped() {
		return StatementView{}, ErrJournal
	}
	stated = stated.copied()
	stated.From, stated.To = stated.From.UTC().Round(0), stated.To.UTC().Round(0)
	sources, unlock := r.enter(workspaceID)
	defer unlock()
	home := sources[name]
	if home == nil {
		return StatementView{}, ErrNotFound
	}
	if earlier := home.statements[id]; earlier != nil {
		if earlier.actor != actor || encoded(earlier.spec) != encoded(stated) {
			return StatementView{}, ErrConflict
		}
		return named(earlier.view(), name), nil
	}
	if energyIDTaken(sources, id) {
		return StatementView{}, ErrConflict
	}
	drafted, err := r.draft(workspaceID, name, home, stated.Organization, stated.From, stated.To, used)
	if err != nil {
		return StatementView{}, err
	}
	if err := refusalOf(drafted); err != nil {
		return StatementView{}, err
	}
	switch {
	case encoded(drafted) != encoded(stated):
		return StatementView{}, ErrStale
	case home.claimed(drafted):
		return StatementView{}, ErrQuantityClaimed
	}
	op := Op{Kind: OpStatement, At: now, Workspace: workspaceID, Source: name, ID: id, Actor: actor, Statement: &drafted}
	if size, err := sizeOf(op); err != nil || size > RecordBound {
		return StatementView{}, ErrLimit
	}
	if err := r.commit(workspaceID, nil, op); err != nil {
		return StatementView{}, err
	}
	return named(home.storeStatement(id, drafted, actor, now), name), nil
}

func named(view StatementView, name string) StatementView {
	view.Source = name
	return view
}

func (r *Registry) replayStatement(op Op) error {
	stated := op.Statement
	if !validID(op.Workspace) || !validID(op.Source) || !validID(op.ID) || !validID(op.Actor) || !stated.formed() {
		return ErrInvalid
	}
	sources, unlock := r.enter(op.Workspace)
	defer unlock()
	home := sources[op.Source]
	switch {
	case home == nil:
		return ErrNotFound
	case home.statements[op.ID] != nil:
		return ErrConflict
	case home.claimed(*stated):
		return ErrQuantityClaimed
	}
	for _, each := range stated.Citations {
		held := home.records[each.Record]
		if held == nil || held.state != AttributionRecorded {
			return errors.New("the statement cites no current attribution record")
		}
		amount, shared := shareOf(held.spec, stated.Organization)
		if !shared || amount != each.Microjoules || held.spec.Host != each.Host || held.spec.Day != each.Day || !held.spec.From.Equal(each.From) || !held.spec.To.Equal(each.To) ||
			held.spec.Revision != each.Revision || !held.spec.UseExpected {
			return errors.New("the statement cites a share its record does not hold")
		}
	}
	home.storeStatement(op.ID, *stated, op.Actor, op.At)
	return nil
}

func (r *Registry) Statements(workspaceID, name string) ([]StatementView, error) {
	if _, built := r.tick(); !built || !validID(workspaceID) || !validID(name) {
		return nil, ErrInvalid
	}
	sources, unlock := r.enter(workspaceID)
	defer unlock()
	home := sources[name]
	if home == nil {
		return nil, ErrNotFound
	}
	out := make([]StatementView, 0, len(home.statements))
	for _, held := range home.statements {
		out = append(out, named(held.view(), name))
	}
	sort.Slice(out, func(a, b int) bool { return out[a].ID < out[b].ID })
	return out, nil
}

func (r *Registry) Cited(workspaceID, name, record string) (bool, error) {
	if _, built := r.tick(); !built || !validID(workspaceID) || !validID(name) || !validID(record) {
		return false, ErrInvalid
	}
	sources, unlock := r.enter(workspaceID)
	defer unlock()
	home := sources[name]
	if home == nil {
		return false, ErrNotFound
	}
	return home.citing[record] > 0, nil
}

package energyuse

import (
	"errors"
	"fmt"
	"sort"
	"strconv"
	"sync"
	"sync/atomic"
	"time"
)

var (
	ErrInvalid  = errors.New("request is incomplete or malformed")
	ErrNotFound = errors.New("the energy use does not exist in this workspace")
	ErrConflict = errors.New("request conflicts with what is stored")
	ErrRejected = errors.New("the stored state or a rule does not allow this step")
	ErrLimit    = errors.New("a configured limit is exceeded")
	ErrJournal  = errors.New("the energy use journal failed or does not replay")
	ErrCapacity = errors.New("capacity_exhausted")

	ErrClaimed  = fmt.Errorf("%w: energy_claimed", ErrRejected)
	ErrCoverage = errors.New("coverage_unavailable")
)

const (
	KindVMAttribution = "vm_attribution"

	maxIDBytes     = 128
	maxMicroDigits = 30
)

type State string

const (
	Active   State = "active"
	Released State = "released"
)

type Coverage string

const (
	None        Coverage = "none"
	Covered     Coverage = "covered"
	Unavailable Coverage = "unavailable"
)

type HawkEyeCoverage interface {
	HawkEye(workspaceID, source, host string, from, to time.Time) Coverage
}

type PoolCoverage interface {
	Pool(workspaceID, source, host string, from, to time.Time) Coverage
}

type Ports struct {
	HawkEye HawkEyeCoverage
	Pool    PoolCoverage
}

type Consumer struct {
	Kind string `json:",omitempty"`
	ID   string `json:",omitempty"`
}

type Use struct {
	Source      string    `json:",omitempty"`
	Host        string    `json:",omitempty"`
	From        time.Time `json:",omitempty"`
	To          time.Time `json:",omitempty"`
	Microjoules string    `json:",omitempty"`
	Consumer    Consumer  `json:",omitempty"`
}

type UseView struct {
	ID       string
	Use      Use
	State    State
	Actor    string
	Taken    time.Time
	Releaser string    `json:",omitempty"`
	Released time.Time `json:",omitempty"`
}

type Limits struct {
	Workspaces int `json:"workspaces,omitempty"`
	Uses       int `json:"uses,omitempty"`
}

func (l Limits) valid() bool { return l.Workspaces > 0 && l.Uses > 0 }

type consumerKey struct {
	source   string
	consumer Consumer
}

type hostKey struct{ source, host string }

type book struct {
	uses      map[string]*UseView
	order     []*UseView
	live      int
	consumers map[consumerKey]*UseView
	hosts     map[hostKey][]*UseView
}

func newBook() *book {
	return &book{uses: map[string]*UseView{}, consumers: map[consumerKey]*UseView{}, hosts: map[hostKey][]*UseView{}}
}

type Ledger struct {
	mu        sync.Mutex
	built     bool
	clock     func() time.Time
	now       time.Time
	settings  Settings
	books     map[string]*book
	locks     map[string]*sync.Mutex
	ports     Ports
	total     int64
	recorder  atomic.Pointer[recorderBox]
	replaying atomic.Bool
	replayAt  time.Time
	failed    atomic.Bool
}

func NewLedger(clock func() time.Time) (*Ledger, error) {
	if clock == nil {
		return nil, ErrInvalid
	}
	return &Ledger{built: true, clock: clock, books: map[string]*book{}, locks: map[string]*sync.Mutex{}}, nil
}

func (l *Ledger) Wire(ports Ports) {
	if l == nil {
		return
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	l.ports = ports
}

func validID(id string) bool {
	if id == "" || len(id) > maxIDBytes {
		return false
	}
	for index := 0; index < len(id); index++ {
		c := id[index]
		if !(c >= 'A' && c <= 'Z' || c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || c == '.' || c == '_' || c == ':' || c == '-') {
			return false
		}
	}
	return true
}

func instant(at time.Time) bool {
	return !at.IsZero() && at.Round(0).Nanosecond() == 0
}

func microjoules(text string) bool {
	if text == "" || len(text) > maxMicroDigits || len(text) > 1 && text[0] == '0' {
		return false
	}
	for index := 0; index < len(text); index++ {
		if text[index] < '0' || text[index] > '9' {
			return false
		}
	}
	return true
}

func (u Use) canonical() (Use, bool) {
	if !validID(u.Source) || !validID(u.Host) || !instant(u.From) || !instant(u.To) || !u.To.After(u.From) || !microjoules(u.Microjoules) ||
		u.Consumer.Kind != KindVMAttribution || !validID(u.Consumer.ID) {
		return Use{}, false
	}
	made := u
	made.From, made.To = u.From.UTC().Round(0), u.To.UTC().Round(0)
	return made, true
}

func overlaps(from, to, otherFrom, otherTo time.Time) bool {
	return (otherTo.IsZero() || from.Before(otherTo)) && (to.IsZero() || otherFrom.Before(to))
}

func (l *Ledger) tick() (time.Time, bool) {
	if l == nil {
		return time.Time{}, false
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if !l.built {
		return time.Time{}, false
	}
	if l.replaying.Load() {
		if l.replayAt.After(l.now) {
			l.now = l.replayAt
		}
		return l.replayAt, true
	}
	if read := l.clock().UTC().Round(0); read.After(l.now) {
		l.now = read
	}
	return l.now, true
}

func (l *Ledger) enter(workspaceID string) (*book, func()) {
	l.mu.Lock()
	lock, held := l.locks[workspaceID], l.books[workspaceID]
	l.mu.Unlock()
	if lock == nil {
		return nil, func() {}
	}
	lock.Lock()
	return held, lock.Unlock
}

func (l *Ledger) admit(workspaceID string) (*book, func(), error) {
	l.mu.Lock()
	lock, held := l.locks[workspaceID], l.books[workspaceID]
	if lock == nil {
		if len(l.locks) >= l.settings.Limits.Workspaces {
			l.mu.Unlock()
			return nil, func() {}, ErrLimit
		}
		lock, held = &sync.Mutex{}, newBook()
		l.locks[workspaceID], l.books[workspaceID] = lock, held
	}
	l.mu.Unlock()
	lock.Lock()
	return held, lock.Unlock, nil
}

func (l *Ledger) coverage() (HawkEyeCoverage, PoolCoverage) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.ports.HawkEye, l.ports.Pool
}

func (b *book) active(source string, consumer Consumer) *UseView {
	return b.consumers[consumerKey{source: source, consumer: consumer}]
}

func (b *book) overlapping(source, host string, from, to time.Time) bool {
	for _, held := range b.hosts[hostKey{source: source, host: host}] {
		if overlaps(from, to, held.Use.From, held.Use.To) {
			return true
		}
	}
	return false
}

func (b *book) claimed(use Use) bool {
	return b.overlapping(use.Source, use.Host, use.From, use.To)
}

func (b *book) repeat(use Use) (UseView, bool, error) {
	held := b.active(use.Source, use.Consumer)
	switch {
	case held == nil:
		return UseView{}, false, nil
	case held.Use != use:
		return UseView{}, false, ErrClaimed
	}
	return *held, true, nil
}

func (l *Ledger) peek(workspaceID string, use Use) (UseView, bool, error) {
	held, unlock := l.enter(workspaceID)
	defer unlock()
	if held == nil {
		return UseView{}, false, nil
	}
	return held.repeat(use)
}

func (l *Ledger) covered(workspaceID string, use Use) error {
	hawkeye, pool := l.coverage()
	answers := []Coverage{Unavailable, Unavailable}
	if hawkeye != nil {
		answers[0] = hawkeye.HawkEye(workspaceID, use.Source, use.Host, use.From, use.To)
	}
	if pool != nil {
		answers[1] = pool.Pool(workspaceID, use.Source, use.Host, use.From, use.To)
	}
	for _, answer := range answers {
		switch answer {
		case None:
		case Covered:
			return ErrClaimed
		default:
			return ErrCoverage
		}
	}
	return nil
}

func (l *Ledger) Take(workspaceID string, stated Use, actor string) (UseView, error) {
	now, built := l.tick()
	use, formed := stated.canonical()
	if !built || !validID(workspaceID) || !validID(actor) || !formed {
		return UseView{}, ErrInvalid
	}
	if l.failed.Load() {
		return UseView{}, ErrJournal
	}
	if seen, repeated, err := l.peek(workspaceID, use); err != nil || repeated {
		return seen, err
	}
	if err := l.covered(workspaceID, use); err != nil {
		return UseView{}, err
	}
	held, unlock, err := l.admit(workspaceID)
	defer unlock()
	if err != nil {
		return UseView{}, err
	}
	if seen, repeated, err := held.repeat(use); err != nil || repeated {
		return seen, err
	}
	if held.claimed(use) {
		return UseView{}, ErrClaimed
	}
	if held.holding() >= l.settings.Limits.Uses {
		return UseView{}, ErrLimit
	}
	id := "use-" + strconv.Itoa(len(held.order)+1)
	if err := l.commit(Op{Kind: OpTake, At: now, Workspace: workspaceID, ID: id, Actor: actor, Use: &use}); err != nil {
		return UseView{}, err
	}
	return held.store(id, use, actor, now), nil
}

func (b *book) store(id string, use Use, actor string, at time.Time) UseView {
	held := &UseView{ID: id, Use: use, State: Active, Actor: actor, Taken: at}
	b.uses[id] = held
	b.order = append(b.order, held)
	b.live++
	b.consumers[consumerKey{source: use.Source, consumer: use.Consumer}] = held
	key := hostKey{source: use.Source, host: use.Host}
	b.hosts[key] = append(b.hosts[key], held)
	return *held
}

func (b *book) release(held *UseView, actor string, at time.Time) {
	held.State, held.Releaser, held.Released = Released, actor, at
	b.live--
	delete(b.consumers, consumerKey{source: held.Use.Source, consumer: held.Use.Consumer})
	key := hostKey{source: held.Use.Source, host: held.Use.Host}
	kept := b.hosts[key][:0]
	for _, each := range b.hosts[key] {
		if each != held {
			kept = append(kept, each)
		}
	}
	if len(kept) == 0 {
		delete(b.hosts, key)
		return
	}
	b.hosts[key] = kept
}

func (l *Ledger) Release(workspaceID, id, actor string) (UseView, error) {
	now, built := l.tick()
	if !built || !validID(workspaceID) || !validID(id) || !validID(actor) {
		return UseView{}, ErrInvalid
	}
	if l.failed.Load() {
		return UseView{}, ErrJournal
	}
	held, unlock := l.enter(workspaceID)
	defer unlock()
	if held == nil || held.uses[id] == nil {
		return UseView{}, ErrNotFound
	}
	use := held.uses[id]
	if use.State == Released {
		return *use, nil
	}
	if err := l.commit(Op{Kind: OpRelease, At: now, Workspace: workspaceID, ID: id, Actor: actor}); err != nil {
		return UseView{}, err
	}
	held.release(use, actor, now)
	return *use, nil
}

func (l *Ledger) Uses(workspaceID string) ([]UseView, error) {
	if _, built := l.tick(); !built || !validID(workspaceID) {
		return nil, ErrInvalid
	}
	held, unlock := l.enter(workspaceID)
	defer unlock()
	if held == nil {
		return nil, nil
	}
	out := make([]UseView, 0, len(held.order))
	for _, each := range held.order {
		out = append(out, *each)
	}
	sort.SliceStable(out, func(a, b int) bool {
		switch {
		case out[a].Use.Source != out[b].Use.Source:
			return out[a].Use.Source < out[b].Use.Source
		case out[a].Use.Host != out[b].Use.Host:
			return out[a].Use.Host < out[b].Use.Host
		}
		return out[a].Use.From.Before(out[b].Use.From)
	})
	return out, nil
}

func (l *Ledger) UseOf(workspaceID, id string) (UseView, error) {
	if _, built := l.tick(); !built || !validID(workspaceID) || !validID(id) {
		return UseView{}, ErrInvalid
	}
	held, unlock := l.enter(workspaceID)
	defer unlock()
	if held == nil || held.uses[id] == nil {
		return UseView{}, ErrNotFound
	}
	return *held.uses[id], nil
}

func (l *Ledger) ActiveFor(workspaceID, source string, consumer Consumer) (UseView, bool) {
	if _, built := l.tick(); !built || !validID(workspaceID) {
		return UseView{}, false
	}
	held, unlock := l.enter(workspaceID)
	defer unlock()
	if held == nil {
		return UseView{}, false
	}
	if found := held.active(source, consumer); found != nil {
		return *found, true
	}
	return UseView{}, false
}

func (l *Ledger) InUse(workspaceID, source, host string, from, to time.Time) (bool, error) {
	if _, built := l.tick(); !built || !validID(workspaceID) || !validID(source) || !validID(host) || !instant(from) || !to.IsZero() && !to.After(from) {
		return false, ErrInvalid
	}
	held, unlock := l.enter(workspaceID)
	defer unlock()
	if held == nil {
		return false, nil
	}
	return held.overlapping(source, host, from, to), nil
}

func (l *Ledger) Mark(workspaceID string) int {
	if _, built := l.tick(); !built || !validID(workspaceID) {
		return -1
	}
	held, unlock := l.enter(workspaceID)
	defer unlock()
	if held == nil {
		return 0
	}
	return 2*len(held.order) - held.live
}

func (l *Ledger) Workspaces() []string {
	if _, built := l.tick(); !built {
		return nil
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	out := make([]string, 0, len(l.books))
	for workspace := range l.books {
		out = append(out, workspace)
	}
	sort.Strings(out)
	return out
}

func (l *Ledger) Failed() bool { return l != nil && l.failed.Load() }

func (b *book) holding() int { return b.live }

package reconcile

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
)

var (
	ErrRunNotCounted   = fmt.Errorf("%w: run_not_counted", ErrRejected)
	ErrCountedConflict = fmt.Errorf("%w: counted_conflict", ErrRejected)
	ErrInputSuperseded = ErrRevisionNewer
	ErrSumOutside      = fmt.Errorf("%w: sum_outside_profile", ErrRejected)
	ErrSyncRows        = fmt.Errorf("%w: sync_rows_exceeded", ErrLimit)
	ErrCurrencyAbsent  = fmt.Errorf("%w: internal_currency_absent", ErrRejected)
	ErrNoCounted       = errors.New("no counted-run source is configured")
)

const (
	CountedConflictReason = "counted_conflict"
	internalPart          = "internal"
)

type CountedScope struct {
	Provider string
	Account  string
	Period   string
	Currency string
}

type CountedRow struct {
	Run    string
	Key    string
	Amount string
}

type CountedRows struct {
	Runs []string
	Rows []CountedRow
}

type Counted interface {
	Rows(workspaceID string, scope CountedScope, limit int) (CountedRows, error)
	Recheck(workspaceID string, scope CountedScope, runs []string) error
}

type countedBox struct {
	counted Counted
	limit   int
}

type CountedLink struct {
	Runs   []string `json:"runs,omitempty"`
	Rows   int      `json:"rows,omitempty"`
	Digest string   `json:"digest,omitempty"`
}

func (l *CountedLink) print() string {
	return join("counted", strings.Join(l.Runs, ","), strconv.Itoa(l.Rows), l.Digest)
}

func (r *Registry) UseCounted(counted Counted, syncRows int) error {
	if r == nil || !r.built || counted == nil || syncRows < 1 {
		return ErrInvalid
	}
	if !r.counting.CompareAndSwap(nil, &countedBox{counted: counted, limit: syncRows}) {
		return ErrConflict
	}
	return nil
}

func (r *Registry) scopeOf(workspaceID, id string) (CountedScope, *run, error) {
	ws := r.locked(workspaceID)
	if ws == nil {
		return CountedScope{}, nil, ErrNotFound
	}
	defer ws.mu.Unlock()
	held := ws.runs[id]
	if held == nil {
		return CountedScope{}, nil, ws.missing(id)
	}
	if held.link == nil {
		return CountedScope{}, held, ErrRejected
	}
	r.pmu.RLock()
	defer r.pmu.RUnlock()
	if held.version < 1 || held.version > len(r.versions) {
		return CountedScope{}, held, ErrScopeUndetermined
	}
	if profile := r.versions[held.version-1].profile; profile.ScopeRule != SameIssuerAccountPeriodCurrency || !profile.accepts(held.spec.Basis) {
		return CountedScope{}, held, ErrScopeUndetermined
	}
	return CountedScope{Provider: held.spec.Issuer, Account: held.spec.Account, Period: held.link.Period, Currency: held.spec.Currency}, held, nil
}

func (r *Registry) ComputeInternal(workspaceID, id string) (State, error) {
	if _, err := r.tick(); err != nil {
		return "", err
	}
	if !validID(workspaceID) || !validID(id) {
		return "", ErrInvalid
	}
	box := r.counting.Load()
	if box == nil {
		return "", ErrNoCounted
	}
	scope, _, err := r.scopeOf(workspaceID, id)
	if err != nil {
		return "", err
	}
	got, err := box.counted.Rows(workspaceID, scope, box.limit)
	if err != nil {
		return "", err
	}
	if len(got.Rows) > box.limit {
		return "", ErrSyncRows
	}
	runs := append([]string(nil), got.Runs...)
	slices.Sort(runs)
	if len(runs) == 0 {
		return "", ErrRunNotCounted
	}
	for index := 1; index < len(runs); index++ {
		if runs[index] == runs[index-1] {
			return "", ErrRunNotCounted
		}
	}
	if len(got.Rows) == 0 {
		return "", ErrCurrencyAbsent
	}
	rows := append([]CountedRow(nil), got.Rows...)
	slices.SortFunc(rows, func(a, b CountedRow) int {
		if a.Run != b.Run {
			return strings.Compare(a.Run, b.Run)
		}
		return strings.Compare(a.Key, b.Key)
	})
	total := zero()
	h := sha256.New()
	for _, row := range rows {
		if !slices.Contains(runs, row.Run) {
			return "", ErrRunNotCounted
		}
		amount, parsed := parse(r.profile, row.Amount)
		if !parsed {
			return "", ErrSumOutside
		}
		total.add(amount, 1)
		h.Write([]byte(join(row.Run, row.Key, amount.text())))
	}
	if _, parsed := parse(r.profile, total.text()); !parsed {
		return "", ErrSumOutside
	}
	link := &CountedLink{Runs: runs, Rows: len(rows), Digest: hex.EncodeToString(h.Sum(nil))}
	return r.post(workspaceID, id, Part{ID: internalPart, Amount: total.text(), Currency: scope.Currency, Kind: Billed, Source: "counted:" + link.Digest[:32]}, link)
}

func (r *Registry) RunCounted(workspaceID, id string) (*CountedLink, error) {
	if _, err := r.tick(); err != nil {
		return nil, err
	}
	if !validID(workspaceID) || !validID(id) {
		return nil, ErrInvalid
	}
	ws := r.locked(workspaceID)
	if ws == nil {
		return nil, ErrNotFound
	}
	defer ws.mu.Unlock()
	held := ws.runs[id]
	if held == nil {
		return nil, ws.missing(id)
	}
	if held.counted == nil {
		return nil, nil
	}
	return &CountedLink{Runs: append([]string(nil), held.counted.Runs...), Rows: held.counted.Rows, Digest: held.counted.Digest}, nil
}

func (r *Registry) countedStanding(workspaceID, id string) string {
	ws := r.locked(workspaceID)
	if ws == nil {
		return ""
	}
	held := ws.runs[id]
	var runs []string
	var scope CountedScope
	if held != nil && held.counted != nil && held.link != nil {
		runs = append(runs, held.counted.Runs...)
		scope = CountedScope{Provider: held.spec.Issuer, Account: held.spec.Account, Period: held.link.Period, Currency: held.spec.Currency}
	}
	ws.mu.Unlock()
	if runs == nil {
		return ""
	}
	box := r.counting.Load()
	if box == nil {
		return InputsUnavailable
	}
	err := box.counted.Recheck(workspaceID, scope, runs)
	switch {
	case err == nil:
		return ""
	case errors.Is(err, ErrInputsUnavailable):
		return InputsUnavailable
	case errors.Is(err, ErrCountedConflict):
		return CountedConflictReason
	}
	return InputSuperseded
}

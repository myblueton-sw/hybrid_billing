package intake

import (
	"crypto/sha256"
	"encoding/hex"
	"sort"

	"github.com/myblueton-sw/hybrid_billing/packages/primitives/decimal"
)

const (
	FoldCycle       = "cycle"
	FoldFork        = "fork"
	FoldUnknown     = "unknown_predecessor"
	FoldMixedKinds  = "mixed_kinds"
	FoldConflicting = "conflicting_duplicate"
	maxFoldRows     = 100000
)

type EventRow struct {
	EventID    string
	Supersedes string
	Reason     string
	Kind       string
	Amount     string
	Currency   string
	Digest     string
}

type FoldRefusal struct {
	Reason string
	Event  string
}

func (f FoldRefusal) Error() string { return ErrRejected.Error() + ": " + f.Reason + " at " + f.Event }

func (f FoldRefusal) Unwrap() error { return ErrRejected }

type EventChain struct {
	Root    string
	Current string
	Length  int
}

type EventVersion struct {
	Subject Subject
	Kind    string
	Records []Record
	Chains  []EventChain
	Digest  string
}

func (r *Registry) validEvent(row EventRow) bool {
	if !validID(row.EventID) || row.Supersedes != "" && !validID(row.Supersedes) || (row.Supersedes == "") != (row.Reason == "") || !validID(row.Kind) {
		return false
	}
	if !validCurrency(row.Currency) || !validDigest(row.Digest) {
		return false
	}
	_, err := decimal.Parse(r.profile, row.Amount)
	return err == nil
}

func canonicalAmount(r *Registry, text string) string {
	value, err := decimal.Parse(r.profile, text)
	if err != nil {
		return text
	}
	return value.String()
}

func (r *Registry) FoldEvents(at Subject, rows []EventRow) (EventVersion, error) {
	if _, ok := r.now(); !ok || !at.valid() || len(rows) == 0 || len(rows) > maxFoldRows {
		return EventVersion{}, ErrInvalid
	}
	byID := make(map[string]EventRow, len(rows))
	for _, row := range rows {
		if !r.validEvent(row) {
			return EventVersion{}, ErrInvalid
		}
		if held, twice := byID[row.EventID]; twice && held != row {
			return EventVersion{}, FoldRefusal{Reason: FoldConflicting, Event: row.EventID}
		}
		byID[row.EventID] = row
	}
	ids := make([]string, 0, len(byID))
	for id := range byID {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	kind := byID[ids[0]].Kind
	next := map[string]string{}
	for _, id := range ids {
		row := byID[id]
		if row.Kind != kind {
			return EventVersion{}, FoldRefusal{Reason: FoldMixedKinds, Event: id}
		}
		if row.Supersedes == "" {
			continue
		}
		if _, known := byID[row.Supersedes]; !known {
			return EventVersion{}, FoldRefusal{Reason: FoldUnknown, Event: id}
		}
		if taken, forked := next[row.Supersedes]; forked {
			return EventVersion{}, FoldRefusal{Reason: FoldFork, Event: max(taken, id)}
		}
		next[row.Supersedes] = id
	}
	version := EventVersion{Subject: at, Kind: kind}
	reached := map[string]bool{}
	for _, id := range ids {
		if byID[id].Supersedes != "" {
			continue
		}
		current, length := id, 1
		reached[id] = true
		for successor, ok := next[current]; ok; successor, ok = next[current] {
			current = successor
			reached[current] = true
			length++
		}
		row := byID[current]
		version.Chains = append(version.Chains, EventChain{Root: id, Current: current, Length: length})
		version.Records = append(version.Records, Record{Key: id, Digest: row.Digest, Amount: canonicalAmount(r, row.Amount), Currency: row.Currency, Locator: "event:" + current})
	}
	for _, id := range ids {
		if !reached[id] {
			return EventVersion{}, FoldRefusal{Reason: FoldCycle, Event: id}
		}
	}
	h := sha256.New()
	for _, record := range version.Records {
		for _, field := range []string{record.Key, record.Amount, record.Currency, record.Digest, record.Locator} {
			put(h, field)
		}
	}
	version.Digest = hex.EncodeToString(h.Sum(nil))
	return version, nil
}

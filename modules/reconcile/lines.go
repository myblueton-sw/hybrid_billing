package reconcile

import (
	"errors"
	"fmt"
	"sort"
	"time"
)

var (
	ErrLineMismatch    = fmt.Errorf("%w: line_mismatch", ErrRejected)
	ErrLineUnsupported = fmt.Errorf("%w: line_check_unsupported", ErrRejected)
	ErrLineMissing     = fmt.Errorf("%w: line_record_missing", ErrRejected)
)

const (
	LinesUnchecked = "lines_unchecked"
	LineSuperseded = "line_evidence_superseded"
)

type DocumentLineRecord struct {
	Amount    string
	Currency  string
	Digest    string
	Artifact  string
	Extracted bool
}

type LineCheck struct {
	Line      string    `json:"line,omitempty"`
	Item      string    `json:"item,omitempty"`
	Amount    string    `json:"amount,omitempty"`
	Currency  string    `json:"currency,omitempty"`
	Digest    string    `json:"digest,omitempty"`
	Artifact  string    `json:"artifact,omitempty"`
	Extracted bool      `json:"extracted,omitempty"`
	At        time.Time `json:"at,omitempty"`
}

func (c *LineCheck) valid() bool {
	return validID(c.Line) && validID(c.Item) && validCurrency(c.Currency) && validID(c.Digest) && validID(c.Artifact) && !c.At.IsZero()
}

func (held *run) unchecked() int {
	count := 0
	for _, made := range held.lines {
		if made.check == nil {
			count++
		}
	}
	return count
}

func (held *run) reconciled() bool {
	return held.link != nil && held.state == Closed && held.verdict == Explained && held.residual != nil && held.residual.sign() == 0 && held.unchecked() == 0
}

func (r *Registry) CheckLine(workspaceID, id, lineID string) (LineCheck, error) {
	at, err := r.tick()
	if err != nil {
		return LineCheck{}, err
	}
	if !validID(workspaceID) || !validID(id) || !validID(lineID) {
		return LineCheck{}, ErrInvalid
	}
	source := r.source()
	if source == nil {
		return LineCheck{}, ErrNoDocuments
	}
	ws := r.locked(workspaceID)
	if ws == nil {
		return LineCheck{}, ErrNotFound
	}
	held := ws.runs[id]
	var made *line
	if held != nil {
		made = held.lines[lineID]
	}
	switch {
	case held == nil:
		defer ws.mu.Unlock()
		return LineCheck{}, ws.missing(id)
	case made == nil:
		ws.mu.Unlock()
		return LineCheck{}, ErrNotFound
	case made.check != nil:
		done := *made.check
		ws.mu.Unlock()
		return done, nil
	case held.state == Voided || held.link == nil || ws.superseded(held):
		ws.mu.Unlock()
		return LineCheck{}, ErrRejected
	case made.stated.ItemType != DocumentLine:
		ws.mu.Unlock()
		return LineCheck{}, ErrLineUnsupported
	}
	ref := DocumentRef{Issuer: held.spec.Issuer, Account: held.spec.Account, Document: held.spec.Document, Period: held.link.Period, Revision: held.spec.Revision, Currency: held.spec.Currency}
	artifact, stated, amount := held.link.Artifact, made.stated, made.amount.copy()
	ws.mu.Unlock()
	found, err := source.Line(workspaceID, ref, stated.Item)
	if err != nil {
		return LineCheck{}, err
	}
	if found.Artifact != artifact {
		return LineCheck{}, ErrInputSuperseded
	}
	evidence, parsed := parse(r.profile, found.Amount)
	if !parsed || found.Currency != stated.Currency || evidence.text() != amount.text() {
		return LineCheck{}, ErrLineMismatch
	}
	check := &LineCheck{Line: lineID, Item: stated.Item, Amount: evidence.text(), Currency: found.Currency, Digest: found.Digest, Artifact: found.Artifact, Extracted: found.Extracted, At: at}
	return r.recordCheck(workspaceID, id, check)
}

func (r *Registry) recordCheck(workspaceID, id string, check *LineCheck) (LineCheck, error) {
	if !check.valid() {
		return LineCheck{}, ErrInvalid
	}
	ws := r.locked(workspaceID)
	if ws == nil {
		return LineCheck{}, ErrNotFound
	}
	defer ws.mu.Unlock()
	held := ws.runs[id]
	if held == nil {
		return LineCheck{}, ws.missing(id)
	}
	if held.lines[check.Line] == nil {
		return LineCheck{}, ErrNotFound
	}
	made := held.lines[check.Line]
	if made.check != nil {
		if made.check.Digest == check.Digest && made.check.Artifact == check.Artifact && made.check.Item == check.Item {
			return *made.check, nil
		}
		return LineCheck{}, ErrConflict
	}
	if held.state == Voided || held.link == nil || made.stated.ItemType != DocumentLine || made.stated.Item != check.Item || made.stated.Currency != check.Currency || made.amount.text() != check.Amount {
		return LineCheck{}, ErrConflict
	}
	made.check = check
	if err := r.note(Op{Kind: OpCheckLine, At: check.At, Workspace: workspaceID, ID: id, Checked: check}); err != nil {
		return LineCheck{}, err
	}
	return *check, nil
}

func (r *Registry) LineChecks(workspaceID, id string) ([]LineCheck, []string, error) {
	if _, err := r.tick(); err != nil {
		return nil, nil, err
	}
	if !validID(workspaceID) || !validID(id) {
		return nil, nil, ErrInvalid
	}
	ws := r.locked(workspaceID)
	if ws == nil {
		return nil, nil, ErrNotFound
	}
	defer ws.mu.Unlock()
	held := ws.runs[id]
	if held == nil {
		return nil, nil, ws.missing(id)
	}
	var checks []LineCheck
	var unchecked []string
	for name, made := range held.lines {
		if made.check == nil {
			unchecked = append(unchecked, name)
		} else {
			checks = append(checks, *made.check)
		}
	}
	sort.Strings(unchecked)
	sort.Slice(checks, func(i, j int) bool { return checks[i].Line < checks[j].Line })
	return checks, unchecked, nil
}

func (r *Registry) lineStanding(workspaceID, id string) string {
	ws := r.locked(workspaceID)
	if ws == nil {
		return ""
	}
	held := ws.runs[id]
	if held == nil || held.link == nil || held.state != Closed {
		ws.mu.Unlock()
		return ""
	}
	if held.unchecked() > 0 {
		ws.mu.Unlock()
		return LinesUnchecked
	}
	ref := DocumentRef{Issuer: held.spec.Issuer, Account: held.spec.Account, Document: held.spec.Document, Period: held.link.Period, Revision: held.spec.Revision, Currency: held.spec.Currency}
	var checks []LineCheck
	for _, made := range held.lines {
		checks = append(checks, *made.check)
	}
	ws.mu.Unlock()
	source := r.source()
	if source == nil {
		return InputsUnavailable
	}
	sort.Slice(checks, func(i, j int) bool { return checks[i].Line < checks[j].Line })
	unavailable := false
	for _, check := range checks {
		found, err := source.Line(workspaceID, ref, check.Item)
		switch {
		case errors.Is(err, ErrInputsUnavailable):
			unavailable = true
		case err != nil || found.Digest != check.Digest || found.Artifact != check.Artifact || found.Currency != check.Currency:
			return LineSuperseded
		default:
			if amount, parsed := parse(r.profile, found.Amount); !parsed || amount.text() != check.Amount {
				return LineSuperseded
			}
		}
	}
	if unavailable {
		return InputsUnavailable
	}
	return ""
}

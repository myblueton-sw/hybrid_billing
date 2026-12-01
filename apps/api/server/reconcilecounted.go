package server

import (
	"github.com/myblueton-sw/hybrid_billing/modules/normalize"
	"github.com/myblueton-sw/hybrid_billing/modules/reconcile"
)

type reconcileCounted struct {
	p *normalizedCharges
}

func (c reconcileCounted) effective(workspace string, scope reconcile.CountedScope) (string, error) {
	view, err := c.p.normal.Effective(workspace, normalize.CountKey{Provider: scope.Provider, Scope: scope.Account, Period: scope.Period, Target: c.p.target.ID})
	if err != nil {
		return "", reconcile.ErrInputsUnavailable
	}
	switch view.Standing {
	case normalize.Counted:
		if !view.Usable {
			return "", reconcile.ErrInputsUnavailable
		}
		return view.Run, nil
	case normalize.CountedConflict:
		return "", reconcile.ErrCountedConflict
	case normalize.InputSuperseded:
		return "", reconcile.ErrInputSuperseded
	case normalize.StandingUnavailable, normalize.StandingNotCountable, normalize.StandingInputsUnreadable:
		return "", reconcile.ErrInputsUnavailable
	}
	return "", reconcile.ErrRunNotCounted
}

func (c reconcileCounted) billedField() string {
	for _, field := range c.p.target.Fields {
		if field.Kind == normalize.Cost && field.Cost == normalize.Billed {
			return field.Name
		}
	}
	return ""
}

func (c reconcileCounted) Rows(workspace string, scope reconcile.CountedScope, limit int) (reconcile.CountedRows, error) {
	billed, currency := c.billedField(), c.p.target.CostCurrency
	if billed == "" || currency == "" {
		return reconcile.CountedRows{}, reconcile.ErrScopeUndetermined
	}
	id, err := c.effective(workspace, scope)
	if err != nil {
		return reconcile.CountedRows{}, err
	}
	run, err := c.p.normal.Run(workspace, id)
	if err != nil {
		return reconcile.CountedRows{}, reconcile.ErrInputsUnavailable
	}
	if run.Spec.Rows > limit {
		return reconcile.CountedRows{}, reconcile.ErrSyncRows
	}
	out := reconcile.CountedRows{Runs: []string{id}}
	for after := 0; after < run.Spec.Rows; {
		page, err := c.p.normal.Rows(workspace, id, after, c.p.limits.Page)
		if err != nil || len(page.Rows) == 0 {
			return reconcile.CountedRows{}, reconcile.ErrInputsUnavailable
		}
		matched, err := matchedRows(id, page.Rows, billed, currency, scope.Currency)
		if err != nil {
			return reconcile.CountedRows{}, err
		}
		out.Rows = append(out.Rows, matched...)
		after += len(page.Rows)
	}
	if again, err := c.effective(workspace, scope); err != nil || again != id {
		return reconcile.CountedRows{}, reconcile.ErrInputSuperseded
	}
	if len(out.Rows) == 0 {
		return reconcile.CountedRows{}, reconcile.ErrCurrencyAbsent
	}
	return out, nil
}

func matchedRows(id string, rows []normalize.OutRow, billed, currency, want string) ([]reconcile.CountedRow, error) {
	var out []reconcile.CountedRow
	for _, row := range rows {
		held, amount := row.Cells[currency], row.Cells[billed]
		if held.State != normalize.Value || held.Text != want {
			continue
		}
		if amount.State != normalize.Value {
			return nil, reconcile.ErrRunNotCounted
		}
		out = append(out, reconcile.CountedRow{Run: id, Key: string(row.Key.Kind) + "/" + row.Key.Document + "/" + row.Key.Key, Amount: amount.Text})
	}
	return out, nil
}

func (c reconcileCounted) Recheck(workspace string, scope reconcile.CountedScope, runs []string) error {
	id, err := c.effective(workspace, scope)
	if err != nil {
		return err
	}
	if len(runs) != 1 || runs[0] != id {
		return reconcile.ErrInputSuperseded
	}
	return nil
}

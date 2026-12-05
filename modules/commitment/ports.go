package commitment

import (
	"errors"
	"sort"
)

const (
	RightAuthor  = "author_commitments"
	RightApprove = "approve_commitment_changes"
	RightOperate = "operate_commitments"
)

var ErrUnavailable = errors.New("a port could not answer and nothing was changed")

type Rights interface {
	Holds(workspace, actor, right string) (bool, error)
}

type Accounts interface {
	Customer(workspace, account, day string) (string, bool, error)
}

type Completeness interface {
	Effective(workspace, countKey string) (CompletenessAnswer, error)
}

type Reconciliation interface {
	Ready(workspace, provider, payer, month, currency string) (ReconcileAnswer, error)
}

type Usage interface {
	Rows(workspace, provider, payer, month string, limit int) (UsageAnswer, error)
}

type Ports struct {
	Rights         Rights
	Accounts       Accounts
	Completeness   Completeness
	Reconciliation Reconciliation
	Usage          Usage
}

type CompletenessAnswer struct {
	Found    bool
	Counted  bool
	Usable   bool
	Run      string
	Manifest string
}

type ReconcileRun struct {
	ID      string
	Verdict string
}

type PurchaseLine struct {
	Category string
	Amount   string
	Currency string
}

type ReconcileAnswer struct {
	Ready         bool
	Runs          []ReconcileRun
	PurchaseLines []PurchaseLine
}

type UsageRow struct {
	Key        string
	ListCost   string
	Commitment string
}

type UsageAnswer struct {
	CountKey  string
	Run       string
	Manifest  string
	Rows      []UsageRow
	Truncated bool
}

type UsageRows struct {
	CountKey     string
	Run          string
	Manifest     string
	Rows         []UsageRow
	NotProvided  []string
	Unreferenced []string
}

func (r *Registry) holds(ports Ports, workspace, actor, right string) error {
	if ports.Rights == nil {
		return ErrUnavailable
	}
	held, err := ports.Rights.Holds(workspace, actor, right)
	if err != nil {
		return ErrUnavailable
	}
	if !held {
		return Refusal{Reason: ReasonRightMissing}
	}
	return nil
}

func completenessForm(answer CompletenessAnswer) (CompletenessAnswer, bool) {
	if !answer.Found {
		return CompletenessAnswer{}, !answer.Counted && !answer.Usable && answer.Run == "" && answer.Manifest == ""
	}
	return answer, validID(answer.Run) && validID(answer.Manifest)
}

func (r *Registry) askCompleteness(ports Ports, workspace, countKey string) (CompletenessAnswer, error) {
	if ports.Completeness == nil || !validID(workspace) || !validID(countKey) {
		return CompletenessAnswer{}, ErrUnavailable
	}
	answer, err := ports.Completeness.Effective(workspace, countKey)
	if err != nil {
		return CompletenessAnswer{}, ErrUnavailable
	}
	formed, ok := completenessForm(answer)
	if !ok {
		return CompletenessAnswer{}, ErrUnavailable
	}
	return formed, nil
}

func (r *Registry) askReconciliation(ports Ports, workspace, provider, payer, month, currency string) (ReconcileAnswer, error) {
	if ports.Reconciliation == nil || !validID(workspace) || !validID(provider) || !validID(payer) || !validMonth(month) || !validCurrency(currency) {
		return ReconcileAnswer{}, ErrUnavailable
	}
	answer, err := ports.Reconciliation.Ready(workspace, provider, payer, month, currency)
	if err != nil {
		return ReconcileAnswer{}, ErrUnavailable
	}
	formed, ok := r.reconcileForm(answer)
	if !ok {
		return ReconcileAnswer{}, ErrUnavailable
	}
	return formed, nil
}

func (r *Registry) askUsage(ports Ports, workspace, provider, payer, month string) (UsageRows, error) {
	if ports.Usage == nil || !validID(workspace) || !validID(provider) || !validID(payer) || !validMonth(month) {
		return UsageRows{}, ErrUnavailable
	}
	answer, err := ports.Usage.Rows(workspace, provider, payer, month, r.limits.UsageRows)
	if err != nil {
		return UsageRows{}, ErrUnavailable
	}
	return r.usageForm(answer)
}

func (r *Registry) reconcileForm(answer ReconcileAnswer) (ReconcileAnswer, bool) {
	out := ReconcileAnswer{Ready: answer.Ready, Runs: []ReconcileRun{}, PurchaseLines: []PurchaseLine{}}
	seen := map[string]bool{}
	for _, run := range answer.Runs {
		if !validID(run.ID) || !validID(run.Verdict) || seen[run.ID] {
			return ReconcileAnswer{}, false
		}
		seen[run.ID] = true
		out.Runs = append(out.Runs, run)
	}
	sort.Slice(out.Runs, func(a, b int) bool { return out.Runs[a].ID < out.Runs[b].ID })
	for _, line := range answer.PurchaseLines {
		_, amount, ok := r.amount(line.Amount)
		if !ok || !validID(line.Category) || !validCurrency(line.Currency) {
			return ReconcileAnswer{}, false
		}
		line.Amount = amount
		out.PurchaseLines = append(out.PurchaseLines, line)
	}
	return out, !answer.Ready || len(out.Runs) > 0
}

func (r *Registry) usageForm(answer UsageAnswer) (UsageRows, error) {
	if answer.Truncated || len(answer.Rows) > r.limits.UsageRows {
		return UsageRows{}, ErrLimit
	}
	if !validID(answer.CountKey) || !validID(answer.Run) || !validID(answer.Manifest) {
		return UsageRows{}, ErrUnavailable
	}
	out := UsageRows{CountKey: answer.CountKey, Run: answer.Run, Manifest: answer.Manifest, Rows: []UsageRow{}, NotProvided: []string{}, Unreferenced: []string{}}
	seen := map[string]bool{}
	for _, row := range answer.Rows {
		if !validID(row.Key) || seen[row.Key] || (row.Commitment != "" && !validID(row.Commitment)) {
			return UsageRows{}, ErrUnavailable
		}
		seen[row.Key] = true
		if row.ListCost == "" {
			out.NotProvided = append(out.NotProvided, row.Key)
		} else {
			_, cost, ok := r.amount(row.ListCost)
			if !ok {
				return UsageRows{}, ErrUnavailable
			}
			row.ListCost = cost
		}
		if row.Commitment == "" {
			out.Unreferenced = append(out.Unreferenced, row.Key)
		}
		out.Rows = append(out.Rows, row)
	}
	sort.Slice(out.Rows, func(a, b int) bool { return out.Rows[a].Key < out.Rows[b].Key })
	sort.Strings(out.NotProvided)
	sort.Strings(out.Unreferenced)
	return out, nil
}

package server

import (
	"time"

	"github.com/myblueton-sw/hybrid_billing/modules/gate"
	"github.com/myblueton-sw/hybrid_billing/modules/receivables"
	"github.com/myblueton-sw/hybrid_billing/modules/termsauthority"
)

var settlementOverdueBuckets = []string{receivables.Bucket1to30, receivables.Bucket31to60, receivables.Bucket61to90, receivables.Bucket91Plus}

type settlementBucket struct {
	Count       int    `json:"count"`
	Amount      string `json:"amount"`
	StaleCount  int    `json:"stale_count"`
	StaleAmount string `json:"stale_amount"`
}

type settlementDueCurrency struct {
	Currency string                      `json:"currency"`
	NotDue   settlementBucket            `json:"not_due"`
	DueToday settlementBucket            `json:"due_today"`
	Overdue  settlementBucket            `json:"overdue"`
	Unknown  settlementBucket            `json:"unknown"`
	Replaced settlementBucket            `json:"replaced"`
	Buckets  map[string]settlementBucket `json:"overdue_buckets"`
	Count    int                         `json:"count"`
	Total    string                      `json:"total"`
}

type settlementDues struct {
	State      string                  `json:"state"`
	Reason     string                  `json:"reason,omitzero"`
	Evaluated  time.Time               `json:"evaluated_at,omitzero"`
	Currencies []settlementDueCurrency `json:"currencies"`
}

func settlementBucketOf(b receivables.Bucket) settlementBucket {
	return settlementBucket{Count: b.Count, Amount: b.Amount, StaleCount: b.StaleCount, StaleAmount: b.StaleAmount}
}

func settlementOverdue(buckets map[string]receivables.Bucket) (settlementBucket, error) {
	amount, stale := billRunZero(), billRunZero()
	out := settlementBucket{}
	for _, name := range settlementOverdueBuckets {
		b := buckets[name]
		value, err := parseBillRunAmount(b.Amount)
		if err != nil {
			return settlementBucket{}, err
		}
		staleValue, err := parseBillRunAmount(b.StaleAmount)
		if err != nil {
			return settlementBucket{}, err
		}
		amount, stale = amount.plus(value, 1), stale.plus(staleValue, 1)
		out.Count += b.Count
		out.StaleCount += b.StaleCount
	}
	out.Amount, out.StaleAmount = amount.String(), stale.String()
	return out, nil
}

func settlementDuesOf(aging receivables.Aging) (settlementDues, error) {
	out := settlementDues{State: settlementStateOK, Evaluated: aging.Evaluated.UTC(), Currencies: []settlementDueCurrency{}}
	for _, view := range aging.Currencies {
		overdue, err := settlementOverdue(view.Buckets)
		if err != nil {
			return settlementDues{}, err
		}
		row := settlementDueCurrency{Currency: view.Currency, NotDue: settlementBucketOf(view.Buckets[receivables.BucketNotDue]), DueToday: settlementBucketOf(view.Buckets[receivables.BucketDueToday]),
			Overdue: overdue, Unknown: settlementBucketOf(view.Buckets[receivables.BucketUnknown]), Replaced: settlementBucketOf(view.Buckets[receivables.BucketReplaced]),
			Buckets: map[string]settlementBucket{}, Count: view.Count, Total: view.Total}
		for _, name := range settlementOverdueBuckets {
			row.Buckets[name] = settlementBucketOf(view.Buckets[name])
		}
		out.Currencies = append(out.Currencies, row)
	}
	return out, nil
}

func settlementDuesUnavailable(reason string) *settlementDues {
	return &settlementDues{State: settlementStateUnavailable, Reason: reason, Currencies: []settlementDueCurrency{}}
}

func (s *Server) settlementDues(v settlementViewer) *settlementDues {
	allowed, unavailable := s.settlementAllowed(v, settlementCheck{action: gate.ViewCost, kind: termsauthority.ResourceKind, fields: []string{termsauthority.EvidenceField}})
	if !allowed && !unavailable {
		return nil
	}
	if unavailable {
		return settlementDuesUnavailable(settlementAuthority)
	}
	if s.financialIssuance == nil || s.financialIssuance.terms == nil {
		return settlementDuesUnavailable(settlementNotWired)
	}
	aging, err := s.financialIssuance.terms.Aging(v.workspace, receivables.Filter{})
	if err != nil {
		return settlementDuesUnavailable(settlementDependency)
	}
	out, err := settlementDuesOf(aging)
	if err != nil {
		return settlementDuesUnavailable(settlementDependency)
	}
	return &out
}

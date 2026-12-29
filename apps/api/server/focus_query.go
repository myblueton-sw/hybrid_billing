package server

import (
	"fmt"
	"slices"
)

type focusSum struct {
	Sum      string         `json:"sum"`
	Matched  int            `json:"matched"`
	Known    int            `json:"known"`
	Coverage string         `json:"coverage"`
	Missing  map[string]int `json:"missing"`
}
type focusGroup struct {
	focusSum
	Key []string `json:"key"`
}
type focusQueryBucket struct {
	focusSum
	Start string `json:"start"`
}
type focusPartition struct {
	focusSum
	Unit     string             `json:"unit"`
	Kind     string             `json:"kind"`
	Additive bool               `json:"additive"`
	Groups   []focusGroup       `json:"groups"`
	Buckets  []focusQueryBucket `json:"buckets"`
}
type focusQueryResult struct {
	Trend      []focusQueryBucket `json:"trend,omitempty"`
	Measure    string             `json:"measure"`
	Matched    int                `json:"matched"`
	Partitions []focusPartition   `json:"partitions"`
}

func completeSum(value string, n int) focusSum {
	return focusSum{value, n, n, "complete", map[string]int{}}
}
func billedQuery(kind, currency string, total focusSum, groups []focusGroup, buckets []focusQueryBucket) focusQueryResult {
	result := focusQueryResult{Measure: "BilledCost", Matched: total.Matched, Partitions: []focusPartition{}}
	if total.Matched > 0 {
		result.Partitions = append(result.Partitions, focusPartition{total, currency, kind, true, groups, buckets})
	}
	return result
}
func monthQuery(src monthSource) focusQueryResult {
	total := completeSum(src.Amount, src.Rows)
	return billedQuery("supplier", src.Currency, total, []focusGroup{{total, []string{src.Provider}}}, []focusQueryBucket{{total, src.Period}})
}

type assignedSum struct {
	cents int64
	count int
}

func (a *assignedSum) add(cents int64) {
	a.cents += cents
	a.count++
}
func (a assignedSum) sum() focusSum {
	sign := ""
	if a.cents < 0 {
		sign = "-"
		a.cents = -a.cents
	}
	return completeSum(fmt.Sprintf("%s%d.%02d", sign, a.cents/100, a.cents%100), a.count)
}

type assignedQuery struct {
	months    []assignedSum
	providers map[string]assignedSum
}

func (q assignedQuery) add(index int, provider string, cents int64) {
	q.months[index].add(cents)
	if index == len(q.months)-1 {
		s := q.providers[provider]
		s.add(cents)
		q.providers[provider] = s
	}
}
func (q assignedQuery) project(v *portfolioView) error {
	groups := []focusGroup{}
	keys := []string{}
	for k := range q.providers {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	for _, k := range keys {
		groups = append(groups, focusGroup{q.providers[k].sum(), []string{k}})
	}
	selected := q.months[len(q.months)-1]
	cost := v.Summary.Cost
	if v.Detail != nil {
		cost = v.Detail.Cost
	}
	if selected.cents != cost || selected.count != v.AccountCount {
		return errSimulation
	}
	for j, b := range q.months {
		v.Analysis.History[j].Cost = b.cents
	}
	result := billedQuery("allocated", "USD", selected.sum(), groups, []focusQueryBucket{{selected.sum(), v.Month}})
	for j, b := range q.months {
		if b.count > 0 {
			result.Trend = append(result.Trend, focusQueryBucket{b.sum(), v.Analysis.History[j].Month})
		}
	}
	v.Focus = &result
	return nil
}

package erpconnect

import (
	"context"
	"errors"
	"math/big"
	"regexp"
	"sort"
	"time"
)

var ErrCheck = errors.New("ERP connection or mapping check failed")

type Scope struct {
	Workspace, Entity, Connection, Provider, Currency string
	Company, Customer, Product, Tax                   int64
}
type Report struct {
	Scope Scope
	State string
}
type Adapter interface {
	Check(context.Context, Scope) error
}
type Registry map[string]Adapter

var identifier = regexp.MustCompile("^[a-zA-Z0-9_.-]{1,128}$")
var currency = regexp.MustCompile("^[A-Z]{3}$")

func (r Registry) Providers() []string {
	names := make([]string, 0, len(r))
	for k := range r {
		names = append(names, k)
	}
	sort.Strings(names)
	return names
}
func (r Registry) Connect(ctx context.Context, s Scope) (Report, error) {
	a := r[s.Provider]
	if a == nil || !identifier.MatchString(s.Workspace) || !identifier.MatchString(s.Entity) || !identifier.MatchString(s.Connection) || !currency.MatchString(s.Currency) || s.Company <= 0 || s.Customer <= 0 || s.Product <= 0 || s.Tax <= 0 {
		return Report{}, ErrCheck
	}
	if ctx.Err() != nil || a.Check(ctx, s) != nil || ctx.Err() != nil {
		return Report{}, ErrCheck
	}
	return Report{s, "mapping_checked"}, nil
}

type InvoiceLine struct{ Net, Tax, Gross string }
type Invoice struct {
	Key, Date, Net, Tax, Gross string
	Lines                      []InvoiceLine `json:",omitempty"`
}

func validLines(v Invoice) bool {
	if v.Lines == nil {
		return true
	}
	if len(v.Lines) == 0 || len(v.Lines) > 100 {
		return false
	}
	sumNet, sumTax := new(big.Rat), new(big.Rat)
	for _, l := range v.Lines {
		if !amount.MatchString(l.Net) || !amount.MatchString(l.Tax) || !amount.MatchString(l.Gross) {
			return false
		}
		n, _ := new(big.Rat).SetString(l.Net)
		t, _ := new(big.Rat).SetString(l.Tax)
		g, _ := new(big.Rat).SetString(l.Gross)
		if n.Sign() <= 0 || new(big.Rat).Add(n, t).Cmp(g) != 0 {
			return false
		}
		sumNet.Add(sumNet, n)
		sumTax.Add(sumTax, t)
	}
	n, _ := new(big.Rat).SetString(v.Net)
	t, _ := new(big.Rat).SetString(v.Tax)
	return sumNet.Cmp(n) == 0 && sumTax.Cmp(t) == 0
}

type Result struct {
	Key           string
	ID            int64
	State, Number string
}
type Submission struct {
	Scope   Scope
	Invoice Invoice
}
type InvoiceAdapter interface {
	Adapter
	exchange(context.Context, Scope, string, Invoice) (Result, error)
}

var ErrUnknown = errors.New("reconcile by submission key before any further write")
var amount = regexp.MustCompile("^(0|[1-9][0-9]{0,10})([.][0-9]{1,4})?$")

func (r Registry) Exchange(ctx context.Context, sub Submission, operation string) (Result, error) {
	s, v := sub.Scope, sub.Invoice
	a, ok := r[s.Provider].(InvoiceAdapter)
	_, err := time.Parse("2006-01-02", v.Date)
	if !ok || err != nil || operation != "submit" && operation != "status" || !identifier.MatchString(v.Key) || len(v.Key) > 96 || !amount.MatchString(v.Net) || !amount.MatchString(v.Tax) || !amount.MatchString(v.Gross) || !validLines(v) {
		return Result{}, ErrCheck
	}
	net, _ := new(big.Rat).SetString(v.Net)
	tax, _ := new(big.Rat).SetString(v.Tax)
	gross, _ := new(big.Rat).SetString(v.Gross)
	if net.Sign() <= 0 || net.Add(net, tax).Cmp(gross) != 0 {
		return Result{}, ErrCheck
	}
	if _, err := r.Connect(ctx, s); err != nil {
		return Result{}, err
	}
	result, err := a.exchange(ctx, s, operation, v)
	if err != nil || result.Key != v.Key || result.ID <= 0 || !(result.State == "draft" && result.Number == "" || result.State == "posted" && result.Number != "" && result.Number != "/") {
		return Result{}, ErrUnknown
	}
	return result, nil
}

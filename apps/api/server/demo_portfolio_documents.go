package server

import (
	"fmt"
	"maps"
	"reflect"
	"slices"
	"time"

	"github.com/myblueton-sw/hybrid_billing/modules/issuance"
)

const portalCustomer = "C0001"

type ledgerCorrection struct {
	Delta                           int64
	Reason, RequestedBy, ApprovedBy string
	Requested                       time.Time
	Replacement                     *issuance.Snapshot
}

type ledgerInvoice struct {
	Month, Customer, Contract, Account, Service, Number, Original, Digest, Reason string
	Base, Total, Delta                                                            int64
	Pending                                                                       bool
}

func (l *sampleLedger) numberStart(h int) int64 {
	n := 100000 + h*20000
	if l.export.Origin != "" {
		n += 200000
		if l.state.Practice && h == len(portfolioPeriods)-1 {
			n += 100000
		}
	}
	if l.state.Tenant == SampleWorkspace+"/"+ledgerNames[1] {
		n += 100000
	}
	return int64(n)
}

func lineDraft(b sampleBill, line postedLine, period, tenant string) issuance.Draft {
	d := sampleBill{Customer: b.Customer, Charge: line.Charge, Lines: []postedLine{line}}.draft(period, tenant)
	d.ID += "-" + line.Account
	d.Contract = line.Contract
	return d
}

func replacementDraft(doc issuance.Snapshot, total int64) issuance.Draft {
	d := doc.Draft
	d.ID += "-r1"
	d.Total = sampleAmount(total)
	d.Lines = slices.Clone(d.Lines)
	d.Lines[0].Amount = d.Total
	return d
}

func (l *sampleLedger) splitMonth(f *frozenMonth, h int, now time.Time, build bool) error {
	if build {
		f.Documents = maps.Clone(f.Documents)
		if f.Documents == nil {
			f.Documents = map[string]issuance.Snapshot{}
		}
		f.Split = true
	}
	if f.Final != nil && f.Final.Before(f.At) || f.Published != nil && (f.Final == nil || f.Published.Before(*f.Final) || l.state.Tenant != SampleWorkspace+"/"+ledgerNames[0]) {
		return errSimulation
	}
	count, changes := 0, 0
	skipped := 0
	seen := map[string]bool{}
	var base, net, delta int64
	for _, b := range f.Bills {
		base += b.Charge
		for _, line := range b.Lines {
			count++
			if count > 9999 {
				return errSimulation
			}
			n := l.numberStart(h) + int64(count)
			d := lineDraft(b, line, portfolioPeriods[h], l.name())
			doc, ok := f.Documents[line.Account]
			at := now.UTC()
			rule, automatic := f.Automatic[line.Contract]
			if !f.Split && !automatic && !ok {
				skipped++
				continue
			}
			if !build || automatic {
				if !ok || doc.IssuedAt.Before(f.At) || f.Final != nil && f.Final.Before(doc.IssuedAt) {
					return errSimulation
				}
				at = doc.IssuedAt
			}
			var job, reviewer string
			if automatic {
				if f.Locked == nil || at.Before(*f.Locked) || !rule.eligible(line.Contract, portfolioPeriods[h], at) {
					return errSimulation
				}
				job = recurringKey(portfolioPeriods[h], line.Account)
				reviewer = rule.Reviewer
				seen[line.Contract] = true
			}
			expected, e := issueSampleAs(d, n, at, job, reviewer)
			if e != nil {
				return fmt.Errorf("issue split: %w", e)
			}
			if build && !automatic {
				f.Documents[line.Account] = expected
			} else if !reflect.DeepEqual(doc, expected) {
				return errSimulation
			}
			net += line.Charge
			c, ok := f.Changes[line.Account]
			if !ok {
				continue
			}
			changes++
			if f.Final == nil || c.Requested.Before(*f.Final) || !validLedgerCorrection(c, line.Charge) || l.name() != ledgerNames[0] {
				return errSimulation
			}
			if c.Replacement != nil {
				r := c.Replacement
				if r.IssuedAt.Before(c.Requested) || c.ApprovedBy != replayReviewUser {
					return errSimulation
				}
				check, e := issueSample(replacementDraft(doc, line.Charge+c.Delta), n+10000, r.IssuedAt)
				if e != nil || !reflect.DeepEqual(*r, check) {
					return errSimulation
				}
				net += c.Delta
				delta += c.Delta
			} else if c.ApprovedBy != "" {
				return errSimulation
			}
		}
	}
	if len(seen) != len(f.Automatic) || len(f.Documents) != count-skipped || len(f.Changes) != changes || f.Split && net != base+delta || !f.Split && skipped == 0 {
		return errSimulation
	}
	return nil
}

func (l *sampleLedger) name() string {
	if l.state.Tenant == SampleWorkspace+"/"+ledgerNames[1] {
		return ledgerNames[1]
	}
	return ledgerNames[0]
}

func validLedgerCorrection(c ledgerCorrection, amount int64) bool {
	return c.RequestedBy == SampleAdmin && c.Delta != 0 && c.Delta >= -1e10 && c.Delta <= 1e10 && amount > -c.Delta && amount < 1e14 && slices.Contains([]string{"rate", "quantity", "discount"}, c.Reason)
}

func (f frozenMonth) invoice(month string, b sampleBill, line postedLine) ledgerInvoice {
	d := f.Documents[line.Account]
	v := ledgerInvoice{Month: month, Customer: b.Customer, Contract: line.Contract, Account: line.Account, Service: line.Service, Original: d.Number, Digest: d.Digest, Number: d.Number, Base: line.Charge, Total: line.Charge}
	if c, ok := f.Changes[line.Account]; ok {
		v.Delta = c.Delta
		v.Reason = c.Reason
		v.Pending = c.Replacement == nil
		if !v.Pending {
			v.Number = c.Replacement.Number
			v.Total += c.Delta
		}
	}
	return v
}

func (l *sampleLedger) correct(cmd ledgerCommand, actor string, now time.Time) error {
	f := l.state.Months[cmd.Month]
	if cmd.Version != l.version() || !f.Split || f.Final == nil || now.Before(*f.Final) || l.name() != ledgerNames[0] {
		return errSimulationConflict
	}
	doc, ok := f.Documents[cmd.Account]
	if !ok || doc.Digest != cmd.Digest || doc.Number != cmd.Number || doc.Draft.Customer != cmd.Customer {
		return errSimulationConflict
	}
	pos := 0
	for _, b := range f.Bills {
		for _, line := range b.Lines {
			pos++
			if line.Account != cmd.Account {
				continue
			}
			c, exists := f.Changes[cmd.Account]
			switch {
			case actor == SampleAdmin && cmd.Action == "correct" && !exists:
				c = ledgerCorrection{RequestedBy: actor, Requested: now.UTC(), Delta: cmd.Delta, Reason: cmd.Topic}
				if !validLedgerCorrection(c, line.Charge) {
					return errSimulation
				}
			case actor == replayReviewUser && cmd.Action == "approve" && exists && c.Replacement == nil && actor != c.RequestedBy && !now.Before(c.Requested) && validLedgerCorrection(c, line.Charge):
				if !l.validInput() {
					return errSimulationConflict
				}
				n := l.numberStart(slices.Index(portfolioPeriods, cmd.Month)) + int64(pos) + 10000
				replacement, e := issueSample(replacementDraft(doc, line.Charge+c.Delta), n, now.UTC())
				if e != nil {
					return e
				}
				c.Replacement = &replacement
				c.ApprovedBy = actor
			default:
				return errSimulationConflict
			}
			f.Changes = maps.Clone(f.Changes)
			if f.Changes == nil {
				f.Changes = map[string]ledgerCorrection{}
			}
			f.Changes[cmd.Account] = c
			next := l.state
			next.Months = maps.Clone(next.Months)
			next.Months[cmd.Month] = f
			if c.Replacement != nil {
				next.Cases = slices.Clone(next.Cases)
				for i, x := range next.Cases {
					if x.Document == doc.Digest && x.Customer == b.Customer && x.Kind == "dispute" && (x.Reply == "" || x.Reply == "correction_review") {
						next.Cases[i].Reply = "reissued"
						next.Cases[i].Reissued = c.Replacement.Number
					}
				}
			}
			return l.commit(next)
		}
	}
	return errSimulation
}

func (f frozenMonth) document(customer, number string) (issuance.Snapshot, bool) {
	if !f.Split {
		d, ok := f.Documents[customer]
		return d, ok && (number == "" || number == d.Number)
	}
	for account, d := range f.Documents {
		if d.Draft.Customer != customer {
			continue
		}
		if d.Number == number {
			return d, true
		}
		if r := f.Changes[account].Replacement; r != nil && r.Number == number {
			return *r, true
		}
	}
	return issuance.Snapshot{}, false
}

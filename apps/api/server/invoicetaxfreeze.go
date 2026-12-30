package server

import (
	"cmp"
	"encoding/json"
	"math/big"
	"slices"
	"time"

	"github.com/myblueton-sw/hybrid_billing/modules/approvals"
	"github.com/myblueton-sw/hybrid_billing/modules/commands"
	"github.com/myblueton-sw/hybrid_billing/modules/identity"
	"github.com/myblueton-sw/hybrid_billing/modules/invoicetax"
)

const taxLocalAuthority = "synthetic-local-v1"

type taxResolver func(workspace, request string) (uint64, taxBundle, error)

type taxOperation struct {
	Action, Request, ChargeDigest, Expected string
	Revision                                uint64
}

type taxSnapshot struct {
	Authority, Request, ChargeDigest, Stage, ChargeAmount string
	Revision                                              uint64
	Decision                                              approvals.DecisionView
	Preview                                               taxPreview
	Rounding                                              []taxRound
}

type taxRound struct {
	ID                        string
	Floor, Remainder, Divisor int64
	Award                     bool
}

type taxReceipt struct {
	Status, Digest string
	Snapshot       taxSnapshot
}

func taxRounding(doc invoicetax.Document, rate int64) []taxRound {
	var trace []taxRound
	for _, line := range doc.Lines {
		if line.Split == nil || line.Treatment != invoicetax.Taxable {
			continue
		}
		num, den, posted := rate, int64(1000000), line.Split.Tax
		if line.Basis == invoicetax.Inclusive {
			num, den, posted = den, den+rate, line.Split.Net
		}
		var q, r big.Int
		q.Mul(big.NewInt(line.QuoteMinor), big.NewInt(num))
		q.QuoRem(&q, big.NewInt(den), &r)
		trace = append(trace, taxRound{line.ID, q.Int64(), r.Int64(), den, posted > q.Int64()})
	}
	return trace
}

func (f *taxFreeze) current(op taxOperation) (taxSnapshot, error) {
	s := f.server
	ws := s.answer.Workspace()
	subject, err := s.currentFinancialChargeLocked(ws, op.Request, op.ChargeDigest, s.answer.User())
	if err != nil || subject.Stage != approvals.StageCharge {
		return taxSnapshot{}, errTaxEvidence
	}
	return f.snapshotFacts(ws, op, subject, func(b taxBundle) (taxPreview, error) { return s.invoiceTaxLocked(s.answer, b) })
}
func (f *taxFreeze) snapshotFacts(ws string, op taxOperation, subject approvals.Subject, previewOf func(taxBundle) (taxPreview, error)) (taxSnapshot, error) {
	s := f.server
	v, b, err := s.financialChargeRecord(ws, op.Request)
	if err != nil || len(v.Decisions) != 1 || v.Decisions[0].Decision.Verdict != approvals.VerdictApprove {
		return taxSnapshot{}, errTaxEvidence
	}
	revision, bundle, err := f.resolve(ws, op.Request)
	if err != nil || revision == 0 || revision != op.Revision || !validRequestID(b.Candidate) || !validPlanHash(b.CandidateDigest) || bundle.Scope.Customer == "" || bundle.Scope.Candidate != b.Candidate || bundle.Scope.Digest != b.CandidateDigest ||
		bundle.Scope.Workspace != ws || bundle.Scope.Currency != subject.Currency || !validRequestID(bundle.Jurisdiction) {
		return taxSnapshot{}, errTaxEvidence
	}
	for _, l := range bundle.Lines {
		if l.Jurisdiction != bundle.Jurisdiction {
			return taxSnapshot{}, errTaxEvidence
		}
	}
	preview, err := previewOf(bundle)
	if err != nil || preview.Evidence.Profile.Scale == nil {
		return taxSnapshot{}, errTaxEvidence
	}
	ev := &preview.Evidence
	slices.SortFunc(ev.Lines, func(a, b taxLineEvidence) int { return cmp.Compare(a.ID, b.ID) })
	slices.SortFunc(ev.Terms, func(a, b taxTerm) int {
		return cmp.Or(cmp.Compare(a.From, b.From), cmp.Compare(a.Until, b.Until), cmp.Compare(a.Basis, b.Basis))
	})
	slices.SortFunc(ev.Discounts, func(a, b invoicetax.Discount) int { return cmp.Compare(a.ID, b.ID) })
	if len(ev.Discounts) == 0 {
		ev.Discounts = nil
	}
	return taxSnapshot{Authority: taxLocalAuthority, Request: op.Request, ChargeDigest: op.ChargeDigest, Stage: subject.Stage, ChargeAmount: subject.Amount, Revision: revision, Decision: v.Decisions[0], Preview: preview, Rounding: taxRounding(preview.Calculation, ev.Profile.RatePPM)}, nil
}

func (f *taxFreeze) execute(caller identity.Verifier, op taxOperation) (taxReceipt, error) {
	s := f.server
	s.domain.Lock()
	defer s.domain.Unlock()
	return f.executeLocked(caller, op)
}

func (f *taxFreeze) executeLocked(caller identity.Verifier, op taxOperation) (taxReceipt, error) {
	s := f.server
	if f != s.taxBook || f.stopped || s.held() || s.cfg.Seed != SeedSample || s.checkpoint != nil && s.checkpoint.failed.Load() ||
		!validRequestID(op.Request) || !validPlanHash(op.ChargeDigest) {
		return taxReceipt{}, errTaxEvidence
	}
	found, ok := s.sessions.get(caller)
	if !ok || found.workspace != f.workspace {
		return taxReceipt{}, errTaxEvidence
	}
	var answer identity.Answer
	if op.Action == "read" {
		a, _, err := s.identity.Boundary().Peek(caller, found.workspace)
		if err != nil || s.sessions.isDenied(caller) || s.stale(found) || found.handle == "" || found.owner != (sessionOwner{a.User(), a.Workspace(), a.Epoch()}) {
			return taxReceipt{}, errTaxEvidence
		}
		if fresh, _ := s.freshness(a, found); !fresh {
			return taxReceipt{}, errTaxEvidence
		}
		answer = a
	} else {
		a, code := s.access(found)
		if code != "" {
			return taxReceipt{}, errTaxEvidence
		}
		answer = a
	}
	if answer.Kind() != identity.Human || answer.Workspace() != f.workspace {
		return taxReceipt{}, errTaxEvidence
	}
	prevCaller, prevAnswer := s.caller, s.answer
	s.caller, s.answer = caller, answer
	defer func() { s.caller, s.answer = prevCaller, prevAnswer }()
	actor := answer.User()
	if op.Action != "read" && s.stepUpCheck(caller, actor, "financial_charge.approve", op.Request) != "" {
		return taxReceipt{}, errTaxEvidence
	}
	snap, err := f.current(op)
	if err != nil {
		return taxReceipt{}, errTaxEvidence
	}
	digest, err := normalizedDigest(snap)
	if err != nil {
		return taxReceipt{}, errTaxEvidence
	}
	entry := f.latest[op.Request]
	if op.Action == "prepare" {
		if op.Expected != "" || actor == snap.Decision.Actor || op.Revision < entry.Revision {
			return taxReceipt{}, errTaxEvidence
		}
		if op.Revision == entry.Revision {
			if entry.Digest != digest || entry.Preparer != actor {
				return taxReceipt{}, errTaxEvidence
			}
			return entry.receipt(false)
		}
		data, err := json.Marshal(snap)
		if err != nil {
			return taxReceipt{}, errTaxEvidence
		}
		entry = taxEntry{Workspace: f.workspace, Request: op.Request, Revision: op.Revision, Preparer: actor, Digest: digest, Data: data}
		if err := f.save(entry); err != nil {
			return taxReceipt{}, errTaxEvidence
		}
		return entry.receipt(false)
	}
	if op.Action == "inspect" && op.Expected == digest && entry.Digest == digest && entry.Revision == op.Revision && actor == snap.Decision.Actor && entry.ConfirmedBy == "" {
		return entry.receipt(false)
	}
	if op.Expected != digest || entry.Digest != digest || entry.Revision != op.Revision || snap.Preview.Calculation.Total == nil {
		return taxReceipt{}, errTaxEvidence
	}
	gross := correctionFormat(big.NewInt(snap.Preview.Calculation.Total.Gross), *snap.Preview.Evidence.Profile.Scale)
	if s.currentOwnedFinancialAuthorityCoverage(f.workspace, snap.Decision.Actor, chargePolicyStage, snap.Preview.Evidence.Scope.Currency, gross) != nil {
		return taxReceipt{}, errTaxEvidence
	}
	switch op.Action {
	case "confirm":
		call := commands.Call{Answer: answer, Client: ConsoleClient, Target: op.Request}
		if actor != snap.Decision.Actor || actor == entry.Preparer || s.financialChargeBoundary("financial_charge.approve", &call) != "" {
			return taxReceipt{}, errTaxEvidence
		}
		if entry.ConfirmedBy == "" {
			entry.ConfirmedBy = actor
			entry.ConfirmedAt = s.clock().UTC().Format(time.RFC3339Nano)
			if err := f.save(entry); err != nil {
				return taxReceipt{}, errTaxEvidence
			}
		}
	case "read":
	default:
		return taxReceipt{}, errTaxEvidence
	}
	if entry.ConfirmedBy != snap.Decision.Actor {
		return taxReceipt{}, errTaxEvidence
	}
	return entry.receipt(true)
}

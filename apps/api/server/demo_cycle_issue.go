package server

import (
	"github.com/myblueton-sw/hybrid_billing/apps/api/demoload"
	"github.com/myblueton-sw/hybrid_billing/modules/issuance"
	"github.com/myblueton-sw/hybrid_billing/modules/protected"
	"github.com/myblueton-sw/hybrid_billing/modules/receivables"
	"strings"
	"time"
)

type cycleResolver struct{ agreement string }

func (cycleResolver) Resolve(ws, subject, field string, at time.Time) (protected.Resolution, error) {
	if ws != SampleWorkspace {
		return protected.Resolution{}, errSimulation
	}
	digest := cycleDigest([]string{ws, subject, field})
	return protected.Resolution{Change: "sample-" + digest[:12], Ref: protected.Ref{ID: "ref-" + digest[:12], Fingerprint: digest}, Effective: at.UTC()}, nil
}
func (resolver cycleResolver) Cover(ws, contract string, at time.Time) (receivables.Coverage, error) {
	if ws != SampleWorkspace || contract != resolver.agreement {
		return receivables.Coverage{}, errSimulation
	}
	return receivables.Coverage{Contract: contract, Binding: "demo-binding", Term: "net30", Revision: 1, NetDays: 30, Mode: receivables.ModeCalendar, Zone: "UTC", Date: at.UTC().Format(time.DateOnly), Due: at.UTC().AddDate(0, 0, 30).Format(time.DateOnly)}, nil
}
func cycleDraft(result cycleSummary) issuance.Draft {
	amount := func(n int) string { return strings.TrimSuffix(strings.TrimRight(demoload.Cents(n), "0"), ".") }
	d := issuance.Draft{ID: "focus-" + result.Period, Kind: "demo-inv", Customer: "mirae-market", Entity: "demo-cloud", Contract: "demo-contract", Currency: "USD", Scale: 2, Language: "en", Total: amount(result.Cost)}
	for _, v := range result.Lines {
		if v.Target != "" {
			d.Lines = append(d.Lines, issuance.Line{Text: result.Period + " " + v.Account + " " + v.Digest[:12], Amount: amount(v.Cost)})
		}
	}
	return d
}
func issueCycle(result cycleSummary, n int64, now time.Time) (issuance.Snapshot, error) {
	return issueSample(cycleDraft(result), n, now)
}
func issueSample(d issuance.Draft, n int64, now time.Time) (issuance.Snapshot, error) {
	return issueSampleAs(d, n, now, "", "")
}
func issueSampleAs(d issuance.Draft, n int64, now time.Time, job, reviewer string) (issuance.Snapshot, error) {
	var empty issuance.Snapshot
	r, err := issuance.NewRegistry(issuance.Config{Fields: cycleResolver{}, Terms: cycleResolver{agreement: d.Contract}, Details: unavailableIssuanceContent{}, Renderer: unavailableIssuanceContent{}, Zones: time.LoadLocation}, issuance.Limits{Workspaces: 1, Kinds: 2, Drafts: 4, Documents: 4, Numbers: 4, Attempts: 3, Downloads: 3, Lease: 10 * time.Minute}, func() time.Time { return now })
	if err != nil {
		return empty, err
	}
	actor := func(id string) issuance.Actor { return issuance.Actor{ID: "sample-" + id, Kind: issuance.KindHuman} }
	ws := SampleWorkspace

	region := "KR"
	if job != "" && d.Currency == "USD" {
		region = "US"
	}
	tax, zone, prefix := "none", "UTC", "DEMO-"
	if job != "" {
		if d.Currency == "USD" {
			prefix = "DEMO-"
		} else {
			tax, zone, prefix = "synthetic-tax", "Asia/Seoul", "ODOO-"
		}
	}
	if _, err = r.Define(ws, issuance.Kind{ID: d.Kind, Class: issuance.ClassSelf, Region: region, Tax: tax, Zone: zone, Languages: []string{"en"}}, actor("definer")); err != nil {
		return empty, err
	}
	if _, err = r.ApproveKind(ws, d.Kind, actor("reviewer")); err != nil {
		return empty, err
	}
	if _, err = r.ProposeSeries(ws, issuance.Series{ID: "demo-series", Kind: d.Kind, Prefix: prefix, Width: 6, First: n}, actor("definer")); err != nil {
		return empty, err
	}
	if _, err = r.ApproveSeries(ws, "demo-series", actor("reviewer")); err != nil {
		return empty, err
	}
	v, err := r.Submit(ws, d, actor("clerk"))
	if err != nil {
		return empty, err
	}
	if job != "" {
		approved, e := r.Approve(ws, d.ID, v.Digest, issuance.Actor{ID: reviewer, Kind: issuance.KindHuman})
		if e != nil {
			return empty, e
		}
		doc, e := r.IssueApprovedSystem(ws, d.ID, approved.Digest, issuance.Actor{ID: job, Kind: issuance.KindSystem})
		return doc.Snapshot, e
	}
	if _, err = r.Approve(ws, d.ID, v.Digest, actor("lead")); err != nil {
		return empty, err
	}
	doc, err := r.Issue(ws, d.ID, actor("issuer"))
	return doc.Snapshot, err
}

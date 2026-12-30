package server

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/myblueton-sw/hybrid_billing/modules/gate"
	"github.com/myblueton-sw/hybrid_billing/modules/identity"
	"github.com/myblueton-sw/hybrid_billing/modules/issuance"
)

func policyHTTPWorldFor(t *testing.T, currency string, beforeFinance ...func(world)) (world, actor, actor, string, string) {
	f := setupConfiguredWorld(t, SeedSample, map[string]gate.FieldClass{"state": gate.General}, func(cfg *Config) {
		if currency != "" {
			cfg.UnattendedInvoices = strings.HasPrefix(currency, "auto-")
			cfg.SampleInvoiceCurrency = strings.TrimPrefix(currency, "auto-")
			cfg.InvoiceEvidenceDir = filepath.Join(t.TempDir(), "private")
			cfg.InvoiceScheduler = true
			if currency != "USD" {
				cfg.InvoicePlanDir = filepath.Join(t.TempDir(), "plans")
				if checkData(cfg.InvoicePlanDir) != nil {
					t.Fatal("plan directory")
				}
			}
		}
	})
	if currency == "auto-USD" && (t.Name() == "TestInvoiceSettingsPacific" || t.Name() == "TestAutomaticOdoo") {
		f.advance(22*time.Hour + 11*time.Minute)
	}
	return startPolicyHTTPWorld(t, f.ready(), beforeFinance...)
}

func TestScheduledInvoiceGuards(t *testing.T) {
	if _, err := New(Config{Seed: SeedSample, InvoiceScheduler: true, Data: t.TempDir()}); err != ErrConfig {
		t.Fatal("unbound scheduler")
	}
	f := setup(t, SeedSample).ready()
	s := f.s
	s.domain.Lock()
	defer s.domain.Unlock()
	if !s.stepUp(scheduleIssueCommand) || !s.stepUp("invoice_tax.freeze") {
		t.Fatal("missing step-up")
	}
	probe := &Server{log: s.log}
	probe.clock = func() time.Time { probe.clock = s.clock; panic("interrupted") }
	if probe.executeScheduledInvoice(scheduledInvoice{}) != "reconcile" || !probe.held() {
		t.Fatal("missing hold")
	}
}

func TestScheduledCountries(t *testing.T) {
	for _, currency := range []string{"USD", "KRW", "AED", "SAR"} {
		t.Run(currency, func(t *testing.T) { runRegionalIssue(t, true, false, currency) })
	}
}

func exerciseInvoiceScheduler(t *testing.T, w issuedWorld, admin actor, fields map[string]string) {
	t.Helper()
	f := w.f
	s := f.s
	var planFile string
	var rawPlan []byte
	if dir := s.cfg.InvoicePlanDir; dir != "" {
		r, _ := selfRegion(s.sampleCurrency())
		loc, err := time.LoadLocation(r.Zone)
		f.must(err)
		when := s.clock().In(loc)
		rawPlan, err = json.Marshal(monthlyPlan{SampleWorkspace, w.contract, r.Currency, r.Zone, when.Day(), when.Hour(), when.Minute()})
		f.must(err)
		planFile = filepath.Join(dir, "plan-"+w.contract+".json")
		f.must(os.WriteFile(planFile, rawPlan, 0600))
	}
	schedule := func(after time.Duration) reply {
		body := issueFields(w.contract, w.draft, fields["document_digest"])
		body["issue_at"] = s.clock().Add(after).UTC().Format(time.RFC3339)
		if planFile != "" && after == time.Second {
			delete(body, "issue_at")
		}
		return f.runWith(admin, s.Revision(), scheduleIssueCommand, w.cycle, body)
	}

	if schedule(6*time.Minute).status < 400 || schedule(-time.Second).status < 400 {
		t.Fatal("invalid horizon")
	}
	result := schedule(time.Second)
	f.ok(t, "schedule", result, "scheduled", "")
	if schedule(time.Second).status < 400 {
		t.Fatal("duplicate job")
	}
	s.runScheduledInvoices()
	if _, err := s.financialIssuance.documents.DocumentOf(SampleWorkspace, w.draft); err == nil {
		t.Fatal("early")
	}
	func() {
		s.domain.Lock()
		defer s.domain.Unlock()
		v := s.invoiceQueue[[2]string{SampleWorkspace, w.draft}]
		v.due = s.clock()
		if planFile != "" {
			if _, _, e := s.monthlyTime(v, s.clock().Add(24*time.Hour)); e == nil {
				t.Fatal("crossed local midnight")
			}
			f.must(os.WriteFile(planFile, []byte("{}"), 0600))
			if s.executeScheduledInvoice(v) != "blocked" {
				t.Fatal("plan changed")
			}
			f.must(os.WriteFile(planFile, rawPlan, 0600))
		}
		bad := v
		bad.due = v.due.Add(-invoiceGrace - time.Second)
		if s.executeScheduledInvoice(bad) != "expired" {
			t.Fatal("late job")
		}
		bad = v
		bad.caller = identity.Verifier{}
		if s.executeScheduledInvoice(bad) != "denied" {
			t.Fatal("missing session")
		}
		bad = v
		bad.digest = ""
		if s.executeScheduledInvoice(bad) != "blocked" {
			t.Fatal("wrong digest")
		}
		path := filepath.Join(s.cfg.InvoiceEvidenceDir, "charge-"+s.financialIssuance.drafts[w.draft].Application.Source.Basis.FinalRequest+".json")
		raw, err := os.ReadFile(path)
		f.must(err)
		f.must(os.WriteFile(path, []byte("{}"), 0600))
		status := s.executeScheduledInvoice(v)
		f.must(os.WriteFile(path, raw, 0600))
		if status != "blocked" {
			t.Fatal("changed evidence", status)
		}
	}()
	f.advance(time.Second)
	deadline := time.Now().Add(4 * time.Second)
	for {
		s.domain.RLock()
		empty := len(s.invoiceQueue) == 0
		s.domain.RUnlock()
		if empty {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("no dispatch")
		}
		time.Sleep(20 * time.Millisecond)
	}
	v, err := s.financialIssuance.documents.DocumentOf(SampleWorkspace, w.draft)
	if err != nil || v.Snapshot.IssuerKind != issuance.KindSystem || v.Snapshot.Issuer != field(result, "job") {
		t.Fatal("scheduler", err)
	}
}

func scheduledBrowser(t *testing.T, w issuedWorld) {
	t.Helper()
	f := w.f
	s := f.s
	p := s.financialIssuance.drafts[w.draft]
	snap, err := s.financialIssuance.selfSnapshot(p)
	f.must(err)
	rawReceipt, err := os.ReadFile(filepath.Join(s.cfg.Data, snap.Issuer+".json"))
	f.must(err)
	var receipt scheduledReceipt
	f.must(json.Unmarshal(rawReceipt, &receipt))
	if receipt != (scheduledReceipt{snap.Number, w.draft, p.Digest, snap.Digest}) {
		t.Fatal("operator receipt")
	}
	if s.recordScheduledInvoice(scheduledInvoice{job: snap.Issuer, draft: w.draft, digest: p.Digest}) {
		t.Fatal("receipt overwritten")
	}
	b := p.Application.Source.Basis
	g := demoPortalGrant(s.clock())
	g.Customer = b.Customer
	g.Recipient = orgName(b.Customer)
	d := portalRelease{State: "issued", Release: "scheduled_snapshot", Workspace: g.Workspace, Customer: g.Customer, Draft: receipt.Draft, DraftDigest: receipt.DraftDigest, DownloadPermission: "document.download", DownloadFormat: "csv", DownloadRevision: receipt.SnapshotDigest, Invoice: portalInvoice{Lines: []portalLine{}, Issuer: orgName(b.Document.IssuerLegalEntityID), Number: receipt.Number, Currency: snap.Draft.Currency, Period: b.Period}}
	g.Documents = []portalRelease{d}
	for _, change := range []func(*portalRelease){
		func(x *portalRelease) { x.Customer = "other" },
		func(x *portalRelease) { x.DraftDigest = snap.Digest },
		func(x *portalRelease) { x.DownloadRevision = p.Digest },
		func(x *portalRelease) { x.Invoice.Currency = "XXX" },
		func(x *portalRelease) { x.Invoice.Period = "2026-09" },
	} {
		bad := d
		change(&bad)
		if _, ok := s.scheduledRelease(g, bad, s.clock()); ok {
			t.Fatal("wrong publication accepted")
		}
	}
	read := d
	read.DownloadPermission = ""
	if v, ok := s.scheduledRelease(g, read, s.clock()); !ok || portalDownloadKey(g, v, "") != "" {
		t.Fatal("read grant boundary")
	}
	published, ok := s.scheduledRelease(g, d, s.clock())
	if !ok || published.Invoice.Total != b.TaxGross && !sameAmount(published.Invoice.Total, b.TaxGross) || published.Invoice.Tax != b.Tax {
		t.Fatal("issued total mismatch")
	}

	s.cfg.PortalPublication = filepath.Join(t.TempDir(), "release.json")
	raw, err := json.Marshal([]portalGrant{g})
	f.must(err)
	f.must(os.WriteFile(s.cfg.PortalPublication, raw, 0600))
	selected, allowed := s.selectPortalGrant(readPortalGrants(s.cfg.PortalPublication), SampleWorkspace, SampleMember, 1, s.clock())
	if !allowed || len(selected.Documents) != 1 {
		t.Fatal("publication file readback")
	}
	if os.Getenv("HB_COUNTRY_QA_OUTPUT") == "" {
		return
	}
	runPortalBrowser(t, f, pw, countryInvoices{Issued: []portalInvoice{published.Invoice}}, "scheduled-portal-qa.mjs")
}

func (h *taxFixture) storeEvidence(t *testing.T) {
	t.Helper()
	raw, err := json.Marshal(invoiceEvidence{Request: h.op.Request, Revision: h.revision, Bundle: h.terms})
	h.w.must(err)
	h.w.must(os.WriteFile(filepath.Join(h.w.s.cfg.InvoiceEvidenceDir, "charge-"+h.op.Request+".json"), raw, 0600))
}

func TestScheduledInvoiceStop(t *testing.T) {
	s := &Server{stop: make(chan struct{}), clock: func() time.Time { return start }}
	s.startInvoiceScheduler()
	s.domain.Lock()
	s.invoiceQueue[[2]string{"ws", "draft"}] = scheduledInvoice{workspace: "ws", draft: "draft", due: start}
	close(s.stop)
	s.domain.Unlock()
	s.workers.Wait()
	if len(s.invoiceQueue) != 1 {
		t.Fatal("dispatched after shutdown")
	}
}

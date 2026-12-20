package server

import (
	"bytes"
	"encoding/json"
	"io"
	"math/big"
	"net/http"
	"os"
	"reflect"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/myblueton-sw/hybrid_billing/modules/identity"
)

type portalLine struct {
	Service, Amount string
}

type portalInvoice struct {
	Number, Issuer, Period, Issued, Currency, Tax, Total string
	Lines                                                []portalLine
}

type portalRelease struct {
	Workspace, Customer, State, Release string
	Invoice                             portalInvoice
}

type portalGrant struct {
	Workspace, User, MembershipVersion, Customer, Recipient, Permission string
	From, Until                                                         time.Time
	Documents                                                           []portalRelease
}

var portalAmount = regexp.MustCompile(`^-?(0|[1-9][0-9]{0,29})(\.[0-9]{1,18})?$`)

func portalText(v string) bool {
	return v != "" && len(v) <= 256 && strings.TrimSpace(v) == v && strings.IndexFunc(v, func(c rune) bool { return unicode.IsControl(c) || unicode.Is(unicode.Cf, c) }) < 0
}

func validPortalInvoice(v portalInvoice, now time.Time) bool {
	if !portalText(v.Number) || !portalText(v.Issuer) || !validCurrencyCode(v.Currency) || len(v.Lines) == 0 || len(v.Lines) > 1000 || !portalAmount.MatchString(v.Tax) || !portalAmount.MatchString(v.Total) {
		return false
	}
	if _, err := time.Parse("2006-01", v.Period); err != nil {
		return false
	}
	day, err := time.Parse(time.DateOnly, v.Issued)
	if err != nil || day.After(now.UTC()) {
		return false
	}
	sum, _ := new(big.Rat).SetString(v.Tax)
	total, _ := new(big.Rat).SetString(v.Total)
	for _, line := range v.Lines {
		if !portalText(line.Service) || !portalAmount.MatchString(line.Amount) {
			return false
		}
		amount, _ := new(big.Rat).SetString(line.Amount)
		sum.Add(sum, amount)
	}
	return total.Cmp(sum) == 0
}

func readPortalGrant(path, workspace, user string, version uint64, now time.Time) (portalGrant, bool) {
	var denied portalGrant
	if path == "@sample" {
		return selectPortalGrant([]portalGrant{demoPortalGrant(now)}, workspace, user, version, now)
	}
	if path == "" {
		return denied, false
	}
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() {
		return denied, false
	}
	file, err := os.Open(path)
	if err != nil {
		return denied, false
	}
	defer file.Close()
	opened, err := file.Stat()
	if err != nil || !os.SameFile(info, opened) {
		return denied, false
	}
	const limit = 2 << 20
	raw, err := io.ReadAll(io.LimitReader(file, limit+1))
	if err != nil || len(raw) > limit || !pricingJSONUnicode(string(raw)) {
		return denied, false
	}
	var grants []portalGrant
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	if !pricingJSONShape(decoder, reflect.TypeOf(grants), 0) || json.Unmarshal(raw, &grants) != nil || len(grants) > 1000 {
		return denied, false
	}
	return selectPortalGrant(grants, workspace, user, version, now)
}

func selectPortalGrant(grants []portalGrant, workspace, user string, version uint64, now time.Time) (portalGrant, bool) {
	var denied portalGrant
	var selected *portalGrant
	for i := range grants {
		g := &grants[i]
		if g.Workspace != workspace || g.User != user {
			continue
		}
		if selected != nil || g.MembershipVersion != strconv.FormatUint(version, 10) || g.Permission != "document.read" || !portalText(g.Customer) || !portalText(g.Recipient) || g.From.IsZero() || now.Before(g.From) || !now.Before(g.Until) || g.Documents == nil || len(g.Documents) > 100 {
			return denied, false
		}
		selected = g
	}
	if selected == nil {
		return denied, false
	}
	seen := map[string]bool{}
	for _, item := range selected.Documents {
		v := item.Invoice
		if item.Workspace != workspace || item.Customer != selected.Customer || item.State != "issued" || item.Release != "released" || seen[v.Number] || !validPortalInvoice(v, now) {
			return denied, false
		}
		seen[v.Number] = true
	}
	sort.SliceStable(selected.Documents, func(i, j int) bool {
		return selected.Documents[i].Invoice.Issued > selected.Documents[j].Invoice.Issued
	})
	return *selected, true
}

func (s *Server) portalInvoices(w http.ResponseWriter, r *http.Request) {
	request := r.Header.Get("X-Request-Id")
	s.domain.RLock()
	defer s.domain.RUnlock()
	_, a, ok := s.self(w, r)
	if !ok {
		return
	}
	deny := func() { fail(w, http.StatusNotFound, "not_found", request) }
	if a.Kind() != identity.Human || a.Role() != identity.Member || r.URL.RawQuery != "" || r.Method != http.MethodGet {
		deny()
		return
	}
	grant, ok := readPortalGrant(s.cfg.PortalPublication, a.Workspace(), a.User(), a.MembershipVersion(), s.clock())
	if !ok || !s.clock().Before(grant.Until) {
		deny()
		return
	}
	invoices := make([]portalInvoice, 0, len(grant.Documents))
	for _, doc := range grant.Documents {
		invoices = append(invoices, doc.Invoice)
	}
	writeJSON(w, http.StatusOK, request, map[string]any{"demo": s.demoSignIn(), "recipient": grant.Recipient, "invoices": invoices, "expires_in": int(grant.Until.Sub(s.clock()).Seconds())})
}

func demoPortalGrant(now time.Time) portalGrant {
	grant := portalGrant{Workspace: SampleWorkspace, User: SampleMember, MembershipVersion: "1", Customer: "demo-northwind", Recipient: "Northwind Studio", Permission: "document.read", From: now.Add(-time.Hour), Until: now.Add(time.Hour)}
	for _, v := range []portalInvoice{
		{Number: "DEMO-2025-10", Issuer: "Example Cloud Services", Period: "2025-10", Issued: "2025-11-03", Currency: "USD", Lines: []portalLine{{"Amazon EC2", "684.50"}, {"Amazon RDS", "246.75"}, {"Amazon S3", "68.75"}}, Tax: "100.00", Total: "1100.00"},
		{Number: "DEMO-2025-09", Issuer: "Example Cloud Services", Period: "2025-09", Issued: "2025-10-03", Currency: "USD", Lines: []portalLine{{"Amazon EC2", "605.50"}, {"Amazon RDS", "234.50"}, {"Amazon S3", "60.00"}}, Tax: "90.00", Total: "990.00"},
	} {
		grant.Documents = append(grant.Documents, portalRelease{Workspace: grant.Workspace, Customer: grant.Customer, State: "issued", Release: "released", Invoice: v})
	}
	return grant
}

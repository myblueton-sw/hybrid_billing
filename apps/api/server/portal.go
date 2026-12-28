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

type portalCaseOperator struct{ User, MembershipVersion string }
type portalRelease struct {
	sample                              *samplePortalRelease
	Draft                               string               `json:",omitempty"`
	DraftDigest                         string               `json:",omitempty"`
	DownloadPermission                  string               `json:",omitempty"`
	DownloadFormat                      string               `json:",omitempty"`
	DownloadRevision                    string               `json:",omitempty"`
	Replaces                            string               `json:",omitempty"`
	CasePermission                      string               `json:",omitempty"`
	CaseOperators                       []portalCaseOperator `json:",omitempty"`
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
	grants := readPortalGrants(path)
	return selectPortalGrant(grants, workspace, user, version, now)
}

func readPortalGrants(path string) []portalGrant {
	if path == "@sample" {
		return nil
	}
	if path == "" {
		return nil
	}
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() {
		return nil
	}
	file, err := os.Open(path)
	if err != nil {
		return nil
	}
	defer file.Close()
	opened, err := file.Stat()
	if err != nil || !os.SameFile(info, opened) {
		return nil
	}
	const limit = 2 << 20
	raw, err := io.ReadAll(io.LimitReader(file, limit+1))
	if err != nil || len(raw) > limit || !pricingJSONUnicode(string(raw)) {
		return nil
	}
	var grants []portalGrant
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	if !pricingJSONShape(decoder, reflect.TypeOf(grants), 0) || json.Unmarshal(raw, &grants) != nil || len(grants) > 1000 {
		return nil
	}
	return grants
}

func selectPortalGrant(grants []portalGrant, workspace, user string, version uint64, now time.Time) (portalGrant, bool) {
	return (*Server)(nil).selectPortalGrant(grants, workspace, user, version, now)
}

func (s *Server) selectPortalGrant(grants []portalGrant, workspace, user string, version uint64, now time.Time) (portalGrant, bool) {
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
	projected := *selected
	projected.Documents = s.releasedDocuments(projected, now)
	selected = &projected
	seen := map[string]bool{}
	for _, item := range selected.Documents {
		v := item.Invoice
		if item.Workspace != workspace || item.Customer != selected.Customer || item.State != "issued" || item.Release != "released" || seen[v.Number] || !validPortalInvoice(v, now) {
			return denied, false
		}
		seen[v.Number] = true
	}
	if _, ok := portalReplacements(*selected); !ok {
		return denied, false
	}
	sort.SliceStable(selected.Documents, func(i, j int) bool {
		return selected.Documents[i].Invoice.Issued > selected.Documents[j].Invoice.Issued
	})
	return *selected, true
}

func (s *Server) portalInvoices(w http.ResponseWriter, r *http.Request) {
	request := r.Header.Get("X-Request-Id")
	if s.trainingPortal() {
		s.simulation.mu.Lock()
		defer s.simulation.mu.Unlock()
	}
	s.domain.RLock()
	defer s.domain.RUnlock()
	active, a, ok := s.self(w, r)
	if !ok {
		return
	}
	deny := func() { fail(w, http.StatusNotFound, "not_found", request) }
	if a.Kind() != identity.Human || a.Role() != identity.Member || r.URL.RawQuery != "" || r.Method != http.MethodGet {
		deny()
		return
	}
	if s.cfg.PortalPublication == "@sample" {
		if !s.demoSignIn() || s.cfg.replay == nil || a.Workspace() != SampleWorkspace || a.MembershipVersion() != 1 || s.held() {
			deny()
			return
		}
		page, valid := s.replayPortal(a.User())
		if !valid {
			deny()
			return
		}
		writeJSON(w, http.StatusOK, request, page)
		return
	}
	grant, ok := s.invoiceGrant(active, a)
	if !ok || !s.clock().Before(grant.Until) {
		deny()
		return
	}
	documents := map[string]string{}
	allocations := map[string]portalAllocation{}
	replacements, _ := portalReplacements(grant)
	downloads := map[string]string{}
	invoices := make([]portalInvoice, 0, len(grant.Documents))
	for _, doc := range grant.Documents {
		invoices = append(invoices, doc.Invoice)
		if key := portalDownloadKey(grant, doc, replacements[doc.Invoice.Number]); key != "" && !s.held() {
			downloads[doc.Invoice.Number] = key
		}
		if doc.sample != nil {
			documents[doc.Invoice.Number] = doc.sample.token
			if doc.sample.allocation != nil {
				allocations[doc.Invoice.Number] = *doc.sample.allocation
			}
		} else if key := publishedCaseKey(grant, doc); key != "" && !s.held() {
			documents[doc.Invoice.Number] = key
		}
	}
	page := map[string]any{"csv_documents": downloads, "replacements": replacements, "case_documents": documents, "demo": s.demoSignIn(), "recipient": grant.Recipient, "invoices": invoices, "expires_in": int(grant.Until.Sub(s.clock()).Seconds())}
	if len(allocations) > 0 {
		page["allocations"] = allocations
	}
	writeJSON(w, http.StatusOK, request, page)
}

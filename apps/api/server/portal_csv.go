package server

import (
	"bytes"
	"encoding/csv"
	"encoding/json"
	"io"
	"net/http"
	"strings"

	"github.com/myblueton-sw/hybrid_billing/modules/identity"
)

func portalReplacements(g portalGrant) (map[string]string, bool) {
	index := map[string]portalInvoice{}
	next := map[string]string{}
	for _, d := range g.Documents {
		index[d.Invoice.Number] = d.Invoice
	}
	for _, d := range g.Documents {
		if d.Replaces == "" {
			continue
		}
		v := d.Invoice
		old, ok := index[d.Replaces]
		if !ok || next[d.Replaces] != "" || old.Period != v.Period || old.Currency != v.Currency || old.Issued > v.Issued {
			return nil, false
		}
		next[d.Replaces] = v.Number
	}
	for id := range next {
		for n := 0; id != ""; n++ {
			if n >= len(g.Documents) {
				return nil, false
			}
			id = next[id]
		}
	}
	return next, true
}

func portalDownloadKey(g portalGrant, d portalRelease, successor string) string {
	if d.DownloadPermission != "document.download" || d.DownloadFormat != "csv" || !validRequestID(d.DownloadRevision) {
		return ""
	}
	if d.sample != nil && d.sample.allocation != nil {
		d.DownloadRevision = cycleDigest([]any{d.DownloadRevision, d.sample.allocation})
	}
	key, _ := normalizedDigest([]any{"portal-csv-v1", g.Workspace, g.User, g.MembershipVersion, g.Customer, g.Recipient, g.From, g.Until, d.Invoice, d.DownloadRevision, d.DownloadFormat, d.Replaces, successor})
	return key
}

func portalCSVText(value string) string {
	if value != "" && strings.ContainsAny(value[:1], "=+-@") {
		return "'" + value
	}
	return value
}

func invoiceCSV(g portalGrant, d portalRelease, successor string) ([]byte, error) {
	v := d.Invoice
	var buf bytes.Buffer
	buf.WriteString("\ufeff")
	writer := csv.NewWriter(&buf)
	writer.UseCRLF = true
	rows := [][]string{{"Invoice", "Issuer", "Recipient", "Period", "Issued", "Currency", "Replaces", "Replaced by", "Type", "Service", "Amount"}}
	add := func(kind, service, amount string) {
		rows = append(rows, []string{portalCSVText(v.Number), portalCSVText(v.Issuer), portalCSVText(g.Recipient), v.Period, v.Issued, v.Currency, portalCSVText(d.Replaces), portalCSVText(successor), kind, portalCSVText(service), amount})
	}
	for _, line := range v.Lines {
		add("Line", line.Service, line.Amount)
	}
	add("Tax", "", v.Tax)
	add("Total", "", v.Total)
	if d.sample != nil && d.sample.allocation != nil {
		a := d.sample.allocation
		rows[0] = append(rows[0], "Contract", "Business service", "Provider", "Product", "Policy scope", "Method", "Metered usage", "Allocated usage", "Unit")
		for i := 1; i < len(rows); i++ {
			fields := make([]string, 9)
			if i == 1 {
				fields = []string{a.Contract, a.Service, a.Provider, a.Product, a.Scope, a.Method, a.Usage, a.Allocated, a.Unit}
			}
			for _, value := range fields {
				rows[i] = append(rows[i], portalCSVText(value))
			}
		}
	}
	if err := writer.WriteAll(rows); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func (s *Server) portalCSV(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	deny := func() { fail(w, http.StatusNotFound, "not_found", r.Header.Get("X-Request-Id")) }
	var key string
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 256))
	if r.Method != http.MethodPost || r.URL.RawQuery != "" || dec.Decode(&key) != nil || dec.Decode(new(any)) != io.EOF || !validPlanHash(key) {
		deny()
		return
	}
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
	if a.Kind() != identity.Human || a.Role() != identity.Member || s.held() {
		deny()
		return
	}
	g, ok := s.invoiceGrant(active, a)
	if !ok {
		deny()
		return
	}
	replacements, _ := portalReplacements(g)
	for _, d := range g.Documents {
		successor := replacements[d.Invoice.Number]
		if portalDownloadKey(g, d, successor) != key {
			continue
		}
		raw, err := invoiceCSV(g, d, successor)
		if err != nil || !s.clock().Before(g.Until) {
			deny()
			return
		}
		w.Header().Set("Content-Type", "text/csv; charset=utf-8")
		w.Header().Set("Content-Disposition", `attachment; filename="invoice.csv"`)
		w.Header().Set("X-Content-Type-Options", "nosniff")
		_, _ = w.Write(raw)
		return
	}
	deny()
}

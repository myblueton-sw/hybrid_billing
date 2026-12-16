package server

import (
	"crypto/sha256"
	"encoding/hex"
	"mime"
	"net/http"
	"slices"
	"strconv"
	"strings"

	"github.com/myblueton-sw/hybrid_billing/modules/commands"
	"github.com/myblueton-sw/hybrid_billing/modules/exports"
	"github.com/myblueton-sw/hybrid_billing/modules/gate"
	"github.com/myblueton-sw/hybrid_billing/modules/identity"
)

const (
	exportsPage          = 50
	exportsReadAfter     = "after"
	exportsReadPeriod    = "period"
	exportsReadCustomer  = "customer"
	exportsReadyOK       = "available"
	exportsReadyDenied   = "not_permitted"
	exportsReadyAbsent   = "unavailable"
	exportsNotConfirmed  = "not_confirmed"
	exportsCSVMedia      = "text/csv; charset=utf-8"
	exportsDownloadFault = "exports-download"
)

type exportFileRead struct {
	Name   string `json:"name"`
	Media  string `json:"media"`
	Bytes  int64  `json:"bytes"`
	SHA256 string `json:"sha256"`
}

type exportRowRead struct {
	Export         string           `json:"export"`
	Document       string           `json:"document"`
	DocumentDigest string           `json:"document_digest"`
	Customer       string           `json:"customer"`
	Contract       string           `json:"contract"`
	Period         string           `json:"period"`
	Currency       string           `json:"currency"`
	Scale          int              `json:"scale"`
	Net            string           `json:"net"`
	Tax            string           `json:"tax"`
	Total          string           `json:"total"`
	Rows           int              `json:"rows"`
	Kind           string           `json:"kind"`
	State          string           `json:"state"`
	GeneratedBy    string           `json:"generated_by"`
	GeneratedAt    string           `json:"generated_at"`
	ConfirmedBy    *string          `json:"confirmed_by"`
	ConfirmedAt    *string          `json:"confirmed_at"`
	DataDigest     string           `json:"data_digest"`
	Files          []exportFileRead `json:"files"`
	DocumentState  string           `json:"document_state"`
	Orphaned       bool             `json:"orphaned"`
}

type exportReadyRead struct {
	Document       string `json:"document"`
	DocumentDigest string `json:"document_digest"`
	Customer       string `json:"customer"`
	Contract       string `json:"contract"`
	Currency       string `json:"currency"`
	Total          string `json:"total"`
}

type exportListRead struct {
	Period     string            `json:"period"`
	Exports    []exportRowRead   `json:"exports"`
	Next       *string           `json:"next"`
	ReadyState string            `json:"ready_state"`
	Ready      []exportReadyRead `json:"ready"`
}

type exportLineRead struct {
	Row      string `json:"row"`
	Source   string `json:"source"`
	Product  string `json:"product"`
	TaxCode  string `json:"tax_code"`
	Quantity string `json:"quantity"`
	Net      string `json:"net"`
	Tax      string `json:"tax"`
}

type exportTaxRead struct {
	TaxCode string `json:"tax_code"`
	Net     string `json:"net"`
	Tax     string `json:"tax"`
}

type exportDetailRead struct {
	exportRowRead
	Lines           []exportLineRead `json:"lines"`
	TaxTotals       []exportTaxRead  `json:"tax_totals"`
	Format          map[string]any   `json:"format"`
	Generator       string           `json:"generator"`
	Schema          string           `json:"schema"`
	Profile         string           `json:"profile"`
	ProfileRevision string           `json:"profile_revision"`
	InputsDigest    string           `json:"inputs_digest"`
}

type exportAmounts struct{ net, tax, total string }

func (s *Server) exportRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/exports", s.readExports)
	mux.HandleFunc("GET /api/v1/exports/{id}", s.readExport)
	mux.HandleFunc("GET /api/v1/exports/{id}/files/{name}", s.downloadExport)
}

func exportFixed(text string, scale int) string {
	negative := strings.HasPrefix(text, "-")
	whole, fraction, _ := strings.Cut(strings.TrimPrefix(text, "-"), ".")
	out := whole
	if scale > 0 {
		out += "." + fraction + strings.Repeat("0", scale-len(fraction))
	}
	if negative {
		out = "-" + out
	}
	return out
}

func exportTotals(art exports.Artifact) (exportAmounts, bool) {
	nets, taxes := []string{}, []string{}
	for _, l := range art.Request.Spec.Lines {
		nets, taxes = append(nets, l.Net), append(taxes, l.Tax)
	}
	scale := art.Request.Spec.Scale
	net, ok1 := exportSum(nets)
	tax, ok2 := exportSum(taxes)
	if !ok1 || !ok2 {
		return exportAmounts{}, false
	}
	total, ok := exportSum([]string{net, tax})
	return exportAmounts{net: exportFixed(net, scale), tax: exportFixed(tax, scale), total: exportFixed(total, scale)}, ok
}

func exportMedia(f exports.File) string {
	if strings.HasSuffix(f.Name, ".csv") {
		return exportsCSVMedia
	}
	return f.Media
}

func (s *Server) exportRow(workspace string, art exports.Artifact, m *exportMeta) (exportRowRead, bool) {
	spec := art.Request.Spec
	totals, ok := exportTotals(art)
	state, err := s.exportDocumentState(workspace, m, spec.Period)
	if !ok || err != nil {
		return exportRowRead{}, false
	}
	row := exportRowRead{Export: art.Request.ID, Document: m.document, DocumentDigest: m.documentDigest, Customer: spec.Customer, Contract: m.contract, Period: spec.Period,
		Currency: spec.Currency, Scale: spec.Scale, Net: totals.net, Tax: totals.tax, Total: totals.total, Rows: len(spec.Lines), Kind: art.Request.Kind, State: exportStateOf(art),
		GeneratedBy: art.Volatile.Actor, GeneratedAt: art.Volatile.At.Format(exportsTimeFormat), DataDigest: art.Data, Files: []exportFileRead{},
		DocumentState: state}
	if art.Confirmed != nil {
		by, at := art.Confirmed.Actor, art.Confirmed.At.Format(exportsTimeFormat)
		row.ConfirmedBy, row.ConfirmedAt = &by, &at
	}
	row.Orphaned = art.Confirmed == nil && row.DocumentState != exportsDocIssued
	for _, f := range art.Files {
		row.Files = append(row.Files, exportFileRead{Name: f.Name, Media: exportMedia(f), Bytes: int64(len(f.Bytes)), SHA256: f.Digest})
	}
	return row, true
}

func (s *Server) exportsAdmit(w http.ResponseWriter, r *http.Request) (identity.Answer, session, bool) {
	request := r.Header.Get("X-Request-Id")
	found, ok := s.lookup(r)
	if !ok {
		failCode(w, commands.Unauthenticated, request)
		return identity.Answer{}, session{}, false
	}
	if !sameToken(r.Header.Get(csrfHeader), found.csrf) {
		fail(w, http.StatusForbidden, CodeCSRF, request)
		return identity.Answer{}, session{}, false
	}
	answer, code := s.access(found)
	if code != "" {
		failCode(w, code, request)
		return identity.Answer{}, session{}, false
	}
	if code := s.exportsAdmitted(answer); code != "" {
		failCode(w, code, request)
		return identity.Answer{}, session{}, false
	}
	return answer, found, true
}

func (s *Server) exportsAdmitted(answer identity.Answer) commands.Code {
	if answer.Kind() != identity.Human {
		return commands.PermissionDenied
	}
	return s.closingReadAllowed(gate.Answer(answer))
}

func exportsQuery(r *http.Request, allowed ...string) (map[string]string, bool) {
	out := map[string]string{}
	for name, values := range r.URL.Query() {
		if !slices.Contains(allowed, name) || len(values) != 1 || values[0] == "" {
			return nil, false
		}
		out[name] = values[0]
	}
	return out, true
}

func (s *Server) readExports(w http.ResponseWriter, r *http.Request) {
	request := r.Header.Get("X-Request-Id")
	s.domain.Lock()
	defer s.domain.Unlock()
	answer, found, ok := s.exportsAdmit(w, r)
	if !ok {
		return
	}
	query, ok := exportsQuery(r, exportsReadPeriod, exportsReadCustomer, exportsReadAfter)
	period := query[exportsReadPeriod]
	if !ok || !closingPeriodForm.MatchString(period) || query[exportsReadCustomer] != "" && !closingID(query[exportsReadCustomer]) {
		failCode(w, commands.InvalidRequest, request)
		return
	}
	if !s.exportsUsable() {
		failCode(w, commands.DependencyUnavailable, request)
		return
	}
	s.caller, s.answer = found.verifier, gate.Answer(answer)
	defer func() { s.caller, s.answer = identity.Verifier{}, gate.Answer{} }()
	ws, host := answer.Workspace(), s.exportFiles
	matched := []exports.Artifact{}
	ids := host.order[ws]
	for index := len(ids) - 1; index >= 0; index-- {
		art, err := host.registry.ArtifactOf(ws, ids[index])
		if err != nil {
			failCode(w, commands.DependencyUnavailable, request)
			return
		}
		spec := art.Request.Spec
		if spec.Period == period && (query[exportsReadCustomer] == "" || spec.Customer == query[exportsReadCustomer]) {
			matched = append(matched, art)
		}
	}
	start := 0
	if after := query[exportsReadAfter]; after != "" {
		start = slices.IndexFunc(matched, func(art exports.Artifact) bool { return art.Request.ID == after }) + 1
		if start == 0 {
			failCode(w, commands.InvalidRequest, request)
			return
		}
	}
	page := matched[start:]
	body := exportListRead{Period: period, Exports: []exportRowRead{}, Ready: []exportReadyRead{}}
	if len(page) > exportsPage {
		page = page[:exportsPage]
		next := page[exportsPage-1].Request.ID
		body.Next = &next
	}
	for _, art := range page {
		row, ok := s.exportRow(ws, art, host.meta[[2]string{ws, art.Request.ID}])
		if !ok {
			failCode(w, commands.DependencyUnavailable, request)
			return
		}
		body.Exports = append(body.Exports, row)
	}
	body.ReadyState, body.Ready = s.exportsReady(ws, answer.User(), period, query[exportsReadCustomer])
	writeJSON(w, http.StatusOK, request, body)
}

func (s *Server) exportsReady(workspace, user, period, customer string) (string, []exportReadyRead) {
	a := s.financialIssuance
	if a == nil || s.cfg.Seed != SeedSample || workspace != s.bootWorkspace || !s.closingUsable() {
		return exportsReadyAbsent, []exportReadyRead{}
	}
	if err := a.draftReadCaller(workspace, user); err != nil {
		return exportsReadyDenied, []exportReadyRead{}
	}
	out := []exportReadyRead{}
	ids := []string{}
	for id, p := range a.drafts {
		if p.Workspace == workspace {
			ids = append(ids, id)
		}
	}
	slices.Sort(ids)
	for _, id := range ids {
		p, err := a.retainedDraft(workspace, id)
		if err != nil {
			continue
		}
		p = a.observeDraft(p)
		source, err := draftOriginSource(p.Draft)
		b := source.Basis
		if err != nil || b.Period != period || customer != "" && b.Customer != customer || !p.HasReview || p.Review.State != billRunIssuedReview || p.Module != billRunIssuedModule {
			continue
		}
		contract := b.Contract.ContractID
		if recorded, err := s.issueRecorded(workspace, closingCyclePrefix+period, period, contract, id); err != nil || !recorded {
			continue
		}
		if s.exportFiles.meta[[2]string{workspace, exportIdentity(id, p.Draft.Digest, p.Review.Digest)}] != nil {
			continue
		}
		d := p.Draft.Draft
		out = append(out, exportReadyRead{Document: id, DocumentDigest: p.Draft.Digest, Customer: b.Customer, Contract: contract, Currency: d.Currency, Total: exportFixed(d.Total, d.Scale)})
	}
	return exportsReadyOK, out
}

func (s *Server) readExport(w http.ResponseWriter, r *http.Request) {
	request := r.Header.Get("X-Request-Id")
	s.domain.Lock()
	defer s.domain.Unlock()
	answer, _, ok := s.exportsAdmit(w, r)
	if !ok {
		return
	}
	if _, ok := exportsQuery(r); !ok {
		failCode(w, commands.InvalidRequest, request)
		return
	}
	if !s.exportsUsable() {
		failCode(w, commands.DependencyUnavailable, request)
		return
	}
	ws, host, id := answer.Workspace(), s.exportFiles, r.PathValue("id")
	m := host.meta[[2]string{ws, id}]
	art, err := host.registry.ArtifactOf(ws, id)
	if m == nil || err != nil {
		failCode(w, commands.UnsupportedCommand, request)
		return
	}
	spec := art.Request.Spec
	totals, summed := exportTotals(art)
	row, built := s.exportRow(ws, art, m)
	if want, ok := exportTotalCanonical(m.documentTotal); !ok || !summed || !built || totals.total != exportFixed(want, spec.Scale) {
		failCode(w, commands.DependencyUnavailable, request)
		return
	}
	profile, err := exportsDecimalProfile()
	if err != nil {
		failCode(w, commands.DependencyUnavailable, request)
		return
	}
	body := exportDetailRead{exportRowRead: row, Lines: []exportLineRead{}, TaxTotals: []exportTaxRead{}, Format: exportFormat(art.Contract), Generator: art.Generator,
		Schema: art.Schema, Profile: profile.ID(), ProfileRevision: profile.Revision(), InputsDigest: art.Inputs}
	lines := slices.Clone(spec.Lines)
	slices.SortFunc(lines, func(a, b exports.Line) int { return strings.Compare(a.Row, b.Row) })
	codes := map[string][2][]string{}
	for _, l := range lines {
		body.Lines = append(body.Lines, exportLineRead{Row: l.Row, Source: l.Source, Product: l.Product, TaxCode: l.TaxCode, Quantity: exportFixed(l.Quantity, spec.Scale),
			Net: exportFixed(l.Net, spec.Scale), Tax: exportFixed(l.Tax, spec.Scale)})
		c := codes[l.TaxCode]
		codes[l.TaxCode] = [2][]string{append(c[0], l.Net), append(c[1], l.Tax)}
	}
	for _, code := range slices.Sorted(func(yield func(string) bool) {
		for k := range codes {
			if !yield(k) {
				return
			}
		}
	}) {
		net, _ := exportSum(codes[code][0])
		tax, _ := exportSum(codes[code][1])
		body.TaxTotals = append(body.TaxTotals, exportTaxRead{TaxCode: code, Net: exportFixed(net, spec.Scale), Tax: exportFixed(tax, spec.Scale)})
	}
	writeJSON(w, http.StatusOK, request, map[string]any{"export": body})
}

func exportFormat(c exports.Contract) map[string]any {
	return map[string]any{"encoding": c.Encoding, "separator": c.Separator, "line_end": c.LineEnd, "decimal": c.Decimal, "sign": c.Sign, "period": c.Period, "time_zone": c.TimeZone,
		"scale": c.Scale, "sort_key": c.SortKey, "viewing_bom": c.ViewingBOM, "viewing_precision": c.ViewingPrecision, "profile": c.Profile, "profile_revision": c.ProfileRevision}
}

func (s *Server) downloadExport(w http.ResponseWriter, r *http.Request) {
	request := r.Header.Get("X-Request-Id")
	s.domain.Lock()
	defer s.domain.Unlock()
	if !s.exportsUsable() {
		failCode(w, commands.DependencyUnavailable, request)
		return
	}
	answer, _, ok := s.exportsAdmit(w, r)
	if !ok {
		return
	}
	if s.held() {
		s.cfg.Log.Info("trust_hold_refused", "user", answer.User(), "route", "exports.download")
		failCode(w, commands.DependencyUnavailable, request)
		return
	}
	if _, ok := exportsQuery(r); !ok {
		failCode(w, commands.InvalidRequest, request)
		return
	}
	ws, host, id, name := answer.Workspace(), s.exportFiles, r.PathValue("id"), r.PathValue("name")
	m := host.meta[[2]string{ws, id}]
	art, err := host.registry.ArtifactOf(ws, id)
	if m == nil || err != nil {
		failCode(w, commands.UnsupportedCommand, request)
		return
	}
	if art.Confirmed == nil {
		writeJSON(w, http.StatusUnprocessableEntity, request, errorBody{Code: string(commands.PrerequisiteFailed), NextAction: string(commands.NextCorrect), RequestID: request, Fields: []string{exportsNotConfirmed}})
		return
	}
	index := slices.IndexFunc(art.Files, func(f exports.File) bool { return f.Name == name })
	if index < 0 {
		failCode(w, commands.UnsupportedCommand, request)
		return
	}
	data, err := host.registry.Download(ws, id, name, exports.Actor{ID: answer.User(), Kind: exports.KindHuman})
	if err != nil {
		failCode(w, commands.DependencyUnavailable, request)
		return
	}
	if s.faulty(exportsDownloadFault) && len(data) > 0 {
		data[0] ^= 1
	}
	sum := sha256.Sum256(data)
	digest := hex.EncodeToString(sum[:])
	recorded := slices.IndexFunc(m.files, func(f exportFileRecord) bool { return f.Name == name })
	if recorded < 0 || m.files[recorded].SHA256 != digest || m.files[recorded].Bytes != int64(len(data)) {
		failCode(w, commands.DependencyUnavailable, request)
		return
	}
	s.log.Info("export_downloaded", "request", request, "user", answer.User(), "export", id, "file", name, "sha256", digest)
	h := w.Header()
	h.Set("Content-Type", exportMedia(art.Files[index]))
	h.Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": name}))
	h.Set("Cache-Control", "no-store")
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Content-Security-Policy", "sandbox; default-src 'none'")
	h.Set("Referrer-Policy", "no-referrer")
	h.Set("X-Request-Id", request)
	h.Set("X-Content-SHA256", digest)
	h.Set("Content-Length", strconv.Itoa(len(data)))
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(data)
}

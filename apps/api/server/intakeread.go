package server

import (
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/myblueton-sw/hybrid_billing/modules/commands"
	"github.com/myblueton-sw/hybrid_billing/modules/evidence"
	"github.com/myblueton-sw/hybrid_billing/modules/evidencelink"
	"github.com/myblueton-sw/hybrid_billing/modules/gate"
	"github.com/myblueton-sw/hybrid_billing/modules/intake"
)

const intakeReadPage = 100

var bidiControls = map[rune]bool{0x202A: true, 0x202B: true, 0x202C: true, 0x202D: true, 0x202E: true, 0x2066: true, 0x2067: true, 0x2068: true, 0x2069: true,
	0x200E: true, 0x200F: true, 0x061C: true}

func safeCell(text string) string {
	var out strings.Builder
	if text != "" && strings.ContainsRune("=+-@\t\r", rune(text[0])) {
		out.WriteByte('\'')
	}
	for _, r := range text {
		if bidiControls[r] {
			out.WriteString(`\u` + strings.ToUpper(strconv.FormatInt(int64(r)+0x10000, 16)[1:]))
			continue
		}
		out.WriteRune(r)
	}
	return out.String()
}

func (s *Server) intakeReader(w http.ResponseWriter, r *http.Request, rights []gate.Action, params ...string) (string, bool) {
	request := r.Header.Get("X-Request-Id")
	found, ok := s.lookup(r)
	if !ok {
		failCode(w, commands.Unauthenticated, request)
		return "", false
	}
	if !sameToken(r.Header.Get(csrfHeader), found.csrf) {
		fail(w, http.StatusForbidden, CodeCSRF, request)
		return "", false
	}
	answer, code := s.access(found)
	if code != "" {
		failCode(w, code, request)
		return "", false
	}
	for name := range r.URL.Query() {
		known := false
		for _, param := range params {
			known = known || param == name
		}
		if !known {
			failCode(w, commands.InvalidRequest, request)
			return "", false
		}
	}
	unavailable := false
	for _, right := range rights {
		decision := s.gate.Decide(gate.Answer(answer), ConsoleClient, gate.Request{Action: right, Kind: gate.InstallationKind, Resource: gate.Resource{WorkspaceID: answer.Workspace()}})
		if decision.Allowed && s.chargeProducer != nil {
			return answer.Workspace(), true
		}
		unavailable = unavailable || decision.Code == gate.AuthorityUnavailable
	}
	code = commands.PermissionDenied
	if unavailable {
		code = commands.AuthorityUnavailable
	}
	failCode(w, code, request)
	return "", false
}

func intakeTime(at time.Time) string {
	if at.IsZero() {
		return ""
	}
	return at.UTC().Format(time.RFC3339Nano)
}

func blockersBody(blockers []intake.Blocker) []any {
	out := []any{}
	for _, b := range blockers {
		out = append(out, map[string]any{"what": b.What, "document": b.Document, "key": b.Key, "held_by": b.HeldBy, "currency": b.Currency, "collection": b.Collection})
	}
	return out
}

func listedBody(l intake.Listed) map[string]any {
	items := l.Items
	if items == nil {
		items = []string{}
	}
	return map[string]any{"total": l.Total, "items": items}
}

func (s *Server) readIntakeSubject(w http.ResponseWriter, r *http.Request) {
	request := r.Header.Get("X-Request-Id")
	s.domain.RLock()
	defer s.domain.RUnlock()
	workspace, ok := s.intakeReader(w, r, gate.IntakeRights(), "provider", "scope", "period")
	if !ok {
		return
	}
	q := r.URL.Query()
	at := intake.Subject{WorkspaceID: workspace, Provider: q.Get("provider"), Scope: q.Get("scope"), Period: q.Get("period")}
	view, err := s.chargeProducer.intake.Status(at)
	if err != nil {
		failCode(w, commands.UnsupportedCommand, request)
		return
	}
	off := view.BlockingOff
	if off == nil {
		off = []string{}
	}
	writeJSON(w, http.StatusOK, request, map[string]any{"provider": at.Provider, "scope": at.Scope, "period": at.Period, "latest_manifest": view.Latest,
		"differs": view.Differs, "would_refuse": view.WouldRefuse, "blockers": blockersBody(view.Blockers), "blocker_total": view.BlockerTotal, "staging": view.Staging,
		"behind": listedBody(view.Behind), "same_bytes": listedBody(view.SameBytes), "blocking_off": off, "originals_unavailable": view.OriginalsUnavailable,
		"bytes_unavailable": view.BytesUnavailable, "revision": s.Revision()})
}

func (s *Server) intakeArtifactOf(w http.ResponseWriter, r *http.Request, workspace string) (intake.ArtifactView, bool) {
	view, err := s.chargeProducer.intake.Artifact(workspace, r.PathValue("id"))
	if err != nil {
		failCode(w, commands.UnsupportedCommand, r.Header.Get("X-Request-Id"))
		return intake.ArtifactView{}, false
	}
	return view, true
}

func blind(view intake.ArtifactView) bool {
	return view.Spec.Role == intake.Derived && view.Verification == nil
}

func (s *Server) readIntakeArtifact(w http.ResponseWriter, r *http.Request) {
	s.domain.RLock()
	defer s.domain.RUnlock()
	workspace, ok := s.intakeReader(w, r, gate.IntakeRights())
	if !ok {
		return
	}
	view, ok := s.intakeArtifactOf(w, r, workspace)
	if !ok {
		return
	}
	sums, stated := view.Sums, view.Spec.StatedTotals
	if blind(view) {
		sums, stated = map[string]string{}, map[string]string{}
	}
	body := map[string]any{"id": view.Spec.ID, "provider": view.Spec.Subject.Provider, "scope": view.Spec.Subject.Scope, "period": view.Spec.Subject.Period,
		"document": view.Spec.Document, "kind": string(view.Spec.Kind), "revision": view.Spec.Revision, "bytes": view.Spec.Bytes, "role": string(view.Spec.Role),
		"holds": string(view.Spec.Holds), "original": view.Spec.Original, "method": view.Spec.Method, "size": view.Spec.Size, "expanded": view.Spec.Expanded,
		"collection": view.Spec.Collection, "scan": string(view.Spec.Scan), "syntax": string(view.Spec.Syntax), "bodies": string(view.Spec.Bodies),
		"sender": view.Spec.Sender, "recipient": view.Spec.Recipient, "original_number": view.Spec.OriginalNumber, "stated_totals": stated,
		"uploader": view.Spec.Uploader.ID, "uploader_kind": string(view.Spec.Uploader.Kind), "extractor": view.Spec.Extractor.ID,
		"state": string(view.State), "reasons": append([]string{}, view.Reasons...), "rows": view.Rows, "sums": sums, "digest": view.Digest,
		"unavailable": view.Unavailable, "verified": view.Verification != nil, "registered": intakeTime(view.Registered), "changed": intakeTime(view.Changed),
		"evaluation": evaluationBody(view.Spec.Evaluation)}
	if view.Verification != nil {
		body["verification"] = map[string]any{"verifier": view.Verification.Verifier.ID, "evidence": view.Verification.Evidence, "confirmed": view.Verification.Confirmed,
			"at": intakeTime(view.Verification.At)}
	}
	if view.Link != nil {
		body["link"] = map[string]any{"collection": view.Link.Collection, "effective": view.Link.Effective, "countable": view.Link.Countable, "stale": view.Link.Stale,
			"at": intakeTime(view.Link.At)}
	}
	writeJSON(w, http.StatusOK, r.Header.Get("X-Request-Id"), body)
}

func readWindow(r *http.Request) (int, int, bool) {
	after, limit := 0, intakeReadPage
	var err error
	if text := r.URL.Query().Get("after"); text != "" {
		if after, err = strconv.Atoi(text); err != nil || after < 0 {
			return 0, 0, false
		}
	}
	if text := r.URL.Query().Get("limit"); text != "" {
		if limit, err = strconv.Atoi(text); err != nil || limit < 1 || limit > intakeReadPage {
			return 0, 0, false
		}
	}
	return after, limit, true
}

func (s *Server) readIntakeManifest(w http.ResponseWriter, r *http.Request) {
	request := r.Header.Get("X-Request-Id")
	s.domain.RLock()
	defer s.domain.RUnlock()
	workspace, ok := s.intakeReader(w, r, gate.IntakeRights(), "provider", "scope", "period", "after", "limit")
	if !ok {
		return
	}
	after, limit, ok := readWindow(r)
	number, err := strconv.ParseUint(r.PathValue("number"), 10, 64)
	if !ok || err != nil {
		failCode(w, commands.InvalidRequest, request)
		return
	}
	q := r.URL.Query()
	at := intake.Subject{WorkspaceID: workspace, Provider: q.Get("provider"), Scope: q.Get("scope"), Period: q.Get("period")}
	view, err := s.chargeProducer.intake.Manifest(at, number)
	if err != nil && !view.Evicted {
		failCode(w, commands.UnsupportedCommand, request)
		return
	}
	body := map[string]any{"number": view.Number, "records_total": view.Records, "content": view.Content, "attribution": view.Attribution, "evicted": view.Evicted,
		"originals_unavailable": view.OriginalsUnavailable, "at": intakeTime(view.At), "sums": view.Sums, "records": []any{}, "evaluation": evaluationBody(view.Evaluation)}
	if !view.Evicted {
		page, err := s.chargeProducer.intake.Records(at, number, after, min(limit, s.chargeProducer.page))
		if err != nil {
			failCode(w, commands.UnsupportedCommand, request)
			return
		}
		rows := []any{}
		for _, record := range page {
			rows = append(rows, map[string]any{"kind": string(record.Kind), "document": record.Document, "key": record.Key, "amount": record.Amount,
				"currency": record.Currency, "digest": record.Digest, "artifact": record.Artifact, "locator": record.Locator})
		}
		body["records"] = rows
	}
	writeJSON(w, http.StatusOK, request, body)
}

func (s *Server) readIntakeSafeView(w http.ResponseWriter, r *http.Request) {
	request := r.Header.Get("X-Request-Id")
	s.domain.RLock()
	defer s.domain.RUnlock()
	workspace, ok := s.intakeReader(w, r, gate.IntakeRights(), "after", "limit")
	if !ok {
		return
	}
	view, ok := s.intakeArtifactOf(w, r, workspace)
	if !ok {
		return
	}
	after, limit, ok := readWindow(r)
	records, err := s.chargeProducer.intake.StagedRecords(workspace, view.Spec.ID)
	if !ok || err != nil || blind(view) {
		failCode(w, commands.InvalidRequest, request)
		return
	}
	rows := []any{}
	for index := after; index < len(records) && index < after+limit; index++ {
		record := records[index]
		rows = append(rows, map[string]any{"key": safeCell(record.Key), "locator": safeCell(record.Locator), "amount": safeCell(record.Amount), "currency": safeCell(record.Currency)})
	}
	writeJSON(w, http.StatusOK, request, map[string]any{"artifact": view.Spec.ID, "total": len(records), "rows": rows})
}

func (s *Server) readVerificationSheet(w http.ResponseWriter, r *http.Request) {
	request := r.Header.Get("X-Request-Id")
	s.domain.RLock()
	defer s.domain.RUnlock()
	workspace, ok := s.intakeReader(w, r, []gate.Action{gate.VerifyExtractions})
	if !ok {
		return
	}
	view, ok := s.intakeArtifactOf(w, r, workspace)
	if !ok {
		return
	}
	records, err := s.chargeProducer.intake.StagedRecords(workspace, view.Spec.ID)
	if err != nil || view.Spec.Role != intake.Derived {
		failCode(w, commands.InvalidRequest, request)
		return
	}
	rows := []any{}
	for _, record := range records {
		rows = append(rows, map[string]any{"key": record.Key, "locator": record.Locator})
	}
	writeJSON(w, http.StatusOK, request, map[string]any{"artifact": view.Spec.ID, "original": view.Spec.Original, "method": view.Spec.Method, "rows": rows})
}

func (s *Server) downloadIntakeOriginal(w http.ResponseWriter, r *http.Request) {
	s.domain.RLock()
	defer s.domain.RUnlock()
	request := r.Header.Get("X-Request-Id")
	workspace, ok := s.preservationAdmit(w, r, gate.Download)
	if !ok || s.chargeProducer == nil {
		return
	}
	view, ok := s.intakeArtifactOf(w, r, workspace)
	if !ok {
		return
	}
	held, err := s.preserve.registry.Artifact(workspace, view.Spec.ID)
	if err != nil || held.Spec.Kind != evidence.SourceOriginal || held.Spec.Digest != view.Spec.Bytes {
		failCode(w, commands.UnsupportedCommand, request)
		return
	}
	data, err := s.preserve.bytesOf(held)
	if err != nil || evidencelink.Digest(data) != view.Spec.Bytes {
		failCode(w, commands.DependencyUnavailable, request)
		return
	}
	h := w.Header()
	h.Set("Content-Type", "application/octet-stream")
	h.Set("Content-Disposition", "attachment")
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Content-Security-Policy", "sandbox; default-src 'none'")
	h.Set("Cache-Control", "no-store")
	h.Set("X-Request-Id", request)
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(data)
}

func intakeReadPaths(files bool) map[string]any {
	rights := []string{}
	for _, right := range gate.IntakeRights() {
		rights = append(rights, string(right))
	}
	query := func(names ...string) []any {
		out := []any{}
		for _, name := range names {
			out = append(out, map[string]any{"name": name, "in": "query", "required": name != "after" && name != "limit", "schema": map[string]any{"type": "string"}})
		}
		return out
	}
	path := func(name string) map[string]any {
		return map[string]any{"name": name, "in": "path", "required": true, "schema": map[string]any{"type": "string"}}
	}
	read := func(operation, description string, admission []string, parameters []any) map[string]any {
		return map[string]any{"get": map[string]any{"operationId": operation, "x-additive": true, "x-admission": admission, "parameters": parameters,
			"x-tenant": "the workspace comes from the session; another workspace's record answers 404",
			"responses": map[string]any{"200": map[string]any{"description": description}, "401": readError(commands.Unauthenticated),
				"403": readCodes(readError(commands.PermissionDenied), CodeCSRF, string(commands.PermissionDenied)), "404": readError(commands.UnsupportedCommand),
				"422": readError(commands.InvalidRequest),
				"503": readCodes(readError(commands.DependencyUnavailable), string(commands.AuthorityUnavailable), string(commands.DependencyUnavailable))}}}
	}
	upload := func(operation, description string, parameters []any) map[string]any {
		return map[string]any{"post": map[string]any{"operationId": operation, "x-additive": true, "x-admission": []string{string(gate.ImportSources)},
			"parameters": parameters, "x-tenant": "the workspace and actor come from the session", "x-body": "the file bytes, streamed and capped at intake_max_file_mib before reading",
			"responses": map[string]any{"200": map[string]any{"description": description}, "401": readError(commands.Unauthenticated),
				"403": readCodes(readError(commands.PermissionDenied), CodeCSRF, string(commands.PermissionDenied)), "413": map[string]any{"description": CodeBodyTooLarge},
				"422": readError(commands.InvalidRequest),
				"503": readCodes(readError(commands.DependencyUnavailable), string(commands.AuthorityUnavailable), string(commands.DependencyUnavailable))}}}
	}
	artifact := []any{path("id")}
	if files {
		return map[string]any{
			"/intake/uploads":                 upload("intake_uploads.create", "runs intake.source_upload with the checked file", query(uploadFields...)),
			"/intake/artifacts/{id}/reattach": upload("intake_reattach.create", "runs intake.source_reattach with the checked file", artifact),
		}
	}
	paths := intakeListPaths(rights, read, query)
	for path, entry := range map[string]any{
		"/intake/subjects": read("intake_subjects.read", "status of one intake subject with would_refuse, blockers, blocking_off and unavailable marks", rights,
			query("provider", "scope", "period")),
		"/intake/refusals": read("intake_refusals.read", "metadata of refused files of the caller's workspace: digest, size, format, reasons and time, never content",
			[]string{string(gate.ImportSources)}, []any{}),
		"/intake/artifacts/{id}": read("intake_artifacts.read", "one artifact with its evaluation markers; an unverified extraction hides its sums and stated totals", rights, artifact),
		"/intake/manifests/{number}": read("intake_manifests.read", "one manifest with the union of its artifacts' evaluation markers and a page of its records with locators", rights,
			append([]any{path("number")}, query("provider", "scope", "period", "after", "limit")...)),
		"/intake/artifacts/{id}/safe-view": read("intake_safe_view.read", "staged records with formula prefixes and bidi controls escaped; refused for an unverified extraction", rights,
			append(artifact, query("after", "limit")...)),
		"/intake/artifacts/{id}/verification-sheet": read("intake_verification_sheet.read", "keys and locators of an extraction without amounts or currencies, for blind verification",
			[]string{string(gate.VerifyExtractions)}, artifact),
		"/intake/artifacts/{id}/original": read("intake_original.download", "the original bytes as an attachment with nosniff, octet-stream, a sandbox CSP and no-store",
			[]string{string(gate.Download)}, artifact),
	} {
		paths[path] = entry
	}
	return paths
}

func (s *Server) readIntakeRefusals(w http.ResponseWriter, r *http.Request) {
	s.domain.RLock()
	defer s.domain.RUnlock()
	workspace, ok := s.intakeReader(w, r, []gate.Action{gate.ImportSources})
	if !ok {
		return
	}
	rows := []any{}
	for _, refusal := range s.chargeProducer.files.Refusals(workspace) {
		rows = append(rows, map[string]any{"digest": refusal.Digest, "size": refusal.Size, "format": string(refusal.Format), "reasons": refusal.Reasons, "at": intakeTime(refusal.At)})
	}
	writeJSON(w, http.StatusOK, r.Header.Get("X-Request-Id"), map[string]any{"refusals": rows, "scanning": s.chargeProducer.files.Scanning(),
		"max_bytes": s.chargeProducer.files.Limit()})
}

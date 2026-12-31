package server

import (
	"encoding/hex"
	"errors"
	"github.com/myblueton-sw/hybrid_billing/modules/focusread"
	"net/http"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"

	"github.com/myblueton-sw/hybrid_billing/modules/commands"
	"github.com/myblueton-sw/hybrid_billing/modules/gate"
	"github.com/myblueton-sw/hybrid_billing/modules/intake"
	"github.com/myblueton-sw/hybrid_billing/modules/normalize"
	"github.com/myblueton-sw/hybrid_billing/modules/sourcefile"
)

const (
	uploadLocation = "evidence-store"
	uploadSchema   = "hb_upload_row_v1"
)

var uploadFields = []string{"provider", "scope", "period", "document", "revision", "sender", "recipient", "original_number", "stated_totals", "source_version",
	"mapping_target", "mapping_revision", "cost_field", "currency_field", "key_field", "collection"}

var uploadCall = []string{"request_id", "idempotency_key", "expected_revision", "rationale"}

type pendingUpload struct {
	user      string
	workspace string
	held      *sourcefile.Held
	refusal   *sourceRefusal
	failure   error
}

type uploadBook struct {
	mu      sync.Mutex
	pending map[string]*pendingUpload
}

func newUploadBook() *uploadBook { return &uploadBook{pending: map[string]*pendingUpload{}} }

func (b *uploadBook) put(p *pendingUpload) string {
	token := hex.EncodeToString(random(16))
	b.mu.Lock()
	defer b.mu.Unlock()
	b.pending[token] = p
	return token
}

func (b *uploadBook) take(token, user, workspace string) *pendingUpload {
	b.mu.Lock()
	defer b.mu.Unlock()
	p := b.pending[token]
	if p == nil || p.user != user || p.workspace != workspace {
		return nil
	}
	delete(b.pending, token)
	return p
}

func (b *uploadBook) drop(token string) {
	b.mu.Lock()
	p := b.pending[token]
	delete(b.pending, token)
	b.mu.Unlock()
	if p != nil && p.held != nil {
		p.held.Wipe()
	}
}

func (s *Server) uploadExpect(q map[string][]string) (sourcefile.Expect, bool) {
	return s.mappingExpect(func(name string) string {
		if values := q[name]; len(values) == 1 {
			return values[0]
		}
		return ""
	})
}

func (s *Server) mappingExpect(get func(string) string) (sourcefile.Expect, bool) {
	if get("provider") == focusread.ProviderAWS {
		return sourcefile.Expect{}, false
	}
	return s.connectionExpect(get)
}
func (s *Server) connectionExpect(get func(string) string) (sourcefile.Expect, bool) {
	revision, err := strconv.ParseUint(get("mapping_revision"), 10, 64)
	if err != nil || revision == 0 {
		return sourcefile.Expect{}, false
	}
	p := s.chargeProducer
	s.domain.RLock()
	view, err := p.normal.Revision(normalize.MappingKey{Provider: get("provider"), SourceVersion: get("source_version"), Target: get("mapping_target")}, revision)
	s.domain.RUnlock()
	if err != nil {
		return sourcefile.Expect{}, false
	}
	allow, ignore := mappedColumns(view), ignoredColumns(view)
	cost, currency, key := get("cost_field"), get("currency_field"), get("key_field")
	if get("source_version") == focusUsage15 && (cost != "BilledCost" || currency != "BillingCurrency" || key != "" || s.cfg.Seed != SeedSample) {
		return sourcefile.Expect{}, false
	}
	if !allow[cost] || !allow[currency] || key != "" && !allow[key] {
		return sourcefile.Expect{}, false
	}
	required := []string{cost, currency}
	if key != "" {
		required = append(required, key)
	}
	profile, _ := p.profileFor(get("source_version"))
	return sourcefile.Expect{Layout: sourcefile.Records, Allow: func(name string) bool { return allow[name] }, Ignore: func(name string) bool { return ignore[name] },
		Required: required, Amount: cost, Currency: currency, Profile: profile, AdmitUnscanned: s.cfg.Access.IntakeAdmitUnscanned == 1}, true
}

func (s *Server) receiveFile(w http.ResponseWriter, r *http.Request, command, target string, names []string, forward bool) {
	request := r.Header.Get("X-Request-Id")
	found, ok := s.lookup(r)
	if !ok {
		failCode(w, commands.Unauthenticated, request)
		return
	}
	if !sameToken(r.Header.Get(csrfHeader), found.csrf) {
		fail(w, http.StatusForbidden, CodeCSRF, request)
		return
	}
	answer, code := s.access(found)
	if code != "" {
		failCode(w, code, request)
		return
	}
	decision := s.gate.Decide(gate.Answer(answer), ConsoleClient, gate.Request{Action: gate.ImportSources, Kind: gate.InstallationKind, Resource: gate.Resource{WorkspaceID: answer.Workspace()}})
	if !decision.Allowed || s.chargeProducer == nil {
		failCode(w, commands.PermissionDenied, request)
		return
	}
	if limit := s.chargeProducer.files.Limit(); r.ContentLength > limit {
		fail(w, http.StatusRequestEntityTooLarge, CodeBodyTooLarge, request)
		return
	}
	q := r.URL.Query()
	s.domain.Lock()
	stepCode := commands.Code("")
	if s.stepUp(command) {
		stepCode = s.stepUpCheck(found.verifier, answer.User(), command, target)
	}
	s.domain.Unlock()
	if stepCode != "" {
		writeResult(w, stepUpRefusal(stepCode, q.Get("request_id")))
		return
	}
	allowed := map[string]bool{}
	for _, name := range append(append([]string{}, names...), uploadCall...) {
		allowed[name] = true
	}
	fields := map[string]string{}
	for name, values := range q {
		if !allowed[name] || len(values) != 1 {
			failCode(w, commands.InvalidRequest, request)
			return
		}
		if forward && !slices.Contains(uploadCall, name) {
			fields[name] = values[0]
		}
	}
	expect, ok := s.uploadExpect(q)
	if !ok {
		failCode(w, commands.InvalidRequest, request)
		return
	}
	pending := &pendingUpload{user: answer.User(), workspace: answer.Workspace()}
	held, err := s.chargeProducer.checkFile(answer.Workspace(), target, r.Body, expect)
	var refusal sourceRefusal
	switch {
	case asRefusal(err, &refusal):
		pending.refusal = &refusal
	case err != nil:
		pending.failure = err
	default:
		pending.held = held
	}
	token := s.uploads.put(pending)
	defer s.uploads.drop(token)
	fields["upload"] = token
	ordered := make([]string, 0, len(fields))
	for name := range fields {
		ordered = append(ordered, name)
	}
	sort.Strings(ordered)
	values := make([]commands.Value, 0, len(ordered))
	for _, name := range ordered {
		values = append(values, commands.Value{Name: name, Value: fields[name]})
	}
	call := commands.Call{Answer: gate.Answer(answer), Client: ConsoleClient, Request: q.Get("request_id"), Command: command, Target: target,
		Key: q.Get("idempotency_key"), Expected: q.Get("expected_revision"), Rationale: q.Get("rationale"), Fields: values}
	writeResult(w, s.executeFrom(command, call, found.verifier, r.Context().Value(demoLoaderKey{}) == true))
}

func (s *Server) uploadSource(w http.ResponseWriter, r *http.Request) {
	s.receiveFile(w, r, intakeCommand+intakeUploadKind, intakeTarget, uploadFields, true)
}

func (s *Server) reattachOriginal(w http.ResponseWriter, r *http.Request) {
	s.receiveFile(w, r, intakeCommand+intakeReattachKind, intakeArtifactTarget+r.PathValue("id"),
		[]string{"provider", "source_version", "mapping_target", "mapping_revision", "cost_field", "currency_field", "key_field"}, false)
}

func (s *Server) takeUpload(ctx commands.Context) (*pendingUpload, error) {
	pending := s.uploads.take(ctx.Fields["upload"], ctx.User, ctx.Workspace)
	switch {
	case pending == nil:
		return nil, refuse(commands.InvalidRequest, "upload")
	case pending.refusal != nil:
		return nil, refuse(commands.InvalidRequest, "upload")
	case pending.failure != nil:
		return nil, mapIntake(pending.failure)
	}
	return pending, nil
}

func statedTotals(text string) (map[string]string, bool) {
	out := map[string]string{}
	for _, entry := range strings.Split(text, ",") {
		currency, amount, ok := strings.Cut(strings.TrimSpace(entry), "=")
		if _, twice := out[currency]; !ok || twice {
			return nil, false
		}
		out[currency] = amount
	}
	return out, len(out) > 0
}

func (s *Server) uploadRecords(f map[string]string, at intake.Subject, revision uint64, rows []sourcefile.Row) ([]intake.Record, intake.KeyKind, error) {
	p := s.chargeProducer
	cost, currency, keyField := f["cost_field"], f["currency_field"], f["key_field"]
	kind := intake.LocatorKeys
	if keyField != "" {
		kind = intake.EventKeys
	}
	records := make([]intake.Record, 0, len(rows))
	for _, row := range rows {
		key := "r" + strconv.FormatUint(revision, 10) + "-" + row.Locator
		if keyField != "" {
			key = strings.TrimSpace(row.Cells[keyField].Text)
		}
		amount, err := p.amountFor(f["source_version"], strings.TrimSpace(row.Cells[cost].Text))
		if err != nil {
			return nil, kind, refuse(commands.InvalidRequest, cost)
		}
		names := make([]string, 0, len(row.Cells))
		for name := range row.Cells {
			names = append(names, name)
		}
		sort.Strings(names)
		cells := make([]sourceCell, 0, len(names))
		for _, name := range names {
			cells = append(cells, sourceCell{Name: name, Text: row.Cells[name].Text, Null: row.Cells[name].Null})
		}
		digest, err := normalizedDigest(struct {
			Schema  string
			Subject intake.Subject
			Key     string
			Cells   []sourceCell
		}{uploadSchema, at, key, cells})
		if err != nil {
			return nil, kind, err
		}
		records = append(records, intake.Record{Key: key, Digest: digest, Amount: amount, Currency: row.Cells[currency].Text, Locator: row.Locator})
	}
	return records, kind, nil
}

func (s *Server) applyUpload(ctx commands.Context) (map[string]string, error) {
	pending, err := s.takeUpload(ctx)
	if err != nil {
		return nil, err
	}
	defer pending.held.Wipe()
	fields, err := s.storeChecked(ctx.Workspace, intake.Actor{ID: ctx.User, Kind: intake.Human}, ctx.Fields, pending.held)
	if err == nil {
		s.log.Info("intake_source_uploaded", "artifact", fields["artifact"], "state", fields["state"], "rows", fields["rows"], "user", ctx.User)
	}
	return fields, err
}

func (s *Server) storeChecked(workspace string, uploader intake.Actor, f map[string]string, held *sourcefile.Held) (map[string]string, error) {
	p := s.chargeProducer
	at := intake.Subject{WorkspaceID: workspace, Provider: f["provider"], Scope: f["scope"], Period: f["period"]}
	if !s.labelsFitSeed(at) {
		return nil, refuse(commands.InvalidRequest, "provider")
	}
	revision, revErr := strconv.ParseUint(f["revision"], 10, 64)
	statedRows, rowsGiven := int64(0), f["stated_rows"] != ""
	totals, ok := statedTotals(f["stated_totals"])
	if rowsGiven {
		rows, rowsErr := strconv.ParseInt(f["stated_rows"], 10, 64)
		statedRows, ok = rows, rowsErr == nil && rows > 0 && uploader.Kind == intake.Connection && f["stated_totals"] == ""
		totals = nil
	}
	if revErr != nil || revision == 0 || !ok {
		return nil, refuse(commands.InvalidRequest, "stated_totals")
	}
	result := held.Result()
	rows := held.Rows()
	usage := f["source_version"] == focusUsage15
	if s.usageVersionConflict(at, usage) || usage && (s.cfg.Seed != SeedSample || f["mapping_target"] != focusTarget15 || f["cost_field"] != "BilledCost" || f["currency_field"] != "BillingCurrency" || f["key_field"] != "" || !p.validUsage15(at, rows)) {
		return nil, refuse(commands.InvalidRequest, "source_version")
	}
	records, kind, err := s.uploadRecords(f, at, revision, rows)
	if err != nil {
		return nil, err
	}
	sums, origin, evaluation := totals, intake.SourceStated, evaluationOf(result)
	if rowsGiven {
		if sums, err = p.sumRecords(f["source_version"], records); err != nil {
			return nil, refuse(commands.InvalidRequest, f["cost_field"])
		}
		origin, evaluation = intake.CallerComputed, append(evaluation, intake.EvaluationComputedTotals)
		slices.Sort(evaluation)
	}
	name, err := normalizedDigest(struct {
		Subject  intake.Subject
		Document string
		Revision uint64
		Bytes    string
	}{at, f["document"], revision, result.Digest})
	if err != nil {
		return nil, err
	}
	id := "upload-" + name[:32]
	spec := intake.Spec{ID: id, Subject: at, Document: f["document"], Kind: kind, Revision: revision, Bytes: result.Digest, Role: intake.Original, Holds: intake.Empty,
		Size: result.Size, Expanded: result.Expanded, Location: uploadLocation, Collection: f["collection"], Scan: result.Scan, Syntax: result.Syntax, Bodies: result.Bodies,
		Sender: f["sender"], Recipient: f["recipient"], OriginalNumber: f["original_number"], StatedTotals: totals, Uploader: uploader, Evaluation: evaluation,
		StatedRows: statedRows}
	_, spec.Profile = p.profileFor(f["source_version"])
	if len(records) > 0 {
		chunk := p.inputLimits.ChunkRecords
		spec.Holds, spec.Rows, spec.Chunks, spec.Sums, spec.Totals = intake.Rows, len(records), (len(records)+chunk-1)/chunk, sums, origin
	}
	if existing, err := p.intake.Artifact(workspace, id); err == nil {
		return map[string]string{"state": string(existing.State), "artifact": id, "digest": result.Digest, "rows": strconv.Itoa(existing.Rows)}, nil
	}
	state, _, err := p.intake.Register(spec)
	if err != nil {
		return nil, mapIntake(err)
	}
	if err := held.Commit(p.keepFile(spec)); err != nil {
		if markErr := p.intake.MarkUnavailable(workspace, id); markErr != nil {
			return nil, mapIntake(markErr)
		}
		return nil, mapIntake(err)
	}
	for number, start := 1, 0; start < len(records); number++ {
		end := min(start+p.inputLimits.ChunkRecords, len(records))
		if state, err = p.intake.Stage(workspace, id, number, records[start:end]); err != nil {
			return nil, mapIntake(err)
		}
		start = end
	}
	fields := map[string]string{"artifact": id, "digest": result.Digest, "rows": strconv.Itoa(len(records))}
	sealed, gaps, err := p.intake.Seal(workspace, id)
	if err == nil {
		state = sealed
	}
	if err == nil && sealed == intake.Sealed && len(gaps) == 0 && at.Purpose == intake.PurposeCost && sampleLabel(at.Provider) && s.checkpoint != nil && s.issuanceDemo() && workspace == SampleWorkspace && uploader.Kind == intake.Human && s.demoLoad.view().State != demoLoadRunning {
		if err := s.keepDemoOriginal(id, spec.Bytes, spec.Size); err != nil {
			s.checkpoint.failed.Store(true)
			return nil, commands.Fail(commands.DependencyUnavailable)
		}
	}
	names := make([]string, 0, len(gaps))
	for _, gap := range gaps {
		names = append(names, gap.What)
	}
	fields["state"], fields["gaps"] = string(state), strings.Join(names, ",")
	return fields, nil
}

func (s *Server) applyReattach(ctx commands.Context) (map[string]string, error) {
	pending, err := s.takeUpload(ctx)
	if err != nil {
		return nil, err
	}
	defer pending.held.Wipe()
	id := strings.TrimPrefix(ctx.Target, intakeArtifactTarget)
	stored, err := s.chargeProducer.intake.Artifact(ctx.Workspace, id)
	if err != nil {
		return nil, mapIntake(err)
	}
	if err := s.chargeProducer.reattachHeld(stored, pending.held); errors.Is(err, intake.ErrConflict) {
		return nil, refuse(commands.InvalidStage, "digest_differs")
	} else if err != nil {
		return nil, mapIntake(err)
	}
	s.log.Info("intake_source_reattached", "artifact", id, "user", ctx.User)
	return map[string]string{"state": "reattached", "artifact": id}, nil
}

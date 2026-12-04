package server

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"hash"
	"sort"
	"strconv"
	"time"

	"github.com/myblueton-sw/hybrid_billing/modules/appendjournal"
	"github.com/myblueton-sw/hybrid_billing/modules/commands"
	"github.com/myblueton-sw/hybrid_billing/modules/formula"
	"github.com/myblueton-sw/hybrid_billing/modules/jobs"
	"github.com/myblueton-sw/hybrid_billing/modules/rating"
)

const (
	formulaImpactKind     = "formula_impact"
	formulaImpactWorker   = "system:formula-impact"
	formulaImpactPrefix   = "formula-impact:"
	formulaManifestLabel  = "formula_impact_manifest_v1"
	formulaResultLabel    = "formula_impact_result_v1"
	formulaImpactStarted  = "impact_started"
	formulaLimitExceeded  = "limit_exceeded"
	formulaJournalRoom    = "journal_room"
	formulaUnchanged      = "unchanged"
	impactStale           = "impact_stale"
	impactMixedCurrency   = "impact_mixed_currency"
	impactSuperseded      = "impact_superseded"
	impactPartFailed      = "impact_part_failed"
	impactLost            = "impact_lost"
	impactAmount          = "impact_amount_unheld"
	impactNotRecorded     = "impact_not_recorded"
	impactJournalUnknown  = "impact_journal_failed"
	formulaImpactRecorded = "recorded"
	formulaPartEvaluated  = "evaluated"
)

type formulaRevisionKey struct {
	Workspace string
	Set       string
	Revision  int
}

type formulaPair struct {
	ID     string
	Digest string
}

type formulaStartRecord struct {
	Actor     string    `json:"actor"`
	Reason    string    `json:"reason"`
	Workspace string    `json:"workspace"`
	Set       string    `json:"set"`
	Revision  int       `json:"revision"`
	Epoch     int       `json:"epoch"`
	Attempt   int       `json:"attempt"`
	Job       string    `json:"job"`
	Manifest  string    `json:"manifest_digest"`
	Subjects  int       `json:"subjects"`
	At        time.Time `json:"at"`
}

type formulaSubject struct {
	ID       string
	Digest   string
	State    string
	Baseline string
	New      string
	Delta    string
	Currency string
}

type formulaRun struct {
	start    formulaStartRecord
	state    string
	digest   string
	currency string
	pairs    []formulaPair
	parts    map[int][]formulaSubject
	count    int
	reason   string
}

type formulaPrinter struct{ sum hash.Hash }

func newFormulaPrinter(label string) formulaPrinter {
	p := formulaPrinter{sum: sha256.New()}
	p.field(label)
	return p
}

func (p formulaPrinter) field(text string) {
	var size [8]byte
	binary.BigEndian.PutUint64(size[:], uint64(len(text)))
	p.sum.Write(size[:])
	p.sum.Write([]byte(text))
}

func (p formulaPrinter) hex() string { return hex.EncodeToString(p.sum.Sum(nil)) }

func formulaManifestDigest(workspace, set string, revision, epoch int, pairs []formulaPair) string {
	p := newFormulaPrinter(formulaManifestLabel)
	for _, text := range []string{workspace, set, strconv.Itoa(revision), strconv.Itoa(epoch), strconv.Itoa(len(pairs))} {
		p.field(text)
	}
	for _, pair := range pairs {
		p.field(pair.ID)
		p.field(pair.Digest)
	}
	return p.hex()
}

func formulaResultDigest(manifest string, subjects []formulaSubject) string {
	p := newFormulaPrinter(formulaResultLabel)
	p.field(manifest)
	for _, s := range subjects {
		for _, text := range []string{s.ID, s.Digest, s.State, s.Baseline, s.New, s.Delta, s.Currency} {
			p.field(text)
		}
	}
	return p.hex()
}

func (r *formulaRead) start(entry appendjournal.Entry) error {
	var start formulaStartRecord
	if err := strictDecode(entry.Body, &start); err != nil {
		return err
	}
	key := formulaRevisionKey{start.Workspace, start.Set, start.Revision}
	if start.Actor == "" || start.Attempt != r.starts[key]+1 {
		return errors.New("an impact start without an actor or out of attempt order")
	}
	r.starts[key] = start.Attempt
	return nil
}

func (h *formulaHost) recordStart(start formulaStartRecord) error {
	if h.failed {
		return errFormulaJournalFailed
	}
	data, err := encodeFormulaRecord(start)
	switch {
	case err != nil:
		return err
	case len(data) > formulaStartMax:
		return fmt.Errorf("%w: %w", formula.ErrNotRecorded, errFormulaTooLarge)
	case h.journal.Size()+int64(len(data))+formulaLineOverhead > h.bound-h.reserve:
		return fmt.Errorf("%w: %w", formula.ErrNotRecorded, errFormulaReserve)
	}
	if err := h.journal.AppendPlain(recordFormulaStart, data); err != nil {
		h.failed = true
		return err
	}
	return nil
}

func (s *chargeCandidates) formulaPairs(workspace, set string) ([]formulaPair, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := []formulaPair{}
	for key, record := range s.records {
		if key[0] != workspace {
			continue
		}
		var envelope struct {
			Input struct{ Policy struct{ Rules []rating.Rule } }
		}
		if err := json.Unmarshal(record.envelope, &envelope); err != nil {
			return nil, err
		}
		for _, rule := range envelope.Input.Policy.Rules {
			if rule.Formula != nil && rule.Formula.Set == set {
				out = append(out, formulaPair{ID: key[1], Digest: record.digest})
				break
			}
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out, nil
}

func formulaSetCurrency(set formula.Set) string {
	found := map[string]bool{}
	note := func(t formula.Type) {
		if t.Currency != "" {
			found[t.Currency] = true
		}
	}
	for _, v := range append(append([]formula.Variable(nil), set.Variables...), set.Rows...) {
		note(v.Type)
	}
	for _, f := range set.Formulas {
		note(f.Output)
	}
	if len(found) != 1 {
		return ""
	}
	for currency := range found {
		return currency
	}
	return ""
}

func (h *formulaHost) busy(registry *jobs.Registry, workspace string) bool {
	busy := false
	for key, run := range h.runs {
		job, err := registry.Job(run.start.Workspace, run.start.Job)
		if err != nil || job.State.Terminal() {
			delete(h.runs, key)
			continue
		}
		busy = busy || run.start.Workspace == workspace
	}
	return busy
}

func formulaParts(subjects int) []jobs.TaskSpec {
	tasks := []jobs.TaskSpec{}
	for from := 0; from < subjects || len(tasks) == 0; from += formula.PartSize {
		to := min(subjects, from+formula.PartSize)
		tasks = append(tasks, jobs.TaskSpec{ID: "part-" + strconv.Itoa(len(tasks)+1), Input: strconv.Itoa(from) + ":" + strconv.Itoa(to)})
	}
	return tasks
}

func (h formulaHandler) startImpact(ctx commands.Context) (map[string]string, error) {
	s, f, workspace := h.s, ctx.Fields, ctx.Workspace
	host := s.formula
	number, err := strconv.Atoi(f["revision"])
	if err != nil || number < 1 {
		return nil, refuse(commands.InvalidRequest, "revision")
	}
	expected, err := strconv.Atoi(f["expected_epoch"])
	if err != nil || expected < 0 {
		return nil, refuse(commands.InvalidRequest, "expected_epoch")
	}
	view, err := host.registry.Revision(workspace, f["set"], number)
	if err != nil {
		return nil, err
	}
	active, err := host.registry.Active(workspace, f["set"])
	if err != nil {
		return nil, err
	}
	content, err := host.registry.Content(workspace, f["set"], number)
	if err != nil {
		return nil, err
	}
	currency := formulaSetCurrency(content)
	switch {
	case view.State != formula.StateChecked && view.State != formula.StateImpactRecorded && view.State != formula.StateApprovalRecorded:
		return nil, refuse(commands.PrerequisiteFailed, "revision")
	case active.Epoch != expected:
		return nil, refuse(commands.RevisionConflict, "expected_epoch")
	case currency == "":
		return nil, refuse(commands.PrerequisiteFailed, "currency")
	}
	pairs, err := s.chargeProducer.candidates.formulaPairs(workspace, f["set"])
	if err != nil {
		return nil, refuse(commands.DependencyUnavailable)
	}
	tasks := formulaParts(len(pairs))
	switch {
	case len(pairs) > s.cfg.Access.FormulaSubjects, len(tasks) > s.cfg.Access.jobLimits().Tasks, host.busy(s.jobs, workspace):
		return nil, refuse(commands.PrerequisiteFailed, formulaLimitExceeded)
	case host.journal.Size()+formulaImpactBytes(len(pairs)) > host.bound-host.reserve:
		return nil, refuse(commands.PrerequisiteFailed, formulaJournalRoom)
	}
	key := formulaRevisionKey{workspace, f["set"], number}
	digest := formulaManifestDigest(workspace, f["set"], number, active.Epoch, pairs)
	start := formulaStartRecord{Actor: ctx.User, Reason: ctx.Rationale, Workspace: workspace, Set: f["set"], Revision: number, Epoch: active.Epoch,
		Attempt: host.starts[key] + 1, Manifest: digest, Subjects: len(pairs), At: ctx.At}
	start.Job = formulaImpactPrefix + digest[:24] + ":" + strconv.Itoa(start.Attempt)
	if err := host.recordStart(start); err != nil {
		return nil, err
	}
	host.starts[key] = start.Attempt
	if _, err := s.jobs.Create(workspace, start.Job, formulaImpactKind, s.cfg.Access.jobPolicy(), tasks); err != nil {
		return nil, refuse(commands.DependencyUnavailable)
	}
	host.runs[workspace+"/"+start.Job] = &formulaRun{start: start, state: view.State, digest: view.Digest, currency: currency, pairs: pairs,
		parts: map[int][]formulaSubject{}, count: len(tasks)}
	select {
	case s.wake <- struct{}{}:
	default:
	}
	return map[string]string{"set": f["set"], "revision": strconv.Itoa(number), "state": formulaImpactStarted, "digest": view.Digest, "epoch": strconv.Itoa(active.Epoch),
		"job": start.Job, "attempt": strconv.Itoa(start.Attempt), "manifest_digest": digest, "subjects": strconv.Itoa(len(pairs)), "parts": strconv.Itoa(len(tasks))}, nil
}

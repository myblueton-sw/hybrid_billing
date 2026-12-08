package server

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"time"

	"github.com/myblueton-sw/hybrid_billing/modules/commands"
	"github.com/myblueton-sw/hybrid_billing/modules/focusconn"
	"github.com/myblueton-sw/hybrid_billing/modules/focusread"
	"github.com/myblueton-sw/hybrid_billing/modules/intake"
	"github.com/myblueton-sw/hybrid_billing/modules/normalize"
)

const (
	focusConnTick     = 5 * time.Second
	focusCostField    = "BilledCost"
	focusCurrency     = "BillingCurrency"
	focusRowsDiffer   = "row_count"
	focusTrustHold    = "trust_hold"
	focusCheckFailed  = "check_failed"
	focusDigestDiffer = "digest_differs"
	focusConflict     = "artifact_conflict"
)

var focusReason = regexp.MustCompile(`^[a-z][a-z0-9_]{0,63}$`)

func reasonCode(text string) string {
	if focusReason.MatchString(text) {
		return text
	}
	return focusCheckFailed
}

func (s *Server) runFocusConns() {
	if s.focusConns == nil || !s.cfg.Focus.configured() {
		return
	}
	s.workers.Add(1)
	go func() {
		defer s.workers.Done()
		every(focusConnTick, s.stop, s.focusConns.wake, func() { s.drainFocusConns() })
	}()
}

func (s *Server) drainFocusConns() int {
	s.domain.Lock()
	host := s.focusConns
	if host == nil || host.failed.Load() || s.hold != nil || !s.cfg.Focus.configured() {
		s.domain.Unlock()
		return 0
	}
	due := host.store.Due(s.clock())
	s.domain.Unlock()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go func() {
		select {
		case <-s.stop:
			cancel()
		case <-ctx.Done():
		}
	}()
	for _, d := range due {
		for _, period := range s.focusPeriods(d) {
			if ctx.Err() != nil {
				return len(due)
			}
			s.checkFocusPeriod(ctx, d, period)
		}
	}
	return len(due)
}

func (s *Server) checkFocusPeriod(ctx context.Context, d focusconn.Due, period string) {
	host, c := s.focusConns, d.Connection
	check, dir := s.readFocusDelivery(ctx, d.Workspace, c, period)
	if ctx.Err() != nil {
		return
	}
	check.Trigger, check.Period, check.Started = d.Trigger, period, d.At
	s.domain.Lock()
	check.At = s.clock()
	planned, register := host.store.Plan(d.Workspace, c.ID, check)
	s.domain.Unlock()
	if register {
		planned = s.registerFocusFile(d.Workspace, c, planned, dir)
	}
	s.domain.Lock()
	defer s.domain.Unlock()
	op, write := host.store.Record(d.Workspace, c.ID, planned)
	if write {
		if err := host.commit(op); err != nil {
			s.log.Error("focus_connection_stopped", "kind", focusconn.KindCheck, "connection", c.ID)
			return
		}
	}
	s.log.Info("focus_connection_checked", "connection", c.ID, "period", period, "trigger", planned.Trigger, "state", planned.State, "outcome", planned.Outcome,
		"reason", planned.Reason, "revision", planned.Revision, "rows", planned.Rows, "files", planned.FileCount, "recorded", write)
}

func (s *Server) readFocusDelivery(ctx context.Context, workspace string, c focusconn.Connection, period string) (focusconn.Check, string) {
	f := s.cfg.Focus
	failed := func(reason string) (focusconn.Check, string) {
		return focusconn.Check{State: focusconn.Failed, Reason: reason}, ""
	}
	conn, err := focusread.LoadConnection(f.Secrets, workspace, c.ID)
	if err != nil {
		return failed(focusconn.ReasonNotConfigured)
	}
	logKey, err := focusread.LoadLogKey(f.Secrets)
	if err != nil {
		return failed(focusconn.ReasonNotConfigured)
	}
	res, err := focusread.Read(ctx, focusread.Dir{Root: f.Source}, focusread.Request{Workspace: workspace, Connection: c.ID, Bucket: conn.Bucket, Prefix: conn.Prefix, Export: conn.Export,
		Period: period, Downloads: f.Downloads, LogKey: logKey, Log: s.log, Now: s.clock})
	switch {
	case errors.Is(err, focusread.ErrManifestChanged):
		return failed(focusconn.ReasonManifestChanged)
	case err != nil:
		return failed(focusconn.ReasonReadFailed)
	}
	check := focusconn.Check{State: string(res.State), Document: res.Document, Revision: res.Revision, ExecutionID: res.ExecutionID, Manifest: res.Manifest,
		FileCount: len(res.Files) + len(res.Problems), Rows: res.Rows, ExpectedRows: res.ExpectedRows}
	for _, file := range res.Files {
		if len(check.Files) < focusconn.MaxFiles {
			check.Files = append(check.Files, focusconn.File{Name: file.Name, SHA256: file.SHA256, Bytes: file.Bytes, Rows: file.Rows})
		}
	}
	switch {
	case res.State != focusread.Partial:
	case len(res.Problems) > 0:
		check.Reason = reasonCode(res.Problems[0].Reason)
	default:
		check.Reason = focusRowsDiffer
	}
	if res.State != focusread.Complete {
		check.Files = nil
	}
	return check, res.Directory
}

func (s *Server) connectionArtifact(workspace, connection, id string) bool {
	s.domain.RLock()
	defer s.domain.RUnlock()
	view, err := s.chargeProducer.intake.Artifact(workspace, id)
	return err == nil && view.Spec.Uploader == intake.Actor{ID: connection, Kind: intake.Connection} && view.Spec.StatedRows > 0 &&
		slices.Contains(view.Spec.Evaluation, intake.EvaluationComputedTotals)
}

func (s *Server) registerFocusFile(workspace string, c focusconn.Connection, planned focusconn.Check, dir string) focusconn.Check {
	held := func(outcome, reason string) focusconn.Check {
		planned.Outcome, planned.Reason, planned.Late = outcome, reason, false
		return planned
	}
	key := normalize.MappingKey{Provider: c.Provider, SourceVersion: c.SourceVersion, Target: c.Target}
	s.domain.RLock()
	adopted, _, err := s.chargeProducer.normal.Adoption(workspace, key)
	s.domain.RUnlock()
	if err != nil || adopted == nil {
		return held(focusconn.Held, focusconn.ReasonMappingNotAdopted)
	}
	file := planned.Files[0]
	fields := map[string]string{"provider": c.Provider, "scope": c.Account, "period": planned.Period, "document": planned.Document,
		"revision": strconv.Itoa(planned.Revision), "sender": focusConnSender, "recipient": workspace, "original_number": planned.ExecutionID,
		"stated_rows": strconv.FormatInt(file.Rows, 10), "source_version": c.SourceVersion, "mapping_target": c.Target,
		"mapping_revision": strconv.FormatUint(adopted.Revision, 10), "cost_field": focusCostField, "currency_field": focusCurrency}
	expect, ok := s.mappingExpect(func(name string) string { return fields[name] })
	if !ok {
		return held(focusconn.Held, focusconn.ReasonMappingNotAdopted)
	}
	body, err := os.Open(filepath.Join(s.cfg.Focus.Downloads, filepath.FromSlash(dir), file.Name))
	if err != nil {
		return held(focusconn.Refused, focusCheckFailed)
	}
	checked, err := s.chargeProducer.checkFile(workspace, "focus-"+c.ID, body, expect)
	body.Close()
	var refusal sourceRefusal
	switch {
	case asRefusal(err, &refusal) && len(refusal.Reasons) > 0:
		return held(focusconn.Refused, reasonCode(refusal.Reasons[0]))
	case err != nil:
		return held(focusconn.Refused, focusCheckFailed)
	}
	defer checked.Wipe()
	if checked.Result().Digest != file.SHA256 {
		return held(focusconn.Refused, focusDigestDiffer)
	}
	s.domain.Lock()
	if s.hold != nil {
		s.domain.Unlock()
		return held(focusconn.Held, focusTrustHold)
	}
	stored, err := s.storeChecked(workspace, intake.Actor{ID: c.ID, Kind: intake.Connection}, fields, checked)
	if err == nil {
		s.counter++
	}
	s.domain.Unlock()
	var failure *commands.Failure
	switch {
	case errors.As(err, &failure):
		return held(focusconn.Refused, reasonCode(string(failure.Code)))
	case err != nil:
		return held(focusconn.Refused, focusCheckFailed)
	case !s.connectionArtifact(workspace, c.ID, stored["artifact"]):
		return held(focusconn.Held, focusConflict)
	case stored["state"] != string(intake.Sealed):
		return held(focusconn.Refused, reasonCode("intake_"+stored["state"]))
	}
	planned.Outcome, planned.Files[0].Artifact = focusconn.Registered, stored["artifact"]
	return planned
}

package server

import (
	"errors"
	"net/http"

	"github.com/myblueton-sw/hybrid_billing/modules/commands"
	"github.com/myblueton-sw/hybrid_billing/modules/reconcile"
)

func (s *Server) reconcileStanding(registry *reconcile.Registry, workspace, id string, body map[string]any) bool {
	billing, err := registry.RunBilling(workspace, id)
	if err != nil {
		return false
	}
	pending, err := registry.PendingVoid(workspace, id)
	if err != nil {
		return false
	}
	pool, err := registry.RunPool(workspace, id)
	if err != nil {
		return false
	}
	refusals, err := registry.Refusals(workspace, id)
	if err != nil {
		return false
	}
	body["billing_link"], body["pending_void"], body["pool_balance"] = nil, nil, nil
	if billing != nil {
		body["billing_link"] = map[string]any{"customer": billing.Customer, "period": billing.Period, "artifact": billing.Artifact, "bundles_as_recorded": emptied(billing.Bundles),
			"sealed_as_recorded": len(billing.Bundles) > 0, "linked": intakeTime(billing.Linked)}
	}
	if pending != nil {
		body["pending_void"] = map[string]any{"reason": string(pending.Reason), "state": string(pending.State), "proposer": pending.Proposer, "proposed": intakeTime(pending.Proposed)}
	}
	if pool != nil {
		body["pool_balance"] = map[string]any{"kind": string(pool.Ref.Kind), "pool": pool.Ref.Pool, "version": pool.Ref.Version, "pool_run": pool.Ref.Run, "total": pool.Total,
			"allocated": pool.Allocated, "residual": pool.Residual, "shares": pool.Shares, "digest": pool.Digest, "at": intakeTime(pool.At)}
	}
	body["refusals"] = map[string]any{"void": emptied(refusals.Void), "correction": emptied(refusals.Correction)}
	return true
}

func failStage(w http.ResponseWriter, request string) {
	failModule(w, commands.InvalidStage, http.StatusUnprocessableEntity, false, commands.NextCorrect, request)
}

func (s *Server) reconcileRunRead(w http.ResponseWriter, r *http.Request, params ...string) (string, *reconcile.Registry, reconcile.RunView, bool) {
	request := r.Header.Get("X-Request-Id")
	workspace, registry, ok := s.reconcileReader(w, r, params...)
	if !ok {
		return "", nil, reconcile.RunView{}, false
	}
	id := r.PathValue("id")
	view, err := registry.Run(workspace, id)
	if errors.Is(err, reconcile.ErrEvicted) {
		stone, err := registry.Tombstone(workspace, id)
		if err != nil {
			failCode(w, commands.UnsupportedCommand, request)
			return "", nil, reconcile.RunView{}, false
		}
		writeJSON(w, http.StatusOK, request, map[string]any{"run": id, "evicted": true, "tombstone": tombstoneBody(stone)})
		return "", nil, reconcile.RunView{}, false
	}
	if err != nil {
		failCode(w, commands.UnsupportedCommand, request)
		return "", nil, reconcile.RunView{}, false
	}
	return workspace, registry, view, true
}

func (s *Server) readReconciliationParts(w http.ResponseWriter, r *http.Request) {
	request := r.Header.Get("X-Request-Id")
	s.domain.RLock()
	defer s.domain.RUnlock()
	workspace, registry, view, ok := s.reconcileRunRead(w, r, "after", "limit")
	if !ok {
		return
	}
	after, limit, ok := readPage(r, intakeReadPage)
	if !ok {
		failCode(w, commands.InvalidRequest, request)
		return
	}
	page, err := registry.Parts(workspace, view.Spec.ID, after, limit)
	if errors.Is(err, reconcile.ErrRejected) {
		failStage(w, request)
		return
	}
	if err != nil {
		failCode(w, commands.DependencyUnavailable, request)
		return
	}
	parts := []any{}
	for _, part := range page {
		parts = append(parts, map[string]any{"part": part.ID, "amount": part.Amount, "currency": part.Currency, "kind": string(part.Kind), "source": part.Source})
	}
	writeJSON(w, http.StatusOK, request, map[string]any{"run": view.Spec.ID, "evicted": false, "parts": parts, "total": view.Posted, "after": after, "limit": limit})
}

func (s *Server) readReconciliationLines(w http.ResponseWriter, r *http.Request) {
	request := r.Header.Get("X-Request-Id")
	s.domain.RLock()
	defer s.domain.RUnlock()
	workspace, registry, view, ok := s.reconcileRunRead(w, r, "after", "limit")
	if !ok {
		return
	}
	after, limit, ok := readPage(r, intakeReadPage)
	if !ok {
		failCode(w, commands.InvalidRequest, request)
		return
	}
	page, err := registry.Lines(workspace, view.Spec.ID, after, limit)
	if errors.Is(err, reconcile.ErrRejected) {
		failStage(w, request)
		return
	}
	if err != nil {
		failCode(w, commands.DependencyUnavailable, request)
		return
	}
	checks, _, err := registry.LineChecks(workspace, view.Spec.ID)
	if err != nil {
		failCode(w, commands.DependencyUnavailable, request)
		return
	}
	recorded := map[string]reconcile.LineCheck{}
	for _, check := range checks {
		recorded[check.Line] = check
	}
	lines := []any{}
	for _, line := range page {
		row := map[string]any{"line": line.ID, "category": string(line.Category), "amount": line.Amount, "currency": line.Currency, "item_type": string(line.ItemType),
			"item": line.Item, "evidence": line.Evidence, "check_as_recorded": nil}
		if check, found := recorded[line.ID]; found {
			row["check_as_recorded"] = map[string]any{"item": check.Item, "amount": check.Amount, "currency": check.Currency, "digest": check.Digest, "artifact": check.Artifact,
				"extracted": check.Extracted, "at": intakeTime(check.At)}
		}
		lines = append(lines, row)
	}
	writeJSON(w, http.StatusOK, request, map[string]any{"run": view.Spec.ID, "evicted": false, "lines": lines, "total": view.Lines, "after": after, "limit": limit})
}

func (s *Server) readReconciliationCloses(w http.ResponseWriter, r *http.Request) {
	request := r.Header.Get("X-Request-Id")
	s.domain.RLock()
	defer s.domain.RUnlock()
	workspace, registry, view, ok := s.reconcileRunRead(w, r)
	if !ok {
		return
	}
	records, err := registry.Closes(workspace, view.Spec.ID)
	if err != nil {
		failCode(w, commands.DependencyUnavailable, request)
		return
	}
	closes := []any{}
	for _, record := range records {
		closes = append(closes, map[string]any{"at": intakeTime(record.At), "verdict_as_recorded": record.Verdict, "lines": record.Lines, "explained": record.Explained,
			"residual": record.Residual})
	}
	writeJSON(w, http.StatusOK, request, map[string]any{"run": view.Spec.ID, "evicted": false, "closes": closes, "total": len(closes)})
}

func correctionBody(c reconcile.CorrectionView) map[string]any {
	return map[string]any{"from": c.Correction.From, "to": c.Correction.To, "state": string(c.State), "proposer": c.Proposer, "approver": c.Approver, "closer": c.Closer,
		"closing": c.Closing, "voided": emptied(c.Voided), "proposed": intakeTime(c.Proposed), "decided": intakeTime(c.Decided)}
}

func (s *Server) readReconciliationDocument(w http.ResponseWriter, r *http.Request) {
	request := r.Header.Get("X-Request-Id")
	s.domain.RLock()
	defer s.domain.RUnlock()
	workspace, registry, ok := s.reconcileReader(w, r, "issuer", "account", "document")
	if !ok {
		return
	}
	q := r.URL.Query()
	issuer, account, document := q.Get("issuer"), q.Get("account"), q.Get("document")
	if issuer == "" || account == "" || document == "" {
		failCode(w, commands.InvalidRequest, request)
		return
	}
	current, err := registry.Current(workspace, issuer, account, document)
	if errors.Is(err, reconcile.ErrInvalid) {
		failCode(w, commands.InvalidRequest, request)
		return
	}
	if err != nil {
		failCode(w, commands.UnsupportedCommand, request)
		return
	}
	pending, history, err := registry.Corrections(workspace, issuer, account, document)
	if err != nil {
		failCode(w, commands.DependencyUnavailable, request)
		return
	}
	blockers, err := registry.CorrectionBlockers(workspace, issuer, account, document)
	if err != nil {
		failCode(w, commands.DependencyUnavailable, request)
		return
	}
	runs := []any{}
	for _, held := range current.Runs {
		runs = append(runs, map[string]any{"run": held.ID, "currency": held.Currency, "state": string(held.State), "verdict_as_recorded": held.Verdict})
	}
	done := []any{}
	for _, made := range history {
		done = append(done, correctionBody(made))
	}
	blocking := []any{}
	for _, held := range blockers.Runs {
		blocking = append(blocking, map[string]any{"run": held.Run, "revision": held.Revision, "evicted": held.Evicted, "reasons": emptied(held.Reasons)})
	}
	body := map[string]any{"issuer": issuer, "account": account, "document": document, "current_revision": current.Revision, "current_runs": runs,
		"superseded": map[string]any{"total": current.Superseded.Total, "runs": emptied(current.Superseded.Items)}, "pending_correction": nil, "corrections": done,
		"correction_blockers": map[string]any{"total": blockers.Total, "runs": blocking}, "server_revision": s.Revision()}
	if pending != nil {
		body["pending_correction"] = correctionBody(*pending)
	}
	writeJSON(w, http.StatusOK, request, body)
}

func profileBody(v reconcile.ProfileView) map[string]any {
	bases := []string{}
	for _, basis := range v.Profile.Bases {
		bases = append(bases, string(basis))
	}
	return map[string]any{"version": v.Version, "name": v.Profile.Name, "scope_rule": v.Profile.ScopeRule, "bases": bases, "split_documents": v.Profile.SplitDocuments,
		"price_evidence": v.Profile.PriceEvidence, "provisional": v.Profile.Provisional, "state": string(v.State), "installed": v.Installed, "proposer": v.Proposer,
		"approver": v.Approver, "proposed": intakeTime(v.Proposed), "decided": intakeTime(v.Decided)}
}

func (s *Server) readReconciliationProfile(w http.ResponseWriter, r *http.Request) {
	request := r.Header.Get("X-Request-Id")
	s.domain.RLock()
	defer s.domain.RUnlock()
	workspace, registry, ok := s.reconcileReader(w, r)
	if !ok {
		return
	}
	if workspace != s.bootWorkspace {
		failCode(w, commands.PermissionDenied, request)
		return
	}
	body := map[string]any{"active": nil, "pending": nil, "server_revision": s.Revision()}
	active, err := registry.ActiveProfile()
	switch {
	case err == nil:
		body["active"] = profileBody(active)
	case !errors.Is(err, reconcile.ErrScopeUndetermined):
		failCode(w, commands.DependencyUnavailable, request)
		return
	}
	pending, err := registry.PendingProfile()
	switch {
	case err == nil:
		body["pending"] = profileBody(pending)
	case !errors.Is(err, reconcile.ErrNotFound):
		failCode(w, commands.DependencyUnavailable, request)
		return
	}
	writeJSON(w, http.StatusOK, request, body)
}

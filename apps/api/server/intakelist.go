package server

import (
	"net/http"
	"sort"
	"time"

	"github.com/myblueton-sw/hybrid_billing/modules/commands"
	"github.com/myblueton-sw/hybrid_billing/modules/evidencelink"
	"github.com/myblueton-sw/hybrid_billing/modules/gate"
	"github.com/myblueton-sw/hybrid_billing/modules/intake"
)

func intakeRow(view intake.ArtifactView) map[string]any {
	return map[string]any{"id": view.Spec.ID, "provider": view.Spec.Subject.Provider, "scope": view.Spec.Subject.Scope, "period": view.Spec.Subject.Period,
		"document": view.Spec.Document, "revision": view.Spec.Revision, "role": string(view.Spec.Role), "kind": string(view.Spec.Kind), "state": string(view.State),
		"reasons": append([]string{}, view.Reasons...), "scan": string(view.Spec.Scan), "syntax": string(view.Spec.Syntax), "bodies": string(view.Spec.Bodies),
		"size": view.Spec.Size, "bytes": view.Spec.Bytes, "rows": view.Rows, "unavailable": view.Unavailable, "verified": view.Verification != nil,
		"uploader": view.Spec.Uploader.ID, "uploader_kind": string(view.Spec.Uploader.Kind), "original": view.Spec.Original, "method": view.Spec.Method,
		"collection": view.Spec.Collection, "registered": intakeTime(view.Registered), "changed": intakeTime(view.Changed)}
}

func (s *Server) workspaceArtifacts(workspace string, at *intake.Subject) []intake.ArtifactView {
	var out []intake.ArtifactView
	for _, stored := range s.chargeProducer.intake.StoredArtifacts() {
		if stored.WorkspaceID != workspace {
			continue
		}
		view, err := s.chargeProducer.intake.Artifact(workspace, stored.ID)
		if err == nil && (at == nil || view.Spec.Subject == *at) {
			out = append(out, view)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if !out[i].Registered.Equal(out[j].Registered) {
			return out[i].Registered.After(out[j].Registered)
		}
		return out[i].Spec.ID < out[j].Spec.ID
	})
	return out
}

func (s *Server) readIntakeArtifacts(w http.ResponseWriter, r *http.Request) {
	request := r.Header.Get("X-Request-Id")
	s.domain.RLock()
	defer s.domain.RUnlock()
	workspace, ok := s.intakeReader(w, r, gate.IntakeRights(), "provider", "scope", "period", "after", "limit")
	if !ok {
		return
	}
	after, limit, ok := readWindow(r)
	q := r.URL.Query()
	named := 0
	for _, name := range []string{"provider", "scope", "period"} {
		if q.Get(name) != "" {
			named++
		}
	}
	if !ok || named != 0 && named != 3 {
		failCode(w, commands.InvalidRequest, request)
		return
	}
	var at *intake.Subject
	if named == 3 {
		at = &intake.Subject{WorkspaceID: workspace, Provider: q.Get("provider"), Scope: q.Get("scope"), Period: q.Get("period")}
	}
	views := s.workspaceArtifacts(workspace, at)
	rows := []any{}
	for index := after; index < len(views) && index < after+limit; index++ {
		rows = append(rows, intakeRow(views[index]))
	}
	page := map[string]any{"total": len(views), "after": after, "limit": limit}
	if after+limit < len(views) {
		page["next"] = after + limit
	}
	writeJSON(w, http.StatusOK, request, map[string]any{"revision": s.Revision(), "page": page, "artifacts": rows})
}

func (s *Server) readIntakeProposals(w http.ResponseWriter, r *http.Request) {
	s.domain.RLock()
	defer s.domain.RUnlock()
	workspace, ok := s.intakeReader(w, r, gate.IntakeRights())
	if !ok {
		return
	}
	rows := []any{}
	order := s.intakeBook.order()
	for index := len(order) - 1; index >= 0; index-- {
		p := s.intakeBook.records[order[index]]
		if p.workspace != workspace {
			continue
		}
		rows = append(rows, map[string]any{"proposal": p.id, "kind": p.kind, "artifact": p.artifact, "reason": string(p.reason), "document": p.document,
			"revision": p.revision, "proposer": p.proposer, "state": p.state, "target": intakeProposalTarget + p.id})
	}
	writeJSON(w, http.StatusOK, r.Header.Get("X-Request-Id"), map[string]any{"revision": s.Revision(), "proposals": rows})
}

func intakeListPaths(rights []string, read func(string, string, []string, []any) map[string]any, query func(...string) []any) map[string]any {
	return map[string]any{
		"/intake/artifacts": read("intake_artifacts.list", "artifacts of the caller's workspace, newest first, optionally of one subject (provider, scope and period together); no sums or values", rights,
			query("provider", "scope", "period", "after", "limit")),
		"/intake/proposals": read("intake_proposals.list", "retire and revision-withdraw proposals of the caller's workspace, newest first", rights, []any{}),
	}
}

const (
	sampleScanID    = "sample-scanned-invoice"
	sampleExtractID = "sample-scanned-extraction"
)

func sampleScanBody() []byte {
	return []byte(`{"lines":[{"key":"scan-line-1","locator":"page1:line3","amount":"12.50","currency":"USD"},{"key":"scan-line-2","locator":"page1:line4","amount":"7.25","currency":"USD"}]}`)
}

func (s *Server) seedIntakeExtraction(now time.Time) error {
	p := s.chargeProducer
	contract, err := s.orgs.ContractRevision(s.Workspace(), "sample-contract-01", 2)
	if err != nil {
		return err
	}
	at := intake.Subject{WorkspaceID: s.Workspace(), Provider: contract.ProviderRef, Scope: "sample-acct-01", Period: "2025-12"}
	body := sampleScanBody()
	digest := evidencelink.Digest(body)
	size := int64(len(body))
	scan := intake.Spec{ID: sampleScanID, Subject: at, Document: "sample-scanned-document", Kind: intake.EventKeys, Revision: 1, Bytes: digest, Role: intake.Original,
		Holds: intake.AwaitingExtraction, Size: size, Expanded: size, Location: "synthetic-memory", Scan: intake.Passed, Syntax: intake.Passed, Bodies: intake.Passed,
		Sender: "Synthetic provider", Recipient: "Synthetic customer", OriginalNumber: "SYN-SCAN-0001", StatedTotals: map[string]string{"USD": "19.75"},
		Uploader: intake.Actor{ID: SampleAdmin3, Kind: intake.Human}}
	records := []intake.Record{
		{Key: "scan-line-1", Digest: evidencelink.Digest([]byte("scan-line-1"))[:32], Amount: "12.50", Currency: "USD", Locator: "page1:line3"},
		{Key: "scan-line-2", Digest: evidencelink.Digest([]byte("scan-line-2"))[:32], Amount: "7.25", Currency: "USD", Locator: "page1:line4"},
	}
	extraction := intake.Spec{ID: sampleExtractID, Subject: at, Document: "sample-scanned-document", Kind: intake.EventKeys, Revision: 1, Bytes: digest, Role: intake.Derived,
		Original: sampleScanID, Method: "synthetic-fixture:v1", Chunks: 1, Rows: len(records), Sums: map[string]string{"USD": "19.75"}, Totals: intake.CallerComputed,
		Size: size, Expanded: size, Location: "synthetic-memory", Scan: intake.Passed, Syntax: intake.Passed, Bodies: intake.Passed,
		Extractor: intake.Actor{ID: "extractor-synthetic", Kind: intake.System}}
	if _, _, err := p.intake.Register(scan); err != nil {
		return err
	}
	if _, err := p.keepFile(scan)(body); err != nil {
		return err
	}
	if _, _, err := p.intake.Register(extraction); err != nil {
		return err
	}
	_, err = p.intake.Stage(s.Workspace(), sampleExtractID, 1, records)
	return err
}

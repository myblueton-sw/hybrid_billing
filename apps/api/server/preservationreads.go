package server

import (
	"errors"
	"net/http"
	"slices"
	"sort"
	"strconv"

	"github.com/myblueton-sw/hybrid_billing/modules/commands"
	"github.com/myblueton-sw/hybrid_billing/modules/evidence"
	"github.com/myblueton-sw/hybrid_billing/modules/evidencelink"
	"github.com/myblueton-sw/hybrid_billing/modules/evidencestore"
	"github.com/myblueton-sw/hybrid_billing/modules/gate"
)

const (
	preservationDefaultPage = 50
	productStoreName        = "product"
	productBackend          = "memory"
	keyResponsibility       = "installation"
	productCopy             = "product_copy"
	remoteUnverified        = "unverified"
)

type pageInfo struct {
	Total int `json:"total"`
	After int `json:"after"`
	Limit int `json:"limit"`
	Next  int `json:"next,omitempty"`
}

func paged(total, after, limit int) pageInfo {
	out := pageInfo{Total: total, After: after, Limit: limit}
	if after+limit < total {
		out.Next = after + limit
	}
	return out
}

type preservedBundleRow struct {
	ID        string `json:"bundle_id"`
	State     string `json:"state"`
	Target    string `json:"target"`
	Customer  string `json:"customer"`
	Period    string `json:"period"`
	Current   bool   `json:"current"`
	Retained  string `json:"retained_until"`
	Confirmed string `json:"confirmed_at"`
	Verdict   string `json:"verdict"`
	Rerun     string `json:"rerun,omitempty"`
	Protected bool   `json:"protected"`
	Holds     int    `json:"holds"`
}

type preservedListed struct {
	Total int      `json:"total"`
	Items []string `json:"items"`
}

type preservedBroken struct {
	Role     string `json:"role"`
	Artifact string `json:"artifact"`
	Cause    string `json:"cause"`
	Reason   string `json:"loss_reason,omitempty"`
}

type preservedItemRef struct {
	Role     string `json:"role"`
	Artifact string `json:"artifact"`
}

type preservedGapRef struct {
	ID       string `json:"gap_id"`
	State    string `json:"state"`
	Artifact string `json:"closed_with,omitempty"`
}

type preservedBundleDetail struct {
	preservedBundleRow
	PurgeReason   string             `json:"purge_reason,omitempty"`
	Supersedes    string             `json:"supersedes,omitempty"`
	Correction    string             `json:"correction,omitempty"`
	SupersededBy  string             `json:"superseded_by,omitempty"`
	SupersedeWhy  string             `json:"superseded_reason,omitempty"`
	Shortened     string             `json:"shortened_at,omitempty"`
	ShortenedFrom string             `json:"shortened_from,omitempty"`
	ShortenedBy   []string           `json:"shortened_by,omitempty"`
	Digest        string             `json:"digest"`
	Linked        bool               `json:"links_verified"`
	Counts        map[string]int     `json:"counts"`
	Required      []string           `json:"required_roles"`
	OpenGapRule   string             `json:"open_gap_rule"`
	External      string             `json:"retention_holds,omitempty"`
	HoldIDs       []string           `json:"hold_ids"`
	Broken        []preservedBroken  `json:"broken"`
	BrokenTotal   int                `json:"broken_total"`
	AtRisk        []preservedItemRef `json:"at_risk"`
	AtRiskTotal   int                `json:"at_risk_total"`
	Bound         []preservedGapRef  `json:"bound_gaps"`
	BoundTotal    int                `json:"bound_total"`
	Open          preservedListed    `json:"open_gaps"`
}

type preservedInstanceRow struct {
	Custody       string `json:"custody"`
	Store         string `json:"store"`
	StoreKind     string `json:"store_kind"`
	Lost          bool   `json:"lost"`
	Reason        string `json:"loss_reason,omitempty"`
	VerifiedUntil string `json:"verified_until,omitempty"`
	Verification  string `json:"verification"`
}

type preservedItemRow struct {
	Role       string                 `json:"role"`
	Artifact   string                 `json:"artifact"`
	Version    string                 `json:"version"`
	Digest     string                 `json:"digest"`
	Size       int64                  `json:"size"`
	Marker     string                 `json:"marker,omitempty"`
	State      string                 `json:"state"`
	Restricted bool                   `json:"restricted"`
	Instances  []preservedInstanceRow `json:"instances"`
}

type preservedHoldRow struct {
	ID       string   `json:"hold_id"`
	State    string   `json:"state"`
	Reason   string   `json:"reason"`
	Placer   string   `json:"placer"`
	Bundles  []string `json:"bundles"`
	Customer string   `json:"customer,omitempty"`
	Period   string   `json:"period,omitempty"`
	Released string   `json:"release_reason,omitempty"`
	Pending  string   `json:"release_proposal,omitempty"`
}

type preservedGapRow struct {
	ID       string `json:"gap_id"`
	State    string `json:"state"`
	Customer string `json:"customer"`
	Period   string `json:"period"`
	Role     string `json:"role"`
	Reason   string `json:"reason"`
	Owner    string `json:"owner"`
	Path     string `json:"path"`
	Artifact string `json:"closed_with,omitempty"`
}

type preservedProposalRow struct {
	ID        string `json:"proposal_id"`
	Kind      string `json:"kind"`
	Subject   string `json:"subject"`
	Reason    string `json:"reason,omitempty"`
	State     string `json:"state"`
	Proposer  string `json:"proposer"`
	Approver  string `json:"approver,omitempty"`
	Rationale string `json:"rationale"`
	At        string `json:"proposed_at"`
	Until     string `json:"shorten_until,omitempty"`
	Items     int    `json:"shorten_items,omitempty"`
	Artifact  string `json:"closing_artifact,omitempty"`
}

type preservedStoreRow struct {
	Name         string `json:"name"`
	Kind         string `json:"kind"`
	Backend      string `json:"backend,omitempty"`
	Keys         string `json:"key_responsibility,omitempty"`
	Verification string `json:"verification"`
	Instances    int    `json:"instances"`
	Lost         int    `json:"lost"`
}

func (s *Server) preservationAdmit(w http.ResponseWriter, r *http.Request, action gate.Action, params ...string) (string, bool) {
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
	decision := s.gate.Decide(gate.Answer(answer), ConsoleClient, gate.Request{Action: action, Kind: preservationKind, Fields: []string{preservationField},
		Resource: gate.Resource{WorkspaceID: answer.Workspace()}})
	if !decision.Allowed {
		code := commands.PermissionDenied
		if decision.Code == gate.AuthorityUnavailable {
			code = commands.AuthorityUnavailable
		}
		failCode(w, code, request)
		return "", false
	}
	for name := range r.URL.Query() {
		if !slices.Contains(params, name) {
			failCode(w, commands.InvalidRequest, request)
			return "", false
		}
	}
	if s.preserve == nil {
		failCode(w, commands.DependencyUnavailable, request)
		return "", false
	}
	return answer.Workspace(), true
}

func pageOf(w http.ResponseWriter, r *http.Request) (int, int, bool) {
	after, limit := 0, preservationDefaultPage
	query := r.URL.Query()
	var err error
	if raw := query.Get("after"); query.Has("after") {
		if after, err = strconv.Atoi(raw); err != nil || after < 0 || strconv.Itoa(after) != raw {
			failCode(w, commands.InvalidRequest, r.Header.Get("X-Request-Id"))
			return 0, 0, false
		}
	}
	if raw := query.Get("limit"); query.Has("limit") {
		if limit, err = strconv.Atoi(raw); err != nil || limit < 1 || limit > preservationPage || strconv.Itoa(limit) != raw {
			failCode(w, commands.InvalidRequest, r.Header.Get("X-Request-Id"))
			return 0, 0, false
		}
	}
	return after, limit, true
}

func (s *Server) preservationFailed(w http.ResponseWriter, r *http.Request, err error) {
	request := r.Header.Get("X-Request-Id")
	switch {
	case errors.Is(err, evidence.ErrNotFound):
		failCode(w, commands.UnsupportedCommand, request)
	case errors.Is(err, evidence.ErrInvalid):
		failCode(w, commands.InvalidRequest, request)
	case errors.Is(err, evidence.ErrRejected):
		failCode(w, commands.PrerequisiteFailed, request)
	default:
		failCode(w, commands.DependencyUnavailable, request)
	}
}

func (s *Server) bundleRow(workspace string, v evidence.BundleView) (preservedBundleRow, evidence.Inspection, error) {
	row := preservedBundleRow{ID: v.Spec.ID, State: string(v.State), Target: v.Spec.Target, Customer: v.Spec.Customer, Period: v.Spec.Period, Current: v.Current,
		Retained: stamp(v.Retained), Confirmed: stamp(v.Confirmed), Verdict: string(evidence.Purged), Holds: v.Holds}
	if v.State == evidence.Purged {
		return row, evidence.Inspection{}, nil
	}
	seen, err := s.preserve.registry.Inspect(workspace, v.Spec.ID)
	if err != nil {
		return row, seen, err
	}
	row.Verdict, row.Rerun, row.Protected = seen.Verdict, seen.Rerun, seen.Protected
	return row, seen, nil
}

func (s *Server) listPreservedBundles(w http.ResponseWriter, r *http.Request) {
	s.domain.RLock()
	defer s.domain.RUnlock()
	workspace, ok := s.preservationAdmit(w, r, gate.View, "after", "limit")
	if !ok {
		return
	}
	after, limit, ok := pageOf(w, r)
	if !ok {
		return
	}
	ids, total, err := s.preserve.registry.BundleIDs(workspace, after, limit)
	if err != nil {
		s.preservationFailed(w, r, err)
		return
	}
	rows := []preservedBundleRow{}
	for _, id := range ids {
		v, err := s.preserve.registry.Bundle(workspace, id)
		if err != nil {
			s.preservationFailed(w, r, err)
			return
		}
		row, _, err := s.bundleRow(workspace, v)
		if err != nil {
			s.preservationFailed(w, r, err)
			return
		}
		rows = append(rows, row)
	}
	writeJSON(w, http.StatusOK, r.Header.Get("X-Request-Id"), map[string]any{"page": paged(total, after, limit), "bundles": rows})
}

func (s *Server) readPreservedBundle(w http.ResponseWriter, r *http.Request) {
	s.domain.RLock()
	defer s.domain.RUnlock()
	workspace, ok := s.preservationAdmit(w, r, gate.View)
	if !ok {
		return
	}
	v, err := s.preserve.registry.Bundle(workspace, r.PathValue("id"))
	if err != nil {
		s.preservationFailed(w, r, err)
		return
	}
	row, seen, err := s.bundleRow(workspace, v)
	if err != nil {
		s.preservationFailed(w, r, err)
		return
	}
	out := preservedBundleDetail{preservedBundleRow: row, PurgeReason: string(v.PurgeReason), Supersedes: v.Spec.Supersedes, Correction: string(v.Spec.Correction),
		SupersededBy: v.Superseded.New, SupersedeWhy: string(v.Superseded.Reason), Digest: v.Digest, Linked: v.Spec.Linked != "", Counts: map[string]int{},
		OpenGapRule: string(v.Rules.OpenGaps), External: seen.External, HoldIDs: append([]string{}, seen.Holds...), Broken: []preservedBroken{}, BrokenTotal: seen.BrokenTotal,
		AtRisk: []preservedItemRef{}, AtRiskTotal: seen.AtRiskTotal, Bound: []preservedGapRef{}, BoundTotal: seen.BoundTotal, Open: preservedListed{Total: seen.Open.Total, Items: append([]string{}, seen.Open.Items...)},
		Required: enumValues(v.Rules.Required...)}
	if !v.Shortened.At.IsZero() {
		out.Shortened, out.ShortenedFrom, out.ShortenedBy = stamp(v.Shortened.At), stamp(v.Shortened.Before), []string{v.Shortened.By.Proposer, v.Shortened.By.Approver}
	}
	for role, n := range v.Counts {
		out.Counts[string(role)] = n
	}
	for _, item := range seen.Broken {
		out.Broken = append(out.Broken, preservedBroken{Role: string(item.Role), Artifact: item.Artifact, Cause: item.Cause, Reason: string(item.Reason)})
	}
	for _, item := range seen.AtRisk {
		out.AtRisk = append(out.AtRisk, preservedItemRef{Role: string(item.Role), Artifact: item.Artifact})
	}
	for _, gap := range seen.Bound {
		out.Bound = append(out.Bound, preservedGapRef{ID: gap.ID, State: string(gap.State), Artifact: gap.Artifact})
	}
	writeJSON(w, http.StatusOK, r.Header.Get("X-Request-Id"), out)
}

func (s *Server) instanceRow(workspace string, held evidence.InstanceView) preservedInstanceRow {
	row := preservedInstanceRow{Custody: string(held.Custody.Kind), Lost: held.Lost, Reason: string(held.Reason)}
	if held.Custody.Kind == evidence.Product {
		row.Store, row.StoreKind, row.Verification = productStoreName, productBackend, productCopy
		return row
	}
	row.Verification = remoteUnverified
	if held.Custody.Evidence == "" {
		return row
	}
	row.VerifiedUntil, row.Verification = stamp(held.Custody.VerifiedUntil), held.Assurance
	if verified, err := s.preserve.verifier.Lookup(workspace, held.Custody.Evidence); err == nil {
		row.Store, row.StoreKind = verified.Store, string(verified.Kind)
	}
	return row
}

func (s *Server) listPreservedItems(w http.ResponseWriter, r *http.Request) {
	s.domain.RLock()
	defer s.domain.RUnlock()
	workspace, ok := s.preservationAdmit(w, r, gate.View, "after", "limit")
	if !ok {
		return
	}
	after, limit, ok := pageOf(w, r)
	if !ok {
		return
	}
	reg := s.preserve.registry
	v, err := reg.Bundle(workspace, r.PathValue("id"))
	if err != nil {
		s.preservationFailed(w, r, err)
		return
	}
	rows := []preservedItemRow{}
	total := 0
	if v.State == evidence.Confirmed {
		for _, n := range v.Counts {
			total += n
		}
		items, err := reg.Items(workspace, v.Spec.ID, after, limit)
		if err != nil {
			s.preservationFailed(w, r, err)
			return
		}
		for _, item := range items {
			a, err := reg.Artifact(workspace, item.Artifact)
			if err != nil {
				s.preservationFailed(w, r, err)
				return
			}
			row := preservedItemRow{Role: string(item.Role), Artifact: item.Artifact, Version: a.Spec.Version, Digest: a.Spec.Digest, Size: a.Spec.Size, Marker: string(a.Spec.Marker),
				State: string(a.State), Restricted: a.Restricted, Instances: []preservedInstanceRow{}}
			for _, held := range a.Instances {
				row.Instances = append(row.Instances, s.instanceRow(workspace, held))
			}
			rows = append(rows, row)
		}
	}
	writeJSON(w, http.StatusOK, r.Header.Get("X-Request-Id"), map[string]any{"bundle_id": v.Spec.ID, "page": paged(total, after, limit), "items": rows})
}

func (s *Server) readPreservedCurrent(w http.ResponseWriter, r *http.Request) {
	s.domain.RLock()
	defer s.domain.RUnlock()
	workspace, ok := s.preservationAdmit(w, r, gate.View, "target")
	if !ok {
		return
	}
	target := r.URL.Query().Get("target")
	id, err := s.preserve.registry.Current(workspace, target)
	if err != nil {
		s.preservationFailed(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, r.Header.Get("X-Request-Id"), map[string]string{"target": target, "bundle_id": id})
}

func (s *Server) listPreservedExposed(w http.ResponseWriter, r *http.Request) {
	s.domain.RLock()
	defer s.domain.RUnlock()
	workspace, ok := s.preservationAdmit(w, r, gate.View)
	if !ok {
		return
	}
	out, err := s.preserve.registry.Exposed(workspace)
	if err != nil {
		s.preservationFailed(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, r.Header.Get("X-Request-Id"), map[string]any{"total": out.Total, "complete": out.Total == len(out.Items), "bundles": append([]string{}, out.Items...)})
}

func (s *Server) listPreservedGaps(w http.ResponseWriter, r *http.Request) {
	s.domain.RLock()
	defer s.domain.RUnlock()
	workspace, ok := s.preservationAdmit(w, r, gate.View, "after", "limit")
	if !ok {
		return
	}
	after, limit, ok := pageOf(w, r)
	if !ok {
		return
	}
	gaps, total, err := s.preserve.registry.GapList(workspace, after, limit)
	if err != nil {
		s.preservationFailed(w, r, err)
		return
	}
	rows := []preservedGapRow{}
	for _, g := range gaps {
		rows = append(rows, preservedGapRow{ID: g.Spec.ID, State: string(g.State), Customer: g.Spec.Customer, Period: g.Spec.Period, Role: string(g.Spec.Role), Reason: string(g.Spec.Reason),
			Owner: g.Spec.Owner, Path: g.Spec.Path, Artifact: g.Artifact})
	}
	writeJSON(w, http.StatusOK, r.Header.Get("X-Request-Id"), map[string]any{"page": paged(total, after, limit), "gaps": rows})
}

func (s *Server) listPreservedHolds(w http.ResponseWriter, r *http.Request) {
	s.domain.RLock()
	defer s.domain.RUnlock()
	workspace, ok := s.preservationAdmit(w, r, gate.View, "after", "limit")
	if !ok {
		return
	}
	after, limit, ok := pageOf(w, r)
	if !ok {
		return
	}
	holds, total, err := s.preserve.registry.HoldList(workspace, after, limit)
	if err != nil {
		s.preservationFailed(w, r, err)
		return
	}
	rows := []preservedHoldRow{}
	for _, h := range holds {
		row := preservedHoldRow{ID: h.Spec.ID, State: string(h.State), Reason: h.Spec.Reason, Placer: h.Spec.Placer, Bundles: append([]string{}, h.Spec.Bundles...),
			Customer: h.Spec.Scope.Customer, Period: h.Spec.Scope.Period, Released: string(h.Reason)}
		if pending := s.preserve.book.pending(workspace, proposeRelease, h.Spec.ID); pending != nil {
			row.Pending = pending.id
		}
		rows = append(rows, row)
	}
	writeJSON(w, http.StatusOK, r.Header.Get("X-Request-Id"), map[string]any{"page": paged(total, after, limit), "holds": rows})
}

func (s *Server) listPreservationProposals(w http.ResponseWriter, r *http.Request) {
	s.domain.RLock()
	defer s.domain.RUnlock()
	workspace, ok := s.preservationAdmit(w, r, gate.View, "after", "limit")
	if !ok {
		return
	}
	after, limit, ok := pageOf(w, r)
	if !ok {
		return
	}
	records, total := s.preserve.book.page(workspace, after, limit)
	rows := []preservedProposalRow{}
	for _, p := range records {
		row := preservedProposalRow{ID: p.id, Kind: p.kind, Subject: p.subject, Reason: p.reason, State: p.state, Proposer: p.proposer, Approver: p.approver, Rationale: p.rationale, At: stamp(p.at), Artifact: p.artifact}
		if p.kind == proposeShorten {
			row.Until, row.Items = stamp(p.preview.Until), p.preview.Items
		}
		rows = append(rows, row)
	}
	writeJSON(w, http.StatusOK, r.Header.Get("X-Request-Id"), map[string]any{"page": paged(total, after, limit), "proposals": rows})
}

func (s *Server) listPreservedStores(w http.ResponseWriter, r *http.Request) {
	s.domain.RLock()
	defer s.domain.RUnlock()
	workspace, ok := s.preservationAdmit(w, r, gate.View)
	if !ok {
		return
	}
	reg := s.preserve.registry
	stores := map[string]*preservedStoreRow{productStoreName: {Name: productStoreName, Kind: string(evidence.Product), Backend: productBackend, Keys: keyResponsibility, Verification: productCopy}}
	for after := 0; ; after += preservationPage {
		ids, _, err := reg.ArtifactIDs(workspace, after, preservationPage)
		if err != nil {
			s.preservationFailed(w, r, err)
			return
		}
		if len(ids) == 0 {
			break
		}
		for _, id := range ids {
			a, err := reg.Artifact(workspace, id)
			if err != nil {
				s.preservationFailed(w, r, err)
				return
			}
			for _, held := range a.Instances {
				row := s.instanceRow(workspace, held)
				if row.Store == "" {
					continue
				}
				entry := stores[row.Store]
				if entry == nil {
					entry = &preservedStoreRow{Name: row.Store, Kind: row.StoreKind, Verification: row.Verification}
					stores[row.Store] = entry
				}
				entry.Instances++
				if held.Lost {
					entry.Lost++
				}
			}
		}
	}
	rows := []preservedStoreRow{}
	for _, entry := range stores {
		rows = append(rows, *entry)
	}
	sort.Slice(rows, func(a, b int) bool { return rows[a].Name < rows[b].Name })
	writeJSON(w, http.StatusOK, r.Header.Get("X-Request-Id"), map[string]any{"stores": rows, "remote_assurance": evidencestore.Assurance})
}

func (s *Server) downloadPreservedItem(w http.ResponseWriter, r *http.Request) {
	s.domain.RLock()
	defer s.domain.RUnlock()
	request := r.Header.Get("X-Request-Id")
	workspace, ok := s.preservationAdmit(w, r, gate.Download, "role")
	if !ok {
		return
	}
	reg := s.preserve.registry
	held, err := reg.Download(workspace, r.PathValue("id"), evidence.Kind(r.URL.Query().Get("role")), r.PathValue("artifact"))
	if err != nil {
		s.preservationFailed(w, r, err)
		return
	}
	view, err := reg.Artifact(workspace, held.ID)
	if err != nil {
		s.preservationFailed(w, r, err)
		return
	}
	data, err := s.preserve.bytesOf(view)
	if err != nil || evidencelink.Digest(data) != held.Digest || int64(len(data)) != held.Size {
		failCode(w, commands.DependencyUnavailable, request)
		return
	}
	h := w.Header()
	h.Set("Content-Type", "application/octet-stream")
	h.Set("Content-Disposition", "attachment")
	h.Set("Cache-Control", "no-store")
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Content-Security-Policy", "sandbox; default-src 'none'")
	h.Set("Referrer-Policy", "no-referrer")
	h.Set("X-Request-Id", request)
	h.Set("X-Evidence-Digest", held.Digest)
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(data)
}

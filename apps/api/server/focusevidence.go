package server

import (
	"math/big"
	"net/http"
	"net/url"
	"strconv"
	"time"
)

const (
	focusCommitmentsPath  = "/api/focus-commitments"
	focusMarketplacePath  = "/api/focus-marketplace"
	commitmentProfile     = "commitment-source-evidence-sums-v1"
	marketplaceProfile    = "marketplace-source-evidence-sums-v1"
	commitmentClassified  = "collected-commitment-evidence-only"
	marketplaceClassified = "collected-marketplace-evidence-only"
	focusUnmappedVersion  = "unmapped_version"
	focusEvidenceSource   = "hb-api-normalized-focus"
)

var (
	focusEvidenceLimit = new(big.Int).Exp(big.NewInt(10), big.NewInt(50), nil)
	focusFieldStates   = []string{"source_null", "absent", "blank", focusUnmappedVersion, "invalid_type"}
	commitmentKeys     = focusKeysWith("group", "row_after")
	marketplaceKeys    = focusKeysWith("row")
	commitmentFields   = map[string]any{"id": "CommitmentDiscountId", "name": "CommitmentDiscountName", "type": "CommitmentDiscountType", "category": "CommitmentDiscountCategory",
		"status": "CommitmentDiscountStatus", "charge_category": "ChargeCategory", "charge_class": "ChargeClass", "charge_frequency": "ChargeFrequency"}
	marketplaceFields = map[string]any{"publisher": "PublisherName", "issuer": "InvoiceIssuerName", "description": "ChargeDescription", "category": "ChargeCategory",
		"charge_class": "ChargeClass", "frequency": "ChargeFrequency", "sku": "SkuId", "commitment": "CommitmentDiscountId"}
)

func focusKeysWith(extra ...string) map[string]bool {
	out := map[string]bool{}
	for k := range focusKeys {
		out[k] = true
	}
	for _, k := range extra {
		out[k] = true
	}
	return out
}

func focusEvidenceMapping(profile string, fields map[string]any) string {
	return pyDigest(map[string]any{"profile": profile, "source": focusEvidenceSource, "contract": focusContractDigest(), "mapped_versions": []any{}, "fields": fields})
}

type focusEvidenceView struct {
	q        focusSelection
	source   focusCollected
	scoped   focusScoped
	accounts []*focusAccount
	found    []*focusAccount
}

func (s *Server) focusEvidenceSource(workspace string) (focusCollected, error) {
	if s.chargeProducer == nil {
		return focusCollected{}, errFocusSource
	}
	return s.chargeProducer.focusRows(workspace)
}

func focusEvidenceOf(workspace string, q focusSelection, source focusCollected) (focusEvidenceView, error) {
	scoped, err := focusScopeOf(q, source)
	if err != nil {
		return focusEvidenceView{}, err
	}
	accounts, found := focusAccountsOf(workspace, scoped.selected, q.q)
	return focusEvidenceView{q: q, source: source, scoped: scoped, accounts: accounts, found: found}, nil
}

func (v focusEvidenceView) accountPage() ([]map[string]any, error) {
	if v.q.accountAfter > len(v.found) {
		return nil, focusRefusal{status: http.StatusBadRequest, code: focusPageBad}
	}
	page := []map[string]any{}
	for _, a := range v.found[v.q.accountAfter:min(len(v.found), v.q.accountAfter+focusPage)] {
		page = append(page, map[string]any{"id": a.id, "tenant": a.tenant, "provider": a.provider, "billing_account": a.billing, "sub_account": optionalValue(a.subValue), "rows": len(a.facts)})
	}
	return page, nil
}

func (v focusEvidenceView) envelope(profile, classification, snapshot, mapping string, now time.Time) map[string]any {
	return map[string]any{"schema": 1, "scale": focusScale, "profile": profile, "classification": classification, "financial_authority": false,
		"snapshot": snapshot, "source_snapshot": v.source.snapshot, "mapping_digest": mapping, "company": nil, "versions": v.source.versions,
		"observed_at": now.UTC().Format(time.RFC3339Nano), "selection": focusEvidenceIdentity(v.q), "period_basis": focusPeriodBasis,
		"coverage":        map[string]any{"slices": len(v.source.runs), "finalized_slices": 0, "complete_through": nil, "expectations": focusExpectations},
		"options":         v.scoped.options(),
		"authorized_rows": len(v.source.facts), "row_count": len(v.scoped.selected),
		"account_count": len(v.accounts), "account_matches": len(v.found), "account_after": v.q.accountAfter, "next_account_after": focusNext(v.q.accountAfter, len(v.found))}
}

func focusEvidenceIdentity(q focusSelection) map[string]any {
	return map[string]any{"period": q.period, "provider": q.provider, "account": q.account, "q": q.q}
}

func (s *Server) readFocusCommitments(scope readerScope, target *url.URL) (map[string]any, error) {
	values, err := focusQueryValues(target.RawQuery, commitmentKeys, focusQueryFields+2)
	if err != nil {
		return nil, err
	}
	q, err := focusSelectionFrom(values)
	if err != nil {
		return nil, err
	}
	group, rowAfter, err := commitmentDetail(values, q.pinned)
	if err != nil {
		return nil, err
	}
	source, err := s.focusEvidenceSource(scope.workspace)
	if err != nil {
		return nil, err
	}
	return focusCommitments(scope.workspace, q, group, rowAfter, source, s.clock())
}

func commitmentDetail(values map[string]string, pinned bool) (string, int, error) {
	invalid := focusRefusal{status: http.StatusBadRequest, code: focusRequestBad}
	group, rowText := values["group"], values["row_after"]
	if rowText == "" {
		rowText = "0"
	}
	if group != "" && !focusHex.MatchString(group) || !focusOffset.MatchString(rowText) {
		return "", 0, invalid
	}
	rowAfter, _ := strconv.Atoi(rowText)
	if rowAfter > focusCountCap || rowAfter > 0 && group == "" {
		return "", 0, invalid
	}
	if (group != "" || rowAfter > 0) && !pinned {
		return "", 0, focusRefusal{status: http.StatusConflict, code: focusSnapshotNeed}
	}
	return group, rowAfter, nil
}

func focusCommitments(workspace string, q focusSelection, group string, rowAfter int, source focusCollected, now time.Time) (map[string]any, error) {
	view, err := focusEvidenceOf(workspace, q, source)
	if err != nil {
		return nil, err
	}
	mapping := focusEvidenceMapping(commitmentProfile, commitmentFields)
	snapshot := pyDigest(map[string]any{"profile": commitmentProfile, "mapping": mapping, "source": source.snapshot, "company": nil, "selection": focusEvidenceIdentity(q)})
	if q.pinned && q.snapshot != snapshot {
		return nil, focusRefusal{status: http.StatusConflict, code: focusSnapshotMoved}
	}
	if q.after > 0 {
		return nil, focusRefusal{status: http.StatusBadRequest, code: focusPageBad}
	}
	if group != "" {
		return nil, focusRefusal{status: http.StatusBadRequest, code: focusUnselectable}
	}
	accounts, err := view.accountPage()
	if err != nil {
		return nil, err
	}
	unidentified, err := focusAmountsWithin(view.scoped.selected, focusEvidenceLimit)
	if err != nil {
		return nil, err
	}
	reasons := map[string]any{}
	for _, state := range focusFieldStates {
		reasons[state] = 0
	}
	reasons[focusUnmappedVersion] = len(view.scoped.selected)
	body := view.envelope(commitmentProfile, commitmentClassified, snapshot, mapping, now)
	for k, v := range map[string]any{"identified_rows": 0, "unidentified_rows": len(view.scoped.selected), "group_count": 0, "identified_amounts": []any{},
		"unidentified_amounts": unidentified, "unidentified_reasons": reasons, "groups": []any{}, "after": 0, "next_after": nil, "accounts": accounts, "selected": nil} {
		body[k] = v
	}
	return body, nil
}

func (s *Server) readFocusMarketplace(scope readerScope, target *url.URL) (map[string]any, error) {
	values, err := focusQueryValues(target.RawQuery, marketplaceKeys, focusQueryFields+1)
	if err != nil {
		return nil, err
	}
	q, err := focusSelectionFrom(values)
	if err != nil {
		return nil, err
	}
	row := values["row"]
	if row != "" && !focusHex.MatchString(row) {
		return nil, focusRefusal{status: http.StatusBadRequest, code: focusRequestBad}
	}
	if row != "" && !q.pinned {
		return nil, focusRefusal{status: http.StatusConflict, code: focusSnapshotNeed}
	}
	source, err := s.focusEvidenceSource(scope.workspace)
	if err != nil {
		return nil, err
	}
	return focusMarketplace(scope.workspace, q, row, source, s.clock())
}

func focusMarketplace(workspace string, q focusSelection, row string, source focusCollected, now time.Time) (map[string]any, error) {
	view, err := focusEvidenceOf(workspace, q, source)
	if err != nil {
		return nil, err
	}
	mapping := focusEvidenceMapping(marketplaceProfile, marketplaceFields)
	deliveries := []any{}
	if len(source.runs) > 0 && len(source.versions) != 1 {
		return nil, errFocusSource
	}
	for _, run := range source.runs {
		deliveries = append(deliveries, []any{workspace, focusBatch(run.id), source.versions[0]})
	}
	snapshot := pyDigest(map[string]any{"profile": marketplaceProfile, "mapping": mapping, "source": source.snapshot, "company": nil, "delivery_versions": deliveries,
		"selection": focusEvidenceIdentity(q)})
	if q.pinned && q.snapshot != snapshot {
		return nil, focusRefusal{status: http.StatusConflict, code: focusSnapshotMoved}
	}
	if q.after > 0 {
		return nil, focusRefusal{status: http.StatusBadRequest, code: focusPageBad}
	}
	if row != "" {
		return nil, focusRefusal{status: http.StatusBadRequest, code: focusUnselectable}
	}
	accounts, err := view.accountPage()
	if err != nil {
		return nil, err
	}
	unknown, err := focusAmountsWithin(view.scoped.selected, focusEvidenceLimit)
	if err != nil {
		return nil, err
	}
	body := view.envelope(marketplaceProfile, marketplaceClassified, snapshot, mapping, now)
	for k, v := range map[string]any{"counts": map[string]any{"candidate": 0, "no_difference": 0, "unknown": len(view.scoped.selected)}, "candidate_amounts": []any{},
		"unknown_amounts": unknown, "rows": []any{}, "after": 0, "next_after": nil, "accounts": accounts, "selected": nil} {
		body[k] = v
	}
	return body, nil
}

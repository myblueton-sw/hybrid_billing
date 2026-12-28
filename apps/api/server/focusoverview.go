package server

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"math/big"
	"net/http"
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/myblueton-sw/hybrid_billing/modules/focusread"
	"github.com/myblueton-sw/hybrid_billing/modules/identity"
	"github.com/myblueton-sw/hybrid_billing/modules/normalize"
)

const (
	focusOverviewPath  = "/api/focus-overview"
	focusPage          = 25
	focusCountCap      = 10000
	focusScale         = 18
	focusRowsPage      = 100
	focusQueryBytes    = 8192
	focusQueryFields   = 8
	focusValueBytes    = 4096
	focusSearchRunes   = 128
	focusProviderCap   = 128
	focusPeriodCap     = 120
	focusCurrencyCap   = 64
	focusNameRunes     = 128
	focusTimezone      = "UTC"
	focusUnclassified  = "unclassified"
	focusClassified    = "collected-focus-sample-query-only"
	focusCompanyMap    = "synthetic-sample-authorization"
	focusPeriodBasis   = "charge-start-in-tenant-timezone-no-proration"
	focusExpectations  = "operator-asserted-unverified"
	focusUnavailable   = "collected_unavailable"
	focusRequestBad    = "request_invalid"
	focusSnapshotNeed  = "snapshot_required"
	focusSnapshotMoved = "query_snapshot_changed"
	focusUnselectable  = "selection_unavailable"
	focusPageBad       = "query_page"
)

var (
	focusBases     = []string{"billed_cost", "effective_cost"}
	focusNumbers   = []string{"billed_cost", "effective_cost", "list_cost", "contracted_cost", "consumed_quantity", "pricing_quantity", "list_unit_price", "contracted_unit_price"}
	focusKeys      = map[string]bool{"period": true, "provider": true, "account": true, "basis": true, "q": true, "after": true, "account_after": true, "snapshot": true}
	focusMonth     = regexp.MustCompile(`^[0-9]{4}-(0[1-9]|1[0-2])$`)
	focusHex       = regexp.MustCompile(`^[a-f0-9]{64}$`)
	focusOffset    = regexp.MustCompile(`^[0-9]{1,5}$`)
	focusDecimal   = regexp.MustCompile(`^(-?)([0-9]+)(?:\.([0-9]+))?$`)
	focusLimit     = new(big.Int).Exp(big.NewInt(10), big.NewInt(38), nil)
	errFocusSource = errors.New("a counted FOCUS row cannot be shown exactly")
	errFocusBound  = errors.New("the counted FOCUS rows exceed the overview bounds")
)

type focusRefusal struct {
	status int
	code   string
}

func (e focusRefusal) Error() string { return e.code }

type focusSelection struct {
	period, provider, account, basis, q string
	after, accountAfter                 int
	snapshot                            string
	pinned                              bool
}

func (q focusSelection) identity() map[string]any {
	return map[string]any{"period": q.period, "provider": q.provider, "account": q.account, "basis": q.basis, "q": q.q}
}

type focusFact struct {
	id, run, batch                                   string
	ordinal                                          int
	month, account, provider, billing, currency      string
	sub, service, consumedUnit, pricingUnit          *string
	providerName                                     *string
	billingStart, billingEnd, chargeStart, chargeEnd string
	numbers                                          map[string]*big.Int
}

type focusRun struct {
	id, provider, scope, period, version string
	manifest                             uint64
}

type focusCollected struct {
	runs     []focusRun
	facts    []*focusFact
	versions []string
	snapshot string
}

func (s *Server) readFocusOverview(scope readerScope, target *url.URL) (map[string]any, error) {
	if s.cfg.AWSCostAccount == "" {
		return s.focusOverview(scope.workspace, target)
	}
	if s.cfg.Seed != SeedNone || scope.workspace != s.bootWorkspace || scope.user != s.bootUser || scope.role != string(identity.Administrator) {
		return nil, focusRefusal{http.StatusForbidden, "permission_denied"}
	}
	if target.RawQuery != "" {
		return nil, focusRefusal{http.StatusBadRequest, focusRequestBad}
	}
	summary, e := focusread.ReadConsole(s.cfg.Data, scope.workspace, s.cfg.AWSCostAccount, time.Now())
	if e != nil {
		return nil, focusRefusal{http.StatusServiceUnavailable, "aws_collection_pending"}
	}
	return map[string]any{"classification": "verified-aws-month", "financial_authority": false, "aws_costs": summary}, nil
}

func (s *Server) focusOverview(workspace string, target *url.URL) (map[string]any, error) {
	selection, err := focusSelectionOf(target.RawQuery)
	if err != nil {
		return nil, err
	}
	if s.chargeProducer == nil {
		return nil, errFocusSource
	}
	source, err := s.chargeProducer.focusRows(workspace)
	if err != nil {
		return nil, err
	}
	return focusProject(workspace, selection, source, s.clock())
}

func focusSelectionOf(raw string) (focusSelection, error) {
	values, err := focusQueryValues(raw, focusKeys, focusQueryFields)
	if err != nil {
		return focusSelection{}, err
	}
	return focusSelectionFrom(values)
}

func focusQueryValues(raw string, keys map[string]bool, limit int) (map[string]string, error) {
	invalid := focusRefusal{status: http.StatusBadRequest, code: focusRequestBad}
	values := map[string]string{}
	if len(raw) > focusQueryBytes {
		return nil, invalid
	}
	if raw == "" {
		return values, nil
	}
	fields := strings.Split(raw, "&")
	if len(fields) > limit {
		return nil, invalid
	}
	for _, field := range fields {
		name, value, found := strings.Cut(field, "=")
		if !found {
			return nil, invalid
		}
		key, kerr := url.QueryUnescape(name)
		text, verr := url.QueryUnescape(value)
		if kerr != nil || verr != nil || !keys[key] || len(text) > focusValueBytes || !utf8.ValidString(text) {
			return nil, invalid
		}
		if _, twice := values[key]; twice {
			return nil, invalid
		}
		values[key] = text
	}
	return values, nil
}

func focusSelectionFrom(values map[string]string) (focusSelection, error) {
	invalid := focusRefusal{status: http.StatusBadRequest, code: focusRequestBad}
	or := func(key, fallback string) string {
		if v, ok := values[key]; ok {
			return v
		}
		return fallback
	}
	q := focusSelection{period: or("period", "all"), provider: or("provider", ""), account: or("account", ""), basis: or("basis", "billed_cost"), q: strings.TrimSpace(or("q", ""))}
	if q.period != "all" && !focusMonth.MatchString(q.period) {
		return focusSelection{}, invalid
	}
	if !contains(focusBases, q.basis) || utf8.RuneCountInString(q.q) > focusSearchRunes || q.account != "" && !focusHex.MatchString(q.account) {
		return focusSelection{}, invalid
	}
	for _, offset := range []struct {
		key  string
		into *int
	}{{"after", &q.after}, {"account_after", &q.accountAfter}} {
		text := or(offset.key, "0")
		if !focusOffset.MatchString(text) {
			return focusSelection{}, invalid
		}
		n, _ := strconv.Atoi(text)
		if n > focusCountCap {
			return focusSelection{}, invalid
		}
		*offset.into = n
	}
	q.snapshot, q.pinned = values["snapshot"]
	if q.pinned && !focusHex.MatchString(q.snapshot) {
		return focusSelection{}, invalid
	}
	if (q.after > 0 || q.accountAfter > 0) && !q.pinned {
		return focusSelection{}, focusRefusal{status: http.StatusConflict, code: focusSnapshotNeed}
	}
	return q, nil
}

func (p *normalizedCharges) focusRows(workspace string) (focusCollected, error) {
	live, _, err := p.normal.RunIDs(workspace)
	if err != nil {
		return focusCollected{}, err
	}
	versions := map[string]bool{}
	out := focusCollected{versions: []string{}, facts: []*focusFact{}}
	digest := sha256.New()
	digest.Write([]byte(pyCanonical([]any{"hb-api-focus-overview", 1, workspace}) + "\n"))
	for _, id := range live {
		view, err := p.normal.Run(workspace, id)
		if err != nil {
			return focusCollected{}, err
		}
		mapping := view.Spec.Mapping
		if view.State != normalize.Closed || !focusVersion(mapping.SourceVersion) || mapping.Target != p.targetFor(mapping.SourceVersion).ID {
			continue
		}
		effective, err := p.normal.Effective(workspace, normalize.CountKey{Provider: mapping.Provider, Scope: view.Spec.Input.Scope, Period: view.Spec.Input.Period, Target: mapping.Target})
		if err != nil {
			return focusCollected{}, err
		}
		if effective.Run != id || effective.Standing != normalize.Counted {
			continue
		}
		version := p.targetFor(mapping.SourceVersion).Subset.Version
		versions[version] = true
		if mapping.SourceVersion == focusUsage15 {
			digest.Write([]byte(usage15Mapping()))
		}
		run := focusRun{version: version, id: id, provider: mapping.Provider, scope: view.Spec.Input.Scope, period: view.Spec.Input.Period, manifest: view.Spec.Input.Manifest}
		out.runs = append(out.runs, run)
		digest.Write([]byte(pyCanonical([]any{"run", run.id, run.provider, run.scope, run.period, strconv.FormatUint(run.manifest, 10)}) + "\n"))
		read := 0
		for {
			page, err := p.normal.Rows(workspace, id, read, focusRowsPage)
			if err != nil {
				return focusCollected{}, err
			}
			if len(page.Rows) == 0 {
				break
			}
			for _, row := range page.Rows {
				read++
				if len(out.facts) >= focusCountCap {
					return focusCollected{}, errFocusBound
				}
				fact, err := focusFactOf(workspace, run, read, row)
				if err != nil {
					return focusCollected{}, err
				}
				out.facts = append(out.facts, fact)
				digest.Write([]byte(pyCanonical(fact.detail()) + "\n"))
			}
		}
		if read != view.Normal {
			return focusCollected{}, errFocusSource
		}
	}
	out.versions = sortedKeys(versions)
	out.snapshot = hex.EncodeToString(digest.Sum(nil))
	return out, nil
}

func focusFactOf(workspace string, run focusRun, ordinal int, row normalize.OutRow) (*focusFact, error) {
	value := func(name string) (string, bool) {
		cell, ok := row.Cells[name]
		return cell.Text, ok && cell.State == normalize.Value
	}
	optional := func(name string) *string {
		if text, ok := value(name); ok {
			return &text
		}
		return nil
	}
	instant := func(name string) (time.Time, string, bool) {
		text, ok := value(name)
		if !ok {
			return time.Time{}, "", false
		}
		at, err := time.Parse(time.RFC3339Nano, text)
		if err != nil {
			return time.Time{}, "", false
		}
		return at.UTC(), at.UTC().Format(time.RFC3339Nano), true
	}
	billing, okBilling := value("billing_account_id")
	currency, okCurrency := value("billing_currency")
	charged, chargeStart, okStart := instant("charge_period_start")
	_, chargeEnd, okEnd := instant("charge_period_end")
	_, billingStart, okBillingStart := instant("billing_period_start")
	_, billingEnd, okBillingEnd := instant("billing_period_end")
	if !okBilling || !okCurrency || !validCurrencyCode(currency) || !okStart || !okEnd || !okBillingStart || !okBillingEnd || ordinal > 99999 {
		return nil, errFocusSource
	}
	fact := &focusFact{run: run.id, batch: focusBatch(run.id), ordinal: ordinal, month: charged.Format("2006-01"), provider: run.provider, billing: billing, currency: currency,
		sub: optional("sub_account_id"), service: optional("service_name"), consumedUnit: optional("consumed_unit"), pricingUnit: optional("pricing_unit"),
		providerName: optional("service_provider_name"),
		billingStart: billingStart, billingEnd: billingEnd, chargeStart: chargeStart, chargeEnd: chargeEnd, numbers: map[string]*big.Int{}}
	for _, name := range focusNumbers {
		text, ok := value(name)
		if !ok {
			continue
		}
		n, err := focusCoefficient(text)
		if err != nil {
			return nil, err
		}
		fact.numbers[name] = n
	}
	fact.account = pyDigest([]any{workspace, fact.provider, fact.billing, optionalValue(fact.sub)})
	fact.id = pyDigest([]any{run.id, ordinal, workspace})
	return fact, nil
}

func focusBatch(run string) string {
	if len(run) <= 64 {
		return run
	}
	sum := sha256.Sum256([]byte(run))
	return hex.EncodeToString(sum[:])
}

func focusCoefficient(text string) (*big.Int, error) {
	parts := focusDecimal.FindStringSubmatch(text)
	if parts == nil || len(text) > 128 || len(parts[3]) > focusScale {
		return nil, errFocusSource
	}
	n, ok := new(big.Int).SetString(parts[2]+parts[3]+strings.Repeat("0", focusScale-len(parts[3])), 10)
	if !ok {
		return nil, errFocusSource
	}
	if parts[1] == "-" {
		n.Neg(n)
	}
	if !focusFits(n) {
		return nil, errFocusSource
	}
	return n, nil
}

func focusFits(n *big.Int) bool {
	return new(big.Int).Abs(n).Cmp(focusLimit) < 0
}

func optionalValue(v *string) any {
	if v == nil {
		return nil
	}
	return *v
}

func sortedKeys(set map[string]bool) []string {
	out := make([]string, 0, len(set))
	for k := range set {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

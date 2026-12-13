package server

import (
	"errors"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/myblueton-sw/hybrid_billing/modules/closing"
	"github.com/myblueton-sw/hybrid_billing/modules/commands"
	"github.com/myblueton-sw/hybrid_billing/modules/identity"
)

const (
	customerPage         = 50
	customerCursorDomain = "customers-list"

	periodFromQuery     = "query"
	periodFromUnclosed  = "newest_unclosed_run"
	periodFromNewest    = "newest_run"
	periodFromClock     = "clock_month"
	typeFromProfile     = "profile_default"
	typeFromQuery       = "query"
	customerUnavailable = "unavailable"
)

var (
	errCustomerQuery    = errors.New("customer query is invalid")
	errCustomerNotFound = errors.New("customer does not exist in this workspace")
)

type customerState struct {
	State  string `json:"state"`
	Reason string `json:"reason"`
}

type customerRunRead struct {
	Cycle  string `json:"cycle"`
	Status string `json:"status"`
}

type customerListRow struct {
	ID            string            `json:"id"`
	Name          string            `json:"name"`
	Type          string            `json:"type"`
	Parent        string            `json:"parent,omitzero"`
	LegalEntity   string            `json:"legal_entity"`
	Accounts      *customerAccounts `json:"accounts,omitempty"`
	Charge        *[]customerMoney  `json:"charge,omitempty"`
	ChargeAbsent  string            `json:"charge_absent,omitzero"`
	ChangeAbsent  string            `json:"change_absent,omitzero"`
	Status        string            `json:"status,omitzero"`
	OpenInquiries customerState     `json:"open_inquiries"`
	NextAction    *customerNextRead `json:"next_action"`
	contracts     []*contractMeta
	ordered       [2]string
}

type customerListBody struct {
	Schema       int               `json:"schema"`
	ReadOnly     bool              `json:"read_only"`
	Profile      *string           `json:"profile"`
	Period       string            `json:"period"`
	PeriodSource string            `json:"period_source"`
	Run          *customerRunRead  `json:"run"`
	Types        []string          `json:"types"`
	TypeSource   string            `json:"type_source"`
	AmountBasis  string            `json:"amount_basis"`
	Matched      int               `json:"matched"`
	Customers    []customerListRow `json:"customers"`
	Next         string            `json:"next,omitzero"`
	AccountScan  customerScanRead  `json:"account_scan"`
	Omitted      []string          `json:"omitted_sections"`
}

type customerCursor struct {
	Workspace, Period, Query, Type, Name, ID string
}

type customerQuery struct {
	period, source, q, kind, after string
	types                          []string
	typeSource                     string
}

func (s *Server) customerRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/customers", s.customerRead(false))
	mux.HandleFunc("GET /api/v1/customers/{id}", s.customerRead(true))
}

func customerQueryOf(values url.Values, detail bool) (customerQuery, bool) {
	allowed := map[string]bool{"period": true}
	if !detail {
		allowed["q"], allowed["type"], allowed["after"] = true, true, true
	}
	for name, list := range values {
		if !allowed[name] || len(list) != 1 {
			return customerQuery{}, false
		}
	}
	out := customerQuery{period: values.Get("period"), q: values.Get("q"), kind: values.Get("type"), after: values.Get("after")}
	if values.Has("period") && !closingPeriodForm.MatchString(out.period) {
		return customerQuery{}, false
	}
	if len(out.q) > orgSearchBytes || !utf8.ValidString(out.q) || values.Has("after") && out.after == "" {
		return customerQuery{}, false
	}
	if values.Has("type") && customerTypeSets[out.kind] == nil {
		return customerQuery{}, false
	}
	return out, true
}

func (s *Server) customerPeriod(workspace string, q *customerQuery, now time.Time) error {
	if q.period != "" {
		q.source = periodFromQuery
		return nil
	}
	ids, err := s.closing.registry.Cycles(workspace)
	if err != nil {
		return err
	}
	periods := []string{}
	for _, id := range ids {
		v, err := s.closing.registry.CycleOf(workspace, id)
		if err != nil {
			return err
		}
		periods = append(periods, v.Cycle.Period)
	}
	sort.Sort(sort.Reverse(sort.StringSlice(periods)))
	for _, period := range periods {
		if !s.closing.closed(workspace, closingCyclePrefix+period) {
			q.period, q.source = period, periodFromUnclosed
			return nil
		}
	}
	if len(periods) > 0 {
		q.period, q.source = periods[0], periodFromNewest
		return nil
	}
	q.period, q.source = now.Format("2006-01"), periodFromClock
	return nil
}

func (s *Server) customerTypes(workspace string, q *customerQuery) *string {
	profile := s.workspaceProfile(workspace)
	if q.kind != "" {
		q.types, q.typeSource = customerTypeSets[q.kind], typeFromQuery
		return profile
	}
	key := customerExternal
	if profile != nil {
		key = customerProfileDefault[*profile]
	}
	q.types, q.typeSource = customerTypeSets[key], typeFromProfile
	return profile
}

func (s *Server) customerList(workspace string, answer identity.Answer, q customerQuery, now time.Time) (customerListBody, error) {
	profile := s.customerTypes(workspace, &q)
	if err := s.customerPeriod(workspace, &q, now); err != nil {
		return customerListBody{}, err
	}
	rights := s.customerRights(answer)
	book, err := s.customerBookOf(workspace)
	if err != nil {
		return customerListBody{}, err
	}
	wanted := map[string]bool{}
	for _, t := range q.types {
		wanted[t] = true
	}
	matched := []customerListRow{}
	for _, party := range book.parties {
		if !wanted[party.kind] || !matchesSearch(party.id, party.name, q.q) {
			continue
		}
		matched = append(matched, customerListRow{ID: party.id, Name: party.name, Type: party.kind, Parent: party.parent, LegalEntity: party.entity,
			ordered: [2]string{strings.ToLower(party.name), party.id}, contracts: book.contracts[party.id], OpenInquiries: customerState{State: customerUnavailable, Reason: customerCasesPending}})
	}
	sort.Slice(matched, func(a, b int) bool {
		if matched[a].ordered[0] != matched[b].ordered[0] {
			return matched[a].ordered[0] < matched[b].ordered[0]
		}
		return matched[a].ordered[1] < matched[b].ordered[1]
	})
	start := 0
	if q.after != "" {
		var cursor customerCursor
		if !s.openQueryToken(customerCursorDomain, q.after, &cursor) || cursor.Workspace != workspace || cursor.Period != q.period || cursor.Query != q.q || cursor.Type != q.kind {
			return customerListBody{}, errCustomerQuery
		}
		start = sort.Search(len(matched), func(i int) bool {
			o := matched[i].ordered
			return o[0] > cursor.Name || o[0] == cursor.Name && o[1] > cursor.ID
		})
	}
	end := min(start+customerPage, len(matched))
	page := matched[start:end]
	body := customerListBody{Schema: 1, ReadOnly: true, Profile: profile, Period: q.period, PeriodSource: q.source, Types: q.types, TypeSource: q.typeSource, AmountBasis: billRunAmountRule,
		Matched: len(matched), Customers: []customerListRow{}, AccountScan: customerScanRead{Scanned: book.accounts.scanned, Stopped: book.accounts.stopped, Budget: customerAccountScan}, Omitted: rights.omitted()}
	if end < len(matched) {
		last := matched[end-1]
		next, ok := s.sealQueryToken(customerCursorDomain, customerCursor{Workspace: workspace, Period: q.period, Query: q.q, Type: q.kind, Name: last.ordered[0], ID: last.ordered[1]})
		if !ok {
			return customerListBody{}, errCustomerQuery
		}
		body.Next = next
	}
	if !rights.money {
		body.Customers = append(body.Customers, page...)
		return body, nil
	}
	current, err := s.customerPeriodOf(workspace, q.period, now, nil)
	if err != nil {
		return customerListBody{}, err
	}
	if current.exists {
		body.Run = &customerRunRead{Cycle: current.cycle, Status: current.status}
	}
	onPage := map[string]bool{}
	for _, row := range page {
		for _, m := range row.contracts {
			onPage[m.id] = true
		}
	}
	previous, err := s.customerPeriodOf(workspace, billRunPrior(q.period), now, onPage)
	if err != nil {
		return customerListBody{}, err
	}
	for _, row := range page {
		facts, err := s.customerChargeFactsOf(workspace, row.ID, q.period, row.contracts)
		if err != nil {
			return customerListBody{}, err
		}
		accounts := book.accountsOf(row.ID, q.period, facts)
		summary := accounts.summary()
		row.Accounts = &summary
		figures, err := customerMoneyOf(current, previous, row.ID)
		if err != nil {
			return customerListBody{}, err
		}
		row.Charge, row.ChargeAbsent, row.ChangeAbsent = figures.charge, figures.chargeAbsent, figures.changeAbsent
		row.Status = customerStatusOf(current, current.rows[row.ID])
		row.NextAction = customerNextOf(current, row.ID, row.contracts, current.rows[row.ID])
		body.Customers = append(body.Customers, row)
	}
	return body, nil
}

func (s *Server) customerRead(detail bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		request := r.Header.Get("X-Request-Id")
		s.domain.Lock()
		defer s.domain.Unlock()
		_, answer, ok := s.admitted(w, r)
		if !ok {
			return
		}
		q, valid := customerQueryOf(r.URL.Query(), detail)
		if !valid {
			failCode(w, commands.InvalidRequest, request)
			return
		}
		if s.orgs == nil || s.rels == nil || !s.closingUsable() || s.faulty("organizations") {
			failCode(w, commands.DependencyUnavailable, request)
			return
		}
		now := s.clock().UTC().Round(0)
		var body any
		var err error
		if detail {
			body, err = s.customerDetail(answer.Workspace(), answer, r.PathValue("id"), q, now)
		} else {
			body, err = s.customerList(answer.Workspace(), answer, q, now)
		}
		switch {
		case errors.Is(err, errCustomerNotFound):
			failCode(w, commands.UnsupportedCommand, request)
		case errors.Is(err, errCustomerQuery), errors.Is(err, closing.ErrInvalid):
			failCode(w, commands.InvalidRequest, request)
		case err != nil:
			failCode(w, commands.DependencyUnavailable, request)
		default:
			writeJSON(w, http.StatusOK, request, body)
		}
	}
}

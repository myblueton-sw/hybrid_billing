package server

import (
	"errors"
	"net/http"
	"sort"
	"strconv"
	"strings"

	"github.com/myblueton-sw/hybrid_billing/modules/commands"
	"github.com/myblueton-sw/hybrid_billing/modules/webhooks"
)

type deliveriesPage struct {
	Revision     string        `json:"revision"`
	ServerTime   string        `json:"server_time"`
	Subscription string        `json:"subscription"`
	Order        string        `json:"order"`
	RowsCanMove  bool          `json:"rows_can_move"`
	Deliveries   []deliveryRow `json:"deliveries"`
	Next         string        `json:"next"`
	Total        int           `json:"total"`
}

func needsAction(d webhooks.DeliveryView) bool { return d.Kind == webhooks.KindDead || d.Hold != "" }

func (s *Server) listDeliveries(w http.ResponseWriter, r *http.Request) {
	request := r.Header.Get("X-Request-Id")
	s.domain.RLock()
	defer s.domain.RUnlock()
	_, answer, reader, ok := s.admitIntegrations(w, r)
	if !ok {
		return
	}
	after, limit, valid := deliveryMark{}, shownDeliveries, true
	values := r.URL.Query()
	for name, given := range values {
		switch {
		case len(given) != 1 || given[0] == "":
			valid = false
		case name == "after":
			mark, ok := deliveryMarkOf(given[0])
			after, valid = mark, valid && ok
		case name == "limit":
			n, err := strconv.Atoi(given[0])
			limit, valid = n, valid && err == nil && n >= 1 && n <= shownDeliveries && strconv.Itoa(n) == given[0]
		case name != "subscription":
			valid = false
		}
	}
	if !valid || values.Get("subscription") == "" {
		failCode(w, commands.InvalidRequest, request)
		return
	}
	if !reader.any(channelRights) {
		failCode(w, commands.PermissionDenied, request)
		return
	}
	if s.faulty("integrations-read") {
		failCode(w, commands.DependencyUnavailable, request)
		return
	}
	var e *subscriptionEntry
	if answer.Workspace() == s.bootWorkspace {
		e = s.integ.subscription(values.Get("subscription"))
	}
	state := ""
	if e != nil {
		v, err := s.subscriptionOf(e.id)
		switch {
		case errors.Is(err, webhooks.ErrNotFound):
			e = nil
		case err != nil:
			failCode(w, commands.DependencyUnavailable, request)
			return
		}
		state = v.State
	}
	if e == nil {
		failCode(w, commands.InvalidRequest, request)
		return
	}
	all, err := s.deliveriesFor(e.id, reader)
	if err != nil {
		failCode(w, commands.DependencyUnavailable, request)
		return
	}
	page := deliveriesPage{Revision: s.Revision(), ServerTime: stamp(reader.now), Subscription: e.id, Order: requirementsOrder, RowsCanMove: true}
	var listed []webhooks.DeliveryView
	listed, page.Total, page.Next = othersAfter(all, after, limit)
	page.Deliveries = s.deliveryRows(listed, state, reader)
	writeJSON(w, http.StatusOK, request, page)
}

type deliveryMark struct {
	sequence uint64
	id       string
}

func markOf(d webhooks.DeliveryView) deliveryMark { return deliveryMark{d.Sequence, d.ID} }

func (m deliveryMark) String() string { return strconv.FormatUint(m.sequence, 10) + "." + m.id }

func (m deliveryMark) before(d webhooks.DeliveryView) bool {
	return m.sequence < d.Sequence || m.sequence == d.Sequence && m.id < d.ID
}

func deliveryMarkOf(text string) (deliveryMark, bool) {
	seq, id, found := strings.Cut(text, ".")
	n, err := strconv.ParseUint(seq, 10, 64)
	if !found || err != nil || strconv.FormatUint(n, 10) != seq || !validWorkspace(id) {
		return deliveryMark{}, false
	}
	return deliveryMark{n, id}, true
}

func inRecordedOrder(all []webhooks.DeliveryView) []webhooks.DeliveryView {
	sorted := append([]webhooks.DeliveryView{}, all...)
	sort.SliceStable(sorted, func(i, j int) bool { return markOf(sorted[i]).before(sorted[j]) })
	return sorted
}

func othersInOrder(all []webhooks.DeliveryView) []webhooks.DeliveryView {
	others := []webhooks.DeliveryView{}
	for _, d := range inRecordedOrder(all) {
		if !needsAction(d) {
			others = append(others, d)
		}
	}
	return others
}

func othersAfter(all []webhooks.DeliveryView, after deliveryMark, limit int) ([]webhooks.DeliveryView, int, string) {
	others := othersInOrder(all)
	listed, remaining := []webhooks.DeliveryView{}, false
	for _, d := range others {
		if after != (deliveryMark{}) && !after.before(d) {
			continue
		}
		if len(listed) < limit {
			listed = append(listed, d)
		} else {
			remaining = true
			break
		}
	}
	if remaining {
		return listed, len(others), markOf(listed[len(listed)-1]).String()
	}
	return listed, len(others), ""
}

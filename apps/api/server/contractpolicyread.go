package server

import (
	"crypto/sha256"
	"encoding/hex"
	"maps"
	"net/http"
	"slices"
	"strconv"
	"strings"

	"github.com/myblueton-sw/hybrid_billing/modules/commands"
	"github.com/myblueton-sw/hybrid_billing/modules/contracts"
)

const (
	contractRowsMax     = 100
	contractRowsDefault = 50
)

type contractRowsQuery struct {
	limit  int
	mark   string
	offset int
	at     string
}

func parseContractRows(r *http.Request, extra ...string) (contractRowsQuery, string) {
	q := contractRowsQuery{limit: contractRowsDefault}
	values := r.URL.Query()
	for _, name := range slices.Sorted(maps.Keys(values)) {
		given := values[name]
		if name != "limit" && name != "after" && !slices.Contains(extra, name) || len(given) != 1 || given[0] == "" {
			return q, name
		}
	}
	if raw := values.Get("limit"); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n < 1 || n > contractRowsMax || strconv.Itoa(n) != raw {
			return q, "limit"
		}
		q.limit = n
	}
	if raw := values.Get("after"); raw != "" {
		mark, count, found := strings.Cut(raw, ".")
		n, err := strconv.Atoi(count)
		if !found || len(mark) != 16 || err != nil || n < 1 || strconv.Itoa(n) != count {
			return q, "after"
		}
		q.mark, q.offset = mark, n
	}
	q.at = values.Get("at")
	return q, ""
}

func contractRowsMark(kind, contract, at, revision string) string {
	sum := sha256.Sum256([]byte(strings.Join([]string{"contract-rows-1", kind, contract, at, revision}, "\n")))
	return hex.EncodeToString(sum[:])[:16]
}

func pageRows[T any](rows []T, q contractRowsQuery, mark string) ([]T, string, bool) {
	if q.mark != "" && (q.mark != mark || q.offset > len(rows)) {
		return nil, "", false
	}
	end := min(q.offset+q.limit, len(rows))
	next := ""
	if end < len(rows) {
		next = mark + "." + strconv.Itoa(end)
	}
	return rows[q.offset:end], next, true
}

type policyVersionRow struct {
	From      string `json:"from"`
	Until     string `json:"until"`
	Days      string `json:"day_basis"`
	Suspended string `json:"suspended"`
	Remainder string `json:"remainder"`
	GraceDays int    `json:"grace_days"`
	Cycle     string `json:"billing_cycle"`
	InForce   bool   `json:"in_force"`
}

type contractPolicyPage struct {
	Revision string             `json:"revision"`
	Contract string             `json:"contract"`
	Today    string             `json:"today"`
	At       string             `json:"at"`
	Sequence uint64             `json:"contract_sequence"`
	Voided   bool               `json:"voided"`
	InForce  *policyVersionRow  `json:"in_force"`
	Count    int                `json:"count"`
	Versions []policyVersionRow `json:"versions"`
	Next     string             `json:"next"`
}

func policyVersionRows(versions []contracts.Policy, at contracts.Day) ([]policyVersionRow, *policyVersionRow) {
	rows := []policyVersionRow{}
	var current *policyVersionRow
	for i, p := range versions {
		row := policyVersionRow{From: p.From.String(), Days: string(p.Days), Suspended: string(p.Suspended), Remainder: string(p.Remainder), GraceDays: p.GraceDays,
			Cycle: string(p.Cycle)}
		if i+1 < len(versions) {
			row.Until = versions[i+1].From.String()
		}
		row.InForce = !at.Before(p.From) && (row.Until == "" || at.Before(versions[i+1].From))
		rows = append(rows, row)
		if row.InForce {
			held := row
			current = &held
		}
	}
	return rows, current
}

func (s *Server) readContractPolicy(w http.ResponseWriter, r *http.Request) {
	request := r.Header.Get("X-Request-Id")
	q, bad := parseContractRows(r, "at")
	if bad != "" {
		failRead(w, commands.InvalidRequest, request, bad)
		return
	}
	s.domain.RLock()
	defer s.domain.RUnlock()
	_, answer, ok := s.admitted(w, r)
	if !ok {
		return
	}
	m := s.contracts.get(answer.Workspace(), r.PathValue("id"))
	if m == nil {
		failCode(w, commands.UnsupportedCommand, request)
		return
	}
	today := contractToday(s.clock())
	at := today
	if q.at != "" {
		day, valid := parseContractDay(q.at)
		if !valid {
			failRead(w, commands.InvalidRequest, request, "at")
			return
		}
		at = day
	}
	if _, code := s.contractViewerRights(answer); code != "" {
		failCode(w, code, request)
		return
	}
	v, err := s.contractRead(m.workspace, m.id, at)
	if err != nil {
		failCode(w, commands.DependencyUnavailable, request)
		return
	}
	revision := s.Revision()
	all, current := policyVersionRows(v.policies, at)
	rows, next, fresh := pageRows(all, q, contractRowsMark("policy", m.id, at.String(), revision))
	if !fresh {
		failRead(w, commands.RevisionConflict, request, "after")
		return
	}
	writeJSON(w, http.StatusOK, request, contractPolicyPage{Revision: revision, Contract: m.id, Today: today.String(), At: at.String(), Sequence: v.seq,
		Voided: len(v.events) == 0, InForce: current, Count: len(all), Versions: rows, Next: next})
}

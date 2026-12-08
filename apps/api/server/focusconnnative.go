package server

import (
	"net/http"
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/myblueton-sw/hybrid_billing/modules/focusconn"
)

const (
	focusConnectionsPath    = "/api/focus-connections"
	connectionsProfile      = "retained-focus-connections-v1"
	connectionsSemantic     = "exploratory-query-only"
	connectionsObservedForm = "2006-01-02T15:04:05.999999Z07:00"
)

var (
	connectionViews        = map[string]bool{"connections": true, "capabilities": true, "security": true, "diagnostics": true}
	connectionCapabilities = map[string]any{"connections": "fully-owned-registrations-only", "capability_evidence": "registration-only",
		"provider_authentication": receiptsUnconnected, "diagnostics": receiptsUnconnected}
	connectionName    = regexp.MustCompile(`^[a-z][a-z0-9_-]{0,63}$`)
	connectionVersion = regexp.MustCompile(`^[0-9]{1,2}\.[0-9]{1,2}$`)
)

func (scope readerScope) connectionScope() map[string]any {
	auth := pyDigest(map[string]any{"profile": connectionsProfile, "source": receiptsSource, "actor": scope.user, "audience": receiptsAudience, "members": []any{scope.workspace}})
	revision := pyDigest(map[string]any{"auth_scope": auth, "role": scope.role, "epoch": strconv.FormatUint(scope.epoch, 10),
		"membership_version": strconv.FormatUint(scope.membership, 10), "grant": []any{ReaderKind, ReaderField, "view"}})
	return map[string]any{"audience": receiptsAudience, "member_count": 1, "auth_scope": auth, "permission_revision": revision}
}

func (s *Server) readFocusConnections(scope readerScope, target *url.URL) (map[string]any, error) {
	values, err := focusQueryValues(target.RawQuery, receiptKeys, receiptsQueryFields)
	if err != nil {
		return nil, err
	}
	invalid := focusRefusal{status: http.StatusBadRequest, code: focusRequestBad}
	view, query, afterText := values["view"], values["q"], values["after"]
	if _, given := values["view"]; !given {
		view = "connections"
	}
	if afterText == "" {
		afterText = "0"
	}
	if !connectionViews[view] || !receiptQuery.MatchString(query) || !receiptAfter.MatchString(afterText) {
		return nil, invalid
	}
	after, _ := strconv.Atoi(afterText)
	if after > receiptRowsCap {
		return nil, invalid
	}
	snapshot, pinned := values["snapshot"]
	revision, revised := values["permission_revision"]
	if pinned && !focusHex.MatchString(snapshot) || revised && !focusHex.MatchString(revision) {
		return nil, invalid
	}
	if pinned != revised || after > 0 && !pinned {
		return nil, focusRefusal{status: http.StatusConflict, code: focusSnapshotNeed}
	}
	if s.chargeProducer == nil || s.chargeProducer.focus.target.Subset == nil || s.focusConns == nil || s.focusConns.failed.Load() {
		return nil, errFocusSource
	}
	now := s.clock()
	records, err := focusConnectionRecords(scope.workspace, s.chargeProducer.focus.target.Subset.Version, s.focusConns.store.List(scope.workspace, now), now)
	if err != nil {
		return nil, err
	}
	return focusConnectionsBody(scope, view, query, after, values, records, now)
}

func focusConnectionRecords(workspace, version string, views []focusconn.View, now time.Time) ([]map[string]any, error) {
	out := []map[string]any{}
	for _, v := range views {
		c := v.Connection
		start, err := time.Parse("2006-01", c.WindowStart)
		if err != nil || c.Workspace != workspace || c.Target != focusTarget || c.Grain != focusconn.GrainMonth || !connectionName.MatchString(c.ID) ||
			len(c.Domains) < 1 || len(c.Domains) > receiptRowsCap || c.Lateness < 0 || c.Lateness > focusconn.MaxLatenessSeconds ||
			c.Replacements < 1 || c.Replacements > focusconn.MaxReplacementLimit || !connectionVersion.MatchString(version) {
			return nil, errFocusSource
		}
		current := time.Date(now.UTC().Year(), now.UTC().Month(), 1, 0, 0, 0, 0, time.UTC)
		end := current.AddDate(0, 1, 0)
		if !end.After(start) {
			end = start.AddDate(0, 1, 0)
		}
		out = append(out, map[string]any{"id": pyDigest(map[string]any{"profile": connectionsProfile, "source": receiptsSource, "workspace": workspace, "connection": c.ID}),
			"connection": c.ID, "focus_version": version, "grain": c.Grain, "window_start": start.Format(focusWindowLayout), "window_end": end.Format(focusWindowLayout),
			"registered_domains": strconv.Itoa(len(c.Domains)), "semantic_profile": connectionsSemantic, "allowed_lateness_seconds": strconv.FormatInt(c.Lateness, 10),
			"replacement_limit": strconv.Itoa(c.Replacements)})
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i]["connection"].(string) < out[j]["connection"].(string) })
	return out, nil
}

func focusConnectionsBody(scope readerScope, view, query string, after int, values map[string]string, records []map[string]any, now time.Time) (map[string]any, error) {
	body := scope.connectionScope()
	supported := view == "connections" || view == "capabilities"
	listed := []any{}
	if supported {
		for _, record := range records {
			if strings.HasPrefix(record["id"].(string), query) || strings.HasPrefix(record["connection"].(string), query) {
				listed = append(listed, record)
			}
		}
	}
	if len(listed) > receiptRowsCap {
		return nil, focusRefusal{status: http.StatusBadRequest, code: focusUnselectable}
	}
	var total any
	if supported {
		total = len(listed)
	}
	snapshot := pyDigest(map[string]any{"profile": connectionsProfile, "permission_revision": body["permission_revision"], "view": view, "q": query,
		"capabilities": connectionCapabilities, "total": total, "records": listed})
	if pinned, ok := values["snapshot"]; ok && (pinned != snapshot || values["permission_revision"] != body["permission_revision"]) {
		return nil, focusRefusal{status: http.StatusConflict, code: focusSnapshotMoved}
	}
	if after > len(listed) || !supported && after > 0 {
		return nil, focusRefusal{status: http.StatusBadRequest, code: focusPageBad}
	}
	page := listed[after:min(len(listed), after+focusPage)]
	var next any
	if len(page) == focusPage && after+focusPage < len(listed) {
		next = after + focusPage
	}
	capabilities := map[string]any{}
	for k, v := range connectionCapabilities {
		capabilities[k] = v
	}
	for k, v := range map[string]any{"schema": 1, "profile": connectionsProfile, "read_only": true, "financial_authority": false, "commands": receiptsUnconnected,
		"view": view, "selection": map[string]any{"q": query, "after": after}, "snapshot": snapshot, "observed_at": now.UTC().Format(connectionsObservedForm),
		"total": total, "next_after": next, "capabilities": capabilities, "records": page} {
		body[k] = v
	}
	return body, nil
}

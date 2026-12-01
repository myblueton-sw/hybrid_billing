package server

import (
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/myblueton-sw/hybrid_billing/modules/commands"
)

func TestNormalizationRunListIsWorkspaceScoped(t *testing.T) {
	w := intakeSetup(t)
	w.published(t)
	w.expect(t, "a run", w.run(w.a, nz(normalizationRunKind), normalizeTarget, w.runFields("list-1")), http.StatusOK, "")
	w.expect(t, "a second run", w.run(w.b, nz(normalizationRunKind), normalizeTarget, w.runFields("list-2")), http.StatusOK, "")
	all := w.get(w.a, "/api/v1/normalization/runs")
	if all.status != http.StatusOK || !strings.Contains(all.raw, `"run":"list-1"`) || !strings.Contains(all.raw, `"run":"list-2"`) || all.body["revision"] != w.s.Revision() ||
		!strings.Contains(all.raw, fmt.Sprintf(`"sync":{"mib":%d,"rows":%d}`, w.s.cfg.Access.NormalizeSyncMiB, w.s.cfg.Access.NormalizeSyncRows)) ||
		!strings.Contains(all.raw, `"opener":"`+SampleAdmin2+`"`) {
		t.Fatalf("all runs: %s", all.raw)
	}
	query := "?provider=" + url.QueryEscape(w.provider) + "&scope=sample-acct-01&period=2026-08"
	one := w.get(w.a, "/api/v1/normalization/runs"+query)
	if listed, _ := one.body["runs"].([]any); one.status != http.StatusOK || len(listed) != 2 {
		t.Errorf("one subject: %s", one.raw)
	}
	none := w.get(w.a, "/api/v1/normalization/runs?provider=x&scope=y&period=2026-01")
	if listed, _ := none.body["runs"].([]any); none.status != http.StatusOK || len(listed) != 0 {
		t.Errorf("another subject: %s", none.raw)
	}
	paged := w.get(w.a, "/api/v1/normalization/runs"+query+"&limit=1")
	if page, _ := paged.body["page"].(map[string]any); paged.status != http.StatusOK || fmt.Sprint(page["next"]) != "1" {
		t.Errorf("paging: %s", paged.raw)
	}
	w.expect(t, "a partial subject", w.get(w.a, "/api/v1/normalization/runs?provider=x"), http.StatusUnprocessableEntity, string(commands.InvalidRequest))
	w.expect(t, "a limit over the page", w.get(w.a, "/api/v1/normalization/runs?limit=101"), http.StatusUnprocessableEntity, string(commands.InvalidRequest))
	w.expect(t, "an unknown parameter", w.get(w.a, "/api/v1/normalization/runs?x=1"), http.StatusUnprocessableEntity, string(commands.InvalidRequest))
	w.expect(t, "a member", w.get(w.m, "/api/v1/normalization/runs"), http.StatusForbidden, string(commands.PermissionDenied))
	w.expect(t, "no CSRF token", w.do(http.MethodGet, "/api/v1/normalization/runs", "", func(r *http.Request) { r.AddCookie(w.a.cookie) }), http.StatusForbidden, CodeCSRF)
}

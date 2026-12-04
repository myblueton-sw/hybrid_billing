package server

import (
	"encoding/json"
	"net/http"
	"os"
	"strings"
	"testing"

	"github.com/myblueton-sw/hybrid_billing/modules/formula"
)

func TestFormulaReadsShowSetRevisionDigestAndEpochInTheSessionWorkspaceOnly(t *testing.T) {
	w := formulaSetup(t, func(c *Config) { c.Access.FormulaWorkspaces = 2 })
	ws := w.s.Workspace()
	ok(t, "the draft", w.run(w.a, fc(formulaDraft), formulaTarget, draftFields("pricing", 1, "2")))
	ok(t, "the check", w.run(w.b, fc(formulaCheck), formulaTarget, revisionFields("pricing", 1)))
	ok(t, "a second set", w.run(w.a, fc(formulaDraft), formulaTarget, draftFields("other", 1, "3")))
	w.s.domain.Lock()
	err := w.s.formulaWrite("tester", "test", func(r *formula.Registry) error {
		if _, err := r.Draft("elsewhere-ws", "elsewhere", 1, "author", formulaSet(t, "2")); err != nil {
			return err
		}
		return errOf(r.RecordImpact(ws, "pricing", 1, "worker", formulaImpact(0, 5)))
	})
	w.s.domain.Unlock()
	if err != nil {
		t.Fatal(err)
	}
	routes := []string{}
	source, _ := os.ReadFile("formulareads.go")
	for _, line := range strings.Split(string(source), "\n") {
		if _, after, found := strings.Cut(line, `"GET /api/v1`); found {
			routes = append(routes, after[:strings.Index(after, `"`)])
		}
	}
	documented := formulaReadPaths()
	doc, err := w.s.Document()
	w.must(err)
	var listed map[string]any
	w.must(json.Unmarshal(doc, &listed))
	if len(routes) != 4 || len(documented) != 4 {
		t.Fatalf("routes %v", routes)
	}
	for _, route := range routes {
		if documented[route] == nil || listed["x-reads"].(map[string]any)[route] == nil {
			t.Errorf("%s is not documented", route)
		}
	}
	sets := w.get(w.a, "")
	list := sets.body["sets"].([]any)
	first := list[1].(map[string]any)
	if sets.status != http.StatusOK || len(list) != 2 || first["set"] != "pricing" || first["active_revision"] != 0.0 || first["epoch"] != 0.0 || first["revisions"] != 1.0 ||
		sets.body["next"] != "" {
		t.Fatalf("sets %d %s", sets.status, sets.raw)
	}
	if page := w.get(w.a, "?limit=1"); page.body["next"] != "other" || len(page.body["sets"].([]any)) != 1 {
		t.Fatalf("a page %s", page.raw)
	}
	if page := w.get(w.a, "?after=other"); len(page.body["sets"].([]any)) != 1 {
		t.Fatalf("after %s", page.raw)
	}
	set := w.get(w.a, "/pricing")
	if set.status != http.StatusOK || set.body["set"] != "pricing" || set.body["epoch"] != 0.0 || len(set.body["revisions"].([]any)) != 1 {
		t.Fatalf("set %s", set.raw)
	}
	revision := w.get(w.a, "/pricing/revisions/1")
	body := revision.body
	impact := body["impact"].(map[string]any)
	rights := body["viewer_rights"].(map[string]any)
	if revision.status != http.StatusOK || body["set"] != "pricing" || body["revision"] != 1.0 || body["state"] != formula.StateImpactRecorded || len(body["digest"].(string)) != 64 ||
		body["epoch"] != 0.0 || !strings.Contains(body["print"].(string), "mul(var(cost), num(2))") || body["author"] != SampleAdmin || body["checked_by"] != SampleAdmin2 ||
		body["profile"] != "formula-prelaunch" || impact["listed"] != 5.0 || impact["current"] != true || impact["recorded_by"] != "worker" || len(rights) != 4 ||
		rights["author_formulas"] != true || rights["activate_formulas"] != true {
		t.Fatalf("revision %s", revision.raw)
	}
	if third := w.get(w.c, "/pricing/revisions/1"); third.status != http.StatusOK || third.body["viewer_rights"].(map[string]any)["author_formulas"] != false {
		t.Fatalf("a third administrator %s", third.raw)
	}
	page := w.get(w.a, "/pricing/revisions/1/impact?limit=2&after=2")
	differences := page.body["differences"].([]any)
	if page.status != http.StatusOK || len(differences) != 2 || differences[0].(map[string]any)["subject"] != "c-3" || differences[0].(map[string]any)["label"] != "would_differ" ||
		page.body["next"] != "4" || page.body["digest"] != body["digest"] || page.body["epoch"] != 0.0 {
		t.Fatalf("impact %s", page.raw)
	}
	if last := w.get(w.a, "/pricing/revisions/1/impact?after=4"); len(last.body["differences"].([]any)) != 1 || last.body["next"] != "" {
		t.Fatalf("the last page %s", last.raw)
	}
	for path, want := range map[string]int{
		"?limit=0": 422, "?limit=101": 422, "?after=a%20b": 422, "/pricing?after=-1": 422, "/pricing/revisions/x": 422, "/pricing/revisions/01": 422,
		"?workspace=other": 422, "/pricing/revisions/1/impact?limit=x": 422, "/pricing/revisions/1/impact?limit=101": 422, "/pricing?limit=101": 422, "/other/revisions/1/impact": 404, "/pricing/revisions/9": 404,
	} {
		if got := w.get(w.a, path); got.status != want {
			t.Errorf("%s: %d %s", path, got.status, got.raw)
		}
	}
	for _, path := range []string{"", "/pricing", "/pricing/revisions/1", "/pricing/revisions/1/impact"} {
		if got := w.get(w.m, path); got.status != http.StatusForbidden || got.body["code"] != "permission_denied" {
			t.Errorf("a member reads %s: %d %s", path, got.status, got.raw)
		}
	}
	for _, suffix := range []string{"", "/revisions/1", "/revisions/1/impact"} {
		elsewhere, missing := w.get(w.a, "/elsewhere"+suffix), w.get(w.a, "/missing"+suffix)
		elsewhere.raw, missing.raw = fxRequestID.ReplaceAllString(elsewhere.raw, ""), fxRequestID.ReplaceAllString(missing.raw, "")
		if elsewhere.status != http.StatusNotFound || elsewhere.raw != missing.raw || elsewhere.status != missing.status {
			t.Errorf("another workspace's set%s differs from a missing one: %d %s / %d %s", suffix, elsewhere.status, elsewhere.raw, missing.status, missing.raw)
		}
	}
}

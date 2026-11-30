package server

import (
	"encoding/json"
	"fmt"
	"net/http"
	"sort"
	"strings"
	"testing"

	"github.com/myblueton-sw/hybrid_billing/modules/commands"
	"github.com/myblueton-sw/hybrid_billing/modules/evidence"
	"github.com/myblueton-sw/hybrid_billing/modules/evidencestore"
	"github.com/myblueton-sw/hybrid_billing/modules/gate"
)

func (f world) preservationRead(a actor, path string) reply {
	f.t.Helper()
	return f.do("GET", "/api/v1/preservation/"+path, "", func(r *http.Request) {
		if a.cookie != nil {
			r.AddCookie(a.cookie)
		}
		r.Header.Set(csrfHeader, a.csrf)
	})
}

func bodyKeys(body map[string]any) string {
	names := []string{}
	for name := range body {
		names = append(names, name)
	}
	sort.Strings(names)
	return strings.Join(names, ",")
}

func secretsOf(t *testing.T, f world, p *preservation, workspace string) []string {
	t.Helper()
	out := []string{"secret-bytes-", f.s.cfg.Data, "installation:", "evidence-remote", `"location"`, `"receipt"`, "key_unavailable"}
	ids, _, err := p.registry.ArtifactIDs(workspace, 0, preservationPage)
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range ids {
		v, err := p.registry.Artifact(workspace, id)
		if err != nil {
			t.Fatal(err)
		}
		for _, held := range v.Instances {
			out = append(out, held.Custody.Location)
			if held.Custody.Receipt != "" {
				out = append(out, held.Custody.Receipt)
			}
			if held.Custody.Evidence != "" {
				out = append(out, held.Custody.Evidence)
			}
		}
	}
	return out
}

func productInstances(t *testing.T, p *preservation, workspace string) int {
	t.Helper()
	n := 0
	for after := 0; ; after += preservationPage {
		ids, _, err := p.registry.ArtifactIDs(workspace, after, preservationPage)
		if err != nil {
			t.Fatal(err)
		}
		if len(ids) == 0 {
			return n
		}
		for _, id := range ids {
			v, _ := p.registry.Artifact(workspace, id)
			for _, held := range v.Instances {
				if held.Custody.Kind == evidence.Product {
					n++
				}
			}
		}
	}
}

func remoteWorld(t *testing.T) (world, *preservation) {
	t.Helper()
	f, p := preservedWorld(t)
	remote, err := p.openRemote(evidencestore.LocalFS, "fixture-store")
	if err != nil {
		t.Fatal(err)
	}
	remoteResult(t, p, remote, SampleWorkspace, "far-result")
	keepBundle(t, p, SampleWorkspace, "b2", "ft-two", f.s.clock().AddDate(0, 6, 0), func(s *evidence.BundleSpec) {
		s.Customer = "customer-2"
		for index := range s.Items {
			if s.Items[index].Role == evidence.Result {
				s.Items[index].Artifact = "far-result"
			}
		}
	})
	return f, p
}

func TestPreservationReadsShowOneWorkspaceWithoutSecrets(t *testing.T) {
	f, p := remoteWorld(t)
	root := f.as(AdminLogin)
	secrets := append(secretsOf(t, f, p, SampleWorkspace), secretsOf(t, f, p, otherSpace)...)
	reads := map[string]reply{}
	for _, path := range []string{"bundles", "bundles/b1", "bundles/b2/items", "current?target=ft-one", "exposed", "gaps", "holds", "proposals", "stores"} {
		got := f.preservationRead(root, path)
		if got.status != 200 {
			t.Fatalf("%s: %s", path, got.raw)
		}
		reads[path] = got
		for _, secret := range secrets {
			if strings.Contains(got.raw, secret) {
				t.Errorf("%s exposes %q: %s", path, secret, got.raw)
			}
		}
		for _, wide := range []string{"workspaces", "tombstones", "restrictions", "budget", "locations", otherSpace, "ob1", "loose-x"} {
			if strings.Contains(got.raw, wide) {
				t.Errorf("%s shows %q: %s", path, wide, got.raw)
			}
		}
	}
	list := reads["bundles"].body
	if page := list["page"].(map[string]any); whole(page["total"]) != 2 || len(list["bundles"].([]any)) != 2 {
		t.Errorf("bundles %s", reads["bundles"].raw)
	}
	row := list["bundles"].([]any)[0].(map[string]any)
	if bodyKeys(row) != "bundle_id,confirmed_at,current,customer,holds,period,protected,rerun,retained_until,state,target,verdict" || row["verdict"] != evidence.Held || row["current"] != true {
		t.Errorf("bundle row %v", row)
	}
	detail := reads["bundles/b1"].body
	if detail["verdict"] != evidence.Held || detail["links_verified"] != false || detail["digest"] == "" || len(detail["required_roles"].([]any)) != 7 {
		t.Errorf("detail %s", reads["bundles/b1"].raw)
	}
	items := reads["bundles/b2/items"].body
	if whole(items["page"].(map[string]any)["total"]) != 7 {
		t.Errorf("items %s", reads["bundles/b2/items"].raw)
	}
	remote := 0
	for _, raw := range items["items"].([]any) {
		item := raw.(map[string]any)
		if bodyKeys(item) != "artifact,digest,instances,restricted,role,size,state,version" && bodyKeys(item) != "artifact,digest,instances,marker,restricted,role,size,state,version" {
			t.Errorf("item keys %s", bodyKeys(item))
		}
		for _, held := range item["instances"].([]any) {
			instance := held.(map[string]any)
			switch instance["custody"] {
			case "remote":
				remote++
				if instance["verification"] != "declared, not enforced" || instance["store"] != "fixture-store" || instance["store_kind"] != "local_fs" || instance["verified_until"] == "" {
					t.Errorf("remote instance %v", instance)
				}
			default:
				if instance["verification"] != productCopy || instance["store"] != productStoreName || instance["store_kind"] != productBackend {
					t.Errorf("product instance %v", instance)
				}
			}
		}
	}
	if remote != 1 {
		t.Errorf("remote instances %d", remote)
	}
	stores := reads["stores"].body["stores"].([]any)
	if len(stores) != 2 || stores[0].(map[string]any)["name"] != "fixture-store" || stores[0].(map[string]any)["verification"] != "declared, not enforced" || whole(stores[0].(map[string]any)["instances"]) != 1 {
		t.Errorf("stores %s", reads["stores"].raw)
	}
	if product := stores[1].(map[string]any); product["key_responsibility"] != keyResponsibility || product["backend"] != productBackend || whole(product["instances"]) != productInstances(t, p, SampleWorkspace) {
		t.Errorf("product store %v", product)
	}
	if reads["current?target=ft-one"].body["bundle_id"] != "b1" {
		t.Errorf("current %s", reads["current?target=ft-one"].raw)
	}
	before := reads["stores"].raw
	otherRemote, err := p.openRemote(evidencestore.Synthetic, "other-store")
	if err != nil {
		t.Fatal(err)
	}
	remoteResult(t, p, otherRemote, otherSpace, "far-other")
	keepBundle(t, p, otherSpace, "ob2", "ft-other-2", f.s.clock().AddDate(1, 0, 0))
	if again := f.preservationRead(root, "stores"); again.raw != before {
		t.Errorf("another workspace's artifacts changed this workspace's stores %s", again.raw)
	}
	if again := f.preservationRead(root, "bundles"); whole(again.body["page"].(map[string]any)["total"]) != 2 {
		t.Errorf("another workspace's bundle counted %s", again.raw)
	}
}

func TestPreservationReadsAreScopedAndRefused(t *testing.T) {
	f, p := preservedWorld(t)
	root := f.as(AdminLogin)
	for _, path := range []string{"bundles/ob1", "bundles/ob1/items", "bundles/missing", "current?target=ft-other", "bundles/ob1/items/ob1-result/download?role=result"} {
		f.code(t, path, f.preservationRead(root, path), 404, string(commands.UnsupportedCommand))
	}
	for _, path := range []string{"bundles?workspace=" + otherSpace, "bundles?limit=0", "bundles?limit=101", "bundles?after=-1", "bundles?after=01", "stores?after=1", "gaps?limit=x"} {
		f.code(t, path, f.preservationRead(root, path), 422, string(commands.InvalidRequest))
	}
	for name, a := range map[string]actor{"no view": f.as(Admin3Login), "a member": f.withMember()} {
		for _, path := range []string{"bundles", "bundles/b1", "stores", "bundles/b1/items/b1-result/download?role=result"} {
			f.code(t, name+" "+path, f.preservationRead(a, path), 403, string(commands.PermissionDenied))
		}
	}
	f.code(t, "no session", f.preservationRead(actor{}, "bundles"), 401, string(commands.Unauthenticated))
	if got := f.preservationRead(root, "bundles?limit=1"); whole(got.body["page"].(map[string]any)["next"]) != 0 || len(got.body["bundles"].([]any)) != 1 {
		t.Errorf("one page %s", got.raw)
	}
	keepBundle(t, p, SampleWorkspace, "b0", "ft-zero", f.s.clock().AddDate(1, 0, 0))
	first := f.preservationRead(root, "bundles?limit=1")
	second := f.preservationRead(root, "bundles?after=1&limit=1")
	if whole(first.body["page"].(map[string]any)["next"]) != 1 || first.body["bundles"].([]any)[0].(map[string]any)["bundle_id"] != "b0" ||
		second.body["bundles"].([]any)[0].(map[string]any)["bundle_id"] != "b1" {
		t.Errorf("paging %s %s", first.raw, second.raw)
	}
}

func TestPreservationDownloadChecksTheRightAndTheStateEachTime(t *testing.T) {
	f, p := preservedWorld(t)
	root := f.as(AdminLogin)
	got := f.preservationRead(root, "bundles/b1/items/b1-result/download?role=result")
	if got.status != 200 || got.raw != "secret-bytes-"+SampleWorkspace+"-b1-result" || got.header.Get("Content-Type") != "application/octet-stream" || got.header.Get("Cache-Control") != "no-store" ||
		got.header.Get("Content-Disposition") != "attachment" || got.header.Get("X-Content-Type-Options") != "nosniff" || got.header.Get("Content-Security-Policy") != "sandbox; default-src 'none'" {
		t.Fatalf("download %d %v %s", got.status, got.header, got.raw)
	}
	view, err := p.registry.Artifact(SampleWorkspace, "b1-result")
	if err != nil || got.header.Get("X-Evidence-Digest") != view.Spec.Digest {
		t.Fatalf("digest header %v", err)
	}
	f.code(t, "the wrong role", f.preservationRead(root, "bundles/b1/items/b1-result/download?role=engine"), 404, string(commands.UnsupportedCommand))
	f.code(t, "no role", f.preservationRead(root, "bundles/b1/items/b1-result/download"), 422, string(commands.InvalidRequest))
	if _, err := p.registry.ReportLoss(SampleWorkspace, "b1-result", evidence.Product, view.Instances[0].Custody.Location, evidence.Corrupted); err != nil {
		t.Fatal(err)
	}
	f.code(t, "an item not held", f.preservationRead(root, "bundles/b1/items/b1-result/download?role=result"), 422, string(commands.PrerequisiteFailed))
	if got := f.preservationRead(root, "bundles/b1/items/b1-engine/download?role=engine"); got.status != 200 {
		t.Fatalf("a held item %s", got.raw)
	}
	for _, g := range f.s.admin.Grants() {
		if g.SubjectID == SampleAdmin && g.Terms.Kind == preservationKind && g.Terms.Action == gate.Download && !g.Closed {
			f.must(f.s.admin.RevokeGrant(g.ID, g.Version))
		}
	}
	f.code(t, "the download right revoked", f.preservationRead(root, "bundles/b1/items/b1-engine/download?role=engine"), 403, string(commands.PermissionDenied))
	if got := f.preservationRead(root, "bundles/b1"); got.status != 200 || got.body["verdict"] != evidence.Broken {
		t.Fatalf("view stays with a broken verdict %s", got.raw)
	}
}

func TestPreservationOpenAPIEntriesAreAdditive(t *testing.T) {
	f := setup(t, SeedSample).ready()
	raw, err := f.s.Document()
	if err != nil {
		t.Fatal(err)
	}
	var doc map[string]any
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	reads := doc["x-reads"].(map[string]any)
	for _, path := range []string{"/preservation/bundles", "/preservation/bundles/{id}", "/preservation/bundles/{id}/items", "/preservation/bundles/{id}/items/{artifact}/download",
		"/preservation/current", "/preservation/exposed", "/preservation/gaps", "/preservation/holds", "/preservation/proposals", "/preservation/stores"} {
		entry, ok := reads[path].(map[string]any)
		if !ok {
			t.Errorf("no read entry for %s", path)
			continue
		}
		get := entry["get"].(map[string]any)
		action := map[bool]string{true: "download", false: "view"}[strings.HasSuffix(path, "/download")]
		if get["x-action"] != action || get["x-kind"] != preservationKind || !strings.Contains(fmt.Sprint(get["x-scope"]), "404") || get["responses"].(map[string]any)["404"] == nil {
			t.Errorf("%s: %v", path, get)
		}
	}
	for _, path := range []string{"/identity/users", "/jobs/{id}", "/contracts", "/licenses"} {
		if reads[path] == nil {
			t.Errorf("an existing read entry %s is gone", path)
		}
	}
	paths := doc["paths"].(map[string]any)
	for _, d := range f.s.preservationDefinitions() {
		if paths["/commands/"+d.ID] == nil {
			t.Errorf("no command entry for %s", d.ID)
		}
	}
	if paths["/commands/financial_charge.request"].(map[string]any)["post"].(map[string]any)["x-correction"] == nil {
		t.Error("the correction entry is gone")
	}
	extra := doc["x-preservation"].(map[string]any)
	if !strings.Contains(fmt.Sprint(extra["x-within"]), "boot workspace") || !strings.Contains(fmt.Sprint(extra["x-two-person"]), "preservation.approve") {
		t.Errorf("x-preservation %v", extra)
	}
	text := string(raw)
	for _, word := range []string{"key_unavailable", "key rotation", "recover the key", "lost key"} {
		if strings.Contains(text, word) {
			t.Errorf("the document mentions %q", word)
		}
	}
	if !strings.Contains(text, "declared, not enforced") {
		t.Error("the document does not show declared, not enforced")
	}
}

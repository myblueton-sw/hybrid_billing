package server

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/myblueton-sw/hybrid_billing/modules/inputauthority"
)

type nonSample struct {
	world
	a, g, b      actor
	gUser, bUser string
}

func nonSampleWorld(t *testing.T) nonSample {
	t.Helper()
	f := setup(t, SeedNone).ready()
	a := f.firstAdmin("first@example.invalid")
	gUser, g := noneSecondAdmin(f, a, "governor@example.invalid")
	bUser, b := noneSecondAdmin(f, a, "operator@example.invalid")
	return nonSample{world: f, a: a, g: g, b: b, gUser: gUser, bUser: bUser}
}

func (n nonSample) cmd(a actor, command, target string, fields map[string]string) reply {
	n.t.Helper()
	if fields == nil {
		fields = map[string]string{}
	}
	k := keys.Add(1)
	body, _ := json.Marshal(map[string]any{"request_id": fmt.Sprintf("ns-%d", k), "target_id": target, "idempotency_key": fmt.Sprintf("ns-key-%d", k),
		"expected_revision": n.s.Revision(), "rationale": "synthetic reason", "body": fields})
	return n.call(command, string(body), a.cookie, a.csrf)
}

func (n nonSample) respond(a actor, nomination, digest, decision string) reply {
	n.t.Helper()
	body, _ := json.Marshal(map[string]string{"nomination": nomination, "digest": digest, "decision": decision})
	r := httptest.NewRequest(http.MethodPost, "/api/v1/me/governor/respond", strings.NewReader(string(body)))
	r.Host = "127.0.0.1:8820"
	r.Header.Set("Origin", "http://127.0.0.1:5173")
	if a.cookie != nil {
		r.AddCookie(a.cookie)
	}
	r.Header.Set(csrfHeader, a.csrf)
	rec := httptest.NewRecorder()
	n.s.respondGovernor(rec, r)
	raw, _ := io.ReadAll(rec.Body)
	out := reply{status: rec.Code, header: rec.Header(), raw: string(raw)}
	_ = json.Unmarshal(raw, &out.body)
	return out
}

func (n nonSample) nominate(a actor, nominee string) reply {
	n.t.Helper()
	return n.cmd(a, governorNominate, nominee, nil)
}

func (n nonSample) governor(t *testing.T) {
	t.Helper()
	got := n.nominate(n.a, n.gUser)
	if got.status != 200 {
		t.Fatalf("nominate %s", got.raw)
	}
	if accepted := n.respond(n.g, field(got, "nomination"), field(got, "digest"), "accept"); accepted.status != 200 || accepted.body["state"] != "accepted" {
		t.Fatalf("accept %s", accepted.raw)
	}
}

func (n nonSample) pathTimes(days int) map[string]string {
	now := n.s.clock()
	return map[string]string{"not_before": now.Format(time.RFC3339Nano), "not_after": now.Add(time.Duration(days) * 24 * time.Hour).Format(time.RFC3339Nano)}
}

func (n nonSample) twoPerson(t *testing.T, namespace string, proposer, approver actor, id, capability string, fields map[string]string) string {
	t.Helper()
	fields["capability"] = capability
	verb := "propose_console"
	if fields["recipient"] != "" {
		verb = "propose_human"
	}
	proposed := n.cmd(proposer, namespace+"."+verb, id, fields)
	if proposed.status != 200 || field(proposed, "state") != inputauthority.Pending {
		t.Fatalf("%s %s %s", namespace, verb, proposed.raw)
	}
	approved := n.cmd(approver, namespace+".approve", id, map[string]string{"digest": field(proposed, "digest")})
	if approved.status != 200 || field(approved, "state") != inputauthority.Applied {
		t.Fatalf("%s approve %s", namespace, approved.raw)
	}
	return field(approved, "grant")
}

func (n nonSample) ceiling(t *testing.T, namespace, capability string) string {
	t.Helper()
	days := 30
	if namespace == "input_authority" {
		days = 1
	}
	return n.twoPerson(t, namespace, n.a, n.g, "ceiling-"+capability, capability, n.pathTimes(days))
}

func (n nonSample) human(t *testing.T, namespace, capability, ceiling, recipient string) string {
	t.Helper()
	fields := n.pathTimes(30)
	if namespace == "input_authority" {
		fields = n.pathTimes(1)
	}
	fields["recipient"], fields["ceiling"] = recipient, ceiling
	return n.twoPerson(t, namespace, n.a, n.g, "human-"+capability+"-"+recipient, capability, fields)
}

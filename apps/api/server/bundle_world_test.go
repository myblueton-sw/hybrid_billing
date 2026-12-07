package server

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"testing"

	"github.com/myblueton-sw/hybrid_billing/modules/decisionledger"
	"github.com/myblueton-sw/hybrid_billing/modules/gate"
)

type bundleWorld struct {
	world
	a, b, m      actor
	bUser, mUser string
}

func noneSecondAdmin(f world, a actor, login string) (string, actor) {
	f.t.Helper()
	return noneUser(f, a, login, "administrator")
}

func noneUser(f world, a actor, login, role string) (string, actor) {
	f.t.Helper()
	user, tok := f.created(a, login, role)
	if got := f.redeem(tok, pw); got.status != 204 {
		f.t.Fatalf("redeem %+v", got)
	}
	return user, f.openNone(login)
}

func (f world) openNone(login string) actor {
	f.t.Helper()
	cookie, csrf, err := f.s.openFor(LoginTriple(login), EmptyWorkspace, false)
	if err != nil {
		f.t.Fatal(err)
	}
	return actor{cookie, csrf}
}

const (
	bundleFirst  = "first@example.invalid"
	bundleSecond = "second@example.invalid"
	bundleMember = "member@example.invalid"
)

func newBundleWorld(t *testing.T) bundleWorld {
	t.Helper()
	f := setup(t, SeedNone).ready()
	return bundleWorldOf(f)
}

func bundleWorldOf(f world) bundleWorld {
	f.t.Helper()
	a := f.firstAdmin(bundleFirst)
	bUser, b := noneSecondAdmin(f, a, bundleSecond)
	mUser, m := noneUser(f, a, bundleMember, "member")
	return bundleWorld{world: f, a: a, b: b, m: m, bUser: bUser, mUser: mUser}
}

func (n bundleWorld) refresh() bundleWorld {
	n.a, n.b, n.m = n.openNone(bundleFirst), n.openNone(bundleSecond), n.openNone(bundleMember)
	return n
}

func (n bundleWorld) cmd(a actor, command, target string, fields map[string]string) reply {
	n.t.Helper()
	if fields == nil {
		fields = map[string]string{}
	}
	k := keys.Add(1)
	body, _ := json.Marshal(map[string]any{"request_id": fmt.Sprintf("bw-%d", k), "target_id": target, "idempotency_key": fmt.Sprintf("bw-key-%d", k),
		"expected_revision": n.s.Revision(), "rationale": "synthetic reason", "body": fields})
	return n.call(command, string(body), a.cookie, a.csrf)
}

func (n bundleWorld) grantBundle(a actor, member, bundle, days string) reply {
	n.t.Helper()
	return n.cmd(a, "access.grant_bundle", bundlesTarget, map[string]string{"member": member, "bundle": bundle, "days": days})
}

func (n bundleWorld) revokeBundle(a actor, issue string) reply {
	n.t.Helper()
	return n.cmd(a, "access.revoke_bundle", issue, nil)
}

func (n bundleWorld) renewBundle(a actor, issue, days string) reply {
	n.t.Helper()
	return n.cmd(a, "access.renew_bundle", issue, map[string]string{"days": days})
}

func (n bundleWorld) granted(t *testing.T, a actor, member, bundle string) string {
	t.Helper()
	got := n.grantBundle(a, member, bundle, "30")
	if got.status != 200 || field(got, "issue") == "" {
		t.Fatalf("grant %s to %s: %s", bundle, member, got.raw)
	}
	return field(got, "issue")
}

func (n bundleWorld) issueOf(recipient, bundle string) *bundleIssue {
	for _, id := range n.s.bundles.order {
		if found := n.s.bundles.issues[id]; found.Recipient == recipient && found.Bundle == bundle && found.State == issueActive {
			return found
		}
	}
	return nil
}

func openBundleGrants(f world) []string {
	out := []string{}
	for _, g := range f.s.admin.Grants() {
		if strings.HasPrefix(g.ID, bundleGrantPrefix) && !g.Closed {
			out = append(out, g.ID)
		}
	}
	sort.Strings(out)
	return out
}

func (f world) holds(user string, terms []gate.Terms) bool {
	for _, t := range terms {
		if !f.s.holdsTerms(user, t, f.s.clock()) {
			return false
		}
	}
	return true
}

func bundleLines(f world, kind string) []decisionledger.Record {
	out := []decisionledger.Record{}
	for _, rec := range f.s.ledger.Decisions() {
		if rec.Decision.Decision == kind {
			out = append(out, rec)
		}
	}
	return out
}

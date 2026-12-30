package server

import (
	"github.com/myblueton-sw/hybrid_billing/modules/identity"
	"net/url"
	"testing"
	"time"
)

func TestConsoleCostIsolation(t *testing.T) {
	config := Config{Seed: SeedSample, Origins: []string{"http://127.0.0.1:5200"}, Data: t.TempDir(), AWSCostAccount: "111122223333"}
	if _, e := New(config); e == nil {
		t.Fatal("sample binding")
	}
	config.Seed = SeedNone
	config.Origins = []string{"http://localhost:5283"}
	if _, e := New(config); e == nil {
		t.Fatal("unregistered host")
	}
	config.Origins = []string{"http://127.0.0.1:5200"}
	s := &Server{cfg: config, clock: func() time.Time { return time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC) }, bootUser: EmptyAdmin, bootWorkspace: EmptyWorkspace}
	admin := readerScope{user: EmptyAdmin, workspace: EmptyWorkspace, role: string(identity.Administrator)}
	for _, k := range []string{"workspace", "actor", "role", "query", "pending"} {
		scope := admin
		target := &url.URL{}
		want := 403
		switch k {
		case "workspace":
			scope.workspace = SampleWorkspace
		case "actor":
			scope.user = SampleAdmin
		case "role":
			scope.role = string(identity.Member)
		case "query":
			target.RawQuery = "account=other"
			want = 400
		case "pending":
			want = 503
		}
		body, e := s.readFocusOverview(scope, target)
		if rejection, ok := e.(focusRefusal); !ok || rejection.status != want || body != nil {
			t.Fatal(k, e)
		}
	}
}

package server

import (
	"testing"

	"github.com/myblueton-sw/hybrid_billing/modules/inputauthority"
)

var resultAuthorityGoldenSnapshots = map[string]string{
	"empty_history":   "00b44f95b48af4df8939e81eed8b4b9954b5ad58853b9eb9ba8acd3928ea61d3",
	"recipients":      "672a6d9e8906aa3c22f9541e23c8375bc8c9dc7a5be5cfdedf83fe9ff1aa56fb",
	"pending_history": "022cc526253acfdcac70934adfa2559fe00c83b803a920b55f20027f52ed2a6f",
	"applied_history": "b54e84e66727424f3c07a40a5244278800162662c67b6c031a783f341b11636e",
	"ceilings":        "b64741aee77c733c506dbf6940d7b4b50b1bbd2943268043060637b33b6f20c8",
}

func TestResultAuthorityReadSnapshotsAreUnchanged(t *testing.T) {
	f := setup(t, SeedSample).ready()
	root, second := f.as(AdminLogin), f.as(Admin2Login)
	got := map[string]string{}
	got["empty_history"] = field(resultAuthorityReadCall(f, root, "history", nil), "snapshot")
	got["recipients"] = field(resultAuthorityReadCall(f, root, "context", map[string]string{"collection": "recipients", "capability": "apply"}), "snapshot")
	ceiling := f.run(root, "result_authority.propose_console", "golden-ceiling", resultPermissionTimes(f))
	f.ok(t, "proposal", ceiling, inputauthority.Pending, "")
	got["pending_history"] = field(resultAuthorityReadCall(f, root, "history", nil), "snapshot")
	f.ok(t, "approval", resultPermissionApprove(f, second, "golden-ceiling", ceiling), inputauthority.Applied, "")
	got["applied_history"] = field(resultAuthorityReadCall(f, root, "history", nil), "snapshot")
	got["ceilings"] = field(resultAuthorityReadCall(f, root, "context", map[string]string{"collection": "ceilings", "capability": "apply"}), "snapshot")
	for name, value := range got {
		if !validPlanHash(value) || value != resultAuthorityGoldenSnapshots[name] {
			t.Errorf("%s snapshot %q", name, value)
		}
	}
	if len(got) != len(resultAuthorityGoldenSnapshots) {
		t.Fatal("golden snapshot set differs")
	}
}

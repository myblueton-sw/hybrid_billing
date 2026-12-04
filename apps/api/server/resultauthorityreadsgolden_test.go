package server

import (
	"testing"

	"github.com/myblueton-sw/hybrid_billing/modules/inputauthority"
)

var resultAuthorityGoldenSnapshots = map[string]string{
	"empty_history":   "00b44f95b48af4df8939e81eed8b4b9954b5ad58853b9eb9ba8acd3928ea61d3",
	"recipients":      "672a6d9e8906aa3c22f9541e23c8375bc8c9dc7a5be5cfdedf83fe9ff1aa56fb",
	"pending_history": "dce3ae74d8b6d965584306fdfbf19887aa27cfe3adf2acbf183d68dac03b77f5",
	"applied_history": "e4f6ae048398d6e7ed6dd7ccfa8ed8f0a282289d7b2b87a3db992da075b4f0fc",
	"ceilings":        "e99630c46113491908ef12fcddebee79b03d13c4d4e14dbc78b6f8aafd5b140f",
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

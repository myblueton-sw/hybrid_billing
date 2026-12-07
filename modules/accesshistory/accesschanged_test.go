package accesshistory

import "testing"

func TestAccessChangedRecordsCarryAWorkspaceAndAKnownReason(t *testing.T) {
	base := Record{V: formatVersion, Seq: 1, At: 1, User: "user-a", Workspace: "workspace-a", Kind: KindAccessChanged, Reason: ReasonBundleIssued, N: 1}
	if !base.valid() || !Personal(KindAccessChanged) {
		t.Fatal("a bundle issue record is refused")
	}
	for _, reason := range []string{ReasonBundleRevoked, ReasonBundleRenewed} {
		r := base
		r.Reason = reason
		if !r.valid() {
			t.Errorf("%s refused", reason)
		}
	}
	for name, change := range map[string]func(*Record){
		"no workspace":     func(r *Record) { r.Workspace = "" },
		"a session handle": func(r *Record) { r.Handle = "0123456789abcdef" },
		"an unknown cause": func(r *Record) { r.Reason = CauseByYou },
		"no reason":        func(r *Record) { r.Reason = "" },
		"no user":          func(r *Record) { r.User = "" },
	} {
		r := base
		change(&r)
		if r.valid() {
			t.Errorf("%s accepted", name)
		}
	}
	refused := Record{V: formatVersion, Seq: 1, At: 1, User: "user-a", Kind: KindSignInRefused, Reason: ReasonWrongPass, N: 1}
	if !refused.valid() {
		t.Fatal("a sign-in refusal is refused")
	}
	refused.Workspace = "workspace-a"
	if refused.valid() {
		t.Error("a workspace on a sessionless kind is accepted")
	}
}

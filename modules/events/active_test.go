package events

import "testing"

func TestActiveAndRevokeType(t *testing.T) {
	f := setup(t)
	if f.r.Active("w1", "invoice.issued", "v1") {
		t.Error("an unknown workspace is active")
	}
	f.must(second(f.r.ProposeType("w1", invoice, ann)))
	if f.r.Active("w1", "invoice.issued", "v1") {
		t.Error("a proposed type is active")
	}
	f.must(second(f.r.ApproveType("w1", "invoice.issued", "v1", bob)))
	if !f.r.Active("w1", "invoice.issued", "v1") || f.r.Active("w1", "invoice.issued", "v2") || f.r.Active("w2", "invoice.issued", "v1") {
		t.Error("activity is not per workspace, name and version")
	}
	expect(t, "revoke no workspace", second(f.r.RevokeType("", "invoice.issued", "v1", ann)), ErrInvalid)
	expect(t, "revoke no name", second(f.r.RevokeType("w1", "", "v1", ann)), ErrInvalid)
	expect(t, "revoke no version", second(f.r.RevokeType("w1", "invoice.issued", "", ann)), ErrInvalid)
	expect(t, "revoke an invalid actor", second(f.r.RevokeType("w1", "invoice.issued", "v1", Actor{ID: "ann"})), ErrInvalid)
	reason(t, "an assistant revoking", second(f.r.RevokeType("w1", "invoice.issued", "v1", bot)), ReasonAINotAllowed)
	reason(t, "a system revoking", second(f.r.RevokeType("w1", "invoice.issued", "v1", relay)), ReasonNotHuman)
	expect(t, "revoke in an unknown workspace", second(f.r.RevokeType("w9", "invoice.issued", "v1", ann)), ErrNotFound)
	expect(t, "revoke an unknown type", second(f.r.RevokeType("w1", "invoice.issued", "v2", ann)), ErrNotFound)
	f.must(second(f.r.Publish("w1", event("e1"), relay)))
	view, err := f.r.RevokeType("w1", "invoice.issued", "v1", cat)
	if err != nil || view.State != StateRevoked {
		t.Fatalf("revocation %+v %v", view, err)
	}
	if f.r.Active("w1", "invoice.issued", "v1") {
		t.Error("a revoked type is active")
	}
	reason(t, "publishing a revoked type", second(f.r.Publish("w1", event("e2"), relay)), ReasonUnknownType)
	if again, err := f.r.Publish("w1", event("e1"), relay); err != nil || again.Event.ID != "e1" {
		t.Errorf("a repeat of an event published before the revocation %+v %v", again, err)
	}
	reason(t, "approving a revoked type", second(f.r.ApproveType("w1", "invoice.issued", "v1", bob)), ReasonNotPending)
}

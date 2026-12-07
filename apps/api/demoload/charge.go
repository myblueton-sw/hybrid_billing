package demoload

import (
	"fmt"
	"net/http"
	"net/url"
)

func (l *loader) charge() error {
	s := l.state
	candidate, request := l.id("-candidate"), l.id("-charge")
	fields := map[string]string{"binding": s.binding, "input_review": s.review, "input_digest": s.digest, "scope_revision": s.revision, "policy": s.policy, "policy_digest": s.policyDigest}
	got, err := l.admin2.command("pricing_policy.capture", candidate, fields, true)
	if got, err = l.expect("capture "+candidate, got, err, "captured"); err != nil {
		return err
	}
	got, err = l.admin3.command("financial_charge.request", request, map[string]string{"candidate": candidate, "digest": got.field("digest")}, true)
	if got, err = l.expect("approval request "+request, got, err, "pending"); err != nil {
		return err
	}
	l.say("ok", "charge", candidate+" captured by admin2, "+request+" requested by admin3, pending")
	if !l.approve {
		l.say("ok", "approval", request+" waits for admin in the approval inbox; the preview opens after approval")
		return nil
	}
	got, err = l.admin.command("financial_charge.approve", request, map[string]string{"digest": got.field("digest")}, true)
	if _, err = l.expect("approval "+request, got, err, "approved"); err != nil {
		return err
	}
	preview, err := l.admin.get("/api/v1/financial-charges/" + url.PathEscape(request) + "/preview")
	if err != nil {
		return fmt.Errorf("preview: %w", err)
	}
	if preview.Status != http.StatusOK {
		return fmt.Errorf("preview %s: %s", request, preview.failure())
	}
	l.say("ok", "approval", fmt.Sprintf("%s approved by admin; the preview reads as %v", request, preview.body["state"]))
	return nil
}

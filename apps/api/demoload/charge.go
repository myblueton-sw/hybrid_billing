package demoload

import "fmt"

func (l *loader) charge() error {
	for _, c := range demoCustomers {
		s := l.reviews[c.ID]
		candidate, request := s.run+"-candidate", s.run+"-charge"
		fields := map[string]string{"binding": s.binding, "input_review": s.review, "input_digest": s.digest, "scope_revision": s.revision, "policy": s.policy, "policy_digest": s.policyDigest}
		got, err := l.admin2.command("pricing_policy.capture", candidate, fields, true)
		if got, err = l.expect("capture "+candidate, got, err, "captured"); err != nil {
			return err
		}
		got, err = l.admin3.command("financial_charge.request", request, map[string]string{"candidate": candidate, "digest": got.field("digest")}, true)
		if got, err = l.expect("approval request "+request, got, err, "pending"); err != nil {
			return err
		}
		l.say("ok", "charge", fmt.Sprintf("%s for %s captured by admin2, %s requested by admin3, pending", candidate, c.ID, request))
	}
	l.say("ok", "approval", fmt.Sprintf("%d charge requests wait for admin in the approval inbox; the preview of a charge opens after its approval", len(demoCustomers)))
	return nil
}

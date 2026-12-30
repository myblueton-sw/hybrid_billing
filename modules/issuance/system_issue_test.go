package issuance

import "testing"

func TestApprovedSystemIssue(t *testing.T) {
	f := standard(t)
	d := f.ready(t, "ws", draftOf("bill", "inv"))
	issue := func(actor Actor, digest string) (DocumentView, error) {
		return f.r.IssueApprovedSystem("ws", "bill", digest, actor)
	}
	job := system("job")
	for _, actor := range []Actor{human("issuer"), assistant("tool")} {
		expect(t, "wrong actor", second(issue(actor, d.Digest)), "invalid")
	}
	expect(t, "empty digest", second(issue(job, "")), "invalid")
	type outcome struct {
		doc DocumentView
		err error
	}
	replies := make(chan outcome, 8)
	for i := 0; i < cap(replies); i++ {
		go func() { v, err := issue(job, d.Digest); replies <- outcome{v, err} }()
	}
	var digest string
	for i := 0; i < cap(replies); i++ {
		result := <-replies
		expect(t, "retry", result.err, "ok")
		snap := result.doc.Snapshot
		if !validDigest(snap.Digest) || snap.DraftDigest != d.Digest || digest != "" && digest != snap.Digest {
			t.Fatal("different issuance")
		}
		digest = snap.Digest
	}
	expect(t, "other job", second(issue(system("other"), d.Digest)), ReasonAlreadyIssued)
	held := f.ready(t, "ws", draftOf("held", "inv"))
	must(f.r.Reserve("ws", "held", human("clerk")))
	checkUnchanged(t, f, ReasonAlreadyReserved, func() error { return second(f.r.IssueApprovedSystem("ws", "held", held.Digest, job)) })
}

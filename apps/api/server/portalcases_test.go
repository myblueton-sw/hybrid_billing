package server

import (
	"testing"
	"time"
)

func TestPortalCaseScope(t *testing.T) {
	r := replayRecipients[0]
	v := portalInvoice{Period: "2027-01", Total: "10.00", Currency: "USD"}
	pending := caseTarget(r, v)
	v.Number = "test-invoice"
	issued := caseTarget(r, v)
	c := portalCaseCommand{ID: "52eb9027-cc03-4627-8278-4027bff3cdf8", Document: pending.Document, Topic: "amount", Kind: "dispute"}
	book, err := newPortalCaseBook(time.Now)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := book.apply(portalCaseEvent{Command: c, Actor: r.user, At: time.Now()}, pending, r); ok {
		t.Fatal("unissued dispute")
	}
	c.Kind = "inquiry"
	if _, ok := book.apply(portalCaseEvent{Command: c, Actor: r.user, At: time.Now()}, pending, r); !ok {
		t.Fatal("inquiry")
	}
	if _, ok := book.apply(portalCaseEvent{Command: c, Actor: r.user, At: time.Now()}, issued, r); ok {
		t.Fatal("stale document")
	}
	c.Document = issued.Document
	c.Kind = "dispute"
	if _, ok := book.apply(portalCaseEvent{Command: c, Actor: replayRecipients[1].user}, issued, r); ok {
		t.Fatal("recipient")
	}
	answer := portalCaseCommand{ID: c.ID, Document: c.Document, Reply: "correction_review"}
	for i := 0; i < 2; i++ {
		b, err := newPortalCaseBook(time.Now)
		if err != nil {
			t.Fatal(err)
		}
		for _, e := range []portalCaseEvent{{Command: c, Actor: r.user, At: time.Now()}, {Command: answer, Actor: "sample-admin"}} {
			if added, ok := b.apply(e, issued, r); !added || !ok {
				t.Fatal(e.Command.Kind)
			}
			if added, ok := b.apply(e, issued, r); added || !ok {
				t.Fatal("retry")
			}
		}
		if len(b.rows) != 1 || b.rows[0].Reply != answer.Reply || b.rows[0].Received == "" || b.rows[0].Total != "10.00" {
			t.Fatal("response")
		}
		answer.Reply = "reviewed"
		if _, ok := b.apply(portalCaseEvent{Command: answer, Actor: "sample-admin"}, issued, r); ok {
			t.Fatal("overwrite")
		}
		answer.Reply = "correction_review"
	}
}

func TestPortalCaseCustomerScope(t *testing.T) {
	a, b := replayRecipients[0], replayRecipients[1]
	owners := map[string]replayRecipient{"first": a, "second": b}
	book := portalCaseBook{rows: []portalCaseRow{{portalCaseTarget: portalCaseTarget{Document: "second"}}, {portalCaseTarget: portalCaseTarget{Document: "first"}}}}
	rows := book.responseRows(true, owners)
	if rows[0].Customer != b.customer || rows[1].Customer != a.customer || book.responseRows(false, owners)[0].Customer != "" {
		t.Fatal("customer scope")
	}
}

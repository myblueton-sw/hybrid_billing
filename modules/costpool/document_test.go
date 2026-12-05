package costpool

import (
	"strings"
	"testing"
	"time"
)

func readyVersion(t *testing.T) *harness {
	h := newHarness(t, nil)
	if _, err := h.r.Open(header(1, 10, 0), "opener-1"); err != nil {
		t.Fatal(err)
	}
	if _, err := h.r.PutComponent("ws1", "dc-1", 1, cost("fee", Facility, "1200"), "writer-1"); err != nil {
		t.Fatal(err)
	}
	if _, err := h.r.SetBasis("ws1", "dc-1", 1, shares("1", "1"), "writer-2"); err != nil {
		t.Fatal(err)
	}
	return h
}

func TestAnApprovalNeedsADocument(t *testing.T) {
	h := readyVersion(t)
	for name, apply := range map[string]func(*Approval){
		"no document":                 func(a *Approval) { a.Document = Document{} },
		"no artifact":                 func(a *Approval) { a.Document.Artifact = "" },
		"an artifact with a space":    func(a *Approval) { a.Document.Artifact = "doc 1" },
		"no digest":                   func(a *Approval) { a.Document.Digest = "" },
		"a short digest":              func(a *Approval) { a.Document.Digest = "0123456" },
		"an upper case digest":        func(a *Approval) { a.Document.Digest = "0123456789ABCDEF" },
		"a digest that is not hex":    func(a *Approval) { a.Document.Digest = "0123456789abcdeg" },
		"a digest too long":           func(a *Approval) { a.Document.Digest = strings.Repeat("a", 129) },
		"no retention":                func(a *Approval) { a.Document.RetainUntil = time.Time{} },
		"a retention with a fraction": func(a *Approval) { a.Document.RetainUntil = a.Document.RetainUntil.Add(time.Millisecond) },
		"negative final days":         func(a *Approval) { a.Document.FinalDays = -1 },
		"final days beyond a century": func(a *Approval) { a.Document.FinalDays = 36601 },
	} {
		before := h.r.dump()
		wantErr(t, second(h.r.RecordApproval("ws1", "dc-1", 1, change(approved, apply))), ErrInvalid, name)
		wantErr(t, second(h.r.RecordApproval("ws1", "dc-1", 9, change(approved, apply))), ErrInvalid, name+" before the version is looked up")
		h.unchanged(before, name)
	}
	if _, err := h.r.RecordApproval("ws1", "dc-1", 1, change(approved, func(a *Approval) { a.Document.Digest = strings.Repeat("a", 128) })); err != nil {
		t.Fatalf("a digest of 128 places: %v", err)
	}
}

func TestTheRetentionOfTheDocument(t *testing.T) {
	_, end := month(10)
	for name, c := range map[string]struct {
		until time.Time
		days  int
		want  error
	}{
		"no final retention policy":         {end.AddDate(20, 0, 0), 0, ErrRetentionShort},
		"one second short":                  {end.AddDate(0, 0, 3650).Add(-time.Second), 3650, ErrRetentionShort},
		"retained to the period end only":   {end, 3650, ErrRetentionShort},
		"exactly the period end and final":  {end.AddDate(0, 0, 3650), 3650, nil},
		"a zone that is the same instant":   {end.AddDate(0, 0, 3650).In(time.FixedZone("kst", 9*3600)), 3650, nil},
		"one day of final retention":        {end.AddDate(0, 0, 1), 1, nil},
		"one day of final retention, short": {end.AddDate(0, 0, 1).Add(-time.Second), 1, ErrRetentionShort},
	} {
		h := readyVersion(t)
		approval := change(approved, func(a *Approval) { a.Document.RetainUntil, a.Document.FinalDays = c.until, c.days })
		before := h.r.dump()
		_, err := h.r.RecordApproval("ws1", "dc-1", 1, approval)
		if c.want != nil {
			wantErr(t, err, c.want, name)
			h.unchanged(before, name)
			if !strings.HasSuffix(err.Error(), "document_retention_short") {
				t.Fatal(err)
			}
			continue
		}
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if view := h.view(1); !view.Approval.Document.RetainUntil.Equal(c.until) || view.Approval.Document.RetainUntil.Location() != time.UTC {
			t.Fatalf("%s: %+v", name, view.Approval)
		}
	}
}

func TestActorsAndSelfApproval(t *testing.T) {
	h := readyVersion(t)
	h.clock.advance(time.Hour)
	if _, err := h.r.PutComponent("ws1", "dc-1", 1, cost("fee", Facility, "1200"), "writer-3"); err != nil {
		t.Fatal(err)
	}
	if _, err := h.r.Open(header(1, 10, 0), "writer-4"); err != nil {
		t.Fatal(err)
	}
	view := h.view(1)
	if view.Opener != "opener-1" || strings.Join(view.Writers, " ") != "writer-1 writer-2" || view.Attestation != "" || !view.Changed.Equal(start) {
		t.Fatalf("repeats keep no actor: %+v", view)
	}
	for _, bad := range []string{"", "a b"} {
		wantErr(t, second(h.r.Open(header(2, 11, 0), bad)), ErrInvalid, "an opener")
		wantErr(t, second(h.r.PutAsset("ws1", "dc-1", 1, Asset{ID: "a"}, bad)), ErrInvalid, "an asset writer")
		wantErr(t, second(h.r.PutComponent("ws1", "dc-1", 1, cost("x", Licence, "1"), bad)), ErrInvalid, "a component writer")
		wantErr(t, second(h.r.SetBasis("ws1", "dc-1", 1, shares("1"), bad)), ErrInvalid, "a basis writer")
		wantErr(t, h.r.Withdraw("ws1", "dc-1", 1, ByOperator, bad), ErrInvalid, "a withdrawer")
	}
	before := h.r.dump()
	for _, actor := range []string{"opener-1", "writer-1", "writer-2"} {
		err := second(h.r.RecordApproval("ws1", "dc-1", 1, change(approved, func(a *Approval) { a.Approver = actor })))
		wantErr(t, err, ErrSelfApproval, actor+" approving")
		if !strings.HasSuffix(err.Error(), "self_approval") {
			t.Fatal(err)
		}
	}
	h.unchanged(before, "self approval")
	if state, err := h.r.RecordApproval("ws1", "dc-1", 1, change(approved, func(a *Approval) { a.Approver = "writer-3" })); err != nil || state != ApprovalRecorded {
		t.Fatalf("an actor whose write was a repeat may approve: %v %v", state, err)
	}
	view = h.view(1)
	if view.Attestation != OperatorAttested || view.Approval.Document.Artifact != "doc-1" || view.Approval.Document.Digest != "0123456789abcdef" || string(OperatorAttested) != "operator_attested" {
		t.Fatalf("%+v", view)
	}
	view.Writers[0] = "changed"
	if h.view(1).Writers[0] != "writer-1" {
		t.Fatal("a view shares its writers")
	}
	before = h.r.dump()
	retained := change(approved, func(a *Approval) {
		a.Approver, a.Document.RetainUntil, a.Document.FinalDays = "writer-3", a.Document.RetainUntil.AddDate(1, 0, 0), 1
	})
	if state, err := h.r.RecordApproval("ws1", "dc-1", 1, retained); err != nil || state != ApprovalRecorded {
		t.Fatalf("a repeat compares the approver, reference and document: %v %v", state, err)
	}
	h.unchanged(before, "a repeat")
	if err := h.r.Withdraw("ws1", "dc-1", 1, EnteredInError, "writer-5"); err != nil {
		t.Fatal(err)
	}
	if err := h.r.Withdraw("ws1", "dc-1", 1, EnteredInError, "writer-6"); err != nil {
		t.Fatal(err)
	}
	if view := h.view(1); view.WithdrawnBy != "writer-5" || strings.Join(view.Writers, " ") != "writer-1 writer-2" || view.Attestation != OperatorAttested {
		t.Fatalf("%+v", view)
	}
	if err := h.r.audited(); err != nil {
		t.Fatal(err)
	}
}

func TestTheActorsOfAssetsAndTheirBound(t *testing.T) {
	h := newHarness(t, func(l *Limits) { l.Assets, l.Components, l.Revisions = 1, 1, 8 })
	h.enrol(recordOf("srv-1", Server, Depreciation, "1000", entryOf(10, "100")))
	if _, err := h.r.Open(header(1, 10, 0), "opener-1"); err != nil {
		t.Fatal(err)
	}
	if _, err := h.r.PutAsset("ws1", "dc-1", 1, Asset{ID: "srv-1"}, "writer-1"); err != nil {
		t.Fatal(err)
	}
	for index, actor := range []string{"writer-2", "writer-3", "writer-4"} {
		h.enrol(recordOf("srv-1", Server, Depreciation, "1000", entryOf(10, "100"), entryOf(11, string(rune('1'+index)))))
		if _, err := h.r.PutAsset("ws1", "dc-1", 1, Asset{ID: "srv-1"}, actor); err != nil {
			t.Fatal(err)
		}
	}
	if got := strings.Join(h.view(1).Writers, " "); got != "writer-1 writer-2 writer-3 writer-4" {
		t.Fatalf("a refreshed copy keeps its writer: %s", got)
	}
	h.enrol(recordOf("srv-1", Server, Depreciation, "1000", entryOf(10, "100"), entryOf(11, "9")))
	before := h.r.dump()
	wantErr(t, second(h.r.PutAsset("ws1", "dc-1", 1, Asset{ID: "srv-1"}, "writer-5")), ErrLimit, "a fifth writer")
	wantErr(t, second(h.r.SetBasis("ws1", "dc-1", 1, shares("1"), "writer-5")), ErrLimit, "a fifth writer of the basis")
	h.unchanged(before, "the bound of writers")
	if _, err := h.r.PutAsset("ws1", "dc-1", 1, Asset{ID: "srv-1"}, "writer-4"); err != nil {
		t.Fatalf("a known writer stays within the bound: %v", err)
	}
	if _, err := h.r.SetBasis("ws1", "dc-1", 1, shares("1"), "writer-1"); err != nil {
		t.Fatal(err)
	}
	if _, err := h.r.PutComponent("ws1", "dc-1", 1, scheduled("dep", Depreciation, "srv-1", 10), "writer-2"); err != nil {
		t.Fatal(err)
	}
	wantErr(t, second(h.r.RecordApproval("ws1", "dc-1", 1, change(approved, func(a *Approval) { a.Approver = "writer-4" }))), ErrSelfApproval, "a writer of a refreshed copy")
	wantErr(t, second(h.r.RecordApproval("ws1", "dc-1", 1, change(approved, func(a *Approval) { a.Approver = "opener-1" }))), ErrSelfApproval, "the opener")
	h.record(1)
}

func TestTheAuditFindsAnApproverAmongTheWriters(t *testing.T) {
	for name, breakIt := range map[string]func(held *version){
		"the approver opened": func(held *version) { held.opener = held.approval.Approver },
		"the approver wrote":  func(held *version) { held.writers[held.approval.Approver] = true },
		"writers over the bound": func(held *version) {
			for index := 0; index < 20; index++ {
				held.writers[string(rune('a'+index))] = true
			}
		},
	} {
		h := readyVersion(t)
		h.record(1)
		if err := h.r.audited(); err != nil {
			t.Fatal(err)
		}
		breakIt(h.r.workspaces["ws1"]["dc-1"].versions[1])
		if h.r.audited() == nil {
			t.Errorf("%s: the audit passed", name)
		}
	}
}

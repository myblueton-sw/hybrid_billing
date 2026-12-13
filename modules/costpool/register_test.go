package costpool

import (
	"strings"
	"testing"
	"time"
)

func monthly(count int, amount string) []Entry {
	var out []Entry
	for index := 0; index < count; index++ {
		from := time.Date(2026, time.Month(1+index), 1, 0, 0, 0, 0, time.UTC)
		out = append(out, Entry{From: from, To: from.AddDate(0, 1, 0), Amount: amount})
	}
	return out
}

func TestARegisterCapsDepreciationByTheAcquisition(t *testing.T) {
	h := newHarness(t, func(l *Limits) { l.Entries = 60 })
	full := recordOf("srv-1", Server, Depreciation, "20000000", monthly(50, "400000")...)
	before := h.r.dump()
	wantErr(t, second(h.r.RegisterAsset("ws1", recordOf("srv-1", Server, Depreciation, "20000000", monthly(51, "400000")...), "author-1")), ErrInvalid, "one entry more than the acquisition")
	wantErr(t, second(h.r.RegisterAsset("ws1", recordOf("srv-1", Server, Depreciation, "19999999.9999", monthly(50, "400000")...), "author-1")), ErrInvalid, "a cap below the sum by the least amount")
	h.unchanged(before, "entries beyond the cap")
	if number := h.enrol(full); number != 1 {
		t.Fatal(number)
	}
	exact := recordOf("srv-2", Server, Depreciation, "1", Entry{From: start, To: start.Add(day), Amount: "0.3333"}, Entry{From: start.Add(day), To: start.Add(2 * day), Amount: "0.6667"})
	exact.External = "tag-srv-2"
	h.enrol(exact)
	view, err := h.r.Registered("ws1", "srv-1")
	if err != nil || view != (RegisteredView{ID: "srv-1", External: "tag-srv-1", Pool: "dc-1", Method: Depreciation, Currency: "KRW", Approved: 1, Revisions: 1}) {
		t.Fatalf("%+v %v", view, err)
	}
}

func TestRegisterForms(t *testing.T) {
	h := newHarness(t, nil)
	from, to := month(10)
	good := recordOf("srv-1", Server, Depreciation, "1000", entryOf(10, "100"), entryOf(11, "100"))
	malformed := map[string]func(*Record){
		"identifier": func(r *Record) { r.ID = "" }, "an identifier with a space": func(r *Record) { r.ID = "srv 1" }, "external": func(r *Record) { r.External = "" },
		"pool": func(r *Record) { r.Pool = "" }, "kind": func(r *Record) { r.Kind = "rack" }, "a method of another kind": func(r *Record) { r.Method = Facility },
		"no method": func(r *Record) { r.Method = "" }, "currency": func(r *Record) { r.Currency = "krw" }, "evidence": func(r *Record) { r.Evidence = "" },
		"no cap": func(r *Record) { r.Cap = "" }, "a negative cap": func(r *Record) { r.Cap = "-1" }, "a cap of negative zero": func(r *Record) { r.Cap = "-0" },
		"a cap of five places": func(r *Record) { r.Cap = "1000.00001" }, "a cap that is no number": func(r *Record) { r.Cap = "many" }, "a cap with an exponent": func(r *Record) { r.Cap = "1e3" },
		"no entries":                 func(r *Record) { r.Entries = nil },
		"an entry backwards":         func(r *Record) { r.Entries[0].From, r.Entries[0].To = to, from },
		"an entry of no length":      func(r *Record) { r.Entries[0].To = from },
		"an entry with a fraction":   func(r *Record) { r.Entries[0].From = from.Add(time.Millisecond) },
		"an entry beyond the limit":  func(r *Record) { r.Entries[0].To = from.Add(41 * day) },
		"an entry without a start":   func(r *Record) { r.Entries[0].From = time.Time{} },
		"overlapping entries":        func(r *Record) { r.Entries[1].From = to.Add(-time.Second) },
		"the same entry twice":       func(r *Record) { r.Entries[1] = r.Entries[0] },
		"a negative amount":          func(r *Record) { r.Entries[0].Amount = "-1" },
		"an amount of negative zero": func(r *Record) { r.Entries[0].Amount = "-0" },
		"an amount of five places":   func(r *Record) { r.Entries[0].Amount = "0.00001" },
		"no amount":                  func(r *Record) { r.Entries[0].Amount = "" },
		"entries over the cap":       func(r *Record) { r.Entries[1].Amount = "900.0001" },
	}
	for name, apply := range malformed {
		record := good
		record.Entries = append([]Entry(nil), good.Entries...)
		apply(&record)
		before := h.r.dump()
		wantErr(t, second(h.r.RegisterAsset("ws1", record, "author-1")), ErrInvalid, name)
		h.unchanged(before, name)
	}
	wantErr(t, second(h.r.RegisterAsset("", good, "author-1")), ErrInvalid, "workspace")
	wantErr(t, second(h.r.RegisterAsset("ws1", good, "")), ErrInvalid, "author")
	wantErr(t, second(h.r.RegisterAsset("ws1", recordOf("srv-1", Server, Depreciation, "1000", monthly(7, "1")...), "author-1")), ErrLimit, "a seventh entry")
	wantErr(t, second(h.r.RegisterAsset("ws1", change(good, func(r *Record) { r.Cap = "" }), "")), ErrInvalid, "malformed before entries are counted")
	small := newHarness(t, nil)
	tight, err := NewRegistry(testLimits(), profileOf(t, 3, 3), small.clock.read)
	if err != nil {
		t.Fatal(err)
	}
	wantErr(t, second(tight.RegisterAsset("ws1", recordOf("a", Server, Lease, "999", entryOf(10, "999"), entryOf(11, "999")), "author-1")), ErrLimit, "entries whose sum the profile cannot hold")
	zoned := good
	zoned.Entries = []Entry{good.Entries[1], {From: from.In(time.FixedZone("kst", 9*3600)), To: to, Amount: "100"}}
	h.enrol(zoned)
	if number, err := h.r.RegisterAsset("ws1", good, "author-2"); err != nil || number != 1 {
		t.Fatalf("the order and zone of entries and the author are not part of a repeat: %d %v", number, err)
	}
	read, err := h.r.Revision("ws1", "srv-1", 1)
	if err != nil || read.Record.Entries[0].From != from || read.Record.Entries[0].From.Location() != time.UTC || read.State != Approved || read.Author != "author-1" || read.Approver != "approver-1" || !read.Registered.Equal(start) {
		t.Fatalf("%+v %v", read, err)
	}
	read.Record.Entries[0].Amount = "1"
	if again, _ := h.r.Revision("ws1", "srv-1", 1); again.Record.Entries[0].Amount != "100" {
		t.Fatal("a read shares its entries")
	}
	if got := entryKey("srv-1", from.In(time.FixedZone("kst", 9*3600))); got != "5:srv-120:2026-10-01T00:00:00Z" {
		t.Fatalf("the entry key is (asset, From): %s", got)
	}
	revision := h.r.register["ws1"].assets["srv-1"].revisions[0]
	if revision.print != "9:tag-srv-14:dc-16:server12:depreciation3:KRW4:100013:invoice-srv-151:20:2026-10-01T00:00:00Z20:2026-11-01T00:00:00Z3:10051:20:2026-11-01T00:00:00Z20:2026-12-01T00:00:00Z3:100" {
		t.Fatalf("the print of a revision: %s", revision.print)
	}
}

func TestRevisionsReferencesAndApproval(t *testing.T) {
	h := newHarness(t, func(l *Limits) { l.Registered, l.Revisions = 3, 3 })
	good := recordOf("srv-1", Server, Depreciation, "1000", entryOf(10, "100"))
	number, err := h.r.RegisterAsset("ws1", good, "author-1")
	if err != nil || number != 1 {
		t.Fatal(number, err)
	}
	for name, c := range map[string]struct {
		ws, id   string
		number   int
		approver string
		want     error
	}{"the author": {"ws1", "srv-1", 1, "author-1", ErrSelfApproval}, "another workspace": {"ws2", "srv-1", 1, "approver-1", ErrNotFound}, "an unknown asset": {"ws1", "srv-9", 1, "approver-1", ErrNotFound},
		"an unknown revision": {"ws1", "srv-1", 2, "approver-1", ErrNotFound}, "revision zero": {"ws1", "srv-1", 0, "approver-1", ErrInvalid}, "no approver": {"ws1", "srv-1", 1, "", ErrInvalid},
		"no workspace": {"", "srv-1", 1, "approver-1", ErrInvalid}, "no identifier": {"ws1", "", 1, "approver-1", ErrInvalid}} {
		before := h.r.dump()
		wantErr(t, second(h.r.ApproveAsset(c.ws, c.id, c.number, c.approver)), c.want, name)
		h.unchanged(before, name)
	}
	if !strings.HasSuffix(ErrSelfApproval.Error(), "self_approval") || !strings.HasSuffix(ErrRefTaken.Error(), "asset_ref_taken") || !strings.HasSuffix(ErrEntryInUse.Error(), "entry_in_use") ||
		!strings.HasSuffix(ErrAssetIdentity.Error(), "asset_identity") || !strings.HasSuffix(ErrOtherPool.Error(), "asset_in_other_pool") {
		t.Fatal("reasons")
	}
	h.open(header(1, 10, 0))
	wantErr(t, second(h.r.PutAsset("ws1", "dc-1", 1, Asset{ID: "srv-1"}, "operator-1")), ErrRejected, "an asset without an approved revision")
	wantErr(t, second(h.r.Registered("ws2", "srv-1")), ErrNotFound, "another workspace's asset")
	wantErr(t, second(h.r.Revision("ws2", "srv-1", 1)), ErrNotFound, "another workspace's revision")
	wantErr(t, second(h.r.Revision("ws1", "srv-1", 2)), ErrNotFound, "a revision that does not exist")
	wantErr(t, second(h.r.Registered("ws1", "")), ErrInvalid, "no identifier")
	wider := change(good, func(r *Record) { r.Entries = append(r.Entries, entryOf(11, "100")) })
	if number, err := h.r.RegisterAsset("ws1", wider, "author-2"); err != nil || number != 2 {
		t.Fatal(number, err)
	}
	if read, _ := h.r.Revision("ws1", "srv-1", 1); read.State != Replaced {
		t.Fatalf("a pending revision is replaced: %+v", read)
	}
	wantErr(t, second(h.r.ApproveAsset("ws1", "srv-1", 1, "approver-1")), ErrRejected, "approving a replaced revision")
	h.clock.advance(time.Hour)
	if state, err := h.r.ApproveAsset("ws1", "srv-1", 2, "author-1"); err != nil || state != Approved {
		t.Fatalf("the author of another revision may approve: %v %v", state, err)
	}
	before := h.r.dump()
	if state, err := h.r.ApproveAsset("ws1", "srv-1", 2, "author-1"); err != nil || state != Approved {
		t.Fatal(state, err)
	}
	wantErr(t, second(h.r.ApproveAsset("ws1", "srv-1", 2, "approver-9")), ErrConflict, "a second approver")
	if number, err := h.r.RegisterAsset("ws1", wider, "author-9"); err != nil || number != 2 {
		t.Fatalf("an approved revision repeats: %d %v", number, err)
	}
	h.unchanged(before, "repeats of an approval and a revision")
	for name, apply := range map[string]func(*Record){
		"another pool": func(r *Record) { r.Pool = "dc-2" }, "another method": func(r *Record) { r.Method = Lease }, "another currency": func(r *Record) { r.Currency = "USD" },
		"another external reference": func(r *Record) { r.External = "tag-new" },
	} {
		wantErr(t, second(h.r.RegisterAsset("ws1", change(good, apply), "author-1")), ErrAssetIdentity, name)
	}
	h.unchanged(before, "changes of identity")
	wantErr(t, second(h.r.RegisterAsset("ws1", change(recordOf("srv-2", Server, Lease, "1", entryOf(10, "1")), func(r *Record) { r.External = "tag-srv-1" }), "author-1")), ErrRefTaken, "a reference of another asset")
	h.unchanged(before, "a reference taken")
	if _, err := h.r.RegisterAsset("ws2", change(recordOf("srv-2", Server, Lease, "1", entryOf(10, "1")), func(r *Record) { r.External = "tag-srv-1" }), "author-1"); err != nil {
		t.Fatalf("another workspace may use the reference: %v", err)
	}
	gpu := change(wider, func(r *Record) { r.Kind = GPU })
	if number, err := h.r.RegisterAsset("ws1", gpu, "author-1"); err != nil || number != 3 {
		t.Fatalf("the kind may change: %d %v", number, err)
	}
	wantErr(t, second(h.r.RegisterAsset("ws1", change(gpu, func(r *Record) { r.Kind = Storage }), "author-1")), ErrLimit, "a fourth revision")
	h.enrol(recordOf("a2", Server, Lease, "1", entryOf(10, "1")))
	h.enrol(recordOf("a3", Server, Lease, "1", entryOf(10, "1")))
	wantErr(t, second(h.r.RegisterAsset("ws1", recordOf("a4", Server, Lease, "1", entryOf(10, "1")), "author-1")), ErrLimit, "a fourth asset")
	wantErr(t, second(h.r.RegisterAsset("ws1", change(recordOf("a4", Server, Lease, "1", entryOf(10, "1")), func(r *Record) { r.External = "tag-a2" }), "author-1")), ErrRefTaken, "a conflict before no room")
	view, err := h.r.Registered("ws1", "srv-1")
	if err != nil || view.Approved != 2 || view.Pending != 3 || view.Revisions != 3 || view.Used != 0 {
		t.Fatalf("%+v %v", view, err)
	}
	if read, _ := h.r.Revision("ws1", "srv-1", 2); !read.Changed.Equal(start.Add(time.Hour)) || read.Approver != "author-1" {
		t.Fatalf("%+v", read)
	}
}

func TestEntriesInUse(t *testing.T) {
	h := newHarness(t, func(l *Limits) { l.Revisions = 6 })
	base := recordOf("srv-1", Server, Depreciation, "1000", entryOf(10, "100"), entryOf(11, "100"), entryOf(12, "100"))
	h.enrol(base)
	h.open(header(1, 10, 0))
	h.asset(1, Asset{ID: "srv-1"})
	h.put(1, scheduled("dep", Depreciation, "srv-1", 10))
	h.basis(1, shares("1"))
	changed := change(base, func(r *Record) { r.Entries = []Entry{entryOf(10, "100"), entryOf(11, "200"), entryOf(12, "100")} })
	pending, err := h.r.RegisterAsset("ws1", change(base, func(r *Record) { r.Entries = []Entry{entryOf(10, "150"), entryOf(11, "100")} }), "author-1")
	if err != nil {
		t.Fatalf("an entry no recorded version uses may change: %v", err)
	}
	h.record(1)
	before := h.r.dump()
	wantErr(t, second(h.r.ApproveAsset("ws1", "srv-1", pending, "approver-1")), ErrEntryInUse, "approving a revision that changes an entry used since")
	for name, entries := range map[string][]Entry{
		"a used entry changed":      {entryOf(10, "100.0"), entryOf(11, "100")},
		"a used entry removed":      {entryOf(11, "100")},
		"a used entry moved":        {{From: time.Date(2026, 10, 1, 0, 0, 0, 0, time.UTC), To: time.Date(2026, 10, 31, 0, 0, 0, 0, time.UTC), Amount: "100"}},
		"a used entry with another": {entryOf(10, "101")},
	} {
		wantErr(t, second(h.r.RegisterAsset("ws1", change(base, func(r *Record) { r.Entries = entries }), "author-1")), ErrEntryInUse, name)
	}
	h.unchanged(before, "a used entry")
	if view, _ := h.r.Registered("ws1", "srv-1"); view.Used != 1 {
		t.Fatalf("%+v", view)
	}
	h.enrol(changed)
	h.open(header(2, 11, 0))
	h.asset(2, Asset{ID: "srv-1"})
	h.put(2, scheduled("dep", Depreciation, "srv-1", 11))
	h.basis(2, shares("1"))
	if page, _ := h.r.Components("ws1", "dc-1", 2, "", 1); page[0].Amount != "200" {
		t.Fatalf("the component takes the approved entry: %+v", page)
	}
	h.enrol(change(changed, func(r *Record) { r.Entries = []Entry{entryOf(10, "100"), entryOf(11, "300"), entryOf(12, "100")} }))
	h.asset(2, Asset{ID: "srv-1"})
	before = h.r.dump()
	wantErr(t, second(h.r.RecordApproval("ws1", "dc-1", 2, approved)), ErrRejected, "an entry that changed after it was cited")
	h.unchanged(before, "a stale entry")
	h.enrol(changed)
	h.asset(2, Asset{ID: "srv-1"})
	h.record(2)
	if got := flat(h.view(2).Figures); !strings.HasPrefix(got, "total=200 assets=1") {
		t.Fatal(got)
	}
	if err := h.r.audited(); err != nil {
		t.Fatal(err)
	}
}

func TestOneEntryBacksOneCurrentVersion(t *testing.T) {
	h := newHarness(t, nil)
	h.enrol(recordOf("srv-1", Server, Depreciation, "1000", entryOf(10, "400")))
	build := func(number, supersedes int) {
		h.open(header(number, 10, supersedes))
		h.asset(number, Asset{ID: "srv-1"})
		h.put(number, scheduled("dep", Depreciation, "srv-1", 10))
		h.basis(number, shares("60", "20", "20"))
	}
	build(1, 0)
	build(2, 0)
	h.record(1)
	before := h.r.dump()
	wantErr(t, second(h.r.RecordApproval("ws1", "dc-1", 2, approved)), ErrRejected, "a second current version on one entry")
	h.unchanged(before, "a second backing")
	build(3, 1)
	h.record(3)
	if h.standing(1) != "not_current[superseded]" || h.standing(3) != "current[]" || h.shares(3) != "t1=240(organization/60) t2=80(organization/20) t3=80(msp/20)" {
		t.Fatal(h.standing(1), h.standing(3), h.shares(3))
	}
	if err := h.r.audited(); err != nil {
		t.Fatal(err)
	}
	if err := h.r.Withdraw("ws1", "dc-1", 3, EnteredInError, "operator-1"); err != nil {
		t.Fatal(err)
	}
	h.record(2)
	if err := h.r.audited(); err != nil {
		t.Fatal(err)
	}
	if view, _ := h.r.Registered("ws1", "srv-1"); view.Used != 1 {
		t.Fatalf("%+v", view)
	}
}

func TestAnAssetBelongsToOnePool(t *testing.T) {
	h := newHarness(t, nil)
	h.enrol(recordOf("srv-1", Server, Depreciation, "1000", entryOf(10, "100")))
	other := header(1, 10, 0)
	other.Pool = "dc-2"
	h.open(other)
	before := h.r.dump()
	wantErr(t, second(h.r.PutAsset("ws1", "dc-2", 1, Asset{ID: "srv-1"}, "operator-1")), ErrOtherPool, "an asset of another pool")
	wantErr(t, second(h.r.RegisterAsset("ws1", change(recordOf("srv-1", Server, Depreciation, "1000", entryOf(10, "100")), func(r *Record) { r.Pool = "dc-2" }), "author-1")), ErrAssetIdentity, "moving an asset")
	h.unchanged(before, "another pool")
}

func TestTheAuditFindsBrokenInvariants(t *testing.T) {
	for name, breakIt := range map[string]func(h *harness){
		"two current versions on one entry": func(h *harness) {
			h.r.workspaces["ws1"]["dc-1"].versions[1].superseded = false
		},
		"an entry over its cap": func(h *harness) {
			h.r.register["ws1"].assets["srv-1"].approved.record.Cap = "100"
		},
		"a used entry that is not approved": func(h *harness) {
			h.r.register["ws1"].assets["srv-1"].used[1] = true
		},
		"a reference without its asset": func(h *harness) {
			h.r.register["ws1"].refs["tag-x"] = "srv-9"
		},
		"two references for one asset": func(h *harness) {
			h.r.register["ws1"].refs["tag-x"] = "srv-1"
		},
		"a revision that leaves its pool": func(h *harness) {
			h.r.register["ws1"].assets["srv-1"].revisions[0].record.Pool = "dc-2"
		},
		"an asset in a version of another pool": func(h *harness) {
			h.r.register["ws1"].assets["srv-1"].identity.Pool = "dc-2"
		},
		"an entry of another period": func(h *harness) {
			h.r.workspaces["ws1"]["dc-1"].versions[2].components["dep"].cited.spec.To = time.Date(2026, 10, 30, 0, 0, 0, 0, time.UTC)
		},
		"a current version citing an unused entry": func(h *harness) {
			h.r.register["ws1"].assets["srv-1"].used = map[int64]bool{}
		},
		"a current version citing a changed entry": func(h *harness) {
			h.r.workspaces["ws1"]["dc-1"].versions[2].components["dep"].cited = &entry{spec: entryOf(10, "1"), print: "other"}
		},
		"a recorded power cost without covers": func(h *harness) {
			held := h.r.workspaces["ws1"]["dc-1"].versions[2]
			held.components["p"] = &component{spec: power("p", "0", Estimated, 10)}
		},
		"a cover that overlaps another pool": func(h *harness) {
			h.r.workspaces["ws1"]["dc-1"].versions[2].spec.Covers = []Cover{{Kind: VCenterSource, Source: "vc-1"}}
			h.r.workspaces["ws1"]["dc-2"] = &pool{versions: map[int]*version{1: {spec: covered(header(1, 10, 0))}}}
		},
		"a direct cost without its share": func(h *harness) {
			held := h.r.workspaces["ws1"]["dc-1"].versions[2]
			held.components["d"] = &component{spec: claimed("d", "0", "t1")}
			held.spec.Covers = []Cover{{Kind: VCenterSource, Source: "vc-9"}}
		},
		"a direct share borne by the msp": func(h *harness) {
			held := h.r.workspaces["ws1"]["dc-1"].versions[2]
			held.components["d"] = &component{spec: claimed("d", "0", "msp")}
			held.spec.Covers = []Cover{{Kind: VCenterSource, Source: "vc-9"}}
			held.shares[len(held.shares)-1].Direct = "0"
		},
		"a sum over the cap": func(h *harness) {
			made := h.r.workspaces["ws1"]["dc-1"].versions[2].components["dep"]
			made.amount, _ = h.r.number("900")
		},
	} {
		h := newHarness(t, nil)
		h.enrol(recordOf("srv-1", Server, Depreciation, "800", entryOf(10, "400")))
		for number := 1; number <= 2; number++ {
			h.open(header(number, 10, number-1))
			h.asset(number, Asset{ID: "srv-1"})
			h.put(number, scheduled("dep", Depreciation, "srv-1", 10))
			h.basis(number, shares("1"))
			h.record(number)
		}
		if err := h.r.audited(); err != nil {
			t.Fatal(err)
		}
		breakIt(h)
		if h.r.audited() == nil {
			t.Errorf("%s: the audit passed", name)
		}
	}
}

func TestKindAndCapFreezeAtFirstUse(t *testing.T) {
	h := newHarness(t, func(l *Limits) { l.Revisions = 8 })
	base := recordOf("srv-1", Server, Depreciation, "1000", entryOf(10, "100"), entryOf(11, "100"))
	h.enrol(base)
	h.enrol(change(base, func(r *Record) { r.Kind, r.Cap = GPU, "1200" }))
	h.enrol(base)
	pending, err := h.r.RegisterAsset("ws1", change(base, func(r *Record) { r.Cap = "1100" }), "author-1")
	if err != nil {
		t.Fatalf("a cap may change before first use: %v", err)
	}
	h.open(header(1, 10, 0))
	h.asset(1, Asset{ID: "srv-1"})
	h.put(1, scheduled("dep", Depreciation, "srv-1", 10))
	h.basis(1, shares("1"))
	h.record(1)
	before := h.r.dump()
	wantErr(t, second(h.r.ApproveAsset("ws1", "srv-1", pending, "approver-1")), ErrAssetIdentity, "approving another cap after first use")
	for name, apply := range map[string]func(*Record){
		"another cap": func(r *Record) { r.Cap = "1300" }, "the spelling of the cap": func(r *Record) { r.Cap = "1000.0" }, "another kind": func(r *Record) { r.Kind = GPU },
	} {
		wantErr(t, second(h.r.RegisterAsset("ws1", change(base, apply), "author-1")), ErrAssetIdentity, name+" after first use")
	}
	h.unchanged(before, "a frozen kind and cap")
	h.enrol(change(base, func(r *Record) { r.Entries = append(r.Entries, entryOf(12, "100")) }))
}

func TestAStaleAssetCopyIsRefused(t *testing.T) {
	h := newHarness(t, nil)
	base := recordOf("srv-1", Server, Depreciation, "1000", entryOf(10, "100"))
	h.enrol(base)
	h.open(header(1, 10, 0))
	h.asset(1, Asset{ID: "srv-1"})
	h.put(1, scheduled("dep", Depreciation, "srv-1", 10))
	h.basis(1, shares("1"))
	h.enrol(change(base, func(r *Record) { r.Kind, r.Cap = GPU, "2000" }))
	before := h.r.dump()
	wantErr(t, second(h.r.RecordApproval("ws1", "dc-1", 1, approved)), ErrRejected, "an asset copied from a retired revision")
	if got := h.view(1).Blockers; !got.Uncited || got.PowerScopeMissing {
		t.Fatalf("a stale asset copy is not shown as uncited: %+v", got)
	}
	h.unchanged(before, "a stale asset copy")
	h.clock.advance(time.Hour)
	h.asset(1, Asset{ID: "srv-1"})
	if page, err := h.r.Assets("ws1", "dc-1", 1, "", 1); err != nil || page[0] != (Asset{ID: "srv-1", Kind: GPU, Method: Depreciation, Acquisition: "2000"}) || !h.view(1).Changed.Equal(start.Add(time.Hour)) {
		t.Fatalf("putting the asset again takes the approved revision: %+v %v", page, err)
	}
	before = h.r.dump()
	h.asset(1, Asset{ID: "srv-1"})
	h.unchanged(before, "a repeat of a current copy")
	h.record(1)
	if err := h.r.audited(); err != nil {
		t.Fatal(err)
	}
}

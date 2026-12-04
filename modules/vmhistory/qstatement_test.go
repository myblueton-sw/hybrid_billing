package vmhistory

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math/big"
	"slices"
	"strings"
	"testing"
	"time"
)

const gib = 1 << 30

func quantityScene(t *testing.T) *scene {
	s := newScene(t)
	s.vm("vm-1", "2", "cust-a")
	s.vm("vm-2", "4", "cust-b")
	s.vm("vm-3", "1", "")
	s.mapKey("map-a", "cust-a", "org-1", october.Add(-10*day), time.Time{})
	s.mapKey("map-b", "cust-b", "org-2", october.Add(-10*day), time.Time{})
	s.seal(2, "vm-1", "vm-2", "vm-3")
	return s
}

func (s *scene) qdraft(organization string, from, to time.Time) QuantityStatement {
	s.t.Helper()
	out, err := s.r.DraftQuantityStatement("ws1", "vc-1", organization, from, to)
	if err != nil {
		s.t.Fatalf("quantity draft %s: %v", organization, err)
	}
	return out
}

func (s *scene) qseal(id, organization string, from, to time.Time) QuantityStatementView {
	s.t.Helper()
	view, err := s.r.SealQuantityStatement("ws1", "vc-1", id, s.qdraft(organization, from, to), "carol")
	if err != nil {
		s.t.Fatalf("quantity seal %s: %v", id, err)
	}
	return view
}

func qText(st QuantityStatement) string {
	parts := []string{st.CPUSeconds + "/" + st.MemoryByteSeconds + "/" + st.DiskByteSeconds}
	for _, each := range st.Citations {
		parts = append(parts, fmt.Sprintf("%s/%s/%s-%s=%s/%s/%s", each.VM, each.Key, each.From.Format("01-02T15"), each.To.Format("01-02T15"), each.CPUSeconds, each.MemoryByteSeconds, each.DiskByteSeconds))
	}
	for _, each := range st.Excluded {
		parts = append(parts, fmt.Sprintf("%s/%s/%s-%s:%v", each.VM, absent(each.Key), each.From.Format("01-02T15"), each.To.Format("01-02T15"), each.Reasons))
	}
	return strings.Join(parts, " ")
}

func times(factor, seconds int64) string {
	return new(big.Int).Mul(big.NewInt(factor), big.NewInt(seconds)).String()
}

func TestAQuantityStatementCitesTheFrozenEntriesOfTheOrganisationsVMs(t *testing.T) {
	s := quantityScene(t)
	from, to := october, october.Add(3*day)
	got := s.qdraft("org-1", from, to)
	two := int64(2 * 86400)
	want := fmt.Sprintf("%s/%s/%s vm-1/cust-a/10-01T00-10-03T00=%s/%s/%s vm-1/cust-a/10-03T00-10-04T00:[aggregate_unapproved]",
		times(2, two), times(4*gib, two), times(10*gib, two), times(2, two), times(4*gib, two), times(10*gib, two))
	if qText(got) != want || !got.formed() || got.Quantum != QuantityQuantum {
		t.Fatalf("%s\n%s", qText(got), want)
	}
	sealed, err := s.r.SealQuantityStatement("ws1", "vc-1", "q-1", got, "carol")
	if err != nil || sealed.ID != "q-1" || sealed.Source != "vc-1" || quantityEncoded(sealed.Statement) != quantityEncoded(got) {
		t.Fatalf("%+v %v", sealed, err)
	}
	if again, err := s.r.SealQuantityStatement("ws1", "vc-1", "q-1", got, "carol"); err != nil || !again.Sealed.Equal(sealed.Sealed) {
		t.Fatalf("an identical repeat: %+v %v", again, err)
	}
	other := s.qdraft("org-2", from, to)
	if !strings.Contains(qText(other), "vm-2/cust-b/10-01T00-10-03T00="+times(4, two)) || strings.Contains(qText(other), "vm-1") || strings.Contains(qText(other), "vm-3") {
		t.Fatalf("another organisation's statement names only its VMs: %s", qText(other))
	}
	if _, err := s.r.SealQuantityStatement("ws1", "vc-1", "q-2", other, "carol"); err != nil {
		t.Fatal(err)
	}
	views, err := s.r.QuantityStatements("ws1", "vc-1")
	if err != nil || len(views) != 2 || views[0].ID != "q-1" || views[1].Statement.Organization != "org-2" {
		t.Fatalf("%+v %v", views, err)
	}
	if marks, err := s.r.QuantityStatementSuperseded("ws1", "vc-1", "q-1"); err != nil || !slices.Equal(marks, []bool{false}) {
		t.Fatalf("%v %v", marks, err)
	}
	for name, err := range map[string]error{
		"statements of another workspace": second(s.r.QuantityStatements("ws2", "vc-1")),
		"marks of another workspace":      second(s.r.QuantityStatementSuperseded("ws2", "vc-1", "q-1")),
		"marks of an unknown statement":   second(s.r.QuantityStatementSuperseded("ws1", "vc-1", "q-9")),
		"a draft of another workspace":    second(s.r.DraftQuantityStatement("ws2", "vc-1", "org-9", from, to)),
	} {
		wantErr(t, err, ErrNotFound, name)
	}
	s.replayed(s.journal, s.settings, s.ports())
}

func TestASealRefusesInTheDesignedOrder(t *testing.T) {
	s := quantityScene(t)
	from, to := october, october.Add(2*day)
	got := s.qdraft("org-1", from, to)
	s.qseal("q-1", "org-1", from, october.Add(day))
	long := strings.Repeat("q", 121)
	for name, c := range map[string]struct {
		workspace, source, id string
		stated                QuantityStatement
		actor                 string
		want                  error
	}{
		"a malformed id":                  {"ws1", "vc-1", "q 2", got, "carol", ErrInvalid},
		"an id longer than 120 bytes":     {"ws1", "vc-1", long, got, "carol", ErrInvalid},
		"no organisation":                 {"ws1", "vc-1", "q-2", alter(got, func(st *QuantityStatement) { st.Organization = "" }), "carol", ErrInvalid},
		"an empty period":                 {"ws1", "vc-1", "q-2", alter(got, func(st *QuantityStatement) { st.To = st.From }), "carol", ErrInvalid},
		"another workspace":               {"ws2", "vc-1", "q-2", got, "carol", ErrNotFound},
		"another source":                  {"ws1", "vc-9", "q-2", got, "carol", ErrNotFound},
		"the same id by another actor":    {"ws1", "vc-1", "q-1", got, "dave", ErrConflict},
		"the same id for another period":  {"ws1", "vc-1", "q-1", got, "carol", ErrConflict},
		"a line id of a sealed statement": {"ws1", "vc-1", "q-1.vcpu", alter(got, func(st *QuantityStatement) { st.Organization = "org-2" }), "carol", ErrConflict},
		"a period inside a day":           {"ws1", "vc-1", "q-2", alter(got, func(st *QuantityStatement) { st.To = st.To.Add(-time.Hour) }), "carol", ErrNotWholeDays},
		"an organisation unknown here":    {"ws1", "vc-1", "q-2", alter(got, func(st *QuantityStatement) { st.Organization = "org-9" }), "carol", ErrNotFound},
		"another total":                   {"ws1", "vc-1", "q-2", alter(got, func(st *QuantityStatement) { st.CPUSeconds = "1" }), "carol", ErrFactsChanged},
		"a day already claimed":           {"ws1", "vc-1", "q-2", got, "carol", ErrQuantityClaimed},
	} {
		_, err := s.r.SealQuantityStatement(c.workspace, c.source, c.id, c.stated, c.actor)
		wantErr(t, err, c.want, name)
	}
	s.orgs.down = true
	_, err := s.r.SealQuantityStatement("ws1", "vc-1", "q-2", got, "carol")
	wantErr(t, err, ErrUnavailable, "the organisations port is down")
	s.orgs.down = false
	s.standings["col-1"] = Running
	held := s.qdraft("org-1", october.Add(day), to)
	if !strings.Contains(qText(held), "[quantity_unavailable]") {
		t.Fatalf("a running collection: %s", qText(held))
	}
	_, err = s.r.SealQuantityStatement("ws1", "vc-1", "q-2", held, "carol")
	wantErr(t, err, ErrQuantityUnavailable, "a running collection")
	delete(s.standings, "col-1")
	s.qseal("q-2", "org-1", october.Add(day), to)
	s.r.failed.Store(true)
	_, err = s.r.SealQuantityStatement("ws1", "vc-1", "q-3", got, "carol")
	wantErr(t, err, ErrJournal, "a stopped journal")
}

func TestTheIdAndLineIdsAreOneNamespaceAcrossSourcesAndKinds(t *testing.T) {
	s := quantityScene(t)
	if err := s.r.PutAsset("ws1", "vc-2", machine("vm-x")); err != nil {
		t.Fatal(err)
	}
	s.qseal("q-1", "org-1", october, october.Add(day))
	sources, unlock := s.r.enter("ws1")
	sources["vc-2"].statements["e.memory"] = &statement{id: "e.memory"}
	unlock()
	empty := QuantityStatement{Organization: "org-1", From: october.Add(day), To: october.Add(2 * day), Quantum: QuantityQuantum}
	for name, c := range map[string]struct{ source, id string }{
		"the id in another source":          {"vc-2", "q-1"},
		"a line id of another source's":     {"vc-2", "q-1.disk"},
		"an id whose line is an energy id":  {"vc-1", "e"},
		"an energy id as a quantity id":     {"vc-1", "e.memory"},
		"an id whose line is a sealed line": {"vc-2", "q-1.vcpu"},
	} {
		_, err := s.r.SealQuantityStatement("ws1", c.source, c.id, empty, "carol")
		wantErr(t, err, ErrConflict, name)
	}
}

func TestTwoOrganisationsSealTheirOwnKeysOfOneVMDay(t *testing.T) {
	s := newScene(t)
	s.asset(machine("vm-1"))
	s.span(sized("vm-1-a", "vm-1", -240, 12, "2", "4 GiB", "10 GiB", "cust-a"))
	s.span(sized("vm-1-b", "vm-1", 12, 480, "4", "8 GiB", "10 GiB", "cust-b"))
	if err := second(s.r.PutSpan("ws1", "vc-1", sized("vm-1-c", "vm-1", 6, 18, "1", "1 GiB", "1 GiB", "cust-c"))); err != ErrRejected {
		t.Fatalf("a span that overlaps a live span is refused, so the keys of one day hold disjoint seconds: %v", err)
	}
	s.mapKey("map-a", "cust-a", "org-1", october.Add(-10*day), time.Time{})
	s.mapKey("map-b", "cust-b", "org-2", october.Add(-10*day), time.Time{})
	s.seal(2, "vm-1")
	one := s.qseal("q-1", "org-1", october, october.Add(day))
	if qText(one.Statement) != fmt.Sprintf("86400/%s/%s vm-1/cust-a/10-01T00-10-02T00=86400/%s/%s", times(4*gib, 43200), times(10*gib, 43200), times(4*gib, 43200), times(10*gib, 43200)) {
		t.Fatal(qText(one.Statement))
	}
	two := s.qseal("q-2", "org-2", october, october.Add(day))
	if two.Statement.CPUSeconds != times(4, 43200) {
		t.Fatal(qText(two.Statement))
	}
	s.approved(Proposal{ID: "void-a", Kind: VoidOrgMapProposal, Target: "map-a", Reason: WrongReport})
	s.mapKey("map-a2", "cust-a", "org-2", october.Add(-10*day), time.Time{})
	remapped := s.qdraft("org-2", october, october.Add(day))
	if !strings.Contains(qText(remapped), "vm-1/cust-a/") {
		t.Fatalf("the remapped key is now the second organisation's: %s", qText(remapped))
	}
	_, err := s.r.SealQuantityStatement("ws1", "vc-1", "q-3", remapped, "carol")
	wantErr(t, err, ErrQuantityClaimed, "a remapped key billed to a second organisation")
	if empty := s.qdraft("org-1", october, october.Add(day)); len(empty.Citations)+len(empty.Excluded) != 0 || empty.CPUSeconds != "0" {
		t.Fatalf("the first organisation no longer holds the key: %s", qText(empty))
	}
	s.replayed(s.journal, s.settings, s.ports())
}

func TestARevisedDayOfASealedStatementIsNeverCitedAgain(t *testing.T) {
	s := quantityScene(t)
	s.qseal("q-1", "org-1", october, october.Add(2*day))
	if _, err := s.r.VoidSpan("ws1", "vc-1", "vm-1-s", WithdrawnAtSource); err != nil {
		t.Fatal(err)
	}
	s.span(sized("vm-1-s2", "vm-1", -240, 24*20, "3", "4 GiB", "10 GiB", "cust-a"))
	stale := s.qdraft("org-1", october, october.Add(2*day))
	if qText(stale) != "0/0/0 vm-1/cust-a/10-01T00-10-03T00:[superseded_pending]" {
		t.Fatalf("a changed day: %s", qText(stale))
	}
	if _, err := s.r.ProposeAggregate("ws1", "vc-1", "vm-1-r", "vm-1", dayText(0), "alice"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.r.ApproveProposal("ws1", "vc-1", "vm-1-r", "bob", everyone); err != nil {
		t.Fatal(err)
	}
	revised := s.qdraft("org-1", october, october.Add(day))
	if revised.CPUSeconds != times(3, 86400) {
		t.Fatalf("the revision: %s", qText(revised))
	}
	_, err := s.r.SealQuantityStatement("ws1", "vc-1", "q-2", revised, "carol")
	wantErr(t, err, ErrQuantityClaimed, "a revision of a claimed day")
	views, _ := s.r.QuantityStatements("ws1", "vc-1")
	if views[0].Statement.CPUSeconds != times(2, 2*86400) {
		t.Fatalf("a sealed statement never changes: %s", qText(views[0].Statement))
	}
	if marks, err := s.r.QuantityStatementSuperseded("ws1", "vc-1", "q-1"); err != nil || !slices.Equal(marks, []bool{true}) {
		t.Fatalf("the citation of a revised day is marked: %v %v", marks, err)
	}
	s.replayed(s.journal, s.settings, s.ports())
}

func TestDaysAKeyDoesNotMapWhollyToTheOrganisationAreExcluded(t *testing.T) {
	s := newScene(t)
	s.vm("vm-1", "2", "cust-a")
	s.vm("vm-2", "2", "cust-b")
	s.mapKey("map-a1", "cust-a", "org-1", october.Add(-10*day), at(12))
	s.mapKey("map-a2", "cust-a", "org-2", at(12), time.Time{})
	s.mapKey("map-b", "cust-b", "org-1", at(36), time.Time{})
	s.seal(3, "vm-1", "vm-2")
	day1 := "172800/" + times(4*gib, 86400) + "/" + times(10*gib, 86400)
	if got := qText(s.qdraft("org-1", october, october.Add(3*day))); got != day1+" vm-2/cust-b/10-03T00-10-04T00="+day1+
		" vm-1/cust-a/10-01T00-10-02T00:[organisation_split_in_day] vm-2/cust-b/10-02T00-10-03T00:[organisation_unmapped]" {
		t.Fatal(got)
	}
	two := qText(s.qdraft("org-2", october, october.Add(3*day)))
	if !strings.Contains(two, "vm-1/cust-a/10-01T00-10-02T00:[organisation_split_in_day]") || !strings.Contains(two, "vm-1/cust-a/10-02T00-10-04T00=345600/") {
		t.Fatal(two)
	}
}

func TestADayThatIsNotCompleteOrNotAllocatedIsNeverBilledInAnyDimension(t *testing.T) {
	s := newScene(t)
	s.asset(machine("vm-1"))
	s.span(sized("vm-1-s", "vm-1", -240, 24*20, "2", "4 GiB", "", "cust-a"))
	s.vm("vm-2", "2", "cust-a")
	s.mapKey("map-a", "cust-a", "org-1", october.Add(-10*day), time.Time{})
	s.through(october.Add(2 * day))
	if _, err := s.r.ProposeAggregate("ws1", "vc-1", "vm-1-d0", "vm-1", dayText(0), "alice"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.r.ApproveProposal("ws1", "vc-1", "vm-1-d0", "bob", everyone); err != nil {
		t.Fatal(err)
	}
	s.aggregate("vm-2-d0", "vm-2", dayText(0))
	got := s.qdraft("org-1", october, october.Add(day))
	if qText(got) != "172800/"+times(4*gib, 86400)+"/"+times(10*gib, 86400)+" vm-2/cust-a/10-01T00-10-02T00=172800/"+times(4*gib, 86400)+"/"+times(10*gib, 86400)+" vm-1/cust-a/10-01T00-10-02T00:[disk_not_stated]" {
		t.Fatal(qText(got))
	}
	s.profileChange(2, func(p *Profile) { p.CPUBasis = "used" })
	_, err := s.r.DraftQuantityStatement("ws1", "vc-1", "org-1", october, october.Add(day))
	wantErr(t, err, ErrQuantityBasisUnsupported, "an active profile with a used basis")
	_, err = s.r.SealQuantityStatement("ws1", "vc-1", "q", got, "carol")
	wantErr(t, err, ErrQuantityBasisUnsupported, "seal under a used basis")
}

func TestTheVMDaysBoundIsCheckedBeforeAnyDayIsRecomputed(t *testing.T) {
	settings := sceneSettings()
	settings.Limits.QuantityVMDays = MinQuantityVMDays
	s := &scene{orgs: &orgPort{known: map[string][]string{"ws1": {"org-1"}}}, standings: collections{}, settings: settings}
	s.harness, s.journal = journaled(t, settings, s.ports())
	s.vm("vm-1", "2", "cust-a")
	s.vm("vm-2", "2", "cust-a")
	s.mapKey("map-a", "cust-a", "org-1", october.Add(-10*day), time.Time{})
	if got := s.qdraft("org-1", october, october.Add(15*day)); len(got.Excluded) != 2 {
		t.Fatalf("30 VM-days: %s", qText(got))
	}
	_, err := s.r.DraftQuantityStatement("ws1", "vc-1", "org-1", october, october.Add(16*day))
	wantErr(t, err, ErrLimit, "32 VM-days")
	for _, bad := range []int{-1, MinQuantityVMDays - 1, MaxQuantityVMDays + 1} {
		limits := testLimits()
		limits.QuantityVMDays = bad
		if _, err := NewRegistry(limits, (&testClock{at: start}).read); err != ErrInvalid {
			t.Fatalf("%d: %v", bad, err)
		}
	}
	if (Limits{}).quantityVMDays() != DefaultQuantityVMDays {
		t.Fatal("0 takes the default")
	}
}

func lineOracle(amount *big.Int, per *big.Rat) (string, string) {
	exact := new(big.Rat).Quo(new(big.Rat).SetInt(amount), per)
	millionths := new(big.Rat).Mul(exact, big.NewRat(1000000, 1))
	steps := new(big.Int).Quo(millionths.Num(), millionths.Denom())
	quantity := new(big.Rat).SetFrac(steps, big.NewInt(1000000)).FloatString(6)
	quantity = strings.TrimRight(strings.TrimRight(quantity, "0"), ".")
	left := new(big.Rat).Sub(new(big.Rat).SetInt(new(big.Int).Mul(amount, big.NewInt(1000000))), new(big.Rat).Mul(new(big.Rat).SetInt(steps), per))
	return quantity, left.FloatString(0)
}

func TestTheLiteralLineTableHoldsAgainstAnIndependentOracle(t *testing.T) {
	hour, gibHourRat := big.NewRat(3600, 1), new(big.Rat).SetInt(new(big.Int).Mul(big.NewInt(gib), big.NewInt(3600)))
	for _, c := range []struct {
		dimension         int
		amount            string
		quantity, remains string
	}{
		{0, "345600", "96", "0"},
		{0, "1", "0.000277", "2800"},
		{1, "3600000000000", "0.931322", "2221159219200"},
		{2, "1288490188800", "0.333333", "1288490188800"},
		{1, new(big.Int).Mul(big.NewInt(8*gib), big.NewInt(86400)).String(), "192", "0"},
		{2, "0", "0", "0"},
	} {
		stated := QuantityStatement{Quantum: QuantityQuantum, CPUSeconds: "0", MemoryByteSeconds: "0", DiskByteSeconds: "0"}
		*[]*string{&stated.CPUSeconds, &stated.MemoryByteSeconds, &stated.DiskByteSeconds}[c.dimension] = c.amount
		lines, err := QuantityLines("q-1", stated)
		if err != nil || len(lines) != 3 {
			t.Fatal(err)
		}
		line := lines[c.dimension]
		per := []*big.Rat{hour, gibHourRat, gibHourRat}[c.dimension]
		quantity, remains := lineOracle(amount(c.amount), per)
		if line.Quantity != c.quantity || line.Remainder != c.remains || quantity != c.quantity || remains != c.remains {
			t.Fatalf("%s: %+v, oracle %s %s", c.amount, line, quantity, remains)
		}
	}
	lines, _ := QuantityLines("q-1", QuantityStatement{Quantum: QuantityQuantum, CPUSeconds: "1", MemoryByteSeconds: "1", DiskByteSeconds: "1"})
	if got := fmt.Sprint(lines); got != "[{q-1.vcpu vm.vcpu_hour vCPU-hour 0.000277 2800} {q-1.memory vm.memory_gib_hour GiB-hour 0 1000000} {q-1.disk vm.disk_gib_hour GiB-hour 0 1000000}]" {
		t.Fatal(got)
	}
	for name, stated := range map[string]QuantityStatement{
		"another quantum": {Quantum: "0.001", CPUSeconds: "1", MemoryByteSeconds: "1", DiskByteSeconds: "1"},
		"a signed amount": {Quantum: QuantityQuantum, CPUSeconds: "-1", MemoryByteSeconds: "1", DiskByteSeconds: "1"},
		"no amount":       {Quantum: QuantityQuantum},
	} {
		if _, err := QuantityLines("q-1", stated); err != ErrInvalid {
			t.Fatalf("%s: %v", name, err)
		}
	}
}

func TestQuantityStatementRecordsReplayAndArePinned(t *testing.T) {
	s := quantityScene(t)
	s.qseal("q-1", "org-1", october, october.Add(2*day))
	var first []byte
	for index, line := range s.journal.lines {
		op := decodeOp(t, line)
		again, err := json.Marshal(op)
		if err != nil || !bytes.Equal(again, line) {
			t.Fatalf("record %d does not re-encode byte-identically:\n%s\n%s", index+1, line, again)
		}
		if op.Kind == OpQuantityStatement && first == nil {
			first = line
		}
	}
	sum := sha256.Sum256(first)
	if got := hex.EncodeToString(sum[:8]); got != "3d60e3c2b2c344eb" {
		t.Errorf("quantity statement pin: %s %d bytes\n%s", got, len(first), first)
	}
	s.replayed(s.journal, s.settings, s.ports())
}

func TestASealAboveTheRecordBoundIsRefusedAndAppendsNothing(t *testing.T) {
	settings := sceneSettings()
	settings.Limits.Assets = 60
	s := &scene{orgs: &orgPort{known: map[string][]string{"ws1": {"org-1"}}}, standings: collections{}, settings: settings}
	s.harness, s.journal = journaled(t, settings, s.ports())
	key := strings.Repeat("k", 128)
	var vms []string
	for n := range 50 {
		vm := fmt.Sprintf("%03d", n) + strings.Repeat("v", 124)
		vms = append(vms, vm)
		s.asset(machine(vm))
		s.span(sized(vm+"s", vm, -240, 24*40, "2", "4 GiB", "10 GiB", key))
	}
	s.mapKey("map", key, "org-1", october.Add(-10*day), time.Time{})
	s.through(october.Add(30 * day))
	for n, vm := range vms {
		for d := 0; d < 30; d += 2 {
			s.aggregate(fmt.Sprintf("a%d-%d", n, d), vm, dayText(d))
		}
	}
	from, to := october, october.Add(30*day)
	drafted := s.qdraft("org-1", from, to)
	size, err := sizeOf(Op{Kind: OpQuantityStatement, At: s.clock.at, Workspace: "ws1", Source: "vc-1", ID: "q-big", Actor: "carol", Quantity: &drafted})
	if err != nil || size <= RecordBound || len(drafted.Citations) != 750 || len(drafted.Excluded) != 750 {
		t.Fatalf("the fixture must pass the bound: %d B, %d citations, %d exclusions", size, len(drafted.Citations), len(drafted.Excluded))
	}
	lines, spent := s.journal.count(), s.r.spentBy("ws1")
	_, err = s.r.SealQuantityStatement("ws1", "vc-1", "q-big", drafted, "carol")
	wantErr(t, err, ErrLimit, "a record above the bound")
	if views, _ := s.r.QuantityStatements("ws1", "vc-1"); s.journal.count() != lines || s.r.spentBy("ws1") != spent || len(views) != 0 || len(s.r.workspaces["ws1"]["vc-1"].qclaims) != 0 {
		t.Fatal("a refused seal appended or claimed something")
	}
	s.qseal("q-small", "org-1", from, october.Add(2*day))
}

func TestTheStraddledHoursOfAZoneChangeAreNeverCitedOrClaimed(t *testing.T) {
	s := newScene(t)
	s.asset(machine("vm-1"))
	seoul := zoned(t, "Asia/Seoul", 2026, 11, 20)
	if _, err := s.r.ProposeZone("ws1", seoul, "alice"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.r.ApproveZone("ws1", 2, "bob", everyone); err != nil {
		t.Fatal(err)
	}
	s.clock.at = time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	s.span(sized("vm-1-s", "vm-1", -240, 24*61, "2", "4 GiB", "10 GiB", "cust-a"))
	s.mapKey("map-a", "cust-a", "org-1", october.Add(-10*day), time.Time{})
	s.through(s.clock.at)
	s.aggregate("d18", "vm-1", "2026-11-18")
	s.aggregate("d20", "vm-1", "2026-11-20")
	from, to := time.Date(2026, 11, 18, 0, 0, 0, 0, time.UTC), seoul.From.Add(day)
	view := s.qseal("q-1", "org-1", from, to)
	whole := "172800/" + times(4*gib, 86400) + "/" + times(10*gib, 86400)
	if got := qText(view.Statement); got != fmt.Sprintf("%s/%s/%s vm-1/cust-a/11-18T00-11-19T00=%s vm-1/cust-a/11-19T15-11-20T15=%s vm-1/cust-a/11-19T00-11-19T15:[zone_change_straddled]",
		"345600", times(8*gib, 86400), times(20*gib, 86400), whole, whole) {
		t.Fatal(got)
	}
	for _, held := range s.r.workspaces["ws1"]["vc-1"].qclaims["vm-1"] {
		if held.from.Before(seoul.From) && held.to.After(from.Add(day)) {
			t.Fatalf("the straddled hours are claimed: %+v", held)
		}
	}
	if n := len(s.r.workspaces["ws1"]["vc-1"].qclaims["vm-1"]); n != 2 {
		t.Fatalf("%d claims", n)
	}
	s.replayed(s.journal, s.settings, s.ports())
}

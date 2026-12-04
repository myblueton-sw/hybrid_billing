package fx

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"reflect"
	"strconv"
	"testing"
	"time"
)

func TestEveryVersionMethodAwaitsApproval(t *testing.T) {
	usd := need("n", "USD", "KRW", "2026-11-10")
	ended := VersionInput{Version: 1, Effective: "2026-01-01", Author: "author", Method: MethodEnded}
	allowed := VersionInput{Version: 1, Effective: "2026-01-01", Author: "author", Method: MethodDefaultAllowed}
	fixed := pricing(VersionInput{Version: 1, Effective: "2026-01-01", Author: "author", Method: MethodFixed, Construction: ConstructionDirect, Unit: 1, Value: "1300", Evidence: "doc"})
	average := pricing(VersionInput{Version: 1, Effective: "2026-01-01", Author: "author", Method: MethodMonthlyAverage, RateSource: "bank", Series: "deal", Construction: ConstructionDirect, Month: MonthPrevious, Averaging: Averaging, LeastDays: 1})
	for name, c := range map[string]struct {
		level, keyed string
		v            VersionInput
		approved     string
	}{
		"customer ended":   {LevelCustomer, "cust-1", ended, "contract/con/1300"},
		"customer fixed":   {LevelCustomer, "cust-1", fixed, "customer_exception/cust/1300"},
		"contract dated":   {LevelContract, "con-1", dated(1, "2026-01-01", ConstructionDirect), "contract/con/1350"},
		"contract average": {LevelContract, "con-1", average, "contract/con/1350"},
		"default allowed":  {LevelContract, "con-1", allowed, "msp_default/msp/1300"},
		"msp":              {LevelMSP, "", fixed, "msp_default/msp/1300"},
	} {
		r, _ := open(t)
		feed(t, r, key("USD", "KRW", "2026-10-10"), 1, 1, "1350")
		feed(t, r, key("USD", "KRW", "2026-11-10"), 1, 1, "1350")
		if c.level != LevelContract {
			policyVersion(t, r, "con", attrs(LevelContract, "con-1", "USD", "KRW"), allowed)
			if c.level == LevelCustomer {
				r.WithdrawPolicyVersion("ws", "con", 1, "boss", "mistake")
				policyVersion(t, r, "con", attrs(LevelContract, "con-1", "USD", "KRW"), func() VersionInput { v := fixed; v.Version, v.Effective = 2, "2026-02-01"; return v }())
			}
		}
		if c.level != LevelMSP {
			policyVersion(t, r, "msp", attrs(LevelMSP, "", "USD", "KRW"), fixed)
		}
		id := map[string]string{LevelCustomer: "cust", LevelContract: "con", LevelMSP: "msp"}[c.level]
		recordVersion(t, r, id, attrs(c.level, c.keyed, "USD", "KRW"), c.v)
		if got := reason(t, r, "a", usd); got != "held:awaiting_approval" {
			t.Errorf("%s awaiting: %s", name, got)
		}
		approveVersion(t, r, id, 1)
		if got := reason(t, r, "b", usd); got != c.approved {
			t.Errorf("%s approved: %s", name, got)
		}
	}
}

func TestPolicyApprovalsNeedOthersThanTheAuthor(t *testing.T) {
	r, _ := open(t)
	recordVersion(t, r, "p", attrs(LevelContract, "con-1", "USD", "KRW"), dated(1, "2026-01-01", ConstructionDirect))
	for name, c := range map[string]struct {
		approvers []string
		reference string
		want      string
	}{
		"none": {nil, "ok", "invalid"}, "four": {[]string{"a", "b", "c", "d"}, "ok", "invalid"}, "twice": {[]string{"a", "a"}, "ok", "invalid"},
		"form": {[]string{"a b"}, "ok", "invalid"}, "reference": {[]string{"a"}, "", "invalid"},
		"the author": {[]string{"author"}, "ok", "rejected"}, "the author among three": {[]string{"a", "b", "author"}, "ok", "rejected"},
	} {
		if _, err := r.RecordPolicyApproval("ws", "p", 1, Approvals{Approvers: c.approvers, Reference: c.reference}); kind(err) != c.want {
			t.Errorf("%s: %v", name, err)
		}
	}
	if _, err := r.RecordPolicyApproval("other", "p", 1, Approvals{Approvers: []string{"a"}, Reference: "ok"}); kind(err) != "not_found" {
		t.Errorf("another workspace: %v", err)
	}
	view, err := r.RecordPolicyApproval("ws", "p", 1, Approvals{Approvers: []string{"a", "b", "c"}, Reference: "ok"})
	if err != nil || view.State != VersionApproved || len(view.Approval.Approvers) != 3 {
		t.Fatalf("three approvers: %v %+v", err, view)
	}
	if _, err := r.RecordPolicyApproval("ws", "p", 1, Approvals{Approvers: []string{"a", "b", "c"}, Reference: "ok"}); err != nil {
		t.Errorf("identical repeat: %v", err)
	}
	if _, err := r.RecordPolicyApproval("ws", "p", 1, Approvals{Approvers: []string{"b", "a", "c"}, Reference: "ok"}); kind(err) != "conflict" {
		t.Errorf("another order: %v", err)
	}
}

func TestVersionsAreNeverRetroactive(t *testing.T) {
	r, clock := open(t)
	recordVersion(t, r, "old", attrs(LevelContract, "old", "USD", "KRW"), dated(1, "2026-01-01", ConstructionDirect))
	clock.set(time.Date(2026, 11, 13, 20, 0, 0, 0, time.UTC))
	for _, c := range []struct {
		offset    int
		effective string
		want      string
	}{{0, "2026-11-12", "rejected"}, {0, "2026-11-13", "ok"}, {540, "2026-11-13", "rejected"}, {540, "2026-11-14", "ok"}, {-720, "2026-11-12", "rejected"}, {-720, "2026-11-13", "ok"}} {
		if err := r.SetOffset(c.offset); err != nil {
			t.Fatal(err)
		}
		id := "p" + strconv.Itoa(c.offset+1000) + c.effective
		if _, err := r.RecordPolicyVersion("ws", id, attrs(LevelContract, id, "USD", "KRW"), dated(1, c.effective, ConstructionDirect)); kind(err) != c.want {
			t.Errorf("offset %d effective %s: %v", c.offset, c.effective, err)
		}
	}
	for _, minutes := range []int{-721, 841} {
		if err := r.SetOffset(minutes); kind(err) != "invalid" {
			t.Errorf("offset %d: %v", minutes, err)
		}
	}
	if _, err := r.RecordPolicyVersion("ws", "old", attrs(LevelContract, "old", "USD", "KRW"), dated(1, "2026-01-01", ConstructionDirect)); err != nil {
		t.Errorf("an identical repeat after the date: %v", err)
	}
}

func TestAccountingVersionsHaveNoSpreadOrFee(t *testing.T) {
	r, _ := open(t)
	accounting := PolicyAttributes{Level: LevelContract, Key: "con-1", Purpose: "accounting", Source: "USD", Target: "KRW"}
	for _, c := range [][3]string{{"0.01", "0", "invalid"}, {"0", "0.1", "invalid"}, {"0", "0", "ok"}} {
		v := dated(1, "2026-01-01", ConstructionDirect)
		v.Spread, v.Fee = c[0], c[1]
		var err error
		asOfSetup(r, func() { _, err = r.RecordPolicyVersion("ws", "acc", accounting, v) })
		if kind(err) != c[2] {
			t.Errorf("spread %s fee %s: %v", c[0], c[1], err)
		}
	}
}

func TestTheCurrencyQuantaTable(t *testing.T) {
	r, _ := open(t)
	fresh, _ := NewRegistry(testProfile(t), testLimits(), func() time.Time { return setup })
	if got := fresh.Quanta(); !reflect.DeepEqual(got, []string{"EUR:0.01", "JPY:1", "KRW:1", "USD:0.01"}) {
		t.Fatalf("seed: %v", got)
	}
	many := map[string]string{}
	for index := 0; index < 51; index++ {
		many[string(rune('A'+index/26))+string(rune('A'+index%26))+"X"] = "1"
	}
	for name, table := range map[string]map[string]string{"empty": {}, "fifty-one": many, "code": {"KR": "1"}, "quantum": {"KRW": "0.5"}, "ten": {"KRW": "10"}} {
		if err := r.SetQuanta(table); kind(err) != "invalid" {
			t.Errorf("%s: %v", name, err)
		}
	}
	v := dated(1, "2026-01-01", ConstructionDirect)
	asOfSetup(r, func() {
		if _, err := r.RecordPolicyVersion("ws", "gbp", attrs(LevelContract, "con-1", "USD", "SEK"), v); kind(err) != "rejected" {
			t.Errorf("a target outside the table: %v", err)
		}
		v.Quantum = "0.01"
		if _, err := r.RecordPolicyVersion("ws", "krw", attrs(LevelContract, "con-1", "USD", "KRW"), v); kind(err) != "rejected" {
			t.Errorf("another quantum: %v", err)
		}
	})
	policyVersion(t, r, "usd", attrs(LevelContract, "con-1", "USD", "KRW"), dated(1, "2026-01-01", ConstructionDirect))
	policyVersion(t, r, "jpy", attrs(LevelContract, "con-1", "JPY", "USD"), dated(1, "2026-01-01", ConstructionDirect))
	feed(t, r, key("USD", "KRW", "2026-11-10"), 1, 1, "1350")
	feed(t, r, key("JPY", "USD", "2026-11-10"), 1, 100, "0.68")
	krw := prepare(t, r, "krw", need("n", "USD", "KRW", "2026-11-10"))
	usd := prepare(t, r, "usd", need("n", "JPY", "USD", "2026-11-10"))
	if krw.Held != 0 || usd.Held != 0 {
		t.Fatalf("held: %s; %s", entryOf(krw), entryOf(usd))
	}
	table := map[string]string{"KRW": "1", "JPY": "1", "USD": "1", "EUR": "1", "GBP": "1", "CHF": "1"}
	if err := r.SetQuanta(table); err != nil {
		t.Fatal(err)
	}
	if state(t, r, "krw") != SnapshotReleased || state(t, r, "usd") != SnapshotReleased {
		t.Fatal("an identical table marked a snapshot")
	}
	table["KRW"] = "0.01"
	if err := r.SetQuanta(table); err != nil {
		t.Fatal(err)
	}
	if state(t, r, "krw") != SnapshotRecheckPending || state(t, r, "usd") != SnapshotReleased {
		t.Fatalf("marks: krw %s usd %s", state(t, r, "krw"), state(t, r, "usd"))
	}
	if got := reason(t, r, "again", need("n", "USD", "KRW", "2026-11-10")); got != "held:quantum_mismatch" {
		t.Fatalf("an approved version under another quantum: %s", got)
	}
	if view, _ := r.Policy("ws", "usd"); view.Versions[0].State != VersionApproved || view.Versions[0].Quantum != "1" {
		t.Fatalf("the version changed: %+v", view.Versions[0])
	}
	check, err := r.Recheck("ws", "krw")
	if err != nil || len(check.Changed) != 1 || check.Changed[0] != "n" {
		t.Fatalf("recheck: %v %+v", err, check)
	}
}

func TestTheVersionDigest(t *testing.T) {
	a := attrs(LevelContract, "con-1", "USD", "KRW")
	v := dated(1, "2026-01-01", ConstructionDirect)
	sum := sha256.New()
	for _, text := range []string{"fx_policy_version_v1", "ws", "p", "contract", "con-1", "billing", "USD", "KRW", "1", "2026-01-01", "author", "dated", "0", "", "", "bank", "deal", "direct", "", "hold", "0", "", "", "0", "0", "0", "2", "half_even", "0.0001", "1", "half_even", Order, ""} {
		var size [8]byte
		binary.BigEndian.PutUint64(size[:], uint64(len(text)))
		sum.Write(size[:])
		sum.Write([]byte(text))
	}
	base := versionDigest("ws", "p", a, v)
	if base != hex.EncodeToString(sum.Sum(nil)) {
		t.Fatalf("the digest is not the print of its fields")
	}
	seen := map[string]string{base: "base"}
	note := func(name, digest string) {
		if earlier, ok := seen[digest]; ok {
			t.Errorf("%s gives the digest of %s", name, earlier)
		}
		seen[digest] = name
	}
	note("workspace", versionDigest("ws2", "p", a, v))
	note("policy", versionDigest("ws", "p2", a, v))
	attrValue := reflect.ValueOf(&a).Elem()
	for index := 0; index < attrValue.NumField(); index++ {
		changed := a
		reflect.ValueOf(&changed).Elem().Field(index).SetString(attrValue.Field(index).String() + "x")
		note(attrValue.Type().Field(index).Name, versionDigest("ws", "p", changed, v))
	}
	value := reflect.ValueOf(&v).Elem()
	for index := 0; index < value.NumField(); index++ {
		changed := v
		field := reflect.ValueOf(&changed).Elem().Field(index)
		if field.Kind() == reflect.Int {
			field.SetInt(field.Int() + 7)
		} else {
			field.SetString(field.String() + "x")
		}
		note(value.Type().Field(index).Name, versionDigest("ws", "p", a, changed))
	}
	r, _ := open(t)
	recordVersion(t, r, "p", a, v)
	if view, _ := r.Policy("ws", "p"); view.Versions[0].Digest != base {
		t.Fatal("the stored version digest differs")
	}
}

func state(t testing.TB, r *Registry, id string) string {
	t.Helper()
	snap, err := r.Snapshot("ws", id)
	if err != nil {
		t.Fatalf("snapshot %s: %v", id, err)
	}
	return snap.State
}

package contracts

import (
	"encoding/json"
	"reflect"
	"testing"
)

var pinnedRecords = []string{
	`{"workspace":"w1","contract":"c1","record":{"sequence":1,"at":"2026-11-13T09:01:00Z","write":"w-start","kind":"batch","events":[{"id":"a","kind":"start","from":"2026-06-10","revision":1,"term_end":"2027-06-01"}],"policy":{"day_basis":"actual_days","suspended":"skip_suspended","remainder":"credit_on_approval","grace_days":0,"billing_cycle":"monthly"},"state":"none"}}`,
	`{"workspace":"w1","contract":"c1","record":{"sequence":2,"at":"2026-11-13T09:02:00Z","write":"w-policy","kind":"policy","policy":{"from":"2027-01-01","day_basis":"actual_days","suspended":"skip_suspended","remainder":"credit_on_approval","grace_days":30,"billing_cycle":"quarterly"},"today":"2026-12-03","state":"none"}}`,
	`{"workspace":"w1","contract":"c1","record":{"sequence":3,"at":"2026-11-13T09:03:00Z","write":"w-end","kind":"batch","events":[{"id":"e","kind":"end","from":"2027-02-01"}],"state":"pending_final"}}`,
	`{"workspace":"w1","contract":"c1","record":{"sequence":4,"at":"2026-11-13T09:04:00Z","write":"w-again","kind":"batch","withdrawals":["e"],"events":[{"id":"b","kind":"renew","from":"2027-03-01","term_end":"2027-05-01"}],"cancel":"contract_continues","state":"none"}}`,
	`{"workspace":"w1","contract":"c1","record":{"sequence":5,"at":"2026-11-13T09:05:00Z","write":"w-end-2","kind":"batch","events":[{"id":"f","kind":"end","from":"2027-04-01"}],"state":"pending_final"}}`,
	`{"workspace":"w1","contract":"c1","record":{"sequence":6,"at":"2026-11-13T09:06:00Z","write":"w-gap","kind":"evidence","evidence":{"kind":"missing","reason":"source_unavailable","owner":"owner-7","follow_up":"task-9"},"state":"pending_final"}}`,
	`{"workspace":"w1","contract":"c1","record":{"sequence":7,"at":"2026-11-13T09:07:00Z","write":"w-proof","kind":"evidence","evidence":{"kind":"secured","reference":"evidence-1","covered_until":"2027-04-01","resolves":["w-gap"]},"state":"pending_final"}}`,
	`{"workspace":"w1","contract":"c1","record":{"sequence":8,"at":"2026-11-13T09:08:00Z","write":"w-settle","kind":"settle","as_of":"2027-05-01","state":"settled"}}`,
	`{"workspace":"w1","contract":"c1","record":{"sequence":9,"at":"2026-11-13T09:09:00Z","write":"w-reopen","kind":"reopen","reopen":"late_credit","state":"pending_final"}}`,
	`{"workspace":"w1","contract":"c2","record":{"sequence":1,"at":"2026-11-13T09:10:00Z","write":"w-future","kind":"batch","events":[{"id":"a","kind":"start","from":"2027-01-01","revision":2}],"policy":{"day_basis":"actual_days","suspended":"skip_suspended","remainder":"credit_on_approval","grace_days":0,"billing_cycle":"monthly"},"state":"none"}}`,
	`{"workspace":"w1","contract":"c2","record":{"sequence":2,"at":"2026-11-13T09:11:00Z","write":"w-void","kind":"void","today":"2026-12-03","state":"pending_final"}}`,
}

func TestRecordsEncodeAsPinned(t *testing.T) {
	_, journal := sampleHistory(t)
	if len(journal.lines) != len(pinnedRecords) {
		t.Fatalf("%d records; pinned %d", len(journal.lines), len(pinnedRecords))
	}
	for index, line := range journal.lines {
		if string(line) != pinnedRecords[index] {
			t.Errorf("record %d encodes as\n%s\npinned\n%s", index+1, line, pinnedRecords[index])
		}
	}
	registry, err := restored(t, testLimits, journal.ops(t))
	if err != nil {
		t.Fatalf("the pinned records do not replay: %v", err)
	}
	if policies, _ := registry.Policies("w1", "c1", 2); len(policies) != 2 || policies[0].From != (Day{}) || policies[0].GraceDays != 0 || policies[1].GraceDays != 30 {
		t.Errorf("the pinned policies restore as %+v", policies)
	}
}

func TestNamesArePinned(t *testing.T) {
	for got, want := range map[string]string{
		string(Start): "start", string(Change): "change", string(Renew): "renew", string(Suspend): "suspend", string(Resume): "resume", string(End): "end",
		string(NotStarted): "not_started", string(Active): "active", string(Suspended): "suspended", string(Lapsed): "lapsed", string(Ended): "ended",
		string(NoSettlement): "none", string(PendingFinal): "pending_final", string(Settled): "settled",
		string(WriteBatch): "batch", string(WriteEvidence): "evidence", string(WriteSettle): "settle", string(WriteReopen): "reopen", string(WriteVoid): "void", string(WritePolicy): "policy",
		string(RecordedInError): "recorded_in_error", string(ContractContinues): "contract_continues",
		string(LateSource): "late_source", string(LateCredit): "late_credit", string(Correcting): "correction",
		string(Secured): "secured", string(Missing): "missing",
		string(SourceUnavailable): "source_unavailable", string(AccessWithdrawnEmergency): "access_withdrawn_emergency", string(ProviderRefused): "provider_refused",
		string(NotAttempted): "not_attempted", string(LateSourceReceived): "late_source_received",
		string(ActualDays): "actual_days", string(BillSuspended): "bill_suspended", string(SkipSuspended): "skip_suspended",
		string(CreditOnApproval): "credit_on_approval", string(NoRefund): "no_refund", string(Monthly): "monthly", string(Quarterly): "quarterly",
	} {
		if got != want {
			t.Errorf("%q is pinned as %q", got, want)
		}
	}
}

func TestOptionalMembersStayDistinct(t *testing.T) {
	for _, c := range []struct {
		name   string
		record Record
		text   string
	}{
		{"no policy", Record{Kind: WriteBatch}, `{"sequence":0,"at":"0001-01-01T00:00:00Z","write":"","kind":"batch","state":""}`},
		{"a zero policy", Record{Kind: WriteBatch, Policy: &Policy{}}, `{"sequence":0,"at":"0001-01-01T00:00:00Z","write":"","kind":"batch","policy":{"day_basis":"","suspended":"","remainder":"","grace_days":0,"billing_cycle":""},"state":""}`},
		{"an event on the zero day", Record{Kind: WriteBatch, Events: []Event{{ID: "a", Kind: Suspend}}}, `{"sequence":0,"at":"0001-01-01T00:00:00Z","write":"","kind":"batch","events":[{"id":"a","kind":"suspend","from":""}],"state":""}`},
	} {
		data, err := json.Marshal(c.record)
		if err != nil || string(data) != c.text {
			t.Errorf("%s encodes as %s %v", c.name, data, err)
		}
		var back Record
		if err := json.Unmarshal(data, &back); err != nil || !reflect.DeepEqual(back, c.record) {
			t.Errorf("%s decodes as %+v %v", c.name, back, err)
		}
	}
	var stated Policy
	if err := json.Unmarshal([]byte(`{"day_basis":"actual_days","suspended":"skip_suspended","remainder":"no_refund","billing_cycle":"monthly"}`), &stated); err != nil || stated.GraceDays != 0 || stated.From != (Day{}) {
		t.Errorf("a stored policy without grace days decodes as %+v %v; the settings default never applies to a stored policy", stated, err)
	}
	if err := json.Unmarshal([]byte(`{"grace_days":0}`), &stated); err != nil || stated.GraceDays != 0 {
		t.Errorf("a stored grace of 0 decodes as %d %v", stated.GraceDays, err)
	}
}

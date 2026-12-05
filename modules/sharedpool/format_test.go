package sharedpool

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
)

var pinnedOps = []string{
	`{"kind":"open","at":"2026-11-13T09:00:00Z","workspace":"ws1","actor":"opener","spec":{"workspace":"ws1","pool":"shared-1","version":1,"currency":"KRW","period_start":"2026-10-01T00:00:00Z","period_end":"2026-11-01T00:00:00Z","amount":"100","quantum":"1","denominator":"weights","residual_bearer":"msp","inputs":{"count_key":"count-1","revision":"rev-1"}}}`,
	`{"kind":"approve_version","at":"2026-11-13T09:00:00Z","workspace":"ws1","actor":"approver","pool":"shared-1","number":1}`,
	`{"kind":"open","at":"2026-11-13T09:00:00Z","workspace":"ws1","actor":"opener","spec":{"workspace":"ws1","pool":"shared-1","version":2,"currency":"KRW","period_start":"2026-10-01T00:00:00Z","period_end":"2026-11-01T00:00:00Z","amount":"200","quantum":"1","denominator":"weights","residual_bearer":"msp"}}`,
	`{"kind":"approve_version","at":"2026-11-13T09:00:00Z","workspace":"ws1","actor":"approver","pool":"shared-1","number":2}`,
	`{"kind":"start","at":"2026-11-13T09:07:00Z","workspace":"ws1","actor":"starter","pool":"shared-1","number":1,"run_spec":{"id":"c1","purpose":"chargeback","chunks":1}}`,
	`{"kind":"stage","at":"2026-11-13T09:07:00Z","workspace":"ws1","actor":"starter","pool":"shared-1","number":1,"run":"c1","position":1,"weights":[{"target":"a","bearer":"organization","weight":"1"},{"target":"b","bearer":"organization","weight":"1"},{"target":"m","bearer":"msp","weight":"1"}]}`,
	`{"kind":"seal","at":"2026-11-13T09:07:00Z","workspace":"ws1","actor":"starter","pool":"shared-1","number":1,"run":"c1","state":"sealed","digest":"47209ff2c95a634491f91198e9afd052c2767714eec79b7710b60295afe34ad4"}`,
	`{"kind":"review","at":"2026-11-13T09:07:00Z","workspace":"ws1","actor":"reviewer","pool":"shared-1","number":1,"run":"c1","digest":"47209ff2c95a634491f91198e9afd052c2767714eec79b7710b60295afe34ad4"}`,
	`{"kind":"publish","at":"2026-11-13T09:07:00Z","workspace":"ws1","actor":"reviewer","pool":"shared-1","number":1,"run":"c1","approval":{"approver":"reviewer","digest":"47209ff2c95a634491f91198e9afd052c2767714eec79b7710b60295afe34ad4"}}`,
	`{"kind":"start","at":"2026-11-13T09:14:00Z","workspace":"ws1","actor":"starter","pool":"shared-1","number":2,"run_spec":{"id":"zero","purpose":"showback","chunks":1}}`,
	`{"kind":"stage","at":"2026-11-13T09:14:00Z","workspace":"ws1","actor":"starter","pool":"shared-1","number":2,"run":"zero","position":1,"weights":[{"target":"a","bearer":"organization","weight":"0"}]}`,
	`{"kind":"seal","at":"2026-11-13T09:14:00Z","workspace":"ws1","actor":"starter","pool":"shared-1","number":2,"run":"zero","state":"held"}`,
	`{"kind":"settle_proposal","at":"2026-11-13T09:14:00Z","workspace":"ws1","actor":"proposer","pool":"shared-1","number":2,"run":"zero","settlement":{"bearer":"unattributed","reference":"decision-1","deviation":true}}`,
	`{"kind":"settle_approval","at":"2026-11-13T09:14:00Z","workspace":"ws1","actor":"checker","pool":"shared-1","number":2,"run":"zero","state":"sealed","digest":"a55d4c29d27d1fc178f196c25d6a45d4e3f2c53d63e5c91c29b47d80c2514c83"}`,
	`{"kind":"withdraw","at":"2026-11-13T09:14:00Z","workspace":"ws1","actor":"operator-1","pool":"shared-1","number":2,"run":"zero","reason":"entered_in_error"}`,
	`{"kind":"open","at":"2026-11-13T09:21:00Z","workspace":"ws1","actor":"opener","spec":{"workspace":"ws1","pool":"shared-1","version":3,"currency":"KRW","period_start":"2026-10-01T00:00:00Z","period_end":"2026-11-01T00:00:00Z","amount":"300","quantum":"1","steps":[{"kind":"direct","amount":"200","denominator":"weights","residual_bearer":"msp"},{"kind":"common","amount":"100","residual_bearer":"msp","key":"residual"}]}}`,
	`{"kind":"start","at":"2026-11-13T09:21:00Z","workspace":"ws1","actor":"starter","pool":"shared-1","number":3,"run_spec":{"id":"sim","purpose":"simulation","steps":[{"kind":"direct","chunks":1},{"kind":"common","chunks":0}]}}`,
	`{"kind":"stage","at":"2026-11-13T09:21:00Z","workspace":"ws1","actor":"stager","pool":"shared-1","number":3,"run":"sim","step":"direct","position":1,"weights":[{"target":"a","bearer":"organization","weight":"3"},{"target":"z","bearer":"organization","weight":"1"}]}`,
	`{"kind":"seal","at":"2026-11-13T09:21:00Z","workspace":"ws1","actor":"starter","pool":"shared-1","number":3,"run":"sim","state":"sealed","digest":"a29a96b8556e1f12450770debe7eb44ebdf827533329a1b1572df2326a258a34"}`,
	`{"kind":"use","at":"2026-11-13T09:28:00Z","workspace":"ws1","actor":"operator-1","pool":"shared-1","number":1,"run":"c1","consumer":{"kind":"charge_basis","id":"candidate-1"},"targets":["a","b"],"period_start":"2026-10-01T00:00:00Z","period_end":"2026-11-01T00:00:00Z","sequence":19}`,
	`{"kind":"release_proposal","at":"2026-11-13T09:28:00Z","workspace":"ws1","actor":"proposer-1","consumer":{"kind":"charge_basis","id":"candidate-1"},"stranded":{"consumer_missing":true,"claims_clear":true}}`,
	`{"kind":"release_cancel","at":"2026-11-13T09:28:00Z","workspace":"ws1","actor":"proposer-1","consumer":{"kind":"charge_basis","id":"candidate-1"}}`,
	`{"kind":"release_proposal","at":"2026-11-13T09:28:00Z","workspace":"ws1","actor":"proposer-2","consumer":{"kind":"charge_basis","id":"candidate-1"},"stranded":{"consumer_missing":true,"claims_clear":true}}`,
	`{"kind":"release_approval","at":"2026-11-13T09:28:00Z","workspace":"ws1","actor":"approver-2","consumer":{"kind":"charge_basis","id":"candidate-1"},"stranded":{"consumer_missing":true,"claims_clear":true}}`,
	`{"kind":"use","at":"2026-11-13T09:35:00Z","workspace":"ws1","actor":"operator-1","pool":"shared-1","number":1,"run":"c1","consumer":{"kind":"pool_balance","id":"reconcile-1"},"targets":[":residual","a","b","m"],"period_start":"2026-10-01T00:00:00Z","period_end":"2026-11-01T00:00:00Z","sequence":19}`,
	`{"kind":"release","at":"2026-11-13T09:35:00Z","workspace":"ws1","actor":"server","consumer":{"kind":"pool_balance","id":"reconcile-1"}}`,
	`{"kind":"start","at":"2026-11-13T09:42:00Z","workspace":"ws1","actor":"starter","pool":"shared-1","number":2,"run_spec":{"id":"c2","purpose":"chargeback","chunks":1}}`,
	`{"kind":"stage","at":"2026-11-13T09:42:00Z","workspace":"ws1","actor":"starter","pool":"shared-1","number":2,"run":"c2","position":1,"weights":[{"target":"a","bearer":"organization","weight":"3"},{"target":"b","bearer":"organization","weight":"1"}]}`,
	`{"kind":"seal","at":"2026-11-13T09:42:00Z","workspace":"ws1","actor":"starter","pool":"shared-1","number":2,"run":"c2","state":"sealed","digest":"eb9388e94cebfaacc5e358cab6fdbd4d18ec0bf00f439d34d0b054bb980c67bf"}`,
	`{"kind":"review","at":"2026-11-13T09:42:00Z","workspace":"ws1","actor":"reviewer","pool":"shared-1","number":2,"run":"c2","digest":"eb9388e94cebfaacc5e358cab6fdbd4d18ec0bf00f439d34d0b054bb980c67bf"}`,
	`{"kind":"publish","at":"2026-11-13T09:42:00Z","workspace":"ws1","actor":"reviewer","pool":"shared-1","number":2,"run":"c2","approval":{"approver":"reviewer","digest":"eb9388e94cebfaacc5e358cab6fdbd4d18ec0bf00f439d34d0b054bb980c67bf","supersedes":{"version":1,"run":"c1"}}}`,
	`{"kind":"use","at":"2026-11-13T09:42:00Z","workspace":"ws1","actor":"operator-1","pool":"shared-1","number":2,"run":"c2","consumer":{"kind":"cost_of_sale","id":"sale-1"},"targets":["a"],"period_start":"2026-10-01T00:00:00Z","period_end":"2026-11-01T00:00:00Z","sequence":25}`,
}

func TestTheJournalFormatIsPinned(t *testing.T) {
	_, recorder := everyKind(t)
	if len(recorder.ops) != len(pinnedOps) {
		t.Fatalf("%d ops, %d pinned", len(recorder.ops), len(pinnedOps))
	}
	for index, op := range recorder.ops {
		body, err := json.Marshal(op)
		if err != nil || string(body) != pinnedOps[index] {
			t.Errorf("op %d:\n got %s\nwant %s", index+1, body, pinnedOps[index])
		}
		back, err := DecodeOp([]byte(pinnedOps[index]))
		if err != nil || !sameOp(back, op) {
			t.Errorf("op %d does not decode to itself: %v", index+1, err)
		}
	}
}

func TestTheConsumerAndUseMembersArePinned(t *testing.T) {
	body, err := json.Marshal(Op{Kind: OpUse, Consumer: &Consumer{Kind: CostOfSale, ID: "c-1"}, Stranded: &Stranded{ConsumerMissing: true}})
	if err != nil || string(body) != `{"kind":"use","at":"0001-01-01T00:00:00Z","workspace":"","actor":"","consumer":{"kind":"cost_of_sale","id":"c-1"},"stranded":{"consumer_missing":true,"claims_clear":false}}` {
		t.Fatalf("%s %v", body, err)
	}
	var names []string
	for _, field := range reflect.VisibleFields(reflect.TypeOf(Use{})) {
		names = append(names, field.Name+":"+field.Type.String())
	}
	if got := strings.Join(names, " "); got != "Pool:string Version:int Start:time.Time End:time.Time Target:string Consumer:shareuse.Consumer Sequence:uint64 Actor:string Taken:time.Time" {
		t.Fatal(got)
	}
	h, recorder := everyKind(t)
	uses, _, err := h.r.UseOf("ws1", sale)
	last := recorder.ops[len(recorder.ops)-1]
	if err != nil || len(uses) != 1 || last.Kind != OpUse || uses[0].Sequence != last.Sequence || !uses[0].Taken.Equal(last.At) || uses[0].Actor != last.Actor || *last.Consumer != uses[0].Consumer ||
		uses[0].Pool != last.Pool || uses[0].Version != last.Number || !uses[0].Start.Equal(last.PeriodStart) || !uses[0].End.Equal(last.PeriodEnd) || uses[0].Target != last.Targets[0] {
		t.Fatalf("the use op does not carry the use: %+v %+v", uses, last)
	}
}

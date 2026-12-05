package pricingpolicy

import (
	"encoding/json"
	"strings"
	"testing"
)

var pinnedOps = []string{
	`{"kind":"propose","at":"2026-11-20T09:00:00Z","workspace":"ws","actor":"maker","id":"legacy","reason":"Synthetic policy","spec":{"Mode":"synthetic","Scope":{"Workspace":"ws","Customer":"customer","Entity":"entity","Contract":"contract-legacy","BillingProfile":"billing"},"From":"2026-12-01T00:00:00Z","To":"2027-12-01T00:00:00Z","Policy":{"ID":"legacy","Version":"1","Currency":"USD","CostBasis":"billed","Quantum":"0.01","Mode":"half_even","Path":"resale","Eligible":["csp_usage"],"Rules":[{"ID":"base","Level":"default","Key":"","Type":"pass_through","Rate":"","Margin":"","Price":{"Amount":"","Per":0},"Included":"","Tiers":null,"Amount":"","Discounts":null,"Minimum":"","Maximum":""}]},"Profile":{"ID":"numeric","Revision":"1","InputIntegerDigits":12,"InputScale":4,"ResultIntegerDigits":14,"ResultScale":4,"IntermediateDigits":60},"Limits":{"Rules":10,"Tiers":10,"Discounts":10,"Lines":100,"Intermediate":60}},"target":{"ContractRevision":1,"BillingRevision":1,"Currency":"USD","Path":"resale","Fingerprint":"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"},"digest":"c477f5e7e1139fdc8edee6b97200dfb078f6110ef5d99ad3e5d1f7fb4c5412e0"}`,
	`{"kind":"approve","at":"2026-11-20T09:07:00Z","workspace":"ws","actor":"checker","id":"legacy","reason":"Independent review","digest":"c477f5e7e1139fdc8edee6b97200dfb078f6110ef5d99ad3e5d1f7fb4c5412e0"}`,
	`{"kind":"draft","at":"2026-11-20T09:14:00Z","workspace":"ws","actor":"maker","id":"tmpl","reason":"Synthetic version","draft":{"Kind":"template","Family":"t-tmpl","Supersedes":null,"Template":null,"Spec":{"Mode":"synthetic","Scope":{"Workspace":"ws","Customer":"","Entity":"","Contract":"","BillingProfile":""},"From":"2026-12-01T00:00:00Z","To":"2027-12-01T00:00:00Z","Policy":{"ID":"price","Version":"fbdbdb57d38e7f82","Currency":"USD","CostBasis":"billed","Quantum":"0.01","Mode":"half_even","Path":"resale","Eligible":["csp_usage"],"Rules":[{"ID":"shared","Level":"default","Key":"","Type":"markup","Rate":"0.2","Margin":"","Price":{"Amount":"","Per":0},"Included":"","Tiers":null,"Amount":"","Discounts":null,"Minimum":"","Maximum":""},{"ID":"group-a","Level":"group","Key":"a","Type":"pass_through","Rate":"","Margin":"","Price":{"Amount":"","Per":0},"Included":"","Tiers":null,"Amount":"","Discounts":null,"Minimum":"","Maximum":""}]},"Profile":{"ID":"numeric","Revision":"1","InputIntegerDigits":12,"InputScale":4,"ResultIntegerDigits":14,"ResultScale":4,"IntermediateDigits":60},"Limits":{"Rules":10,"Tiers":10,"Discounts":10,"Lines":100,"Intermediate":60}},"Binding":null,"Guards":{"Types":["pass_through","markup","flat"],"Discounts":1,"Quanta":{"KRW":"1","USD":"0.01"}}},"digest":"6863f15c5f4feebc7cf1d415dbdb81c7672f0ccf8aec1879a5b99e2460051b23"}`,
	`{"kind":"approve","at":"2026-11-20T09:14:00Z","workspace":"ws","actor":"checker","id":"tmpl","reason":"Independent review","digest":"6863f15c5f4feebc7cf1d415dbdb81c7672f0ccf8aec1879a5b99e2460051b23"}`,
	`{"kind":"draft","at":"2026-11-20T09:21:00Z","workspace":"ws","actor":"maker","id":"v1","reason":"Synthetic version","draft":{"Kind":"policy","Family":"family","Supersedes":null,"Template":{"ID":"tmpl","Number":1,"Digest":"6863f15c5f4feebc7cf1d415dbdb81c7672f0ccf8aec1879a5b99e2460051b23"},"Spec":{"Mode":"synthetic","Scope":{"Workspace":"ws","Customer":"customer","Entity":"entity","Contract":"contract","BillingProfile":"billing"},"From":"2026-12-01T00:00:00Z","To":"2027-12-01T00:00:00Z","Policy":{"ID":"price","Version":"1b6ab8bc9e6670eb","Currency":"USD","CostBasis":"billed","Quantum":"0.01","Mode":"half_even","Path":"resale","Eligible":["csp_usage"],"Rules":[{"ID":"group-a2","Level":"group","Key":"a","Type":"flat","Rate":"","Margin":"","Price":{"Amount":"","Per":0},"Included":"","Tiers":null,"Amount":"10","Discounts":null,"Minimum":"","Maximum":""}]},"Profile":{"ID":"numeric","Revision":"1","InputIntegerDigits":12,"InputScale":4,"ResultIntegerDigits":14,"ResultScale":4,"IntermediateDigits":60},"Limits":{"Rules":10,"Tiers":10,"Discounts":10,"Lines":100,"Intermediate":60}},"Binding":null,"Guards":{"Types":["pass_through","markup","flat"],"Discounts":1,"Quanta":{"KRW":"1","USD":"0.01"}}},"target":{"ContractRevision":1,"BillingRevision":1,"Currency":"USD","Path":"resale","Fingerprint":"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"},"digest":"54e1c25126aa02cdbffa571bc56f3b7cff144f9d9331d301271594796fc8ea43"}`,
	`{"kind":"approve","at":"2026-11-20T09:21:00Z","workspace":"ws","actor":"checker","id":"v1","reason":"Independent review","digest":"54e1c25126aa02cdbffa571bc56f3b7cff144f9d9331d301271594796fc8ea43"}`,
	`{"kind":"draft","at":"2026-11-20T09:35:00Z","workspace":"ws","actor":"maker","id":"v2","reason":"Synthetic version","draft":{"Kind":"policy","Family":"family","Supersedes":{"ID":"v1","Digest":"54e1c25126aa02cdbffa571bc56f3b7cff144f9d9331d301271594796fc8ea43"},"Template":{"ID":"tmpl","Number":1,"Digest":"6863f15c5f4feebc7cf1d415dbdb81c7672f0ccf8aec1879a5b99e2460051b23"},"Spec":{"Mode":"synthetic","Scope":{"Workspace":"ws","Customer":"customer","Entity":"entity","Contract":"contract","BillingProfile":"billing"},"From":"2027-03-01T00:00:00Z","To":"2027-12-01T00:00:00Z","Policy":{"ID":"price","Version":"1b6ab8bc9e6670eb","Currency":"USD","CostBasis":"billed","Quantum":"0.01","Mode":"half_even","Path":"resale","Eligible":["csp_usage"],"Rules":[{"ID":"group-a2","Level":"group","Key":"a","Type":"flat","Rate":"","Margin":"","Price":{"Amount":"","Per":0},"Included":"","Tiers":null,"Amount":"10","Discounts":null,"Minimum":"","Maximum":""}]},"Profile":{"ID":"numeric","Revision":"1","InputIntegerDigits":12,"InputScale":4,"ResultIntegerDigits":14,"ResultScale":4,"IntermediateDigits":60},"Limits":{"Rules":10,"Tiers":10,"Discounts":10,"Lines":100,"Intermediate":60}},"Binding":null,"Guards":{"Types":["pass_through","markup","flat"],"Discounts":1,"Quanta":{"KRW":"1","USD":"0.01"}}},"target":{"ContractRevision":1,"BillingRevision":1,"Currency":"USD","Path":"resale","Fingerprint":"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"},"digest":"111abb4d01224136e5a6cccbd7e1d30c3335d7a22fba81c110b715bf2aa93cf0"}`,
	`{"kind":"approve","at":"2026-11-20T09:35:00Z","workspace":"ws","actor":"checker","id":"v2","reason":"Independent review","digest":"111abb4d01224136e5a6cccbd7e1d30c3335d7a22fba81c110b715bf2aa93cf0","predecessor":{"ID":"v1","Number":1,"Digest":"54e1c25126aa02cdbffa571bc56f3b7cff144f9d9331d301271594796fc8ea43"},"until":"2027-03-01T00:00:00Z","superseded_by":{"ID":"v2","Number":2,"Digest":"111abb4d01224136e5a6cccbd7e1d30c3335d7a22fba81c110b715bf2aa93cf0"}}`,
	`{"kind":"draft","at":"2026-11-20T09:42:00Z","workspace":"ws","actor":"maker","id":"b1","reason":"Synthetic version","draft":{"Kind":"binding","Family":"b-b1","Supersedes":null,"Template":null,"Spec":{"Mode":"synthetic","Scope":{"Workspace":"ws","Customer":"customer","Entity":"entity","Contract":"contract","BillingProfile":"billing"},"From":"2026-12-01T00:00:00Z","To":"2027-12-01T00:00:00Z","Policy":{"ID":"","Version":"","Currency":"","CostBasis":"","Quantum":"","Mode":"","Path":"","Eligible":null,"Rules":null},"Profile":{"ID":"","Revision":"","InputIntegerDigits":0,"InputScale":0,"ResultIntegerDigits":0,"ResultScale":0,"IntermediateDigits":0},"Limits":{"Rules":0,"Tiers":0,"Discounts":0,"Lines":0,"Intermediate":0}},"Binding":{"Provider":"azure","SourceVersion":"v1","MappingRevision":"m1","Accounts":["acct-1"],"Fields":{"cost":"Cost"},"Classes":{"usage":"csp_usage"},"Usage":"UsageKey"},"Guards":{"Types":null,"Discounts":0,"Quanta":null}},"digest":"0547a548b8e748977117cbae72c867856749c98cf75a08fe872db62dabcb3456"}`,
	`{"kind":"approve","at":"2026-11-20T09:42:00Z","workspace":"ws","actor":"checker","id":"b1","reason":"Independent review","digest":"0547a548b8e748977117cbae72c867856749c98cf75a08fe872db62dabcb3456"}`,
	`{"kind":"link","at":"2026-11-20T09:49:00Z","workspace":"ws","actor":"consumer","scope":{"Workspace":"ws","Customer":"customer","Entity":"entity","Contract":"contract","BillingProfile":"billing"},"run":{"ID":"run-1","Closed":true,"Effective":true,"Provider":"azure","Account":"acct-1","SourceVersion":"v1","MappingRevision":"m1","From":"2027-01-01T00:00:00Z","To":"2027-02-01T00:00:00Z"},"live":true,"binding":{"ID":"b1","Number":1,"Digest":"0547a548b8e748977117cbae72c867856749c98cf75a08fe872db62dabcb3456"}}`,
	`{"kind":"revoke","at":"2026-11-20T09:56:00Z","workspace":"ws","actor":"revoker","id":"v2","reason":"Stop","digest":"111abb4d01224136e5a6cccbd7e1d30c3335d7a22fba81c110b715bf2aa93cf0"}`,
	`{"kind":"revoke","at":"2026-11-20T10:03:00Z","workspace":"ws","actor":"revoker","id":"legacy","reason":"Stop","digest":"c477f5e7e1139fdc8edee6b97200dfb078f6110ef5d99ad3e5d1f7fb4c5412e0"}`,
}

var pinnedReads = []string{
	`{"Proposal":{"Schema":"synthetic_pricing_policy_v1","Algorithm":"rating_v1","ID":"legacy","Proposer":"maker","Rationale":"Synthetic policy","Spec":{"Mode":"synthetic","Scope":{"Workspace":"ws","Customer":"customer","Entity":"entity","Contract":"contract-legacy","BillingProfile":"billing"},"From":"2026-12-01T00:00:00Z","To":"2027-12-01T00:00:00Z","Policy":{"ID":"legacy","Version":"1","Currency":"USD","CostBasis":"billed","Quantum":"0.01","Mode":"half_even","Path":"resale","Eligible":["csp_usage"],"Rules":[{"ID":"base","Level":"default","Key":"","Type":"pass_through","Rate":"","Margin":"","Price":{"Amount":"","Per":0},"Included":"","Tiers":null,"Amount":"","Discounts":null,"Minimum":"","Maximum":""}]},"Profile":{"ID":"numeric","Revision":"1","InputIntegerDigits":12,"InputScale":4,"ResultIntegerDigits":14,"ResultScale":4,"IntermediateDigits":60},"Limits":{"Rules":10,"Tiers":10,"Discounts":10,"Lines":100,"Intermediate":60}},"Target":{"ContractRevision":1,"BillingRevision":1,"Currency":"USD","Path":"resale","Fingerprint":"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"}},"Digest":"c477f5e7e1139fdc8edee6b97200dfb078f6110ef5d99ad3e5d1f7fb4c5412e0","State":"revoked","ProposedAt":"2026-11-20T09:00:00Z","Approval":{"Actor":"checker","Rationale":"Independent review","At":"2026-11-20T09:07:00Z"},"Revocation":{"Actor":"revoker","Rationale":"Stop","At":"2026-11-20T10:03:00Z"}}`,
	`{"Proposal":{"Schema":"synthetic_pricing_policy_v1","Algorithm":"rating_v1","ID":"v1","Proposer":"maker","Rationale":"Synthetic version","Spec":{"Mode":"synthetic","Scope":{"Workspace":"ws","Customer":"customer","Entity":"entity","Contract":"contract","BillingProfile":"billing"},"From":"2026-12-01T00:00:00Z","To":"2027-12-01T00:00:00Z","Policy":{"ID":"price","Version":"1b6ab8bc9e6670eb","Currency":"USD","CostBasis":"billed","Quantum":"0.01","Mode":"half_even","Path":"resale","Eligible":["csp_usage"],"Rules":[{"ID":"group-a2","Level":"group","Key":"a","Type":"flat","Rate":"","Margin":"","Price":{"Amount":"","Per":0},"Included":"","Tiers":null,"Amount":"10","Discounts":null,"Minimum":"","Maximum":"","Source":"contract"},{"ID":"shared","Level":"default","Key":"","Type":"markup","Rate":"0.2","Margin":"","Price":{"Amount":"","Per":0},"Included":"","Tiers":null,"Amount":"","Discounts":null,"Minimum":"","Maximum":"","Source":"template"}]},"Profile":{"ID":"numeric","Revision":"1","InputIntegerDigits":12,"InputScale":4,"ResultIntegerDigits":14,"ResultScale":4,"IntermediateDigits":60},"Limits":{"Rules":10,"Tiers":10,"Discounts":10,"Lines":100,"Intermediate":60}},"Target":{"ContractRevision":1,"BillingRevision":1,"Currency":"USD","Path":"resale","Fingerprint":"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"},"Kind":"policy","Family":"family","Number":1,"Template":{"ID":"tmpl","Number":1,"Digest":"6863f15c5f4feebc7cf1d415dbdb81c7672f0ccf8aec1879a5b99e2460051b23"},"Guards":{"Types":["flat","markup","pass_through"],"Discounts":1,"Quanta":{"KRW":"1","USD":"0.01"}}},"Digest":"54e1c25126aa02cdbffa571bc56f3b7cff144f9d9331d301271594796fc8ea43","State":"superseded","ProposedAt":"2026-11-20T09:21:00Z","Approval":{"Actor":"checker","Rationale":"Independent review","At":"2026-11-20T09:21:00Z"},"Revocation":null,"Until":"2027-03-01T00:00:00Z","SupersededBy":{"ID":"v2","Number":2,"Digest":"111abb4d01224136e5a6cccbd7e1d30c3335d7a22fba81c110b715bf2aa93cf0"}}`,
	`{"Proposal":{"Schema":"synthetic_pricing_policy_v1","Algorithm":"rating_v1","ID":"b1","Proposer":"maker","Rationale":"Synthetic version","Spec":{"Mode":"synthetic","Scope":{"Workspace":"ws","Customer":"customer","Entity":"entity","Contract":"contract","BillingProfile":"billing"},"From":"2026-12-01T00:00:00Z","To":"2027-12-01T00:00:00Z","Policy":{"ID":"","Version":"","Currency":"","CostBasis":"","Quantum":"","Mode":"","Path":"","Eligible":null,"Rules":null},"Profile":{"ID":"","Revision":"","InputIntegerDigits":0,"InputScale":0,"ResultIntegerDigits":0,"ResultScale":0,"IntermediateDigits":0},"Limits":{"Rules":0,"Tiers":0,"Discounts":0,"Lines":0,"Intermediate":0}},"Target":{"ContractRevision":0,"BillingRevision":0,"Currency":"","Path":"","Fingerprint":""},"Kind":"binding","Family":"b-b1","Number":1,"Binding":{"Provider":"azure","SourceVersion":"v1","MappingRevision":"m1","Accounts":["acct-1"],"Fields":{"cost":"Cost"},"Classes":{"usage":"csp_usage"},"Usage":"UsageKey"}},"Digest":"0547a548b8e748977117cbae72c867856749c98cf75a08fe872db62dabcb3456","State":"approved","ProposedAt":"2026-11-20T09:42:00Z","Approval":{"Actor":"checker","Rationale":"Independent review","At":"2026-11-20T09:42:00Z"},"Revocation":null}`,
	`[{"Scope":{"Workspace":"ws","Customer":"customer","Entity":"entity","Contract":"contract","BillingProfile":"billing"},"Binding":{"ID":"b1","Number":1,"Digest":"0547a548b8e748977117cbae72c867856749c98cf75a08fe872db62dabcb3456"},"Run":"run-1","Account":"acct-1","From":"2027-01-01T00:00:00Z","To":"2027-02-01T00:00:00Z","Actor":"consumer","At":"2026-11-20T09:49:00Z"}]`,
}

func TestOpFormatPins(t *testing.T) {
	f, recorder := journaled(t)
	everyKind(t, f)
	if len(recorder.ops) != len(pinnedOps) {
		t.Fatalf("%d ops, %d pins", len(recorder.ops), len(pinnedOps))
	}
	for index, pin := range pinnedOps {
		decoded, err := DecodeOp([]byte(pin))
		if err != nil {
			t.Fatalf("decode %d: %v", index, err)
		}
		again, _ := json.Marshal(decoded)
		live, _ := json.Marshal(recorder.ops[index])
		if string(again) != pin || string(live) != pin {
			t.Fatalf("pin %d:\n%s\n%s", index, again, live)
		}
	}
	var reads []string
	for _, id := range []string{"legacy", "v1", "b1"} {
		record, _ := f.r.Record("ws", id)
		body, _ := json.Marshal(record)
		reads = append(reads, string(body))
	}
	links, _ := f.r.Links("ws")
	body, _ := json.Marshal(links)
	reads = append(reads, string(body))
	for index, pin := range pinnedReads {
		if reads[index] != pin {
			t.Fatalf("read pin %d:\n%s", index, reads[index])
		}
	}
	for _, member := range []string{`"Kind"`, `"Family"`, `"Number"`, `"Supersedes"`, `"Template"`, `"Binding"`, `"Guards"`, `"Until"`, `"SupersededBy"`} {
		if strings.Contains(pinnedReads[0], member) {
			t.Fatalf("a version one record encodes %s", member)
		}
		if member != `"Binding"` && member != `"Supersedes"` && !strings.Contains(pinnedReads[1], member) {
			t.Fatalf("a superseded version two record does not encode %s", member)
		}
	}
	if !strings.Contains(pinnedReads[2], `"Binding":{"Provider":"azure"`) {
		t.Fatal("the binding mapping is not encoded")
	}
	for _, member := range []string{`"predecessor"`, `"until"`, `"superseded_by"`, `"target"`, `"spec"`, `"draft"`, `"scope"`, `"run"`, `"binding"`, `"live"`} {
		if strings.Contains(pinnedOps[1], member) {
			t.Fatalf("a plain approval encodes %s", member)
		}
	}
}

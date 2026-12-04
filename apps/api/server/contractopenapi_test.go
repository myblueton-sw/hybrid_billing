package server

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"maps"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"
)

func contractDocument(t *testing.T, f world) map[string]any {
	t.Helper()
	var doc map[string]any
	if err := json.Unmarshal(f.mustOpenAPI(), &doc); err != nil {
		t.Fatal(err)
	}
	return doc
}

func schemaOf(t *testing.T, doc map[string]any, path string) map[string]any {
	t.Helper()
	get := doc["x-reads"].(map[string]any)[path].(map[string]any)["get"].(map[string]any)
	return get["responses"].(map[string]any)["200"].(map[string]any)["content"].(map[string]any)["application/json"].(map[string]any)["schema"].(map[string]any)
}

func documentedMembers(t *testing.T, name string, schema map[string]any, record any) {
	t.Helper()
	props := schema["properties"].(map[string]any)
	documented := []string{}
	for member := range props {
		documented = append(documented, member)
	}
	served := []string{}
	for _, member := range jsonMembers(record) {
		served = append(served, strings.TrimSuffix(member, " (omitzero)"))
	}
	slices.Sort(documented)
	slices.Sort(served)
	if !slices.Equal(documented, served) {
		t.Errorf("%s documents %v, serves %v", name, documented, served)
	}
}

func itemsOf(schema map[string]any, member string) map[string]any {
	return schema["properties"].(map[string]any)[member].(map[string]any)["items"].(map[string]any)
}

func TestTheContractReadsDocumentEveryServedMember(t *testing.T) {
	f := setup(t, SeedSample).ready()
	doc := contractDocument(t, f)
	detail, proposals, policy := schemaOf(t, doc, "/contracts/{id}"), schemaOf(t, doc, "/contracts/{id}/proposals"), schemaOf(t, doc, "/contracts/{id}/policy")
	props := detail["properties"].(map[string]any)
	for name, pair := range map[string]struct {
		schema map[string]any
		record any
	}{
		"detail": {detail, contractDetail{}}, "contract": {props["contract"].(map[string]any), contractRow{}}, "evidence": {itemsOf(detail, "evidence"), evidenceRow{}},
		"events": {itemsOf(detail, "events"), eventRow{}}, "segments": {itemsOf(detail, "segments"), segmentRow{}},
		"actions": {props["actions"].(map[string]any)["additionalProperties"].(map[string]any), actionRow{}}, "binding": {props["binding"].(map[string]any), contractBinding{}},
		"proposal": {itemsOf(detail, "proposals"), proposalRow{}}, "proposals page": {proposals, contractProposalsPage{}}, "policy page": {policy, contractPolicyPage{}},
		"policy version": {itemsOf(policy, "versions"), policyVersionRow{}}, "start": {itemsOf(detail, "proposals")["properties"].(map[string]any)["start"].(map[string]any), startRow{}},
		"change":      {itemsOf(detail, "proposals")["properties"].(map[string]any)["change"].(map[string]any), contractChangeRow{}},
		"policy row":  {itemsOf(detail, "proposals")["properties"].(map[string]any)["policy"].(map[string]any), contractPolicyRow{}},
		"settle":      {itemsOf(detail, "proposals")["properties"].(map[string]any)["settle"].(map[string]any), contractSettleRow{}},
		"eligibility": {itemsOf(itemsOf(detail, "proposals")["properties"].(map[string]any)["terms"].(map[string]any), "components"), eligibilityRow{}},
		"records":     {itemsOf(detail, "records"), recordRow{}}, "terms": {itemsOf(detail, "terms"), termsRow{}}, "components": {itemsOf(itemsOf(detail, "terms"), "components"), componentRow{}},
	} {
		documentedMembers(t, name, pair.schema, pair.record)
	}
	impact := []string{}
	for key := range props["impact"].(map[string]any)["properties"].(map[string]any) {
		impact = append(impact, key)
	}
	served := slices.Sorted(maps.Keys(contractImpact))
	slices.Sort(impact)
	if !slices.Equal(impact, served) {
		t.Errorf("impact documents %v, serves %v", impact, served)
	}
	kinds := itemsOf(detail, "records")["properties"].(map[string]any)["kind"].(map[string]any)["enum"].([]any)
	if !slices.Contains(kinds, any("void")) || !slices.Contains(kinds, any("policy")) {
		t.Errorf("record kinds %v", kinds)
	}
	get := doc["x-reads"].(map[string]any)["/contracts/{id}"].(map[string]any)["get"].(map[string]any)
	if len(get["parameters"].([]any)) != 3 || !strings.Contains(get["x-period"].(string), "366") || !strings.Contains(get["x-period"].(string), "422") {
		t.Errorf("detail parameters %v", get)
	}
	evidence := itemsOf(detail, "evidence")["properties"].(map[string]any)
	for member, value := range map[string]string{"reference_standing": referenceNotHeld, "coverage": coverageNotChecked, "owner_standing": ownerLost, "follow_up_standing": followUpUnverified} {
		if !slices.Contains(evidence[member].(map[string]any)["enum"].([]any), any(value)) {
			t.Errorf("%s lacks %s", member, value)
		}
	}
	blocked := itemsOf(detail, "events")["properties"].(map[string]any)["withdraw_blocked"].(map[string]any)["enum"].([]any)
	action := props["actions"].(map[string]any)["additionalProperties"].(map[string]any)["properties"].(map[string]any)
	cycle := props["contract"].(map[string]any)["properties"].(map[string]any)["cycle"].(map[string]any)["x-meaning"].(string)
	if !slices.Contains(blocked, any(withdrawUseVoid)) || !slices.Contains(action["hint"].(map[string]any)["enum"].([]any), any(endOrExtend)) ||
		!slices.Contains(action["blocked"].(map[string]any)["enum"].([]any), any(settlePending)) || !slices.Contains(action["blocked"].(map[string]any)["enum"].([]any), any(proposalLimited)) ||
		!strings.Contains(cycle, "in force on the read day") {
		t.Errorf("hints %v %v %s", blocked, action, cycle)
	}
	for path, fields := range map[string][]any{"/contracts/{id}/proposals": {"limit", "after"}, "/contracts/{id}/policy": {"limit", "after", "at"}} {
		get := doc["x-reads"].(map[string]any)[path].(map[string]any)["get"].(map[string]any)
		responses := get["responses"].(map[string]any)
		if responses["409"] == nil || !reflect.DeepEqual(responses["422"].(map[string]any)["x-fields"], fields) || responses["422"].(map[string]any)["x-fields-unknown"] == nil ||
			!strings.Contains(get["x-cursor"].(string), "limit 1 to 100") {
			t.Errorf("%s paging %v", path, get)
		}
	}
	paths := doc["paths"].(map[string]any)
	for command := range contractProposalCommands() {
		post := paths["/commands/"+command].(map[string]any)["post"].(map[string]any)
		if post["x-proposal"] == nil {
			t.Errorf("%s has no x-proposal", command)
		}
	}
	settle := paths["/commands/contract.settle"].(map[string]any)["post"].(map[string]any)["x-proposal"].(map[string]any)
	for _, word := range []string{"proposal", "contract_sequence", "pending_final"} {
		if !strings.Contains(settle["x-outcome"].(string), word) {
			t.Errorf("settle outcome lacks %s", word)
		}
	}
	if !strings.Contains(settle["x-hints"].(string), settlePending) || !strings.Contains(settle["x-hints"].(string), proposalLimited) || !strings.Contains(settle["x-hints"].(string), "grace_until") {
		t.Errorf("settle hints %v", settle["x-hints"])
	}
}

func orderedJSON(members []any, values map[string]string, numeric map[string]bool) string {
	parts := []string{}
	for _, member := range members {
		name := strings.TrimSuffix(member.(string), " (omitzero)")
		value, _ := json.Marshal(values[name])
		if numeric[name] {
			value = []byte(values[name])
		}
		parts = append(parts, strconv.Quote(name)+":"+string(value))
	}
	return "{" + strings.Join(parts, ",") + "}"
}

func TestThePublishedDigestDefinitionReproducesALiveDigest(t *testing.T) {
	f := setup(t, SeedSample).ready()
	root := f.as(AdminLogin)
	proposed := ok(t, "propose", f.proposeContractPolicy(root, "sample-contract-01", nil))
	digests := contractDocument(t, f)["x-contract-digests"].(map[string]any)
	if !strings.Contains(digests["rule"].(string), "echo the digest") {
		t.Errorf("rule %v", digests["rule"])
	}
	records := digests["records"].(map[string]any)
	values := map[string]string{}
	for name, value := range proposed {
		if text, isText := value.(string); isText {
			values[name] = text
		}
	}
	numeric := map[string]bool{"grace_days": true, "sequence": true}
	values["contract"], values["workspace"], values["sequence"] = "sample-contract-01", SampleWorkspace, "1"
	policy := orderedJSON(digests["x-nested"].(map[string]any)["policy"].([]any), values, numeric)
	record := strings.Replace(orderedJSON(records[proposalPolicy].(map[string]any)["members"].([]any), values, numeric), `"policy":""`, `"policy":`+policy, 1)
	sum := sha256.Sum256([]byte(`{"kind":"policy","policy":` + record + `}`))
	if hex.EncodeToString(sum[:]) != proposed["digest"] {
		t.Errorf("the published definition does not reproduce the digest: %s", record)
	}
	for kind := range records {
		if !slices.Contains(contractProposalKinds, kind) || len(records) != len(contractProposalKinds) {
			t.Errorf("digest kinds %v", records)
		}
	}
}

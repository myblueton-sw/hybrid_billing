package focus

import (
	"slices"
	"testing"
)

var examples15 = map[string]string{
	"AllocatedMethodDetails":              `{"Elements":[{"AllocatedRatio":0},{"AllocatedRatio":1,"UsageQuantity":2,"UsageUnit":"Hours"}]}`,
	"CommitmentProgramEligibilityDetails": `{"CommitmentPrograms":[{"ProgramType":"Plan","x_Mode":true}]}`,
	"ContractApplied":                     `{"Elements":[{"ContractId":"C","ContractCommitmentId":"A","ContractCommitmentAppliedCost":0},{"ContractId":"C","ContractCommitmentId":"B","ContractCommitmentAppliedQuantity":1,"ContractCommitmentAppliedUnit":"Hours"}]}`,
	"RequesterDetails":                    `[{"key":"Principal","value":{"Type":"Service","x_Active":false}}]`,
	"ContractCommitmentApplicability":     `{"IsComplexScope":true,"Applicability":{"Cost":0.999999999999999999,"Usage":1}}`,
	"SkuPriceEligibility":                 `{"InclusionOperator":"Or","Inclusions":[{"Dimension":"RegionId","Operator":"Exists","Values":["*"]}]}`,
}

func TestNested15(t *testing.T) {
	flags, headers := model15(t, true)
	layout, err := LayoutFor15(Digest15, flags, headers)
	if err != nil {
		t.Fatal(err)
	}
	bad := map[string][]string{
		"AllocatedMethodDetails":              {`{"Elements":[{"AllocatedRatio":1.000000000000000001}]}`, `{"Elements":[{"AllocatedRatio":-0.000000000000000001}]}`, `{"Elements":[{"AllocatedRatio":0,"UsageQuantity":0}]}`},
		"CommitmentProgramEligibilityDetails": {`{"CommitmentPrograms":[]}`, `{"CommitmentPrograms":[{"ProgramType":"Plan","x_bad":0}]}`},
		"ContractApplied":                     {`{"Elements":[{"ContractId":"C","ContractCommitmentId":"A","ContractCommitmentAppliedCost":1,"ContractCommitmentAppliedQuantity":2}]}`, `{"Elements":[{"ContractId":"C","ContractCommitmentId":"A","ContractCommitmentAppliedCost":null}]}`},
		"RequesterDetails":                    {`[]`, `[{"key":"Principal","value":{}}]`, `[{"key":"Credential","value":{"x_Custom":null}}]`, `[{"key":"Principal","value":{"Type":false}}]`},
		"ContractCommitmentApplicability":     {`{"IsGlobalScope":true,"IsComplexScope":true}`, `{"IsGlobalScope":true,"Applicability":{"Usage":1.000000000000000001}}`, `{"IsGlobalScope":true,"Exclusions":[]}`, `{"IsGlobalScope":false}`},
		"SkuPriceEligibility":                 {`{"IsGlobalScope":true,"Applicability":{}}`, `{"InclusionOperator":"Or","Inclusions":[{"Dimension":"RegionId","Operator":"Exists","Values":["US"]}]}`, `{"InclusionOperator":"And","Inclusions":[{"Dimension":"a","Operator":"NotIn","Values":["*"]}]}`, `{"IsGlobalScope":true,"InclusionOperator":"And"}`},
	}
	checked := 0
	for _, cols := range layout.fields {
		for _, c := range cols {
			good, ok := examples15[c.ID]
			if !ok {
				continue
			}
			if !c.valid(good) {
				t.Fatal(c.ID)
			}
			for i, v := range bad[c.ID] {
				if c.valid(v) {
					t.Fatal(c.ID, i)
				}
			}
			checked++
		}
	}
	if checked != 6 {
		t.Fatal(checked)
	}
}

func TestConditions15(t *testing.T) {
	flags, headers := model15(t, true)
	c, err := catalogue()
	if err != nil {
		t.Fatal(err)
	}
	for _, key := range c.Conditions {
		flags[key] = false
		var remaining []Header15
		for i, d := range c.Datasets {
			if d.Requires == key {
				continue
			}
			h := headers[i]
			h.Columns = nil
			for _, col := range d.Columns {
				if !slices.Contains(col.When, key) {
					h.Columns = append(h.Columns, col.ID)
				}
			}
			remaining = append(remaining, h)
		}
		if _, err := LayoutFor15(Digest15, flags, remaining); err != nil {
			t.Fatal(key, err)
		}
		delete(flags, key)
		if _, err := LayoutFor15(Digest15, flags, remaining); err == nil {
			t.Fatal("missing condition", key)
		}
		flags[key] = true
		if _, err := LayoutFor15(Digest15, flags, remaining); (err == nil) != (key == "AvailabilityZones") {
			t.Fatal(key)
		}
	}
}

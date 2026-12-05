package commitment

import (
	"fmt"
	"math/rand"
	"testing"
)

func TestApprovedInputsNeverOverlapAndReadAsAScan(t *testing.T) {
	random := rand.New(rand.NewSource(211))
	months := monthsOf("2026-01", "2027-12")
	for round := 0; round < 60; round++ {
		r, ports, _, _ := inputsReady(t)
		numbers := map[string]int{}
		for step := 0; step < 12; step++ {
			kind := inputKinds[random.Intn(len(inputKinds))]
			a, b := random.Intn(len(months)), random.Intn(len(months))
			if a > b {
				a, b = b, a
			}
			var in Input
			switch kind {
			case InputAttribution:
				in = attributionInput(numbers[kind]+1, months[a], months[b])
			case InputAllocation:
				in = allocationInput(numbers[kind]+1, months[a], months[b])
			default:
				in = saleInput(numbers[kind]+1, months[a], months[b])
			}
			view, err := r.ProposeInput("ws", in, ports)
			if err != nil {
				t.Fatalf("round %d step %d: %v", round, step, err)
			}
			numbers[kind]++
			if random.Intn(4) == 0 {
				if _, err := r.WithdrawInput("ws", kind, "aws", "payer-1", view.Number, "alice"); err != nil {
					t.Fatal(err)
				}
				continue
			}
			if _, err := approveInput(r, ports, view, "bob"); err != nil && refusal(err) != ReasonInputOverlap {
				t.Fatalf("approve: %v", err)
			} else if err != nil {
				if _, err := r.WithdrawInput("ws", kind, "aws", "payer-1", view.Number, "alice"); err != nil {
					t.Fatal(err)
				}
			}
		}
		for _, month := range months {
			got, err := r.Inputs("ws", "aws", "payer-1", month)
			if err != nil {
				t.Fatal(err)
			}
			scanned := ""
			missing := ""
			for _, kind := range inputKinds {
				versions, _ := r.InputVersions("ws", kind, "aws", "payer-1")
				count := 0
				for _, v := range versions {
					if v.Status == InputApproved && v.From <= month && month <= v.To {
						count++
						scanned += fmt.Sprintf("%s/%d/%s;", kind, v.Number, v.Digest)
					}
				}
				if count > 1 {
					t.Fatalf("round %d: %s overlaps in %s", round, kind, month)
				}
				if count == 0 {
					missing += kind + ";"
				}
			}
			read := ""
			for _, v := range got.Inputs {
				read += fmt.Sprintf("%s/%d/%s;", v.Kind, v.Number, v.Digest)
			}
			readMissing := ""
			for _, kind := range got.Missing {
				readMissing += kind + ";"
			}
			if read != scanned || readMissing != missing {
				t.Fatalf("round %d %s: read %s missing %s, scan %s missing %s", round, month, read, readMissing, scanned, missing)
			}
		}
	}
}

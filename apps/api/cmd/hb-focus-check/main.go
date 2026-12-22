package main

import (
	"fmt"
	"os"

	"github.com/myblueton-sw/hybrid_billing/packages/contracts/focus"
)

func main() {
	if len(os.Args) != 2 {
		fmt.Fprintln(os.Stderr, "usage: hb-focus-check DIR")
		os.Exit(2)
	}
	counts, err := focus.CheckBatch15(os.Args[1])
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	fmt.Println("FOCUS 1.5 snapshot checks passed (SkuPrice preview). No posting.")
	for _, name := range []string{"CostAndUsage", "InvoiceDetail", "BillingPeriod", "ContractCommitment", "SkuPrice", "Statements"} {
		fmt.Println(name, counts[name])
	}
}

package server

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"testing"
)

func TestPricingJournalEncodingsArePinned(t *testing.T) {
	_, _, entries := pricingHistoryEntries(t)
	pins := []string{
		"60fdf6d4eb96c892b54de84a5d31b7bcfb565caf5be667c7a13d2088096daeb2",
		"afea55d81834e8f6e957809f93b0354816a94be23e5631bef0cf309c413c7cef",
		"0b6fb60039515baddbca699d4dc37f09465bda7faf4b6376a1c4a83b7be352e0",
		"be182e5dd6a8f9e3767e47f7a4b1bf446e9ae73f3a46e67ae94e919ecf665fea",
		"25188c4ab04ba4dd6665c1d3530c45f3a0245f1fd1a7a606ac53a9ae92627872",
		"d82a0f08b1b00a989b3435a3d891a8811ec622a191ba59565d8f8d6282451f95",
		"8667972492c10375d5996eae92ea37998a8cfc11250d961bf0f3f3ab33bd61b9",
		"72e9619fbf9968c01dbf99423fd9bf238096545e59692a8b1ad6e5250f503c56",
		"0caa2fb31a5c9dc203ca6e4fe83afc3dca50e9c67ae7e2af3bcebede8846bd00",
		"60752e840fefda652be18e7f3b0011f8973ed0bf7a70f39df18ca450c689117b",
		"f95b5e0bfe6613912c8dbcd706738a0fcd352a4e6016c1bb8d2a9f6e1c0cdd07",
	}
	if len(entries) != len(pins) {
		t.Fatalf("%d records", len(entries))
	}
	exact := map[int]string{
		0:  `{"workspaces":1,"records":1000,"versions":100,"rating_types":"basis_fee,flat,formula,graduated,markup,pass_through,target_margin,unit_price,volume","discounts_per_rule":1,"journal_mib":256,"journal_reserve_mib":16}`,
		2:  `{"actor":"sample-admin-3","reason":"sample reason","op":{"kind":"approve","at":"2026-11-16T09:00:00Z","workspace":"sample-workspace","actor":"sample-admin-3","id":"tmpl-a","reason":"sample reason","digest":"07f1710abf38d09be9c4cb572e4dfe985768e3e5960047f0637aa6f6b48163bf"}}`,
		6:  `{"actor":"sample-admin-3","reason":"sample reason","op":{"kind":"approve","at":"2026-11-16T09:00:00Z","workspace":"sample-workspace","actor":"sample-admin-3","id":"composed-b","reason":"sample reason","digest":"bcfc4f13e0acf285aee015986abee3d525f9ce0a3eb4f862efcb7697f079268b","predecessor":{"ID":"composed-a","Number":1,"Digest":"5c9b8094151c645ce80729c405499529a2853646ffbdecb79d75bc0731c73464"},"until":"2027-01-01T00:00:00Z","superseded_by":{"ID":"composed-b","Number":2,"Digest":"bcfc4f13e0acf285aee015986abee3d525f9ce0a3eb4f862efcb7697f079268b"}}}`,
		10: `{"actor":"sample-admin-3","reason":"sample reason","op":{"kind":"revoke","at":"2026-11-16T09:00:00Z","workspace":"sample-workspace","actor":"sample-admin-3","id":"tmpl-a","reason":"sample reason","digest":"07f1710abf38d09be9c4cb572e4dfe985768e3e5960047f0637aa6f6b48163bf"}}`,
	}
	for index, entry := range entries {
		sum := sha256.Sum256(entry.Body)
		if got := hex.EncodeToString(sum[:]); got != pins[index] {
			t.Errorf("record %d (%s) changed: %s\n%s", index, entry.Kind, got, entry.Body)
		}
		if want, ok := exact[index]; ok && string(entry.Body) != want {
			t.Errorf("record %d: %s", index, entry.Body)
		}
		if index == 0 {
			continue
		}
		op, err := decodePricingCommand(entry)
		if err != nil {
			t.Fatal(index, err)
		}
		again, err := encodeFormulaRecord(pricingEntry{Actor: op.Actor, Reason: op.Reason, Op: op})
		if err != nil || !bytes.Equal(again, entry.Body) {
			t.Errorf("record %d does not re-encode byte for byte: %s", index, again)
		}
	}
}

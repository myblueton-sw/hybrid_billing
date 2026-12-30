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
		"bb19f5c58e3a0a5efe092333eaca976fb1bf96ef8a3b1a8d9132f3dbb9149fd8",
		"f0f780365036b845516b572a6aa4b9fd001a2ab755f1742dcf1568223fee9ac0",
		"5e01c8d07beafd2ebd1b6c88d31bcf04acdfd87c4a814b04ac183e0f0f8d9770",
		"78964d1242c00007d515c9c690491af2c19bb3fafe97202c5d23fb9b7afc0f2f",
		"3cd4469c39e41b724d5f6b62c1612c076af769099ff8e72c547a48ade8581685",
		"dd9af872105b29cbba1b4c4974fd9a39190905633446f7a07671989e9eaacf91",
		"d3c1fc55e8aae07d4bcab9a025f6caf01dce6a9fa0ecd4f69d7cc4112f318942",
		"72e9619fbf9968c01dbf99423fd9bf238096545e59692a8b1ad6e5250f503c56",
		"0caa2fb31a5c9dc203ca6e4fe83afc3dca50e9c67ae7e2af3bcebede8846bd00",
		"60752e840fefda652be18e7f3b0011f8973ed0bf7a70f39df18ca450c689117b",
		"603d5121312720afe75f1b51049ee2c729ada617f13a9265b4facb81bd4aa10d",
	}
	if len(entries) != len(pins) {
		t.Fatalf("%d records", len(entries))
	}
	exact := map[int]string{
		0:  `{"workspaces":1,"records":1000,"versions":100,"rating_types":"basis_fee,flat,monthly_fee,formula,graduated,markup,pass_through,target_margin,unit_price,volume","discounts_per_rule":1,"journal_mib":256,"journal_reserve_mib":16}`,
		2:  `{"actor":"sample-admin-3","reason":"sample reason","op":{"kind":"approve","at":"2026-11-16T09:00:00Z","workspace":"sample-workspace","actor":"sample-admin-3","id":"tmpl-a","reason":"sample reason","digest":"f28ad1589b399690e9459693d83dc137a1b57ba6fe2fd0a366c93d9498c8ac2f"}}`,
		6:  `{"actor":"sample-admin-3","reason":"sample reason","op":{"kind":"approve","at":"2026-11-16T09:00:00Z","workspace":"sample-workspace","actor":"sample-admin-3","id":"composed-b","reason":"sample reason","digest":"85deab913fff2ac8df96a9dfa13f7db07fd56530b54347753ccb2befb20e3476","predecessor":{"ID":"composed-a","Number":1,"Digest":"3be86084b447ff56b0e93787936ccc9c6dceffa850413a54cbbf93ab0a62173b"},"until":"2027-01-01T00:00:00Z","superseded_by":{"ID":"composed-b","Number":2,"Digest":"85deab913fff2ac8df96a9dfa13f7db07fd56530b54347753ccb2befb20e3476"}}}`,
		10: `{"actor":"sample-admin-3","reason":"sample reason","op":{"kind":"revoke","at":"2026-11-16T09:00:00Z","workspace":"sample-workspace","actor":"sample-admin-3","id":"tmpl-a","reason":"sample reason","digest":"f28ad1589b399690e9459693d83dc137a1b57ba6fe2fd0a366c93d9498c8ac2f"}}`,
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

func TestPricingReplayBeforeMonthlyFee(t *testing.T) {
	f := setupWith(t, func(c *Config) {
		c.Access.RatingTypes = "basis_fee,flat,formula,graduated,markup,pass_through,target_margin,unit_price,volume"
	})
	defer f.s.Close()
	_, maker, checker, _, _ := startPolicyHTTPWorld(t, f)
	h := buildPricingHistory(t, f, maker, checker)
	f.s.Close()
	entries := pricingEntries(t, f.s.cfg.Data)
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
		t.Fatalf("legacy records %d", len(entries))
	}
	for i, entry := range entries {
		sum := sha256.Sum256(entry.Body)
		if hex.EncodeToString(sum[:]) != pins[i] {
			t.Fatalf("legacy pricing record %d changed", i)
		}
	}
	upgraded := f.restart(func(c *Config) { c.Access.RatingTypes = DefaultAccessSettings().RatingTypes })
	for id, want := range h.digests {
		got, err := upgraded.s.chargeProducer.pricingPolicies.Record(SampleWorkspace, id)
		if err != nil || got.Digest != want {
			t.Fatalf("legacy price %s changed on replay: %v", id, err)
		}
	}
	upgraded.s.Close()
	after := pricingEntries(t, f.s.cfg.Data)
	if len(after) != len(entries)+1 || after[len(entries)].Kind != recordPricingSettings {
		t.Fatal("expected only a settings record")
	}
	for i, entry := range entries {
		if after[i].Kind != entry.Kind || !bytes.Equal(after[i].Body, entry.Body) {
			t.Fatalf("legacy record %d rewritten", i)
		}
	}
}

package onboarding

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"testing"
)

func TestTheEmbeddedRulesAreTheFileOnDiskWithTheirPinnedDigest(t *testing.T) {
	disk, err := os.ReadFile("csp-rules.json")
	if err != nil {
		t.Fatal(err)
	}
	embedded := Rules()
	if string(disk) != string(embedded) {
		t.Fatal("the embedded rules differ from the file")
	}
	sum := sha256.Sum256(embedded)
	if hex.EncodeToString(sum[:]) != RulesDigest {
		t.Fatalf("digest %x", sum)
	}
	var head struct {
		Schema int `json:"schema"`
	}
	if err := json.Unmarshal(embedded, &head); err != nil || head.Schema != RulesSchema {
		t.Fatalf("schema %d, %v", head.Schema, err)
	}
	embedded[0] = 'x'
	if Rules()[0] == 'x' {
		t.Fatal("a caller changed the embedded rules")
	}
}

func TestTheEmbeddedGuidesAreTheFileOnDisk(t *testing.T) {
	disk, err := os.ReadFile("csp-guides.json")
	if err != nil {
		t.Fatal(err)
	}
	embedded := Guides()
	if string(disk) != string(embedded) {
		t.Fatal("the embedded guides differ from the file")
	}
	embedded[0] = 'x'
	if Guides()[0] == 'x' {
		t.Fatal("a caller changed the embedded guides")
	}
}

package focus

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"strings"
	"testing"
)

func TestTheEmbeddedContractIsTheFileOnDiskWithItsPinnedDigest(t *testing.T) {
	disk, err := os.ReadFile("1.2.json")
	if err != nil {
		t.Fatal(err)
	}
	embedded := Contract12()
	if string(disk) != string(embedded) {
		t.Fatal("the embedded contract differs from the file")
	}
	sum := sha256.Sum256(embedded)
	if hex.EncodeToString(sum[:]) != Digest12 {
		t.Fatalf("digest %x", sum)
	}
	if !strings.Contains(string(embedded), SpecCommit12) {
		t.Fatal("the pinned specification commit is not named by the contract")
	}
	embedded[0] = 'x'
	if Contract12()[0] == 'x' {
		t.Fatal("a caller changed the embedded bytes")
	}
}

func TestTheNoticeCarriesTheUpstreamLicence(t *testing.T) {
	data, err := os.ReadFile("NOTICE.md")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"CC-BY-4.0", "https://creativecommons.org/licenses/by/4.0/legalcode", SpecCommit12, "ac9a491f188f665ac4dff6e9e24e79e5ae8fb7a7",
		"Joint Development Foundation Projects, LLC, FinOps Open Cost and Usage Specification (FOCUS) Series and its contributors"} {
		if !strings.Contains(string(data), want) {
			t.Errorf("the notice lacks %q", want)
		}
	}
}

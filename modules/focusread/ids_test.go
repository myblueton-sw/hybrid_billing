package focusread

import (
	"net/http"
	"strings"
	"testing"
	"time"
)

func TestCheckIDRefusesBroadMarkersAndBadShapes(t *testing.T) {
	for _, id := range []string{"ws-demo", "conn-aws-01", "abc"} {
		if err := CheckID("workspace", id); err != nil {
			t.Fatalf("%s: %v", id, err)
		}
	}
	for _, id := range []string{"ab", "-ab", "Ws-demo", "ws_demo", "ws-root", "my-admin", "owner-1", "superuser", "x-fullaccess", strings.Repeat("a", 64), "a/b", "a..b"} {
		if err := CheckID("workspace", id); err == nil {
			t.Fatalf("%s accepted", id)
		}
	}
}

func TestSafeNameIsWindowsSafe(t *testing.T) {
	for _, name := range []string{"demo-export-00001.csv.gz", "a.csv.gz", "COM10.csv.gz"} {
		if !SafeName(name) {
			t.Fatalf("%s refused", name)
		}
	}
	for _, name := range []string{"CON", "con.csv.gz", "NUL.txt", "com1.csv.gz", "LPT9.csv.gz", "a:b.csv.gz", "a\\b", "a/b", "trailing.", ".hidden", "..", "a b.csv.gz", "a*b", "a?b", "a|b", "a<b", strings.Repeat("a", 201)} {
		if SafeName(name) {
			t.Fatalf("%s accepted", name)
		}
	}
	if dir := documentDir(testExport, testPeriod); !SafeName(dir) || strings.ContainsAny(dir, `:\/`) {
		t.Fatalf("document directory %q is not portable", dir)
	}
}

func TestReferencesAndMasking(t *testing.T) {
	ref := CredentialRef("ws-demo", "conn-aws-01")
	if !strings.HasPrefix(ref, "cred-") || len(ref) != 21 || ref == CredentialRef("ws-demo", "conn-aws-02") {
		t.Fatalf("reference %q", ref)
	}
	if got := MaskDisplay(testAccount); got != "********3333" {
		t.Fatalf("mask %q", got)
	}
	if got := MaskDisplay("abc"); got != "***" {
		t.Fatalf("mask %q", got)
	}
	a, b := LogID([]byte("key-one-key-one-key-one-key-one!"), testAccount), LogID([]byte("key-two-key-two-key-two-key-two!"), testAccount)
	if a == b || !strings.HasPrefix(a, "acct:") || len(a) != 17 || strings.Contains(a, "3333") {
		t.Fatalf("log ids %q %q", a, b)
	}
	if exportAccount("arn:aws:bcm-data-exports:us-east-1:"+testAccount+":export/x") != testAccount || exportAccount("arn:aws:x") != "" {
		t.Fatal("export account parse")
	}
}

func TestLocationChecks(t *testing.T) {
	good := Connection{RoleARN: "arn:aws:iam::" + testAccount + ":role/hb-focus-reader", Bucket: testBucket, Region: "us-east-1", Prefix: "focus/exports", Export: testExport}
	if err := checkLocation(good, true); err != nil {
		t.Fatal(err)
	}
	bad := []Connection{
		{RoleARN: "arn:aws:iam::1234:role/x"},
		{Bucket: "my.dotted.bucket"},
		{Bucket: "ab"},
		{Region: "useast1"},
		{Prefix: "/abs"},
		{Prefix: "a/../b"},
		{Export: "a b"},
	}
	for i, c := range bad {
		if err := checkLocation(c, false); err == nil {
			t.Fatalf("case %d accepted", i)
		}
	}
	if err := checkLocation(Connection{Bucket: testBucket}, true); err == nil {
		t.Fatal("incomplete location accepted for reading")
	}
}

func TestSigV4MatchesPublishedExample(t *testing.T) {
	cred := Credentials{AccessKeyID: "AKIAIOSFODNN7EXAMPLE", SecretAccessKey: "wJalrXUtnFEMI/K7MDENG/bPxRfiCYEXAMPLEKEY"}
	at := time.Date(2013, 5, 24, 0, 0, 0, 0, time.UTC)
	req, err := http.NewRequest(http.MethodGet, "https://examplebucket.s3.amazonaws.com/test.txt", nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Range", "bytes=0-9")
	sign(req, emptyPayloadHash, cred, "us-east-1", "s3", at)
	if !strings.HasSuffix(req.Header.Get("Authorization"), "Signature=f0e8bdb87c964420e857bd35b5d6ed310bd44f0170aba48dd91039c6036bdb41") {
		t.Fatalf("authorization %q", req.Header.Get("Authorization"))
	}
	list, err := http.NewRequest(http.MethodGet, "https://examplebucket.s3.amazonaws.com/?max-keys=2&prefix=J", nil)
	if err != nil {
		t.Fatal(err)
	}
	sign(list, emptyPayloadHash, cred, "us-east-1", "s3", at)
	if !strings.HasSuffix(list.Header.Get("Authorization"), "Signature=34b48302e7b5fa45bde8084f4b7868a86f0a534bc59db6670ed5711ef69dc6f7") {
		t.Fatalf("authorization %q", list.Header.Get("Authorization"))
	}
}

func TestSigV4EscapesObjectKeys(t *testing.T) {
	if got := awsEscape("focus/demo/data/BILLING_PERIOD=2027-01/a b~.csv.gz", false); got != "focus/demo/data/BILLING_PERIOD%3D2027-01/a%20b~.csv.gz" {
		t.Fatalf("escape %q", got)
	}
	if got := awsEscape("a/b", true); got != "a%2Fb" {
		t.Fatalf("escape %q", got)
	}
}

func TestCredentialsNeverFormat(t *testing.T) {
	c := Credentials{AccessKeyID: "AKIDSYNTHETIC00001", SecretAccessKey: "synthetic-secret", SessionToken: "synthetic-token"}
	for _, s := range []string{c.String(), c.GoString(), c.LogValue().String()} {
		if strings.Contains(s, "synthetic") || strings.Contains(s, "AKID") {
			t.Fatalf("credentials formatted as %q", s)
		}
	}
}

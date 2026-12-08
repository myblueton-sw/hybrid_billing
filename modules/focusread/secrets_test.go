package focusread

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func privateDirs(t *testing.T) Dirs {
	t.Helper()
	base := t.TempDir()
	d := Dirs{Secrets: filepath.Join(base, "secrets"), Downloads: filepath.Join(base, "downloads"), Data: filepath.Join(base, "data")}
	for _, p := range []string{d.Secrets, d.Downloads} {
		if err := os.Mkdir(p, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	return d
}

func TestCheckDirsAcceptsPrivateOutsideDirectories(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("refused on Windows by design")
	}
	if err := CheckDirs(privateDirs(t)); err != nil {
		t.Fatal(err)
	}
}

func TestCheckDirsRefusals(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("refused on Windows by design")
	}
	cases := map[string]func(t *testing.T, d *Dirs){
		"missing secrets": func(t *testing.T, d *Dirs) { d.Secrets = filepath.Join(d.Secrets, "absent") },
		"empty downloads": func(t *testing.T, d *Dirs) { d.Downloads = "" },
		"group readable": func(t *testing.T, d *Dirs) {
			if err := os.Chmod(d.Downloads, 0o750); err != nil {
				t.Fatal(err)
			}
		},
		"inside git work tree": func(t *testing.T, d *Dirs) {
			repo := t.TempDir()
			if err := os.WriteFile(filepath.Join(repo, ".git"), []byte("gitdir: elsewhere\n"), 0o600); err != nil {
				t.Fatal(err)
			}
			d.Secrets = filepath.Join(repo, "nested", "secrets")
			if err := os.MkdirAll(d.Secrets, 0o700); err != nil {
				t.Fatal(err)
			}
		},
		"this repository": func(t *testing.T, d *Dirs) {
			wd, err := os.Getwd()
			if err != nil {
				t.Fatal(err)
			}
			d.Downloads = wd
		},
		"secrets inside data": func(t *testing.T, d *Dirs) {
			d.Data = filepath.Dir(d.Secrets)
		},
		"data inside downloads": func(t *testing.T, d *Dirs) {
			d.Data = filepath.Join(d.Downloads, ".hb-api")
		},
		"downloads inside secrets": func(t *testing.T, d *Dirs) {
			d.Downloads = filepath.Join(d.Secrets, "dl")
			if err := os.Mkdir(d.Downloads, 0o700); err != nil {
				t.Fatal(err)
			}
		},
		"downloads via symlink into data": func(t *testing.T, d *Dirs) {
			if err := os.Mkdir(d.Data, 0o700); err != nil {
				t.Fatal(err)
			}
			real := filepath.Join(d.Data, "dl")
			if err := os.Mkdir(real, 0o700); err != nil {
				t.Fatal(err)
			}
			d.Downloads = filepath.Join(t.TempDir(), "link")
			if err := os.Symlink(real, d.Downloads); err != nil {
				t.Fatal(err)
			}
		},
		"source inside repository": func(t *testing.T, d *Dirs) {
			wd, err := os.Getwd()
			if err != nil {
				t.Fatal(err)
			}
			d.Source = wd
		},
	}
	for name, mutate := range cases {
		d := privateDirs(t)
		mutate(t, &d)
		if err := CheckDirs(d); err == nil {
			t.Fatalf("%s accepted", name)
		} else if strings.Contains(err.Error(), d.Secrets) || (d.Downloads != "" && strings.Contains(err.Error(), d.Downloads)) {
			t.Fatalf("%s: refusal names a path: %v", name, err)
		}
	}
}

func TestInitGeneratesOnceAndIndexes(t *testing.T) {
	d := privateDirs(t)
	first, err := Init(InitRequest{Secrets: d.Secrets, Workspace: "ws-demo", Connection: "conn-aws-01"})
	if err != nil || !first.Created || len(first.ExternalID) != 64 || first.Reference != CredentialRef("ws-demo", "conn-aws-01") {
		t.Fatalf("%+v %v", first, err)
	}
	loc := Connection{RoleARN: "arn:aws:iam::" + testAccount + ":role/hb-focus-reader", Bucket: testBucket, Region: "us-east-1", Prefix: testPrefix, Export: testExport}
	second, err := Init(InitRequest{Secrets: d.Secrets, Workspace: "ws-demo", Connection: "conn-aws-01", Location: loc})
	if err != nil || second.Created || second.ExternalID != first.ExternalID {
		t.Fatalf("%+v %v", second, err)
	}
	conn, err := LoadConnection(d.Secrets, "ws-demo", "conn-aws-01")
	if err != nil || conn.Bucket != testBucket || conn.ExternalID != first.ExternalID {
		t.Fatalf("%+v %v", conn, err)
	}
	info, err := os.Stat(filepath.Join(d.Secrets, "ws-demo", "conn-aws-01.json"))
	if err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("connection file mode %v %v", info.Mode(), err)
	}
	index, err := os.ReadFile(filepath.Join(d.Secrets, indexName))
	sum := sha256.Sum256([]byte(first.ExternalID))
	if err != nil || strings.Contains(string(index), first.ExternalID) || !strings.Contains(string(index), hex.EncodeToString(sum[:])+" ws-demo/conn-aws-01") {
		t.Fatalf("index %q %v", index, err)
	}
	if _, err := LoadLogKey(d.Secrets); err != nil {
		t.Fatal(err)
	}
}

func TestInitRefusesIndexedExternalIDAndBadInput(t *testing.T) {
	d := privateDirs(t)
	fixed := bytes.Repeat([]byte{9}, 128)
	if _, err := Init(InitRequest{Secrets: d.Secrets, Workspace: "ws-demo", Connection: "conn-aws-01", Random: bytes.NewReader(fixed)}); err != nil {
		t.Fatal(err)
	}
	if _, err := Init(InitRequest{Secrets: d.Secrets, Workspace: "ws-other", Connection: "conn-aws-01", Random: bytes.NewReader(fixed)}); err == nil || !strings.Contains(err.Error(), "already indexed") {
		t.Fatalf("reused external ID accepted: %v", err)
	}
	if _, err := Init(InitRequest{Secrets: d.Secrets, Workspace: "ws-admin", Connection: "conn-aws-01"}); err == nil {
		t.Fatal("broad workspace accepted")
	}
	if _, err := Init(InitRequest{Secrets: d.Secrets, Workspace: "ws-demo", Connection: "conn-aws-02", Location: Connection{Bucket: "Bad"}}); err == nil {
		t.Fatal("bad bucket accepted")
	}
}

func TestLoadConnectionRefusesOpenPermissions(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("refused on Windows by design")
	}
	d := privateDirs(t)
	if _, err := Init(InitRequest{Secrets: d.Secrets, Workspace: "ws-demo", Connection: "conn-aws-01"}); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(d.Secrets, "ws-demo", "conn-aws-01.json")
	if err := os.Chmod(path, 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadConnection(d.Secrets, "ws-demo", "conn-aws-01"); err == nil || !strings.Contains(err.Error(), "other users") {
		t.Fatalf("%v", err)
	}
}

func TestInstallationKeyAge(t *testing.T) {
	d := privateDirs(t)
	dir := filepath.Join(d.Secrets, installationDir)
	if err := os.Mkdir(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	write := func(created string) {
		body := `{"access_key_id":"AKIDSYNTHETIC00001","secret_access_key":"synthetic-installation-secret","created":"` + created + `"}`
		if err := os.WriteFile(filepath.Join(dir, "aws.json"), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	now := time.Date(2027, 2, 1, 12, 0, 0, 0, time.UTC)
	write("2027-01-01")
	if c, age, err := LoadInstallationKey(d.Secrets, now); err != nil || age.Warn || c.AccessKeyID != "AKIDSYNTHETIC00001" {
		t.Fatalf("%+v %v", age, err)
	}
	write(now.AddDate(0, 0, -80).Format("2006-01-02"))
	if _, age, err := LoadInstallationKey(d.Secrets, now); err != nil || !age.Warn {
		t.Fatalf("%+v %v", age, err)
	}
	write(now.AddDate(0, 0, -91).Format("2006-01-02"))
	if _, _, err := LoadInstallationKey(d.Secrets, now); err == nil || strings.Contains(err.Error(), "synthetic-installation-secret") {
		t.Fatalf("%v", err)
	}
	write("2027-03-01")
	if _, _, err := LoadInstallationKey(d.Secrets, now); err == nil {
		t.Fatal("future key accepted")
	}
}

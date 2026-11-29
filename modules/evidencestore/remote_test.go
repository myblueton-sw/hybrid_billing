package evidencestore

import (
	"bytes"
	"encoding/json"
	"fmt"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/myblueton-sw/hybrid_billing/modules/evidence"
)

var remoteStart = time.Date(2026, 11, 30, 9, 0, 0, 0, time.UTC)

type clock struct {
	mu sync.Mutex
	at time.Time
}

func (c *clock) now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.at
}

func (c *clock) advance(by time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.at = c.at.Add(by)
}

type remoteRig struct {
	*rig
	clock    *clock
	verifier *Verifier
}

func newRemoteRig(t testing.TB) *remoteRig {
	t.Helper()
	base := newRig(t, MinBudgetMiB)
	at := &clock{at: remoteStart}
	verifier, err := NewVerifier(base.store, VerifierConfig{RecheckHours: DefaultRecheckHours, Clock: at.now})
	if err != nil {
		t.Fatal(err)
	}
	return &remoteRig{rig: base, clock: at, verifier: verifier}
}

func (r *remoteRig) synthetic(name string) *RemoteStore {
	r.t.Helper()
	remote, err := r.store.OpenRemote(RemoteConfig{Kind: Synthetic, Name: name, Mode: Testing})
	if err != nil {
		r.t.Fatal(err)
	}
	return remote
}

func (r *remoteRig) local(name string) (*RemoteStore, string) {
	r.t.Helper()
	root := filepath.Join(r.t.(*testing.T).TempDir(), "evidence-remote", name)
	if err := mkdirOwner(filepath.Dir(root)); err != nil {
		r.t.Fatal(err)
	}
	remote, err := r.store.OpenRemote(RemoteConfig{Kind: LocalFS, Name: name, Root: root, Mode: Testing})
	if err != nil {
		r.t.Fatal(err)
	}
	return remote, root
}

func (r *remoteRig) write(remote *RemoteStore, workspaceID, artifactID string, body []byte, lock time.Time) RemoteObject {
	r.t.Helper()
	made, err := remote.Write(workspaceID, artifactID, sum(body), int64(len(body)), lock, bytes.NewReader(body))
	if err != nil {
		r.t.Fatalf("write %s/%s: %v", workspaceID, artifactID, err)
	}
	return made
}

func (r *remoteRig) registerRemote(workspaceID, artifactID string, body []byte, verified Verification) {
	r.t.Helper()
	spec := evidence.ArtifactSpec{WorkspaceID: workspaceID, ID: artifactID, Kind: evidence.SourceOriginal, Version: "v1", Digest: sum(body), Size: int64(len(body)), Custody: verified.Custody()}
	if _, err := r.reg.Register(spec); err != nil {
		r.t.Fatalf("register %s/%s: %v", workspaceID, artifactID, err)
	}
}

func eachRemote(t *testing.T, run func(t *testing.T, r *remoteRig, remote *RemoteStore)) {
	t.Run("synthetic", func(t *testing.T) {
		r := newRemoteRig(t)
		run(t, r, r.synthetic("syn1"))
	})
	t.Run("local_fs", func(t *testing.T) {
		r := newRemoteRig(t)
		remote, _ := r.local("fs1")
		run(t, r, remote)
	})
}

func TestRemoteRoundTripIsCiphertext(t *testing.T) {
	eachRemote(t, func(t *testing.T, r *remoteRig, remote *RemoteStore) {
		body := []byte(`{"usage":"41.5","unit":"GiB-h"}`)
		lock := remoteStart.Add(400 * 24 * time.Hour)
		made := r.write(remote, "ws1", "a1", body, lock)
		if !validLocation(made.Location) || !made.LockUntil.Equal(lock) || made.KeyID != r.store.ring.current || made.Sealed != int64(len(body))+tagBytes {
			t.Fatalf("object %+v", made)
		}
		raw, err := remote.data.load("ws1", made.Location)
		if err != nil || bytes.Contains(raw, body) {
			t.Fatalf("stored record holds the plaintext or is missing: %v", err)
		}
		got, until, err := remote.Read("ws1", "a1", sum(body), made.Location)
		if err != nil || !bytes.Equal(got, body) || !until.Equal(lock) {
			t.Fatalf("read %q %v %v", got, until, err)
		}
		view := remote.Describe()
		if view.Enforced || view.Assurance != "declared, not enforced" || view.Mode != Testing {
			t.Fatalf("describe %+v", view)
		}
	})
}

func TestRemoteRefusedOutsideSeedOrTest(t *testing.T) {
	r := newRemoteRig(t)
	root := filepath.Join(t.TempDir(), "remote")
	for _, kind := range []RemoteKind{Synthetic, LocalFS} {
		for _, mode := range []Mode{"", Operational, "production", "TEST", "sample"} {
			config := RemoteConfig{Kind: kind, Name: "r1", Mode: mode}
			if kind == LocalFS {
				config.Root = root
			}
			remote, err := r.store.OpenRemote(config)
			if remote != nil {
				t.Fatalf("%s opened under mode %q", kind, mode)
			}
			want(t, err, ErrRejected)
		}
	}
	for _, mode := range []Mode{SampleSeed, Testing} {
		if _, err := r.store.OpenRemote(RemoteConfig{Kind: Synthetic, Name: "r-" + string(mode), Mode: mode}); err != nil {
			t.Fatalf("mode %s: %v", mode, err)
		}
	}
}

func TestRealRemoteNeverVerified(t *testing.T) {
	r := newRemoteRig(t)
	configs := []RemoteConfig{
		{Kind: "s3_object_lock", Name: "bucket", Root: "s3://evidence/lock", Mode: Testing},
		{Kind: "azure_immutable_blob", Name: "blob", Root: "https://acct.blob.core.windows.net/c", Mode: SampleSeed},
		{Kind: "customer_worm", Name: "worm", Root: "/mnt/worm", Mode: Testing},
		{Kind: "", Name: "blank", Mode: Testing},
		{Kind: "LOCAL_FS", Name: "upper", Root: t.TempDir(), Mode: Testing},
	}
	for _, config := range configs {
		remote, err := r.store.OpenRemote(config)
		if remote != nil {
			t.Fatalf("%q opened", config.Kind)
		}
		want(t, err, ErrRejected)
	}
	for _, root := range []string{"s3://evidence/lock", "https://example.invalid/x", "relative/dir", "", "/a/../b"} {
		_, err := r.store.OpenRemote(RemoteConfig{Kind: LocalFS, Name: "fs", Root: root, Mode: Testing})
		want(t, err, ErrInvalid)
	}
	body := []byte("remote body")
	location := "rl-" + strings.Repeat("ab", 16)
	_, err := r.verifier.Verify(nil, "ws1", "a1", sum(body), int64(len(body)), location, remoteStart)
	want(t, err, ErrInvalid)
	forged := &RemoteStore{config: RemoteConfig{Kind: "s3_object_lock", Name: "bucket", Mode: Testing}, store: r.store, data: &synthetic{records: map[string][]byte{}}}
	_, err = r.verifier.Verify(forged, "ws1", "a1", sum(body), int64(len(body)), location, remoteStart)
	want(t, err, ErrRejected)
	operational := &RemoteStore{config: RemoteConfig{Kind: Synthetic, Name: "op", Mode: Operational}, store: r.store, data: &synthetic{records: map[string][]byte{}}}
	_, err = r.verifier.Verify(operational, "ws1", "a1", sum(body), int64(len(body)), location, remoteStart)
	want(t, err, ErrRejected)
	if len(r.verifier.records) != 0 {
		t.Fatal("a refused store left a verification")
	}
}

func TestVerificationIsDeclaredNotEnforced(t *testing.T) {
	eachRemote(t, func(t *testing.T, r *remoteRig, remote *RemoteStore) {
		body := []byte("verified remote copy")
		lock := remoteStart.Add(3650 * 24 * time.Hour)
		target := remoteStart.Add(3000 * 24 * time.Hour)
		made := r.write(remote, "ws1", "a1", body, lock)
		verified, err := r.verifier.Verify(remote, "ws1", "a1", sum(body), int64(len(body)), made.Location, target)
		if err != nil {
			t.Fatal(err)
		}
		if verified.Enforced || verified.Assurance != Assurance || !verified.VerifiedUntil.Equal(lock) || !verified.Until.Equal(target) || !strings.HasPrefix(verified.Evidence, "rv-") || verified.Kind != remote.config.Kind {
			t.Fatalf("verification %+v", verified)
		}
		read, err := r.verifier.Lookup("ws1", verified.Evidence)
		if err != nil || read.Enforced || read.Assurance != "declared, not enforced" || read != verified {
			t.Fatalf("lookup %+v %v", read, err)
		}
		r.registerRemote("ws1", "a1", body, verified)
		view, err := r.reg.Artifact("ws1", "a1")
		if err != nil || len(view.Instances) != 1 || !view.Instances[0].Custody.VerifiedUntil.Equal(lock) || view.Instances[0].Custody.Evidence != verified.Evidence {
			t.Fatalf("registry %+v %v", view, err)
		}
	})
}

func TestVerifyRefusals(t *testing.T) {
	eachRemote(t, func(t *testing.T, r *remoteRig, remote *RemoteStore) {
		body := []byte("refusal body")
		lock := remoteStart.Add(100 * 24 * time.Hour)
		made := r.write(remote, "ws1", "a1", body, lock)
		cases := []struct {
			name     string
			ws, art  string
			digest   string
			size     int64
			location string
			until    time.Time
			expected error
		}{
			{"lock before T", "ws1", "a1", sum(body), int64(len(body)), made.Location, lock.Add(time.Nanosecond), ErrRejected},
			{"size mismatch", "ws1", "a1", sum(body), int64(len(body)) + 1, made.Location, lock, ErrRejected},
			{"wrong digest", "ws1", "a1", sum([]byte("x")), int64(len(body)), made.Location, lock, ErrNotFound},
			{"wrong artifact", "ws1", "a2", sum(body), int64(len(body)), made.Location, lock, ErrNotFound},
			{"other workspace", "ws2", "a1", sum(body), int64(len(body)), made.Location, lock, ErrNotFound},
			{"unknown location", "ws1", "a1", sum(body), int64(len(body)), "rl-" + strings.Repeat("0", 32), lock, ErrNotFound},
			{"no T", "ws1", "a1", sum(body), int64(len(body)), made.Location, time.Time{}, ErrInvalid},
			{"traversal location", "ws1", "a1", sum(body), int64(len(body)), "../" + made.Location, lock, ErrInvalid},
		}
		for _, c := range cases {
			t.Run(c.name, func(t *testing.T) {
				_, err := r.verifier.Verify(remote, c.ws, c.art, c.digest, c.size, c.location, c.until)
				want(t, err, c.expected)
			})
		}
		if len(r.verifier.records) != 0 {
			t.Fatal("a refused verification was recorded")
		}
		if _, err := r.verifier.Verify(remote, "ws1", "a1", sum(body), int64(len(body)), made.Location, lock); err != nil {
			t.Fatalf("lock equal to T: %v", err)
		}
	})
}

func TestVerificationNeverOutlivesLock(t *testing.T) {
	r := newRemoteRig(t)
	remote := r.synthetic("syn1")
	for index, days := range []int{1, 30, 365, 3650} {
		body := []byte(fmt.Sprintf("body %d", index))
		lock := remoteStart.Add(time.Duration(days)*24*time.Hour + 123*time.Millisecond)
		made := r.write(remote, "ws1", fmt.Sprintf("a%d", index), body, lock)
		verified, err := r.verifier.Verify(remote, "ws1", fmt.Sprintf("a%d", index), sum(body), int64(len(body)), made.Location, remoteStart)
		if err != nil || verified.VerifiedUntil.After(lock) || !verified.VerifiedUntil.Equal(lock) {
			t.Fatalf("days %d: %+v %v", days, verified, err)
		}
	}
}

func TestRemoteTamperRefused(t *testing.T) {
	r := newRemoteRig(t)
	remote := r.synthetic("syn1")
	body := []byte("tamper target")
	lock := remoteStart.Add(30 * 24 * time.Hour)
	edits := map[string]func(*record){
		"sealed byte":   func(m *record) { m.Sealed[0] ^= 1 },
		"truncated":     func(m *record) { m.Sealed = m.Sealed[:len(m.Sealed)-1] },
		"nonce":         func(m *record) { m.Nonce[0] ^= 1 },
		"lock extended": func(m *record) { m.LockUntil = stampUTC(lock.Add(time.Hour)) },
		"size":          func(m *record) { m.Size++ },
		"key id":        func(m *record) { m.KeyID = KeyResponsibility + ":0000000000000000" },
		"workspace":     func(m *record) { m.Workspace = "ws2" },
		"store":         func(m *record) { m.Store = "other" },
		"kind":          func(m *record) { m.Kind = LocalFS },
		"version":       func(m *record) { m.Version = 2 },
	}
	for name, edit := range edits {
		t.Run(name, func(t *testing.T) {
			made := r.write(remote, "ws1", "a-"+strings.ReplaceAll(name, " ", "-"), body, lock)
			memory := remote.data.(*synthetic)
			key := memory.key("ws1", made.Location)
			var held record
			if err := json.Unmarshal(memory.records[key], &held); err != nil {
				t.Fatal(err)
			}
			edit(&held)
			memory.records[key], _ = json.Marshal(held)
			_, _, err := remote.Read("ws1", "a-"+strings.ReplaceAll(name, " ", "-"), sum(body), made.Location)
			if name == "key id" {
				want(t, err, ErrKeyUnavailable)
				return
			}
			want(t, err, ErrCorrupted)
		})
	}
	made := r.write(remote, "ws1", "garbage", body, lock)
	memory := remote.data.(*synthetic)
	memory.records[memory.key("ws1", made.Location)] = []byte(`{"version":1,"extra":true}`)
	_, _, err := remote.Read("ws1", "garbage", sum(body), made.Location)
	want(t, err, ErrCorrupted)
}

func TestSwappedRemoteRecordRefused(t *testing.T) {
	r := newRemoteRig(t)
	remote := r.synthetic("syn1")
	lock := remoteStart.Add(24 * time.Hour)
	first := r.write(remote, "ws1", "a1", []byte("first body"), lock)
	second := r.write(remote, "ws1", "a1", []byte("first body"), lock)
	memory := remote.data.(*synthetic)
	one, two := memory.key("ws1", first.Location), memory.key("ws1", second.Location)
	var held record
	json.Unmarshal(memory.records[two], &held)
	held.Location = first.Location
	memory.records[one], _ = json.Marshal(held)
	_, _, err := remote.Read("ws1", "a1", sum([]byte("first body")), first.Location)
	want(t, err, ErrCorrupted)
}

func TestRemoteCrossWorkspaceIsolation(t *testing.T) {
	eachRemote(t, func(t *testing.T, r *remoteRig, remote *RemoteStore) {
		body := []byte("ws1 only")
		lock := remoteStart.Add(10 * 24 * time.Hour)
		made := r.write(remote, "ws1", "a1", body, lock)
		_, _, err := remote.Read("ws2", "a1", sum(body), made.Location)
		want(t, err, ErrNotFound)
		_, err = r.verifier.Verify(remote, "ws2", "a1", sum(body), int64(len(body)), made.Location, lock)
		want(t, err, ErrNotFound)
		verified, err := r.verifier.Verify(remote, "ws1", "a1", sum(body), int64(len(body)), made.Location, lock)
		if err != nil {
			t.Fatal(err)
		}
		_, err = r.verifier.Lookup("ws2", verified.Evidence)
		want(t, err, ErrNotFound)
		if _, err := r.reg.Register(evidence.ArtifactSpec{WorkspaceID: "ws2", ID: "b1", Kind: evidence.Result, Version: "v1", Digest: sum(body), Size: int64(len(body)), Custody: evidence.Custody{Kind: evidence.Remote, Location: "rl-" + strings.Repeat("1", 32)}}); err != nil {
			t.Fatal(err)
		}
		_, err = r.verifier.Attach(r.reg, remote, "ws2", "b1", sum(body), int64(len(body)), made.Location, lock)
		want(t, err, ErrNotFound)
		_, err = r.store.Import(remote, "ws2", "a1", sum(body), made.Location)
		want(t, err, ErrNotFound)
	})
}

func TestAttachAndImportIntegrateWithRegistry(t *testing.T) {
	eachRemote(t, func(t *testing.T, r *remoteRig, remote *RemoteStore) {
		body := []byte(`{"line":"compute","amount":"88.10"}`)
		lock := remoteStart.Add(400 * 24 * time.Hour)
		made := r.write(remote, "ws1", "a1", body, lock)
		r.register("ws1", "a1", body)
		verified, err := r.verifier.Attach(r.reg, remote, "ws1", "a1", sum(body), int64(len(body)), made.Location, remoteStart.Add(365*24*time.Hour))
		if err != nil {
			t.Fatal(err)
		}
		if lost, _ := r.loss("ws1", "a1", made.Location); lost {
			t.Fatal("attached instance is lost")
		}
		imported, err := r.store.Import(remote, "ws1", "a1", sum(body), made.Location)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := r.reg.AddCustody("ws1", "a1", evidence.Custody{Kind: evidence.Product, Location: imported.Location, Receipt: imported.Receipt}); err != nil {
			t.Fatalf("receipt of an imported copy: %v", err)
		}
		got, err := r.store.Get("ws1", "a1", sum(body), imported.Location)
		if err != nil || !bytes.Equal(got, body) {
			t.Fatalf("imported %q %v", got, err)
		}
		if verified.Enforced {
			t.Fatal("enforced")
		}
		other := newRemoteRig(t)
		_, err = other.store.Import(remote, "ws1", "a1", sum(body), made.Location)
		want(t, err, ErrInvalid)
		_, err = other.verifier.Verify(remote, "ws1", "a1", sum(body), int64(len(body)), made.Location, lock)
		want(t, err, ErrRejected)
	})
}

func TestRecheckWithdrawsAndReports(t *testing.T) {
	r := newRemoteRig(t)
	remote, root := r.local("fs1")
	lock := remoteStart.Add(400 * 24 * time.Hour)
	bodies := map[string][]byte{"kept": []byte("kept body"), "gone": []byte("gone body"), "bent": []byte("bent body")}
	places := map[string]string{}
	for name, body := range bodies {
		made := r.write(remote, "ws1", name, body, lock)
		verified, err := r.verifier.Verify(remote, "ws1", name, sum(body), int64(len(body)), made.Location, lock)
		if err != nil {
			t.Fatal(err)
		}
		r.registerRemote("ws1", name, body, verified)
		places[name] = made.Location
	}
	early, err := r.verifier.Recheck()
	if err != nil || early.Checked != 0 {
		t.Fatalf("recheck before the interval: %+v %v", early, err)
	}
	dir := filepath.Join(root, workspaceDir("ws1"))
	if err := removeFile(filepath.Join(dir, places["gone"])); err != nil {
		t.Fatal(err)
	}
	if err := flipByte(filepath.Join(dir, places["bent"])); err != nil {
		t.Fatal(err)
	}
	r.clock.advance(DefaultRecheckHours * time.Hour)
	swept, err := r.verifier.Recheck()
	if err != nil || swept.Checked != 3 || len(swept.Failed) != 2 {
		t.Fatalf("recheck %+v %v", swept, err)
	}
	expect := map[string]evidence.LossReason{"gone": evidence.LostDeleted, "bent": evidence.VerificationWithdrawn}
	for name, reason := range expect {
		lost, got := r.loss("ws1", name, places[name])
		if !lost || got != reason {
			t.Fatalf("%s: lost %v reason %s", name, lost, got)
		}
	}
	if lost, _ := r.loss("ws1", "kept", places["kept"]); lost {
		t.Fatal("kept instance reported lost")
	}
	for _, failure := range swept.Failed {
		id := r.verifier.byPlace[place(remote, "ws1", failure.Location)]
		view, _ := r.verifier.Lookup("ws1", id)
		if !view.Withdrawn || view.Reason != failure.Reason || view.Enforced {
			t.Fatalf("withdrawn view %+v", view)
		}
		_, err := r.verifier.Verify(remote, "ws1", failure.Artifact, view.Digest, view.Size, failure.Location, lock)
		if failure.Reason == evidence.LostDeleted {
			want(t, err, ErrNotFound)
		} else {
			want(t, err, ErrCorrupted)
		}
	}
	again, err := r.verifier.Recheck()
	if err != nil || again.Checked != 0 {
		t.Fatalf("recheck right after: %+v %v", again, err)
	}
}

func TestVerifierConfig(t *testing.T) {
	r := newRemoteRig(t)
	for _, hours := range []int{0, -1, MaxRecheckHours + 1} {
		_, err := NewVerifier(r.store, VerifierConfig{RecheckHours: hours, Clock: time.Now})
		want(t, err, ErrInvalid)
	}
	_, err := NewVerifier(r.store, VerifierConfig{RecheckHours: 24})
	want(t, err, ErrInvalid)
	_, err = NewVerifier(nil, VerifierConfig{RecheckHours: 24, Clock: time.Now})
	want(t, err, ErrInvalid)
	unbound, _ := newStore(Config{BudgetMiB: MinBudgetMiB}, keySource())
	verifier, _ := NewVerifier(unbound, VerifierConfig{RecheckHours: 1, Clock: time.Now})
	_, err = verifier.Recheck()
	want(t, err, ErrInvalid)
}

func TestRemoteConcurrentUse(t *testing.T) {
	r := newRemoteRig(t)
	remotes := []*RemoteStore{r.synthetic("syn1")}
	local, _ := r.local("fs1")
	remotes = append(remotes, local)
	lock := remoteStart.Add(400 * 24 * time.Hour)
	var wg sync.WaitGroup
	errs := make(chan error, 64)
	for worker := 0; worker < 8; worker++ {
		wg.Add(1)
		go func(worker int) {
			defer wg.Done()
			remote := remotes[worker%len(remotes)]
			ws := fmt.Sprintf("ws%d", worker%2)
			for index := 0; index < 10; index++ {
				body := []byte(fmt.Sprintf("worker %d body %d", worker, index))
				id := fmt.Sprintf("w%d-%d", worker, index)
				made, err := remote.Write(ws, id, sum(body), int64(len(body)), lock, bytes.NewReader(body))
				if err != nil {
					errs <- err
					return
				}
				if _, err := r.verifier.Verify(remote, ws, id, sum(body), int64(len(body)), made.Location, lock); err != nil {
					errs <- err
					return
				}
				if _, _, err := remote.Read(ws, id, sum(body), made.Location); err != nil {
					errs <- err
					return
				}
			}
		}(worker)
	}
	wg.Add(1)
	go func() {
		defer wg.Done()
		for index := 0; index < 5; index++ {
			r.clock.advance(DefaultRecheckHours * time.Hour)
			if _, err := r.verifier.Recheck(); err != nil {
				errs <- err
			}
		}
	}()
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Fatal(err)
	}
	if len(r.verifier.records) != 80 {
		t.Fatalf("records %d", len(r.verifier.records))
	}
}

package evidencestore

import (
	"bytes"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func mkdirOwner(path string) error {
	return os.MkdirAll(path, 0o700)
}

func removeFile(path string) error {
	return os.Remove(path)
}

func flipByte(path string) error {
	raw, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	var held record
	if err := json.Unmarshal(raw, &held); err != nil {
		return err
	}
	held.Sealed[len(held.Sealed)/2] ^= 1
	raw, err = json.Marshal(held)
	if err != nil {
		return err
	}
	return os.WriteFile(path, raw, 0o600)
}

func entries(t *testing.T, dir string) []string {
	t.Helper()
	list, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, entry := range list {
		names = append(names, entry.Name())
	}
	return names
}

func TestConfineRefusesEscapes(t *testing.T) {
	root := filepath.Join(t.TempDir(), "root")
	for _, parts := range [][]string{
		{".."},
		{"..", "etc"},
		{"ws", ".."},
		{"../ws"},
		{"ws/../../x"},
		{"/etc/passwd"},
		{"ws", "/etc/passwd"},
		{`..\x`},
		{"C:x"},
		{""},
		{"."},
		{"ws/"},
		{"a//b"},
	} {
		if _, err := confine(root, parts...); !errors.Is(err, ErrInvalid) {
			t.Fatalf("%q: %v", parts, err)
		}
	}
	for _, bad := range []string{"", "relative", root + "/../x", root + "/"} {
		if _, err := confine(bad, "ws"); !errors.Is(err, ErrInvalid) {
			t.Fatalf("root %q: %v", bad, err)
		}
	}
	path, err := confine(root, "ws-1", "rl-1")
	if err != nil || path != filepath.Join(root, "ws-1", "rl-1") {
		t.Fatalf("%s %v", path, err)
	}
}

func TestLocalReadRefusesTraversal(t *testing.T) {
	r := newRemoteRig(t)
	remote, root := r.local("fs1")
	body := []byte("traversal target")
	made := r.write(remote, "ws1", "a1", body, remoteStart.Add(time.Hour))
	outside := filepath.Join(filepath.Dir(root), "outside")
	if err := os.WriteFile(outside, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, location := range []string{"../" + made.Location, "../../outside", "/etc/passwd", made.Location + "/..", "..", workspaceDir("ws1") + "/" + made.Location, ".tmp-x", strings.ToUpper(made.Location)} {
		_, _, err := remote.Read("ws1", "a1", sum(body), location)
		want(t, err, ErrInvalid)
	}
	for _, ws := range []string{"..", ".", "../ws1"} {
		_, _, err := remote.Read(ws, "a1", sum(body), made.Location)
		if !errors.Is(err, ErrNotFound) && !errors.Is(err, ErrInvalid) {
			t.Fatalf("workspace %q: %v", ws, err)
		}
	}
	dotted, err := remote.Write("..", "a1", sum(body), int64(len(body)), remoteStart.Add(time.Hour), bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(filepath.Join(root, workspaceDir(".."), dotted.Location)); err != nil {
		t.Fatalf("workspace \"..\" left the root: %v", err)
	}
}

func TestLocalPermissions(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("POSIX modes")
	}
	r := newRemoteRig(t)
	remote, root := r.local("fs1")
	made := r.write(remote, "ws1", "a1", []byte("perm body"), remoteStart.Add(time.Hour))
	dir := filepath.Join(root, workspaceDir("ws1"))
	for path, mode := range map[string]fs.FileMode{root: 0o700, dir: 0o700, filepath.Join(dir, made.Location): 0o600} {
		info, err := os.Lstat(path)
		if err != nil || info.Mode().Perm() != mode {
			t.Fatalf("%s: %v %v", path, info.Mode(), err)
		}
	}
	file := filepath.Join(dir, made.Location)
	if err := os.Chmod(file, 0o644); err != nil {
		t.Fatal(err)
	}
	_, _, err := remote.Read("ws1", "a1", sum([]byte("perm body")), made.Location)
	want(t, err, ErrUnsafe)
	os.Chmod(file, 0o600)
	if err := os.Chmod(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	_, _, err = remote.Read("ws1", "a1", sum([]byte("perm body")), made.Location)
	want(t, err, ErrUnsafe)
	_, err = remote.Write("ws1", "a2", sum([]byte("x")), 1, remoteStart, bytes.NewReader([]byte("x")))
	want(t, err, ErrUnsafe)
	os.Chmod(dir, 0o700)
	if err := os.Chmod(root, 0o750); err != nil {
		t.Fatal(err)
	}
	_, _, err = remote.Read("ws1", "a1", sum([]byte("perm body")), made.Location)
	want(t, err, ErrUnsafe)
	_, err = r.store.OpenRemote(RemoteConfig{Kind: LocalFS, Name: "fs1", Root: root, Mode: Testing})
	want(t, err, ErrUnsafe)
	os.Chmod(root, 0o700)
	if _, _, err := remote.Read("ws1", "a1", sum([]byte("perm body")), made.Location); err != nil {
		t.Fatalf("restored modes: %v", err)
	}
}

func TestLocalSymlinksRefused(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("symlinks need privileges on Windows")
	}
	r := newRemoteRig(t)
	remote, root := r.local("fs1")
	body := []byte("symlink target")
	made := r.write(remote, "ws1", "a1", body, remoteStart.Add(time.Hour))
	second := r.write(remote, "ws1", "a2", body, remoteStart.Add(time.Hour))
	dir := filepath.Join(root, workspaceDir("ws1"))
	file := filepath.Join(dir, made.Location)
	moved := filepath.Join(filepath.Dir(root), "moved")
	if err := os.Rename(file, moved); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(moved, file); err != nil {
		t.Fatal(err)
	}
	_, _, err := remote.Read("ws1", "a1", sum(body), made.Location)
	want(t, err, ErrUnsafe)
	os.Remove(file)
	os.Rename(moved, file)

	realDir := filepath.Join(filepath.Dir(root), "realdir")
	if err := os.Rename(dir, realDir); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(realDir, dir); err != nil {
		t.Fatal(err)
	}
	_, _, err = remote.Read("ws1", "a2", sum(body), second.Location)
	want(t, err, ErrUnsafe)
	_, err = remote.Write("ws1", "a3", sum(body), int64(len(body)), remoteStart, bytes.NewReader(body))
	want(t, err, ErrUnsafe)
	os.Remove(dir)
	os.Rename(realDir, dir)

	linkedRoot := filepath.Join(filepath.Dir(root), "linked-root")
	if err := os.Symlink(root, linkedRoot); err != nil {
		t.Fatal(err)
	}
	_, err = r.store.OpenRemote(RemoteConfig{Kind: LocalFS, Name: "fs2", Root: linkedRoot, Mode: Testing})
	want(t, err, ErrUnsafe)

	if _, _, err := remote.Read("ws1", "a1", sum(body), made.Location); err != nil {
		t.Fatalf("restored layout: %v", err)
	}
}

func TestLocalHardLinkRefused(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("link count is POSIX")
	}
	r := newRemoteRig(t)
	remote, root := r.local("fs1")
	body := []byte("hard link target")
	made := r.write(remote, "ws1", "a1", body, remoteStart.Add(time.Hour))
	file := filepath.Join(root, workspaceDir("ws1"), made.Location)
	if err := os.Link(file, filepath.Join(filepath.Dir(root), "second-name")); err != nil {
		t.Fatal(err)
	}
	_, _, err := remote.Read("ws1", "a1", sum(body), made.Location)
	want(t, err, ErrUnsafe)
}

func TestLocalAtomicWriteInterrupted(t *testing.T) {
	r := newRemoteRig(t)
	remote, root := r.local("fs1")
	local := remote.data.(*localFS)
	body := []byte("interrupted body")
	var temp string
	local.beforeRename = func(path string) error {
		temp = path
		info, err := os.Lstat(path)
		if err != nil || info.Size() == 0 {
			t.Errorf("temp file before rename: %v", err)
		}
		return errors.New("power lost before rename")
	}
	_, err := remote.Write("ws1", "a1", sum(body), int64(len(body)), remoteStart.Add(time.Hour), bytes.NewReader(body))
	want(t, err, ErrRejected)
	dir := filepath.Join(root, workspaceDir("ws1"))
	if names := entries(t, dir); len(names) != 0 {
		t.Fatalf("files left after an interrupted write: %v", names)
	}
	if !strings.HasPrefix(filepath.Base(temp), tempPrefix) || filepath.Dir(temp) != dir {
		t.Fatalf("temp file %s", temp)
	}
	local.beforeRename = func(path string) error {
		return os.WriteFile(filepath.Join(dir, tempPrefix+"crash"), []byte("partial"), 0o600)
	}
	made := r.write(remote, "ws1", "a2", body, remoteStart.Add(time.Hour))
	local.beforeRename = nil
	names := entries(t, dir)
	if len(names) != 2 {
		t.Fatalf("entries %v", names)
	}
	got, _, err := remote.Read("ws1", "a2", sum(body), made.Location)
	if err != nil || !bytes.Equal(got, body) {
		t.Fatalf("read after a leftover temp file: %q %v", got, err)
	}
	_, _, err = remote.Read("ws1", "a2", sum(body), tempPrefix+"crash")
	want(t, err, ErrInvalid)
}

func TestLocalTamperedContentRefused(t *testing.T) {
	r := newRemoteRig(t)
	remote, root := r.local("fs1")
	body := []byte(`{"amount":"1200.00"}`)
	lock := remoteStart.Add(30 * 24 * time.Hour)
	dir := filepath.Join(root, workspaceDir("ws1"))
	made := r.write(remote, "ws1", "a1", body, lock)
	if err := flipByte(filepath.Join(dir, made.Location)); err != nil {
		t.Fatal(err)
	}
	_, _, err := remote.Read("ws1", "a1", sum(body), made.Location)
	want(t, err, ErrCorrupted)
	_, err = r.verifier.Verify(remote, "ws1", "a1", sum(body), int64(len(body)), made.Location, lock)
	want(t, err, ErrCorrupted)

	other := r.write(remote, "ws1", "a2", body, lock)
	path := filepath.Join(dir, other.Location)
	raw, _ := os.ReadFile(path)
	var held record
	json.Unmarshal(raw, &held)
	held.LockUntil = stampUTC(lock.Add(365 * 24 * time.Hour))
	raw, _ = json.Marshal(held)
	os.WriteFile(path, raw, 0o600)
	_, err = r.verifier.Verify(remote, "ws1", "a2", sum(body), int64(len(body)), other.Location, lock.Add(time.Hour))
	want(t, err, ErrCorrupted)

	third := r.write(remote, "ws1", "a3", body, lock)
	os.WriteFile(filepath.Join(dir, third.Location), raw[:len(raw)/2], 0o600)
	_, _, err = remote.Read("ws1", "a3", sum(body), third.Location)
	want(t, err, ErrCorrupted)

	moved := r.write(remote, "ws2", "a1", body, lock)
	from := filepath.Join(root, workspaceDir("ws2"), moved.Location)
	if err := os.Rename(from, filepath.Join(dir, moved.Location)); err != nil {
		t.Fatal(err)
	}
	_, _, err = remote.Read("ws1", "a1", sum(body), moved.Location)
	want(t, err, ErrCorrupted)
	if len(r.verifier.records) != 0 {
		t.Fatal("tampered content was verified")
	}
}

func TestLocalSurvivesReopen(t *testing.T) {
	r := newRemoteRig(t)
	remote, root := r.local("fs1")
	body := []byte("reopened")
	made := r.write(remote, "ws1", "a1", body, remoteStart.Add(time.Hour))
	again, err := r.store.OpenRemote(RemoteConfig{Kind: LocalFS, Name: "fs1", Root: root, Mode: SampleSeed})
	if err != nil {
		t.Fatal(err)
	}
	got, _, err := again.Read("ws1", "a1", sum(body), made.Location)
	if err != nil || !bytes.Equal(got, body) {
		t.Fatalf("%q %v", got, err)
	}
	renamed, _ := r.store.OpenRemote(RemoteConfig{Kind: LocalFS, Name: "fs-other", Root: root, Mode: Testing})
	_, _, err = renamed.Read("ws1", "a1", sum(body), made.Location)
	want(t, err, ErrCorrupted)
	other, err := New(Config{BudgetMiB: MinBudgetMiB})
	if err != nil {
		t.Fatal(err)
	}
	foreign, _ := other.OpenRemote(RemoteConfig{Kind: LocalFS, Name: "fs1", Root: root, Mode: Testing})
	_, _, err = foreign.Read("ws1", "a1", sum(body), made.Location)
	want(t, err, ErrKeyUnavailable)
}

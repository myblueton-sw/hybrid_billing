package server

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/myblueton-sw/hybrid_billing/apps/api/demoload"
	"github.com/myblueton-sw/hybrid_billing/modules/focusconn"
	"github.com/myblueton-sw/hybrid_billing/modules/focusread"
)

const (
	demoFocusSuffix   = "-focus"
	demoFocusManifest = "-Manifest.json"
)

var errDemoExport = errors.New("the export does not belong to a demo connection of this start")

func (s *Server) deriveDemoFocusDirs() {
	if !s.demoSignIn() || s.cfg.Focus != (FocusSettings{}) {
		return
	}
	data, err := filepath.Abs(s.cfg.Data)
	if err != nil {
		s.demoFocusRefused = "the data directory has no absolute path"
		return
	}
	root := filepath.Clean(data) + demoFocusSuffix
	if inWorkTree(filepath.Dir(root)) {
		s.demoFocusRefused = "the derived FOCUS directories would be inside a Git work tree; start hb-api with a data directory outside the repository"
		s.log.Warn("demo_focus_dirs_refused", "reason", "work_tree")
		return
	}
	derived := FocusSettings{Secrets: filepath.Join(root, "secrets"), Downloads: filepath.Join(root, "downloads"), Source: filepath.Join(root, "source")}
	for _, dir := range []string{root, derived.Secrets, derived.Downloads, derived.Source} {
		if err := privateDir(dir); err != nil {
			s.demoFocusRefused = "the derived FOCUS directories next to the data directory cannot be created, or one is a symbolic link, not owned by this user or open to other users"
			s.log.Warn("demo_focus_dirs_refused", "reason", "not_private")
			return
		}
	}
	if err := focusread.CheckDirs(focusread.Dirs{Secrets: derived.Secrets, Downloads: derived.Downloads, Data: s.cfg.Data, Source: derived.Source}); err != nil {
		s.demoFocusRefused = "the derived FOCUS directories were refused (" + err.Error() + "); start hb-api with --focus-secrets-dir, --focus-downloads-dir and --focus-source-dir"
		s.log.Warn("demo_focus_dirs_refused", "reason", err.Error())
		return
	}
	s.cfg.Focus = derived
	s.log.Info("demo_focus_dirs_derived", "root", root)
}

func inWorkTree(dir string) bool {
	if resolved, err := filepath.EvalSymlinks(dir); err == nil {
		dir = resolved
	}
	for p := dir; ; p = filepath.Dir(p) {
		if _, err := os.Lstat(filepath.Join(p, ".git")); err == nil {
			return true
		}
		if filepath.Dir(p) == p {
			return false
		}
	}
}

func privateDir(dir string) error {
	if _, err := os.Lstat(dir); errors.Is(err, fs.ErrNotExist) {
		if err := os.Mkdir(dir, 0o700); err != nil {
			return err
		}
	}
	info, err := os.Lstat(dir)
	switch {
	case err != nil:
		return err
	case info.Mode()&fs.ModeSymlink != 0 || !info.IsDir():
		return fs.ErrInvalid
	case runtime.GOOS != "windows" && (info.Mode().Perm()&0o077 != 0 || !owned(info)):
		return fs.ErrPermission
	}
	return nil
}

func (s *Server) demoFocusOptions(ctx context.Context, o *demoload.Options) {
	if s.focusConns == nil || !s.cfg.Focus.configured() {
		o.Manual = "this start runs no FOCUS reader job"
		if s.demoFocusRefused != "" {
			o.Manual = s.demoFocusRefused
		}
		return
	}
	o.Deliver = s.deliverDemoExport
	o.Pause = func(d time.Duration) { _ = sleepFor(ctx, d) }
}

func (s *Server) deliverDemoExport(d demoload.Delivery) error {
	s.domain.RLock()
	view, found := s.focusConns.store.Get(SampleWorkspace, d.Connection, s.clock())
	s.domain.RUnlock()
	if !found || view.Connection.Account != d.Account || view.Connection.Provider != focusConnSampleSource {
		return errDemoExport
	}
	if _, err := focusread.Init(focusread.InitRequest{Secrets: s.cfg.Focus.Secrets, Workspace: SampleWorkspace, Connection: d.Connection,
		Location: focusread.Connection{RoleARN: d.RoleARN, Bucket: d.Bucket, Region: d.Region, Prefix: d.Prefix, Export: d.Export}}); err != nil {
		return err
	}
	within := d.Prefix + "/" + d.Export + "/"
	keys := make([]string, 0, len(d.Objects))
	for key := range d.Objects {
		if !strings.HasPrefix(key, within) || path.Clean(key) != key || strings.Contains(key, "..") || strings.Contains(key, "\\") {
			return errDemoExport
		}
		keys = append(keys, key)
	}
	sort.SliceStable(keys, func(i, j int) bool {
		return !strings.HasSuffix(keys[i], demoFocusManifest) && strings.HasSuffix(keys[j], demoFocusManifest)
	})
	for _, key := range keys {
		if err := writeSourceObject(s.cfg.Focus.Source, key, d.Objects[key]); err != nil {
			return err
		}
	}
	s.log.Info("demo_focus_export_written", "connection", d.Connection, "objects", len(keys), "rows", d.Rows)
	return nil
}

func writeSourceObject(root, key string, data []byte) error {
	parts := strings.Split(key, "/")
	dir := root
	for _, part := range parts[:len(parts)-1] {
		dir = filepath.Join(dir, part)
		info, err := os.Lstat(dir)
		if errors.Is(err, fs.ErrNotExist) {
			if err := os.Mkdir(dir, 0o700); err != nil {
				return err
			}
			continue
		}
		if err != nil {
			return err
		}
		if info.Mode()&fs.ModeSymlink != 0 || !info.IsDir() {
			return errDemoExport
		}
	}
	target := filepath.Join(dir, parts[len(parts)-1])
	if info, err := os.Lstat(target); err == nil && !info.Mode().IsRegular() {
		return errDemoExport
	}
	tmp, err := os.CreateTemp(dir, ".tmp-*")
	if err != nil {
		return err
	}
	name := tmp.Name()
	_, werr := tmp.Write(data)
	if err := errors.Join(werr, tmp.Close(), os.Chmod(name, 0o600)); err != nil {
		os.Remove(name)
		return err
	}
	if err := os.Rename(name, target); err != nil {
		os.Remove(name)
		return err
	}
	return nil
}

func (s *Server) focusPeriods(d focusconn.Due) []string {
	if s.cfg.Seed != SeedSample || d.Trigger != focusconn.TriggerCheckNow || d.Connection.Provider != focusConnSampleSource {
		return d.Periods
	}
	at := d.At.UTC()
	next := time.Date(at.Year(), at.Month(), 1, 0, 0, 0, 0, time.UTC).AddDate(0, 1, 0).Format("2006-01")
	if slices.Contains(d.Periods, next) {
		return d.Periods
	}
	return append([]string{next}, d.Periods...)
}

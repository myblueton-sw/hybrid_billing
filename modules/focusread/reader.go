package focusread

import (
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/csv"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

type State string

const (
	Complete State = "complete"
	Partial  State = "partial"
	Awaiting State = "awaiting"
	Denied   State = "denied"
)

const (
	maxManifestBytes    = 16 << 20
	maxDataFiles        = 10000
	DefaultMaxFileBytes = 4096 << 20
	DefaultMaxUnpacked  = 32 << 30
	DefaultMaxDelivery  = 64 << 30
	DefaultFileTimeout  = 30 * time.Minute
	manifestTimeout     = 2 * time.Minute
	MaxRecordBytes      = 1 << 20
	deliveryName        = "delivery.json"
	manifestName        = "manifest.json"
	ledgerName          = "ledger.json"
	lockName            = ".lock"
)

var ErrManifestChanged = errors.New("the manifest changed while reading; nothing was kept, read again")

type Store interface {
	Get(ctx context.Context, key string) (io.ReadCloser, error)
}

type Request struct {
	ExpectedExportARN string
	SubAccountID      string
	Workspace         string
	Connection        string
	Bucket            string
	Prefix            string
	Export            string
	Period            string
	Downloads         string
	LogKey            []byte
	Log               *slog.Logger
	Now               func() time.Time
	MaxFileBytes      int64
	MaxUnpacked       int64
	MaxDelivery       int64
	FileTimeout       time.Duration
}

type File struct {
	Name   string `json:"name"`
	SHA256 string `json:"sha256"`
	Bytes  int64  `json:"bytes"`
	Rows   int64  `json:"rows"`
	Kept   bool   `json:"kept"`
}

type Problem struct {
	Name   string `json:"name"`
	Reason string `json:"reason"`
}

type Result struct {
	State        State     `json:"state"`
	Document     string    `json:"document"`
	Revision     int       `json:"revision,omitempty"`
	Unchanged    bool      `json:"unchanged,omitempty"`
	Directory    string    `json:"directory,omitempty"`
	Account      string    `json:"account,omitempty"`
	Files        []File    `json:"files,omitempty"`
	Rows         int64     `json:"rows"`
	ExpectedRows int64     `json:"expected_rows"`
	Problems     []Problem `json:"problems,omitempty"`
	ExecutionID  string    `json:"execution_id,omitempty"`
	Manifest     string    `json:"manifest_sha256,omitempty"`
}

type delivery struct {
	Document       string    `json:"document"`
	Revision       int       `json:"revision"`
	ExecutionID    string    `json:"execution_id"`
	ManifestSHA256 string    `json:"manifest_sha256"`
	State          State     `json:"state"`
	Files          []File    `json:"files,omitempty"`
	Rows           int64     `json:"rows"`
	ExpectedRows   int64     `json:"expected_rows"`
	Problems       []Problem `json:"problems,omitempty"`
	ReadAt         string    `json:"read_at"`
}

type ledger struct {
	Revisions []ledgerEntry `json:"revisions"`
}

type ledgerEntry struct {
	Revision    int    `json:"revision"`
	ExecutionID string `json:"execution_id"`
}

type manifest struct {
	ExecutionID    string   `json:"executionId"`
	ExportARN      string   `json:"exportArn"`
	DataFiles      []string `json:"dataFiles"`
	AdditionalInfo struct {
		RowCount json.Number `json:"rowCount"`
	} `json:"additionalInfo"`
}

type dataFile struct {
	key, name string
}

func (r Request) check() error {
	checks := []error{
		CheckID("workspace", r.Workspace), CheckID("connection", r.Connection), CheckBucket(r.Bucket),
		CheckPrefix(r.Prefix), CheckExport(r.Export), CheckPeriod(r.Period),
	}
	if err := errors.Join(checks...); err != nil {
		return err
	}
	if r.Downloads == "" || len(r.LogKey) == 0 {
		return errors.New("downloads directory and log key are required")
	}
	return nil
}

func Read(ctx context.Context, store Store, req Request) (Result, error) {
	if err := req.check(); err != nil {
		return Result{}, err
	}
	if req.Log == nil {
		req.Log = slog.New(slog.NewTextHandler(io.Discard, nil))
	}
	if req.Now == nil {
		req.Now = time.Now
	}
	if req.MaxFileBytes <= 0 {
		req.MaxFileBytes = DefaultMaxFileBytes
	}
	if req.MaxUnpacked <= 0 {
		req.MaxUnpacked = DefaultMaxUnpacked
	}
	if req.MaxDelivery <= 0 {
		req.MaxDelivery = DefaultMaxDelivery
	}
	if req.FileTimeout <= 0 {
		req.FileTimeout = DefaultFileTimeout
	}
	document := Document(req.Export, req.Period)
	connDir := filepath.Join(req.Downloads, req.Workspace, req.Connection)
	for _, dir := range []string{filepath.Join(req.Downloads, req.Workspace), connDir} {
		if err := ensurePrivateDir("downloads-dir", dir); err != nil {
			return Result{}, err
		}
	}
	unlock, err := lock(connDir)
	if err != nil {
		return Result{}, err
	}
	defer unlock()
	res, err := readLocked(ctx, store, req, document, connDir)
	logResult(req, res, err)
	return res, err
}

func logResult(req Request, res Result, err error) {
	attrs := []any{"workspace", req.Workspace, "connection", req.Connection, "credential", CredentialRef(req.Workspace, req.Connection),
		"document", res.Document, "state", string(res.State), "revision", res.Revision, "files", len(res.Files), "rows", res.Rows,
		"expected_rows", res.ExpectedRows, "problems", len(res.Problems), "unchanged", res.Unchanged}
	if res.Account != "" {
		attrs = append(attrs, "account", res.Account)
	}
	if err != nil {
		req.Log.Error("focus_read_failed", append(attrs, "error", err.Error())...)
		return
	}
	req.Log.Info("focus_read", attrs...)
}

func lock(connDir string) (func(), error) {
	path := filepath.Join(connDir, lockName)
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return nil, errors.New("another read of this connection is running, or a stale .lock file remains in its downloads directory")
	}
	f.Close()
	return func() { os.Remove(path) }, nil
}

func readLocked(ctx context.Context, store Store, req Request, document, connDir string) (Result, error) {
	res := Result{Document: document}
	mKey := manifestKey(req.Prefix, req.Export, req.Period)
	legacy := mKey
	if req.ExpectedExportARN != "" && req.SubAccountID != "" {
		mKey = partitionLower(mKey, req.Period)
	}
	raw, err := getAll(ctx, store, mKey, maxManifestBytes)
	if errors.Is(err, ErrNotFound) && legacy != mKey {
		mKey = legacy
		raw, err = getAll(ctx, store, mKey, maxManifestBytes)
	}
	switch {
	case errors.Is(err, ErrNotFound):
		res.State = Awaiting
		return res, nil
	case errors.Is(err, ErrDenied):
		res.State = Denied
		return res, nil
	case err != nil:
		return res, err
	}
	m, files, expected, err := parseManifest(raw, req)
	if err != nil {
		return res, err
	}
	if req.ExpectedExportARN != "" && m.ExportARN != req.ExpectedExportARN {
		return res, errors.New("unexpected export ARN")
	}
	res.ExpectedRows = expected
	if account := exportAccount(m.ExportARN); account != "" {
		res.Account = LogID(req.LogKey, account)
	}
	manifestDigest := digest(raw)
	res.ExecutionID, res.Manifest = m.ExecutionID, manifestDigest
	docDir := filepath.Join(connDir, documentDir(req.Export, req.Period))
	if err := ensurePrivateDir("downloads-dir", docDir); err != nil {
		return res, err
	}
	revision, err := revisionFor(docDir, m.ExecutionID)
	if err != nil {
		return res, err
	}
	res.Revision = revision
	revDir := filepath.Join(docDir, strconv.Itoa(revision))
	res.Directory = path.Join(req.Workspace, req.Connection, documentDir(req.Export, req.Period), strconv.Itoa(revision))
	prior, ok := completeRecord(revDir, manifestDigest)
	if prior.State == Complete && prior.ManifestSHA256 != manifestDigest {
		return res, ErrManifestChanged
	}
	if ok {
		if req.SubAccountID != "" {
			for _, file := range prior.Files {
				if _, err := countRows(filepath.Join(revDir, file.Name), req.MaxUnpacked, req.SubAccountID); err != nil {
					return res, err
				}
			}
		}
		res.State, res.Unchanged, res.Files, res.Rows = Complete, true, prior.Files, prior.Rows
		return res, nil
	}
	if err := os.RemoveAll(revDir); err != nil {
		return res, errors.New("cannot clear the revision directory")
	}
	if err := ensurePrivateDir("downloads-dir", revDir); err != nil {
		return res, err
	}
	denied := false
	remaining := req.MaxDelivery
	for _, f := range files {
		got, problem, err := fetch(ctx, store, f, revDir, limits{account: req.SubAccountID, file: min(req.MaxFileBytes, remaining), unpacked: req.MaxUnpacked, timeout: req.FileTimeout})
		if err != nil {
			os.RemoveAll(revDir)
			return res, err
		}
		if problem != "" {
			res.Problems = append(res.Problems, Problem{Name: f.name, Reason: problem})
			denied = denied || problem == "denied"
			continue
		}
		remaining -= got.Bytes
		res.Files = append(res.Files, got)
		res.Rows += got.Rows
	}
	again, err := getAll(ctx, store, mKey, maxManifestBytes)
	if err != nil {
		os.RemoveAll(revDir)
		return res, fmt.Errorf("manifest re-read failed: %w", err)
	}
	if digest(again) != manifestDigest {
		os.RemoveAll(revDir)
		return res, ErrManifestChanged
	}
	switch {
	case denied:
		res.State = Denied
	case len(res.Problems) > 0 || res.Rows != expected:
		res.State = Partial
	default:
		res.State = Complete
	}
	for i := range res.Files {
		res.Files[i].Kept = res.State == Complete
		if !res.Files[i].Kept {
			os.Remove(filepath.Join(revDir, res.Files[i].Name))
		}
	}
	if err := writeBytes(revDir, filepath.Join(revDir, manifestName), raw); err != nil {
		return res, err
	}
	record := delivery{Document: document, Revision: revision, ExecutionID: m.ExecutionID, ManifestSHA256: manifestDigest, State: res.State,
		Files: res.Files, Rows: res.Rows, ExpectedRows: expected, Problems: res.Problems, ReadAt: req.Now().UTC().Format(time.RFC3339)}
	if err := writePrivate(revDir, filepath.Join(revDir, deliveryName), record); err != nil {
		return res, err
	}
	return res, nil
}

func parseManifest(raw []byte, req Request) (manifest, []dataFile, int64, error) {
	var m manifest
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	if err := dec.Decode(&m); err != nil {
		return m, nil, 0, errors.New("the manifest is not valid JSON")
	}
	if m.ExecutionID == "" || len(m.ExecutionID) > 256 {
		return m, nil, 0, errors.New("the manifest has no valid executionId")
	}
	expected, err := strconv.ParseInt(m.AdditionalInfo.RowCount.String(), 10, 64)
	if err != nil || expected < 0 {
		return m, nil, 0, errors.New("the manifest has no valid additionalInfo.rowCount")
	}
	if len(m.DataFiles) == 0 || len(m.DataFiles) > maxDataFiles {
		return m, nil, 0, fmt.Errorf("the manifest must list 1 to %d data files", maxDataFiles)
	}
	scheme := "s3://" + req.Bucket + "/"
	within := dataPrefix(req.Prefix, req.Export, req.Period)
	if req.ExpectedExportARN != "" && req.SubAccountID != "" && strings.HasPrefix(m.DataFiles[0], scheme+partitionLower(within, req.Period)) {
		within = partitionLower(within, req.Period)
	}
	seen := map[string]bool{}
	files := make([]dataFile, 0, len(m.DataFiles))
	for _, uri := range m.DataFiles {
		key, ok := strings.CutPrefix(uri, scheme)
		if !ok || !strings.HasPrefix(key, within) || checkKey(key) != nil {
			return m, nil, 0, errors.New("the manifest names a data file outside the export's data prefix")
		}
		name := path.Base(key)
		if !strings.HasSuffix(name, ".csv.gz") {
			return m, nil, 0, errors.New("the manifest names a data file that is not gzip CSV; only gzip CSV is supported")
		}
		if !SafeName(name) || name == manifestName || name == deliveryName {
			return m, nil, 0, errors.New("the manifest names a data file whose name is not safe on every supported file system")
		}
		folded := strings.ToLower(name)
		if seen[folded] {
			return m, nil, 0, errors.New("the manifest names two data files with the same file name")
		}
		seen[folded] = true
		files = append(files, dataFile{key: key, name: name})
	}
	return m, files, expected, nil
}

func revisionFor(docDir, executionID string) (int, error) {
	file := filepath.Join(docDir, ledgerName)
	var l ledger
	if data, err := os.ReadFile(file); err == nil {
		if err := json.Unmarshal(data, &l); err != nil {
			return 0, errors.New("the delivery ledger is not valid JSON")
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return 0, errors.New("the delivery ledger cannot be read")
	}
	for _, e := range l.Revisions {
		if e.ExecutionID == executionID {
			return e.Revision, nil
		}
	}
	next := len(l.Revisions) + 1
	l.Revisions = append(l.Revisions, ledgerEntry{Revision: next, ExecutionID: executionID})
	if err := writePrivate(docDir, file, l); err != nil {
		return 0, err
	}
	return next, nil
}

func completeRecord(revDir, manifestDigest string) (delivery, bool) {
	data, err := os.ReadFile(filepath.Join(revDir, deliveryName))
	if err != nil {
		return delivery{}, false
	}
	var d delivery
	if json.Unmarshal(data, &d) != nil || d.State != Complete {
		return delivery{}, false
	}
	if d.ManifestSHA256 != manifestDigest {
		return d, false
	}
	for _, f := range d.Files {
		if !SafeName(f.Name) {
			return delivery{}, false
		}
		h, n, err := hashFile(filepath.Join(revDir, f.Name))
		if err != nil || h != f.SHA256 || n != f.Bytes {
			return delivery{}, false
		}
	}
	return d, true
}

type limits struct {
	account        string
	file, unpacked int64
	timeout        time.Duration
}

func fetch(ctx context.Context, store Store, f dataFile, revDir string, lim limits) (File, string, error) {
	ctx, cancel := context.WithTimeout(ctx, lim.timeout)
	defer cancel()
	limit := lim.file
	body, err := store.Get(ctx, f.key)
	switch {
	case errors.Is(err, ErrNotFound):
		return File{}, "missing", nil
	case errors.Is(err, ErrDenied):
		return File{}, "denied", nil
	case err != nil:
		return File{}, "", err
	}
	defer body.Close()
	target := filepath.Join(revDir, f.name)
	out, err := os.OpenFile(target, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return File{}, "", errors.New("cannot write a downloaded file")
	}
	h := sha256.New()
	n, copyErr := io.Copy(io.MultiWriter(out, h), io.LimitReader(body, limit+1))
	closeErr := out.Close()
	if copyErr != nil || closeErr != nil {
		os.Remove(target)
		if errors.Is(ctx.Err(), context.DeadlineExceeded) {
			return File{}, "", fmt.Errorf("download of %s exceeded %s", f.name, lim.timeout)
		}
		return File{}, "", fmt.Errorf("download of %s failed", f.name)
	}
	if n > limit {
		os.Remove(target)
		return File{}, "too_large", nil
	}
	rows, err := countRows(target, lim.unpacked, lim.account)
	if errors.Is(err, errTooLarge) {
		os.Remove(target)
		return File{}, "too_large", nil
	}
	if err != nil {
		os.Remove(target)
		return File{}, "unreadable", nil
	}
	return File{Name: f.name, SHA256: hex.EncodeToString(h.Sum(nil)), Bytes: n, Rows: rows}, "", nil
}

var errTooLarge = errors.New("too large")

type boundedCSV struct {
	r       io.Reader
	left    int64
	record  int64
	inQuote bool
}

func (b *boundedCSV) Read(p []byte) (int, error) {
	if b.left <= 0 {
		var one [1]byte
		n, err := b.r.Read(one[:])
		if n > 0 {
			return 0, errTooLarge
		}
		if err == nil {
			err = io.EOF
		}
		return 0, err
	}
	if int64(len(p)) > b.left {
		p = p[:b.left]
	}
	n, err := b.r.Read(p)
	b.left -= int64(n)
	for _, c := range p[:n] {
		switch {
		case c == '"':
			b.inQuote = !b.inQuote
		case c == '\n' && !b.inQuote:
			b.record = 0
			continue
		}
		b.record++
		if b.record > MaxRecordBytes {
			return 0, errTooLarge
		}
	}
	return n, err
}

func countRows(file string, maxUnpacked int64, account string) (int64, error) {
	f, err := os.Open(file)
	if err != nil {
		return 0, err
	}
	defer f.Close()
	zr, err := gzip.NewReader(f)
	if errors.Is(err, io.EOF) {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	defer zr.Close()
	r := csv.NewReader(&boundedCSV{r: zr, left: maxUnpacked})
	r.ReuseRecord = true
	var records int64
	index := -1
	for {
		row, err := r.Read()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return 0, err
		}
		if account != "" {
			if records == 0 {
				for i, name := range row {
					if name == "SubAccountId" {
						if index != -1 {
							return 0, errors.New("ambiguous account column")
						}
						index = i
					}
				}
				if index == -1 {
					return 0, errors.New("missing account column")
				}
			} else if row[index] != account {
				return 0, errors.New("unexpected account")
			}
		}
		records++
	}
	if records == 0 {
		return 0, nil
	}
	return records - 1, nil
}

func getAll(ctx context.Context, store Store, key string, limit int64) ([]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, manifestTimeout)
	defer cancel()
	body, err := store.Get(ctx, key)
	if err != nil {
		return nil, err
	}
	defer body.Close()
	data, err := io.ReadAll(io.LimitReader(body, limit+1))
	if err != nil {
		return nil, errors.New("manifest download failed")
	}
	if int64(len(data)) > limit {
		return nil, errors.New("the manifest is too large")
	}
	return data, nil
}

func hashFile(file string) (string, int64, error) {
	f, err := os.Open(file)
	if err != nil {
		return "", 0, err
	}
	defer f.Close()
	h := sha256.New()
	n, err := io.Copy(h, f)
	if err != nil {
		return "", 0, err
	}
	return hex.EncodeToString(h.Sum(nil)), n, nil
}

func digest(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

func partitionLower(key, period string) string {
	idx := strings.LastIndex(key, "/BILLING_PERIOD="+period+"/")
	if idx < 0 {
		return key
	}
	return key[:idx] + strings.Replace(key[idx:], "/BILLING_PERIOD=", "/billing_period=", 1)
}

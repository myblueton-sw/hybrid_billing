package focusread

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

type Handoff struct {
	Workspace, Connection, Account, Period string
}
type receipt struct {
	Binding                     Handoff
	ARN, Bucket, Prefix, Export string
	Checked                     time.Time
	Data                        Result
}

var errHandoff = errors.New("AWS collection receipt unavailable")

func (b Handoff) location(secrets string) (string, Connection, error) {
	if CheckPeriod(b.Period) != nil || len(b.Account) != 12 || strings.Trim(b.Account, "0123456789") != "" {
		return "", Connection{}, errHandoff
	}
	c, err := LoadConnection(secrets, b.Workspace, b.Connection)
	if err != nil || !strings.HasPrefix(c.RoleARN, "arn:aws:iam::"+b.Account+":role/") {
		return "", Connection{}, errHandoff
	}
	return filepath.Join(secrets, b.Workspace, b.Connection+".aws-"), c, nil
}

func (s receipt) valid(b Handoff, c Connection) bool {
	return s.Binding == b && s.Bucket == c.Bucket && s.Export == c.Export && s.Prefix == c.Prefix && strings.HasPrefix(s.ARN, "arn:aws:bcm-data-exports:"+c.Region+":"+b.Account+":export/"+c.Export+"-") && s.Data.State == Complete && s.Data.Revision > 0 && len(s.Data.Files) > 0 && s.Data.Document == Document(c.Export, b.Period)
}

func (b Handoff) Publish(secrets string, req Request, r Result) error {
	base, c, err := b.location(secrets)
	s := receipt{b, req.ExpectedExportARN, req.Bucket, req.Prefix, req.Export, time.Now().UTC(), r}
	if err != nil || !s.valid(b, c) || b.Account != req.SubAccountID || req.Period != b.Period || req.Workspace != "aws-"+b.Account || req.Connection != "aws-focus" {
		return errHandoff
	}
	key, err := readPrivate(base + "key")
	if errors.Is(err, os.ErrNotExist) {
		key = make([]byte, 32)
		if _, err = rand.Read(key); err != nil {
			return errHandoff
		}
		f, e := os.OpenFile(base+"key", os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		if e != nil {
			return errHandoff
		}
		_, err = f.Write(key)
		err = errors.Join(err, f.Close())
	}
	if err != nil || len(key) != 32 {
		return errHandoff
	}
	raw, err := json.Marshal(s)
	if err != nil || len(raw)+sha256.Size > maxSecretBytes {
		return errHandoff
	}
	mac := hmac.New(sha256.New, key)
	mac.Write(raw)
	return writeBytes(filepath.Dir(base), base+b.Period, append(mac.Sum(nil), raw...))
}

func (b Handoff) Verify(ctx context.Context, secrets, downloads string, now time.Time, recheck bool) (Result, error) {
	base, c, err := b.location(secrets)
	if err != nil {
		return Result{}, errHandoff
	}
	key, err := readPrivate(base + "key")
	if err != nil || len(key) != 32 {
		return Result{}, errHandoff
	}
	data, err := readPrivate(base + b.Period)
	if err != nil || len(data) <= sha256.Size {
		return Result{}, errHandoff
	}
	mac := hmac.New(sha256.New, key)
	mac.Write(data[sha256.Size:])
	var s receipt
	if !hmac.Equal(data[:sha256.Size], mac.Sum(nil)) || json.Unmarshal(data[sha256.Size:], &s) != nil || !s.valid(b, c) || s.Checked.After(now) || now.Sub(s.Checked) > 20*time.Minute {
		return Result{}, errHandoff
	}
	req := Request{Workspace: "aws-" + b.Account, Connection: "aws-focus", Bucket: c.Bucket, Prefix: c.Prefix, Export: c.Export, Period: b.Period, Downloads: downloads, LogKey: key, ExpectedExportARN: s.ARN, SubAccountID: b.Account}
	dir := path.Join(req.Workspace, req.Connection, documentDir(c.Export, b.Period))
	r := s.Data
	r.Directory = path.Join(dir, strconv.Itoa(r.Revision))
	if recheck {
		if _, err = Costs(ctx, req, r); err != nil {
			return Result{}, errHandoff
		}
	}
	raw, err := readPrivate(filepath.Join(downloads, filepath.FromSlash(dir), ledgerName))
	var l ledger
	if err != nil || json.Unmarshal(raw, &l) != nil || len(l.Revisions) != r.Revision || l.Revisions[r.Revision-1] != (ledgerEntry{r.Revision, r.ExecutionID}) {
		return Result{}, errHandoff
	}
	return r, nil
}

package focusread

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"time"
)

type ConsoleCosts struct {
	Period   string        `json:"period"`
	Checked  time.Time     `json:"checked"`
	Revision int           `json:"revision"`
	Rows     int64         `json:"rows"`
	Services []ServiceCost `json:"services"`
}
type consoleReceipt struct {
	Workspace, Account, Export, Execution string
	Summary                               ConsoleCosts
}

func consoleKey(data string, create bool) ([]byte, error) {
	if !filepath.IsAbs(data) || checkDir("console", data, true) != nil {
		return nil, errHandoff
	}
	file := filepath.Join(data, "aws-console.key")
	key, e := readPrivate(file)
	if create && errors.Is(e, os.ErrNotExist) {
		key = make([]byte, 32)
		if _, e = rand.Read(key); e != nil {
			return nil, errHandoff
		}
		f, err := os.OpenFile(file, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		if err != nil {
			return nil, errHandoff
		}
		_, e = f.Write(key)
		e = errors.Join(e, f.Close())
	}
	if e != nil || len(key) != 32 {
		return nil, errHandoff
	}
	return key, nil
}

func PublishConsole(data, workspace string, req Request, r Result, rows []ServiceCost, now time.Time) error {
	if workspace == "" || req.Workspace != "aws-"+req.SubAccountID || req.Connection != "aws-focus" || r.State != Complete || r.Revision < 1 || r.Rows <= 0 || len(rows) < 2 || filepath.Clean(req.Downloads) != filepath.Join(filepath.Dir(data), "downloads") {
		return errHandoff
	}
	key, e := consoleKey(data, true)
	if e != nil {
		return errHandoff
	}
	v := consoleReceipt{workspace, req.SubAccountID, req.Export, r.ExecutionID, ConsoleCosts{req.Period, now.UTC(), r.Revision, r.Rows, rows}}
	b, e := json.Marshal(v)
	if e != nil || len(b)+sha256.Size > maxSecretBytes {
		return errHandoff
	}
	mac := hmac.New(sha256.New, key)
	mac.Write(b)
	return writeBytes(data, filepath.Join(data, "aws-console.json"), append(mac.Sum(nil), b...))
}

func ReadConsole(data, workspace, account string, now time.Time) (ConsoleCosts, error) {
	var empty ConsoleCosts
	key, e := consoleKey(data, false)
	if e != nil {
		return empty, errHandoff
	}
	raw, e := readPrivate(filepath.Join(data, "aws-console.json"))
	if e != nil || len(raw) <= sha256.Size {
		return empty, errHandoff
	}
	mac := hmac.New(sha256.New, key)
	mac.Write(raw[sha256.Size:])
	if !hmac.Equal(mac.Sum(nil), raw[:sha256.Size]) {
		return empty, errHandoff
	}
	var v consoleReceipt
	if json.Unmarshal(raw[sha256.Size:], &v) != nil || v.Workspace != workspace || v.Account != account || len(account) != 12 || strings.Trim(account, "0123456789") != "" {
		return empty, errHandoff
	}
	s := v.Summary
	if s.Period != now.UTC().Format("2006-01") || s.Checked.After(now) || now.Sub(s.Checked) > 20*time.Minute || s.Revision < 1 || s.Rows < 1 || len(s.Services) < 2 {
		return empty, errHandoff
	}
	ledgerFile := filepath.Join(filepath.Dir(data), "downloads", "aws-"+account, "aws-focus", documentDir(v.Export, s.Period), ledgerName)
	b, e := readPrivate(ledgerFile)
	var l ledger
	if e != nil || json.Unmarshal(b, &l) != nil || len(l.Revisions) != s.Revision || l.Revisions[s.Revision-1] != (ledgerEntry{s.Revision, v.Execution}) {
		return empty, errHandoff
	}
	return s, nil
}

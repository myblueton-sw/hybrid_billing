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

const maxConsoleBytes = 1 << 20

type consoleHistory struct {
	Summary   ConsoleCosts
	Execution string
}
type consoleReceipt struct {
	Workspace, Account, Export, Execution string
	Summary                               ConsoleCosts
	Parts                                 []File           `json:"parts,omitempty"`
	History                               []consoleHistory `json:"history,omitempty"`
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

type PriorConsole struct {
	Request  Request
	Result   Result
	Services []ServiceCost
}

func PublishConsole(data, workspace string, req Request, r Result, rows []ServiceCost, now time.Time) error {
	return PublishConsoleMonths(data, workspace, req, r, rows, now, nil)
}

func PublishConsoleMonths(data, workspace string, req Request, r Result, rows []ServiceCost, now time.Time, history []PriorConsole) error {
	if len(history) > 13 || req.Period != now.UTC().Format("2006-01") {
		return errHandoff
	}
	if workspace == "" || req.Workspace != "aws-"+req.SubAccountID || req.Connection != "aws-focus" || filepath.Clean(req.Downloads) != filepath.Join(filepath.Dir(data), "downloads") {
		return errHandoff
	}
	summary := func(q Request, result Result, costs []ServiceCost) (ConsoleCosts, bool) {
		if q.SubAccountID != req.SubAccountID || q.Workspace != req.Workspace || q.Connection != req.Connection || q.Export != req.Export || q.ExpectedExportARN != req.ExpectedExportARN || filepath.Clean(q.Downloads) != filepath.Clean(req.Downloads) || result.State != Complete || result.Revision < 1 || result.Rows <= 0 || len(costs) < 2 || result.ExecutionID == "" {
			return ConsoleCosts{}, false
		}
		return ConsoleCosts{q.Period, now.UTC(), result.Revision, result.Rows, costs}, true
	}
	current, ok := summary(req, r, rows)
	if !ok {
		return errHandoff
	}
	v := consoleReceipt{Workspace: workspace, Account: req.SubAccountID, Export: req.Export, Execution: r.ExecutionID, Summary: current, Parts: r.Files}
	seen := map[string]bool{}
	for _, h := range history {
		m := h.Request.Period
		prior, valid := summary(h.Request, h.Result, h.Services)
		if _, err := time.Parse("2006-01", m); err != nil || m >= req.Period || seen[m] || !valid {
			return errHandoff
		}
		seen[m] = true
		v.History = append(v.History, consoleHistory{prior, h.Result.ExecutionID})
	}
	key, e := consoleKey(data, true)
	if e != nil {
		return errHandoff
	}
	b, e := json.Marshal(v)
	if e != nil || len(b)+sha256.Size > maxConsoleBytes {
		return errHandoff
	}
	mac := hmac.New(sha256.New, key)
	mac.Write(b)
	return writeBytes(data, filepath.Join(data, "aws-console.json"), append(mac.Sum(nil), b...))
}

func ReadConsole(data, workspace, account string, now time.Time) (ConsoleCosts, error) {
	v, e := readConsoleReceipt(data, workspace, account, now)
	return v.Summary, e
}

func ReadConsoleMonths(data, workspace, account string, now time.Time) ([]ConsoleCosts, error) {
	v, e := readConsoleReceipt(data, workspace, account, now)
	if e != nil || len(v.History) > 13 {
		return nil, errHandoff
	}
	out := []ConsoleCosts{v.Summary}
	seen := map[string]bool{}
	for _, prev := range v.History {
		m := prev.Summary.Period
		if _, err := time.Parse("2006-01", m); err != nil || m >= v.Summary.Period || seen[m] {
			return nil, errHandoff
		}
		if !prev.Summary.Checked.Equal(v.Summary.Checked) || !latestConsole(data, account, v.Export, prev.Execution, prev.Summary) {
			return nil, errHandoff
		}
		seen[m] = true
		out = append(out, prev.Summary)
	}
	return out, nil
}

func readConsoleReceipt(data, workspace, account string, now time.Time) (consoleReceipt, error) {
	var empty consoleReceipt
	key, e := consoleKey(data, false)
	if e != nil {
		return empty, errHandoff
	}
	raw, e := readPrivateLimit(filepath.Join(data, "aws-console.json"), maxConsoleBytes)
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
	if s.Period != now.UTC().Format("2006-01") || s.Checked.After(now) || now.Sub(s.Checked) > 20*time.Minute || !latestConsole(data, account, v.Export, v.Execution, s) {
		return empty, errHandoff
	}
	return v, nil
}
func latestConsole(data, account, export, execution string, s ConsoleCosts) bool {
	if s.Revision < 1 || s.Rows < 1 || len(s.Services) < 2 || execution == "" {
		return false
	}
	ledgerFile := filepath.Join(filepath.Dir(data), "downloads", "aws-"+account, "aws-focus", documentDir(export, s.Period), ledgerName)
	b, e := readPrivate(ledgerFile)
	var l ledger
	return e == nil && json.Unmarshal(b, &l) == nil && len(l.Revisions) == s.Revision && l.Revisions[s.Revision-1] == (ledgerEntry{s.Revision, execution})
}

package main

import (
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net/mail"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"
	"unicode"
)

type party struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Alias string `json:"alias"`
}
type agreement struct {
	ID       string `json:"id"`
	Customer string `json:"customer"`
	Name     string `json:"name"`
	Start    string `json:"start"`
	End      string `json:"end"`
	Currency string `json:"currency"`
	Price    string `json:"price"`
}
type invoiceDraft struct {
	ID       string    `json:"id"`
	Contract string    `json:"contract"`
	Period   string    `json:"period"`
	Created  time.Time `json:"created"`
}
type inviteRecord struct {
	ID    string    `json:"id"`
	Email string    `json:"email"`
	Draft string    `json:"draft"`
	State string    `json:"state"`
	Until time.Time `json:"until"`
}
type books struct {
	Revision  int            `json:"revision"`
	Customers []party        `json:"customers"`
	Contracts []agreement    `json:"contracts"`
	Drafts    []invoiceDraft `json:"drafts"`
	Invites   []inviteRecord `json:"invites"`
}
type journal struct {
	Settlements map[string][]internalMonth `json:",omitempty"`
	Catalog     catalog
	Binding     string
	Book        books
	Digests     map[string]string
	Sources     []subscription
}
type workspace struct {
	fenced                bool
	mu                    sync.Mutex
	dir, primary, binding string
	db                    journal
	choices               map[string]candidate
	collecting            map[string]bool
	check                 func(string, string, string) bool
	poll                  func(subscription, time.Time) (cloudMonth, error)
}
type action struct {
	Source, Snapshot, Center, Owner, Target, Reason, Mode                                                string
	Op, Name, Alias, Customer, Price, Currency, Start, End, Contract, Period, Draft, Email, ID, Provider string
	Revision                                                                                             int
}

func nonce() string {
	var b [32]byte
	if _, err := rand.Read(b[:]); err != nil {
		panic(err)
	}
	return base64.RawURLEncoding.EncodeToString(b[:])
}
func protectDir(path string) error {
	if e := os.Mkdir(path, 0700); e != nil && !os.IsExist(e) {
		return e
	}
	st, e := os.Lstat(path)
	if e != nil || !st.IsDir() || st.Mode().Perm() != 0700 {
		return unsafeScope
	}
	return nil
}
func readRecord(path string, limit int64, dst any) error {
	st, e := os.Lstat(path)
	if e != nil {
		return e
	}
	if !st.Mode().IsRegular() || st.Mode().Perm() != 0600 || st.Size() > limit {
		return unsafeScope
	}
	b, e := os.ReadFile(path)
	if e != nil {
		return e
	}
	return json.Unmarshal(b, dst)
}

var uncertain = errors.New("directory sync failed")

func atomicRecord(dir, name string, b []byte) error {
	f, e := os.CreateTemp(dir, ".change-")
	if e != nil {
		return e
	}
	defer os.Remove(f.Name())
	_, e = f.Write(b)
	if e == nil {
		e = f.Sync()
	}
	e = errors.Join(e, f.Close())
	if e != nil {
		return e
	}
	if e = os.Rename(f.Name(), filepath.Join(dir, name)); e != nil {
		return e
	}
	d, e := os.Open(dir)
	if e != nil {
		return uncertain
	}
	defer d.Close()
	if d.Sync() != nil {
		return uncertain
	}
	return nil
}
func openWorkspace(dir, account, binding string) (*workspace, error) {
	if e := protectDir(dir); e != nil {
		return nil, e
	}
	w := &workspace{dir: dir, primary: account, binding: binding, choices: map[string]candidate{}, collecting: map[string]bool{}}
	err := readRecord(filepath.Join(dir, "records.json"), 16<<20, &w.db)
	if os.IsNotExist(err) {
		w.db = journal{Binding: binding, Digests: map[string]string{}, Book: books{Customers: []party{}, Contracts: []agreement{}, Drafts: []invoiceDraft{}, Invites: []inviteRecord{}}}
	} else if err != nil || w.db.Binding != binding || w.db.Digests == nil || w.db.Book.Customers == nil || w.db.Book.Contracts == nil || w.db.Book.Drafts == nil || w.db.Book.Invites == nil {
		return nil, unsafeScope
	}
	return w, nil
}
func (w *workspace) clone() journal {
	b, _ := json.Marshal(w.db)
	var d journal
	if json.Unmarshal(b, &d) != nil {
		panic("invalid journal")
	}
	return d
}
func (w *workspace) commit(d journal) error {
	b, e := json.Marshal(d)
	if w.fenced || e != nil || len(b) > 16<<20 || d.Binding != w.binding {
		return unsafeScope
	}
	if e = atomicRecord(w.dir, "records.json", b); e != nil {
		if errors.Is(e, uncertain) {
			w.fenced = true
		}
		return e
	}
	w.db = d
	return nil
}

var moneyPattern = regexp.MustCompile(`^(0|[1-9][0-9]{0,14})(\.[0-9]{1,2})?$`)

func goodMonth(v string) bool { _, e := time.Parse("2006-01", v); return e == nil && v >= "1000-01" }
func label(v string, max int) bool {
	return len([]rune(v)) <= max && v == strings.Join(strings.Fields(v), " ") && !strings.ContainsFunc(v, func(c rune) bool { return unicode.IsControl(c) || unicode.Is(unicode.Cf, c) })
}
func (w *workspace) apply(a action, now time.Time) (string, string) {
	if w.db.Book.Revision != a.Revision {
		return "", "conflict"
	}
	d := w.clone()
	b := &d.Book
	id := nonce()
	link := ""
	switch a.Op {
	case "customer":
		if a.Name == "" || !label(a.Name, 96) || !label(a.Alias, 64) {
			return "", "invalid"
		}
		for _, p := range b.Customers {
			if p.Name == a.Name && p.Alias == a.Alias {
				return "", "duplicate"
			}
		}
		b.Customers = append([]party{{id, a.Name, a.Alias}}, b.Customers...)
	case "contract":
		if a.Name == "" || !label(a.Name, 96) || !goodMonth(a.Start) || a.End != "" && (!goodMonth(a.End) || a.End < a.Start) || !moneyPattern.MatchString(a.Price) || strings.Trim(a.Price, "0.") == "" || !(a.Currency == "USD" || a.Currency == "EUR" || a.Currency == "KRW" && !strings.Contains(a.Price, ".")) {
			return "", "invalid"
		}
		found := false
		for _, p := range b.Customers {
			if p.ID == a.Customer {
				found = true
			}
		}
		if !found {
			return "", "invalid"
		}
		for _, c := range b.Contracts {
			if c.Customer == a.Customer && c.Name == a.Name {
				return "", "duplicate"
			}
		}
		b.Contracts = append([]agreement{{id, a.Customer, a.Name, a.Start, a.End, a.Currency, a.Price}}, b.Contracts...)
	case "draft":
		found := false
		for _, c := range b.Contracts {
			if c.ID == a.Contract && goodMonth(a.Period) && c.Start <= a.Period && (c.End == "" || a.Period <= c.End) {
				found = true
			}
		}
		if !found {
			return "", "invalid"
		}
		for _, x := range b.Drafts {
			if x.Contract == a.Contract && x.Period == a.Period {
				return "", "duplicate"
			}
		}
		b.Drafts = append([]invoiceDraft{{id, a.Contract, a.Period, now}}, b.Drafts...)
	case "invite":
		addr, e := mail.ParseAddress(a.Email)
		if e != nil || addr.Address != a.Email || len(a.Email) > 254 || !label(a.Email, 254) {
			return "", "invalid"
		}
		found := false
		for _, x := range b.Drafts {
			if x.ID == a.Draft {
				found = true
			}
		}
		if !found {
			return "", "invalid"
		}
		for _, i := range b.Invites {
			if i.Draft == a.Draft && strings.EqualFold(i.Email, a.Email) && i.State != "revoked" && i.Until.After(now) {
				return "", "duplicate"
			}
		}
		link = nonce()
		d.Digests[id] = hashBytes([]byte(link))
		b.Invites = append([]inviteRecord{{id, a.Email, a.Draft, "pending", now.Add(24 * time.Hour)}}, b.Invites...)
	case "revoke":
		found := false
		for i, x := range b.Invites {
			if x.ID == a.ID && x.State != "revoked" {
				b.Invites[i].State = "revoked"
				delete(d.Digests, x.ID)
				found = true
			}
		}
		if !found {
			return "", "invalid"
		}
	case "connect", "pause", "resume", "refresh":
		if code := w.changeSource(&d, a, now); code != "" {
			return "", code
		}
	default:
		return "", "invalid"
	}
	b.Revision++
	if w.commit(d) != nil {
		return "", "storage"
	}
	return link, ""
}
func decodeAction(r io.Reader, a *action) bool {
	d := json.NewDecoder(r)
	d.DisallowUnknownFields()
	return d.Decode(a) == nil && d.Decode(&struct{}{}) == io.EOF
}

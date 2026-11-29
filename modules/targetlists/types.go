package targetlists

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

var (
	ErrInvalid  = errors.New("request is incomplete or malformed")
	ErrNotFound = errors.New("target list does not exist here")
	ErrChanged  = errors.New("target list changed since the given digest")
	ErrTooMany  = errors.New("target list exceeds its target limit")
	ErrEmpty    = errors.New("target list would have no targets")
	ErrOpen     = errors.New("owner has the maximum number of open target lists")
	ErrCapacity = errors.New("installation target capacity is reserved")
)

const (
	Prefix       = "tl-"
	Open         = "open"
	Used         = "used"
	Discarded    = "discarded"
	ReasonUser   = "user"
	maxIDBytes   = 128
	maxTermBytes = 512
)

type Limits struct {
	MaxTargets int
	MaxChange  int
	OpenPer    int
	Capacity   int
	Lifetime   time.Duration
}

func (l Limits) valid() bool {
	return l.MaxTargets > 0 && l.MaxChange > 0 && l.OpenPer > 0 && l.Capacity >= l.MaxTargets && l.Lifetime > 0
}

type Term struct {
	Key   string
	Value string
}

type Fix struct {
	Area      string
	Workspace string
	Owner     string
	Filter    []Term
	Basis     string
	Revision  string
	Targets   []string
	FixedAt   time.Time
	Bound     int
}

type View struct {
	ID        string
	Area      string
	Workspace string
	Owner     string
	Filter    []Term
	Basis     string
	Revision  string
	Matched   int
	Excluded  int
	Digest    string
	State     string
	FixedAt   time.Time
	ExpiresAt time.Time
}

type Target struct {
	ID     string
	Reason string
}

func validID(id string) bool {
	if id == "" || len(id) > maxIDBytes {
		return false
	}
	for index := 0; index < len(id); index++ {
		c := id[index]
		if !(c >= 'A' && c <= 'Z' || c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || c == '.' || c == '_' || c == ':' || c == '-') {
			return false
		}
	}
	return true
}

func validTerms(terms []Term) bool {
	for i, term := range terms {
		if !validID(term.Key) || term.Value == "" || len(term.Value) > maxTermBytes || !utf8.ValidString(term.Value) || i > 0 && terms[i-1].Key >= term.Key {
			return false
		}
	}
	return true
}

func ListID(n uint64) string { return Prefix + strconv.FormatUint(n, 10) }

func numberOf(id string) (uint64, bool) {
	rest, ok := strings.CutPrefix(id, Prefix)
	if !ok || rest == "" || rest[0] == '0' {
		return 0, false
	}
	n, err := strconv.ParseUint(rest, 10, 64)
	if err != nil || ListID(n) != id {
		return 0, false
	}
	return n, true
}

func field(b *strings.Builder, part string) {
	b.WriteString(strconv.Itoa(len(part)))
	b.WriteByte(':')
	b.WriteString(part)
}

func digestOf(v View, targets []string, excluded map[string]string) string {
	var b strings.Builder
	for _, part := range []string{"target-list-1", v.ID, v.Area, v.Workspace, v.Owner, v.Basis, v.Revision, strconv.Itoa(len(v.Filter)), strconv.Itoa(len(targets))} {
		field(&b, part)
	}
	for _, term := range v.Filter {
		field(&b, term.Key)
		field(&b, term.Value)
	}
	for _, id := range targets {
		field(&b, id)
		field(&b, excluded[id])
	}
	sum := sha256.Sum256([]byte(b.String()))
	return hex.EncodeToString(sum[:])
}

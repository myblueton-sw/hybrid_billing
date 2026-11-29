package customeraccess

import (
	"context"
	"errors"
	"strings"
	"time"
	"unicode"

	"github.com/myblueton-sw/hybrid_billing/modules/customeraccess/internal/seal"
)

var (
	ErrDenied        = errors.New("access denied")
	ErrUnavailable   = errors.New("query unavailable")
	ErrInvalidPolicy = errors.New("invalid authority configuration")
	ErrConflict      = errors.New("authority version conflict")
)

const kindHuman = "human"

type Action string

const (
	UsageRead   Action = "usage.read"
	UsageExport Action = "usage.export"
)

type Scope struct {
	CompanyID string
	TenantID  string
}

type Company struct {
	ID     string
	Active bool
}

type Tenant struct {
	ID        string
	CompanyID string
	Active    bool
}

type Grant struct {
	Scope     Scope
	Action    Action
	Fields    []string
	ExpiresAt time.Time
}

type SubjectSource interface {
	Subject(id string) (kind string, active bool, epoch uint64, ok bool)
	Member(workspace, id string) (joined uint64, ok bool)
	Generation() uint64
	Key() seal.Key
}

type Admitted struct {
	installation string
	workspace    string
	subject      string
	epoch        uint64
	validUntil   time.Time
	seal         seal.Seal
	recheck      func() error
}

func Admit(token seal.Seal, installation, workspace, subject string, epoch uint64, validUntil time.Time, recheck func() error) (Admitted, error) {
	if !token.Valid() || recheck == nil {
		return Admitted{}, ErrDenied
	}
	return Admitted{installation: installation, workspace: workspace, subject: subject, epoch: epoch, validUntil: validUntil, seal: token, recheck: recheck}, nil
}

func (a Admitted) Installation() string  { return a.installation }
func (a Admitted) Workspace() string     { return a.workspace }
func (a Admitted) Subject() string       { return a.subject }
func (a Admitted) Epoch() uint64         { return a.epoch }
func (a Admitted) ValidUntil() time.Time { return a.validUntil }

func (a Admitted) confirm() error {
	if !a.seal.Valid() || a.recheck == nil || a.recheck() != nil {
		return ErrDenied
	}
	return nil
}

type Selection struct {
	Scopes []Scope
	Fields []string
	Limit  int
}

type Row struct {
	Scope  Scope
	ID     string
	Values map[string]string
}

type Limits struct {
	MaxRows   int
	MaxScopes int
	MaxFields int
}

type AdmitFunc func(context.Context) (Admitted, error)
type ReadFunc func(context.Context, Selection) ([]Row, error)

func validID(value string) bool {
	if value == "" || len(value) > 256 || strings.TrimSpace(value) != value || strings.Contains(value, "*") {
		return false
	}
	for _, r := range value {
		if unicode.IsControl(r) || r == unicode.ReplacementChar {
			return false
		}
	}
	return true
}

func copySelection(in Selection) Selection {
	return Selection{Scopes: append([]Scope(nil), in.Scopes...), Fields: append([]string(nil), in.Fields...), Limit: in.Limit}
}

package setupstore

import (
	"errors"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/myblueton-sw/hybrid_billing/modules/onboarding/cloudsetup"
	contracts "github.com/myblueton-sw/hybrid_billing/packages/contracts/onboarding"
)

const (
	StateOpen    = "open"
	StateRetired = "retired"

	KindStart  = "start"
	KindAnswer = "answer"
	KindExit   = "exit"
	KindRetire = "retire"

	ExitUseDetected = "use_detected"
	ExitGoBack      = "go_back"

	MaxSetups     = 1000
	MaxAnswers    = 64
	labelDigitRun = 12
	MaxFacts      = 16
	MaxValues     = 8
	MaxLabel      = 80

	AccountID = "aws_account_id"

	idPrefix = "setup-"
)

var (
	ErrInvalid  = errors.New("the setup request is malformed")
	ErrNotFound = errors.New("no such setup in this workspace")
	ErrStale    = errors.New("the setup changed since it was read")
	ErrStage    = errors.New("the setup is not in a stage that allows this")
	ErrLimit    = errors.New("the workspace holds the most setups allowed")
	ErrReplay   = errors.New("the operation does not continue the stored setup")
)

var (
	valueFormats = map[string]*regexp.Regexp{AccountID: regexp.MustCompile(`^[0-9]{12}$`)}
	keyPattern   = regexp.MustCompile(`^[a-z][a-z0-9_]*(\.[a-z][a-z0-9_]*)*$`)
	localPattern = regexp.MustCompile(`^[a-z][a-z0-9_]*$`)
)

type InvalidError struct{ Field string }

func (e *InvalidError) Error() string { return "invalid " + e.Field }

func (e *InvalidError) Is(target error) bool { return target == ErrInvalid }

func invalid(field string) error { return &InvalidError{Field: field} }

type Setup struct {
	Workspace   string
	ID          string
	Cloud       string
	Label       string
	CreatedBy   string
	CreatedAt   time.Time
	Answers     map[string]string
	Facts       map[string]string
	Values      map[string]string
	RulesSchema int
	RulesDigest string
	Seq         uint64
	State       string
}

type Op struct {
	Kind        string            `json:"kind"`
	At          time.Time         `json:"at"`
	Workspace   string            `json:"workspace"`
	Setup       string            `json:"setup"`
	Seq         uint64            `json:"seq"`
	Actor       string            `json:"actor"`
	Cloud       string            `json:"cloud,omitempty"`
	Label       string            `json:"label,omitempty"`
	Answers     map[string]string `json:"answers,omitempty"`
	Facts       map[string]string `json:"facts,omitempty"`
	Values      map[string]string `json:"values,omitempty"`
	RulesSchema int               `json:"rules_schema,omitempty"`
	RulesDigest string            `json:"rules_digest,omitempty"`
}

type space struct {
	setups map[string]*Setup
	order  []string
	next   uint64
}

type Store struct {
	rules  *cloudsetup.Rules
	schema int
	digest string
	spaces map[string]*space
}

func New(rules *cloudsetup.Rules, schema int, digest string) (*Store, error) {
	if rules == nil || schema <= 0 || digest == "" {
		return nil, ErrInvalid
	}
	return &Store{rules: rules, schema: schema, digest: digest, spaces: map[string]*space{}}, nil
}

func Embedded() (*Store, error) {
	rules, err := cloudsetup.Embedded()
	if err != nil {
		return nil, err
	}
	return New(rules, contracts.RulesSchema, contracts.RulesDigest)
}

func (st *Store) Clouds() []string {
	out := make([]string, 0, len(st.rules.Clouds))
	for id := range st.rules.Clouds {
		out = append(out, id)
	}
	sort.Strings(out)
	return out
}

func (st *Store) Digest() string { return st.digest }

func validLabel(label string) bool {
	n := utf8.RuneCountInString(label)
	if n < 1 || n > MaxLabel || !utf8.ValidString(label) || strings.TrimSpace(label) != label {
		return false
	}
	digits := 0
	for _, r := range label {
		if unicode.IsControl(r) || unicode.Is(unicode.Cf, r) {
			return false
		}
		switch {
		case unicode.Is(unicode.Nd, r):
			digits++
			if digits >= labelDigitRun {
				return false
			}
		case unicode.IsSpace(r) || r == '-':
		default:
			digits = 0
		}
	}
	return true
}

func validValues(values map[string]string) bool {
	if len(values) > MaxValues {
		return false
	}
	for name, value := range values {
		format, known := valueFormats[name]
		if !known || !format.MatchString(value) {
			return false
		}
	}
	return true
}

func validPairs(pairs map[string]string, most int) bool {
	if len(pairs) > most {
		return false
	}
	for key, value := range pairs {
		if !keyPattern.MatchString(key) || !localPattern.MatchString(value) {
			return false
		}
	}
	return true
}

func number(id string) (uint64, bool) {
	text, ok := strings.CutPrefix(id, idPrefix)
	if !ok || text == "" || text[0] == '0' {
		return 0, false
	}
	n, err := strconv.ParseUint(text, 10, 64)
	return n, err == nil
}

func (st *Store) space(workspace string) *space {
	sp := st.spaces[workspace]
	if sp == nil {
		sp = &space{setups: map[string]*Setup{}}
		st.spaces[workspace] = sp
	}
	return sp
}

func (st *Store) find(workspace, id string) (*Setup, bool) {
	sp := st.spaces[workspace]
	if sp == nil {
		return nil, false
	}
	s, ok := sp.setups[id]
	return s, ok
}

func copyMap(in map[string]string) map[string]string {
	out := make(map[string]string, len(in))
	for k, v := range in {
		out[k] = v
	}
	return out
}

func (s *Setup) clone() Setup {
	out := *s
	out.Answers, out.Facts, out.Values = copyMap(s.Answers), copyMap(s.Facts), copyMap(s.Values)
	return out
}

func (st *Store) Has(workspace, id string) bool {
	_, ok := st.find(workspace, id)
	return ok
}

func (st *Store) Get(workspace, id string) (Setup, bool) {
	s, ok := st.find(workspace, id)
	if !ok {
		return Setup{}, false
	}
	return s.clone(), true
}

func (st *Store) List(workspace string) []Setup {
	sp := st.spaces[workspace]
	if sp == nil {
		return []Setup{}
	}
	out := make([]Setup, 0, len(sp.order))
	for _, id := range sp.order {
		out = append(out, sp.setups[id].clone())
	}
	return out
}

func (st *Store) Apply(op Op) error {
	if op.At.IsZero() || op.Workspace == "" || op.Actor == "" {
		return ErrReplay
	}
	if op.Kind == KindStart {
		return st.applyStart(op)
	}
	s, ok := st.find(op.Workspace, op.Setup)
	if !ok || s.State != StateOpen || op.Seq != s.Seq+1 || op.Cloud != "" || op.Label != "" {
		return ErrReplay
	}
	switch op.Kind {
	case KindAnswer, KindExit:
		if !validPairs(op.Answers, MaxAnswers) || !validPairs(op.Facts, MaxFacts) || !validValues(op.Values) || op.RulesSchema <= 0 || op.RulesDigest == "" {
			return ErrReplay
		}
		s.Answers, s.Facts, s.Values = copyMap(op.Answers), copyMap(op.Facts), copyMap(op.Values)
		s.RulesSchema, s.RulesDigest = op.RulesSchema, op.RulesDigest
	case KindRetire:
		if len(op.Answers)+len(op.Facts)+len(op.Values) != 0 || op.RulesSchema != 0 || op.RulesDigest != "" {
			return ErrReplay
		}
		s.State = StateRetired
	default:
		return ErrReplay
	}
	s.Seq = op.Seq
	return nil
}

func (st *Store) applyStart(op Op) error {
	sp := st.spaces[op.Workspace]
	next, count := uint64(1), 0
	if sp != nil {
		next, count = sp.next+1, len(sp.order)
	}
	n, ok := number(op.Setup)
	if !ok || n != next || count >= MaxSetups || op.Seq != 1 || !localPattern.MatchString(op.Cloud) || !validLabel(op.Label) ||
		op.RulesSchema <= 0 || op.RulesDigest == "" || len(op.Answers)+len(op.Facts)+len(op.Values) != 0 {
		return ErrReplay
	}
	sp = st.space(op.Workspace)
	sp.next = n
	sp.order = append(sp.order, op.Setup)
	sp.setups[op.Setup] = &Setup{Workspace: op.Workspace, ID: op.Setup, Cloud: op.Cloud, Label: op.Label, CreatedBy: op.Actor, CreatedAt: op.At,
		Answers: map[string]string{}, Facts: map[string]string{}, Values: map[string]string{}, RulesSchema: op.RulesSchema, RulesDigest: op.RulesDigest,
		Seq: 1, State: StateOpen}
	return nil
}

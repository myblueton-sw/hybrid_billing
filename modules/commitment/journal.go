package commitment

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"reflect"
	"sort"
	"strings"
	"time"
)

var (
	ErrJournal     = errors.New("the commitment journal failed, so the registry takes no more writes")
	ErrNotRecorded = errors.New("the recorder refused the write before recording it")
	ErrConfig      = errors.New("the commitment journal does not replay under these limits or breaks a stored invariant")
)

const (
	OpCommitment        = "commitment"
	OpVersion           = "version"
	OpVersionApproval   = "version_approval"
	OpVersionWithdrawal = "version_withdrawal"
	OpPeriod            = "period"
	OpSeal              = "seal"
	OpInput             = "input"
	OpInputApproval     = "input_approval"
	OpInputRejection    = "input_rejection"
	OpInputWithdrawal   = "input_withdrawal"
	OpRecovery          = "recovery"
	OpRecoveryApproval  = "recovery_approval"
	OpRecoveryReversal  = "recovery_reversal"
	OpReversalApproval  = "reversal_approval"
	OpDismissal         = "dismissal"
	OpDismissalApproval = "dismissal_approval"
	OpSnapshotPrepare   = "snapshot_prepare"
	OpSnapshotRelease   = "snapshot_release"
	OpSnapshotWithdraw  = "snapshot_withdraw"
	OpRestale           = "restale"
	OpPart              = "part"
	PartSize            = 250

	portRights       = "rights"
	portAccounts     = "accounts"
	portCompleteness = "completeness"
	portReconcile    = "reconcile"
	portUsage        = "usage"
)

type CommitmentRecord struct {
	ID           string `json:"id"`
	Provider     string `json:"provider"`
	PayerAccount string `json:"payer_account"`
	Kind         string `json:"kind"`
	Currency     string `json:"currency"`
	First        string `json:"first"`
	Last         string `json:"last"`
	Payment      string `json:"payment"`
	Prepaid      string `json:"prepaid"`
	Quantum      string `json:"quantum"`
	Recovery     string `json:"recovery"`
}

type VersionRecord struct {
	Number   int    `json:"number"`
	From     string `json:"from"`
	Payer    string `json:"payer"`
	Scope    string `json:"scope"`
	End      string `json:"end"`
	State    string `json:"state"`
	Exchange string `json:"exchange,omitzero"`
	Author   string `json:"author"`
}

type SourceRecord struct {
	CountKey string `json:"count_key"`
	Run      string `json:"run"`
	Manifest string `json:"manifest"`
}

type FactsRecord struct {
	Recurring string       `json:"recurring"`
	Amortized string       `json:"amortized"`
	Remaining string       `json:"remaining,omitzero"`
	Source    SourceRecord `json:"source,omitzero"`
}

type LineRecord struct {
	Source     string `json:"source"`
	Kind       string `json:"kind"`
	Commitment string `json:"commitment"`
	Account    string `json:"account,omitzero"`
	Recurring  string `json:"recurring"`
	Amortized  string `json:"amortized"`
	List       string `json:"list,omitzero"`
	Usage      string `json:"usage,omitzero"`
}

type AdjustmentRecord struct {
	Source      string `json:"source"`
	Kind        string `json:"kind"`
	Part        string `json:"part"`
	Amount      string `json:"amount"`
	Line        string `json:"line,omitzero"`
	Counterpart string `json:"counterpart,omitzero"`
}

type AttributionRecord struct {
	ID      string `json:"id"`
	Version string `json:"version"`
}

type AllocationRecord struct {
	ID             string `json:"id"`
	Version        string `json:"version"`
	Bearing        string `json:"bearing"`
	Customer       string `json:"customer,omitzero"`
	CreditCustomer string `json:"credit_customer,omitzero"`
}

type InputRecord struct {
	Kind        string            `json:"kind"`
	Provider    string            `json:"provider"`
	Payer       string            `json:"payer"`
	Number      int               `json:"number"`
	From        string            `json:"from"`
	To          string            `json:"to"`
	Attribution AttributionRecord `json:"attribution,omitzero"`
	Allocation  AllocationRecord  `json:"allocation,omitzero"`
	Author      string            `json:"author"`
	Supersedes  int               `json:"supersedes,omitzero"`
}

type MappingRecord struct {
	Account  string `json:"account"`
	Customer string `json:"customer"`
}

type SaleRecord struct {
	Customer    string `json:"customer"`
	ID          string `json:"id"`
	Version     string `json:"version"`
	Method      string `json:"method"`
	Fee         string `json:"fee,omitzero"`
	FeeOnUnused bool   `json:"fee_on_unused,omitzero"`
	Share       string `json:"share,omitzero"`
	Mode        string `json:"mode,omitzero"`
}

type EvidenceRecord struct {
	Kind      string `json:"kind"`
	Reference string `json:"reference"`
}

type EntryRecord struct {
	ID       string         `json:"id"`
	Customer string         `json:"customer"`
	Amount   string         `json:"amount"`
	Currency string         `json:"currency"`
	Evidence EvidenceRecord `json:"evidence"`
}

type DismissalRecord struct {
	Provider string `json:"provider"`
	Payer    string `json:"payer"`
	Month    string `json:"month"`
	Finding  string `json:"finding"`
	Key      string `json:"key"`
	Code     string `json:"code"`
	AssignTo string `json:"assign_to,omitzero"`
	Author   string `json:"author"`
}

type KeyRecord struct {
	Provider string `json:"provider"`
	Payer    string `json:"payer"`
	Month    string `json:"month"`
}

type AnswerRecord struct {
	Port      string   `json:"port"`
	Args      []string `json:"args"`
	Held      bool     `json:"held,omitzero"`
	Customer  string   `json:"customer,omitzero"`
	Found     bool     `json:"found,omitzero"`
	Counted   bool     `json:"counted,omitzero"`
	Usable    bool     `json:"usable,omitzero"`
	Ready     bool     `json:"ready,omitzero"`
	CountKey  string   `json:"count_key,omitzero"`
	Run       string   `json:"run,omitzero"`
	Manifest  string   `json:"manifest,omitzero"`
	Truncated bool     `json:"truncated,omitzero"`
}

type RunRecord struct {
	ID      string `json:"id"`
	Verdict string `json:"verdict"`
}

type PurchaseRecord struct {
	Category string `json:"category"`
	Amount   string `json:"amount"`
	Currency string `json:"currency"`
}

type RowRecord struct {
	Key        string `json:"key"`
	ListCost   string `json:"list_cost,omitzero"`
	Commitment string `json:"commitment,omitzero"`
}

type PartLine struct {
	Line       *LineRecord       `json:"line,omitzero"`
	Adjustment *AdjustmentRecord `json:"adjustment,omitzero"`
	Account    string            `json:"account,omitzero"`
	Recovered  string            `json:"recovered,omitzero"`
	Mapping    *MappingRecord    `json:"mapping,omitzero"`
	Sale       *SaleRecord       `json:"sale,omitzero"`
	Answer     *AnswerRecord     `json:"answer,omitzero"`
	Run        *RunRecord        `json:"run,omitzero"`
	Purchase   *PurchaseRecord   `json:"purchase,omitzero"`
	Row        *RowRecord        `json:"row,omitzero"`
	Stale      *KeyRecord        `json:"stale,omitzero"`
}

type Part struct {
	Index int        `json:"index"`
	Lines []PartLine `json:"lines"`
}

type ResultRecord struct {
	Digest  string   `json:"digest,omitzero"`
	State   string   `json:"state,omitzero"`
	Reasons []string `json:"reasons,omitzero"`
}

type Op struct {
	Kind            string            `json:"kind"`
	At              time.Time         `json:"at"`
	Workspace       string            `json:"workspace"`
	Actor           string            `json:"actor"`
	ID              string            `json:"id,omitzero"`
	Month           string            `json:"month,omitzero"`
	Number          int               `json:"number,omitzero"`
	InputKind       string            `json:"input_kind,omitzero"`
	Provider        string            `json:"provider,omitzero"`
	Payer           string            `json:"payer,omitzero"`
	Entry           string            `json:"entry,omitzero"`
	Digest          string            `json:"digest,omitzero"`
	Reason          string            `json:"reason,omitzero"`
	PortKey         string            `json:"port_key,omitzero"`
	AcknowledgeLoss bool              `json:"acknowledge_loss,omitzero"`
	Commitment      *CommitmentRecord `json:"commitment,omitzero"`
	Version         *VersionRecord    `json:"version,omitzero"`
	Facts           *FactsRecord      `json:"facts,omitzero"`
	Input           *InputRecord      `json:"input,omitzero"`
	Recovery        *EntryRecord      `json:"recovery,omitzero"`
	Dismissal       *DismissalRecord  `json:"dismissal,omitzero"`
	Result          *ResultRecord     `json:"result,omitzero"`
	Parts           int               `json:"parts,omitzero"`
	Part            *Part             `json:"part,omitzero"`
}

type Recorder interface {
	Record(ops []Op) error
}

var recordBound = boundOf()

const (
	maxPortArgs    = 4
	maxSealReasons = 16
)

func RecordBound() int { return recordBound }

func boundOf() int {
	var header Op
	fill(reflect.ValueOf(&header).Elem(), maxSealReasons)
	header.Reason, header.Part = strings.Repeat("<", maxReasonBytes), nil
	widest, size := PartLine{}, 0
	for index := 0; index < reflect.TypeFor[PartLine]().NumField(); index++ {
		var line PartLine
		fill(reflect.ValueOf(&line).Elem().Field(index), maxPortArgs)
		if body := encodedSize(line); body > size {
			widest, size = line, body
		}
	}
	part := Op{Kind: OpPart, At: header.At, Workspace: header.Workspace, Part: &Part{Index: header.Number, Lines: make([]PartLine, PartSize)}}
	for index := range part.Part.Lines {
		part.Part.Lines[index] = widest
	}
	return max(encodedSize(header), encodedSize(part))
}

func encodedSize(value any) int {
	body, err := json.Marshal(value)
	if err != nil {
		panic(err)
	}
	return len(body)
}

func fill(v reflect.Value, items int) {
	switch v.Kind() {
	case reflect.String:
		v.SetString(strings.Repeat("a", maxIDBytes))
	case reflect.Int:
		v.SetInt(math.MinInt32)
	case reflect.Bool:
		v.SetBool(true)
	case reflect.Pointer:
		v.Set(reflect.New(v.Type().Elem()))
		fill(v.Elem(), items)
	case reflect.Slice:
		v.Set(reflect.MakeSlice(v.Type(), items, items))
		for index := 0; index < items; index++ {
			fill(v.Index(index), items)
		}
	case reflect.Struct:
		if v.Type() == reflect.TypeFor[time.Time]() {
			v.Set(reflect.ValueOf(time.Date(9999, 12, 31, 23, 59, 59, 999999999, time.UTC)))
			return
		}
		for index := 0; index < v.NumField(); index++ {
			fill(v.Field(index), items)
		}
	}
}

func DecodeOp(body []byte) (Op, error) {
	decoder := json.NewDecoder(bytes.NewReader(body))
	decoder.DisallowUnknownFields()
	var op Op
	if err := decoder.Decode(&op); err != nil || decoder.More() {
		return Op{}, ErrInvalid
	}
	return op, nil
}

func sameOps(left, right []Op) bool {
	a, errA := json.Marshal(left)
	b, errB := json.Marshal(right)
	return errA == nil && errB == nil && bytes.Equal(a, b)
}

func split(op Op, lines []PartLine) []Op {
	op.Parts = (len(lines) + PartSize - 1) / PartSize
	ops := []Op{op}
	for index := 0; index < op.Parts; index++ {
		end := min((index+1)*PartSize, len(lines))
		ops = append(ops, Op{Kind: OpPart, At: op.At, Workspace: op.Workspace, Part: &Part{Index: index + 1, Lines: lines[index*PartSize : end]}})
	}
	return ops
}

func (r *Registry) note(op Op, lines ...PartLine) error {
	ops := split(op, lines)
	r.mu.Lock()
	if r.replaying {
		expected := r.pending
		r.pending = nil
		if !sameOps(expected, ops) {
			r.mismatch = true
			r.mu.Unlock()
			return ErrJournal
		}
		r.mu.Unlock()
		return nil
	}
	recorder := r.recorder
	r.mu.Unlock()
	if r.failed.Load() {
		return ErrJournal
	}
	for _, each := range ops {
		if body, err := json.Marshal(each); err != nil || len(body) > recordBound {
			return ErrNotRecorded
		}
	}
	if recorder == nil {
		return nil
	}
	if err := recorder.Record(ops); err != nil {
		if errors.Is(err, ErrNotRecorded) {
			return err
		}
		r.failed.Store(true)
		return ErrJournal
	}
	return nil
}

func (r *Registry) writable() error {
	if r.failed.Load() {
		return ErrJournal
	}
	return nil
}

func (r *Registry) Failed() bool { return r.failed.Load() }

func versionLines(v Version) []PartLine {
	lines := []PartLine{}
	for _, account := range v.Accounts {
		lines = append(lines, PartLine{Account: account})
	}
	for _, customer := range v.RecoveredCustomers {
		lines = append(lines, PartLine{Recovered: customer})
	}
	return lines
}

func versionOp(v Version) *VersionRecord {
	return &VersionRecord{Number: v.Number, From: v.From, Payer: v.Payer, Scope: v.Scope, End: v.End, State: v.State, Exchange: v.Exchange, Author: v.Author}
}

func factsLines(f Facts) []PartLine {
	lines := []PartLine{}
	for _, line := range f.Lines {
		record := LineRecord(line)
		lines = append(lines, PartLine{Line: &record})
	}
	for _, a := range f.Adjustments {
		record := AdjustmentRecord(a)
		lines = append(lines, PartLine{Adjustment: &record})
	}
	return lines
}

func factsRecord(f Facts) *FactsRecord {
	return &FactsRecord{Recurring: f.Recurring, Amortized: f.Amortized, Remaining: f.Remaining, Source: SourceRecord(f.Source)}
}

func inputLines(in Input) []PartLine {
	lines := []PartLine{}
	for _, m := range in.Attribution.Mappings {
		record := MappingRecord(m)
		lines = append(lines, PartLine{Mapping: &record})
	}
	for _, sale := range in.Sales {
		record := SaleRecord(sale)
		lines = append(lines, PartLine{Sale: &record})
	}
	return lines
}

func inputRecordOf(in Input) *InputRecord {
	return &InputRecord{Kind: in.Kind, Provider: in.Provider, Payer: in.Payer, Number: in.Number, From: in.From, To: in.To,
		Attribution: AttributionRecord{ID: in.Attribution.ID, Version: in.Attribution.Version}, Allocation: AllocationRecord(in.Allocation), Author: in.Author, Supersedes: in.Supersedes}
}

func entryRecord(entry RecoveryEntry) *EntryRecord {
	return &EntryRecord{ID: entry.ID, Customer: entry.Customer, Amount: entry.Amount, Currency: entry.Currency, Evidence: EvidenceRecord(entry.Evidence)}
}

func dismissalRecordOf(d Dismissal) *DismissalRecord {
	record := DismissalRecord(d)
	return &record
}

func staleLines(keys []SnapshotKey) []PartLine {
	lines := []PartLine{}
	for _, key := range keys {
		record := KeyRecord(key)
		lines = append(lines, PartLine{Stale: &record})
	}
	return lines
}

type tape struct {
	ports Ports
	lines []PartLine
}

func taped(ports Ports) (*tape, Ports) {
	t := &tape{ports: ports}
	return t, Ports{Rights: t, Accounts: t, Completeness: t, Reconciliation: t, Usage: t}
}

func (t *tape) Holds(workspace, actor, right string) (bool, error) {
	if t.ports.Rights == nil {
		return false, ErrUnavailable
	}
	held, err := t.ports.Rights.Holds(workspace, actor, right)
	if err == nil {
		t.lines = append(t.lines, PartLine{Answer: &AnswerRecord{Port: portRights, Args: []string{actor, right}, Held: held}})
	}
	return held, err
}

func (t *tape) Customer(workspace, account, day string) (string, bool, error) {
	if t.ports.Accounts == nil {
		return "", false, ErrUnavailable
	}
	customer, ok, err := t.ports.Accounts.Customer(workspace, account, day)
	if err != nil {
		return "", false, err
	}
	if !validID(customer) {
		customer = ""
	}
	t.lines = append(t.lines, PartLine{Answer: &AnswerRecord{Port: portAccounts, Args: []string{account, day}, Customer: customer, Found: ok}})
	return customer, ok, nil
}

func (t *tape) Effective(workspace, countKey string) (CompletenessAnswer, error) {
	if t.ports.Completeness == nil {
		return CompletenessAnswer{}, ErrUnavailable
	}
	answer, err := t.ports.Completeness.Effective(workspace, countKey)
	if err == nil {
		t.lines = append(t.lines, PartLine{Answer: &AnswerRecord{Port: portCompleteness, Args: []string{countKey}, Found: answer.Found, Counted: answer.Counted,
			Usable: answer.Usable, Run: answer.Run, Manifest: answer.Manifest}})
	}
	return answer, err
}

func (t *tape) Ready(workspace, provider, payer, month, currency string) (ReconcileAnswer, error) {
	if t.ports.Reconciliation == nil {
		return ReconcileAnswer{}, ErrUnavailable
	}
	answer, err := t.ports.Reconciliation.Ready(workspace, provider, payer, month, currency)
	if err != nil {
		return answer, err
	}
	t.lines = append(t.lines, PartLine{Answer: &AnswerRecord{Port: portReconcile, Args: []string{provider, payer, month, currency}, Ready: answer.Ready}})
	for _, run := range answer.Runs {
		record := RunRecord(run)
		t.lines = append(t.lines, PartLine{Run: &record})
	}
	for _, line := range answer.PurchaseLines {
		record := PurchaseRecord(line)
		t.lines = append(t.lines, PartLine{Purchase: &record})
	}
	return answer, nil
}

func (t *tape) Rows(workspace, provider, payer, month string, limit int) (UsageAnswer, error) {
	if t.ports.Usage == nil {
		return UsageAnswer{}, ErrUnavailable
	}
	answer, err := t.ports.Usage.Rows(workspace, provider, payer, month, limit)
	if err != nil {
		return answer, err
	}
	t.lines = append(t.lines, PartLine{Answer: &AnswerRecord{Port: portUsage, Args: []string{provider, payer, month}, CountKey: answer.CountKey, Run: answer.Run,
		Manifest: answer.Manifest, Truncated: answer.Truncated}})
	for _, row := range answer.Rows {
		record := RowRecord(row)
		t.lines = append(t.lines, PartLine{Row: &record})
	}
	return answer, nil
}

type recorded struct {
	answer    AnswerRecord
	runs      []ReconcileRun
	purchases []PurchaseLine
	rows      []UsageRow
}

type replayed struct {
	workspace string
	answers   []*recorded
	at        int
}

var errReplay = errors.New("the port question differs from the recorded answer")

func replayedPorts(workspace string, lines []PartLine) Ports {
	p := &replayed{workspace: workspace}
	for _, line := range lines {
		var last *recorded
		if len(p.answers) > 0 {
			last = p.answers[len(p.answers)-1]
		}
		switch {
		case line.Answer != nil:
			p.answers = append(p.answers, &recorded{answer: *line.Answer})
		case line.Run != nil && last != nil:
			last.runs = append(last.runs, ReconcileRun(*line.Run))
		case line.Purchase != nil && last != nil:
			last.purchases = append(last.purchases, PurchaseLine(*line.Purchase))
		case line.Row != nil && last != nil:
			last.rows = append(last.rows, UsageRow(*line.Row))
		}
	}
	return Ports{Rights: p, Accounts: p, Completeness: p, Reconciliation: p, Usage: p}
}

func (p *replayed) next(workspace, port string, args ...string) (*recorded, error) {
	if workspace != p.workspace || p.at >= len(p.answers) {
		return nil, errReplay
	}
	answer := p.answers[p.at]
	if answer.answer.Port != port || !equalStrings(answer.answer.Args, args) {
		return nil, errReplay
	}
	p.at++
	return answer, nil
}

func equalStrings(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for index := range a {
		if a[index] != b[index] {
			return false
		}
	}
	return true
}

func (p *replayed) Holds(workspace, actor, right string) (bool, error) {
	answer, err := p.next(workspace, portRights, actor, right)
	if err != nil {
		return false, err
	}
	return answer.answer.Held, nil
}

func (p *replayed) Customer(workspace, account, day string) (string, bool, error) {
	answer, err := p.next(workspace, portAccounts, account, day)
	if err != nil {
		return "", false, err
	}
	return answer.answer.Customer, answer.answer.Found, nil
}

func (p *replayed) Effective(workspace, countKey string) (CompletenessAnswer, error) {
	answer, err := p.next(workspace, portCompleteness, countKey)
	if err != nil {
		return CompletenessAnswer{}, err
	}
	a := answer.answer
	return CompletenessAnswer{Found: a.Found, Counted: a.Counted, Usable: a.Usable, Run: a.Run, Manifest: a.Manifest}, nil
}

func (p *replayed) Ready(workspace, provider, payer, month, currency string) (ReconcileAnswer, error) {
	answer, err := p.next(workspace, portReconcile, provider, payer, month, currency)
	if err != nil {
		return ReconcileAnswer{}, err
	}
	return ReconcileAnswer{Ready: answer.answer.Ready, Runs: answer.runs, PurchaseLines: answer.purchases}, nil
}

func (p *replayed) Rows(workspace, provider, payer, month string, limit int) (UsageAnswer, error) {
	answer, err := p.next(workspace, portUsage, provider, payer, month)
	if err != nil {
		return UsageAnswer{}, err
	}
	a := answer.answer
	return UsageAnswer{CountKey: a.CountKey, Run: a.Run, Manifest: a.Manifest, Rows: answer.rows, Truncated: a.Truncated}, nil
}

func (r *Registry) Restore(ops []Op, recorder Recorder) error {
	if recorder == nil || reflect.ValueOf(recorder).Kind() == reflect.Pointer && reflect.ValueOf(recorder).IsNil() {
		return ErrInvalid
	}
	r.mu.Lock()
	if r.restored || r.recorder != nil || len(r.workspaces) > 0 || r.failed.Load() {
		r.mu.Unlock()
		return ErrConflict
	}
	r.restored, r.replaying = true, true
	r.mu.Unlock()
	err := r.replayAll(ops)
	if err == nil {
		err = r.audit()
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.replaying, r.pending = false, nil
	if err != nil {
		r.failed.Store(true)
		return fmt.Errorf("%w: %v", ErrConfig, err)
	}
	r.recorder = recorder
	return nil
}

func (r *Registry) replayAll(ops []Op) error {
	last := map[string]time.Time{}
	for index := 0; index < len(ops); {
		head := ops[index]
		if head.Kind == OpPart || head.Part != nil || head.Parts < 0 || head.Parts > len(ops)-index-1 {
			return fmt.Errorf("record %d (%s) is not a whole header with its parts", index+1, head.Kind)
		}
		batch := ops[index : index+1+head.Parts]
		if err := r.replay(batch, last); err != nil {
			return fmt.Errorf("record %d (%s) does not replay: %v", index+1, head.Kind, err)
		}
		index += len(batch)
	}
	return nil
}

func (r *Registry) replay(batch []Op, last map[string]time.Time) error {
	head := batch[0]
	if head.At.IsZero() || head.At.Location() != time.UTC || head.At.Before(last[head.Workspace]) {
		return errors.New("the record has no time, a time that is not UTC or a time before the workspace's last record")
	}
	last[head.Workspace] = head.At
	lines := []PartLine{}
	for index, part := range batch[1:] {
		if part.Kind != OpPart || part.Part == nil || part.Part.Index != index+1 {
			return errors.New("a part is missing or out of order")
		}
		lines = append(lines, part.Part.Lines...)
	}
	r.mu.Lock()
	r.replayAt, r.pending, r.mismatch = head.At, append([]Op{}, batch...), false
	r.mu.Unlock()
	err := r.dispatch(head, lines)
	r.mu.Lock()
	unused, mismatch := r.pending != nil, r.mismatch
	r.pending = nil
	r.mu.Unlock()
	switch {
	case mismatch:
		return errors.New("the write differs from the record")
	case err != nil:
		return err
	case unused:
		return errors.New("the record is refused or changes nothing")
	}
	return nil
}

func versionOf(record *VersionRecord, lines []PartLine) Version {
	v := Version{Number: record.Number, From: record.From, Payer: record.Payer, Scope: record.Scope, End: record.End, State: record.State, Exchange: record.Exchange, Author: record.Author}
	for _, line := range lines {
		if line.Account != "" {
			v.Accounts = append(v.Accounts, line.Account)
		}
		if line.Recovered != "" {
			v.RecoveredCustomers = append(v.RecoveredCustomers, line.Recovered)
		}
	}
	return v
}

func factsOfRecord(record *FactsRecord, lines []PartLine) Facts {
	f := Facts{Recurring: record.Recurring, Amortized: record.Amortized, Remaining: record.Remaining, Source: SourceRef(record.Source)}
	for _, line := range lines {
		if line.Line != nil {
			f.Lines = append(f.Lines, Line(*line.Line))
		}
		if line.Adjustment != nil {
			f.Adjustments = append(f.Adjustments, Adjustment(*line.Adjustment))
		}
	}
	return f
}

func inputOf(record *InputRecord, lines []PartLine) Input {
	in := Input{Kind: record.Kind, Provider: record.Provider, Payer: record.Payer, Number: record.Number, From: record.From, To: record.To,
		Attribution: Attribution{ID: record.Attribution.ID, Version: record.Attribution.Version}, Allocation: AllocationPolicy(record.Allocation), Author: record.Author, Supersedes: record.Supersedes}
	for _, line := range lines {
		if line.Mapping != nil {
			in.Attribution.Mappings = append(in.Attribution.Mappings, Mapping(*line.Mapping))
		}
		if line.Sale != nil {
			in.Sales = append(in.Sales, SalePolicy(*line.Sale))
		}
	}
	return in
}

func (r *Registry) dispatch(op Op, lines []PartLine) error {
	ws, ports := op.Workspace, replayedPorts(op.Workspace, lines)
	key := SnapshotKey{Provider: op.Provider, Payer: op.Payer, Month: op.Month}
	var err error
	switch {
	case op.Kind == OpCommitment && op.Commitment != nil:
		_, err = r.RecordCommitment(ws, Commitment(*op.Commitment))
	case op.Kind == OpVersion && op.Version != nil:
		_, err = r.ProposeVersion(ws, op.ID, versionOf(op.Version, lines))
	case op.Kind == OpVersionApproval:
		_, err = r.ApproveVersion(ws, op.ID, op.Number, op.Actor)
	case op.Kind == OpVersionWithdrawal:
		_, err = r.WithdrawVersion(ws, op.ID, op.Number, op.Actor)
	case op.Kind == OpPeriod && op.Facts != nil:
		_, err = r.RecordPeriod(ws, op.ID, op.Month, op.Number, factsOfRecord(op.Facts, lines))
	case op.Kind == OpSeal:
		_, err = r.Seal(ws, op.ID, op.Month, op.Number)
	case op.Kind == OpInput && op.Input != nil:
		_, err = r.ProposeInput(ws, inputOf(op.Input, lines), ports)
	case op.Kind == OpInputApproval:
		_, err = r.ApproveInput(ws, op.InputKind, op.Provider, op.Payer, op.Number, op.Digest, op.Actor, ports)
	case op.Kind == OpInputRejection:
		_, err = r.RejectInput(ws, op.InputKind, op.Provider, op.Payer, op.Number, op.Reason, op.Actor, ports)
	case op.Kind == OpInputWithdrawal:
		_, err = r.WithdrawInput(ws, op.InputKind, op.Provider, op.Payer, op.Number, op.Actor)
	case op.Kind == OpRecovery && op.Recovery != nil:
		entry := RecoveryEntry{ID: op.Recovery.ID, Customer: op.Recovery.Customer, Amount: op.Recovery.Amount, Currency: op.Recovery.Currency, Evidence: Evidence(op.Recovery.Evidence)}
		_, err = r.RecordRecovery(ws, op.ID, entry, op.Actor)
	case op.Kind == OpRecoveryApproval:
		_, err = r.ApproveRecovery(ws, op.ID, op.Entry, op.Actor)
	case op.Kind == OpRecoveryReversal:
		_, err = r.ReverseRecovery(ws, op.ID, op.Entry, op.Actor)
	case op.Kind == OpReversalApproval:
		_, err = r.ApproveReversal(ws, op.ID, op.Entry, op.Actor)
	case op.Kind == OpDismissal && op.Dismissal != nil:
		_, err = r.DismissFinding(ws, Dismissal(*op.Dismissal), ports)
	case op.Kind == OpDismissalApproval && op.Dismissal != nil:
		_, err = r.ApproveDismissal(ws, Dismissal(*op.Dismissal), op.Digest, op.Actor, ports)
	case op.Kind == OpSnapshotPrepare:
		_, err = r.PrepareSnapshot(ws, key, op.Actor, ports)
	case op.Kind == OpSnapshotRelease:
		_, err = r.ReleaseSnapshot(ws, key, op.Number, op.Digest, op.Actor, op.AcknowledgeLoss, ports)
	case op.Kind == OpSnapshotWithdraw:
		_, err = r.WithdrawSnapshot(ws, key, op.Number, op.Actor, ports)
	case op.Kind == OpRestale:
		_, err = r.Restale(ws, op.PortKey, op.Reason)
	default:
		return errors.New("the record kind is not known or its payload is missing")
	}
	return err
}

func (r *Registry) audit() error {
	r.mu.Lock()
	names := make([]string, 0, len(r.workspaces))
	for name := range r.workspaces {
		names = append(names, name)
	}
	spaces := map[string]*space{}
	for _, name := range names {
		spaces[name] = r.workspaces[name]
	}
	r.mu.Unlock()
	sort.Strings(names)
	for _, name := range names {
		spaces[name].mu.Lock()
	}
	defer func() {
		for _, name := range names {
			spaces[name].mu.Unlock()
		}
	}()
	for _, name := range names {
		if err := r.auditSpace(spaces[name]); err != nil {
			return fmt.Errorf("workspace %s: %v", name, err)
		}
	}
	return nil
}

func (r *Registry) auditSpace(s *space) error {
	if err := s.auditReleases(); err != nil {
		return err
	}
	if err := s.auditIndexes(); err != nil {
		return err
	}
	for _, id := range sortedIDs(s.commitments) {
		st := s.commitments[id]
		if err := r.auditPrepaid(st); err != nil {
			return fmt.Errorf("commitment %s: %v", id, err)
		}
		for month, p := range st.periods {
			for _, rev := range p.revisions {
				for _, a := range rev.facts.Adjustments {
					if exchange(a.Kind) && s.exchangeLinked(st, a) != nil {
						return fmt.Errorf("P5: commitment %s month %s revision %d names an exchange that is not linked", id, month, rev.number)
					}
				}
			}
		}
		for _, record := range st.recoveries {
			if record.entry.Currency != st.c.Currency || (record.approver != "" && record.approver == record.author) {
				return fmt.Errorf("P3: commitment %s recovery %s breaks its own approval", id, record.entry.ID)
			}
		}
	}
	return nil
}

func sortedIDs(set map[string]*stored) []string {
	out := make([]string, 0, len(set))
	for id := range set {
		out = append(out, id)
	}
	sort.Strings(out)
	return out
}

func (r *Registry) auditPrepaid(st *stored) error {
	counted := r.sum()
	for month, p := range st.periods {
		if sealed := p.lastSealed(); sealed != nil && !st.outsideTerm(month) {
			counted = counted.Plus(r.net(sealed.facts))
		}
	}
	if r.sum(st.c.Prepaid).Less(counted) {
		return errors.New("P2: the sealed amortized cost exceeds the prepaid amount")
	}
	return nil
}

type allocated struct {
	commitment string
	month      string
}

func (s *space) auditReleases() error {
	seen := map[allocated]bool{}
	for key, list := range s.snapshots {
		for _, snap := range list {
			if snap.state != SnapshotReleased {
				continue
			}
			if s.released[key] != snap {
				return fmt.Errorf("the released snapshot %s/%s/%s %d is not the current release", key.Provider, key.Payer, key.Month, snap.number)
			}
			if len(snap.view.allocations) != len(snap.view.Allocations) {
				return errors.New("a released snapshot holds another number of allocations than it shows")
			}
			for index, a := range snap.view.allocations {
				view := a.View()
				if view.Digest != snap.view.Allocations[index].Digest {
					return errors.New("a recomputed allocation digest differs from the released one")
				}
				at := allocated{commitment: view.Commitment, month: view.Month}
				if seen[at] {
					return fmt.Errorf("P4: commitment %s month %s is allocated in two released snapshots", view.Commitment, view.Month)
				}
				seen[at] = true
			}
		}
	}
	for key, snap := range s.released {
		if snap.state != SnapshotReleased || snap.key != key {
			return errors.New("the release index names a snapshot that is not released")
		}
	}
	return nil
}

func (s *space) auditIndexes() error {
	sources, usages := map[sourceKey]map[*period]bool{}, map[usageKey]map[*period]bool{}
	for _, st := range s.commitments {
		for month, p := range st.periods {
			for _, key := range p.held(st.c) {
				if sources[key] == nil {
					sources[key] = map[*period]bool{}
				}
				sources[key][p] = true
			}
			for _, key := range p.heldUsages(st.c, month) {
				if usages[key] == nil {
					usages[key] = map[*period]bool{}
				}
				usages[key][p] = true
			}
		}
	}
	if len(sources) != len(s.sources) || len(usages) != len(s.usages) {
		return errors.New("the rebuilt indexes differ from the replayed ones")
	}
	for key, holders := range sources {
		if len(holders) != len(s.sources[key]) {
			return errors.New("the rebuilt source index differs from the replayed one")
		}
		for p := range holders {
			if _, ok := s.sources[key][p]; !ok {
				return errors.New("the rebuilt source index differs from the replayed one")
			}
		}
	}
	for key, holders := range usages {
		if len(holders) != len(s.usages[key]) {
			return errors.New("the rebuilt usage index differs from the replayed one")
		}
		for p := range holders {
			if _, ok := s.usages[key][p]; !ok {
				return errors.New("the rebuilt usage index differs from the replayed one")
			}
		}
	}
	return nil
}

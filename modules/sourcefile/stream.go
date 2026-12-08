package sourcefile

import (
	"archive/zip"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/myblueton-sw/hybrid_billing/modules/intake"
	"github.com/myblueton-sw/hybrid_billing/packages/primitives/decimal"
)

var (
	ErrInvalid  = errors.New("source file request is incomplete or malformed")
	ErrBusy     = errors.New("too many source files are being checked")
	ErrRefused  = errors.New("source file did not pass its checks")
	ErrDigest   = errors.New("kept bytes do not match the checked digest")
	ErrRecorded = errors.New("the refusal could not be recorded")
)

var errTooLarge = errors.New("source file exceeds its size limit")

type Format string

const (
	JSON    Format = "json"
	CSV     Format = "csv"
	PDF     Format = "pdf"
	HTML    Format = "html"
	SVG     Format = "svg"
	XLSX    Format = "xlsx"
	Zip     Format = "zip"
	Gzip    Format = "gzip"
	Unknown Format = "unknown"
)

type Layout string

const (
	Records Layout = "records"
	Cells   Layout = "cells"
)

const (
	TooLarge               = "too_large"
	RatioExceeded          = "ratio_exceeded"
	NestedArchive          = "nested_archive"
	EncryptedArchive       = "encrypted_archive"
	PathTraversal          = "path_traversal"
	ArchiveEntries         = "archive_entries"
	UnreadableArchive      = "unreadable_archive"
	UnknownFormat          = "unknown_format"
	SyntaxInvalid          = "syntax_invalid"
	UnexpectedField        = "unexpected_field"
	FieldsNotChecked       = "fields_not_checked"
	ScanNotRun             = "scan_not_run"
	ScanUnavailable        = "scan_unavailable"
	ScanInfected           = "scan_infected"
	UnscannableStream      = "unscannable_stream"
	PDFJavaScript          = "pdf_javascript"
	PDFLaunch              = "pdf_launch"
	PDFURI                 = "pdf_uri"
	PDFGoToR               = "pdf_gotor"
	PDFOpenAction          = "pdf_open_action"
	PDFAdditionalAction    = "pdf_additional_action"
	PDFEmbeddedFile        = "pdf_embedded_file"
	PDFEncrypted           = "pdf_encrypted"
	MarkupScript           = "markup_script"
	MarkupIframe           = "markup_iframe"
	MarkupObject           = "markup_object"
	MarkupEmbed            = "markup_embed"
	MarkupEventHandler     = "markup_event_handler"
	MarkupJavaScriptURL    = "markup_javascript_url"
	WorkbookMacro          = "workbook_macro"
	WorkbookExternalLink   = "workbook_external_link"
	WorkbookConnection     = "workbook_connection"
	WorkbookEmbedded       = "workbook_embedded_object"
	WorkbookExternalTarget = "workbook_external_target"
	MissingField           = "missing_field"
	MalformedAmount        = "malformed_amount"
	MalformedCurrency      = "malformed_currency"
	RowLimit               = "row_limit"
	CellLimit              = "cell_limit"
	CellTooLong            = "cell_too_long"
	SharedStringsLimit     = "shared_strings_limit"
	SheetLimit             = "sheet_limit"
	FormulaCell            = "formula_cell"
)

type Limits struct {
	MaxSize       int64
	MaxRatio      int64
	MaxExpanded   int64
	Entries       int
	Concurrent    int
	Refusals      int
	RefusalKeep   time.Duration
	Rows          int
	Cells         int
	CellBytes     int
	SharedStrings int
	SheetBytes    int64
}

func (l Limits) valid() bool {
	return l.MaxSize > 0 && l.MaxRatio > 0 && l.MaxExpanded >= l.MaxSize && l.Entries > 0 && l.Concurrent > 0 && l.Refusals > 0 && l.RefusalKeep > 0 &&
		l.Rows > 0 && l.Cells > 0 && l.CellBytes > 0 && l.SharedStrings > 0 && l.SheetBytes > 0
}

type Expect struct {
	WorkspaceID string
	Layout      Layout
	Allow       func(field string) bool
	Ignore      func(field string) bool
	Required    []string
	Amount      string
	Currency    string
	Profile     decimal.Profile

	AdmitUnscanned bool
}

func (e Expect) admits(field string) bool {
	return e.Allow(field) || e.Ignore != nil && e.Ignore(field)
}

func (e Expect) ignores(field string) bool {
	return e.Ignore != nil && e.Ignore(field) && !e.Allow(field)
}

type Result struct {
	Digest   string
	Size     int64
	Expanded int64
	Format   Format
	Scan     intake.Check
	Syntax   intake.Check
	Bodies   intake.Check
	Reasons  []string
	Fields   []string

	Unscanned bool
}

func (r Result) Passed() bool {
	return r.Scan == intake.Passed && r.Syntax == intake.Passed && r.Bodies == intake.Passed && len(r.Reasons) == 0
}

func (r Result) Admitted() bool {
	return r.Passed() || r.Unscanned && r.Scan == intake.NotRun && r.Syntax == intake.Passed && r.Bodies == intake.Passed && len(r.Reasons) == 0
}

type Refusal struct {
	Digest  string
	Size    int64
	Format  Format
	Reasons []string
	At      time.Time
}

type RefusedError struct{ Result Result }

func (e *RefusedError) Error() string {
	return ErrRefused.Error() + ": " + strings.Join(e.Result.Reasons, ",")
}

func (e *RefusedError) Unwrap() error { return ErrRefused }

type check struct {
	limits     Limits
	expect     Expect
	reasons    map[string]bool
	unexpected []string
	syntax     bool
	infected   bool
	scanned    bool
	failed     bool
	spent      int64
	cap        int64
	scanner    Scanner
	items      int
	parsed     int
	allowed    int
	rowCount   int
	cellCount  int
	rows       []Row
	sharedUsed map[int]bool
}

func (c *check) reason(name string) { c.reasons[name] = true }

func (c *check) budget() int64 { return max(0, c.cap-c.spent) }

func (c *check) spend(n int64) bool {
	c.spent += n
	if c.spent > c.cap {
		c.reason(RatioExceeded)
		return false
	}
	return true
}

func textPrefix(head []byte) bool {
	for cut := 0; cut < utf8.UTFMax && cut <= len(head); cut++ {
		if utf8.Valid(head[:len(head)-cut]) {
			return true
		}
	}
	return false
}

func sniff(head []byte) Format {
	head = bytes.TrimPrefix(head, []byte("\xef\xbb\xbf"))
	switch {
	case bytes.HasPrefix(head, []byte{0x1f, 0x8b}):
		return Gzip
	case bytes.HasPrefix(head, []byte("PK\x03\x04")):
		return Zip
	case bytes.HasPrefix(head, []byte("%PDF-")):
		return PDF
	}
	trimmed := bytes.TrimLeft(head, " \t\r\n")
	lower := bytes.ToLower(trimmed)
	switch {
	case len(trimmed) == 0:
		return Unknown
	case trimmed[0] == '{' || trimmed[0] == '[':
		return JSON
	case trimmed[0] == '<' && bytes.Contains(lower, []byte("<svg")):
		return SVG
	case trimmed[0] == '<':
		return HTML
	case textPrefix(head) && bytes.IndexByte(head, 0) < 0:
		return CSV
	}
	return Unknown
}

func (c *check) scan(data []byte) {
	if c.scanner == nil {
		return
	}
	verdict, err := c.scanner.Scan(data)
	c.scanned = true
	switch {
	case err != nil:
		c.failed = true
	case verdict == Infected:
		c.infected = true
	case verdict != Clean:
		c.failed = true
	}
}

func (c *check) content(format Format, data []byte, nested bool, prefix string) {
	c.items++
	c.scan(data)
	switch format {
	case Gzip, Zip:
		if nested {
			c.reason(NestedArchive)
		}
	case PDF:
		c.pdf(data)
	case HTML, SVG:
		c.markup(data)
	case CSV:
		c.delimited(data, prefix)
	case JSON:
		c.document(data, prefix)
	default:
		c.reason(UnknownFormat)
	}
}

func archiveName(name string) bool {
	lower := strings.ToLower(name)
	for _, suffix := range []string{".zip", ".gz", ".tgz", ".7z", ".rar", ".tar", ".bz2", ".xz", ".xlsx", ".xlsm", ".docx"} {
		if strings.HasSuffix(lower, suffix) {
			return true
		}
	}
	return false
}

func unsafePath(name string) bool {
	if name == "" || strings.HasPrefix(name, "/") || strings.Contains(name, "\\") || strings.Contains(name, ":") {
		return true
	}
	for _, part := range strings.Split(name, "/") {
		if part == ".." {
			return true
		}
	}
	return false
}

func (c *check) readAll(r io.Reader) ([]byte, bool) {
	data, err := io.ReadAll(io.LimitReader(r, c.budget()+1))
	if !c.spend(int64(len(data))) {
		clear(data)
		return nil, false
	}
	if err != nil {
		clear(data)
		c.reason(UnreadableArchive)
		return nil, false
	}
	return data, true
}

func (c *check) archive(stored []byte) (Format, bool) {
	reader, err := zip.NewReader(bytes.NewReader(stored), int64(len(stored)))
	if err != nil {
		c.reason(UnreadableArchive)
		return Zip, false
	}
	if len(reader.File) > c.limits.Entries {
		c.reason(ArchiveEntries)
		return Zip, false
	}
	workbook := false
	for _, file := range reader.File {
		if file.Name == "[Content_Types].xml" {
			workbook = true
		}
	}
	parts := map[string][]byte{}
	if workbook {
		c.items++
	}
	for index, file := range reader.File {
		if file.Flags&0x1 != 0 {
			c.reason(EncryptedArchive)
			continue
		}
		if unsafePath(file.Name) {
			c.reason(PathTraversal)
			continue
		}
		if strings.HasSuffix(file.Name, "/") {
			continue
		}
		opened, err := file.Open()
		if err != nil {
			c.reason(UnreadableArchive)
			continue
		}
		data, ok := c.readAll(opened)
		opened.Close()
		if !ok {
			return Zip, false
		}
		inner := sniff(data[:min(len(data), 512)])
		if inner == Gzip || inner == Zip || archiveName(file.Name) {
			c.reason(NestedArchive)
		}
		if !workbook {
			c.content(inner, data, true, "zip:e"+strconv.Itoa(index+1)+":")
			clear(data)
			continue
		}
		c.scan(data)
		c.workbookEntry(file.Name, data)
		if _, twice := parts[file.Name]; twice {
			c.reason(UnreadableArchive)
		}
		parts[file.Name] = data
	}
	if workbook {
		c.workbook(parts, "")
		for _, data := range parts {
			clear(data)
		}
		return XLSX, true
	}
	return Zip, true
}

func (c *check) result(digest string, size int64, format Format) Result {
	out := Result{Digest: digest, Size: size, Expanded: max(size, c.spent), Format: format, Scan: intake.Passed, Syntax: intake.Passed, Bodies: intake.Passed}
	switch {
	case c.scanner == nil && c.expect.AdmitUnscanned:
		out.Scan, out.Unscanned = intake.NotRun, true
	case c.scanner == nil:
		out.Scan = intake.NotRun
		c.reason(ScanNotRun)
	case c.failed:
		out.Scan = intake.NotRun
		c.reason(ScanUnavailable)
	case !c.scanned:
		out.Scan = intake.NotRun
	}
	if c.infected {
		c.reason(ScanInfected)
	}
	sort.Strings(c.unexpected)
	c.unexpected = slices.Compact(c.unexpected)
	if len(c.unexpected) > 0 {
		c.reason(UnexpectedField)
		out.Bodies = intake.Failed
		out.Fields = c.unexpected
	}
	if c.items == 0 || c.allowed < c.items {
		c.reason(FieldsNotChecked)
		if out.Bodies == intake.Passed {
			out.Bodies = intake.NotRun
		}
	}
	if c.items == 0 || c.parsed < c.items {
		out.Syntax = intake.NotRun
	}
	if c.syntax {
		c.reason(SyntaxInvalid)
	}
	for name := range c.reasons {
		out.Reasons = append(out.Reasons, name)
		switch name {
		case UnknownFormat, NestedArchive, EncryptedArchive, PathTraversal, ArchiveEntries, UnreadableArchive, SyntaxInvalid, MissingField, MalformedAmount, MalformedCurrency, FormulaCell:
			out.Syntax = intake.Failed
		case TooLarge, RatioExceeded, ScanNotRun, ScanUnavailable, UnexpectedField, FieldsNotChecked, RowLimit, CellLimit, CellTooLong, SharedStringsLimit, SheetLimit:
		default:
			out.Scan = intake.Failed
		}
	}
	sort.Strings(out.Reasons)
	return out
}

func hexDigest(sum []byte) string { return hex.EncodeToString(sum) }
func streamInto(held *scratch, r io.Reader, limit int64) (string, int64, bool, error) {
	hash := sha256.New()
	copied, err := io.Copy(io.MultiWriter(hash, held), io.LimitReader(r, limit))
	if err != nil {
		return "", copied, false, err
	}
	var probe [1]byte
	if n, _ := io.ReadFull(r, probe[:]); n > 0 {
		return "", copied + int64(n), true, nil
	}
	held.finish()
	return hexDigest(hash.Sum(nil)), copied, false, nil
}

func expanded(held *scratch, c *check) (Format, error) {
	stored, err := held.bytes()
	if err != nil {
		return Unknown, err
	}
	defer clear(stored)
	format := sniff(stored[:min(len(stored), 512)])
	switch format {
	case Gzip:
		c.scan(stored)
		inflater, err := gzip.NewReader(bytes.NewReader(stored))
		if err != nil {
			c.reason(UnreadableArchive)
			return Gzip, nil
		}
		data, ok := c.readAll(inflater)
		if !ok {
			return Gzip, nil
		}
		c.content(sniff(data[:min(len(data), 512)]), data, true, "gzip:")
		clear(data)
		return Gzip, nil
	case Zip:
		c.scan(stored)
		format, _ := c.archive(stored)
		return format, nil
	}
	c.spend(int64(len(stored)))
	c.content(format, stored, false, "")
	return format, nil
}

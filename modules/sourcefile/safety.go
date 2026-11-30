package sourcefile

import (
	"bytes"
	"compress/zlib"
	"encoding/csv"
	"encoding/json"
	"io"
	"regexp"
	"strconv"
	"strings"
)

var pdfNames = map[string]string{
	"JavaScript": PDFJavaScript, "JS": PDFJavaScript, "Launch": PDFLaunch, "URI": PDFURI, "GoToR": PDFGoToR,
	"OpenAction": PDFOpenAction, "AA": PDFAdditionalAction, "EmbeddedFile": PDFEmbeddedFile, "Encrypt": PDFEncrypted,
}

var pdfFilters = map[string]bool{
	"FlateDecode": true, "Fl": true, "ASCIIHexDecode": true, "AHx": true, "ASCII85Decode": true, "A85": true, "LZWDecode": true, "LZW": true,
	"RunLengthDecode": true, "RL": true, "CCITTFaxDecode": true, "CCF": true, "JBIG2Decode": true, "DCTDecode": true, "DCT": true, "JPXDecode": true, "Crypt": true,
}

func pdfDelimiter(c byte) bool {
	return c <= ' ' || strings.IndexByte("()<>[]{}/%", c) >= 0
}

func pdfNameList(data []byte) []string {
	var names []string
	for index := 0; index < len(data); index++ {
		if data[index] != '/' {
			continue
		}
		end := index + 1
		for end < len(data) && !pdfDelimiter(data[end]) {
			end++
		}
		raw := data[index+1 : end]
		var name []byte
		for at := 0; at < len(raw); at++ {
			if raw[at] == '#' && at+2 < len(raw) {
				if value, err := strconv.ParseUint(string(raw[at+1:at+3]), 16, 8); err == nil {
					name = append(name, byte(value))
					at += 2
					continue
				}
			}
			name = append(name, raw[at])
		}
		names = append(names, string(name))
		index = end - 1
	}
	return names
}

func pdfStreamDictionary(data []byte, at int) []byte {
	from := max(0, at-4096)
	window := data[from:at]
	if open := bytes.LastIndex(window, []byte("obj")); open >= 0 {
		window = window[open:]
	}
	return window
}

func (c *check) pdf(data []byte) {
	for _, name := range pdfNameList(data) {
		if reason, found := pdfNames[name]; found {
			c.reason(reason)
		}
	}
	for at := 0; at < len(data); {
		found := bytes.Index(data[at:], []byte("stream"))
		if found < 0 {
			return
		}
		start := at + found
		at = start + len("stream")
		if start >= 3 && string(data[start-3:start]) == "end" {
			continue
		}
		body := at
		if body < len(data) && data[body] == '\r' {
			body++
		}
		if body >= len(data) || data[body] != '\n' {
			continue
		}
		body++
		end := bytes.Index(data[body:], []byte("endstream"))
		if end < 0 {
			c.reason(UnscannableStream)
			return
		}
		at = body + end + len("endstream")
		c.pdfStream(pdfStreamDictionary(data, start), data[body:body+end])
	}
}

func (c *check) pdfStream(dictionary, content []byte) {
	objects, flate, other := false, false, false
	for _, name := range pdfNameList(dictionary) {
		switch {
		case name == "ObjStm":
			objects = true
		case name == "FlateDecode" || name == "Fl":
			flate = true
		case pdfFilters[name]:
			other = true
		}
	}
	switch {
	case flate && !other:
		inflater, err := zlib.NewReader(bytes.NewReader(content))
		if err != nil {
			c.reason(UnscannableStream)
			return
		}
		plain, err := io.ReadAll(io.LimitReader(inflater, c.budget()+1))
		if err != nil {
			clear(plain)
			c.reason(UnscannableStream)
			return
		}
		if !c.spend(int64(len(plain))) {
			clear(plain)
			return
		}
		for _, name := range pdfNameList(plain) {
			if reason, found := pdfNames[name]; found {
				c.reason(reason)
			}
		}
		clear(plain)
	case objects && (flate || other):
		c.reason(UnscannableStream)
	}
}

var markupEvent = regexp.MustCompile(`(?:^|[\s"'/])on[a-z]+\s*=`)
var markupEntity = regexp.MustCompile(`&#(x[0-9a-f]+|[0-9]+);?`)

func markupCompact(lower []byte) []byte {
	decoded := markupEntity.ReplaceAllFunc(lower, func(entity []byte) []byte {
		text := strings.TrimSuffix(strings.TrimPrefix(string(entity), "&#"), ";")
		base := 10
		if strings.HasPrefix(text, "x") {
			text, base = text[1:], 16
		}
		value, err := strconv.ParseUint(text, base, 32)
		if err != nil || value > 0x7f {
			return nil
		}
		return []byte{byte(value)}
	})
	for _, named := range [][2]string{{"&colon;", ":"}, {"&tab;", ""}, {"&newline;", ""}} {
		decoded = bytes.ReplaceAll(decoded, []byte(named[0]), []byte(named[1]))
	}
	compact := decoded[:0:0]
	for _, b := range decoded {
		if b > ' ' {
			compact = append(compact, b)
		}
	}
	return bytes.ToLower(compact)
}

func (c *check) markup(data []byte) {
	lower := bytes.ToLower(data)
	for _, tag := range [][2]string{{"<script", MarkupScript}, {"<iframe", MarkupIframe}, {"<object", MarkupObject}, {"<embed", MarkupEmbed}} {
		if bytes.Contains(lower, []byte(tag[0])) {
			c.reason(tag[1])
		}
	}
	if markupEvent.Match(lower) {
		c.reason(MarkupEventHandler)
	}
	if bytes.Contains(markupCompact(lower), []byte("javascript:")) {
		c.reason(MarkupJavaScriptURL)
	}
}

func (c *check) workbookEntry(name string, data []byte) {
	lower := strings.ToLower(name)
	switch {
	case strings.HasSuffix(lower, "vbaproject.bin"):
		c.reason(WorkbookMacro)
	case strings.HasPrefix(lower, "xl/externallinks/"):
		c.reason(WorkbookExternalLink)
	case lower == "xl/connections.xml":
		c.reason(WorkbookConnection)
	case strings.HasPrefix(lower, "xl/embeddings/"):
		c.reason(WorkbookEmbedded)
	}
	if strings.HasSuffix(lower, ".rels") && bytes.Contains(bytes.ToLower(data), []byte(`targetmode="external"`)) {
		c.reason(WorkbookExternalTarget)
	}
}

func (c *check) fields(names []string) {
	c.allowlist = true
	seen := map[string]bool{}
	for _, name := range names {
		if c.expect.Allow(name) || seen[name] {
			continue
		}
		seen[name] = true
		c.unexpected = append(c.unexpected, name)
	}
}

func (c *check) delimited(data []byte) {
	reader := csv.NewReader(bytes.NewReader(bytes.TrimPrefix(data, []byte("\xef\xbb\xbf"))))
	header, err := reader.Read()
	if err != nil {
		c.syntax = true
		return
	}
	names := map[string]bool{}
	for index, name := range header {
		header[index] = strings.TrimSpace(name)
		if header[index] == "" || names[header[index]] {
			c.syntax = true
			return
		}
		names[header[index]] = true
	}
	for {
		if _, err := reader.Read(); err == io.EOF {
			break
		} else if err != nil {
			c.syntax = true
			return
		}
	}
	c.fields(header)
}

type cellRow struct {
	Key   string
	Cells []struct {
		Name string
		Text string
		Null bool
	}
}

func (c *check) document(data []byte) {
	decoder := json.NewDecoder(bytes.NewReader(data))
	var names []string
	switch c.expect.Layout {
	case Cells:
		decoder.DisallowUnknownFields()
		var rows []cellRow
		if err := decoder.Decode(&rows); err != nil || len(rows) == 0 {
			c.syntax = true
			return
		}
		for _, row := range rows {
			for _, cell := range row.Cells {
				names = append(names, cell.Name)
			}
		}
	case Records:
		var rows []map[string]json.RawMessage
		if err := decoder.Decode(&rows); err != nil || len(rows) == 0 {
			c.syntax = true
			return
		}
		for _, row := range rows {
			for name := range row {
				names = append(names, name)
			}
		}
	default:
		c.syntax = true
		return
	}
	if _, err := decoder.Token(); err != io.EOF {
		c.syntax = true
		return
	}
	c.fields(names)
}

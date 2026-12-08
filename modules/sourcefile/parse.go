package sourcefile

import (
	"bytes"
	"encoding/csv"
	"encoding/json"
	"errors"
	"io"
	"strconv"
	"strings"

	"github.com/myblueton-sw/hybrid_billing/packages/primitives/decimal"
)

type Cell struct {
	Text    string
	Null    bool
	Locator string
}

type Row struct {
	Locator string
	Key     string
	Cells   map[string]Cell
}

var errStop = errors.New("parse stopped at a limit")

func validCurrency(code string) bool {
	if len(code) != 3 {
		return false
	}
	for index := 0; index < 3; index++ {
		if code[index] < 'A' || code[index] > 'Z' {
			return false
		}
	}
	return true
}

func (c *check) fields(names []string) {
	seen := map[string]bool{}
	for _, name := range names {
		if c.expect.admits(name) || seen[name] {
			continue
		}
		seen[name] = true
		c.unexpected = append(c.unexpected, name)
	}
}

func (c *check) required(present func(string) bool) bool {
	complete := true
	for _, name := range c.expect.Required {
		if !present(name) {
			c.reason(MissingField)
			complete = false
		}
	}
	return complete
}

func (c *check) admitRow() error {
	c.rowCount++
	if c.rowCount > c.limits.Rows {
		c.reason(RowLimit)
		return errStop
	}
	return nil
}

func (c *check) admitCell(text string) error {
	c.cellCount++
	if c.cellCount > c.limits.Cells {
		c.reason(CellLimit)
		return errStop
	}
	if len(text) > c.limits.CellBytes {
		c.reason(CellTooLong)
		return errStop
	}
	return nil
}

func (c *check) values(row Row) {
	if c.expect.Amount != "" {
		amount, found := row.Cells[c.expect.Amount]
		if !found || amount.Null {
			c.reason(MalformedAmount)
		} else if _, err := decimal.Parse(c.expect.Profile, strings.TrimSpace(amount.Text)); err != nil {
			c.reason(MalformedAmount)
		}
	}
	if c.expect.Currency != "" {
		currency, found := row.Cells[c.expect.Currency]
		if !found || currency.Null || !validCurrency(currency.Text) {
			c.reason(MalformedCurrency)
		}
	}
}

func (c *check) keep(rows []Row) { c.keepRows(rows, true) }

func (c *check) keepRows(rows []Row, allowlisted bool) {
	for _, row := range rows {
		c.values(row)
		for name := range row.Cells {
			if c.expect.ignores(name) {
				delete(row.Cells, name)
			}
		}
	}
	c.rows = append(c.rows, rows...)
	c.parsed++
	if allowlisted {
		c.allowed++
	}
}

func (c *check) delimited(data []byte, prefix string) {
	reader := csv.NewReader(bytes.NewReader(bytes.TrimPrefix(data, []byte("\xef\xbb\xbf"))))
	reader.ReuseRecord = false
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
	c.fields(header)
	if !c.required(func(name string) bool { return names[name] }) {
		return
	}
	var rows []Row
	for number := 2; ; number++ {
		record, err := reader.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			c.syntax = true
			return
		}
		if c.admitRow() != nil {
			return
		}
		at := prefix + "csv:r" + strconv.Itoa(number)
		row := Row{Locator: at, Cells: make(map[string]Cell, len(record))}
		for index, text := range record {
			if c.admitCell(text) != nil {
				return
			}
			row.Cells[header[index]] = Cell{Text: text, Locator: at + ":c" + strconv.Itoa(index+1)}
		}
		rows = append(rows, row)
	}
	c.keep(rows)
}

func (c *check) object(fields map[string]json.RawMessage, at string) (Row, bool) {
	row := Row{Locator: at, Cells: make(map[string]Cell, len(fields))}
	names := make([]string, 0, len(fields))
	for name, raw := range fields {
		names = append(names, name)
		cell, ok := jsonCell(raw)
		if !ok {
			c.syntax = true
			return row, false
		}
		if c.admitCell(cell.Text) != nil {
			return row, false
		}
		cell.Locator = at
		row.Cells[name] = cell
	}
	c.fields(names)
	if !c.required(func(name string) bool { _, found := fields[name]; return found }) {
		return row, false
	}
	return row, true
}

func jsonCell(raw json.RawMessage) (Cell, bool) {
	trimmed := bytes.TrimSpace(raw)
	switch {
	case bytes.Equal(trimmed, []byte("null")):
		return Cell{Null: true}, true
	case len(trimmed) > 0 && trimmed[0] == '"':
		var text string
		if err := json.Unmarshal(trimmed, &text); err != nil {
			return Cell{}, false
		}
		return Cell{Text: text}, true
	case bytes.Equal(trimmed, []byte("true")), bytes.Equal(trimmed, []byte("false")):
		return Cell{Text: string(trimmed)}, true
	case len(trimmed) > 0 && (trimmed[0] == '-' || trimmed[0] >= '0' && trimmed[0] <= '9'):
		var number json.Number
		if err := json.Unmarshal(trimmed, &number); err != nil {
			return Cell{}, false
		}
		return Cell{Text: number.String()}, true
	}
	return Cell{}, false
}

type cellRow struct {
	Key   string
	Cells []struct {
		Name string
		Text string
		Null bool
	}
}

func (c *check) document(data []byte, prefix string) {
	trimmed := bytes.TrimLeft(bytes.TrimPrefix(data, []byte("\xef\xbb\xbf")), " \t\r\n")
	switch {
	case c.expect.Layout == Cells && len(trimmed) > 0 && trimmed[0] == '[':
		c.cellRows(trimmed, prefix)
	case c.expect.Layout == Records && len(trimmed) > 0 && trimmed[0] == '[':
		c.records(trimmed, prefix)
	case c.expect.Layout == Records && len(trimmed) > 0 && trimmed[0] == '{':
		c.lines(data, prefix)
	default:
		c.syntax = true
	}
}

func (c *check) cellRows(data []byte, prefix string) {
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	var raw []cellRow
	if err := decoder.Decode(&raw); err != nil || len(raw) == 0 {
		c.syntax = true
		return
	}
	if _, err := decoder.Token(); err != io.EOF {
		c.syntax = true
		return
	}
	var rows []Row
	for index, item := range raw {
		if c.admitRow() != nil {
			return
		}
		at := prefix + "cells:i" + strconv.Itoa(index+1)
		row := Row{Locator: at, Key: item.Key, Cells: make(map[string]Cell, len(item.Cells))}
		names := make([]string, 0, len(item.Cells))
		for _, cell := range item.Cells {
			if _, twice := row.Cells[cell.Name]; twice {
				c.syntax = true
				return
			}
			if c.admitCell(cell.Text) != nil {
				return
			}
			names = append(names, cell.Name)
			row.Cells[cell.Name] = Cell{Text: cell.Text, Null: cell.Null, Locator: at}
		}
		c.fields(names)
		if !c.required(func(name string) bool { _, found := row.Cells[name]; return found }) {
			return
		}
		rows = append(rows, row)
	}
	c.keep(rows)
}

func (c *check) records(data []byte, prefix string) {
	decoder := json.NewDecoder(bytes.NewReader(data))
	var raw []map[string]json.RawMessage
	if err := decoder.Decode(&raw); err != nil || len(raw) == 0 {
		c.syntax = true
		return
	}
	if _, err := decoder.Token(); err != io.EOF {
		c.syntax = true
		return
	}
	var rows []Row
	for index, fields := range raw {
		if c.admitRow() != nil {
			return
		}
		row, ok := c.object(fields, prefix+"json:i"+strconv.Itoa(index+1))
		if !ok {
			return
		}
		rows = append(rows, row)
	}
	c.keep(rows)
}

func (c *check) lines(data []byte, prefix string) {
	var rows []Row
	for number, line := range bytes.Split(data, []byte("\n")) {
		line = bytes.TrimSpace(bytes.TrimPrefix(line, []byte("\xef\xbb\xbf")))
		if len(line) == 0 {
			continue
		}
		if c.admitRow() != nil {
			return
		}
		decoder := json.NewDecoder(bytes.NewReader(line))
		var fields map[string]json.RawMessage
		if err := decoder.Decode(&fields); err != nil || fields == nil {
			c.syntax = true
			return
		}
		if _, err := decoder.Token(); err != io.EOF {
			c.syntax = true
			return
		}
		row, ok := c.object(fields, prefix+"jsonl:l"+strconv.Itoa(number+1))
		if !ok {
			return
		}
		rows = append(rows, row)
	}
	c.keep(rows)
}

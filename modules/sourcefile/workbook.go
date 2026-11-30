package sourcefile

import (
	"bytes"
	"encoding/xml"
	"io"
	"path"
	"sort"
	"strconv"
	"strings"
)

type sheetPart struct {
	number int
	data   []byte
}

type bookSheet struct {
	name string
	id   string
}

type relation struct {
	kind     string
	target   string
	external bool
}

var bookElements = map[string]bool{"workbook": true, "fileVersion": true, "workbookPr": true, "bookViews": true, "workbookView": true, "sheets": true, "sheet": true, "calcPr": true}

var sheetElements = map[string]bool{"sheetPr": true, "dimension": true, "sheetViews": true, "sheetFormatPr": true, "cols": true, "sheetData": true, "mergeCells": true,
	"printOptions": true, "pageMargins": true, "pageSetup": true}

func defaultSheetName(name string) bool {
	digits, found := strings.CutPrefix(name, "Sheet")
	number, err := strconv.Atoi(digits)
	return found && err == nil && number > 0 && strconv.Itoa(number) == digits
}

func resolvePart(target string) (string, bool) {
	var joined string
	if strings.HasPrefix(target, "/") {
		joined = path.Clean(target[1:])
	} else {
		joined = path.Clean("xl/" + target)
	}
	if target == "" || joined == "." || joined == ".." || strings.HasPrefix(joined, "../") || strings.Contains(target, "\\") {
		return "", false
	}
	return joined, true
}

func (c *check) bookSheets(data []byte) ([]bookSheet, bool, bool) {
	decoder := xml.NewDecoder(bytes.NewReader(data))
	var sheets []bookSheet
	clean, root := true, false
	for {
		token, err := decoder.Token()
		if err == io.EOF {
			return sheets, clean, root
		}
		if err != nil {
			c.syntax = true
			return nil, false, false
		}
		start, ok := token.(xml.StartElement)
		if !ok {
			continue
		}
		if !root && start.Name.Local != "workbook" {
			c.syntax = true
			return nil, false, false
		}
		root = true
		if !bookElements[start.Name.Local] {
			clean = false
			if err := decoder.Skip(); err != nil {
				c.syntax = true
				return nil, false, false
			}
			continue
		}
		if start.Name.Local == "sheet" {
			sheet := bookSheet{name: attribute(start, "name"), id: attribute(start, "id")}
			if !defaultSheetName(sheet.name) {
				clean = false
			}
			sheets = append(sheets, sheet)
		}
	}
}

func (c *check) bookRelations(data []byte) (map[string]relation, bool) {
	decoder := xml.NewDecoder(bytes.NewReader(data))
	out := map[string]relation{}
	for {
		token, err := decoder.Token()
		if err == io.EOF {
			return out, true
		}
		if err != nil {
			c.syntax = true
			return nil, false
		}
		start, ok := token.(xml.StartElement)
		if !ok || start.Name.Local != "Relationship" {
			continue
		}
		id := attribute(start, "Id")
		if _, twice := out[id]; twice || id == "" {
			c.syntax = true
			return nil, false
		}
		out[id] = relation{kind: attribute(start, "Type"), target: attribute(start, "Target"), external: strings.EqualFold(attribute(start, "TargetMode"), "External")}
	}
}

func relationKind(held relation, kind string) bool {
	return !held.external && strings.HasSuffix(held.kind, "/"+kind)
}

func textOf(decoder *xml.Decoder, end string) (string, error) {
	var text strings.Builder
	depth, skip := 0, 0
	for {
		token, err := decoder.Token()
		if err != nil {
			return "", err
		}
		switch t := token.(type) {
		case xml.StartElement:
			depth++
			if t.Name.Local == "rPh" && skip == 0 {
				skip = depth
			}
		case xml.EndElement:
			if depth == 0 && t.Name.Local == end {
				return text.String(), nil
			}
			if skip == depth {
				skip = 0
			}
			depth--
		case xml.CharData:
			if skip == 0 {
				text.Write(t)
			}
		}
	}
}

func (c *check) sharedStrings(data []byte) ([]string, bool) {
	decoder := xml.NewDecoder(bytes.NewReader(data))
	var out []string
	for {
		token, err := decoder.Token()
		if err == io.EOF {
			return out, true
		}
		if err != nil {
			c.syntax = true
			return nil, false
		}
		start, ok := token.(xml.StartElement)
		if !ok || start.Name.Local != "si" {
			continue
		}
		if len(out) >= c.limits.SharedStrings {
			c.reason(SharedStringsLimit)
			return nil, false
		}
		text, err := textOf(decoder, "si")
		if err != nil {
			c.syntax = true
			return nil, false
		}
		if len(text) > c.limits.CellBytes {
			c.reason(CellTooLong)
			return nil, false
		}
		out = append(out, text)
	}
}

func columnOf(reference string) (int, int, bool) {
	column, index := 0, 0
	for index < len(reference) && reference[index] >= 'A' && reference[index] <= 'Z' {
		column = column*26 + int(reference[index]-'A'+1)
		index++
		if column > 16384 {
			return 0, 0, false
		}
	}
	row, err := strconv.Atoi(reference[index:])
	if index == 0 || err != nil || row < 1 || strconv.Itoa(row) != reference[index:] {
		return 0, 0, false
	}
	return column, row, true
}

func columnName(column int) string {
	var name []byte
	for column > 0 {
		column--
		name = append([]byte{byte('A' + column%26)}, name...)
		column /= 26
	}
	return string(name)
}

type sheetCell struct {
	column int
	row    int
	text   string
	null   bool
}

func attribute(start xml.StartElement, name string) string {
	for _, held := range start.Attr {
		if held.Name.Local == name {
			return held.Value
		}
	}
	return ""
}

func (c *check) sheetCell(decoder *xml.Decoder, start xml.StartElement, shared []string) (sheetCell, bool) {
	column, row, ok := columnOf(attribute(start, "r"))
	if !ok {
		c.syntax = true
		return sheetCell{}, false
	}
	kind := attribute(start, "t")
	value, inline, seen, formula := "", "", false, false
	for {
		token, err := decoder.Token()
		if err != nil {
			c.syntax = true
			return sheetCell{}, false
		}
		switch t := token.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case "v":
				if value, err = textOf(decoder, "v"); err != nil {
					c.syntax = true
					return sheetCell{}, false
				}
				seen = true
			case "is":
				if inline, err = textOf(decoder, "is"); err != nil {
					c.syntax = true
					return sheetCell{}, false
				}
				seen = true
			case "f":
				formula = true
				if err := decoder.Skip(); err != nil {
					c.syntax = true
					return sheetCell{}, false
				}
			default:
				if err := decoder.Skip(); err != nil {
					c.syntax = true
					return sheetCell{}, false
				}
			}
		case xml.EndElement:
			if formula {
				c.reason(FormulaCell)
				return sheetCell{}, false
			}
			out := sheetCell{column: column, row: row, null: !seen}
			switch kind {
			case "s":
				index, err := strconv.Atoi(value)
				if err != nil || index < 0 || index >= len(shared) {
					c.syntax = true
					return sheetCell{}, false
				}
				out.text = shared[index]
				c.sharedUsed[index] = true
			case "inlineStr":
				out.text = inline
			case "", "n", "str", "b", "e", "d":
				out.text = value
			default:
				c.syntax = true
				return sheetCell{}, false
			}
			if c.admitCell(out.text) != nil {
				return sheetCell{}, false
			}
			return out, true
		}
	}
}

func (c *check) sheet(part sheetPart, shared []string, prefix string) ([]Row, bool, bool) {
	if int64(len(part.data)) > c.limits.SheetBytes {
		c.reason(SheetLimit)
		return nil, false, false
	}
	decoder := xml.NewDecoder(bytes.NewReader(part.data))
	var cells []sheetCell
	depth, clean := 0, true
	for {
		token, err := decoder.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			c.syntax = true
			return nil, false, false
		}
		switch t := token.(type) {
		case xml.StartElement:
			switch {
			case depth == 0 && t.Name.Local != "worksheet":
				c.syntax = true
				return nil, false, false
			case depth == 1 && !sheetElements[t.Name.Local]:
				clean = false
				if err := decoder.Skip(); err != nil {
					c.syntax = true
					return nil, false, false
				}
			case t.Name.Local == "c":
				cell, ok := c.sheetCell(decoder, t, shared)
				if !ok {
					return nil, false, false
				}
				cells = append(cells, cell)
			default:
				depth++
			}
		case xml.EndElement:
			depth--
		}
	}
	sort.SliceStable(cells, func(i, j int) bool {
		if cells[i].row != cells[j].row {
			return cells[i].row < cells[j].row
		}
		return cells[i].column < cells[j].column
	})
	sheet := prefix + "xlsx:s" + strconv.Itoa(part.number)
	header := map[int]string{}
	names := map[string]bool{}
	headerRow := 0
	var rows []Row
	current := -1
	for index, cell := range cells {
		if index > 0 && cells[index-1].row == cell.row && cells[index-1].column == cell.column {
			c.syntax = true
			return nil, false, false
		}
		if headerRow == 0 {
			headerRow = cell.row
		}
		if cell.row == headerRow {
			name := strings.TrimSpace(cell.text)
			if cell.null || name == "" || names[name] {
				c.syntax = true
				return nil, false, false
			}
			header[cell.column], names[name] = name, true
			continue
		}
		name, named := header[cell.column]
		if !named {
			if cell.null || cell.text == "" {
				continue
			}
			c.syntax = true
			return nil, false, false
		}
		if current < 0 || rows[current].Locator != sheet+":r"+strconv.Itoa(cell.row) {
			if c.admitRow() != nil {
				return nil, false, false
			}
			rows = append(rows, Row{Locator: sheet + ":r" + strconv.Itoa(cell.row), Cells: map[string]Cell{}})
			current = len(rows) - 1
		}
		rows[current].Cells[name] = Cell{Text: cell.text, Null: cell.null, Locator: sheet + ":" + columnName(cell.column) + strconv.Itoa(cell.row)}
	}
	ordered := make([]string, 0, len(names))
	for name := range names {
		ordered = append(ordered, name)
	}
	sort.Strings(ordered)
	c.fields(ordered)
	if len(names) > 0 && !c.required(func(name string) bool { return names[name] }) {
		return nil, false, false
	}
	return rows, clean, true
}

func (c *check) workbook(parts map[string][]byte, prefix string) {
	book, relations := parts["xl/workbook.xml"], parts["xl/_rels/workbook.xml.rels"]
	if book == nil || relations == nil {
		c.syntax = true
		return
	}
	listed, clean, ok := c.bookSheets(book)
	if !ok {
		return
	}
	related, ok := c.bookRelations(relations)
	if !ok {
		return
	}
	known := map[string]bool{"[Content_Types].xml": true, "_rels/.rels": true, "xl/workbook.xml": true, "xl/_rels/workbook.xml.rels": true}
	sharedName := ""
	for _, held := range related {
		name, resolved := resolvePart(held.target)
		switch {
		case !resolved:
		case relationKind(held, "styles"), relationKind(held, "theme"):
			known[name] = true
		case relationKind(held, "sharedStrings"):
			known[name], sharedName = true, name
		}
	}
	var sheets []sheetPart
	for index, listedSheet := range listed {
		held, found := related[listedSheet.id]
		name, resolved := resolvePart(held.target)
		data, present := parts[name]
		if !found || !resolved || !present || !relationKind(held, "worksheet") || known[name] {
			c.syntax = true
			return
		}
		known[name] = true
		sheets = append(sheets, sheetPart{number: index + 1, data: data})
	}
	for name := range parts {
		if !known[name] {
			clean = false
		}
	}
	var shared []string
	if data, present := parts[sharedName]; sharedName != "" && present {
		if shared, ok = c.sharedStrings(data); !ok {
			return
		}
	}
	var rows []Row
	c.sharedUsed = map[int]bool{}
	for _, part := range sheets {
		found, sheetClean, ok := c.sheet(part, shared, prefix)
		if !ok {
			return
		}
		clean = clean && sheetClean
		rows = append(rows, found...)
	}
	if len(c.sharedUsed) != len(shared) {
		clean = false
	}
	c.keepRows(rows, clean)
}

package poolinputs

import (
	"reflect"
	"time"
)

const day = 24 * time.Hour

func absent(port any) bool {
	if port == nil {
		return true
	}
	value := reflect.ValueOf(port)
	return value.Kind() == reflect.Pointer && value.IsNil()
}

func moment(line Line, field string) (time.Time, bool) {
	cell := line.Cells[field]
	if cell.Null {
		return time.Time{}, false
	}
	at, err := time.Parse(time.RFC3339Nano, cell.Text)
	return at.UTC(), err == nil
}

func spanOf(in Inputs, line Line) (Span, time.Time, time.Time, bool) {
	account := line.Cells[in.Fields.Account]
	start, started := moment(line, in.Fields.ChargeStart)
	end, ended := moment(line, in.Fields.ChargeEnd)
	if account.Null || !validID(account.Text) || !started || !ended || end.Before(start) {
		return Span{}, time.Time{}, time.Time{}, false
	}
	from := start.Truncate(day)
	last := from
	if end.After(start) {
		last = end.Add(-time.Nanosecond).Truncate(day)
	}
	until := last.Add(day)
	return Span{Account: account.Text, From: from.Format(time.DateOnly), Until: until.Format(time.DateOnly)}, from, until, true
}

func covers(segments []Segment, from, until time.Time) bool {
	cursor := from
	for _, segment := range segments {
		if !segment.From.Equal(cursor) || !segment.Until.After(segment.From) || segment.Until.After(until) ||
			!segment.Until.Equal(segment.Until.Truncate(day)) || segment.Pool != "" && !validID(segment.Pool) {
			return false
		}
		cursor = segment.Until
	}
	return cursor.Equal(until)
}

func Load(workspace string, in Inputs, source LineSource, members MemberSource, limits Limits) (Batch, error) {
	if !validID(workspace) || !limits.valid() || !in.valid(limits.Map) || absent(source) || absent(members) {
		return Batch{}, ErrInvalid
	}
	batch := Batch{Members: map[Span][]Segment{}}
	seen := map[string]bool{}
	after := ""
	for pages := 0; ; pages++ {
		if pages > limits.Lines/limits.Page+1 {
			return Batch{}, ErrPort
		}
		page, err := source.Lines(workspace, in.CountKey, after, limits.Page)
		if err != nil {
			return Batch{}, ErrPort
		}
		if page.Run != in.Run || page.Manifest != in.Manifest || page.Standing != Counted {
			return Batch{}, ErrEvidenceStale
		}
		if len(page.Lines) > limits.Page {
			return Batch{}, ErrPort
		}
		for _, line := range page.Lines {
			if !validID(line.ID) || seen[line.ID] {
				return Batch{}, ErrPort
			}
			seen[line.ID] = true
			if len(seen) > limits.Lines {
				return Batch{}, ErrLimit
			}
			batch.Lines = append(batch.Lines, line)
		}
		if page.Next == "" {
			break
		}
		after = page.Next
	}
	for _, line := range batch.Lines {
		span, from, until, readable := spanOf(in, line)
		if _, known := batch.Members[span]; !readable || known {
			continue
		}
		segments, err := members.Segments(workspace, in.Revision, span.Account, from, until)
		if err != nil || !covers(segments, from, until) {
			return Batch{}, ErrPort
		}
		batch.Members[span] = append([]Segment(nil), segments...)
	}
	return batch, nil
}

package appendjournal

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sync"
)

const (
	MaxLine  = 1 << 20
	minBound = 1 << 16
)

var (
	ErrInvalid   = errors.New("invalid journal options or record")
	ErrUnsafe    = errors.New("the journal location is not owner-only or not a regular file")
	ErrLocked    = errors.New("the journal is in use by another process")
	ErrCorrupt   = errors.New("the journal does not verify")
	ErrTruncated = errors.New("the journal is shorter than its confirmed head")
	ErrFull      = errors.New("the journal reached its size bound")
	ErrClosed    = errors.New("the journal is closed or failed")
)

type Options struct {
	Dir      string
	Name     string
	MaxBytes int64
	DropTorn bool
}

type Entry struct {
	Seq  uint64
	Kind string
	Body json.RawMessage
}

type line struct {
	Seq  uint64          `json:"seq"`
	Prev string          `json:"prev"`
	Kind string          `json:"kind"`
	Body json.RawMessage `json:"body"`
	Sum  string          `json:"sum"`
}

type head struct {
	Seq uint64 `json:"seq"`
	Sum string `json:"sum"`
}

type Journal struct {
	mu     sync.Mutex
	sys    platform
	dir    string
	path   string
	head   string
	file   *os.File
	max    int64
	size   int64
	seq    uint64
	last   string
	closed bool
	torn   bool
	drop   int64
}

func validName(name string) bool {
	if name == "" || len(name) > 64 {
		return false
	}
	for index := 0; index < len(name); index++ {
		c := name[index]
		if !(c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || c == '-' || c == '_') {
			return false
		}
	}
	return true
}

func validKind(kind string) bool { return validName(kind) }

func sumOf(seq uint64, prev, kind string, body []byte) string {
	hashed := sha256.Sum256([]byte(fmt.Sprintf("%d\n%s\n%s\n%s", seq, prev, kind, body)))
	return hex.EncodeToString(hashed[:])
}

func Open(o Options) (*Journal, []Entry, error) {
	if o.Dir == "" || !validName(o.Name) || o.MaxBytes < minBound {
		return nil, nil, ErrInvalid
	}
	sys := platform{}
	if err := os.MkdirAll(o.Dir, 0o700); err != nil {
		return nil, nil, err
	}
	info, err := os.Lstat(o.Dir)
	if err != nil {
		return nil, nil, err
	}
	if err := sys.checkDir(info); err != nil {
		return nil, nil, err
	}
	j := &Journal{sys: sys, dir: o.Dir, path: filepath.Join(o.Dir, o.Name+".jsonl"), head: filepath.Join(o.Dir, o.Name+".head"), max: o.MaxBytes, torn: o.DropTorn}
	file, err := sys.openFile(j.path, false)
	if errors.Is(err, fs.ErrNotExist) {
		file, err = sys.openFile(j.path, true)
		if err == nil {
			err = sys.syncDir(o.Dir)
		}
	}
	if err != nil {
		return nil, nil, err
	}
	if err := sys.lock(file); err != nil {
		file.Close()
		return nil, nil, err
	}
	j.file = file
	entries, err := j.load()
	if err != nil {
		file.Close()
		return nil, nil, err
	}
	return j, entries, nil
}

func (j *Journal) load() ([]Entry, error) {
	data, err := io.ReadAll(io.NewSectionReader(j.file, 0, 1<<62))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > j.max {
		return nil, ErrFull
	}
	whole := bytes.LastIndexByte(data, '\n') + 1
	tail := len(data) - whole
	if tail > 0 && (!j.torn || tail > MaxLine) {
		return nil, ErrTruncated
	}
	data = data[:whole]
	entries, sums := []Entry{}, []string{}
	for _, raw := range bytes.SplitAfter(data, []byte("\n")) {
		if len(raw) == 0 {
			continue
		}
		var parsed line
		decoder := json.NewDecoder(bytes.NewReader(raw))
		decoder.DisallowUnknownFields()
		if len(raw) > MaxLine || decoder.Decode(&parsed) != nil || parsed.Seq != j.seq+1 || parsed.Prev != j.last || !validKind(parsed.Kind) {
			return nil, ErrCorrupt
		}
		if parsed.Sum != sumOf(parsed.Seq, parsed.Prev, parsed.Kind, parsed.Body) {
			return nil, ErrCorrupt
		}
		j.seq, j.last = parsed.Seq, parsed.Sum
		entries = append(entries, Entry{Seq: parsed.Seq, Kind: parsed.Kind, Body: parsed.Body})
		sums = append(sums, parsed.Sum)
	}
	confirmed, err := j.readHead()
	switch {
	case err != nil && !errors.Is(err, fs.ErrNotExist):
		return nil, err
	case err != nil && j.seq > 1:
		return nil, ErrTruncated
	case err == nil && confirmed.Seq > j.seq:
		return nil, ErrTruncated
	case err == nil && confirmed.Seq > 0 && sums[confirmed.Seq-1] != confirmed.Sum:
		return nil, ErrCorrupt
	case err == nil && j.seq > confirmed.Seq+1:
		return nil, ErrCorrupt
	}
	if tail > 0 {
		if err := j.file.Truncate(int64(whole)); err != nil {
			return nil, err
		}
		if err := j.file.Sync(); err != nil {
			return nil, err
		}
		j.drop = int64(tail)
	}
	j.size = int64(whole)
	if err := j.writeHead(); err != nil {
		return nil, err
	}
	return entries, nil
}

func (j *Journal) readHead() (head, error) {
	file, err := j.sys.openFile(j.head, false)
	if err != nil {
		return head{}, err
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, 1024))
	if err != nil {
		return head{}, err
	}
	var parsed head
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if decoder.Decode(&parsed) != nil {
		return head{}, ErrCorrupt
	}
	return parsed, nil
}

func (j *Journal) writeHead() error {
	temporary := j.head + ".tmp"
	if err := os.Remove(temporary); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	file, err := j.sys.openFile(temporary, true)
	if err != nil {
		return err
	}
	data, _ := json.Marshal(head{Seq: j.seq, Sum: j.last})
	_, err = file.Write(data)
	err = errors.Join(err, file.Sync(), file.Close())
	if err != nil {
		return err
	}
	if err := os.Rename(temporary, j.head); err != nil {
		return err
	}
	return j.sys.syncDir(j.dir)
}

func (j *Journal) Append(kind string, body any) error {
	encoded, err := json.Marshal(body)
	if err != nil {
		return ErrInvalid
	}
	return j.write(kind, encoded, true)
}

func (j *Journal) AppendPlain(kind string, body json.RawMessage) error {
	var compacted bytes.Buffer
	if json.Compact(&compacted, body) != nil {
		return ErrInvalid
	}
	return j.write(kind, compacted.Bytes(), false)
}

func encodeLine(next line, escape bool) []byte {
	if escape {
		data, _ := json.Marshal(next)
		return append(data, '\n')
	}
	var buffer bytes.Buffer
	encoder := json.NewEncoder(&buffer)
	encoder.SetEscapeHTML(false)
	_ = encoder.Encode(next)
	return buffer.Bytes()
}

func (j *Journal) write(kind string, encoded []byte, escape bool) error {
	if !validKind(kind) {
		return ErrInvalid
	}
	j.mu.Lock()
	defer j.mu.Unlock()
	if j.closed {
		return ErrClosed
	}
	next := line{Seq: j.seq + 1, Prev: j.last, Kind: kind, Body: encoded}
	next.Sum = sumOf(next.Seq, next.Prev, next.Kind, next.Body)
	data := encodeLine(next, escape)
	if len(data) > MaxLine {
		return ErrInvalid
	}
	if j.size+int64(len(data)) > j.max {
		return ErrFull
	}
	if _, err := j.file.Seek(0, io.SeekEnd); err != nil {
		j.closed = true
		return errors.Join(ErrClosed, err)
	}
	if _, err := j.file.Write(data); err != nil {
		j.closed = true
		return errors.Join(ErrClosed, err)
	}
	if err := j.file.Sync(); err != nil {
		j.closed = true
		return errors.Join(ErrClosed, err)
	}
	j.size += int64(len(data))
	j.seq, j.last = next.Seq, next.Sum
	if err := j.writeHead(); err != nil {
		j.closed = true
		return errors.Join(ErrClosed, err)
	}
	return nil
}

func (j *Journal) Dropped() int64 {
	j.mu.Lock()
	defer j.mu.Unlock()
	return j.drop
}

func (j *Journal) Size() int64 {
	j.mu.Lock()
	defer j.mu.Unlock()
	return j.size
}

func (j *Journal) Close() error {
	if j == nil {
		return nil
	}
	j.mu.Lock()
	defer j.mu.Unlock()
	j.closed = true
	if j.file == nil {
		return nil
	}
	err := j.file.Close()
	j.file = nil
	return err
}

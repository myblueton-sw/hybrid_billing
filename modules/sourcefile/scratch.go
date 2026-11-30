package sourcefile

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/binary"
	"io"
)

const scratchChunk = 64 << 10

type scratch struct {
	key    []byte
	aead   cipher.AEAD
	sealed [][]byte
	open   []byte
	size   int64
	limit  int64
}

func newScratch(limit int64) (*scratch, error) {
	key := make([]byte, 32)
	if _, err := rand.Read(key); err != nil {
		return nil, err
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	return &scratch{key: key, aead: aead, limit: limit, open: make([]byte, 0, scratchChunk)}, nil
}

func (s *scratch) nonce(index int) []byte {
	nonce := make([]byte, s.aead.NonceSize())
	binary.BigEndian.PutUint64(nonce[len(nonce)-8:], uint64(index))
	return nonce
}

func (s *scratch) Write(p []byte) (int, error) {
	if s.aead == nil {
		return 0, ErrInvalid
	}
	if s.size+int64(len(p)) > s.limit {
		return 0, errTooLarge
	}
	written := 0
	for len(p) > 0 {
		room := scratchChunk - len(s.open)
		take := min(room, len(p))
		s.open = append(s.open, p[:take]...)
		p = p[take:]
		written += take
		s.size += int64(take)
		if len(s.open) == scratchChunk {
			s.flush()
		}
	}
	return written, nil
}

func (s *scratch) flush() {
	if len(s.open) == 0 {
		return
	}
	s.sealed = append(s.sealed, s.aead.Seal(nil, s.nonce(len(s.sealed)), s.open, nil))
	clear(s.open)
	s.open = s.open[:0]
}

func (s *scratch) finish() { s.flush() }

func (s *scratch) chunk(index int) ([]byte, error) {
	if s.aead == nil || index >= len(s.sealed) {
		return nil, ErrInvalid
	}
	return s.aead.Open(nil, s.nonce(index), s.sealed[index], nil)
}

func (s *scratch) ReadAt(p []byte, offset int64) (int, error) {
	if offset < 0 {
		return 0, ErrInvalid
	}
	read := 0
	for read < len(p) {
		at := offset + int64(read)
		if at >= s.size {
			return read, io.EOF
		}
		plain, err := s.chunk(int(at / scratchChunk))
		if err != nil {
			return read, err
		}
		read += copy(p[read:], plain[at%scratchChunk:])
		clear(plain)
	}
	return read, nil
}

func (s *scratch) bytes() ([]byte, error) {
	out := make([]byte, s.size)
	if _, err := s.ReadAt(out, 0); err != nil && err != io.EOF {
		clear(out)
		return nil, err
	}
	return out, nil
}

func (s *scratch) wipe() {
	for _, held := range s.sealed {
		clear(held)
	}
	clear(s.open)
	clear(s.key)
	s.sealed, s.open, s.key, s.aead, s.size = nil, nil, nil, nil, 0
}

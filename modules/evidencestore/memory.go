package evidencestore

import (
	"encoding/hex"
	"io"
)

type object struct {
	workspace string
	artifact  string
	digest    string
	size      int64
	location  string
	keyID     string
	nonce     []byte
	sealed    []byte
	receipt   string
	failed    error
}

type memory struct {
	budget   int64
	used     int64
	reserved int64
	objects  map[string]*object
}

func newMemory(budget int64) *memory {
	return &memory{budget: budget, objects: map[string]*object{}}
}

func (m *memory) reserve(sealed int64) bool {
	if m.used+m.reserved+sealed > m.budget {
		return false
	}
	m.reserved += sealed
	return true
}

func (m *memory) release(sealed int64) {
	m.reserved -= sealed
}

func (m *memory) free(location string) bool {
	_, taken := m.objects[location]
	return !taken
}

func (m *memory) keep(made *object) {
	m.reserved -= int64(len(made.sealed))
	m.used += int64(len(made.sealed))
	m.objects[made.location] = made
}

func (m *memory) drop(location string) {
	held := m.objects[location]
	if held == nil {
		return
	}
	m.used -= int64(len(held.sealed))
	delete(m.objects, location)
	held.sealed = nil
}

func token(random io.Reader, prefix string) (string, error) {
	value := make([]byte, 16)
	if _, err := io.ReadFull(random, value); err != nil {
		return "", err
	}
	return prefix + hex.EncodeToString(value), nil
}

func nonce(random io.Reader) ([]byte, error) {
	value := make([]byte, nonceBytes)
	if _, err := io.ReadFull(random, value); err != nil {
		return nil, err
	}
	return value, nil
}

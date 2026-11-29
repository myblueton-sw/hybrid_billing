package evidencestore

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"io"
)

const aadDomain = "hb_evidencestore_object_v1"

type keyring struct {
	current string
	keys    map[string]cipher.AEAD
	seals   uint64
	limit   uint64
}

func (k *keyring) count() bool {
	if k.seals >= k.limit {
		return false
	}
	k.seals++
	return true
}

func (keyring) Format(state fmt.State, _ rune) {
	io.WriteString(state, "keyring(redacted)")
}

func newKeyring(random io.Reader) (*keyring, error) {
	material := make([]byte, keyBytes)
	defer clear(material)
	if _, err := io.ReadFull(random, material); err != nil {
		return nil, err
	}
	block, err := aes.NewCipher(material)
	if err != nil {
		return nil, err
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	label := make([]byte, 8)
	if _, err := io.ReadFull(random, label); err != nil {
		return nil, err
	}
	id := KeyResponsibility + ":" + hex.EncodeToString(label)
	return &keyring{current: id, keys: map[string]cipher.AEAD{id: aead}, limit: MaxSealsPerKey}, nil
}

func bind(fields ...string) []byte {
	var out []byte
	for _, field := range fields {
		out = binary.BigEndian.AppendUint64(out, uint64(len(field)))
		out = append(out, field...)
	}
	return out
}

func aad(workspaceID, artifactID, digest, location, keyID string) []byte {
	return bind(aadDomain, workspaceID, artifactID, digest, location, keyID)
}

func digestOf(plain []byte) string {
	sum := sha256.Sum256(plain)
	return hex.EncodeToString(sum[:])
}

func sameDigest(left, right string) bool {
	return subtle.ConstantTimeCompare([]byte(left), []byte(right)) == 1
}

func (o *object) seal(aead cipher.AEAD, plain []byte) {
	o.sealed = aead.Seal(nil, o.nonce, plain, aad(o.workspace, o.artifact, o.digest, o.location, o.keyID))
}

func (o *object) open(ring *keyring) ([]byte, error) {
	return ring.open(o.keyID, o.nonce, o.sealed, o.size, o.digest, aad(o.workspace, o.artifact, o.digest, o.location, o.keyID))
}

func (k *keyring) open(keyID string, iv, sealed []byte, size int64, digest string, data []byte) ([]byte, error) {
	aead := k.keys[keyID]
	if aead == nil {
		return nil, ErrKeyUnavailable
	}
	if len(iv) != aead.NonceSize() || int64(len(sealed)) != size+int64(aead.Overhead()) {
		return nil, ErrCorrupted
	}
	plain, err := aead.Open(nil, iv, sealed, data)
	if err != nil {
		return nil, ErrCorrupted
	}
	if int64(len(plain)) != size || !sameDigest(digestOf(plain), digest) {
		clear(plain)
		return nil, ErrCorrupted
	}
	return plain, nil
}

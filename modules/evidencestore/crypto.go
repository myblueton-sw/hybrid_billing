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

func aad(workspaceID, artifactID, digest, location, keyID string) []byte {
	var out []byte
	for _, field := range []string{aadDomain, workspaceID, artifactID, digest, location, keyID} {
		out = binary.BigEndian.AppendUint64(out, uint64(len(field)))
		out = append(out, field...)
	}
	return out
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
	aead := ring.keys[o.keyID]
	if aead == nil {
		return nil, ErrKeyUnavailable
	}
	if len(o.nonce) != aead.NonceSize() || int64(len(o.sealed)) != o.size+int64(aead.Overhead()) {
		return nil, ErrCorrupted
	}
	plain, err := aead.Open(nil, o.nonce, o.sealed, aad(o.workspace, o.artifact, o.digest, o.location, o.keyID))
	if err != nil {
		return nil, ErrCorrupted
	}
	if int64(len(plain)) != o.size || !sameDigest(digestOf(plain), o.digest) {
		clear(plain)
		return nil, ErrCorrupted
	}
	return plain, nil
}

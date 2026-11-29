package evidencestore

import (
	"bytes"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"strings"
	"testing"

	"github.com/myblueton-sw/hybrid_billing/modules/evidence"
)

func TestTamperedCiphertextRefused(t *testing.T) {
	cases := []struct {
		name   string
		change func(*object)
	}{
		{"flipped ciphertext byte", func(o *object) { o.sealed[0] ^= 0x80 }},
		{"flipped tag byte", func(o *object) { o.sealed[len(o.sealed)-1] ^= 1 }},
		{"truncated", func(o *object) { o.sealed = o.sealed[:len(o.sealed)-1] }},
		{"changed nonce", func(o *object) { o.nonce[0] ^= 1 }},
		{"short nonce", func(o *object) { o.nonce = o.nonce[:8] }},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			r := newRig(t, MinBudgetMiB)
			body := []byte("tamper target body")
			receipt := r.register("ws1", "a1", body)
			c.change(r.object(receipt.Location))
			_, err := r.store.Get("ws1", "a1", sum(body), receipt.Location)
			want(t, err, ErrCorrupted)
			if lost, reason := r.loss("ws1", "a1", receipt.Location); !lost || reason != evidence.Corrupted {
				t.Fatalf("loss %v %s", lost, reason)
			}
			if r.store.Confirm("ws1", "a1", sum(body), receipt.Location, receipt.Receipt) {
				t.Fatal("a corrupt object is still confirmed")
			}
			_, err = r.store.Get("ws1", "a1", sum(body), receipt.Location)
			want(t, err, ErrCorrupted)
		})
	}
}

func TestSwappedCiphertextRefused(t *testing.T) {
	r := newRig(t, MinBudgetMiB)
	body := []byte("identical plaintext in every object")
	target := r.register("ws1", "a1", body)
	sources := map[string]Receipt{
		"another location":  r.put("ws1", "a1", body),
		"another artifact":  r.register("ws1", "a2", body),
		"another workspace": r.register("ws2", "a1", body),
	}
	original := r.object(target.Location)
	keepNonce, keepSealed := append([]byte{}, original.nonce...), append([]byte{}, original.sealed...)
	for name, source := range sources {
		t.Run(name, func(t *testing.T) {
			from := r.object(source.Location)
			original.failed, original.nonce, original.sealed = nil, append([]byte{}, from.nonce...), append([]byte{}, from.sealed...)
			_, err := r.store.Get("ws1", "a1", sum(body), target.Location)
			want(t, err, ErrCorrupted)
		})
	}
	fields := []struct {
		name   string
		change func(*object)
	}{
		{"workspace", func(o *object) { o.workspace = "ws9" }},
		{"artifact", func(o *object) { o.artifact = "a9" }},
		{"digest", func(o *object) { o.digest = sum([]byte("other")) }},
		{"location", func(o *object) { o.location = "pl-other" }},
	}
	for _, field := range fields {
		t.Run("changed "+field.name, func(t *testing.T) {
			changed := *original
			changed.failed, changed.nonce, changed.sealed = nil, keepNonce, keepSealed
			if _, err := changed.open(r.store.ring); err != nil {
				t.Fatalf("unchanged object does not open: %v", err)
			}
			field.change(&changed)
			_, err := changed.open(r.store.ring)
			want(t, err, ErrCorrupted)
		})
	}
	keyChanged := *original
	keyChanged.nonce, keyChanged.sealed, keyChanged.keyID = keepNonce, keepSealed, "installation:other"
	r.store.ring.keys["installation:other"] = r.store.ring.keys[r.store.ring.current]
	defer delete(r.store.ring.keys, "installation:other")
	_, err := keyChanged.open(r.store.ring)
	want(t, err, ErrCorrupted)
}

func TestWrongKeyIDIsKeyUnavailable(t *testing.T) {
	r := newRig(t, MinBudgetMiB)
	body := []byte("sealed under a retired key")
	receipt := r.register("ws1", "a1", body)
	r.object(receipt.Location).keyID = KeyResponsibility + ":0000000000000000"
	_, err := r.store.Get("ws1", "a1", sum(body), receipt.Location)
	want(t, err, ErrKeyUnavailable)
	if lost, reason := r.loss("ws1", "a1", receipt.Location); !lost || reason != evidence.KeyUnavailable {
		t.Fatalf("loss %v %s", lost, reason)
	}
	sweep, err := r.store.Sweep()
	if err != nil || sweep.Checked != 1 || len(sweep.Failed) != 1 || sweep.Failed[0].Reason != evidence.KeyUnavailable {
		t.Fatalf("sweep %+v %v", sweep, err)
	}
	gone := newRig(t, MinBudgetMiB)
	other := gone.register("ws1", "a1", body)
	delete(gone.store.ring.keys, gone.store.ring.current)
	_, err = gone.store.Get("ws1", "a1", sum(body), other.Location)
	want(t, err, ErrKeyUnavailable)
	if strings.Contains(ErrKeyUnavailable.Error(), hex.EncodeToString(testKey)) {
		t.Fatal("error names the key")
	}
}

func TestDigestCheckedAfterOpen(t *testing.T) {
	cases := []struct {
		name  string
		plain []byte
	}{
		{"same size, other bytes", []byte("bytes that differ in content!")},
		{"other size", []byte("short")},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			r := newRig(t, MinBudgetMiB)
			body := []byte("bytes that match the digest!!")
			receipt := r.register("ws1", "a1", body)
			held := r.object(receipt.Location)
			held.seal(r.store.ring.keys[held.keyID], c.plain)
			if len(c.plain) == len(body) {
				if _, err := r.store.ring.keys[held.keyID].Open(nil, held.nonce, held.sealed, aad(held.workspace, held.artifact, held.digest, held.location, held.keyID)); err != nil {
					t.Fatalf("resealed object does not authenticate: %v", err)
				}
			}
			_, err := r.store.Get("ws1", "a1", sum(body), receipt.Location)
			want(t, err, ErrCorrupted)
			if lost, reason := r.loss("ws1", "a1", receipt.Location); !lost || reason != evidence.Corrupted {
				t.Fatalf("loss %v %s", lost, reason)
			}
		})
	}
}

func TestSweepReportsCorruption(t *testing.T) {
	r := newRig(t, MinBudgetMiB)
	good := r.register("ws1", "good", []byte("good"))
	bad := r.register("ws2", "bad", []byte("bad!"))
	r.object(bad.Location).sealed[1] ^= 4
	sweep, err := r.store.Sweep()
	if err != nil || sweep.Checked != 2 || len(sweep.Failed) != 1 {
		t.Fatalf("sweep %+v %v", sweep, err)
	}
	if failed := sweep.Failed[0]; failed.Workspace != "ws2" || failed.Artifact != "bad" || failed.Location != bad.Location || failed.Reason != evidence.Corrupted {
		t.Fatalf("failure %+v", failed)
	}
	if lost, _ := r.loss("ws1", "good", good.Location); lost {
		t.Fatal("a good object was reported")
	}
	if lost, reason := r.loss("ws2", "bad", bad.Location); !lost || reason != evidence.Corrupted {
		t.Fatalf("loss %v %s", lost, reason)
	}
}

func TestNonceUniqueness(t *testing.T) {
	r := newRig(t, MinBudgetMiB)
	nonces, locations, receipts := map[string]bool{}, map[string]bool{}, map[string]bool{}
	body := []byte("same body")
	for index := 0; index < 5000; index++ {
		receipt := r.put("ws1", "a1", body)
		held := r.object(receipt.Location)
		if len(held.nonce) != nonceBytes {
			t.Fatalf("nonce of %d bytes", len(held.nonce))
		}
		if nonces[string(held.nonce)] || locations[receipt.Location] || receipts[receipt.Receipt] {
			t.Fatalf("repeat at object %d", index)
		}
		nonces[string(held.nonce)], locations[receipt.Location], receipts[receipt.Receipt] = true, true, true
	}
}

func TestKeyNeverFormatted(t *testing.T) {
	r := newRig(t, MinBudgetMiB)
	body := []byte("format body")
	receipt := r.register("ws1", "a1", body)
	r.object(receipt.Location).sealed[0] ^= 1
	sweep, _ := r.store.Sweep()
	values := []any{r.store, r.store.ring, *r.store.ring, receipt, Config{BudgetMiB: MinBudgetMiB}, sweep, sweep.Failed[0], struct{ S *Store }{r.store}, []any{r.store}}
	forbidden := []string{string(testKey), hex.EncodeToString(testKey), strings.ToUpper(hex.EncodeToString(testKey)), base64.StdEncoding.EncodeToString(testKey), base64.RawURLEncoding.EncodeToString(testKey), fmt.Sprint(testKey), fmt.Sprintf("%#v", testKey)}
	for _, value := range values {
		for _, verb := range []string{"%v", "%+v", "%#v", "%s", "%x", "%X", "%q", "%d"} {
			shown := fmt.Sprintf(verb, value)
			for _, secret := range forbidden {
				if strings.Contains(shown, secret) {
					t.Fatalf("%s of %T shows the key: %s", verb, value, shown)
				}
			}
		}
	}
	for _, err := range []error{ErrInvalid, ErrNotFound, ErrConflict, ErrRejected, ErrLimit, ErrCorrupted, ErrKeyUnavailable} {
		if bytes.Contains([]byte(err.Error()), testKey) || strings.Contains(err.Error(), hex.EncodeToString(testKey)) {
			t.Fatal("an error names the key")
		}
	}
}

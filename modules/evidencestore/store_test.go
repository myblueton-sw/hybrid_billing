package evidencestore

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"strings"
	"sync"
	"testing"

	"github.com/myblueton-sw/hybrid_billing/modules/evidence"
)

func TestRoundTrip(t *testing.T) {
	r := newRig(t, MinBudgetMiB)
	body := []byte(`{"charge":"12.30","currency":"KRW"}`)
	receipt := r.register("ws1", "a1", body)
	if receipt.KeyID == "" || !strings.HasPrefix(receipt.KeyID, KeyResponsibility+":") || receipt.Sealed != int64(len(body))+tagBytes {
		t.Fatalf("receipt %+v", receipt)
	}
	got, err := r.store.Get("ws1", "a1", sum(body), receipt.Location)
	if err != nil || !bytes.Equal(got, body) {
		t.Fatalf("get %q %v", got, err)
	}
	if bytes.Contains(r.object(receipt.Location).sealed, body) {
		t.Fatal("sealed object holds the plaintext")
	}
	copied, err := r.store.Copy("ws1", "a1", sum(body), receipt.Location)
	if err != nil || copied.Location == receipt.Location || copied.Receipt == receipt.Receipt {
		t.Fatalf("copy %+v %v", copied, err)
	}
	if _, err := r.reg.AddCustody("ws1", "a1", evidence.Custody{Kind: evidence.Product, Location: copied.Location, Receipt: copied.Receipt}); err != nil {
		t.Fatal(err)
	}
	again, err := r.store.Get("ws1", "a1", sum(body), copied.Location)
	if err != nil || !bytes.Equal(again, body) {
		t.Fatalf("copy get %q %v", again, err)
	}
	for _, probe := range []struct{ ws, art, digest string }{{"ws2", "a1", sum(body)}, {"ws1", "a2", sum(body)}, {"ws1", "a1", sum([]byte("other"))}} {
		_, err := r.store.Get(probe.ws, probe.art, probe.digest, receipt.Location)
		want(t, err, ErrNotFound)
	}
}

func TestCopyOfCorruptObjectRefused(t *testing.T) {
	r := newRig(t, MinBudgetMiB)
	body := []byte("copy source")
	receipt := r.register("ws1", "a1", body)
	r.object(receipt.Location).sealed[0] ^= 1
	_, err := r.store.Copy("ws1", "a1", sum(body), receipt.Location)
	want(t, err, ErrCorrupted)
	if len(r.store.data.objects) != 1 {
		t.Fatal("a copy of a corrupt object was stored")
	}
}

func TestPutRefusals(t *testing.T) {
	r := newRig(t, MinBudgetMiB)
	body := []byte("declared body")
	cases := []struct {
		name     string
		ws, art  string
		digest   string
		size     int64
		source   io.Reader
		expected error
	}{
		{"digest mismatch", "ws1", "a1", sum([]byte("other")), int64(len(body)), bytes.NewReader(body), ErrRejected},
		{"short source", "ws1", "a1", sum(body), int64(len(body)) + 1, bytes.NewReader(body), ErrRejected},
		{"long source", "ws1", "a1", sum(body[:4]), 4, bytes.NewReader(body), ErrRejected},
		{"zero size", "ws1", "a1", sum(nil), 0, bytes.NewReader(nil), ErrInvalid},
		{"bad workspace", "ws 1", "a1", sum(body), int64(len(body)), bytes.NewReader(body), ErrInvalid},
		{"bad artifact", "ws1", "", sum(body), int64(len(body)), bytes.NewReader(body), ErrInvalid},
		{"short digest", "ws1", "a1", sum(body)[:32], int64(len(body)), bytes.NewReader(body), ErrInvalid},
		{"upper digest", "ws1", "a1", strings.ToUpper(sum(body)), int64(len(body)), bytes.NewReader(body), ErrInvalid},
		{"nil source", "ws1", "a1", sum(body), int64(len(body)), nil, ErrInvalid},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			_, err := r.store.Put(c.ws, c.art, c.digest, c.size, c.source)
			want(t, err, c.expected)
		})
	}
	if len(r.store.data.objects) != 0 || r.store.data.used != 0 || r.store.data.reserved != 0 {
		t.Fatalf("refused puts left state: %d objects, %d used, %d reserved", len(r.store.data.objects), r.store.data.used, r.store.data.reserved)
	}
}

type untouched struct{ t *testing.T }

func (u untouched) Read([]byte) (int, error) {
	u.t.Fatal("an over-size source was read")
	return 0, io.EOF
}

func TestOverSizeAndBudget(t *testing.T) {
	r := newRig(t, MinBudgetMiB)
	_, err := r.store.Put("ws1", "big", strings.Repeat("0", 64), MaxObject+1, untouched{t})
	want(t, err, ErrLimit)
	half := bytes.Repeat([]byte{7}, (MinBudgetMiB<<20)/2-tagBytes)
	first := r.register("ws1", "h1", half)
	r.register("ws1", "h2", half)
	_, err = r.store.Put("ws1", "h3", sum([]byte{1}), 1, untouched{t})
	want(t, err, ErrLimit)
	deletion, err := r.reg.DeleteArtifact("ws1", "h1", evidence.WrongRegistration)
	if err != nil {
		t.Fatal(err)
	}
	if err := r.store.Remove("ws1", first, deletion.Tokens[0]); err != nil {
		t.Fatal(err)
	}
	r.put("ws1", "h3", []byte{1})
	if r.store.data.reserved != 0 {
		t.Fatalf("reservations left: %d", r.store.data.reserved)
	}
}

func TestMaximumObject(t *testing.T) {
	r := newRig(t, 65)
	body := bytes.Repeat([]byte{3}, MaxObject)
	receipt := r.put("ws1", "max", body)
	got, err := r.store.Get("ws1", "max", sum(body), receipt.Location)
	if err != nil || len(got) != MaxObject {
		t.Fatalf("max object: %d %v", len(got), err)
	}
}

func TestConfig(t *testing.T) {
	for _, budget := range []int{0, MinBudgetMiB - 1, MaxBudgetMiB + 1} {
		if _, err := New(Config{BudgetMiB: budget}); !errors.Is(err, ErrInvalid) {
			t.Fatalf("budget %d accepted", budget)
		}
	}
	if _, err := New(Config{BudgetMiB: DefaultBudgetMiB}); err != nil {
		t.Fatal(err)
	}
	if _, err := newStore(Config{BudgetMiB: MinBudgetMiB}, bytes.NewReader(make([]byte, 4))); !errors.Is(err, ErrInvalid) {
		t.Fatal("short key source accepted")
	}
	unbound, _ := New(Config{BudgetMiB: MinBudgetMiB})
	body := []byte("unbound")
	receipt, err := unbound.Put("ws1", "a1", sum(body), int64(len(body)), bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	_, err = unbound.Get("ws1", "a1", sum(body), receipt.Location)
	want(t, err, ErrInvalid)
	_, err = unbound.Sweep()
	want(t, err, ErrInvalid)
	r := newRig(t, MinBudgetMiB)
	want(t, r.store.Bind(r.reg), ErrConflict)
	var none *Store
	if _, err := none.Put("ws1", "a1", sum(body), 1, bytes.NewReader(body)); !errors.Is(err, ErrInvalid) || none.Confirm("ws1", "a1", sum(body), "x", "y") {
		t.Fatal("nil store answered")
	}
}

func TestReceiptsBindRegistration(t *testing.T) {
	r := newRig(t, MinBudgetMiB)
	body := []byte("receipt body")
	receipt := r.put("ws1", "a1", body)
	spec := func(ws, art, digest, location, token string) evidence.ArtifactSpec {
		return evidence.ArtifactSpec{WorkspaceID: ws, ID: art, Kind: evidence.Result, Version: "v1", Digest: digest, Size: int64(len(body)), Custody: evidence.Custody{Kind: evidence.Product, Location: location, Receipt: token}}
	}
	forged := []evidence.ArtifactSpec{
		spec("ws1", "a1", sum(body), receipt.Location, "rc-forged"),
		spec("ws1", "a2", sum(body), receipt.Location, receipt.Receipt),
		spec("ws2", "a1", sum(body), receipt.Location, receipt.Receipt),
		spec("ws1", "a1", sum([]byte("x")), receipt.Location, receipt.Receipt),
		spec("ws1", "a1", sum(body), "pl-unknown", receipt.Receipt),
	}
	for index, made := range forged {
		if _, err := r.reg.Register(made); !errors.Is(err, evidence.ErrRejected) {
			t.Fatalf("forged %d: %v", index, err)
		}
	}
	if _, err := r.reg.Register(spec("ws1", "a1", sum(body), receipt.Location, receipt.Receipt)); err != nil {
		t.Fatal(err)
	}
	other := r.put("ws1", "a3", body)
	if _, err := r.reg.AddCustody("ws1", "a1", evidence.Custody{Kind: evidence.Product, Location: other.Location, Receipt: other.Receipt}); !errors.Is(err, evidence.ErrRejected) {
		t.Fatalf("receipt for another artifact added: %v", err)
	}
}

func TestDeletionTokenFlow(t *testing.T) {
	r := newRig(t, MinBudgetMiB)
	body := []byte("to delete")
	first := r.register("ws1", "a1", body)
	second, err := r.store.Copy("ws1", "a1", sum(body), first.Location)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := r.reg.AddCustody("ws1", "a1", evidence.Custody{Kind: evidence.Product, Location: second.Location, Receipt: second.Receipt}); err != nil {
		t.Fatal(err)
	}
	early := evidence.DeletionToken{Location: first.Location, Token: "guess"}
	want(t, r.store.Remove("ws1", first, early), ErrRejected)
	deletion, err := r.reg.DeleteArtifact("ws1", "a1", evidence.WrongRegistration)
	if err != nil || len(deletion.Tokens) != 2 {
		t.Fatalf("deletion %+v %v", deletion, err)
	}
	tokens := map[string]evidence.DeletionToken{}
	for _, made := range deletion.Tokens {
		tokens[made.Location] = made
	}
	want(t, r.store.Remove("ws1", first, tokens[second.Location]), ErrRejected)
	want(t, r.store.Remove("ws1", first, evidence.DeletionToken{Location: first.Location, Token: "forged"}), ErrRejected)
	want(t, r.store.Remove("ws1", Receipt{Location: first.Location, Receipt: second.Receipt}, tokens[first.Location]), ErrRejected)
	want(t, r.store.Remove("ws1", first, evidence.DeletionToken{}), ErrInvalid)
	if _, err := r.store.Get("ws1", "a1", sum(body), first.Location); err != nil {
		t.Fatalf("refused removals removed the object: %v", err)
	}
	if err := r.store.Remove("ws1", first, tokens[first.Location]); err != nil {
		t.Fatal(err)
	}
	_, err = r.store.Get("ws1", "a1", sum(body), first.Location)
	want(t, err, ErrNotFound)
	want(t, r.store.Remove("ws1", first, tokens[first.Location]), ErrNotFound)
	want(t, r.reg.ConsumeDeletion("ws1", "a1", tokens[first.Location]), evidence.ErrConflict)
	if r.store.Confirm("ws1", "a1", sum(body), first.Location, first.Receipt) {
		t.Fatal("a removed receipt is still confirmed")
	}
	want(t, r.reg.ConsumeDeletion("ws1", "a1", tokens[second.Location]), nil)
	want(t, r.store.Remove("ws1", second, tokens[second.Location]), ErrConflict)
	if _, err := r.store.Get("ws1", "a1", sum(body), second.Location); err != nil {
		t.Fatalf("a used token removed the object: %v", err)
	}
	if _, kept := r.store.data.objects[first.Location]; kept {
		t.Fatal("a removed object is still stored")
	}
}

func TestRemoteKeyLossRefused(t *testing.T) {
	r := newRig(t, MinBudgetMiB)
	if _, err := r.reg.Register(evidence.ArtifactSpec{WorkspaceID: "ws1", ID: "r1", Kind: evidence.Result, Version: "v1", Digest: sum([]byte("r")), Size: 1, Custody: evidence.Custody{Kind: evidence.Remote, Location: "bucket:r1"}}); err != nil {
		t.Fatal(err)
	}
	_, err := r.reg.ReportLoss("ws1", "r1", evidence.Remote, "bucket:r1", evidence.KeyUnavailable)
	want(t, err, evidence.ErrRejected)
}

func TestConcurrentUse(t *testing.T) {
	r := newRig(t, MinBudgetMiB)
	var group sync.WaitGroup
	failures := make(chan error, 64)
	for worker := 0; worker < 8; worker++ {
		group.Add(1)
		go func(worker int) {
			defer group.Done()
			ws := fmt.Sprintf("ws%d", worker%2)
			for round := 0; round < 25; round++ {
				id := fmt.Sprintf("w%d-r%d", worker, round)
				body := []byte(id + strings.Repeat("x", round))
				receipt, err := r.store.Put(ws, id, sum(body), int64(len(body)), bytes.NewReader(body))
				if err != nil {
					failures <- err
					return
				}
				if _, err := r.reg.Register(evidence.ArtifactSpec{WorkspaceID: ws, ID: id, Kind: evidence.Result, Version: "v1", Digest: sum(body), Size: int64(len(body)), Custody: evidence.Custody{Kind: evidence.Product, Location: receipt.Location, Receipt: receipt.Receipt}}); err != nil {
					failures <- err
					return
				}
				got, err := r.store.Get(ws, id, sum(body), receipt.Location)
				if err != nil || !bytes.Equal(got, body) {
					failures <- fmt.Errorf("get %s: %v", id, err)
					return
				}
				deletion, err := r.reg.DeleteArtifact(ws, id, evidence.WrongRegistration)
				if err != nil {
					failures <- err
					return
				}
				var removed int
				var mu sync.Mutex
				var race sync.WaitGroup
				for twice := 0; twice < 2; twice++ {
					race.Add(1)
					go func() {
						defer race.Done()
						if r.store.Remove(ws, receipt, deletion.Tokens[0]) == nil {
							mu.Lock()
							removed++
							mu.Unlock()
						}
					}()
				}
				race.Wait()
				if removed != 1 {
					failures <- fmt.Errorf("%s removed %d times", id, removed)
					return
				}
			}
		}(worker)
	}
	group.Add(1)
	go func() {
		defer group.Done()
		for round := 0; round < 20; round++ {
			sweep, err := r.store.Sweep()
			if err != nil || len(sweep.Failed) != 0 {
				failures <- fmt.Errorf("sweep %+v %v", sweep, err)
				return
			}
		}
	}()
	group.Wait()
	close(failures)
	for err := range failures {
		t.Error(err)
	}
	if len(r.store.data.objects) != 0 || r.store.data.used != 0 || r.store.data.reserved != 0 {
		t.Fatalf("left %d objects, %d used, %d reserved", len(r.store.data.objects), r.store.data.used, r.store.data.reserved)
	}
}

func TestRemoveRefusesAnotherWorkspace(t *testing.T) {
	r := newRig(t, MinBudgetMiB)
	body := []byte("workspace two object")
	leaked := r.register("ws2", "a1", body)
	deletion, err := r.reg.DeleteArtifact("ws2", "a1", evidence.WrongRegistration)
	if err != nil {
		t.Fatal(err)
	}
	want(t, r.store.Remove("ws1", leaked, deletion.Tokens[0]), ErrNotFound)
	if _, kept := r.store.data.objects[leaked.Location]; !kept {
		t.Fatal("another workspace removed the object")
	}
	if err := r.store.Remove("ws2", leaked, deletion.Tokens[0]); err != nil {
		t.Fatalf("the owning workspace could not remove: %v", err)
	}
}

func TestSealLimitPerKey(t *testing.T) {
	r := newRig(t, MinBudgetMiB)
	r.store.ring.limit = 3
	body := []byte("counted seal")
	first := r.register("ws1", "a1", body)
	r.put("ws1", "a2", body)
	if _, err := r.store.Copy("ws1", "a1", sum(body), first.Location); err != nil {
		t.Fatal(err)
	}
	_, err := r.store.Put("ws1", "a3", sum(body), int64(len(body)), bytes.NewReader(body))
	want(t, err, ErrLimit)
	_, err = r.store.Copy("ws1", "a1", sum(body), first.Location)
	want(t, err, ErrLimit)
	if len(r.store.data.objects) != 3 || r.store.data.reserved != 0 || r.store.ring.seals != 3 {
		t.Fatalf("%d objects, %d reserved, %d seals", len(r.store.data.objects), r.store.data.reserved, r.store.ring.seals)
	}
	if fresh := newRig(t, MinBudgetMiB); fresh.store.ring.limit != MaxSealsPerKey || MaxSealsPerKey != 1<<32 {
		t.Fatal("the default seal limit is not 2^32")
	}
}

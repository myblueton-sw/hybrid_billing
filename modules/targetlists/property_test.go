package targetlists

import (
	"errors"
	"math/rand/v2"
	"sort"
	"strconv"
	"testing"
	"time"
)

type model struct {
	owner, workspace, digest string
	targets                  []string
	excluded                 map[string]bool
}

func TestPropertyListsNeverWidenAndReservationsMatchOpenLists(t *testing.T) {
	r := rand.New(rand.NewPCG(426, 11))
	for round := 0; round < 150; round++ {
		c := &clock{at: time.Date(2026, 11, 29, 9, 0, 0, 0, time.UTC)}
		reg, err := New(Limits{MaxTargets: 30, MaxChange: 6, OpenPer: 2, Capacity: 60, Lifetime: 10 * time.Minute}, c.now)
		if err != nil {
			t.Fatal(err)
		}
		open := map[string]*model{}
		owners, workspaces := []string{"o1", "o2", "o3"}, []string{"w1", "w2"}
		for step := 0; step < 60; step++ {
			owner, workspace := owners[r.IntN(len(owners))], workspaces[r.IntN(len(workspaces))]
			switch op := r.IntN(6); {
			case op == 0:
				n := 1 + r.IntN(25)
				targets := make([]string, n)
				for i := range targets {
					targets[i] = "t-" + strconv.Itoa(r.IntN(1000)) + "-" + strconv.Itoa(i)
				}
				f := Fix{Area: "a", Workspace: workspace, Owner: owner, Basis: "b", Revision: "r", Targets: targets, FixedAt: c.at, Bound: 30}
				v, err := reg.Fix(f)
				if err != nil {
					if !errors.Is(err, ErrOpen) && !errors.Is(err, ErrCapacity) {
						t.Fatalf("round %d: unexpected refusal %v", round, err)
					}
					continue
				}
				sorted := append([]string(nil), targets...)
				sort.Strings(sorted)
				open[v.ID] = &model{owner: owner, workspace: workspace, digest: v.Digest, targets: sorted, excluded: map[string]bool{}}
			case op <= 2 && len(open) > 0:
				id, m := pick(r, open)
				chosen := []string{}
				for i := 0; i < 1+r.IntN(4); i++ {
					chosen = append(chosen, m.targets[r.IntN(len(m.targets))])
				}
				exclude := op == 1
				var v View
				if exclude {
					v, err = reg.Exclude("a", m.workspace, m.owner, id, m.digest, chosen)
				} else {
					v, err = reg.Include("a", m.workspace, m.owner, id, m.digest, chosen)
				}
				if err != nil {
					t.Fatalf("round %d: change %v", round, err)
				}
				for _, x := range chosen {
					if exclude {
						m.excluded[x] = true
					} else {
						delete(m.excluded, x)
					}
				}
				m.digest = v.Digest
			case op == 3 && len(open) > 0:
				id, m := pick(r, open)
				if _, err := reg.Exclude("a", m.workspace, m.owner, id, m.digest, []string{"outside-the-list"}); !errors.Is(err, ErrInvalid) {
					t.Fatalf("round %d: an outside ID widened the list: %v", round, err)
				}
				if m.owner != owner {
					if _, err := reg.View("a", m.workspace, owner, id); !errors.Is(err, ErrNotFound) {
						t.Fatalf("round %d: another owner saw the list: %v", round, err)
					}
				}
			case op == 4 && len(open) > 0:
				id, m := pick(r, open)
				if r.IntN(2) == 0 {
					_, err = reg.Use("a", m.workspace, m.owner, id, m.digest)
				} else {
					_, err = reg.Discard("a", m.workspace, m.owner, id)
				}
				if err != nil {
					t.Fatalf("round %d: close %v", round, err)
				}
				delete(open, id)
			case op == 5:
				c.at = c.at.Add(time.Duration(r.IntN(4)) * time.Minute)
			}
			reserved := 0
			for id, m := range open {
				v, err := reg.View("a", m.workspace, m.owner, id)
				if errors.Is(err, ErrNotFound) {
					delete(open, id)
					continue
				}
				if err != nil || v.Matched != len(m.targets) || v.Excluded != len(m.excluded) || v.Digest != m.digest {
					t.Fatalf("round %d step %d: view %+v model %d/%d %v", round, step, v, len(m.targets), len(m.excluded), err)
				}
				listed, after := []string{}, ""
				for {
					page, err := reg.Page("a", m.workspace, m.owner, id, after, 1+r.IntN(7))
					if err != nil {
						t.Fatal(err)
					}
					if len(page) == 0 {
						break
					}
					for _, x := range page {
						listed = append(listed, x.ID)
						if (x.Reason == ReasonUser) != m.excluded[x.ID] {
							t.Fatalf("round %d: exclusion of %s", round, x.ID)
						}
					}
					after = page[len(page)-1].ID
				}
				if len(listed) != len(m.targets) {
					t.Fatalf("round %d: the fixed targets changed: %d of %d", round, len(listed), len(m.targets))
				}
				for i := range listed {
					if listed[i] != m.targets[i] {
						t.Fatalf("round %d: target %d is %s, fixed %s", round, i, listed[i], m.targets[i])
					}
				}
				reserved += len(m.targets)
			}
			if got := reg.Reserved(); got != reserved {
				t.Fatalf("round %d step %d: reserved %d, open lists hold %d", round, step, got, reserved)
			}
		}
	}
}

func pick(r *rand.Rand, open map[string]*model) (string, *model) {
	keys := make([]string, 0, len(open))
	for k := range open {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	k := keys[r.IntN(len(keys))]
	return k, open[k]
}

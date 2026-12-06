package intake

import (
	"testing"

	"github.com/myblueton-sw/hybrid_billing/packages/primitives/decimal"
)

func wideProfile(t testing.TB) decimal.Profile {
	t.Helper()
	made, err := decimal.NewProfile(decimal.ProfileSpec{ID: "focus-exact", Revision: "1", InputIntegerDigits: 20, InputScale: 18, ResultIntegerDigits: 26, ResultScale: 18, IntermediateDigits: 90})
	if err != nil {
		t.Fatal(err)
	}
	return made
}

func wideSpec(id string, amount string) Spec {
	s := base(id, "doc-"+id, 1)
	s.Subject = november
	s.Holds, s.Chunks, s.Rows, s.Totals, s.Profile = Rows, 1, 1, SourceStated, "focus-exact"
	s.Sums = map[string]string{"USD": amount}
	s.StatedTotals = map[string]string{"USD": amount}
	return s
}

func TestAnArtifactNamesItsDecimalProfile(t *testing.T) {
	h := newHarness(t, nil)
	amount := "0.300000000000000001"
	_, _, err := h.r.Register(wideSpec("wide", amount))
	wantErr(t, err, ErrInvalid, "an unregistered profile")
	wantErr(t, h.r.AddProfile(testProfile(t)), ErrInvalid, "the base profile again")
	if err := h.r.AddProfile(wideProfile(t)); err != nil {
		t.Fatal(err)
	}
	s := wideSpec("wide", amount)
	h.seal(s, []Record{rec("a", amount, "USD")})
	published := h.publish(november, 0)
	if records := h.all(november, published.Number); len(records) != 1 || records[0].Amount != amount {
		t.Fatalf("%+v", records)
	}
	if view := h.view("wide"); view.Spec.Profile != "focus-exact" || view.Spec.StatedTotals["USD"] != amount || view.Sums["USD"] != amount {
		t.Fatalf("%+v %v", view.Spec, view.Sums)
	}
	other := wideSpec("narrow", "1")
	other.Profile = ""
	other.Document = "doc-wide-2"
	_, _, err = h.r.Register(other)
	wantErr(t, err, ErrConflict, "another profile in the subject")
	same := wideSpec("same", "1")
	h.register(same)
	same.Profile = ""
	_, _, err = h.r.Register(same)
	wantErr(t, err, ErrConflict, "the same artifact without its profile")
}

func TestTheBaseProfileStillBoundsAnArtifactWithoutOne(t *testing.T) {
	h := newHarness(t, nil)
	if err := h.r.AddProfile(wideProfile(t)); err != nil {
		t.Fatal(err)
	}
	s := original(t, "plain", "doc-plain", 1, []Record{rec("a", "1", "USD")})
	h.register(s)
	_, err := h.r.Stage("ws1", "plain", 1, []Record{rec("a", "0.00001", "USD")})
	wantErr(t, err, ErrInvalid, "five fractional digits on the base profile")
	_, err = h.r.Stage("ws1", "plain", 1, []Record{rec("a", "1.0000000000000000001", "USD")})
	wantErr(t, err, ErrInvalid, "beyond every profile")
	wide := s
	wide.ID, wide.Document, wide.Sums, wide.StatedTotals = "plain-wide", "doc-plain-wide", map[string]string{"USD": "0.00001"}, map[string]string{"USD": "0.00001"}
	_, _, err = h.r.Register(wide)
	wantErr(t, err, ErrInvalid, "a base-profile sum outside the base profile")
	h.stage(s, []Record{rec("a", "1", "USD")})
}

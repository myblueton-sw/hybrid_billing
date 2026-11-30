package sourcefile

import (
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"
)

func TestRefusalsAreRecordedAndRestored(t *testing.T) {
	c, clock := newChecker(t, Synthetic{}, nil)
	var recorded []Refusal
	var spaces []string
	if err := c.UseRecorder(func(workspace string, refusal Refusal) error {
		spaces, recorded = append(spaces, workspace), append(recorded, refusal)
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if err := c.UseRecorder(func(string, Refusal) error { return nil }); err != ErrRecorded {
		t.Errorf("a second recorder: %v", err)
	}
	if err := c.RestoreRefusals("ws1", nil); err != ErrRecorded {
		t.Errorf("a restore after recording began: %v", err)
	}
	refused(t, c, []byte("billed,currency,note\n1,USD,x\n"), expect())
	if len(recorded) != 1 || spaces[0] != "ws1" || !reflect.DeepEqual(recorded, c.Refusals("ws1")) {
		t.Fatalf("%+v %v", recorded, spaces)
	}
	clock.at = start.Add(29 * 24 * time.Hour)
	again, _ := newChecker(t, Synthetic{}, nil)
	again.clock = clock.read
	if err := again.RestoreRefusals("ws1", recorded); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(again.Refusals("ws1"), recorded) {
		t.Errorf("restored %+v", again.Refusals("ws1"))
	}
	clock.at = start.Add(31 * 24 * time.Hour)
	if len(again.Refusals("ws1")) != 0 {
		t.Error("a restored refusal outlived its keep")
	}
	for _, bad := range []func() error{
		func() error { return again.RestoreRefusals("", recorded) },
		func() error { var missing *Checker; return missing.RestoreRefusals("ws1", recorded) },
		func() error { return again.UseRecorder(nil) },
	} {
		if err := bad(); err != ErrInvalid {
			t.Error(err)
		}
	}
	failing, _ := newChecker(t, Synthetic{}, nil)
	failing.UseRecorder(func(string, Refusal) error { return errors.New("disk full") })
	if _, err := failing.Check(strings.NewReader("billed,currency,note\n1,USD,x\n"), expect()); err != ErrRecorded || len(failing.Refusals("ws1")) != 0 || len(failing.slots) != 0 {
		t.Errorf("an unrecorded refusal: %v", err)
	}
}

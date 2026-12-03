package vmhistory

import (
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"
)

func TestTheReaderMethodSetIsPinned(t *testing.T) {
	port := reflect.TypeOf((*Reader)(nil)).Elem()
	var methods []string
	for index := 0; index < port.NumMethod(); index++ {
		method := port.Method(index)
		methods = append(methods, method.Name+" "+method.Type.String())
	}
	want := []string{
		"Events func(context.Context, vmhistory.ReadWindow) (vmhistory.EventPage, error)",
		"Inventory func(context.Context, vmhistory.ReadWindow) (vmhistory.InventoryPage, error)",
		"Samples func(context.Context, vmhistory.ReadWindow) (vmhistory.SamplePage, error)",
	}
	if strings.Join(methods, "\n") != strings.Join(want, "\n") {
		t.Errorf("the Reader port is read-only with exactly three methods; it is now:\n%s", strings.Join(methods, "\n"))
	}
	fields := map[reflect.Type]string{
		reflect.TypeOf(ReadWindow{}):    "Source string,From time.Time,To time.Time,Cursor string,Limit int",
		reflect.TypeOf(InventoryPage{}): "Assets []vmhistory.SourceAsset,Next string,Raw []uint8",
		reflect.TypeOf(EventPage{}):     "Events []vmhistory.SourceEvent,Next string,Raw []uint8",
		reflect.TypeOf(SamplePage{}):    "Samples []vmhistory.SourceSample,Next string,Raw []uint8",
	}
	for shape, want := range fields {
		var got []string
		for index := 0; index < shape.NumField(); index++ {
			got = append(got, shape.Field(index).Name+" "+shape.Field(index).Type.String())
		}
		if strings.Join(got, ",") != want {
			t.Errorf("%s fields: %s", shape.Name(), strings.Join(got, ","))
		}
	}
}

func TestTheReadEncodingsArePinned(t *testing.T) {
	at := time.Date(2026, 10, 15, 13, 47, 12, 0, time.UTC)
	asset, _ := json.Marshal(SourceAsset{ID: "vm-03", Kind: VM, InstanceUUID: "u", Host: "host-a", CPUs: "4", Memory: Size{Value: "16", Unit: "GiB"}, PowerState: "poweredOn", Created: at})
	event, _ := json.Marshal(SourceEvent{Key: 7, At: at, Type: "VmReconfiguredEvent", Asset: "vm-03", CPUs: "4"})
	sample, _ := json.Marshal(SourceSample{Asset: "host-a", Counter: "power.energy.summation", Unit: "J", Interval: 300, At: at, Value: "105075"})
	for got, want := range map[string]string{
		string(asset):  `{"id":"vm-03","kind":"vm","instance_uuid":"u","host":"host-a","cpus":"4","memory":{"Value":"16","Unit":"GiB"},"power_state":"poweredOn","created":"2026-10-15T13:47:12Z"}`,
		string(event):  `{"key":7,"at":"2026-10-15T13:47:12Z","type":"VmReconfiguredEvent","asset":"vm-03","cpus":"4"}`,
		string(sample): `{"asset":"host-a","counter":"power.energy.summation","unit":"J","interval":300,"at":"2026-10-15T13:47:12Z","value":"105075"}`,
	} {
		if got != want {
			t.Errorf("encoded %s; want %s", got, want)
		}
	}
	for stream, text := range map[Stream]string{StreamInventory: "inventory", StreamEvents: "events", StreamSamples: "samples"} {
		if string(stream) != text || !strings.Contains(strings.Join(profileStreams, ","), text) {
			t.Errorf("stream %q", stream)
		}
	}
	throttle := ReadThrottle{Wait: time.Minute}
	if !errors.Is(throttle, ErrReadThrottled) || errors.Is(throttle, ErrReadAccessLost) || throttle.Error() != "the source asks the reader to wait: 1m0s" {
		t.Errorf("the throttle %v", throttle)
	}
	if !errors.Is(ErrWindowExpired, ErrRejected) || ErrWindowExpired.Error() != ErrRejected.Error()+": window_expired" || !errors.Is(ErrWindowOpen, ErrRejected) {
		t.Errorf("the window refusals %v %v", ErrWindowExpired, ErrWindowOpen)
	}
	if MinReadLimit != 1 || MaxReadLimit != 1000 {
		t.Errorf("read limits %d %d", MinReadLimit, MaxReadLimit)
	}
}

package vcentersim

import (
	"bytes"
	"crypto/sha256"
	"embed"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io/fs"
	"sort"
	"sync"
	"time"

	"github.com/myblueton-sw/hybrid_billing/modules/vmhistory"
)

//go:embed fixtures
var embedded embed.FS

var ErrFixture = errors.New("the embedded synthetic vCenter fixture is not consistent")

const (
	generator = "vcentersim-generator-1"

	measureEnergy   = "energy"
	measurePower    = "power"
	measureCPU      = "cpu"
	measureMemory   = "memory"
	measureEstimate = "estimate"

	eventCreated   = "VmCreatedEvent"
	eventResized   = "VmReconfiguredEvent"
	eventMigrated  = "VmMigratedEvent"
	eventRemoved   = "VmRemovedEvent"
	eventLost      = "HostConnectionLostEvent"
	eventConnected = "HostConnectedEvent"
)

type counter struct {
	Asset   string `json:"asset"`
	Name    string `json:"name"`
	Unit    string `json:"unit"`
	Measure string `json:"measure"`
}

type host struct {
	ID       string         `json:"id"`
	UUID     string         `json:"uuid"`
	CPUs     string         `json:"cpus"`
	Memory   vmhistory.Size `json:"memory"`
	Created  time.Time      `json:"created"`
	Boot     time.Time      `json:"boot"`
	Watts    int64          `json:"watts"`
	Instance string         `json:"instance"`
}

type machine struct {
	ID           string         `json:"id"`
	UUID         string         `json:"uuid"`
	Host         string         `json:"host"`
	CPUs         string         `json:"cpus"`
	Memory       vmhistory.Size `json:"memory"`
	Disk         vmhistory.Size `json:"disk"`
	Organization string         `json:"organization"`
	Created      time.Time      `json:"created"`
	Removed      time.Time      `json:"removed"`
	MHz          int64          `json:"mhz"`
	KiB          int64          `json:"kib"`
	Watts        int64          `json:"watts"`
}

type event struct {
	Key      int64          `json:"key"`
	At       time.Time      `json:"at"`
	Type     string         `json:"type"`
	Asset    string         `json:"asset"`
	Host     string         `json:"host"`
	FromHost string         `json:"from_host"`
	CPUs     string         `json:"cpus"`
	Memory   vmhistory.Size `json:"memory"`
	BootTime time.Time      `json:"boot_time"`
}

type stretch struct {
	Asset   string    `json:"asset"`
	Counter string    `json:"counter"`
	From    time.Time `json:"from"`
	To      time.Time `json:"to"`
}

type replacement struct {
	Asset    string    `json:"asset"`
	Counter  string    `json:"counter"`
	At       time.Time `json:"at"`
	Instance string    `json:"instance"`
}

type document struct {
	Source       string        `json:"source"`
	From         time.Time     `json:"from"`
	To           time.Time     `json:"to"`
	Zone         string        `json:"zone"`
	DSTMonth     string        `json:"dst_month"`
	Interval     int64         `json:"interval"`
	Counters     []counter     `json:"counters"`
	Hosts        []host        `json:"hosts"`
	VMs          []machine     `json:"vms"`
	Events       []event       `json:"events"`
	Gaps         []stretch     `json:"gaps"`
	Still        []stretch     `json:"still"`
	Replacements []replacement `json:"replacements"`
}

type fixture struct {
	digest string
	doc    document
	hosts  map[string]int
	vms    map[string]int
	downs  map[string][][2]time.Time
}

func validID(id string) bool {
	if id == "" || len(id) > 128 {
		return false
	}
	for index := 0; index < len(id); index++ {
		c := id[index]
		if !(c >= 'A' && c <= 'Z' || c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || c == '.' || c == '_' || c == ':' || c == '-') {
			return false
		}
	}
	return true
}

func digestFiles(source fs.FS) (map[string][]byte, string, error) {
	contents := map[string][]byte{}
	err := fs.WalkDir(source, "fixtures", func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		data, err := fs.ReadFile(source, path)
		contents[path] = data
		return err
	})
	if err != nil {
		return nil, "", ErrFixture
	}
	paths := make([]string, 0, len(contents))
	for path := range contents {
		paths = append(paths, path)
	}
	sort.Strings(paths)
	hash := sha256.New()
	framed := [][]byte{[]byte(generator)}
	for _, path := range paths {
		framed = append(framed, []byte(path), contents[path])
	}
	for _, value := range framed {
		var size [8]byte
		binary.BigEndian.PutUint64(size[:], uint64(len(value)))
		hash.Write(size[:])
		hash.Write(value)
	}
	return contents, hex.EncodeToString(hash.Sum(nil)), nil
}

func strict(data []byte, into any) error {
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if decoder.Decode(into) != nil || decoder.More() {
		return ErrFixture
	}
	return nil
}

func aligned(at time.Time, seconds int64) bool {
	return !at.IsZero() && at.Nanosecond() == 0 && at.Unix()%seconds == 0
}

func load(source fs.FS) (*fixture, error) {
	contents, digest, err := digestFiles(source)
	if err != nil {
		return nil, err
	}
	data, known := contents["fixtures/vcenter.json"]
	if !known || len(contents) != 1 {
		return nil, ErrFixture
	}
	loaded := &fixture{digest: digest, hosts: map[string]int{}, vms: map[string]int{}, downs: map[string][][2]time.Time{}}
	if err := strict(data, &loaded.doc); err != nil {
		return nil, err
	}
	if !loaded.consistent() {
		return nil, ErrFixture
	}
	return loaded, nil
}

func (f *fixture) consistent() bool {
	d := &f.doc
	if d.Source != Account || d.Interval != interval || !aligned(d.From, day) || !aligned(d.To, day) || !d.To.After(d.From) || len(d.Counters) == 0 {
		return false
	}
	for index, given := range d.Hosts {
		if !validID(given.ID) || f.hosts[given.ID] != 0 || given.Watts <= 0 || !validID(given.Instance) || given.Boot.After(d.From) || given.Created.After(given.Boot) {
			return false
		}
		f.hosts[given.ID] = index + 1
	}
	for index, given := range d.VMs {
		if !validID(given.ID) || f.vms[given.ID] != 0 || f.hosts[given.ID] != 0 || f.hosts[given.Host] == 0 || given.MHz <= 0 || given.KiB <= 0 || given.Watts < 0 {
			return false
		}
		if !aligned(given.Created, 1) || !given.Removed.IsZero() && !given.Removed.After(given.Created) {
			return false
		}
		f.vms[given.ID] = index + 1
	}
	for _, given := range d.Counters {
		if !validID(given.Name) || given.Unit == "" || measures[given.Measure] != given.Asset {
			return false
		}
	}
	return f.eventsConsistent() && f.stretchesConsistent()
}

var measures = map[string]string{measureEnergy: "host", measurePower: "host", measureCPU: "vm", measureMemory: "vm", measureEstimate: "estimate"}

func (f *fixture) eventsConsistent() bool {
	d := &f.doc
	created, removed := map[string]bool{}, map[string]bool{}
	var lost time.Time
	for index, given := range d.Events {
		if index > 0 && (given.Key <= d.Events[index-1].Key || given.At.Before(d.Events[index-1].At)) || given.At.Before(d.From) || !given.At.Before(d.To) {
			return false
		}
		vm := f.vms[given.Asset]
		switch given.Type {
		case eventCreated:
			if vm == 0 {
				return false
			}
			stated := d.VMs[vm-1]
			if !stated.Created.Equal(given.At) || stated.Host != given.Host || stated.CPUs != given.CPUs || stated.Memory != given.Memory || created[given.Asset] {
				return false
			}
			created[given.Asset] = true
		case eventRemoved:
			if vm == 0 || !d.VMs[vm-1].Removed.Equal(given.At) || removed[given.Asset] {
				return false
			}
			removed[given.Asset] = true
		case eventResized:
			if vm == 0 || given.CPUs == "" || given.Memory.Unit == "" {
				return false
			}
		case eventMigrated:
			if vm == 0 || f.hosts[given.Host] == 0 || f.hosts[given.FromHost] == 0 || given.Host == given.FromHost {
				return false
			}
		case eventLost:
			if f.hosts[given.Asset] == 0 || !lost.IsZero() {
				return false
			}
			lost = given.At
		case eventConnected:
			if f.hosts[given.Asset] == 0 || lost.IsZero() || !given.BootTime.Equal(given.At) || !aligned(lost, interval) || !aligned(given.At, interval) {
				return false
			}
			f.downs[given.Asset] = append(f.downs[given.Asset], [2]time.Time{lost, given.At})
			lost = time.Time{}
		default:
			return false
		}
	}
	for _, given := range d.VMs {
		inside := !given.Created.Before(d.From)
		if inside != created[given.ID] || !given.Removed.IsZero() != removed[given.ID] {
			return false
		}
	}
	return lost.IsZero()
}

func (f *fixture) counterOf(asset, name string) bool {
	for _, given := range f.doc.Counters {
		if given.Name == name && (given.Asset == "host") == (f.hosts[asset] != 0) {
			return true
		}
	}
	return false
}

func (f *fixture) stretchesConsistent() bool {
	for _, group := range [][]stretch{f.doc.Gaps, f.doc.Still} {
		for _, given := range group {
			if f.hosts[given.Asset] == 0 || !f.counterOf(given.Asset, given.Counter) || !aligned(given.From, interval) || !aligned(given.To, interval) || !given.To.After(given.From) {
				return false
			}
		}
	}
	for _, given := range f.doc.Replacements {
		if f.hosts[given.Asset] == 0 || !f.counterOf(given.Asset, given.Counter) || !aligned(given.At, interval) || !validID(given.Instance) {
			return false
		}
	}
	return true
}

var loaded = sync.OnceValues(func() (*fixture, error) { return load(embedded) })

func Fixture() string {
	held, err := loaded()
	if err != nil {
		return ""
	}
	return held.digest
}

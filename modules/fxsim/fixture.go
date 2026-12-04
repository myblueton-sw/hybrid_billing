package fxsim

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	Source    = "fxsim"
	Series    = "close"
	generator = "fxsim-generator-1"
	firstDay  = "2025-01-01"
	lastDay   = "2025-03-31"
)

var (
	weekend  = []int{0, 6}
	holidays = []string{"2025-01-01", "2025-01-28", "2025-01-29", "2025-01-30", "2025-03-03"}
	series   = []pair{
		{Base: "USD", Quote: "KRW", Unit: 1, Scale: 2, Start: 145000, Step: 25},
		{Base: "JPY", Quote: "KRW", Unit: 100, Scale: 2, Start: 93500, Step: 13},
		{Base: "KRW", Quote: "USD", Unit: 1000, Scale: 6, Start: 689655, Step: 41},
		{Base: "EUR", Quote: "USD", Unit: 1, Scale: 4, Start: 10350, Step: 7},
	}
)

type pair struct {
	Base  string
	Quote string
	Unit  int
	Scale int
	Start int64
	Step  int64
}

type rate struct {
	unit  int
	value string
}

type fixture struct {
	digest string
	days   []string
	rates  map[[3]string]rate
}

func canonical(coefficient int64, scale int) string {
	text := strconv.FormatInt(coefficient, 10)
	if scale == 0 {
		return text
	}
	if len(text) <= scale {
		text = strings.Repeat("0", scale-len(text)+1) + text
	}
	whole, fraction := text[:len(text)-scale], strings.TrimRight(text[len(text)-scale:], "0")
	if fraction == "" {
		return whole
	}
	return whole + "." + fraction
}

func businessDays() []string {
	from, _ := time.Parse(time.DateOnly, firstDay)
	to, _ := time.Parse(time.DateOnly, lastDay)
	closed := map[string]bool{}
	for _, day := range holidays {
		closed[day] = true
	}
	days := []string{}
	for day := from; !day.After(to); day = day.AddDate(0, 0, 1) {
		text := day.Format(time.DateOnly)
		if day.Weekday() != time.Saturday && day.Weekday() != time.Sunday && !closed[text] {
			days = append(days, text)
		}
	}
	return days
}

func build() *fixture {
	made := &fixture{days: businessDays(), rates: map[[3]string]rate{}}
	hash := sha256.New()
	field := func(text string) {
		var size [8]byte
		binary.BigEndian.PutUint64(size[:], uint64(len(text)))
		hash.Write(size[:])
		hash.Write([]byte(text))
	}
	for _, text := range []string{generator, Source, Series, firstDay, lastDay} {
		field(text)
	}
	for _, day := range weekend {
		field(strconv.Itoa(day))
	}
	for _, day := range holidays {
		field(day)
	}
	for _, p := range series {
		for index, day := range made.days {
			coefficient := p.Start + (int64(index*37%101)-50)*p.Step
			value := rate{unit: p.Unit, value: canonical(coefficient, p.Scale)}
			made.rates[[3]string{p.Base, p.Quote, day}] = value
			for _, text := range []string{p.Base, p.Quote, day, strconv.Itoa(value.unit), value.value} {
				field(text)
			}
		}
	}
	made.digest = hex.EncodeToString(hash.Sum(nil))
	return made
}

var loaded = sync.OnceValue(build)

func Fixture() string { return loaded().digest }

func known(base, quote string) bool {
	for _, p := range series {
		if p.Base == base && p.Quote == quote {
			return true
		}
	}
	return false
}

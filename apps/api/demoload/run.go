package demoload

import (
	_ "embed"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"time"
)

//go:embed demo-1.2-2027-01.csv
var demoFixture []byte

var ConsoleOrigins = []string{"http://127.0.0.1:8831", "http://127.0.0.1:5173", "http://localhost:5173", "http://127.0.0.1:4173", "http://localhost:4173", "http://localhost:8831"}

var ErrAlreadyLoaded = errors.New("already loaded")

type Options struct {
	Base    *url.URL
	Origins []string
	Client  *http.Client
	Fixture []byte
	Today   time.Time
	Approve bool
	Step    func(status, text string)
	Deliver func(Delivery) error
	Manual  string
	Pause   func(time.Duration)
}

const noReader = "this loader reaches no FOCUS reader job"

func DemoFixture() []byte { return append([]byte(nil), demoFixture...) }

var fixtureInstant = regexp.MustCompile(`\b([0-9]{4})-([0-9]{2})-([0-9]{2})T00:00:00Z\b`)

func FirstMonthAfter(today time.Time) time.Time {
	d := today.UTC()
	return time.Date(d.Year(), d.Month(), 1, 0, 0, 0, 0, time.UTC).AddDate(0, 1, 0)
}

func ShiftedFixture(today time.Time) []byte {
	fx, err := parseFixture(demoFixture)
	if err != nil {
		return DemoFixture()
	}
	target := FirstMonthAfter(today)
	months := (target.Year()-fx.period.Year())*12 + int(target.Month()) - int(fx.period.Month())
	return fixtureInstant.ReplaceAllFunc(demoFixture, func(m []byte) []byte {
		at, err := time.Parse(time.RFC3339, string(m))
		if err != nil {
			return m
		}
		return []byte(at.AddDate(0, months, 0).Format(time.RFC3339))
	})
}

func LoopbackURL(raw string) (*url.URL, error) {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "http" || u.Host == "" || u.User != nil || (u.Path != "" && u.Path != "/") || u.RawQuery != "" || u.Fragment != "" {
		return nil, fmt.Errorf("%q must be an http URL with only a loopback host and port", raw)
	}
	host := u.Hostname()
	if host != "localhost" {
		ip := net.ParseIP(host)
		if ip == nil || !ip.IsLoopback() {
			return nil, fmt.Errorf("%q is not a loopback address; the loader only drives a local demo start", raw)
		}
	}
	return u, nil
}

func Run(o Options) error {
	if o.Base == nil || len(o.Origins) == 0 || o.Step == nil {
		return errors.New("the loader needs an API address, a console origin and a step reporter")
	}
	if _, err := LoopbackURL(o.Base.String()); err != nil {
		return err
	}
	today := o.Today.UTC().Truncate(24 * time.Hour)
	raw := o.Fixture
	if raw == nil {
		raw = ShiftedFixture(today)
	}
	if o.Deliver != nil {
		var err error
		if raw, err = ConnectionFixture(raw); err != nil {
			return err
		}
	} else if o.Manual == "" {
		o.Manual = noReader
	}
	fx, err := parseFixture(raw)
	if err != nil {
		return err
	}
	if !fx.period.After(today) {
		return fmt.Errorf("the fixture period %s must start after today (%s UTC), because pricing starts after the current day; shift every date in a copy of the fixture to a later month", fx.label(), today.Format(time.DateOnly))
	}
	l, err := connect(newAPI(o.Base, o.Client), o.Origins, fx, today, o)
	if err != nil {
		return err
	}
	return l.load()
}

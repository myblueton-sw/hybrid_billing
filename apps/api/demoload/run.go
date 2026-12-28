package demoload

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"time"
)

var ConsoleOrigins = []string{"http://127.0.0.1:8831", "http://127.0.0.1:5173", "http://localhost:5173", "http://127.0.0.1:4173", "http://localhost:4173", "http://localhost:8831"}

var (
	ErrAlreadyLoaded = errors.New("already loaded")
	ErrEarlierLoad   = errors.New("earlier demo data")
	ErrPartlyLoaded  = errors.New("partly loaded demo data")
	ErrOverBudget    = fmt.Errorf("the demo load did not finish within %s", LoadBudget)
)

const LoadBudget = 2 * time.Minute

type Options struct {
	Replay  *Replay
	Base    *url.URL
	Origins []string
	Client  *http.Client
	Today   time.Time
	Step    func(status, text string)
	Deliver func(Delivery) error
	Manual  string
	Pause   func(time.Duration)
	Context context.Context
}

const noReader = "this loader reaches no FOCUS reader job"

func FirstMonthAfter(today time.Time) time.Time {
	d := today.UTC()
	return time.Date(d.Year(), d.Month(), 1, 0, 0, 0, 0, time.UTC).AddDate(0, 1, 0)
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
	var data Dataset
	var err error
	if o.Replay != nil {
		data, _, err = o.Replay.Project(today)
		o.Deliver = nil
		o.Manual = "FOCUS 1.0 replay uses local synthetic uploads"
	} else {
		data, err = BuildDataset(today)
	}
	if err != nil {
		return err
	}
	files := map[string]fixture{}
	for _, f := range data.Files {
		fx, err := parseFixture(f.Raw)
		if err != nil {
			return fmt.Errorf("%s %s: %w", f.Account.Key, f.Label(), err)
		}
		if fx.account != f.Account.ID || !fx.period.Equal(f.Period) || fx.total != f.Total || fx.rows != f.Rows {
			return fmt.Errorf("%s %s: the generated file does not match its declaration", f.Account.Key, f.Label())
		}
		files[fileKey(f)] = fx
	}
	if !data.Chargeable().After(today) {
		return fmt.Errorf("the chargeable month %s must start after today (%s UTC)", data.Chargeable().Format("2006-01"), today.Format(time.DateOnly))
	}
	if o.Deliver == nil && o.Manual == "" {
		o.Manual = noReader
	}
	a := newAPI(o.Base, o.Client)
	if o.Pause != nil {
		a.pause = o.Pause
	}
	if o.Context != nil {
		a.ctx = o.Context
	}
	l, err := connect(a, o.Origins, today, o)
	if err != nil {
		return err
	}
	l.data, l.files = data, files
	return l.load()
}

func fileKey(f DatasetFile) string { return f.Account.Key + "/" + f.Label() }

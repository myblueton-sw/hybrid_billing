package demoload

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const (
	adminLogin       = "admin@example.invalid"
	admin2Login      = "admin2@example.invalid"
	admin3Login      = "admin3@example.invalid"
	sourceVersion    = "focus-1.2-export"
	mappingTarget    = "focus-1.2-subset"
	syntheticAccount = "111122223333"
	billedLabel      = "Demo billed export"
	progressLabel    = "Demo reseller, in progress"
	seller           = "sample-le-seller"
)

type loader struct {
	step                  func(status, text string)
	data                  Dataset
	files                 map[string]fixture
	today                 time.Time
	admin, admin2, admin3 *user
	reviews               map[string]charged
	setup, setupSeq       string
	deliver               func(Delivery) error
	manual                string
	pause                 func(time.Duration)
}

type answer struct{ question, option, values string }

func connect(a *api, origins []string, today time.Time, o Options) (*loader, error) {
	workspace, accounts, err := a.demoAccounts()
	if err != nil {
		return nil, err
	}
	byLogin := map[string]demoAccount{}
	for _, account := range accounts {
		byLogin[account.login] = account
	}
	l := &loader{step: o.Step, today: today, reviews: map[string]charged{}, deliver: o.Deliver, manual: o.Manual, pause: o.Pause}
	if l.pause == nil {
		l.pause = time.Sleep
	}
	for _, slot := range []struct {
		login string
		into  **user
	}{{adminLogin, &l.admin}, {admin2Login, &l.admin2}, {admin3Login, &l.admin3}} {
		account, ok := byLogin[slot.login]
		if !ok {
			return nil, fmt.Errorf("the demo sign-in lists no %s", slot.login)
		}
		u, err := a.signIn(workspace, account, origins)
		if err != nil {
			return nil, err
		}
		origins = []string{a.origin}
		*slot.into = u
	}
	l.say("ok", "signed in", fmt.Sprintf("workspace %s as admin, admin2 and admin3", workspace))
	return l, nil
}

func (l *loader) say(status, step, detail string) {
	l.step(status, step+": "+detail)
}

func (l *loader) runID(f DatasetFile) string {
	if f.Account.Connected && f.Offset == 1 {
		return "focus-" + f.Label()
	}
	return "demo-" + f.Label() + "-" + f.Account.Key
}

func (l *loader) primary(customer string) DatasetFile {
	for _, f := range l.data.Files {
		if f.Account.Customer == customer && f.Account.Primary && f.Offset == 1 {
			return f
		}
	}
	return DatasetFile{}
}

func (l *loader) marker() string { return l.runID(l.data.Files[0]) }

func (l *loader) expect(step string, got reply, err error, states ...string) (reply, error) {
	if err != nil {
		return got, fmt.Errorf("%s: %w", step, err)
	}
	if got.Status == http.StatusOK && (len(states) == 0 || contains(states, got.State)) {
		return got, nil
	}
	if got.Status == http.StatusOK {
		return got, fmt.Errorf("%s: state %q, want %s", step, got.State, strings.Join(states, " or "))
	}
	return got, fmt.Errorf("%s: %s", step, got.failure())
}

func contains(list []string, v string) bool {
	for _, item := range list {
		if item == v {
			return true
		}
	}
	return false
}

func (l *loader) targets() []DemoCustomer {
	if l.data.Version != "FOCUS 1.0 replay" {
		return demoCustomers
	}
	var targets []DemoCustomer
	for _, c := range demoCustomers {
		if l.primary(c.ID).Account.Primary {
			targets = append(targets, c)
		}
	}
	return targets
}
func (l *loader) load() error {
	if err := l.loadedBefore(); err != nil {
		return err
	}
	for _, step := range []func() error{l.setups, l.mappings, l.customers, l.ingest, l.onboard, l.price, l.charge, l.closing} {
		if err := step(); err != nil {
			return err
		}
	}
	if l.data.Version == "FOCUS 1.0 replay" {
		l.say("done", "FOCUS 1.0 replay", fmt.Sprintf("5488359 source rows, %d synthetic monthly lines for %s", l.data.Rows(), l.data.Chargeable().Format("2006-01")))
		return nil
	}
	l.say("done", "demo data", fmt.Sprintf("%s loaded for %s to %s: %d providers, %d customers, %d accounts, %d rows; charges for %s",
		DatasetVersion, l.data.Months[0].Format("2006-01"), l.data.Chargeable().Format("2006-01"), len(demoProviders), len(demoCustomers), len(demoAccounts), l.data.Rows(),
		l.data.Chargeable().Format("2006-01")))
	return nil
}

func (l *loader) loadedBefore() error {
	got, err := l.admin.get("/api/v1/normalization/runs/" + l.marker())
	if err != nil {
		return err
	}
	if got.Status == http.StatusOK {
		last := l.lastRequest()
		finished, err := l.requested(last)
		if err != nil {
			return err
		}
		missing := "charge request " + last
		if finished {
			missing = "closing cycle " + l.cycleID()
			if finished, err = l.cycleExists(); err != nil {
				return err
			}
		}
		if !finished {
			l.say("stop", "partly loaded", "run "+l.marker()+" of "+DatasetVersion+" exists on this start but "+missing+" does not, so an earlier load stopped part way; start hb-api with a new data directory to load it")
			return ErrPartlyLoaded
		}
		l.say("stop", "already loaded", "run "+l.marker()+" of "+DatasetVersion+" exists on this start; start hb-api with a new data directory to load again")
		return ErrAlreadyLoaded
	}
	found := []string{}
	legacy := "focus-" + l.data.Chargeable().Format("2006-01")
	if got, err = l.admin.get("/api/v1/normalization/runs/" + legacy); err != nil {
		return err
	}
	if got.Status == http.StatusOK {
		found = append(found, "run "+legacy)
	}
	list, err := l.admin.get("/api/v1/onboarding/setups?limit=100")
	if err != nil {
		return err
	}
	rows, _ := list.body["setups"].([]any)
	for _, row := range rows {
		if label, _ := row.(map[string]any)["label"].(string); label == billedLabel || label == progressLabel {
			found = append(found, "setup "+label)
		}
	}
	if len(found) == 0 {
		return nil
	}
	l.say("stop", "earlier data", strings.Join(found, ", ")+" exist on this start without the "+DatasetVersion+" data set (an earlier or partial demo load); start hb-api with a new data directory to load it")
	return ErrEarlierLoad
}

func (l *loader) lastRequest() string {
	targets := l.targets()
	return l.runID(l.primary(targets[len(targets)-1].ID)) + "-charge"
}

func (l *loader) requested(id string) (bool, error) {
	got, err := l.admin.get("/api/approval-review?view=history&q=" + url.QueryEscape(id))
	if err != nil {
		return false, err
	}
	if got.Status != http.StatusOK {
		return false, fmt.Errorf("approval inbox: %s", got.failure())
	}
	records, _ := got.body["records"].([]any)
	for _, item := range records {
		if row, _ := item.(map[string]any); row["id"] == id {
			return true, nil
		}
	}
	return false, nil
}

func (l *loader) setups() error {
	values, _ := json.Marshal(map[string]string{"aws_account_id": syntheticAccount})
	full := []answer{{"aws.payer", "direct", ""}, {"aws.kind", "standalone", ""}, {"", "", string(values)}, {"aws.scope", "account", ""},
		{"aws.basis", "billed", ""}, {"aws.destination", "existing_bucket", ""}, {"aws.kms", "sse_s3", ""}}
	var err error
	if l.setup, l.setupSeq, err = l.walkSetup(billedLabel, full); err != nil {
		return err
	}
	_, _, err = l.walkSetup(progressLabel, []answer{{"aws.payer", "resell", ""}, {"aws.resale", "transfer", ""}})
	return err
}

func (l *loader) walkSetup(label string, answers []answer) (string, string, error) {
	step := "cloud setup " + label
	got, err := l.admin3.command("onboarding.setup_start", "setups", map[string]string{"cloud": "aws", "label": label}, false)
	if got, err = l.expect(step+" start", got, err, "open"); err != nil {
		return "", "", err
	}
	id, seq := got.field("setup"), got.field("seq")
	for _, a := range answers {
		fields := map[string]string{"expected": seq}
		if a.question != "" {
			fields["question"], fields["option"] = a.question, a.option
		}
		if a.values != "" {
			fields["values"] = a.values
		}
		got, err = l.admin3.command("onboarding.setup_answer", id, fields, false)
		if got, err = l.expect(step+" answer "+a.question, got, err); err != nil {
			return "", "", err
		}
		seq = got.field("seq")
	}
	read, err := l.admin3.get("/api/v1/onboarding/setups/" + url.PathEscape(id))
	if read, err = l.expect(step+" read", read, err); err != nil {
		return "", "", err
	}
	where := "outcome " + fmt.Sprint(read.body["outcome"])
	if q, ok := read.body["question"].(string); ok && q != "" {
		where = "waiting at " + q
	}
	l.say("ok", "cloud setup", fmt.Sprintf("%s %q by admin3, %s", id, label, where))
	return id, seq, nil
}

package demoload

import (
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"time"
)

const (
	loadPath    = "/api/v1/demo/load"
	loadPause   = 250 * time.Millisecond
	loadPolls   = int((LoadBudget + 30*time.Second) / loadPause)
	loadRunning = "running"
	loadDone    = "done"
	loadFailed  = "failed"
)

var northRequest = regexp.MustCompile(`^focus-[0-9]{4}-[0-9]{2}-charge$`)

type RemoteOptions struct {
	Base    *url.URL
	Origins []string
	Client  *http.Client
	Approve bool
	Step    func(status, text string)
	Pause   func(time.Duration)
}

func Remote(o RemoteOptions) error {
	if o.Base == nil || len(o.Origins) == 0 || o.Step == nil {
		return errors.New("the loader needs an API address, a console origin and a step reporter")
	}
	if _, err := LoopbackURL(o.Base.String()); err != nil {
		return err
	}
	if o.Pause == nil {
		o.Pause = time.Sleep
	}
	a := newAPI(o.Base, o.Client)
	a.pause = o.Pause
	workspace, accounts, err := a.demoAccounts()
	if err != nil {
		return err
	}
	var admin *user
	for _, account := range accounts {
		if account.login == adminLogin {
			if admin, err = a.signIn(workspace, account, o.Origins); err != nil {
				return err
			}
		}
	}
	if admin == nil {
		return fmt.Errorf("the demo sign-in lists no %s", adminLogin)
	}
	o.Step("ok", "signed in: workspace "+workspace+" as admin; the API runs the same demo load as the console button")
	got, err := admin.api.send(admin.jar, admin.csrf, http.MethodPost, loadPath, nil, "application/json")
	if err != nil {
		return err
	}
	if got.Status != http.StatusAccepted && got.Status != http.StatusOK {
		return fmt.Errorf("demo load start: %s", got.failure())
	}
	shown := 0
	for poll := 0; ; poll++ {
		state, _ := got.body["state"].(string)
		steps, _ := got.body["steps"].([]any)
		for ; shown < len(steps); shown++ {
			step, _ := steps[shown].(map[string]any)
			status, _ := step["status"].(string)
			text, _ := step["text"].(string)
			o.Step(status, text)
		}
		switch {
		case state == loadDone:
			if o.Approve {
				return approveNorth(admin, o.Step)
			}
			return nil
		case state == loadFailed:
			return errors.New("the demo load failed; see the steps above")
		case state != loadRunning:
			return fmt.Errorf("demo load: state %q", state)
		case poll >= loadPolls:
			return fmt.Errorf("demo load: still running after %d reads", loadPolls)
		}
		o.Pause(loadPause)
		if got, err = admin.get(loadPath); err != nil {
			return err
		}
		if got.Status != http.StatusOK {
			return fmt.Errorf("demo load read: %s", got.failure())
		}
	}
}

func approveNorth(admin *user, step func(status, text string)) error {
	got, err := admin.get("/api/approval-review?view=pending&q=focus-")
	if err != nil {
		return err
	}
	if got.Status != http.StatusOK {
		return fmt.Errorf("approval inbox: %s", got.failure())
	}
	records, _ := got.body["records"].([]any)
	for _, item := range records {
		row, _ := item.(map[string]any)
		id, _ := row["id"].(string)
		status, _ := row["status"].(string)
		evidence, _ := row["evidence"].(map[string]any)
		digest, _ := evidence["revision"].(string)
		if !northRequest.MatchString(id) || status == "approved" || status == "rejected" || digest == "" {
			continue
		}
		l := &loader{step: step, admin: admin}
		return l.approveCharge(id, digest)
	}
	step("skip", "approval: no pending focus-<month>-charge request to approve")
	return nil
}

func (l *loader) approveCharge(request, digest string) error {
	got, err := l.admin.command("financial_charge.approve", request, map[string]string{"digest": digest}, true)
	if _, err = l.expect("approval "+request, got, err, "approved"); err != nil {
		return err
	}
	preview, err := l.admin.get("/api/v1/financial-charges/" + url.PathEscape(request) + "/preview")
	if err != nil {
		return fmt.Errorf("preview: %w", err)
	}
	if preview.Status != http.StatusOK {
		return fmt.Errorf("preview %s: %s", request, preview.failure())
	}
	l.say("ok", "approval", fmt.Sprintf("%s approved by admin; the preview reads as %v; the other requests stay pending", request, preview.body["state"]))
	return nil
}

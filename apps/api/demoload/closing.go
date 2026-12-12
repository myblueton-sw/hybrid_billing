package demoload

import (
	"fmt"
	"net/http"
	"strings"
	"time"
)

const (
	demoCalendar   = "demo-calendar"
	closingTarget  = "bill-run-"
	calendarZone   = "UTC"
	calendarClose  = "1080"
	weekendDays    = "0,6"
	targetsReason  = "monthly"
	closingCommand = "closing."
)

var demoStages = []struct {
	name, days, business string
}{{"approve", "3", "true"}, {"issue", "5", "true"}, {"deliver", "7", "true"}, {"settle", "30", "false"}}

func (l *loader) closing() error {
	first := l.data.Months[0].Format(time.DateOnly)
	last := l.data.Chargeable().AddDate(1, 0, -1).Format(time.DateOnly)
	calendar := map[string]string{"zone": calendarZone, "weekend": weekendDays, "close_minute": calendarClose, "covers_from": first, "covers_to": last}
	got, err := l.admin.command(closingCommand+"calendar_propose", demoCalendar, calendar, true)
	if got, err = l.expect("closing calendar proposal "+demoCalendar, got, err, "proposed"); err != nil {
		return err
	}
	revision := got.field("revision")
	got, err = l.admin2.command(closingCommand+"calendar_approve", demoCalendar, map[string]string{"revision": revision}, true)
	if _, err = l.expect("closing calendar approval "+demoCalendar, got, err, "active"); err != nil {
		return err
	}
	l.say("ok", "closing calendar", fmt.Sprintf("%s revision %s, %s, weekends off, close at 18:00, %s to %s; proposed by admin, approved by admin2", demoCalendar, revision, calendarZone, first, last))
	period := l.data.Chargeable().Format("2006-01")
	cycle := l.cycleID()
	fields := map[string]string{"period": period, "calendar": demoCalendar, "calendar_revision": revision}
	stages := []string{}
	for _, st := range demoStages {
		fields[st.name+"_days"], fields[st.name+"_business"] = st.days, st.business
		unit := "days"
		if st.business == "true" {
			unit = "business days"
		}
		stages = append(stages, st.name+" "+st.days+" "+unit)
	}
	got, err = l.admin.command(closingCommand+"cycle_open", cycle, fields, true)
	if _, err = l.expect("closing cycle "+cycle, got, err, "open"); err != nil {
		return err
	}
	contracts := []string{}
	for _, c := range demoCustomers {
		contracts = append(contracts, c.Contract)
	}
	got, err = l.admin.command(closingCommand+"targets_add", cycle, map[string]string{"contracts": strings.Join(contracts, ","), "reason": targetsReason}, true)
	if got, err = l.expect("closing targets "+cycle, got, err, "open"); err != nil {
		return err
	}
	l.say("ok", "closing cycle", fmt.Sprintf("%s for %s opened by admin with %s targets (%s); due after month end: %s", cycle, period, got.field("targets"), strings.Join(contracts, ", "),
		strings.Join(stages, ", ")))
	return nil
}

func (l *loader) cycleID() string { return closingTarget + l.data.Chargeable().Format("2006-01") }

func (l *loader) cycleExists() (bool, error) {
	got, err := l.admin.get("/api/v1/closing/cycles/" + l.cycleID())
	if err != nil {
		return false, err
	}
	switch got.Status {
	case http.StatusOK:
		return true, nil
	case http.StatusNotFound:
		return false, nil
	}
	return false, fmt.Errorf("closing cycle read: %s", got.failure())
}

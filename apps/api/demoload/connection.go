package demoload

import (
	"bytes"
	"compress/gzip"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const (
	exportBucket  = "synthetic-export-bucket"
	exportRegion  = "us-east-1"
	exportPrefix  = "hb-demo"
	exportName    = "demo-export"
	exportRole    = "arn:aws:iam::" + syntheticAccount + ":role/hb-demo-focus-reader"
	deliveryPolls = 150
	deliveryPause = 200 * time.Millisecond
	manualPath    = "every file is uploaded by hand instead"
)

type Delivery struct {
	Connection string
	Account    string
	RoleARN    string
	Bucket     string
	Region     string
	Prefix     string
	Export     string
	Objects    map[string][]byte
	Rows       int
}

func executionID(period time.Time) string {
	return period.Format("20060102T150405Z") + "-hb-demo-0001"
}

func AWSExport(raw []byte, period string, rows int, execution string) (map[string][]byte, error) {
	var data bytes.Buffer
	zw := gzip.NewWriter(&data)
	if _, err := zw.Write(raw); err != nil {
		return nil, err
	}
	if err := zw.Close(); err != nil {
		return nil, err
	}
	base := exportPrefix + "/" + exportName
	key := base + "/data/BILLING_PERIOD=" + period + "/" + execution + "/" + exportName + "-00001.csv.gz"
	manifest, err := json.Marshal(map[string]any{"executionId": execution, "exportArn": "arn:aws:bcm-data-exports:" + exportRegion + ":" + syntheticAccount + ":export/" + exportName,
		"dataFiles": []string{"s3://" + exportBucket + "/" + key}, "additionalInfo": map[string]any{"rowCount": rows}})
	if err != nil {
		return nil, err
	}
	return map[string][]byte{key: data.Bytes(), base + "/metadata/BILLING_PERIOD=" + period + "/" + exportName + "-Manifest.json": manifest}, nil
}

func (l *loader) connected(files []DatasetFile) error {
	got, err := l.admin.command("onboarding.connection_register", l.setup, map[string]string{"expected": l.setupSeq}, false)
	if got, err = l.expect("connection registration", got, err); err != nil {
		return err
	}
	conn := got.field("connection")
	l.say("ok", "connection", fmt.Sprintf("%s registered from %s by admin: grain %s, window from %s, credential %s", conn, l.setup, got.field("grain"), got.field("window_start"), got.field("credential")))
	objects, rows, periods := map[string][]byte{}, 0, []string{}
	for _, f := range files {
		if f.Account.ID != syntheticAccount {
			return fmt.Errorf("export: %s is not the connection's account", f.Account.Key)
		}
		made, err := AWSExport(f.Raw, f.Label(), f.Rows, executionID(f.Period))
		if err != nil {
			return fmt.Errorf("export: %w", err)
		}
		for key, data := range made {
			objects[key] = data
		}
		rows += f.Rows
		periods = append(periods, f.Label())
	}
	if err := l.deliver(Delivery{Connection: conn, Account: syntheticAccount, RoleARN: exportRole, Bucket: exportBucket, Region: exportRegion, Prefix: exportPrefix,
		Export: exportName, Objects: objects, Rows: rows}); err != nil {
		return fmt.Errorf("export: %w", err)
	}
	l.say("ok", "export", fmt.Sprintf("AWS Data Exports layout for %s written to the reader's source directory: one gzip CSV file and one manifest per month, %d rows", strings.Join(periods, " and "), rows))
	got, err = l.admin.command("onboarding.connection_check", conn, map[string]string{}, false)
	if _, err = l.expect("check now", got, err, "requested"); err != nil {
		return err
	}
	l.say("ok", "check now", conn+" requested by admin")
	return l.delivered(conn, periods)
}

func (l *loader) delivered(conn string, periods []string) error {
	for poll := 0; poll < deliveryPolls; poll++ {
		got, err := l.admin.get("/api/v1/onboarding/connections/" + url.PathEscape(conn))
		if err != nil {
			return fmt.Errorf("connection read: %w", err)
		}
		if got.Status != http.StatusOK {
			return fmt.Errorf("connection read: %s", got.failure())
		}
		found := map[string]map[string]any{}
		deliveries, _ := got.body["deliveries"].([]any)
		for _, item := range deliveries {
			if d, _ := item.(map[string]any); d != nil {
				if period, _ := d["period"].(string); period != "" {
					found[period] = d
				}
			}
		}
		missing := ""
		for _, period := range periods {
			if found[period] == nil && missing == "" {
				missing = period
			}
		}
		if missing == "" {
			for _, period := range periods {
				d := found[period]
				l.say("ok", "delivery", fmt.Sprintf("%s revision %v of %v registered, %v rows, artifact %v, status %v", conn, d["revision"], d["document"], d["rows"], d["artifact"], got.body["status"]))
			}
			return nil
		}
		if reason := stuck(got.body, missing); reason != "" {
			return fmt.Errorf("delivery: the reader recorded %s for %s", reason, missing)
		}
		l.pause(deliveryPause)
	}
	return fmt.Errorf("delivery: no registered delivery for %s after %d reads; the reader job may not be running", strings.Join(periods, " and "), deliveryPolls)
}

func stuck(body map[string]any, period string) string {
	checks, _ := body["checks"].([]any)
	for i := len(checks) - 1; i >= 0; i-- {
		check, _ := checks[i].(map[string]any)
		if check["period"] != period {
			continue
		}
		state, _ := check["state"].(string)
		outcome, _ := check["outcome"].(string)
		reason, _ := check["reason"].(string)
		switch {
		case state == "complete" && outcome != "registered" && outcome != "duplicate" && outcome != "":
			return outcome + " " + reason
		case state == "partial" || state == "denied" || state == "failed":
			return state + " " + reason
		}
		return ""
	}
	return ""
}

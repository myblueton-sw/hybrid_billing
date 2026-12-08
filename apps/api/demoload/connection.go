package demoload

import (
	"bytes"
	"compress/gzip"
	"encoding/csv"
	"encoding/json"
	"errors"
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
	manualPath    = "the sample file is uploaded by hand instead"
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

func ConnectionFixture(raw []byte) ([]byte, error) {
	records, err := csv.NewReader(bytes.NewReader(raw)).ReadAll()
	if err != nil || len(records) < 2 {
		return nil, errors.New("the fixture is not CSV with rows")
	}
	column := -1
	for i, name := range records[0] {
		if strings.TrimPrefix(name, "\ufeff") == "BillingAccountId" {
			column = i
		}
	}
	if column < 0 {
		return nil, errors.New("the fixture has no BillingAccountId column")
	}
	for _, row := range records[1:] {
		row[column] = syntheticAccount
	}
	var out bytes.Buffer
	w := csv.NewWriter(&out)
	if err := w.WriteAll(records); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}

func executionID(fx fixture) string {
	return fx.period.Format("20060102T150405Z") + "-hb-demo-0001"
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

func (l *loader) connected() error {
	got, err := l.admin.command("onboarding.connection_register", l.setup, map[string]string{"expected": l.setupSeq}, false)
	if got, err = l.expect("connection registration", got, err); err != nil {
		return err
	}
	conn := got.field("connection")
	l.say("ok", "connection", fmt.Sprintf("%s registered from %s by admin: grain %s, window from %s, credential %s", conn, l.setup, got.field("grain"), got.field("window_start"), got.field("credential")))
	objects, err := AWSExport(l.fx.raw, l.fx.label(), l.fx.rows, executionID(l.fx))
	if err != nil {
		return fmt.Errorf("export: %w", err)
	}
	if err := l.deliver(Delivery{Connection: conn, Account: syntheticAccount, RoleARN: exportRole, Bucket: exportBucket, Region: exportRegion, Prefix: exportPrefix,
		Export: exportName, Objects: objects, Rows: l.fx.rows}); err != nil {
		return fmt.Errorf("export: %w", err)
	}
	l.say("ok", "export", fmt.Sprintf("AWS Data Exports layout for %s written to the reader's source directory: one gzip CSV file, manifest rowCount %d", l.fx.label(), l.fx.rows))
	got, err = l.admin.command("onboarding.connection_check", conn, map[string]string{}, false)
	if _, err = l.expect("check now", got, err, "requested"); err != nil {
		return err
	}
	l.say("ok", "check now", conn+" requested by admin")
	return l.delivered(conn)
}

func (l *loader) delivered(conn string) error {
	for poll := 0; poll < deliveryPolls; poll++ {
		got, err := l.admin.get("/api/v1/onboarding/connections/" + url.PathEscape(conn))
		if err != nil {
			return fmt.Errorf("connection read: %w", err)
		}
		if got.Status != http.StatusOK {
			return fmt.Errorf("connection read: %s", got.failure())
		}
		if latest, _ := got.body["latest_delivery"].(map[string]any); latest != nil && latest["period"] == l.fx.label() {
			l.say("ok", "delivery", fmt.Sprintf("%s revision %v of %v registered, %v rows, artifact %v, status %v", conn, latest["revision"], latest["document"], latest["rows"], latest["artifact"], got.body["status"]))
			return nil
		}
		if reason := l.stuck(got.body); reason != "" {
			return fmt.Errorf("delivery: the reader recorded %s for %s", reason, l.fx.label())
		}
		l.pause(deliveryPause)
	}
	return fmt.Errorf("delivery: no registered delivery for %s after %d reads; the reader job may not be running", l.fx.label(), deliveryPolls)
}

func (l *loader) stuck(body map[string]any) string {
	checks, _ := body["checks"].([]any)
	for i := len(checks) - 1; i >= 0; i-- {
		check, _ := checks[i].(map[string]any)
		if check["period"] != l.fx.label() {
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

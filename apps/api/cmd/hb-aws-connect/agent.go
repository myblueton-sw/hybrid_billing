package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/myblueton-sw/hybrid_billing/modules/focusread"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

type agent struct {
	currentOnly                                            bool
	consoleMonths                                          string
	console                                                bool
	billingWorkspace, billingConnection                    string
	profile, account, principal, name, root, id, workspace string
	key                                                    []byte
}

const connection = "aws-focus"

var codeRE = regexp.MustCompile(`\(([A-Za-z0-9]+)\) when calling`)
var errMissing = errors.New("absent")

func (a *agent) call(ctx context.Context, service, op string, input object, out any) error {
	ctx, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()
	f, err := os.CreateTemp(a.root, ".request-")
	if err != nil {
		return errors.New("storage")
	}
	defer os.Remove(f.Name())
	err = json.NewEncoder(f).Encode(input)
	if f.Close() != nil || err != nil {
		return errors.New("storage")
	}
	cmd := exec.CommandContext(ctx, "aws", "--no-cli-pager", "--profile", a.profile, "--region", region, "--output", "json", service, op, "--cli-input-json", "file://"+f.Name())
	cmd.Env = append(os.Environ(), "AWS_IGNORE_CONFIGURED_ENDPOINT_URLS=true", "AWS_CLI_AUTO_PROMPT=off", "AWS_PAGER=")
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	data, err := cmd.Output()
	if err != nil {
		if op == "describe-stacks" && strings.Contains(stderr.String(), "does not exist") && strings.Contains(stderr.String(), "ValidationError") {
			return errMissing
		}
		if m := codeRE.FindStringSubmatch(stderr.String()); m != nil {
			return errors.New(op + " / " + m[1])
		}
		return errors.New(op + " / AWS CLI")
	}
	if out != nil && json.Unmarshal(data, out) != nil {
		return errors.New(op + " / response")
	}
	return nil
}

func (a *agent) identity(ctx context.Context) error {
	var who struct{ Account, Arn string }
	if err := a.call(ctx, "sts", "get-caller-identity", object{}, &who); err != nil {
		return err
	}
	if who.Account != a.account || !strings.HasPrefix(who.Arn, "arn:aws:iam::"+a.account+":user/") || a.principal != "" && who.Arn != a.principal {
		return errors.New("identity")
	}
	a.principal = who.Arn
	return nil
}

func (a *agent) init(ctx context.Context) error {
	if a.account != "" || a.profile != "" {
		if !regexp.MustCompile(`^[0-9]{12}$`).MatchString(a.account) || a.profile == "" {
			return errors.New("account or profile")
		}
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return errors.New("home")
	}
	a.root = filepath.Join(home, ".hybrid-billing-aws")
	for _, dir := range []string{"", "private", "downloads"} {
		path := filepath.Join(a.root, dir)
		if err := os.Mkdir(path, 0700); err != nil && !os.IsExist(err) {
			return errors.New("storage")
		}
		st, err := os.Lstat(path)
		if err != nil || !st.IsDir() || st.Mode().Perm() != 0700 {
			return errors.New("unsafe directory")
		}
	}
	dirs := focusread.Dirs{Secrets: filepath.Join(a.root, "private"), Downloads: filepath.Join(a.root, "downloads"), Data: filepath.Join(a.root, "reserved")}
	if err := focusread.CheckDirs(dirs); err != nil {
		return err
	}
	if a.account == "" {
		return nil
	}
	if err := a.identity(ctx); err != nil {
		return err
	}
	a.workspace = "aws-" + a.account
	res, err := focusread.Init(focusread.InitRequest{Secrets: dirs.Secrets, Workspace: a.workspace, Connection: connection, Location: focusread.Connection{Region: region, Prefix: prefix}})
	if err != nil {
		return err
	}
	a.id = res.ExternalID
	a.key, err = focusread.LoadLogKey(dirs.Secrets)
	if err != nil {
		return err
	}
	a.name = "hb-focus-" + strings.TrimPrefix(focusread.LogID(a.key, a.account), "acct:")
	return nil
}

func (a *agent) create(ctx context.Context) error {
	if err := a.identity(ctx); err != nil {
		return err
	}
	input := object{"TemplateBody": a.template()}
	if err := a.call(ctx, "cloudformation", "validate-template", input, nil); err != nil {
		return err
	}
	input["StackName"] = a.name
	input["Capabilities"] = []string{"CAPABILITY_IAM"}
	input["Parameters"] = []object{{"ParameterKey": "ReaderID", "ParameterValue": a.id}}
	input["OnFailure"] = "ROLLBACK"
	input["TimeoutInMinutes"] = 20
	return a.call(ctx, "cloudformation", "create-stack", input, nil)
}

type stack struct {
	StackId, StackStatus string
	Outputs              []struct{ OutputKey, OutputValue string }
}

func (a *agent) lookup(ctx context.Context) (stack, error) {
	var result struct{ Stacks []stack }
	if err := a.call(ctx, "cloudformation", "describe-stacks", object{"StackName": a.name}, &result); err != nil {
		return stack{}, err
	}
	if len(result.Stacks) != 1 || !strings.HasPrefix(result.Stacks[0].StackId, "arn:aws:cloudformation:"+region+":"+a.account+":stack/"+a.name+"/") {
		return stack{}, errors.New("stack identity")
	}
	return result.Stacks[0], nil
}

type exportView struct {
	Name, ExportArn string
	DataQuery       struct {
		QueryStatement      string
		TableConfigurations map[string]map[string]string
	}
	DestinationConfigurations struct {
		S3Destination struct {
			S3Bucket, S3Prefix, S3Region string
			S3OutputConfigurations       struct{ Compression, Format, Overwrite, OutputType string }
		}
	}
}

func (a *agent) matches(e exportView, arn, bucket string) bool {
	d := e.DestinationConfigurations.S3Destination
	o := d.S3OutputConfigurations
	return e.Name == a.name && e.ExportArn == arn && e.DataQuery.QueryStatement == query(a.account) && e.DataQuery.TableConfigurations["FOCUS_1_2_AWS"]["TIME_GRANULARITY"] == "HOURLY" &&
		d.S3Bucket == bucket && d.S3Prefix == prefix && d.S3Region == region && o.Compression == "GZIP" && o.Format == "TEXT_OR_CSV" && o.Overwrite == "CREATE_NEW_REPORT" && o.OutputType == "CUSTOM"
}
func (a *agent) collect(ctx context.Context, s stack, current *focusread.Request, history *[]*delivery) (focusread.Result, error) {
	var result focusread.Result
	values := map[string]string{}
	for _, v := range s.Outputs {
		values[v.OutputKey] = v.OutputValue
	}
	bucket, role, arn := values["Bucket"], values["Role"], values["ExportArn"]
	if !strings.HasPrefix(bucket, a.name+"-store-") || !strings.HasPrefix(role, "arn:aws:iam::"+a.account+":role/"+a.name+"-Reader-") || !strings.HasPrefix(arn, "arn:aws:bcm-data-exports:"+region+":"+a.account+":export/"+a.name+"-") {
		return result, errors.New("outputs")
	}
	var read struct {
		Export       exportView
		ExportStatus struct{ StatusCode, StatusReason string }
	}
	if err := a.call(ctx, "bcm-data-exports", "get-export", object{"ExportArn": arn}, &read); err != nil {
		return result, err
	}
	if !a.matches(read.Export, arn, bucket) {
		return result, errors.New("scope")
	}
	if read.ExportStatus.StatusCode != "HEALTHY" {
		return result, fmt.Errorf("export / %s", read.ExportStatus.StatusCode)
	}
	var auth struct {
		Credentials struct {
			AccessKeyId, SecretAccessKey, SessionToken string
			Expiration                                 time.Time
		}
	}
	if err := a.call(ctx, "sts", "assume-role", object{"RoleArn": role, "RoleSessionName": "hb-focus-read", "ExternalId": a.id, "DurationSeconds": 3600}, &auth); err != nil {
		return result, err
	}
	c := auth.Credentials
	store, err := focusread.NewSessionStore(bucket, region, focusread.Credentials{AccessKeyID: c.AccessKeyId, SecretAccessKey: c.SecretAccessKey, SessionToken: c.SessionToken}, c.Expiration)
	if err != nil {
		return result, errors.New("session")
	}
	now := time.Now().UTC()
	req := focusread.Request{Workspace: a.workspace, Connection: connection, Downloads: filepath.Join(a.root, "downloads"), LogKey: a.key, Bucket: bucket, Prefix: prefix, Export: a.name, ExpectedExportARN: arn, SubAccountID: a.account, Period: now.Format("2006-01")}
	*current = req
	result, err = focusread.Read(ctx, store, req)
	if err != nil {
		return result, errors.New("read")
	}
	if !a.currentOnly && (result.State == focusread.Awaiting || result.State == focusread.Complete) {
		for _, period := range priorMonths(now, a.consoleMonths) {
			req.Period = period
			x := &delivery{req: req}
			if prior, readErr := focusread.Read(ctx, store, req); readErr == nil {
				x.result = prior
			}
			*history = append(*history, x)
		}
	}
	return result, nil
}

func priorMonths(now time.Time, extra string) []string {
	u := now.UTC()
	prev := time.Date(u.Year(), u.Month(), 1, 0, 0, 0, 0, time.UTC).AddDate(0, -1, 0).Format("2006-01")
	months := []string{prev}
	if extra == "" {
		return months
	}
	seen := map[string]bool{}
	for _, m := range strings.Split(extra, ",") {
		if _, err := time.Parse("2006-01", m); err != nil || m > prev || seen[m] || len(seen) >= 12 {
			return nil
		}
		seen[m] = true
		if m != prev {
			months = append(months, m)
		}
	}
	return months
}

package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
)

type cloudSource struct {
	Subject, Provider, Tenant, Principal, Project, Region, Dataset, Name, Container, Prefix string
}
type callCLI func(context.Context, string, ...string) ([]byte, error)

var (
	noCLI           = errors.New("cli")
	loginNeeded     = errors.New("login")
	noSource        = errors.New("source")
	unsafeScope     = errors.New("scope")
	noFiles         = errors.New("waiting")
	invalidDelivery = errors.New("invalid")
	identifier      = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_.-]{0,190}$`)
)

func hashBytes(raw []byte) string {
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}
func (s cloudSource) fingerprint() string { raw, _ := json.Marshal(s); return hashBytes(raw) }

func invoke(ctx context.Context, name string, args ...string) ([]byte, error) {
	bin, err := exec.LookPath(name)
	if err != nil || !filepath.IsAbs(bin) {
		return nil, noCLI
	}
	for _, entry := range os.Environ() {
		key, _, _ := strings.Cut(entry, "=")
		if name == "oci" && strings.HasPrefix(key, "OCI_CLI_") || name == "gcloud" && (strings.HasPrefix(key, "CLOUDSDK_AUTH_") || key == "GOOGLE_APPLICATION_CREDENTIALS") {
			return nil, unsafeScope
		}
	}
	c := exec.CommandContext(ctx, bin, args...)
	c.Env = append(os.Environ(), "AZURE_CORE_ONLY_SHOW_ERRORS=true", "CLOUDSDK_CORE_DISABLE_PROMPTS=1", "OCI_CLI_SUPPRESS_FILE_PERMISSIONS_WARNING=True")
	out, err := c.StdoutPipe()
	if err != nil || c.Start() != nil {
		return nil, loginNeeded
	}
	raw, err := io.ReadAll(io.LimitReader(out, (64<<20)+1))
	if err != nil || len(raw) > 64<<20 {
		c.Process.Kill()
		c.Wait()
		return nil, invalidDelivery
	}
	if c.Wait() != nil {
		return nil, loginNeeded
	}
	return raw, nil
}
func (c callCLI) read(ctx context.Context, to any, name string, args ...string) error {
	raw, err := c(ctx, name, args...)
	if err != nil {
		return err
	}
	if json.Unmarshal(raw, to) != nil {
		return invalidDelivery
	}
	return nil
}
func (c callCLI) discover(ctx context.Context, provider string) ([]cloudSource, error) {
	switch provider {
	case "azure":
		var acct struct{ Id, TenantId string }
		if err := c.read(ctx, &acct, "az", "account", "show", "-o", "json"); err != nil {
			return nil, err
		}
		var user struct{ Id string }
		if err := c.read(ctx, &user, "az", "ad", "signed-in-user", "show", "--query", "{id:id}", "-o", "json"); err != nil {
			return nil, err
		}
		if !identifier.MatchString(acct.Id) || !identifier.MatchString(acct.TenantId) || !identifier.MatchString(user.Id) {
			return nil, unsafeScope
		}
		var list struct {
			NextLink string
			Value    []struct {
				Name       string
				Properties struct {
					Format       string
					Definition   struct{ Type string }
					DeliveryInfo struct {
						Destination struct{ ResourceId, Container, RootFolderPath string }
					}
				}
			}
		}
		if err := c.read(ctx, &list, "az", "rest", "--subscription", acct.Id, "--method", "get", "--url", "https://management.azure.com/subscriptions/"+acct.Id+"/providers/Microsoft.CostManagement/exports?api-version=2025-03-01", "-o", "json"); err != nil {
			return nil, err
		}
		if list.NextLink != "" {
			return nil, unsafeScope
		}
		var choices []cloudSource
		for _, item := range list.Value {
			p := item.Properties
			dest := p.DeliveryInfo.Destination
			parts := strings.Split(strings.Trim(dest.ResourceId, "/"), "/")
			if !strings.EqualFold(p.Definition.Type, "FocusCost") || !strings.EqualFold(p.Format, "Csv") {
				continue
			}
			if len(parts) != 8 || !strings.EqualFold(parts[1], acct.Id) || !strings.EqualFold(parts[5], "Microsoft.Storage") || !strings.EqualFold(parts[6], "storageAccounts") || !identifier.MatchString(parts[7]) || !identifier.MatchString(item.Name) || !identifier.MatchString(dest.Container) {
				return nil, unsafeScope
			}
			folder := strings.Trim(dest.RootFolderPath, "/")
			if folder != "" && (path.Clean(folder) != folder || strings.Contains(folder, "..") || strings.ContainsAny(folder, "\\\r\n")) {
				return nil, unsafeScope
			}
			choices = append(choices, cloudSource{Provider: provider, Tenant: acct.TenantId, Principal: user.Id, Project: acct.Id, Dataset: parts[7], Container: dest.Container, Name: item.Name, Prefix: path.Join(folder, item.Name) + "/"})
		}
		return choices, nil
	case "gcp":
		var config struct {
			Core struct{ Account, Project string }
			Auth struct {
				Impersonate string `json:"impersonate_service_account"`
				Override    string `json:"credential_file_override"`
				Access      string `json:"access_token_file"`
			}
		}
		if err := c.read(ctx, &config, "gcloud", "config", "list", "--format=json"); err != nil {
			return nil, err
		}
		if config.Auth.Impersonate != "" || config.Auth.Override != "" || config.Auth.Access != "" {
			return nil, unsafeScope
		}
		project, user := config.Core.Project, config.Core.Account
		if !regexp.MustCompile(`^[a-z][a-z0-9-]{4,29}$`).MatchString(project) || !regexp.MustCompile(`^[a-zA-Z0-9_.+-]+@[a-zA-Z0-9.-]+$`).MatchString(user) {
			return nil, loginNeeded
		}
		token, e := c(ctx, "gcloud", "auth", "print-identity-token", "--account="+user)
		if e != nil {
			return nil, e
		}
		chunks := bytes.Split(bytes.TrimSpace(token), []byte("."))
		if len(chunks) != 3 {
			return nil, unsafeScope
		}
		payload, e := base64.RawURLEncoding.DecodeString(string(chunks[1]))
		var identity struct{ Sub string }
		if e != nil || json.Unmarshal(payload, &identity) != nil || !identifier.MatchString(identity.Sub) {
			return nil, unsafeScope
		}
		var proj struct{ ProjectNumber string }
		if err := c.read(ctx, &proj, "gcloud", "projects", "describe", project, "--format=json", "--account="+user); err != nil {
			return nil, err
		}
		if !identifier.MatchString(proj.ProjectNumber) {
			return nil, unsafeScope
		}
		var sets struct {
			NextPageToken string
			Datasets      []struct {
				DatasetReference struct{ DatasetId, ProjectId string }
				Location         string
			}
		}
		if err := c.bigQuery(ctx, user, project, "datasets?maxResults=1000", nil, &sets); err != nil {
			return nil, err
		}
		if sets.NextPageToken != "" {
			return nil, unsafeScope
		}
		var choices []cloudSource
		re := regexp.MustCompile(`^gcp_billing_immutable_([A-Za-z0-9]{6}_[A-Za-z0-9]{6}_[A-Za-z0-9]{6})_[a-zA-Z0-9_-]+$`)
		for _, set := range sets.Datasets {
			dataset := set.DatasetReference.DatasetId
			m := re.FindStringSubmatch(dataset)
			if m == nil || set.DatasetReference.ProjectId != project || !identifier.MatchString(set.Location) {
				continue
			}
			choices = append(choices, cloudSource{Provider: provider, Subject: identity.Sub, Tenant: proj.ProjectNumber, Principal: user, Project: project, Region: set.Location, Dataset: dataset, Name: "gcp_billing_export_focus_" + m[1]})
		}
		return choices, nil
	case "oci":
		return c.oracle(ctx)
	}
	return nil, unsafeScope
}

func (c callCLI) oracle(ctx context.Context) ([]cloudSource, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return nil, loginNeeded
	}
	config, err := os.ReadFile(filepath.Join(home, ".oci", "config"))
	if err != nil {
		return nil, loginNeeded
	}
	fields := map[string]string{}
	active := false
	for _, line := range strings.Split(string(config), "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "[") {
			active = line == "[DEFAULT]"
			continue
		}
		if k, v, ok := strings.Cut(line, "="); ok && active {
			k = strings.TrimSpace(k)
			if k == "user" || k == "tenancy" || k == "region" {
				fields[k] = strings.TrimSpace(v)
			}
		}
	}
	tenant, user := fields["tenancy"], fields["user"]
	if !identifier.MatchString(tenant) || !strings.HasPrefix(tenant, "ocid1.tenancy.") || !identifier.MatchString(user) || !strings.HasPrefix(user, "ocid1.user.") {
		return nil, unsafeScope
	}
	var regions struct {
		Data []struct {
			Home bool   `json:"is-home-region"`
			Name string `json:"region-name"`
		}
	}
	if err := c.read(ctx, &regions, "oci", "iam", "region-subscription", "list", "--profile", "DEFAULT", "--config-file", filepath.Join(home, ".oci", "config"), "--auth", "api_key", "--tenancy-id", tenant, "--output", "json"); err != nil {
		return nil, err
	}
	for _, r := range regions.Data {
		if r.Home && identifier.MatchString(r.Name) {
			return []cloudSource{{Provider: "oci", Tenant: tenant, Principal: user, Region: r.Name, Name: "FOCUS Reports", Container: tenant}}, nil
		}
	}
	return nil, noSource
}

func (c callCLI) google(ctx context.Context, s cloudSource, month time.Time) ([]byte, error) {
	sql := fmt.Sprintf("SELECT SESSION_USER() AS Principal, BillingAccountId, SubAccountId, BillingCurrency, ServiceName, CAST(SUM(BilledCost) AS STRING) AS BilledCost, COUNT(*) AS N, COUNTIF(BilledCost IS NULL OR BillingPeriodEnd IS NULL OR BillingPeriodEnd != TIMESTAMP('%s')) AS Bad FROM `%s.%s.%s` WHERE BillingPeriodStart=TIMESTAMP('%s') GROUP BY 1,2,3,4,5 LIMIT 50001", month.AddDate(0, 1, 0).Format(time.DateOnly), s.Project, s.Dataset, s.Name, month.Format(time.DateOnly))
	type result struct{ Principal, BillingAccountId, SubAccountId, BillingCurrency, ServiceName, BilledCost, N, Bad string }
	var data []result
	var resp struct {
		JobComplete          bool
		Errors               []json.RawMessage
		TotalRows, PageToken string
		Rows                 []struct{ F []struct{ V string } }
	}
	if err := c.bigQuery(ctx, s.Principal, s.Project, "queries", object{"query": sql, "location": s.Region, "maximumBytesBilled": "1073741824", "timeoutMs": 60000, "useLegacySql": false, "maxResults": 50001}, &resp); err != nil {
		return nil, err
	}
	if !resp.JobComplete || len(resp.Errors) != 0 || resp.PageToken != "" || resp.TotalRows != strconv.Itoa(len(resp.Rows)) {
		return nil, invalidDelivery
	}
	for _, r := range resp.Rows {
		f := r.F
		if len(f) != 8 {
			return nil, invalidDelivery
		}
		data = append(data, result{f[0].V, f[1].V, f[2].V, f[3].V, f[4].V, f[5].V, f[6].V, f[7].V})
	}
	if len(data) > 50000 {
		return nil, invalidDelivery
	}
	if len(data) == 0 {
		return nil, noFiles
	}
	expected := strings.ReplaceAll(strings.TrimPrefix(s.Name, "gcp_billing_export_focus_"), "_", "-")
	for _, v := range data {
		if !strings.EqualFold(v.Principal, s.Principal) || !strings.EqualFold(v.BillingAccountId, expected) || v.Bad != "0" {
			return nil, unsafeScope
		}
	}
	return json.Marshal(data)
}
func (c callCLI) bigQuery(ctx context.Context, user, project, endpoint string, body object, dst any) error {
	token, e := c(ctx, "gcloud", "auth", "print-access-token", "--account="+user)
	if e != nil {
		return e
	}
	method := "GET"
	var payload []byte
	if body != nil {
		method = "POST"
		payload, _ = json.Marshal(body)
	}
	req, e := http.NewRequestWithContext(ctx, method, "https://bigquery.googleapis.com/bigquery/v2/projects/"+project+"/"+endpoint, bytes.NewReader(payload))
	if e != nil {
		return invalidDelivery
	}
	req.Header.Set("Authorization", "Bearer "+strings.TrimSpace(string(token)))
	req.Header.Set("Content-Type", "application/json")
	client := http.Client{Timeout: 90 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	res, e := client.Do(req)
	if e != nil {
		return loginNeeded
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		return loginNeeded
	}
	raw, e := io.ReadAll(io.LimitReader(res.Body, (64<<20)+1))
	if e != nil || len(raw) > 64<<20 || json.Unmarshal(raw, dst) != nil {
		return invalidDelivery
	}
	return nil
}

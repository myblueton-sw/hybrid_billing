package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/myblueton-sw/hybrid_billing/modules/focusread"
)

const (
	exitComplete = 0
	exitFailed   = 1
	exitPartial  = 2
	exitAwaiting = 3
	exitDenied   = 4
)

var focusStore = func(conn focusread.Connection, key focusread.Credentials, proxy string) (focusread.Store, error) {
	client, err := focusread.NewClient(proxy)
	if err != nil {
		return nil, err
	}
	return &focusread.S3{Client: client, Bucket: conn.Bucket, Region: conn.Region, Key: key, RoleARN: conn.RoleARN, ExternalID: conn.ExternalID}, nil
}

type focusCommon struct {
	provider, workspace, connection, secrets, downloads, data string
}

func focusFlags(name string) (*flag.FlagSet, *focusCommon) {
	fs := flag.NewFlagSet("hb-api focus-read "+name, flag.ContinueOnError)
	c := &focusCommon{}
	fs.StringVar(&c.provider, "provider", "", "cloud provider; aws is the only one supported")
	fs.StringVar(&c.workspace, "workspace", "", "workspace ID; selects local directories only and grants nothing")
	fs.StringVar(&c.connection, "connection", "", "connection ID")
	fs.StringVar(&c.secrets, "secrets-dir", "", "owner-only directory outside the repository and outside --data that holds connection files")
	fs.StringVar(&c.downloads, "downloads-dir", "", "owner-only directory outside the repository and outside --data that receives downloaded files")
	fs.StringVar(&c.data, "data", ".hb-api", "the server data directory that the secrets and downloads directories must stay outside of")
	return fs, c
}

func (c *focusCommon) check(source string) error {
	if c.provider != focusread.ProviderAWS {
		return errors.New("provider must be aws")
	}
	if err := focusread.CheckID("workspace", c.workspace); err != nil {
		return err
	}
	if err := focusread.CheckID("connection", c.connection); err != nil {
		return err
	}
	return focusread.CheckDirs(focusread.Dirs{Secrets: c.secrets, Downloads: c.downloads, Data: c.data, Source: source})
}

func focusReadMain(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 || (args[0] != "init" && args[0] != "read") {
		fmt.Fprintln(stderr, "usage: hb-api focus-read init|read [flags]")
		return exitFailed
	}
	log := slog.New(slog.NewJSONHandler(stderr, nil))
	var code int
	var err error
	if args[0] == "init" {
		code, err = focusInit(args[1:], stdout, stderr, log)
	} else {
		code, err = focusRead(args[1:], stdout, stderr, log)
	}
	if err != nil {
		fmt.Fprintln(stderr, "hb-api focus-read:", err)
		return exitFailed
	}
	return code
}

func focusInit(args []string, stdout, stderr io.Writer, log *slog.Logger) (int, error) {
	fs, c := focusFlags("init")
	fs.SetOutput(stderr)
	var loc focusread.Connection
	fs.StringVar(&loc.RoleARN, "role-arn", "", "the read-only role the customer created")
	fs.StringVar(&loc.Bucket, "bucket", "", "the export's S3 bucket")
	fs.StringVar(&loc.Region, "region", "", "the bucket's region")
	fs.StringVar(&loc.Prefix, "prefix", "", "the export's S3 path prefix")
	fs.StringVar(&loc.Export, "export", "", "the export name")
	if err := fs.Parse(args); err != nil {
		return exitFailed, err
	}
	if err := c.check(""); err != nil {
		return exitFailed, err
	}
	res, err := focusread.Init(focusread.InitRequest{Secrets: c.secrets, Workspace: c.workspace, Connection: c.connection, Location: loc})
	if err != nil {
		return exitFailed, err
	}
	log.Info("focus_read_init", "workspace", c.workspace, "connection", c.connection, "credential", res.Reference, "created", res.Created)
	out := map[string]any{"credential": res.Reference, "created": res.Created, "external_id": res.ExternalID}
	return exitComplete, json.NewEncoder(stdout).Encode(out)
}

func focusRead(args []string, stdout, stderr io.Writer, log *slog.Logger) (int, error) {
	fs, c := focusFlags("read")
	fs.SetOutput(stderr)
	period := fs.String("period", "", "billing period YYYY-MM")
	proxy := fs.String("proxy", "", "optional http or https proxy URL for the installation")
	source := fs.String("source-dir", "", "read an export copied to this local directory, laid out as the S3 bucket, instead of S3")
	if err := fs.Parse(args); err != nil {
		return exitFailed, err
	}
	if err := focusread.CheckPeriod(*period); err != nil {
		return exitFailed, err
	}
	if err := c.check(*source); err != nil {
		return exitFailed, err
	}
	conn, err := focusread.LoadConnection(c.secrets, c.workspace, c.connection)
	if err != nil {
		return exitFailed, err
	}
	logKey, err := focusread.LoadLogKey(c.secrets)
	if err != nil {
		return exitFailed, err
	}
	var store focusread.Store
	if *source != "" {
		store = focusread.Dir{Root: *source}
	} else {
		key, age, err := focusread.LoadInstallationKey(c.secrets, time.Now())
		if err != nil {
			return exitFailed, err
		}
		if age.Warn {
			log.Warn("installation_key_rotation_due", "age_days", age.Days)
		}
		if store, err = focusStore(conn, key, *proxy); err != nil {
			return exitFailed, err
		}
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	res, err := focusread.Read(ctx, store, focusread.Request{Workspace: c.workspace, Connection: c.connection, Bucket: conn.Bucket, Prefix: conn.Prefix,
		Export: conn.Export, Period: *period, Downloads: c.downloads, LogKey: logKey, Log: log})
	if err != nil {
		return exitFailed, err
	}
	if err := json.NewEncoder(stdout).Encode(res); err != nil {
		return exitFailed, err
	}
	switch res.State {
	case focusread.Complete:
		return exitComplete, nil
	case focusread.Partial:
		return exitPartial, nil
	case focusread.Awaiting:
		return exitAwaiting, nil
	case focusread.Denied:
		return exitDenied, nil
	}
	return exitFailed, errors.New("unknown delivery state")
}

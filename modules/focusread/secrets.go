package focusread

import (
	"bufio"
	"bytes"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

const (
	maxSecretBytes  = 64 << 10
	keyWarnDays     = 80
	keyRefuseDays   = 90
	indexName       = "external-ids.index"
	installationDir = "installation"
)

var accessKeyPattern = regexp.MustCompile(`^[A-Z0-9]{16,128}$`)

type Connection struct {
	Provider   string `json:"provider"`
	ExternalID string `json:"external_id"`
	RoleARN    string `json:"role_arn,omitempty"`
	Bucket     string `json:"bucket,omitempty"`
	Region     string `json:"region,omitempty"`
	Prefix     string `json:"prefix,omitempty"`
	Export     string `json:"export,omitempty"`
}

type Credentials struct {
	AccessKeyID     string
	SecretAccessKey string
	SessionToken    string
}

func (Credentials) String() string               { return "credentials(redacted)" }
func (Credentials) GoString() string             { return "credentials(redacted)" }
func (Credentials) LogValue() slog.Value         { return slog.StringValue("redacted") }
func (Credentials) MarshalJSON() ([]byte, error) { return []byte(`"redacted"`), nil }

type InitRequest struct {
	Secrets    string
	Workspace  string
	Connection string
	Location   Connection
	Random     io.Reader
}

type InitResult struct {
	ExternalID string
	Created    bool
	Reference  string
}

func Init(req InitRequest) (InitResult, error) {
	if err := CheckID("workspace", req.Workspace); err != nil {
		return InitResult{}, err
	}
	if err := CheckID("connection", req.Connection); err != nil {
		return InitResult{}, err
	}
	if err := checkLocation(req.Location, false); err != nil {
		return InitResult{}, err
	}
	random := req.Random
	if random == nil {
		random = rand.Reader
	}
	wsDir := filepath.Join(req.Secrets, req.Workspace)
	if err := ensurePrivateDir("secrets-dir", wsDir); err != nil {
		return InitResult{}, err
	}
	if err := ensureLogKey(req.Secrets, random); err != nil {
		return InitResult{}, err
	}
	path := filepath.Join(wsDir, req.Connection+".json")
	conn, err := readConnection(path)
	created := false
	switch {
	case errors.Is(err, os.ErrNotExist):
		buf := make([]byte, 32)
		if _, err := io.ReadFull(random, buf); err != nil {
			return InitResult{}, errors.New("cannot generate an external ID")
		}
		conn = Connection{Provider: ProviderAWS, ExternalID: hex.EncodeToString(buf)}
		if err := indexExternalID(req.Secrets, req.Workspace, req.Connection, conn.ExternalID); err != nil {
			return InitResult{}, err
		}
		created = true
	case err != nil:
		return InitResult{}, err
	}
	merge(&conn, req.Location)
	if err := writePrivate(wsDir, path, conn); err != nil {
		return InitResult{}, err
	}
	return InitResult{ExternalID: conn.ExternalID, Created: created, Reference: CredentialRef(req.Workspace, req.Connection)}, nil
}

func merge(conn *Connection, loc Connection) {
	for _, f := range []struct {
		dst *string
		src string
	}{
		{&conn.RoleARN, loc.RoleARN}, {&conn.Bucket, loc.Bucket}, {&conn.Region, loc.Region}, {&conn.Prefix, loc.Prefix}, {&conn.Export, loc.Export},
	} {
		if f.src != "" {
			*f.dst = f.src
		}
	}
}

func checkLocation(loc Connection, complete bool) error {
	checks := []struct {
		value string
		check func(string) error
		flag  string
	}{
		{loc.RoleARN, CheckRoleARN, "role-arn"},
		{loc.Bucket, CheckBucket, "bucket"},
		{loc.Region, CheckRegion, "region"},
		{loc.Export, CheckExport, "export"},
	}
	for _, c := range checks {
		if c.value == "" {
			if complete {
				return fmt.Errorf("the connection file has no %s; run init with --%s", c.flag, c.flag)
			}
			continue
		}
		if err := c.check(c.value); err != nil {
			return err
		}
	}
	return CheckPrefix(loc.Prefix)
}

func LoadConnection(secrets, workspace, connection string) (Connection, error) {
	if err := CheckID("workspace", workspace); err != nil {
		return Connection{}, err
	}
	if err := CheckID("connection", connection); err != nil {
		return Connection{}, err
	}
	conn, err := readConnection(filepath.Join(secrets, workspace, connection+".json"))
	if errors.Is(err, os.ErrNotExist) {
		return Connection{}, errors.New("no connection file; run focus-read init first")
	}
	if err != nil {
		return Connection{}, err
	}
	if conn.Provider != ProviderAWS || len(conn.ExternalID) != 64 {
		return Connection{}, errors.New("the connection file is not a valid aws connection")
	}
	return conn, checkLocation(conn, true)
}

func readConnection(path string) (Connection, error) {
	data, err := readPrivate(path)
	if err != nil {
		return Connection{}, err
	}
	var conn Connection
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&conn); err != nil {
		return Connection{}, errors.New("the connection file is not valid JSON")
	}
	return conn, nil
}

func readPrivate(path string) ([]byte, error) { return readPrivateLimit(path, maxSecretBytes) }

func readPrivateLimit(path string, limit int) ([]byte, error) {
	if err := privateFile("secrets-dir", path); err != nil {
		return nil, err
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, int64(limit)+1))
	if err != nil {
		return nil, errors.New("secrets-dir: cannot read a secrets file")
	}
	if len(data) > limit {
		return nil, errors.New("secrets-dir: a secrets file is too large")
	}
	return data, nil
}

func writePrivate(dir, path string, value any) error {
	data, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return err
	}
	return writeBytes(dir, path, append(data, '\n'))
}

func writeBytes(dir, path string, data []byte) error {
	tmp, err := os.CreateTemp(dir, ".tmp-*")
	if err != nil {
		return errors.New("cannot write in a private directory")
	}
	name := tmp.Name()
	_, werr := tmp.Write(data)
	serr := tmp.Sync()
	cerr := tmp.Close()
	if err := errors.Join(werr, serr, cerr); err != nil {
		os.Remove(name)
		return errors.New("cannot write in a private directory")
	}
	if err := os.Chmod(name, 0o600); err != nil {
		os.Remove(name)
		return err
	}
	if err := os.Rename(name, path); err != nil {
		os.Remove(name)
		return err
	}
	return nil
}

func indexExternalID(secrets, workspace, connection, externalID string) error {
	sum := sha256.Sum256([]byte(externalID))
	digest := hex.EncodeToString(sum[:])
	owner := workspace + "/" + connection
	path := filepath.Join(secrets, indexName)
	var existing []byte
	if _, err := os.Lstat(path); err == nil {
		data, err := readPrivate(path)
		if err != nil {
			return err
		}
		existing = data
	}
	scanner := bufio.NewScanner(bytes.NewReader(existing))
	for scanner.Scan() {
		d, o, _ := strings.Cut(scanner.Text(), " ")
		if d == digest && o != owner {
			return errors.New("the generated external ID is already indexed for another connection; refusing")
		}
	}
	return writeBytes(secrets, path, append(existing, []byte(digest+" "+owner+"\n")...))
}

func ensureLogKey(secrets string, random io.Reader) error {
	dir := filepath.Join(secrets, installationDir)
	if err := ensurePrivateDir("secrets-dir", dir); err != nil {
		return err
	}
	path := filepath.Join(dir, "log.key")
	if _, err := os.Lstat(path); err == nil {
		return privateFile("secrets-dir", path)
	}
	buf := make([]byte, 32)
	if _, err := io.ReadFull(random, buf); err != nil {
		return errors.New("cannot generate the log key")
	}
	return writeBytes(dir, path, []byte(hex.EncodeToString(buf)+"\n"))
}

func LoadLogKey(secrets string) ([]byte, error) {
	data, err := readPrivate(filepath.Join(secrets, installationDir, "log.key"))
	if err != nil {
		return nil, errors.New("no installation log key; run focus-read init first")
	}
	key, err := hex.DecodeString(strings.TrimSpace(string(data)))
	if err != nil || len(key) < 32 {
		return nil, errors.New("the installation log key is not valid")
	}
	return key, nil
}

type installationKey struct {
	AccessKeyID     string `json:"access_key_id"`
	SecretAccessKey string `json:"secret_access_key"`
	Created         string `json:"created"`
}

type KeyAge struct {
	Days int
	Warn bool
}

func LoadInstallationKey(secrets string, now time.Time) (Credentials, KeyAge, error) {
	data, err := readPrivate(filepath.Join(secrets, installationDir, "aws.json"))
	if err != nil {
		return Credentials{}, KeyAge{}, errors.New("no readable installation access key file")
	}
	var key installationKey
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&key); err != nil {
		return Credentials{}, KeyAge{}, errors.New("the installation access key file is not valid JSON")
	}
	if !accessKeyPattern.MatchString(key.AccessKeyID) || key.SecretAccessKey == "" {
		return Credentials{}, KeyAge{}, errors.New("the installation access key file is incomplete")
	}
	created, err := time.Parse("2006-01-02", key.Created)
	if err != nil {
		return Credentials{}, KeyAge{}, errors.New("the installation access key file needs created as YYYY-MM-DD")
	}
	days := int(now.UTC().Sub(created).Hours() / 24)
	if days < 0 {
		return Credentials{}, KeyAge{}, errors.New("the installation access key created date is in the future")
	}
	if days > keyRefuseDays {
		return Credentials{}, KeyAge{Days: days}, fmt.Errorf("the installation access key is %d days old; rotate it (limit %d days)", days, keyRefuseDays)
	}
	return Credentials{AccessKeyID: key.AccessKeyID, SecretAccessKey: key.SecretAccessKey}, KeyAge{Days: days, Warn: days >= keyWarnDays}, nil
}

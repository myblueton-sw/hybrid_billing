package focusread

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/myblueton-sw/hybrid_billing/modules/egress"
)

var (
	ErrNotFound = errors.New("not found")
	ErrDenied   = errors.New("access denied")
)

const sessionSeconds = 900

type S3 struct {
	Client      *http.Client
	Bucket      string
	Region      string
	Endpoint    string
	STSEndpoint string
	Key         Credentials
	RoleARN     string
	ExternalID  string
	Now         func() time.Time

	mu      sync.Mutex
	session Credentials
	expires time.Time
}

func (s *S3) now() time.Time {
	if s.Now != nil {
		return s.Now()
	}
	return time.Now()
}

func (s *S3) s3Base() string {
	if s.Endpoint != "" {
		return strings.TrimSuffix(s.Endpoint, "/")
	}
	return "https://" + s.Bucket + ".s3." + s.Region + ".amazonaws.com"
}

func (s *S3) stsBase() string {
	if s.STSEndpoint != "" {
		return strings.TrimSuffix(s.STSEndpoint, "/")
	}
	return "https://sts." + s.Region + ".amazonaws.com"
}

func (s *S3) Get(ctx context.Context, key string) (io.ReadCloser, error) {
	if err := checkKey(key); err != nil {
		return nil, err
	}
	cred, err := s.credentials(ctx)
	if err != nil {
		return nil, err
	}
	base, err := url.Parse(s.s3Base())
	if err != nil {
		return nil, errors.New("invalid storage endpoint")
	}
	base.Path = "/" + key
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, base.String(), nil)
	if err != nil {
		return nil, err
	}
	req.URL.Path = "/" + key
	sign(req, emptyPayloadHash, cred, s.Region, "s3", s.now())
	resp, err := s.Client.Do(req)
	if err != nil {
		return nil, errors.New("storage request failed")
	}
	switch resp.StatusCode {
	case http.StatusOK:
		return resp.Body, nil
	case http.StatusNotFound:
		resp.Body.Close()
		return nil, ErrNotFound
	case http.StatusForbidden, http.StatusUnauthorized:
		resp.Body.Close()
		return nil, ErrDenied
	default:
		resp.Body.Close()
		return nil, fmt.Errorf("storage answered status %d", resp.StatusCode)
	}
}

func (s *S3) credentials(ctx context.Context) (Credentials, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.session.AccessKeyID != "" && s.now().Add(time.Minute).Before(s.expires) {
		return s.session, nil
	}
	if s.RoleARN == "" && s.session.AccessKeyID != "" {
		return Credentials{}, ErrDenied
	}
	cred, expires, err := s.assumeRole(ctx)
	if err != nil {
		return Credentials{}, err
	}
	s.session, s.expires = cred, expires
	return cred, nil
}

type assumeRoleResponse struct {
	Result struct {
		Credentials struct {
			AccessKeyID     string `xml:"AccessKeyId"`
			SecretAccessKey string `xml:"SecretAccessKey"`
			SessionToken    string `xml:"SessionToken"`
			Expiration      string `xml:"Expiration"`
		} `xml:"Credentials"`
	} `xml:"AssumeRoleResult"`
}

func (s *S3) assumeRole(ctx context.Context) (Credentials, time.Time, error) {
	form := url.Values{}
	form.Set("Action", "AssumeRole")
	form.Set("Version", "2011-06-15")
	form.Set("RoleArn", s.RoleARN)
	form.Set("RoleSessionName", "hb-focus-read")
	form.Set("ExternalId", s.ExternalID)
	form.Set("DurationSeconds", fmt.Sprint(sessionSeconds))
	body := []byte(canonicalQuery(form))
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, s.stsBase()+"/", bytes.NewReader(body))
	if err != nil {
		return Credentials{}, time.Time{}, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded; charset=utf-8")
	sign(req, payloadHash(body), s.Key, s.Region, "sts", s.now())
	resp, err := s.Client.Do(req)
	if err != nil {
		return Credentials{}, time.Time{}, errors.New("token request failed")
	}
	defer resp.Body.Close()
	switch resp.StatusCode {
	case http.StatusOK:
	case http.StatusForbidden, http.StatusUnauthorized:
		return Credentials{}, time.Time{}, ErrDenied
	default:
		return Credentials{}, time.Time{}, fmt.Errorf("token service answered status %d", resp.StatusCode)
	}
	var parsed assumeRoleResponse
	if err := xml.NewDecoder(io.LimitReader(resp.Body, maxSecretBytes)).Decode(&parsed); err != nil {
		return Credentials{}, time.Time{}, errors.New("token service answer is not valid")
	}
	c := parsed.Result.Credentials
	expires, err := time.Parse(time.RFC3339, c.Expiration)
	if err != nil || c.AccessKeyID == "" || c.SecretAccessKey == "" || c.SessionToken == "" {
		return Credentials{}, time.Time{}, errors.New("token service answer is incomplete")
	}
	return Credentials{AccessKeyID: c.AccessKeyID, SecretAccessKey: c.SecretAccessKey, SessionToken: c.SessionToken}, expires, nil
}

func checkKey(key string) error {
	if key == "" || strings.HasPrefix(key, "/") || strings.Contains(key, "\\") {
		return errors.New("invalid object key")
	}
	for _, part := range strings.Split(key, "/") {
		if part == "" || part == "." || part == ".." {
			return errors.New("invalid object key")
		}
	}
	return nil
}

func NewClient(proxy string) (*http.Client, error) {
	dialer := &net.Dialer{Timeout: 15 * time.Second}
	transport := &http.Transport{
		Proxy:                 nil,
		TLSClientConfig:       &tls.Config{MinVersion: tls.VersionTLS12},
		TLSHandshakeTimeout:   15 * time.Second,
		ResponseHeaderTimeout: 60 * time.Second,
		IdleConnTimeout:       60 * time.Second,
		ForceAttemptHTTP2:     true,
		DisableCompression:    true,
	}
	if proxy == "" {
		dialer.Control = guardAddress
	} else {
		u, err := url.Parse(proxy)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.User != nil {
			return nil, errors.New("proxy must be an http or https URL without credentials")
		}
		transport.Proxy = http.ProxyURL(u)
	}
	transport.DialContext = dialer.DialContext
	return &http.Client{
		Transport: transport,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return errors.New("redirect refused")
		},
	}, nil
}

func guardAddress(_, address string, _ syscall.RawConn) error {
	host, _, err := net.SplitHostPort(address)
	if err != nil {
		return err
	}
	addr, err := netip.ParseAddr(host)
	if err != nil || egress.Blocked(addr) || egress.Metadata(addr) {
		return errors.New("destination address refused")
	}
	return nil
}

func NewSessionStore(bucket, region string, session Credentials, expires time.Time) (Store, error) {
	if CheckBucket(bucket) != nil || CheckRegion(region) != nil || session.AccessKeyID == "" || session.SecretAccessKey == "" || session.SessionToken == "" || !expires.After(time.Now().Add(time.Minute)) {
		return nil, ErrDenied
	}
	client, err := NewClient("")
	if err != nil {
		return nil, err
	}
	return &S3{Client: client, Bucket: bucket, Region: region, session: session, expires: expires}, nil
}

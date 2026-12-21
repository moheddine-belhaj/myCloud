// Package kube is a minimal Kubernetes API client for the deployer (M7): server-side apply and
// delete of single objects, and list and watch of a collection, with the pod's ServiceAccount
// over plain HTTPS. It replaces client-go for these calls, without its dependencies. See README.md.
package kube

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"
)

// In-cluster paths of the ServiceAccount files the kubelet mounts.
const (
	saTokenFile = "/var/run/secrets/kubernetes.io/serviceaccount/token"
	saCAFile    = "/var/run/secrets/kubernetes.io/serviceaccount/ca.crt"
)

// maxErrorBody caps how much of an error response is read.
const maxErrorBody = 64 << 10

// watchTimeout is how long the API server keeps one watch open; the caller then lists and watches again.
const watchTimeout = 5 * time.Minute

// ErrGone means the watch's resourceVersion is too old: list again, then watch from the new one.
var ErrGone = errors.New("kubernetes: watch expired (410 Gone), list again")

// Client talks to one API server with a bearer token read from a file on every request, so the
// projected token's hourly rotation needs no restart. Watches use stream, a client without an
// overall timeout.
type Client struct {
	base      string
	http      *http.Client
	stream    *http.Client
	tokenFile string
}

// Event is one change of a watched collection: ADDED, MODIFIED, DELETED or BOOKMARK.
type Event struct {
	Type   string          `json:"type"`
	Object json.RawMessage `json:"object"`
}

// StatusError is a non-2xx answer of the API server.
type StatusError struct {
	Code    int
	Reason  string
	Message string
}

// Error describes the answer.
func (e *StatusError) Error() string {
	return fmt.Sprintf("kubernetes: %d %s: %s", e.Code, e.Reason, e.Message)
}

// IsNotFound reports a 404.
func IsNotFound(err error) bool {
	var se *StatusError
	return errors.As(err, &se) && se.Code == http.StatusNotFound
}

// New returns a client for base (https://host:port) using hc and the token in tokenFile.
func New(base string, hc *http.Client, tokenFile string) *Client {
	stream := *hc
	stream.Timeout = 0
	return &Client{base: strings.TrimRight(base, "/"), http: hc, stream: &stream, tokenFile: tokenFile}
}

// InCluster builds a client from the pod environment: KUBERNETES_SERVICE_HOST/PORT, the
// ServiceAccount token and the cluster CA. It fails outside a pod.
func InCluster() (*Client, error) {
	host, port := os.Getenv("KUBERNETES_SERVICE_HOST"), os.Getenv("KUBERNETES_SERVICE_PORT")
	if host == "" || port == "" {
		return nil, errors.New("not running in a pod: KUBERNETES_SERVICE_HOST is empty")
	}
	ca, err := os.ReadFile(saCAFile)
	if err != nil {
		return nil, fmt.Errorf("read cluster CA: %w", err)
	}
	pool := x509.NewCertPool()
	if !pool.AppendCertsFromPEM(ca) {
		return nil, errors.New("cluster CA: no certificate found")
	}
	hc := &http.Client{
		Timeout: 15 * time.Second,
		Transport: &http.Transport{
			TLSClientConfig:     &tls.Config{RootCAs: pool, MinVersion: tls.VersionTLS12},
			ForceAttemptHTTP2:   true,
			MaxIdleConnsPerHost: 4,
			IdleConnTimeout:     90 * time.Second,
		},
	}
	return New("https://"+net.JoinHostPort(host, port), hc, saTokenFile), nil
}

// Apply server-side applies obj at path (e.g. /apis/argoproj.io/v1alpha1/namespaces/argocd/applications/x)
// as fieldManager, taking over fields set by others (force): the deployer owns these objects.
func (c *Client) Apply(ctx context.Context, path string, obj any, fieldManager string) error {
	body, err := json.Marshal(obj)
	if err != nil {
		return fmt.Errorf("encode object: %w", err)
	}
	q := url.Values{"fieldManager": {fieldManager}, "force": {"true"}}
	return c.do(ctx, http.MethodPatch, path+"?"+q.Encode(), "application/apply-patch+yaml", body)
}

// Delete removes the object at path in the background (finalizers still run). A missing object is
// not an error: Delete is safe to repeat.
func (c *Client) Delete(ctx context.Context, path string) error {
	body := []byte(`{"kind":"DeleteOptions","apiVersion":"v1","propagationPolicy":"Background"}`)
	err := c.do(ctx, http.MethodDelete, path, "application/json", body)
	if IsNotFound(err) {
		return nil
	}
	return err
}

// List returns the items of the collection at path (e.g. /api/v1/namespaces/x/pods) matching
// labelSelector, and the collection's resourceVersion to watch from.
func (c *Client) List(ctx context.Context, path, labelSelector string) ([]json.RawMessage, string, error) {
	q := url.Values{}
	if labelSelector != "" {
		q.Set("labelSelector", labelSelector)
	}
	resp, err := c.send(ctx, c.http, http.MethodGet, path+"?"+q.Encode(), "", nil)
	if err != nil {
		return nil, "", err
	}
	defer resp.Body.Close()
	var list struct {
		Metadata struct {
			ResourceVersion string `json:"resourceVersion"`
		} `json:"metadata"`
		Items []json.RawMessage `json:"items"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&list); err != nil {
		return nil, "", fmt.Errorf("decode list: %w", err)
	}
	return list.Items, list.Metadata.ResourceVersion, nil
}

// Watch streams changes of the collection at path from resourceVersion to fn, until the API
// server closes the watch (after about five minutes, nil), ctx ends, fn fails, or the version is
// too old (ErrGone). Bookmarks are passed on so the caller can keep its resourceVersion fresh.
func (c *Client) Watch(ctx context.Context, path, labelSelector, resourceVersion string, fn func(Event) error) error {
	q := url.Values{
		"watch":               {"1"},
		"allowWatchBookmarks": {"true"},
		"timeoutSeconds":      {strconv.Itoa(int(watchTimeout.Seconds()))},
		"resourceVersion":     {resourceVersion},
	}
	if labelSelector != "" {
		q.Set("labelSelector", labelSelector)
	}
	resp, err := c.send(ctx, c.stream, http.MethodGet, path+"?"+q.Encode(), "", nil)
	if err != nil {
		var se *StatusError
		if errors.As(err, &se) && se.Code == http.StatusGone {
			return ErrGone
		}
		return err
	}
	defer resp.Body.Close()
	dec := json.NewDecoder(resp.Body)
	for {
		var ev Event
		if err := dec.Decode(&ev); err != nil {
			if errors.Is(err, io.EOF) || ctx.Err() != nil {
				return ctx.Err()
			}
			return fmt.Errorf("watch stream: %w", err)
		}
		if ev.Type == "ERROR" {
			var st struct {
				Code    int    `json:"code"`
				Reason  string `json:"reason"`
				Message string `json:"message"`
			}
			_ = json.Unmarshal(ev.Object, &st)
			if st.Code == http.StatusGone {
				return ErrGone
			}
			return &StatusError{Code: st.Code, Reason: st.Reason, Message: st.Message}
		}
		if err := fn(ev); err != nil {
			return err
		}
	}
}

// do sends one request and discards a 2xx answer.
func (c *Client) do(ctx context.Context, method, path, contentType string, body []byte) error {
	resp, err := c.send(ctx, c.http, method, path, contentType, body)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, resp.Body)
	return nil
}

// send sends one request with the current token and turns a non-2xx answer into a StatusError;
// on success the caller closes the body.
func (c *Client) send(ctx context.Context, hc *http.Client, method, path, contentType string, body []byte) (*http.Response, error) {
	token, err := os.ReadFile(c.tokenFile)
	if err != nil {
		return nil, fmt.Errorf("read service account token: %w", err)
	}
	var rd io.Reader
	if body != nil {
		rd = bytes.NewReader(body)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.base+path, rd)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+strings.TrimSpace(string(token)))
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	req.Header.Set("Accept", "application/json")
	resp, err := hc.Do(req)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode >= 200 && resp.StatusCode < 300 {
		return resp, nil
	}
	defer resp.Body.Close()
	var st struct {
		Reason  string `json:"reason"`
		Message string `json:"message"`
	}
	_ = json.NewDecoder(io.LimitReader(resp.Body, maxErrorBody)).Decode(&st)
	return nil, &StatusError{Code: resp.StatusCode, Reason: st.Reason, Message: st.Message}
}

// Package kube is a minimal Kubernetes API client for the deployer (M7): server-side apply and
// delete of single objects with the pod's ServiceAccount, over plain HTTPS. It replaces client-go
// for three calls, without its dependencies. See README.md.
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

// Client talks to one API server with a bearer token read from a file on every request, so the
// projected token's hourly rotation needs no restart.
type Client struct {
	base      string
	http      *http.Client
	tokenFile string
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
	return &Client{base: strings.TrimRight(base, "/"), http: hc, tokenFile: tokenFile}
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

// do sends one request with the current token and turns a non-2xx answer into a StatusError.
func (c *Client) do(ctx context.Context, method, path, contentType string, body []byte) error {
	token, err := os.ReadFile(c.tokenFile)
	if err != nil {
		return fmt.Errorf("read service account token: %w", err)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.base+path, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+strings.TrimSpace(string(token)))
	req.Header.Set("Content-Type", contentType)
	req.Header.Set("Accept", "application/json")
	resp, err := c.http.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 200 && resp.StatusCode < 300 {
		_, _ = io.Copy(io.Discard, resp.Body)
		return nil
	}
	var st struct {
		Reason  string `json:"reason"`
		Message string `json:"message"`
	}
	_ = json.NewDecoder(io.LimitReader(resp.Body, maxErrorBody)).Decode(&st)
	return &StatusError{Code: resp.StatusCode, Reason: st.Reason, Message: st.Message}
}

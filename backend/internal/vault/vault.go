// Package vault is a minimal Vault client for the deployer (M7 PR 4b): Kubernetes auth with the
// pod's ServiceAccount token, and write-only access to one KV v2 entry per tenant. It never reads a
// secret value back; metadata (versions, the list of stored names) is all it can see. See README.md.
package vault

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"
)

// maxBody caps how much of a Vault answer is read.
const maxBody = 64 << 10

// renewBefore re-logs in this long before the token expires.
const renewBefore = time.Minute

// Error is a non-2xx answer of Vault, without the request body (which may hold secret values).
type Error struct {
	Code   int
	Errors []string
}

// Error describes the answer.
func (e *Error) Error() string {
	return fmt.Sprintf("vault: %d %s", e.Code, strings.Join(e.Errors, "; "))
}

// IsNotFound reports a 404.
func IsNotFound(err error) bool {
	var ve *Error
	return errors.As(err, &ve) && ve.Code == http.StatusNotFound
}

// Config says how to reach Vault and who to log in as.
type Config struct {
	Addr     string // https://vault.example:8200
	Role     string // Kubernetes auth role, e.g. deployer-dev
	AuthPath string // Kubernetes auth mount, default "kubernetes"
	Mount    string // KV v2 mount, default "secret"
	JWTFile  string // ServiceAccount token file
}

// Client logs in lazily, keeps the token until shortly before it expires, and logs in again when
// Vault answers 403 once (a revoked or expired token).
type Client struct {
	cfg  Config
	http *http.Client
	now  func() time.Time

	mu      sync.Mutex
	token   string
	expires time.Time
}

// Metadata is what the deployer may know about a tenant entry: its version and stored names.
type Metadata struct {
	CurrentVersion int
	Names          []string
}

// New returns a client; hc may carry a custom CA for tests.
func New(cfg Config, hc *http.Client) *Client {
	if cfg.AuthPath == "" {
		cfg.AuthPath = "kubernetes"
	}
	if cfg.Mount == "" {
		cfg.Mount = "secret"
	}
	cfg.Addr = strings.TrimRight(cfg.Addr, "/")
	return &Client{cfg: cfg, http: hc, now: time.Now}
}

// Metadata reads the entry's metadata; a missing entry is (nil, nil).
func (c *Client) Metadata(ctx context.Context, path string) (*Metadata, error) {
	var out struct {
		Data struct {
			CurrentVersion int               `json:"current_version"`
			CustomMetadata map[string]string `json:"custom_metadata"`
		} `json:"data"`
	}
	err := c.call(ctx, http.MethodGet, c.cfg.Mount+"/metadata/"+path, "", nil, &out)
	if IsNotFound(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	md := &Metadata{CurrentVersion: out.Data.CurrentVersion}
	if names := out.Data.CustomMetadata["secrets"]; names != "" {
		md.Names = strings.Split(names, ",")
	}
	return md, nil
}

// Write stores values as a new version: a fresh entry is created, an existing one is merged
// (names not in values keep their stored value). It returns the new version.
func (c *Client) Write(ctx context.Context, path string, values map[string]string, exists bool) (int, error) {
	body, err := json.Marshal(map[string]any{"data": values})
	if err != nil {
		return 0, err
	}
	method, ctype := http.MethodPost, "application/json"
	if exists {
		method, ctype = http.MethodPatch, "application/merge-patch+json"
	}
	var out struct {
		Data struct {
			Version int `json:"version"`
		} `json:"data"`
	}
	if err := c.call(ctx, method, c.cfg.Mount+"/data/"+path, ctype, body, &out); err != nil {
		return 0, err
	}
	return out.Data.Version, nil
}

// SetNames records which names the entry holds (custom metadata "secrets"), so the deployer can
// tell a missing secret from a stored one without reading values. Older versions beyond
// maxVersions are dropped by Vault.
func (c *Client) SetNames(ctx context.Context, path string, names []string, maxVersions int) error {
	body, err := json.Marshal(map[string]any{
		"max_versions":    maxVersions,
		"custom_metadata": map[string]string{"secrets": strings.Join(names, ",")},
	})
	if err != nil {
		return err
	}
	return c.call(ctx, http.MethodPost, c.cfg.Mount+"/metadata/"+path, "application/json", body, nil)
}

// Destroy deletes the entry with every version and its metadata; a missing entry is fine.
func (c *Client) Destroy(ctx context.Context, path string) error {
	err := c.call(ctx, http.MethodDelete, c.cfg.Mount+"/metadata/"+path, "", nil, nil)
	if IsNotFound(err) {
		return nil
	}
	return err
}

// call sends one request with a valid token, logging in again once on 403.
func (c *Client) call(ctx context.Context, method, path, ctype string, body []byte, out any) error {
	for attempt := 0; ; attempt++ {
		token, err := c.login(ctx, attempt > 0)
		if err != nil {
			return err
		}
		err = c.do(ctx, method, path, ctype, token, body, out)
		var ve *Error
		if attempt == 0 && errors.As(err, &ve) && ve.Code == http.StatusForbidden {
			continue
		}
		return err
	}
}

// login returns the cached token, or logs in with the ServiceAccount token (read fresh each time).
func (c *Client) login(ctx context.Context, force bool) (string, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if !force && c.token != "" && c.now().Before(c.expires.Add(-renewBefore)) {
		return c.token, nil
	}
	jwt, err := os.ReadFile(c.cfg.JWTFile)
	if err != nil {
		return "", fmt.Errorf("read service account token: %w", err)
	}
	body, _ := json.Marshal(map[string]string{"role": c.cfg.Role, "jwt": strings.TrimSpace(string(jwt))})
	var out struct {
		Auth struct {
			ClientToken   string `json:"client_token"`
			LeaseDuration int    `json:"lease_duration"`
		} `json:"auth"`
	}
	if err := c.do(ctx, http.MethodPost, "auth/"+c.cfg.AuthPath+"/login", "application/json", "", body, &out); err != nil {
		return "", fmt.Errorf("vault login as %s: %w", c.cfg.Role, err)
	}
	if out.Auth.ClientToken == "" {
		return "", errors.New("vault login: no token in the answer")
	}
	c.token = out.Auth.ClientToken
	c.expires = c.now().Add(time.Duration(out.Auth.LeaseDuration) * time.Second)
	return c.token, nil
}

// do sends one request to /v1/<path> and decodes a 2xx answer into out.
func (c *Client) do(ctx context.Context, method, path, ctype, token string, body []byte, out any) error {
	var rd io.Reader
	if body != nil {
		rd = bytes.NewReader(body)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.cfg.Addr+"/v1/"+path, rd)
	if err != nil {
		return err
	}
	if ctype != "" {
		req.Header.Set("Content-Type", ctype)
	}
	if token != "" {
		req.Header.Set("X-Vault-Token", token)
	}
	req.Header.Set("X-Vault-Request", "true")
	resp, err := c.http.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, maxBody))
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		var e struct {
			Errors []string `json:"errors"`
		}
		_ = json.Unmarshal(raw, &e)
		if len(e.Errors) == 0 {
			e.Errors = []string{http.StatusText(resp.StatusCode)}
		}
		return &Error{Code: resp.StatusCode, Errors: e.Errors}
	}
	if out == nil || len(raw) == 0 {
		return nil
	}
	if err := json.Unmarshal(raw, out); err != nil {
		return fmt.Errorf("vault: decode %s answer: %w", strconv.Quote(path), err)
	}
	return nil
}

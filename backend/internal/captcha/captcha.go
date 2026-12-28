// Package captcha checks Cloudflare Turnstile tokens with the siteverify API, so login and register
// can tell people from bots (M8). See README.md.
package captcha

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strings"
	"time"
)

// SiteverifyURL is Cloudflare's endpoint that checks a token.
const SiteverifyURL = "https://challenges.cloudflare.com/turnstile/v0/siteverify"

// maxTokenLen is the longest token Turnstile issues.
const maxTokenLen = 2048

// maxResponseBytes caps the siteverify answer we read.
const maxResponseBytes = 64 << 10

var (
	// ErrMissing means the request carried no token.
	ErrMissing = errors.New("captcha: no token")
	// ErrRejected means Cloudflare said no: wrong, expired, reused, or made for another form.
	ErrRejected = errors.New("captcha: token rejected")
	// ErrUnavailable means the check could not be done: network, Cloudflare or our secret.
	ErrUnavailable = errors.New("captcha: check unavailable")
)

// Verifier checks tokens against siteverify with one secret key.
type Verifier struct {
	secret string
	url    string
	client *http.Client
}

// New returns a Verifier for secret, with a 5 second timeout per check.
func New(secret string) *Verifier {
	return &Verifier{secret: secret, url: SiteverifyURL, client: &http.Client{Timeout: 5 * time.Second}}
}

// WithURL sends checks to another siteverify endpoint; tests use it.
func (v *Verifier) WithURL(url string) *Verifier {
	v.url = url
	return v
}

type siteverifyRequest struct {
	Secret   string `json:"secret"`
	Response string `json:"response"`
	RemoteIP string `json:"remoteip,omitempty"`
}

type siteverifyResponse struct {
	Success    bool     `json:"success"`
	ErrorCodes []string `json:"error-codes"`
	Action     string   `json:"action"`
	Hostname   string   `json:"hostname"`
}

// Verify checks token for action (the widget's "action", e.g. "login"). remoteIP is optional.
// It returns nil, or an error wrapping ErrMissing, ErrRejected or ErrUnavailable.
func (v *Verifier) Verify(ctx context.Context, token, remoteIP, action string) error {
	if token == "" {
		return ErrMissing
	}
	if len(token) > maxTokenLen {
		return fmt.Errorf("%w: token too long", ErrRejected)
	}
	res, err := v.siteverify(ctx, siteverifyRequest{Secret: v.secret, Response: token, RemoteIP: remoteIP})
	if err != nil {
		return fmt.Errorf("%w: %v", ErrUnavailable, err)
	}
	return judge(res, action)
}

// siteverify posts one check to Cloudflare and decodes the answer.
func (v *Verifier) siteverify(ctx context.Context, body siteverifyRequest) (siteverifyResponse, error) {
	var res siteverifyResponse
	b, err := json.Marshal(body)
	if err != nil {
		return res, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, v.url, bytes.NewReader(b))
	if err != nil {
		return res, err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := v.client.Do(req)
	if err != nil {
		return res, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return res, fmt.Errorf("siteverify status %d", resp.StatusCode)
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, maxResponseBytes)).Decode(&res); err != nil {
		return res, fmt.Errorf("siteverify answer: %w", err)
	}
	return res, nil
}

// judge turns a siteverify answer into nil or an error. Problems on our side (secret, Cloudflare)
// are ErrUnavailable; everything about the token is ErrRejected. An answer naming another action
// is rejected, so a token solved on one form can't be used on another.
func judge(res siteverifyResponse, action string) error {
	if !res.Success {
		codes := strings.Join(res.ErrorCodes, ",")
		if slices.ContainsFunc(res.ErrorCodes, func(c string) bool {
			return c == "internal-error" || strings.HasSuffix(c, "-input-secret")
		}) {
			return fmt.Errorf("%w: %s", ErrUnavailable, codes)
		}
		return fmt.Errorf("%w: %s", ErrRejected, codes)
	}
	if action != "" && res.Action != "" && res.Action != action {
		return fmt.Errorf("%w: action %q, want %q", ErrRejected, res.Action, action)
	}
	return nil
}

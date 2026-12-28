package auth

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/moheddine-belhaj/mycloud/backend/internal/captcha"
)

// fakeCaptcha answers every check with err and remembers what it was asked.
type fakeCaptcha struct {
	err                     error
	token, remoteIP, action string
}

func (f *fakeCaptcha) Verify(_ context.Context, token, remoteIP, action string) error {
	f.token, f.remoteIP, f.action = token, remoteIP, action
	return f.err
}

// jsonBody returns a valid body for the login or register route.
func jsonBody(path string) *strings.Reader {
	if path == "/api/auth/login" {
		return strings.NewReader(`{"email":"mo@example.com","password":"correct horse battery"}`)
	}
	return strings.NewReader(registerBody("code", "mo@example.com", "correct horse battery"))
}

// captchaMux serves the API with captcha v and no database: requests that pass the captcha would
// need one, so these tests only send requests the captcha stops.
func captchaMux(v CaptchaVerifier) *http.ServeMux {
	mux := http.NewServeMux()
	NewHandler(nil).WithCaptcha(v, "site-key").Routes(mux)
	return mux
}

func TestCaptchaStopsLoginAndRegister(t *testing.T) {
	tests := []struct {
		name   string
		err    error
		status int
		code   string
	}{
		{"no token", captcha.ErrMissing, http.StatusBadRequest, "captcha_required"},
		{"rejected", fmt.Errorf("%w: timeout-or-duplicate", captcha.ErrRejected), http.StatusBadRequest, "captcha_failed"},
		{"cloudflare down", fmt.Errorf("%w: dial", captcha.ErrUnavailable), http.StatusServiceUnavailable, "captcha_unavailable"},
	}
	for _, tc := range tests {
		for _, path := range []string{"/api/auth/login", "/api/auth/register"} {
			t.Run(tc.name+" "+path, func(t *testing.T) {
				f := &fakeCaptcha{err: tc.err}
				req := httptest.NewRequest(http.MethodPost, path, jsonBody(path))
				req.Header.Set("Content-Type", "application/json")
				req.Header.Set(HeaderCaptcha, "tok")
				req.Header.Set(HeaderClientIP, "203.0.113.7")
				rec := httptest.NewRecorder()
				captchaMux(f).ServeHTTP(rec, req)
				if rec.Code != tc.status {
					t.Fatalf("status = %d, want %d (body %s)", rec.Code, tc.status, rec.Body)
				}
				if got := errorCode(t, rec); got != tc.code {
					t.Errorf("error = %q, want %q", got, tc.code)
				}
				want := map[string]string{"/api/auth/login": "login", "/api/auth/register": "register"}[path]
				if f.token != "tok" || f.remoteIP != "203.0.113.7" || f.action != want {
					t.Errorf("verifier got token %q ip %q action %q", f.token, f.remoteIP, f.action)
				}
			})
		}
	}
}

func TestCaptchaConfig(t *testing.T) {
	for _, tc := range []struct {
		name string
		v    CaptchaVerifier
		want string
	}{
		{"on", &fakeCaptcha{}, "site-key"},
		{"off", nil, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			captchaMux(tc.v).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/auth/captcha", nil))
			var got captchaResponse
			if err := json.NewDecoder(rec.Body).Decode(&got); err != nil || rec.Code != http.StatusOK {
				t.Fatalf("status %d, decode %v", rec.Code, err)
			}
			if got.SiteKey != tc.want {
				t.Errorf("siteKey = %q, want %q", got.SiteKey, tc.want)
			}
		})
	}
}

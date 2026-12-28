package main

import (
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestRoutes(t *testing.T) {
	mux := newMux(nil)
	for _, path := range []string{"/healthz", "/readyz", "/api/auth/version"} {
		t.Run(path, func(t *testing.T) {
			rec := httptest.NewRecorder()
			mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
			if rec.Code != http.StatusOK {
				t.Fatalf("GET %s = %d, want 200", path, rec.Code)
			}
		})
	}
}

func TestVersion(t *testing.T) {
	old := version
	version = "sha-test123"
	t.Cleanup(func() { version = old })

	rec := httptest.NewRecorder()
	newMux(nil).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/auth/version", nil))

	var got map[string]string
	if err := json.NewDecoder(rec.Body).Decode(&got); err != nil {
		t.Fatalf("decode body: %v", err)
	}
	if got["service"] != "auth" || got["version"] != "sha-test123" {
		t.Errorf("body = %v, want service=auth version=sha-test123", got)
	}
}

// The router itself is wrapped in cross-origin protection, not only the API
// handler, so a forgotten wrapper on a new route can't open a CSRF hole.
func TestRouterRejectsCrossSitePost(t *testing.T) {
	req := httptest.NewRequest(http.MethodPost, "/api/auth/version", nil)
	req.Header.Set("Sec-Fetch-Site", "cross-site")
	rec := httptest.NewRecorder()
	newMux(nil).ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Errorf("cross-site POST = %d, want 403", rec.Code)
	}
}

func TestLoadTOTPKeys(t *testing.T) {
	key := make([]byte, 32)
	if _, err := rand.Read(key); err != nil {
		t.Fatal(err)
	}
	good := base64.StdEncoding.EncodeToString(key)

	for name, tc := range map[string]struct {
		value   string
		wantErr string
	}{
		"valid":            {good, ""},
		"trailing newline": {good + "\n", ""},
		"missing":          {"", "TOTP_KEY is required"},
		"not base64":       {"%%%", "not valid base64"},
		"16 bytes":         {base64.StdEncoding.EncodeToString(key[:16]), "must be 32 bytes"},
	} {
		t.Run(name, func(t *testing.T) {
			kr, err := loadTOTPKeys(func(k string) string {
				if k == "TOTP_KEY" {
					return tc.value
				}
				return ""
			})
			if tc.wantErr == "" {
				if err != nil || kr.CurrentID() != totpKeyID {
					t.Fatalf("got %v, %v; want key ID %d", kr, err, totpKeyID)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
				t.Fatalf("err = %v, want it to contain %q", err, tc.wantErr)
			}
			if strings.Contains(err.Error(), good) {
				t.Error("error message contains the key")
			}
		})
	}
}

// The ForwardAuth endpoint lives only on the internal listener: the public
// router (behind the Ingress) must not serve it under any path.
func TestVerifyOnlyOnInternalListener(t *testing.T) {
	called := false
	stub := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		called = true
		w.WriteHeader(http.StatusOK)
	})
	internal := newInternalMux(stub)

	rec := httptest.NewRecorder()
	internal.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/verify", nil))
	if rec.Code != http.StatusOK || !called {
		t.Fatalf("internal GET /verify = %d (called %v), want 200 from the verify handler", rec.Code, called)
	}

	for _, path := range []string{"/healthz", "/api/auth/version", "/api/auth/me"} {
		rec := httptest.NewRecorder()
		internal.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		if rec.Code != http.StatusNotFound {
			t.Errorf("internal GET %s = %d, want 404", path, rec.Code)
		}
	}

	public := newMux(nil)
	for _, path := range []string{"/verify", "/api/auth/verify"} {
		rec := httptest.NewRecorder()
		public.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		if rec.Code != http.StatusNotFound {
			t.Errorf("public GET %s = %d, want 404", path, rec.Code)
		}
	}
}

func TestNewLimiterOffWithoutRedis(t *testing.T) {
	l, closeFn := newLimiter(func(string) string { return "" })
	defer closeFn()
	if l != nil {
		t.Fatal("newLimiter without REDIS_ADDR returned a limiter, want nil")
	}
	l, closeFn = newLimiter(func(k string) string {
		return map[string]string{"REDIS_ADDR": "127.0.0.1:6379", "REDIS_USER": "auth"}[k]
	})
	defer closeFn()
	if l == nil {
		t.Fatal("newLimiter with REDIS_ADDR returned nil")
	}
}

func TestNewCaptcha(t *testing.T) {
	env := func(m map[string]string) func(string) string { return func(k string) string { return m[k] } }

	if v, key, err := newCaptcha(env(nil)); v != nil || key != "" || err != nil {
		t.Errorf("no secret: got %v %q %v, want captcha off", v, key, err)
	}
	if _, _, err := newCaptcha(env(map[string]string{"TURNSTILE_SECRET": "s"})); err == nil {
		t.Error("secret without site key: want an error")
	}
	v, key, err := newCaptcha(env(map[string]string{"TURNSTILE_SECRET": "s", "TURNSTILE_SITE_KEY": "k"}))
	if v == nil || key != "k" || err != nil {
		t.Errorf("secret and site key: got %v %q %v, want captcha on", v, key, err)
	}
}

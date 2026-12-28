package captcha

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// fakeSiteverify answers like Cloudflare with the given body and records what it was sent.
func fakeSiteverify(t *testing.T, status int, body string, got *siteverifyRequest) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.Header.Get("Content-Type") != "application/json" {
			t.Errorf("request = %s %s, want POST application/json", r.Method, r.Header.Get("Content-Type"))
		}
		if got != nil {
			_ = json.NewDecoder(r.Body).Decode(got)
		}
		w.WriteHeader(status)
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(srv.Close)
	return srv
}

func TestVerify(t *testing.T) {
	tests := []struct {
		name   string
		status int
		body   string
		token  string
		want   error
	}{
		{"ok", 200, `{"success":true,"action":"login","hostname":"cloud.mohedine.dev"}`, "tok", nil},
		{"ok without action (test keys)", 200, `{"success":true}`, "tok", nil},
		{"missing token", 200, `{"success":true}`, "", ErrMissing},
		{"too long", 200, `{"success":true}`, strings.Repeat("a", maxTokenLen+1), ErrRejected},
		{"other form", 200, `{"success":true,"action":"register"}`, "tok", ErrRejected},
		{"bad token", 200, `{"success":false,"error-codes":["invalid-input-response"]}`, "tok", ErrRejected},
		{"reused", 200, `{"success":false,"error-codes":["timeout-or-duplicate"]}`, "tok", ErrRejected},
		{"wrong secret", 200, `{"success":false,"error-codes":["invalid-input-secret"]}`, "tok", ErrUnavailable},
		{"cloudflare error", 200, `{"success":false,"error-codes":["internal-error"]}`, "tok", ErrUnavailable},
		{"http 500", 500, `oops`, "tok", ErrUnavailable},
		{"not json", 200, `<html>`, "tok", ErrUnavailable},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			srv := fakeSiteverify(t, tc.status, tc.body, nil)
			err := New("secret").WithURL(srv.URL).Verify(context.Background(), tc.token, "203.0.113.7", "login")
			if tc.want == nil && err != nil || tc.want != nil && !errors.Is(err, tc.want) {
				t.Fatalf("Verify = %v, want %v", err, tc.want)
			}
		})
	}
}

func TestVerifySendsSecretTokenAndIP(t *testing.T) {
	var got siteverifyRequest
	srv := fakeSiteverify(t, 200, `{"success":true}`, &got)
	if err := New("s3cret").WithURL(srv.URL).Verify(context.Background(), "tok", "203.0.113.7", "login"); err != nil {
		t.Fatal(err)
	}
	if got != (siteverifyRequest{Secret: "s3cret", Response: "tok", RemoteIP: "203.0.113.7"}) {
		t.Errorf("sent %+v", got)
	}
}

func TestVerifyUnreachable(t *testing.T) {
	err := New("s").WithURL("http://127.0.0.1:1").Verify(context.Background(), "tok", "", "login")
	if !errors.Is(err, ErrUnavailable) {
		t.Fatalf("Verify = %v, want ErrUnavailable", err)
	}
}

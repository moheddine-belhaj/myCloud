package kube

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// fakeAPI records the last request and answers with status and body.
type fakeAPI struct {
	method, path, query, contentType, auth string
	body                                   []byte
	status                                 int
	answer                                 string
}

// ServeHTTP implements http.Handler.
func (f *fakeAPI) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.method, f.path, f.query = r.Method, r.URL.Path, r.URL.RawQuery
	f.contentType, f.auth = r.Header.Get("Content-Type"), r.Header.Get("Authorization")
	f.body, _ = io.ReadAll(r.Body)
	w.WriteHeader(f.status)
	_, _ = io.WriteString(w, f.answer)
}

// newClient starts a fake API server and a client with a token file.
func newClient(t *testing.T, f *fakeAPI) (*Client, string) {
	t.Helper()
	srv := httptest.NewServer(f)
	t.Cleanup(srv.Close)
	tok := filepath.Join(t.TempDir(), "token")
	if err := os.WriteFile(tok, []byte("token-1\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	return New(srv.URL, srv.Client(), tok), tok
}

// TestApply checks the server-side apply request.
func TestApply(t *testing.T) {
	f := &fakeAPI{status: http.StatusOK}
	c, _ := newClient(t, f)
	obj := map[string]any{"apiVersion": "v1", "kind": "ConfigMap", "metadata": map[string]any{"name": "x"}}
	if err := c.Apply(context.Background(), "/api/v1/namespaces/a/configmaps/x", obj, "mycloud-deployer"); err != nil {
		t.Fatal(err)
	}
	if f.method != http.MethodPatch || f.path != "/api/v1/namespaces/a/configmaps/x" || f.contentType != "application/apply-patch+yaml" {
		t.Fatalf("request: %s %s %s", f.method, f.path, f.contentType)
	}
	if f.query != "fieldManager=mycloud-deployer&force=true" || f.auth != "Bearer token-1" {
		t.Fatalf("query %q auth %q", f.query, f.auth)
	}
	var got map[string]any
	if json.Unmarshal(f.body, &got) != nil || got["kind"] != "ConfigMap" {
		t.Fatalf("body %s", f.body)
	}
}

// TestTokenIsReadEveryTime checks a rotated token is used without a restart.
func TestTokenIsReadEveryTime(t *testing.T) {
	f := &fakeAPI{status: http.StatusOK}
	c, tok := newClient(t, f)
	_ = os.WriteFile(tok, []byte("token-2"), 0o600)
	_ = c.Apply(context.Background(), "/x", map[string]any{}, "m")
	if f.auth != "Bearer token-2" {
		t.Fatalf("auth %q", f.auth)
	}
}

// TestErrors checks status errors carry the API server's reason, and that a missing object deletes fine.
func TestErrors(t *testing.T) {
	f := &fakeAPI{status: http.StatusForbidden, answer: `{"kind":"Status","reason":"Forbidden","message":"cannot patch"}`}
	c, _ := newClient(t, f)
	err := c.Apply(context.Background(), "/x", map[string]any{}, "m")
	var se *StatusError
	if !asStatus(err, &se) || se.Code != 403 || se.Reason != "Forbidden" || !strings.Contains(err.Error(), "cannot patch") {
		t.Fatalf("err %v", err)
	}
	f.status, f.answer = http.StatusNotFound, `{"reason":"NotFound"}`
	if err := c.Delete(context.Background(), "/x"); err != nil {
		t.Fatalf("delete of a missing object: %v", err)
	}
	if f.method != http.MethodDelete || !strings.Contains(string(f.body), `"propagationPolicy":"Background"`) {
		t.Fatalf("delete request %s %s", f.method, f.body)
	}
	f.status = http.StatusInternalServerError
	if err := c.Delete(context.Background(), "/x"); err == nil {
		t.Fatal("500 on delete not reported")
	}
}

// TestInClusterOutsideAPod refuses to build a client without the pod environment.
func TestInClusterOutsideAPod(t *testing.T) {
	t.Setenv("KUBERNETES_SERVICE_HOST", "")
	if _, err := InCluster(); err == nil {
		t.Fatal("built a client outside a pod")
	}
}

// asStatus is errors.As for StatusError.
func asStatus(err error, se **StatusError) bool {
	e, ok := err.(*StatusError)
	*se = e
	return ok
}

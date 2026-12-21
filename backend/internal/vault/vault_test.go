package vault

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

// fakeVault is a KV v2 engine at "secret" with Kubernetes auth, as the deployer's policy sees it:
// data can be written, never read.
type fakeVault struct {
	mu       sync.Mutex
	logins   int
	lastJWT  string
	lastRole string
	tokens   map[string]bool
	data     map[string]map[string]string
	versions map[string]int
	meta     map[string]map[string]string
	methods  []string
}

func newFake() *fakeVault {
	return &fakeVault{tokens: map[string]bool{}, data: map[string]map[string]string{}, versions: map[string]int{}, meta: map[string]map[string]string{}}
}

// ServeHTTP implements the few endpoints the client uses.
func (f *fakeVault) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.methods = append(f.methods, r.Method+" "+r.URL.Path)
	fail := func(code int, msg string) {
		w.WriteHeader(code)
		_ = json.NewEncoder(w).Encode(map[string]any{"errors": []string{msg}})
	}
	if r.URL.Path == "/v1/auth/kubernetes/login" {
		var in struct{ Role, JWT string }
		_ = json.NewDecoder(r.Body).Decode(&in)
		f.logins++
		f.lastJWT, f.lastRole = in.JWT, in.Role
		tok := "tok-" + string(rune('0'+f.logins))
		f.tokens[tok] = true
		_ = json.NewEncoder(w).Encode(map[string]any{"auth": map[string]any{"client_token": tok, "lease_duration": 900}})
		return
	}
	if !f.tokens[r.Header.Get("X-Vault-Token")] {
		fail(403, "permission denied")
		return
	}
	switch {
	case strings.HasPrefix(r.URL.Path, "/v1/secret/data/"):
		p := strings.TrimPrefix(r.URL.Path, "/v1/secret/data/")
		var in struct{ Data map[string]string }
		_ = json.NewDecoder(r.Body).Decode(&in)
		switch r.Method {
		case http.MethodPost:
			f.data[p] = in.Data
		case http.MethodPatch:
			if r.Header.Get("Content-Type") != "application/merge-patch+json" {
				fail(400, "wrong content type")
				return
			}
			if f.data[p] == nil {
				fail(404, "")
				return
			}
			for k, v := range in.Data {
				f.data[p][k] = v
			}
		default:
			fail(403, "permission denied")
			return
		}
		f.versions[p]++
		_ = json.NewEncoder(w).Encode(map[string]any{"data": map[string]any{"version": f.versions[p]}})
	case strings.HasPrefix(r.URL.Path, "/v1/secret/metadata/"):
		p := strings.TrimPrefix(r.URL.Path, "/v1/secret/metadata/")
		switch r.Method {
		case http.MethodGet:
			if f.versions[p] == 0 {
				fail(404, "")
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"data": map[string]any{"current_version": f.versions[p], "custom_metadata": f.meta[p]}})
		case http.MethodPost:
			var in struct {
				CustomMetadata map[string]string `json:"custom_metadata"`
				MaxVersions    int               `json:"max_versions"`
			}
			_ = json.NewDecoder(r.Body).Decode(&in)
			f.meta[p] = in.CustomMetadata
			w.WriteHeader(204)
		case http.MethodDelete:
			if f.versions[p] == 0 {
				fail(404, "")
				return
			}
			delete(f.data, p)
			delete(f.versions, p)
			delete(f.meta, p)
			w.WriteHeader(204)
		}
	default:
		fail(404, "")
	}
}

// newClient starts the fake and a client with a token file.
func newClient(t *testing.T, f *fakeVault) *Client {
	t.Helper()
	srv := httptest.NewServer(f)
	t.Cleanup(srv.Close)
	jwt := filepath.Join(t.TempDir(), "token")
	if err := os.WriteFile(jwt, []byte("sa-jwt\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	return New(Config{Addr: srv.URL + "/", Role: "deployer-dev", JWTFile: jwt}, srv.Client())
}

// TestWriteMergeAndMetadata walks a tenant entry through create, merge, names and destroy.
func TestWriteMergeAndMetadata(t *testing.T) {
	f := newFake()
	c := newClient(t, f)
	ctx := context.Background()
	const p = "tenants/dev/mohedine/shop"

	if md, err := c.Metadata(ctx, p); md != nil || err != nil {
		t.Fatalf("missing entry: %v %v", md, err)
	}
	v, err := c.Write(ctx, p, map[string]string{"A": "1", "B": "2"}, false)
	if err != nil || v != 1 {
		t.Fatalf("create: %d %v", v, err)
	}
	if err := c.SetNames(ctx, p, []string{"A", "B"}, 5); err != nil {
		t.Fatal(err)
	}
	v, err = c.Write(ctx, p, map[string]string{"B": "3"}, true)
	if err != nil || v != 2 {
		t.Fatalf("merge: %d %v", v, err)
	}
	if f.data[p]["A"] != "1" || f.data[p]["B"] != "3" {
		t.Fatalf("merge lost a value: %v", f.data[p])
	}
	md, err := c.Metadata(ctx, p)
	if err != nil || md.CurrentVersion != 2 || strings.Join(md.Names, ",") != "A,B" {
		t.Fatalf("metadata %+v %v", md, err)
	}
	if err := c.Destroy(ctx, p); err != nil {
		t.Fatal(err)
	}
	if err := c.Destroy(ctx, p); err != nil {
		t.Fatalf("destroy twice: %v", err)
	}
	if f.logins != 1 || f.lastRole != "deployer-dev" || f.lastJWT != "sa-jwt" {
		t.Fatalf("logins %d role %q jwt %q", f.logins, f.lastRole, f.lastJWT)
	}
}

// TestReloginOnForbidden logs in again once when the token was revoked.
func TestReloginOnForbidden(t *testing.T) {
	f := newFake()
	c := newClient(t, f)
	if _, err := c.Metadata(context.Background(), "tenants/dev/a/b"); err != nil {
		t.Fatal(err)
	}
	f.tokens = map[string]bool{}
	if _, err := c.Metadata(context.Background(), "tenants/dev/a/b"); err != nil {
		t.Fatalf("after revoke: %v", err)
	}
	if f.logins != 2 {
		t.Fatalf("logins %d", f.logins)
	}
}

// TestReloginBeforeExpiry logs in again a minute before the token expires.
func TestReloginBeforeExpiry(t *testing.T) {
	f := newFake()
	c := newClient(t, f)
	now := time.Now()
	c.now = func() time.Time { return now }
	_, _ = c.Metadata(context.Background(), "x")
	now = now.Add(13 * time.Minute)
	_, _ = c.Metadata(context.Background(), "x")
	if f.logins != 1 {
		t.Fatalf("logged in again too early: %d", f.logins)
	}
	now = now.Add(90 * time.Second)
	_, _ = c.Metadata(context.Background(), "x")
	if f.logins != 2 {
		t.Fatalf("no new login near expiry: %d", f.logins)
	}
}

// TestDeniedStaysDenied reports a policy refusal after one re-login, without values in the error.
func TestDeniedStaysDenied(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/v1/auth/kubernetes/login" {
			_, _ = w.Write([]byte(`{"auth":{"client_token":"t","lease_duration":900}}`))
			return
		}
		w.WriteHeader(403)
		_, _ = w.Write([]byte(`{"errors":["1 error occurred:\n\t* permission denied\n\n"]}`))
	}))
	defer srv.Close()
	jwt := filepath.Join(t.TempDir(), "token")
	_ = os.WriteFile(jwt, []byte("j"), 0o600)
	c := New(Config{Addr: srv.URL, Role: "deployer-dev", JWTFile: jwt}, srv.Client())
	_, err := c.Write(context.Background(), "tenants/qa/a/b", map[string]string{"K": "very-secret-value"}, false)
	var ve *Error
	if err == nil || !asError(err, &ve) || ve.Code != 403 || strings.Contains(err.Error(), "very-secret-value") {
		t.Fatalf("err %v", err)
	}
}

// TestLoginFailure names the role in the error.
func TestLoginFailure(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(400)
		_, _ = w.Write([]byte(`{"errors":["invalid role name \"deployer-dev\""]}`))
	}))
	defer srv.Close()
	c := New(Config{Addr: srv.URL, Role: "deployer-dev", JWTFile: "/nonexistent"}, srv.Client())
	if _, err := c.Metadata(context.Background(), "x"); err == nil || !strings.Contains(err.Error(), "service account token") {
		t.Fatalf("missing token file: %v", err)
	}
	jwt := filepath.Join(t.TempDir(), "token")
	_ = os.WriteFile(jwt, []byte("j"), 0o600)
	c.cfg.JWTFile = jwt
	if _, err := c.Metadata(context.Background(), "x"); err == nil || !strings.Contains(err.Error(), "login as deployer-dev") {
		t.Fatalf("login error: %v", err)
	}
}

// asError is errors.As for *Error.
func asError(err error, ve **Error) bool {
	e, ok := err.(*Error)
	*ve = e
	return ok
}

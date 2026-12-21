package deployer

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"testing"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	deployerv1 "github.com/moheddine-belhaj/mycloud/backend/gen/mycloud/deployer/v1"
	"github.com/moheddine-belhaj/mycloud/backend/internal/vault"
)

// fakeSecrets is a Vault entry per path, seen through the deployer's write-only policy.
type fakeSecrets struct {
	calls   []string
	values  map[string]map[string]string
	version map[string]int
	names   map[string][]string
	fail    error
}

func newSecrets() *fakeSecrets {
	return &fakeSecrets{values: map[string]map[string]string{}, version: map[string]int{}, names: map[string][]string{}}
}

// Metadata answers the version and stored names, never values.
func (f *fakeSecrets) Metadata(_ context.Context, path string) (*vault.Metadata, error) {
	f.calls = append(f.calls, "metadata "+path)
	if f.fail != nil {
		return nil, f.fail
	}
	if f.version[path] == 0 {
		return nil, nil
	}
	return &vault.Metadata{CurrentVersion: f.version[path], Names: f.names[path]}, nil
}

// Write merges like Vault's POST/PATCH.
func (f *fakeSecrets) Write(_ context.Context, path string, values map[string]string, exists bool) (int, error) {
	f.calls = append(f.calls, "write "+path+map[bool]string{true: " (merge)", false: " (create)"}[exists])
	if f.values[path] == nil {
		f.values[path] = map[string]string{}
	}
	for k, v := range values {
		f.values[path][k] = v
	}
	f.version[path]++
	return f.version[path], nil
}

// SetNames records the stored names.
func (f *fakeSecrets) SetNames(_ context.Context, path string, names []string, _ int) error {
	f.calls = append(f.calls, "names "+path+" "+strings.Join(names, ","))
	f.names[path] = names
	return nil
}

// Destroy removes the entry.
func (f *fakeSecrets) Destroy(_ context.Context, path string) error {
	f.calls = append(f.calls, "destroy "+path)
	delete(f.values, path)
	delete(f.version, path)
	delete(f.names, path)
	return nil
}

const shopSpec = `{"version":1,"name":"shop","services":[{"id":"api","type":"node","repo":"https://github.com/a/b","secrets":["STRIPE_KEY","SESSION_SECRET"]}]}`

const shopPath = "tenants/dev/mohedine/shop"

// applyShop deploys the shop spec in dev with the given secret values.
func applyShop(t *testing.T, k *fakeKube, sec Secrets, values map[string]string) error {
	t.Helper()
	cfg := DefaultConfig
	cfg.Env = "dev"
	_, err := New(cfg, k, sec).Apply(context.Background(), &deployerv1.ApplyRequest{
		App: &deployerv1.AppRef{User: "mohedine", App: "shop"}, SpecJson: []byte(shopSpec), Revision: "1", Secrets: values,
	})
	return err
}

// appValues returns the valuesObject of the app Application the fake API received.
func appValues(t *testing.T, k *fakeKube) map[string]any {
	t.Helper()
	return get(t, k.objects[appsPath+"app-dev-mohedine-shop"], "spec", "source", "helm", "valuesObject").(map[string]any)
}

// TestSecretsFirstDeploy writes every value before the Applications and passes names and version.
func TestSecretsFirstDeploy(t *testing.T) {
	k, sec := &fakeKube{}, newSecrets()
	if err := applyShop(t, k, sec, map[string]string{"STRIPE_KEY": "sk", "SESSION_SECRET": "ss"}); err != nil {
		t.Fatal(err)
	}
	want := []string{"metadata " + shopPath, "write " + shopPath + " (create)", "names " + shopPath + " SESSION_SECRET,STRIPE_KEY"}
	if !slices.Equal(sec.calls, want) {
		t.Fatalf("vault calls %v", sec.calls)
	}
	if len(k.calls) != 2 {
		t.Fatalf("kube calls %v", k.calls)
	}
	v := appValues(t, k)
	if v["secretsVersion"] != float64(1) || len(v["secrets"].([]any)) != 2 {
		t.Fatalf("values %v %v", v["secrets"], v["secretsVersion"])
	}
	for _, obj := range k.objects {
		raw := strings.Join(strings.Fields(fmtJSON(obj)), "")
		if strings.Contains(raw, `"sk"`) || strings.Contains(raw, `"ss"`) {
			t.Fatal("a secret value reached an Application")
		}
	}
}

// TestSecretsMissingValue refuses before anything is written.
func TestSecretsMissingValue(t *testing.T) {
	k, sec := &fakeKube{}, newSecrets()
	err := applyShop(t, k, sec, map[string]string{"STRIPE_KEY": "sk"})
	if !fields(t, err)["secrets.SESSION_SECRET"] {
		t.Fatalf("want a violation for SESSION_SECRET, got %v", err)
	}
	if len(k.calls) != 0 || len(sec.values) != 0 {
		t.Fatalf("wrote something: kube %v vault %v", k.calls, sec.calls)
	}
}

// TestSecretsRedeploy keeps stored values, and merges a changed one into a new version.
func TestSecretsRedeploy(t *testing.T) {
	sec := newSecrets()
	_ = applyShop(t, &fakeKube{}, sec, map[string]string{"STRIPE_KEY": "sk", "SESSION_SECRET": "ss"})

	k := &fakeKube{}
	sec.calls = nil
	if err := applyShop(t, k, sec, nil); err != nil {
		t.Fatal(err)
	}
	if len(sec.calls) != 1 || appValues(t, k)["secretsVersion"] != float64(1) {
		t.Fatalf("redeploy without values: calls %v version %v", sec.calls, appValues(t, k)["secretsVersion"])
	}

	k = &fakeKube{}
	if err := applyShop(t, k, sec, map[string]string{"STRIPE_KEY": "sk2"}); err != nil {
		t.Fatal(err)
	}
	if sec.values[shopPath]["STRIPE_KEY"] != "sk2" || sec.values[shopPath]["SESSION_SECRET"] != "ss" {
		t.Fatalf("merge: %v", sec.values[shopPath])
	}
	if appValues(t, k)["secretsVersion"] != float64(2) || !slices.Contains(sec.calls, "write "+shopPath+" (merge)") {
		t.Fatalf("version %v calls %v", appValues(t, k)["secretsVersion"], sec.calls)
	}
}

// TestSecretsWithoutVault refuses apps with secrets, deploys apps without.
func TestSecretsWithoutVault(t *testing.T) {
	k := &fakeKube{}
	if err := applyShop(t, k, nil, map[string]string{"STRIPE_KEY": "a", "SESSION_SECRET": "b"}); status.Code(err) != codes.FailedPrecondition || len(k.calls) != 0 {
		t.Fatalf("%v, calls %v", err, k.calls)
	}
	sec := newSecrets()
	if _, err := applyDemo(t, "dev", &fakeKube{}); err != nil {
		t.Fatal(err)
	}
	cfg := DefaultConfig
	if _, err := New(cfg, &fakeKube{}, sec).Apply(context.Background(), &deployerv1.ApplyRequest{
		App: &deployerv1.AppRef{User: "mohedine", App: "demo"}, SpecJson: demoSpec(t), Revision: "1",
	}); err != nil || len(sec.calls) != 0 {
		t.Fatalf("an app without secrets touched Vault: %v %v", err, sec.calls)
	}
}

// TestSecretsVaultErrors maps Vault failures and applies nothing.
func TestSecretsVaultErrors(t *testing.T) {
	cases := map[string]struct {
		err  error
		code codes.Code
	}{
		"denied":  {&vault.Error{Code: 403, Errors: []string{"permission denied"}}, codes.PermissionDenied},
		"sealed":  {&vault.Error{Code: 503, Errors: []string{"Vault is sealed"}}, codes.Unavailable},
		"network": {errors.New("dial tcp: i/o timeout"), codes.Unavailable},
		"no kv":   {&vault.Error{Code: 404}, codes.FailedPrecondition},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			k, sec := &fakeKube{}, newSecrets()
			sec.fail = c.err
			err := applyShop(t, k, sec, map[string]string{"STRIPE_KEY": "a", "SESSION_SECRET": "b"})
			if status.Code(err) != c.code || len(k.calls) != 0 {
				t.Fatalf("%v, kube %v", err, k.calls)
			}
		})
	}
}

// TestDeleteDestroysSecrets removes the Vault entry after both Applications.
func TestDeleteDestroysSecrets(t *testing.T) {
	cfg := DefaultConfig
	cfg.Env = "dev"
	k, sec := &fakeKube{}, newSecrets()
	_ = applyShop(t, &fakeKube{}, sec, map[string]string{"STRIPE_KEY": "a", "SESSION_SECRET": "b"})
	if _, err := New(cfg, k, sec).Delete(context.Background(), &deployerv1.DeleteRequest{App: &deployerv1.AppRef{User: "mohedine", App: "shop"}}); err != nil {
		t.Fatal(err)
	}
	if len(k.calls) != 2 || sec.calls[len(sec.calls)-1] != "destroy "+shopPath || len(sec.values) != 0 {
		t.Fatalf("kube %v vault %v", k.calls, sec.calls)
	}
}

// fmtJSON renders an object for a substring check.
func fmtJSON(v any) string {
	raw, _ := json.Marshal(v)
	return string(raw)
}

package deployer

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	deployerv1 "github.com/moheddine-belhaj/mycloud/backend/gen/mycloud/deployer/v1"
	"github.com/moheddine-belhaj/mycloud/backend/internal/kube"
)

// fakeKube records calls and fails the ones named in fail.
type fakeKube struct {
	calls   []string
	objects map[string]map[string]any
	fail    map[string]error
}

// Apply records the object as JSON-decoded, like the API server would see it.
func (f *fakeKube) Apply(_ context.Context, path string, obj any, fieldManager string) error {
	f.calls = append(f.calls, "apply "+path+" "+fieldManager)
	if err := f.fail[path]; err != nil {
		return err
	}
	raw, _ := json.Marshal(obj)
	var m map[string]any
	_ = json.Unmarshal(raw, &m)
	if f.objects == nil {
		f.objects = map[string]map[string]any{}
	}
	f.objects[path] = m
	return nil
}

// Delete records the call.
func (f *fakeKube) Delete(_ context.Context, path string) error {
	f.calls = append(f.calls, "delete "+path)
	return f.fail[path]
}

// get walks a decoded object.
func get(t *testing.T, obj map[string]any, path ...string) any {
	t.Helper()
	var cur any = obj
	for _, p := range path {
		m, ok := cur.(map[string]any)
		if !ok {
			t.Fatalf("%v: no %q", path, p)
		}
		cur = m[p]
	}
	return cur
}

const appsPath = "/apis/argoproj.io/v1alpha1/namespaces/argocd/applications/"

// applyDemo runs a valid Apply of the demo spec in env.
func applyDemo(t *testing.T, env string, k *fakeKube) (*deployerv1.ApplyResponse, error) {
	cfg := DefaultConfig
	cfg.Env = env
	return New(cfg, k).Apply(context.Background(), &deployerv1.ApplyRequest{
		App: &deployerv1.AppRef{User: "mohedine", App: "demo"}, SpecJson: demoSpec(t), Revision: "3",
	})
}

// TestApplyDev checks both Applications, their order and the answer in the dev environment.
func TestApplyDev(t *testing.T) {
	k := &fakeKube{}
	resp, err := applyDemo(t, "dev", k)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"apply " + appsPath + "base-dev-mohedine-demo mycloud-deployer", "apply " + appsPath + "app-dev-mohedine-demo mycloud-deployer"}
	if strings.Join(k.calls, "|") != strings.Join(want, "|") {
		t.Fatalf("calls %v", k.calls)
	}
	if resp.GetNamespace() != "t-dev-mohedine-demo" || resp.GetUrl() != "https://demo-mohedine-dev.mohedine.dev" || resp.GetRevision() != "3" {
		t.Fatalf("response %v", resp)
	}
	base, app := k.objects[appsPath+"base-dev-mohedine-demo"], k.objects[appsPath+"app-dev-mohedine-demo"]
	checks := []struct {
		obj  map[string]any
		path []string
		want any
	}{
		{base, []string{"spec", "project"}, "tenant-system"},
		{app, []string{"spec", "project"}, "tenants"},
		{base, []string{"spec", "source", "path"}, "deploy/charts/tenant-base"},
		{app, []string{"spec", "source", "path"}, "deploy/charts/tenant-app"},
		{base, []string{"spec", "source", "helm", "releaseName"}, "base"},
		{app, []string{"spec", "source", "helm", "releaseName"}, "app"},
		{app, []string{"spec", "source", "repoURL"}, DefaultConfig.RepoURL},
		{app, []string{"spec", "source", "targetRevision"}, "main"},
		{base, []string{"spec", "destination", "namespace"}, "t-dev-mohedine-demo"},
		{app, []string{"spec", "destination", "server"}, "https://kubernetes.default.svc"},
		{base, []string{"spec", "source", "helm", "valuesObject", "environment"}, "dev"},
		{app, []string{"spec", "source", "helm", "valuesObject", "environment"}, "dev"},
		{app, []string{"spec", "source", "helm", "valuesObject", "revision"}, "3"},
		{app, []string{"spec", "syncPolicy", "retry", "limit"}, float64(10)},
		{base, []string{"spec", "syncPolicy", "automated", "prune"}, true},
		{base, []string{"metadata", "labels", ManagedByLabel}, ManagedBy},
		{app, []string{"metadata", "labels", "mycloud.dev/tenant-env"}, "dev"},
		{app, []string{"metadata", "namespace"}, "argocd"},
	}
	for _, c := range checks {
		if got := get(t, c.obj, c.path...); got != c.want {
			t.Errorf("%s: %v, want %v", strings.Join(c.path, "."), got, c.want)
		}
	}
	if f := get(t, app, "metadata", "finalizers").([]any); len(f) != 1 || f[0] != "resources-finalizer.argocd.argoproj.io" {
		t.Errorf("finalizers %v", f)
	}
	if _, ok := get(t, app, "spec").(map[string]any)["sources"]; ok {
		t.Error("sources must stay unset: the admission policy refuses multi-source Applications")
	}
}

// TestApplyProdNaming checks the names without an environment, the same as the hand-made demo.
func TestApplyProdNaming(t *testing.T) {
	k := &fakeKube{}
	resp, err := applyDemo(t, "", k)
	if err != nil || resp.GetNamespace() != "t-mohedine-demo" || resp.GetUrl() != "https://demo-mohedine.mohedine.dev" {
		t.Fatalf("%v %v", resp, err)
	}
	if _, ok := k.objects[appsPath+"app-mohedine-demo"]; !ok {
		t.Fatalf("calls %v", k.calls)
	}
}

// TestApplyPrivateAppHasNoURL checks a non-public app gets no address.
func TestApplyPrivateAppHasNoURL(t *testing.T) {
	spec := `{"version":1,"name":"worker","services":[{"id":"w","type":"node","repo":"https://github.com/a/b","public":false}]}`
	resp, err := New(DefaultConfig, &fakeKube{}).Apply(context.Background(), &deployerv1.ApplyRequest{
		App: &deployerv1.AppRef{User: "mohedine", App: "worker"}, SpecJson: []byte(spec), Revision: "1",
	})
	if err != nil || resp.GetUrl() != "" {
		t.Fatalf("%v %v", resp, err)
	}
}

// TestApplySecretsWaitForPR4b refuses secrets before touching the cluster.
func TestApplySecretsWaitForPR4b(t *testing.T) {
	k := &fakeKube{}
	spec := `{"version":1,"name":"shop","services":[{"id":"api","type":"node","repo":"https://github.com/a/b","secrets":["STRIPE_KEY"]}]}`
	_, err := New(DefaultConfig, k).Apply(context.Background(), &deployerv1.ApplyRequest{
		App: &deployerv1.AppRef{User: "mohedine", App: "shop"}, SpecJson: []byte(spec), Revision: "1",
	})
	if status.Code(err) != codes.Unimplemented || len(k.calls) != 0 {
		t.Fatalf("%v, calls %v", err, k.calls)
	}
}

// TestApplyErrors checks the gRPC codes and that app is not applied when base failed.
func TestApplyErrors(t *testing.T) {
	cases := map[string]struct {
		err  error
		code codes.Code
	}{
		"forbidden": {&kube.StatusError{Code: 403, Reason: "Forbidden", Message: "denied by deployer-applications"}, codes.PermissionDenied},
		"conflict":  {&kube.StatusError{Code: 409, Reason: "Conflict"}, codes.Aborted},
		"no CRD":    {&kube.StatusError{Code: 404, Reason: "NotFound"}, codes.FailedPrecondition},
		"overload":  {&kube.StatusError{Code: 503}, codes.Unavailable},
		"invalid":   {&kube.StatusError{Code: 422, Reason: "Invalid"}, codes.Internal},
		"network":   {errors.New("dial tcp: connection refused"), codes.Unavailable},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			k := &fakeKube{fail: map[string]error{appsPath + "base-dev-mohedine-demo": c.err}}
			_, err := applyDemo(t, "dev", k)
			if status.Code(err) != c.code || len(k.calls) != 1 {
				t.Fatalf("%v, calls %v", err, k.calls)
			}
		})
	}
	_, err := New(DefaultConfig, nil).Apply(context.Background(), &deployerv1.ApplyRequest{
		App: &deployerv1.AppRef{User: "mohedine", App: "demo"}, SpecJson: demoSpec(t), Revision: "1",
	})
	if status.Code(err) != codes.FailedPrecondition {
		t.Fatalf("no Kubernetes access: %v", err)
	}
}

// TestDelete checks app goes before base, and a failure stops before base.
func TestDelete(t *testing.T) {
	cfg := DefaultConfig
	cfg.Env = "dev"
	k := &fakeKube{}
	ref := &deployerv1.AppRef{User: "mohedine", App: "demo"}
	if _, err := New(cfg, k).Delete(context.Background(), &deployerv1.DeleteRequest{App: ref}); err != nil {
		t.Fatal(err)
	}
	want := "delete " + appsPath + "app-dev-mohedine-demo|delete " + appsPath + "base-dev-mohedine-demo"
	if strings.Join(k.calls, "|") != want {
		t.Fatalf("calls %v", k.calls)
	}
	k = &fakeKube{fail: map[string]error{appsPath + "app-dev-mohedine-demo": &kube.StatusError{Code: 403}}}
	if _, err := New(cfg, k).Delete(context.Background(), &deployerv1.DeleteRequest{App: ref}); status.Code(err) != codes.PermissionDenied || len(k.calls) != 1 {
		t.Fatalf("%v, calls %v", err, k.calls)
	}
}

package deployer

import (
	"encoding/json"

	"github.com/moheddine-belhaj/mycloud/backend/internal/deployspec"
)

// FieldManager is the deployer's name in server-side apply: it owns the Applications it writes.
const FieldManager = "mycloud-deployer"

// Labels on every Application the deployer writes; the admission policy deployer-applications
// only lets it touch Applications that carry ManagedByLabel (deploy/platform/deployer-access).
const (
	ManagedByLabel = "mycloud.dev/managed-by"
	ManagedBy      = "deployer"
)

// Config says where the deployer's tenants live. Env is "" in prod, dev or qa.
type Config struct {
	Env           string
	ArgoNamespace string
	RepoURL       string
	ChartRevision string
}

// DefaultConfig is prod with the charts from main; cmd/deployer overrides it from the environment.
var DefaultConfig = Config{
	ArgoNamespace: "argocd",
	RepoURL:       "https://github.com/moheddine-belhaj/myCloud.git",
	ChartRevision: "main",
}

// appNames returns the two Application names: base-[<env>-]<user>-<app> and app-[<env>-]<user>-<app>.
func appNames(user, app, env string) (string, string) {
	suffix := user + "-" + app
	if env != "" {
		suffix = env + "-" + suffix
	}
	return "base-" + suffix, "app-" + suffix
}

// applicationPath is the API path of an Application in the Argo CD namespace.
func (c Config) applicationPath(name string) string {
	return "/apis/argoproj.io/v1alpha1/namespaces/" + c.ArgoNamespace + "/applications/" + name
}

// applications builds the two Argo CD Applications of a release, the same as the hand-written
// demo tenant in deploy/argocd/tenants.yaml: tenant-base in project tenant-system first, then
// tenant-app in project tenants, which retries until base has created the namespace.
func (c Config) applications(rel *deployspec.Release) (map[string]any, map[string]any) {
	user, app := rel.Base.User, rel.Base.App
	ns := deployspec.Namespace(user, app, c.Env)
	baseName, appName := appNames(user, app, c.Env)
	labels := map[string]any{
		ManagedByLabel:            ManagedBy,
		"mycloud.dev/tenant-user": user,
		"mycloud.dev/tenant-app":  app,
		"mycloud.dev/tenant-env":  deployspec.EnvLabel(c.Env),
	}
	meta := func(name string) map[string]any {
		return map[string]any{
			"name":        name,
			"namespace":   c.ArgoNamespace,
			"labels":      labels,
			"annotations": map[string]any{"mycloud.dev/revision": rel.App.Revision},
			"finalizers":  []any{"resources-finalizer.argocd.argoproj.io"},
		}
	}
	source := func(chart, release string, values any) map[string]any {
		return map[string]any{
			"repoURL":        c.RepoURL,
			"targetRevision": c.ChartRevision,
			"path":           "deploy/charts/" + chart,
			"helm":           map[string]any{"releaseName": release, "valuesObject": toMap(values)},
		}
	}
	destination := map[string]any{"server": "https://kubernetes.default.svc", "namespace": ns}
	automated := map[string]any{"prune": true, "selfHeal": true}
	base := map[string]any{
		"apiVersion": "argoproj.io/v1alpha1",
		"kind":       "Application",
		"metadata":   meta(baseName),
		"spec": map[string]any{
			"project":     "tenant-system",
			"source":      source("tenant-base", "base", rel.Base),
			"destination": destination,
			"syncPolicy":  map[string]any{"automated": automated},
		},
	}
	workload := map[string]any{
		"apiVersion": "argoproj.io/v1alpha1",
		"kind":       "Application",
		"metadata":   meta(appName),
		"spec": map[string]any{
			"project":     "tenants",
			"source":      source("tenant-app", "app", rel.App),
			"destination": destination,
			"syncPolicy": map[string]any{
				"automated": automated,
				"retry": map[string]any{
					"limit":   10,
					"backoff": map[string]any{"duration": "15s", "factor": 2, "maxDuration": "5m"},
				},
			},
		},
	}
	return base, workload
}

// toMap turns chart values into the generic map an Application's valuesObject holds.
func toMap(v any) map[string]any {
	raw, _ := json.Marshal(v)
	out := map[string]any{}
	_ = json.Unmarshal(raw, &out)
	return out
}

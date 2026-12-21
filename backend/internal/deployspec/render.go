package deployspec

import (
	"slices"
)

// Domain is the parent domain of every tenant host: <app>-<user>.<Domain>.
const Domain = "mohedine.dev"

// Environments a deployer can own tenants for: "" is prod (t-<user>-<app>); dev prefixes the
// namespace and suffixes the host, so the two deployers never touch the same tenant.
var Environments = []string{"", "dev"}

// CheckEnvironment refuses anything but "" or dev (qa was removed in M7 PR 7a).
func CheckEnvironment(env string) error {
	if !slices.Contains(Environments, env) {
		return Errors{{Path: "environment", Message: `must be "" or "dev"`}}
	}
	return nil
}

// Namespace is the tenant namespace, the same as the charts' helpers: t-[<env>-]<user>-<app>.
func Namespace(user, app, env string) string {
	if env == "" {
		return "t-" + user + "-" + app
	}
	return "t-" + env + "-" + user + "-" + app
}

// Host is the tenant's public host: <app>-<user>[-<env>].mohedine.dev, one level deep.
func Host(user, app, env string) string {
	if env == "" {
		return app + "-" + user + "." + Domain
	}
	return app + "-" + user + "-" + env + "." + Domain
}

// EnvLabel is the environment as it appears in labels and Vault paths: "prod" for "".
func EnvLabel(env string) string {
	if env == "" {
		return "prod"
	}
	return env
}

// SecretPath is where a tenant's secret values live in Vault's KV engine, the same as the
// tenant-app chart's helper: tenants/<dev|prod>/<user>/<app>. One entry, one field per secret.
func SecretPath(user, app, env string) string {
	return "tenants/" + EnvLabel(env) + "/" + user + "/" + app
}

// Release is what one spec becomes: the values of both tenant charts for one user's app.
// The deployer puts them inline into the Applications base-[<env>-]<user>-<app> and app-[<env>-]<user>-<app>.
type Release struct {
	Base BaseValues `json:"base"`
	App  AppValues  `json:"app"`
}

// BaseValues are the tenant-base chart values: only the names; every guardrail is a platform default.
type BaseValues struct {
	User        string `json:"user"`
	App         string `json:"app"`
	Environment string `json:"environment"`
}

// AppValues are the tenant-app chart values, field for field as in its values.yaml.
type AppValues struct {
	User        string            `json:"user"`
	App         string            `json:"app"`
	Environment string            `json:"environment"`
	Runtime     string            `json:"runtime"`
	Source      SourceValues      `json:"source"`
	Build       ScriptValues      `json:"build"`
	Start       ScriptValues      `json:"start"`
	Port        int               `json:"port"`
	Env         map[string]string `json:"env"`
	Database    DatabaseValues    `json:"database"`
	Revision    string            `json:"revision"`
	// Secrets are names only: the values go to Vault through the deployer, never into values.
	Secrets []string `json:"secrets"`
	// SecretsVersion is the Vault entry's version, set by the deployer: a new one re-syncs the
	// ExternalSecret and restarts the pod with the new values.
	SecretsVersion int    `json:"secretsVersion"`
	Public         bool   `json:"public"`
	Domain         string `json:"domain"`
}

// SourceValues is where the app's code comes from.
type SourceValues struct {
	Repo string `json:"repo"`
	Ref  string `json:"ref"`
	Path string `json:"path"`
}

// ScriptValues names one npm script.
type ScriptValues struct {
	Script string `json:"script"`
}

// DatabaseValues is the Postgres block and its wire.
type DatabaseValues struct {
	Enabled bool   `json:"enabled"`
	Version string `json:"version"`
	Wire    bool   `json:"wire"`
}

// Render validates the spec, the owner, the environment and the revision, then maps them onto the
// chart values. The user comes from the session (ForwardAuth), never from the spec itself; env is
// the deployer's own environment ("" in prod).
func Render(s *Spec, user, env, revision string) (*Release, error) {
	c := &checker{}
	checkName(c, "user", user, reservedUsers)
	if err := CheckEnvironment(env); err != nil {
		c.errs = append(c.errs, err.(Errors)...)
	}
	if !revisionRe.MatchString(revision) {
		c.add("revision", "must be 1-40 letters, digits, '.', '_' or '-'")
	}
	if err := s.Validate(); err != nil {
		c.errs = append(c.errs, err.(Errors)...)
	}
	if err := c.result(); err != nil {
		return nil, err
	}
	node := s.Node()
	vars := map[string]string{}
	for k, v := range node.Env {
		vars[k] = v
	}
	db := DatabaseValues{Version: DefaultPostgresVersion}
	if pg := s.Postgres(); pg != nil {
		db = DatabaseValues{Enabled: true, Version: pg.Version, Wire: len(s.Wires) == 1}
	}
	return &Release{
		Base: BaseValues{User: user, App: s.Name, Environment: env},
		App: AppValues{
			User:        user,
			App:         s.Name,
			Environment: env,
			Runtime:     node.Runtime,
			Source:      SourceValues{Repo: node.Repo, Ref: node.Ref, Path: node.Path},
			Build:       ScriptValues{Script: node.Build},
			Start:       ScriptValues{Script: node.Start},
			Port:        node.Port,
			Env:         vars,
			Database:    db,
			Revision:    revision,
			Public:      *node.Public,
			Domain:      Domain,
			Secrets:     append([]string{}, node.Secrets...),
		},
	}, nil
}

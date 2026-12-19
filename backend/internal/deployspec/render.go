package deployspec

import (
	"slices"
)

// Domain is the parent domain of every tenant host: <app>-<user>.<Domain>.
const Domain = "mohedine.dev"

// Release is what one spec becomes: the values of both tenant charts for one user's app.
// The deployer (M7 PR 4) puts them inline into the Applications base-<user>-<app> and app-<user>-<app>.
type Release struct {
	Base    BaseValues `json:"base"`
	App     AppValues  `json:"app"`
	Secrets []string   `json:"secrets,omitempty"`
}

// BaseValues are the tenant-base chart values: only the names; every guardrail is a platform default.
type BaseValues struct {
	User string `json:"user"`
	App  string `json:"app"`
}

// AppValues are the tenant-app chart values, field for field as in its values.yaml.
type AppValues struct {
	User     string            `json:"user"`
	App      string            `json:"app"`
	Runtime  string            `json:"runtime"`
	Source   SourceValues      `json:"source"`
	Build    ScriptValues      `json:"build"`
	Start    ScriptValues      `json:"start"`
	Port     int               `json:"port"`
	Env      map[string]string `json:"env"`
	Database DatabaseValues    `json:"database"`
	Revision string            `json:"revision"`
	Public   bool              `json:"public"`
	Domain   string            `json:"domain"`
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

// Render validates the spec, the owner and the revision, then maps them onto the chart values.
// The user comes from the session (ForwardAuth), never from the spec itself.
func Render(s *Spec, user, revision string) (*Release, error) {
	c := &checker{}
	checkName(c, "user", user, reservedUsers)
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
	env := map[string]string{}
	for k, v := range node.Env {
		env[k] = v
	}
	db := DatabaseValues{Version: DefaultPostgresVersion}
	if pg := s.Postgres(); pg != nil {
		db = DatabaseValues{Enabled: true, Version: pg.Version, Wire: len(s.Wires) == 1}
	}
	return &Release{
		Base: BaseValues{User: user, App: s.Name},
		App: AppValues{
			User:     user,
			App:      s.Name,
			Runtime:  node.Runtime,
			Source:   SourceValues{Repo: node.Repo, Ref: node.Ref, Path: node.Path},
			Build:    ScriptValues{Script: node.Build},
			Start:    ScriptValues{Script: node.Start},
			Port:     node.Port,
			Env:      env,
			Database: db,
			Revision: revision,
			Public:   *node.Public,
			Domain:   Domain,
		},
		Secrets: slices.Clone(node.Secrets),
	}, nil
}

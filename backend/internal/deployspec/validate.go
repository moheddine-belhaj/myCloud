package deployspec

import (
	"fmt"
	"regexp"
	"slices"
	"sort"
	"strings"
)

// Patterns and lists shared with the charts' values.schema.json files. consistency_test.go
// fails when they drift apart, so the API never accepts what Argo CD would refuse.
const (
	namePattern     = `^[a-z][a-z0-9]{2,19}$`
	repoPattern     = `^https://(github\.com|gitlab\.com|codeberg\.org)/[A-Za-z0-9._-]{1,100}/[A-Za-z0-9._-]{1,100}$`
	refPattern      = `^[A-Za-z0-9][A-Za-z0-9._/-]{0,99}$`
	pathPattern     = `^([A-Za-z0-9_-][A-Za-z0-9._-]*/)*([A-Za-z0-9_-][A-Za-z0-9._-]*)?$`
	scriptPattern   = `^[a-z0-9][a-z0-9:_-]{0,39}$`
	envNamePattern  = `^[A-Z_][A-Z0-9_]{0,63}$`
	envPrefixBlock  = `^(NPM_CONFIG_|KUBERNETES_)`
	revisionPattern = `^[A-Za-z0-9._-]{1,40}$`
	idPattern       = `^[a-z]([a-z0-9-]{0,18}[a-z0-9])?$`
)

// Limits of one spec.
const (
	maxPathLen    = 200
	minPort       = 1024
	maxPort       = 65535
	maxEnv        = 30
	maxEnvValue   = 1024
	maxSecrets    = 20
	maxServices   = 2
	maxWires      = 1
	pathTraversal = ".."
)

var (
	reservedUsers = []string{"admin", "root", "system", "mycloud", "platform", "tenant", "dev", "qa", "prod", "test"}
	reservedApps  = []string{"www", "cloud", "mycloud", "api", "auth", "admin", "grafana", "argocd", "vault", "mail", "status"}
	reservedEnv   = []string{"PORT", "NODE_ENV", "HOME", "PATH", "NODE_OPTIONS", "DATABASE_URL"}
	runtimes      = []string{"22", "24"}
	pgVersions    = []string{"17", "18"}

	nameRe     = regexp.MustCompile(namePattern)
	repoRe     = regexp.MustCompile(repoPattern)
	refRe      = regexp.MustCompile(refPattern)
	pathRe     = regexp.MustCompile(pathPattern)
	scriptRe   = regexp.MustCompile(scriptPattern)
	envNameRe  = regexp.MustCompile(envNamePattern)
	envBlockRe = regexp.MustCompile(envPrefixBlock)
	revisionRe = regexp.MustCompile(revisionPattern)
	idRe       = regexp.MustCompile(idPattern)
)

// FieldError is one rule violation. Path points into the spec, e.g. "services[0].port".
type FieldError struct {
	Path    string `json:"path"`
	Message string `json:"message"`
}

// Errors lists every rule violation of a spec, in a stable order.
type Errors []FieldError

// Error joins all violations on one line.
func (e Errors) Error() string {
	parts := make([]string, len(e))
	for i, fe := range e {
		if fe.Path == "" {
			parts[i] = fe.Message
		} else {
			parts[i] = fe.Path + ": " + fe.Message
		}
	}
	return strings.Join(parts, "; ")
}

// checker collects violations while the rules run.
type checker struct {
	errs Errors
}

// add records one violation.
func (c *checker) add(path, format string, args ...any) {
	c.errs = append(c.errs, FieldError{Path: path, Message: fmt.Sprintf(format, args...)})
}

// result returns the violations, or nil when there are none.
func (c *checker) result() error {
	if len(c.errs) == 0 {
		return nil
	}
	return c.errs
}

// Validate checks a spec (with defaults applied) against every v1 rule listed in README.md.
func (s *Spec) Validate() error {
	c := &checker{}
	if s.Version != Version {
		c.add("version", "must be %d", Version)
	}
	checkName(c, "name", s.Name, reservedApps)
	ids := checkServices(c, s.Services)
	checkWires(c, s.Wires, ids)
	return c.result()
}

// CheckUser checks a username alone: auth uses it at registration, so every account name
// is a valid tenant owner (t-<user>-<app>, <app>-<user>.mohedine.dev).
func CheckUser(user string) error {
	c := &checker{}
	checkName(c, "user", user, reservedUsers)
	return c.result()
}

// CheckOwner checks an owner and app name without a spec, e.g. for a delete or a status watch.
func CheckOwner(user, app string) error {
	c := &checker{}
	checkName(c, "user", user, reservedUsers)
	checkName(c, "app", app, reservedApps)
	return c.result()
}

// checkName applies the user/app name rule shared with tenant-base.
func checkName(c *checker, path, name string, reserved []string) {
	switch {
	case !nameRe.MatchString(name):
		c.add(path, "must be 3-20 lowercase letters or digits, starting with a letter")
	case slices.Contains(reserved, name):
		c.add(path, "%q is reserved", name)
	}
}

// checkServices checks the blocks and returns their types by id, for the wire rules.
func checkServices(c *checker, services []Service) map[string]string {
	ids := map[string]string{}
	if len(services) == 0 || len(services) > maxServices {
		c.add("services", "must hold 1 to %d services", maxServices)
	}
	counts := map[string]int{}
	for i, svc := range services {
		p := fmt.Sprintf("services[%d]", i)
		switch {
		case !idRe.MatchString(svc.ID):
			c.add(p+".id", "must be 1-20 lowercase letters, digits or dashes, starting with a letter")
		case ids[svc.ID] != "":
			c.add(p+".id", "%q is used twice", svc.ID)
		default:
			ids[svc.ID] = svc.Type
		}
		counts[svc.Type]++
		switch svc.Type {
		case TypeNode:
			checkNode(c, p, svc)
		case TypePostgres:
			checkPostgres(c, p, svc)
		default:
			c.add(p+".type", "must be %q or %q", TypeNode, TypePostgres)
		}
	}
	if counts[TypeNode] != 1 {
		c.add("services", "must hold exactly one %q service", TypeNode)
	}
	if counts[TypePostgres] > 1 {
		c.add("services", "may hold at most one %q service", TypePostgres)
	}
	return ids
}

// checkNode checks a Node.js block: source, scripts, port, env and secret names.
func checkNode(c *checker, p string, svc Service) {
	if !slices.Contains(runtimes, svc.Runtime) {
		c.add(p+".runtime", "must be one of %s", strings.Join(runtimes, ", "))
	}
	if !repoRe.MatchString(svc.Repo) {
		c.add(p+".repo", "must be a public https URL on github.com, gitlab.com or codeberg.org: https://<host>/<owner>/<repo>")
	}
	if !refRe.MatchString(svc.Ref) || strings.Contains(svc.Ref, pathTraversal) {
		c.add(p+".ref", "must be a branch or tag name")
	}
	if len(svc.Path) > maxPathLen || !pathRe.MatchString(svc.Path) || strings.Contains(svc.Path, pathTraversal) {
		c.add(p+".path", "must be a relative folder inside the repo, without ..")
	}
	if svc.Build != "" && !scriptRe.MatchString(svc.Build) {
		c.add(p+".build", "must be the name of an npm script, e.g. \"build\"")
	}
	if !scriptRe.MatchString(svc.Start) {
		c.add(p+".start", "must be the name of an npm script, e.g. \"start\"")
	}
	if svc.Port < minPort || svc.Port > maxPort {
		c.add(p+".port", "must be between %d and %d", minPort, maxPort)
	}
	checkEnv(c, p, svc.Env, svc.Secrets)
	if svc.Public == nil {
		c.add(p+".public", "must be true or false")
	}
	if svc.Version != "" {
		c.add(p+".version", "applies to %q services only", TypePostgres)
	}
}

// checkEnv checks plain variables and secret names: same naming rules, no name in both.
func checkEnv(c *checker, p string, env map[string]string, secrets []string) {
	if len(env) > maxEnv {
		c.add(p+".env", "may hold at most %d variables", maxEnv)
	}
	for _, name := range sortedKeys(env) {
		if msg := envNameProblem(name); msg != "" {
			c.add(p+".env."+name, "%s", msg)
		}
		if len(env[name]) > maxEnvValue {
			c.add(p+".env."+name, "value is longer than %d bytes", maxEnvValue)
		}
	}
	if len(secrets) > maxSecrets {
		c.add(p+".secrets", "may hold at most %d names", maxSecrets)
	}
	seen := map[string]bool{}
	for i, name := range secrets {
		sp := fmt.Sprintf("%s.secrets[%d]", p, i)
		if msg := envNameProblem(name); msg != "" {
			c.add(sp, "%s", msg)
		}
		if seen[name] {
			c.add(sp, "%q is listed twice", name)
		}
		if _, ok := env[name]; ok {
			c.add(sp, "%q is also a plain env variable", name)
		}
		seen[name] = true
	}
}

// envNameProblem says why a variable name is refused, or returns "" when it is fine.
func envNameProblem(name string) string {
	switch {
	case !envNameRe.MatchString(name):
		return "variable names are uppercase letters, digits and _, not starting with a digit"
	case slices.Contains(reservedEnv, name):
		return "set by the platform, can't be overridden"
	case envBlockRe.MatchString(name):
		return "NPM_CONFIG_* and KUBERNETES_* are set by the platform"
	}
	return ""
}

// checkPostgres checks a Postgres block; only version applies to it.
func checkPostgres(c *checker, p string, svc Service) {
	if !slices.Contains(pgVersions, svc.Version) {
		c.add(p+".version", "must be one of %s", strings.Join(pgVersions, ", "))
	}
	nodeOnly := svc.Runtime != "" || svc.Repo != "" || svc.Ref != "" || svc.Path != "" || svc.Build != "" ||
		svc.Start != "" || svc.Port != 0 || len(svc.Env) > 0 || len(svc.Secrets) > 0 || svc.Public != nil
	if nodeOnly {
		c.add(p, "only id, type and version apply to %q services", TypePostgres)
	}
}

// checkWires allows at most one wire, from the node block to the postgres block.
func checkWires(c *checker, wires []Wire, ids map[string]string) {
	if len(wires) > maxWires {
		c.add("wires", "may hold at most %d wire", maxWires)
	}
	for i, w := range wires {
		p := fmt.Sprintf("wires[%d]", i)
		from, fromOK := ids[w.From]
		to, toOK := ids[w.To]
		switch {
		case !fromOK:
			c.add(p+".from", "unknown service %q", w.From)
		case !toOK:
			c.add(p+".to", "unknown service %q", w.To)
		case from != TypeNode || to != TypePostgres:
			c.add(p, "a wire goes from a %q service to a %q service", TypeNode, TypePostgres)
		}
	}
}

// sortedKeys returns map keys in order, so errors come out the same way every time.
func sortedKeys(m map[string]string) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

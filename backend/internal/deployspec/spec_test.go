package deployspec

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// readExample loads one file from testdata.
func readExample(t *testing.T, path string) []byte {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", path))
	if err != nil {
		t.Fatal(err)
	}
	return data
}

// mustParse parses a valid example or fails the test.
func mustParse(t *testing.T, name string) *Spec {
	t.Helper()
	s, err := Parse(readExample(t, "valid/"+name))
	if err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	return s
}

// TestValidExamples parses every file in testdata/valid.
func TestValidExamples(t *testing.T) {
	files, _ := filepath.Glob("testdata/valid/*.json")
	if len(files) == 0 {
		t.Fatal("no valid examples")
	}
	for _, f := range files {
		t.Run(filepath.Base(f), func(t *testing.T) {
			s := mustParse(t, filepath.Base(f))
			if s.Node() == nil || s.Node().Public == nil {
				t.Fatal("node service or its defaults missing")
			}
		})
	}
}

// TestInvalidExamples checks every file in testdata/invalid is refused at the expected path.
func TestInvalidExamples(t *testing.T) {
	want := map[string]string{
		"bad-version.json":        "version",
		"reserved-name.json":      "name",
		"short-name.json":         "name",
		"no-node.json":            "services",
		"two-nodes.json":          "services",
		"unknown-type.json":       "services[1].type",
		"duplicate-id.json":       "services[1].id",
		"unknown-field.json":      "",
		"repo-http.json":          "services[0].repo",
		"repo-other-host.json":    "services[0].repo",
		"ref-option.json":         "services[0].ref",
		"path-traversal.json":     "services[0].path",
		"build-injection.json":    "services[0].build",
		"runtime-20.json":         "services[0].runtime",
		"port-80.json":            "services[0].port",
		"env-database-url.json":   "services[0].env.DATABASE_URL",
		"env-npm-config.json":     "services[0].env.NPM_CONFIG_REGISTRY",
		"env-lowercase.json":      "services[0].env.api_url",
		"secret-also-env.json":    "services[0].secrets[0]",
		"postgres-16.json":        "services[1].version",
		"postgres-with-repo.json": "services[1]",
		"wire-backwards.json":     "wires[0]",
		"wire-unknown.json":       "wires[0].to",
		"trailing-data.json":      "",
	}
	files, _ := filepath.Glob("testdata/invalid/*.json")
	if len(files) != len(want) {
		t.Fatalf("%d invalid examples on disk, %d in the table: keep them in sync", len(files), len(want))
	}
	for _, f := range files {
		name := filepath.Base(f)
		t.Run(name, func(t *testing.T) {
			path, ok := want[name]
			if !ok {
				t.Fatal("not in the table")
			}
			_, err := Parse(readExample(t, "invalid/"+name))
			var errs Errors
			if !errors.As(err, &errs) {
				t.Fatalf("want Errors, got %v", err)
			}
			for _, fe := range errs {
				if fe.Path == path {
					return
				}
			}
			t.Fatalf("no error at %q: %v", path, err)
		})
	}
}

// TestDefaults checks what Parse fills in for a minimal spec.
func TestDefaults(t *testing.T) {
	n := mustParse(t, "minimal.json").Node()
	if n.Runtime != "24" || n.Ref != "main" || n.Start != "start" || n.Port != 3000 || !*n.Public {
		t.Fatalf("defaults not applied: %+v", n)
	}
	pg := mustParse(t, "unwired-db.json").Postgres()
	if pg.Version != "18" {
		t.Fatalf("postgres default version: %q", pg.Version)
	}
	if *mustParse(t, "unwired-db.json").Node().Public {
		t.Fatal("public: false was overwritten")
	}
}

// TestAllErrorsReported checks one call lists every problem, not only the first.
func TestAllErrorsReported(t *testing.T) {
	_, err := Parse([]byte(`{"version":1,"name":"Bad","services":[{"id":"web","type":"node","repo":"x","port":22}]}`))
	var errs Errors
	if !errors.As(err, &errs) || len(errs) != 3 {
		t.Fatalf("want 3 errors (name, repo, port), got %v", err)
	}
	if !strings.Contains(err.Error(), "services[0].port: must be between 1024 and 65535") {
		t.Fatalf("message: %s", err)
	}
}

// TestTooLarge refuses a spec above MaxSize before decoding it.
func TestTooLarge(t *testing.T) {
	big := make([]byte, MaxSize+1)
	if _, err := Parse(big); err == nil || !strings.Contains(err.Error(), "larger than") {
		t.Fatalf("got %v", err)
	}
}

// TestSchemaIsCopied checks callers can't change the embedded schema.
func TestSchemaIsCopied(t *testing.T) {
	a := Schema()
	a[0] = 'x'
	if Schema()[0] == 'x' {
		t.Fatal("Schema returned the shared slice")
	}
}

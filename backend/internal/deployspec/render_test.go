package deployspec

import (
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"testing"
)

// TestRenderDemo checks the demo spec gives the values of the hand-written demo tenant (M6).
func TestRenderDemo(t *testing.T) {
	r, err := Render(mustParse(t, "demo.json"), "mohedine", "", "2")
	if err != nil {
		t.Fatal(err)
	}
	want := AppValues{
		User:     "mohedine",
		App:      "demo",
		Runtime:  "24",
		Source:   SourceValues{Repo: "https://github.com/moheddine-belhaj/myCloud.git", Ref: "main", Path: "examples/demo-node-app"},
		Build:    ScriptValues{Script: ""},
		Start:    ScriptValues{Script: "start"},
		Port:     3000,
		Env:      map[string]string{"GREETING": "Hello from MyCloud"},
		Database: DatabaseValues{Enabled: true, Version: "18", Wire: true},
		Revision: "2",
		Secrets:  []string{},
		Public:   true,
		Domain:   "mohedine.dev",
	}
	if !reflect.DeepEqual(r.App, want) {
		t.Fatalf("app values:\n got %+v\nwant %+v", r.App, want)
	}
	if r.Base != (BaseValues{User: "mohedine", App: "demo"}) {
		t.Fatalf("base values: %+v", r.Base)
	}
}

// TestRenderWithoutDatabase checks the database block is off and env renders as {} (never null).
func TestRenderWithoutDatabase(t *testing.T) {
	r, err := Render(mustParse(t, "minimal.json"), "mohedine", "", "1")
	if err != nil {
		t.Fatal(err)
	}
	if r.App.Database != (DatabaseValues{Enabled: false, Version: "18", Wire: false}) {
		t.Fatalf("database: %+v", r.App.Database)
	}
	out, _ := json.Marshal(r.App)
	if !strings.Contains(string(out), `"env":{}`) {
		t.Fatalf("env must render as an empty object: %s", out)
	}
}

// TestRenderUnwired checks a database without a wire gets no wire.
func TestRenderUnwired(t *testing.T) {
	r, err := Render(mustParse(t, "unwired-db.json"), "mohedine", "", "1")
	if err != nil {
		t.Fatal(err)
	}
	if !r.App.Database.Enabled || r.App.Database.Wire || r.App.Public {
		t.Fatalf("got %+v public=%v", r.App.Database, r.App.Public)
	}
}

// TestRenderSecretsAreNamesOnly checks secret names pass through and never land in env.
func TestRenderSecretsAreNamesOnly(t *testing.T) {
	r, err := Render(mustParse(t, "shop.json"), "mohedine", "", "1")
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(r.App.Secrets, []string{"STRIPE_KEY", "SESSION_SECRET"}) || r.App.SecretsVersion != 0 {
		t.Fatalf("secrets: %v", r.App.Secrets)
	}
	if _, ok := r.App.Env["STRIPE_KEY"]; ok {
		t.Fatal("a secret name ended up in env")
	}
}

// TestRenderRefusesOwnerAndRevision checks the inputs that don't come from the spec.
func TestRenderRefusesOwnerAndRevision(t *testing.T) {
	s := mustParse(t, "minimal.json")
	cases := map[string][2]string{
		"reserved user":  {"admin", "1"},
		"env prefix":     {"dev", "1"},
		"uppercase user": {"Mo", "1"},
		"bad revision":   {"mohedine", "1 2"},
		"empty revision": {"mohedine", ""},
	}
	for name, in := range cases {
		t.Run(name, func(t *testing.T) {
			_, err := Render(s, in[0], "", in[1])
			var errs Errors
			if !errors.As(err, &errs) {
				t.Fatalf("want Errors, got %v", err)
			}
		})
	}
}

// TestRenderRevalidates checks Render refuses a spec changed after Parse.
func TestRenderRevalidates(t *testing.T) {
	s := mustParse(t, "minimal.json")
	s.Node().Repo = "https://evil.example/a/b"
	if _, err := Render(s, "mohedine", "", "1"); err == nil {
		t.Fatal("render accepted a spec that no longer validates")
	}
}

// TestRenderCopiesEnv checks changing the release doesn't change the spec.
func TestRenderCopiesEnv(t *testing.T) {
	s := mustParse(t, "demo.json")
	r, _ := Render(s, "mohedine", "", "1")
	r.App.Env["GREETING"] = "changed"
	if s.Node().Env["GREETING"] != "Hello from MyCloud" {
		t.Fatal("release env shares memory with the spec")
	}
}

// TestCheckOwner checks the name rules used without a spec.
func TestCheckOwner(t *testing.T) {
	if err := CheckOwner("mohedine", "demo"); err != nil {
		t.Fatal(err)
	}
	var errs Errors
	if !errors.As(CheckOwner("dev", "grafana"), &errs) || len(errs) != 2 {
		t.Fatalf("want 2 errors, got %v", errs)
	}
}

// TestCheckUser checks the username rule auth applies at registration.
func TestCheckUser(t *testing.T) {
	for _, ok := range []string{"mohedine", "abc", "a1234567890123456789"} {
		if err := CheckUser(ok); err != nil {
			t.Errorf("%q: %v", ok, err)
		}
	}
	for _, bad := range []string{"", "ab", "Mo", "1abc", "mo-hedine", "a12345678901234567890", "admin", "dev", "prod"} {
		if CheckUser(bad) == nil {
			t.Errorf("%q accepted", bad)
		}
	}
}

// TestEnvironments checks the dev/qa naming and that nothing else is accepted.
func TestEnvironments(t *testing.T) {
	r, err := Render(mustParse(t, "demo.json"), "mohedine", "dev", "1")
	if err != nil || r.Base.Environment != "dev" || r.App.Environment != "dev" {
		t.Fatalf("dev: %+v %v", r, err)
	}
	for _, bad := range []string{"prod", "staging", "Dev", " "} {
		if _, err := Render(mustParse(t, "demo.json"), "mohedine", bad, "1"); err == nil {
			t.Errorf("environment %q accepted", bad)
		}
	}
	cases := []struct{ env, ns, host string }{
		{"", "t-mohedine-demo", "demo-mohedine.mohedine.dev"},
		{"dev", "t-dev-mohedine-demo", "demo-mohedine-dev.mohedine.dev"},
		{"qa", "t-qa-mohedine-demo", "demo-mohedine-qa.mohedine.dev"},
	}
	for _, c := range cases {
		if ns, host := Namespace("mohedine", "demo", c.env), Host("mohedine", "demo", c.env); ns != c.ns || host != c.host {
			t.Errorf("%q: %s %s", c.env, ns, host)
		}
	}
}

// TestSecretPath checks the Vault path per environment; prod is spelled out.
func TestSecretPath(t *testing.T) {
	for env, want := range map[string]string{"": "tenants/prod/mohedine/shop", "dev": "tenants/dev/mohedine/shop", "qa": "tenants/qa/mohedine/shop"} {
		if got := SecretPath("mohedine", "shop", env); got != want {
			t.Errorf("%q: %s, want %s", env, got, want)
		}
	}
}

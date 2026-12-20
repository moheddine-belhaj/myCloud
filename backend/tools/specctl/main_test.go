package main

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
)

const examples = "../../internal/deployspec/testdata/"

// TestValidate checks the exit result and the report for good and bad files.
func TestValidate(t *testing.T) {
	var out bytes.Buffer
	if err := run([]string{"validate", examples + "valid/demo.json"}, nil, &out); err != nil {
		t.Fatalf("%v\n%s", err, out.String())
	}
	out.Reset()
	err := run([]string{"validate", examples + "valid/demo.json", examples + "invalid/port-80.json"}, nil, &out)
	if err == nil || !strings.Contains(out.String(), "services[0].port: must be between 1024 and 65535") {
		t.Fatalf("err=%v out=%s", err, out.String())
	}
}

// TestRenderFromStdin renders the app values of a spec piped in.
func TestRenderFromStdin(t *testing.T) {
	spec := `{"version":1,"name":"hello","services":[{"id":"web","type":"node","repo":"https://github.com/a/b"}]}`
	var out bytes.Buffer
	if err := run([]string{"render", "-user", "mohedine", "-chart", "app", "-"}, strings.NewReader(spec), &out); err != nil {
		t.Fatal(err)
	}
	var v map[string]any
	if err := json.Unmarshal(out.Bytes(), &v); err != nil {
		t.Fatal(err)
	}
	if v["app"] != "hello" || v["user"] != "mohedine" || v["revision"] != "1" {
		t.Fatalf("got %v", v)
	}
}

// TestRenderNeedsUser refuses to render without a valid owner.
func TestRenderNeedsUser(t *testing.T) {
	var out bytes.Buffer
	if err := run([]string{"render", examples + "valid/demo.json"}, nil, &out); err == nil {
		t.Fatal("rendered without -user")
	}
}

// TestSchema prints valid JSON.
func TestSchema(t *testing.T) {
	var out bytes.Buffer
	if err := run([]string{"schema"}, nil, &out); err != nil || !json.Valid(out.Bytes()) {
		t.Fatalf("err=%v", err)
	}
}

// TestRenderEnv puts -env into both charts' values and refuses an unknown environment.
func TestRenderEnv(t *testing.T) {
	var out bytes.Buffer
	if err := run([]string{"render", "-user", "mohedine", "-env", "dev", "-chart", "base", examples + "valid/demo.json"}, nil, &out); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), `"environment": "dev"`) {
		t.Fatalf("values: %s", out.String())
	}
	if err := run([]string{"render", "-user", "mohedine", "-env", "prod", examples + "valid/demo.json"}, nil, &out); err == nil {
		t.Fatal("rendered with -env prod")
	}
}

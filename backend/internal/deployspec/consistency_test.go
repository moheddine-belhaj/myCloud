package deployspec

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"sort"
	"testing"
)

const chartsDir = "../../../deploy/charts"

// loadJSON reads a JSON file into a generic map.
func loadJSON(t *testing.T, path string) map[string]any {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]any
	if err := json.Unmarshal(data, &m); err != nil {
		t.Fatalf("%s: %v", path, err)
	}
	return m
}

// at walks a decoded JSON document along keys.
func at(t *testing.T, m any, keys ...string) any {
	t.Helper()
	for _, k := range keys {
		obj, ok := m.(map[string]any)
		if !ok {
			t.Fatalf("%v: not an object before %q", keys, k)
		}
		m, ok = obj[k]
		if !ok {
			t.Fatalf("%v: no key %q", keys, k)
		}
	}
	return m
}

// stringList turns a decoded JSON array into sorted strings.
func stringList(t *testing.T, v any) []string {
	t.Helper()
	arr, ok := v.([]any)
	if !ok {
		t.Fatalf("not an array: %v", v)
	}
	out := make([]string, len(arr))
	for i, x := range arr {
		out[i], _ = x.(string)
	}
	sort.Strings(out)
	return out
}

// sorted returns a sorted copy.
func sorted(in []string) []string {
	out := slices.Clone(in)
	sort.Strings(out)
	return out
}

// same fails the test when two values differ.
func same(t *testing.T, what string, got, want any) {
	t.Helper()
	if !reflect.DeepEqual(got, want) {
		t.Errorf("%s drifted:\n  Go:     %v\n  schema: %v", what, got, want)
	}
}

// TestRulesMatchTenantCharts compares the Go rules with both charts' values.schema.json.
func TestRulesMatchTenantCharts(t *testing.T) {
	app := loadJSON(t, filepath.Join(chartsDir, "tenant-app/values.schema.json"))
	base := loadJSON(t, filepath.Join(chartsDir, "tenant-base/values.schema.json"))
	p := func(m map[string]any, keys ...string) any {
		return at(t, m, append([]string{"properties"}, keys...)...)
	}

	for name, schema := range map[string]map[string]any{"tenant-app": app, "tenant-base": base} {
		same(t, name+" user pattern", namePattern, at(t, p(schema, "user"), "pattern"))
		same(t, name+" app pattern", namePattern, at(t, p(schema, "app"), "pattern"))
		same(t, name+" reserved users", sorted(reservedUsers), stringList(t, at(t, p(schema, "user"), "not", "enum")))
		same(t, name+" reserved apps", sorted(reservedApps), stringList(t, at(t, p(schema, "app"), "not", "enum")))
	}
	for name, schema := range map[string]map[string]any{"tenant-app": app, "tenant-base": base} {
		same(t, name+" environments", sorted(Environments), stringList(t, at(t, p(schema, "environment"), "enum")))
	}
	same(t, "runtimes", sorted(runtimes), stringList(t, at(t, p(app, "runtime"), "enum")))
	same(t, "repo pattern", repoPattern, at(t, p(app, "source"), "properties", "repo", "pattern"))
	same(t, "ref pattern", refPattern, at(t, p(app, "source"), "properties", "ref", "pattern"))
	same(t, "path pattern", pathPattern, at(t, p(app, "source"), "properties", "path", "pattern"))
	same(t, "path length", float64(maxPathLen), at(t, p(app, "source"), "properties", "path", "maxLength"))
	same(t, "start pattern", scriptPattern, at(t, p(app, "start"), "properties", "script", "pattern"))
	same(t, "build pattern", "^("+scriptPattern[1:len(scriptPattern)-1]+")?$", at(t, p(app, "build"), "properties", "script", "pattern"))
	same(t, "port min", float64(minPort), at(t, p(app, "port"), "minimum"))
	same(t, "port max", float64(maxPort), at(t, p(app, "port"), "maximum"))
	same(t, "env count", float64(maxEnv), at(t, p(app, "env"), "maxProperties"))
	same(t, "env value length", float64(maxEnvValue), at(t, p(app, "env"), "additionalProperties", "maxLength"))
	same(t, "env name pattern", envNamePattern, at(t, p(app, "env"), "propertyNames", "pattern"))
	envAllOf := at(t, p(app, "env"), "propertyNames", "allOf").([]any)
	same(t, "reserved env", sorted(reservedEnv), stringList(t, at(t, envAllOf[0], "not", "enum")))
	same(t, "env prefixes", envPrefixBlock, at(t, envAllOf[1], "not", "pattern"))
	same(t, "secret count", float64(maxSecrets), at(t, p(app, "secrets"), "maxItems"))
	secretName := at(t, p(app, "secrets"), "items").(map[string]any)
	same(t, "secret name pattern", envNamePattern, secretName["pattern"])
	same(t, "secret names follow the env rules", at(t, p(app, "env"), "propertyNames", "allOf"), secretName["allOf"])
	same(t, "revision pattern", revisionPattern, at(t, p(app, "revision"), "pattern"))
	same(t, "postgres versions", sorted(pgVersions), stringList(t, at(t, p(app, "database"), "properties", "version", "enum")))
	same(t, "domain", []string{Domain}, stringList(t, at(t, p(app, "domain"), "enum")))
}

// TestRenderedValuesFitTenantApp checks AppValues has every required key and nothing the chart refuses.
func TestRenderedValuesFitTenantApp(t *testing.T) {
	schema := loadJSON(t, filepath.Join(chartsDir, "tenant-app/values.schema.json"))
	props := at(t, schema, "properties").(map[string]any)
	required := stringList(t, at(t, schema, "required"))
	r, err := Render(mustParse(t, "shop.json"), "mohedine", "", "1")
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(r.App)
	var got map[string]any
	_ = json.Unmarshal(raw, &got)
	for k := range got {
		if _, ok := props[k]; !ok {
			t.Errorf("rendered key %q is not in tenant-app's schema (additionalProperties: false)", k)
		}
	}
	for _, k := range required {
		if _, ok := got[k]; !ok {
			t.Errorf("tenant-app requires %q but Render leaves it out", k)
		}
	}
}

// TestSpecSchemaMatchesRules compares spec.schema.json with the Go rules.
func TestSpecSchemaMatchesRules(t *testing.T) {
	var s map[string]any
	if err := json.Unmarshal(Schema(), &s); err != nil {
		t.Fatal(err)
	}
	node := at(t, s, "$defs", "node", "properties")
	same(t, "name pattern", namePattern, at(t, s, "properties", "name", "pattern"))
	same(t, "reserved apps", sorted(reservedApps), stringList(t, at(t, s, "properties", "name", "not", "enum")))
	same(t, "id pattern", idPattern, at(t, s, "$defs", "id", "pattern"))
	same(t, "max services", float64(maxServices), at(t, s, "properties", "services", "maxItems"))
	same(t, "max wires", float64(maxWires), at(t, s, "properties", "wires", "maxItems"))
	same(t, "runtimes", sorted(runtimes), stringList(t, at(t, node, "runtime", "enum")))
	same(t, "repo pattern", repoPattern, at(t, node, "repo", "pattern"))
	same(t, "ref pattern", refPattern, at(t, node, "ref", "pattern"))
	same(t, "path pattern", pathPattern, at(t, node, "path", "pattern"))
	same(t, "start pattern", scriptPattern, at(t, node, "start", "pattern"))
	same(t, "port min", float64(minPort), at(t, node, "port", "minimum"))
	same(t, "port max", float64(maxPort), at(t, node, "port", "maximum"))
	same(t, "max env", float64(maxEnv), at(t, node, "env", "maxProperties"))
	same(t, "max secrets", float64(maxSecrets), at(t, node, "secrets", "maxItems"))
	same(t, "env name pattern", envNamePattern, at(t, s, "$defs", "envName", "pattern"))
	same(t, "postgres versions", sorted(pgVersions), stringList(t, at(t, s, "$defs", "postgres", "properties", "version", "enum")))
	same(t, "default runtime", DefaultRuntime, at(t, node, "runtime", "default"))
	same(t, "default ref", DefaultRef, at(t, node, "ref", "default"))
	same(t, "default start", DefaultStart, at(t, node, "start", "default"))
	same(t, "default port", float64(DefaultPort), at(t, node, "port", "default"))
	same(t, "default postgres", DefaultPostgresVersion, at(t, s, "$defs", "postgres", "properties", "version", "default"))
}

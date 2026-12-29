package registry_test

import (
	"encoding/json"
	"flag"
	"os"
	"testing"

	"github.com/elentok/gx/config"
	"github.com/elentok/gx/config/registry"
)

var update = flag.Bool("update", false, "rewrite docs/config-schema.json and docs/project-schema.json")

// configDefaults reads defaults from config.Default() as they appear in
// config.json. The ticket store path depends on the machine, so it has none.
func configDefaults(t *testing.T) registry.Defaults {
	t.Helper()
	b, err := json.Marshal(config.Default())
	if err != nil {
		t.Fatal(err)
	}
	var doc map[string]any
	if err := json.Unmarshal(b, &doc); err != nil {
		t.Fatal(err)
	}
	return func(k registry.KeyPath) (any, bool) {
		if k.Equal(registry.Key("ticket-store", "path")) {
			return nil, false
		}
		var cur any = doc
		for _, seg := range k {
			m, ok := cur.(map[string]any)
			if !ok {
				return nil, false
			}
			if cur, ok = m[seg]; !ok {
				return nil, false
			}
		}
		return cur, cur != nil
	}
}

func checkSchemaFile(t *testing.T, path string, want []byte) {
	t.Helper()
	if *update {
		if err := os.WriteFile(path, want, 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != string(want) {
		t.Errorf("%s is stale: it is generated from the registry.\nRegenerate it with: go test ./config/registry -run TestGeneratedSchemas -update", path)
	}
}

func TestGeneratedSchemas(t *testing.T) {
	r := registry.Default()
	checkSchemaFile(t, "../../docs/config-schema.json", r.ConfigSchema(configDefaults(t)))
	checkSchemaFile(t, "../../docs/project-schema.json", r.ProjectSchema())
}

func TestConfigSchema_CostLimitHints(t *testing.T) {
	type leaf struct {
		Description      string   `json:"description"`
		Type             string   `json:"type"`
		ExclusiveMinimum *float64 `json:"exclusiveMinimum"`
		Default          *float64 `json:"default"`
	}
	var doc struct {
		Properties struct {
			Budget struct {
				Properties map[string]json.RawMessage `json:"properties"`
			} `json:"budget"`
		} `json:"properties"`
	}
	if err := json.Unmarshal(registry.Default().ConfigSchema(configDefaults(t)), &doc); err != nil {
		t.Fatal(err)
	}
	budget := doc.Properties.Budget.Properties

	const reason = "(colour limits for the header cost, set in the file only; no Settings page entry)"
	for _, tc := range []struct {
		key, sentence string
		def           float64
	}{
		{"cost-orange-limit", "The header cost turns orange above this amount in dollars.", 5},
		{"cost-red-limit", "The header cost turns red above this amount in dollars.", 15},
	} {
		var got leaf
		if err := json.Unmarshal(budget[tc.key], &got); err != nil {
			t.Fatalf("%s: %v", tc.key, err)
		}
		if got.Type != "number" {
			t.Errorf("%s type = %q, want number", tc.key, got.Type)
		}
		if got.ExclusiveMinimum == nil || *got.ExclusiveMinimum != 0 {
			t.Errorf("%s exclusiveMinimum = %v, want 0", tc.key, got.ExclusiveMinimum)
		}
		if got.Default == nil || *got.Default != tc.def {
			t.Errorf("%s default = %v, want %v", tc.key, got.Default, tc.def)
		}
		want := tc.sentence + " If the orange limit is at or above the red limit, gx uses both defaults. " + reason
		if got.Description != want {
			t.Errorf("%s description = %q, want %q", tc.key, got.Description, want)
		}
	}

	var other map[string]any
	if err := json.Unmarshal(budget["notification-thresholds"], &other); err != nil {
		t.Fatal(err)
	}
	if _, ok := other["description"]; !ok || len(other) != 1 {
		t.Errorf("notification-thresholds = %v, want only description", other)
	}
}

func TestSchemaFollowsRegistry(t *testing.T) {
	changed := registry.New(registry.Entry{
		Key: registry.Key("budget", "soft-limit"), Type: registry.TypeNumber,
		Category: registry.CategoryRalphLoop, Section: registry.SectionBudget, Group: "Daily budget", Description: "edited",
	})
	if string(changed.ConfigSchema(configDefaults(t))) == string(registry.Default().ConfigSchema(configDefaults(t))) {
		t.Fatal("a changed registry produced the same schema")
	}
}

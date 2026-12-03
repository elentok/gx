package check

import (
	"bytes"
	"errors"
	"flag"
	"os"
	"testing"
)

const (
	schemaPath     = "../docs/checks-schema.json"
	mainSchemaPath = "../docs/repo-config-schema.json"
)

var updateSchema = flag.Bool("update", false, "rewrite the committed schemas in ../docs")

// schemaStale returns an error naming the update command when the committed
// schema differs from the generated one.
func schemaStale(stored, got []byte) error {
	if bytes.Equal(stored, got) {
		return nil
	}
	return errors.New("a docs schema is stale; regenerate it with `go test ./check -run TestSchemaSnapshot -update`")
}

func TestSchemaSnapshot(t *testing.T) {
	for path, got := range map[string][]byte{schemaPath: SchemaJSON(), mainSchemaPath: MainSchemaJSON()} {
		if *updateSchema {
			if err := os.WriteFile(path, got, 0o644); err != nil {
				t.Fatal(err)
			}
			continue
		}
		stored, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if err := schemaStale(stored, got); err != nil {
			t.Errorf("%s: %v", path, err)
		}
	}
}

func TestSchemaSnapshot_StaleNamesUpdateCommand(t *testing.T) {
	err := schemaStale(append(SchemaJSON(), ' '), SchemaJSON())
	if err == nil {
		t.Fatal("a stale schema passed")
	}
	want := "go test ./check -run TestSchemaSnapshot -update"
	if !bytes.Contains([]byte(err.Error()), []byte(want)) {
		t.Errorf("err = %v, want it to name %q", err, want)
	}
}

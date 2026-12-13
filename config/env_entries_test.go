package config

import (
	"reflect"
	"testing"
)

func TestParseKeepsBadEnvEntriesAsTyped(t *testing.T) {
	const body = `{"agents":{"env":["DEBUG","HOME=/tmp","A=1","A=2"]}}`
	want := []string{"DEBUG", "HOME=/tmp", "A=1", "A=2"}
	cfg, err := Parse([]byte(body))
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(cfg.Agents.Env, want) {
		t.Errorf("global Env = %v, want %v", cfg.Agents.Env, want)
	}
	pf, err := ParseProjectFile([]byte(body))
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(pf.Agents.Env, want) {
		t.Errorf("project Env = %v, want %v", pf.Agents.Env, want)
	}
}

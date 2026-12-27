package config

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"
)

var eightSkills = DefaultSkillsConfig().CodeReview

func TestCodeReviewDefaultMatchesSkillText(t *testing.T) {
	if len(eightSkills) != 8 {
		t.Fatalf("default code-review skills = %d, want 8: %v", len(eightSkills), eightSkills)
	}
	data, err := os.ReadFile(filepath.Join("..", "skills", "gx-code-review", "SKILL.md"))
	if err != nil {
		t.Fatal(err)
	}
	text := strings.Join(strings.Fields(string(data)), " ")
	_, after, ok := strings.Cut(text, "uses the default list")
	if !ok {
		t.Fatal(`skill text has no "uses the default list"`)
	}
	m := regexp.MustCompile("`(\\[[^`]*\\])`").FindStringSubmatch(after)
	if m == nil {
		t.Fatal("no backticked JSON list after the default-list phrase")
	}
	var got []string
	if err := json.Unmarshal([]byte(m[1]), &got); err != nil {
		t.Fatalf("unmarshal %s: %v", m[1], err)
	}
	if want := DefaultSkillsConfig().CodeReview; !slices.Equal(got, want) {
		t.Fatalf("skill text default = %v, Go default = %v", got, want)
	}
}

func loadFromBody(t *testing.T, body string) Config {
	t.Helper()
	tmp := t.TempDir()
	prev := userConfigDirFn
	userConfigDirFn = func() (string, error) { return tmp, nil }
	t.Cleanup(func() { userConfigDirFn = prev })
	if body != "" {
		dir := filepath.Join(tmp, "gx")
		if err := os.MkdirAll(dir, 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "config.json"), []byte(body), 0644); err != nil {
			t.Fatal(err)
		}
	}
	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	return cfg
}

func TestLoadPRFlowDefaults(t *testing.T) {
	cfg := loadFromBody(t, "")
	if cfg.PR.CIFixAttemptsPerCheck != 3 || cfg.PR.CIFixAttemptsPerPR != 10 || cfg.PR.NoChecksGrace != 2*time.Minute {
		t.Fatalf("PR = %+v", cfg.PR)
	}
	if len(cfg.Skills.CIFix) != 0 {
		t.Fatalf("skills = %+v", cfg.Skills)
	}
}

func TestLoadPRFlowCustomValues(t *testing.T) {
	cfg := loadFromBody(t, `{"pr":{"ci-fix-attempts-per-check":5,"ci-fix-attempts-per-pr":20,"no-checks-grace":"0s"},
		"skills":{"ci-fix":["a","b"]}}`)
	if cfg.PR.CIFixAttemptsPerCheck != 5 || cfg.PR.CIFixAttemptsPerPR != 20 || cfg.PR.NoChecksGrace != 0 {
		t.Fatalf("PR = %+v", cfg.PR)
	}
	if !slices.Equal(cfg.Skills.CIFix, []string{"a", "b"}) {
		t.Fatalf("skills = %+v", cfg.Skills)
	}
}

// The global file ignores keys gx does not read, so a retired key must not
// start to fail it.
func TestLoadGlobalConfigAcceptsRetiredKey(t *testing.T) {
	cfg := loadFromBody(t, `{"skills":{"pr-text":"mine","implement":"custom"}}`)
	want := DefaultSkillsConfig()
	want.Implement = "custom"
	if !reflect.DeepEqual(cfg.Skills, want) {
		t.Fatalf("skills = %+v, want %+v", cfg.Skills, want)
	}
}

func TestLoadPRFlowIgnoresInvalidValues(t *testing.T) {
	cfg := loadFromBody(t, `{"pr":{"ci-fix-attempts-per-check":0,"ci-fix-attempts-per-pr":-1,"no-checks-grace":"-1m"}}`)
	if cfg.PR != DefaultPRConfig() {
		t.Fatalf("PR = %+v, want defaults", cfg.PR)
	}
}

func TestLoadSkillsConfigDefaultsWhenBlockAbsent(t *testing.T) {
	tmp := t.TempDir()
	prev := userConfigDirFn
	userConfigDirFn = func() (string, error) { return tmp, nil }
	t.Cleanup(func() { userConfigDirFn = prev })

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.Skills.Implement != "gx-implement" {
		t.Fatalf("Skills.Implement = %q, want gx-implement", cfg.Skills.Implement)
	}
	if !slices.Equal(cfg.Skills.CodeReview, eightSkills) {
		t.Fatalf("Skills.CodeReview = %+v, want %v", cfg.Skills.CodeReview, eightSkills)
	}
}

func TestLoadSkillsConfigPreservesUnspecifiedDefault(t *testing.T) {
	tmp := t.TempDir()
	prev := userConfigDirFn
	userConfigDirFn = func() (string, error) { return tmp, nil }
	t.Cleanup(func() { userConfigDirFn = prev })

	dir := filepath.Join(tmp, "gx")
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatalf("MkdirAll: %v", err)
	}
	path := filepath.Join(dir, "config.json")
	if err := os.WriteFile(path, []byte(`{"skills":{"implement":"my-implement-skill"}}`), 0644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.Skills.Implement != "my-implement-skill" {
		t.Fatalf("Skills.Implement = %q, want my-implement-skill", cfg.Skills.Implement)
	}
	if !slices.Equal(cfg.Skills.CodeReview, eightSkills) {
		t.Fatalf("Skills.CodeReview = %+v, want default %v", cfg.Skills.CodeReview, eightSkills)
	}
}

func TestLoadSkillsConfigFullySpecified(t *testing.T) {
	tmp := t.TempDir()
	prev := userConfigDirFn
	userConfigDirFn = func() (string, error) { return tmp, nil }
	t.Cleanup(func() { userConfigDirFn = prev })

	dir := filepath.Join(tmp, "gx")
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatalf("MkdirAll: %v", err)
	}
	path := filepath.Join(dir, "config.json")
	body := `{"skills":{"implement":"custom-implement","code-review":["review-a","review-b"]}}`
	if err := os.WriteFile(path, []byte(body), 0644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.Skills.Implement != "custom-implement" {
		t.Fatalf("Skills.Implement = %q, want custom-implement", cfg.Skills.Implement)
	}
	if len(cfg.Skills.CodeReview) != 2 || cfg.Skills.CodeReview[0] != "review-a" || cfg.Skills.CodeReview[1] != "review-b" {
		t.Fatalf("Skills.CodeReview = %+v, want [review-a review-b]", cfg.Skills.CodeReview)
	}
}

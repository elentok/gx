package check

import (
	"encoding/json"

	"github.com/elentok/gx/config/registry"
)

// obj is one JSON object of the generated schema; encoding/json sorts its keys,
// so the output is stable.
type obj = map[string]any

// checksSchema builds the properties and definitions of the checks object from
// Kinds and the command and limits shape that parseCommand and parseLimits
// accept.
func checksSchema() (props, definitions obj) {
	ref := func(name string) obj { return obj{"$ref": "#/definitions/" + name} }
	str := obj{"type": "string", "minLength": 1}

	props = obj{
		"$schema": obj{"type": "string"},
		SetupKey: obj{
			"type":        "array",
			"items":       str,
			"description": "Shell commands to run in a fresh worktree, in order. Not a check kind.",
		},
		LargeFilesKey: obj{
			"type":                 "object",
			"additionalProperties": false,
			"description":          "The built-in size rule: a run without --kind fails when a staged file is over the limit; a changed run also sizes changed and untracked files, and a --since run the committed ones. Not a check kind.",
			"properties": obj{
				"max-bytes": obj{"type": "integer", "minimum": 1, "default": defaultMaxFileBytes},
				"allow": obj{
					"type": "array", "items": str,
					"description": "Globs on repo-relative paths (* within a segment, ** across segments) of files that may be larger.",
				},
			},
		},
	}
	for _, kind := range Kinds {
		props[kind] = ref("check")
	}

	tools := obj{}
	for tool := range slowToolAliases {
		tools[tool] = ref("duration")
	}

	limits := obj{
		"type":                 "object",
		"additionalProperties": false,
		"description":          "Time limits for a test entry. A missing key turns that limit off.",
		"properties": obj{
			"suite": ref("duration"),
			"hang":  ref("duration"),
			"slow": obj{
				"description": "Per-test slow limit: one duration for every tool, or a map by tool.",
				"oneOf": []any{
					ref("duration"),
					obj{"type": "object", "additionalProperties": false, "properties": tools},
				},
			},
		},
	}

	pair := obj{
		"type":                 "object",
		"additionalProperties": false,
		"required":             []string{"full"},
		"properties": obj{
			"changed": obj{
				"type": "string", "minLength": 1,
				"description": "Command for a changed-files run. Absent: the gx default.",
			},
			"affected": obj{
				"type": "string", "minLength": 1,
				"description": "Command for an --affected --since run, with {files} set to the changed files. It must also test their dependents. Absent: the run falls back to the full command.",
			},
			"full": obj{
				"type": "string", "minLength": 1,
				"description": "Command for a --full run, with {files} set to every tracked file.",
			},
			"always": obj{
				"type": "array",
				"items": obj{"oneOf": []any{str, obj{
					"type":                 "object",
					"additionalProperties": false,
					"required":             []string{"command", "files"},
					"properties": obj{
						"command": obj{"type": "string", "minLength": 1},
						"files": obj{
							"type": "array", "minItems": 1,
							"items":       obj{"type": "string", "minLength": 1},
							"description": "Globs on repo-relative paths (* within a segment, ** across segments). The command runs only when a changed file matches one.",
						},
					},
				}}},
				"description": "Commands that also run in every non-full run (changed, staged, --since), through the same path as the scoped command. A command string always runs; a {command, files} object runs only when a changed file matches a glob. A --full run covers them already.",
			},
			"binary-tests": obj{
				"type": "array", "items": obj{"type": "string", "minLength": 1},
				"description": "Test kind only. Tests that build the project's binary, as ./pkg or ./pkg:regexp. The Go affected default runs them on any Go file change.",
			},
			"fallback": obj{
				"type": "array", "items": obj{"type": "string", "minLength": 1},
				"description": "Test kind only. Globs of files that make an --affected run run the full test command, next to go.mod, go.sum, the check config file and the script the full command runs.",
			},
			"affected-map": obj{
				"type":        "object",
				"description": "Test kind only. Maps a glob of files to a list of extra Go packages (./pkg) that an --affected run adds when a changed file matches it.",
			},
			"go-tags": obj{
				"type": "array", "items": obj{"type": "string", "minLength": 1},
				"description": "Test kind only. Build tags of the package graph the Go affected default reads, and of its test run.",
			},
			"limits": limits,
		},
	}

	definitions = obj{
		"duration": obj{
			"type":        "string",
			"description": "A positive Go duration such as \"20s\" or \"4m\".",
			"minLength":   1,
		},
		"check": obj{
			"description": "A command for both scopes, false to turn the kind off, or a pair of commands.",
			"oneOf":       []any{str, obj{"const": false}, pair},
		},
	}
	return props, definitions
}

// SchemaJSON renders docs/checks-schema.json, the schema of the checks object.
func SchemaJSON() []byte {
	props, definitions := checksSchema()
	return renderSchema("checks-schema.json", "gx checks",
		"The checks key of a project's .gx/config.json or project.json (or the old .gx/checks.json): the commands `gx check` runs. {files} in a command is replaced by the selected files.",
		props, definitions)
}

// MainSchemaJSON renders docs/repo-config-schema.json, the schema of
// .gx/config.json.
func MainSchemaJSON() []byte {
	props, definitions := checksSchema()
	return renderSchema("repo-config-schema.json", "gx repo config",
		"A project's .gx/config.json.",
		obj{
			"$schema":         obj{"type": "string"},
			mainChecksKey:     obj{"type": "object", "additionalProperties": false, "properties": props, "description": "The commands `gx check` runs. {files} in a command is replaced by the selected files."},
			mainSizeLimitsKey: sizeLimitsSchema(),
			AffectedVerifyKey: obj{"enum": registry.AffectedVerifyChoices, "default": "full", "description": "How the verify skill tests: full runs every test, affected runs the tests of the changed code. project.json wins over this."},
		}, definitions)
}

// sizeLimitsSchema describes what parseSizeLimits accepts.
func sizeLimitsSchema() obj {
	glob := obj{"type": "string", "minLength": 1}
	rule := obj{
		"type":                 "object",
		"additionalProperties": false,
		"required":             []string{"per", "files", "max-lines"},
		"properties": obj{
			"per":       obj{"enum": []string{SizePerFile, SizePerDir}, "description": "Whether max-lines holds for one file or for the matching files directly in one directory."},
			"files":     obj{"type": "array", "minItems": 1, "items": glob, "description": "Globs on repo-relative paths (* within a segment, ** across segments)."},
			"exclude":   obj{"type": "array", "items": glob, "description": "Globs of files the rule leaves out."},
			"max-lines": obj{"type": "integer", "minimum": 1},
		},
	}
	return obj{
		"type":                 "object",
		"additionalProperties": false,
		"required":             []string{"rules"},
		"properties": obj{
			"warn-below": obj{"type": "integer", "minimum": 0, "default": DefaultWarnBelow, "description": "The claim lint warns when a named file or directory has fewer lines left than this."},
			"rules":      obj{"type": "array", "minItems": 1, "items": rule},
		},
		"description": "The project's line limits.",
	}
}

func renderSchema(file, title, description string, props, definitions obj) []byte {
	schema := obj{
		"$schema":              "http://json-schema.org/draft-07/schema#",
		"$id":                  "https://raw.githubusercontent.com/elentok/gx/main/docs/" + file,
		"title":                title,
		"description":          description,
		"type":                 "object",
		"additionalProperties": false,
		"properties":           props,
		"definitions":          definitions,
	}

	b, err := json.MarshalIndent(schema, "", "  ")
	if err != nil {
		panic(err) // the schema is built from literals; it always marshals
	}
	return append(b, '\n')
}

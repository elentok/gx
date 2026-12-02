package skills

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/elentok/gx/skills"
)

// The Claude agent files install beside the bundle, with their own manifest and
// root. Every function here does nothing when Deps.ClaudeAgentsRoot is nil.

const claudeAgentsName = "gx Claude agents"

func claudeAgentsManifestPath(d Deps) (string, error) {
	dir, err := d.ManifestDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, skills.ClaudeAgentsID+".json"), nil
}

// installClaudeAgentTargets installs the agent files as managed copies, or as
// links into the checkout devRoot when it is set.
func installClaudeAgentTargets(d Deps, devRoot string, force skills.ForcePolicy) ([]skills.Target, error) {
	manifestPath, err := claudeAgentsManifestPath(d)
	if err != nil {
		return nil, err
	}
	root, err := d.ClaudeAgentsRoot()
	if err != nil {
		return nil, err
	}
	o := installOptions{manifestPath: manifestPath, roots: []string{root}, force: force}
	if devRoot != "" {
		o.source, o.mode = skills.DevSourcePrefix+devRoot, skills.ModeSymlink
		if o.files, err = skills.DevClaudeAgentFiles(devRoot); err != nil {
			return nil, err
		}
	} else {
		tmpDir, err := os.MkdirTemp("", "gx-claude-agents-*")
		if err != nil {
			return nil, fmt.Errorf("create scratch dir for agent extraction: %w", err)
		}
		defer os.RemoveAll(tmpDir)
		o.source, o.mode = skills.ClaudeAgentsSource, skills.ModeManagedCopy
		if o.files, err = skills.ExtractClaudeAgents(tmpDir); err != nil {
			return nil, err
		}
	}
	return installTargetsAt(d, o)
}

// installClaudeAgents is the explicit install, reporting per target.
func installClaudeAgents(d Deps, devRoot string, force skills.ForcePolicy, out io.Writer) error {
	if d.ClaudeAgentsRoot == nil {
		return nil
	}
	targets, err := installClaudeAgentTargets(d, devRoot, force)
	printTargetReport(out, targets, err == nil)
	if err != nil {
		return fmt.Errorf("Claude agents: %w", withForceHint(err))
	}
	return nil
}

// refreshClaudeAgentsProblem reinstalls the agent files the way the bundle was
// last installed. A gone checkout is already the bundle's problem to report.
func refreshClaudeAgentsProblem(d Deps, out io.Writer) string {
	if d.ClaudeAgentsRoot == nil {
		return ""
	}
	manifestPath, err := d.ManifestPath()
	if err != nil {
		return err.Error()
	}
	m, err := skills.Load(manifestPath)
	if err != nil && !errors.Is(err, skills.ErrNotExist) {
		return err.Error()
	}
	fix := "run `gx skills install --force <path>` or `--force-all`"
	devRoot, dev := skills.DevRoot(m)
	if dev {
		if _, err := os.Stat(devRoot); err != nil {
			return ""
		}
		fix = "run `gx skills install --dev --force <path>` or `--force-all` from " + devRoot
	}
	targets, err := installClaudeAgentTargets(d, devRoot, skills.NewForcePolicy())
	if err != nil {
		return "Claude agents: " + installProblem(targets, err, fix)
	}
	printSkillsBackup(out, targets)
	fmt.Fprintf(out, "Claude agents: %s\n", summarizeTargets(targets))
	return ""
}

func uninstallClaudeAgents(d Deps, force []string, out io.Writer) error {
	if d.ClaudeAgentsRoot == nil {
		return nil
	}
	manifestPath, err := claudeAgentsManifestPath(d)
	if err != nil {
		return err
	}
	return uninstallManifest(d, manifestPath, claudeAgentsName, force, out)
}

func listClaudeAgents(d Deps, out io.Writer) error {
	if d.ClaudeAgentsRoot == nil {
		return nil
	}
	manifestPath, err := claudeAgentsManifestPath(d)
	if err != nil {
		return err
	}
	m, err := skills.Load(manifestPath)
	switch {
	case errors.Is(err, skills.ErrNotExist):
		fmt.Fprintf(out, "%s: not installed\n", claudeAgentsName)
	case err != nil:
		return err
	default:
		fmt.Fprintf(out, "%s: %s, roots %s\n", claudeAgentsName, m.Mode, strings.Join(m.AgentRoots, ", "))
	}
	return nil
}

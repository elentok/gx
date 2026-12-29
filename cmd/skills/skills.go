// Package skills is `gx skills install|uninstall`, plus Refresh for
// `gx server start`.
package skills

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/elentok/gx/cmd/cmdbase"
	"github.com/elentok/gx/config"
	"github.com/elentok/gx/git"
	"github.com/elentok/gx/skills"

	"github.com/spf13/cobra"
)

// Deps is the runtime context of `gx skills`.
type Deps struct {
	cmdbase.Env
	AgentRoots func() ([]string, error)
	// ClaudeAgentsRoot is where the Claude agent files go; nil skips them.
	ClaudeAgentsRoot func() (string, error)
	ManifestPath     func() (string, error)
	// ManifestDir is the folder holding one manifest per Skill source.
	ManifestDir func() (string, error)
	// StatusPath is where `gx server start` records a skill install problem
	// for the server to show.
	StatusPath func() (string, error)
	// BackupDir is optional; nil installs without a backup directory.
	BackupDir func() (string, error)
	// CodexHome is $CODEX_HOME; nil skips the duplicate-skill warning.
	CodexHome func() string
	// BundleSkills names the skills gx's bundle owns; nil reads the embedded
	// bundle. Tests inject it because the embed cannot change.
	BundleSkills func() ([]string, error)
	// devRoot is the checkout a dev install in progress links from, before the
	// manifest records it, so the clash sync can run ahead of the install.
	devRoot string
}

// DefaultDeps wires the production skill locations for the given env and
// $CODEX_HOME. Env is left for the caller to fill in.
func DefaultDeps(dirs config.Dirs, codexHome string) Deps {
	return Deps{
		AgentRoots: func() ([]string, error) { return defaultAgentRoots(dirs) },
		ClaudeAgentsRoot: func() (string, error) {
			home, err := dirs.Home()
			if err != nil {
				return "", fmt.Errorf("resolve user home dir: %w", err)
			}
			return skills.ClaudeAgentsRoot(home), nil
		},
		ManifestPath: func() (string, error) { return defaultManifestPath(dirs) },
		ManifestDir: func() (string, error) {
			base, err := dirs.UserConfigDir()
			if err != nil {
				return "", fmt.Errorf("resolve user config dir: %w", err)
			}
			return filepath.Dir(skills.ManifestPath(base, skills.BundleID)), nil
		},
		StatusPath: func() (string, error) { return defaultStatusPath(dirs) },
		BackupDir: func() (string, error) {
			base, err := dirs.DataDir()
			if err != nil {
				return "", err
			}
			return filepath.Join(base, "skills-backups"), nil
		},
		CodexHome: func() string { return codexHome },
	}
}

// defaultAgentRoots resolves gx's canonical skill bundle's two install
// targets under the real user's home directory: Claude Code's user skill
// discovery root and Codex's user skill discovery root.
func defaultAgentRoots(dirs config.Dirs) ([]string, error) {
	home, err := dirs.Home()
	if err != nil {
		return nil, fmt.Errorf("resolve user home dir: %w", err)
	}
	return []string{skills.ClaudeSkillsRoot(home), skills.CodexSkillsRoot(home)}, nil
}

func defaultManifestPath(dirs config.Dirs) (string, error) {
	base, err := dirs.UserConfigDir()
	if err != nil {
		return "", fmt.Errorf("resolve user config dir: %w", err)
	}
	return skills.ManifestPath(base, skills.BundleID), nil
}

func defaultStatusPath(dirs config.Dirs) (string, error) {
	stateDir, err := dirs.StateDir()
	if err != nil {
		return "", err
	}
	return skills.StatusPath(stateDir), nil
}

// New builds the `gx skills` command.
func New(d Deps) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "skills",
		Short: "install, remove or list gx's skill bundle and your own skill source folders",
	}
	cmd.AddCommand(newSkillsInstallCmd(d), newSkillsUninstallCmd(d), newSkillsListCmd(d))
	return cmd
}

func newSkillsListCmd(d Deps) *cobra.Command {
	return &cobra.Command{
		Use:   "list",
		Short: "list the skill bundle and every installed skill source",
		Args:  cobra.NoArgs,
		RunE: func(c *cobra.Command, args []string) error {
			return runSkillsList(d, c.OutOrStdout())
		},
	}
}

// runSkillsList prints the bundle (or the dev checkout) first, then one line
// per remembered source.
func runSkillsList(d Deps, out io.Writer) error {
	manifestPath, err := d.ManifestPath()
	if err != nil {
		return err
	}
	m, err := skills.Load(manifestPath)
	switch {
	case errors.Is(err, skills.ErrNotExist):
		fmt.Fprintln(out, "gx skill bundle: not installed")
	case err != nil:
		return err
	default:
		what := "gx skill bundle"
		if root, ok := skills.DevRoot(m); ok {
			what = "gx dev checkout " + root
		}
		fmt.Fprintf(out, "%s: %s, roots %s\n", what, m.Mode, strings.Join(m.AgentRoots, ", "))
	}
	if err := listClaudeAgents(d, out); err != nil {
		return err
	}

	sources, err := loadSources(d)
	if err != nil {
		return err
	}
	listed := 0
	for _, s := range sources {
		if s.err != nil {
			continue
		}
		listed++
		fmt.Fprintf(out, "source %s: %s, roots %s, %d skills\n", s.real, s.manifest.Mode, strings.Join(s.manifest.AgentRoots, ", "), skillCount(s.manifest))
	}
	if listed == 0 {
		fmt.Fprintln(out, "no skill sources installed")
	}
	return nil
}

// skillCount counts the distinct skill folders a source manifest owns.
func skillCount(m skills.Manifest) int {
	names := map[string]bool{}
	for _, f := range m.Files {
		name, _, _ := strings.Cut(filepath.ToSlash(f.Path), "/")
		names[name] = true
	}
	return len(names)
}

func newSkillsInstallCmd(d Deps) *cobra.Command {
	var force []string
	var forceAll bool
	var dev, copyFiles bool
	cmd := &cobra.Command{
		Use:   "install [<dir>]",
		Short: "install gx's skill bundle, or the skills of a source folder <dir>, for Claude and Codex",
		Long: `Without <dir>, install gx's canonical skill bundle as managed copies.

With <dir>, make it a skill source: each direct subfolder holding a SKILL.md
is linked into both agent roots (or copied with --copy).`,
		Args: cobra.MaximumNArgs(1),
		RunE: func(c *cobra.Command, args []string) error {
			policy := skills.NewForcePolicy(force...)
			if forceAll {
				policy = skills.ForceAll()
			}
			if len(args) == 1 && dev {
				return errors.New("--dev cannot be used with a source folder")
			}
			if len(args) == 0 && copyFiles {
				return errors.New("--copy needs a source folder <dir>")
			}
			switch {
			case len(args) == 1:
				return runSkillsInstallSource(d, args[0], copyFiles, policy, c.OutOrStdout())
			case dev:
				return runSkillsInstallDev(d, policy, c.OutOrStdout())
			default:
				return runSkillsInstallAll(d, policy, c.OutOrStdout())
			}
		},
	}
	cmd.Flags().StringSliceVar(&force, "force", nil,
		"bundle-relative path(s) to force-overwrite despite a detected conflict")
	cmd.Flags().BoolVar(&forceAll, "force-all", false,
		"force-overwrite every conflicting path")
	cmd.Flags().BoolVar(&dev, "dev", false,
		"symlink the current checkout's skill directories; link shared files separately (not with <dir>)")
	cmd.Flags().BoolVar(&copyFiles, "copy", false,
		"with <dir>: install managed copies of each skill instead of links")
	return cmd
}

func newSkillsUninstallCmd(d Deps) *cobra.Command {
	var force []string
	cmd := &cobra.Command{
		Use:   "uninstall [<dir>]",
		Short: "remove gx's skill bundle, or the skills of a source folder <dir>, for Claude and Codex",
		Long: `Without <dir>, remove gx's canonical skill bundle only; sources stay installed.

With <dir>, remove that source's links or copies and forget the source. The
folder itself is never touched and need not exist. A locally modified entry is
kept and reported conflicted until --force names it.`,
		Args: cobra.MaximumNArgs(1),
		RunE: func(c *cobra.Command, args []string) error {
			if len(args) == 1 {
				return runSkillsUninstallSource(d, args[0], force, c.OutOrStdout())
			}
			return runSkillsUninstall(d, force, c.OutOrStdout())
		},
	}
	cmd.Flags().StringSliceVar(&force, "force", nil,
		"root-relative path(s) to force-remove despite local modification")
	return cmd
}

// runSkillsInstallAll is a bare install: the bundle, then every remembered
// source. It records the joined problem the way Refresh does (cleared when the
// run is clean) and fails when any part had a problem.
func runSkillsInstallAll(d Deps, force skills.ForcePolicy, out io.Writer) error {
	// Sources first: a source link still holding a name the bundle just added
	// would otherwise count as an unrelated collision and abort the bundle.
	problems := syncSources(d, force, out)
	if err := runSkillsInstall(d, force, out); err != nil {
		problems = append(problems, err.Error())
	}
	if err := installClaudeAgents(d, "", force, out); err != nil {
		problems = append(problems, err.Error())
	}
	problem := joinProblems(problems)
	if path, err := d.StatusPath(); err == nil {
		_ = skills.WriteProblem(path, problem)
	}
	if problem == "" {
		return nil
	}
	return errors.New(strings.Join(dedupe(problems), "\n"))
}

// runSkillsInstall extracts gx's embedded canonical skill bundle to a
// scratch directory, then installs it as managed copies into every agent
// root - reporting, per target, whether it was installed, updated, skipped
// (already up to date), or conflicted. A conflict aborts the entire install
// (see skills.Install), so every non-conflicted target is reported skipped
// rather than the status it would have received on a clean run.
func runSkillsInstall(d Deps, force skills.ForcePolicy, out io.Writer) error {
	tmpDir, err := os.MkdirTemp("", "gx-skills-bundle-*")
	if err != nil {
		return fmt.Errorf("create scratch dir for bundle extraction: %w", err)
	}
	defer os.RemoveAll(tmpDir)

	sources, err := skills.ExtractBundle(tmpDir)
	if err != nil {
		return err
	}

	return installSkills(d, force, out, skills.BundleSource, sources, skills.ModeManagedCopy)
}

// runSkillsInstallDev symlinks the skill bundle out of a gx source checkout
// instead of installing the embedded copy, so a contributor's edits under
// skills/** show up to both agents immediately. The checkout is resolved
// from the git repository containing the invocation working directory, not
// from the running binary's location, so it works the same from a nested
// subdirectory or a linked worktree; runSkillsInstallDev refuses to change
// anything if that repository doesn't contain gx's skill bundle.
func runSkillsInstallDev(d Deps, force skills.ForcePolicy, out io.Writer) error {
	cwd, err := d.Getwd()
	if err != nil {
		return fmt.Errorf("resolve working directory: %w", err)
	}
	devRoot, err := resolveDevRoot(cwd)
	if err != nil {
		return err
	}
	sources, err := skills.DevSourceFiles(devRoot)
	if err != nil {
		return err
	}

	// Sources holding a name the checkout owns drop it before the install, so
	// the checkout's skill lands in this run instead of colliding with a link.
	d.devRoot = devRoot
	problems := dedupe(syncSources(d, force, out))
	bundleErr := installSkills(d, force, out, skills.DevSourcePrefix+devRoot, sources, skills.ModeSymlink)
	agentsErr := installClaudeAgents(d, devRoot, force, out)
	var sourcesErr error
	if len(problems) > 0 {
		sourcesErr = errors.New(strings.Join(problems, "\n"))
	}
	return errors.Join(bundleErr, agentsErr, sourcesErr)
}

// checkoutSkillNames lists the skill directories of a dev checkout. It can
// hold skills the embed lacks, so the embed's names would miss them.
func checkoutSkillNames(root string) ([]string, error) {
	entries, err := os.ReadDir(filepath.Join(root, "skills"))
	if err != nil {
		return nil, err
	}
	var names []string
	for _, e := range entries {
		if e.IsDir() && e.Name() != skills.ClaudeAgentsDir {
			names = append(names, e.Name())
		}
	}
	return names, nil
}

// bundleOwner returns the skill names gx's bundle owns and who installed them:
// the dev checkout's own skill directories in a dev install (recorded, or in
// progress), else the built-in bundle's names. Deps.BundleSkills overrides the
// names in tests.
func bundleOwner(d Deps) (map[string]bool, string, error) {
	devRoot := d.devRoot
	if devRoot == "" {
		if manifestPath, err := d.ManifestPath(); err == nil {
			if m, err := skills.Load(manifestPath); err == nil {
				devRoot, _ = skills.DevRoot(m)
			}
		}
	}
	namesOf := skills.BundleSkillNames
	owner := "gx's skill bundle"
	if devRoot != "" {
		namesOf = func() ([]string, error) { return checkoutSkillNames(devRoot) }
		owner = "the dev checkout " + devRoot
	}
	if d.BundleSkills != nil {
		namesOf = d.BundleSkills
	}
	names, err := namesOf()
	if err != nil {
		return nil, "", err
	}
	owned := map[string]bool{}
	for _, name := range names {
		owned[name] = true
	}
	return owned, owner, nil
}

// resolveDevRoot returns the root of the git repository (or, for a linked
// worktree, the specific checkout) containing dir - the directory whose
// skills/ subdirectory gx dev mode should link from.
func resolveDevRoot(dir string) (string, error) {
	info, err := git.IdentifyDir(dir)
	if err != nil {
		return "", fmt.Errorf("resolve git repo containing %s: %w", dir, err)
	}
	if info.WorktreeRoot != "" {
		return info.WorktreeRoot, nil
	}
	return info.Repo.Root, nil
}

// installSkills runs a single skill install, reporting per-target results
// and turning a conflict into an actionable error message.
func installSkills(d Deps, force skills.ForcePolicy, out io.Writer, source string, sources []skills.SourceFile, mode skills.InstallMode) error {
	targets, installErr := installSkillTargets(d, force, source, sources, mode)
	printTargetReport(out, targets, installErr == nil)
	if installErr == nil {
		warnCodexHomeDuplicates(d, out, sources)
	}
	return withForceHint(installErr)
}

// withForceHint turns a conflict into an actionable error message.
func withForceHint(err error) error {
	var conflictErr *skills.ConflictError
	if errors.As(err, &conflictErr) {
		return fmt.Errorf("%w; rerun with --force <path> for each conflicted path, or --force-all to override every conflict", err)
	}
	return err
}

// installSkillTargets runs a single skill install and returns its per-target
// report without printing it.
func installSkillTargets(d Deps, force skills.ForcePolicy, source string, sources []skills.SourceFile, mode skills.InstallMode) ([]skills.Target, error) {
	manifestPath, err := d.ManifestPath()
	if err != nil {
		return nil, err
	}
	return installTargetsAt(d, installOptions{manifestPath: manifestPath, source: source, files: sources, mode: mode, force: force})
}

// installOptions describes one install into the agent roots.
type installOptions struct {
	manifestPath string
	source       string
	files        []skills.SourceFile
	mode         skills.InstallMode
	force        skills.ForcePolicy
	linkedMarker bool
	switchMode   bool
	roots        []string // nil installs into Deps.AgentRoots
}

// installTargetsAt is installSkillTargets for an explicit manifest path.
func installTargetsAt(d Deps, o installOptions) ([]skills.Target, error) {
	roots := o.roots
	var err error
	if roots == nil {
		if roots, err = d.AgentRoots(); err != nil {
			return nil, err
		}
	}
	backupDir := ""
	if d.BackupDir != nil {
		backupDir, err = d.BackupDir()
		if err != nil {
			return nil, err
		}
	}
	return skills.Install(o.manifestPath, skills.InstallRequest{
		ProtectedSources: protectedSourceDirs(d, o.source),
		BackupDir:        backupDir,
		Source:           o.source,
		AgentRoots:       roots,
		Files:            o.files,
		Force:            o.force,
		Mode:             o.mode,
		SwitchMode:       o.switchMode,

		AllowLinkedMarker: o.linkedMarker,
	})
}

// dedupe drops repeated problems, keeping first-seen order. Both sides of a
// clash report the same line.
func dedupe(problems []string) []string {
	seen := map[string]bool{}
	var kept []string
	for _, p := range problems {
		if p != "" && !seen[p] {
			seen[p] = true
			kept = append(kept, p)
		}
	}
	return kept
}

// Refresh reinstalls gx's skill bundle the way it was last installed:
// dev symlinks from the same checkout, else managed copies (also when it was
// never installed). It never forces and never fails its caller: a problem is
// printed and recorded for the server to show, and a clean install clears
// the record.
func Refresh(d Deps, out io.Writer) error {
	problems := []string{refreshProblem(d, out), refreshClaudeAgentsProblem(d, out)}
	problems = append(problems, syncSources(d, skills.NewForcePolicy(), out)...)
	problem := joinProblems(problems)
	if problem != "" {
		fmt.Fprintf(out, "warning: skills: %s\n", problem)
	}
	path, err := d.StatusPath()
	if err == nil {
		err = skills.WriteProblem(path, problem)
	}
	if err != nil {
		fmt.Fprintf(out, "warning: record skill install result: %v\n", err)
	}
	if problem != "" {
		return errors.New(problem)
	}
	return nil
}

func joinProblems(problems []string) string {
	return strings.Join(dedupe(problems), "; ")
}

func refreshProblem(d Deps, out io.Writer) string {
	manifestPath, err := d.ManifestPath()
	if err != nil {
		return err.Error()
	}
	m, err := skills.Load(manifestPath)
	if err != nil && !errors.Is(err, skills.ErrNotExist) {
		return err.Error()
	}

	fix := "run `gx skills install --force <path>` or `--force-all`"
	source, mode := skills.BundleSource, skills.ModeManagedCopy
	var sources []skills.SourceFile
	if root, ok := skills.DevRoot(m); ok {
		if _, err := os.Stat(root); err != nil {
			return fmt.Sprintf("dev checkout %s is gone, skills left as they are; run `gx skills install`, or `gx skills install --dev` from a checkout", root)
		}
		if sources, err = skills.DevSourceFiles(root); err != nil {
			return err.Error()
		}
		fix = "run `gx skills install --dev --force <path>` or `--force-all` from " + root
		source, mode = skills.DevSourcePrefix+root, skills.ModeSymlink
	} else {
		tmpDir, err := os.MkdirTemp("", "gx-skills-bundle-*")
		if err != nil {
			return fmt.Sprintf("create scratch dir for bundle extraction: %v", err)
		}
		defer os.RemoveAll(tmpDir)
		if sources, err = skills.ExtractBundle(tmpDir); err != nil {
			return err.Error()
		}
	}

	targets, err := installSkillTargets(d, skills.NewForcePolicy(), source, sources, mode)
	if err != nil {
		return installProblem(targets, err, fix)
	}
	printSkillsBackup(out, targets)
	fmt.Fprintf(out, "skills: %s\n", summarizeTargets(targets))
	warnCodexHomeDuplicates(d, out, sources)
	return ""
}

// warnCodexHomeDuplicates prints a warning for each gx skill that also sits
// under $CODEX_HOME/skills. It is informational only: it never fails the
// install, never deletes, and is not recorded as a server problem.
func warnCodexHomeDuplicates(d Deps, out io.Writer, sources []skills.SourceFile) {
	if d.CodexHome == nil {
		return
	}
	for _, path := range skills.CodexHomeDuplicates(d.CodexHome(), sources) {
		fmt.Fprintf(out, "warning: skills: %s duplicates a gx skill installed under ~/.agents/skills; Codex would find the skill twice\n", path)
	}
}

// installProblem describes a failed install, naming its conflicted paths and
// fix, the hint that resolves them.
func installProblem(targets []skills.Target, err error, fix string) string {
	var conflictErr *skills.ConflictError
	if !errors.As(err, &conflictErr) {
		return fmt.Sprintf("%v; %s", err, fix)
	}
	var paths []string
	for _, t := range targets {
		if t.Status == skills.StatusConflicted {
			paths = append(paths, t.RootRelPath())
		}
	}
	return fmt.Sprintf("install refused, %d path(s) have local changes or content gx did not install: %s; %s",
		len(paths), strings.Join(paths, ", "), fix)
}

// summarizeTargets counts a clean install's targets by status, e.g.
// "2 installed, 1 updated", or "up to date" when nothing changed.
func summarizeTargets(targets []skills.Target) string {
	counts := map[skills.TargetStatus]int{}
	for _, t := range targets {
		counts[t.Status]++
	}
	var parts []string
	for _, s := range []skills.TargetStatus{skills.StatusInstalled, skills.StatusUpdated} {
		if n := counts[s]; n > 0 {
			parts = append(parts, fmt.Sprintf("%d %s", n, s))
		}
	}
	if len(parts) == 0 {
		return "up to date"
	}
	return strings.Join(parts, ", ")
}

// runSkillsUninstall removes gx's canonical skill bundle's manifest-owned
// files, reporting each target as removed or conflicted (preserved because
// it's locally modified and force didn't authorize its removal). Uninstall
// never aborts on conflict, so the targets it returns always match what
// actually happened.
func runSkillsUninstall(d Deps, force []string, out io.Writer) error {
	manifestPath, err := d.ManifestPath()
	if err != nil {
		return err
	}
	bundleErr := uninstallManifest(d, manifestPath, "gx's skill bundle", force, out)
	return errors.Join(bundleErr, uninstallClaudeAgents(d, force, out))
}

func uninstallManifest(d Deps, manifestPath, what string, force []string, out io.Writer) error {
	backupDir := ""
	if d.BackupDir != nil {
		var err error
		backupDir, err = d.BackupDir()
		if err != nil {
			return err
		}
	}
	targets, err := skills.Uninstall(manifestPath, skills.NewForcePolicy(force...), skills.UninstallOptions{BackupDir: backupDir})
	if errors.Is(err, skills.ErrNotExist) {
		fmt.Fprintf(out, "%s is not installed\n", what)
		return nil
	}
	if err != nil {
		return err
	}
	printTargetReport(out, targets, true)
	return nil
}

// printTargetReport prints one line per target. When committed is false, an
// install was aborted by a conflict (skills.Install writes nothing at all in
// that case), so every non-conflicted target is downgraded to "skipped" to
// match what the filesystem actually shows.
func printTargetReport(out io.Writer, targets []skills.Target, committed bool) {
	printSkillsBackup(out, targets)
	for _, t := range targets {
		status := t.Status
		if !committed && status != skills.StatusConflicted {
			status = skills.StatusSkipped
		}
		fmt.Fprintf(out, "%-10s %s\n", status, t.RootRelPath())
	}
}

// holdsBackups reports whether dir holds a copy of something. Every install
// writes its paths.json recovery index there, even when it copied nothing.
func holdsBackups(dir string) bool {
	// A missing or unreadable dir reads as no entries.
	entries, _ := os.ReadDir(dir)
	return slices.ContainsFunc(entries, func(e os.DirEntry) bool { return e.Name() != "paths.json" })
}

func printSkillsBackup(out io.Writer, targets []skills.Target) {
	for _, t := range targets {
		if holdsBackups(t.BackupDir) {
			fmt.Fprintf(out, "skills backups: %s\n", t.BackupDir)
			return
		}
	}
}

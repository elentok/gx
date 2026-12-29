package config

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"slices"

	"github.com/elentok/gx/config/registry"
)

// ProjectFileName is the file that makes a ticket-store directory a project.
const ProjectFileName = "project.json"

// TicketStoreConfig locates the global ticket store.
type TicketStoreConfig struct {
	Path string `json:"path"`
	// CommitDebounce is the quiet period, in seconds, the store commit loop
	// waits after a change before committing.
	CommitDebounce int `json:"commit-debounce"`
	// PushRemote is a git remote of the store pushed to after each commit,
	// best effort. Empty means no push.
	PushRemote string `json:"push-remote"`
}

// DocsStoreConfig configures the git repo of the docs folder. Its path is
// DocsDir, which has no setting, and it commits on the ticket store's debounce.
type DocsStoreConfig struct {
	// PushRemote is a git remote of the docs repo pushed to after each commit,
	// best effort. Empty means no push.
	PushRemote string `json:"push-remote"`
}

// DefaultCommitDebounceSeconds is ticket-store.commit-debounce's default.
const DefaultCommitDebounceSeconds = 60

// DefaultTicketStoreConfig puts the store at <data dir>/tickets. If the data
// dir can't be resolved the path is left empty and callers must refuse.
func DefaultTicketStoreConfig() TicketStoreConfig { return ticketStoreConfigWith(DataDir) }

func ticketStoreConfigWith(dataDir func() (string, error)) TicketStoreConfig {
	cfg := TicketStoreConfig{CommitDebounce: DefaultCommitDebounceSeconds}
	if dir, err := dataDir(); err == nil {
		cfg.Path = filepath.Join(dir, "tickets")
	}
	return cfg
}

const ProjectSchemaURL = "https://raw.githubusercontent.com/elentok/gx/main/docs/project-schema.json"

// ProjectFile is a project's project.json. Pointer fields so an absent key
// stays distinguishable from an empty value; omitempty so an absent key is
// written absent, not as a null the schema rejects.
type ProjectFile struct {
	Schema *string `json:"$schema,omitempty"`
	Name   *string `json:"name,omitempty"`
	Repo   *string `json:"repo,omitempty"`
	// VCS is "none" for a repo-less project (the built-in scratch project).
	VCS *string `json:"vcs,omitempty"`

	// The rest are the whitelisted overrides layered over config.json; see
	// project_overrides.go.
	Trunk       *string       `json:"trunk,omitempty"`
	Landing     *string       `json:"landing,omitempty"`
	AutoFFMerge *bool         `json:"auto-ff-merge,omitempty"`
	Delivery    *string       `json:"delivery,omitempty"`
	AutoPR      *bool         `json:"auto-pr,omitempty"`
	MaxAgents   *int          `json:"max-agents,omitempty"`
	Agents      *AgentsConfig `json:"agents,omitempty"`
	Skills      *SkillsConfig `json:"skills,omitempty"`
	// PromptNotes holds pointers: an empty note is "no notes for this project",
	// which differs from an absent key (keep the global notes).
	PromptNotes *struct {
		PRText *string `json:"pr-text,omitempty"`
	} `json:"prompt-notes,omitempty"`
	Notifications *NotificationsConfig `json:"notifications,omitempty"`
	// Evolve false opts the project out of evolve; absent or true follows the
	// global mode.
	Evolve *bool `json:"evolve,omitempty"`
	// Checks is the `gx check` config, kept raw so config does not import the
	// check package; check.ParseConfig validates it.
	Checks json.RawMessage `json:"checks,omitempty"`
	// AffectedVerify is "full" or "affected"; check.EffectiveAffectedVerify
	// layers it over the check config's value.
	AffectedVerify *string `json:"affected-verify,omitempty"`
	ExecutionQueue *struct {
		MaxAgentsPerEpic *int `json:"max-agents-per-epic,omitempty"`
		MaxOneOffAgents  *int `json:"max-one-off-agents,omitempty"`
	} `json:"execution-queue,omitempty"`
	FixBatch *struct {
		MaxFollowUps   *int `json:"max-follow-ups,omitempty"`
		MaxWorkTokens  *int `json:"max-work-tokens,omitempty"`
		MaxEpicTickets *int `json:"max-epic-tickets,omitempty"`
	} `json:"fix-batch,omitempty"`
	DiskSpace *struct {
		// CleanupCommand is a pointer to a slice so an empty list (cleanup off
		// for this project) differs from an absent key (keep the global command).
		CleanupCommand *[]string `json:"cleanup-command,omitempty"`
	} `json:"disk-space,omitempty"`
}

// LandingOnLanded is the landing policy where a blocker releases its dependents
// once it has landed on trunk. It is the default.
const LandingOnLanded = "on-landed"

// LandingOnDone is the landing policy where a blocker releases its dependents
// once it is done, before it lands; they base on the blocker's branch.
const LandingOnDone = "on-done"

// LandingPolicy is the project's landing policy; absent, empty or unknown
// means the default.
func (pf ProjectFile) LandingPolicy() string {
	if pf.DeliveryIsPR() {
		return LandingOnLanded
	}
	if pf.Landing != nil && *pf.Landing == LandingOnDone {
		return LandingOnDone
	}
	return LandingOnLanded
}

// DeliveryPR is the delivery value where finished epics go out as pull
// requests; absent, empty or unknown delivery is merge.
const DeliveryPR = "pr"

// DeliveryIsPR reports whether the project delivers epics as pull requests.
func (pf ProjectFile) DeliveryIsPR() bool {
	return pf.Delivery != nil && *pf.Delivery == DeliveryPR
}

// AutoPREnabled reports whether the project opted in to opening the pull
// request automatically.
func (pf ProjectFile) AutoPREnabled() bool {
	return pf.AutoPR != nil && *pf.AutoPR
}

// AutoFFMergeEnabled reports whether the project opted in to the server
// fast-forwarding a finished epic onto its target. Absent means off.
func (pf ProjectFile) AutoFFMergeEnabled() bool {
	return pf.AutoFFMerge != nil && *pf.AutoFFMerge
}

// VCSNone is the project.json vcs value for a project with no repository.
const VCSNone = "none"

// HasRepo reports whether the project registers a repository. It says nothing
// about whether that repository can still be opened.
func (pf ProjectFile) HasRepo() bool {
	return pf.Repo != nil && (pf.VCS == nil || *pf.VCS != VCSNone)
}

// ReadProjectFile reads <projectDir>/project.json.
func ReadProjectFile(projectDir string) (ProjectFile, error) {
	path := filepath.Join(projectDir, ProjectFileName)
	var pf ProjectFile
	data, err := readProjectBytes(path)
	if err != nil {
		return pf, err
	}
	pf, err = ParseProjectFile(data)
	if err != nil {
		return pf, fmt.Errorf("%s: %w", path, err)
	}
	return pf, nil
}

// ParseProjectFile is the project.json loader: key whitelist and types only.
// Unknown enum values load and fall back to defaults, so one typo cannot make
// a project — or a store scan over every project — unreadable.
func ParseProjectFile(data []byte) (ProjectFile, error) {
	var pf ProjectFile
	if err := checkProjectKeys(data); err != nil {
		return pf, err
	}
	if err := json.Unmarshal(data, &pf); err != nil {
		return pf, fmt.Errorf("parse: %w", err)
	}
	return pf, nil
}

// ValidateProjectFile is the stricter check a person's edit must pass.
func ValidateProjectFile(pf ProjectFile) error {
	if pf.VCS != nil && *pf.VCS != VCSNone {
		return fmt.Errorf("vcs: %q is not allowed (want %q or absent)", *pf.VCS, VCSNone)
	}
	if pf.Landing != nil && *pf.Landing != "" && *pf.Landing != LandingOnLanded && *pf.Landing != LandingOnDone {
		return fmt.Errorf("landing: %q is not allowed (want %q or %q)", *pf.Landing, LandingOnLanded, LandingOnDone)
	}
	if pf.Delivery != nil && *pf.Delivery != "" && *pf.Delivery != "merge" && *pf.Delivery != DeliveryPR {
		return fmt.Errorf("delivery: %q is not allowed (want %q or %q)", *pf.Delivery, "merge", DeliveryPR)
	}
	if pf.AffectedVerify != nil && !slices.Contains(registry.AffectedVerifyChoices, *pf.AffectedVerify) {
		return fmt.Errorf("affected-verify: %q is not allowed (want %q or %q)", *pf.AffectedVerify, "full", "affected")
	}
	if pf.Agents != nil {
		if err := validateDefaultHarness(pf.Agents.DefaultHarness); err != nil {
			return err
		}
	}
	return nil
}

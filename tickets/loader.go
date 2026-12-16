package tickets

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/elentok/gx/tickets/schema"
	sliceslist "github.com/elentok/gx/tickets/slices"
	"gopkg.in/yaml.v3"
)

var ticketFilenameRe = regexp.MustCompile(`^(\d+)([[:alpha:]]?\d*)-(.+)\.md$`)

// Load reads a `.scratch/` directory from real disk into its epics/tickets.
// A missing directory is not an error: it returns a nil/empty slice, which
// renders the same empty state as a present-but-empty `.scratch/`. Any
// dot-prefixed directory (e.g. `.archive`) is excluded from the result.
func Load(scratchDir string) ([]Epic, error) {
	return LoadEpicsWith(scratchDir, LoadEpic)
}

// LoadEpicsWith runs load on each epic directory in scratchDir and returns the
// results in directory order. load runs concurrently.
func LoadEpicsWith(scratchDir string, load func(scratchDir, name string) Epic) ([]Epic, error) {
	entries, err := os.ReadDir(scratchDir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}

	var names []string
	for _, entry := range entries {
		if entry.IsDir() && !strings.HasPrefix(entry.Name(), ".") {
			names = append(names, entry.Name())
		}
	}
	// The scan is bound by file syscalls, so epics load in parallel; each
	// goroutine fills its own slot to keep the directory order.
	if len(names) == 0 {
		return nil, nil
	}
	epics := make([]Epic, len(names))
	var wg sync.WaitGroup
	sem := make(chan struct{}, loadEpicWorkers)
	for i, name := range names {
		wg.Add(1)
		sem <- struct{}{}
		go func() {
			defer wg.Done()
			epics[i] = load(scratchDir, name)
			<-sem
		}()
	}
	wg.Wait()
	ix := SliceIndex(epics, nil)
	for i, e := range epics {
		epics[i].ListedBranch = ix.ListedBranch(e.Name)
	}
	return epics, nil
}

const loadEpicWorkers = 8

// LoadEpicAt loads the one epic at epicPath, tickets included.
func LoadEpicAt(epicPath string) Epic {
	return LoadEpic(filepath.Dir(epicPath), filepath.Base(epicPath))
}

func LoadEpic(scratchDir, name string) Epic {
	epicPath := filepath.Join(scratchDir, name)
	epic := Epic{Name: name, Path: epicPath, cache: &epicCache{}}
	_ = loadEpicTicketMD(&epic)
	epic.Planned, epic.PlannedErr = sliceslist.LoadPlanned(epicPath, epic.IsMap, false)

	loaded, err := loadIssueFiles(filepath.Join(epicPath, "issues"), epic.IsMap)
	if err != nil {
		return epic
	}
	epic.Tickets = loaded

	epic.quarantineInvalidParents()
	epic.flagDanglingBlockers()

	return epic
}

// loadIssueFiles loads every ticket file in issuesDir, with no checks across
// tickets.
func loadIssueFiles(issuesDir string, isMap bool) ([]Ticket, error) {
	entries, err := os.ReadDir(issuesDir)
	if err != nil {
		return nil, err
	}
	var loaded []Ticket
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		number, identifier, title, ok := ParseTicketFilename(entry.Name())
		if !ok {
			continue
		}
		ticketPath := filepath.Join(issuesDir, entry.Name())
		loaded = append(loaded, loadTicketCached(ticketPath, number, identifier, title, isMap))
	}
	return loaded, nil
}

var (
	ticketCache = NewStatCache(cloneTicket)
	// readTicketFile is a seam so tests can count real reads.
	readTicketFile = os.ReadFile
)

// loadTicketCached returns the parsed ticket at path through ticketCache.
func loadTicketCached(path string, number int, identifier, title string, isMap bool) Ticket {
	return ticketCache.Get(path, func() Ticket {
		return loadTicketFile(path, number, identifier, title, isMap)
	})
}

// SumBytes fingerprints a ticket file's bytes.
func SumBytes(data []byte) string {
	h := sha256.Sum256(data)
	return hex.EncodeToString(h[:])
}

func cloneTicket(t Ticket) Ticket {
	t.BlockedBy = slices.Clone(t.BlockedBy)
	t.Mutes = slices.Clone(t.Mutes)
	if t.Parent != nil {
		p := *t.Parent
		t.Parent = &p
	}
	return t
}

func loadTicketFile(ticketPath string, number int, identifier, title string, isMap bool) Ticket {
	ticket := Ticket{
		Number:     number,
		Identifier: identifier,
		Title:      title,
		Path:       ticketPath,
	}

	raw, err := readTicketFile(ticketPath)
	if err != nil {
		ticket.ReadErr = err.Error()
		return ticket
	}

	ticket.Sum = SumBytes(raw)

	parse := schema.ParseTicketFromRaw
	if isMap {
		parse = schema.ParseTicketFromRawUnshimmed
	}
	parsed, err := parse(string(raw), ticketPath)
	if err != nil {
		ticket.ReadErr = err.Error()
		return ticket
	}

	ticket.Type = string(parsed.Type)
	ticket.BlockedBy = IDsToStrings(parsed.BlockedBy)
	ticket.Parent = IDToStringPtr(parsed.Parent)
	ticket.Status = string(parsed.Status)
	ticket.Body = schema.ParseBody(string(raw))
	if heading := headingTitle(ticket.Body, identifier); heading != "" {
		ticket.Title = heading
	}
	ticket.ActualContextWindow = parsed.ActualContextWindow
	ticket.PrefixTokens = parsed.PrefixTokens
	ticket.ExpectedContextWindow = parsed.ExpectedContextWindow
	ticket.ElapsedTime = parsed.ElapsedTime
	ticket.ActualCost = parsed.ActualCost
	ticket.ModelCosts = parsed.ModelCosts
	ticket.Compactions = parsed.Compactions
	ticket.Commitless = parsed.IsCommitless()
	ticket.Category = string(parsed.Category)
	ticket.ExportedAt = parsed.ExportedAt
	ticket.CompletedAt = parsed.CompletedAt
	ticket.CreatedAt = parsed.CreatedAt
	ticket.OriginalAddress = parsed.OriginalAddress
	ticket.CancelledAt = parsed.CancelledAt
	ticket.SourceEpics, ticket.JudgeResult = parsed.SourceEpics, parsed.JudgeResult
	ticket.PlainEstimate, ticket.JudgeHarness = parsed.PlainEstimate, parsed.JudgeHarness
	ticket.TotalTokens = parsed.TotalTokens
	ticket.HadCodex = parsed.HadCodex
	ticket.Friction = parsed.Friction
	ticket.Launch = parsed.Launch
	ticket.ClaimedAt = parsed.ClaimedAt
	ticket.DoneAt = parsed.DoneAt
	ticket.Notify = parsed.Notify
	ticket.Manual = parsed.Manual
	ticket.NoRecover, ticket.SkipJudgePace = parsed.NoRecover, parsed.SkipJudgePace
	ticket.Unique, ticket.ScheduledFor = parsed.Unique, parsed.ScheduledFor
	ticket.Agent = parsed.Agent
	ticket.ModelRan = parsed.ModelRan
	ticket.ModelExpected = parsed.ModelExpected
	ticket.LongTicketTurns = parsed.LongTicketTurns
	ticket.PauseReason = parsed.PauseReason
	ticket.Mutes = parsed.Mutes
	ticket.Base = parsed.Base
	ticket.ResolvedBase = parsed.ResolvedBase
	return ticket
}

// TicketTitle returns the Title the loader gives the ticket at ticketPath: its
// first heading, else the humanized file name slug. It returns "" when the file
// cannot be read, so callers can tell a missing ticket from an untitled one.
func TicketTitle(ticketPath string) string {
	raw, err := readTicketFile(ticketPath)
	if err != nil {
		return ""
	}
	_, identifier, title, _ := ParseTicketFilename(filepath.Base(ticketPath))
	if heading := headingTitle(schema.ParseBody(string(raw)), identifier); heading != "" {
		return heading
	}
	return title
}

// BodyTitle is the heading title of body for the ticket with identifier, "" when
// it has none (the loader then falls back to the file name slug).
func BodyTitle(body, identifier string) string { return headingTitle(body, identifier) }

// ParseTicketFilename splits a "NN[suffix]-<slug>.md" filename into its
// numeric sort key, full identifier, and a humanized title. The optional
// suffix supports wayfinder's split tickets (for example 10a) and, one
// level deeper, a numeric child of a lettered split (10b1) — see
// ticketmove.NextTicketID.
func ParseTicketFilename(filename string) (number int, identifier, title string, ok bool) {
	m := ticketFilenameRe.FindStringSubmatch(filename)
	if m == nil {
		return 0, "", "", false
	}
	number, err := strconv.Atoi(m[1])
	if err != nil {
		return 0, "", "", false
	}
	identifier = m[1] + m[2]
	return number, identifier, humanizeSlug(m[3]), true
}

// headingTitle returns body's first `# ` heading, without a leading
// "<identifier> — " prefix. It returns "" when there is no heading or the
// heading is only the identifier, so the caller keeps the slug title — the
// slug is lowercase and loses acronyms ("Os notifier"), the heading doesn't.
// Lines inside code fences are skipped: a shell comment is not a heading.
func headingTitle(body, identifier string) string {
	inFence := false
	for line := range strings.Lines(body) {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "```") || strings.HasPrefix(line, "~~~") {
			inFence = !inFence
			continue
		}
		if inFence || !strings.HasPrefix(line, "# ") {
			continue
		}
		heading := strings.TrimSpace(line[2:])
		if rest, ok := cutIDPrefix(heading, identifier); ok {
			heading = strings.TrimSpace(strings.TrimLeft(strings.TrimSpace(rest), "—–-:"))
		}
		return heading
	}
	return ""
}

// cutIDPrefix cuts identifier off the start of heading, ignoring leading
// zeros on either side ("1 — X" on ticket 01). It only cuts at a word
// boundary, so "07b split" on ticket 07 is not an id prefix.
func cutIDPrefix(heading, identifier string) (rest string, ok bool) {
	core := strings.TrimLeft(identifier, "0")
	if core == "" {
		return "", false
	}
	rest, ok = strings.CutPrefix(strings.TrimLeft(heading, "0"), core)
	if !ok || rest == "" {
		return rest, ok
	}
	r, _ := utf8.DecodeRuneInString(rest)
	return rest, unicode.IsSpace(r) || strings.ContainsRune("—–-:", r)
}

func humanizeSlug(slug string) string {
	title := strings.ReplaceAll(slug, "-", " ")
	if title == "" {
		return title
	}
	return strings.ToUpper(title[:1]) + title[1:]
}

// ticketMDYAML is the frontmatter of a top-level ticket's `ticket.md`.
type ticketMDYAML struct {
	Kind        string     `yaml:"kind"`
	Initiative  string     `yaml:"initiative"`
	Milestone   string     `yaml:"milestone"`
	Status      string     `yaml:"status"`
	BlockedBy   []string   `yaml:"blocked_by"`
	Base        string     `yaml:"base"`
	StartedAt   *time.Time `yaml:"started_at"`
	CompletedAt *time.Time `yaml:"completed_at"`
	CreatedAt   *time.Time `yaml:"created_at"`
	MergedAt    *time.Time `yaml:"merged_at"`
	PRNumber    int        `yaml:"pr_number"`
	PRURL       string     `yaml:"pr_url"`
	QueuedAt    *time.Time `yaml:"queued_at"`

	ReadyFollowUps    bool     `yaml:"ready_follow_ups"`
	RemovableBlockers []string `yaml:"removable_blockers"`

	ArchivedAt        *time.Time `yaml:"archived_at"`
	ArchivedWorkspace string     `yaml:"archived_workspace"`
	BranchName        string     `yaml:"branch_name"`
	RangeBase         string     `yaml:"range_base"`
	RangeTip          string     `yaml:"range_tip"`

	DesignStartedAt *time.Time `yaml:"design_started_at"`

	LinesAdded   *int                    `yaml:"lines_added"`
	LinesRemoved *int                    `yaml:"lines_removed"`
	TotalTokens  *int64                  `yaml:"total_tokens"`
	ActualCost   float64                 `yaml:"actual_cost"`
	HadCodex     bool                    `yaml:"had_codex"`
	Friction     *schema.FrictionSummary `yaml:"friction"`
	Launch       []schema.LaunchStamp    `yaml:"launch"`

	MergeBlockKind   string   `yaml:"land_block_kind"`
	MergeBlockReason string   `yaml:"land_block_reason"`
	MergeBlockFiles  []string `yaml:"land_block_files"`

	TrunkFastForwardedAt *time.Time `yaml:"trunk_fast_forwarded_at"`
	TrunkConflictBackup  string     `yaml:"trunk_conflict_backup"`
	TrunkConflictFiles   []string   `yaml:"trunk_conflict_files"`
}

// readEpicFile is a seam so tests can count real entry-file reads.
var readEpicFile = os.ReadFile

func epicEntryPath(epicPath string) string { return filepath.Join(epicPath, "ticket.md") }

// loadEpicTicketMD fills epic from its ticket.md frontmatter. A missing
// ticket.md leaves HasTicketMD false, which ValidateProject reports. It returns
// the error of reading the file; a malformed frontmatter is not one.
func loadEpicTicketMD(epic *Epic) error {
	raw, err := readEpicFile(epicEntryPath(epic.Path))
	if err != nil {
		return err
	}
	epic.HasTicketMD = true
	epic.Body = schema.ParseBody(string(raw))

	fm, ok := schema.FrontmatterYAML(string(raw))
	if !ok {
		return nil
	}
	var wire ticketMDYAML
	if err := yaml.Unmarshal([]byte(fm), &wire); err != nil {
		return nil
	}
	epic.IsMap = wire.Kind == KindMap
	epic.IsBacklog = wire.Kind == KindBacklog
	epic.IsInitiative = wire.Kind == KindInitiative
	epic.Initiative, epic.Milestone = wire.Initiative, wire.Milestone
	epic.Status = wire.Status
	epic.BlockedBy = wire.BlockedBy
	epic.Base = wire.Base
	if wire.StartedAt != nil {
		epic.StartedAt = *wire.StartedAt
	}
	if wire.CompletedAt != nil {
		epic.CompletedAt = *wire.CompletedAt
	}
	if wire.CreatedAt != nil {
		epic.CreatedAt = *wire.CreatedAt
	}
	if wire.MergedAt != nil {
		epic.MergedAt = *wire.MergedAt
	}
	epic.PRNumber, epic.PRURL = wire.PRNumber, wire.PRURL
	epic.ReadyFollowUps, epic.RemovableBlockers = wire.ReadyFollowUps, wire.RemovableBlockers
	if wire.ArchivedAt != nil {
		epic.ArchivedAt = *wire.ArchivedAt
	}
	epic.ArchivedWorkspace, epic.BranchName = wire.ArchivedWorkspace, wire.BranchName
	epic.RangeBase, epic.RangeTip = wire.RangeBase, wire.RangeTip
	if wire.QueuedAt != nil {
		epic.QueuedAt = *wire.QueuedAt
	}
	if wire.DesignStartedAt != nil {
		epic.DesignStartedAt = *wire.DesignStartedAt
	}
	epic.LinesAdded = wire.LinesAdded
	epic.LinesRemoved = wire.LinesRemoved
	epic.TotalTokens = wire.TotalTokens
	epic.ActualCost = wire.ActualCost
	epic.HadCodex = wire.HadCodex
	epic.Friction = wire.Friction
	epic.MergeBlockKind = wire.MergeBlockKind
	epic.MergeBlockReason = wire.MergeBlockReason
	epic.MergeBlockFiles = wire.MergeBlockFiles
	if wire.TrunkFastForwardedAt != nil {
		epic.TrunkFastForwardedAt = *wire.TrunkFastForwardedAt
	}
	epic.TrunkConflictBackup = wire.TrunkConflictBackup
	epic.TrunkConflictFiles = wire.TrunkConflictFiles
	// Roots paused before the kind was stored carry a reason and no kind.
	if epic.MergeBlockKind == "" && epic.MergeBlockReason != "" {
		epic.MergeBlockKind = "needs-rebase"
	}
	loadEpicEvolveFields(epic, fm)
	return nil
}

// loadEpicEvolveFields reads the evolve-related ticket.md keys one at a time
// rather than through ticketMDYAML, so a malformed value is reported under its
// own field name and doesn't hide the rest of the frontmatter.
func loadEpicEvolveFields(epic *Epic, fm string) {
	var nodes map[string]yaml.Node
	if err := yaml.Unmarshal([]byte(fm), &nodes); err != nil {
		return
	}
	decode := func(key string, dst any) {
		node, ok := nodes[key]
		if !ok {
			return
		}
		if err := node.Decode(dst); err != nil {
			epic.FrontmatterErrs = append(epic.FrontmatterErrs, fmt.Sprintf("%s: %v", key, err))
		}
	}
	decode("evolved_at", &epic.EvolvedAt)
	decode("evolve_skipped", &epic.EvolveSkipped)
	decode("evolve_ticket", &epic.EvolveTicket)
	decode("destination_unconfirmed", &epic.DestinationUnconfirmed)
	decode("design_step", &epic.DesignStep)
	decode("design_gx_version", &epic.DesignGxVersion)
	decode("design_step_stats", &epic.DesignStepStats)
	decode("impl_step_stats", &epic.ImplStepStats)
	decode("design_writer_stats", &epic.DesignWriterStats)
	decode("design_faults", &epic.DesignFaults)
	decode("design_build_cost", &epic.DesignBuildCost)
	decode("slices", &epic.Slices)
	// A failed decode leaves a pointer to false: never merge on a guess.
	decode("auto_merge", &epic.AutoMerge)
	if epic.DesignStep != "" {
		if err := CheckDesignStep(epic.DesignStep); err != nil {
			epic.FrontmatterErrs = append(epic.FrontmatterErrs, "design_step: "+err.Error())
		}
	}
}

// IDsToStrings lowers schema.TicketIDs to plain strings for tickets.Ticket's
// BlockedBy field, which predates the schema package and is read directly by
// ralphloop/ui call sites that don't know about schema.TicketID.
func IDsToStrings(ids []schema.TicketID) []string {
	if len(ids) == 0 {
		return nil
	}
	out := make([]string, len(ids))
	for i, id := range ids {
		out[i] = string(id)
	}
	return out
}

// IDToStringPtr lowers an optional schema.TicketID to a plain *string, for
// tickets.Ticket's Parent field (see idsToStrings).
func IDToStringPtr(id *schema.TicketID) *string {
	if id == nil {
		return nil
	}
	s := string(*id)
	return &s
}

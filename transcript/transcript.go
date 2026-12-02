// Package transcript reads Claude Code's own session transcript files
// (~/.claude/projects/<slugified-cwd>/<session-id>.jsonl) to recover
// information the runner doesn't expose, such as current context
// occupancy.
package transcript

import (
	"cmp"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf16"
)

// Usage is a single assistant turn's token accounting, as recorded in a
// transcript line's message.usage.
type Usage struct {
	Model string
	// At is the assistant line's time, zero when it has none or it does not parse.
	At                       time.Time
	InputTokens              int
	OutputTokens             int
	CacheReadInputTokens     int
	CacheCreationInputTokens int
	// The split of CacheCreationInputTokens by cache lifetime, both zero on
	// transcripts written before Claude Code recorded it.
	CacheCreation5mInputTokens int
	CacheCreation1hInputTokens int
}

// Occupancy returns u's current-context-occupancy figure: the input-side
// token fields only (input + cache-read + cache-creation), not output. A
// turn's cache-read total already reflects nearly all prior context reused
// via caching, so this — read from a single turn, never summed across
// turns — is the right proxy for "how much context is this session
// currently holding."
func (u Usage) Occupancy() int {
	return u.InputTokens + u.CacheReadInputTokens + u.CacheCreationInputTokens
}

// Slugify turns an absolute cwd into the directory name Claude Code stores
// that project's transcripts under: every character outside [a-zA-Z0-9]
// becomes "-". A result over maxSlugLen is cut to that length and suffixed
// with "-" and the base-36 absolute value of the 32-bit Java-style hash of cwd.
func Slugify(cwd string) string {
	var b strings.Builder
	for _, r := range cwd {
		if r < 128 && (r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9') {
			b.WriteRune(r)
		} else {
			// One "-" per UTF-16 code unit, as the JS original replaces per unit.
			for range utf16.RuneLen(r) {
				b.WriteByte('-')
			}
		}
	}
	slug := b.String()
	if len(slug) <= maxSlugLen {
		return slug
	}
	var h int32
	for _, u := range utf16.Encode([]rune(cwd)) {
		h = h*31 + int32(u)
	}
	abs := int64(h)
	if abs < 0 {
		abs = -abs
	}
	return slug[:maxSlugLen] + "-" + strconv.FormatInt(abs, 36)
}

const maxSlugLen = 200

// PathIn returns the transcript file path under home for a Claude Code
// session launched in cwd with the given session id (the same UUID as the
// transcript's sessionId
// field and filename).
func PathIn(home, cwd, sessionID string) string {
	return filepath.Join(home, ".claude", "projects", Slugify(cwd), sessionID+".jsonl")
}

// ResolvedPathIn is PathIn for a cwd that may hold symlinks: claude names the
// project directory after the resolved one.
func ResolvedPathIn(home, cwd, sessionID string) string {
	return PathIn(home, resolveCwd(cwd), sessionID)
}

// resolveCwd keeps a cwd that does not resolve, such as a removed one.
func resolveCwd(cwd string) string {
	if resolved, err := filepath.EvalSymlinks(cwd); err == nil {
		return resolved
	}
	return cwd
}

// FindByID searches every project directory under home/.claude/projects for
// a transcript named <sessionID>.jsonl, for a caller that knows a session id
// but not the cwd it was slugified from (Path/PathIn's precondition). It
// returns every match, sorted, rather than the first one found: session ids
// are unique in practice, so more than one match is an anomaly a caller
// should surface, not silently resolve by picking one. A nil slice with a
// nil error means no transcript matched.
func FindByID(home, sessionID string) ([]string, error) {
	return FindByIDIn(filepath.Join(home, ".claude", "projects"), sessionID)
}

// FindByIDIn is FindByID under an explicit projects directory, for a claude
// whose config dir isn't ~/.claude.
func FindByIDIn(projectsDir, sessionID string) ([]string, error) {
	matches, err := filepath.Glob(filepath.Join(projectsDir, "*", sessionID+".jsonl"))
	if err != nil {
		return nil, err
	}
	sort.Strings(matches)
	return matches, nil
}

// Locator finds one session's transcript with a direct stat of
// <projectsDir>/<slug(cwd)>/<id>.jsonl, falling back to the all-directories
// glob at most once per GlobEvery, and remembers a path once found.
type Locator struct {
	ProjectsDir string
	Cwd         string
	SessionID   string
	// GlobEvery spaces the fallback glob; zero means a second.
	GlobEvery time.Duration
	// Now and Glob are test seams; nil means time.Now and FindByIDIn.
	Now  func() time.Time
	Glob func(projectsDir, sessionID string) ([]string, error)

	found    string
	lastGlob time.Time
	direct   string
	directOK bool
}

// Find returns the transcript path; ok is false while there is none, or while
// the glob matches more than one file (an anomaly).
func (l *Locator) Find() (string, bool, error) {
	if l.found != "" {
		return l.found, true, nil
	}
	if !l.directOK {
		l.directOK = true
		l.direct = filepath.Join(l.ProjectsDir, Slugify(resolveCwd(l.Cwd)), l.SessionID+".jsonl")
	}
	if _, err := os.Stat(l.direct); err == nil {
		l.found = l.direct
		return l.found, true, nil
	}
	now, glob := time.Now, FindByIDIn
	if l.Now != nil {
		now = l.Now
	}
	if l.Glob != nil {
		glob = l.Glob
	}
	every := cmp.Or(l.GlobEvery, time.Second)
	if t := now(); !l.lastGlob.IsZero() && t.Sub(l.lastGlob) < every {
		return "", false, nil
	} else {
		l.lastGlob = t
	}
	paths, err := glob(l.ProjectsDir, l.SessionID)
	if err != nil || len(paths) != 1 {
		return "", false, err
	}
	l.found = paths[0]
	return l.found, true, nil
}

// Resolve returns path when it exists. Otherwise it looks for the same
// session id under the sibling project directories (the launcher may have
// slugified a different cwd than the caller) and returns the newest match.
// With no match it returns path unchanged, so the caller's open reports the
// original missing file.
func Resolve(path string) string {
	if _, err := os.Stat(path); err == nil {
		return path
	}
	id := strings.TrimSuffix(filepath.Base(path), ".jsonl")
	matches, err := FindByIDIn(filepath.Dir(filepath.Dir(path)), id)
	if err != nil || len(matches) == 0 {
		return path
	}
	newest, newestTime := path, time.Time{}
	for _, m := range matches {
		if fi, err := os.Stat(m); err == nil && fi.ModTime().After(newestTime) {
			newest, newestTime = m, fi.ModTime()
		}
	}
	return newest
}

// transcriptLine is the subset of a transcript JSONL line this package
// reads: the assistant-turn usage fields, a system-line's compaction-boundary
// marker, plus the line's own timestamp (used by ReadAll to compute a
// session's wall-clock duration).
type transcriptLine struct {
	Type      string `json:"type"`
	Subtype   string `json:"subtype"`
	Timestamp string `json:"timestamp"`
	Message   struct {
		ID    string `json:"id"`
		Model string `json:"model"`
		Usage struct {
			InputTokens              int `json:"input_tokens"`
			OutputTokens             int `json:"output_tokens"`
			CacheReadInputTokens     int `json:"cache_read_input_tokens"`
			CacheCreationInputTokens int `json:"cache_creation_input_tokens"`
			CacheCreation            struct {
				Ephemeral5mInputTokens int `json:"ephemeral_5m_input_tokens"`
				Ephemeral1hInputTokens int `json:"ephemeral_1h_input_tokens"`
			} `json:"cache_creation"`
		} `json:"usage"`
	} `json:"message"`
	CompactMetadata struct {
		Trigger string `json:"trigger"`
	} `json:"compactMetadata"`
}

// compactBoundarySubtype is the subtype value Claude Code writes on the
// type:"system" line it appends whenever a compaction happens (see
// .scratch/ralph-tickets-visibility/issues/04-compaction-detection-research.md),
// whether triggered by an explicit "/compact" or fired automatically on its
// own context ceiling.
const compactBoundarySubtype = "compact_boundary"

// initialTailBytes is how much of a transcript's tail LastAssistantUsage
// reads on its first pass. It doubles on each subsequent pass (still
// anchored to EOF) until it either finds an assistant line or has covered
// the whole file, so a poll tick against a long-running session's
// transcript stays cheap: the common case (the last line already is an
// assistant turn) is satisfied by a single small read from the end, never a
// full-file scan.
const initialTailBytes = 64 * 1024

// LastAssistantUsage returns the last `type: "assistant"` line's usage in
// the transcript at path, or ok=false if the file has no such line yet (or
// doesn't exist at all — e.g. the agent hasn't written its first turn out
// yet). Malformed lines are skipped rather than failing the read.
func LastAssistantUsage(path string) (Usage, bool, error) {
	newest, _, found, _, err := scanAssistantUsage(path, func(Usage) bool { return true })
	if err != nil || !found {
		return Usage{}, false, err
	}
	return newest, true, nil
}

// scanAssistantUsage walks assistant lines from the newest backwards and stops
// at the first whose usage satisfies stop. newest is the newest assistant
// line's usage; stopped is the usage that satisfied stop (stoppedOK reports
// whether one did). found=false means no assistant line at all.
func scanAssistantUsage(path string, stop func(Usage) bool) (newest, stopped Usage, found, stoppedOK bool, err error) {
	err = tailScan(path, func(lines []string) bool {
		found, stoppedOK = false, false
		for _, raw := range slices.Backward(lines) {
			entry, ok := parseLine(raw)
			if !ok || entry.Type != "assistant" {
				continue
			}
			u := usageFromLine(entry)
			if !found {
				newest, found = u, true
			}
			if stop(u) {
				stopped, stoppedOK = u, true
				return true
			}
		}
		return false
	})
	return newest, stopped, found, stoppedOK, err
}

// LastAssistantReading is the newest assistant line's Model with the usage of
// the newest assistant line that has any occupancy. Claude Code writes
// synthetic assistant lines with zero usage; those must not read as an empty
// context. ok=false means no assistant line at all; a transcript whose
// assistant lines all have zero occupancy returns the newest one's usage, with
// Occupancy() of zero.
func LastAssistantReading(path string) (Usage, bool, error) {
	newest, reading, found, nonzero, err := scanAssistantUsage(path, func(u Usage) bool { return u.Occupancy() > 0 })
	if err != nil || !found {
		return Usage{}, false, err
	}
	if nonzero {
		reading.Model, reading.At = newest.Model, newest.At
		return reading, true, nil
	}
	return newest, true, nil
}

// tailScan hands visit the tail of the transcript at path, split into lines
// in file order, starting from a small window anchored at EOF and doubling
// it (still anchored at EOF) until visit reports it has its answer or the
// window covers the whole file. Each pass re-presents everything the
// previous one saw, so a visit that needs to reason about several lines'
// relative order can simply recompute from scratch. A missing file yields no
// passes at all, leaving the caller's state untouched — every reader here
// treats "not written yet" the same as "nothing found".
func tailScan(path string, visit func(lines []string) bool) error {
	f, err := os.Open(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	defer f.Close()

	info, err := f.Stat()
	if err != nil {
		return err
	}
	size := info.Size()

	for readSize := int64(initialTailBytes); ; readSize *= 2 {
		atStart := readSize >= size
		if atStart {
			readSize = size
		}
		offset := size - readSize

		buf := make([]byte, readSize)
		if _, err := f.ReadAt(buf, offset); err != nil {
			return err
		}

		lines := strings.Split(string(buf), "\n")
		// Unless this read reached byte 0 of the file, lines[0] is a
		// truncated continuation of a line that started before offset —
		// skip it rather than risk parsing a partial line as valid JSON.
		if !atStart {
			lines = lines[1:]
		}
		if visit(lines) || atStart {
			return nil
		}
	}
}

// parseLine parses one raw transcript line, reporting ok=false for blank or
// malformed lines so callers can skip them rather than fail the read.
func parseLine(raw string) (transcriptLine, bool) {
	line := strings.TrimSpace(raw)
	if line == "" {
		return transcriptLine{}, false
	}
	var entry transcriptLine
	if err := json.Unmarshal([]byte(line), &entry); err != nil {
		return transcriptLine{}, false
	}
	return entry, true
}

func usageFromLine(line transcriptLine) Usage {
	at, _ := time.Parse(time.RFC3339Nano, line.Timestamp)
	return Usage{
		Model:                      line.Message.Model,
		At:                         at,
		InputTokens:                line.Message.Usage.InputTokens,
		OutputTokens:               line.Message.Usage.OutputTokens,
		CacheReadInputTokens:       line.Message.Usage.CacheReadInputTokens,
		CacheCreationInputTokens:   line.Message.Usage.CacheCreationInputTokens,
		CacheCreation5mInputTokens: line.Message.Usage.CacheCreation.Ephemeral5mInputTokens,
		CacheCreation1hInputTokens: line.Message.Usage.CacheCreation.Ephemeral1hInputTokens,
	}
}

// LastAssistantOccupancyIn combines PathIn and LastAssistantUsage: it returns
// the current context occupancy for the session launched in cwd, or ok=false
// if no assistant turn has landed in its transcript yet.
func LastAssistantOccupancyIn(home, cwd, sessionID string) (occupancy int, ok bool, err error) {
	path := PathIn(home, cwd, sessionID)
	// A session that started in another directory (the bare repo) and moved
	// into the checkout is stored under the folder it started in.
	usage, ok, err := LastAssistantUsage(Resolve(path))
	if err != nil || !ok {
		return 0, ok, err
	}
	return usage.Occupancy(), true, nil
}

// FirstCallOccupancy returns the context of the first model call in the
// transcript at path, skipping Claude Code's synthetic zero-usage assistant
// lines. ok is false if the file doesn't exist or has no such call yet.
func FirstCallOccupancy(path string) (occupancy int, ok bool, err error) {
	f, err := os.Open(path)
	if err != nil {
		if os.IsNotExist(err) {
			return 0, false, nil
		}
		return 0, false, err
	}
	defer f.Close()

	err = forEachLineUntil(f, func(raw []byte) bool {
		entry, parsed := parseLine(string(raw))
		if !parsed || entry.Type != "assistant" {
			return true
		}
		occupancy = usageFromLine(entry).Occupancy()
		return occupancy == 0
	})
	if err != nil {
		return 0, false, err
	}
	return occupancy, occupancy > 0, nil
}

// FirstCallOccupancyIn is FirstCallOccupancy for the session launched in cwd.
func FirstCallOccupancyIn(home, cwd, sessionID string) (occupancy int, ok bool, err error) {
	return FirstCallOccupancy(Resolve(PathIn(home, cwd, sessionID)))
}

// FirstLineTimestamp returns the timestamp of the first parseable line in
// the transcript at path — a forward scan that stops as soon as one is
// found, unlike ReadAll's whole-file parse, since a caller computing elapsed
// time (time.Now() minus this) only needs the earliest line. ok is false if
// the file doesn't exist yet or has no parseable timestamped line.
func FirstLineTimestamp(path string) (time.Time, bool, error) {
	f, err := os.Open(path)
	if err != nil {
		if os.IsNotExist(err) {
			return time.Time{}, false, nil
		}
		return time.Time{}, false, err
	}
	defer f.Close()

	return firstTimestampIn(f)
}

// firstTimestampIn stops reading at the first line with a parseable timestamp:
// Elapsed calls it on every refresh, so reading the whole transcript would
// cost more as the session grows.
func firstTimestampIn(r io.Reader) (time.Time, bool, error) {
	var first time.Time
	found := false
	scanErr := forEachLineUntil(r, func(lineBytes []byte) bool {
		raw := strings.TrimSpace(string(lineBytes))
		if raw == "" {
			return true
		}
		var entry transcriptLine
		if jsonErr := json.Unmarshal([]byte(raw), &entry); jsonErr != nil {
			return true
		}
		ts, tsErr := time.Parse(time.RFC3339Nano, entry.Timestamp)
		if tsErr != nil {
			return true
		}
		first, found = ts, true
		return false
	})
	if scanErr != nil {
		return time.Time{}, false, scanErr
	}
	return first, found, nil
}

// Elapsed returns time.Now() minus the session's transcript's first-line
// timestamp — the same first-line-to-now approach ralphloop's
// readSessionStats uses for a landed session's elapsed_time, so a
// still-running session's elapsed figure is computed consistently, and
// survives a UI restart mid-iteration (a plain time.Now()-at-start capture
// has no way to recover the iteration's true age after a reattach). ok is
// false if cwd/sessionID is empty or the transcript can't be read yet.
func Elapsed(home, cwd, sessionID string) (time.Duration, bool, error) {
	if cwd == "" || sessionID == "" {
		return 0, false, nil
	}
	start, ok, err := FirstLineTimestamp(PathIn(home, cwd, sessionID))
	if err != nil || !ok {
		return 0, ok, err
	}
	return time.Since(start), true, nil
}

// Line is a single parsed transcript line, timestamped, carrying its
// assistant-turn usage if it has one (the zero Usage otherwise), and its
// compaction-boundary marker if it's a system line reporting one (Subtype
// == "compact_boundary", CompactTrigger "manual" or "auto"). Unlike
// LastAssistantUsage's tail-only read (built for cheap, frequent polling
// against a long-running session), ReadAll parses the whole file, so it's
// meant for one-off aggregate reporting (peak occupancy, total cost, session
// span, compaction count), not the live smart-zone guardrail.
type Line struct {
	Type           string
	Subtype        string
	CompactTrigger string
	Timestamp      time.Time
	Usage          Usage
	// messageID is the API response an assistant line belongs to, if it names one.
	messageID string
}

// MessageID is the API response an assistant line belongs to, empty if it
// names none.
func (l Line) MessageID() string { return l.messageID }

// IsCompactBoundary reports whether l is Claude Code's own marker line for a
// compaction that just happened.
func (l Line) IsCompactBoundary() bool {
	return l.Type == "system" && l.Subtype == compactBoundarySubtype
}

// ReadAll parses the transcript at path in order, one assistant line per API
// response (see keepLastPerMessage), skipping
// lines that are malformed JSON or lack a parseable timestamp (both
// possible on a torn final line from a killed process) rather than failing
// the whole read. The one exception is a compaction boundary, kept with a zero
// Timestamp: an undated boundary is still proof a compaction happened, and
// dropping it would hide a completed compaction from the recovery gate. ok is
// false if the file doesn't exist yet.
func ReadAll(path string) (lines []Line, ok bool, err error) {
	f, err := os.Open(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, false, nil
		}
		return nil, false, err
	}
	defer f.Close()

	scanErr := ForEachLine(f, func(lineBytes []byte) {
		raw := strings.TrimSpace(string(lineBytes))
		if raw == "" {
			return
		}
		var entry transcriptLine
		if jsonErr := json.Unmarshal([]byte(raw), &entry); jsonErr != nil {
			return
		}
		line := Line{
			Type:           entry.Type,
			Subtype:        entry.Subtype,
			CompactTrigger: entry.CompactMetadata.Trigger,
			Usage:          usageFromLine(entry),
		}
		ts, tsErr := time.Parse(time.RFC3339Nano, entry.Timestamp)
		if tsErr != nil && !line.IsCompactBoundary() {
			return
		}
		line.Timestamp = ts
		if line.Type == "assistant" {
			line.messageID = entry.Message.ID
		}
		lines = append(lines, line)
	})
	if scanErr != nil {
		return nil, false, scanErr
	}
	return keepLastPerMessage(lines), true, nil
}

// keepLastPerMessage drops all but the last line of each message id. Claude
// Code writes one assistant line per content block of a response, each carrying
// that response's usage, so summing or counting every line counts it again.
func keepLastPerMessage(lines []Line) []Line {
	last := map[string]int{}
	for i, l := range lines {
		last[l.messageID] = i
	}
	kept := lines[:0]
	for i, l := range lines {
		if l.messageID == "" || last[l.messageID] == i {
			kept = append(kept, l)
		}
	}
	return kept
}

// CountCompactions counts how many of lines are a compaction-boundary marker
// (see Line.IsCompactBoundary) — gx-triggered and Claude Code's own
// auto-compaction both count, since both write the same marker line and
// aren't reliably distinguishable from each other via CompactTrigger alone
// (a human typing "/compact" also lands "manual").
func CountCompactions(lines []Line) int {
	n := 0
	for _, l := range lines {
		if l.IsCompactBoundary() {
			n++
		}
	}
	return n
}

// CountCompactionsAfter counts the compaction-boundary markers in lines that
// were written at or after since. It answers "has a compaction landed since
// I asked for one" for a caller that has no trustworthy count from before the
// ask — a question a total count can't answer, because a count read after the
// boundary already includes it and is indistinguishable from one read before.
//
// since comes from gx's clock and the boundary's timestamp from Claude Code's,
// so the two aren't finely ordered: an equal timestamp counts, and so does an
// undated boundary (zero Timestamp). Both err towards confirming a compaction,
// because the caller's failure mode for a missed one is failing a healthy
// iteration.
func CountCompactionsAfter(lines []Line, since time.Time) int {
	n := 0
	for _, l := range lines {
		if l.IsCompactBoundary() && (l.Timestamp.IsZero() || !l.Timestamp.Before(since)) {
			n++
		}
	}
	return n
}

// Turns is what a launch's assistant turns say about the session: the model of
// the first one and how many there were.
type Turns struct {
	Model string
	Count int
}

// CountTurns counts the assistant lines of lines (one per API response, as
// ReadAll returns them) written at or after since and reports the first one's
// model. A zero since counts every line. An undated
// line counts, as in CountCompactionsAfter: a missed turn is the worse error.
// Sidechain (subagent) lines are not marked on Line, so they count too.
func CountTurns(lines []Line, since time.Time) Turns {
	var t Turns
	for _, l := range lines {
		if l.Type != "assistant" || (!l.Timestamp.IsZero() && l.Timestamp.Before(since)) {
			continue
		}
		if t.Count == 0 {
			t.Model = l.Usage.Model
		}
		t.Count++
	}
	return t
}

// ReadTurns reads the transcript at path and returns CountTurns of it, or
// ok=false when the file is missing or has no assistant line in the launch.
func ReadTurns(path string, since time.Time) (Turns, bool, error) {
	lines, ok, err := ReadAll(path)
	if err != nil || !ok {
		return Turns{}, false, err
	}
	t := CountTurns(lines, since)
	return t, t.Count > 0, nil
}

// Compactions is a convenience wrapper combining PathIn, ReadAll, and
// CountCompactions: it returns how many compaction boundaries the session
// launched in cwd hit, or ok=false if its transcript can't be found yet.
func Compactions(home, cwd, sessionID string) (count int, ok bool, err error) {
	return compactions(home, cwd, sessionID, func(lines []Line) int { return CountCompactions(lines) })
}

// CompactionsAfter is CountCompactionsAfter's equivalent of Compactions.
func CompactionsAfter(home, cwd, sessionID string, since time.Time) (count int, ok bool, err error) {
	return compactions(home, cwd, sessionID, func(lines []Line) int { return CountCompactionsAfter(lines, since) })
}

func compactions(home, cwd, sessionID string, count func([]Line) int) (int, bool, error) {
	lines, ok, err := ReadAll(PathIn(home, cwd, sessionID))
	if err != nil || !ok {
		return 0, ok, err
	}
	return count(lines), true, nil
}

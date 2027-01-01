package ticketlog

import (
	"bytes"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"gopkg.in/yaml.v3"

	"github.com/elentok/gx/tickets/schema"
)

// MaxQuestionSummary is the longest allowed question summary line, in runes.
const MaxQuestionSummary = 120

// Question kinds. A question with no gx-question block is QuestionText.
const (
	QuestionYesNo   = "yes-no"
	QuestionOptions = "options"
	QuestionText    = "text"
	// QuestionMultiSelect is for chat cards only: tickets refuse it.
	QuestionMultiSelect = "multi-select"
)

// ApproveOptionID is the option id of an options question that approves.
const ApproveOptionID = "approve"

const (
	questionFence = "```gx-question"
	minOptions    = 2
	maxOptions    = 6
)

// QuestionOption is one choice of an options question.
type QuestionOption struct {
	ID          string `yaml:"id"`
	Label       string `yaml:"label"`
	Consequence string `yaml:"consequence"`
}

// QuestionLink is a resource the question depends on, such as a mock's URL.
type QuestionLink struct {
	Label string `yaml:"label"`
	URL   string `yaml:"url"`
}

// Question is a parsed "## Question" + "## Handoff" body pair.
type Question struct {
	Summary     string
	Kind        string
	Yes, No     string // yes-no consequences
	Options     []QuestionOption
	Recommended string
	// RecommendedIDs is a multi-select question's recommendation.
	RecommendedIDs []string
	Links          []QuestionLink
	// Difference names one difference of a mock fail ("state | part | property"),
	// Unit one listed mock unit ("state" or "state | part"). At most one is set.
	Difference, Unit string
	// Fork marks the fork-chain question (`fork: chain`). gx refuses a new one;
	// logged ones still read, and their answers unlock nothing.
	Fork bool
	// Detail is the question text after the summary line, without the block.
	Detail  string
	Handoff string
	// Pictures is nil unless the ask stored pictures with the question.
	Pictures *QuestionPictures
}

// QuestionPictures are the mock and build pictures of the screen a question
// asks about.
type QuestionPictures struct {
	Mock  QuestionPicture `json:"mock"`
	Build QuestionPicture `json:"build"`
}

// QuestionPicture is one side: a file name in the epic's picture folder, its
// pixel size, and the boxes (x, y, width, height) to mark on it.
type QuestionPicture struct {
	File   string       `json:"file"`
	Width  int          `json:"width"`
	Height int          `json:"height"`
	Marks  [][4]float64 `json:"marks,omitempty"`
}

// SummaryTooLong reports whether the summary exceeds MaxQuestionSummary. Strict
// parsing already fails on it; lenient callers (the web read, validate) use this.
func (q Question) SummaryTooLong() bool {
	return utf8.RuneCountInString(q.Summary) > MaxQuestionSummary
}

// questionBlock is the YAML wire form of the gx-question block.
type questionBlock struct {
	Type        string           `yaml:"type"`
	Yes         string           `yaml:"yes"`
	No          string           `yaml:"no"`
	Options     []QuestionOption `yaml:"options"`
	Recommended recommendation   `yaml:"recommended"`
	Links       []QuestionLink   `yaml:"links"`
	Difference  string           `yaml:"difference"`
	Unit        string           `yaml:"unit"`
	Fork        string           `yaml:"fork"`
}

// recommendation is `recommended:`: one value, or a list on multi-select.
type recommendation struct {
	one  string
	many []string
}

func (r *recommendation) UnmarshalYAML(n *yaml.Node) error {
	if n.Kind == yaml.SequenceNode {
		return n.Decode(&r.many)
	}
	return n.Decode(&r.one)
}

// ParseQuestionStrict parses body for `gx tickets ask`: any problem with the
// summary or the gx-question block is an error naming the problem.
func ParseQuestionStrict(body string) (Question, error) {
	q, block, hasBlock := splitQuestion(body)
	if q.Summary == "" {
		return q, errors.New("missing ## Question section or summary line")
	}
	if q.SummaryTooLong() {
		return q, fmt.Errorf("question summary is %d characters, max %d",
			utf8.RuneCountInString(q.Summary), MaxQuestionSummary)
	}
	if !hasBlock {
		return q, nil
	}
	if err := applyTicketBlock(&q, block, true); err != nil {
		return q, err
	}
	return q, nil
}

// applyTicketBlock is applyBlock for a ticket question, which has one answer.
func applyTicketBlock(q *Question, block string, strict bool) error {
	if err := applyBlock(q, block, strict); err != nil {
		return err
	}
	if q.Kind == QuestionMultiSelect {
		return errors.New("`type: multi-select` is for chat cards only, not for ticket questions: use `type: options`")
	}
	return nil
}

// ParseQuestionLenient parses body for reading: a missing or bad gx-question
// block reads as a free-text question and never errors.
func ParseQuestionLenient(body string) Question {
	q, block, hasBlock := splitQuestion(body)
	if !hasBlock {
		return q
	}
	parsed := q
	if err := applyTicketBlock(&parsed, block, false); err != nil {
		return q
	}
	return parsed
}

// QuestionOfEvent is the question a pause.question line recorded, read leniently.
func QuestionOfEvent(ev LogEvent) Question {
	q := Question{Kind: QuestionText, Summary: ev.Summary, Detail: ev.Text, Handoff: ev.Handoff, Pictures: ev.Pictures}
	if ev.Block == "" {
		return q
	}
	parsed := q
	if err := applyTicketBlock(&parsed, ev.Block, false); err != nil {
		return q
	}
	return parsed
}

// QuestionBlock is the raw YAML of body's gx-question block, or "" without one.
func QuestionBlock(body string) string {
	_, block, _ := splitQuestion(body)
	return strings.TrimSpace(block)
}

// splitQuestion extracts the free-text parts and the raw block. The returned
// Question is always free text (Kind QuestionText).
func splitQuestion(body string) (q Question, block string, hasBlock bool) {
	q.Kind = QuestionText
	q.Handoff = schema.Section(body, "Handoff")
	section := schema.Section(body, "Question")

	var rest []string
	inBlock := false
	for line := range strings.SplitSeq(section, "\n") {
		switch {
		case inBlock && strings.TrimSpace(line) == "```":
			inBlock = false
		case inBlock:
			block += line + "\n"
		case !hasBlock && strings.TrimSpace(line) == questionFence:
			inBlock, hasBlock = true, true
		default:
			rest = append(rest, line)
		}
	}
	text := strings.TrimSpace(strings.Join(rest, "\n"))
	q.Summary, q.Detail, _ = strings.Cut(text, "\n")
	q.Summary = strings.TrimSpace(q.Summary)
	q.Detail = strings.TrimSpace(q.Detail)
	return q, block, hasBlock
}

// ParseQuestionBlock checks a raw gx-question block with the rules `gx tickets
// ask` applies and returns the question it describes (Summary and Detail empty).
func ParseQuestionBlock(block string) (Question, error) {
	q := Question{Kind: QuestionText}
	if err := applyBlock(&q, block, true); err != nil {
		return Question{}, err
	}
	return q, nil
}

// unknownKeyRe reads the key and the Go type out of yaml.v3's "field X not
// found" error: the type tells an option's key from a block key.
var unknownKeyRe = regexp.MustCompile(`field (\S+) not found in type (\S+)`)

func unknownKeyError(key, goType string) error {
	if strings.HasSuffix(goType, ".QuestionOption") {
		hint := ""
		if key == "difference" || key == "unit" {
			hint = fmt.Sprintf("; put `%s` at the top level of the block", key)
		}
		return fmt.Errorf("invalid gx-question YAML: `%s` is not an option key (allowed: id, label, consequence)%s", key, hint)
	}
	hint := "allowed: type, yes, no, options, recommended, links, difference, unit, fork"
	switch key {
	case "question", "prompt", "title":
		hint = "the question text goes in the card above the block (the `❓ **Qn**` line, or the `## Question` summary), not inside it"
	}
	return fmt.Errorf("invalid gx-question YAML: `%s` is not a block key (%s)", key, hint)
}

// canApprove says whether an answer to b can approve a difference or a unit.
func canApprove(b questionBlock) bool {
	return b.Type == QuestionYesNo || b.Type == QuestionOptions &&
		slices.ContainsFunc(b.Options, func(o QuestionOption) bool { return o.ID == ApproveOptionID })
}

// mapWhereStringExpected returns the top-level yes/no key that holds a map, or "".
func mapWhereStringExpected(block string) string {
	var raw map[string]any
	if yaml.Unmarshal([]byte(block), &raw) != nil {
		return ""
	}
	for _, key := range []string{"yes", "no"} {
		if _, ok := raw[key].(map[string]any); ok {
			return key
		}
	}
	return ""
}

// applyBlock decodes and validates block into q. strict adds the rules that
// only new cards must meet; cards already recorded still read without them.
func applyBlock(q *Question, block string, strict bool) error {
	var b questionBlock
	dec := yaml.NewDecoder(bytes.NewReader([]byte(block)))
	dec.KnownFields(true)
	if err := dec.Decode(&b); err != nil {
		if key := mapWhereStringExpected(block); key != "" {
			return fmt.Errorf("invalid gx-question YAML: `%s` must be a string, not a map (write `%s: \"one line\"`, with no nested `consequence:` key): %w", key, key, err)
		}
		if m := unknownKeyRe.FindStringSubmatch(err.Error()); m != nil {
			return unknownKeyError(m[1], m[2])
		}
		return fmt.Errorf("invalid gx-question YAML: %w (a value holding `: ` or ` #` breaks it: wrap the label, consequence, yes and no values in double quotes)", err)
	}
	rec, recs := b.Recommended.one, b.Recommended.many
	if recs != nil && b.Type != QuestionMultiSelect {
		return errors.New("`recommended` takes one value; a list is only for `type: multi-select`")
	}
	switch b.Type {
	case QuestionYesNo:
		if len(b.Options) > 0 {
			return errors.New("yes-no question must not have options")
		}
		if rec != "" && rec != "yes" && rec != "no" {
			return fmt.Errorf("recommended %q is not yes or no", rec)
		}
		if strict && rec == "no" {
			return errors.New("the recommended answer on a yes-no question must be yes: reword the question so Yes is the recommendation, or use `type: options` with two labelled options and name the recommended option's id")
		}
	case QuestionOptions:
		id, err := checkOptions(b.Options, rec)
		if err != nil {
			return err
		}
		rec = id
	case QuestionMultiSelect:
		if rec != "" {
			return errors.New("`recommended` on multi-select is a list of option ids, such as `[a, c]`")
		}
		if _, err := checkOptions(b.Options, ""); err != nil {
			return err
		}
		for i, want := range recs {
			id, err := checkOptions(b.Options, want)
			if err != nil {
				return err
			}
			if id == "" {
				return errors.New("`recommended` holds an empty id")
			}
			recs[i] = id
		}
	case QuestionText:
		if len(b.Options) > 0 || rec != "" {
			return errors.New("text question must not have options or recommended")
		}
	default:
		return fmt.Errorf("unknown question type %q", b.Type)
	}
	if strict && (b.Difference != "" || b.Unit != "") && b.Fork != "chain" && !canApprove(b) {
		return errors.New("`difference:` and `unit:` go only on a question that can approve: only on `type: yes-no`, or `type: options` with an option whose id is `approve`")
	}
	if err := checkLinks(b.Links); err != nil {
		return err
	}
	q.Kind, q.Yes, q.No = b.Type, b.Yes, b.No
	q.Options, q.Recommended, q.RecommendedIDs, q.Links = b.Options, rec, recs, b.Links
	q.Difference, q.Unit = b.Difference, b.Unit
	if b.Fork != "" && b.Fork != "chain" {
		return fmt.Errorf("unknown fork key %q: the only value is chain", b.Fork)
	}
	q.Fork = b.Fork == "chain"
	return nil
}

// checkLinks needs a label and an http(s) URL on every link: the card renders
// the URL as an href, so any other scheme must not reach it.
func checkLinks(links []QuestionLink) error {
	for _, l := range links {
		if l.Label == "" || l.URL == "" {
			return errors.New("every link needs a label and a url")
		}
		if !strings.HasPrefix(l.URL, "https://") && !strings.HasPrefix(l.URL, "http://") {
			return fmt.Errorf("link url %q must start with http:// or https://", l.URL)
		}
	}
	return nil
}

// checkOptions validates opts and returns the recommended id as it is written
// in opts.
func checkOptions(opts []QuestionOption, recommended string) (string, error) {
	if len(opts) < minOptions || len(opts) > maxOptions {
		return "", fmt.Errorf("options question needs %d to %d options, got %d", minOptions, maxOptions, len(opts))
	}
	seen := map[string]bool{}
	for _, o := range opts {
		if o.ID == "" || o.Label == "" {
			return "", errors.New("every option needs an id and a label")
		}
		if seen[o.ID] {
			return "", fmt.Errorf("duplicate option id %q", o.ID)
		}
		seen[o.ID] = true
	}
	if recommended == "" || seen[recommended] {
		return recommended, nil
	}
	// A label letter ("A") for an id "a" is a common slip: accept it when
	// exactly one id matches under case-folding.
	match, n := "", 0
	for _, o := range opts {
		if strings.EqualFold(o.ID, recommended) {
			match, n = o.ID, n+1
		}
	}
	if n != 1 {
		return "", fmt.Errorf("recommended %q is not an option id", recommended)
	}
	return match, nil
}

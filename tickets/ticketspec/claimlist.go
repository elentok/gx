package ticketspec

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
)

// ClaimStatus is the verdict on a claim. The plan writer records verified or
// not-verified; the checker may also say wrong.
type ClaimStatus string

const (
	ClaimVerified    ClaimStatus = "verified"
	ClaimWrong       ClaimStatus = "wrong"
	ClaimNotVerified ClaimStatus = "not-verified"
)

// MaxClaimPasses bounds the checker, so that a claim it keeps rejecting cannot
// loop: the new plan, the review fixes, the second review's, and one more for a
// fix or a probe answer.
const MaxClaimPasses = 4

// CodeClaim is one claim about current code or behaviour that the spec or the
// plan rests on. A claim that names Tickets is a code fact for their writers.
type CodeClaim struct {
	ID    string `yaml:"id"`
	Claim string `yaml:"claim"`
	// File, Func, Command and Probe are the proof. Probe is the address of the
	// map ticket that ran it.
	File    string      `yaml:"file,omitempty"`
	Func    string      `yaml:"func,omitempty"`
	Command string      `yaml:"command,omitempty"`
	Probe   string      `yaml:"probe,omitempty"`
	Commit  string      `yaml:"commit,omitempty"`
	Tickets []string    `yaml:"tickets,omitempty"`
	Status  ClaimStatus `yaml:"status"`
	// NeedsRun marks a claim only a real run can settle, until a probe ticket
	// has answered it.
	NeedsRun bool `yaml:"needs_run,omitempty"`
	// Check is the checker's verdict, written by `gx tickets claims record`.
	Check *ClaimCheck `yaml:"check,omitempty"`
}

// ClaimCheck is one verdict of the checker. Of is the fingerprint of the claim
// it judged: a changed claim needs a new check.
type ClaimCheck struct {
	Status ClaimStatus `yaml:"status"`
	Proof  string      `yaml:"proof"`
	Of     string      `yaml:"of"`
	Pass   int         `yaml:"pass"`
}

// WrongClaim records a claim the checker found wrong, as it then read, so that
// the fix can be shown to the person.
type WrongClaim struct {
	// Ref names the record: the claim's ID, with the pass number appended when
	// the claim was wrong before.
	Ref   string `yaml:"ref"`
	ID    string `yaml:"id"`
	Claim string `yaml:"claim"`
	Proof string `yaml:"proof"`
	// Found is the checker's proof that the claim is wrong.
	Found string `yaml:"found"`
	Pass  int    `yaml:"pass"`
	// Fix says what was changed; the plan writer fills it in. Design marks a
	// fix that changes a design decision: it is asked before the review.
	Fix    string `yaml:"fix,omitempty"`
	Design bool   `yaml:"design,omitempty"`
	// Accepted is set by `gx tickets claims accept`.
	Accepted bool `yaml:"accepted,omitempty"`
}

// Fingerprint identifies what a check judged: the claim and its proof.
func (c CodeClaim) Fingerprint() string {
	sum := sha256.Sum256([]byte(strings.Join([]string{c.Claim, c.File, c.Func, c.Command, c.Probe, c.Commit}, "\x00")))
	return fmt.Sprintf("%x", sum[:6])
}

// CurrentCheck is the check of the claim as it reads now, or nil.
func (c CodeClaim) CurrentCheck() *ClaimCheck {
	if c.Check == nil || c.Check.Of != c.Fingerprint() {
		return nil
	}
	return c.Check
}

// Pending reports whether the checker has still to judge the claim. A claim that
// needs a real run waits for its probe.
func (c CodeClaim) Pending() bool { return !c.NeedsRun && c.CurrentCheck() == nil }

// Verified reports whether the checker verified the claim as it reads now.
func (c CodeClaim) Verified() bool {
	check := c.CurrentCheck()
	return check != nil && check.Status == ClaimVerified && !c.NeedsRun
}

// Proof is the claim's proof and commit on one line.
func (c CodeClaim) Proof() string {
	var parts []string
	if c.File != "" {
		parts = append(parts, strings.TrimSpace(c.File+" "+c.Func))
	}
	if c.Command != "" {
		parts = append(parts, "command "+c.Command)
	}
	if c.Probe != "" {
		parts = append(parts, "probe "+c.Probe)
	}
	if c.Commit != "" {
		parts = append(parts, "at "+c.Commit)
	}
	return oneLine(strings.Join(parts, ", "))
}

func oneLine(s string) string { return strings.Join(strings.Fields(s), " ") }

// codeFileExts are the files whose facts must name a function.
var codeFileExts = []string{".go", ".ts", ".tsx", ".js", ".py"}

func claimErrors(p DraftPlan) []error {
	var errs []error
	fail := func(format string, a ...any) { errs = append(errs, fmt.Errorf(format, a...)) }
	slugs := map[string]bool{}
	for _, t := range p.Tickets {
		slugs[t.Slug] = true
	}
	seen := map[string]bool{}
	for i, c := range p.Claims {
		name := "claim " + c.ID
		switch {
		case c.ID == "":
			name = fmt.Sprintf("claim %d", i+1)
			fail("%s: id is required", name)
		case seen[c.ID]:
			fail("%s: the id is used twice", name)
		}
		seen[c.ID] = true
		if strings.TrimSpace(c.Claim) == "" {
			fail("%s: claim is required", name)
		}
		if c.Status != ClaimVerified && c.Status != ClaimNotVerified {
			fail("%s: status must be verified or not-verified", name)
		}
		if c.Commit == "" {
			fail("%s: commit is required", name)
		}
		switch {
		case c.NeedsRun:
			if c.Status == ClaimVerified {
				fail("%s: needs_run goes with status not-verified", name)
			}
			continue // it has no proof yet
		case c.File == "" && c.Command == "" && c.Probe == "":
			fail("%s: name its proof: file, command or probe", name)
		}
		if len(c.Tickets) == 0 {
			continue
		}
		for _, s := range c.Tickets {
			if !slugs[s] {
				fail("%s: %q is not a ticket of the plan", name, s)
			}
		}
		switch {
		case c.File == "":
			fail("%s: a ticket fact names its file", name)
		case c.Func == "" && slices.Contains(codeFileExts, filepath.Ext(c.File)):
			fail("%s: a fact about a code file names its func", name)
		}
	}
	return errs
}

// FactsFor is the code facts of ticket slug among the claims include selects,
// one line each, and the ids of those it leaves out. The proof is written
// without backticks: a fact file is read, not edited, so it must not count for
// the file overlap check.
func (p DraftPlan) FactsFor(slug string, include func(CodeClaim) bool) (facts, left []string) {
	for _, c := range p.Claims {
		switch {
		case !slices.Contains(c.Tickets, slug):
		case include(c):
			facts = append(facts, fmt.Sprintf("%s (%s)", oneLine(c.Claim), c.Proof()))
		default:
			left = append(left, c.ID)
		}
	}
	return facts, left
}

// ClaimResult is one verdict in a checker's results file.
type ClaimResult struct {
	ID     string      `yaml:"id"`
	Status ClaimStatus `yaml:"status"`
	Proof  string      `yaml:"proof"`
}

// PendingClaims are the claims the next checker pass judges.
func (p DraftPlan) PendingClaims() []CodeClaim {
	var out []CodeClaim
	for _, c := range p.Claims {
		if c.Pending() {
			out = append(out, c)
		}
	}
	return out
}

// RecordPass stores one checker pass: results holds exactly one verdict for each
// pending claim. Every wrong claim is also added to WrongClaims.
func (p *DraftPlan) RecordPass(results []ClaimResult) error {
	if p.ClaimPasses >= MaxClaimPasses {
		return fmt.Errorf("the limit of %d claim passes is reached", MaxClaimPasses)
	}
	if len(p.PendingClaims()) == 0 {
		return errors.New("no claim is pending")
	}
	byID := map[string]ClaimResult{}
	var errs []error
	fail := func(format string, a ...any) { errs = append(errs, fmt.Errorf(format, a...)) }
	pending := map[string]bool{}
	for _, c := range p.PendingClaims() {
		pending[c.ID] = true
	}
	for _, r := range results {
		_, twice := byID[r.ID]
		switch {
		case !pending[r.ID]:
			fail("%s: not a pending claim", r.ID)
		case twice:
			fail("%s: two results", r.ID)
		case r.Status != ClaimVerified && r.Status != ClaimWrong && r.Status != ClaimNotVerified:
			fail("%s: status must be verified, wrong or not-verified", r.ID)
		case strings.TrimSpace(r.Proof) == "":
			fail("%s: proof is required", r.ID)
		}
		byID[r.ID] = r
	}
	for _, c := range p.PendingClaims() {
		if _, ok := byID[c.ID]; !ok {
			fail("%s: no result", c.ID)
		}
	}
	if len(errs) > 0 {
		return errors.Join(errs...)
	}
	pass := p.ClaimPasses + 1
	for i := range p.Claims {
		c := &p.Claims[i]
		if !c.Pending() {
			continue
		}
		r := byID[c.ID]
		c.Check = &ClaimCheck{Status: r.Status, Proof: oneLine(r.Proof), Of: c.Fingerprint(), Pass: pass}
		if r.Status != ClaimWrong {
			continue
		}
		ref := c.ID
		if slices.ContainsFunc(p.WrongClaims, func(w WrongClaim) bool { return w.ID == c.ID }) {
			ref = fmt.Sprintf("%s.%d", c.ID, pass)
		}
		p.WrongClaims = append(p.WrongClaims, WrongClaim{
			Ref: ref, ID: c.ID, Claim: oneLine(c.Claim), Proof: c.Proof(), Found: c.Check.Proof, Pass: pass,
		})
	}
	p.ClaimPasses = pass
	return nil
}

// Accept marks the fixes named by refs as accepted by the person.
func (p *DraftPlan) Accept(refs []string) error {
	var errs []error
	for _, ref := range refs {
		i := slices.IndexFunc(p.WrongClaims, func(w WrongClaim) bool { return w.Ref == ref })
		switch {
		case i < 0:
			errs = append(errs, fmt.Errorf("%s: no wrong claim of that name", ref))
		case strings.TrimSpace(p.WrongClaims[i].Fix) == "":
			errs = append(errs, fmt.Errorf("%s: has no fix to accept", ref))
		default:
			p.WrongClaims[i].Accepted = true
		}
	}
	return errors.Join(errs...)
}

// ClaimToDo lists what the claim list still needs before create-tickets, one
// line each. probeState says whether a probe ticket exists and is closed.
func (p DraftPlan) ClaimToDo(probeState func(addr string) (closed, found bool)) []string {
	var out []string
	add := func(format string, a ...any) { out = append(out, fmt.Sprintf(format, a...)) }
	if pending := p.PendingClaims(); len(pending) > 0 && p.ClaimPasses < MaxClaimPasses {
		var ids []string
		for _, c := range pending {
			ids = append(ids, c.ID)
		}
		add("checker pass: %d claim(s) are new or changed since their last check (%s)", len(ids), strings.Join(ids, ", "))
	}
	for _, c := range p.Claims {
		var closed, found bool
		if c.NeedsRun && c.Probe != "" {
			closed, found = probeState(c.Probe)
		}
		switch check := c.CurrentCheck(); {
		case c.NeedsRun && c.Probe == "":
			add("%s: needs a real run: file a probe map ticket and set `probe`", c.ID)
		case c.NeedsRun && !found:
			add("%s: probe %s is no ticket", c.ID, c.Probe)
		case c.NeedsRun && closed:
			add("%s: probe %s is closed: apply its answer and remove `needs_run`", c.ID, c.Probe)
		case check != nil && check.Status == ClaimWrong:
			add("%s: still reads as it did when found wrong: change or remove it", c.ID)
		}
	}
	for _, w := range p.WrongClaims {
		switch {
		case w.Accepted:
		case strings.TrimSpace(w.Fix) == "":
			add("%s: wrong claim with no `fix` recorded", w.Ref)
		case w.Design:
			add("%s: the fix changes a design decision: ask the person now", w.Ref)
		default:
			add("%s: fix to accept in the next round", w.Ref)
		}
	}
	return out
}

// RenderClaimList writes the claim list as markdown under level-3 headings: the
// wrong claims with a box to check once the person accepts the fix, the claims
// not verified, then every claim.
func (p DraftPlan) RenderClaimList() string {
	var b strings.Builder
	fmt.Fprintf(&b, "Checker passes: %d\n\n### Wrong claims\n\n", p.ClaimPasses)
	if len(p.WrongClaims) == 0 {
		b.WriteString("none\n")
	}
	for _, w := range p.WrongClaims {
		box, fix := " ", w.Fix
		if w.Accepted {
			box = "x"
		}
		if fix == "" {
			fix = "none yet"
		}
		if w.Design {
			fix += " (changes a design decision)"
		}
		fmt.Fprintf(&b, "- [%s] %s: %s\n  - Proof given: %s\n  - Checker found (pass %d): %s\n  - Applied fix: %s\n",
			box, w.Ref, w.Claim, w.Proof, w.Pass, w.Found, oneLine(fix))
	}
	var open, all strings.Builder
	for _, c := range p.Claims {
		status, found := "not checked", ""
		if check := c.CurrentCheck(); check != nil {
			status, found = string(check.Status), fmt.Sprintf(" Checker (pass %d): %s", check.Pass, check.Proof)
		}
		if c.NeedsRun {
			status, found = "not-verified, needs a real run", ""
		}
		line := fmt.Sprintf("- %s (%s): %s. Proof: %s.%s\n", c.ID, status, strings.TrimSuffix(oneLine(c.Claim), "."), c.Proof(), found)
		all.WriteString(line)
		if !c.Verified() && (c.CurrentCheck() == nil || c.CurrentCheck().Status != ClaimWrong) {
			open.WriteString(line)
		}
	}
	none := func(s string) string {
		if s == "" {
			return "none\n"
		}
		return s
	}
	fmt.Fprintf(&b, "\n### Not verified\n\n%s\n### All claims\n\n%s", none(open.String()), none(all.String()))
	return b.String()
}

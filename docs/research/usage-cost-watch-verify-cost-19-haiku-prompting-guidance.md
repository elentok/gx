# Haiku prompting guidance from Anthropic (Dec 8, 2026)

Question: gx:usage-cost-watch-verify-cost/19. What does Anthropic itself advise for using Claude Haiku 5.5 well, and which advice applies to the failures in "Haiku verify part test" (ticket 14)? Community practice is ticket 20 and is not covered here.

All web pages were read on 2026-12-08. Repo files were read at `47ffce33f`. Nothing in this file was tested. It decides nothing.

Each tip carries a scope tag:

- **[H5.5]** Anthropic says it about Claude Haiku 5.5.
- **[Older]** Anthropic measured it on an older model, named in the line.
- **[All]** Anthropic says it about Claude in general, or about Claude Code.

The four failure kinds from the test:

- **A.** Skipped a named check and wrote `pass`.
- **B.** Did not read what a test asserts.
- **C.** Missed look differences.
- **D.** Reported false failures despite recorded deviations.

## Short answer

- Anthropic has a prompting page for Haiku 5.5 ([prompting-haiku]). It covers effort, search, JSON output, early stopping, checking code changes, mid-turn messages, chatbots, reasoning in replies and refusals.
- That page says nothing about checklists, examples, image comparison, grading or mixing models. For those, only general Claude advice exists.
- The nearest direct hit for failure A: at `low` and `medium` effort, Haiku 5.5 "sometimes reports a code change as done without running a check", and `high` suits "longer agent tasks, and strict instruction following" ([prompting-haiku]). The test ran at `medium`.
- Anthropic's system card says Opus 5.5 and Sonnet 5.5 are "strictly better" than Haiku 5.5 on input hallucination, important omissions and false completion claims ([system-card], section 6.2.3). So no prompt tip should be expected to close that gap fully.
- For rules that must hold every time, Anthropic says to use a hook, not more text ([cc-best], [cc-skills]).
- I found no Anthropic advice about failure D that is specific to a list of accepted differences.

## Model facts

All **[H5.5]**.

- Built for "classification, routing, extraction, and subagent tasks" ([overview]).
- The launch post says Sonnet 5.5 and Opus 5.5 "remain better choices for complex agentic coding tasks", and Haiku 5.5 is "best suited to more narrowly scoped tasks" ([announce]).
- Effort levels are `low` to `max`. The default is `medium`, on the API and in Claude Code ([effort], [cc-model]).
- Price is $0.10 / $0.50 per million input / output tokens for prompts up to 100K tokens, and $0.50 / $2.50 above that ([overview]). One test part reached 107.6K.
- Input is text and images ([overview]).
- "Existing Claude Haiku 4.5 prompts should perform well without changes", except prompts that ask the model to write its reasoning in the response. Those can be refused with `reasoning_extraction` ([prompting-haiku]). This matters if a new verify skill asks Haiku to "explain your reasoning". Asking for evidence (command, output, quoted line) is a different request.

## Effort and thinking

- **[H5.5]** "Start with `medium`" for most work. Use `high` for "knowledge work, longer agent tasks, and strict instruction following". At `low`, in long agent prompts, the model is more likely to "skip a search, stop early, or skip a check" ([prompting-haiku], [effort]). Failure A, possibly B.
- **[H5.5]** Use `xhigh` or `max` only where your evals show a gain, and compare with Sonnet 5.5 on quality, cost and speed ([prompting-haiku]).
- **[H5.5]** In Claude Code, thinking cannot be turned off for Haiku 5.5. Effort is the only control ([cc-model]).
- **[H5.5]** Moving from `low` to `medium` "roughly halved early stopping" and "more than doubled the output tokens for each attempt" ([prompting-haiku]). This is the only published cost figure for an effort step. There is none for `medium` to `high`.
- **[All]** Claude Code sets effort with `effort` in skill or subagent frontmatter, an `effort` parameter on one subagent call, or `CLAUDE_CODE_EFFORT_LEVEL` ([cc-subagents], [cc-skills], [cc-model]). A skill's `model` field applies only when a person runs it as `/name` ([cc-skills]).
- **[All]** Lower effort tends to make fewer tool calls and to combine operations ([effort], "Effort with tool use"). Failure A.

## Prompt structure, length, checklists and examples

- **[H5.5]** With a long coding-agent system prompt at `low` effort, Haiku 5.5 sometimes stops early. Anthropic gives text to add: "Keep working until everything the user asked for is done..." ([prompting-haiku]). The test did not show early stopping.
- **[H5.5]** For coding agents that report without checking, Anthropic gives this paragraph and says "or one like it" ([prompting-haiku]):

  > When you change code that can be run, built, or type-checked, run a real check that exercises the change before reporting it done: [...] A syntax-only check, or a check command that failed to start, does not count; [...] Only if no real check can run here, say which one you did not run and why instead of reporting the change as done.

  It was written for code changes. A verify version ("run every command the story names; if one did not run, write `unchecked` and name it") would be our wording, not tested by Anthropic or by us. Failure A.
- **[All]** "What works perfectly for Opus might need more detail for Haiku." Test a skill on each model that will run it ([skill-best]). Failures A to D.
- **[All]** Keep `SKILL.md` under 500 lines and move detail to other files ([skill-best], [cc-skills]). Add only context the model lacks ([skill-best], "Concise is key").
- **[All]** Match the freedom to the risk. For fragile steps where a sequence must hold, give exact commands ("low freedom") ([skill-best]). Failure A.
- **[All]** Use numbered steps "when the order or completeness of steps matters" ([best-practices]).
- **[All]** For complex workflows, give a checklist that Claude copies into its reply and ticks. "Clear steps prevent Claude from skipping critical validation" ([skill-best]). Failures A, B.
- **[All]** Feedback loop: run a validator, fix, repeat. Make validator messages name the exact problem ([skill-best]). Failure A.
- **[All]** 3 to 5 relevant, varied examples in `<example>` tags improve accuracy and consistency ([best-practices]). Failures B, C, D (for example, one example of "test name matches but asserts something else", one of a listed deviation).
- **[All]** Say why a rule exists. Claude generalizes from the reason ([best-practices]).
- **[All]** Rules that apply for a whole task should be worded that way ("Run the tests after every edit"), because Claude Code does not re-read a skill on later turns ([cc-skills]). After compaction it keeps the first 5,000 tokens of a skill, so put key rules near the top ([cc-skills]).
- **[All]** "Before you finish, verify your answer against [test criteria]" catches errors ([best-practices]). Failures A, D.

What the current instructions already do, read at `47ffce33f`:

- `skills/gx-verify-epic/SKILL.md` is 493 lines. A part follows steps 1 to 4 only, but loads the whole file, including collect and lone rules.
- The rules against A and B are already there, around lines 206 to 211: "Read that test or run that check; do not infer it from a file name" and "Never write `pass` for a story you did not read or verify." Haiku broke them. More text of the same kind is the weakest of the options here.
- The whole-state rule for C is one line in `skills/gx-ui-check/MOCK-CHECK.md` ("gx-implement compares by the part selector, gx-verify-epic by the state selector"). Haiku briefed its subagent part by part.
- `MOCK-CHECK.md` also says "Pixel-perfect is not a goal. Report differences a person would notice." That leaves room for judgment on bold labels or an 8px gap. Whether it caused a miss is not known.

## Verification and grading tasks

None of these is Haiku-specific.

- **[All]** Give the model a check that returns pass or fail, and ask for evidence: "the command it ran and its output, or the screenshot" ([cc-best]). Failures A, B.
- **[All]** Quote first, then judge. Anthropic advises word-for-word quotes before analysis for long documents (over 20K tokens), and retracting any claim with no supporting quote ([halluc]). Applied here: quote the assertion line before `pass` (B), quote the deviation bullet or say "no bullet covers this" before `fail` (D).
- **[All]** Give the judge a way out, such as `Unknown`, when it lacks information ([evals-agents]). The verify skill already has `unchecked`.
- **[All]** Use clear, structured rubrics and grade each dimension with a separate judge call ([evals-agents]). Failure C (layout, spacing, type and extra elements as separate questions).
- **[All]** Calibrate a model grader against human judgment and read its transcripts ([evals-agents]).
- **[Older, Opus 4.5 and 4.6]** "Out of the box, Claude is a poor QA agent." It found real issues and then talked itself into approving them, and it tested superficially. The fix was to read its logs, find where its judgment differed, and edit its prompt over several rounds. Small layout issues still slipped through ([harness-design], Mar 24, 2026). Failures A, C.
- **[Older, models of early 2026 and before]** The same post calibrated a design evaluator with few-shot examples, and gave each criterion of a QA evaluator a hard threshold ([harness-design]).
- **[Older, Opus 4.5]** An agent tended to mark features done after unit tests or `curl`, without an end-to-end check. Asking it to test as a user would, with browser automation, helped ([harnesses], Nov 26, 2025). Failure A (part 10, Story 15).
- **[All]** A reviewer that is asked to find problems will always find something. Tell it what to skip ([cc-best]). Failure D (and the part 9 change from `pass` to `fail`).

## Enforcement with hooks

All **[All]**.

- "If something has to happen every time, make it a hook, a deny rule, or a managed setting" ([cc-best]).
- "Claude skipped a rule that must hold every time: move the rule into a hook" ([cc-skills]).
- A `PreToolUse` hook can deny a tool call and return the reason ([cc-hooks]). One shape for failure A is to deny a `pass` record command until each command named in the story has run. gx could also refuse it inside `gx tickets verified add`, which does not depend on Claude Code. Neither is tested.
- `Stop` and `SubagentStop` hooks can send the model back to work. Claude Code ends the turn after eight blocks in a row with no tool call between them ([cc-best], [cc-hooks]).
- Prompt hooks and agent hooks let a model judge a condition, and take a `model` field (prompt hooks). Agent hooks are experimental, and Anthropic prefers command hooks for production ([cc-hooks]).
- Hooks can enforce that a command ran (A). They cannot show that a test asserts the right thing (B) or that two pictures match (C).

## Images and screenshot comparison

Anthropic publishes no UI mock comparison advice for Haiku 5.5. I looked in [prompting-haiku], [vision], [crop], [best-practices] and [system-card].

- **[H5.5]** On Chartography (reading specialist charts, at `max` effort) Haiku 5.5 scored 46.4% without tools and 86.2% with a code container and an image crop tool. Sonnet 5.5 scored 61.6% and 90.2% ([system-card] 8.9.1). On BenchCAD the voxel IoU went from 0.670 to 0.870 with tools ([system-card] 8.9.2). These are not UI diffs, and they ran at `max`, not `medium`. Failure C.
- **[All]** A zoom or crop tool that magnifies a region from the full-size image improves accuracy on small detail, at the cost of extra turns and image tokens. An agent that can run code can write its own crop script ([crop]). The best-practices page says the same, naming Opus 4.5 and 4.6 ([best-practices]). Failure C.
- **[All]** Label each image (`Image 1:`, `Image 2:`) when comparing several ([vision]). Failure C.
- **[All]** "Claude's coordinate and localization outputs are approximate" ([vision], "Limitations"). This is a caution for failure C: judging an 8px gap by eye may be unreliable. A script that measures boxes or diffs pixels would not have that limit. Anthropic names "a script that diffs output against a fixture" as a kind of check ([cc-best]); using it on mocks with sample data is our idea and untested.
- **[All]** Images cost one visual token per 28x28 pixel patch. Claude 4.7 and later accept up to 2,576px on the long edge ([vision]); by version number that includes Haiku 5.5. What Claude Code's Read tool does to a PNG before sending it was not checked.
- **[H5.5]** The launch post reports 72.4% on OSWorld 2.1 computer use (Sonnet 5.5: 83.9%) ([announce]). This says little about spotting style differences.

## Long agent runs

- **[H5.5]** Early stopping appears with long agent prompts at `low` effort ([prompting-haiku]).
- **[H5.5]** Keeps thinking blocks from all earlier turns in context, so long runs carry more input tokens ([whats-new]). This pushes toward the 100K price step.
- **[H5.5]** Claude Code compacts a Haiku 5.5 session near 400K tokens by default, far above the 100K price step. The window can be set lower ([cc-model]).
- **[Older, Opus 4.5]** Keep a structured list of items that all start as failing, and let the agent change only the status field ([harnesses]). The verify part's `## Stories` units are close to this. Failure A.

## Mixing Haiku with a stronger model

- **[H5.5]** Anthropic positions it as a subagent beside Opus 5.5 and Sonnet 5.5 ([announce]). A quoted customer uses it to fetch one figure while a bigger model does the main work ([announce]).
- **[All]** Claude Code lets a subagent run on its own `model` and `effort`, set in its definition or per call ([cc-subagents]). So a Haiku part could start a Sonnet mock-check subagent, or a Sonnet main session could send named commands to Haiku. Failures C, D.
- **[All]** A fresh reviewer helps because it has not seen the first model's reasoning. Delegating the same task does not by itself give a better answer ([cc-best]).
- **[All]** Separating the worker from the judge "proves to be a strong lever", but the judge is still inclined to be generous and needs tuning ([harness-design]).
- **[H5.5 pairing]** The advisor tool (experimental) accepts Haiku 5.5 as the main model, with Fable, Opus 4.7 or later, Sonnet 5 or later, or Haiku 5.5 as advisor. The advisor gets the full conversation, including every tool call and result. The model decides when to call it; no setting forces it. Each call reads the transcript uncached at the advisor's price ([cc-advisor]). Needs Claude Code 2.1.293 or later. Whether the advisor sees image results is not stated.
- **[Older, Haiku 4.5]** Haiku 4.5 called the advisor too rarely on coding work. A stronger prompt block raised pass rates by about 7.5 points on coding, and a close variant lost about 4 points on a browsing benchmark ([advisor-api]). A reminder after the first turn raised pass rates by about 7 points ([advisor-api]). Not measured on Haiku 5.5.

## Tips by failure kind

Order is by how directly Anthropic's text matches the failure. It is not a test result.

A. Skipped a named check and wrote `pass`:

1. [H5.5] Run at `high` effort ([prompting-haiku]).
2. [H5.5] Add a "run a real check, or say which one did not run" paragraph, adapted to verify ([prompting-haiku]).
3. [All] Enforce it with a hook, or in gx itself, because the written rule already exists and was broken ([cc-best], [cc-skills]).
4. [All] Ask for the command and its output as evidence on each `pass` ([cc-best]).

B. Did not read what a test asserts:

1. [All] Require the quoted assertion line before `pass` ([halluc]).
2. [All] A per-story checklist: list what the block says is covered, find each item in the test, tick it ([skill-best]).
3. [All] One or two examples of a test whose name fits and whose assertions do not ([best-practices]).
4. [H5.5] Give this judgment to Sonnet 5.5 or an advisor. Anthropic rates it better on omissions and false completion claims ([system-card], [cc-advisor]).

C. Missed look differences:

1. [H5.5 benchmark] Let it crop and zoom both images ([system-card], [crop]).
2. [All] Ask one question per dimension, or one judge per dimension: extra or missing elements, type weight, spacing, position ([evals-agents]).
3. [All] Label the two images and keep the whole-state rule in the subagent brief ([vision]).
4. [All] Run the mock check on a stronger model ([cc-subagents]).
5. [All] Measure instead of looking, for spacing and weight ([vision] limitation, [cc-best] diff script). Our idea, untested.

D. False failures despite recorded deviations:

1. [All] For each difference, require the matching deviation quote or "none covers it" before `fail` ([halluc]).
2. [All] Say what not to report, and why those lines are deliberate ([cc-best], [best-practices]).
3. [All] Add examples of a difference that a deviation covers ([best-practices], [harness-design]).
4. [All] A separate tuned judge for the `fail` lines ([harness-design]). Note that the test found the false mock failures came with missed real defects, so this does not help C.

## Not found

- No Haiku 5.5 advice on checklists, few-shot examples, grading, image comparison or model mixing in [prompting-haiku].
- No Anthropic cookbook recipe for Haiku as a verifier or grader that I found. I did not read the whole cookbook repo.
- No published figure for the quality gain from `medium` to `high` effort on this kind of task.
- The system card was searched by keyword, not read in full.

## Sources

- [prompting-haiku]: https://platform.claude.com/docs/en/build-with-claude/prompt-engineering/prompting-claude-haiku-5-5
- [overview]: https://platform.claude.com/docs/en/models/haiku-5-5/overview
- [whats-new]: https://platform.claude.com/docs/en/models/haiku-5-5/whats-new-haiku-5-5
- [effort]: https://platform.claude.com/docs/en/build-with-claude/effort
- [best-practices]: https://platform.claude.com/docs/en/build-with-claude/prompt-engineering/claude-prompting-best-practices
- [vision]: https://platform.claude.com/docs/en/build-with-claude/vision
- [halluc]: https://platform.claude.com/docs/en/test-and-evaluate/strengthen-guardrails/reduce-hallucinations
- [skill-best]: https://platform.claude.com/docs/en/agents-and-tools/agent-skills/best-practices
- [advisor-api]: https://platform.claude.com/docs/en/agents-and-tools/tool-use/advisor-tool
- [announce]: https://www.anthropic.com/claude-haiku-5-5 (Oct 7, 2026)
- [system-card]: https://www.anthropic.com/document/claude-haiku-5-5-system-card
- [cc-model]: https://code.claude.com/docs/en/model-config
- [cc-subagents]: https://code.claude.com/docs/en/sub-agents
- [cc-skills]: https://code.claude.com/docs/en/skills
- [cc-hooks]: https://code.claude.com/docs/en/hooks
- [cc-advisor]: https://code.claude.com/docs/en/advisor
- [cc-best]: https://code.claude.com/docs/en/best-practices
- [evals-agents]: https://www.anthropic.com/engineering/demystifying-evals-for-ai-agents (Jan 9, 2026)
- [harness-design]: https://www.anthropic.com/engineering/harness-design-long-running-apps (Mar 24, 2026)
- [harnesses]: https://www.anthropic.com/engineering/effective-harnesses-for-long-running-agents (Nov 26, 2025)
- [crop]: https://platform.claude.com/cookbook/multimodal-crop-tool

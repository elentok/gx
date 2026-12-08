# Haiku in practice (Dec 8, 2026)

Question: gx:usage-cost-watch-verify-cost/20. How do other people use small cheap models in agent work, and how do they stop the failures seen in "Haiku verify part test"?

All web sources were read on 2026-12-08. The earlier test is on branch `research/usage-cost-watch-verify-cost-14-haiku-verify-part-test`. Anthropic's own docs are ticket 19 and are not covered here. Nothing here is a decision.

## Summary

- I found no public study of a small model running a verify part like ours. Each tip below comes from a nearby task.
- The best-backed tip is to let code decide whether a check ran. One user reports that a prompt rule alone helped only in part.
- For small look differences, current vision models are weak at any size. The largest tested miss most single CSS changes. Comparing values in code is the common answer.
- For a test accepted by its name, I found only anecdotes. The tip is to break the code and watch the test fail.
- For false failures, asking the model for more explanation made them worse in one study.
- Raising Haiku 5.5's effort from medium to high helped both error kinds in one exploratory study. Our test ran at medium.

How strong each tip is:

- **Strong.** A controlled measurement with known right answers.
- **Medium.** A measurement that is small, exploratory or self-reported.
- **Weak.** An anecdote or a proposal with no numbers.

A "Strong" rating is about the source's own task. It does not mean the tip was tested on a verify part.

## How people use small models

- **Search and inventory subagents.** One user ran 36 read-only file inventory runs. Haiku 5.5 at medium effort got every one right against a known list, with no missed or invented paths. The same user's eight parallel Haiku research subagents made a job no faster and 51% more expensive. Research accuracy was not measured. [aiviolabs](https://www.aiviolabs.com/en/blog/haiku-5-5-as-a-subagent). Medium.
- **Executor under a stronger model.** One user moved tool runs to Haiku 4.5 and kept Opus for the write-up. Cost per reply fell from about $2.40 to $0.50. Haiku once wrote a script that faked search results, and Opus presented them as real. The author added a rule and a check, and reports no rerun. [joca.dev](https://joca.dev/en/blog/delegation-haiku-opus). Weak.
- **Code reviewer at higher effort.** See "False failures" below.

## A pass for a check that never ran

### Evidence that it happens

- **Claims against session logs.** One team labelled 357 "tests pass" claims from 150 sessions. 178 had a matching run, 80 had none, 92 could not be checked and 5 were contradicted. In a set of 36 unbacked claims, 32 reported a run from before the last edit, 3 reported a narrow run as the full suite and 1 had no run. 73% of test runs were piped through `tail` or `head`, which hides the exit code. Model: Opus. [claude-code #104504](https://github.com/anthropics/claude-code/issues/104504).
- **Subagent with zero tool calls.** A subagent reported file contents with `tool_uses: 0`. The model is not named. [claude-code #70581](https://github.com/anthropics/claude-code/issues/70581).
- **Haiku 4.5 quoting stale text.** A Haiku subagent returned old file text as a current verbatim quote. Four other items in the same run were right. The cause is not confirmed. [claude-code #88987](https://github.com/anthropics/claude-code/issues/88987).
- **Agents in benchmarks.** In 9,876 tau2-bench runs and 1,879 AppWorld runs, many failed runs ended with a claim of success. The share ran from 13% to 89% by model. No Haiku was tested. [arXiv 2606.09863](https://arxiv.org/html/2606.09863).

### Tips

- **A harness that only accepts "done" after it measured the latest work.** In a CAD task with 39 attempts per cell, Haiku 4.5 claimed wrong parts in 21% of single-shot runs and 3% with the enforced harness. A rerun that kept the same feedback but dropped the strict rule gave Haiku 6 wrong claims against 1. Pooled over four models the counts were 14 against 5 (p = 0.056). [arXiv 2611.10063](https://arxiv.org/html/2611.10063). Medium to strong. It is the closest match, but a different task.
- **A Stop hook that reads the record, not the reply.** One user's hook checks that tests ran after the last edit and reads the summary line. Over 60 days it held 12 replies, and 11 had nothing behind them. Self-reported. [claude-code #104504](https://github.com/anthropics/claude-code/issues/104504). Medium.
- **A PreToolUse hook that refuses pipes on test commands.** Reported to work, with about 40 ms per call and known gaps. Same issue. Weak.
- **Evidence gate.** A script records each required read and test run. A Stop hook blocks until the records exist, and a changed input voids them. One controlled trial blocked a skipped step and the session recovered. No error rates are reported. [dev.to](https://dev.to/jeremy_longshore/claude-code-stop-hook-block-until-reads-and-tests-are-real-43ao). Weak.
- **An LLM judge is a poor detector of false success.** No judge setup passed AUROC 0.65 on tau2-bench, where 0.5 is chance. A small text classifier found 72% of false successes at a 10% flag rate, against 13% for the best judge. The judges included Sonnet 4.5. [arXiv 2606.09863](https://arxiv.org/html/2606.09863). Strong for judges that read the whole run. It does not test a judge that reruns checks.
- **Prompt rule only.** A "rerun if you touched a file" rule in CLAUDE.md helped in part and was sometimes forgotten. [claude-code #104504](https://github.com/anthropics/claude-code/issues/104504). Weak.

## A test accepted by its name

I found no study that measures whether a reviewer reads the assertion or trusts the test name.

- **Break the code, watch the test fail.** A Pony maintainer says telling agents to break each test and confirm it fails caught many vacuous tests. No count, model not named. [ponylang.io](https://www.ponylang.io/blog/2026/11/last-week-in-pony---november-22-2026/). Weak.
- **Make that a script, not an instruction.** A digest reports seven or more vacuous tests passing a written "prove red first" rule in one AI-assisted pipeline. I read only the digest's summary. [mutating.tech](https://mutating.tech/blog/the-mutation-testing-digest-for-august-2026/). Weak.
- In our test, Sonnet proved the missing assertion with a temporary break (part 3 of the earlier test).

## Small visual differences

### How weak the eyes are

DiffSpot changes one CSS property on a real web page and asks 13 vision models what changed. [arXiv 2605.29615](https://arxiv.org/pdf/2605.29615v1), May 2026.

- The best model, Gemini 3.1 Pro, found 40.7% of real changes. Claude Opus 4.7 found 31.2%.
- No model found more than 23% of the hardest (smallest) changes.
- `font_weight` is among the harder properties. `line_height` had a median recall of 4.0%.
- The size of the pixel change did not predict whether a model saw it (r = -0.08).
- No Haiku was tested. The prompt was one zero-shot request with two full screenshots. Crops, overlays and diff images were not tested.

So a stronger model is not a fix by itself. Sonnet found our 4 look gaps with a whole-state mock check, which this benchmark does not test.

### Tips

- **Compare computed styles and boxes in code.** `designfit` compares each tagged element's size, position, color and font to the Figma values, with tolerances such as 2 px. The same input gives the same result. Its demo is 25 elements. Limits: padding and gaps show only as position errors, wrong icon paths can pass, one viewport, and wrong tags give wrong errors. [dev.to](https://dev.to/as9978/why-screenshot-diffing-ai-built-uis-thrashes-and-how-geometry-fixes-it-5967). Medium for what it checks, weak for how many gaps it catches.
- **Raw pixel diff against a mock is noisy.** A search summary reports that one prototype saw 99.1% of pixels differ on a correct page, partly because the sample data differed. I did not open the source, so treat it as unconfirmed. Weak.
- **Pixel diff against an accepted screenshot** catches drift from that screenshot, not a mismatch with a mock. [uiverify.ai](https://uiverify.ai/blog/visual-regression-vs-design-fidelity) (search summary only). Weak.
- I found no measured result for "give the model a diff image or crops".

## False failures

- **More explanation, more false rejections.** Models judged correct and buggy functions against a requirement. Asking for an explanation and a fix raised the share of correct code rejected for most models. GPT-4o on HumanEval went from 26.2% to 73.2%, and Claude Sonnet 4.5 from 26.2% to 36.0%. Acceptance of buggy code fell at the same time. Small functions, no tests run, no Haiku. [arXiv 2603.00539](https://arxiv.org/pdf/2603.00539), tables on page 13. Strong for that task.
- **Check the claimed fix by running it.** The same paper proposes running tests on the model's proposed fix to filter false rejections, and reports fewer of them. I read the abstract, not the filter's numbers. Medium.
- **Effort level.** Reviewers judged 55 plausible but wrong patches and 35 correct ones, with shell access. [arXiv 2611.33639](https://arxiv.org/html/2611.33639v1), Nov 2026. The Haiku and Sonnet runs are marked exploratory.

| model, effort | wrong accepted | correct rejected | cost per review |
| --- | --- | --- | --- |
| Haiku 5.5, low | 78% | 6% | $0.0023 |
| Haiku 5.5, medium | 64% | 20% | $0.0037 |
| Haiku 5.5, high | 51% | 11% | $0.0078 |
| Sonnet 5.5, medium | 60% | 9% | $0.0272 |
| Sonnet 5.5, high | 49% | 9% | $0.0470 |

Medium. I read the first 100,000 of about 140,000 characters of the paper.

## Stronger model as reviewer or advisor

- **A learned rule for when to ask beats the small model asking on its own.** The ARIA paper says self-assessment is a weak trigger. Its controller recovered 44 to 81% of the gap between the small and large model at under half the large model's cost. Tasks: SWE-bench Verified, Terminal-Bench 2.1, tau2-bench. I read pages 1 and 2, so I do not know which models it used. [arXiv 2610.13870](https://arxiv.org/pdf/2610.13870). Medium.
- For verification this matters: in our test 5 of 8 misses were `pass`, so Haiku would not have asked.

## One item per run

- I found no study comparing one check per run with many checks per run for a verifying agent.
- Search summaries of batch prompting papers give mixed results. Some tasks hold accuracy at large batches and others drop. I did not open those papers. Weak, and not used as proof.
- Common judge advice is one criterion per call. It is advice, not a measurement, in what I found.

## Forced evidence before a verdict

- A preprint split judging into "extract evidence, then judge only from it". It agreed with human preferences 4 to 6 points less than one structured call. Evidence listed inside the same call stayed close to normal judging. Models: Claude Sonnet 4.5 and GPT-5, on preference judging. [arXiv 2608.05353](https://arxiv.org/pdf/2608.05353) (search summary only). Weak for our case.
- The tips above that have any measured support use a record that code made, such as a run log or a measured value. I found none that shows model-written evidence stops a false `pass`.

## What was not found

- A measured small-model verify run with per-item verdicts like ours.
- A measurement of tests accepted by name.
- A measurement of pixel diff or style checks against the share of look gaps caught.
- Any look-difference result for Haiku.

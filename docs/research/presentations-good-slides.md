# How to write good presentation slides

Start with the point of each slide. Write that point as the title. Then choose the simplest way to
show why it is true. Read the titles in order to check that the deck makes sense. [MIT EECS][mit]

The examples below use a fictional parcel delivery trial. The layout choices, component limits and
word budgets apply to the slide design in this project. The links explain the design principles
behind the choices.

## One idea per slide

Try to finish the sentence “This slide shows that …” once. Keep several facts together if they
support the same answer. If a second fact needs its own explanation and conclusion, give it a new
slide. [Naegle, rules 1 and 3][plos]

For example, pickup took 12 minutes before the trial and 8 minutes during it. Both numbers belong
on one slide because they show a single change. A rise in damaged parcels needs a separate slide.
If the point is the trade-off between speed and damage, show both measures together and name the
trade-off in the title. [MIT EECS][mit] [GOV.UK tables][table]

## Titles

Use the opening title to name the question or main result. On each body slide, write a short
sentence that gives the answer. Replace “Pickup times” with “Average pickup time fell from 12 to 8
minutes.” The new title names the measure, the direction of change and its size. [MIT EECS][mit]
[Naegle, rule 3][plos]

In a classroom study, students who saw the main point in a sentence title averaged 79% correct on
15 exam questions. Earlier classes saw the same facts in the slide body and averaged 69% on those
questions. The researchers also changed
some slide bodies, so the study cannot tell us how much of the difference came from titles alone.
[Alley and colleagues, 2006, pp. 228–229][alley]

## How much text fits?

This design starts shrinking content at about **90–100 words**. Treat that as a warning. Microsoft
recommends short sentences or bullets that fit on one line. MIT suggests trying a slide where the
title is the only full sentence. [Microsoft PowerPoint guide][ms] [MIT EECS][mit]

Use these working budgets for this deck. They leave space below the shrink point. Count the title,
both columns, card headings, table cells and diagram labels together. [Naegle, rules 4 and 7][plos]

- **Opening** — Try a title and one short line about why the question matters. [MIT BE][timing]
- **Typical body slide** — Start with 20–40 visible words. For example, an 8-word title and three
  8-word bullets give 32 words. [Microsoft PowerPoint guide][ms]
- **Dense slide** — Review anything over 60 words. Cut repeated text first. Split the slide if it
  still needs about 90 words. [MIT EECS][mit]

Check the rendered slide even when the count is low. A five-column table can have long headers,
and a wide diagram can have tiny labels. Give either the full width and check again.
[GOV.UK tables][table] [Naegle, rules 4 and 8][plos]

## Choose the component and layout

Use one column for a single item that needs room. Use two columns when the two parts answer the
same question, such as a photo and a short explanation of what to look for. Keep each explanation
close to the part it describes. [Mayer, Multimedia Learning][mayer]

The list, card and table choices below adapt official web design guides to slides.

| Component | When to use it | Parcel trial example |
| --- | --- | --- |
| Text | Give one definition or explain one link in a short sentence. [Microsoft][ms] | Define when the pickup timer starts and stops. |
| List | Use bullets for equal items. Number steps when order matters. [GOV.UK lists][list] | Show the steps to collect a parcel in order. |
| Cards (1–3) | Give each item a short heading and a detail. Check that the cards still make sense in any order. [USWDS cards][cards] | Show three independent reasons for delays, each with an example. |
| Table (2–5 columns) | Compare the same facts across items. Label each column and include units. [GOV.UK tables][table] [MIT EECS][mit] | Use three columns for site, minutes before and minutes after. |
| Mermaid diagram | Show a branch, loop or connection. Label arrows when the path depends on a choice. [Mermaid flowcharts][flow] | Show where a parcel goes if the locker is full. |
| Image | Show something readers need to see. Crop away detail that hides the point. [MIT EECS][mit] [Microsoft][ms] | Show a close-up of the worn label beside the scanner. |

## Deck structure and length

1. **Open with the problem.** Use the opening layout for the main question and why it matters.
   For example, “Can we cut pickup time without damaging more parcels?” [MIT BE][timing]
2. **Build the answer.** Show the change tested, then the results in order. Give speed and damage
   their own slides if each needs explanation. [MIT EECS][mit] [Naegle, rule 1][plos]
3. **Close with the answer.** State what the evidence supports and what should happen next.
   For example, “Pickup was faster, but damage rose. Test better packaging before expanding.”
   [MIT BE][timing]

Start with about one minute per content slide. MIT gives a range of 10–15 content slides for a
15-minute talk. Allow more time for a difficult comparison. Rehearse and adjust the count.
[MIT BE][timing] [Naegle, rule 9][plos]

For example, a 12-minute slot with 2 minutes for questions leaves 10 minutes. One minute to open,
six simple slides at a minute each, two minutes for one diagram and one minute to close gives
**nine slides**. If the talk runs long, cut a side topic before cutting time from the conclusion.
[MIT BE][timing] [MIT EECS][mit]

## Common mistakes and fixes

- **The title promises more than the slide shows.** Narrow the claim or add the missing evidence.
  [Naegle, rule 4][plos]
- **The slide reads like a script.** Keep the finding and the evidence. Cut the spoken explanation.
  [MIT EECS][mit]
- **Each card repeats the same labels.** Move shared facts into table headers so readers can
  compare values across rows. [USWDS cards][cards] [GOV.UK tables][table]
- **The diagram is a straight chain of ordinary tasks.** Use a numbered list if order is all that
  matters. Keep arrows when the reader needs to follow a choice. [GOV.UK lists][list] [Mermaid][flow]
- **The image only fills space.** Remove it if you cannot point to a detail that supports the title.
  [Microsoft][ms] [MIT EECS][mit]

[mit]: https://mitcommlab.mit.edu/eecs/commkit/slideshow/
[plos]: https://journals.plos.org/ploscompbiol/article?id=10.1371/journal.pcbi.1009554
[alley]: https://writing.engr.psu.edu/alley_et_al_2006.pdf
[ms]: https://support.microsoft.com/en-us/powerpoint/tips-for-creating-and-delivering-an-effective-presentation
[timing]: https://mitcommlab.mit.edu/be/commkit/bats-resources/
[mayer]: https://www.cambridge.org/core/books/abs/multimedia-learning/spatial-contiguity-principle/0824E3ABE3556D77AADBE7714EFA7BCD
[list]: https://design-system.service.gov.uk/styles/lists/
[cards]: https://designsystem.digital.gov/components/card/
[table]: https://design-system.service.gov.uk/components/table/
[flow]: https://mermaid.js.org/syntax/flowchart.html

## Instructions for the Agent

1. Write the deck’s main answer in one sentence. [MIT][mit]
2. Reserve time for questions. Start with one content slide per speaking minute. [MIT][timing]
3. Use the opening layout for the main question and why it matters. [MIT][timing]
4. Give each body slide one point. Split independent claims. [Naegle][plos]
5. Write each body title as a short sentence stating the point. [MIT][mit]
6. Read the titles in order. Fill gaps and cut repeats. [MIT][mit]
7. Keep only evidence that supports the title. [MIT][mit]
8. Use one column for a wide table, diagram or image. [Naegle][plos]
9. Use two columns for a related pair. Put explanations beside visuals. [Mayer][mayer]
10. Use short text for a definition or a single explanation. [Microsoft][ms]
11. Use bullets for equal items and numbers for ordered steps. [GOV.UK][list]
12. Use 1–3 cards for independent items with a heading and detail each. [USWDS][cards]
13. Use a 2–5 column table for shared measures. Label headers and units. [GOV.UK][table] [MIT][mit]
14. Use Mermaid for branches, loops or links. Label each choice. [Mermaid][flow]
15. Use an image only when a visible detail supports the point. [MIT][mit]
16. Count all visible words across both columns. Aim for 20–40 to start. [Microsoft][ms]
17. Review slides over 60 words. Cut or split before 90. [Naegle][plos]
18. Check the rendered slide for wrapping, small labels and shrinking. [Microsoft][ms]
19. End with the answer and the next step. [MIT][timing]
20. Time a full run. Cut side topics if it runs long. [Naegle][plos]

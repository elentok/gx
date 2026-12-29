# Sizing a ticket

Estimate the tokens of work to implement the ticket, as a number such as 35K. Count the work only,
not the context an agent starts with.

Count each of these:

- the implementation itself
- repeated reads of large files, before editing, after review fixes and during checks
- tests and review, including reruns and the fixes they lead to
- state variants, each with its own wiring and its own assertion
- dependencies the agent has to read or change
- caller files, when the ticket changes a function signature or renames or retypes an exported name.
  Count them with `rg -c` per file or with gopls references. Add about 1K per caller file when the
  call is one line, and about 2K when it spans several lines or the file needs a read first. Over
  your size limit, split as expand-contract
  ([wide refactors](gx-to-tickets/wide-refactors.md))
- the fan-out of a new config key: search how a similar existing key is wired, count every file that
  search finds (tests and generated files included), and count reading and editing each

When the ticket needs one hand-written entry for each of many items (a table row, a test case, a
fixture entry per part), count the items with a command before you estimate. Do not guess the count.
Price one entry (reading what it describes, writing it and checking it), multiply by the count and
add that to the rest of the ticket. When the total is over your size limit, split the items into
chained tickets, one batch each: the batches edit the same file, so they need the chain. When a check
needs every item to be present, each batch checks its own items and the last batch turns on the check
over all items, so that every ticket can finish green.

Separate prerequisite work from the work that consumes it. A ticket that builds a capability and also
builds its first user is two pieces of work.

Give your plain estimate. Apply no multiplier or calibration to it, unless the text that sent you
here tells you to convert it afterwards. Flag work above your size limit, or with unclear boundaries,
for splitting.

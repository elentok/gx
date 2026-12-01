# Sizing a ticket

Estimate the tokens of work to implement the ticket, as a number such as 35K. Count the work only,
not the context an agent starts with.

Count each of these:

- the implementation itself
- repeated reads of large files, before editing, after review fixes and during checks
- tests and review, including reruns and the fixes they lead to
- state variants, each with its own wiring and its own assertion
- dependencies the agent has to read or change

Separate prerequisite work from the work that consumes it. A ticket that builds a capability and also
builds its first user is two pieces of work.

Give your plain estimate. Apply no multiplier or calibration to it, unless the text that sent you
here tells you to convert it afterwards. Flag work above your size limit, or with unclear boundaries,
for splitting.

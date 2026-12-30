---
status: open
kind: map
slices:
  - epic: map-live-impl
    branch: map-live-impl
---
## Initial prompt

Show a map on its own page, so a person can read a Design without opening files.

Images:
/ROOT/data/gx/tickets/demo/map-live/images/img-1-00000001.png
/ROOT/data/gx/tickets/demo/map-live/images/img-2-00000002.png

Files:
/ROOT/data/gx/tickets/demo/map-live/.attached-files/0000f001/server.log
/ROOT/data/gx/tickets/demo/map-live/.attached-files/0000f002/design.pdf

## Destination

A **Map page** that shows every section of a map and its images.

## Notes

- Read the [mock guide](https://example.com/mock-guide) first.
- The page updates live.

## Decisions so far

- [Pick the layout](demo:map-live/01): one column, sections in file order.
- [Keep the history](issues/02-keep-history.md): archived maps stay readable.

## Not yet specified

- How a very long section folds.

## Parked

## Out of scope

- Editing a map in the browser.

## Forked out

- Search across maps became its own idea.

#!/bin/sh
# Hands in every drafted body of demo:big, writing a ready body over the ones
# nobody wrote yet. Run it from the design worktree with the fixture env.
set -u
gx="${GXF_GX:-gx}"
root="$("$gx" tickets root)" || exit 1
failed=0
for file in "$root"/big/drafts/draft-body-*.md; do
	slug="${file##*/draft-body-}"
	slug="${slug%.md}"
	if grep -qF '<!-- TODO -->' "$file"; then
		cat >"$file" <<'BODY'
## What to build

One part of the shared list.

## Acceptance criteria

- [ ] It works.

## Test seams

none — fixture data

## Where to look

The drafts folder.
BODY
	fi
	"$gx" tickets draft submit demo:big-impl "$slug" || failed=1
done
exit "$failed"

# Unique Design names per project

The name rule already exists: `epicname.Taken` in `tickets/epicname`. CLI epic
creation uses it. The web Design paths use a weaker check that skips the archive.

- [x] Server: use `epicname.Taken` in `openNewDesign`, the draft history slug check (`slugTaken`) and the new-map branch of `ticketmove.StartDesign`
- [x] Web: add a name check route, and show `"<name>" is already used by an epic in <project>` on the draft page and the draft Rename popup, with Start and save blocked as for an invalid name

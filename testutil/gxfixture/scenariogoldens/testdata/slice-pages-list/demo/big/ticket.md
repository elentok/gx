---
status: open
kind: map
slices:
  - epic: big-impl
    branch: big-impl
    title: Read the list
  - epic: big-impl-2
    branch: big-impl-2
    title: Change the list
    needs: [big-impl]
  - epic: big-impl-3
    branch: big-impl-3
    title: Share the list
    needs: [big-impl]
  - epic: big-impl-4
    branch: big-impl-4
    title: Export the list
    needs: [big-impl-2]
  - epic: big-impl-5
    branch: big-impl-5
    title: Print the list
    needs: [big-impl-4]
  - epic: big-impl-6
    branch: big-impl-6
    title: Archive old lists
    needs: [big-impl-2]
---

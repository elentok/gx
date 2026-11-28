# Working card disclosure

Use a leading chevron beside the Working summary. Point it right when the task
list is collapsed and down when it is expanded. This is the usual convention in
the W3C disclosure pattern, and Apple's AppKit disclosure triangle uses the same
two directions. Leading placement is a design choice for this row. [W3C disclosure pattern](https://www.w3.org/WAI/ARIA/apg/patterns/disclosure/),
[Apple AppKit disclosure triangle](https://developer.apple.com/documentation/appkit/nsbutton/bezelstyle-swift.enum/disclosure)

W3C also shows a trailing Details control on an expandable card. Its chevron
points down to indicate the next action will expand the card and up to indicate
the next action will collapse it. Apple's disclosure button for an expandable
Save dialog uses the same convention.
[W3C disclosure card](https://www.w3.org/WAI/ARIA/apg/patterns/disclosure/examples/disclosure-card/),
[Apple Human Interface Guidelines](https://developer.apple.com/design/human-interface-guidelines/disclosure-controls)

Give the chevron its own button with a clear accessible name, visible focus, and
`aria-expanded` tied to task-list visibility. Enter and Space should toggle it.
Keep the existing `+N more` button independent. W3C's card example likewise keeps
its disclosure button separate and preserves interaction with other controls in
the card. [W3C disclosure pattern](https://www.w3.org/WAI/ARIA/apg/patterns/disclosure/),
[W3C disclosure card](https://www.w3.org/WAI/ARIA/apg/patterns/disclosure/examples/disclosure-card/)

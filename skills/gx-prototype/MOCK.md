# Build a mock that looks like the real app

Use this when a prototype must look like the project's real UI. A mock that only looks plausible gets approved on the wrong facts.

## Pick the shape

- Try the in-app route first (UI.md sub-shape A or B). Run the real app and save the approved variant to one HTML file with `gx mock save` ([UI.md](UI.md#from-a-route)).
- Use a standalone file only when the app cannot run.

## Take the look from the project

- Find the project's own theme file, fonts, components and icons before you draw anything.
- Before you draw, read the project's catalog of shared UI parts, and run `gx ui page <route>` for the page you change. The command names the parts in the page and the frame around it, so do not draw a new sidebar or app shell. When it says it cannot read the project, read the code. A project with no catalog skips this step.
- Never invent colors, use `system-ui` or guess a font size. Read the value from the theme.
- Never redraw an icon. Copy the app's own SVG or use the app's icon library.
- A mock uses the app's existing components, or defines new standard ones. Unchanged parts then need no build work and give fewer differences.

## Data

- A saved look uses fixture data only: data that the project's tests can set up again.
- Early looks may use typed-in data. Move it into a fixture scenario before the approved look is saved.

## Check a standalone mock

- Before approval, compare computed styles with the real page: line height, disabled opacity and row heights.
- If the page cannot be run, say at the top of the mock that it was built from source only.

## Variants

- Every mock uses the standard pill switcher from `switcher-snippet.html`.
- In-app routes use the `?variant=` param in every project. The `#v=` hash is only for a standalone file.

## Inlined styles

- A standalone mock pastes tokens, base layer and fonts into one `<style data-mock-inlined>`. That is the only block the helper exempts.
## Check a page under the hosted limits

A hosted page runs with the [Hosted page limits](SKILL.md#hosted-page-limits). Check a standalone page under them before you send its link.

- A `file:` URL (playwright-cli blocks it), a `srcdoc` iframe and a plain HTTP server do not send the sandbox header, so they prove nothing.
- Do not open the real `gx files url` link. It needs the person's web login, and an agent must not read gx's secrets to get one.

Have playwright-cli answer a made-up URL with the file and the header. Write this script to a file with the file write tool:

```js
async page => {
  await page.route('https://sandbox.invalid/page.html', route => route.fulfill({
    path: '<absolute path of the page>',
    contentType: 'text/html',
    headers: { 'content-security-policy': "sandbox allow-scripts; connect-src 'none'" },
  }));
  await page.goto('https://sandbox.invalid/page.html');
}
```

Run `playwright-cli open`, then `playwright-cli --raw run-code --filename=<absolute path of the script>`. Use the page's controls, read `playwright-cli console` for errors, then run `playwright-cli close`. For the browser and config, see [Open parameters](../gx-playwright-cli/SKILL.md#open-parameters).

For a [pick file](UI.md#pick-file), run `playwright-cli open --mobile` instead: it gives touch, a device scale and a mobile viewport. Keep the route and its header, and replace the `page.goto` line with:

```js
  await page.setViewportSize({ width: 390, height: 844 });
  await page.goto('https://sandbox.invalid/page.html');
  const read = () => page.evaluate(() => ({
    variant: document.querySelector('[data-v]:not([hidden])')?.dataset.v,
    width: innerWidth,
    pageWidth: document.documentElement.scrollWidth,
    scale: visualViewport.scale,
  }));
  const before = await read();
  await page.getByRole('button', { name: 'Next variant' }).tap();
  await page.waitForFunction(v => document.querySelector('[data-v]:not([hidden])')?.dataset.v !== v, before.variant);
  return [before, await read()];
```

It passes when `variant` changes, `width` and `pageWidth` are both 390, and `scale` is 1. Run `playwright-cli screenshot` and look at the image: the version must show, not a blank page.

## Text another program prints

A mock may show a message, error line or dialog text that a program outside the project prints (an error line from a CLI tool, the output of a version control command).

- Look for the real wording first, in the research and as gx-grilling's [Sourced facts](../gx-grilling/SKILL.md#sourced-facts) says. When a source exists, copy the text word for word.
- With no source, the text may be a sample. Mark the element that holds it with the attribute `data-mock-sample`. In a hand-written mock, add a visible note "Sample text, not final" on the mock page, outside every `data-mock-state` section, so state and part screenshots do not change. `gx mock save` writes that note itself.
- The Resolution of the prototype ticket lists each such text with its source, or the word sample.
- Unknown wording alone holds no question and files no probe. A behaviour that depends on the exact wording (code that matches or parses it) is still a fact that needs a source.

## In gx

- Token file: [gx/tokens.css](gx/tokens.css)
- Base layer: [gx/base.css](gx/base.css)
- Fonts: [gx/fonts.css](gx/fonts.css)
- Component, icon and font pointers: [gx/README.md](gx/README.md)

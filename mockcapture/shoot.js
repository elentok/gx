async caller => {
  const job = __JOB__;
  const opts = { scale: 'css', animations: 'disabled', caret: 'hide', timeout: 5000 };
  // A tab of its own: the open page and its state belong to the caller.
  const page = await caller.context().newPage();
  try {
    await page.route(job.url, route => route.fulfill({
      path: job.file,
      contentType: 'text/html; charset=utf-8',
      headers: job.headers,
    }));
    await page.setViewportSize({ width: job.width, height: job.height });
    await page.goto(job.url);
    await page.evaluate(async () => {
      await document.fonts.ready;
      await new Promise(done => requestAnimationFrame(() => requestAnimationFrame(done)));
    });
    const root = job.section === null ? page : page.locator('[data-mock-state]').nth(job.section);
    // Where the shot starts in the page, for the boxes of the parts.
    let from = { x: 0, y: 0 };
    // Before the parts: a part screenshot scrolls the page.
    if (job.section === null) {
      await page.screenshot({ ...opts, path: job.image });
    } else {
      // An element screenshot scrolls the section into view and reads its box at a
      // different offset than the scroll ends at. Read the absolute box at scroll 0
      // and clip a full-page shot to it, so the image ignores scroll position.
      const box = await root.evaluate(async el => {
        document.documentElement.style.scrollBehavior = 'auto';
        window.scrollTo(0, 0);
        await new Promise(done => requestAnimationFrame(() => requestAnimationFrame(done)));
        const r = el.getBoundingClientRect();
        return { x: r.left + scrollX, y: r.top + scrollY, width: r.width, height: r.height };
      });
      await page.screenshot({ ...opts, fullPage: true, clip: box, path: job.image });
      from = box;
    }
    const partOf = part => root.locator('[data-mock-part=' + JSON.stringify(part.name) + ']');
    const boxes = {};
    for (const part of job.parts) {
      const target = partOf(part);
      if (!await target.isVisible()) continue;
      const r = await target.evaluate(el => {
        const b = el.getBoundingClientRect();
        return { x: b.left + scrollX, y: b.top + scrollY, width: b.width, height: b.height };
      });
      boxes[part.name] = { ...r, x: r.x - from.x, y: r.y - from.y };
    }
    const hidden = [];
    for (const part of job.parts) {
      const target = partOf(part);
      if (await target.isVisible()) await target.screenshot({ ...opts, path: part.image });
      else hidden.push(part.name);
    }
    return { hidden, boxes };
  } finally {
    await page.close();
  }
}

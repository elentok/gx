async page => {
  const job = __JOB__;
  const opts = { scale: 'css', animations: 'disabled', caret: 'hide', timeout: 5000 };
  await page.unroute(job.url);
  await page.route(job.url, route => route.fulfill({
    path: job.file,
    contentType: 'text/html; charset=utf-8',
    headers: job.headers,
  }));
  try {
    await page.setViewportSize({ width: job.width, height: job.height });
    await page.goto(job.url);
    await page.evaluate(async () => {
      await document.fonts.ready;
      await new Promise(done => requestAnimationFrame(() => requestAnimationFrame(done)));
    });
    const root = job.section === null ? page : page.locator('[data-mock-state]').nth(job.section);
    // Before the parts: a part screenshot scrolls the page.
    await (job.section === null ? page : root).screenshot({ ...opts, path: job.image });
    const hidden = [];
    for (const part of job.parts) {
      const target = root.locator('[data-mock-part=' + JSON.stringify(part.name) + ']');
      if (await target.isVisible()) await target.screenshot({ ...opts, path: part.image });
      else hidden.push(part.name);
    }
    return { hidden };
  } finally {
    await page.unroute(job.url);
  }
}

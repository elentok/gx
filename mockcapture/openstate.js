async page => {
  const job = __JOB__;
  const signIn = __SIGN_IN__;
  const step = __STEP__;
  const hide = __HIDE__;
  const reach = __REACH__;

  __SETTLE__

  // Always a new context: an alert in the session's own page breaks the session.
  const context = await limit(page.context().browser().newContext({
    viewport: { width: job.width, height: job.height },
    hasTouch: job.touch,
    // The fixture's certificate is its own, and the folder's browser config does
    // not reach a new context.
    ignoreHTTPSErrors: true,
  }), 10000);
  let kind = 'open';
  let click = '';
  let target;
  try {
    target = await limit(context.newPage(), 10000);
    const open = new Set();
    context.on('request', request => {
      if (request.resourceType() !== 'eventsource') open.add(request);
    });
    context.on('requestfinished', request => open.delete(request));
    context.on('requestfailed', request => open.delete(request));
    // A stream read with fetch never finishes either.
    context.on('response', response => {
      if (response.headers()['content-type']?.startsWith('text/event-stream')) {
        open.delete(response.request());
      }
    });

    // Never answered, and not waited for: the page is to be read while it is in flight.
    for (const text of job.holds) {
      await context.route(url => url.href.includes(text), route => { open.delete(route.request()); });
    }
    for (const { text, body } of job.answers) {
      await context.route(url => url.href.includes(text),
        route => route.fulfill({ status: 200, contentType: 'application/json', body }));
    }
    for (const text of job.fails) {
      await context.route(url => url.href.includes(text), route => route.abort());
    }

    const stillOpen = () => open.size ? 'request still open: ' +
      Array.from(open, request => request.method() + ' ' + request.url()).join(', ') : '';
    const settle = () => settled(target, job.settleMs, stillOpen);

    kind = 'sign-in';
    await limit(signIn(target), 20000);
    kind = 'open';
    // Not 'load': settle names the request that a load would only time out on.
    await target.goto(job.url, { waitUntil: 'commit', timeout: 20000 });
    for (const entry of job.clicks) {
      kind = 'settle';
      await settle();
      if (hide) await limit(target.evaluate(hide), 10000);
      kind = 'click';
      click = entry;
      if (entry.startsWith('press:')) await limit(target.keyboard.press(entry.slice(6)), 5000);
      else if (entry.startsWith('type:')) await limit(target.keyboard.type(entry.slice(5)), 30000);
      else await target.locator(entry).click({ timeout: 5000 });
      click = '';
    }
    kind = 'settle';
    // A page that waits on a background result also stops changing, so the parts
    // say when it is done. One that never shows is left to the caller to judge.
    // "Shown" is capture.js's rule.
    const end = Date.now() + job.settleMs;
    while (job.parts.length && Date.now() < end) {
      if (await limit(target.evaluate(parts => {
        const shown = new Set(Array.from(document.querySelectorAll('[data-mock-part]')).filter(element => {
          const box = element.getBoundingClientRect();
          return !element.closest('.mk-sw, mk-sw') &&
            element.checkVisibility({ visibilityProperty: true }) && box.width && box.height;
        }).map(element => element.getAttribute('data-mock-part')));
        return parts.every(part => shown.has(part));
      }, job.parts), end - Date.now()).catch(() => false)) break;
      await target.waitForTimeout(50);
    }
    await settle();
    kind = 'step';
    if (hide) await limit(target.evaluate(hide), 10000);
    return { value: await limit(step(target), 30000) };
  } catch (error) {
    const unreachable = kind === 'click' && job.leftOut.length > 0 &&
      await limit(reach(target, click, job.leftOut), 10000).catch(() => false);
    return { failure: { kind, click, message: error.message, unreachable } };
  } finally {
    await limit(context.close(), 10000).catch(() => {});
  }
}

async page => {
  const job = __JOB__;
  const names = job.parts.map(part => part.name);

  function extract({ names, section }) {
    const root = section === null ? document : document.querySelectorAll('[data-mock-state]')[section];
    if (!root) throw new Error('mock state section was not found');
    const origin = section === null
      ? { left: -window.scrollX, top: -window.scrollY }
      : root.getBoundingClientRect();
    const matches = new Map(names.map(name => [name, []]));
    for (const element of root.querySelectorAll('[data-mock-part]')) {
      matches.get(element.getAttribute('data-mock-part'))?.push(element);
    }
    const px = value => value + 'px';
    const borderOf = style => ['top', 'right', 'bottom', 'left'].map(side => {
      const property = 'border-' + side;
      const lineStyle = style.getPropertyValue(property + '-style');
      return lineStyle === 'none' || lineStyle === 'hidden' ? lineStyle : style.getPropertyValue(property);
    }).join(' | ');
    const skipped = new Set(['script', 'style', 'defs', 'title', 'desc', 'template', 'noscript', 'link', 'meta', 'br']);
    const interactive = new Set(['button', 'a', 'input', 'select', 'textarea', 'img', 'svg', 'hr', 'canvas', 'video']);
    const ownText = node => Array.from(node.childNodes).filter(child => child.nodeType === 3)
      .map(child => child.textContent).join(' ').trim().replace(/\s+/g, ' ');
    const clear = 'rgba(0, 0, 0, 0)';
    // A tree of the visible descendants. Elements with no look of their own
    // (no text, background, border, shadow or icon) are looked through, so
    // wrapper markup that differs between mock and build does not count.
    function descendants(parent, origin) {
      const out = [];
      for (const child of parent.children) {
        const tag = child.localName;
        if (skipped.has(tag)) continue;
        // A part that is compared on its own is not compared again as a child.
        if (names.includes(child.getAttribute('data-mock-part'))) continue;
        const style = getComputedStyle(child);
        if (style.display === 'none' || style.visibility !== 'visible') continue;
        const box = child.getBoundingClientRect();
        const text = ownText(child);
        const inSvg = child instanceof SVGElement;
        const shape = inSvg && tag !== 'svg' && tag !== 'g';
        const surface = style.backgroundColor !== clear || style.backgroundImage !== 'none' ||
          /solid|dashed|dotted|double/.test(['top', 'right', 'bottom', 'left']
            .filter(side => parseFloat(style.getPropertyValue('border-' + side + '-width')) > 0)
            .map(side => style.getPropertyValue('border-' + side + '-style')).join(' ')) ||
          style.boxShadow !== 'none';
        const visual = text || interactive.has(tag) || surface || shape;
        if (!visual || (!box.width && !box.height)) {
          out.push(...descendants(child, origin));
          continue;
        }
        const values = {
          box: px(box.width) + ' ' + px(box.height),
          'box-x': px(box.left - origin.left),
          'box-y': px(box.top - origin.top),
        };
        if (shape) {
          values.fill = style.fill;
          values.stroke = style.stroke;
        } else {
          values.background = style.background;
          values.border = borderOf(style);
          values['box-shadow'] = style.boxShadow;
          values.padding = style.padding;
          values.margin = style.margin;
          values.gap = style.gap;
          values.radius = style.borderRadius;
        }
        if (text || tag === 'svg') values.color = style.color;
        if (text) {
          values['font-family'] = style.fontFamily;
          values['font-size'] = style.fontSize;
          values['font-weight'] = style.fontWeight;
          values.text = text;
        }
        out.push({ tag, values, kids: descendants(child, origin) });
      }
      return out;
    }

    return names.map(name => {
      const elements = matches.get(name);
      if (elements.length === 0) return { status: 'missing' };
      if (elements.length > 1) return { status: 'duplicated' };
      const [element] = elements;
      const style = getComputedStyle(element);
      const box = element.getBoundingClientRect();
      if (!box.width || !box.height || style.visibility !== 'visible') return { status: 'hidden' };
      // Inactive borders and outlines still carry a computed currentColor.
      const border = borderOf(style);
      const outline = style.outlineStyle === 'none' ? 'none' : style.outline;
      const renderedText = element.innerText ?? (element.matches('text') ? element.textContent :
        Array.from(element.querySelectorAll('text'), node => node.textContent).join(' '));
      return {
        status: 'present',
        values: {
          box: px(box.width) + ' ' + px(box.height),
          'box-x': px(box.left - origin.left),
          'box-y': px(box.top - origin.top),
          color: style.color,
          background: style.background,
          border,
          outline,
          'box-shadow': style.boxShadow,
          fill: style.fill,
          stroke: style.stroke,
          transform: style.transform,
          'font-family': style.fontFamily,
          'font-size': style.fontSize,
          'font-weight': style.fontWeight,
          padding: style.padding,
          margin: style.margin,
          gap: style.gap,
          radius: style.borderRadius,
          'child-count': String(element.childElementCount),
          text: renderedText.trim().replace(/\s+/g, ' '),
        },
        tree: descendants(element, box),
      };
    });
  }

  // Measure the settled page, as capture.js does: a popover that scales in is
  // about 1.3% smaller while it opens, and every box would read wrong.
  const settle = async () => {
    await document.fonts.ready;
    await Promise.all(document.getAnimations()
      // A scroll-driven animation has its own timeline and never finishes on its own.
      .filter(a => a.playState === 'running' && a.timeline === document.timeline &&
        a.effect?.getComputedTiming().endTime !== Infinity)
      .map(a => a.finished.catch(() => {})));
    await new Promise(done => requestAnimationFrame(() => requestAnimationFrame(done)));
  };

  await page.evaluate(settle);
  const built = await page.evaluate(extract, { names, section: null });
  const mock = await page.context().newPage();
  try {
    await mock.route(job.url, route => route.fulfill({
      path: job.file,
      contentType: 'text/html; charset=utf-8',
      headers: job.headers,
    }));
    await mock.setViewportSize({ width: job.width, height: job.height });
    await mock.goto(job.url);
    await mock.evaluate(settle);
    const expected = await mock.evaluate(extract, { names, section: job.section });
    return {
      parts: Object.fromEntries(names.map((name, index) =>
        [name, { mock: expected[index], built: built[index] }])),
    };
  } finally {
    await mock.close();
  }
}

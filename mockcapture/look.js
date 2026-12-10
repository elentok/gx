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

    return names.map(name => {
      const elements = matches.get(name);
      if (elements.length === 0) return { status: 'missing' };
      if (elements.length > 1) return { status: 'duplicated' };
      const [element] = elements;
      const style = getComputedStyle(element);
      const box = element.getBoundingClientRect();
      if (!box.width || !box.height || style.visibility !== 'visible') return { status: 'hidden' };
      // Inactive borders and outlines still carry a computed currentColor.
      const border = ['top', 'right', 'bottom', 'left'].map(side => {
        const property = 'border-' + side;
        const lineStyle = style.getPropertyValue(property + '-style');
        return lineStyle === 'none' || lineStyle === 'hidden' ? lineStyle : style.getPropertyValue(property);
      }).join(' | ');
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
      };
    });
  }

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
    await mock.evaluate(async () => { await document.fonts.ready; });
    const expected = await mock.evaluate(extract, { names, section: job.section });
    return {
      parts: Object.fromEntries(names.map((name, index) =>
        [name, { mock: expected[index], built: built[index] }])),
    };
  } finally {
    await mock.close();
  }
}

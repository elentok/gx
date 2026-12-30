async page => {
  const job = __JOB__;
  const names = job.parts.map(part => part.name);

  function extract({ names, section, measure }) {
    const root = section === null ? document : document.querySelectorAll('[data-mock-state]')[section];
    if (!root) throw new Error('mock state section was not found');
    const originOf = () => section === null
      ? { left: -window.scrollX, top: -window.scrollY }
      : root.getBoundingClientRect();
    // offsetParent is null for a fixed element only when the viewport holds it.
    // SVG elements have no offsetParent, so their ancestors are asked instead.
    const holdsFixed = style =>
      ['transform', 'translate', 'rotate', 'scale', 'perspective', 'filter', 'backdropFilter']
        .some(name => style[name] && style[name] !== 'none') ||
      /paint|layout|strict|content/.test(style.contain) || /transform|perspective|filter/.test(style.willChange);
    const heldByViewport = element => {
      if (element instanceof HTMLElement) return element.offsetParent === null;
      for (let node = element.parentElement; node; node = node.parentElement) {
        if (holdsFixed(getComputedStyle(node))) return false;
      }
      return true;
    };
    const isFixed = element => {
      for (let node = element; node; node = node.parentElement) {
        if (getComputedStyle(node).position === 'fixed' && heldByViewport(node)) return true;
      }
      return false;
    };
    // Where an element is: in the viewport if fixed to it, else from the origin.
    const positionOf = (element, box, origin) => {
      const from = isFixed(element) ? { left: 0, top: 0 } : origin;
      return { left: box.left - from.left, top: box.top - from.top };
    };
    // Where an element is on the picture of this side, fixed or not. The picture
    // shows the real times, so these boxes are read before the swap.
    const pictureOrigin = originOf();
    const shown = new Map(measure
      ? Array.from(root.querySelectorAll('*'), element => [element, element.getBoundingClientRect()])
      : []);
    const rectOf = element => {
      const box = shown.get(element);
      return box
        ? { rect: { x: box.left - pictureOrigin.left, y: box.top - pictureOrigin.top, width: box.width, height: box.height } }
        : {};
    };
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
    const controls = new Set(['input', 'select', 'textarea']);
    const ownText = node => Array.from(node.childNodes).filter(child => child.nodeType === 3)
      .map(child => child.textContent).join(' ').trim().replace(/\s+/g, ' ');
    const clear = 'rgba(0, 0, 0, 0)';
    const surfaceOf = style => style.backgroundColor !== clear || style.backgroundImage !== 'none' ||
      /solid|dashed|dotted|double/.test(['top', 'right', 'bottom', 'left']
        .filter(side => parseFloat(style.getPropertyValue('border-' + side + '-width')) > 0)
        .map(side => style.getPropertyValue('border-' + side + '-style')).join(' ')) ||
      style.boxShadow !== 'none';
    // Opacity is not inherited, so a computed value alone misses a faded ancestor.
    const opacityOf = element => {
      let opacity = 1;
      for (let node = element; node; node = node.parentElement) opacity *= Number(getComputedStyle(node).opacity);
      return String(Math.round(opacity * 1000) / 1000);
    };
    // A text node keeps its written case, so text-transform is applied here.
    const casedText = (text, style) => ({
      uppercase: value => value.toUpperCase(),
      lowercase: value => value.toLowerCase(),
      capitalize: value => value.replace(/(^|\s)\S/g, first => first.toUpperCase()),
    }[style.textTransform]?.(text) ?? text);
    const inSample = element => element.closest('[data-mock-sample]') !== null;
    // Every word an element shows, inner elements included. innerText would
    // keep sample and faded words, and an SVG element has none.
    const shownWords = element => {
      const words = [];
      const collect = node => {
        const style = getComputedStyle(node);
        for (const child of node.childNodes) {
          if (child.nodeType === 3 && style.visibility === 'visible') words.push(casedText(child.textContent, style));
          if (child.nodeType !== 1 || skipped.has(child.localName) || child.hasAttribute('data-mock-sample')) continue;
          const own = getComputedStyle(child);
          if (own.display !== 'none' && own.opacity !== '0') collect(child);
        }
      };
      if (!inSample(element)) collect(element);
      return words.join(' ').trim().replace(/\s+/g, ' ');
    };
    const itemCount = element =>Array.from(element.childNodes).filter(child => {
      if (child.nodeType === 3) return child.textContent.trim() !== '';
      if (child.nodeType !== 1) return false;
      const style = getComputedStyle(child);
      return style.display !== 'none' && style.position !== 'absolute' && style.position !== 'fixed';
    }).length;
    // Values that change the screen only on some elements. moot names those
    // that cannot change it on this one.
    const conditional = (element, style, text) => {
      const tag = element.localName;
      const written = text || controls.has(tag);
      const values = {
        color: style.color,
        'font-family': style.fontFamily,
        'font-size': style.fontSize,
        'font-weight': style.fontWeight,
        padding: style.padding,
        gap: style.gap,
        radius: style.borderRadius,
      };
      const moot = [];
      if (!written && tag !== 'svg') moot.push('color');
      if (!written) moot.push('font-family', 'font-size', 'font-weight', 'padding');
      if (!/flex|grid/.test(style.display) || itemCount(element) < 2) moot.push('gap');
      if (!surfaceOf(style) && style.overflow === 'visible' && !['img', 'canvas', 'video'].includes(tag)) {
        moot.push('radius');
      }
      return { values, moot };
    };
    // A tree of the visible descendants. Elements with no look of their own
    // (no text, background, border, shadow or icon) are looked through, so
    // wrapper markup that differs between mock and build does not count.
    function descendants(parent, partAt, origin) {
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
        const visual = text || interactive.has(tag) || surfaceOf(style) || shape;
        if (!visual || (!box.width && !box.height)) {
          out.push(...descendants(child, partAt, origin));
          continue;
        }
        const at = positionOf(child, box, origin);
        const values = {
          opacity: opacityOf(child),
          box: px(box.width) + ' ' + px(box.height),
          'box-x': px(at.left - partAt.left),
          'box-y': px(at.top - partAt.top),
        };
        let moot = [];
        if (shape) {
          values.fill = style.fill;
          values.stroke = style.stroke;
        } else {
          values.background = style.background;
          values.border = borderOf(style);
          values['box-shadow'] = style.boxShadow;
          const some = conditional(child, style, text);
          Object.assign(values, some.values);
          moot = some.moot;
        }
        if (text) values.text = casedText(text, style);
        const words = shownWords(child);
        out.push({ tag, values, words, moot, sample: inSample(child), kids: descendants(child, partAt, origin), ...rectOf(child) });
      }
      return out;
    }

    __FIXED_TIMES__

    const readParts = origin => names.map(name => {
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
      const at = positionOf(element, box, origin);
      const tree = descendants(element, at, origin);
      const own = ownText(element);
      const some = conditional(element, style, own);
      const values = {
        opacity: opacityOf(element),
        box: px(box.width) + ' ' + px(box.height),
        'box-x': px(at.left),
        'box-y': px(at.top),
        background: style.background,
        border,
        outline,
        'box-shadow': style.boxShadow,
        transform: style.transform,
        ...some.values,
        fill: style.fill,
        stroke: style.stroke,
        // Inner words are compared on their own element rows.
        text: casedText(own, style),
      };
      if (!(element instanceof SVGElement)) some.moot.push('fill', 'stroke');
      return {
        status: 'present',
        values,
        moot: some.moot,
        tree,
        sample: inSample(element),
        live: element.closest('[data-mock-live]') !== null,
        ...rectOf(element),
      };
    });

    // The origin is read inside, so that the compared values ignore the real times.
    const scope = section === null ? document.documentElement : root;
    return withFixedTimes(scope, root, skipped, () => readParts(originOf()));
  }

  __SETTLE__

  // Measure the settled page: a popover that scales in is about 1.3% smaller
  // while it opens, and every box would read wrong.
  const settle = (target, side) => settled(target, job.settleMs).catch(error => {
    throw new Error('the ' + side + ' page did not settle: ' + error.message);
  });

  // Takes hover, focus and active highlights away. A blur or a mouse leaving can
  // close a popover, so the page's own listeners must not hear them.
  const unhighlight = async target => {
    await target.evaluate(() => {
      window.__gxQuiet = new AbortController();
      const swallow = event => event.stopImmediatePropagation();
      for (const type of ['blur', 'focusout', 'mouseout', 'mouseleave', 'pointerout', 'pointerleave']) {
        window.addEventListener(type, swallow, { capture: true, signal: window.__gxQuiet.signal });
      }
      document.activeElement?.blur?.();
      for (const element of document.querySelectorAll('*')) {
        for (const name of ['hover', 'focus', 'focus-visible', 'focus-within', 'active']) {
          element.removeAttribute('data-mock-ps-' + name);
        }
      }
    });
    await target.mouse.move(-1, -1);
  };

  // Scrolls the boxes under the root to stored positions. A box is known by the
  // nearest part around it and its order among that part's scroll boxes. With
  // no positions given, the page's own stored ones are used and returned.
  function scrollBoxes({ section, stored }) {
    const root = section === null ? document : document.querySelectorAll('[data-mock-state]')[section];
    const marked = '[data-mock-scroll-left], [data-mock-scroll-top]';
    const scrollable = element => {
      const { overflowX, overflowY } = getComputedStyle(element);
      const overflow = [overflowX, overflowY];
      if (overflow.some(value => value === 'auto' || value === 'scroll')) return true;
      return (overflow.includes('hidden') || element.localName === 'input') &&
        (element.scrollWidth > element.clientWidth || element.scrollHeight > element.clientHeight);
    };
    const counts = new Map();
    const boxes = [];
    for (const element of root?.querySelectorAll('*') ?? []) {
      if (element === document.documentElement) continue;
      if (!scrollable(element) && !(stored === null && element.matches(marked))) continue;
      const part = element.closest('[data-mock-part]')?.getAttribute('data-mock-part') ?? '';
      const index = (counts.get(part) ?? 0) + 1;
      counts.set(part, index);
      boxes.push({ element, part, index });
    }
    const targets = stored ?? boxes.filter(box => box.element.matches(marked)).map(({ element, part, index }) => ({
      part,
      index,
      left: Number(element.getAttribute('data-mock-scroll-left')),
      top: Number(element.getAttribute('data-mock-scroll-top')),
    }));
    const unmatched = [];
    for (const target of targets) {
      const box = boxes.find(box => box.part === target.part && box.index === target.index);
      if (!box) {
        unmatched.push(target);
        continue;
      }
      window.__gxScrolled?.push([box.element, box.element.scrollLeft, box.element.scrollTop]);
      box.element.scrollTo({ left: target.left, top: target.top, behavior: 'instant' });
    }
    return { targets, unmatched };
  }

  // The picture that the boxes of a measuring job point into.
  const picture = async (target, section) => {
    if (!job.measure) return undefined;
    const shot = section === null
      ? await target.screenshot({ fullPage: true })
      : await target.locator('[data-mock-state]').nth(section).screenshot();
    return shot.toString('base64');
  };

  if (!job.highlight) await unhighlight(page);
  let expected, stored, pageAt, mockPicture;
  const mock = await page.context().newPage();
  try {
    await mock.route(job.url, route => route.fulfill({
      path: job.file,
      contentType: 'text/html; charset=utf-8',
      headers: job.headers,
    }));
    await mock.setViewportSize({ width: job.width, height: job.height });
    await mock.goto(job.url);
    if (!job.highlight) await unhighlight(mock);
    await settle(mock, 'mock');
    stored = (await mock.evaluate(scrollBoxes, { section: job.section, stored: null })).targets;
    // A saved mock's own script has scrolled its page. A section mock stores no page scroll.
    pageAt = job.section === null ? await mock.evaluate(() => ({ left: window.scrollX, top: window.scrollY })) : null;
    await settle(mock, 'mock');
    expected = await mock.evaluate(extract, { names, section: job.section, measure: job.measure });
    mockPicture = await picture(mock, job.section);
  } finally {
    await mock.close();
  }

  // The page belongs to the caller: put its scroll and animations back
  // afterwards, and let it hear the swallowed events again.
  try {
    await settle(page, 'built');
    await page.evaluate(pageAt => {
      window.__gxScrolled = [[window, window.scrollX, window.scrollY]];
      if (pageAt) window.scrollTo({ ...pageAt, behavior: 'instant' });
    }, pageAt);
    const { unmatched } = await page.evaluate(scrollBoxes, { section: null, stored });
    await settle(page, 'built');
    const built = await page.evaluate(extract, { names, section: null, measure: job.measure });
    // A part is there by the rule that makes a capture keep it.
    // A capture refuses two such parts of one name outside the version switcher.
    const { absent, repeated } = await page.evaluate(presence => {
      const shown = [...document.querySelectorAll('[data-mock-part]')].filter(element => {
        const box = element.getBoundingClientRect();
        return element.checkVisibility({ visibilityProperty: true }) && box.width && box.height;
      });
      const nameOf = element => element.getAttribute('data-mock-part');
      const present = new Set(shown.map(nameOf));
      const named = shown.filter(element => !element.closest('.mk-sw, mk-sw')).map(nameOf);
      return {
        absent: presence.filter(name => !present.has(name)),
        repeated: [...new Set(named.filter((name, index) => named.indexOf(name) !== index))],
      };
    }, job.presence ?? []);
    const builtPicture = await picture(page, null);
    return {
      absent,
      repeated,
      mock_png: mockPicture,
      built_png: builtPicture,
      parts: Object.fromEntries(names.map((name, index) =>
        [name, { mock: expected[index], built: built[index] }])),
      unmatched,
    };
  } finally {
    await page.evaluate(() => {
      for (const [target, left, top] of window.__gxScrolled ?? []) {
        target.scrollTo({ left, top, behavior: 'instant' });
      }
      delete window.__gxScrolled;
      for (const [animation, { time, running }] of window.__gxHeld ?? []) {
        animation.currentTime = time;
        if (running) animation.play();
      }
      delete window.__gxHeld;
      window.__gxQuiet?.abort();
    });
  }
}

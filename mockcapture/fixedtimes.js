    // The time rule of look.js, placed inside its extract: page.evaluate sends
    // only that function to the page.
    //
    // A live time differs between the mock and the build on every run, so both
    // sides are measured with one fixed text for each kind of time. read runs
    // while the fixed texts are in place, and the page is put back after it.
    // Elements with a name in skipped keep their text.
    const withFixedTimes = (scope, root, skipped, read) => {
      const unit = "(?:weeks?|days?|hours?|hrs?|minutes?|mins?|seconds?|secs?|w|d|h|m|s)"
      const length = `<?\\d+\\s?${unit}(?:\\s?\\d+\\s?${unit})*`
      const clock = "\\d{1,2}(?::\\d{2}(?::\\d{2})?(?:\\s?[AP]M)?|\\s?[AP]M)"
      const month = "(?:Jan(?:uary)?|Feb(?:ruary)?|Mar(?:ch)?|Apr(?:il)?|May|June?|July?|Aug(?:ust)?|Sep(?:t(?:ember)?)?|Oct(?:ober)?|Nov(?:ember)?|Dec(?:ember)?)"
      const weekday = "(?:Mon|Tue|Wed|Thu|Fri|Sat|Sun)(?:[a-z]*day)?(?: \\d{1,2}(?![\\d:/]|\\s?[AP]M))?"
      const day = `(?:[Tt]oday|[Yy]esterday|[Tt]omorrow|${weekday})`
      const date = `(?:\\d{4}-\\d{2}-\\d{2}(?:T\\d{2}:\\d{2}(?::\\d{2}(?:\\.\\d+)?)?Z?)?|\\d{1,2}/\\d{1,2}/\\d{4}|${month} \\d{1,2}(?:, \\d{4})?|\\d{1,2} ${month}(?: \\d{4})?|${day})`
      const point = `(?:${date}|${clock})(?:,? (?:${date}|${clock}))*`
      const rule = new RegExp(`(?<![\\w.:-])(?:(${point})|just now|${length} ago|(${length}))(?![\\w:-])`, "g")
      const fixedText = ([, isPoint, isLength]) => isPoint ? '00:00' : isLength ? '0m' : '0m ago';

      const swapped = [];
      // A page can split one time over several nodes, so neighbours are matched as
      // one text. The nodes stay, because the page's framework holds them.
      const swapRun = nodes => {
        const text = nodes.map(node => node.nodeValue).join('');
        const matches = [...text.matchAll(rule)];
        let start = 0;
        for (const node of nodes) {
          const end = start + node.nodeValue.length;
          let value = '';
          let at = start;
          for (const match of matches) {
            const to = match.index + match[0].length;
            if (to <= start || match.index >= end) continue;
            value += text.slice(at, Math.max(at, match.index));
            if (match.index >= start) value += fixedText(match);
            at = to;
          }
          value += text.slice(at, end);
          if (value !== node.nodeValue) {
            swapped.push([node, node.nodeValue]);
            node.nodeValue = value;
          }
          start = end;
        }
      };
      const swapTimes = element => {
        if (skipped.has(element.localName)) return;
        let run = [];
        for (const child of element.childNodes) {
          if (child.nodeType === 3) run.push(child);
          if (child.nodeType !== 1) continue;
          swapRun(run);
          run = [];
          swapTimes(child);
        }
        swapRun(run);
      };

      // The browser moves a scroll box when the text above its view changes
      // height. A state element can be such a box, and querySelectorAll does not
      // return the element it is called on.
      const scrolls = [window, ...(root instanceof Element ? [root] : []), ...root.querySelectorAll('*')]
        .map(target => target === window
          ? [target, window.scrollX, window.scrollY]
          : [target, target.scrollLeft, target.scrollTop])
        .filter(([, left, top]) => left || top);
      const putScrollsBack = () => {
        for (const [target, left, top] of scrolls) target.scrollTo({ left, top, behavior: 'instant' });
      };

      try {
        swapTimes(scope);
        putScrollsBack();
        return read();
      } finally {
        for (const [node, value] of swapped) node.nodeValue = value;
        putScrollsBack();
      }
    };

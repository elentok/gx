  // The one rule for "the page has stopped changing", for openstate.js and
  // look.js.

  // Playwright gives page.evaluate and a caller's step no time limit of their own.
  const limit = (promise, ms) => {
    let timer;
    const late = new Promise((_, fail) => {
      timer = setTimeout(() => fail(new Error('no answer after ' + ms + 'ms')), ms);
    });
    return Promise.race([promise, late]).finally(() => clearTimeout(timer));
  };

  // Holds endless animations at their first frame and says what still moves.
  // __gxHeld keeps what they were, for a page that goes on living.
  const probe = () => {
    let running = false;
    window.__gxHeld ??= new Map();
    for (const animation of document.getAnimations()) {
      // A scroll-driven animation has its own timeline and only moves on scroll.
      if (animation.timeline !== document.timeline) continue;
      if (animation.effect?.getComputedTiming().endTime === Infinity) {
        if (!window.__gxHeld.has(animation)) {
          window.__gxHeld.set(animation, { time: animation.currentTime, running: animation.playState === 'running' });
        }
        animation.pause();
        animation.currentTime = 0;
      } else if (animation.playState === 'running') {
        running = true;
      }
    }
    if (document.readyState !== 'complete') return 'the page is still loading';
    if (document.fonts.status !== 'loaded') return 'fonts are still loading';
    return running ? 'a finite animation is still running' : '';
  };

  // Waits until the painted page has been unchanged for 300ms. pending names what
  // else is not done yet.
  const settled = async (target, ms, pending = () => '') => {
    const end = Date.now() + ms;
    let painted = null;
    let since = 0;
    let why = '';
    while (Date.now() < end) {
      const left = end - Date.now();
      // A check cut short by the deadline keeps the reason found before it.
      let moving = await limit(target.evaluate(probe), left).catch(error => why || error.message);
      moving = pending() || moving;
      const shot = moving ? null :
        await target.screenshot({ timeout: Math.max(1, end - Date.now()) }).catch(() => null);
      if (!shot) {
        painted = null;
        why = moving || why;
      } else if (!painted || !shot.equals(painted)) {
        painted = shot;
        since = Date.now();
        why = 'the page keeps repainting';
      } else if (Date.now() - since >= 300) {
        return;
      }
      await target.waitForTimeout(50);
    }
    throw new Error(why);
  };

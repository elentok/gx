// Turns the page, as it looks now, into one standalone document. Run it as `(<this file>)(settleMedia)`.
// It returns { doc, sample, matched } and throws on anything it cannot carry over. It edits a clone only.
// The parts named in leftOut are removed; matched says which of the names it found.
async (settleMedia, leftOut = []) => {
  const SWITCHER = ".mk-sw, mk-sw"
  const SWITCHER_SELECTOR = /\.mk-sw(?![\w-])/
  const PSEUDO = ["hover", "focus", "focus-visible", "focus-within", "active"]
  // Strings and escapes match first, so a pseudo-class inside them is left alone.
  const PSEUDO_TOKEN =
    /("(?:\\.|[^"\\])*"|'(?:\\.|[^'\\])*'|\\.)|:(focus-visible|focus-within|focus|hover|active)(?![-\w(])/gi
  // The same for url(): one inside a string, or naming a namespace, is not an asset.
  const URL_TOKEN =
    /(@namespace[^;]*;|"(?:\\[\s\S]|[^"\\\n])*"|'(?:\\[\s\S]|[^'\\\n])*')|(?<![-\w\\])url\(\s*(?:"((?:\\[\s\S]|[^"\\])*)"|'((?:\\[\s\S]|[^'\\])*)'|([^"'()\s]*))\s*\)/gi

  const frame = () => new Promise((done) => requestAnimationFrame(done))
  await document.fonts.ready
  await Promise.all(
    document
      .getAnimations()
      // A scroll-driven animation has its own timeline and never finishes on its own.
      .filter(
        (a) =>
          a.playState === "running" &&
          a.timeline === document.timeline &&
          a.effect?.getComputedTiming().endTime !== Infinity,
      )
      .map((a) => a.finished.catch(() => {})),
  )
  await frame()
  await frame()

  // Everything up to the first await below reads one moment of the live page.
  const inert = document.implementation.createHTMLDocument("")
  const clone = inert.importNode(document.documentElement, true)
  const live = [document.documentElement, ...document.documentElement.querySelectorAll("*")]
  const copies = [clone, ...clone.querySelectorAll("*")]
  const copyOf = new Map(live.map((el, i) => [el, copies[i]]))
  // Before anything reads the copies, so that nothing of a left-out part is fetched.
  const matched = new Set()
  for (const el of live) {
    const name = el.getAttribute("data-mock-part")
    if (name === null || !leftOut.includes(name) || el.closest(SWITCHER)) continue
    matched.add(name)
    const box = el.getBoundingClientRect()
    if (el.checkVisibility({ visibilityProperty: true }) && box.width && box.height) {
      throw new Error(`left-out part "${name}" is still visible`)
    }
    copyOf.get(el)?.remove()
    for (const gone of [el, ...el.querySelectorAll("*")]) copyOf.delete(gone)
  }
  const scrollX = Math.round(window.scrollX)
  const scrollY = Math.round(window.scrollY)
  // The root is left out: the window scroll covers it. A column-reverse box scrolls to negative values.
  for (const [el, copy] of copyOf) {
    if (el === document.documentElement) continue
    if (el.scrollLeft) copy.setAttribute("data-mock-scroll-left", el.scrollLeft)
    if (el.scrollTop) copy.setAttribute("data-mock-scroll-top", el.scrollTop)
  }

  for (const name of PSEUDO) {
    for (const el of document.querySelectorAll(":" + name)) {
      copyOf.get(el)?.setAttribute("data-mock-ps-" + name, "")
    }
  }

  const images = []
  const partNames = new Set()
  for (const [el, copy] of copyOf) {
    const tag = el.localName
    if (tag === "input") {
      if (el.type === "password" || el.type === "file") copy.removeAttribute("value")
      else if (el.type === "checkbox" || el.type === "radio") {
        copy.toggleAttribute("checked", el.checked)
        // A button with no value attribute keeps its default label, so it gets none.
      } else if (el.value || el.hasAttribute("value")) {
        copy.setAttribute("value", el.value)
      }
    } else if (tag === "textarea") {
      // The parser drops a first newline, so one that belongs to the value is doubled.
      copy.textContent = el.value.startsWith("\n") ? "\n" + el.value : el.value
    } else if (tag === "option") {
      copy.toggleAttribute("selected", el.selected)
    } else if (tag === "img") {
      const url = el.currentSrc || el.src
      if (url) images.push({ copy, url })
      copy.removeAttribute("srcset")
      copy.removeAttribute("sizes")
      if (el.parentElement?.localName === "picture") {
        for (const source of el.parentElement.querySelectorAll(":scope > source")) {
          copyOf.get(source)?.remove()
        }
      }
    } else if (el instanceof SVGImageElement) {
      if (el.href.baseVal) images.push({ copy, url: new URL(el.href.baseVal, el.baseURI).href })
    } else if (el instanceof SVGUseElement && el.href.baseVal && !el.href.baseVal.startsWith("#")) {
      const url = new URL(el.href.baseVal, el.baseURI)
      if (url.href.split("#")[0] !== document.URL.split("#")[0]) {
        throw new Error("SVG use points at another file: " + url.href)
      }
      copy.removeAttributeNS("http://www.w3.org/1999/xlink", "href")
      copy.setAttribute("href", url.hash)
    }

    if (el.hasAttribute("data-mock-part") && !el.closest(SWITCHER)) {
      const box = el.getBoundingClientRect()
      const name = el.getAttribute("data-mock-part")
      if (!el.checkVisibility({ visibilityProperty: true }) || !box.width || !box.height) {
        copy.removeAttribute("data-mock-part")
      } else if (partNames.has(name)) {
        throw new Error(`two rendered parts are named "${name}"`)
      } else {
        partNames.add(name)
      }
    }
  }

  const absolute = (text, base) =>
    text.replace(URL_TOKEN, (match, skip, double, single, bare) => {
      const target = skip ? "" : unescapeCSS(double ?? single ?? bare)
      if (!target || target.startsWith("#") || /^data:/i.test(target)) return match
      return cssURL(new URL(target, base).href)
    })
  const cssURL = (url) => `url("${url.replace(/["\\]/g, "\\$&")}")`
  const unescapeCSS = (text) =>
    text.replace(/\\(?:([0-9a-f]{1,6})\s?|([\s\S]))/gi, (_, hex, char) =>
      hex ? String.fromCodePoint(parseInt(hex, 16)) : char,
    )
  const frozen = (selector) =>
    selector.replace(PSEUDO_TOKEN, (match, skip, name) =>
      skip ? match : `[data-mock-ps-${name.toLowerCase()}]`,
    )

  // iOS Safari reads only the prefixed property, and Chrome serializes it without the prefix.
  const prefixed = (style) => {
    const value = style.getPropertyValue("text-size-adjust")
    const important = style.getPropertyPriority("text-size-adjust") ? " !important" : ""
    return value === "" ? "" : `-webkit-text-size-adjust: ${value}${important};`
  }

  // Chrome drops the var() text of a shorthand that a longhand overrides, so cssText holds
  // `padding-right: ;`. The raw text is gone from the CSSOM, so fill each empty declaration from a
  // matching element's computed value.
  const declarations = (style, selector) =>
    [serialized(style, selector), prefixed(style)].filter(Boolean).join(" ")
  const serialized = (style, selector) => {
    const names = [...style]
    if (!names.some((p) => style.getPropertyValue(p) === "")) return style.cssText
    let el = null
    try {
      el = document.querySelector(selector)
    } catch {}
    return names
      .map((p) => {
        let value = style.getPropertyValue(p)
        if (value === "" && el) value = getComputedStyle(el).getPropertyValue(p)
        const important = style.getPropertyPriority(p) ? " !important" : ""
        return value === "" ? "" : `${p}: ${value}${important};`
      })
      .filter(Boolean)
      .join(" ")
  }

  // A saved touch state is viewed with a mouse, so each feature that tells the two apart becomes
  // this browser's answer. Replacing the feature alone keeps `and`, `not` and comma lists right.
  const POINTER_FEATURE = /\(\s*(?:any-)?(?:hover|pointer)\s*(?::\s*[\w-]+\s*)?\)/gi
  const media = (text) =>
    settleMedia
      ? text.replace(POINTER_FEATURE, (feature) =>
          matchMedia(feature).matches ? "(min-width: 0px)" : "(max-width: 0px)",
        )
      : text

  const linked = new Set()
  // `parent` is the selector of the enclosing style rule, which a nested rule's `&` stands for.
  const rule = (r, base, parent) => {
    if (r instanceof CSSImportRule) {
      const url = new URL(r.href, base).href
      linked.add(url)
      let css = r.styleSheet ? sheet(r.styleSheet, url) : ""
      if (r.supportsText) css = `@supports (${r.supportsText}) {\n${css}\n}`
      if (r.layerName !== null) css = `@layer ${r.layerName} {\n${css}\n}`
      return r.media.length ? `@media ${media(r.media.mediaText)} {\n${css}\n}` : css
    }
    const children = (inside) => [...r.cssRules].map((c) => rule(c, base, inside)).join("\n")
    if (r instanceof CSSStyleRule) {
      if (SWITCHER_SELECTOR.test(r.selectorText)) return ""
      const full = parent ? r.selectorText.replaceAll("&", `:is(${parent})`) : r.selectorText
      const body = absolute(declarations(r.style, full), base)
      return `${frozen(r.selectorText)} { ${body} ${children(full)} }`
    }
    // Declarations that follow a nested rule have a style and no selector of their own.
    if (window.CSSNestedDeclarations && r instanceof CSSNestedDeclarations) {
      return absolute(declarations(r.style, parent), base)
    }
    if (r instanceof CSSGroupingRule && !(window.CSSPageRule && r instanceof CSSPageRule)) {
      let prelude = r.cssText.slice(0, r.cssText.indexOf("{")).trim()
      if (prelude.startsWith("@scope")) prelude = frozen(prelude)
      if (r instanceof CSSMediaRule) prelude = media(prelude)
      return `${prelude} {\n${children(parent)}\n}`
    }
    return absolute(r.cssText, base)
  }
  const sheet = (s, base) => {
    if (s.disabled) return ""
    let rules
    try {
      rules = [...s.cssRules]
    } catch (err) {
      throw new Error(`cannot read the style sheet ${s.href}: ${err.message}`)
    }
    return rules.map((r) => rule(r, base, "")).join("\n")
  }

  for (const link of document.querySelectorAll("link[rel~=stylesheet][href]")) {
    if (!link.disabled && !link.relList.contains("alternate")) linked.add(link.href)
  }
  // gx's own hiding rule is not part of the page.
  const own = [...document.styleSheets].filter((s) => !s.ownerNode?.hasAttribute("data-mock-hide"))
  const sheets = [...own, ...document.adoptedStyleSheets].map((s) => {
    const css = sheet(s, s.href ?? s.ownerNode?.baseURI ?? document.baseURI)
    return s.media.length && !s.disabled ? `@media ${media(s.media.mediaText)} {\n${css}\n}` : css
  })

  const styled = []
  for (const [el, copy] of copyOf) {
    const style = copy.getAttribute("style")
    if (style?.includes("url(")) styled.push({ copy, style: absolute(style, el.baseURI) })
  }

  const request = async (url) => {
    let response
    try {
      response = await fetch(url)
    } catch (err) {
      throw new Error(`cannot fetch ${url}: ${err.message}`)
    }
    if (!response.ok) throw new Error(`cannot fetch ${url}: status ${response.status}`)
    return response
  }
  // A style sheet that answered with an error status can look like an empty one in the CSSOM.
  await Promise.all([...linked].map(request))

  const assets = new Map()
  const dataURL = (url) => {
    if (/^data:/i.test(url)) return Promise.resolve(url)
    if (!assets.has(url)) {
      const read = async () => {
        const blob = await (await request(url)).blob()
        return new Promise((done, fail) => {
          const reader = new FileReader()
          reader.onload = () => done(reader.result)
          reader.onerror = () => fail(new Error("cannot read " + url))
          reader.readAsDataURL(blob)
        })
      }
      assets.set(url, read())
    }
    return assets.get(url)
  }
  // Takes text whose url() targets are already absolute.
  const inline = async (text) => {
    const found = new Map()
    for (const [, skip, double, single, bare] of text.matchAll(URL_TOKEN)) {
      const target = skip ? "" : unescapeCSS(double ?? single ?? bare)
      if (!target || target.startsWith("#") || /^data:/i.test(target)) continue
      const [url, fragment] = target.split(/(?=#)/)
      found.set(target, (await dataURL(url)) + (fragment ?? ""))
    }
    return text.replace(URL_TOKEN, (match, skip, double, single, bare) => {
      const data = skip ? undefined : found.get(unescapeCSS(double ?? single ?? bare))
      return data ? cssURL(data) : match
    })
  }

  const css = await inline(sheets.join("\n"))
  for (const { copy, style } of styled) copy.setAttribute("style", await inline(style))
  for (const { copy, url } of images) {
    const attr = copy.localName === "image" ? "href" : "src"
    copy.removeAttributeNS("http://www.w3.org/1999/xlink", "href")
    copy.setAttribute(attr, await dataURL(url))
  }

  const dropped = `script, link, style, base, template, meta[http-equiv], ${SWITCHER}`
  for (const el of clone.querySelectorAll(dropped)) el.remove()
  for (const el of [clone, ...clone.querySelectorAll("*")]) {
    for (const name of el.getAttributeNames()) {
      if (name.startsWith("on") || name === "autofocus") el.removeAttribute(name)
    }
  }

  // The serializer joins adjacent text nodes, which moves glyphs. A comment keeps them apart.
  const walker = inert.createTreeWalker(clone, NodeFilter.SHOW_TEXT)
  const joined = []
  for (let text = walker.nextNode(); text; text = walker.nextNode()) {
    if (
      text.nextSibling?.nodeType === Node.TEXT_NODE &&
      !text.parentElement.closest("textarea, title, style, option")
    ) {
      joined.push(text)
    }
  }
  for (const text of joined) text.after(inert.createComment(""))

  const head = clone.querySelector("head")
  if (!head.querySelector("meta[charset]")) {
    const meta = inert.createElement("meta")
    meta.setAttribute("charset", "utf-8")
    head.prepend(meta)
  }
  const style = inert.createElement("style")
  style.setAttribute("data-mock-inlined", "")
  // `\/` means `/` to CSS, and the HTML parser no longer sees an end tag.
  style.textContent = css.replace(/<\/(style)/gi, "<\\/$1")
  head.append(style)

  const scrolled = scrollX !== 0 || scrollY !== 0
  // The root's value rules the viewport, and an inline !important beats the app's smooth scrolling.
  if (scrolled) clone.style.setProperty("scroll-behavior", "auto", "important")

  // After the last CSSOM write above, which serializes the whole attribute again.
  for (const el of [clone, ...clone.querySelectorAll("[style]")]) {
    const extra = el.style && prefixed(el.style)
    if (extra) el.setAttribute("style", el.getAttribute("style").replace(/;?\s*$/, "; ") + extra)
  }

  // Asked of the clone, so a box that was dropped above does not count.
  const boxes = clone.querySelector("[data-mock-scroll-left], [data-mock-scroll-top]") !== null
  // A copy of mockcapture.ScrollRestore; a Go test holds the two together.
  const restore = boxes
    ? ';(() => { const restore = () => { for (const el of document.querySelectorAll("[data-mock-scroll-left], [data-mock-scroll-top]")) el.scrollTo({ left: el.getAttribute("data-mock-scroll-left"), top: el.getAttribute("data-mock-scroll-top"), behavior: "instant" }) }; restore(); addEventListener("load", restore); document.fonts.ready.then(restore) })()'
    : ""

  let doc = "<!doctype html>" + clone.outerHTML
  if (scrolled || boxes) {
    // Spliced into the string: an element would serialize as data-mock-scroll="", which lint refuses.
    const at = doc.lastIndexOf("</body>")
    const line = `<script data-mock-scroll>scrollTo(${scrollX}, ${scrollY})${restore}</script>`
    doc = doc.slice(0, at) + line + doc.slice(at)
  }
  return { doc, sample: clone.querySelector("[data-mock-sample]") !== null, matched: [...matched] }
}

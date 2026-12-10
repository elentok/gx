(async function serialize({ hook = null } = {}) {
  const root = document.documentElement.cloneNode(true)
  const assets = new Map()

  function embed(value, base) {
    if (!value || /^(?:data:|#)/i.test(value)) return value
    const url = new URL(value, base).href
    if (!assets.has(url)) {
      assets.set(url, fetch(url).then(async (response) => {
        if (!response.ok) throw new Error("Cannot inline " + url + ": " + response.status)
        const blob = await response.blob()
        return new Promise((resolve, reject) => {
          const reader = new FileReader()
          reader.onload = () => resolve(reader.result)
          reader.onerror = () => reject(reader.error)
          reader.readAsDataURL(blob)
        })
      }))
    }
    return assets.get(url)
  }

  async function rewriteCSS(css, base) {
    const matches = [...css.matchAll(/url\(\s*(?:"([^"]*)"|'([^']*)'|([^)]+?))\s*\)/gi)]
    const replacements = await Promise.all(
      matches.map(async ([, double, single, bare]) => 'url("' + await embed(double ?? single ?? bare, base) + '")'),
    )
    return css.replace(/url\(\s*(?:"[^"]*"|'[^']*'|[^)]+?)\s*\)/gi, () => replacements.shift())
  }

  const selector = 'link[rel~="stylesheet"], style'
  const originals = document.querySelectorAll(selector)
  const copies = [...root.querySelectorAll(selector)]
  const seen = new Set()
  // Emotion also inserts rules via CSSOM, leaving the style element's text empty.
  for (let index = copies.length - 1; index >= 0; index--) {
    const original = originals[index]
    const copy = copies[index]
    if (!original.sheet) {
      if (copy.localName === "link") throw new Error("Stylesheet did not load: " + original.href)
      continue
    }
    if (original.sheet.disabled) {
      copy.remove()
      continue
    }
    const rules = [...original.sheet.cssRules]
    if (rules.some((rule) => rule.type === CSSRule.IMPORT_RULE)) {
      throw new Error("Bundle CSS imports before capture: " + (original.sheet.href ?? document.URL))
    }
    const css = await rewriteCSS(rules.map((rule) => rule.cssText).join("\n"), original.sheet.href ?? document.baseURI)
    const media = original.sheet.media.mediaText
    const key = JSON.stringify([media, css])
    if (seen.has(key)) {
      copy.remove()
      continue
    }
    seen.add(key)
    const style = document.createElement("style")
    if (media) style.media = media
    // The HTML parser treats a closing style tag inside CSS as markup.
    style.textContent = css.replace(/<\/style/gi, "\\3c /style")
    copy.replaceWith(style)
  }

  root.querySelectorAll('script, link[rel~="preload"], link[rel~="prefetch"], link[rel~="modulepreload"]').forEach((node) => node.remove())
  // The browser may fetch favicon and manifest links even on a static page.
  root.querySelectorAll('link[rel~="icon"], link[rel~="manifest"]').forEach((node) => node.remove())
  const liveImages = [...document.querySelectorAll("img")]
  const copiesImages = [...root.querySelectorAll("img")]
  await Promise.all(copiesImages.map(async (copy, index) => {
    const image = liveImages[index]
    const source = image.currentSrc || image.getAttribute("src")
    if (source) copy.setAttribute("src", await embed(source, document.baseURI))
    copy.removeAttribute("srcset")
    copy.closest("picture")?.querySelectorAll("source").forEach((node) => node.remove())
  }))
  await Promise.all([...root.querySelectorAll("[src]:not(img)")].map(async (node) => {
    node.setAttribute("src", await embed(node.getAttribute("src"), document.baseURI))
  }))
  await Promise.all([...root.querySelectorAll("[style]")].map(async (node) => {
    node.setAttribute("style", await rewriteCSS(node.getAttribute("style"), document.baseURI))
  }))

  if (hook) {
    const matches = root.querySelectorAll(hook.selector)
    if (matches.length !== 1 || matches[0].hasAttribute("data-mock-part")) {
      throw new Error("Hook must target one element without a part: " + hook.selector)
    }
    matches[0].setAttribute("data-mock-part", hook.part)
  }
  return "<!doctype html>\n" + root.outerHTML + "\n"
})

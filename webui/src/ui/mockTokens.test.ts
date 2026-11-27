import { readFileSync } from "node:fs"
import { resolve } from "node:path"
import { describe, expect, it } from "vitest"
import { baseCss, fontsCss, outDir, toCss, tokensCss } from "../../scripts/mock-tokens"

const committed = (name: string): string =>
  readFileSync(resolve(__dirname, "../..", outDir, name), "utf8")

const lines = (...text: string[]): string => text.join("\n")

describe("toCss", () => {
  it("resolves nested & rules against the parent selector at every depth", () => {
    const css = toCss({
      ".a": { color: "red", "& p": { margin: 0, "&:hover": { color: "blue" } } },
    })
    expect(css).toBe(
      lines(
        ".a {",
        "  color: red;",
        "  .a p {",
        "    margin: 0;",
        "    .a p:hover {",
        "      color: blue;",
        "    }",
        "  }",
        "}",
      ),
    )
  })

  it("resolves & in each part of a comma list", () => {
    const css = toCss({ ".a": { "& b,& i": { margin: 0 } } })
    expect(css).toBe(lines(".a {", "  .a b, .a i {", "    margin: 0;", "  }", "}"))
  })

  it("does not split a comma inside parentheses", () => {
    const css = toCss({ ".a": { "&:where(.x,.y) p": { margin: 0 } } })
    expect(css).toBe(lines(".a {", "  .a:where(.x,.y) p {", "    margin: 0;", "  }", "}"))
  })

  it("resolves a bare & child to the parent, also for its children", () => {
    const css = toCss({ ".a": { "&": { "& p": { margin: 0 } } } })
    expect(css).toBe(lines(".a {", "  .a {", "    .a p {", "      margin: 0;", "    }", "  }", "}"))
  })

  it("keeps the outer parent for the children of an at-rule", () => {
    const css = toCss({ ".a": { "@media (hover: hover)": { "& p": { margin: 0 } } } })
    expect(css).toBe(
      lines(
        ".a {",
        "  @media (hover: hover) {",
        "    .a p {",
        "      margin: 0;",
        "    }",
        "  }",
        "}",
      ),
    )
  })

  it("leaves & unresolved at any depth inside @keyframes", () => {
    const css = toCss({
      ".a": {
        "@keyframes spin": {
          from: { opacity: 0 },
          "0%": { "& p": { margin: 0 } },
          "@media print": { "&": { opacity: 1 } },
        },
      },
    })
    expect(css).toBe(
      lines(
        ".a {",
        "  @keyframes spin {",
        "    from {",
        "      opacity: 0;",
        "    }",
        "    0% {",
        "      & p {",
        "        margin: 0;",
        "      }",
        "    }",
        "    @media print {",
        "      & {",
        "        opacity: 1;",
        "      }",
        "    }",
        "  }",
        "}",
      ),
    )
  })
})

describe("mock token files", () => {
  it("tokens.css matches a fresh run (run `pnpm run mock:tokens` in webui)", () => {
    expect(committed("tokens.css")).toBe(tokensCss())
  })

  it("base.css matches a fresh run (run `pnpm run mock:tokens` in webui)", () => {
    expect(committed("base.css")).toBe(baseCss())
  })

  it("fonts.css matches a fresh run (run `pnpm run mock:tokens` in webui)", () => {
    expect(committed("fonts.css")).toBe(fontsCss())
  })

  it("fonts.css inlines every face of src/ui/fonts.css and keeps no file path", () => {
    const css = fontsCss()
    expect(css.match(/^@font-face/gm)).toHaveLength(5)
    expect(css.match(/url\("data:font\/woff2;base64,[A-Za-z0-9+/=]+"\)/g)).toHaveLength(5)
    expect(css).not.toContain('url("./')
  })

  it("tokens.css carries the layer order, light, dark and base blocks", () => {
    const css = tokensCss()
    expect(css.startsWith("@layer reset, base, tokens, recipes;")).toBe(true)
    expect(css).toMatch(/^\s+:root, \.light \{/m)
    expect(css).toMatch(/^\s+\.dark, \.dark \.chakra-theme:not\(\.light\) \{/m)
    expect(css).toMatch(/^\s+:where\(html, \.chakra-theme\) \{/m)
  })

  it("base.css carries the body line height, font and background", () => {
    const css = baseCss()
    expect(css).toContain("line-height: 1.5")
    expect(css).toContain("font-family: var(--chakra-fonts-text)")
    expect(css).toContain("background: var(--chakra-colors-surface)")
  })
})

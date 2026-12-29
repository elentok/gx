// @vitest-environment node
// Importing vite.config pulls in esbuild, which breaks under jsdom.
/// <reference types="vite/client" />
import { existsSync } from "node:fs"
import { join } from "node:path"
import type { ReactElement } from "react"
import { ChakraProvider } from "@chakra-ui/react"
import { renderToStaticMarkup } from "react-dom/server"
import { describe, expect, it } from "vitest"
import { ACTIONS } from "../gxActions"
import { system } from "../ui/theme"
import { webPerformanceFull, webPerformanceLow } from "./webPerformanceData"
import config from "../../vite.config"
import type { Health } from "../generated/server"
import { TONES } from "../ui/tone"
import { galleryEntries } from "./registry"

// Every primitive is src/ui/<folder>/<Name>.tsx; tests and non-component files don't match.
// CodeEditor is LargeEditor's lazy chunk, shown through LargeEditor; PhoneMenu is Menu's phone mode.
// TipPopup is the tooltip InfoTip and Start share, and TipContent is its bubble; both are shown
// through InfoTip.
// Choice and PreviewPane are Question's rows and preview layout, shown through Question.
// PinButton is StatCard's title control, shown through StatCard.
const primitiveFiles = Object.keys(import.meta.glob("../ui/*/[A-Z]*.tsx")).filter(
  (f) =>
    !f.endsWith(".test.tsx") &&
    !f.endsWith("/CodeEditor.tsx") &&
    !f.endsWith("/PhoneMenu.tsx") &&
    !f.endsWith("/TipPopup.tsx") &&
    !f.endsWith("/TipContent.tsx") &&
    !f.endsWith("/Choice.tsx") &&
    !f.endsWith("/PreviewPane.tsx") &&
    !f.endsWith("/PinButton.tsx"),
)
const primitiveNames = primitiveFiles.map((f) => f.split("/").pop()?.replace(".tsx", "") ?? f)

it("finds the primitives on disk", () => {
  expect(primitiveNames.length).toBeGreaterThan(0)
})

it("shows every exported primitive in the gallery", () => {
  const shown = galleryEntries.map((e) => e.name)
  for (const name of primitiveNames) {
    expect(
      shown,
      `${name}: add an entry to src/gallery/registry.tsx, or, for a helper shown through ` +
        "another component, add it to the primitiveFiles filter in this test with a comment " +
        "naming that component",
    ).toContain(name)
  }
})

// Coloured by harness, not by tone: its cases are the harness and the label states.
// The text fields have no tone: their cases are the closed, disabled and with-text states.
// ModeText takes a vi mode, which picks its tone: its cases are the three modes.
// Question's cases are an options card, a yes-no card and the progress dots.
// MoreActionsButton's cases are its four states. Menu's cases are each device type, closed and open.
// MultiFilter's cases are how many options are picked, which sets its button text.
// DayChart, LineChart and StatCard take chart colors, not tones: their cases are the chart colors.
// MenuSwitch has no tone: its cases are off and on.
// SpendLineChart has no tone or color: its cases are a forecast line, no forecast, used above the limit and a single sample.
// Compare has no tone: its cases are with and without the right picture.
// ProseEditor has no tone: its cases are the text box and the vi editor.
const untoned = [
  "ProseEditor",
  "Compare",
  "DayChart",
  "LineChart",
  "SpendLineChart",
  "StatCard",
  "MultiFilter",
  "HarnessLabel",
  "InfoTip",
  "PromptBox",
  "LargeEditor",
  "ModeText",
  "MoreActionsButton",
  "Menu",
  "MenuSwitch",
  "Question",
  "FullScreenLoader",
  "TextBox",
]

it("shows the Menu on each device type, closed and open", () => {
  const labels = galleryEntries.find((e) => e.name === "Menu")?.cases.map((c) => c.label) ?? []
  expect(labels).toEqual([
    "phone closed",
    "phone open",
    "tablet closed",
    "tablet open",
    "desktop closed",
    "desktop open",
  ])
})

it("shows the TextBox in each kind, look and size", () => {
  const labels = galleryEntries.find((e) => e.name === "TextBox")?.cases.map((c) => c.label) ?? []
  expect(labels).toEqual([
    "prose boxed",
    "prose bare",
    "prose bare, page",
    "line, optional",
    "line verbatim",
    "line secret",
    "search, hidden label",
    "search bare",
    "credential with hint",
    "size sm",
    "size md",
    "size lg",
    "size title",
    "invalid",
    "disabled",
    "monospace",
    "end element, caret",
    "end element, button",
  ])
})

it("shows the MultiFilter with none, one and several picked", () => {
  const labels = galleryEntries.find((e) => e.name === "MultiFilter")?.cases.map((c) => c.label)
  expect(labels).toEqual(["none picked", "one picked", "several picked"])
})

it("shows every primitive in every tone", () => {
  for (const name of primitiveNames.filter((n) => !untoned.includes(n))) {
    const labels = galleryEntries.find((e) => e.name === name)?.cases.map((c) => c.label) ?? []
    for (const tone of TONES) {
      expect(
        labels,
        `${name} ${tone}: add the missing tone case to src/gallery/registry.tsx, or add the name ` +
          "to the untoned list in this test with a comment saying what its cases are",
      ).toContain(tone)
    }
  }
})

it("shows the Button in every role, tone and size", () => {
  const labels = galleryEntries.find((e) => e.name === "Button")?.cases.map((c) => c.label) ?? []
  for (const role of ["main", "secondary", "ghost"]) {
    for (const tone of TONES) {
      for (const size of ["sm", "md"])
        expect(labels, `${role} ${tone} ${size}`).toContain(`${role} ${tone} ${size}`)
    }
  }
  expect(labels).toContain("disabled")
  for (const old of ["solid", "tinted", "outline"]) expect(labels).not.toContain(old)
})

it("shows the MoreActionsButton in its four states", () => {
  const labels =
    galleryEntries.find((e) => e.name === "MoreActionsButton")?.cases.map((c) => c.label) ?? []
  expect(labels).toEqual(["rest", "hover", "focus", "open"])
})

it("shows the InfoTip as chip, closed and open", () => {
  const labels = galleryEntries.find((e) => e.name === "InfoTip")?.cases.map((c) => c.label) ?? []
  expect(labels).toEqual(["chip", "closed", "open"])
})

it("shows the EpicCard in every state the spec lists", () => {
  const labels = galleryEntries.find((e) => e.name === "EpicCard")?.cases.map((c) => c.label) ?? []
  for (const label of [
    "running",
    "queued",
    "merging",
    "finished",
    "draft",
    "ready with Queue",
    "Needs you with buttons",
    "merge blocked",
    "design not started",
    "joined card",
    "one-off",
    "follow-ups",
    "two in a row, one footer",
  ]) {
    expect(labels, label).toContain(label)
  }
})

it("shows the epic page in every state the spec lists", () => {
  const labels = galleryEntries.find((e) => e.name === "EpicPage")?.cases.map((c) => c.label) ?? []
  for (const label of [
    "running",
    "finished",
    "Design",
    "draft -impl",
    "merge-blocked",
    "empty",
    "needs-repair",
    "needs-repair dialog",
  ]) {
    expect(labels, label).toContain(label)
  }
})

it("shows the jump menu rows in every case the spec lists", () => {
  const labels = galleryEntries.find((e) => e.name === "JumpRow")?.cases.map((c) => c.label) ?? []
  for (const label of [
    "design",
    "implementation",
    "one-off",
    "follow-ups",
    "Needs you",
    "current",
    "cursor",
    "finished",
  ]) {
    expect(labels, label).toContain(label)
  }
})

it("shows the Tray busy and critical cases in the mock's meter states", () => {
  const cases = galleryEntries.find((e) => e.name === "Tray")?.cases ?? []
  const states = (label: string) => {
    const node = cases.find((c) => c.label === label)?.node as ReactElement<{ health: Health }>
    const health = node.props.health
    return [health.cpu.state, health.memory.state, health.disk.state]
  }
  expect(states("busy")).toEqual(["high", "normal", "high"])
  expect(states("critical")).toEqual(["critical", "critical", "critical"])
})

it("shows the sidebar for each device with an Other case, and the Manage workspaces states", () => {
  const labelsOf = (name: string) =>
    galleryEntries.find((e) => e.name === name)?.cases.map((c) => c.label) ?? []
  const sidebar = labelsOf("Sidebar")
  for (const device of ["desktop", "tablet", "phone"])
    expect(
      sidebar.some((l) => l.startsWith(device)),
      device,
    ).toBe(true)
  expect(sidebar.some((l) => l.includes("Other"))).toBe(true)
  expect(sidebar).toContain("desktop, On hold collapsed")
  expect(sidebar).toContain("desktop, On hold expanded")
  expect(labelsOf("WorkspaceSwitcher")).toEqual(["menu open"])
  expect(labelsOf("ManageWorkspaces")).toEqual([
    "default",
    "rename in progress",
    "delete confirmation",
  ])
  for (const name of ["Sidebar", "WorkspaceSwitcher", "ManageWorkspaces"]) {
    for (const c of galleryEntries.find((e) => e.name === name)?.cases ?? [])
      expect(c.label, name).not.toBe("")
  }
})

it("shows the jump menu row kinds and every Design footer state of mock 09", () => {
  const labelsOf = (name: string) =>
    galleryEntries.find((e) => e.name === name)?.cases.map((c) => c.label) ?? []
  expect(labelsOf("JumpMenuRows")).toEqual([
    "Design",
    "epic",
    "chat",
    "agent with the epic subtitle",
    "row from another workspace",
    "held row",
    "row menu",
  ])
  expect(labelsOf("DesignFooter")).toEqual([
    "design-phone-footer-empty",
    "design-phone-footer-answered",
    "design-phone-footer-note",
    "design-phone-footer-auto",
    "design-phone-footer-countdown",
    "design-phone-footer-320",
    "design-phone-footer-320-countdown",
    "design-tablet-footer",
    "design-tablet-footer-countdown",
  ])
})

describe("WebPerformance gallery cases", () => {
  const html = (label: string) => {
    const node = galleryEntries
      .find((e) => e.name === "WebPerformance")
      ?.cases.find((c) => c.label === label)?.node
    return renderToStaticMarkup(<ChakraProvider value={system}>{node}</ChakraProvider>)
  }
  const pressed = (h: string, tab: string) =>
    new RegExp(`aria-pressed="true"[^>]*>${tab}<|${tab}[^>]*aria-pressed="true"`).test(h)

  it("render the real section on the right tab", () => {
    expect(html("hard-loads")).toContain('aria-labelledby="stats-web-performance"')
    expect(html("hard-loads")).toContain('data-testid="perf-card-lcp"')
    expect(pressed(html("route-changes"), "Route changes")).toBe(true)
    expect(pressed(html("hard-loads"), "Hard loads")).toBe(true)
  })

  it("shows the low-samples state", () => {
    expect(html("low-samples")).toContain("data-low")
  })

  it("only uses production action and chunk names", () => {
    for (const data of [webPerformanceFull, webPerformanceLow]) {
      const { top_actions, worst_chunk } = data.poor_inp
      expect(top_actions.length).toBeGreaterThan(0)
      for (const a of top_actions) expect(ACTIONS).toContain(a.action)
      expect(worst_chunk).toBe("vendor")
    }
  })
})

it("keeps gallery.html out of the production build input", () => {
  expect(existsSync(join(__dirname, "../../gallery.html"))).toBe(true)
  expect(config.build?.rollupOptions?.input).toBe("index.html")
})

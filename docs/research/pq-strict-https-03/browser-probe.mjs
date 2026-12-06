// Probe: open one URL in one browser and print what it shows.
// usage: WEBUI_DIR=<repo>/webui node browser-probe.mjs <url> <chromium|chrome|firefox|webkit> [extra-json]
// extra-json: {"args":["--disable-features=..."],"prefs":{"security.tls.enable_kyber":false}}
import { createRequire } from "node:module"

const require = createRequire(`${process.env.WEBUI_DIR}/package.json`)
const pw = require("@playwright/test")

const [url, which, extraRaw] = process.argv.slice(2)
const extra = extraRaw ? JSON.parse(extraRaw) : {}
const type = which === "chrome" ? pw.chromium : pw[which]
const launch = {}
if (which === "chrome") launch.channel = "chrome"
if (extra.exe) launch.executablePath = extra.exe
if (extra.args) launch.args = extra.args
if (extra.prefs) launch.firefoxUserPrefs = extra.prefs

const browser = await type.launch(launch)
const out = { client: which, version: browser.version(), url, extra }
try {
  const ctx = await browser.newContext({ ignoreHTTPSErrors: true })
  const page = await ctx.newPage()
  const resp = await page.goto(url, { timeout: 15000, waitUntil: "domcontentloaded" })
  out.result = "loaded"
  out.status = resp?.status()
  out.title = await page.title()
} catch (e) {
  out.result = "failed"
  out.error = String(e.message).split("\n")[0]
}
await browser.close()
console.log(JSON.stringify(out))

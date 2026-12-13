import { expect, test } from "./fixture"
import { launchWhere } from "./envKit"
import type { EnvLaunch } from "./envKit"
import { sessions } from "./agentsKit"

test("262. Environment variables reach agents", async ({ start }) => {
  const fixture = await start("env-vars")
  await fixture.cli("server", "settings-set", "--set", 'agents.env=["GXF_GLOBAL=from-global"]')
  await fixture.cli(
    "server",
    "settings-set",
    "--project",
    "web-app",
    "--set",
    'agents.env=["GXF_PROJECT=from-project"]',
  )
  const holdsBoth = (l: EnvLaunch | undefined) => ({
    global: l?.env.GXF_GLOBAL,
    project: l?.env.GXF_PROJECT,
  })
  const both = { global: "from-global", project: "from-project" }

  // A queue agent: told apart by its iteration worktree.
  await fixture.cli("server", "queue", "add", "web-app:build-claude")
  await expect
    .poll(async () => holdsBoth(await launchWhere(fixture, (l) => l.cwd.includes("build-claude"))))
    .toEqual(both)

  // A chat: told apart by its session id.
  const before = new Set((await sessions(fixture)).map((s) => s.id))
  await fixture.cli("agents", "create", "--project", "web-app", "--prompt", "hello")
  await expect
    .poll(async () => (await sessions(fixture)).filter((s) => !before.has(s.id)).length)
    .toBe(1)
  const chat = (await sessions(fixture)).find((s) => !before.has(s.id))!
  await expect
    .poll(async () =>
      holdsBoth(await launchWhere(fixture, (l) => l.env.GX_AGENT_SESSION === chat.id)),
    )
    .toEqual(both)

  // The merge-conflict agent: told apart by the epic's feature worktree as its cwd.
  await fixture.cli("server", "queue", "add", "web-app:clash-claude")
  await expect
    .poll(async () =>
      holdsBoth(
        await launchWhere(
          fixture,
          (l) => l.cwd.includes("clash-claude") && !l.cwd.includes("iteration"),
        ),
      ),
    )
    .toEqual(both)
})

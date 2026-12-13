import assert from "node:assert/strict"
import { test } from "node:test"
import { artifactFileName, buildConsoleInstallCommand } from "./downloads"
import type { ConsoleDevice } from "./types"

const nasDevice: ConsoleDevice = {
  id: "dev-nas",
  agentId: "nas-01",
  name: "nas-home",
  system: "linux",
  arch: "amd64",
  version: "v2.1.0",
  online: true,
  lastHeartbeat: "2026-12-11T12:03:42Z",
  tunnelCount: 8,
}

test("artifactFileName follows platform conventions", () => {
  assert.equal(artifactFileName("windows", "amd64"), "frp-panel-windows-amd64.exe")
  assert.equal(artifactFileName("macos", "arm64"), "frp-panel-macos-arm64")
})

test("install command masks secret by default and reveals it only when requested", () => {
  const base = {
    system: "windows" as const,
    device: nasDevice,
    apiUrl: "https://frp.spacezs.cn",
    secret: "sk_live_secret_123",
  }
  const masked = buildConsoleInstallCommand({ ...base, revealSecret: false })
  assert.match(masked, /nas-01/)
  assert.match(masked, /••••••••/)
  assert.equal(masked.includes("sk_live_secret_123"), false)
  const revealed = buildConsoleInstallCommand({ ...base, revealSecret: true })
  assert.match(revealed, /sk_live_secret_123/)
  const linux = buildConsoleInstallCommand({ ...base, system: "linux", revealSecret: true })
  assert.match(linux, /\/usr\/local\/bin\/frp-panel/)
  assert.match(linux, /sk_live_secret_123/)
})

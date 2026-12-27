import assert from "node:assert/strict"
import { test } from "node:test"
import { getConsoleTunnelStatus } from "./status"
import type { ConsoleTunnelStatusKind } from "./types"

test("console tunnel status maps runtime kinds to ResourceStatus tones", () => {
  const cases: Array<
    [ConsoleTunnelStatusKind, "success" | "warning" | "destructive" | "neutral", boolean]
  > = [
    ["running", "success", true],
    ["syncing", "warning", true],
    ["waitingDevice", "warning", false],
    ["nodeOffline", "destructive", true],
    ["failed", "destructive", true],
    ["stopped", "neutral", true],
  ]
  for (const [statusKind, tone, confirmed] of cases) {
    const status = getConsoleTunnelStatus({ statusKind })
    assert.equal(status.tone, tone, statusKind)
    assert.equal(status.confirmed, confirmed, statusKind)
    assert.equal(status.labelKey, `console.status.${statusKind}`)
  }
})

test("quotaBlocked overrides runtime status so exhausted tunnels never look like manual stops", () => {
  const status = getConsoleTunnelStatus({
    statusKind: "stopped",
    quotaBlocked: true,
  })
  assert.equal(status.tone, "destructive")
  assert.equal(status.confirmed, true)
  assert.equal(status.labelKey, "quota.quotaBlockedBadge")
  assert.deepEqual(status.detailKeys, ["quota.quotaBlockedTitle"])
})

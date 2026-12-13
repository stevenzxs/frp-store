import assert from "node:assert/strict"
import { test } from "node:test"
import { ConsoleDomainItem } from "../pb/api_console"
import { mapConsoleDomain } from "./query"

test("mapConsoleDomain converts Unix ms timestamps and maps verifier error reasons", () => {
  const item = mapConsoleDomain({
    ...ConsoleDomainItem.create(),
    id: "dom-1",
    hostname: "app.example.com",
    verifyStatus: "verified",
    dnsStatus: "matched",
    boundTunnelId: "tun-1",
    boundTunnelName: "Web HTTPS",
    txtToken: "token-1",
    expiresAt: 1767225600000n,
    lastCheckedAt: 1767229200000n,
  })
  assert.equal(item.expiresAt, "2026-01-01T00:00:00.000Z")
  assert.equal(item.lastCheckedAt, "2026-01-01T01:00:00.000Z")
  assert.equal(item.boundTunnelId, "tun-1")
  assert.equal(item.lastErrorKey, undefined)

  const reasonKeys: Record<string, string | undefined> = {
    not_found: "console.domains.errNoTxt",
    mismatch: "console.domains.errTxtMismatch",
    timeout: "console.domains.errTimeout",
    expired: "console.domains.errExpired",
    dns_error: "console.domains.errDnsError",
    unconfigured: "console.domains.errNoCname",
    "": undefined,
    unexpected: undefined,
  }
  for (const [reason, key] of Object.entries(reasonKeys)) {
    const mapped = mapConsoleDomain({
      ...ConsoleDomainItem.create(),
      hostname: "app.example.com",
      lastErrorReason: reason,
    })
    assert.equal(mapped.lastErrorKey, key, reason)
    assert.equal(mapped.lastCheckedAt, undefined)
    assert.equal(mapped.boundTunnelId, undefined)
  }
})

test("mapConsoleDomain falls back to safe statuses for unknown backend values", () => {
  const mapped = mapConsoleDomain({
    ...ConsoleDomainItem.create(),
    verifyStatus: "unknown",
    dnsStatus: "unknown",
  })
  assert.equal(mapped.verifyStatus, "pending")
  assert.equal(mapped.dnsStatus, "unchecked")
})

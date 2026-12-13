import assert from "node:assert/strict"
import { test } from "node:test"
import {
  buildTxtChallenge,
  canDeleteDomain,
  normalizeHostname,
  resolveDomainCheckNodeId,
  resolveDomainTarget,
} from "./domain"
import type { ConsoleNode } from "./types"

const node = (patch: Partial<ConsoleNode>): ConsoleNode => ({
  id: "node-1",
  name: "edge-1",
  shared: true,
  region: "",
  status: "online",
  protocols: ["tcp", "http", "https"],
  portRange: "20000-45000",
  bandwidthMbps: 20,
  publicHost: "edge-1.example.com",
  tunnelCount: 0,
  lastHeartbeat: "",
  note: "",
  ...patch,
})

test("normalizes case, whitespace and a single trailing dot", () => {
  assert.deepEqual(normalizeHostname("  Photos.Example.COM. "), {
    ok: true,
    hostname: "photos.example.com",
  })
})

test("rejects URLs, ports, paths, wildcards and IP addresses", () => {
  for (const input of [
    "https://a.com",
    "a.com:443",
    "a.com/path",
    "*.a.com",
    "127.0.0.1",
    "::1",
    "a..com",
    "",
  ]) {
    assert.deepEqual(normalizeHostname(input), {
      ok: false,
      reasonKey: "console.domains.invalidHostname",
    }, input)
  }
})

test("builds the TXT challenge and blocks deleting a bound domain", () => {  assert.deepEqual(buildTxtChallenge("blog.steven.com", "abc"), {
    host: "_frp-verify.blog.steven.com",
    value: "frp-verify=abc",
  })
  assert.equal(canDeleteDomain({ boundTunnelId: "tun-3" }), false)
  assert.equal(canDeleteDomain({}), true)
})

test("converts Unicode hostnames to ASCII and enforces DNS label boundaries", () => {
  assert.deepEqual(normalizeHostname("Bücher.Example"), {
    ok: true,
    hostname: "xn--bcher-kva.example",
  })
  assert.equal(normalizeHostname(`${"a".repeat(64)}.example.com`).ok, false)
  for (const shorthand of ["127.1", "a.123"]) {
    assert.equal(normalizeHostname(shorthand).ok, false, shorthand)
  }
})

test("resolveDomainTarget prefers the bound tunnel node and otherwise the first shared public host", () => {
  const nodes = [
    node({ id: "private", shared: false, publicHost: "private.example.com" }),
    node({ id: "empty", publicHost: "" }),
    node({ id: "shared-a", name: "Edge A", publicHost: "a.example.com" }),
    node({ id: "bound", name: "Edge B", publicHost: "b.example.com" }),
  ]
  assert.equal(resolveDomainTarget(nodes)?.id, "shared-a")
  assert.equal(
    resolveDomainTarget(nodes, { nodeId: "bound", nodeName: "Edge B" })?.publicHost,
    "b.example.com"
  )
  assert.equal(
    resolveDomainTarget(nodes, { nodeId: "gw-b", nodeName: "Edge B" })?.id,
    "bound"
  )
  assert.equal(
    resolveDomainTarget(nodes, { nodeId: "gone", nodeName: "Gone" })?.id,
    "shared-a"
  )
  assert.equal(resolveDomainTarget([nodes[0], nodes[1]]), undefined)
})

test("resolveDomainCheckNodeId only targets the bound node when it owns the resolved host", () => {
  const nodes = [
    node({ id: "empty", publicHost: "" }),
    node({ id: "shared-a", publicHost: "a.example.com" }),
    node({ id: "bound", publicHost: "b.example.com" }),
  ]
  assert.equal(resolveDomainCheckNodeId(nodes), undefined)
  assert.equal(resolveDomainCheckNodeId(nodes, { nodeId: "bound", nodeName: "edge-1" }), "bound")
  assert.equal(resolveDomainCheckNodeId(nodes, { nodeId: "empty", nodeName: "edge-1" }), undefined)
  assert.equal(resolveDomainCheckNodeId(nodes, { nodeId: "gone", nodeName: "Gone" }), undefined)
})

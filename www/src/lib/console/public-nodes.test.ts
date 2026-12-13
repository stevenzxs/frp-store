import assert from "node:assert/strict"
import { test } from "node:test"
import { PublicNodeItem } from "../pb/api_user"
import { mapPublicNode } from "./public-nodes"

test("mapPublicNode projects backend gateway nodes without inventing metadata", () => {
  const node = mapPublicNode({
    ...PublicNodeItem.create(),
    id: "agent-1",
    name: "edge-shanghai",
    online: true,
    publicHosts: ["tunnel.example.com"],
    serverCount: 2n,
    lastSeenAt: 1767225600000n,
    shared: true,
    protocols: ["tcp", "udp"],
    portRange: "30000-30010",
    bandwidthMbps: 100,
    note: "电信 BGP",
  })
  assert.equal(node.id, "agent-1")
  assert.equal(node.name, "edge-shanghai")
  assert.equal(node.status, "online")
  assert.equal(node.region, "")
  assert.equal(node.bandwidthMbps, 100)
  assert.equal(node.portRange, "30000-30010")
  assert.equal(node.shared, true)
  assert.equal(node.note, "电信 BGP")
  assert.equal(node.publicHost, "tunnel.example.com")
  assert.equal(node.gatewayCount, 2)
  assert.equal(node.tunnelCount, 0)
  assert.deepEqual(node.protocols, ["tcp", "udp"])

  const offline = mapPublicNode({
    ...PublicNodeItem.create(),
    id: "agent-2",
    name: "edge-hk",
    online: false,
    serverCount: 1n,
  })
  assert.equal(offline.shared, false)
  assert.equal(offline.status, "unavailable")
  assert.equal(offline.publicHost, "")
  assert.equal(offline.lastHeartbeat, "")
})

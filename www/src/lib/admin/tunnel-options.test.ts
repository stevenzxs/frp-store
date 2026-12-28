import assert from "node:assert/strict"
import { test } from "node:test"
import type { AdminOptionDomain, AdminOptionGateway } from "../api/admin"
import {
  filterAvailableDomains,
  gatewayPortRangeText,
  gatewayProtocolsText,
  gatewaySupportsProtocol,
  resolveTunnelDomainId,
  resolveTunnelNodeId,
  selectableGateways,
} from "./tunnel-options"

function gateway(
  overrides: Partial<AdminOptionGateway> = {}
): AdminOptionGateway {
  return {
    id: "gw-shared",
    name: "Shared Gateway",
    nodeId: "agent-1",
    nodeName: "Node 1",
    shared: true,
    protocols: ["tcp", "udp"],
    portRangeStart: 30000,
    portRangeEnd: 30999,
    connectUrls: ["tcp://127.0.0.1:7000"],
    bindAddr: "0.0.0.0",
    bindPort: 7000,
    ...overrides,
  }
}

function domain(
  overrides: Partial<AdminOptionDomain> = {}
): AdminOptionDomain {
  return {
    id: "dom-1",
    hostname: "app.example.com",
    userId: 3n,
    userName: "bob",
    verifyStatus: "verified",
    verified: true,
    bound: false,
    ...overrides,
  }
}

test("gateway options map shared gateway frp_server_id to nodeId", () => {
  const gateways = [
    gateway({ id: "gw-unshared", shared: false }),
    gateway({ id: "gw-shared-1", name: "A" }),
    gateway({ id: "gw-shared-2", name: "B" }),
  ]
  assert.deepEqual(
    selectableGateways(gateways).map((item) => item.id),
    ["gw-shared-1", "gw-shared-2"]
  )
  assert.equal(resolveTunnelNodeId(gateways, ""), "gw-shared-1")
  assert.equal(resolveTunnelNodeId(gateways, "gw-shared-2"), "gw-shared-2")
  assert.equal(resolveTunnelNodeId(gateways, "gw-unshared"), "gw-shared-1")
  assert.equal(
    resolveTunnelNodeId([gateway({ shared: false })], "gw-shared"),
    ""
  )
  assert.equal(resolveTunnelNodeId([], ""), "")
  assert.equal(gatewayProtocolsText(gateways[1]), "TCP/UDP")
  assert.equal(gatewayPortRangeText(gateways[1]), "30000-30999")
  assert.equal(
    gatewayPortRangeText(
      gateway({ portRangeStart: 0, portRangeEnd: 0 })
    ),
    "—"
  )
})

test("gateway selection requires sharing and support for the selected protocol", () => {
  const gateways = [
    gateway({ id: "gw-default", protocols: ["tcp", "udp"] }),
    gateway({
      id: "gw-web",
      protocols: ["tcp", "http", "https"],
    }),
    gateway({
      id: "gw-unshared-http",
      shared: false,
      protocols: ["http"],
    }),
  ]
  assert.deepEqual(
    selectableGateways(gateways, "tcp").map((item) => item.id),
    ["gw-default", "gw-web"]
  )
  assert.deepEqual(
    selectableGateways(gateways, "udp").map((item) => item.id),
    ["gw-default"]
  )
  assert.deepEqual(
    selectableGateways(gateways, "http").map((item) => item.id),
    ["gw-web"]
  )
  assert.deepEqual(
    selectableGateways(gateways, "https").map((item) => item.id),
    ["gw-web"]
  )
  assert.deepEqual(
    selectableGateways(gateways, "HTTP").map((item) => item.id),
    ["gw-web"]
  )
  assert.equal(resolveTunnelNodeId(gateways, "", "http"), "gw-web")
  assert.equal(resolveTunnelNodeId(gateways, "gw-web", "http"), "gw-web")
  // 从 tcp 切到 http 时，原先选中的 tcp 网关不再有效，回退到支持 http 的共享网关。
  assert.equal(resolveTunnelNodeId(gateways, "gw-default", "http"), "gw-web")
  assert.equal(resolveTunnelNodeId(gateways, "gw-default", "https"), "gw-web")
  assert.equal(
    resolveTunnelNodeId(gateways, "gw-unshared-http", "http"),
    "gw-web"
  )
  assert.equal(resolveTunnelNodeId(gateways, "gw-default", "tcp"), "gw-default")
  assert.equal(resolveTunnelNodeId(gateways, "", "smtp"), "")
  assert.equal(
    resolveTunnelNodeId(
      [gateway({ protocols: ["tcp", "udp"] })],
      "",
      "http"
    ),
    ""
  )
  assert.equal(gatewaySupportsProtocol(gateways[0], "tcp"), true)
  assert.equal(gatewaySupportsProtocol(gateways[0], "http"), false)
  assert.equal(gatewaySupportsProtocol(gateways[2], "http"), false)
  assert.equal(gatewaySupportsProtocol(gateways[1], "HTTP"), true)
})

test("domain options only include verified unbound domains of the target user", () => {
  const domains = [
    domain({ id: "verified-unbound", hostname: "a.example.com" }),
    domain({
      id: "verified-bound",
      hostname: "b.example.com",
      bound: true,
    }),
    domain({
      id: "pending",
      hostname: "c.example.com",
      verifyStatus: "pending",
      verified: false,
    }),
    domain({
      id: "other-user",
      hostname: "d.example.com",
      userId: 4n,
      userName: "alice",
    }),
  ]
  assert.deepEqual(
    filterAvailableDomains(domains, "3").map((item) => item.id),
    ["verified-unbound"]
  )
  assert.deepEqual(
    filterAvailableDomains(domains, 3n).map((item) => item.id),
    ["verified-unbound"]
  )
  assert.deepEqual(filterAvailableDomains(domains, ""), [])
  assert.deepEqual(filterAvailableDomains(domains, undefined), [])

  assert.equal(resolveTunnelDomainId(domains, "3", ""), "verified-unbound")
  assert.equal(
    resolveTunnelDomainId(domains, "3", "verified-unbound"),
    "verified-unbound"
  )
  assert.equal(
    resolveTunnelDomainId(domains, "3", "verified-bound"),
    "verified-unbound"
  )
  assert.equal(
    resolveTunnelDomainId(
      [domain({ verified: false }), domain({ bound: true })],
      "3",
      ""
    ),
    ""
  )
})

import assert from "node:assert/strict"
import { test } from "node:test"
import type { AdminNodeGateway, AdminNodeItem } from "../api/admin"
import {
  adminNodeGatewayExportHeaderKeys,
  gatewayConnectUrlsText,
  gatewayPortRangeText,
  gatewayProtocolsText,
  nodeGatewayExportCells,
} from "./node-gateway"

function gateway(
  overrides: Partial<AdminNodeGateway> = {}
): AdminNodeGateway {
  return {
    frpServerId: "gw-1",
    name: "edge-gateway",
    connectUrls: ["tcp://127.0.0.1:7000"],
    bindAddr: "0.0.0.0",
    bindPort: 7000,
    platformAuth: true,
    sharingEnabled: true,
    sharingProtocols: ["tcp", "udp"],
    sharingPortStart: 30000,
    sharingPortEnd: 30999,
    configMode: "structured",
    desiredState: "RUNNING",
    accessHosts: [],
    version: 1n,
    ...overrides,
  }
}

function node(gatewayValue?: AdminNodeGateway): Pick<AdminNodeItem, "gateway"> {
  return { gateway: gatewayValue }
}

test("export header keys append the backend gateway columns in order", () => {
  assert.deepEqual(adminNodeGatewayExportHeaderKeys, [
    "admin.nodes.gateway.name",
    "admin.nodes.gateway.id",
    "admin.nodes.gateway.defaultAddress",
    "admin.nodes.gateway.listenAddress",
    "admin.nodes.gateway.listenPort",
    "admin.nodes.gateway.sharingStatus",
    "admin.nodes.gateway.sharingProtocols",
    "admin.nodes.gateway.sharingPortRange",
  ])
})

test("node gateway export cells match backend formatting and leave unbound nodes empty", () => {
  assert.deepEqual(
    nodeGatewayExportCells(node(), {
      sharedEnabled: "已开启",
      sharedDisabled: "未开启",
    }),
    ["", "", "", "", "", "", "", ""]
  )
  assert.deepEqual(
    nodeGatewayExportCells(
      node(
        gateway({
          connectUrls: [
            "tcp://127.0.0.1:7000",
            "tcp://192.0.2.10:7000",
          ],
        })
      ),
      { sharedEnabled: "已开启", sharedDisabled: "未开启" }
    ),
    [
      "edge-gateway",
      "gw-1",
      "tcp://127.0.0.1:7000 tcp://192.0.2.10:7000",
      "0.0.0.0",
      "7000",
      "已开启",
      "tcp,udp",
      "30000-30999",
    ]
  )
  assert.deepEqual(
    nodeGatewayExportCells(
      node(
        gateway({
          sharingEnabled: false,
          sharingProtocols: [],
          sharingPortStart: 0,
          sharingPortEnd: 0,
          bindPort: 0,
        })
      ),
      { sharedEnabled: "Enabled", sharedDisabled: "Disabled" }
    ),
    [
      "edge-gateway",
      "gw-1",
      "tcp://127.0.0.1:7000",
      "0.0.0.0",
      "",
      "Disabled",
      "",
      "",
    ]
  )
})

test("gateway display helpers fall back to placeholders and format sharing values", () => {
  assert.equal(gatewayConnectUrlsText(undefined), "—")
  assert.equal(gatewayProtocolsText(undefined), "—")
  assert.equal(gatewayPortRangeText(undefined), "—")
  assert.equal(gatewayConnectUrlsText(gateway()), "tcp://127.0.0.1:7000")
  assert.equal(gatewayProtocolsText(gateway()), "TCP/UDP")
  assert.equal(gatewayPortRangeText(gateway()), "30000-30999")
  assert.equal(
    gatewayPortRangeText(
      gateway({ sharingPortStart: 0, sharingPortEnd: 0 })
    ),
    "—"
  )
})

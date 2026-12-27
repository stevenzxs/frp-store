import assert from "node:assert/strict"
import { test } from "node:test"
import { filterAndSortTunnels } from "./tunnel-list"
import type { ConsoleTunnel } from "./types"
import type { ListQuery } from "../list-query"

const baseTunnel = {
  version: 3,
  runningVersion: 3,
  createdAt: "2026-12-01T08:00:00Z",
  bandwidthLimitMbps: 0,
  quotaBytes: 0,
  quotaCycleStartedAt: 0,
  quotaCycleEndsAt: 0,
  quotaCycleUsedOutBytes: 0,
  packageBalanceBytes: 0,
  quotaRemainingBytes: 0,
  quotaBlocked: false,
  quotaBlockedAt: 0,
  quotaUnlimited: true,
  stopped: false,
}

const tunnels: ConsoleTunnel[] = [
  {
    ...baseTunnel,
    id: "tun-1",
    name: "NAS Web",
    protocol: "tcp",
    statusKind: "running",
    nodeId: "node-sh-01",
    nodeName: "上海电信 · cn-sh-01",
    deviceId: "dev-nas",
    deviceName: "nas-home",
    publicUrl: "https://nas.frp.example.com",
    localAddress: "127.0.0.1",
    localPort: 5000,
    updatedAt: "2026-12-11T12:02:00Z",
  },
  {
    ...baseTunnel,
    id: "tun-2",
    name: "RDP 办公机",
    protocol: "tcp",
    statusKind: "running",
    nodeId: "node-sh-01",
    nodeName: "上海电信 · cn-sh-01",
    deviceId: "dev-pc",
    deviceName: "office-pc",
    publicUrl: "cn-sh-01.frp.example.com:33890",
    localAddress: "127.0.0.1",
    localPort: 3389,
    updatedAt: "2026-12-11T11:50:00Z",
  },
  {
    ...baseTunnel,
    id: "tun-3",
    name: "相册 HTTPS",
    protocol: "https",
    statusKind: "syncing",
    nodeId: "node-sh-01",
    nodeName: "上海电信 · cn-sh-01",
    deviceId: "dev-nas",
    deviceName: "nas-home",
    publicUrl: "https://photos.steven.site",
    localAddress: "192.168.1.20",
    localPort: 443,
    domainId: "dom-photos",
    domain: "photos.steven.site",
    updatedAt: "2026-12-11T12:00:00Z",
  },
  {
    ...baseTunnel,
    id: "tun-4",
    name: "Git 仓库",
    protocol: "tcp",
    statusKind: "waitingDevice",
    nodeId: "node-gz-02",
    nodeName: "广州 BGP · gz-bgp-02",
    deviceId: "dev-pc",
    deviceName: "office-pc",
    publicUrl: "git.frp.example.com:2222",
    localAddress: "127.0.0.1",
    localPort: 22,
    updatedAt: "2026-12-11T09:30:00Z",
  },
]

const defaultQuery: ListQuery = { page: 1, pageSize: 20, keyword: "" }

test("filters tunnels by keyword across name and public URL and combines protocol + status", () => {
  const byDomain = filterAndSortTunnels(tunnels, { ...defaultQuery, keyword: "PHOTOS.STEVEN" }, {})
  assert.deepEqual(byDomain.map((t) => t.id), ["tun-3"])
  const byName = filterAndSortTunnels(tunnels, { ...defaultQuery, keyword: "rdp" }, {})
  assert.deepEqual(byName.map((t) => t.id), ["tun-2"])
  const combined = filterAndSortTunnels(tunnels, defaultQuery, {
    protocol: "tcp",
    nodeId: "node-sh-01",
    statusKind: "running",
  })
  assert.ok(combined.length > 0)
  assert.ok(combined.every((t) => t.protocol === "tcp" && t.nodeId === "node-sh-01" && t.statusKind === "running"))
})

test("sorts by name ascending by default and createdAt descending when requested", () => {
  const byName = filterAndSortTunnels(tunnels, defaultQuery, {})
  const names = byName.map((t) => t.name)
  assert.deepEqual(names, [...names].sort((a, b) => a.localeCompare(b)))
  const byDate = filterAndSortTunnels(
    tunnels,
    { ...defaultQuery, sort: { field: "createdAt", desc: true } },
    {}
  )
  assert.equal(byDate[0].createdAt >= byDate[1].createdAt, true)
})

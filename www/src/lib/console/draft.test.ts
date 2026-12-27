import assert from "node:assert/strict"
import { test } from "node:test"
import { buildCreateTunnelInput, validateTunnelDraft, type ConsoleTunnelDraft } from "./draft"
import type { ConsoleDevice, ConsoleDomain, ConsoleNode } from "./types"

const nodes: ConsoleNode[] = [
  {
    id: "node-sh-01",
    name: "上海电信 · cn-sh-01",
    region: "华东 · 上海",
    status: "online",
    protocols: ["tcp", "udp", "http", "https"],
    portRange: "20000 – 45000",
    bandwidthMbps: 20,
    publicHost: "cn-sh-01.frp.example.com",
    tunnelCount: 6,
    lastHeartbeat: "2026-12-11T12:04:12Z",
    note: "",
  },
  {
    id: "node-hk-03",
    name: "香港 CN2 · hk-03",
    region: "中国香港",
    status: "maintenance",
    protocols: ["tcp", "udp", "https"],
    portRange: "10000 – 30000",
    bandwidthMbps: 30,
    publicHost: "hk-03.frp.example.com",
    tunnelCount: 1,
    lastHeartbeat: "2026-12-11T11:58:30Z",
    note: "",
  },
  {
    id: "node-bj-04",
    name: "北京联通 · bj-04",
    region: "华北 · 北京",
    status: "unavailable",
    protocols: ["tcp", "http", "https"],
    portRange: "40000 – 55000",
    bandwidthMbps: 20,
    publicHost: "bj-04.frp.example.com",
    tunnelCount: 0,
    lastHeartbeat: "2026-12-11T09:12:05Z",
    note: "",
  },
]

const devices: ConsoleDevice[] = [
  {
    id: "dev-nas",
    agentId: "nas-01",
    name: "nas-home",
    system: "linux",
    arch: "amd64",
    version: "v2.1.0",
    online: true,
    lastHeartbeat: "2026-12-11T12:03:42Z",
    tunnelCount: 8,
  },
  {
    id: "dev-pc",
    agentId: "win-02",
    name: "office-pc",
    system: "windows",
    arch: "amd64",
    version: "v2.0.8",
    online: false,
    lastHeartbeat: "2026-12-11T10:02:10Z",
    tunnelCount: 3,
  },
]

const domains: ConsoleDomain[] = [
  {
    id: "dom-photos",
    hostname: "photos.steven.site",
    verifyStatus: "verified",
    dnsStatus: "matched",
    boundTunnelId: "tun-3",
    boundTunnelName: "相册 HTTPS",
    txtToken: "9f2c7a41e8b3d05c",
    expiresAt: "2026-12-12T06:00:00Z",
  },
  {
    id: "dom-nas",
    hostname: "nas.steven.site",
    verifyStatus: "verified",
    dnsStatus: "unconfigured",
    txtToken: "4b8d1e6a03c7f952",
    expiresAt: "2026-12-12T08:30:00Z",
  },
  {
    id: "dom-blog",
    hostname: "blog.steven.com",
    verifyStatus: "pending",
    dnsStatus: "unchecked",
    txtToken: "7c1e9a2f5d804b63",
    expiresAt: "2026-12-12T06:00:00Z",
  },
]

const baseDraft: ConsoleTunnelDraft = {
  name: "相册 HTTPS",
  protocol: "https",
  deviceId: "dev-nas",
  nodeId: "node-sh-01",
  localAddress: "192.168.1.20",
  localPort: "443",
  remotePort: "",
  assignPort: "auto",
  domainId: "dom-nas",
  bandwidthLimitMbps: 0,
  quotaBytes: 0,
}

const ctx = {
  nodes,
  devices,
  domains,
  existingNames: ["NAS Web"],
}

test("valid HTTPS draft passes and offline device still produces a valid draft", () => {
  assert.deepEqual(validateTunnelDraft(baseDraft, ctx), {})
  const offline = validateTunnelDraft({ ...baseDraft, deviceId: "dev-pc" }, ctx)
  assert.deepEqual(offline, {})
})

test("maintenance or unavailable nodes are rejected even via preselected nodeId", () => {
  assert.equal(
    validateTunnelDraft({ ...baseDraft, nodeId: "node-hk-03" }, ctx).nodeId,
    "console.validation.nodeUnavailable"
  )
  assert.equal(
    validateTunnelDraft({ ...baseDraft, nodeId: "node-bj-04" }, ctx).nodeId,
    "console.validation.nodeUnavailable"
  )
  assert.equal(
    validateTunnelDraft({ ...baseDraft, nodeId: "node-sh-01", protocol: "http", domainId: "dom-hk" }, {
      ...ctx,
      nodes: [{ ...nodes[0], protocols: ["tcp"] }],
    }).nodeId,
    "console.validation.protocolUnsupported"
  )
})

test("validates TCP ports and local address format", () => {
  const tcp = { ...baseDraft, protocol: "tcp" as const, domainId: "", assignPort: "manual" as const }
  assert.equal(validateTunnelDraft({ ...tcp, localPort: "70000" }, ctx).localPort, "console.validation.portInvalid")
  assert.equal(validateTunnelDraft({ ...tcp, remotePort: "0" }, ctx).remotePort, "console.validation.portInvalid")
  assert.deepEqual(validateTunnelDraft({ ...tcp, remotePort: "33890" }, ctx), {})
  assert.equal(
    validateTunnelDraft({ ...tcp, localAddress: "https://127.0.0.1/app" }, ctx).localAddress,
    "console.validation.addressInvalid"
  )
  assert.equal(validateTunnelDraft({ ...tcp, name: "NAS Web" }, ctx).name, "console.validation.nameDuplicate")
  assert.equal(
    validateTunnelDraft({ ...tcp, localAddress: "::::" }, ctx).localAddress,
    "console.validation.addressInvalid"
  )
  assert.equal(
    validateTunnelDraft({ ...tcp, localAddress: "2001:0db8:85a3:0000:0000:8a2e:0370:7334" }, ctx).localAddress,
    undefined
  )
})

test("HTTP/HTTPS requires a verified unbound domain and switching to TCP drops domainId", () => {
  assert.equal(validateTunnelDraft({ ...baseDraft, domainId: "" }, ctx).domainId, "console.validation.domainRequired")
  assert.equal(validateTunnelDraft({ ...baseDraft, domainId: "dom-blog" }, ctx).domainId, "console.validation.domainUnverified")
  assert.equal(validateTunnelDraft({ ...baseDraft, domainId: "dom-photos", name: "另一个绑定" }, {
    ...ctx,
    domains: [{ ...domains[0], boundTunnelId: "tun-99" }],
  }).domainId, "console.validation.domainUnverified")

  const input = buildCreateTunnelInput({ ...baseDraft, protocol: "tcp", domainId: "dom-nas", localPort: "3389" })
  assert.equal(input.domainId, undefined)
  assert.equal(input.localPort, 3389)
  const httpsInput = buildCreateTunnelInput(baseDraft)
  assert.equal(httpsInput.domainId, "dom-nas")
  assert.equal(httpsInput.remotePort, undefined)
  const quotaInput = buildCreateTunnelInput({
    ...baseDraft,
    bandwidthLimitMbps: 10,
    quotaBytes: 10 * 1024 ** 3,
  })
  assert.equal(quotaInput.bandwidthLimitMbps, 10)
  assert.equal(quotaInput.quotaBytes, 10 * 1024 ** 3)
})

test("validates bandwidth and quota plan limits", () => {
  assert.deepEqual(
    validateTunnelDraft(
      { ...baseDraft, bandwidthLimitMbps: 20, quotaBytes: 50 * 1024 ** 3 },
      { ...ctx, maxBandwidthMbps: 20, maxQuotaBytes: 50 * 1024 ** 3 }
    ),
    {}
  )
  assert.equal(
    validateTunnelDraft(
      { ...baseDraft, bandwidthLimitMbps: 30 },
      { ...ctx, maxBandwidthMbps: 20 }
    ).bandwidthLimitMbps,
    "console.validation.bandwidthInvalid"
  )
  assert.equal(
    validateTunnelDraft(
      { ...baseDraft, quotaBytes: -1 },
      { ...ctx, maxQuotaBytes: 50 * 1024 ** 3 }
    ).quotaBytes,
    "console.validation.quotaInvalid"
  )
})

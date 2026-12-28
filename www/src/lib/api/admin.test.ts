import assert from "node:assert/strict"
import { test } from "node:test"
import { RespCode } from "../pb/common"
import {
  CreateAdminNodeRequest,
  CreateAdminNodeResponse,
  EnsureAdminNodeGatewayRequest,
  EnsureAdminNodeGatewayResponse,
  GetAdminOptionsRequest,
  GetAdminOptionsResponse,
  InstallAdminNodeRequest,
  InstallAdminNodeResponse,
} from "../pb/api_admin"
import {
  createAdminNode,
  ensureAdminNodeGateway,
  getAdminOptions,
  installAdminNode,
} from "./admin"

function protobufResponse<T>(
  codec: { toBinary(value: T): Uint8Array },
  value: T
): Response {
  return new Response(Uint8Array.from(codec.toBinary(value)).buffer, {
    headers: { "Content-Type": "application/x-protobuf" },
  })
}

function gatewaySummary(overrides: Record<string, unknown> = {}) {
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

test("createAdminNode sends only gateway connect URL, bind address and port", async () => {
  const original = globalThis.fetch
  let captured: CreateAdminNodeRequest | undefined
  globalThis.fetch = async (url, init) => {
    assert.equal(String(url), "/api/v2/admin/nodes/create")
    assert.equal(init?.method, "POST")
    captured = CreateAdminNodeRequest.fromBinary(
      new Uint8Array(init!.body as ArrayBuffer)
    )
    return protobufResponse(
      CreateAdminNodeResponse,
      CreateAdminNodeResponse.create({
        status: { code: RespCode.SUCCESS, message: "" },
        node: {
          id: "node-1",
          name: "上海节点",
          code: "",
          region: "华东",
          status: "online",
          loadPercent: -1,
          updatedAt: 10n,
          lastSeenAt: 20n,
          remark: "",
          gateway: gatewaySummary({
            frpServerId: "gw-1",
            name: "上海节点-gateway",
          }),
        },
      })
    )
  }
  try {
    const node = await createAdminNode({
      name: "上海节点",
      region: "华东",
      gateway: {
        connectUrl: " tcp://192.0.2.10:7000 ",
        bindAddr: " 0.0.0.0 ",
        bindPort: 7001,
      },
    })
    assert.ok(captured?.gateway)
    assert.deepEqual(captured.gateway.connectUrls, ["tcp://192.0.2.10:7000"])
    assert.equal(captured.gateway.bindAddr, "0.0.0.0")
    assert.equal(captured.gateway.bindPort, 7001)
    assert.equal(captured.gateway.name, "")
    assert.equal(captured.gateway.sharingEnabled, undefined)
    assert.equal(captured.gateway.gatewayName, undefined)
    assert.deepEqual(captured.gateway.sharingProtocols, [])
    assert.equal(captured.gateway.sharingPortStart, 0)
    assert.equal(captured.gateway.sharingPortEnd, 0)
    assert.deepEqual(captured.gateway.accessHosts, [])
    assert.equal(node.gateway?.frpServerId, "gw-1")
    assert.equal(node.gateway?.name, "上海节点-gateway")
    assert.deepEqual(node.gateway?.connectUrls, ["tcp://127.0.0.1:7000"])
    assert.equal(node.gateway?.sharingEnabled, true)
    assert.deepEqual(node.gateway?.sharingProtocols, ["tcp", "udp"])
    assert.equal(node.gateway?.sharingPortStart, 30000)
    assert.equal(node.gateway?.sharingPortEnd, 30999)
    assert.equal(node.gateway?.desiredState, "RUNNING")
    assert.equal(node.gateway?.version, 1n)
  } finally {
    globalThis.fetch = original
  }
})

test("createAdminNode omits gateway when no override is supplied", async () => {
  const original = globalThis.fetch
  let captured: CreateAdminNodeRequest | undefined
  globalThis.fetch = async (_url, init) => {
    captured = CreateAdminNodeRequest.fromBinary(
      new Uint8Array(init!.body as ArrayBuffer)
    )
    return protobufResponse(
      CreateAdminNodeResponse,
      CreateAdminNodeResponse.create({
        status: { code: RespCode.SUCCESS, message: "" },
        node: {
          id: "node-1",
          name: "node",
          region: "华东",
          status: "offline",
          loadPercent: -1,
        },
      })
    )
  }
  try {
    const node = await createAdminNode({ name: "node", region: "华东" })
    assert.equal(captured?.gateway, undefined)
    assert.equal(node.gateway, undefined)
  } finally {
    globalThis.fetch = original
  }
})

test("installAdminNode passes gateway override and normalizes returned node gateway", async () => {
  const original = globalThis.fetch
  let captured: InstallAdminNodeRequest | undefined
  globalThis.fetch = async (url, init) => {
    assert.equal(String(url), "/api/v2/admin/nodes/install")
    captured = InstallAdminNodeRequest.fromBinary(
      new Uint8Array(init!.body as ArrayBuffer)
    )
    return protobufResponse(
      InstallAdminNodeResponse,
      InstallAdminNodeResponse.create({
        status: { code: RespCode.SUCCESS, message: "" },
        taskId: "task-1",
        state: "pending",
        message: "started",
        node: {
          id: "node-2",
          name: "edge",
          region: "华东",
          status: "offline",
          loadPercent: -1,
          gateway: gatewaySummary({
            frpServerId: "gw-2",
            name: "edge-gateway",
            connectUrls: ["tcp://192.0.2.10:7000"],
          }),
        },
      })
    )
  }
  try {
    const result = await installAdminNode({
      name: "edge",
      sshHost: "203.0.113.10",
      sshUser: "root",
      sshPassword: "secret",
      gateway: {
        connectUrl: "tcp://192.0.2.10:7000",
        bindAddr: "0.0.0.0",
        bindPort: 7000,
      },
    })
    assert.equal(result.taskId, "task-1")
    assert.ok(captured?.gateway)
    assert.deepEqual(captured.gateway.connectUrls, ["tcp://192.0.2.10:7000"])
    assert.equal(captured.gateway.bindPort, 7000)
    assert.equal(captured.gateway.sharingEnabled, undefined)
    assert.deepEqual(result.node?.gateway?.connectUrls, [
      "tcp://192.0.2.10:7000",
    ])
    assert.equal(result.node?.gateway?.name, "edge-gateway")
  } finally {
    globalThis.fetch = original
  }
})

test("ensureAdminNodeGateway supports default and overridden gateway requests", async () => {
  const original = globalThis.fetch
  const captured: EnsureAdminNodeGatewayRequest[] = []
  let call = 0
  globalThis.fetch = async (url, init) => {
    assert.equal(String(url), "/api/v2/admin/nodes/gateway/ensure")
    captured.push(
      EnsureAdminNodeGatewayRequest.fromBinary(
        new Uint8Array(init!.body as ArrayBuffer)
      )
    )
    call += 1
    const created = call === 1
    return protobufResponse(
      EnsureAdminNodeGatewayResponse,
      EnsureAdminNodeGatewayResponse.create({
        status: { code: RespCode.SUCCESS, message: "" },
        created,
        gateway: gatewaySummary({
          frpServerId: "gw-3",
          name: "node-gateway",
        }),
        node: {
          id: "node-3",
          name: "node",
          region: "华东",
          status: "online",
          loadPercent: -1,
          gateway: gatewaySummary({
            frpServerId: "gw-3",
            name: "node-gateway",
          }),
        },
      })
    )
  }
  try {
    const created = await ensureAdminNodeGateway({ id: "node-3" })
    assert.equal(captured[0].id, "node-3")
    assert.equal(captured[0].gateway, undefined)
    assert.equal(created.created, true)
    assert.equal(created.gateway?.frpServerId, "gw-3")
    assert.equal(created.node?.gateway?.name, "node-gateway")

    const existing = await ensureAdminNodeGateway({
      id: "node-3",
      gateway: {
        connectUrl: "tcp://198.51.100.2:7000",
        bindAddr: "127.0.0.1",
        bindPort: 7002,
      },
    })
    assert.equal(existing.created, false)
    assert.deepEqual(captured[1].gateway?.connectUrls, [
      "tcp://198.51.100.2:7000",
    ])
    assert.equal(captured[1].gateway?.bindAddr, "127.0.0.1")
    assert.equal(captured[1].gateway?.bindPort, 7002)
  } finally {
    globalThis.fetch = original
  }
})

test("getAdminOptions sends user and verified filters and maps gateways and domains", async () => {
  const original = globalThis.fetch
  const captured: GetAdminOptionsRequest[] = []
  globalThis.fetch = async (url, init) => {
    assert.equal(String(url), "/api/v2/admin/options/get")
    captured.push(
      GetAdminOptionsRequest.fromBinary(
        new Uint8Array(init!.body as ArrayBuffer)
      )
    )
    return protobufResponse(
      GetAdminOptionsResponse,
      GetAdminOptionsResponse.create({
        status: { code: RespCode.SUCCESS, message: "" },
        users: [{ id: 3n, username: "bob", email: "bob@example.com" }],
        nodes: [{ id: "agent-1", name: "Node 1", code: "n1" }],
        gateways: [
          {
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
          },
          {
            id: "gw-private",
            name: "Private Gateway",
            nodeId: "agent-1",
            nodeName: "Node 1",
            shared: false,
          },
        ],
        domains: [
          {
            id: "dom-1",
            hostname: "app.example.com",
            userId: 3n,
            userName: "bob",
            verifyStatus: "verified",
            verified: true,
            bound: false,
          },
        ],
        roles: [{ id: 1n, key: "admin", name: "Admin" }],
      })
    )
  }
  try {
    const options = await getAdminOptions({
      userId: "3",
      onlyVerifiedDomains: true,
    })
    assert.equal(captured[0].userId, 3n)
    assert.equal(captured[0].onlyVerifiedDomains, true)
    assert.equal(options.gateways.length, 2)
    assert.deepEqual(options.gateways[0], {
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
    })
    assert.equal(options.gateways[1].shared, false)
    assert.deepEqual(options.gateways[1].protocols, [])
    assert.deepEqual(options.domains, [
      {
        id: "dom-1",
        hostname: "app.example.com",
        userId: 3n,
        userName: "bob",
        verifyStatus: "verified",
        verified: true,
        bound: false,
      },
    ])

    await getAdminOptions()
    assert.equal(captured[1].userId, 0n)
    assert.equal(captured[1].onlyVerifiedDomains, false)
  } finally {
    globalThis.fetch = original
  }
})

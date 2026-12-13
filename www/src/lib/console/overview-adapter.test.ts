import assert from "node:assert/strict"
import { test } from "node:test"
import { AgentConnectionInfo, AgentInfo } from "../pb/types_agent"
import { GetOverviewTrafficResponse, GetPlatformOverviewResponse } from "../pb/api_user"
import { buildConsoleOverview } from "./overview-adapter"

test("buildConsoleOverview maps real snapshot and traffic without mock tunnels", () => {
  const snapshot = {
    ...GetPlatformOverviewResponse.create(),
    serviceCount: 4n,
    clients: [{ agentId: "a1", frpClientId: "c1", frpServerId: "s1", version: 1n }],
    servers: [{ agentId: "a1", frpServerId: "s1", version: 1n }],
    agents: [
      AgentInfo.create({ agentId: "a1", name: "nas", connection: AgentConnectionInfo.create({ online: true }) }),
      AgentInfo.create({ agentId: "a2", name: "pc", connection: AgentConnectionInfo.create({ online: false }), lastSeenAtMs: 1n }),
    ],
  }
  const traffic = {
    ...GetOverviewTrafficResponse.create(),
    startDay: "2026-12-01",
    endDay: "2026-12-02",
    buckets: [
      { day: "2026-12-01", proxyType: "tcp", trafficIn: 2_000_000_000n, trafficOut: 1_000_000_000n },
    ],
  }
  const result = buildConsoleOverview(snapshot, traffic)
  assert.equal(result.tunnelTotal, 4)
  assert.equal(result.connectorTotal, 1)
  assert.equal(result.serverTotal, 1)
  assert.equal(result.deviceTotal, 2)
  assert.equal(result.onlineDevices, 1)
  assert.equal(result.monthReceivedGb, 2)
  assert.equal(result.monthSentGb, 1)
  assert.deepEqual(result.series, [
    { day: "2026-12-01", receivedGb: 2, sentGb: 1 },
    { day: "2026-12-02", receivedGb: null, sentGb: null },
  ])
})

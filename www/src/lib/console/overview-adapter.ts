import type {
  GetOverviewTrafficResponse,
  GetPlatformOverviewResponse,
} from "../pb/api_user"
import { overviewTrafficSeries } from "../platform-overview"
import type { ConsoleDevice, ConsoleTrafficPoint } from "./types"

export type RealConsoleOverview = {
  tunnelTotal: number
  connectorTotal: number
  serverTotal: number
  deviceTotal: number
  onlineDevices: number
  monthReceivedGb: number
  monthSentGb: number
  series: ConsoleTrafficPoint[]
}

const GB = 1_000_000_000

export function buildConsoleOverview(
  snapshot: GetPlatformOverviewResponse,
  traffic: GetOverviewTrafficResponse
): RealConsoleOverview {
  const summary = overviewTrafficSeries(traffic)
  return {
    tunnelTotal: Number(snapshot.serviceCount) || snapshot.clients.length,
    connectorTotal: snapshot.clients.length,
    serverTotal: snapshot.servers.length,
    deviceTotal: snapshot.agents.length,
    onlineDevices: snapshot.agents.filter((agent) => agent.connection?.online).length,
    monthReceivedGb: Number(summary.inBytes) / GB,
    monthSentGb: Number(summary.outBytes) / GB,
    series: summary.days.map((day) => ({
      day: day.day,
      receivedGb: day.reported ? Number(day.inBytes) / GB : null,
      sentGb: day.reported ? Number(day.outBytes) / GB : null,
    })),
  }
}

export function mapSnapshotDevices(snapshot: GetPlatformOverviewResponse): ConsoleDevice[] {
  return snapshot.agents.map((agent) => ({
    id: agent.agentId,
    agentId: agent.agentId,
    name: agent.name || agent.agentId,
    version: "",
    online: agent.connection?.online ?? false,
    lastHeartbeat: agent.lastSeenAtMs ? new Date(Number(agent.lastSeenAtMs)).toISOString() : "",
    tunnelCount: snapshot.clients.filter((client) => client.agentId === agent.agentId).length,
  }))
}

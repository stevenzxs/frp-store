import type { PublicNodeItem } from "../pb/api_user"
import type { ConsoleNode } from "./types"

export function mapPublicNode(item: PublicNodeItem): ConsoleNode {
  return {
    id: item.id,
    name: item.name,
    shared: item.shared,
    region: "",
    status: item.online ? "online" : "unavailable",
    protocols: item.protocols.filter(
      (p): p is ConsoleNode["protocols"][number] =>
        ["tcp", "udp", "http", "https"].includes(p)
    ),
    portRange: item.portRange,
    bandwidthMbps: item.bandwidthMbps,
    publicHost: item.publicHosts[0] ?? "",
    tunnelCount: 0,
    gatewayCount: Number(item.serverCount),
    lastHeartbeat: item.lastSeenAt
      ? new Date(Number(item.lastSeenAt)).toISOString()
      : "",
    note: item.note,
  }
}

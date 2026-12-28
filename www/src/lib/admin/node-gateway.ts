import type { ParseKeys } from "i18next"
import type { AdminNodeGateway, AdminNodeItem } from "../api/admin"

export const adminNodeGatewayExportHeaderKeys: readonly ParseKeys[] = [
  "admin.nodes.gateway.name",
  "admin.nodes.gateway.id",
  "admin.nodes.gateway.defaultAddress",
  "admin.nodes.gateway.listenAddress",
  "admin.nodes.gateway.listenPort",
  "admin.nodes.gateway.sharingStatus",
  "admin.nodes.gateway.sharingProtocols",
  "admin.nodes.gateway.sharingPortRange",
]

export type NodeGatewayExportLabels = {
  sharedEnabled: string
  sharedDisabled: string
}

export function gatewayConnectUrlsText(
  gateway?: AdminNodeGateway | null
): string {
  if (!gateway || gateway.connectUrls.length === 0) return "—"
  return gateway.connectUrls.join(", ")
}

export function gatewayProtocolsText(
  gateway?: AdminNodeGateway | null
): string {
  if (!gateway || gateway.sharingProtocols.length === 0) return "—"
  return gateway.sharingProtocols
    .map((protocol) => protocol.toUpperCase())
    .join("/")
}

export function gatewayPortRangeText(
  gateway?: AdminNodeGateway | null
): string {
  if (
    !gateway ||
    (gateway.sharingPortStart <= 0 && gateway.sharingPortEnd <= 0)
  )
    return "—"
  return `${gateway.sharingPortStart}-${gateway.sharingPortEnd}`
}

function gatewayExportPortRange(gateway: AdminNodeGateway): string {
  if (gateway.sharingPortStart <= 0 && gateway.sharingPortEnd <= 0) return ""
  return `${gateway.sharingPortStart}-${gateway.sharingPortEnd}`
}

// 与后端导出前缀后追加的 8 列一致；无网关时全部留空。
export function nodeGatewayExportCells(
  node: Pick<AdminNodeItem, "gateway">,
  labels: NodeGatewayExportLabels
): string[] {
  const gateway = node.gateway
  if (!gateway) return ["", "", "", "", "", "", "", ""]
  return [
    gateway.name,
    gateway.frpServerId,
    gateway.connectUrls.join(" "),
    gateway.bindAddr,
    gateway.bindPort > 0 ? String(gateway.bindPort) : "",
    gateway.sharingEnabled ? labels.sharedEnabled : labels.sharedDisabled,
    gateway.sharingProtocols.join(","),
    gatewayExportPortRange(gateway),
  ]
}

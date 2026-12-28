import type { AdminOptionDomain, AdminOptionGateway } from "../api/admin"

export function gatewaySupportsProtocol(
  gateway: AdminOptionGateway,
  protocol: string
): boolean {
  const target = protocol.trim().toLowerCase()
  if (!target || !gateway.shared) return false
  return gateway.protocols.some(
    (item) => item.trim().toLowerCase() === target
  )
}

export function isGatewaySelectable(
  gateway: AdminOptionGateway,
  protocol?: string
): boolean {
  if (!gateway.shared) return false
  if (protocol === undefined) return true
  return gatewaySupportsProtocol(gateway, protocol)
}

export function selectableGateways(
  gateways: readonly AdminOptionGateway[],
  protocol?: string
): AdminOptionGateway[] {
  return gateways.filter(
    (gateway) => gateway.id && isGatewaySelectable(gateway, protocol)
  )
}

// 新建隧道时 node_id 必须提交支持所选协议的共享网关 frp_server_id；未选或已失效时回退第一个可用共享网关。
export function resolveTunnelNodeId(
  gateways: readonly AdminOptionGateway[],
  selectedId: string,
  protocol?: string
): string {
  const shared = selectableGateways(gateways, protocol)
  if (selectedId && shared.some((gateway) => gateway.id === selectedId))
    return selectedId
  return shared[0]?.id ?? ""
}

export function gatewayProtocolsText(gateway?: AdminOptionGateway | null): string {
  if (!gateway || gateway.protocols.length === 0) return "—"
  return gateway.protocols.map((protocol) => protocol.toUpperCase()).join("/")
}

export function gatewayPortRangeText(gateway?: AdminOptionGateway | null): string {
  if (
    !gateway ||
    (gateway.portRangeStart <= 0 && gateway.portRangeEnd <= 0)
  )
    return "—"
  return `${gateway.portRangeStart}-${gateway.portRangeEnd}`
}

// 候选域名必须是目标用户已验证且未绑定的域名；已绑定域名无法再绑定新隧道。
export function filterAvailableDomains(
  domains: readonly AdminOptionDomain[],
  userId: string | bigint | number | undefined
): AdminOptionDomain[] {
  const target = userId === undefined ? "" : String(userId).trim()
  if (!target) return []
  return domains.filter(
    (domain) =>
      domain.id !== "" &&
      String(domain.userId) === target &&
      domain.verified &&
      !domain.bound
  )
}

export function resolveTunnelDomainId(
  domains: readonly AdminOptionDomain[],
  userId: string | bigint | number | undefined,
  selectedId: string
): string {
  const candidates = filterAvailableDomains(domains, userId)
  if (selectedId && candidates.some((domain) => domain.id === selectedId))
    return selectedId
  return candidates[0]?.id ?? ""
}

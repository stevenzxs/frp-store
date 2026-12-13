import type { ListQuery } from "../list-query"
import type { ConsoleProtocol, ConsoleTunnel, ConsoleTunnelStatusKind } from "./types"

export type TunnelFilters = {
  protocol?: ConsoleProtocol | ""
  nodeId?: string
  deviceId?: string
  statusKind?: ConsoleTunnelStatusKind | ""
}

export function filterAndSortTunnels(
  tunnels: readonly ConsoleTunnel[],
  query: ListQuery,
  filters: TunnelFilters
): ConsoleTunnel[] {
  const keyword = query.keyword.trim().toLowerCase()
  const filtered = tunnels.filter((tunnel) => {
    if (
      keyword &&
      !tunnel.name.toLowerCase().includes(keyword) &&
      !tunnel.publicUrl.toLowerCase().includes(keyword)
    )
      return false
    if (filters.protocol && tunnel.protocol !== filters.protocol) return false
    if (filters.nodeId && tunnel.nodeId !== filters.nodeId) return false
    if (filters.deviceId && tunnel.deviceId !== filters.deviceId) return false
    if (filters.statusKind && tunnel.statusKind !== filters.statusKind) return false
    return true
  })
  const field = query.sort?.field ?? "name"
  const desc = query.sort?.desc ?? false
  return [...filtered].sort((a, b) => {
    const cmp =
      field === "createdAt"
        ? a.createdAt.localeCompare(b.createdAt)
        : a.name.localeCompare(b.name)
    return desc ? -cmp : cmp
  })
}

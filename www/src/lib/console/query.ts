import {
  queryOptions,
  useMutation,
  useQuery,
  useQueryClient,
} from "@tanstack/react-query"
import type { ApplyRecord, ConsoleDevice, ConsoleTunnel, TrafficRange } from "./types"
import { usePageVisible } from "../query/visibility"
import { getPublicNodes } from "../api/platform"
import { mapPublicNode } from "./public-nodes"
import {
  checkConsoleDomainDns,
  createConsoleDevice,
  createConsoleDomain,
  createConsoleTunnel,
  deleteConsoleDevice,
  deleteConsoleDomain,
  deleteConsoleTunnel,
  getConsoleDeviceCredential,
  getConsoleTunnel,
  listConsoleDevices,
  listConsoleDomains,
  listConsoleTunnels,
  purchaseConsoleTrafficPackage,
  revokeConsoleDevice,
  setConsoleTunnelStopped,
  updateConsoleTunnelTarget,
  verifyConsoleDomain,
  type CreateConsoleTunnelPayload,
  type ListConsoleTunnelsParams,
  type PurchaseConsoleTrafficPackagePayload,
} from "../api/console"
import type {
  ConsoleDeviceItem,
  ConsoleDomainItem,
  ConsoleTunnelItem,
} from "../pb/api_console"
import type { ConsoleDomain } from "./types"
import type { ParseKeys } from "i18next"

export const consoleKeys = {
  all: ["console"] as const,
  overview: (range: TrafficRange) => ["console", "overview", range] as const,
  tunnels: (params?: ListConsoleTunnelsParams) =>
    ["console", "tunnels", params ?? {}] as const,
  tunnel: (id: string) => ["console", "tunnel", id] as const,
  nodes: () => ["console", "nodes"] as const,
  domains: () => ["console", "domains"] as const,
  devices: () => ["console", "devices"] as const,
  deviceCredential: (id: string) =>
    ["console", "deviceCredential", id] as const,
  artifacts: () => ["console", "artifacts"] as const,
  records: (id: string) => ["console", "records", id] as const,
}

export function mapConsoleTunnel(item: ConsoleTunnelItem): ConsoleTunnel {
  const statusKind = [
    "running",
    "syncing",
    "waitingDevice",
    "nodeOffline",
    "failed",
    "stopped",
  ].includes(item.statusKind)
    ? (item.statusKind as ConsoleTunnel["statusKind"])
    : "syncing"
  return {
    id: item.id,
    name: item.name,
    protocol: item.protocol as ConsoleTunnel["protocol"],
    statusKind,
    nodeId: item.nodeId,
    nodeName: item.nodeName,
    deviceId: item.deviceId,
    deviceName: item.deviceName,
    publicUrl: item.publicUrl,
    localAddress: item.localAddress,
    localPort: item.localPort,
    version: Number(item.version),
    runningVersion: item.runningVersion
      ? Number(item.runningVersion)
      : undefined,
    changePending: false,
    bandwidthLimitMbps: item.bandwidthLimitMbps ?? 0,
    quotaBytes: Number(item.quotaBytes ?? 0n),
    quotaCycleStartedAt: Number(item.quotaCycleStartedAt ?? 0n),
    quotaCycleEndsAt: Number(item.quotaCycleEndsAt ?? 0n),
    quotaCycleUsedOutBytes: Number(item.quotaCycleUsedOutBytes ?? 0n),
    packageBalanceBytes: Number(item.packageBalanceBytes ?? 0n),
    quotaRemainingBytes: Number(item.quotaRemainingBytes ?? 0n),
    quotaBlocked: item.quotaBlocked ?? false,
    quotaBlockedAt: Number(item.quotaBlockedAt ?? 0n),
    quotaUnlimited: item.quotaUnlimited ?? (item.quotaBytes ?? 0n) <= 0n,
    stopped: item.stopped ?? false,
    createdAt: item.createdAt
      ? new Date(Number(item.createdAt)).toISOString()
      : "",
    updatedAt: item.updatedAt
      ? new Date(Number(item.updatedAt)).toISOString()
      : "",
  }
}

function mapConsoleDevice(item: ConsoleDeviceItem): ConsoleDevice {
  return {
    id: item.agentId,
    agentId: item.agentId,
    name: item.name,
    version: "",
    revision: Number(item.version),
    online: item.online,
    lastHeartbeat: item.lastSeenAt
      ? new Date(Number(item.lastSeenAt)).toISOString()
      : "",
    tunnelCount: Number(item.tunnelCount),
  }
}

export const consoleTunnelsOptions = (params?: ListConsoleTunnelsParams) =>
  queryOptions({
    queryKey: consoleKeys.tunnels(params),
    queryFn: async () => {
      const response = await listConsoleTunnels(params)
      return {
        rows: (response.tunnels ?? []).map(mapConsoleTunnel),
        total: Number(response.total),
      }
    },
    staleTime: 15_000,
  })

export const consoleTunnelOptions = (id: string) =>
  queryOptions({
    queryKey: consoleKeys.tunnel(id),
    queryFn: async () => mapConsoleTunnel((await getConsoleTunnel(id)).tunnel!),
    enabled: !!id,
  })

export const consoleNodesOptions = (visible = true) =>
  queryOptions({
    queryKey: consoleKeys.nodes(),
    queryFn: async () => {
      const response = await getPublicNodes()
      return (response.nodes ?? []).map(mapPublicNode)
    },
    staleTime: 30_000,
    refetchInterval: visible ? 30_000 : false,
  })

const domainErrorKeys: Record<string, ParseKeys> = {
  not_found: "console.domains.errNoTxt",
  mismatch: "console.domains.errTxtMismatch",
  timeout: "console.domains.errTimeout",
  expired: "console.domains.errExpired",
  dns_error: "console.domains.errDnsError",
  unconfigured: "console.domains.errNoCname",
}

export function mapConsoleDomain(item: ConsoleDomainItem): ConsoleDomain {
  return {
    id: item.id,
    hostname: item.hostname,
    verifyStatus: ["verified", "pending", "failed"].includes(item.verifyStatus)
      ? (item.verifyStatus as ConsoleDomain["verifyStatus"])
      : "pending",
    dnsStatus: ["matched", "unconfigured", "unchecked"].includes(item.dnsStatus)
      ? (item.dnsStatus as ConsoleDomain["dnsStatus"])
      : "unchecked",
    boundTunnelId: item.boundTunnelId || undefined,
    boundTunnelName: item.boundTunnelName || undefined,
    txtToken: item.txtToken,
    expiresAt: item.expiresAt
      ? new Date(Number(item.expiresAt)).toISOString()
      : "",
    lastCheckedAt: item.lastCheckedAt
      ? new Date(Number(item.lastCheckedAt)).toISOString()
      : undefined,
    lastErrorKey: item.lastErrorReason
      ? domainErrorKeys[item.lastErrorReason]
      : undefined,
  }
}

export const consoleDomainsOptions = () =>
  queryOptions({
    queryKey: consoleKeys.domains(),
    queryFn: async () =>
      ((await listConsoleDomains()).domains ?? []).map(mapConsoleDomain),
    staleTime: 15_000,
  })

export const consoleDevicesOptions = (visible = true) =>
  queryOptions({
    queryKey: consoleKeys.devices(),
    queryFn: async () =>
      (await listConsoleDevices()).devices.map(mapConsoleDevice),
    staleTime: 15_000,
    refetchInterval: visible ? 15_000 : false,
  })

export function useConsoleTunnels(params?: ListConsoleTunnelsParams) {
  const visible = usePageVisible()
  return useQuery({
    ...consoleTunnelsOptions(params),
    refetchInterval: visible ? 15_000 : false,
  })
}

export function useConsoleTunnel(id: string) {
  const visible = usePageVisible()
  return useQuery({
    ...consoleTunnelOptions(id),
    refetchInterval: visible && id ? 5_000 : false,
  })
}

export function useConsoleNodes() {
  return useQuery(consoleNodesOptions(usePageVisible()))
}

export function useConsoleDomains() {
  return useQuery(consoleDomainsOptions())
}

export function useConsoleDevices() {
  return useQuery(consoleDevicesOptions(usePageVisible()))
}

export function useConsoleDeviceCredential(agentId?: string) {
  return useQuery({
    queryKey: consoleKeys.deviceCredential(agentId ?? ""),
    queryFn: async () => (await getConsoleDeviceCredential(agentId!)).secret,
    enabled: !!agentId,
    staleTime: 60_000,
  })
}

export function useConsoleRecords(_id: string) {
  // 2A 暂无独立应用记录接口，返回空列表，避免展示 Mock 合成记录。
  return useQuery({
    queryKey: ["console", "records-empty", _id],
    queryFn: async (): Promise<ApplyRecord[]> => [],
    staleTime: Infinity,
  })
}

function useConsoleInvalidatingMutation<TInput, TOutput>(
  fn: (input: TInput) => Promise<TOutput>
) {
  const client = useQueryClient()
  return useMutation({
    mutationFn: fn,
    onSettled: () => {
      void client.invalidateQueries({ queryKey: consoleKeys.all })
    },
  })
}

export function useCreateTunnel() {
  return useConsoleInvalidatingMutation(
    async (input: CreateConsoleTunnelPayload) => {
      const response = await createConsoleTunnel(input)
      return mapConsoleTunnel(response.tunnel!)
    }
  )
}

export function useSetTunnelStopped() {
  return useConsoleInvalidatingMutation(
    async ({
      id,
      expectedVersion,
      stopped,
    }: {
      id: string
      expectedVersion: number
      stopped: boolean
    }) => {
      const response = await setConsoleTunnelStopped(
        id,
        BigInt(expectedVersion),
        stopped
      )
      return mapConsoleTunnel(response.tunnel!)
    }
  )
}

export function useUpdateTunnelTarget() {
  return useConsoleInvalidatingMutation(
    async ({
      id,
      expectedVersion,
      localAddress,
      localPort,
    }: {
      id: string
      expectedVersion: number
      localAddress: string
      localPort: number
    }) => {
      const response = await updateConsoleTunnelTarget(
        id,
        BigInt(expectedVersion),
        localAddress,
        localPort
      )
      return mapConsoleTunnel(response.tunnel!)
    }
  )
}

export function useDeleteTunnel() {
  return useConsoleInvalidatingMutation(
    ({ id, expectedVersion }: { id: string; expectedVersion: number }) =>
      deleteConsoleTunnel(id, BigInt(expectedVersion))
  )
}

export function usePurchaseTrafficPackage() {
  return useConsoleInvalidatingMutation(
    async (input: PurchaseConsoleTrafficPackagePayload) => {
      const response = await purchaseConsoleTrafficPackage(input)
      return {
        tunnel: response.tunnel
          ? mapConsoleTunnel(response.tunnel)
          : undefined,
        message: response.message,
      }
    }
  )
}

export function useAddDomain() {
  return useConsoleInvalidatingMutation(async (hostname: string) => {
    const response = await createConsoleDomain(hostname)
    return mapConsoleDomain(response.domain!)
  })
}

export function useVerifyDomain() {
  return useConsoleInvalidatingMutation(async (id: string) => {
    const response = await verifyConsoleDomain(id)
    return mapConsoleDomain(response.domain!)
  })
}

export function useCheckDomainDns() {
  return useConsoleInvalidatingMutation(
    async ({ id, nodeId }: { id: string; nodeId?: string }) => {
      const response = await checkConsoleDomainDns(id, nodeId)
      return mapConsoleDomain(response.domain!)
    }
  )
}

export function useDeleteDomain() {
  return useConsoleInvalidatingMutation((id: string) =>
    deleteConsoleDomain(id)
  )
}

export function useRegisterDevice() {
  const client = useQueryClient()
  const mutation = useConsoleInvalidatingMutation(async (name: string) => {
    const response = await createConsoleDevice(name)
    return {
      device: mapConsoleDevice(response.device!),
      secret: response.secret,
    }
  })
  return {
    ...mutation,
    mutateAsync: async (name: string) => {
      const result = await mutation.mutateAsync(name)
      client.setQueryData(
        consoleKeys.deviceCredential(result.device.id),
        result.secret
      )
      return result.device
    },
  }
}

export function useRevokeDevice() {
  const client = useQueryClient()
  const mutation = useConsoleInvalidatingMutation(
    async ({ id, revision }: { id: string; revision: number }) => {
      const response = await revokeConsoleDevice(id, BigInt(revision))
      return { id, secret: response.secret }
    }
  )
  return {
    ...mutation,
    mutate: (
      { id, revision }: { id: string; revision: number },
      options?: { onSuccess?: () => void; onError?: (error: unknown) => void }
    ) =>
      mutation.mutate(
        { id, revision },
        {
          ...options,
          onSuccess: (data) => {
            client.setQueryData(consoleKeys.deviceCredential(id), data.secret)
            options?.onSuccess?.()
          },
        }
      ),
  }
}

export function useDeleteDevice() {
  return useConsoleInvalidatingMutation(
    ({ id, revision }: { id: string; revision: number }) =>
      deleteConsoleDevice(id, BigInt(revision))
  )
}

import {
  CheckConsoleDomainDNSRequest,
  CheckConsoleDomainDNSResponse,
  CreateConsoleDeviceRequest,
  CreateConsoleDeviceResponse,
  CreateConsoleDomainRequest,
  CreateConsoleDomainResponse,
  CreateConsoleTunnelRequest,
  CreateConsoleTunnelResponse,
  DeleteConsoleDeviceRequest,
  DeleteConsoleDeviceResponse,
  DeleteConsoleDomainRequest,
  DeleteConsoleDomainResponse,
  DeleteConsoleTunnelRequest,
  DeleteConsoleTunnelResponse,
  GetConsoleDeviceCredentialRequest,
  GetConsoleDeviceCredentialResponse,
  GetConsoleTunnelRequest,
  GetConsoleTunnelResponse,
  ListConsoleDevicesRequest,
  ListConsoleDevicesResponse,
  ListConsoleDomainsRequest,
  ListConsoleDomainsResponse,
  ListConsoleTunnelsRequest,
  ListConsoleTunnelsResponse,
  PurchaseConsoleTrafficPackageRequest,
  PurchaseConsoleTrafficPackageResponse,
  RevokeConsoleDeviceRequest,
  RevokeConsoleDeviceResponse,
  SetConsoleTunnelStoppedRequest,
  SetConsoleTunnelStoppedResponse,
  UpdateConsoleTunnelRequest,
  UpdateConsoleTunnelResponse,
  VerifyConsoleDomainRequest,
  VerifyConsoleDomainResponse,
} from "../pb/api_console"
import { request } from "./request"
import type { RequestOptions } from "./request"

export function listConsoleDevices(options?: RequestOptions) {
  return request(
    "/api/v2/console/devices/list",
    "POST",
    ListConsoleDevicesRequest,
    ListConsoleDevicesResponse,
    {},
    options
  )
}

export function createConsoleDevice(name: string, options?: RequestOptions) {
  return request(
    "/api/v2/console/devices/create",
    "POST",
    CreateConsoleDeviceRequest,
    CreateConsoleDeviceResponse,
    { name },
    options
  )
}

export function getConsoleDeviceCredential(
  agentId: string,
  options?: RequestOptions
) {
  return request(
    "/api/v2/console/devices/credential",
    "POST",
    GetConsoleDeviceCredentialRequest,
    GetConsoleDeviceCredentialResponse,
    { agentId },
    options
  )
}

export function revokeConsoleDevice(
  agentId: string,
  expectedVersion: bigint,
  options?: RequestOptions
) {
  return request(
    "/api/v2/console/devices/revoke",
    "POST",
    RevokeConsoleDeviceRequest,
    RevokeConsoleDeviceResponse,
    { agentId, expectedVersion },
    options
  )
}

export function deleteConsoleDevice(
  agentId: string,
  expectedVersion: bigint,
  options?: RequestOptions
) {
  return request(
    "/api/v2/console/devices/delete",
    "POST",
    DeleteConsoleDeviceRequest,
    DeleteConsoleDeviceResponse,
    { agentId, expectedVersion },
    options
  )
}

export type ListConsoleTunnelsParams = {
  page?: number
  pageSize?: number
  keyword?: string
  protocol?: string
  nodeId?: string
  deviceId?: string
  status?: string
  sortField?: string
  sortDesc?: boolean
}

export function listConsoleTunnels(
  params: ListConsoleTunnelsParams = {},
  options?: RequestOptions
) {
  return request(
    "/api/v2/console/tunnels/list",
    "POST",
    ListConsoleTunnelsRequest,
    ListConsoleTunnelsResponse,
    {
      page: params.page ?? 1,
      pageSize: params.pageSize ?? 20,
      keyword: params.keyword ?? "",
      protocol: params.protocol ?? "",
      nodeId: params.nodeId ?? "",
      deviceId: params.deviceId ?? "",
      status: params.status ?? "",
      ...(params.sortField
        ? { sort: { field: params.sortField, desc: params.sortDesc ?? false } }
        : {}),
    },
    options
  )
}

export function getConsoleTunnel(id: string, options?: RequestOptions) {
  return request(
    "/api/v2/console/tunnels/get",
    "POST",
    GetConsoleTunnelRequest,
    GetConsoleTunnelResponse,
    { id },
    options
  )
}

export type CreateConsoleTunnelPayload = {
  name: string
  protocol: "tcp" | "udp" | "http" | "https"
  deviceId: string
  nodeId: string
  localAddress: string
  localPort: number
  remotePort?: number
  domainId?: string
  bandwidthLimitMbps?: number
  quotaBytes?: bigint | number
  idempotencyKey: string
}

export function createConsoleTunnel(
  input: CreateConsoleTunnelPayload,
  options?: RequestOptions
) {
  return request(
    "/api/v2/console/tunnels/create",
    "POST",
    CreateConsoleTunnelRequest,
    CreateConsoleTunnelResponse,
    {
      name: input.name,
      protocol: input.protocol,
      deviceId: input.deviceId,
      nodeId: input.nodeId,
      localAddress: input.localAddress,
      localPort: input.localPort,
      remotePort: input.remotePort ?? 0,
      domainId: input.domainId ?? "",
      idempotencyKey: input.idempotencyKey,
      bandwidthLimitMbps: input.bandwidthLimitMbps ?? 0,
      quotaBytes: toBigInt(input.quotaBytes),
    },
    options
  )
}

export type PurchaseConsoleTrafficPackagePayload = {
  tunnelId?: string
  frpClientProxyId?: string
  packageId?: string
  packageBytes?: bigint | number
}

export function purchaseConsoleTrafficPackage(
  input: PurchaseConsoleTrafficPackagePayload,
  options?: RequestOptions
) {
  return request(
    "/api/v2/console/tunnels/traffic-packages/purchase",
    "POST",
    PurchaseConsoleTrafficPackageRequest,
    PurchaseConsoleTrafficPackageResponse,
    {
      tunnelId: input.tunnelId ?? "",
      frpClientProxyId: input.frpClientProxyId ?? "",
      packageId: input.packageId ?? "",
      packageBytes: toBigInt(input.packageBytes),
    },
    options
  )
}

export function toBigInt(value: bigint | number | undefined): bigint {
  if (typeof value === "bigint") return value
  if (typeof value === "number" && Number.isFinite(value) && value > 0)
    return BigInt(Math.trunc(value))
  return 0n
}

export function updateConsoleTunnelTarget(
  id: string,
  expectedVersion: bigint,
  localAddress: string,
  localPort: number
) {
  return request(
    "/api/v2/console/tunnels/update",
    "POST",
    UpdateConsoleTunnelRequest,
    UpdateConsoleTunnelResponse,
    {
      id,
      expectedVersion,
      localAddress,
      localPort,
    }
  )
}

export function setConsoleTunnelStopped(
  id: string,
  expectedVersion: bigint,
  stopped: boolean
) {
  return request(
    stopped ? "/api/v2/console/tunnels/stop" : "/api/v2/console/tunnels/start",
    "POST",
    SetConsoleTunnelStoppedRequest,
    SetConsoleTunnelStoppedResponse,
    { id, expectedVersion, stopped }
  )
}

export function deleteConsoleTunnel(id: string, expectedVersion: bigint) {
  return request(
    "/api/v2/console/tunnels/delete",
    "POST",
    DeleteConsoleTunnelRequest,
    DeleteConsoleTunnelResponse,
    {
      id,
      expectedVersion,
    }
  )
}

export function listConsoleDomains(options?: RequestOptions) {
  return request(
    "/api/v2/console/domains/list",
    "POST",
    ListConsoleDomainsRequest,
    ListConsoleDomainsResponse,
    {},
    options
  )
}

export function createConsoleDomain(
  hostname: string,
  options?: RequestOptions
) {
  return request(
    "/api/v2/console/domains/create",
    "POST",
    CreateConsoleDomainRequest,
    CreateConsoleDomainResponse,
    { hostname },
    options
  )
}

export function verifyConsoleDomain(id: string, options?: RequestOptions) {
  return request(
    "/api/v2/console/domains/verify",
    "POST",
    VerifyConsoleDomainRequest,
    VerifyConsoleDomainResponse,
    { id },
    options
  )
}

export function checkConsoleDomainDns(
  id: string,
  nodeId?: string,
  options?: RequestOptions
) {
  return request(
    "/api/v2/console/domains/check-dns",
    "POST",
    CheckConsoleDomainDNSRequest,
    CheckConsoleDomainDNSResponse,
    { id, nodeId: nodeId ?? "" },
    options
  )
}

export function deleteConsoleDomain(id: string, options?: RequestOptions) {
  return request(
    "/api/v2/console/domains/delete",
    "POST",
    DeleteConsoleDomainRequest,
    DeleteConsoleDomainResponse,
    { id },
    options
  )
}

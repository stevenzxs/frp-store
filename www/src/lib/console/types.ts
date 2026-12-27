export type ConsoleProtocol = "tcp" | "udp" | "http" | "https"
export type TrafficRange = "7d" | "30d"

export type ConsoleTunnelStatusKind =
  | "running"
  | "syncing"
  | "waitingDevice"
  | "nodeOffline"
  | "failed"
  | "stopped"

import type { ParseKeys } from "i18next"

export type ConsoleTunnel = {
  id: string
  name: string
  protocol: ConsoleProtocol
  statusKind: ConsoleTunnelStatusKind
  statusNoteKey?: ParseKeys
  nodeId: string
  nodeName: string
  deviceId: string
  deviceName: string
  publicUrl: string
  localAddress: string
  localPort: number
  domainId?: string
  domain?: string
  version: number
  runningVersion?: number
  changePending?: boolean
  bandwidthLimitMbps: number
  quotaBytes: number
  quotaCycleStartedAt: number
  quotaCycleEndsAt: number
  quotaCycleUsedOutBytes: number
  packageBalanceBytes: number
  quotaRemainingBytes: number
  quotaBlocked: boolean
  quotaBlockedAt: number
  quotaUnlimited: boolean
  stopped: boolean
  createdAt: string
  updatedAt: string
}

export type ConsoleNodeStatus = "online" | "maintenance" | "unavailable"

export type ConsoleNode = {
  id: string
  name: string
  shared?: boolean
  region: string
  status: ConsoleNodeStatus
  protocols: readonly ConsoleProtocol[]
  portRange: string
  bandwidthMbps: number
  publicHost: string
  tunnelCount: number
  gatewayCount?: number
  lastHeartbeat: string
  note: string
}

export type ConsoleDomainVerifyStatus = "verified" | "pending" | "failed"
export type ConsoleDomainDnsStatus = "matched" | "unconfigured" | "unchecked"

export type ConsoleDomain = {
  id: string
  hostname: string
  verifyStatus: ConsoleDomainVerifyStatus
  dnsStatus: ConsoleDomainDnsStatus
  boundTunnelId?: string
  boundTunnelName?: string
  txtToken: string
  expiresAt: string
  lastCheckedAt?: string
  lastErrorKey?: ParseKeys
}

export type ConsoleSystem = "windows" | "linux" | "macos"
export type ConsoleArch = "amd64" | "arm64"

export type ConsoleDevice = {
  id: string
  agentId: string
  name: string
  system?: ConsoleSystem
  arch?: ConsoleArch
  version: string
  revision?: number
  online: boolean
  lastHeartbeat: string
  tunnelCount: number
}

export type ConsoleTrafficPoint = {
  day: string
  receivedGb: number | null
  sentGb: number | null
}

export type ConsoleOverview = {
  tunnelTotal: number
  running: number
  stopped: number
  pendingCount: number
  errorCount: number
  receivedGb: number
  sentGb: number
  monthReceivedGb: number
  monthSentGb: number
  series: readonly ConsoleTrafficPoint[]
}

export type ConsoleArtifact = {
  system: ConsoleSystem
  arch: ConsoleArch
  version: string
  fileName: string
  sizeLabel: string
  releasedAt: string
  sha256: string
}

export type CreateConsoleTunnelInput = {
  name: string
  protocol: ConsoleProtocol
  deviceId: string
  nodeId: string
  localAddress: string
  localPort: number
  remotePort?: number
  domainId?: string
  bandwidthLimitMbps: number
  quotaBytes: number
}

export type ApplyRecord = {
  id: string
  time: string
  actionKey: ParseKeys
  result: "success" | "pending" | "failed"
  detailKey?: ParseKeys
  detail?: string
}

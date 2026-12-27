import type { ParseKeys } from "i18next"
import type {
  ConsoleDevice,
  ConsoleDomain,
  ConsoleNode,
  ConsoleProtocol,
  CreateConsoleTunnelInput,
} from "./types"

export type ConsoleTunnelDraft = {
  name: string
  protocol: ConsoleProtocol
  deviceId: string
  nodeId: string
  localAddress: string
  localPort: string
  remotePort: string
  assignPort: "auto" | "manual"
  domainId?: string
  bandwidthLimitMbps: number
  quotaBytes: number
  idempotencyKey?: string
}

export type TunnelValidationContext = {
  nodes: readonly ConsoleNode[]
  devices: readonly ConsoleDevice[]
  domains: readonly ConsoleDomain[]
  existingNames?: readonly string[]
  maxBandwidthMbps?: number
  maxQuotaBytes?: number
}

export const protocolLabels: Record<ConsoleProtocol, string> = {
  tcp: "TCP",
  udp: "UDP",
  http: "HTTP",
  https: "HTTPS",
}

export function isValidLocalAddress(value: string): boolean {
  const trimmed = value.trim()
  if (!trimmed || trimmed.length > 253) return false
  if (/[\s/]/.test(trimmed) || trimmed.includes("://")) return false
  const unbracketed = trimmed.replace(/^\[|\]$/g, "")
  if (unbracketed.includes(":")) {
    try {
      new URL(`http://[${unbracketed}]`)
      return true
    } catch {
      return false
    }
  }
  const parts = unbracketed.split(".")
  if (parts.every((part) => /^\d+$/.test(part))) {
    return parts.length === 4 && parts.every((part) => Number(part) <= 255)
  }
  return parts.every(
    (part, index) =>
      /^[a-zA-Z0-9]([a-zA-Z0-9-]*[a-zA-Z0-9])?$/.test(part) &&
      !(index === parts.length - 1 && /^\d+$/.test(part))
  )
}

export function isValidPort(value: string): boolean {
  if (!/^\d+$/.test(value.trim())) return false
  const port = Number(value)
  return port >= 1 && port <= 65535
}

export function validateTunnelDraft(
  draft: ConsoleTunnelDraft,
  ctx: TunnelValidationContext
): Record<string, ParseKeys> {
  const errors: Record<string, ParseKeys> = {}
  const name = draft.name.trim()
  if (!name) errors.name = "console.validation.nameRequired"
  else if (ctx.existingNames?.some((n) => n.trim() === name))
    errors.name = "console.validation.nameDuplicate"

  if (!ctx.devices.some((d) => d.id === draft.deviceId))
    errors.deviceId = "console.validation.deviceRequired"

  const node = ctx.nodes.find((n) => n.id === draft.nodeId)
  if (!node) errors.nodeId = "console.validation.nodeRequired"
  else if (node.shared === false || node.status !== "online")
    errors.nodeId = "console.validation.nodeUnavailable"
  else if (!node.protocols.includes(draft.protocol))
    errors.nodeId = "console.validation.protocolUnsupported"

  if (!isValidLocalAddress(draft.localAddress))
    errors.localAddress = "console.validation.addressInvalid"
  if (!isValidPort(draft.localPort))
    errors.localPort = "console.validation.portInvalid"

  if (draft.protocol === "tcp" || draft.protocol === "udp") {
    if (draft.assignPort === "manual") {
      if (!isValidPort(draft.remotePort))
        errors.remotePort = "console.validation.portInvalid"
      else if (node) {
        const match = node.portRange.match(/(\d+)\s*[–-]\s*(\d+)/)
        const port = Number(draft.remotePort)
        if (match && (port < Number(match[1]) || port > Number(match[2])))
          errors.remotePort = "console.validation.portInvalid"
      }
    }
  } else {
    if (!draft.domainId) errors.domainId = "console.validation.domainRequired"
    else {
      const domain = ctx.domains.find((d) => d.id === draft.domainId)
      if (!domain || domain.verifyStatus !== "verified" || domain.boundTunnelId)
        errors.domainId = "console.validation.domainUnverified"
    }
  }

  if (
    !Number.isInteger(draft.bandwidthLimitMbps) ||
    draft.bandwidthLimitMbps < 0 ||
    (ctx.maxBandwidthMbps !== undefined &&
      draft.bandwidthLimitMbps > ctx.maxBandwidthMbps)
  )
    errors.bandwidthLimitMbps = "console.validation.bandwidthInvalid"
  if (
    !Number.isInteger(draft.quotaBytes) ||
    draft.quotaBytes < 0 ||
    (draft.quotaBytes > 0 &&
      ctx.maxQuotaBytes !== undefined &&
      draft.quotaBytes > ctx.maxQuotaBytes)
  )
    errors.quotaBytes = "console.validation.quotaInvalid"
  return errors
}

export function buildCreateTunnelInput(
  draft: ConsoleTunnelDraft
): CreateConsoleTunnelInput {
  const base: CreateConsoleTunnelInput = {
    name: draft.name.trim(),
    protocol: draft.protocol,
    deviceId: draft.deviceId,
    nodeId: draft.nodeId,
    localAddress: draft.localAddress.trim(),
    localPort: Number(draft.localPort),
    bandwidthLimitMbps: draft.bandwidthLimitMbps,
    quotaBytes: draft.quotaBytes,
  }
  if (draft.protocol === "http" || draft.protocol === "https") {
    return { ...base, domainId: draft.domainId }
  }
  if (draft.assignPort === "manual" && draft.remotePort.trim()) {
    return { ...base, remotePort: Number(draft.remotePort) }
  }
  return base
}

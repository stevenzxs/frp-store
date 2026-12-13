import type { ParseKeys } from "i18next"
import type { ConsoleNode, ConsoleTunnel } from "./types"

export function normalizeHostname(
  input: string
): { ok: true; hostname: string } | { ok: false; reasonKey: ParseKeys } {
  const trimmed = input.trim().toLowerCase().replace(/\.$/, "")
  const invalid = { ok: false, reasonKey: "console.domains.invalidHostname" } as const
  if (
    !trimmed ||
    trimmed.length > 253 ||
    trimmed.includes("://") ||
    /[\s/:*]/.test(trimmed) ||
    trimmed.includes(":")
  ) {
    return invalid
  }
  let ascii: string
  try {
    ascii = new URL(`http://${trimmed}`).hostname.replace(/\.$/, "")
  } catch {
    return invalid
  }
  const labels = ascii.split(".")
  if (
    labels.length < 2 ||
    /^\d+\.\d+\.\d+\.\d+$/.test(ascii) ||
    /^\d+$/.test(labels[labels.length - 1]) ||
    labels.some(
      (label) =>
        label.length > 63 || !/^[a-z0-9]([a-z0-9-]*[a-z0-9])?$/.test(label)
    )
  ) {
    return invalid
  }
  return { ok: true, hostname: ascii }
}

export function buildTxtChallenge(
  hostname: string,
  token: string
): { host: string; value: string } {
  return { host: `_frp-verify.${hostname}`, value: `frp-verify=${token}` }
}

export function canDeleteDomain(domain: { boundTunnelId?: string }): boolean {
  return !domain.boundTunnelId
}

export function resolveDomainTarget(
  nodes: readonly ConsoleNode[],
  boundTunnel?: Pick<ConsoleTunnel, "nodeId" | "nodeName">
): ConsoleNode | undefined {
  const boundNode = boundTunnel
    ? (nodes.find((node) => node.id === boundTunnel.nodeId) ??
      nodes.find((node) => node.name === boundTunnel.nodeName))
    : undefined
  if (boundNode?.publicHost) return boundNode
  return nodes.find((node) => node.shared && node.publicHost)
}

export function resolveDomainCheckNodeId(
  nodes: readonly ConsoleNode[],
  boundTunnel?: Pick<ConsoleTunnel, "nodeId" | "nodeName">
): string | undefined {
  const target = resolveDomainTarget(nodes, boundTunnel)
  return boundTunnel && target && target.id === boundTunnel.nodeId && target.publicHost
    ? boundTunnel.nodeId
    : undefined
}

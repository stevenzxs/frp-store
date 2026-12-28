import type { ParseKeys } from "i18next"
import type {
  AdminBinarySource,
  AdminNodeGatewayInput,
  AdminNodeInstallState,
} from "../api/admin"
import { isConnectUrl } from "../frp-server-config"

export const adminNodeRegions = [
  "华东",
  "华南",
  "华北",
  "西南",
  "香港",
  "海外",
] as const

export const adminBinarySources: readonly AdminBinarySource[] = [
  "auto",
  "github",
  "master",
]

export const adminNodeInstallStepKeys = [
  "connect",
  "probe",
  "download",
  "install",
  "start",
  "wait_online",
] as const

export const defaultNodeGatewayConnectUrl = "tcp://127.0.0.1:7000"
export const defaultNodeGatewayBindAddr = "0.0.0.0"
export const defaultNodeGatewayBindPort = "7000"

export type NodeGatewayFormField =
  | "gatewayConnectUrl"
  | "gatewayBindAddr"
  | "gatewayBindPort"

export type NodeGatewayFormValues = {
  gatewayConnectUrl: string
  gatewayBindAddr: string
  gatewayBindPort: string
}

export type NodeGatewayValidationErrors = Partial<
  Record<NodeGatewayFormField, ParseKeys>
>

export const defaultNodeGatewayFormValues: NodeGatewayFormValues = {
  gatewayConnectUrl: defaultNodeGatewayConnectUrl,
  gatewayBindAddr: defaultNodeGatewayBindAddr,
  gatewayBindPort: defaultNodeGatewayBindPort,
}

export const adminNodeInstallStateLabelKey: Record<
  AdminNodeInstallState,
  ParseKeys
> = {
  pending: "admin.nodes.install.state.pending",
  running: "admin.nodes.install.state.running",
  success: "admin.nodes.install.state.success",
  failed: "admin.nodes.install.state.failed",
}

export function adminNodeInstallStepLabelKey(
  key: string
): ParseKeys | undefined {
  switch (key) {
    case "connect":
      return "admin.nodes.install.step.connect"
    case "probe":
      return "admin.nodes.install.step.probe"
    case "download":
      return "admin.nodes.install.step.download"
    case "install":
      return "admin.nodes.install.step.install"
    case "start":
      return "admin.nodes.install.step.start"
    case "wait_online":
      return "admin.nodes.install.step.wait_online"
    default:
      return undefined
  }
}

export function isTerminalInstallState(state: AdminNodeInstallState): boolean {
  return state === "success" || state === "failed"
}

const installRollbackStepKeys = new Set(["connect", "probe", "download"])

export type InstallGatewayRollbackInput = {
  state: AdminNodeInstallState
  steps: readonly { key: string; status: string }[]
  message: string
  nodeStillExists: boolean
}

// connect/probe/download 失败后后端会回滚删除新 Agent 与默认网关；此时终态弹窗不再展示已删除的网关信息。
export function isInstallGatewayRolledBack(
  input: InstallGatewayRollbackInput
): boolean {
  if (input.state !== "failed" || input.nodeStillExists) return false
  const text = input.message
  if (/回滚删除.*失败/.test(text)) return false
  if (text.includes("已回滚删除")) return true
  const failedStep = input.steps.find((step) => step.status === "failed")?.key
  return failedStep !== undefined && installRollbackStepKeys.has(failedStep)
}

export type NodeInstallFormField =
  | "name"
  | "region"
  | "remark"
  | "sshHost"
  | "sshPort"
  | "sshUser"
  | "sshPassword"
  | "apiUrl"
  | "releaseTag"
  | "binarySource"
  | NodeGatewayFormField

export type NodeInstallValidationErrors = Partial<
  Record<NodeInstallFormField, ParseKeys>
>

export type NodeInstallFormValues = NodeGatewayFormValues & {
  name: string
  region: string
  remark: string
  sshHost: string
  sshPort: string
  sshUser: string
  sshPassword: string
  apiUrl: string
  releaseTag: string
  binarySource: AdminBinarySource
}

export type NodeManualFormValues = NodeGatewayFormValues & {
  name: string
}

export type NodeManualValidationErrors = Partial<
  Record<"name" | NodeGatewayFormField, ParseKeys>
>

const hostnamePattern =
  /^[A-Za-z0-9](?:[A-Za-z0-9-]{0,61}[A-Za-z0-9])?(?:\.[A-Za-z0-9](?:[A-Za-z0-9-]{0,61}[A-Za-z0-9])?)*$/

function hasControlCharacters(value: string): boolean {
  for (let index = 0; index < value.length; index += 1) {
    const code = value.charCodeAt(index)
    if (code < 0x20 || code === 0x7f) return true
  }
  return false
}

function isIPv4Host(host: string): boolean {
  const parts = host.split(".")
  if (parts.length !== 4) return false
  return parts.every((part) => {
    if (!/^\d{1,3}$/.test(part)) return false
    const value = Number(part)
    return value >= 0 && value <= 255
  })
}

export function isValidSshHost(raw: string): boolean {
  let host = raw.trim()
  if (host.startsWith("[") && host.endsWith("]")) host = host.slice(1, -1)
  if (!host || host.length > 253) return false
  if (/\s/.test(host) || hasControlCharacters(host)) return false
  if (isIPv4Host(host)) return true
  if (host.includes(":") && /^[0-9A-Fa-f:.]+$/.test(host)) return true
  return hostnamePattern.test(host)
}

export function isValidSshPort(raw: string): boolean {
  const value = raw.trim()
  if (!/^\d+$/.test(value)) return false
  const port = Number(value)
  return Number.isInteger(port) && port >= 1 && port <= 65535
}

export function isValidGatewayBindAddr(raw: string): boolean {
  const value = raw.trim()
  if (!value || value.length > 64 || /\s/.test(value)) return false
  if (isIPv4Host(value)) {
    return value
      .split(".")
      .every((part) => part === "0" || !part.startsWith("0"))
  }
  if (!value.includes(":")) return false
  try {
    const url = new URL(`http://[${value}]/`)
    return url.hostname.startsWith("[") && url.hostname.endsWith("]")
  } catch {
    return false
  }
}

export function isValidApiUrl(raw: string): boolean {
  const value = raw.trim()
  if (!value) return true
  if (
    /\s/.test(value) ||
    hasControlCharacters(value) ||
    value.includes("'") ||
    value.includes('"')
  )
    return false
  try {
    const url = new URL(value)
    return (
      (url.protocol === "http:" || url.protocol === "https:") &&
      url.hostname.length > 0
    )
  } catch {
    return false
  }
}

export function isValidReleaseTag(raw: string): boolean {
  const tag = raw.trim()
  return (
    /^[A-Za-z0-9_][A-Za-z0-9._-]*$/.test(tag) && !tag.includes("..")
  )
}

export function isLoopbackHostname(hostname: string): boolean {
  const host = hostname.trim().toLowerCase().replace(/^\[|\]$/g, "")
  if (!host) return false
  if (host === "localhost" || host === "::1" || host === "0:0:0:0:0:0:0:1")
    return true
  return /^127(?:\.\d{1,3}){3}$/.test(host)
}

export function isLoopbackApiUrl(raw: string): boolean {
  const value = raw.trim()
  if (!value) return false
  try {
    return isLoopbackHostname(new URL(value).hostname)
  } catch {
    return false
  }
}

export function shouldWarnLoopbackMaster(
  apiUrl: string,
  currentHostname: string
): boolean {
  return apiUrl.trim()
    ? isLoopbackApiUrl(apiUrl)
    : isLoopbackHostname(currentHostname)
}

export function validateNodeGatewayForm(
  values: NodeGatewayFormValues
): NodeGatewayValidationErrors {
  const errors: NodeGatewayValidationErrors = {}
  const connectUrl = values.gatewayConnectUrl.trim()
  if (!connectUrl)
    errors.gatewayConnectUrl =
      "admin.nodes.gateway.validation.connectUrlRequired"
  else if (!isConnectUrl(connectUrl))
    errors.gatewayConnectUrl =
      "admin.nodes.gateway.validation.connectUrlInvalid"

  const bindAddr = values.gatewayBindAddr.trim()
  if (!bindAddr)
    errors.gatewayBindAddr = "admin.nodes.gateway.validation.bindAddrRequired"
  else if (!isValidGatewayBindAddr(bindAddr))
    errors.gatewayBindAddr = "admin.nodes.gateway.validation.bindAddrInvalid"

  const bindPort = values.gatewayBindPort.trim()
  if (!bindPort)
    errors.gatewayBindPort = "admin.nodes.gateway.validation.bindPortRequired"
  else if (!isValidSshPort(bindPort))
    errors.gatewayBindPort = "admin.nodes.gateway.validation.bindPortInvalid"

  return errors
}

export function validateNodeManualForm(
  values: NodeManualFormValues
): NodeManualValidationErrors {
  const errors: NodeManualValidationErrors = {}
  const name = values.name.trim()
  if (!name) errors.name = "admin.nodes.install.validation.nameRequired"
  else if ([...name].length > 255)
    errors.name = "admin.nodes.install.validation.nameTooLong"
  return { ...errors, ...validateNodeGatewayForm(values) }
}

export function nodeGatewayInputFromForm(
  values: NodeGatewayFormValues
): AdminNodeGatewayInput {
  return {
    connectUrl: values.gatewayConnectUrl.trim(),
    bindAddr: values.gatewayBindAddr.trim(),
    bindPort: Number(values.gatewayBindPort.trim()),
  }
}

export function validateNodeInstallForm(
  values: NodeInstallFormValues
): NodeInstallValidationErrors {
  const errors: NodeInstallValidationErrors = {}
  const name = values.name.trim()
  if (!name) errors.name = "admin.nodes.install.validation.nameRequired"
  else if ([...name].length > 255)
    errors.name = "admin.nodes.install.validation.nameTooLong"

  const host = values.sshHost.trim()
  if (!host) errors.sshHost = "admin.nodes.install.validation.sshHostRequired"
  else if (!isValidSshHost(host))
    errors.sshHost = "admin.nodes.install.validation.sshHostInvalid"

  const portText = values.sshPort.trim()
  if (!portText)
    errors.sshPort = "admin.nodes.install.validation.sshPortRequired"
  else if (!isValidSshPort(portText))
    errors.sshPort = "admin.nodes.install.validation.sshPortInvalid"

  const user = values.sshUser.trim()
  if (!user) errors.sshUser = "admin.nodes.install.validation.sshUserRequired"
  else if (
    user.length > 64 ||
    /\s/.test(user) ||
    hasControlCharacters(user)
  )
    errors.sshUser = "admin.nodes.install.validation.sshUserInvalid"

  const password = values.sshPassword
  if (!password)
    errors.sshPassword = "admin.nodes.install.validation.sshPasswordRequired"
  else if (new TextEncoder().encode(password).length > 1024)
    errors.sshPassword = "admin.nodes.install.validation.sshPasswordTooLong"
  else if (
    password.includes("\r") ||
    password.includes("\n") ||
    password.includes("\0")
  )
    errors.sshPassword = "admin.nodes.install.validation.sshPasswordInvalid"

  const apiUrl = values.apiUrl.trim()
  if (apiUrl && !isValidApiUrl(apiUrl))
    errors.apiUrl = "admin.nodes.install.validation.apiUrlInvalid"

  const releaseTag = values.releaseTag.trim()
  if (releaseTag && !isValidReleaseTag(releaseTag))
    errors.releaseTag = "admin.nodes.install.validation.releaseTagInvalid"

  return { ...errors, ...validateNodeGatewayForm(values) }
}

import type { TFunction } from "i18next"
import { formatTimestamp, type Locale } from "../i18n"
import type {
  GetTunnelPlansResponse,
  TunnelPlanBandwidthOption,
  TunnelPlanQuotaOption,
  TunnelTrafficPackageOption,
} from "./pb/api_user"

// 后端配额与流量包统一使用 1024 进制：1GB = 1024^3 字节。
export const BYTES_PER_GB = 1024 ** 3
export const DEFAULT_QUOTA_CYCLE_DAYS = 30
const QUOTA_UNITS = ["B", "KB", "MB", "GB", "TB"] as const

export function toBytesNumber(value: bigint | number): number {
  const amount = typeof value === "bigint" ? Number(value) : value
  return Number.isFinite(amount) && amount > 0 ? amount : 0
}

function trimZeros(value: string): string {
  if (!value.includes(".")) return value
  return value.replace(/\.?0+$/, "")
}

// formatQuotaBytes 按 1024 进制展示字节数，1GB = 1024^3。
export function formatQuotaBytes(value: bigint | number): string {
  let amount = toBytesNumber(value)
  if (amount <= 0) return "0 B"
  let unit = 0
  while (amount >= 1024 && unit < QUOTA_UNITS.length - 1) {
    amount /= 1024
    unit += 1
  }
  const digits = amount >= 100 ? 0 : amount >= 10 ? 1 : 2
  return `${trimZeros(amount.toFixed(digits))} ${QUOTA_UNITS[unit]}`
}

// quotaUsagePercent 计算已用占“已用 + 剩余”（基础额度 + 流量包总额度）的百分比。
export function quotaUsagePercent({
  quotaBytes,
  usedBytes,
  remainingBytes,
}: {
  quotaBytes: bigint | number
  usedBytes: bigint | number
  remainingBytes: bigint | number
}): number | null {
  if (toBytesNumber(quotaBytes) <= 0) return null
  const used = toBytesNumber(usedBytes)
  const remaining = toBytesNumber(remainingBytes)
  const total = used + remaining
  if (total <= 0) return 0
  return Math.min(100, Math.max(0, (used / total) * 100))
}

export function formatBandwidthLimit(
  mbps: bigint | number,
  t: TFunction
): string {
  const amount = typeof mbps === "bigint" ? Number(mbps) : mbps
  return amount > 0
    ? t("quota.bandwidthValue", { mbps: amount })
    : t("quota.unlimitedBandwidth")
}

export function formatQuotaLimit(
  bytes: bigint | number,
  unlimited: boolean,
  cycleDays: number,
  t: TFunction
): string {
  if (unlimited || toBytesNumber(bytes) <= 0)
    return t("quota.unlimitedTraffic")
  return t("quota.quotaPerCycle", {
    value: formatQuotaBytes(bytes),
    days: cycleDays,
  })
}

export function formatQuotaOptionLabel(
  option: TunnelPlanQuotaOption,
  cycleDays: number,
  t: TFunction
): string {
  if (option.gb <= 0 || toBytesNumber(option.bytes) <= 0)
    return t("quota.unlimitedTraffic")
  return t("quota.quotaPerCycle", {
    value: formatQuotaBytes(option.bytes),
    days: cycleDays,
  })
}

export function formatBandwidthOptionLabel(
  option: TunnelPlanBandwidthOption,
  t: TFunction
): string {
  return option.mbps > 0
    ? t("quota.bandwidthValue", { mbps: option.mbps })
    : t("quota.unlimitedBandwidth")
}

export function formatPackageOptionLabel(
  option: TunnelTrafficPackageOption,
  t: TFunction
): string {
  return t("quota.packageOptionLabel", {
    value: formatQuotaBytes(option.bytes),
  })
}

export function quotaCycleDays(
  response: GetTunnelPlansResponse | undefined
): number {
  return response?.quotaCycleDays && response.quotaCycleDays > 0
    ? response.quotaCycleDays
    : DEFAULT_QUOTA_CYCLE_DAYS
}

export function tunnelBandwidthOptions(
  response: GetTunnelPlansResponse | undefined,
  t: TFunction
) {
  const options = response?.bandwidthOptions ?? []
  if (options.length === 0)
    return [{ value: "0", label: t("quota.unlimitedBandwidth") }]
  return options.map((option) => ({
    value: String(option.mbps),
    label: formatBandwidthOptionLabel(option, t),
  }))
}

export function tunnelQuotaOptions(
  response: GetTunnelPlansResponse | undefined,
  t: TFunction
) {
  const options = response?.quotaOptions ?? []
  if (options.length === 0)
    return [{ value: "0", label: t("quota.unlimitedTraffic") }]
  const cycleDays = quotaCycleDays(response)
  return options.map((option) => ({
    value: option.bytes.toString(),
    label: formatQuotaOptionLabel(option, cycleDays, t),
  }))
}

export function tunnelPackageOptions(
  response: GetTunnelPlansResponse | undefined,
  t: TFunction
) {
  return (response?.packageOptions ?? []).map((option) => ({
    id: option.id,
    bytes: option.bytes,
    label: formatPackageOptionLabel(option, t),
  }))
}

export function formatQuotaTime(
  value: bigint | number | undefined,
  locale: Locale
): string {
  const ms =
    typeof value === "bigint"
      ? value
      : BigInt(Math.trunc(Number.isFinite(value) ? (value ?? 0) : 0))
  if (ms <= 0n) return "—"
  return formatTimestamp(ms, locale) ?? "—"
}

export function quotaStatusText(
  {
    quotaBlocked,
    stopped,
  }: {
    quotaBlocked: boolean
    stopped: boolean
  },
  t: TFunction
): string {
  if (quotaBlocked && stopped) return t("quota.blockedAndStoppedStatus")
  if (quotaBlocked) return t("quota.blockedStatus")
  if (stopped) return t("quota.manualStopped")
  return t("quota.normalStatus")
}

// isTunnelManuallyStopped 区分手动停用与流量用尽自动停用（后者的运行状态同样是 stopped）。
export function isTunnelManuallyStopped(tunnel: {
  status: string
  stopped: boolean
  quotaBlocked: boolean
}): boolean {
  return tunnel.stopped || (tunnel.status === "stopped" && !tunnel.quotaBlocked)
}

import type { TFunction } from "i18next"
import { downloadBlob } from "../utils"

const UNITS = ["B", "KB", "MB", "GB", "TB", "PB"] as const

export function formatBytes(value: bigint | number): string {
  let amount = typeof value === "bigint" ? Number(value) : value
  if (!Number.isFinite(amount) || amount <= 0) return "0 GB"
  let unit = 0
  while (amount >= 1000 && unit < UNITS.length - 1) {
    amount /= 1000
    unit += 1
  }
  const digits = unit >= 3 ? (amount >= 100 ? 0 : amount >= 10 ? 1 : 2) : 0
  return `${amount.toFixed(digits)} ${UNITS[unit]}`
}

export function bytesToGb(value: bigint | number): number {
  const amount = typeof value === "bigint" ? Number(value) : value
  if (!Number.isFinite(amount)) return 0
  return Math.round((amount / 1_000_000_000) * 1000) / 1000
}

function toMillis(value: bigint | number): number {
  return typeof value === "bigint" ? Number(value) : value
}

export function formatRelativeTime(
  value: bigint | number,
  t: TFunction,
  now = Date.now()
): string {
  const ms = toMillis(value)
  if (!ms || !Number.isFinite(ms)) return "—"
  const diff = now - ms
  if (diff < 60_000) return t("admin.time.justNow")
  const minutes = Math.floor(diff / 60_000)
  if (minutes < 60) return t("admin.time.minutesAgo", { count: minutes })
  const hours = Math.floor(minutes / 60)
  if (hours < 24) return t("admin.time.hoursAgo", { count: hours })
  const days = Math.floor(hours / 24)
  if (days === 1) return t("admin.time.yesterday")
  if (days < 30) return t("admin.time.daysAgo", { count: days })
  return formatDate(value)
}

function pad(value: number): string {
  return String(value).padStart(2, "0")
}

export function formatDate(value: bigint | number): string {
  const ms = toMillis(value)
  if (!ms || !Number.isFinite(ms)) return "—"
  const date = new Date(ms)
  return `${date.getFullYear()}-${pad(date.getMonth() + 1)}-${pad(date.getDate())}`
}

export function formatMonthDay(value: bigint | number): string {
  const ms = toMillis(value)
  if (!ms || !Number.isFinite(ms)) return "—"
  const date = new Date(ms)
  return `${pad(date.getMonth() + 1)}-${pad(date.getDate())}`
}

function csvCell(value: string | number | bigint): string {
  const text = String(value)
  if (/[",\n\r]/.test(text)) return `"${text.replaceAll('"', '""')}"`
  return text
}

export function exportCsv(
  filename: string,
  headers: readonly string[],
  rows: readonly (readonly (string | number | bigint)[])[]
): void {
  const content = [
    headers.map(csvCell).join(","),
    ...rows.map((row) => row.map(csvCell).join(",")),
  ].join("\r\n")
  downloadBlob(
    new Blob(["\uFEFF" + content], { type: "text/csv;charset=utf-8" }),
    filename
  )
}

const UPPER = "ABCDEFGHJKLMNPQRSTUVWXYZ"
const LOWER = "abcdefghijkmnopqrstuvwxyz"
const DIGITS = "23456789"
const SYMBOLS = "!@#$%^&*+-=?"
const ALL = UPPER + LOWER + DIGITS + SYMBOLS

function randomIndex(max: number): number {
  const buffer = new Uint32Array(1)
  globalThis.crypto.getRandomValues(buffer)
  return buffer[0] % max
}

export function generateStrongPassword(length = 14): string {
  const chars = [
    UPPER[randomIndex(UPPER.length)],
    LOWER[randomIndex(LOWER.length)],
    DIGITS[randomIndex(DIGITS.length)],
    SYMBOLS[randomIndex(SYMBOLS.length)],
  ]
  while (chars.length < length) {
    chars.push(ALL[randomIndex(ALL.length)])
  }
  for (let i = chars.length - 1; i > 0; i -= 1) {
    const j = randomIndex(i + 1)
    ;[chars[i], chars[j]] = [chars[j], chars[i]]
  }
  return chars.join("")
}

export function isStrongPassword(value: string): boolean {
  return (
    value.length >= 8 &&
    /[a-z]/.test(value) &&
    /[A-Z]/.test(value) &&
    /\d/.test(value) &&
    /[^A-Za-z0-9]/.test(value)
  )
}

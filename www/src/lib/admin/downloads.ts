import type { ParseKeys } from "i18next"
import type {
  AdminDownloadAvailability,
  AdminDownloadComponent,
  AdminDownloadOs,
  AdminDownloadRow,
  AdminReleaseStatus,
} from "../api/admin"
import type { StatusTone } from "../resource-status"

export type DownloadStatusMeta = {
  tone: StatusTone
  labelKey: ParseKeys
  confirmed: boolean
}

export const releaseStatusMeta: Record<
  AdminReleaseStatus,
  DownloadStatusMeta
> = {
  published: {
    tone: "success",
    labelKey: "admin.downloads.releaseStatus.published",
    confirmed: true,
  },
  unpublished: {
    tone: "neutral",
    labelKey: "admin.downloads.releaseStatus.unpublished",
    confirmed: true,
  },
  unknown: {
    tone: "warning",
    labelKey: "admin.downloads.releaseStatus.unknown",
    confirmed: false,
  },
}

export const downloadAvailabilityMeta: Record<
  AdminDownloadAvailability,
  DownloadStatusMeta
> = {
  available: {
    tone: "success",
    labelKey: "admin.downloads.availability.available",
    confirmed: true,
  },
  unpublished: {
    tone: "neutral",
    labelKey: "admin.downloads.availability.unpublished",
    confirmed: true,
  },
  unknown: {
    tone: "warning",
    labelKey: "admin.downloads.availability.unknown",
    confirmed: false,
  },
}

const platformNames: Record<AdminDownloadOs, string> = {
  linux: "Linux",
  windows: "Windows",
  darwin: "macOS",
}

export function platformDisplayName(os: AdminDownloadOs): string {
  return platformNames[os] ?? os
}

export function groupDownloadRows(
  rows: readonly AdminDownloadRow[]
): Record<AdminDownloadComponent, AdminDownloadRow[]> {
  const grouped: Record<AdminDownloadComponent, AdminDownloadRow[]> = {
    master: [],
    agent: [],
    client: [],
  }
  for (const row of rows) {
    if (row.component in grouped) grouped[row.component].push(row)
  }
  return grouped
}

// 整个 Release 未发布时，所有行都按未发布处理；unknown 仍保留下载入口。
export function effectiveDownloadAvailability(
  row: AdminDownloadRow,
  releaseStatus: AdminReleaseStatus
): AdminDownloadAvailability {
  if (releaseStatus === "unpublished") return "unpublished"
  return row.availability
}

export function isDownloadAvailable(
  row: AdminDownloadRow,
  releaseStatus: AdminReleaseStatus
): boolean {
  if (!row.downloadUrl.trim()) return false
  return effectiveDownloadAvailability(row, releaseStatus) !== "unpublished"
}

export function downloadSectionNote(
  rows: readonly AdminDownloadRow[]
): string {
  const notes: string[] = []
  for (const row of rows) {
    const note = row.note.trim()
    if (note && !notes.includes(note)) notes.push(note)
  }
  return notes.join(" · ")
}

export function downloadRepoUrl(repo: string): string {
  const trimmed = repo.trim().replace(/^\/+|\/+$/g, "")
  return trimmed ? `https://github.com/${trimmed}` : ""
}

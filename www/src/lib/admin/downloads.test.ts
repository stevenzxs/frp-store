import assert from "node:assert/strict"
import { test } from "node:test"
import type { AdminDownloadRow } from "../api/admin"
import {
  downloadRepoUrl,
  downloadSectionNote,
  effectiveDownloadAvailability,
  groupDownloadRows,
  isDownloadAvailable,
  platformDisplayName,
} from "./downloads"

function row(
  overrides: Partial<AdminDownloadRow> = {}
): AdminDownloadRow {
  return {
    component: "master",
    os: "linux",
    arch: "amd64",
    fileName: "frp-panel-linux-amd64",
    version: "alpha",
    downloadUrl:
      "https://github.com/stevenzxs/frp-store/releases/download/alpha/frp-panel-linux-amd64",
    dockerImage: "ghcr.io/stevenzxs/frp-store:alpha",
    dockerCommand: "docker run ...",
    availability: "available",
    note: "master 与 agent 共用 frp-panel 全量二进制",
    ...overrides,
  }
}

test("download rows group by component and describe platforms", () => {
  const grouped = groupDownloadRows([
    row({ component: "master", os: "linux" }),
    row({ component: "agent", os: "windows", arch: "arm64" }),
    row({ component: "client", os: "darwin" }),
    row({ component: "master", os: "darwin", arch: "arm64" }),
  ])
  assert.equal(grouped.master.length, 2)
  assert.equal(grouped.agent.length, 1)
  assert.equal(grouped.client.length, 1)
  assert.equal(platformDisplayName("linux"), "Linux")
  assert.equal(platformDisplayName("windows"), "Windows")
  assert.equal(platformDisplayName("darwin"), "macOS")
})

test("download availability follows row state and overall unpublished release", () => {
  const available = row()
  const unknown = row({ availability: "unknown" })
  const unpublished = row({ availability: "unpublished" })
  assert.equal(effectiveDownloadAvailability(available, "published"), "available")
  assert.equal(isDownloadAvailable(available, "published"), true)
  assert.equal(isDownloadAvailable(unknown, "unknown"), true)
  assert.equal(isDownloadAvailable(unpublished, "published"), false)
  assert.equal(effectiveDownloadAvailability(available, "unpublished"), "unpublished")
  assert.equal(isDownloadAvailable(available, "unpublished"), false)
  assert.equal(isDownloadAvailable(row({ downloadUrl: "" }), "published"), false)
})

test("download section note deduplicates notes and repo url normalizes slashes", () => {
  assert.equal(
    downloadSectionNote([
      row({ note: "共用全量二进制" }),
      row({ note: "共用全量二进制" }),
      row({ note: "  " }),
    ]),
    "共用全量二进制"
  )
  assert.equal(
    downloadRepoUrl("stevenzxs/frp-store"),
    "https://github.com/stevenzxs/frp-store"
  )
  assert.equal(downloadRepoUrl("/stevenzxs/frp-store/"), "https://github.com/stevenzxs/frp-store")
  assert.equal(downloadRepoUrl("  "), "")
})

import { useState } from "react"
import type { FormEvent } from "react"
import { useTranslation } from "react-i18next"
import type { ParseKeys } from "i18next"
import {
  ArrowUpRightIcon,
  CopyIcon,
  DownloadIcon,
  InfoIcon,
  RefreshCwIcon,
} from "lucide-react"
import { Button } from "@/components/ui/button"
import { Input } from "@/components/ui/input"
import { Skeleton } from "@/components/ui/skeleton"
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from "@/components/ui/table"
import { InformationField, InformationFields } from "@/components/base/basic-information"
import { OverviewSection } from "@/components/base/detail-overview"
import { ListEmpty } from "@/components/base/list-empty"
import { RequestError } from "@/components/base/request-error"
import { AdminPage } from "./admin-ui"
import {
  AdminDownloadAvailabilityBadge,
  AdminReleaseStatusBadge,
} from "./admin-status"
import {
  downloadRepoUrl,
  downloadSectionNote,
  effectiveDownloadAvailability,
  groupDownloadRows,
  isDownloadAvailable,
  platformDisplayName,
} from "@/lib/admin/downloads"
import type {
  AdminDownloadComponent,
  AdminDownloadRow,
  AdminDownloads,
  AdminReleaseStatus,
} from "@/lib/api/admin"
import { useAdminDownloads } from "@/lib/query/admin"
import { copyText } from "@/lib/clipboard"
import { notifyFailure, notifySuccess } from "@/lib/notify"

const downloadSectionMeta: Record<
  AdminDownloadComponent,
  { titleKey: ParseKeys; descriptionKey: ParseKeys }
> = {
  master: {
    titleKey: "admin.downloads.sections.master",
    descriptionKey: "admin.downloads.sectionDescription.master",
  },
  agent: {
    titleKey: "admin.downloads.sections.agent",
    descriptionKey: "admin.downloads.sectionDescription.agent",
  },
  client: {
    titleKey: "admin.downloads.sections.client",
    descriptionKey: "admin.downloads.sectionDescription.client",
  },
}

function CopyValueButton({ value, label }: { value: string; label: string }) {
  const { t } = useTranslation()
  const copyLabel = t("common.actions.copyLabel", { label })
  async function copy() {
    try {
      await copyText(value)
      notifySuccess(t("common.copy.success"))
    } catch (error) {
      notifyFailure(error, t)
    }
  }
  return (
    <Button
      type="button"
      variant="ghost"
      size="icon-sm"
      aria-label={copyLabel}
      title={copyLabel}
      onClick={() => void copy()}
    >
      <CopyIcon className="size-3.5" />
    </Button>
  )
}

function DockerInfo({
  image,
  command,
}: {
  image: string
  command: string
}) {
  const { t } = useTranslation()
  if (!image && !command) return null
  return (
    <div className="flex min-w-0 flex-col gap-2">
      {image && (
        <div className="flex min-w-0 flex-col gap-1 rounded-md border border-border bg-secondary px-3 py-2">
          <div className="flex items-center justify-between gap-2">
            <span className="text-ui color-muted">
              {t("admin.downloads.dockerImage")}
            </span>
            <CopyValueButton
              value={image}
              label={t("admin.downloads.dockerImage")}
            />
          </div>
          <code className="text-table font-mono wrap-anywhere">{image}</code>
        </div>
      )}
      {command && (
        <div className="flex min-w-0 flex-col gap-1 rounded-md border border-border bg-secondary px-3 py-2">
          <div className="flex items-center justify-between gap-2">
            <span className="text-ui color-muted">
              {t("admin.downloads.dockerCommand")}
            </span>
            <CopyValueButton
              value={command}
              label={t("admin.downloads.dockerCommand")}
            />
          </div>
          <code className="text-table font-mono wrap-anywhere">{command}</code>
        </div>
      )}
    </div>
  )
}

function DownloadTable({
  rows,
  releaseStatus,
  label,
}: {
  rows: readonly AdminDownloadRow[]
  releaseStatus: AdminReleaseStatus
  label: string
}) {
  const { t } = useTranslation()
  return (
    <div className="overflow-hidden rounded-md border border-border">
      <Table aria-label={label}>
        <TableHeader>
          <TableRow>
            <TableHead className="text-ui color-muted">
              {t("admin.downloads.columns.platform")}
            </TableHead>
            <TableHead className="text-ui color-muted">
              {t("admin.downloads.columns.arch")}
            </TableHead>
            <TableHead className="text-ui color-muted">
              {t("admin.downloads.columns.fileName")}
            </TableHead>
            <TableHead className="text-ui color-muted">
              {t("admin.downloads.columns.version")}
            </TableHead>
            <TableHead className="text-ui color-muted">
              {t("admin.downloads.columns.status")}
            </TableHead>
            <TableHead className="text-right text-ui color-muted">
              {t("admin.common.actions")}
            </TableHead>
          </TableRow>
        </TableHeader>
        <TableBody>
          {rows.map((row) => {
            const availability = effectiveDownloadAvailability(
              row,
              releaseStatus
            )
            const enabled = isDownloadAvailable(row, releaseStatus)
            const hint =
              availability === "unpublished" || !row.downloadUrl.trim()
                ? t("admin.downloads.unpublishedHint")
                : t("admin.downloads.unknownHint")
            return (
              <TableRow key={`${row.component}-${row.os}-${row.arch}`}>
                <TableCell className="text-table">
                  {platformDisplayName(row.os)}
                </TableCell>
                <TableCell className="font-mono text-table">
                  {row.arch}
                </TableCell>
                <TableCell className="font-mono text-table">
                  {row.fileName}
                </TableCell>
                <TableCell className="font-mono text-table">
                  {row.version || "—"}
                </TableCell>
                <TableCell>
                  <AdminDownloadAvailabilityBadge availability={availability} />
                </TableCell>
                <TableCell className="text-right">
                  {enabled ? (
                    <Button
                      variant="outline"
                      size="sm"
                      nativeButton={false}
                      render={
                        <a
                          href={row.downloadUrl}
                          target="_blank"
                          rel="noreferrer"
                          aria-label={t("admin.downloads.downloadAria", {
                            fileName: row.fileName,
                          })}
                          title={
                            availability === "unknown" ? hint : undefined
                          }
                        />
                      }
                    >
                      <DownloadIcon data-icon="inline-start" />
                      {t("admin.downloads.download")}
                    </Button>
                  ) : (
                    <Button
                      variant="outline"
                      size="sm"
                      disabled
                      title={hint}
                    >
                      <DownloadIcon data-icon="inline-start" />
                      {t("admin.downloads.download")}
                    </Button>
                  )}
                </TableCell>
              </TableRow>
            )
          })}
        </TableBody>
      </Table>
    </div>
  )
}

function DownloadSection({
  component,
  rows,
  releaseStatus,
  dockerImage,
  dockerCommand,
}: {
  component: AdminDownloadComponent
  rows: readonly AdminDownloadRow[]
  releaseStatus: AdminReleaseStatus
  dockerImage: string
  dockerCommand: string
}) {
  const { t } = useTranslation()
  const meta = downloadSectionMeta[component]
  const note = downloadSectionNote(rows)
  return (
    <OverviewSection title={t(meta.titleKey)}>
      <div className="flex flex-col gap-1">
        <p className="text-ui color-muted">{t(meta.descriptionKey)}</p>
        {note && <p className="text-ui color-muted">{note}</p>}
      </div>
      {component !== "client" && (
        <DockerInfo image={dockerImage} command={dockerCommand} />
      )}
      {rows.length > 0 ? (
        <DownloadTable
          rows={rows}
          releaseStatus={releaseStatus}
          label={t(meta.titleKey)}
        />
      ) : (
        <p className="text-ui color-muted">{t("admin.downloads.empty")}</p>
      )}
    </OverviewSection>
  )
}

function VersionInfoCard({ data }: { data: AdminDownloads }) {
  const { t } = useTranslation()
  const repoUrl = downloadRepoUrl(data.repo)
  return (
    <OverviewSection title={t("admin.downloads.versionTitle")}>
      <InformationFields>
        <InformationField label={t("admin.downloads.fields.gitVersion")}>
          <span className="font-mono">{data.gitVersion || "—"}</span>
        </InformationField>
        <InformationField label={t("admin.downloads.fields.gitCommit")}>
          <span className="font-mono wrap-anywhere">
            {data.gitCommit || "—"}
          </span>
        </InformationField>
        <InformationField label={t("admin.downloads.fields.buildDate")}>
          {data.buildDate || "—"}
        </InformationField>
        <InformationField label={t("admin.downloads.fields.releaseStatus")}>
          <AdminReleaseStatusBadge status={data.releaseStatus} />
        </InformationField>
        <InformationField label={t("admin.downloads.fields.releaseTag")}>
          <span className="font-mono">{data.releaseTag || "—"}</span>
        </InformationField>
        <InformationField
          label={t("admin.downloads.fields.defaultReleaseTag")}
        >
          <span className="font-mono">{data.defaultReleaseTag || "—"}</span>
        </InformationField>
        <InformationField label={t("admin.downloads.fields.repo")}>
          {repoUrl ? (
            <a
              href={repoUrl}
              target="_blank"
              rel="noreferrer"
              className="text-link inline-flex items-center gap-1"
            >
              <span className="wrap-anywhere">{data.repo}</span>
              <ArrowUpRightIcon aria-hidden="true" className="size-3.5" />
            </a>
          ) : (
            "—"
          )}
        </InformationField>
        {data.githubProxyUrl && (
          <InformationField
            label={t("admin.downloads.fields.githubProxyUrl")}
          >
            <span className="wrap-anywhere">{data.githubProxyUrl}</span>
          </InformationField>
        )}
      </InformationFields>
    </OverviewSection>
  )
}

export function AdminDownloadsPage() {
  const { t } = useTranslation()
  const [appliedTag, setAppliedTag] = useState("")
  const [tagDraft, setTagDraft] = useState<string | null>(null)
  const query = useAdminDownloads(appliedTag)
  const data = query.data
  const displayedTag = tagDraft ?? data?.releaseTag ?? ""
  const grouped = data ? groupDownloadRows(data.rows) : null

  function submitTag(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    const next = displayedTag.trim()
    setAppliedTag(next)
    setTagDraft(next === "" ? null : next)
    if (next === appliedTag) void query.refetch()
  }

  const tagForm = (
    <form className="flex flex-wrap items-center gap-2" onSubmit={submitTag}>
      <label className="flex min-w-0 items-center gap-2 text-ui">
        <span className="text-ui color-muted">
          {t("admin.downloads.releaseTagLabel")}
        </span>
        <Input
          value={displayedTag}
          onChange={(event) => setTagDraft(event.target.value)}
          placeholder={t("admin.downloads.releaseTagPlaceholder")}
          aria-label={t("admin.downloads.releaseTagLabel")}
          className="w-40"
          disabled={query.isFetching && !data}
        />
      </label>
      <Button
        type="submit"
        variant="outline"
        disabled={query.isFetching && !data}
      >
        {t("admin.downloads.query")}
      </Button>
      <Button
        type="button"
        variant="outline"
        disabled={query.isFetching && !data}
        onClick={() => void query.refetch()}
      >
        <RefreshCwIcon data-icon="inline-start" />
        {t("admin.downloads.refresh")}
      </Button>
    </form>
  )

  return (
    <AdminPage
      visibleHeader
      title={t("admin.downloads.title")}
      description={t("admin.downloads.description")}
      actions={tagForm}
    >
      <div className="flex items-start gap-2 rounded-md border border-border bg-card px-4 py-3">
        <InfoIcon
          aria-hidden="true"
          className="mt-0.5 size-4 shrink-0 color-muted"
        />
        <p className="text-ui color-muted">{t("admin.downloads.hint")}</p>
      </div>
      {query.isError && !data ? (
        <RequestError error={query.error} onRetry={() => void query.refetch()} />
      ) : !data || !grouped ? (
        <div className="flex flex-col gap-4">
          <Skeleton className="h-44 w-full" />
          <Skeleton className="h-72 w-full" />
          <Skeleton className="h-72 w-full" />
          <Skeleton className="h-72 w-full" />
        </div>
      ) : (
        <>
          {query.isError && (
            <RequestError
              error={query.error}
              onRetry={() => void query.refetch()}
            />
          )}
          <VersionInfoCard data={data} />
          {data.rows.length === 0 ? (
            <ListEmpty
              filtered={false}
              title={t("admin.downloads.empty")}
              description={t("admin.downloads.emptyDescription")}
              noMatchTitle={t("admin.downloads.empty")}
              onClearFilters={() => undefined}
            />
          ) : (
            <div className="flex min-w-0 flex-col gap-4">
              {(["master", "agent", "client"] as const).map((component) => {
                const rows = grouped[component]
                if (rows.length === 0) return null
                const dockerImage =
                  component === "client"
                    ? ""
                    : rows.find((row) => row.dockerImage)?.dockerImage ||
                      data.dockerImage
                const dockerCommand =
                  component === "client"
                    ? ""
                    : (rows.find((row) => row.dockerCommand)?.dockerCommand ??
                      "")
                return (
                  <DownloadSection
                    key={component}
                    component={component}
                    rows={rows}
                    releaseStatus={data.releaseStatus}
                    dockerImage={dockerImage}
                    dockerCommand={dockerCommand}
                  />
                )
              })}
            </div>
          )}
        </>
      )}
    </AdminPage>
  )
}

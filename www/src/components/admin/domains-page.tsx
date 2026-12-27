import { useMemo, useState } from "react"
import type { FormEvent } from "react"
import { useTranslation } from "react-i18next"
import { useStore } from "@nanostores/react"
import {
  CopyIcon,
  DownloadIcon,
  EyeIcon,
  PlusIcon,
  RefreshCwIcon,
  Trash2Icon,
} from "lucide-react"
import { Button } from "@/components/ui/button"
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog"
import { Field, FieldGroup, FieldLabel } from "@/components/ui/field"
import { Input } from "@/components/ui/input"
import {
  Select,
  SelectContent,
  SelectGroup,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@/components/ui/select"
import { Spinner } from "@/components/ui/spinner"
import { DataTable, type DataTableColumn } from "@/components/base/data-table"
import { ListEmpty } from "@/components/base/list-empty"
import { RequestError } from "@/components/base/request-error"
import {
  AdminConfirmDialog,
  AdminFilterSelect,
  AdminPage,
  AdminPagination,
  AdminRowAction,
  AdminToolbar,
} from "./admin-ui"
import { AdminDnsStatusBadge, AdminVerifyStatusBadge } from "./admin-status"
import { useAdminListQuery } from "@/hooks/use-admin-list-query"
import { $session } from "@/lib/api/session"
import { resolveSessionPermissions } from "@/lib/authz"
import {
  useAdminDomainMutations,
  useAdminDomains,
  useAdminOptions,
} from "@/lib/query/admin"
import { listAdminDomains } from "@/lib/api/admin"
import type { AdminDomainItem } from "@/lib/api/admin"
import { copyText } from "@/lib/clipboard"
import {
  exportCsv,
  formatDate,
  formatMonthDay,
  formatRelativeTime,
} from "@/lib/admin/format"
import { notifyFailure, notifySuccess } from "@/lib/notify"

function DomainCreateDialog({
  open,
  onOpenChange,
}: {
  open: boolean
  onOpenChange: (open: boolean) => void
}) {
  const { t } = useTranslation()
  const mutations = useAdminDomainMutations()
  const options = useAdminOptions()
  const [userId, setUserId] = useState("")
  const pending = mutations.create.isPending
  const users = options.data?.users ?? []
  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    const form = new FormData(event.currentTarget)
    try {
      await mutations.create.mutateAsync({
        hostname: String(form.get("hostname") ?? "").trim(),
        userId: userId || (users[0] ? String(users[0].id) : ""),
      })
      notifySuccess(t("admin.domains.created"))
      onOpenChange(false)
    } catch {
      // 错误在弹窗内展示。
    }
  }
  return (
    <Dialog open={open} onOpenChange={(next) => !pending && onOpenChange(next)}>
      <DialogContent className="sm:max-w-md">
        <DialogHeader>
          <DialogTitle className="text-section">
            {t("admin.domains.createTitle")}
          </DialogTitle>
          <DialogDescription className="text-ui">
            {t("admin.domains.createDescription")}
          </DialogDescription>
        </DialogHeader>
        <form onSubmit={submit} className="flex flex-col gap-4" aria-busy={pending}>
          <FieldGroup className="gap-4">
            <Field data-disabled={pending}>
              <FieldLabel className="text-ui" htmlFor="domain-hostname">
                {t("admin.domains.fields.hostname")}
              </FieldLabel>
              <Input
                id="domain-hostname"
                name="hostname"
                placeholder="nas.example.com"
                required
                disabled={pending}
              />
            </Field>
            <Field data-disabled={pending}>
              <FieldLabel className="text-ui">
                {t("admin.domains.fields.owner")}
              </FieldLabel>
              <Select
                value={userId || (users[0] ? String(users[0].id) : "")}
                readOnly={pending}
                onValueChange={(value) => {
                  if (value !== null) setUserId(String(value))
                }}
              >
                <SelectTrigger className="w-full" aria-label={t("admin.domains.fields.owner")}>
                  <SelectValue>
                    {users.find((user) => String(user.id) === userId)?.username ||
                      users[0]?.username ||
                      t("admin.domains.fields.unassigned")}
                  </SelectValue>
                </SelectTrigger>
                <SelectContent>
                  <SelectGroup>
                    {users.map((user) => (
                      <SelectItem key={String(user.id)} value={String(user.id)}>
                        {user.username}
                      </SelectItem>
                    ))}
                  </SelectGroup>
                </SelectContent>
              </Select>
            </Field>
          </FieldGroup>
          {mutations.create.error != null && (
            <RequestError error={mutations.create.error} />
          )}
          <DialogFooter>
            <Button
              type="button"
              variant="outline"
              disabled={pending}
              onClick={() => onOpenChange(false)}
            >
              {t("common.actions.cancel")}
            </Button>
            <Button type="submit" disabled={pending}>
              {pending && <Spinner data-icon="inline-start" />}
              {t("admin.common.create")}
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  )
}

function DomainViewDialog({
  domain,
  onOpenChange,
}: {
  domain?: AdminDomainItem
  onOpenChange: (open: boolean) => void
}) {
  const { t } = useTranslation()
  if (!domain) return null
  const rows = [
    [t("admin.domains.columns.hostname"), domain.hostname],
    [t("admin.domains.columns.owner"), domain.userName || "—"],
    [
      t("admin.domains.columns.verifyStatus"),
      <AdminVerifyStatusBadge key="verify" status={domain.verifyStatus} />,
    ],
    [
      t("admin.domains.columns.dnsStatus"),
      <AdminDnsStatusBadge key="dns" status={domain.dnsStatus} />,
    ],
    [
      t("admin.domains.columns.boundTunnel"),
      domain.boundTunnelName || t("admin.domains.unbound"),
    ],
    [t("admin.domains.columns.createdAt"), formatDate(domain.createdAt)],
    [
      t("admin.domains.fields.lastChecked"),
      domain.lastCheckedAt
        ? formatRelativeTime(domain.lastCheckedAt, t)
        : "—",
    ],
    [t("admin.domains.fields.txtToken"), domain.txtToken || "—"],
  ] as const
  return (
    <Dialog open onOpenChange={onOpenChange}>
      <DialogContent className="sm:max-w-md">
        <DialogHeader>
          <DialogTitle className="text-section">{domain.hostname}</DialogTitle>
          <DialogDescription className="text-ui">
            {domain.boundTunnelName ||
              t("admin.domains.unbound")}
          </DialogDescription>
        </DialogHeader>
        <dl className="grid grid-cols-[7rem_minmax(0,1fr)] gap-x-3 gap-y-2 text-table">
          {rows.map(([label, value], index) => (
            <div key={index} className="contents">
              <dt className="text-ui color-muted">{label}</dt>
              <dd className="min-w-0 wrap-anywhere">{value}</dd>
            </div>
          ))}
        </dl>
      </DialogContent>
    </Dialog>
  )
}

export function AdminDomainsPage() {
  const { t } = useTranslation()
  const list = useAdminListQuery(20)
  const session = useStore($session)
  const permissions = resolveSessionPermissions(session)
  const can = (code: string) => permissions.buttonCodes.has(code)
  const query = useAdminDomains({
    page: list.page,
    pageSize: list.pageSize,
    keyword: list.keyword,
    verifyStatus: list.get("verifyStatus"),
    dnsStatus: list.get("dnsStatus"),
  })
  const mutations = useAdminDomainMutations()
  const [createOpen, setCreateOpen] = useState(false)
  const [viewDomain, setViewDomain] = useState<AdminDomainItem | undefined>()
  const [deleteDomain, setDeleteDomain] = useState<AdminDomainItem | undefined>()
  const [deleteError, setDeleteError] = useState<unknown>()
  const [exporting, setExporting] = useState(false)

  const verifyOptions = useMemo(
    () => [
      { value: "verified", label: t("admin.status.domainVerified") },
      { value: "pending", label: t("admin.status.domainPending") },
      { value: "failed", label: t("admin.status.domainFailed") },
    ],
    [t]
  )
  const dnsOptions = useMemo(
    () => [
      { value: "pointed", label: t("admin.status.dnsPointed") },
      { value: "pending_cname", label: t("admin.status.dnsPendingCname") },
      { value: "unchecked", label: t("admin.status.dnsUnchecked") },
    ],
    [t]
  )

  const rows = query.data?.domains ?? []
  const total = query.data?.total ?? 0n
  const filtered = Boolean(
    list.keyword || list.get("verifyStatus") || list.get("dnsStatus")
  )

  function clearFilters() {
    list.update({ keyword: "", verifyStatus: "", dnsStatus: "" })
  }

  async function handleRecheck(domain: AdminDomainItem) {
    try {
      await mutations.checkDns.mutateAsync(domain.id)
      notifySuccess(t("admin.domains.rechecked"))
    } catch (error) {
      notifyFailure(error, t)
    }
  }

  async function copyHostname(hostname: string) {
    try {
      await copyText(hostname)
      notifySuccess(t("admin.domains.copied"))
    } catch (error) {
      notifyFailure(error, t)
    }
  }

  async function handleExport() {
    if (exporting) return
    setExporting(true)
    try {
      const all = await listAdminDomains({
        page: 1,
        pageSize: 1000,
        keyword: list.keyword,
        verifyStatus: list.get("verifyStatus"),
        dnsStatus: list.get("dnsStatus"),
      })
      exportCsv(
        "domains.csv",
        [
          t("admin.domains.columns.hostname"),
          t("admin.domains.columns.owner"),
          t("admin.domains.columns.verifyStatus"),
          t("admin.domains.columns.dnsStatus"),
          t("admin.domains.columns.boundTunnel"),
          t("admin.domains.columns.createdAt"),
        ],
        all.domains.map((domain) => [
          domain.hostname,
          domain.userName,
          domain.verifyStatus,
          domain.dnsStatus,
          domain.boundTunnelName,
          formatDate(domain.createdAt),
        ])
      )
      notifySuccess(t("admin.common.exported"))
    } catch (error) {
      notifyFailure(error, t)
    } finally {
      setExporting(false)
    }
  }

  const columns: DataTableColumn<AdminDomainItem>[] = [
    {
      id: "hostname",
      header: t("admin.domains.columns.hostname"),
      cell: (domain) => (
        <div className="flex min-w-0 flex-col">
          <span className="truncate font-medium">{domain.hostname}</span>
          <span className="text-ui color-muted">
            {domain.boundAt
              ? t("admin.domains.boundAt", {
                  date: formatMonthDay(domain.boundAt),
                })
              : t("admin.domains.addedAt", {
                  date: formatMonthDay(domain.createdAt),
                })}
          </span>
        </div>
      ),
    },
    {
      id: "owner",
      header: t("admin.domains.columns.owner"),
      cell: (domain) => domain.userName || "—",
    },
    {
      id: "verifyStatus",
      header: t("admin.domains.columns.verifyStatus"),
      cell: (domain) => (
        <AdminVerifyStatusBadge status={domain.verifyStatus} />
      ),
    },
    {
      id: "dnsStatus",
      header: t("admin.domains.columns.dnsStatus"),
      cell: (domain) => <AdminDnsStatusBadge status={domain.dnsStatus} />,
    },
    {
      id: "boundTunnel",
      header: t("admin.domains.columns.boundTunnel"),
      cell: (domain) =>
        domain.boundTunnelName || (
          <span className="color-muted">{t("admin.domains.unbound")}</span>
        ),
    },
    {
      id: "createdAt",
      header: t("admin.domains.columns.createdAt"),
      cell: (domain) => (
        <span className="color-muted">{formatDate(domain.createdAt)}</span>
      ),
    },
    {
      id: "actions",
      header: t("admin.common.actions"),
      cell: (domain) => (
        <div className="flex items-center justify-end gap-1.5">
          {can("admin:domain:view") && (
            <AdminRowAction
              label={t("admin.common.view")}
              icon={EyeIcon}
              onClick={() => setViewDomain(domain)}
            />
          )}
          {can("admin:domain:recheck") && (
            <AdminRowAction
              label={t("admin.domains.actions.recheck")}
              icon={RefreshCwIcon}
              disabled={mutations.checkDns.isPending}
              onClick={() => void handleRecheck(domain)}
            />
          )}
          {can("admin:domain:view") && (
            <AdminRowAction
              label={t("admin.domains.actions.copyHostname")}
              icon={CopyIcon}
              onClick={() => void copyHostname(domain.hostname)}
            />
          )}
          {can("admin:domain:delete") && (
            <AdminRowAction
              label={t("common.actions.delete")}
              icon={Trash2Icon}
              destructive
              onClick={() => {
                setDeleteError(undefined)
                setDeleteDomain(domain)
              }}
            />
          )}
        </div>
      ),
    },
  ]

  const result =
    query.isPending && !query.data
      ? ({ state: "loading" } as const)
      : query.isError && !query.data
        ? ({
            state: "error",
            error: query.error,
          } as const)
        : ({ state: "ready", rows } as const)

  return (
    <AdminPage title={t("admin.nav.domains")}>
      <AdminToolbar
        keyword={list.keyword}
        searchPlaceholder={t("admin.domains.searchPlaceholder")}
        onSearch={list.setKeyword}
        filters={
          <>
            <AdminFilterSelect
              label={t("admin.domains.filters.verifyStatus")}
              value={list.get("verifyStatus")}
              options={verifyOptions}
              onChange={(value) => list.setFilter("verifyStatus", value)}
            />
            <AdminFilterSelect
              label={t("admin.domains.filters.dnsStatus")}
              value={list.get("dnsStatus")}
              options={dnsOptions}
              onChange={(value) => list.setFilter("dnsStatus", value)}
            />
          </>
        }
        actions={
          <>
            <Button
              variant="outline"
              onClick={() => void handleExport()}
              disabled={exporting}
            >
              <DownloadIcon data-icon="inline-start" />
              {t("admin.common.export")}
            </Button>
            {can("admin:domain:create") && (
              <Button onClick={() => setCreateOpen(true)}>
                <PlusIcon data-icon="inline-start" />
                {t("admin.domains.createAction")}
              </Button>
            )}
          </>
        }
      />
      <div className="overflow-hidden rounded-lg border border-border bg-card">
        <DataTable
          caption={t("admin.nav.domains")}
          columns={columns}
          result={result}
          getRowId={(domain) => domain.id}
          empty={
            <ListEmpty
              filtered={filtered}
              title={t("admin.domains.empty")}
              description={t("admin.domains.emptyDescription")}
              noMatchTitle={t("admin.common.noMatch", { resource: t("admin.nav.domains") })}
              onClearFilters={clearFilters}
            />
          }
          onRetry={() => void query.refetch()}
        />
      </div>
      {query.data && (
        <AdminPagination
          total={total}
          page={list.page}
          pageSize={list.pageSize}
          rowCount={rows.length}
          disabled={query.isFetching}
          onPageChange={list.setPage}
        />
      )}
      {createOpen && (
        <DomainCreateDialog open={createOpen} onOpenChange={setCreateOpen} />
      )}
      {viewDomain && (
        <DomainViewDialog
          domain={viewDomain}
          onOpenChange={() => setViewDomain(undefined)}
        />
      )}
      <AdminConfirmDialog
        open={!!deleteDomain}
        title={t("admin.domains.deleteTitle", {
          hostname: deleteDomain?.hostname ?? "",
        })}
        description={t("admin.domains.deleteDescription")}
        confirmLabel={t("common.actions.delete")}
        destructive
        pending={mutations.remove.isPending}
        error={deleteError}
        onOpenChange={(open) => {
          if (!open && !mutations.remove.isPending) {
            setDeleteDomain(undefined)
            setDeleteError(undefined)
          }
        }}
        onConfirm={() => {
          if (!deleteDomain) return
          setDeleteError(undefined)
          mutations.remove
            .mutateAsync(deleteDomain.id)
            .then(() => {
              notifySuccess(t("admin.domains.deleted"))
              setDeleteDomain(undefined)
            })
            .catch((error: unknown) => setDeleteError(error))
        }}
      />
    </AdminPage>
  )
}

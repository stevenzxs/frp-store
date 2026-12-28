import { useMemo, useState } from "react"
import type { FormEvent } from "react"
import { Link, useSearchParams } from "react-router"
import { useTranslation } from "react-i18next"
import { useStore } from "@nanostores/react"
import {
  BanIcon,
  CircleCheckIcon,
  DownloadIcon,
  EyeIcon,
  LayoutGridIcon,
  PencilIcon,
  PlusIcon,
  TableIcon,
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
import {
  Field,
  FieldGroup,
  FieldLabel,
} from "@/components/ui/field"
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
import { ToggleGroup, ToggleGroupItem } from "@/components/ui/toggle-group"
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
import { AdminNodeStatusBadge } from "./admin-status"
import { AdminNodeCreateDialog } from "./node-install-dialog"
import { useAdminListQuery } from "@/hooks/use-admin-list-query"
import { $session } from "@/lib/api/session"
import { resolveSessionPermissions } from "@/lib/authz"
import { useAdminNodeMutations, useAdminNodes } from "@/lib/query/admin"
import { listAdminNodes } from "@/lib/api/admin"
import type { AdminNodeItem, AdminNodeStatus } from "@/lib/api/admin"
import { exportCsv, formatRelativeTime } from "@/lib/admin/format"
import { adminNodeRegions } from "@/lib/admin/node-install"
import {
  adminNodeGatewayExportHeaderKeys,
  gatewayConnectUrlsText,
  gatewayPortRangeText,
  gatewayProtocolsText,
  nodeGatewayExportCells,
} from "@/lib/admin/node-gateway"
import { notifyFailure, notifySuccess } from "@/lib/notify"
import { updateOverflowTitle } from "@/lib/utils"
import { formatNumber, type Locale } from "@/i18n"

function NodeFormDialog({
  open,
  onOpenChange,
  node,
}: {
  open: boolean
  onOpenChange: (open: boolean) => void
  node?: AdminNodeItem
}) {
  const { t } = useTranslation()
  const mutations = useAdminNodeMutations()
  const [region, setRegion] = useState(node?.region || "华东")
  const [status, setStatus] = useState<AdminNodeStatus>(
    node?.status ?? "online"
  )
  const pending = mutations.create.isPending || mutations.update.isPending
  const error = mutations.create.error ?? mutations.update.error
  const statusOptions: { value: AdminNodeStatus; key: "admin.status.nodeOnline" | "admin.status.nodeMaintenance" | "admin.status.nodeOffline" }[] = [
    { value: "online", key: "admin.status.nodeOnline" },
    { value: "maintenance", key: "admin.status.nodeMaintenance" },
    { value: "offline", key: "admin.status.nodeOffline" },
  ]
  const statusLabel = (value: AdminNodeStatus) =>
    t(statusOptions.find((item) => item.value === value)?.key ?? "admin.status.nodeOnline")
  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    const form = new FormData(event.currentTarget)
    const name = String(form.get("name") ?? "").trim()
    const code = String(form.get("code") ?? "").trim()
    const remark = String(form.get("remark") ?? "").trim()
    try {
      if (node) {
        await mutations.update.mutateAsync({
          id: node.id,
          name,
          region,
          status,
          remark,
        })
        notifySuccess(t("admin.nodes.updated"))
      } else {
        await mutations.create.mutateAsync({ name, code, region, status, remark })
        notifySuccess(t("admin.nodes.created"))
      }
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
            {node ? t("admin.nodes.editTitle") : t("admin.nodes.createTitle")}
          </DialogTitle>
          <DialogDescription className="text-ui">
            {node ? node.name : t("admin.nodes.createDescription")}
          </DialogDescription>
        </DialogHeader>
        <form onSubmit={submit} className="flex flex-col gap-4" aria-busy={pending}>
          <FieldGroup className="gap-4">
            <Field data-disabled={pending}>
              <FieldLabel className="text-ui" htmlFor="node-name">
                {t("admin.nodes.fields.name")}
              </FieldLabel>
              <Input
                id="node-name"
                name="name"
                defaultValue={node?.name ?? ""}
                placeholder={t("admin.nodes.fields.namePlaceholder")}
                required
                disabled={pending}
              />
            </Field>
            <Field data-disabled={pending}>
              <FieldLabel className="text-ui" htmlFor="node-code">
                {t("admin.nodes.fields.code")}
              </FieldLabel>
              <Input
                id="node-code"
                name="code"
                defaultValue={node?.code ?? ""}
                placeholder={t("admin.nodes.fields.codePlaceholder")}
                disabled={pending || !!node}
              />
            </Field>
            <Field data-disabled={pending}>
              <FieldLabel className="text-ui">{t("admin.nodes.fields.region")}</FieldLabel>
              <Select
                value={region}
                readOnly={pending}
                onValueChange={(value) => {
                  if (value !== null) setRegion(String(value))
                }}
              >
                <SelectTrigger className="w-full" aria-label={t("admin.nodes.fields.region")}>
                  <SelectValue>{region}</SelectValue>
                </SelectTrigger>
                <SelectContent>
                  <SelectGroup>
                    {adminNodeRegions.map((item) => (
                      <SelectItem key={item} value={item}>
                        {item}
                      </SelectItem>
                    ))}
                  </SelectGroup>
                </SelectContent>
              </Select>
            </Field>
            <Field data-disabled={pending}>
              <FieldLabel className="text-ui">{t("admin.nodes.fields.status")}</FieldLabel>
              <Select
                value={status}
                readOnly={pending}
                onValueChange={(value) => {
                  if (value !== null) setStatus(value as AdminNodeStatus)
                }}
              >
                <SelectTrigger className="w-full" aria-label={t("admin.nodes.fields.status")}>
                  <SelectValue>{statusLabel(status)}</SelectValue>
                </SelectTrigger>
                <SelectContent>
                  <SelectGroup>
                    {statusOptions.map((item) => (
                      <SelectItem key={item.value} value={item.value}>
                        {t(item.key)}
                      </SelectItem>
                    ))}
                  </SelectGroup>
                </SelectContent>
              </Select>
            </Field>
            <Field data-disabled={pending}>
              <FieldLabel className="text-ui" htmlFor="node-remark">
                {t("admin.nodes.fields.remark")}
              </FieldLabel>
              <Input
                id="node-remark"
                name="remark"
                defaultValue={node?.remark ?? ""}
                placeholder={t("admin.nodes.fields.remarkPlaceholder")}
                disabled={pending}
              />
            </Field>
          </FieldGroup>
          {error != null && <RequestError error={error} />}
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
              {node ? t("admin.common.save") : t("admin.common.create")}
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  )
}

function NodeViewDialog({
  node,
  onOpenChange,
}: {
  node?: AdminNodeItem
  onOpenChange: (open: boolean) => void
}) {
  const { t, i18n } = useTranslation()
  if (!node) return null
  const language = i18n.resolvedLanguage as Locale
  const rows = [
    [t("admin.nodes.fields.name"), node.name || "—"],
    [t("admin.nodes.fields.code"), node.code || "—"],
    [t("admin.nodes.fields.region"), node.region || "—"],
    [t("admin.nodes.fields.status"), <AdminNodeStatusBadge key="status" status={node.status} />],
    [t("admin.nodes.columns.load"), node.loadPercent >= 0 ? `${node.loadPercent}%` : "—"],
    [t("admin.nodes.columns.tunnels"), formatNumber(Number(node.tunnelCount), language)],
    [t("admin.nodes.columns.version"), node.version || "—"],
    [t("admin.nodes.fields.remark"), node.remark || "—"],
  ] as const
  const gateway = node.gateway
  const gatewayRows = gateway
    ? ([
        [t("admin.nodes.gateway.name"), gateway.name || "—"],
        [t("admin.nodes.gateway.id"), gateway.frpServerId || "—"],
        [
          t("admin.nodes.gateway.defaultAddress"),
          gatewayConnectUrlsText(gateway),
        ],
        [t("admin.nodes.gateway.listenAddress"), gateway.bindAddr || "—"],
        [
          t("admin.nodes.gateway.listenPort"),
          gateway.bindPort > 0 ? String(gateway.bindPort) : "—",
        ],
        [
          t("admin.nodes.gateway.sharingStatus"),
          `${gateway.sharingEnabled ? t("admin.nodes.gateway.sharingEnabled") : t("admin.nodes.gateway.sharingDisabled")} · ${gatewayProtocolsText(gateway)} · ${gatewayPortRangeText(gateway)}`,
        ],
        [
          t("admin.nodes.gateway.platformAuth"),
          gateway.platformAuth ? t("common.on") : t("common.off"),
        ],
      ] as const)
    : null
  const managePath = gateway?.frpServerId
    ? `/frp/servers/detail?id=${encodeURIComponent(gateway.frpServerId)}&returnTo=${encodeURIComponent("/admin/nodes")}`
    : undefined
  return (
    <Dialog open onOpenChange={onOpenChange}>
      <DialogContent className="max-h-[calc(100dvh-2rem)] overflow-y-auto sm:max-w-md">
        <DialogHeader>
          <DialogTitle className="text-section">{node.name}</DialogTitle>
          <DialogDescription className="text-ui">{node.code}</DialogDescription>
        </DialogHeader>
        <dl className="grid grid-cols-[7rem_minmax(0,1fr)] gap-x-3 gap-y-2 text-table">
          {rows.map(([label, value], index) => (
            <div key={index} className="contents">
              <dt className="text-ui color-muted">{label}</dt>
              <dd className="min-w-0 wrap-anywhere">{value}</dd>
            </div>
          ))}
        </dl>
        <div className="flex flex-col gap-2 border-t border-border pt-3">
          <h3 className="text-section">{t("admin.nodes.columns.gateway")}</h3>
          {gatewayRows ? (
            <>
              <dl className="grid grid-cols-[7rem_minmax(0,1fr)] gap-x-3 gap-y-2 text-table">
                {gatewayRows.map(([label, value], index) => (
                  <div key={index} className="contents">
                    <dt className="text-ui color-muted">{label}</dt>
                    <dd className="min-w-0 wrap-anywhere">{value}</dd>
                  </div>
                ))}
              </dl>
              {managePath && (
                <Link to={managePath} className="w-fit text-ui text-link">
                  {t("admin.nodes.gateway.manage")}
                </Link>
              )}
            </>
          ) : (
            <p className="text-table color-muted">
              {t("admin.nodes.gateway.unbound")}
            </p>
          )}
        </div>
      </DialogContent>
    </Dialog>
  )
}

export function AdminNodesPage() {
  const { t, i18n } = useTranslation()
  const language = i18n.resolvedLanguage as Locale
  const [params, setParams] = useSearchParams()
  const view = params.get("view") === "cards" ? "cards" : "table"
  const list = useAdminListQuery(view === "cards" ? 8 : 20)
  const session = useStore($session)
  const permissions = resolveSessionPermissions(session)
  const can = (code: string) => permissions.buttonCodes.has(code)
  const query = useAdminNodes({
    page: list.page,
    pageSize: list.pageSize,
    keyword: list.keyword,
    status: list.get("status"),
    region: list.get("region"),
  })
  const mutations = useAdminNodeMutations()
  const [formOpen, setFormOpen] = useState(false)
  const [editNode, setEditNode] = useState<AdminNodeItem | undefined>()
  const [viewNode, setViewNode] = useState<AdminNodeItem | undefined>()
  const [deleteNode, setDeleteNode] = useState<AdminNodeItem | undefined>()
  const [deleteError, setDeleteError] = useState<unknown>()
  const [toggleNode, setToggleNode] = useState<AdminNodeItem | undefined>()
  const [toggleError, setToggleError] = useState<unknown>()
  const [ensureNode, setEnsureNode] = useState<AdminNodeItem | undefined>()
  const [ensureError, setEnsureError] = useState<unknown>()
  const [exporting, setExporting] = useState(false)

  const statusOptions = useMemo(
    () => [
      { value: "online", label: t("admin.status.nodeOnline") },
      { value: "maintenance", label: t("admin.status.nodeMaintenance") },
      { value: "offline", label: t("admin.status.nodeOffline") },
    ],
    [t]
  )
  const regionOptions = useMemo(
    () => adminNodeRegions.map((region) => ({ value: region, label: region })),
    []
  )

  const rows = query.data?.nodes ?? []
  const total = query.data?.total ?? 0n
  const filtered = Boolean(list.keyword || list.get("status") || list.get("region"))

  function clearFilters() {
    list.update({ keyword: "", status: "", region: "" })
  }

  async function handleExport() {
    if (exporting) return
    setExporting(true)
    try {
      const all = await listAdminNodes({
        page: 1,
        pageSize: 1000,
        keyword: list.keyword,
        status: list.get("status"),
        region: list.get("region"),
      })
      exportCsv(
        "nodes.csv",
        [
          t("admin.nodes.columns.name"),
          t("admin.nodes.fields.code"),
          t("admin.nodes.columns.region"),
          t("admin.nodes.columns.status"),
          t("admin.nodes.columns.load"),
          t("admin.nodes.columns.tunnels"),
          t("admin.nodes.columns.version"),
          t("admin.nodes.columns.updatedAt"),
          ...adminNodeGatewayExportHeaderKeys.map((key) => t(key)),
        ],
        all.nodes.map((node) => [
          node.name,
          node.code,
          node.region,
          t(
            node.status === "online"
              ? "admin.status.nodeOnline"
              : node.status === "maintenance"
                ? "admin.status.nodeMaintenance"
                : "admin.status.nodeOffline"
          ),
          node.loadPercent >= 0 ? `${node.loadPercent}%` : "—",
          node.tunnelCount,
          node.version,
          node.updatedAt,
          ...nodeGatewayExportCells(node, {
            sharedEnabled: t("admin.nodes.gateway.sharingEnabled"),
            sharedDisabled: t("admin.nodes.gateway.sharingDisabled"),
          }),
        ])
      )
      notifySuccess(t("admin.common.exported"))
    } catch (error) {
      notifyFailure(error, t)
    } finally {
      setExporting(false)
    }
  }

  function openEdit(node: AdminNodeItem) {
    setEditNode(node)
    setFormOpen(true)
  }

  async function confirmToggle() {
    if (!toggleNode) return
    setToggleError(undefined)
    try {
      const nextStatus: AdminNodeStatus =
        toggleNode.status === "offline" ? "online" : "offline"
      await mutations.update.mutateAsync({
        id: toggleNode.id,
        name: toggleNode.name,
        region: toggleNode.region,
        status: nextStatus,
        remark: toggleNode.remark,
      })
      notifySuccess(
        nextStatus === "online"
          ? t("admin.nodes.enabled")
          : t("admin.nodes.disabled")
      )
      setToggleNode(undefined)
    } catch (error) {
      setToggleError(error)
    }
  }

  const columns: DataTableColumn<AdminNodeItem>[] = [
    {
      id: "name",
      header: t("admin.nodes.columns.name"),
      cell: (node) => (
        <div className="flex min-w-0 flex-col">
          <span className="truncate font-medium">{node.name}</span>
          <span className="text-ui color-muted">{node.code || "—"}</span>
        </div>
      ),
    },
    {
      id: "region",
      header: t("admin.nodes.columns.region"),
      cell: (node) => node.region || "—",
    },
    {
      id: "status",
      header: t("admin.nodes.columns.status"),
      cell: (node) => <AdminNodeStatusBadge status={node.status} />,
    },
    {
      id: "gateway",
      header: t("admin.nodes.columns.gateway"),
      cell: (node) =>
        node.gateway ? (
          <div className="flex min-w-0 max-w-64 flex-col">
            <span
              className="truncate font-medium"
              onMouseEnter={updateOverflowTitle}
              onFocus={updateOverflowTitle}
            >
              {node.gateway.name || "—"}
            </span>
            <span
              className="truncate text-ui color-muted"
              onMouseEnter={updateOverflowTitle}
              onFocus={updateOverflowTitle}
            >
              {`${gatewayConnectUrlsText(node.gateway)} · ${t(
                "admin.nodes.gateway.sharingSummary",
                {
                  status: node.gateway.sharingEnabled
                    ? t("admin.nodes.gateway.sharingEnabled")
                    : t("admin.nodes.gateway.sharingDisabled"),
                }
              )}`}
            </span>
          </div>
        ) : (
          <span className="color-muted">
            {t("admin.nodes.gateway.unbound")}
          </span>
        ),
    },
    {
      id: "load",
      header: t("admin.nodes.columns.load"),
      cell: (node) =>
        node.loadPercent >= 0 ? `${node.loadPercent}%` : "—",
    },
    {
      id: "tunnels",
      header: t("admin.nodes.columns.tunnels"),
      cell: (node) => formatNumber(Number(node.tunnelCount), language),
    },
    {
      id: "version",
      header: t("admin.nodes.columns.version"),
      cell: (node) => node.version || "—",
    },
    {
      id: "updatedAt",
      header: t("admin.nodes.columns.updatedAt"),
      cell: (node) => (
        <span className="color-muted">
          {formatRelativeTime(node.updatedAt, t)}
        </span>
      ),
    },
    {
      id: "actions",
      header: t("admin.common.actions"),
      cell: (node) => (
        <div className="flex items-center justify-end gap-1.5">
          {can("admin:node:view") && (
            <AdminRowAction
              label={t("admin.nodes.actions.view")}
              icon={EyeIcon}
              onClick={() => setViewNode(node)}
            />
          )}
          {can("admin:node:update") && (
            <AdminRowAction
              label={t("admin.nodes.actions.edit")}
              icon={PencilIcon}
              onClick={() => openEdit(node)}
            />
          )}
          {can("admin:node:update") && !node.gateway && (
            <AdminRowAction
              label={t("admin.nodes.gateway.ensureAction")}
              icon={PlusIcon}
              onClick={() => {
                setEnsureError(undefined)
                setEnsureNode(node)
              }}
            />
          )}
          {can("admin:node:toggle-status") && (
            <AdminRowAction
              label={
                node.status === "offline"
                  ? t("admin.nodes.actions.enable")
                  : t("admin.nodes.actions.disable")
              }
              icon={node.status === "offline" ? CircleCheckIcon : BanIcon}
              onClick={() => {
                setToggleError(undefined)
                setToggleNode(node)
              }}
            />
          )}
          {can("admin:node:delete") && (
            <AdminRowAction
              label={t("admin.common.delete")}
              icon={Trash2Icon}
              destructive
              onClick={() => {
                setDeleteError(undefined)
                setDeleteNode(node)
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
        ? ({ state: "error", error: query.error } as const)
        : ({ state: "ready", rows } as const)

  const headerActions = (
    <>
      {can("admin:node:export") && (
        <Button variant="outline" onClick={() => void handleExport()} disabled={exporting}>
          <DownloadIcon data-icon="inline-start" />
          {t("admin.common.export")}
        </Button>
      )}
      {can("admin:node:create") && (
        <Button
          onClick={() => {
            setEditNode(undefined)
            setFormOpen(true)
          }}
        >
          <PlusIcon data-icon="inline-start" />
          {t("admin.nodes.createAction")}
        </Button>
      )}
    </>
  )

  const viewToggle = (
    <ToggleGroup
      variant="outline"
      spacing={0}
      value={[view]}
      aria-label={t("admin.common.viewMode")}
      onValueChange={([value]) => {
        if (value !== "table" && value !== "cards") return
        const next = new URLSearchParams(params)
        if (value === "cards") next.set("view", "cards")
        else next.delete("view")
        next.delete("page")
        setParams(next, { replace: true })
      }}
    >
      <ToggleGroupItem
        value="table"
        aria-label={t("admin.common.tableView")}
        className="size-8 aria-pressed:bg-accent aria-pressed:text-accent-foreground"
      >
        <TableIcon className="size-4" />
      </ToggleGroupItem>
      <ToggleGroupItem
        value="cards"
        aria-label={t("admin.common.cardsView")}
        className="size-8 aria-pressed:bg-accent aria-pressed:text-accent-foreground"
      >
        <LayoutGridIcon className="size-4" />
      </ToggleGroupItem>
    </ToggleGroup>
  )

  return (
    <AdminPage title={t("admin.nav.nodes")}>
      <AdminToolbar
        keyword={list.keyword}
        searchPlaceholder={t("admin.nodes.searchPlaceholder")}
        onSearch={list.setKeyword}
        filters={
          <>
            <AdminFilterSelect
              label={t("admin.nodes.filters.status")}
              value={list.get("status")}
              options={statusOptions}
              onChange={(value) => list.setFilter("status", value)}
            />
            <AdminFilterSelect
              label={t("admin.nodes.filters.region")}
              value={list.get("region")}
              options={regionOptions}
              onChange={(value) => list.setFilter("region", value)}
            />
          </>
        }
        extra={viewToggle}
        actions={headerActions}
      />

      {view === "cards" ? (
        query.isError && !query.data ? (
          <RequestError error={query.error} onRetry={() => void query.refetch()} />
        ) : (
          <>
            {query.isPending && !query.data ? (
              <div className="grid grid-cols-1 gap-4 sm:grid-cols-2 xl:grid-cols-4">
                {Array.from({ length: 8 }, (_, index) => (
                  <div key={index} className="h-40 rounded-lg border border-border bg-card" />
                ))}
              </div>
            ) : rows.length === 0 ? (
              <ListEmpty
                filtered={filtered}
                title={t("admin.nodes.empty")}
                description={t("admin.nodes.emptyDescription")}
                noMatchTitle={t("admin.common.noMatch", { resource: t("admin.nav.nodes") })}
                onClearFilters={clearFilters}
              />
            ) : (
              <div className="grid grid-cols-1 gap-4 sm:grid-cols-2 xl:grid-cols-4">
                {rows.map((node) => (
                  <div
                    key={node.id}
                    className="flex min-w-0 flex-col gap-3 rounded-lg border border-border bg-card p-4"
                  >
                    <div className="flex items-start justify-between gap-2">
                      <div className="flex min-w-0 flex-col">
                        <span className="truncate text-table font-medium">{node.name}</span>
                        <span className="text-ui color-muted">{node.code || node.region}</span>
                      </div>
                      <AdminNodeStatusBadge status={node.status} />
                    </div>
                    <dl className="grid grid-cols-[5rem_minmax(0,1fr)] gap-y-1 text-ui">
                      <dt className="color-muted">{t("admin.nodes.columns.region")}</dt>
                      <dd>{node.region || "—"}</dd>
                      <dt className="color-muted">
                        {t("admin.nodes.columns.gateway")}
                      </dt>
                      <dd className="min-w-0">
                        {node.gateway ? (
                          <div className="flex min-w-0 flex-col">
                            <span
                              className="truncate text-table font-medium"
                              onMouseEnter={updateOverflowTitle}
                              onFocus={updateOverflowTitle}
                            >
                              {node.gateway.name || "—"}
                            </span>
                            <span
                              className="truncate color-muted"
                              onMouseEnter={updateOverflowTitle}
                              onFocus={updateOverflowTitle}
                            >
                              {`${gatewayConnectUrlsText(node.gateway)} · ${t(
                                "admin.nodes.gateway.sharingSummary",
                                {
                                  status: node.gateway.sharingEnabled
                                    ? t("admin.nodes.gateway.sharingEnabled")
                                    : t("admin.nodes.gateway.sharingDisabled"),
                                }
                              )}`}
                            </span>
                          </div>
                        ) : (
                          <span className="color-muted">
                            {t("admin.nodes.gateway.unbound")}
                          </span>
                        )}
                      </dd>
                      <dt className="color-muted">{t("admin.nodes.columns.load")}</dt>
                      <dd>{node.loadPercent >= 0 ? `${node.loadPercent}%` : "—"}</dd>
                      <dt className="color-muted">{t("admin.nodes.columns.tunnels")}</dt>
                      <dd>{formatNumber(Number(node.tunnelCount), language)}</dd>
                      <dt className="color-muted">{t("admin.nodes.columns.version")}</dt>
                      <dd>{node.version || "—"}</dd>
                      <dt className="color-muted">{t("admin.nodes.columns.updatedAt")}</dt>
                      <dd>{formatRelativeTime(node.updatedAt, t)}</dd>
                    </dl>
                    <div className="mt-auto flex items-center justify-end gap-1.5">
                      {can("admin:node:view") && (
                        <AdminRowAction
                          label={t("admin.nodes.actions.view")}
                          icon={EyeIcon}
                          onClick={() => setViewNode(node)}
                        />
                      )}
                      {can("admin:node:update") && (
                        <AdminRowAction
                          label={t("admin.nodes.actions.edit")}
                          icon={PencilIcon}
                          onClick={() => openEdit(node)}
                        />
                      )}
                      {can("admin:node:update") && !node.gateway && (
                        <AdminRowAction
                          label={t("admin.nodes.gateway.ensureAction")}
                          icon={PlusIcon}
                          onClick={() => {
                            setEnsureError(undefined)
                            setEnsureNode(node)
                          }}
                        />
                      )}
                      {can("admin:node:toggle-status") && (
                        <AdminRowAction
                          label={
                            node.status === "offline"
                              ? t("admin.nodes.actions.enable")
                              : t("admin.nodes.actions.disable")
                          }
                          icon={node.status === "offline" ? CircleCheckIcon : BanIcon}
                          onClick={() => {
                            setToggleError(undefined)
                            setToggleNode(node)
                          }}
                        />
                      )}
                      {can("admin:node:delete") && (
                        <AdminRowAction
                          label={t("admin.common.delete")}
                          icon={Trash2Icon}
                          destructive
                          onClick={() => {
                            setDeleteError(undefined)
                            setDeleteNode(node)
                          }}
                        />
                      )}
                    </div>
                  </div>
                ))}
              </div>
            )}
            <AdminPagination
              total={total}
              page={list.page}
              pageSize={list.pageSize}
              rowCount={rows.length}
              disabled={query.isFetching}
              onPageChange={list.setPage}
            />
          </>
        )
      ) : (
        <>
          <div className="overflow-hidden rounded-lg border border-border bg-card">
            <DataTable
              caption={t("admin.nav.nodes")}
              columns={columns}
              result={result}
              getRowId={(node) => node.id}
              empty={
                <ListEmpty
                  filtered={filtered}
                  title={t("admin.nodes.empty")}
                  description={t("admin.nodes.emptyDescription")}
                  noMatchTitle={t("admin.common.noMatch", { resource: t("admin.nav.nodes") })}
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
        </>
      )}

      {formOpen && !editNode && (
        <AdminNodeCreateDialog open={formOpen} onOpenChange={setFormOpen} />
      )}
      {formOpen && editNode && (
        <NodeFormDialog
          key={editNode.id}
          open={formOpen}
          onOpenChange={setFormOpen}
          node={editNode}
        />
      )}
      {viewNode && (
        <NodeViewDialog node={viewNode} onOpenChange={() => setViewNode(undefined)} />
      )}
      <AdminConfirmDialog
        open={!!deleteNode}
        title={t("admin.nodes.deleteTitle", { name: deleteNode?.name ?? "" })}
        description={t("admin.nodes.deleteDescription")}
        confirmLabel={t("common.actions.delete")}
        destructive
        pending={mutations.remove.isPending}
        error={deleteError}
        onOpenChange={(open) => {
          if (!open && !mutations.remove.isPending) {
            setDeleteNode(undefined)
            setDeleteError(undefined)
          }
        }}
        onConfirm={() => {
          if (!deleteNode) return
          setDeleteError(undefined)
          mutations.remove
            .mutateAsync(deleteNode.id)
            .then(() => {
              notifySuccess(t("admin.nodes.deleted"))
              setDeleteNode(undefined)
            })
            .catch((error: unknown) => setDeleteError(error))
        }}
      />
      <AdminConfirmDialog
        open={!!toggleNode}
        title={
          toggleNode?.status === "offline"
            ? t("admin.nodes.enableTitle", { name: toggleNode?.name ?? "" })
            : t("admin.nodes.disableTitle", { name: toggleNode?.name ?? "" })
        }
        description={
          toggleNode?.status === "offline"
            ? t("admin.nodes.enableDescription")
            : t("admin.nodes.disableDescription")
        }
        confirmLabel={
          toggleNode?.status === "offline"
            ? t("admin.nodes.actions.enable")
            : t("admin.nodes.actions.disable")
        }
        pending={mutations.update.isPending}
        error={toggleError}
        onOpenChange={(open) => {
          if (!open && !mutations.update.isPending) {
            setToggleNode(undefined)
            setToggleError(undefined)
          }
        }}
        onConfirm={() => void confirmToggle()}
      />
      <AdminConfirmDialog
        open={!!ensureNode}
        title={t("admin.nodes.gateway.ensureTitle", {
          name: ensureNode?.name ?? "",
        })}
        description={t("admin.nodes.gateway.ensureDescription")}
        confirmLabel={t("admin.nodes.gateway.ensureConfirm")}
        pending={mutations.ensureGateway.isPending}
        error={ensureError}
        onOpenChange={(open) => {
          if (!open && !mutations.ensureGateway.isPending) {
            setEnsureNode(undefined)
            setEnsureError(undefined)
          }
        }}
        onConfirm={() => {
          if (!ensureNode) return
          setEnsureError(undefined)
          mutations.ensureGateway
            .mutateAsync({ id: ensureNode.id })
            .then((result) => {
              notifySuccess(
                t(
                  result.created
                    ? "admin.nodes.gateway.created"
                    : "admin.nodes.gateway.exists"
                )
              )
              setEnsureNode(undefined)
            })
            .catch((error: unknown) => setEnsureError(error))
        }}
      />
    </AdminPage>
  )
}

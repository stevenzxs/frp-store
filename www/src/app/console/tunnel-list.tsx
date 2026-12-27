import { useState } from "react"
import { Link, useSearchParams } from "react-router"
import { useTranslation } from "react-i18next"
import { PlusIcon, RefreshCwIcon } from "lucide-react"
import { PageLayout } from "@/components/base/page-layout"
import { RequestError } from "@/components/base/request-error"
import { ResourceStatusBadge } from "@/components/base/status-badge"
import { ListFilterLayout } from "@/components/base/list-filter-layout"
import { ListSearch } from "@/components/base/list-search"
import { ListEmpty } from "@/components/base/list-empty"
import { DataTable } from "@/components/base/data-table"
import { DataTableId } from "@/components/base/data-table"
import { DataTableActions } from "@/components/base/data-table-actions"
import type { DataTableColumn } from "@/components/base/data-table"
import { DataTablePagination } from "@/components/base/data-table-pagination"
import { ConfigurationChangeDialog } from "@/components/base/configuration-change-dialog"
import { Button } from "@/components/ui/button"
import { Card, CardContent } from "@/components/ui/card"
import {
  DropdownMenuItem,
  DropdownMenuSeparator,
} from "@/components/ui/dropdown-menu"
import { Field, FieldLabel } from "@/components/ui/field"
import {
  Select,
  SelectContent,
  SelectGroup,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@/components/ui/select"
import { Skeleton } from "@/components/ui/skeleton"
import { TunnelDeleteDialog } from "@/components/console/tunnel-delete-dialog"
import {
  TunnelQuotaCell,
  TunnelTrafficPackageDialog,
} from "@/components/console/tunnel-traffic"
import { getConsoleTunnelStatus } from "@/lib/console/status"
import {
  useConsoleDevices,
  useConsoleNodes,
  useConsoleTunnels,
  useDeleteTunnel,
  useSetTunnelStopped,
} from "@/lib/console/query"
import { listSortFields, readListQuery, writeListQuery } from "@/lib/list-query"
import type { ListSort } from "@/lib/pb/common"
import type {
  ConsoleProtocol,
  ConsoleTunnel,
  ConsoleTunnelStatusKind,
} from "@/lib/console/types"
import { notifyFailure, notifySuccess } from "@/lib/notify"
import { protocolLabels } from "@/lib/console/draft"
import { useTunnelPlans } from "@/lib/query/platform"
import { quotaCycleDays } from "@/lib/traffic-quota"

export function ConsoleTunnelListPage() {
  const { t } = useTranslation()
  const [params, setParams] = useSearchParams()
  const query = readListQuery(params, "", listSortFields.consoleTunnels)
  const filters = {
    protocol: (params.get("protocol") ?? "") as ConsoleProtocol | "",
    nodeId: params.get("nodeId") ?? "",
    deviceId: params.get("deviceId") ?? "",
    statusKind: (params.get("status") ?? "") as ConsoleTunnelStatusKind | "",
  }
  const tunnelsQuery = useConsoleTunnels({
    page: query.page,
    pageSize: query.pageSize,
    keyword: query.keyword,
    protocol: filters.protocol,
    nodeId: filters.nodeId,
    deviceId: filters.deviceId,
    status: filters.statusKind,
    sortField: query.sort?.field,
    sortDesc: query.sort?.desc,
  })
  const nodesQuery = useConsoleNodes()
  const devicesQuery = useConsoleDevices()
  const plansQuery = useTunnelPlans()
  const cycleDays = quotaCycleDays(plansQuery.data)
  const stopMutation = useSetTunnelStopped()
  const deleteMutation = useDeleteTunnel()

  const [stopTarget, setStopTarget] = useState<ConsoleTunnel>()
  const [stopError, setStopError] = useState<unknown>()
  const [deleteTarget, setDeleteTarget] = useState<ConsoleTunnel>()
  const [purchaseTarget, setPurchaseTarget] = useState<ConsoleTunnel>()

  const rows = tunnelsQuery.data?.rows ?? []
  const total = tunnelsQuery.data?.total ?? 0
  const page = query.page
  const hasFilters = Boolean(
    query.keyword ||
    filters.protocol ||
    filters.nodeId ||
    filters.deviceId ||
    filters.statusKind
  )

  function updateParams(next: {
    page?: number
    pageSize?: 10 | 20 | 50 | 100
    keyword?: string
    sort?: ListSort
    filters?: Partial<typeof filters>
  }) {
    const merged = { ...query, page, ...next }
    const updated = writeListQuery(params, merged, "")
    const nextFilters = { ...filters, ...next.filters }
    for (const [key, value] of Object.entries(nextFilters)) {
      const paramKey = key === "statusKind" ? "status" : key
      if (value) updated.set(paramKey, value)
      else updated.delete(paramKey)
    }
    setParams(updated)
  }

  function clearFilters() {
    const next = new URLSearchParams(params)
    for (const key of [
      "keyword",
      "protocol",
      "nodeId",
      "deviceId",
      "status",
      "page",
    ])
      next.delete(key)
    setParams(next)
  }

  const columns: DataTableColumn<ConsoleTunnel>[] = [
    {
      id: "name",
      header: t("console.tunnels.columns.name"),
      sortField: "name",
      cell: (row) => (
        <div className="flex min-w-0 flex-col gap-0.5">
          <Link
            to={`/console/tunnels/detail?id=${encodeURIComponent(row.id)}&returnTo=/console/tunnels`}
            className="text-table font-medium text-link"
          >
            {row.name}
          </Link>
          <span className="text-ui color-muted">
            {t(
              row.domain
                ? "console.tunnels.domainTag"
                : "console.tunnels.protocolTag",
              {
                protocol: row.protocol.toUpperCase(),
              }
            )}
          </span>
        </div>
      ),
    },
    {
      id: "status",
      header: t("console.tunnels.columns.status"),
      cell: (row) => (
        <div className="flex min-w-0 flex-col gap-0.5">
          <ResourceStatusBadge
            status={getConsoleTunnelStatus({
              statusKind: row.statusKind,
              quotaBlocked: row.quotaBlocked,
            })}
          />
          {row.quotaBlocked ? (
            <span className="text-ui color-destructive">
              {t("quota.quotaBlockedTitle")}
            </span>
          ) : row.statusNoteKey ? (
            <span className="text-ui color-muted">{t(row.statusNoteKey)}</span>
          ) : null}
          {row.stopped && (
            <span className="text-ui color-muted">
              {t("quota.manualStopped")}
            </span>
          )}
        </div>
      ),
    },
    {
      id: "traffic",
      header: t("console.tunnels.columns.traffic"),
      cell: (row) => (
        <TunnelQuotaCell tunnel={row} cycleDays={cycleDays} />
      ),
    },
    {
      id: "node",
      header: t("console.tunnels.columns.node"),
      cell: (row) => <span className="text-table">{row.nodeName}</span>,
    },
    {
      id: "device",
      header: t("console.tunnels.columns.device"),
      cell: (row) => <span className="text-table">{row.deviceName}</span>,
    },
    {
      id: "publicUrl",
      header: t("console.tunnels.columns.publicUrl"),
      cell: (row) => (
        <span className="text-ui font-mono wrap-anywhere color-primary">
          {row.publicUrl}
        </span>
      ),
    },
    {
      id: "target",
      header: t("console.tunnels.columns.target"),
      cell: (row) => (
        <span className="text-ui font-mono">
          {row.localAddress}:{row.localPort}
        </span>
      ),
    },
    {
      id: "id",
      header: t("console.tunnels.columns.id"),
      cell: (row) => <DataTableId value={row.id} />,
    },
    {
      id: "actions",
      header: t("console.tunnels.columns.actions"),
      cell: (row) => {
        const stopped =
          row.stopped || (row.statusKind === "stopped" && !row.quotaBlocked)
        const startBlocked = stopped && row.quotaBlocked
        return (
          <DataTableActions label={row.name}>
            <DropdownMenuItem
              disabled={startBlocked}
              title={startBlocked ? t("quota.blockedStartHint") : undefined}
              onClick={() => {
                if (startBlocked) return
                if (stopped) {
                  stopMutation.mutate(
                    {
                      id: row.id,
                      expectedVersion: row.version,
                      stopped: false,
                    },
                    {
                      onSuccess: () =>
                        notifySuccess(t("console.tunnels.startedToast")),
                      onError: (error) => notifyFailure(error, t),
                    }
                  )
                } else setStopTarget(row)
              }}
            >
              {stopped
                ? startBlocked
                  ? t("quota.startBlocked")
                  : t("console.actions.start")
                : t("console.actions.stop")}
            </DropdownMenuItem>
            <DropdownMenuItem
              className={row.quotaBlocked ? "font-medium text-primary" : undefined}
              onClick={() => setPurchaseTarget(row)}
            >
              {t("quota.purchase")}
            </DropdownMenuItem>
            <DropdownMenuItem render={<Link to={detailPath(row)} />}>
              {t("console.tunnels.viewDetail")}
            </DropdownMenuItem>
            <DropdownMenuItem
              render={
                <Link
                  to={`/console/tunnels/detail?id=${encodeURIComponent(row.id)}&tab=config&returnTo=/console/tunnels`}
                />
              }
            >
              {t("console.actions.edit")}
            </DropdownMenuItem>
            <DropdownMenuSeparator />
            <DropdownMenuItem
              variant="destructive"
              onClick={() => setDeleteTarget(row)}
            >
              {t("console.actions.delete")}
            </DropdownMenuItem>
          </DataTableActions>
        )
      },
    },
  ]

  const detailPath = (row: ConsoleTunnel) =>
    `/console/tunnels/detail?id=${encodeURIComponent(row.id)}&returnTo=/console/tunnels`

  return (
    <PageLayout
      title={t("console.tunnels.title")}
      description={t("console.tunnels.subtitle", {
        total,
        running: rows.filter((row) => row.statusKind === "running").length,
      })}
      actions={
        <>
          <Button
            variant="outline"
            onClick={() => {
              void tunnelsQuery.refetch()
              void nodesQuery.refetch()
              void devicesQuery.refetch()
            }}
          >
            <RefreshCwIcon data-icon="inline-start" />
            {t("console.actions.refreshList")}
          </Button>
          <Button render={<Link to="/console/tunnels/create" />}>
            <PlusIcon data-icon="inline-start" />
            {t("console.actions.createTunnel")}
          </Button>
        </>
      }
      toolbar={
        <ListFilterLayout
          actions={
            <Button
              variant="outline"
              onClick={() => {
                void tunnelsQuery.refetch()
              }}
            >
              <RefreshCwIcon data-icon="inline-start" />
              {t("common.actions.refresh")}
            </Button>
          }
        >
          <form
            onSubmit={(event) => {
              event.preventDefault()
              const form = new FormData(event.currentTarget)
              updateParams({
                keyword: String(form.get("keyword") ?? ""),
                page: 1,
              })
            }}
          >
            <ListSearch
              keyword={query.keyword}
              aria-label={t("console.tunnels.searchPlaceholder")}
              placeholder={t("console.tunnels.searchPlaceholder")}
              onClear={() => updateParams({ keyword: "", page: 1 })}
            />
          </form>
          <Field>
            <FieldLabel htmlFor="filter-protocol">
              {t("console.tunnels.protocolFilter")}
            </FieldLabel>
            <Select
              items={[
                { value: "all", label: t("console.tunnels.protocolFilter") },
                ...(["tcp", "udp", "http", "https"] as const).map((p) => ({
                  value: p,
                  label: protocolLabels[p],
                })),
              ]}
              value={filters.protocol || "all"}
              onValueChange={(value) =>
                updateParams({
                  page: 1,
                  filters: {
                    protocol:
                      value && value !== "all"
                        ? (value as ConsoleProtocol)
                        : "",
                  },
                })
              }
            >
              <SelectTrigger id="filter-protocol" className="w-full">
                <SelectValue />
              </SelectTrigger>
              <SelectContent>
                <SelectGroup>
                  <SelectItem value="all" className="text-table">
                    {t("console.tunnels.protocolFilter")}
                  </SelectItem>
                  {(["tcp", "udp", "http", "https"] as const).map((p) => (
                    <SelectItem key={p} value={p} className="text-table">
                      {protocolLabels[p]}
                    </SelectItem>
                  ))}
                </SelectGroup>
              </SelectContent>
            </Select>
          </Field>
          <Field>
            <FieldLabel htmlFor="filter-node">
              {t("console.tunnels.nodeFilter")}
            </FieldLabel>
            <Select
              value={filters.nodeId || "all"}
              onValueChange={(value) =>
                updateParams({
                  page: 1,
                  filters: { nodeId: value && value !== "all" ? value : "" },
                })
              }
            >
              <SelectTrigger id="filter-node" className="w-full">
                <SelectValue>
                  {filters.nodeId
                    ? ((nodesQuery.data ?? []).find(
                        (n) => n.id === filters.nodeId
                      )?.name ?? filters.nodeId)
                    : t("console.tunnels.nodeFilter")}
                </SelectValue>
              </SelectTrigger>
              <SelectContent>
                <SelectGroup>
                  <SelectItem value="all" className="text-table">
                    {t("console.tunnels.nodeFilter")}
                  </SelectItem>
                  {(nodesQuery.data ?? []).map((node) => (
                    <SelectItem
                      key={node.id}
                      value={node.id}
                      className="text-table"
                    >
                      {node.name}
                    </SelectItem>
                  ))}
                </SelectGroup>
              </SelectContent>
            </Select>
          </Field>
          <Field>
            <FieldLabel htmlFor="filter-device">
              {t("console.tunnels.deviceFilter")}
            </FieldLabel>
            <Select
              value={filters.deviceId || "all"}
              onValueChange={(value) =>
                updateParams({
                  page: 1,
                  filters: { deviceId: value && value !== "all" ? value : "" },
                })
              }
            >
              <SelectTrigger id="filter-device" className="w-full">
                <SelectValue>
                  {filters.deviceId
                    ? ((devicesQuery.data ?? []).find(
                        (d) => d.id === filters.deviceId
                      )?.name ?? filters.deviceId)
                    : t("console.tunnels.deviceFilter")}
                </SelectValue>
              </SelectTrigger>
              <SelectContent>
                <SelectGroup>
                  <SelectItem value="all" className="text-table">
                    {t("console.tunnels.deviceFilter")}
                  </SelectItem>
                  {(devicesQuery.data ?? []).map((device) => (
                    <SelectItem
                      key={device.id}
                      value={device.id}
                      className="text-table"
                    >
                      {device.name}
                    </SelectItem>
                  ))}
                </SelectGroup>
              </SelectContent>
            </Select>
          </Field>
          <Field>
            <FieldLabel htmlFor="filter-status">
              {t("console.tunnels.statusFilter")}
            </FieldLabel>
            <Select
              value={filters.statusKind || "all"}
              onValueChange={(value) =>
                updateParams({
                  page: 1,
                  filters: {
                    statusKind:
                      value && value !== "all"
                        ? (value as ConsoleTunnelStatusKind)
                        : "",
                  },
                })
              }
            >
              <SelectTrigger id="filter-status" className="w-full">
                <SelectValue>
                  {filters.statusKind
                    ? t(
                        getConsoleTunnelStatus({
                          statusKind: filters.statusKind,
                        }).labelKey
                      )
                    : t("console.tunnels.statusFilter")}
                </SelectValue>
              </SelectTrigger>
              <SelectContent>
                <SelectGroup>
                  <SelectItem value="all" className="text-table">
                    {t("console.tunnels.statusFilter")}
                  </SelectItem>
                  {(
                    [
                      "running",
                      "syncing",
                      "waitingDevice",
                      "nodeOffline",
                      "failed",
                      "stopped",
                    ] as const
                  ).map((kind) => (
                    <SelectItem key={kind} value={kind} className="text-table">
                      {t(getConsoleTunnelStatus({ statusKind: kind }).labelKey)}
                    </SelectItem>
                  ))}
                </SelectGroup>
              </SelectContent>
            </Select>
          </Field>
        </ListFilterLayout>
      }
    >
      {tunnelsQuery.error ? (
        <RequestError
          error={tunnelsQuery.error}
          onRetry={() => void tunnelsQuery.refetch()}
        />
      ) : tunnelsQuery.isPending ? (
        <Skeleton className="h-80 w-full" />
      ) : rows.length === 0 ? (
        <Card>
          <CardContent>
            <ListEmpty
              filtered={hasFilters}
              title={t("console.tunnels.empty")}
              description={t("console.tunnels.emptyDesc")}
              noMatchTitle={t("console.tunnels.noMatch")}
              onClearFilters={clearFilters}
              action={
                <Button render={<Link to="/console/tunnels/create" />}>
                  <PlusIcon data-icon="inline-start" />
                  {t("console.actions.createTunnel")}
                </Button>
              }
            />
          </CardContent>
        </Card>
      ) : (
        <Card className="min-w-0">
          <CardContent className="flex flex-col gap-4 p-0">
            <DataTable
              caption={t("console.tunnels.title")}
              columns={columns}
              result={{ state: "ready", rows }}
              getRowId={(row) => row.id}
              sort={query.sort}
              sortFields={listSortFields.consoleTunnels}
              onSortChange={(sort) => updateParams({ page: 1, sort })}
              empty={
                <p className="p-4 text-table color-muted">
                  {t("console.tunnels.empty")}
                </p>
              }
            />
            <div className="px-4 pb-4">
              <DataTablePagination
                total={BigInt(total)}
                page={page}
                pageSize={query.pageSize}
                onPageChange={(nextPage) => updateParams({ page: nextPage })}
                onPageSizeChange={(pageSize) =>
                  updateParams({ page: 1, pageSize })
                }
              />
            </div>
          </CardContent>
        </Card>
      )}
      <ConfigurationChangeDialog
        open={!!stopTarget}
        title={t("console.tunnels.stopTitle", { name: stopTarget?.name ?? "" })}
        description={t("console.tunnels.stopDesc")}
        changes={[]}
        preview={stopError ? <RequestError error={stopError} /> : undefined}
        confirmLabel={t("console.actions.stop")}
        pending={stopMutation.isPending}
        onOpenChange={(open) => {
          if (!open) {
            setStopTarget(undefined)
            setStopError(undefined)
          }
        }}
        onConfirm={() => {
          if (!stopTarget) return
          setStopError(undefined)
          stopMutation.mutate(
            {
              id: stopTarget.id,
              expectedVersion: stopTarget.version,
              stopped: true,
            },
            {
              onSuccess: () => {
                notifySuccess(t("console.tunnels.stoppedToast"))
                setStopTarget(undefined)
              },
              onError: (error) => setStopError(error),
            }
          )
        }}
      />
      <TunnelDeleteDialog
        tunnel={deleteTarget}
        open={!!deleteTarget}
        pending={deleteMutation.isPending}
        onOpenChange={(open) => {
          if (!open) setDeleteTarget(undefined)
        }}
        onDelete={async () => {
          if (!deleteTarget) return
          await deleteMutation.mutateAsync({
            id: deleteTarget.id,
            expectedVersion: deleteTarget.version,
          })
          notifySuccess(t("console.tunnels.deletedToast"))
          setDeleteTarget(undefined)
        }}
      />
      {purchaseTarget && (
        <TunnelTrafficPackageDialog
          key={purchaseTarget.id}
          tunnel={purchaseTarget}
          open
          onOpenChange={(open) => {
            if (!open) setPurchaseTarget(undefined)
          }}
        />
      )}
    </PageLayout>
  )
}

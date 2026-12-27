import { useMemo, useState } from "react"
import { Link } from "react-router"
import { useTranslation } from "react-i18next"
import {
  ActivityIcon,
  DownloadIcon,
  RefreshCwIcon,
  ServerIcon,
  UsersIcon,
  WaypointsIcon,
} from "lucide-react"
import { Button } from "@/components/ui/button"
import { Card, CardContent, CardTitle } from "@/components/ui/card"
import { Skeleton } from "@/components/ui/skeleton"
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from "@/components/ui/table"
import { ToggleGroup, ToggleGroupItem } from "@/components/ui/toggle-group"
import { AdminPage } from "./admin-ui"
import { AdminTunnelStatusBadge, AdminNodeStatusBadge } from "./admin-status"
import { RequestError } from "@/components/base/request-error"
import { useAdminOverview } from "@/lib/query/admin"
import type { AdminOverview, AdminTrafficBucket } from "@/lib/api/admin"
import {
  bytesToGb,
  exportCsv,
  formatBytes,
  formatRelativeTime,
} from "@/lib/admin/format"
import { notifySuccess } from "@/lib/notify"
import { formatNumber as intlNumber, type Locale } from "@/i18n"
import { cn } from "@/lib/utils"

function StatsCards({ data }: { data: AdminOverview }) {
  const { t, i18n } = useTranslation()
  const language = i18n.resolvedLanguage as Locale
  const format = (value: bigint) => intlNumber(value, language)
  const cards = [
    {
      key: "nodes",
      label: t("admin.overview.nodesTotal"),
      value: format(data.nodesTotal),
      foot: t("admin.overview.nodesFoot", {
        online: format(data.nodesOnline),
        maintenance: format(data.nodesMaintenance),
        offline: format(data.nodesOffline),
      }),
      icon: ServerIcon,
    },
    {
      key: "tunnels",
      label: t("admin.overview.runningTunnels"),
      value: format(data.tunnelsRunning),
      foot: t("admin.overview.tunnelsFoot", {
        pending: format(data.tunnelsPending),
        error: format(data.tunnelsError),
      }),
      icon: WaypointsIcon,
    },
    {
      key: "users",
      label: t("admin.overview.usersTotal"),
      value: format(data.usersTotal),
      foot: t("admin.overview.usersFoot", {
        added: format(data.usersNewThisMonth),
        admins: format(data.usersAdmin),
      }),
      icon: UsersIcon,
    },
    {
      key: "traffic",
      label: t("admin.overview.todayTraffic"),
      value: formatBytes(
        data.todayTrafficTotalBytes ||
          data.todayTrafficInBytes + data.todayTrafficOutBytes
      ),
      foot: t("admin.overview.trafficFoot", {
        received: formatBytes(data.todayTrafficInBytes),
        sent: formatBytes(data.todayTrafficOutBytes),
      }),
      icon: ActivityIcon,
    },
  ]
  return (
    <div className="grid grid-cols-1 gap-4 sm:grid-cols-2 xl:grid-cols-4">
      {cards.map((card) => {
        const Icon = card.icon
        return (
          <Card key={card.key} className="min-w-0 gap-0 border-border py-0">
            <CardContent className="flex flex-col gap-3 px-5 py-5">
              <div className="flex items-center justify-between gap-2">
                <span className="text-ui color-muted">{card.label}</span>
                <span className="flex size-8 items-center justify-center rounded-lg bg-accent text-accent-foreground">
                  <Icon className="size-4" />
                </span>
              </div>
              <span className="text-metric">{card.value}</span>
              <span className="text-ui color-muted">{card.foot}</span>
            </CardContent>
          </Card>
        )
      })}
    </div>
  )
}

const CHART_W = 720
const CHART_H = 180
const CHART_PAD = { left: 36, right: 8, top: 12, bottom: 26 }

function TrafficBarChart({
  series,
  range,
  onRangeChange,
}: {
  series: AdminTrafficBucket[]
  range: 7 | 30
  onRangeChange: (range: 7 | 30) => void
}) {
  const { t } = useTranslation()
  const [hover, setHover] = useState<number | null>(null)
  const innerW = CHART_W - CHART_PAD.left - CHART_PAD.right
  const innerH = CHART_H - CHART_PAD.top - CHART_PAD.bottom
  const values = useMemo(
    () =>
      series.map((item) => ({
        day: item.day,
        inbound: bytesToGb(item.trafficIn),
        outbound: bytesToGb(item.trafficOut),
      })),
    [series]
  )
  const max = useMemo(() => {
    const raw = Math.max(
      1,
      ...values.flatMap((item) => [item.inbound, item.outbound])
    )
    const magnitude = Math.pow(10, Math.floor(Math.log10(raw)))
    return Math.max(4, Math.ceil(raw / magnitude) * magnitude)
  }, [values])
  const slot = values.length ? innerW / values.length : innerW
  const barWidth = Math.min(14, Math.max(2, slot / 3.2))
  const ticks = [0, 0.25, 0.5, 0.75, 1].map((ratio) => Math.round(max * ratio))
  const active = hover !== null ? values[hover] : undefined
  return (
    <Card className="min-w-0 gap-0 border-border py-0">
      <div className="flex flex-wrap items-start justify-between gap-2 px-5 pt-5 pb-3">
        <div className="flex flex-col gap-1">
          <CardTitle className="text-section">
            {t("admin.overview.trafficTrend")}
          </CardTitle>
          <span className="text-ui color-muted">
            {t(range === 7 ? "admin.overview.range7Subtitle" : "admin.overview.range30Subtitle")}
          </span>
        </div>
        <ToggleGroup
          variant="outline"
          spacing={0}
          value={[String(range)]}
          aria-label={t("admin.overview.trafficTrend")}
          onValueChange={([value]) => {
            if (value === "7" || value === "30")
              onRangeChange(value === "7" ? 7 : 30)
          }}
        >
          <ToggleGroupItem
            value="7"
            className="text-ui aria-pressed:bg-primary aria-pressed:text-primary-foreground"
          >
            {t("admin.overview.last7Days")}
          </ToggleGroupItem>
          <ToggleGroupItem
            value="30"
            className="text-ui aria-pressed:bg-primary aria-pressed:text-primary-foreground"
          >
            {t("admin.overview.last30Days")}
          </ToggleGroupItem>
        </ToggleGroup>
      </div>
      <CardContent className="flex flex-col gap-3 px-5 pb-5">
        <div className="flex flex-wrap gap-4 text-ui color-muted">
          <span className="inline-flex items-center gap-1.5">
            <span aria-hidden className="size-2.5 rounded-sm bg-primary" />
            {t("admin.overview.inbound")}
          </span>
          <span className="inline-flex items-center gap-1.5">
            <span
              aria-hidden
              className="size-2.5 rounded-sm bg-chart-2"
            />
            {t("admin.overview.outbound")}
          </span>
        </div>
        <div className="relative min-w-0">
          {values.length === 0 ? (
            <p className="py-12 text-center text-ui color-muted">
              {t("admin.overview.noTrafficData")}
            </p>
          ) : (
            <svg
              viewBox={`0 0 ${CHART_W} ${CHART_H}`}
              role="img"
              aria-label={t("admin.overview.trafficTrend")}
              className="h-auto w-full overflow-visible"
              onMouseLeave={() => setHover(null)}
            >
              {ticks.map((tick, tickIndex) => {
                const y =
                  CHART_PAD.top + innerH * (1 - (max ? tick / max : 0))
                return (
                  <g key={`${tick}-${tickIndex}`}>
                    <line
                      x1={CHART_PAD.left}
                      x2={CHART_W - CHART_PAD.right}
                      y1={y}
                      y2={y}
                      stroke="var(--border)"
                      strokeWidth="1"
                    />
                    <text
                      x={CHART_PAD.left - 6}
                      y={y + 3}
                      textAnchor="end"
                      className="fill-muted-foreground text-ui"
                    >
                      {tick}
                    </text>
                  </g>
                )
              })}
              {values.map((item, index) => {
                const groupX = CHART_PAD.left + slot * index + slot / 2
                const inHeight = (item.inbound / max) * innerH
                const outHeight = (item.outbound / max) * innerH
                const labelEvery = values.length > 14 ? 5 : 1
                return (
                  <g
                    key={`${item.day}-${index}`}
                    onMouseEnter={() => setHover(index)}
                  >
                    <title>
                      {`${item.day} ${t("admin.overview.inbound")} ${item.inbound} GB ${t("admin.overview.outbound")} ${item.outbound} GB`}
                    </title>
                    <rect
                      x={groupX - barWidth - 1}
                      y={CHART_PAD.top + innerH - inHeight}
                      width={barWidth}
                      height={Math.max(inHeight, 1)}
                      fill="var(--primary)"
                      rx="1"
                    />
                    <rect
                      x={groupX + 1}
                      y={CHART_PAD.top + innerH - outHeight}
                      width={barWidth}
                      height={Math.max(outHeight, 1)}
                      fill="var(--chart-2)"
                      rx="1"
                    />
                    {index % labelEvery === 0 && (
                      <text
                        x={groupX}
                        y={CHART_H - 6}
                        textAnchor="middle"
                        className="fill-muted-foreground text-ui"
                      >
                        {item.day.slice(5)}
                      </text>
                    )}
                  </g>
                )
              })}
            </svg>
          )}
          {active && (
            <div className="pointer-events-none absolute top-0 right-0 rounded-md bg-foreground px-3 py-2 text-ui text-background shadow-md">
              <p className="font-medium">{active.day} UTC</p>
              <p>
                {t("admin.overview.inbound")} {active.inbound} GB
              </p>
              <p>
                {t("admin.overview.outbound")} {active.outbound} GB
              </p>
            </div>
          )}
        </div>
      </CardContent>
    </Card>
  )
}

function RecentTunnelsCard({ data }: { data: AdminOverview }) {
  const { t } = useTranslation()
  return (
    <Card className="min-w-0 gap-0 border-border py-0">
      <div className="flex items-center justify-between gap-2 px-5 pt-5 pb-2">
        <CardTitle className="text-section">
          {t("admin.overview.recentTunnels")}
        </CardTitle>
        <Button
          variant="link"
          nativeButton={false}
          render={<Link to="/admin/tunnels" />}
          className="h-auto p-0 text-ui"
        >
          {t("admin.overview.viewAll")}
        </Button>
      </div>
      <CardContent className="px-5 pb-3">
        {data.recentTunnels.length === 0 ? (
          <p className="py-6 text-center text-ui color-muted">
            {t("admin.overview.noRecentTunnels")}
          </p>
        ) : (
          <Table>
            <TableHeader>
              <TableRow>
                <TableHead className="text-ui color-muted">
                  {t("admin.overview.columns.tunnelName")}
                </TableHead>
                <TableHead className="text-ui color-muted">
                  {t("admin.overview.columns.owner")}
                </TableHead>
                <TableHead className="text-ui color-muted">
                  {t("admin.overview.columns.status")}
                </TableHead>
                <TableHead className="text-ui color-muted">
                  {t("admin.overview.columns.updatedAt")}
                </TableHead>
              </TableRow>
            </TableHeader>
            <TableBody>
              {data.recentTunnels.map((tunnel) => (
                <TableRow key={tunnel.id}>
                  <TableCell className="text-table">{tunnel.name}</TableCell>
                  <TableCell className="text-table color-muted">
                    {tunnel.userName || "—"}
                  </TableCell>
                  <TableCell>
                    <AdminTunnelStatusBadge status={tunnel.status} />
                  </TableCell>
                  <TableCell className="text-table color-muted">
                    {formatRelativeTime(tunnel.updatedAt, t)}
                  </TableCell>
                </TableRow>
              ))}
            </TableBody>
          </Table>
        )}
      </CardContent>
    </Card>
  )
}

function NodeHealthCard({ data }: { data: AdminOverview }) {
  const { t } = useTranslation()
  return (
    <Card className="min-w-0 gap-0 border-border py-0">
      <div className="flex items-center justify-between gap-2 px-5 pt-5 pb-2">
          <CardTitle className="text-section">
            {t("admin.overview.nodeHealth")}
          </CardTitle>
        <Button
          variant="link"
          nativeButton={false}
          render={<Link to="/admin/nodes" />}
          className="h-auto p-0 text-ui"
        >
          {t("admin.overview.manageNodes")}
        </Button>
      </div>
      <CardContent className="flex flex-1 flex-col gap-1 px-5 pb-5">
        {data.nodeHealth.length === 0 ? (
          <p className="py-6 text-center text-ui color-muted">
            {t("admin.overview.noNodeHealth")}
          </p>
        ) : (
          <ul className="flex flex-col">
            {data.nodeHealth.map((node) => (
              <li
                key={node.nodeId}
                className="flex items-start justify-between gap-2 border-b border-border py-3 last:border-b-0"
              >
                <div className="flex min-w-0 flex-col gap-1">
                  <span className="truncate text-table font-medium">
                    {node.name}
                  </span>
                  <span
                    aria-hidden="true"
                    className="mt-0.5 block h-1 w-full overflow-hidden rounded-full bg-muted"
                  >
                    <span
                      className={cn(
                        "block h-full rounded-full",
                        node.status === "online" && "bg-success",
                        node.status === "maintenance" && "bg-warning",
                        node.status === "offline" && "bg-muted-foreground/40"
                      )}
                      style={{
                        width: `${Math.min(100, Math.max(0, node.loadPercent))}%`,
                      }}
                    />
                  </span>
                  <span className="text-ui color-muted">
                    {t("admin.overview.loadPercent", {
                      percent: node.loadPercent >= 0 ? node.loadPercent : 0,
                    })}
                  </span>
                </div>
                <AdminNodeStatusBadge status={node.status} />
              </li>
            ))}
          </ul>
        )}
        <div className="mt-auto flex flex-col gap-1 rounded-lg border border-border bg-secondary px-4 py-3">
          <span className="text-ui font-medium">
            {t("admin.overview.heartbeatTitle")}
          </span>
          <p className="text-ui color-muted">
            {t("admin.overview.heartbeatDescription")}
          </p>
        </div>
      </CardContent>
    </Card>
  )
}

export function AdminOverviewPage() {
  const { t } = useTranslation()
  const [range, setRange] = useState<7 | 30>(7)
  const query = useAdminOverview(range)
  const data = query.data

  function handleExport() {
    if (!data) return
    exportCsv(
      "overview.csv",
      [
        t("admin.overview.nodesTotal"),
        t("admin.overview.runningTunnels"),
        t("admin.overview.usersTotal"),
        t("admin.overview.todayTraffic"),
      ],
      [
        [
          data.nodesTotal,
          data.tunnelsRunning,
          data.usersTotal,
          formatBytes(
            data.todayTrafficTotalBytes ||
              data.todayTrafficInBytes + data.todayTrafficOutBytes
          ),
        ],
      ]
    )
    notifySuccess(t("admin.overview.exported"))
  }

  return (
    <AdminPage
      title={t("admin.nav.overview")}
      actions={
        <>
          <Button
            variant="outline"
            onClick={handleExport}
            disabled={!data}
          >
            <DownloadIcon data-icon="inline-start" />
            {t("admin.overview.exportReport")}
          </Button>
          <Button
            onClick={() => void query.refetch()}
            disabled={query.isFetching}
          >
            <RefreshCwIcon data-icon="inline-start" />
            {t("admin.overview.refreshData")}
          </Button>
        </>
      }
    >
      {query.isError && !data ? (
        <RequestError error={query.error} onRetry={() => void query.refetch()} />
      ) : query.isPending || !data ? (
        <div className="flex flex-col gap-4">
          <div className="grid grid-cols-1 gap-4 sm:grid-cols-2 xl:grid-cols-4">
            {Array.from({ length: 4 }, (_, index) => (
              <Skeleton key={index} className="h-32 w-full" />
            ))}
          </div>
          <div className="grid grid-cols-1 gap-4 xl:grid-cols-[minmax(0,1fr)_360px]">
            <Skeleton className="h-80 w-full" />
            <Skeleton className="h-80 w-full" />
          </div>
        </div>
      ) : (
        <>
          <StatsCards data={data} />
          <div className="grid grid-cols-1 gap-4 xl:grid-cols-[minmax(0,1fr)_360px]">
            <div className="flex min-w-0 flex-col gap-4">
              <TrafficBarChart
                series={data.trafficSeries}
                range={range}
                onRangeChange={setRange}
              />
              <RecentTunnelsCard data={data} />
            </div>
            <NodeHealthCard data={data} />
          </div>
          <span className="sr-only">
            {t("admin.overview.capturedAt", {
              time: formatRelativeTime(data.capturedAtMs, t),
            })}
          </span>
        </>
      )}
    </AdminPage>
  )
}

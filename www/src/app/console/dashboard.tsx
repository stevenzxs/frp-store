import { useMemo, useState } from "react"
import { Link } from "react-router"
import { useTranslation } from "react-i18next"
import { useQuery } from "@tanstack/react-query"
import {
  ActivityIcon,
  CircleCheckIcon,
  DownloadIcon,
  PlusIcon,
  ServerIcon,
  WaypointsIcon,
} from "lucide-react"
import { PageLayout } from "@/components/base/page-layout"
import { RequestError } from "@/components/base/request-error"
import { ResourceStatusBadge } from "@/components/base/status-badge"
import { Button } from "@/components/ui/button"
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card"
import { Skeleton } from "@/components/ui/skeleton"
import { MetricCard } from "@/components/console/metric-card"
import { TrafficChart } from "@/components/console/traffic-chart"
import { DeviceStatusCard } from "@/components/console/device-status-card"
import { useConsoleNodes } from "@/lib/console/query"
import { usePageVisible } from "@/lib/query/visibility"
import { overviewRange } from "@/lib/platform-overview"
import { overviewSnapshotOptions, overviewTrafficOptions } from "@/lib/query/platform"
import { buildConsoleOverview, mapSnapshotDevices } from "@/lib/console/overview-adapter"
import type { TrafficRange } from "@/lib/console/types"
import { formatNumber, type Locale } from "@/i18n"

export function ConsoleDashboardPage() {
  const { t, i18n } = useTranslation()
  const language = i18n.resolvedLanguage as Locale
  const format = (n: number) => formatNumber(n, language)
  const [range, setRange] = useState<TrafficRange>("7d")
  const visible = usePageVisible()
  const days = range === "7d" ? 7 : 30
  const trafficRange = useMemo(() => overviewRange(days, new Date()), [days])
  const snapshot = useQuery(overviewSnapshotOptions(visible))
  const traffic = useQuery(overviewTrafficOptions(trafficRange, visible))
  const nodes = useConsoleNodes()

  const data = useMemo(
    () => (snapshot.data && traffic.data ? buildConsoleOverview(snapshot.data, traffic.data) : undefined),
    [snapshot.data, traffic.data]
  )
  const devices = useMemo(() => (snapshot.data ? mapSnapshotDevices(snapshot.data) : []), [snapshot.data])
  const nodeList = nodes.data ?? []
  const onlineNodes = nodeList.filter((node) => node.status === "online").length
  const loading = snapshot.isPending || traffic.isPending
  const loadError = snapshot.error ?? traffic.error

  return (
    <PageLayout
      title={t("console.dashboard.title")}
      description={t("console.dashboard.subtitle")}
      actions={
        <>
          <Button variant="outline" render={<Link to="/console/downloads" />}>
            <DownloadIcon data-icon="inline-start" />
            {t("console.actions.connectDevice")}
          </Button>
          <Button render={<Link to="/console/tunnels/create" />}>
            <PlusIcon data-icon="inline-start" />
            {t("console.actions.createTunnel")}
          </Button>
        </>
      }
    >
      {loadError ? (
        <RequestError error={loadError} onRetry={() => { void snapshot.refetch(); void traffic.refetch() }} />
      ) : loading || !data ? (
        <div className="grid grid-cols-1 gap-4 sm:grid-cols-2 xl:grid-cols-4">
          {Array.from({ length: 4 }, (_, i) => (
            <Skeleton key={i} className="h-32 w-full" />
          ))}
        </div>
      ) : (
        <>
          <div className="grid grid-cols-1 gap-4 sm:grid-cols-2 xl:grid-cols-4">
            <MetricCard
              label={t("console.dashboard.myTunnels")}
              value={format(data.tunnelTotal)}
              hint={t("console.dashboard.resourceFoot", {
                clients: format(data.connectorTotal),
                servers: format(data.serverTotal),
              })}
              icon={WaypointsIcon}
            />
            <MetricCard
              label={t("console.dashboard.myDevices")}
              value={format(data.deviceTotal)}
              hint={t("console.dashboard.deviceFoot", { online: format(data.onlineDevices) })}
              icon={CircleCheckIcon}
              tone="success"
            />
            <MetricCard
              label={t("console.dashboard.availableNodes")}
              value={format(nodeList.length)}
              hint={t("console.dashboard.nodeFoot", { online: format(onlineNodes) })}
              icon={ServerIcon}
              tone="success"
            />
            <MetricCard
              label={t("console.dashboard.windowTraffic")}
              value={`${(data.monthReceivedGb + data.monthSentGb).toFixed(1)} GB`}
              hint={t("console.dashboard.trafficFoot", {
                received: data.monthReceivedGb,
                sent: data.monthSentGb,
              })}
              icon={ActivityIcon}
            />
          </div>
          <div className="grid grid-cols-1 gap-4 xl:grid-cols-[minmax(0,1.8fr)_minmax(18rem,1fr)]">
            <TrafficChart points={data.series} range={range} onRangeChange={setRange} />
            <DeviceStatusCard devices={devices} />
          </div>
          <div className="grid grid-cols-1 gap-4 xl:grid-cols-[minmax(0,1.8fr)_minmax(18rem,1fr)]">
            <Card className="min-w-0">
              <CardHeader className="flex-row items-center justify-between border-b pb-3">
                <CardTitle className="text-section">{t("console.dashboard.resourceSummary")}</CardTitle>
                <Button variant="ghost" className="text-ui" render={<Link to="/console/tunnels/create" />}>
                  {t("console.actions.createTunnel")}
                </Button>
              </CardHeader>
              <CardContent className="flex flex-col gap-3">
                {[
                  { label: t("console.dashboard.agentDevice"), count: data.deviceTotal, to: "/console/downloads" },
                  { label: t("console.dashboard.connectorLabel"), count: data.connectorTotal, to: "/console/tunnels/create" },
                  { label: t("console.dashboard.serverLabel"), count: data.serverTotal, to: "/console/nodes" },
                ].map((item) => (
                  <Link key={item.label} to={item.to} className="flex items-center justify-between rounded-md border bg-muted/30 p-3 text-table hover:bg-muted/50">
                    <span>{item.label}</span>
                    <span className="font-mono text-metric tabular-nums">{format(item.count)}</span>
                  </Link>
                ))}
                <p className="text-ui color-muted">{t("console.dashboard.consolePhaseHint")}</p>
              </CardContent>
            </Card>
            <Card className="min-w-0">
              <CardHeader className="flex-row items-center justify-between border-b pb-3">
                <CardTitle className="text-section">{t("console.dashboard.availableNodes")}</CardTitle>
                <Button variant="ghost" className="text-ui" render={<Link to="/console/nodes" />}>
                  {t("navigation.consoleNodes")}
                </Button>
              </CardHeader>
              <CardContent className="flex flex-col gap-2">
                {nodeList.slice(0, 3).map((node) => (
                  <div key={node.id} className="flex items-center justify-between gap-3 rounded-md bg-muted/40 p-3">
                    <div className="flex min-w-0 items-center gap-2">
                      <ServerIcon aria-hidden className="size-4 shrink-0 color-muted" />
                      <div className="flex min-w-0 flex-col">
                        <span className="truncate text-table font-medium">{node.name}</span>
                        <span className="text-ui color-muted">
                          {node.region
                            ? `${node.region} · ${t("console.dashboard.bandwidthCap")} ${node.bandwidthMbps} Mbps`
                            : (node.publicHost || t("console.nodes.gatewayNode"))}
                        </span>
                      </div>
                    </div>
                    <ResourceStatusBadge
                      status={
                        node.status === "online"
                          ? { tone: "success", confirmed: true, labelKey: "console.nodes.online", detailKeys: [], failures: [] }
                          : node.status === "maintenance"
                            ? { tone: "warning", confirmed: true, labelKey: "console.nodes.maintenance", detailKeys: [], failures: [] }
                            : { tone: "destructive", confirmed: true, labelKey: "console.nodes.unavailable", detailKeys: [], failures: [] }
                      }
                    />
                  </div>
                ))}
              </CardContent>
            </Card>
          </div>
        </>
      )}
    </PageLayout>
  )
}

import { InfoIcon, MapPinIcon, PlusIcon, TriangleAlertIcon } from "lucide-react"
import { Link } from "react-router"
import { useTranslation } from "react-i18next"
import { Card, CardContent } from "@/components/ui/card"
import { Button } from "@/components/ui/button"
import { Badge } from "@/components/ui/badge"
import { ResourceStatusBadge } from "@/components/base/status-badge"
import type { ConsoleNode } from "@/lib/console/types"
import { formatTimestamp, type Locale } from "@/i18n"

export function NodeCard({ node }: { node: ConsoleNode }) {
  const { t, i18n } = useTranslation()
  const locale = i18n.resolvedLanguage as Locale
  const online = node.status === "online"
  const status = online
    ? ({ tone: "success", confirmed: true, labelKey: "console.nodes.online", detailKeys: [], failures: [] } as const)
    : node.status === "maintenance"
      ? ({ tone: "warning", confirmed: true, labelKey: "console.nodes.maintenance", detailKeys: [], failures: [] } as const)
      : ({ tone: "destructive", confirmed: true, labelKey: "console.nodes.unavailable", detailKeys: [], failures: [] } as const)
  const pairs: Array<[string, string]> = [
    ...(node.portRange ? [[t("console.nodes.openPorts"), node.portRange] as [string, string]] : []),
    ...(node.bandwidthMbps > 0 ? [[t("console.nodes.bandwidth"), `${node.bandwidthMbps} Mbps`] as [string, string]] : []),
    ...(node.publicHost ? [[t("console.nodes.publicHost"), node.publicHost] as [string, string]] : []),
    ...(node.gatewayCount !== undefined
      ? [[t("console.nodes.gatewayCount"), t("console.nodes.tunnelUnit", { count: node.gatewayCount })] as [string, string]]
      : [[t("console.nodes.myTunnels"), node.status === "maintenance"
          ? t("console.nodes.tunnelUnitOffline", { count: node.tunnelCount })
          : t("console.nodes.tunnelUnit", { count: node.tunnelCount })] as [string, string]]),
    [
      t("console.nodes.lastHeartbeat"),
      node.lastHeartbeat
        ? formatTimestamp(BigInt(new Date(node.lastHeartbeat).getTime()), locale) ?? "—"
        : "—",
    ],
    [
      t("console.nodes.canCreate"),
      online
        ? t("console.nodes.canCreateYes")
        : node.status === "maintenance"
          ? t("console.nodes.canCreateNo")
          : t("console.nodes.canCreateWait"),
    ],
  ]

  return (
    <Card className="min-w-0 justify-between gap-4">
      <CardContent className="flex flex-col gap-4">
        <div className="flex items-start justify-between gap-3">
          <div className="flex min-w-0 flex-col gap-1">
            <h2 className="text-section">{node.name}</h2>
            <span className="flex items-center gap-1 text-ui color-muted">
              <MapPinIcon aria-hidden className="size-3.5" />
              {node.region || t("console.nodes.gatewayNode")}
            </span>
          </div>
          <ResourceStatusBadge status={status} />
        </div>
        {node.protocols.length > 0 && (
          <div className="flex flex-wrap gap-1.5">
            {node.protocols.map((proto) => (
              <Badge key={proto} variant="outline" className="font-mono text-ui uppercase">
                {proto}
              </Badge>
            ))}
          </div>
        )}
        <dl className="grid grid-cols-1 gap-x-4 gap-y-2.5 rounded-md bg-muted/40 p-3 sm:grid-cols-2">
          {pairs.map(([key, value]) => (
            <div key={key} className="flex items-center justify-between gap-2">
              <dt className="text-ui color-muted">{key}</dt>
              <dd
                className={
                  key === t("console.nodes.canCreate")
                    ? online
                      ? "text-ui font-medium color-success"
                      : "text-ui font-medium color-warning"
                    : "font-mono text-ui"
                }
              >
                {value}
              </dd>
            </div>
          ))}
        </dl>
        {node.note && (
          <p className="flex items-start gap-2 text-ui color-muted">
            {online ? (
              <InfoIcon aria-hidden className="mt-0.5 size-3.5 shrink-0 text-primary" />
            ) : (
              <TriangleAlertIcon aria-hidden className="mt-0.5 size-3.5 shrink-0 color-warning" />
            )}
            {node.note}
          </p>
        )}
        <div className="flex justify-end">
          <Button
            disabled={!online}
            render={online ? <Link to={`/console/tunnels/create?nodeId=${encodeURIComponent(node.id)}`} /> : undefined}
          >
            <PlusIcon data-icon="inline-start" />
            {online ? t("console.nodes.create") : t("console.nodes.pauseCreate")}
          </Button>
        </div>
      </CardContent>
    </Card>
  )
}

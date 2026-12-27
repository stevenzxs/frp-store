import { ArrowDownIcon, CircleCheckIcon, GlobeIcon, HardDriveIcon, InfoIcon, ServerIcon } from "lucide-react"
import { useTranslation } from "react-i18next"
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card"
import { Badge } from "@/components/ui/badge"
import type { ConsoleDevice, ConsoleDomain, ConsoleNode } from "@/lib/console/types"
import { protocolLabels, type ConsoleTunnelDraft } from "@/lib/console/draft"
import { formatBandwidthLimit, formatQuotaLimit } from "@/lib/traffic-quota"

export function TunnelSummary({
  draft,
  node,
  domain,
  device,
  cycleDays = 30,
}: {
  draft: ConsoleTunnelDraft
  node?: ConsoleNode
  domain?: ConsoleDomain
  device?: ConsoleDevice
  cycleDays?: number
}) {
  const { t } = useTranslation()
  const proto = protocolLabels[draft.protocol]
  const isWeb = draft.protocol === "http" || draft.protocol === "https"
  const address =
    isWeb
      ? domain?.hostname ?? "example.com"
      : `${node?.publicHost ?? "node.example.com"}:${draft.assignPort === "manual" ? draft.remotePort || "…" : "auto"}`
  const listenPort = draft.protocol === "https" ? "443" : draft.protocol === "http" ? "80" : draft.assignPort === "manual" ? draft.remotePort || "…" : "auto"
  const steps = [
    { icon: GlobeIcon, title: t("console.create.internetUser"), sub: isWeb ? `${draft.protocol}://${address}` : `${draft.protocol.toUpperCase()} ${address}` },
    { icon: ServerIcon, title: node?.name ?? t("console.create.nodeLabel"), sub: t("console.create.listenForwardPort", { port: listenPort, protocol: proto }) },
    {
      icon: HardDriveIcon,
      title: device?.name ?? t("console.create.deviceLabel"),
      sub: `${draft.localAddress || "127.0.0.1"} : ${draft.localPort || "…"}`,
    },
  ]
  const checks = [
    draft.protocol === "tcp" || draft.protocol === "udp" || !!domain,
    draft.protocol === "tcp" || draft.protocol === "udp" || domain?.dnsStatus === "matched",
    !!device?.online,
  ]

  return (
    <div className="flex min-w-0 flex-col gap-4">
      <Card>
        <CardHeader className="flex-row items-center justify-between border-b pb-3">
          <CardTitle className="text-section">{t("console.create.summary")}</CardTitle>
          <Badge variant="outline" className="text-ui">{proto}</Badge>
        </CardHeader>
        <CardContent className="flex flex-col gap-4">
          <span className="font-mono text-section text-primary wrap-anywhere">{address}</span>
          <div className="flex flex-col gap-2 rounded-md bg-muted/40 p-3">
            {steps.map((step, index) => (
              <div key={step.title}>
                <div className="flex items-center gap-3 rounded-md border bg-card p-2.5">
                  <step.icon aria-hidden className="size-4 shrink-0 text-primary" />
                  <div className="flex min-w-0 flex-col">
                    <span className="truncate text-ui font-medium">{step.title}</span>
                    <span className="truncate font-mono text-ui color-muted">{step.sub}</span>
                  </div>
                </div>
                {index < 2 && <ArrowDownIcon aria-hidden className="mx-auto my-1 size-3.5 color-muted" />}
              </div>
            ))}
          </div>
          <dl className="flex flex-col gap-2 text-table">
            <div className="flex justify-between gap-2">
              <dt className="text-ui color-muted">{t("console.create.keyProtocol")}</dt>
              <dd>{proto} {draft.protocol === "https" ? "(TLS)" : ""}</dd>
            </div>
            <div className="flex justify-between gap-2">
              <dt className="text-ui color-muted">{t("console.create.keyDevice")}</dt>
              <dd>{device?.name ?? "—"}</dd>
            </div>
            <div className="flex justify-between gap-2">
              <dt className="text-ui color-muted">{t("console.create.keyTarget")}</dt>
              <dd className="font-mono text-ui">{draft.localAddress}:{draft.localPort}</dd>
            </div>
            <div className="flex justify-between gap-2">
              <dt className="text-ui color-muted">{t("console.create.keyDispatch")}</dt>
              <dd>{t("console.create.dispatchAsync")}</dd>
            </div>
            <div className="flex justify-between gap-2">
              <dt className="text-ui color-muted">{t("console.create.keyBandwidth")}</dt>
              <dd>{formatBandwidthLimit(draft.bandwidthLimitMbps, t)}</dd>
            </div>
            <div className="flex justify-between gap-2">
              <dt className="text-ui color-muted">{t("console.create.keyQuota")}</dt>
              <dd>
                {formatQuotaLimit(
                  draft.quotaBytes,
                  draft.quotaBytes <= 0,
                  cycleDays,
                  t
                )}
              </dd>
            </div>
          </dl>
        </CardContent>
      </Card>
      <Card>
        <CardHeader className="border-b pb-3">
          <CardTitle className="text-section">{t("console.create.prechecks")}</CardTitle>
        </CardHeader>
        <CardContent className="flex flex-col gap-3">
          {[
            t("console.create.checkDomain"),
            t("console.create.checkDns"),
            device?.online ? t("console.create.checkDevice") : t("console.create.checkDeviceOffline"),
          ].map((label, index) => (
            <div key={label} className="flex items-start gap-2">
              <CircleCheckIcon
                aria-hidden
                className={checks[index] ? "mt-0.5 size-4 shrink-0 color-success" : "mt-0.5 size-4 shrink-0 color-warning"}
              />
              <span className="text-ui">{label}</span>
            </div>
          ))}
          <div className="flex items-start gap-2 rounded-md bg-amber-500/10 p-3 text-ui">
            <InfoIcon aria-hidden className="mt-0.5 size-3.5 shrink-0 color-warning" />
            <p>{t("console.create.asyncNote")}</p>
          </div>
        </CardContent>
      </Card>
    </div>
  )
}

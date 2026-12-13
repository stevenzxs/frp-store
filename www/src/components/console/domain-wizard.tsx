import { LockIcon, SearchIcon, ShieldCheckIcon } from "lucide-react"
import { useTranslation } from "react-i18next"
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card"
import { Button } from "@/components/ui/button"
import { CopyButton } from "@/components/base/copy-button"
import { StatusBadge } from "@/components/base/status-badge"
import { buildTxtChallenge, resolveDomainCheckNodeId, resolveDomainTarget } from "@/lib/console/domain"
import type { ConsoleDomain } from "@/lib/console/types"
import { formatTimestamp, type Locale } from "@/i18n"
import {
  useConsoleNodes,
  useConsoleTunnels,
} from "@/lib/console/query"

const verifyLabelKeys = {
  verified: "console.domains.verify.verified",
  pending: "console.domains.verify.pending",
  failed: "console.domains.verify.failed",
} as const

export function DomainWizard({
  domain,
  verifying,
  checkingDns,
  onVerify,
  onCheckDns,
}: {
  domain?: ConsoleDomain
  verifying?: boolean
  checkingDns?: boolean
  onVerify: () => void
  onCheckDns: (nodeId?: string) => void
}) {
  const { t, i18n } = useTranslation()
  const locale = i18n.resolvedLanguage as Locale
  const nodes = useConsoleNodes()
  const tunnels = useConsoleTunnels()
  const boundTunnel = domain?.boundTunnelId
    ? tunnels.data?.rows.find((tunnel) => tunnel.id === domain.boundTunnelId)
    : undefined
  const targetNode = resolveDomainTarget(nodes.data ?? [], boundTunnel)
  const targetHost = targetNode?.publicHost
  const checkNodeId = resolveDomainCheckNodeId(nodes.data ?? [], boundTunnel)
  const resolvingTarget =
    nodes.isPending || (!!domain?.boundTunnelId && tunnels.isPending)

  if (!domain) {
    return (
      <Card>
        <CardContent className="py-10 text-center text-ui color-muted">
          {t("console.domains.selectEmpty")}
        </CardContent>
      </Card>
    )
  }
  const challenge = buildTxtChallenge(domain.hostname, domain.txtToken)
  const sub = domain.hostname.split(".")[0]
  const verified = domain.verifyStatus === "verified"
  const expiresMs = new Date(domain.expiresAt).getTime()
  const expires =
    (Number.isFinite(expiresMs) &&
      formatTimestamp(BigInt(expiresMs), locale)) ||
    "—"

  return (
    <Card className="min-w-0">
      <CardHeader className="flex-row items-start justify-between gap-2 border-b pb-3">
        <div className="flex min-w-0 flex-col gap-0.5">
          <CardTitle className="text-section">{t("console.domains.wizardTitle")}</CardTitle>
          <span className="truncate font-mono text-table text-primary">{domain.hostname}</span>
        </div>
        <StatusBadge tone={verified ? "success" : domain.verifyStatus === "failed" ? "destructive" : "warning"} confirmed={verified || domain.verifyStatus === "failed"}>
          {t(verifyLabelKeys[domain.verifyStatus])}
        </StatusBadge>
      </CardHeader>
      <CardContent className="flex flex-col gap-4">
        <section className="flex flex-col gap-3 rounded-md border bg-muted/30 p-4">
          <h3 className="text-section">{t("console.domains.step1")}</h3>
          {[
            { label: t("console.domains.txtHost"), value: challenge.host },
            { label: t("console.domains.txtValue"), value: challenge.value },
          ].map((row) => (
            <div key={row.label} className="flex items-center justify-between gap-3 rounded-md border bg-card px-3 py-2">
              <div className="flex min-w-0 items-center gap-3">
                <span className="shrink-0 text-ui color-muted">{row.label}</span>
                <span className="truncate font-mono text-ui">{row.value}</span>
              </div>
              <CopyButton value={row.value} label={t("console.actions.copy")} />
            </div>
          ))}
          <div className="flex flex-wrap items-center justify-between gap-2">
            <span className="text-ui color-warning">
              {t("console.domains.expires", { time: expires })}
              {domain.lastCheckedAt && ` · ${t("console.domains.checkedPrefix")}: ${domain.lastErrorKey ? t(domain.lastErrorKey) : t("console.domains.verify.verified")}`}
            </span>
            <Button disabled={verifying || verified} onClick={onVerify}>
              <ShieldCheckIcon data-icon="inline-start" />
              {t("console.actions.verify")}
            </Button>
          </div>
        </section>
        <section className="flex flex-col gap-3 rounded-md border p-4">
          <div className="flex items-center justify-between gap-2">
            <h3 className="text-section">{t("console.domains.step2")}</h3>
            <span className="text-ui color-muted">{t("console.domains.step2Optional")}</span>
          </div>
          <div className="flex flex-wrap items-center justify-between gap-2 rounded-md border bg-muted/30 px-3 py-2">
            <span className="font-mono text-ui color-muted">CNAME {sub} →</span>
            {targetHost ? (
              <span className="flex items-center gap-2 font-mono text-ui text-primary">
                {targetHost}
                <CopyButton
                  value={targetHost}
                  label={t("console.actions.copy")}
                />
              </span>
            ) : (
              <span className="text-ui color-muted">
                {resolvingTarget
                  ? t("common.loading")
                  : t("console.domains.noPublicHost")}
              </span>
            )}
          </div>
          <div className="flex flex-wrap items-center justify-between gap-2">
            <span className="text-ui color-muted">{domain.lastErrorKey ? t(domain.lastErrorKey) : t("console.domains.dnsOnlyCheck")}</span>
            <Button
              variant="outline"
              disabled={checkingDns || (!resolvingTarget && !targetHost)}
              onClick={() => onCheckDns(checkNodeId)}
            >
              <SearchIcon data-icon="inline-start" />
              {t("console.actions.checkDns")}
            </Button>
          </div>
        </section>
        <div className="flex items-start gap-2 rounded-md bg-primary/5 p-3 text-ui color-muted">
          <LockIcon aria-hidden className="mt-0.5 size-4 shrink-0 text-primary" />
          <p>{t("console.domains.httpsNotice")}</p>
        </div>
      </CardContent>
    </Card>
  )
}

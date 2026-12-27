import { useState } from "react"
import { useSearchParams } from "react-router"
import { useTranslation } from "react-i18next"
import {
  ArrowDownIcon,
  GlobeIcon,
  HardDriveIcon,
  SaveIcon,
  ServerIcon,
} from "lucide-react"
import { PageLayout } from "@/components/base/page-layout"
import { DetailPageState } from "@/components/base/detail-page-state"
import { FormInput } from "@/components/base/form-input"
import { RequestError } from "@/components/base/request-error"
import { ResourceStatusBadge } from "@/components/base/status-badge"
import { CopyButton } from "@/components/base/copy-button"
import { ScrollableTabsList } from "@/components/base/scrollable-tabs-list"
import { Button } from "@/components/ui/button"
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card"
import { Skeleton } from "@/components/ui/skeleton"
import { Tabs, TabsContent, TabsList, TabsTrigger } from "@/components/ui/tabs"
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from "@/components/ui/table"
import { getConsoleTunnelStatus } from "@/lib/console/status"
import { isValidLocalAddress, isValidPort } from "@/lib/console/draft"
import {
  useConsoleRecords,
  useConsoleTunnel,
  useUpdateTunnelTarget,
} from "@/lib/console/query"
import { getReturnPath, type ReturnTarget } from "@/lib/return-path"
import type { ConsoleTunnel } from "@/lib/console/types"
import { formatTimestamp, type Locale } from "@/i18n"
import { notifyFailure, notifySuccess } from "@/lib/notify"
import { useMountedRef } from "@/hooks/use-mounted-ref"
import { useTunnelPlans } from "@/lib/query/platform"
import { quotaCycleDays, formatBandwidthLimit, formatQuotaLimit } from "@/lib/traffic-quota"
import {
  TunnelQuotaCard,
  TunnelTrafficPackageDialog,
} from "@/components/console/tunnel-traffic"

export function ConsoleTunnelDetailPage() {
  const { t } = useTranslation()
  const [params, setParams] = useSearchParams()
  const id = params.get("id") ?? ""
  const tab = params.get("tab") ?? "overview"
  const back: ReturnTarget = {
    to: params.get("returnTo")
      ? getReturnPath(params.get("returnTo"))
      : "/console/tunnels",
    crumbKey: "console.detail.back",
    backKey: "console.detail.back",
  }
  const tunnelQuery = useConsoleTunnel(id)
  const recordsQuery = useConsoleRecords(id)

  return (
    <DetailPageState
      id={id}
      title={t("console.detail.title")}
      entity={t("navigation.consoleTunnels")}
      back={back}
      missingIdText={t("console.detail.missingId")}
      query={{
        data: tunnelQuery.data,
        error: tunnelQuery.error,
        refetch: tunnelQuery.refetch,
      }}
    >
      {(tunnel) => (
        <PageLayout title={tunnel.name} back={back}>
          <TunnelDetailBody
            key={tunnel.id}
            tunnel={tunnel}
            tab={tab}
            onTabChange={(value) =>
              setParams(
                (prev) => {
                  const next = new URLSearchParams(prev)
                  if (value === "overview") next.delete("tab")
                  else next.set("tab", value)
                  return next
                },
                { replace: true }
              )
            }
            records={recordsQuery.data ?? []}
            recordsPending={recordsQuery.isPending}
          />
        </PageLayout>
      )}
    </DetailPageState>
  )
}

function TunnelDetailBody({
  tunnel,
  tab,
  onTabChange,
  records,
  recordsPending,
}: {
  tunnel: ConsoleTunnel
  tab: string
  onTabChange: (tab: string) => void
  records: ReturnType<typeof useConsoleRecords>["data"]
  recordsPending: boolean
}) {
  const { t, i18n } = useTranslation()
  const locale = i18n.resolvedLanguage as Locale
  const updateMutation = useUpdateTunnelTarget()
  const plansQuery = useTunnelPlans()
  const cycleDays = quotaCycleDays(plansQuery.data)
  const [purchaseOpen, setPurchaseOpen] = useState(false)
  const [address, setAddress] = useState(tunnel.localAddress)
  const [port, setPort] = useState(String(tunnel.localPort))
  const [fieldErrors, setFieldErrors] = useState<{
    address?: string
    port?: string
  }>({})
  const [saveError, setSaveError] = useState<unknown>()
  const mountedRef = useMountedRef()

  async function saveTarget() {
    const nextErrors: typeof fieldErrors = {}
    if (!isValidLocalAddress(address))
      nextErrors.address = t("console.validation.addressInvalid")
    if (!isValidPort(port))
      nextErrors.port = t("console.validation.portInvalid")
    setFieldErrors(nextErrors)
    if (Object.keys(nextErrors).length > 0) return
    setSaveError(undefined)
    try {
      await updateMutation.mutateAsync({
        id: tunnel.id,
        expectedVersion: tunnel.version,
        localAddress: address.trim(),
        localPort: Number(port),
      })
      if (!mountedRef.current) return
      notifySuccess(t("console.detail.saved"))
    } catch (error) {
      if (!mountedRef.current) {
        notifyFailure(error, t)
        return
      }
      setSaveError(error)
    }
  }

  return (
    <div className="flex min-w-0 flex-col gap-4">
      <Tabs value={tab} onValueChange={onTabChange}>
        <ScrollableTabsList>
          <TabsList>
            <TabsTrigger value="overview" className="text-ui">
              {t("console.detail.tabs.overview")}
            </TabsTrigger>
            <TabsTrigger value="config" className="text-ui">
              {t("console.detail.tabs.config")}
            </TabsTrigger>
            <TabsTrigger value="records" className="text-ui">
              {t("console.detail.tabs.records")}
            </TabsTrigger>
          </TabsList>
        </ScrollableTabsList>
        <TabsContent
          value="overview"
          className="flex flex-col gap-4 pt-4"
        >
          <div className="grid grid-cols-1 items-start gap-4 xl:grid-cols-[minmax(0,1.5fr)_minmax(18rem,1fr)]">
            <Card>
              <CardHeader className="flex-row items-center justify-between border-b pb-3">
                <CardTitle className="text-section">
                  {t("console.detail.connectedPath")}
                </CardTitle>
                <div className="flex flex-wrap items-center justify-end gap-2">
                  {tunnel.stopped && (
                    <span className="text-ui color-muted">
                      {t("quota.manualStopped")}
                    </span>
                  )}
                  <ResourceStatusBadge
                    status={getConsoleTunnelStatus({
                      statusKind: tunnel.statusKind,
                      quotaBlocked: tunnel.quotaBlocked,
                    })}
                  />
                </div>
              </CardHeader>
              <CardContent className="flex flex-col gap-3">
                {[
                  {
                    icon: GlobeIcon,
                    title: t("console.create.internetUser"),
                    value: tunnel.publicUrl,
                  },
                  {
                    icon: ServerIcon,
                    title: tunnel.nodeName,
                    value: tunnel.protocol.toUpperCase(),
                  },
                  {
                    icon: HardDriveIcon,
                    title: tunnel.deviceName,
                    value: `${tunnel.localAddress}:${tunnel.localPort}`,
                  },
                ].map((step, index) => (
                  <div key={step.title}>
                    <div className="flex items-center gap-3 rounded-md border bg-muted/20 p-3">
                      <step.icon
                        aria-hidden
                        className="size-4 shrink-0 text-primary"
                      />
                      <div className="flex min-w-0 flex-1 flex-col">
                        <span className="text-ui color-muted">
                          {step.title}
                        </span>
                        <span className="text-table font-mono wrap-anywhere">
                          {step.value}
                        </span>
                      </div>
                      {index === 0 && (
                        <CopyButton
                          value={tunnel.publicUrl}
                          label={t("console.actions.copy")}
                        />
                      )}
                    </div>
                    {index < 2 && (
                      <ArrowDownIcon
                        aria-hidden
                        className="mx-auto my-1 size-4 color-muted"
                      />
                    )}
                  </div>
                ))}
              </CardContent>
            </Card>
            <Card>
              <CardHeader className="border-b pb-3">
                <CardTitle className="text-section">
                  {t("console.create.summary")}
                </CardTitle>
              </CardHeader>
              <CardContent>
                <dl className="flex flex-col gap-3 text-table">
                  {[
                    [
                      t("console.create.protocolLabel"),
                      tunnel.protocol.toUpperCase(),
                    ],
                    [t("console.detail.configVersion"), `v${tunnel.version}`],
                    [
                      t("console.detail.runningVersion"),
                      tunnel.runningVersion ? `v${tunnel.runningVersion}` : "—",
                    ],
                    [t("console.tunnels.columns.node"), tunnel.nodeName],
                    [t("console.tunnels.columns.device"), tunnel.deviceName],
                    [
                      t("quota.bandwidthLimit"),
                      formatBandwidthLimit(tunnel.bandwidthLimitMbps, t),
                    ],
                    [
                      t("quota.quotaLimit"),
                      formatQuotaLimit(
                        tunnel.quotaBytes,
                        tunnel.quotaUnlimited,
                        cycleDays,
                        t
                      ),
                    ],
                  ].map(([label, value]) => (
                    <div
                      key={label}
                      className="flex items-start justify-between gap-3"
                    >
                      <dt className="text-ui color-muted">{label}</dt>
                      <dd className="text-right">{value}</dd>
                    </div>
                  ))}
                </dl>
              </CardContent>
            </Card>
          </div>
          <TunnelQuotaCard
            tunnel={tunnel}
            cycleDays={cycleDays}
            onPurchase={() => setPurchaseOpen(true)}
          />
        </TabsContent>
        <TabsContent value="config" className="pt-4">
          <Card className="max-w-2xl">
            <CardHeader className="border-b pb-3">
              <CardTitle className="text-section">
                {t("console.detail.localTarget")}
              </CardTitle>
            </CardHeader>
            <CardContent className="flex flex-col gap-4">
              {!!saveError && <RequestError error={saveError} />}
              <FormInput
                label={t("console.create.localAddress")}
                value={address}
                error={fieldErrors.address}
                onChange={(e) => setAddress(e.target.value)}
                className="font-mono"
              />
              <FormInput
                label={t("console.create.localPort")}
                value={port}
                inputMode="numeric"
                error={fieldErrors.port}
                onChange={(e) => setPort(e.target.value)}
                className="font-mono"
              />
              <div>
                <Button
                  disabled={updateMutation.isPending}
                  onClick={() => void saveTarget()}
                >
                  <SaveIcon data-icon="inline-start" />
                  {t("console.detail.saveTarget")}
                </Button>
              </div>
            </CardContent>
          </Card>
        </TabsContent>
        <TabsContent value="records" className="pt-4">
          <Card className="min-w-0">
            <CardContent className="p-0">
              {recordsPending ? (
                <Skeleton className="h-40 w-full" />
              ) : (
                <Table>
                  <TableHeader>
                    <TableRow>
                      <TableHead className="text-ui">
                        {t("console.detail.recordTime")}
                      </TableHead>
                      <TableHead className="text-ui">
                        {t("console.detail.recordAction")}
                      </TableHead>
                      <TableHead className="text-ui">
                        {t("console.detail.recordResult")}
                      </TableHead>
                      <TableHead className="text-ui">
                        {t("console.detail.recordDetail")}
                      </TableHead>
                    </TableRow>
                  </TableHeader>
                  <TableBody>
                    {(records ?? []).map((record) => (
                      <TableRow key={record.id}>
                        <TableCell className="text-ui font-mono tabular-nums">
                          {formatTimestamp(
                            BigInt(new Date(record.time).getTime()),
                            locale
                          ) ?? "—"}
                        </TableCell>
                        <TableCell className="text-table">
                          {t(record.actionKey)}
                        </TableCell>
                        <TableCell>
                          <ResourceStatusBadge
                            status={
                              record.result === "success"
                                ? {
                                    tone: "success",
                                    confirmed: true,
                                    labelKey: "console.detail.resultSuccess",
                                    detailKeys: [],
                                    failures: [],
                                  }
                                : record.result === "failed"
                                  ? {
                                      tone: "destructive",
                                      confirmed: true,
                                      labelKey: "console.detail.resultFailed",
                                      detailKeys: [],
                                      failures: [],
                                    }
                                  : {
                                      tone: "warning",
                                      confirmed: false,
                                      labelKey: "console.detail.resultPending",
                                      detailKeys: [],
                                      failures: [],
                                    }
                            }
                          />
                        </TableCell>
                        <TableCell className="text-table">
                          {record.detailKey
                            ? t(
                                record.detailKey,
                                record.detail
                                  ? { detail: record.detail }
                                  : undefined
                              )
                            : record.detail}
                        </TableCell>
                      </TableRow>
                    ))}
                  </TableBody>
                </Table>
              )}
            </CardContent>
          </Card>
        </TabsContent>
      </Tabs>
      {purchaseOpen && (
        <TunnelTrafficPackageDialog
          key={tunnel.id}
          tunnel={tunnel}
          open
          onOpenChange={setPurchaseOpen}
        />
      )}
    </div>
  )
}

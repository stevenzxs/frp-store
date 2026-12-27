import { useMemo, useState } from "react"
import { useTranslation } from "react-i18next"
import {
  CircleIcon,
  ShoppingCartIcon,
  TriangleAlertIcon,
} from "lucide-react"
import { Button } from "@/components/ui/button"
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card"
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog"
import { Skeleton } from "@/components/ui/skeleton"
import { Spinner } from "@/components/ui/spinner"
import {
  InformationField,
  InformationFields,
} from "@/components/base/basic-information"
import { BarProgress } from "@/components/base/bar-progress"
import { RequestError } from "@/components/base/request-error"
import { useTunnelPlans } from "@/lib/query/platform"
import { usePurchaseTrafficPackage } from "@/lib/console/query"
import { notifySuccess } from "@/lib/notify"
import {
  formatBandwidthLimit,
  formatQuotaBytes,
  formatQuotaLimit,
  formatQuotaTime,
  quotaStatusText,
  quotaUsagePercent,
  tunnelPackageOptions,
} from "@/lib/traffic-quota"
import type { ConsoleTunnel } from "@/lib/console/types"
import type { Locale } from "@/i18n"
import { cn } from "@/lib/utils"

export function TunnelQuotaCell({
  tunnel,
  cycleDays,
}: {
  tunnel: ConsoleTunnel
  cycleDays: number
}) {
  const { t, i18n } = useTranslation()
  const locale = i18n.resolvedLanguage as Locale
  const unlimited = tunnel.quotaUnlimited || tunnel.quotaBytes <= 0
  const percent = quotaUsagePercent({
    quotaBytes: tunnel.quotaBytes,
    usedBytes: tunnel.quotaCycleUsedOutBytes,
    remainingBytes: tunnel.quotaRemainingBytes,
  })
  const used = formatQuotaBytes(tunnel.quotaCycleUsedOutBytes)
  const remaining = formatQuotaBytes(tunnel.quotaRemainingBytes)
  return (
    <div className="flex min-w-52 flex-col gap-1.5 whitespace-normal">
      <div className="flex flex-wrap items-center gap-x-2 text-table">
        <span>{formatBandwidthLimit(tunnel.bandwidthLimitMbps, t)}</span>
        <span className="color-muted">·</span>
        <span>{formatQuotaLimit(tunnel.quotaBytes, unlimited, cycleDays, t)}</span>
      </div>
      {!unlimited && (
        <>
          <BarProgress
            percent={percent}
            label={t("quota.progressLabel", { used, remaining })}
          />
          <span className="text-ui tabular-nums">
            {t("quota.usedOut")} {used} · {t("quota.remaining")} {remaining}
          </span>
        </>
      )}
      <span className="text-ui color-muted tabular-nums">
        {t("quota.packageBalance")} {formatQuotaBytes(tunnel.packageBalanceBytes)}
      </span>
      {!unlimited && tunnel.quotaCycleEndsAt > 0 && (
        <span className="text-ui color-muted">
          {t("quota.cycleResetAt", {
            time: formatQuotaTime(tunnel.quotaCycleEndsAt, locale),
          })}
        </span>
      )}
    </div>
  )
}

export function TunnelQuotaCard({
  tunnel,
  cycleDays,
  onPurchase,
}: {
  tunnel: ConsoleTunnel
  cycleDays: number
  onPurchase: () => void
}) {
  const { t, i18n } = useTranslation()
  const locale = i18n.resolvedLanguage as Locale
  const unlimited = tunnel.quotaUnlimited || tunnel.quotaBytes <= 0
  const percent = quotaUsagePercent({
    quotaBytes: tunnel.quotaBytes,
    usedBytes: tunnel.quotaCycleUsedOutBytes,
    remainingBytes: tunnel.quotaRemainingBytes,
  })
  const used = formatQuotaBytes(tunnel.quotaCycleUsedOutBytes)
  const remaining = formatQuotaBytes(tunnel.quotaRemainingBytes)
  const resetTime = formatQuotaTime(tunnel.quotaCycleEndsAt, locale)
  const cycleRange =
    !unlimited &&
    tunnel.quotaCycleStartedAt > 0 &&
    tunnel.quotaCycleEndsAt > 0
      ? t("quota.cycleRange", {
          start: formatQuotaTime(tunnel.quotaCycleStartedAt, locale),
          end: formatQuotaTime(tunnel.quotaCycleEndsAt, locale),
        })
      : "—"
  return (
    <Card className="min-w-0">
      <CardHeader className="flex-row flex-wrap items-center justify-between gap-2 border-b pb-3">
        <CardTitle className="text-section">{t("quota.quotaTitle")}</CardTitle>
        <Button
          variant={tunnel.quotaBlocked ? "default" : "outline"}
          onClick={onPurchase}
        >
          <ShoppingCartIcon data-icon="inline-start" />
          {t("quota.purchase")}
        </Button>
      </CardHeader>
      <CardContent className="flex flex-col gap-4">
        {tunnel.quotaBlocked && (
          <div
            role="alert"
            className="flex items-start gap-2 rounded-md border border-destructive/40 bg-destructive/5 p-3"
          >
            <TriangleAlertIcon
              aria-hidden
              className="mt-0.5 size-4 shrink-0 color-destructive"
            />
            <div className="flex min-w-0 flex-col gap-1">
              <p className="text-table font-medium color-destructive">
                {t("quota.quotaBlockedTitle")}
              </p>
              <p className="text-ui color-muted">
                {t("quota.quotaBlockedResetHint", { time: resetTime })}
              </p>
              {tunnel.stopped && (
                <p className="text-ui color-muted">
                  {t("quota.quotaBlockedManualHint")}
                </p>
              )}
            </div>
          </div>
        )}
        {!unlimited && (
          <div className="flex flex-col gap-1.5">
            <BarProgress
              percent={percent}
              label={t("quota.progressLabel", { used, remaining })}
            />
            <div className="flex flex-wrap justify-between gap-x-3 gap-y-1 text-ui tabular-nums">
              <span>
                {t("quota.usedOut")} {used}
              </span>
              <span>
                {t("quota.remaining")} {remaining}
              </span>
            </div>
          </div>
        )}
        <InformationFields>
          <InformationField label={t("quota.bandwidthLimit")}>
            {formatBandwidthLimit(tunnel.bandwidthLimitMbps, t)}
          </InformationField>
          <InformationField label={t("quota.quotaLimit")}>
            {formatQuotaLimit(tunnel.quotaBytes, unlimited, cycleDays, t)}
          </InformationField>
          <InformationField label={t("quota.usedOut")}>
            {unlimited ? "—" : used}
          </InformationField>
          <InformationField label={t("quota.remaining")}>
            {unlimited ? t("quota.unlimitedTraffic") : remaining}
          </InformationField>
          <InformationField label={t("quota.packageBalance")}>
            {formatQuotaBytes(tunnel.packageBalanceBytes)}
          </InformationField>
          <InformationField label={t("quota.cycle")}>
            {unlimited ? "—" : cycleRange}
          </InformationField>
          {!unlimited && tunnel.quotaCycleEndsAt > 0 && (
            <InformationField label={t("quota.nextReset")}>
              {resetTime}
            </InformationField>
          )}
          <InformationField label={t("quota.status")}>
            {quotaStatusText(tunnel, t)}
          </InformationField>
        </InformationFields>
      </CardContent>
    </Card>
  )
}

export function TunnelTrafficPackageDialog({
  tunnel,
  open,
  onOpenChange,
}: {
  tunnel: ConsoleTunnel
  open: boolean
  onOpenChange: (open: boolean) => void
}) {
  const { t, i18n } = useTranslation()
  const locale = i18n.resolvedLanguage as Locale
  const plans = useTunnelPlans()
  const mutation = usePurchaseTrafficPackage()
  const packages = useMemo(
    () => tunnelPackageOptions(plans.data, t),
    [plans.data, t]
  )
  const [selectedId, setSelectedId] = useState("")
  const [submitError, setSubmitError] = useState<unknown>()
  const selected =
    packages.find((item) => item.id === selectedId) ?? packages[0]
  const pending = mutation.isPending

  async function submit() {
    if (!tunnel || !selected || pending) return
    setSubmitError(undefined)
    try {
      const result = await mutation.mutateAsync({
        tunnelId: tunnel.id,
        packageId: selected.id,
        packageBytes: selected.bytes,
      })
      notifySuccess(result.message || t("quota.purchaseSuccess"))
      onOpenChange(false)
    } catch (error) {
      setSubmitError(error)
    }
  }

  return (
    <Dialog
      open={open}
      onOpenChange={(next) => {
        if (!pending) onOpenChange(next)
      }}
    >
      <DialogContent className="sm:max-w-md">
        <DialogHeader>
          <DialogTitle className="text-section">
            {t("quota.purchaseTitle", { name: tunnel.name })}
          </DialogTitle>
          <DialogDescription className="text-ui">
            {t("quota.purchaseDescription")}
          </DialogDescription>
        </DialogHeader>
        {plans.isPending ? (
          <Skeleton className="h-28 w-full" />
        ) : plans.error ? (
          <RequestError
            error={plans.error}
            onRetry={() => void plans.refetch()}
          />
        ) : packages.length === 0 ? (
          <p className="text-ui color-muted">{t("quota.purchaseNoOptions")}</p>
        ) : (
          <div className="flex flex-col gap-2">
            <span className="text-ui color-muted">
              {t("quota.purchaseSelect")}
            </span>
            <div
              role="radiogroup"
              aria-label={t("quota.purchaseSelect")}
              className="grid grid-cols-2 gap-2"
            >
              {packages.map((item) => {
                const checked = selected?.id === item.id
                return (
                  <button
                    key={item.id}
                    type="button"
                    role="radio"
                    aria-checked={checked}
                    disabled={pending}
                    onClick={() => setSelectedId(item.id)}
                    className={cn(
                      "flex items-center justify-between gap-2 rounded-md border p-3 text-left text-table transition-colors",
                      checked
                        ? "border-primary bg-primary/5 text-primary"
                        : "border-border hover:bg-muted/40",
                      pending && "cursor-not-allowed opacity-60"
                    )}
                  >
                    <span>{item.label}</span>
                    <CircleIcon
                      aria-hidden
                      className={cn(
                        "size-4 shrink-0",
                        checked ? "fill-primary text-primary" : "color-muted"
                      )}
                    />
                  </button>
                )
              })}
            </div>
            {tunnel.quotaCycleEndsAt > 0 && !tunnel.quotaUnlimited && (
              <p className="text-ui color-muted">
                {t("quota.cycleResetAt", {
                  time: formatQuotaTime(tunnel.quotaCycleEndsAt, locale),
                })}
              </p>
            )}
          </div>
        )}
        {submitError != null && <RequestError error={submitError} />}
        <DialogFooter>
          <Button
            type="button"
            variant="outline"
            disabled={pending}
            onClick={() => onOpenChange(false)}
          >
            {t("common.actions.cancel")}
          </Button>
          <Button
            type="button"
            disabled={pending || !selected}
            onClick={() => void submit()}
          >
            {pending ? (
              <Spinner data-icon="inline-start" />
            ) : (
              <ShoppingCartIcon data-icon="inline-start" />
            )}
            {pending ? t("quota.purchasePending") : t("quota.purchaseSubmit")}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}

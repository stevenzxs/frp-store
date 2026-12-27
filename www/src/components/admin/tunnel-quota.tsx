import { useMemo, useState } from "react"
import type { FormEvent } from "react"
import { useTranslation } from "react-i18next"
import { CircleIcon, GiftIcon, SaveIcon } from "lucide-react"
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
  FieldDescription,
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
import { Skeleton } from "@/components/ui/skeleton"
import { Spinner } from "@/components/ui/spinner"
import { BarProgress } from "@/components/base/bar-progress"
import { RequestError } from "@/components/base/request-error"
import { StatusBadge } from "@/components/base/status-badge"
import { AdminTunnelStatusBadge } from "./admin-status"
import { useAdminTunnelMutations } from "@/lib/query/admin"
import { useTunnelPlans } from "@/lib/query/platform"
import type { AdminTunnelItem } from "@/lib/api/admin"
import { notifySuccess } from "@/lib/notify"
import { isValidLocalAddress, isValidPort } from "@/lib/console/draft"
import {
  formatBandwidthLimit,
  formatQuotaBytes,
  formatQuotaLimit,
  formatQuotaTime,
  quotaCycleDays,
  quotaUsagePercent,
  tunnelBandwidthOptions,
  tunnelPackageOptions,
  tunnelQuotaOptions,
} from "@/lib/traffic-quota"
import type { Locale } from "@/i18n"
import { cn } from "@/lib/utils"

export function AdminTunnelStatusCell({
  tunnel,
}: {
  tunnel: AdminTunnelItem
}) {
  const { t } = useTranslation()
  return (
    <div className="flex flex-col items-start gap-1">
      <AdminTunnelStatusBadge status={tunnel.status} />
      {(tunnel.quotaBlocked || tunnel.stopped) && (
        <div className="flex flex-wrap items-center gap-1">
          {tunnel.quotaBlocked && (
            <StatusBadge tone="destructive">
              {t("quota.quotaBlockedBadge")}
            </StatusBadge>
          )}
          {tunnel.stopped && (
            <StatusBadge tone="neutral">{t("quota.manualStopped")}</StatusBadge>
          )}
        </div>
      )}
    </div>
  )
}

export function AdminTunnelQuotaCell({
  tunnel,
  cycleDays,
}: {
  tunnel: AdminTunnelItem
  cycleDays: number
}) {
  const { t, i18n } = useTranslation()
  const locale = i18n.resolvedLanguage as Locale
  const unlimited = tunnel.quotaUnlimited || tunnel.quotaBytes <= 0n
  const percent = quotaUsagePercent({
    quotaBytes: tunnel.quotaBytes,
    usedBytes: tunnel.quotaCycleUsedOutBytes,
    remainingBytes: tunnel.quotaRemainingBytes,
  })
  const used = formatQuotaBytes(tunnel.quotaCycleUsedOutBytes)
  const remaining = formatQuotaBytes(tunnel.quotaRemainingBytes)
  return (
    <div className="flex min-w-52 flex-col gap-1.5 whitespace-normal">
      <span className="text-table">
        {formatBandwidthLimit(tunnel.bandwidthLimitMbps, t)} ·{" "}
        {formatQuotaLimit(tunnel.quotaBytes, unlimited, cycleDays, t)}
      </span>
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
      {!unlimited && tunnel.quotaCycleEndsAt > 0n && (
        <span className="text-ui color-muted">
          {t("quota.cycleResetAt", {
            time: formatQuotaTime(tunnel.quotaCycleEndsAt, locale),
          })}
        </span>
      )}
    </div>
  )
}

export function TunnelGrantDialog({
  tunnel,
  onClose,
}: {
  tunnel: AdminTunnelItem
  onClose: () => void
}) {
  const { t } = useTranslation()
  const plans = useTunnelPlans()
  const mutations = useAdminTunnelMutations()
  const packages = useMemo(
    () => tunnelPackageOptions(plans.data, t),
    [plans.data, t]
  )
  const [selectedId, setSelectedId] = useState("")
  const [note, setNote] = useState("")
  const [submitError, setSubmitError] = useState<unknown>()
  const selected = packages.find((item) => item.id === selectedId) ?? packages[0]
  const pending = mutations.grant.isPending

  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    if (pending || !selected) return
    setSubmitError(undefined)
    try {
      const result = await mutations.grant.mutateAsync({
        tunnelId: tunnel.id,
        packageId: selected.id,
        packageBytes: selected.bytes,
        note: note.trim(),
      })
      notifySuccess(result.message || t("quota.grantSuccess"))
      onClose()
    } catch (error) {
      setSubmitError(error)
    }
  }

  return (
    <Dialog
      open
      onOpenChange={(next) => {
        if (!next && !pending) onClose()
      }}
    >
      <DialogContent className="sm:max-w-md">
        <DialogHeader>
          <DialogTitle className="text-section">
            {t("quota.grantTitle", { name: tunnel.name })}
          </DialogTitle>
          <DialogDescription className="text-ui">
            {t("quota.grantDescription")}
          </DialogDescription>
        </DialogHeader>
        <form
          onSubmit={submit}
          className="flex flex-col gap-4"
          aria-busy={pending}
        >
          <FieldGroup className="gap-4">
            <Field data-disabled={pending}>
              <FieldLabel className="text-ui">
                {t("quota.grantSelect")}
              </FieldLabel>
              {plans.isPending ? (
                <Skeleton className="h-20 w-full" />
              ) : plans.error ? (
                <RequestError
                  error={plans.error}
                  onRetry={() => void plans.refetch()}
                />
              ) : packages.length === 0 ? (
                <p className="text-ui color-muted">
                  {t("quota.purchaseNoOptions")}
                </p>
              ) : (
                <div
                  role="radiogroup"
                  aria-label={t("quota.grantSelect")}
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
              )}
            </Field>
            <Field data-disabled={pending}>
              <FieldLabel className="text-ui" htmlFor="grant-note">
                {t("quota.grantNote")}
              </FieldLabel>
              <Input
                id="grant-note"
                value={note}
                maxLength={255}
                placeholder={t("quota.grantNotePlaceholder")}
                disabled={pending}
                onChange={(event) => setNote(event.target.value)}
              />
            </Field>
          </FieldGroup>
          {submitError != null && <RequestError error={submitError} />}
          <DialogFooter>
            <Button
              type="button"
              variant="outline"
              disabled={pending}
              onClick={onClose}
            >
              {t("common.actions.cancel")}
            </Button>
            <Button type="submit" disabled={pending || !selected}>
              {pending ? (
                <Spinner data-icon="inline-start" />
              ) : (
                <GiftIcon data-icon="inline-start" />
              )}
              {t("quota.grantSubmit")}
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  )
}

function safeBigInt(value: string): bigint {
  try {
    return BigInt(value || "0")
  } catch {
    return 0n
  }
}

export function TunnelEditDialog({
  tunnel,
  onClose,
}: {
  tunnel: AdminTunnelItem
  onClose: () => void
}) {
  const { t } = useTranslation()
  const plans = useTunnelPlans()
  const mutations = useAdminTunnelMutations()
  const [localAddress, setLocalAddress] = useState(
    tunnel.localAddress || "127.0.0.1"
  )
  const [localPort, setLocalPort] = useState(String(tunnel.localPort || ""))
  const [bandwidth, setBandwidth] = useState(String(tunnel.bandwidthLimitMbps || 0))
  const [quota, setQuota] = useState(tunnel.quotaBytes.toString())
  const [fieldErrors, setFieldErrors] = useState<{
    address?: string
    port?: string
  }>({})
  const [submitError, setSubmitError] = useState<unknown>()
  const pending = mutations.update.isPending

  const bandwidthOptions = tunnelBandwidthOptions(plans.data, t)
  const quotaOptions = tunnelQuotaOptions(plans.data, t)
  const bandwidthSelectOptions = bandwidthOptions.some(
    (option) => option.value === bandwidth
  )
    ? bandwidthOptions
    : [
        ...bandwidthOptions,
        {
          value: bandwidth,
          label: formatBandwidthLimit(Number(bandwidth), t),
        },
      ]
  const quotaSelectOptions = quotaOptions.some((option) => option.value === quota)
    ? quotaOptions
    : [
        ...quotaOptions,
        {
          value: quota,
          label: formatQuotaLimit(
            safeBigInt(quota),
            safeBigInt(quota) <= 0n,
            quotaCycleDays(plans.data),
            t
          ),
        },
      ]

  const originalAddress = tunnel.localAddress || "127.0.0.1"
  const originalPort = tunnel.localPort
  const localChanged =
    localAddress.trim() !== originalAddress || Number(localPort) !== originalPort
  const bandwidthChanged = Number(bandwidth) !== tunnel.bandwidthLimitMbps
  const quotaChanged = safeBigInt(quota) !== tunnel.quotaBytes
  const hasChanges = localChanged || bandwidthChanged || quotaChanged

  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    if (pending || !hasChanges) return
    const nextErrors: typeof fieldErrors = {}
    if (localChanged) {
      if (!isValidLocalAddress(localAddress))
        nextErrors.address = t("console.validation.addressInvalid")
      if (!isValidPort(localPort))
        nextErrors.port = t("console.validation.portInvalid")
    }
    setFieldErrors(nextErrors)
    if (Object.keys(nextErrors).length > 0) return
    setSubmitError(undefined)
    try {
      await mutations.update.mutateAsync({
        id: tunnel.id,
        ...(localChanged
          ? {
              localAddress: localAddress.trim(),
              localPort: Number(localPort),
            }
          : {}),
        ...(bandwidthChanged
          ? { bandwidthLimitMbps: Number(bandwidth) }
          : {}),
        ...(quotaChanged ? { quotaBytes: safeBigInt(quota) } : {}),
      })
      notifySuccess(t("admin.tunnels.updated"))
      onClose()
    } catch (error) {
      setSubmitError(error)
    }
  }

  return (
    <Dialog
      open
      onOpenChange={(next) => {
        if (!next && !pending) onClose()
      }}
    >
      <DialogContent className="sm:max-w-md">
        <DialogHeader>
          <DialogTitle className="text-section">
            {t("admin.tunnels.editTitle", { name: tunnel.name })}
          </DialogTitle>
          <DialogDescription className="text-ui">
            {t("admin.tunnels.editDescription")}
          </DialogDescription>
        </DialogHeader>
        <form
          onSubmit={submit}
          className="flex flex-col gap-4"
          aria-busy={pending}
        >
          <FieldGroup className="gap-4">
            <div className="grid grid-cols-[minmax(0,1fr)_8rem] gap-3">
              <Field
                data-disabled={pending}
                data-invalid={!!fieldErrors.address}
              >
                <FieldLabel className="text-ui" htmlFor="edit-tunnel-address">
                  {t("admin.tunnels.fields.localAddress")}
                </FieldLabel>
                <Input
                  id="edit-tunnel-address"
                  value={localAddress}
                  disabled={pending}
                  aria-invalid={!!fieldErrors.address}
                  onChange={(event) => setLocalAddress(event.target.value)}
                />
                {fieldErrors.address && (
                  <FieldDescription className="text-ui color-destructive">
                    {fieldErrors.address}
                  </FieldDescription>
                )}
              </Field>
              <Field data-disabled={pending} data-invalid={!!fieldErrors.port}>
                <FieldLabel className="text-ui" htmlFor="edit-tunnel-port">
                  {t("admin.tunnels.fields.localPort")}
                </FieldLabel>
                <Input
                  id="edit-tunnel-port"
                  type="number"
                  min={1}
                  max={65535}
                  value={localPort}
                  disabled={pending}
                  aria-invalid={!!fieldErrors.port}
                  onChange={(event) => setLocalPort(event.target.value)}
                />
                {fieldErrors.port && (
                  <FieldDescription className="text-ui color-destructive">
                    {fieldErrors.port}
                  </FieldDescription>
                )}
              </Field>
            </div>
            <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
              <Field data-disabled={pending}>
                <FieldLabel className="text-ui">
                  {t("quota.bandwidthLimit")}
                </FieldLabel>
                <Select
                  items={bandwidthSelectOptions}
                  value={bandwidth}
                  readOnly={pending}
                  onValueChange={(value) => {
                    if (value !== null) setBandwidth(value)
                  }}
                >
                  <SelectTrigger
                    className="w-full"
                    aria-label={t("quota.bandwidthLimit")}
                  >
                    <SelectValue />
                  </SelectTrigger>
                  <SelectContent>
                    <SelectGroup>
                      {bandwidthSelectOptions.map((option) => (
                        <SelectItem key={option.value} value={option.value}>
                          {option.label}
                        </SelectItem>
                      ))}
                    </SelectGroup>
                  </SelectContent>
                </Select>
              </Field>
              <Field data-disabled={pending}>
                <FieldLabel className="text-ui">
                  {t("quota.quotaLimit")}
                </FieldLabel>
                <Select
                  items={quotaSelectOptions}
                  value={quota}
                  readOnly={pending}
                  onValueChange={(value) => {
                    if (value !== null) setQuota(value)
                  }}
                >
                  <SelectTrigger
                    className="w-full"
                    aria-label={t("quota.quotaLimit")}
                  >
                    <SelectValue />
                  </SelectTrigger>
                  <SelectContent>
                    <SelectGroup>
                      {quotaSelectOptions.map((option) => (
                        <SelectItem key={option.value} value={option.value}>
                          {option.label}
                        </SelectItem>
                      ))}
                    </SelectGroup>
                  </SelectContent>
                </Select>
              </Field>
            </div>
            <FieldDescription className="text-ui">
              {t("quota.editQuotaHint")}
            </FieldDescription>
          </FieldGroup>
          {submitError != null && <RequestError error={submitError} />}
          <DialogFooter>
            <Button
              type="button"
              variant="outline"
              disabled={pending}
              onClick={onClose}
            >
              {t("common.actions.cancel")}
            </Button>
            <Button type="submit" disabled={pending || !hasChanges}>
              {pending ? (
                <Spinner data-icon="inline-start" />
              ) : (
                <SaveIcon data-icon="inline-start" />
              )}
              {t("admin.common.save")}
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  )
}

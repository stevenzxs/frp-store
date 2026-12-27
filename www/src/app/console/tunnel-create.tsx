import { useEffect, useState } from "react"
import { Link, useNavigate, useSearchParams } from "react-router"
import { getReturnPath } from "@/lib/return-path"
import { useMountedRef } from "@/hooks/use-mounted-ref"
import { useTranslation } from "react-i18next"
import {
  CheckIcon,
  CircleIcon,
  PlusIcon,
  SlidersHorizontalIcon,
} from "lucide-react"
import { PageLayout } from "@/components/base/page-layout"
import { FormInput } from "@/components/base/form-input"
import { RequestError } from "@/components/base/request-error"
import { StatusBadge } from "@/components/base/status-badge"
import { UnsavedChangesGuard } from "@/components/base/unsaved-changes-guard"
import { Button } from "@/components/ui/button"
import { Card, CardContent } from "@/components/ui/card"
import { Field, FieldDescription, FieldLabel } from "@/components/ui/field"
import {
  Select,
  SelectContent,
  SelectGroup,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@/components/ui/select"
import { Separator } from "@/components/ui/separator"
import { ToggleGroup, ToggleGroupItem } from "@/components/ui/toggle-group"
import { Skeleton } from "@/components/ui/skeleton"
import { TunnelSummary } from "@/components/console/tunnel-summary"
import {
  buildCreateTunnelInput,
  protocolLabels,
  validateTunnelDraft,
  type ConsoleTunnelDraft,
} from "@/lib/console/draft"
import {
  useConsoleDevices,
  useConsoleDomains,
  useConsoleNodes,
  useConsoleTunnels,
  useCreateTunnel,
} from "@/lib/console/query"
import type { ConsoleProtocol } from "@/lib/console/types"
import { cn } from "@/lib/utils"
import { notifyFailure, notifySuccess } from "@/lib/notify"
import { useTunnelPlans } from "@/lib/query/platform"
import {
  formatBandwidthLimit,
  formatQuotaLimit,
  quotaCycleDays,
  tunnelBandwidthOptions,
  tunnelQuotaOptions,
} from "@/lib/traffic-quota"

const protocols: readonly ConsoleProtocol[] = ["tcp", "udp", "http", "https"]

export function ConsoleTunnelCreatePage() {
  const { t } = useTranslation()
  const navigate = useNavigate()
  const [params] = useSearchParams()
  const draftStorageKey = "frp-console-tunnel-draft"
  const [restored] = useState<Partial<ConsoleTunnelDraft>>(() => {
    try {
      return JSON.parse(sessionStorage.getItem(draftStorageKey) ?? "{}")
    } catch {
      return {}
    }
  })
  const preselectedNode = params.get("nodeId") ?? restored.nodeId ?? ""
  const linkedDomainId = params.get("domainId") ?? ""
  const returnTo = params.get("returnTo")
    ? getReturnPath(params.get("returnTo"))
    : "/console/tunnels"
  const [navigatingToDomains, setNavigatingToDomains] = useState(false)
  const nodes = useConsoleNodes()
  const devices = useConsoleDevices()
  const domains = useConsoleDomains()
  const tunnels = useConsoleTunnels()
  const plansQuery = useTunnelPlans()
  const cycleDays = quotaCycleDays(plansQuery.data)
  const createMutation = useCreateTunnel()

  const restoredProtocol = protocols.includes(
    restored.protocol as ConsoleProtocol
  )
    ? (restored.protocol as ConsoleProtocol)
    : "tcp"
  const [draft, setDraft] = useState<ConsoleTunnelDraft>({
    name: "",
    deviceId: "",
    localAddress: "127.0.0.1",
    localPort: "",
    remotePort: "",
    assignPort: "auto",
    ...restored,
    protocol: restoredProtocol,
    nodeId: preselectedNode,
    domainId: linkedDomainId || restored.domainId || "",
    bandwidthLimitMbps:
      typeof restored.bandwidthLimitMbps === "number"
        ? restored.bandwidthLimitMbps
        : 0,
    quotaBytes:
      typeof restored.quotaBytes === "number" ? restored.quotaBytes : 0,
  })
  // 同一表单草稿在超时重试时复用同一幂等键，提交成功后生成新键。
  const [idempotencyKey, setIdempotencyKey] = useState(
    () => restored.idempotencyKey || crypto.randomUUID()
  )
  useEffect(() => {
    if (createMutation.isSuccess) return
    try {
      sessionStorage.setItem(
        draftStorageKey,
        JSON.stringify({ ...draft, idempotencyKey })
      )
    } catch {
      // 会话存储不可用时草稿仍保留在当前页面状态中。
    }
  }, [draft, idempotencyKey, createMutation.isSuccess])
  const [submitted, setSubmitted] = useState(false)
  const [submitError, setSubmitError] = useState<unknown>()
  const patch = (next: Partial<ConsoleTunnelDraft>) =>
    setDraft((prev) => ({ ...prev, ...next }))
  const mountedRef = useMountedRef()
  const urlNodeId = params.get("nodeId")
  const [lastUrlNodeId, setLastUrlNodeId] = useState(urlNodeId)
  if (urlNodeId && urlNodeId !== lastUrlNodeId) {
    setLastUrlNodeId(urlNodeId)
    setDraft((prev) => ({ ...prev, nodeId: urlNodeId }))
  }
  const urlDomainId = params.get("domainId")
  const [lastUrlDomainId, setLastUrlDomainId] = useState(urlDomainId)
  if (urlDomainId && urlDomainId !== lastUrlDomainId) {
    setLastUrlDomainId(urlDomainId)
    setDraft((prev) => ({ ...prev, domainId: urlDomainId }))
  }
  const isHttp = draft.protocol === "http" || draft.protocol === "https"
  const createReturnParams = new URLSearchParams({ returnTo })
  if (urlNodeId) createReturnParams.set("nodeId", urlNodeId)
  if (draft.domainId) createReturnParams.set("domainId", draft.domainId)
  const addDomainUrl = `/console/domains?add=1&returnTo=${encodeURIComponent(`/console/tunnels/create?${createReturnParams.toString()}`)}`

  const availableDomains = (domains.data ?? []).filter(
    (d) =>
      d.verifyStatus === "verified" &&
      (!d.boundTunnelId || d.id === draft.domainId)
  )
  const errors = validateTunnelDraft(draft, {
    nodes: nodes.data ?? [],
    devices: devices.data ?? [],
    domains: domains.data ?? [],
    existingNames: (tunnels.data?.rows ?? []).map((tun) => tun.name),
    maxBandwidthMbps:
      plansQuery.data && plansQuery.data.maxBandwidthMbps > 0
        ? plansQuery.data.maxBandwidthMbps
        : undefined,
    maxQuotaBytes:
      plansQuery.data && plansQuery.data.maxPackageBytes > 0n
        ? Number(plansQuery.data.maxPackageBytes)
        : undefined,
  })
  const dirty =
    draft.name.trim() !== "" ||
    draft.nodeId !== preselectedNode ||
    draft.localPort !== "" ||
    draft.domainId !== "" ||
    draft.bandwidthLimitMbps !== 0 ||
    draft.quotaBytes !== 0
  const bandwidthOptions = tunnelBandwidthOptions(plansQuery.data, t)
  const quotaOptions = tunnelQuotaOptions(plansQuery.data, t)
  const bandwidthValue = String(draft.bandwidthLimitMbps)
  const bandwidthSelectOptions = bandwidthOptions.some(
    (option) => option.value === bandwidthValue
  )
    ? bandwidthOptions
    : [
        ...bandwidthOptions,
        {
          value: bandwidthValue,
          label: formatBandwidthLimit(draft.bandwidthLimitMbps, t),
        },
      ]
  const quotaValue = String(draft.quotaBytes)
  const quotaSelectOptions = quotaOptions.some(
    (option) => option.value === quotaValue
  )
    ? quotaOptions
    : [
        ...quotaOptions,
        {
          value: quotaValue,
          label: formatQuotaLimit(
            draft.quotaBytes,
            draft.quotaBytes <= 0,
            cycleDays,
            t
          ),
        },
      ]

  async function submit() {
    setSubmitted(true)
    setSubmitError(undefined)
    if (Object.keys(errors).length > 0) return
    try {
      const input = buildCreateTunnelInput(draft)
      const created = await createMutation.mutateAsync({
        name: input.name,
        protocol: input.protocol,
        deviceId: input.deviceId,
        nodeId: input.nodeId,
        localAddress: input.localAddress,
        localPort: input.localPort,
        ...(input.remotePort ? { remotePort: input.remotePort } : {}),
        ...(input.domainId ? { domainId: input.domainId } : {}),
        bandwidthLimitMbps: input.bandwidthLimitMbps,
        quotaBytes: input.quotaBytes,
        idempotencyKey,
      })
      setIdempotencyKey(crypto.randomUUID())
      if (!mountedRef.current) return
      try {
        sessionStorage.removeItem(draftStorageKey)
      } catch {
        // 忽略存储清理失败。
      }
      notifySuccess(t("console.create.created"))
      void navigate(
        `/console/tunnels/detail?id=${encodeURIComponent(created.id)}&returnTo=${encodeURIComponent("/console/tunnels")}`
      )
    } catch (error) {
      if (!mountedRef.current) {
        notifyFailure(error, t)
        return
      }
      setSubmitError(error)
    }
  }

  return (
    <PageLayout
      title={t("console.create.title")}
      description={t("console.create.subtitle")}
      back={{
        to: returnTo,
        crumbKey: "console.detail.back",
        backKey: "console.detail.back",
      }}
      actions={
        <>
          <Button variant="outline" render={<Link to={returnTo} />}>
            {t("console.actions.cancel")}
          </Button>
          <Button
            onClick={() => void submit()}
            disabled={createMutation.isPending}
          >
            <PlusIcon data-icon="inline-start" />
            {t("console.create.submit")}
          </Button>
        </>
      }
    >
      <UnsavedChangesGuard
        dirty={dirty && !navigatingToDomains}
        enabled={!createMutation.isSuccess}
      />
      {!!submitError && <RequestError error={submitError} />}
      {nodes.isPending || devices.isPending || domains.isPending || plansQuery.isPending ? (
        <Skeleton className="h-96 w-full" />
      ) : (
        <div className="grid grid-cols-1 items-start gap-4 xl:grid-cols-[minmax(0,1.7fr)_minmax(18rem,1fr)]">
          <Card className="min-w-0">
            <CardContent className="flex flex-col gap-5">
              <section className="flex flex-col gap-3">
                <h2 className="text-section">
                  {t("console.create.basicSection")}
                </h2>
                <FormInput
                  label={t("console.create.nameLabel")}
                  description={t("console.create.nameDesc")}
                  value={draft.name}
                  maxLength={64}
                  error={submitted && errors.name ? t(errors.name) : undefined}
                  onChange={(e) => patch({ name: e.target.value })}
                />
                <Field>
                  <FieldLabel className="text-ui">
                    {t("console.create.protocolLabel")}
                  </FieldLabel>
                  <ToggleGroup
                    variant="outline"
                    spacing={0}
                    className="w-full"
                    value={[draft.protocol]}
                    onValueChange={([value]) => {
                      if (protocols.includes(value as ConsoleProtocol))
                        patch({ protocol: value as ConsoleProtocol })
                    }}
                  >
                    {protocols.map((proto) => (
                      <ToggleGroupItem
                        key={proto}
                        value={proto}
                        className="flex-1 text-ui font-mono aria-pressed:border-primary aria-pressed:bg-primary/5 aria-pressed:text-primary"
                      >
                        {protocolLabels[proto]}
                      </ToggleGroupItem>
                    ))}
                  </ToggleGroup>
                  <FieldDescription className="text-ui">
                    {t("console.create.protocolHint")}
                  </FieldDescription>
                </Field>
              </section>
              <Separator />
              <section className="flex flex-col gap-3">
                <h2 className="text-section">
                  {t("console.create.targetSection")}
                </h2>
                <Field data-invalid={submitted && !!errors.deviceId}>
                  <FieldLabel className="text-ui">
                    {t("console.create.deviceLabel")}
                  </FieldLabel>
                  <Select
                    items={(devices.data ?? []).map((d) => ({
                      value: d.id,
                      label: `${d.name} · ${d.online ? t("console.dashboard.online") : t("console.dashboard.offlineAgo")}`,
                    }))}
                    value={draft.deviceId || null}
                    onValueChange={(value) => patch({ deviceId: value ?? "" })}
                  >
                    <SelectTrigger
                      className="w-full"
                      aria-invalid={submitted && !!errors.deviceId}
                    >
                      <SelectValue
                        placeholder={t("console.create.deviceLabel")}
                      />
                    </SelectTrigger>
                    <SelectContent>
                      <SelectGroup>
                        {(devices.data ?? []).map((device) => (
                          <SelectItem
                            key={device.id}
                            value={device.id}
                            className="text-table"
                          >
                            <span className="flex w-full items-center justify-between gap-2">
                              {device.name}
                              <StatusBadge
                                tone={device.online ? "success" : "neutral"}
                              >
                                {device.online
                                  ? t("console.dashboard.online")
                                  : t("console.dashboard.offlineAgo")}
                              </StatusBadge>
                            </span>
                          </SelectItem>
                        ))}
                      </SelectGroup>
                    </SelectContent>
                  </Select>
                  <FieldDescription className="text-ui">
                    {submitted && errors.deviceId
                      ? t(errors.deviceId)
                      : t("console.create.deviceDesc")}
                  </FieldDescription>
                </Field>
                <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
                  <FormInput
                    label={t("console.create.localAddress")}
                    description={t("console.create.localAddressDesc")}
                    value={draft.localAddress}
                    error={
                      submitted && errors.localAddress
                        ? t(errors.localAddress)
                        : undefined
                    }
                    onChange={(e) => patch({ localAddress: e.target.value })}
                    className="font-mono"
                  />
                  <FormInput
                    label={t("console.create.localPort")}
                    description={t("console.create.localPortDesc")}
                    value={draft.localPort}
                    inputMode="numeric"
                    placeholder="443"
                    error={
                      submitted && errors.localPort
                        ? t(errors.localPort)
                        : undefined
                    }
                    onChange={(e) => patch({ localPort: e.target.value })}
                    className="font-mono"
                  />
                </div>
              </section>
              <Separator />
              <section className="flex flex-col gap-3">
                <h2 className="text-section">
                  {t("console.create.publicSection")}
                </h2>
                <Field data-invalid={submitted && !!errors.nodeId}>
                  <FieldLabel className="text-ui">
                    {t("console.create.nodeLabel")}
                  </FieldLabel>
                  <div
                    className="flex flex-col gap-2"
                    role="radiogroup"
                    aria-label={t("console.create.nodeLabel")}
                  >
                    {(nodes.data ?? []).map((node) => {
                      const selected = draft.nodeId === node.id
                      const disabled =
                        !node.shared ||
                        node.status !== "online" ||
                        !node.protocols.includes(draft.protocol)
                      return (
                        <button
                          key={node.id}
                          type="button"
                          role="radio"
                          aria-checked={selected}
                          disabled={disabled}
                          onClick={() => patch({ nodeId: node.id })}
                          className={cn(
                            "flex items-center gap-3 rounded-md border p-3 text-left transition-colors",
                            selected
                              ? "border-primary bg-primary/5"
                              : "border-border hover:bg-muted/40",
                            disabled && "cursor-not-allowed opacity-55"
                          )}
                        >
                          <CircleIcon
                            aria-hidden
                            className={cn(
                              "size-4 shrink-0",
                              selected
                                ? "fill-primary text-primary"
                                : "color-muted"
                            )}
                          />
                          <span className="flex min-w-0 flex-1 flex-col gap-0.5">
                            <span
                              className={cn(
                                "text-table font-medium",
                                selected && "text-primary"
                              )}
                            >
                              {node.name}
                            </span>
                            <span className="text-ui color-muted">
                              {!node.shared
                                ? t("console.create.nodeNotShared")
                                : node.status === "online"
                                  ? `${t("console.nodes.online")} · ${node.protocols.map((p) => protocolLabels[p]).join(" / ")}${node.bandwidthMbps > 0 ? ` · ${t("console.nodes.bandwidth")} ${node.bandwidthMbps} Mbps` : ""}`
                                  : node.note || t("console.nodes.unavailable")}
                            </span>
                          </span>
                          {selected && node.status === "online" && (
                            <StatusBadge tone="success">
                              {t("console.create.recommended")}
                            </StatusBadge>
                          )}
                        </button>
                      )
                    })}
                  </div>
                  {submitted && errors.nodeId && (
                    <FieldDescription className="text-ui color-destructive">
                      {t(errors.nodeId)}
                    </FieldDescription>
                  )}
                </Field>
                {isHttp ? (
                  <Field data-invalid={submitted && !!errors.domainId}>
                    <FieldLabel className="text-ui">
                      {t("console.create.domainLabel")}
                    </FieldLabel>
                    <Select
                      items={availableDomains.map((d) => ({
                        value: d.id,
                        label: d.hostname,
                      }))}
                      value={draft.domainId || null}
                      onValueChange={(value) =>
                        patch({ domainId: value ?? "" })
                      }
                    >
                      <SelectTrigger
                        className="w-full"
                        aria-invalid={submitted && !!errors.domainId}
                      >
                        <SelectValue
                          placeholder={t("console.create.domainLabel")}
                        />
                      </SelectTrigger>
                      <SelectContent>
                        <SelectGroup>
                          {availableDomains.map((domain) => (
                            <SelectItem
                              key={domain.id}
                              value={domain.id}
                              className="text-table font-mono"
                            >
                              {domain.hostname}
                            </SelectItem>
                          ))}
                        </SelectGroup>
                      </SelectContent>
                    </Select>
                    <FieldDescription className="text-ui">
                      {submitted && errors.domainId
                        ? t(errors.domainId)
                        : t("console.create.domainDesc")}
                    </FieldDescription>
                    <Link
                      to={addDomainUrl}
                      onClick={() => {
                        setNavigatingToDomains(true)
                      }}
                      className="inline-flex w-fit items-center gap-1 text-ui text-link"
                    >
                      <PlusIcon className="size-3.5" />
                      {t("console.create.addDomain")}
                    </Link>
                  </Field>
                ) : (
                  <div className="flex flex-col gap-3">
                    <Field>
                      <FieldLabel className="text-ui">
                        {t("console.create.portAssign")}
                      </FieldLabel>
                      <ToggleGroup
                        variant="outline"
                        spacing={0}
                        value={[draft.assignPort]}
                        onValueChange={([value]) => {
                          if (value === "auto" || value === "manual")
                            patch({ assignPort: value })
                        }}
                      >
                        <ToggleGroupItem
                          value="auto"
                          className="text-ui aria-pressed:bg-primary aria-pressed:text-primary-foreground"
                        >
                          {t("console.create.portAuto")}
                        </ToggleGroupItem>
                        <ToggleGroupItem
                          value="manual"
                          className="text-ui aria-pressed:bg-primary aria-pressed:text-primary-foreground"
                        >
                          {t("console.create.portManual")}
                        </ToggleGroupItem>
                      </ToggleGroup>
                    </Field>
                    {draft.assignPort === "manual" && (
                      <FormInput
                        label={t("console.create.remotePort")}
                        value={draft.remotePort}
                        inputMode="numeric"
                        error={
                          submitted && errors.remotePort
                            ? t(errors.remotePort)
                            : undefined
                        }
                        onChange={(e) => patch({ remotePort: e.target.value })}
                        className="font-mono sm:max-w-64"
                      />
                    )}
                  </div>
                )}
                <div className="flex items-center justify-between rounded-md border bg-muted/30 p-3">
                  <span className="inline-flex items-center gap-2 text-ui color-muted">
                    <SlidersHorizontalIcon className="size-4" />
                    {t("console.create.advanced")}
                  </span>
                  <span className="text-ui color-muted">
                    {t("console.create.advancedHint")}
                  </span>
                </div>
                {Object.keys(errors).length === 0 && submitted && (
                  <p className="flex items-center gap-2 text-ui color-success">
                    <CheckIcon className="size-4" />
                    {t("console.create.created")}
                  </p>
                )}
              </section>
              <Separator />
              <section className="flex flex-col gap-3">
                <h2 className="text-section">
                  {t("console.create.trafficSection")}
                </h2>
                {plansQuery.error && !plansQuery.data ? (
                  <RequestError
                    error={plansQuery.error}
                    onRetry={() => void plansQuery.refetch()}
                  />
                ) : (
                  <>
                    <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
                      <Field
                        data-invalid={
                          submitted && !!errors.bandwidthLimitMbps
                        }
                      >
                        <FieldLabel
                          className="text-ui"
                          htmlFor="create-bandwidth"
                        >
                          {t("console.create.bandwidthLabel")}
                        </FieldLabel>
                        <Select
                          items={bandwidthSelectOptions}
                          value={bandwidthValue}
                          onValueChange={(value) => {
                            if (value === null) return
                            patch({ bandwidthLimitMbps: Number(value) })
                          }}
                        >
                          <SelectTrigger
                            id="create-bandwidth"
                            className="w-full"
                            aria-invalid={
                              submitted && !!errors.bandwidthLimitMbps
                            }
                          >
                            <SelectValue />
                          </SelectTrigger>
                          <SelectContent>
                            <SelectGroup>
                              {bandwidthSelectOptions.map((option) => (
                                <SelectItem
                                  key={option.value}
                                  value={option.value}
                                  className="text-table"
                                >
                                  {option.label}
                                </SelectItem>
                              ))}
                            </SelectGroup>
                          </SelectContent>
                        </Select>
                        {submitted && errors.bandwidthLimitMbps && (
                          <FieldDescription className="text-ui color-destructive">
                            {t(errors.bandwidthLimitMbps)}
                          </FieldDescription>
                        )}
                      </Field>
                      <Field
                        data-invalid={submitted && !!errors.quotaBytes}
                      >
                        <FieldLabel
                          className="text-ui"
                          htmlFor="create-quota"
                        >
                          {t("console.create.quotaLabel")}
                        </FieldLabel>
                        <Select
                          items={quotaSelectOptions}
                          value={quotaValue}
                          onValueChange={(value) => {
                            if (value === null) return
                            patch({ quotaBytes: Number(value) })
                          }}
                        >
                          <SelectTrigger
                            id="create-quota"
                            className="w-full"
                            aria-invalid={submitted && !!errors.quotaBytes}
                          >
                            <SelectValue />
                          </SelectTrigger>
                          <SelectContent>
                            <SelectGroup>
                              {quotaSelectOptions.map((option) => (
                                <SelectItem
                                  key={option.value}
                                  value={option.value}
                                  className="text-table"
                                >
                                  {option.label}
                                </SelectItem>
                              ))}
                            </SelectGroup>
                          </SelectContent>
                        </Select>
                        {submitted && errors.quotaBytes && (
                          <FieldDescription className="text-ui color-destructive">
                            {t(errors.quotaBytes)}
                          </FieldDescription>
                        )}
                      </Field>
                    </div>
                    <FieldDescription className="text-ui">
                      {t("console.create.trafficHint", { days: cycleDays })}
                    </FieldDescription>
                  </>
                )}
              </section>
            </CardContent>
          </Card>
          <TunnelSummary
            draft={draft}
            node={(nodes.data ?? []).find((n) => n.id === draft.nodeId)}
            domain={(domains.data ?? []).find((d) => d.id === draft.domainId)}
            device={(devices.data ?? []).find((d) => d.id === draft.deviceId)}
            cycleDays={cycleDays}
          />
        </div>
      )}
    </PageLayout>
  )
}

import { useMemo, useState } from "react"
import type { FormEvent } from "react"
import { useSearchParams } from "react-router"
import { useTranslation } from "react-i18next"
import { useStore } from "@nanostores/react"
import {
  BanIcon,
  CircleCheckIcon,
  CopyIcon,
  DownloadIcon,
  EyeIcon,
  GiftIcon,
  LayoutGridIcon,
  PencilIcon,
  PlusIcon,
  TableIcon,
  Trash2Icon,
} from "lucide-react"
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
import { Spinner } from "@/components/ui/spinner"
import { ToggleGroup, ToggleGroupItem } from "@/components/ui/toggle-group"
import { DataTable, type DataTableColumn } from "@/components/base/data-table"
import { ListEmpty } from "@/components/base/list-empty"
import { RequestError } from "@/components/base/request-error"
import {
  AdminConfirmDialog,
  AdminFilterSelect,
  AdminPage,
  AdminPagination,
  AdminRowAction,
  AdminToolbar,
} from "./admin-ui"
import {
  AdminTunnelQuotaCell,
  AdminTunnelStatusCell,
  TunnelEditDialog,
  TunnelGrantDialog,
} from "./tunnel-quota"
import { useAdminListQuery } from "@/hooks/use-admin-list-query"
import { $session } from "@/lib/api/session"
import { resolveSessionPermissions } from "@/lib/authz"
import {
  useAdminOptions,
  useAdminTunnelMutations,
  useAdminTunnels,
} from "@/lib/query/admin"
import { listAdminTunnels } from "@/lib/api/admin"
import type { AdminTunnelItem } from "@/lib/api/admin"
import { copyText } from "@/lib/clipboard"
import { exportCsv, formatRelativeTime } from "@/lib/admin/format"
import {
  filterAvailableDomains,
  gatewayPortRangeText,
  gatewayProtocolsText,
  gatewaySupportsProtocol,
  resolveTunnelDomainId,
  resolveTunnelNodeId,
  selectableGateways,
} from "@/lib/admin/tunnel-options"
import { notifyFailure, notifySuccess } from "@/lib/notify"
import { useTunnelPlans } from "@/lib/query/platform"
import {
  formatBandwidthLimit,
  formatQuotaBytes,
  formatQuotaLimit,
  formatQuotaTime,
  quotaCycleDays,
  quotaStatusText,
  isTunnelManuallyStopped,
  tunnelBandwidthOptions,
  tunnelQuotaOptions,
} from "@/lib/traffic-quota"
import type { Locale } from "@/i18n"

const protocols = ["tcp", "udp", "http", "https"] as const

function targetOf(tunnel: AdminTunnelItem): string {
  if (tunnel.localAddress || tunnel.localPort) {
    return `${tunnel.localAddress || "127.0.0.1"}:${tunnel.localPort}`
  }
  return "—"
}

function entryOf(tunnel: AdminTunnelItem): string {
  if (tunnel.publicEntry) return tunnel.publicEntry
  if (tunnel.publicUrl) return tunnel.publicUrl
  if (tunnel.remotePort)
    return `${tunnel.nodeName || "—"}:${tunnel.remotePort}`
  return "—"
}

function TunnelCreateDialog({
  open,
  onOpenChange,
  canCreate,
}: {
  open: boolean
  onOpenChange: (open: boolean) => void
  canCreate: boolean
}) {
  const { t } = useTranslation()
  const mutations = useAdminTunnelMutations()
  const plans = useTunnelPlans()
  const cycleDays = quotaCycleDays(plans.data)
  const bandwidthOptions = tunnelBandwidthOptions(plans.data, t)
  const quotaOptions = tunnelQuotaOptions(plans.data, t)
  const [protocol, setProtocol] = useState<(typeof protocols)[number]>("tcp")
  const [userId, setUserId] = useState("")
  const [nodeId, setNodeId] = useState("")
  const [domainId, setDomainId] = useState("")
  const [bandwidthLimitMbps, setBandwidthLimitMbps] = useState("0")
  const [quotaBytes, setQuotaBytes] = useState("0")
  const pending = mutations.create.isPending
  const isWeb = protocol === "http" || protocol === "https"
  const options = useAdminOptions({
    userId: userId || undefined,
    onlyVerifiedDomains: true,
  })
  const users = options.data?.users ?? []
  const gateways = options.data?.gateways ?? []
  const domains = options.data?.domains ?? []
  const effectiveUserId = userId || (users[0] ? String(users[0].id) : "")
  const availableGateways = selectableGateways(gateways, protocol)
  const selectedGatewayId = resolveTunnelNodeId(
    gateways,
    nodeId,
    protocol
  )
  const selectedGateway = gateways.find(
    (gateway) => gateway.id === selectedGatewayId
  )
  const hasSharedGateway = gateways.some(
    (gateway) => gateway.id !== "" && gateway.shared
  )
  const availableDomains = filterAvailableDomains(domains, effectiveUserId)
  const selectedDomainId = resolveTunnelDomainId(
    domains,
    effectiveUserId,
    domainId
  )
  const selectedDomain = availableDomains.find(
    (domain) => domain.id === selectedDomainId
  )
  const canSubmit =
    canCreate &&
    !pending &&
    Boolean(selectedGatewayId) &&
    (!isWeb || Boolean(selectedDomainId))

  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    if (!canSubmit) return
    const form = new FormData(event.currentTarget)
    try {
      await mutations.create.mutateAsync({
        name: String(form.get("name") ?? "").trim(),
        protocol,
        userId: effectiveUserId,
        nodeId: selectedGatewayId,
        localAddress: String(form.get("localAddress") ?? "").trim() || "127.0.0.1",
        localPort: Number(form.get("localPort") ?? 0),
        remotePort: isWeb ? 0 : Number(form.get("remotePort") ?? 0),
        domainId: isWeb ? selectedDomainId : "",
        bandwidthLimitMbps: Number(bandwidthLimitMbps),
        quotaBytes: BigInt(quotaBytes || "0"),
        idempotencyKey: crypto.randomUUID(),
      })
      notifySuccess(t("admin.tunnels.created"))
      onOpenChange(false)
    } catch {
      // 错误在弹窗内展示。
    }
  }
  return (
    <Dialog open={open} onOpenChange={(next) => !pending && onOpenChange(next)}>
      <DialogContent className="max-h-[calc(100dvh-2rem)] overflow-y-auto sm:max-w-md">
        <DialogHeader>
          <DialogTitle className="text-section">
            {t("admin.tunnels.createTitle")}
          </DialogTitle>
          <DialogDescription className="text-ui">
            {t("admin.tunnels.createDescription")}
          </DialogDescription>
        </DialogHeader>
        <form onSubmit={submit} className="flex flex-col gap-4" aria-busy={pending}>
          <FieldGroup className="gap-4">
            <Field data-disabled={pending}>
              <FieldLabel className="text-ui" htmlFor="tunnel-name">
                {t("admin.tunnels.fields.name")}
              </FieldLabel>
              <Input
                id="tunnel-name"
                name="name"
                placeholder={t("admin.tunnels.fields.namePlaceholder")}
                required
                disabled={pending}
              />
            </Field>
            <Field data-disabled={pending}>
              <FieldLabel className="text-ui">
                {t("admin.tunnels.fields.protocol")}
              </FieldLabel>
              <Select
                value={protocol}
                readOnly={pending}
                onValueChange={(value) => {
                  if (value !== null)
                    setProtocol(value as (typeof protocols)[number])
                }}
              >
                <SelectTrigger className="w-full" aria-label={t("admin.tunnels.fields.protocol")}>
                  <SelectValue>{protocol.toUpperCase()}</SelectValue>
                </SelectTrigger>
                <SelectContent>
                  <SelectGroup>
                    {protocols.map((item) => (
                      <SelectItem key={item} value={item}>
                        {item.toUpperCase()}
                      </SelectItem>
                    ))}
                  </SelectGroup>
                </SelectContent>
              </Select>
            </Field>
            <Field data-disabled={pending}>
              <FieldLabel className="text-ui">
                {t("admin.tunnels.fields.owner")}
              </FieldLabel>
              <Select
                value={effectiveUserId}
                readOnly={pending}
                onValueChange={(value) => {
                  if (value !== null) {
                    setUserId(String(value))
                    setDomainId("")
                  }
                }}
              >
                <SelectTrigger className="w-full" aria-label={t("admin.tunnels.fields.owner")}>
                  <SelectValue>
                    {users.find(
                      (user) => String(user.id) === effectiveUserId
                    )?.username ||
                      t("admin.tunnels.fields.noOwner")}
                  </SelectValue>
                </SelectTrigger>
                <SelectContent>
                  <SelectGroup>
                    {users.map((user) => (
                      <SelectItem key={String(user.id)} value={String(user.id)}>
                        {user.username}
                      </SelectItem>
                    ))}
                  </SelectGroup>
                </SelectContent>
              </Select>
            </Field>
            <Field
              data-disabled={pending || availableGateways.length === 0}
              data-invalid={availableGateways.length === 0}
            >
              <FieldLabel className="text-ui">
                {t("admin.tunnels.fields.node")}
              </FieldLabel>
              <Select
                value={selectedGatewayId}
                readOnly={pending || availableGateways.length === 0}
                onValueChange={(value) => {
                  if (value !== null) setNodeId(String(value))
                }}
              >
                <SelectTrigger
                  className="w-full"
                  aria-label={t("admin.tunnels.fields.node")}
                  disabled={pending || availableGateways.length === 0}
                >
                  <SelectValue>
                    {selectedGateway?.name ||
                      t("admin.tunnels.fields.noNode")}
                  </SelectValue>
                </SelectTrigger>
                <SelectContent>
                  <SelectGroup>
                    {gateways.map((gateway) => (
                      <SelectItem
                        key={gateway.id}
                        value={gateway.id}
                        disabled={!gatewaySupportsProtocol(gateway, protocol)}
                      >
                        {gateway.name}
                        {gateway.nodeName ? ` · ${gateway.nodeName}` : ""}
                        {!gateway.shared
                          ? ` · ${t("admin.tunnels.fields.gatewayUnavailable")}`
                          : !gatewaySupportsProtocol(gateway, protocol)
                            ? ` · ${t(
                                "admin.tunnels.fields.gatewayProtocolUnsupported",
                                { protocol: protocol.toUpperCase() }
                              )}`
                            : ""}
                      </SelectItem>
                    ))}
                  </SelectGroup>
                </SelectContent>
              </Select>
              <FieldDescription className="text-ui">
                {t("admin.tunnels.fields.gatewayHint")}
              </FieldDescription>
              {selectedGateway && (
                <FieldDescription className="text-ui">
                  {t("admin.tunnels.fields.gatewayInfo", {
                    node: selectedGateway.nodeName || "—",
                    protocols: gatewayProtocolsText(selectedGateway),
                    range: gatewayPortRangeText(selectedGateway),
                    status: t(
                      selectedGateway.shared
                        ? "admin.tunnels.fields.gatewayShared"
                        : "admin.tunnels.fields.gatewayNotShared"
                    ),
                  })}
                </FieldDescription>
              )}
              {availableGateways.length === 0 && (
                <FieldDescription className="text-ui color-destructive">
                  {hasSharedGateway
                    ? t("admin.tunnels.fields.noGatewayForProtocol", {
                        protocol: protocol.toUpperCase(),
                      })
                    : t("admin.tunnels.fields.noSharedGateway")}
                </FieldDescription>
              )}
            </Field>
            <div className="grid grid-cols-[minmax(0,1fr)_8rem] gap-3">
              <Field data-disabled={pending}>
                <FieldLabel className="text-ui" htmlFor="tunnel-local-address">
                  {t("admin.tunnels.fields.localAddress")}
                </FieldLabel>
                <Input
                  id="tunnel-local-address"
                  name="localAddress"
                  defaultValue="127.0.0.1"
                  required
                  disabled={pending}
                />
              </Field>
              <Field data-disabled={pending}>
                <FieldLabel className="text-ui" htmlFor="tunnel-local-port">
                  {t("admin.tunnels.fields.localPort")}
                </FieldLabel>
                <Input
                  id="tunnel-local-port"
                  name="localPort"
                  type="number"
                  min={1}
                  max={65535}
                  defaultValue={80}
                  required
                  disabled={pending}
                />
              </Field>
            </div>
            {isWeb ? (
              <Field
                data-disabled={pending || availableDomains.length === 0}
                data-invalid={availableDomains.length === 0}
              >
                <FieldLabel className="text-ui">
                  {t("admin.tunnels.fields.domain")}
                </FieldLabel>
                <Select
                  value={selectedDomainId}
                  readOnly={pending || availableDomains.length === 0}
                  onValueChange={(value) => {
                    if (value !== null) setDomainId(String(value))
                  }}
                >
                  <SelectTrigger
                    className="w-full"
                    aria-label={t("admin.tunnels.fields.domain")}
                    disabled={pending || availableDomains.length === 0}
                  >
                    <SelectValue>
                      {selectedDomain?.hostname ||
                        t("admin.tunnels.fields.noDomain")}
                    </SelectValue>
                  </SelectTrigger>
                  <SelectContent>
                    <SelectGroup>
                      {availableDomains.map((domain) => (
                        <SelectItem key={domain.id} value={domain.id}>
                          {domain.hostname}
                        </SelectItem>
                      ))}
                    </SelectGroup>
                  </SelectContent>
                </Select>
                <FieldDescription className="text-ui">
                  {t("admin.tunnels.fields.domainHint")}
                </FieldDescription>
                {availableDomains.length === 0 && (
                  <FieldDescription className="text-ui color-destructive">
                    {t("admin.tunnels.fields.noAvailableDomain")}
                  </FieldDescription>
                )}
              </Field>
            ) : (
              <Field data-disabled={pending}>
                <FieldLabel className="text-ui" htmlFor="tunnel-remote-port">
                  {t("admin.tunnels.fields.remotePort")}
                </FieldLabel>
                <Input
                  id="tunnel-remote-port"
                  name="remotePort"
                  type="number"
                  min={1}
                  max={65535}
                  placeholder="0"
                  disabled={pending}
                />
              </Field>
            )}
            <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
              <Field data-disabled={pending}>
                <FieldLabel className="text-ui">
                  {t("quota.bandwidthLimit")}
                </FieldLabel>
                <Select
                  items={bandwidthOptions}
                  value={bandwidthLimitMbps}
                  readOnly={pending}
                  onValueChange={(value) => {
                    if (value !== null) setBandwidthLimitMbps(value)
                  }}
                >
                  <SelectTrigger
                    className="w-full"
                    aria-label={t("quota.bandwidthLimit")}
                  >
                    <SelectValue>
                      {bandwidthOptions.find(
                        (option) => option.value === bandwidthLimitMbps
                      )?.label ?? t("quota.unlimitedBandwidth")}
                    </SelectValue>
                  </SelectTrigger>
                  <SelectContent>
                    <SelectGroup>
                      {bandwidthOptions.map((option) => (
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
                  items={quotaOptions}
                  value={quotaBytes}
                  readOnly={pending}
                  onValueChange={(value) => {
                    if (value !== null) setQuotaBytes(value)
                  }}
                >
                  <SelectTrigger
                    className="w-full"
                    aria-label={t("quota.quotaLimit")}
                  >
                    <SelectValue>
                      {quotaOptions.find(
                        (option) => option.value === quotaBytes
                      )?.label ?? t("quota.unlimitedTraffic")}
                    </SelectValue>
                  </SelectTrigger>
                  <SelectContent>
                    <SelectGroup>
                      {quotaOptions.map((option) => (
                        <SelectItem key={option.value} value={option.value}>
                          {option.label}
                        </SelectItem>
                      ))}
                    </SelectGroup>
                  </SelectContent>
                </Select>
              </Field>
            </div>
            <p className="text-ui color-muted">
              {t("console.create.trafficHint", { days: cycleDays })}
            </p>
            {plans.error && (
              <RequestError
                error={plans.error}
                onRetry={() => void plans.refetch()}
              />
            )}
          </FieldGroup>
          {mutations.create.error != null && (
            <RequestError error={mutations.create.error} />
          )}
          <DialogFooter>
            <Button
              type="button"
              variant="outline"
              disabled={pending}
              onClick={() => onOpenChange(false)}
            >
              {t("common.actions.cancel")}
            </Button>
            <Button type="submit" disabled={pending || !canSubmit}>
              {pending && <Spinner data-icon="inline-start" />}
              {t("admin.common.create")}
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  )
}

function TunnelViewDialog({
  tunnel,
  onOpenChange,
}: {
  tunnel?: AdminTunnelItem
  onOpenChange: (open: boolean) => void
}) {
  const { t, i18n } = useTranslation()
  const locale = i18n.resolvedLanguage as Locale
  const plans = useTunnelPlans()
  const cycleDays = quotaCycleDays(plans.data)
  if (!tunnel) return null
  const unlimited = tunnel.quotaUnlimited || tunnel.quotaBytes <= 0n
  const cycleRange =
    !unlimited &&
    tunnel.quotaCycleStartedAt > 0n &&
    tunnel.quotaCycleEndsAt > 0n
      ? t("quota.cycleRange", {
          start: formatQuotaTime(tunnel.quotaCycleStartedAt, locale),
          end: formatQuotaTime(tunnel.quotaCycleEndsAt, locale),
        })
      : "—"
  const rows = [
    [t("admin.tunnels.fields.name"), tunnel.name],
    [t("admin.tunnels.fields.id"), tunnel.id],
    [t("admin.tunnels.fields.protocol"), tunnel.protocol.toUpperCase()],
    [t("admin.tunnels.fields.owner"), tunnel.userName || "—"],
    [t("admin.tunnels.fields.node"), tunnel.nodeName || "—"],
    [t("admin.tunnels.fields.publicEntry"), entryOf(tunnel)],
    [t("admin.tunnels.fields.localTarget"), targetOf(tunnel)],
    [t("quota.bandwidthLimit"), formatBandwidthLimit(tunnel.bandwidthLimitMbps, t)],
    [t("quota.quotaLimit"), formatQuotaLimit(tunnel.quotaBytes, unlimited, cycleDays, t)],
    [
      t("quota.usedOut"),
      unlimited ? "—" : formatQuotaBytes(tunnel.quotaCycleUsedOutBytes),
    ],
    [
      t("quota.remaining"),
      unlimited ? t("quota.unlimitedTraffic") : formatQuotaBytes(tunnel.quotaRemainingBytes),
    ],
    [t("quota.packageBalance"), formatQuotaBytes(tunnel.packageBalanceBytes)],
    [t("quota.cycle"), cycleRange],
    [
      t("quota.status"),
      quotaStatusText(
        { quotaBlocked: tunnel.quotaBlocked, stopped: tunnel.stopped },
        t
      ),
    ],
    [t("admin.tunnels.columns.updatedAt"), formatRelativeTime(tunnel.updatedAt, t)],
  ] as const
  return (
    <Dialog open onOpenChange={onOpenChange}>
      <DialogContent className="sm:max-w-md">
        <DialogHeader>
          <DialogTitle className="text-section">{tunnel.name}</DialogTitle>
          <DialogDescription className="text-ui">
            {tunnel.protocol.toUpperCase()} · {tunnel.id}
          </DialogDescription>
        </DialogHeader>
        <dl className="grid grid-cols-[7rem_minmax(0,1fr)] gap-x-3 gap-y-2 text-table">
          {rows.map(([label, value], index) => (
            <div key={index} className="contents">
              <dt className="text-ui color-muted">{label}</dt>
              <dd className="min-w-0 wrap-anywhere">{value}</dd>
            </div>
          ))}
        </dl>
      </DialogContent>
    </Dialog>
  )
}

export function AdminTunnelsPage() {
  const { t, i18n } = useTranslation()
  const locale = i18n.resolvedLanguage as Locale
  const [params, setParams] = useSearchParams()
  const view = params.get("view") === "cards" ? "cards" : "table"
  const list = useAdminListQuery(view === "cards" ? 8 : 20)
  const plans = useTunnelPlans()
  const cycleDays = quotaCycleDays(plans.data)
  const session = useStore($session)
  const permissions = resolveSessionPermissions(session)
  const can = (code: string) => permissions.buttonCodes.has(code)
  const query = useAdminTunnels({
    page: list.page,
    pageSize: list.pageSize,
    keyword: list.keyword,
    protocol: list.get("protocol"),
    status: list.get("status"),
  })
  const mutations = useAdminTunnelMutations()
  const [createOpen, setCreateOpen] = useState(false)
  const [viewTunnel, setViewTunnel] = useState<AdminTunnelItem | undefined>()
  const [deleteTunnel, setDeleteTunnel] = useState<AdminTunnelItem | undefined>()
  const [deleteError, setDeleteError] = useState<unknown>()
  const [toggleTunnel, setToggleTunnel] = useState<AdminTunnelItem | undefined>()
  const [toggleError, setToggleError] = useState<unknown>()
  const [editTunnel, setEditTunnel] = useState<AdminTunnelItem | undefined>()
  const [grantTunnel, setGrantTunnel] = useState<AdminTunnelItem | undefined>()
  const [exporting, setExporting] = useState(false)

  const protocolOptions = useMemo(
    () => protocols.map((item) => ({ value: item, label: item.toUpperCase() })),
    []
  )
  const statusOptions = useMemo(
    () => [
      { value: "running", label: t("admin.status.tunnelRunning") },
      { value: "pending_update", label: t("admin.status.tunnelPendingUpdate") },
      { value: "pending_connect", label: t("admin.status.tunnelPendingConnect") },
      { value: "node_offline", label: t("admin.status.tunnelNodeOffline") },
      { value: "apply_failed", label: t("admin.status.tunnelApplyFailed") },
      { value: "stopped", label: t("admin.status.tunnelStopped") },
    ],
    [t]
  )

  const rows = query.data?.tunnels ?? []
  const total = query.data?.total ?? 0n
  const filtered = Boolean(
    list.keyword || list.get("protocol") || list.get("status")
  )

  function clearFilters() {
    list.update({ keyword: "", protocol: "", status: "" })
  }

  async function copyAddress(tunnel: AdminTunnelItem) {
    const value = entryOf(tunnel)
    if (!value || value === "—") return
    try {
      await copyText(value)
      notifySuccess(t("admin.tunnels.copied"))
    } catch (error) {
      notifyFailure(error, t)
    }
  }

  async function handleExport() {
    if (exporting) return
    setExporting(true)
    try {
      const all = await listAdminTunnels({
        page: 1,
        pageSize: 1000,
        keyword: list.keyword,
        protocol: list.get("protocol"),
        status: list.get("status"),
      })
      exportCsv(
        "tunnels.csv",
        [
          t("admin.tunnels.columns.name"),
          t("admin.tunnels.fields.protocol"),
          t("admin.tunnels.columns.owner"),
          t("admin.tunnels.columns.status"),
          t("admin.tunnels.columns.publicEntry"),
          t("admin.tunnels.columns.localTarget"),
          t("admin.tunnels.columns.quota"),
          t("quota.usedOut"),
          t("quota.remaining"),
          t("quota.packageBalance"),
          t("quota.nextReset"),
          t("quota.status"),
          t("admin.tunnels.columns.updatedAt"),
        ],
        all.tunnels.map((tunnel) => {
          const unlimited = tunnel.quotaUnlimited || tunnel.quotaBytes <= 0n
          return [
            tunnel.name,
            tunnel.protocol.toUpperCase(),
            tunnel.userName,
            tunnel.status,
            entryOf(tunnel),
            targetOf(tunnel),
            `${formatBandwidthLimit(tunnel.bandwidthLimitMbps, t)} · ${formatQuotaLimit(tunnel.quotaBytes, unlimited, cycleDays, t)}`,
            unlimited ? "—" : formatQuotaBytes(tunnel.quotaCycleUsedOutBytes),
            unlimited
              ? t("quota.unlimitedTraffic")
              : formatQuotaBytes(tunnel.quotaRemainingBytes),
            formatQuotaBytes(tunnel.packageBalanceBytes),
            unlimited
              ? "—"
              : formatQuotaTime(tunnel.quotaCycleEndsAt, locale),
            quotaStatusText(
              { quotaBlocked: tunnel.quotaBlocked, stopped: tunnel.stopped },
              t
            ),
            tunnel.updatedAt,
          ]
        })
      )
      notifySuccess(t("admin.common.exported"))
    } catch (error) {
      notifyFailure(error, t)
    } finally {
      setExporting(false)
    }
  }

  async function confirmToggle() {
    if (!toggleTunnel) return
    setToggleError(undefined)
    try {
      const stopped = !isTunnelManuallyStopped(toggleTunnel)
      await mutations.toggle.mutateAsync({ id: toggleTunnel.id, stopped })
      notifySuccess(
        stopped ? t("admin.tunnels.disabled") : t("admin.tunnels.enabled")
      )
      setToggleTunnel(undefined)
    } catch (error) {
      setToggleError(error)
    }
  }

  function actionsFor(tunnel: AdminTunnelItem) {
    const manuallyStopped = isTunnelManuallyStopped(tunnel)
    return (
      <div className="flex items-center justify-end gap-1.5">
        {can("admin:tunnel:view") && (
          <AdminRowAction
            label={t("admin.common.view")}
            icon={EyeIcon}
            onClick={() => setViewTunnel(tunnel)}
          />
        )}
        {can("admin:tunnel:copy-address") && (
          <AdminRowAction
            label={t("admin.tunnels.actions.copyAddress")}
            icon={CopyIcon}
            onClick={() => void copyAddress(tunnel)}
          />
        )}
        {can("admin:tunnel:toggle-status") && (
          <AdminRowAction
            label={t("admin.tunnels.actions.edit")}
            icon={PencilIcon}
            onClick={() => setEditTunnel(tunnel)}
          />
        )}
        {can("admin:tunnel:toggle-status") && (
          <AdminRowAction
            label={t("admin.tunnels.actions.grant")}
            icon={GiftIcon}
            onClick={() => setGrantTunnel(tunnel)}
          />
        )}
        {can("admin:tunnel:toggle-status") && (
          <AdminRowAction
            label={
              manuallyStopped
                ? t("admin.tunnels.actions.enable")
                : t("admin.tunnels.actions.disable")
            }
            icon={manuallyStopped ? CircleCheckIcon : BanIcon}
            onClick={() => {
              setToggleError(undefined)
              setToggleTunnel(tunnel)
            }}
          />
        )}
        {can("admin:tunnel:delete") && (
          <AdminRowAction
            label={t("common.actions.delete")}
            icon={Trash2Icon}
            destructive
            onClick={() => {
              setDeleteError(undefined)
              setDeleteTunnel(tunnel)
            }}
          />
        )}
      </div>
    )
  }

  const columns: DataTableColumn<AdminTunnelItem>[] = [
    {
      id: "name",
      header: t("admin.tunnels.columns.name"),
      cell: (tunnel) => (
        <div className="flex min-w-0 flex-col">
          <span className="truncate font-medium">{tunnel.name}</span>
          <span className="text-ui color-muted">
            {tunnel.protocol.toUpperCase()} · {tunnel.id}
          </span>
        </div>
      ),
    },
    {
      id: "owner",
      header: t("admin.tunnels.columns.owner"),
      cell: (tunnel) => tunnel.userName || "—",
    },
    {
      id: "status",
      header: t("admin.tunnels.columns.status"),
      cell: (tunnel) => <AdminTunnelStatusCell tunnel={tunnel} />,
    },
    {
      id: "quota",
      header: t("admin.tunnels.columns.quota"),
      cell: (tunnel) => (
        <AdminTunnelQuotaCell tunnel={tunnel} cycleDays={cycleDays} />
      ),
    },
    {
      id: "publicEntry",
      header: t("admin.tunnels.columns.publicEntry"),
      cell: (tunnel) => (
        <span className="block max-w-64 truncate" title={entryOf(tunnel)}>
          {entryOf(tunnel)}
        </span>
      ),
    },
    {
      id: "localTarget",
      header: t("admin.tunnels.columns.localTarget"),
      cell: (tunnel) => targetOf(tunnel),
    },
    {
      id: "updatedAt",
      header: t("admin.tunnels.columns.updatedAt"),
      cell: (tunnel) => (
        <span className="color-muted">
          {formatRelativeTime(tunnel.updatedAt, t)}
        </span>
      ),
    },
    {
      id: "actions",
      header: t("admin.common.actions"),
      cell: actionsFor,
    },
  ]

  const result =
    query.isPending && !query.data
      ? ({ state: "loading" } as const)
      : query.isError && !query.data
        ? ({
            state: "error",
            error: query.error,
          } as const)
        : ({ state: "ready", rows } as const)

  const viewToggle = (
    <ToggleGroup
      variant="outline"
      spacing={0}
      value={[view]}
      aria-label={t("admin.common.viewMode")}
      onValueChange={([value]) => {
        if (value !== "table" && value !== "cards") return
        const next = new URLSearchParams(params)
        if (value === "cards") next.set("view", "cards")
        else next.delete("view")
        next.delete("page")
        next.delete("pageSize")
        setParams(next, { replace: true })
      }}
    >
      <ToggleGroupItem
        value="table"
        aria-label={t("admin.common.tableView")}
        className="size-8 aria-pressed:bg-accent aria-pressed:text-accent-foreground"
      >
        <TableIcon className="size-4" />
      </ToggleGroupItem>
      <ToggleGroupItem
        value="cards"
        aria-label={t("admin.common.cardsView")}
        className="size-8 aria-pressed:bg-accent aria-pressed:text-accent-foreground"
      >
        <LayoutGridIcon className="size-4" />
      </ToggleGroupItem>
    </ToggleGroup>
  )

  return (
    <AdminPage title={t("admin.nav.tunnels")}>
      <AdminToolbar
        keyword={list.keyword}
        searchPlaceholder={t("admin.tunnels.searchPlaceholder")}
        onSearch={list.setKeyword}
        filters={
          <>
            <AdminFilterSelect
              label={t("admin.tunnels.filters.protocol")}
              value={list.get("protocol")}
              options={protocolOptions}
              onChange={(value) => list.setFilter("protocol", value)}
            />
            <AdminFilterSelect
              label={t("admin.tunnels.filters.status")}
              value={list.get("status")}
              options={statusOptions}
              onChange={(value) => list.setFilter("status", value)}
            />
          </>
        }
        extra={viewToggle}
        actions={
          <>
            {can("admin:tunnel:export") && (
              <Button
                variant="outline"
                onClick={() => void handleExport()}
                disabled={exporting}
              >
                <DownloadIcon data-icon="inline-start" />
                {t("admin.common.export")}
              </Button>
            )}
            {can("admin:tunnel:view") && (
              <Button onClick={() => setCreateOpen(true)}>
                <PlusIcon data-icon="inline-start" />
                {t("admin.tunnels.createAction")}
              </Button>
            )}
          </>
        }
      />

      {view === "cards" ? (
        query.isError && !query.data ? (
          <RequestError error={query.error} onRetry={() => void query.refetch()} />
        ) : (
          <>
            {query.isPending && !query.data ? (
              <div className="grid grid-cols-1 gap-4 sm:grid-cols-2 xl:grid-cols-4">
                {Array.from({ length: 8 }, (_, index) => (
                  <div key={index} className="h-56 rounded-lg border border-border bg-card" />
                ))}
              </div>
            ) : rows.length === 0 ? (
              <ListEmpty
                filtered={filtered}
                title={t("admin.tunnels.empty")}
                description={t("admin.tunnels.emptyDescription")}
                noMatchTitle={t("admin.common.noMatch", { resource: t("admin.nav.tunnels") })}
                onClearFilters={clearFilters}
              />
            ) : (
              <div className="grid grid-cols-1 gap-4 sm:grid-cols-2 xl:grid-cols-4">
                {rows.map((tunnel) => (
                  <div
                    key={tunnel.id}
                    className="flex min-w-0 flex-col gap-3 rounded-lg border border-border bg-card p-4"
                  >
                    <div className="flex items-start justify-between gap-2">
                      <div className="flex min-w-0 flex-col">
                        <span className="truncate text-table font-medium">{tunnel.name}</span>
                        <span className="text-ui color-muted">
                          {tunnel.protocol.toUpperCase()} · {tunnel.id}
                        </span>
                      </div>
                      <AdminTunnelStatusCell tunnel={tunnel} />
                    </div>
                    <dl className="grid grid-cols-[4.5rem_minmax(0,1fr)] gap-y-1.5 text-ui">
                      <dt className="color-muted">{t("admin.tunnels.columns.owner")}</dt>
                      <dd className="min-w-0 truncate">{tunnel.userName || "—"}</dd>
                      <dt className="color-muted">{t("admin.tunnels.fields.node")}</dt>
                      <dd className="min-w-0 truncate">{tunnel.nodeName || "—"}</dd>
                      <dt className="color-muted">{t("admin.tunnels.columns.publicEntry")}</dt>
                      <dd className="min-w-0 truncate" title={entryOf(tunnel)}>
                        {entryOf(tunnel)}
                      </dd>
                      <dt className="color-muted">{t("admin.tunnels.columns.localTarget")}</dt>
                      <dd className="min-w-0 truncate">{targetOf(tunnel)}</dd>
                    </dl>
                    <AdminTunnelQuotaCell tunnel={tunnel} cycleDays={cycleDays} />
                    <div className="mt-auto flex items-center justify-between gap-2 border-t border-border pt-3">
                      <span className="text-ui color-muted">
                        {t("admin.tunnels.updatedAt", {
                          time: formatRelativeTime(tunnel.updatedAt, t),
                        })}
                      </span>
                      {actionsFor(tunnel)}
                    </div>
                  </div>
                ))}
              </div>
            )}
            <AdminPagination
              total={total}
              page={list.page}
              pageSize={list.pageSize}
              rowCount={rows.length}
              disabled={query.isFetching}
              onPageChange={list.setPage}
            />
          </>
        )
      ) : (
        <>
          <div className="overflow-hidden rounded-lg border border-border bg-card">
            <DataTable
              caption={t("admin.nav.tunnels")}
              columns={columns}
              result={result}
              getRowId={(tunnel) => tunnel.id}
              empty={
                <ListEmpty
                  filtered={filtered}
                  title={t("admin.tunnels.empty")}
                  description={t("admin.tunnels.emptyDescription")}
                  noMatchTitle={t("admin.common.noMatch", { resource: t("admin.nav.tunnels") })}
                  onClearFilters={clearFilters}
                />
              }
              onRetry={() => void query.refetch()}
            />
          </div>
          {query.data && (
            <AdminPagination
              total={total}
              page={list.page}
              pageSize={list.pageSize}
              rowCount={rows.length}
              disabled={query.isFetching}
              onPageChange={list.setPage}
            />
          )}
        </>
      )}

      {createOpen && (
        <TunnelCreateDialog
          open={createOpen}
          onOpenChange={setCreateOpen}
          canCreate={can("admin:tunnel:view")}
        />
      )}
      {viewTunnel && (
        <TunnelViewDialog
          tunnel={viewTunnel}
          onOpenChange={() => setViewTunnel(undefined)}
        />
      )}
      {editTunnel && (
        <TunnelEditDialog
          key={editTunnel.id}
          tunnel={editTunnel}
          onClose={() => setEditTunnel(undefined)}
        />
      )}
      {grantTunnel && (
        <TunnelGrantDialog
          key={grantTunnel.id}
          tunnel={grantTunnel}
          onClose={() => setGrantTunnel(undefined)}
        />
      )}
      <AdminConfirmDialog
        open={!!deleteTunnel}
        title={t("admin.tunnels.deleteTitle", { name: deleteTunnel?.name ?? "" })}
        description={t("admin.tunnels.deleteDescription")}
        confirmLabel={t("common.actions.delete")}
        destructive
        pending={mutations.remove.isPending}
        error={deleteError}
        onOpenChange={(open) => {
          if (!open && !mutations.remove.isPending) {
            setDeleteTunnel(undefined)
            setDeleteError(undefined)
          }
        }}
        onConfirm={() => {
          if (!deleteTunnel) return
          setDeleteError(undefined)
          mutations.remove
            .mutateAsync(deleteTunnel.id)
            .then(() => {
              notifySuccess(t("admin.tunnels.deleted"))
              setDeleteTunnel(undefined)
            })
            .catch((error: unknown) => setDeleteError(error))
        }}
      />
      <AdminConfirmDialog
        open={!!toggleTunnel}
        title={
          toggleTunnel && isTunnelManuallyStopped(toggleTunnel)
            ? t("admin.tunnels.enableTitle", { name: toggleTunnel?.name ?? "" })
            : t("admin.tunnels.disableTitle", { name: toggleTunnel?.name ?? "" })
        }
        description={
          toggleTunnel && isTunnelManuallyStopped(toggleTunnel)
            ? t("admin.tunnels.enableDescription")
            : t("admin.tunnels.disableDescription")
        }
        confirmLabel={
          toggleTunnel && isTunnelManuallyStopped(toggleTunnel)
            ? t("admin.tunnels.actions.enable")
            : t("admin.tunnels.actions.disable")
        }
        pending={mutations.toggle.isPending}
        error={toggleError}
        onOpenChange={(open) => {
          if (!open && !mutations.toggle.isPending) {
            setToggleTunnel(undefined)
            setToggleError(undefined)
          }
        }}
        onConfirm={() => void confirmToggle()}
      />
    </AdminPage>
  )
}

import { useEffect } from "react"
import { useTranslation } from "react-i18next"
import { useQueryClient } from "@tanstack/react-query"
import {
  CircleCheckIcon,
  CircleDashedIcon,
  CircleXIcon,
  LoaderCircleIcon,
} from "lucide-react"
import { Alert, AlertDescription, AlertTitle } from "@/components/ui/alert"
import { Button } from "@/components/ui/button"
import { DialogFooter } from "@/components/ui/dialog"
import { StatusBadge } from "@/components/base/status-badge"
import { RequestError } from "@/components/base/request-error"
import { AdminNodeStatusBadge } from "./admin-status"
import type { StatusTone } from "@/lib/resource-status"
import {
  adminNodeInstallStateLabelKey,
  adminNodeInstallStepKeys,
  adminNodeInstallStepLabelKey,
  isInstallGatewayRolledBack,
  isTerminalInstallState,
} from "@/lib/admin/node-install"
import { gatewayConnectUrlsText } from "@/lib/admin/node-gateway"
import {
  adminKeys,
  invalidateAdminNodeRelatedCaches,
  useAdminNodeInstallStatus,
} from "@/lib/query/admin"
import type {
  AdminNodeInstallState,
  AdminNodeInstallStep,
  AdminNodeInstallStepStatus,
  AdminNodeItem,
} from "@/lib/api/admin"

function StepStatusIcon({ status }: { status: AdminNodeInstallStepStatus }) {
  if (status === "running") {
    return (
      <LoaderCircleIcon
        aria-hidden="true"
        className="mt-0.5 size-4 shrink-0 animate-spin color-primary"
      />
    )
  }
  if (status === "success") {
    return (
      <CircleCheckIcon
        aria-hidden="true"
        className="mt-0.5 size-4 shrink-0 color-success"
      />
    )
  }
  if (status === "failed") {
    return (
      <CircleXIcon
        aria-hidden="true"
        className="mt-0.5 size-4 shrink-0 color-destructive"
      />
    )
  }
  return (
    <CircleDashedIcon
      aria-hidden="true"
      className="mt-0.5 size-4 shrink-0 color-muted"
    />
  )
}

function InstallStateBadge({ state }: { state: AdminNodeInstallState }) {
  const { t } = useTranslation()
  if (state === "running") {
    return (
      <span className="inline-flex h-5 items-center gap-1 border border-primary/30 bg-primary/10 px-2 text-ui color-primary">
        <LoaderCircleIcon
          aria-hidden="true"
          className="size-3 animate-spin"
        />
        {t(adminNodeInstallStateLabelKey[state])}
      </span>
    )
  }
  const tone: StatusTone =
    state === "success"
      ? "success"
      : state === "failed"
        ? "destructive"
        : "neutral"
  return (
    <StatusBadge tone={tone} confirmed={state !== "pending"}>
      {t(adminNodeInstallStateLabelKey[state])}
    </StatusBadge>
  )
}

export function NodeInstallProgress({
  taskId,
  node: initialNode,
  message: initialMessage,
  onClose,
}: {
  taskId: string
  node?: AdminNodeItem
  message?: string
  onClose: () => void
}) {
  const { t } = useTranslation()
  const client = useQueryClient()
  const query = useAdminNodeInstallStatus(taskId)
  const pollResult = query.data
  const data = pollResult?.data
  const pollError = pollResult?.error
  const state: AdminNodeInstallState = data?.state ?? "pending"
  const node = data?.node ?? initialNode
  const nodeId = node?.id ?? ""
  const message = data?.message || initialMessage || ""
  const nodeStatus = data?.node?.status ?? (state === "failed" ? undefined : initialNode?.status)
  const steps: readonly AdminNodeInstallStep[] = data?.steps.length
    ? data.steps
    : adminNodeInstallStepKeys.map((key) => ({
        key,
        label: "",
        status: "pending" as const,
        detail: "",
      }))
  const nodeStillExists = Boolean(data?.node)
  const gatewayRolledBack = isInstallGatewayRolledBack({
    state,
    steps,
    message,
    nodeStillExists,
  })
  const pollFailed = (pollResult?.failures ?? 0) >= 3 && pollError != null

  useEffect(() => {
    if (state === "failed") {
      invalidateAdminNodeRelatedCaches(client)
      return
    }
    if (state !== "success") return
    let cancelled = false
    const targetId = nodeId
    async function refreshNodesUntilOnline() {
      invalidateAdminNodeRelatedCaches(client)
      for (let attempt = 0; attempt < 5 && !cancelled; attempt += 1) {
        await client.invalidateQueries({ queryKey: adminKeys.all })
        await client.refetchQueries({ queryKey: ["admin", "nodes"] })
        if (!targetId) return
        const rows = client
          .getQueryCache()
          .findAll({ queryKey: ["admin", "nodes"] })
          .flatMap((entry) => {
            const cached = entry.state.data as
              | { nodes?: AdminNodeItem[] }
              | undefined
            return cached?.nodes ?? []
          })
        const current = rows.find((item) => item.id === targetId)
        if (!current || current.status === "online") return
        await new Promise((resolve) => {
          window.setTimeout(resolve, 1000)
        })
      }
    }
    void refreshNodesUntilOnline()
    return () => {
      cancelled = true
    }
  }, [client, nodeId, state])

  return (
    <>
      <div className="flex min-w-0 flex-col gap-2 rounded-md border border-border bg-secondary px-4 py-3">
        <div className="flex flex-wrap items-start justify-between gap-2">
          <div className="flex min-w-0 flex-col gap-1">
            <span className="text-table font-medium wrap-anywhere">
              {node?.name || "—"}
            </span>
            <span className="text-ui color-muted wrap-anywhere">
              {t("admin.nodes.install.nodeId")}：{node?.id || "—"}
            </span>
            <span className="text-ui color-muted wrap-anywhere">
              {t("admin.nodes.install.taskId")}：{taskId}
            </span>
            {node?.gateway && gatewayRolledBack && (
              <p className="text-ui color-muted wrap-anywhere border-t border-border pt-2">
                {t("admin.nodes.install.gatewayRolledBack")}
              </p>
            )}
            {node?.gateway && !gatewayRolledBack && (
              <div className="flex min-w-0 flex-col gap-0.5 border-t border-border pt-2">
                <span className="text-ui font-medium">
                  {t("admin.nodes.install.gateway")}
                </span>
                <span className="text-ui color-muted wrap-anywhere">
                  {t("admin.nodes.gateway.name")}：{node.gateway.name || "—"}
                </span>
                <span className="text-ui color-muted wrap-anywhere">
                  {t("admin.nodes.gateway.id")}：{node.gateway.frpServerId || "—"}
                </span>
                <span className="text-ui color-muted wrap-anywhere">
                  {t("admin.nodes.gateway.defaultAddress")}：
                  {gatewayConnectUrlsText(node.gateway)}
                </span>
              </div>
            )}
          </div>
          <div className="flex flex-wrap items-center gap-2">
            {nodeStatus && <AdminNodeStatusBadge status={nodeStatus} />}
            <InstallStateBadge state={state} />
          </div>
        </div>
      </div>

      {pollFailed && (
        <RequestError
          error={pollError}
          onRetry={() => void query.refetch()}
        />
      )}

      {!isTerminalInstallState(state) && message && (
        <p className="text-ui color-muted wrap-anywhere" role="status">
          {message}
        </p>
      )}

      <ol
        className="flex flex-col gap-2"
        aria-label={t("admin.nodes.install.progressTitle")}
      >
        {steps.map((step) => {
          const labelKey = adminNodeInstallStepLabelKey(step.key)
          const label = labelKey ? t(labelKey) : step.label || step.key
          return (
            <li
              key={step.key}
              className="flex min-w-0 items-start gap-2.5 border border-border px-3 py-2"
            >
              <StepStatusIcon status={step.status} />
              <div className="flex min-w-0 flex-1 flex-col gap-1">
                <span className="text-table font-medium">{label}</span>
                {step.detail && (
                  <p className="text-ui color-muted wrap-anywhere">
                    {step.detail}
                  </p>
                )}
              </div>
            </li>
          )
        })}
      </ol>

      {state === "success" && (
        <Alert className="border-success/40 bg-success/10">
          <CircleCheckIcon className="color-success" />
          <AlertTitle className="text-section color-success">
            {t("admin.nodes.install.successNotice")}
          </AlertTitle>
          {message && (
            <AlertDescription className="text-ui color-muted wrap-anywhere">
              {message}
            </AlertDescription>
          )}
        </Alert>
      )}
      {state === "failed" && (
        <Alert variant="destructive" className="border-destructive/40">
          <CircleXIcon />
          <AlertTitle className="text-section">
            {t("admin.nodes.install.failedNotice")}
          </AlertTitle>
          {message && (
            <AlertDescription className="text-ui wrap-anywhere">
              {message}
            </AlertDescription>
          )}
        </Alert>
      )}

      <DialogFooter>
        {state === "success" ? (
          <Button type="button" onClick={onClose}>
            {t("admin.nodes.install.done")}
          </Button>
        ) : (
          <Button type="button" variant="outline" onClick={onClose}>
            {t("admin.nodes.install.close")}
          </Button>
        )}
      </DialogFooter>
    </>
  )
}

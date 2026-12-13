import { CheckIcon, RefreshCwIcon } from "lucide-react"
import { useTranslation } from "react-i18next"
import { Button } from "@/components/ui/button"
import type { ConsoleTunnel } from "@/lib/console/types"

export function EntryChangePanel({
  tunnel,
  pending,
  onCancel,
  onViewDetail,
}: {
  tunnel: ConsoleTunnel
  pending?: boolean
  onCancel: () => void
  onViewDetail: () => void
}) {
  const { t } = useTranslation()
  const steps = [
    { title: t("console.tunnels.stepReserve"), meta: tunnel.domain ?? tunnel.publicUrl, state: "done" },
    {
      title: t("console.tunnels.stepApply", { device: tunnel.deviceName }),
      meta: t("console.tunnels.stepWaiting"),
      state: "current",
    },
    { title: t("console.tunnels.stepRelease"), meta: t("console.tunnels.stepAuto"), state: "waiting" },
  ]
  return (
    <div className="flex flex-col gap-4 rounded-md border bg-muted/30 p-4 lg:flex-row lg:items-center">
      <div className="flex max-w-sm flex-col gap-1.5">
        <h3 className="flex items-center gap-2 text-section text-warning">
          <RefreshCwIcon aria-hidden className="size-4" />
          {t("console.tunnels.changePending", { name: tunnel.name })}
        </h3>
        <p className="text-ui color-muted">{t("console.tunnels.changePendingDesc")}</p>
      </div>
      <div className="grid min-w-0 flex-1 grid-cols-1 gap-2 sm:grid-cols-3">
        {steps.map((step) => (
          <div
            key={step.title}
            className={
              step.state === "current"
                ? "flex flex-col gap-1 rounded-md border border-warning bg-amber-500/10 p-3"
                : "flex flex-col gap-1 rounded-md border bg-card p-3"
            }
          >
            <span className="flex items-center gap-1 text-ui font-medium">
              {step.state === "done" && <CheckIcon aria-hidden className="size-3.5 color-success" />}
              {step.title}
            </span>
            <span className="truncate font-mono text-ui color-muted">{step.meta}</span>
          </div>
        ))}
      </div>
      <div className="flex shrink-0 flex-row gap-2 lg:flex-col lg:items-end">
        <Button onClick={onViewDetail}>
          {t("console.tunnels.viewDetail")}
        </Button>
        <Button variant="outline" disabled={pending} onClick={onCancel}>
          {t("console.actions.cancelChange")}
        </Button>
      </div>
    </div>
  )
}

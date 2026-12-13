import { DownloadIcon, HardDriveIcon, LaptopIcon } from "lucide-react"
import { Link } from "react-router"
import { useTranslation } from "react-i18next"
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card"
import { Button } from "@/components/ui/button"
import { StatusBadge } from "@/components/base/status-badge"
import type { ConsoleDevice } from "@/lib/console/types"

export function DeviceStatusCard({ devices }: { devices: readonly ConsoleDevice[] }) {
  const { t } = useTranslation()
  return (
    <Card className="min-w-0">
      <CardHeader className="flex-row items-center justify-between border-b pb-3">
        <CardTitle className="text-section">{t("console.dashboard.myDevices")}</CardTitle>
        <Button variant="ghost" className="text-ui" render={<Link to="/console/downloads" />}>
          {t("console.actions.registerDevice")}
        </Button>
      </CardHeader>
      <CardContent className="flex flex-col gap-3">
        {devices.length === 0 ? (
          <div className="flex flex-col gap-3 rounded-md border border-dashed p-4">
            <p className="text-section">{t("console.dashboard.quickStart")}</p>
            <ol className="flex flex-col gap-2">
              {[
                t("console.dashboard.stepDownload"),
                t("console.dashboard.stepConnect"),
                t("console.dashboard.stepCreate"),
              ].map((step, index) => (
                <li key={step} className="flex items-center gap-2 text-ui color-muted">
                  <span className="flex size-5 shrink-0 items-center justify-center rounded-full bg-primary/10 font-mono text-primary">
                    {index + 1}
                  </span>
                  {step}
                </li>
              ))}
            </ol>
            <p className="text-ui color-muted">{t("console.dashboard.noDevicesHint")}</p>
          </div>
        ) : (
          devices.map((device) => (
            <div key={device.id} className="flex items-center gap-3 rounded-md border bg-muted/30 p-3">
              <span className="flex size-9 shrink-0 items-center justify-center rounded-md border bg-card text-muted-foreground">
                {device.system === "windows" ? <LaptopIcon className="size-4" /> : <HardDriveIcon className="size-4" />}
              </span>
              <div className="flex min-w-0 flex-1 flex-col gap-0.5">
                <div className="flex items-center justify-between gap-2">
                  <span className="truncate font-mono text-table font-medium">{device.name}</span>
                  <StatusBadge tone={device.online ? "success" : "neutral"}>
                    {device.online ? t("console.dashboard.online") : t("console.dashboard.offlineAgo")}
                  </StatusBadge>
                </div>
                <span className="text-ui color-muted">
                  {[device.system, device.arch, device.version].filter(Boolean).join(" · ") || t("console.dashboard.agentDevice")}
                </span>
              </div>
            </div>
          ))
        )}
        <div className="flex items-center gap-3 rounded-md bg-primary/5 p-3">
          <DownloadIcon aria-hidden className="size-4 shrink-0 text-primary" />
          <div className="flex min-w-0 flex-col">
            <span className="text-ui font-medium">{t("console.dashboard.connectHint")}</span>
            <Link to="/console/downloads" className="text-link text-ui">
              {t("console.dashboard.goDownloads")}
            </Link>
          </div>
        </div>
      </CardContent>
    </Card>
  )
}

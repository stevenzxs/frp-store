import { useState } from "react"
import { HardDriveIcon, KeyRoundIcon, LaptopIcon, PlusIcon } from "lucide-react"
import { useTranslation } from "react-i18next"
import { formatTimestamp, type Locale } from "@/i18n"
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card"
import { Button } from "@/components/ui/button"
import { FormInput } from "@/components/base/form-input"
import { DangerZone } from "@/components/base/danger-zone"
import { StatusBadge } from "@/components/base/status-badge"
import { ConfigurationChangeDialog } from "@/components/base/configuration-change-dialog"
import { DeleteImpactDialog } from "@/components/base/delete-impact-dialog"
import { RequestError } from "@/components/base/request-error"
import {
  Dialog,
  DialogContent,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog"
import type { ConsoleDevice } from "@/lib/console/types"
import { cn } from "@/lib/utils"

export function DevicePanel({
  devices,
  selectedId,
  onSelect,
  onRegister,
  onRevoke,
  onDelete,
  registering,
  revoking,
  deleting,
}: {
  devices: readonly ConsoleDevice[]
  selectedId?: string
  onSelect: (id: string) => void
  onRegister: (name: string) => Promise<void>
  onRevoke: (id: string, revision: number) => void
  onDelete: (id: string) => Promise<void>
  registering?: boolean
  revoking?: boolean
  deleting?: boolean
}) {
  const { t, i18n } = useTranslation()
  const locale = i18n.resolvedLanguage as Locale
  const [registerOpen, setRegisterOpen] = useState(false)
  const [revokeOpen, setRevokeOpen] = useState(false)
  const [deleteOpen, setDeleteOpen] = useState(false)
  const [name, setName] = useState("")
  const [registerError, setRegisterError] = useState<unknown>()
  const selected = devices.find((d) => d.id === selectedId) ?? devices[0]

  return (
    <Card className="min-w-0">
      <CardHeader className="flex-row items-center justify-between border-b pb-3">
        <CardTitle className="text-section">
          {t("console.downloads.deviceTitle")}
        </CardTitle>
        <Button
          variant="ghost"
          className="text-ui"
          onClick={() => setRegisterOpen(true)}
        >
          <PlusIcon data-icon="inline-start" />
          {t("console.actions.registerDevice")}
        </Button>
      </CardHeader>
      <CardContent className="flex flex-col gap-4">
        <div className="flex flex-col gap-2">
          {devices.map((device) => (
            <button
              key={device.id}
              type="button"
              onClick={() => onSelect(device.id)}
              className={cn(
                "flex items-center gap-3 rounded-md border p-3 text-left",
                selected?.id === device.id
                  ? "border-primary bg-primary/5"
                  : "bg-muted/20 hover:bg-muted/40"
              )}
            >
              {device.system === "windows" ? (
                <LaptopIcon className="size-4 shrink-0 color-muted" />
              ) : (
                <HardDriveIcon className="size-4 shrink-0 color-muted" />
              )}
              <span className="flex min-w-0 flex-1 flex-col gap-0.5">
                <span className="flex items-center justify-between gap-2">
                  <span className="truncate text-table font-mono font-medium">
                    {device.name}
                  </span>
                  <StatusBadge tone={device.online ? "success" : "neutral"}>
                    {device.online
                      ? t("console.dashboard.online")
                      : t("console.dashboard.offlineAgo")}
                  </StatusBadge>
                </span>
                <span className="text-ui color-muted">
                  {[device.system, device.arch, device.version]
                    .filter(Boolean)
                    .join(" · ") ||
                    (device.lastHeartbeat
                      ? t("console.downloads.lastSeenAt", {
                          time:
                            formatTimestamp(
                              BigInt(new Date(device.lastHeartbeat).getTime()),
                              locale
                            ) ?? "—",
                        })
                      : t("console.downloads.neverConnected"))}
                </span>
              </span>
            </button>
          ))}
        </div>
        {selected && (
          <>
            <h3 className="text-section">
              {t("console.downloads.deviceDetail", { name: selected.name })}
            </h3>
            <dl className="flex flex-col gap-2.5 text-table">
              {[
                [t("console.downloads.agentId"), selected.agentId],
                [
                  t("console.downloads.runningTunnels"),
                  t("console.downloads.tunnelCount", {
                    count: selected.tunnelCount,
                  }),
                ],
                [
                  t("console.downloads.credentialStatus"),
                  t("console.downloads.credentialValid"),
                ],
              ].map(([key, value]) => (
                <div
                  key={key}
                  className="flex items-center justify-between gap-3"
                >
                  <dt className="text-ui color-muted">{key}</dt>
                  <dd className="text-ui font-mono">{value}</dd>
                </div>
              ))}
            </dl>
            <div className="flex flex-col gap-1 rounded-md border bg-muted/30 p-3">
              <span className="text-ui font-medium">
                {t("console.downloads.postInstall")}
              </span>
              <code className="text-ui font-mono text-primary">
                {selected.system === "windows"
                  ? "Get-Service frpp-agent-v02"
                  : "systemctl status frpp-agent"}
              </code>
              <span className="text-ui color-muted">
                {t("console.downloads.postInstallHint")}
              </span>
            </div>
            <Button
              variant="outline"
              className="self-start"
              disabled={revoking}
              onClick={() => setRevokeOpen(true)}
            >
              <KeyRoundIcon data-icon="inline-start" />
              {t("console.downloads.revoke")}
            </Button>
            <DangerZone
              description={t("console.downloads.deleteDesc")}
              actionLabel={t("console.downloads.deleteDevice")}
              disabled={selected.tunnelCount > 0}
              disabledReason={
                selected.tunnelCount > 0
                  ? t("console.downloads.deleteBlockedReason", {
                      count: selected.tunnelCount,
                    })
                  : undefined
              }
              onAction={() => setDeleteOpen(true)}
            />
          </>
        )}
      </CardContent>
      <Dialog open={registerOpen} onOpenChange={setRegisterOpen}>
        <DialogContent className="text-body">
          <DialogHeader>
            <DialogTitle className="text-section">
              {t("console.downloads.registerTitle")}
            </DialogTitle>
          </DialogHeader>
          <FormInput
            label={t("console.downloads.deviceNameLabel")}
            description={t("console.downloads.deviceNameDesc")}
            placeholder="nas-home"
            value={name}
            onChange={(e) => setName(e.target.value)}
          />
          {!!registerError && <RequestError error={registerError} />}
          <DialogFooter>
            <Button variant="outline" onClick={() => setRegisterOpen(false)}>
              {t("console.actions.cancel")}
            </Button>
            <Button
              disabled={registering || !name.trim()}
              onClick={async () => {
                setRegisterError(undefined)
                try {
                  await onRegister(name)
                  setName("")
                  setRegisterOpen(false)
                } catch (error) {
                  setRegisterError(error)
                }
              }}
            >
              {t("console.actions.add")}
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>
      {selected && (
        <>
          <ConfigurationChangeDialog
            open={revokeOpen}
            title={t("console.downloads.revokeTitle", { name: selected.name })}
            description={t("console.downloads.revokeDesc")}
            changes={[]}
            confirmLabel={t("console.downloads.revoke")}
            pending={!!revoking}
            onOpenChange={setRevokeOpen}
            onConfirm={() => {
              onRevoke(selected.id, selected.revision ?? 1)
              setRevokeOpen(false)
            }}
          />
          <DeleteImpactDialog
            open={deleteOpen}
            title={t("console.downloads.deleteTitle", { name: selected.name })}
            description={t("console.downloads.deleteDesc")}
            impact={{
              impact: { mode: "free", dependents: [], total: 0 },
              isPending: false,
              error: undefined,
              refetch: () => {},
            }}
            pending={!!deleting}
            onOpenChange={setDeleteOpen}
            onDelete={async () => {
              await onDelete(selected.id)
              setDeleteOpen(false)
            }}
          />
        </>
      )}
    </Card>
  )
}

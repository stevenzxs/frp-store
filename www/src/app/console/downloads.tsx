import { useState } from "react"
import { useTranslation } from "react-i18next"
import {
  ArrowUpRightIcon,
  BookOpenIcon,
  CheckCircleIcon,
  CopyIcon,
  DownloadIcon,
  EyeIcon,
  EyeOffIcon,
  PackageIcon,
  PlusIcon,
  WifiOffIcon,
} from "lucide-react"
import { PageLayout } from "@/components/base/page-layout"
import { RequestError } from "@/components/base/request-error"
import { CodeBlock } from "@/components/base/code-block"
import { CopyButton } from "@/components/base/copy-button"
import { DevicePanel } from "@/components/console/device-panel"
import { Button } from "@/components/ui/button"
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card"
import {
  Dialog,
  DialogContent,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog"
import { Skeleton } from "@/components/ui/skeleton"
import { ToggleGroup, ToggleGroupItem } from "@/components/ui/toggle-group"
import { useQuery } from "@tanstack/react-query"
import {
  artifactFileName,
  buildConsoleInstallCommand,
} from "@/lib/console/downloads"
import {
  useConsoleDeviceCredential,
  useConsoleDevices,
  useDeleteDevice,
  useRegisterDevice,
  useRevokeDevice,
} from "@/lib/console/query"
import type { ConsoleArch, ConsoleSystem } from "@/lib/console/types"
import { agentReleaseURL } from "@/lib/agent-install"
import { platformOptions } from "@/lib/query/platform"
import { notifyFailure, notifySuccess } from "@/lib/notify"

const systems: readonly { value: ConsoleSystem; label: string }[] = [
  { value: "windows", label: "Windows" },
  { value: "linux", label: "Linux" },
  { value: "macos", label: "macOS" },
]
const stepKeys = [
  "console.downloads.step1",
  "console.downloads.step2",
  "console.downloads.step3",
] as const

export function ConsoleDownloadsPage() {
  const { t } = useTranslation()
  const platformQuery = useQuery(platformOptions)
  const devicesQuery = useConsoleDevices()
  const registerMutation = useRegisterDevice()
  const revokeMutation = useRevokeDevice()
  const deleteMutation = useDeleteDevice()
  const [system, setSystem] = useState<ConsoleSystem>("windows")
  const [arch, setArch] = useState<ConsoleArch>("amd64")
  const [selectedDeviceId, setSelectedDeviceId] = useState<string>()
  const [revealSecret, setRevealSecret] = useState(false)
  const [guideOpen, setGuideOpen] = useState(false)
  const [revealIssuedSecret, setRevealIssuedSecret] = useState(false)
  const issuedSecret =
    registerMutation.data?.secret ?? revokeMutation.data?.secret ?? ""

  const releaseTag = platformQuery.data?.agentReleaseTag ?? ""
  const githubProxy = platformQuery.data?.githubProxyUrl ?? ""
  const agentSystem = system === "macos" ? "darwin" : system
  const downloadUrl = releaseTag
    ? agentReleaseURL(agentSystem, arch, releaseTag, githubProxy)
    : ""
  const devices = devicesQuery.data ?? []
  const device = devices.find((d) => d.id === selectedDeviceId) ?? devices[0]
  const apiUrl =
    typeof window !== "undefined"
      ? window.location.origin
      : "https://frp.spacezs.cn"
  const credentialQuery = useConsoleDeviceCredential(device?.agentId)
  const secret = credentialQuery.data ?? ""
  const maskedCommand = device
    ? buildConsoleInstallCommand({
        system,
        device,
        apiUrl,
        secret,
        revealSecret: false,
        downloadUrl,
      })
    : ""
  const fullCommand = device
    ? buildConsoleInstallCommand({
        system,
        device,
        apiUrl,
        secret,
        revealSecret: true,
        downloadUrl,
      })
    : ""
  const displayCommand = revealSecret ? fullCommand : maskedCommand

  return (
    <PageLayout
      title={t("console.downloads.title")}
      description={t("console.downloads.subtitle")}
      actions={
        <>
          <Button variant="outline" onClick={() => setGuideOpen(true)}>
            <BookOpenIcon data-icon="inline-start" />
            {t("console.downloads.guide")}
          </Button>
          <Button
            onClick={() =>
              document
                .querySelector<HTMLButtonElement>("[data-register-device]")
                ?.click()
            }
          >
            <PlusIcon data-icon="inline-start" />
            {t("console.actions.registerDevice")}
          </Button>
        </>
      }
    >
      {platformQuery.error ? (
        <RequestError
          error={platformQuery.error}
          onRetry={() => void platformQuery.refetch()}
        />
      ) : platformQuery.isPending ? (
        <Skeleton className="h-96 w-full" />
      ) : (
        <div className="grid grid-cols-1 items-start gap-4 xl:grid-cols-[minmax(0,1.35fr)_minmax(19rem,1fr)]">
          <div className="flex min-w-0 flex-col gap-4">
            <Card>
              <CardHeader className="flex-row items-center justify-between border-b pb-3">
                <CardTitle className="text-section">
                  {t("console.downloads.packageTitle")}
                </CardTitle>
                <span className="text-table font-mono color-muted">
                  {releaseTag || "—"}
                </span>
              </CardHeader>
              <CardContent className="flex flex-col gap-4">
                <ToggleGroup
                  variant="outline"
                  spacing={0}
                  value={[system]}
                  onValueChange={([value]) => {
                    if (
                      value === "windows" ||
                      value === "linux" ||
                      value === "macos"
                    )
                      setSystem(value)
                  }}
                >
                  {systems.map((item) => (
                    <ToggleGroupItem
                      key={item.value}
                      value={item.value}
                      className="text-ui aria-pressed:border-primary aria-pressed:bg-primary/5 aria-pressed:text-primary"
                    >
                      {item.label}
                    </ToggleGroupItem>
                  ))}
                </ToggleGroup>
                <div className="flex flex-wrap items-center gap-3">
                  <span className="text-ui color-muted">
                    {t("console.downloads.archLabel")}
                  </span>
                  <ToggleGroup
                    variant="outline"
                    spacing={0}
                    value={[arch]}
                    onValueChange={([value]) => {
                      if (value === "amd64" || value === "arm64") setArch(value)
                    }}
                  >
                    <ToggleGroupItem
                      value="amd64"
                      className="text-ui font-mono aria-pressed:bg-primary aria-pressed:text-primary-foreground"
                    >
                      amd64
                    </ToggleGroupItem>
                    <ToggleGroupItem
                      value="arm64"
                      className="text-ui font-mono aria-pressed:bg-primary aria-pressed:text-primary-foreground"
                    >
                      arm64
                    </ToggleGroupItem>
                  </ToggleGroup>
                </div>
                <div className="flex flex-wrap items-center gap-3 rounded-md border bg-muted/30 p-4">
                  <span className="flex size-10 items-center justify-center rounded-md bg-primary/10 text-primary">
                    <PackageIcon className="size-5" />
                  </span>
                  <div className="flex min-w-0 flex-1 flex-col gap-0.5">
                    <span className="truncate text-table font-mono font-medium">
                      {artifactFileName(system, arch)}
                    </span>
                    <span className="text-ui color-muted">{releaseTag}</span>
                  </div>
                  <Button
                    disabled={!downloadUrl}
                    nativeButton={false}
                    render={downloadUrl ? <a href={downloadUrl} /> : undefined}
                  >
                    <DownloadIcon data-icon="inline-start" />
                    {t("console.actions.download")}
                  </Button>
                </div>
              </CardContent>
            </Card>
            <Card>
              <CardHeader className="flex-row items-start justify-between gap-2 border-b pb-3">
                <div className="flex min-w-0 flex-col gap-0.5">
                  <CardTitle className="text-section">
                    {t("console.downloads.commandTitle")}
                  </CardTitle>
                  <span className="text-ui color-muted">
                    {t("console.downloads.commandSub", {
                      device: device?.name ?? "—",
                    })}
                  </span>
                </div>
                <Button
                  variant="outline"
                  onClick={() => setRevealSecret((prev) => !prev)}
                >
                  {revealSecret ? (
                    <EyeOffIcon data-icon="inline-start" />
                  ) : (
                    <EyeIcon data-icon="inline-start" />
                  )}
                  {revealSecret
                    ? t("console.downloads.hideSecret")
                    : t("console.downloads.showSecret")}
                </Button>
              </CardHeader>
              <CardContent className="flex flex-col gap-4">
                {device ? (
                  <CodeBlock
                    label="PowerShell / Shell"
                    value={fullCommand}
                    displayValue={displayCommand}
                    copyLabel={t("console.downloads.copyCommand")}
                  />
                ) : (
                  <p className="text-ui color-muted">
                    {t("console.dashboard.noDevices")}
                  </p>
                )}
                <p className="flex items-center gap-2 text-ui color-muted">
                  <CopyIcon aria-hidden className="size-3.5" />
                  {t("console.downloads.noSecretInUrl")}
                </p>
                <div className="grid grid-cols-1 gap-2 sm:grid-cols-3">
                  {stepKeys.map((key, index) => (
                    <div
                      key={key}
                      className="flex flex-col gap-1 rounded-md bg-muted/40 p-3"
                    >
                      <span className="text-ui font-mono font-medium text-primary">
                        0{index + 1}
                      </span>
                      <span className="text-ui color-muted">{t(key)}</span>
                    </div>
                  ))}
                </div>
                <div className="grid grid-cols-1 gap-2 rounded-md bg-primary/5 p-3 sm:grid-cols-3">
                  {[
                    {
                      icon: WifiOffIcon,
                      label: t("console.downloads.netNoPublicIp"),
                    },
                    {
                      icon: ArrowUpRightIcon,
                      label: t("console.downloads.netOutbound"),
                    },
                    {
                      icon: CheckCircleIcon,
                      label: t("console.downloads.netCompat"),
                    },
                  ].map(({ icon: Icon, label }) => (
                    <span
                      key={label}
                      className="flex items-center gap-2 text-ui color-muted"
                    >
                      <Icon
                        aria-hidden
                        className="size-3.5 shrink-0 text-primary"
                      />
                      {label}
                    </span>
                  ))}
                </div>
              </CardContent>
            </Card>
          </div>
          {devicesQuery.error ? (
            <RequestError
              error={devicesQuery.error}
              onRetry={() => void devicesQuery.refetch()}
            />
          ) : (
            <DevicePanel
              devices={devices}
              selectedId={device?.id}
              onSelect={setSelectedDeviceId}
              registering={registerMutation.isPending}
              revoking={revokeMutation.isPending}
              deleting={deleteMutation.isPending}
              onRegister={async (name) => {
                const created = await registerMutation.mutateAsync(name)
                setSelectedDeviceId(created.id)
                notifySuccess(t("console.downloads.registered"))
              }}
              onRevoke={(id, revision) => {
                revokeMutation.mutate(
                  { id, revision },
                  {
                    onSuccess: () =>
                      notifySuccess(t("console.downloads.revoked")),
                    onError: (error) => notifyFailure(error, t),
                  }
                )
              }}
              onDelete={async (id) => {
                const target = devices.find((item) => item.id === id)
                await deleteMutation.mutateAsync({
                  id,
                  revision: target?.revision ?? 1,
                })
                notifySuccess(t("console.downloads.deviceDeleted"))
              }}
            />
          )}
        </div>
      )}
      <Dialog
        open={!!issuedSecret}
        onOpenChange={(open) => {
          if (!open) {
            registerMutation.reset()
            revokeMutation.reset()
            setRevealIssuedSecret(false)
          }
        }}
      >
        <DialogContent className="text-body">
          <DialogHeader>
            <DialogTitle className="text-section">
              {t("console.downloads.credentialReadyTitle")}
            </DialogTitle>
          </DialogHeader>
          <p className="text-ui color-muted">
            {t("console.downloads.credentialReadyDesc")}
          </p>
          <div className="flex items-center gap-2 rounded-md border bg-muted/30 p-3">
            <code className="min-w-0 flex-1 text-table font-mono break-all">
              {revealIssuedSecret
                ? issuedSecret
                : "••••••••••••••••••••••••••••••••"}
            </code>
            <Button
              type="button"
              variant="outline"
              size="sm"
              onClick={() => setRevealIssuedSecret((v) => !v)}
            >
              {revealIssuedSecret
                ? t("console.downloads.hideSecret")
                : t("console.downloads.showSecret")}
            </Button>
            <CopyButton
              value={issuedSecret}
              label={t("console.actions.copy")}
            />
          </div>
          <DialogFooter>
            <Button
              onClick={() => {
                registerMutation.reset()
                revokeMutation.reset()
                setRevealIssuedSecret(false)
              }}
            >
              {t("console.downloads.done")}
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>
      <Dialog open={guideOpen} onOpenChange={setGuideOpen}>
        <DialogContent className="text-body">
          <DialogHeader>
            <DialogTitle className="text-section">
              {t("console.downloads.guide")}
            </DialogTitle>
          </DialogHeader>
          <ol className="flex flex-col gap-2">
            {stepKeys.map((key, index) => (
              <li key={key} className="text-ui">
                {index + 1}. {t(key)}
              </li>
            ))}
          </ol>
          <p className="text-ui color-muted">{t("console.create.asyncNote")}</p>
          <DialogFooter>
            <Button onClick={() => setGuideOpen(false)}>
              {t("common.actions.cancel")}
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>
    </PageLayout>
  )
}

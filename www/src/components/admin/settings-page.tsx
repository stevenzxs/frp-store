import { useEffect, useState } from "react"
import type { ReactNode } from "react"
import { useTranslation } from "react-i18next"
import { useQueryClient } from "@tanstack/react-query"
import { useStore } from "@nanostores/react"
import {
  CopyIcon,
  RefreshCwIcon,
  RotateCcwIcon,
  SaveIcon,
  SendIcon,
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
import { Field, FieldGroup, FieldLabel } from "@/components/ui/field"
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
import { Switch } from "@/components/ui/switch"
import { ToggleGroup, ToggleGroupItem } from "@/components/ui/toggle-group"
import { RequestError } from "@/components/base/request-error"
import { AdminConfirmDialog, AdminPage } from "./admin-ui"
import { $session } from "@/lib/api/session"
import { resolveSessionPermissions } from "@/lib/authz"
import {
  adminKeys,
  useAdminSettings,
  useAdminSettingsMutations,
} from "@/lib/query/admin"
import type { AdminSettings } from "@/lib/api/admin"
import { copyText } from "@/lib/clipboard"
import { formatDate } from "@/lib/admin/format"
import { setAdminDisplay } from "@/lib/admin/preferences"
import { notifyFailure, notifySuccess } from "@/lib/notify"

function defaultSettingsDraft(
  current: AdminSettings,
  canGeneral: boolean,
  canEmail: boolean
): AdminSettings {
  return {
    ...current,
    general: canGeneral
      ? {
          defaultTheme: "light",
          showFooter: true,
          watermark: false,
        }
      : current.general,
    email: canEmail
      ? {
          ...current.email,
          encryption: "ssl_tls",
          registerEmailCodeEnabled: true,
        }
      : current.email,
    security: canGeneral
      ? {
          ...current.security,
          twoFactorEnabled: false,
          loginFailureLimit: 5,
          loginLockMinutes: 15,
        }
      : current.security,
  }
}

function generalEqual(
  a: AdminSettings["general"],
  b: AdminSettings["general"]
): boolean {
  return (
    a.defaultTheme === b.defaultTheme &&
    a.showFooter === b.showFooter &&
    a.watermark === b.watermark
  )
}

function securityEqual(
  a: AdminSettings["security"],
  b: AdminSettings["security"]
): boolean {
  return (
    a.twoFactorEnabled === b.twoFactorEnabled &&
    a.keyRotationDays === b.keyRotationDays &&
    a.loginFailureLimit === b.loginFailureLimit &&
    a.loginLockMinutes === b.loginLockMinutes
  )
}

function emailEqual(
  a: AdminSettings["email"],
  b: AdminSettings["email"]
): boolean {
  return (
    a.smtpHost === b.smtpHost &&
    a.smtpPort === b.smtpPort &&
    a.fromEmail === b.fromEmail &&
    (a.authCode.trim() === "" || a.authCode === b.authCode) &&
    a.encryption === b.encryption &&
    a.registerEmailCodeEnabled === b.registerEmailCodeEnabled
  )
}

function SettingRow({
  title,
  description,
  children,
  htmlFor,
}: {
  title: string
  description: string
  children: ReactNode
  htmlFor?: string
}) {
  return (
    <div className="flex items-center justify-between gap-4 py-2">
      <div className="flex min-w-0 flex-col gap-1">
        <label
          htmlFor={htmlFor}
          className="text-body font-medium"
        >
          {title}
        </label>
        <span className="text-ui color-muted">{description}</span>
      </div>
      <div className="shrink-0">{children}</div>
    </div>
  )
}

export function AdminSettingsPage() {
  const { t } = useTranslation()
  const client = useQueryClient()
  const session = useStore($session)
  const permissions = resolveSessionPermissions(session)
  const can = (code: string) => permissions.buttonCodes.has(code)
  const query = useAdminSettings()
  const mutations = useAdminSettingsMutations()
  const [draftOverride, setDraftOverride] = useState<AdminSettings | null>(null)
  const draft = draftOverride ?? query.data ?? null
  function setDraft(next: AdminSettings) {
    setDraftOverride(next)
  }
  const [rotateOpen, setRotateOpen] = useState(false)
  const [rotatedKey, setRotatedKey] = useState("")
  const [rotateError, setRotateError] = useState<unknown>()

  useEffect(() => {
    if (query.data) {
      setAdminDisplay({
        showFooter: query.data.general.showFooter,
        watermark: query.data.general.watermark,
      })
    }
  }, [query.data])

  const canGeneral = can("system:setting:update-general")
  const canEmail = can("system:setting:update-email")
  const canSave = canGeneral || canEmail
  const baseline = query.data
  const generalDirty =
    baseline && !generalEqual(draft?.general ?? baseline.general, baseline.general)
  const securityDirty =
    baseline &&
    !securityEqual(draft?.security ?? baseline.security, baseline.security)
  const emailDirty =
    baseline && !emailEqual(draft?.email ?? baseline.email, baseline.email)
  const dirtyGeneral = canGeneral && generalDirty
  const dirtySecurity = canGeneral && securityDirty
  const dirtyEmail = canEmail && emailDirty
  const hasChanges = dirtyGeneral || dirtySecurity || dirtyEmail

  async function save() {
    if (!draft || !canSave || !hasChanges) return
    try {
      const patch: Partial<AdminSettings> = {}
      if (dirtyGeneral) patch.general = draft.general
      if (dirtySecurity) patch.security = draft.security
      if (dirtyEmail) patch.email = draft.email
      const saved = await mutations.update.mutateAsync(patch)
      setDraft(saved)
      client.setQueryData(adminKeys.settings(), saved)
      client.setQueryData(["platform"], (old: unknown) =>
        old && typeof old === "object"
          ? {
              ...old,
              defaultTheme: saved.general.defaultTheme,
              showFooter: saved.general.showFooter,
              pageWatermark: saved.general.watermark,
            }
          : old
      )
      setAdminDisplay({
        showFooter: saved.general.showFooter,
        watermark: saved.general.watermark,
      })
      notifySuccess(t("admin.settings.saved"))
    } catch (error) {
      notifyFailure(error, t)
    }
  }

  async function testEmail() {
    if (!draft) return
    try {
      await mutations.testEmail.mutateAsync(draft.email.fromEmail || undefined)
      notifySuccess(t("admin.settings.testEmailSent"))
    } catch (error) {
      notifyFailure(error, t)
    }
  }

  async function rotateKey() {
    setRotateError(undefined)
    try {
      const result = await mutations.rotateKey.mutateAsync()
      setRotatedKey(result.newKey)
      setRotateOpen(false)
      if (draft) {
        client.setQueryData<AdminSettings>(adminKeys.settings(), (old) =>
          old
            ? {
                ...old,
                security: {
                  ...old.security,
                  lastKeyRotatedAt: result.rotatedAt,
                },
              }
            : old
        )
        setDraft({
          ...draft,
          security: {
            ...draft.security,
            lastKeyRotatedAt: result.rotatedAt,
          },
        })
      }
    } catch (error) {
      setRotateError(error)
    }
  }

  async function copy(value: string) {
    try {
      await copyText(value)
      notifySuccess(t("common.copy.success"))
    } catch (error) {
      notifyFailure(error, t)
    }
  }

  if (query.isError && !query.data)
    return (
      <AdminPage title={t("admin.nav.settings")}>
        <RequestError error={query.error} onRetry={() => void query.refetch()} />
      </AdminPage>
    )

  if (query.isPending || !draft)
    return (
      <AdminPage title={t("admin.nav.settings")}>
        <div className="grid grid-cols-1 gap-5 xl:grid-cols-2">
          <Skeleton className="h-72 w-full" />
          <Skeleton className="h-96 w-full" />
        </div>
      </AdminPage>
    )

  const saving = mutations.update.isPending

  return (
    <AdminPage
      title={t("admin.nav.settings")}
      actions={
        canSave ? (
          <>
            <Button
              variant="outline"
              disabled={saving}
              onClick={() =>
                setDraft(defaultSettingsDraft(draft, canGeneral, canEmail))
              }
            >
              <RotateCcwIcon data-icon="inline-start" />
              {t("common.actions.reset")}
            </Button>
            <Button
              disabled={saving || !hasChanges}
              onClick={() => void save()}
            >
              {saving ? (
                <Spinner data-icon="inline-start" />
              ) : (
                <SaveIcon data-icon="inline-start" />
              )}
              {t("admin.settings.save")}
            </Button>
          </>
        ) : undefined
      }
    >
      {mutations.update.error != null && (
        <RequestError error={mutations.update.error} />
      )}
      <div className="grid grid-cols-1 items-start gap-5 xl:grid-cols-2">
        <div className="flex min-w-0 flex-col gap-5">
          <Card className="min-w-0 gap-0 border-border py-0">
            <CardHeader className="px-5 pt-5 pb-2">
              <CardTitle className="text-section">
                {t("admin.settings.general.title")}
              </CardTitle>
              <span className="mt-1 text-ui color-muted">
                {t("admin.settings.general.description")}
              </span>
            </CardHeader>
            <CardContent className="flex flex-col gap-4 px-5 pb-5">
              <div className="flex flex-col gap-2">
                <div className="flex flex-col gap-1">
                  <span className="text-body font-medium">
                    {t("admin.settings.general.defaultTheme")}
                  </span>
                  <span className="text-ui color-muted">
                    {t("admin.settings.general.defaultThemeDescription")}
                  </span>
                </div>
                <ToggleGroup
                  variant="outline"
                  spacing={0}
                  value={[draft.general.defaultTheme]}
                  disabled={!canGeneral}
                  aria-label={t("admin.settings.general.defaultTheme")}
                  onValueChange={([value]) => {
                    if (value === "light" || value === "dark" || value === "system")
                      setDraft({
                        ...draft,
                        general: { ...draft.general, defaultTheme: value },
                      })
                  }}
                >
                  <ToggleGroupItem
                    value="light"
                    disabled={!canGeneral}
                    className="text-ui aria-pressed:bg-primary aria-pressed:text-primary-foreground"
                  >
                    {t("admin.settings.general.themeLight")}
                  </ToggleGroupItem>
                  <ToggleGroupItem
                    value="dark"
                    disabled={!canGeneral}
                    className="text-ui aria-pressed:bg-primary aria-pressed:text-primary-foreground"
                  >
                    {t("admin.settings.general.themeDark")}
                  </ToggleGroupItem>
                  <ToggleGroupItem
                    value="system"
                    disabled={!canGeneral}
                    className="text-ui aria-pressed:bg-primary aria-pressed:text-primary-foreground"
                  >
                    {t("admin.settings.general.themeSystem")}
                  </ToggleGroupItem>
                </ToggleGroup>
              </div>
              <SettingRow
                title={t("admin.settings.general.showFooter")}
                description={t("admin.settings.general.showFooterDescription")}
                htmlFor="setting-show-footer"
              >
                <Switch
                  id="setting-show-footer"
                  disabled={!canGeneral}
                  checked={draft.general.showFooter}
                  onCheckedChange={(checked) =>
                    setDraft({
                      ...draft,
                      general: { ...draft.general, showFooter: checked },
                    })
                  }
                />
              </SettingRow>
              <SettingRow
                title={t("admin.settings.general.watermark")}
                description={t("admin.settings.general.watermarkDescription")}
                htmlFor="setting-watermark"
              >
                <Switch
                  id="setting-watermark"
                  disabled={!canGeneral}
                  checked={draft.general.watermark}
                  onCheckedChange={(checked) =>
                    setDraft({
                      ...draft,
                      general: { ...draft.general, watermark: checked },
                    })
                  }
                />
              </SettingRow>
            </CardContent>
          </Card>

          <Card className="min-w-0 gap-0 border-border py-0">
            <CardHeader className="px-5 pt-5 pb-2">
              <CardTitle className="text-section">
                {t("admin.settings.security.title")}
              </CardTitle>
              <span className="mt-1 text-ui color-muted">
                {t("admin.settings.security.description")}
              </span>
            </CardHeader>
            <CardContent className="flex flex-col gap-3 px-5 pb-5">
              <SettingRow
                title={t("admin.settings.security.twoFactor")}
                description={t("admin.settings.security.twoFactorDescription")}
                htmlFor="setting-2fa"
              >
                <Switch
                  id="setting-2fa"
                  disabled={!canGeneral}
                  checked={draft.security.twoFactorEnabled}
                  onCheckedChange={(checked) =>
                    setDraft({
                      ...draft,
                      security: { ...draft.security, twoFactorEnabled: checked },
                    })
                  }
                />
              </SettingRow>
              <div className="flex flex-wrap items-center justify-between gap-3 py-2">
                <div className="flex min-w-0 flex-col gap-1">
                  <span className="text-body font-medium">
                    {t("admin.settings.security.keyRotation")}
                  </span>
                  <span className="text-ui color-muted">
                    {draft.security.lastKeyRotatedAt
                      ? t("admin.settings.security.keyRotationDescription", {
                          date: formatDate(draft.security.lastKeyRotatedAt),
                          days: draft.security.keyRotationDays,
                        })
                      : t("admin.settings.security.keyRotationNever", {
                          days: draft.security.keyRotationDays,
                        })}
                  </span>
                </div>
                {can("system:setting:rotate-key") && (
                  <Button
                    variant="outline"
                    onClick={() => {
                      setRotateError(undefined)
                      setRotateOpen(true)
                    }}
                  >
                    <RefreshCwIcon data-icon="inline-start" />
                    {t("admin.settings.security.rotateKey")}
                  </Button>
                )}
              </div>
              <div className="flex flex-col gap-1 py-2">
                <span className="text-body font-medium">
                  {t("admin.settings.security.loginLock")}
                </span>
                <span className="text-ui color-muted">
                  {t("admin.settings.security.loginLockDescription", {
                    limit: draft.security.loginFailureLimit,
                    minutes: draft.security.loginLockMinutes,
                  })}
                </span>
              </div>
            </CardContent>
          </Card>
        </div>

        <Card className="min-w-0 gap-0 border-border py-0">
          <CardHeader className="px-5 pt-5 pb-2">
            <CardTitle className="text-section">
              {t("admin.settings.email.title")}
            </CardTitle>
            <span className="mt-1 text-ui color-muted">
              {t("admin.settings.email.description")}
            </span>
          </CardHeader>
          <CardContent className="flex flex-col gap-4 px-5 pb-5">
            <FieldGroup className="gap-4">
              <Field>
                <FieldLabel className="text-ui" htmlFor="setting-smtp-host">
                  {t("admin.settings.email.smtpHost")}
                </FieldLabel>
                <Input
                  id="setting-smtp-host"
                  disabled={!canEmail}
                  value={draft.email.smtpHost}
                  placeholder="smtp.example.com"
                  onChange={(event) =>
                    setDraft({
                      ...draft,
                      email: { ...draft.email, smtpHost: event.target.value },
                    })
                  }
                />
              </Field>
              <Field>
                <FieldLabel className="text-ui" htmlFor="setting-smtp-port">
                  {t("admin.settings.email.smtpPort")}
                </FieldLabel>
                <Input
                  id="setting-smtp-port"
                  type="number"
                  disabled={!canEmail}
                  min={1}
                  max={65535}
                  value={draft.email.smtpPort}
                  onChange={(event) =>
                    setDraft({
                      ...draft,
                      email: {
                        ...draft.email,
                        smtpPort: Number(event.target.value) || 465,
                      },
                    })
                  }
                />
              </Field>
              <Field>
                <FieldLabel className="text-ui" htmlFor="setting-from-email">
                  {t("admin.settings.email.fromEmail")}
                </FieldLabel>
                <Input
                  id="setting-from-email"
                  type="email"
                  disabled={!canEmail}
                  value={draft.email.fromEmail}
                  placeholder="no-reply@frp.example.com"
                  onChange={(event) =>
                    setDraft({
                      ...draft,
                      email: { ...draft.email, fromEmail: event.target.value },
                    })
                  }
                />
              </Field>
              <Field>
                <FieldLabel className="text-ui" htmlFor="setting-auth-code">
                  {t("admin.settings.email.authCode")}
                </FieldLabel>
                <Input
                  id="setting-auth-code"
                  type="password"
                  disabled={!canEmail}
                  autoComplete="new-password"
                  value={draft.email.authCode}
                  placeholder={
                    draft.email.authCodeConfigured
                      ? "••••••••••••"
                      : t("admin.settings.email.authCodePlaceholder")
                  }
                  onChange={(event) =>
                    setDraft({
                      ...draft,
                      email: { ...draft.email, authCode: event.target.value },
                    })
                  }
                />
              </Field>
              <Field>
                <FieldLabel className="text-ui">
                  {t("admin.settings.email.encryption")}
                </FieldLabel>
                <Select
                  value={draft.email.encryption}
                  readOnly={!canEmail}
                  onValueChange={(value) => {
                    if (
                      value === "ssl_tls" ||
                      value === "starttls" ||
                      value === "none"
                    )
                      setDraft({
                        ...draft,
                        email: { ...draft.email, encryption: value },
                      })
                  }}
                >
                  <SelectTrigger
                    className="w-full"
                    disabled={!canEmail}
                    aria-label={t("admin.settings.email.encryption")}
                  >
                    <SelectValue>
                      {t(
                        draft.email.encryption === "ssl_tls"
                          ? "admin.settings.email.encryptionSslTls"
                          : draft.email.encryption === "starttls"
                            ? "admin.settings.email.encryptionStarttls"
                            : "admin.settings.email.encryptionNone"
                      )}
                    </SelectValue>
                  </SelectTrigger>
                  <SelectContent>
                    <SelectGroup>
                      <SelectItem value="ssl_tls">
                        {t("admin.settings.email.encryptionSslTls")}
                      </SelectItem>
                      <SelectItem value="starttls">
                        {t("admin.settings.email.encryptionStarttls")}
                      </SelectItem>
                      <SelectItem value="none">
                        {t("admin.settings.email.encryptionNone")}
                      </SelectItem>
                    </SelectGroup>
                  </SelectContent>
                </Select>
              </Field>
              <SettingRow
                title={t("admin.settings.email.codeSwitch")}
                description={t("admin.settings.email.codeSwitchDescription")}
                htmlFor="setting-email-code"
              >
                <Switch
                  id="setting-email-code"
                  disabled={!canEmail}
                  checked={draft.email.registerEmailCodeEnabled}
                  onCheckedChange={(checked) =>
                    setDraft({
                      ...draft,
                      email: {
                        ...draft.email,
                        registerEmailCodeEnabled: checked,
                      },
                    })
                  }
                />
              </SettingRow>
            </FieldGroup>
            <div className="flex flex-wrap items-center justify-between gap-2 border-t border-border pt-4">
              {can("system:setting:test-email") && (
                <Button
                  variant="outline"
                  disabled={mutations.testEmail.isPending}
                  onClick={() => void testEmail()}
                >
                  {mutations.testEmail.isPending ? (
                    <Spinner data-icon="inline-start" />
                  ) : (
                    <SendIcon data-icon="inline-start" />
                  )}
                  {t("admin.settings.email.testEmail")}
                </Button>
              )}
            </div>
            <p className="text-ui color-muted">
              {t("admin.settings.email.footerHint")}
            </p>
          </CardContent>
        </Card>
      </div>

      <AdminConfirmDialog
        open={rotateOpen}
        title={t("admin.settings.security.rotateConfirmTitle")}
        description={t("admin.settings.security.rotateConfirmDescription")}
        confirmLabel={t("admin.settings.security.rotateKey")}
        pending={mutations.rotateKey.isPending}
        error={rotateError}
        onOpenChange={(open) => {
          if (!open && !mutations.rotateKey.isPending) setRotateOpen(false)
        }}
        onConfirm={() => void rotateKey()}
      />

      {rotatedKey && (
        <Dialog open onOpenChange={() => setRotatedKey("")}>
          <DialogContent className="sm:max-w-md">
            <DialogHeader>
              <DialogTitle className="text-section">
                {t("admin.settings.security.rotatedTitle")}
              </DialogTitle>
              <DialogDescription className="text-ui">
                {t("admin.settings.security.rotatedDescription")}
              </DialogDescription>
            </DialogHeader>
            <div className="flex items-center gap-2 rounded-lg border border-border bg-secondary p-3">
              <code className="min-w-0 flex-1 font-mono text-body break-all">
                {rotatedKey}
              </code>
              <Button
                type="button"
                variant="outline"
                size="icon-sm"
                aria-label={t("common.actions.copy")}
                onClick={() => void copy(rotatedKey)}
              >
                <CopyIcon className="size-3.5" />
              </Button>
            </div>
            <p className="text-ui color-muted">
              {t("admin.settings.security.rotatedHint")}
            </p>
            <DialogFooter>
              <Button type="button" onClick={() => setRotatedKey("")}>
                {t("admin.common.close")}
              </Button>
            </DialogFooter>
          </DialogContent>
        </Dialog>
      )}
    </AdminPage>
  )
}

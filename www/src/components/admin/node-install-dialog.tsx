import { useRef, useState } from "react"
import type { FormEvent } from "react"
import { useTranslation } from "react-i18next"
import type { ParseKeys } from "i18next"
import { useQuery } from "@tanstack/react-query"
import {
  ChevronDownIcon,
  EyeIcon,
  EyeOffIcon,
  SettingsIcon,
  ShieldAlertIcon,
} from "lucide-react"
import { Button } from "@/components/ui/button"
import {
  Collapsible,
  CollapsibleContent,
  CollapsibleTrigger,
} from "@/components/ui/collapsible"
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
  FieldError,
  FieldGroup,
  FieldLabel,
} from "@/components/ui/field"
import { Input } from "@/components/ui/input"
import {
  InputGroup,
  InputGroupAddon,
  InputGroupButton,
  InputGroupInput,
} from "@/components/ui/input-group"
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
import { RequestError } from "@/components/base/request-error"
import { NodeInstallProgress } from "./node-install-progress"
import { platformOptions } from "@/lib/query/platform"
import {
  useAdminNodeInstall,
  useAdminNodeMutations,
} from "@/lib/query/admin"
import type {
  AdminBinarySource,
  AdminNodeInstallResult,
  AdminNodeItem,
  AdminNodeStatus,
} from "@/lib/api/admin"
import {
  adminBinarySources,
  adminNodeRegions,
  nodeGatewayInputFromForm,
  shouldWarnLoopbackMaster,
  validateNodeInstallForm,
  validateNodeManualForm,
  type NodeGatewayFormField,
  type NodeGatewayFormValues,
  type NodeGatewayValidationErrors,
  type NodeInstallFormField,
  type NodeInstallValidationErrors,
  type NodeManualValidationErrors,
} from "@/lib/admin/node-install"
import {
  createNodeCreateState,
  nodeInstallValuesFromDraft,
  nodeManualValuesFromDraft,
  setNodeCreateMethod,
  updateNodeCreateGateway,
  updateNodeCreateManual,
  updateNodeCreateShared,
  updateNodeCreateSsh,
  type NodeCreateManualState,
  type NodeCreateSharedState,
  type NodeCreateSshState,
  type NodeCreateState,
} from "@/lib/admin/node-create-draft"
import { notifySuccess } from "@/lib/notify"

const manualStatusOptions: readonly {
  value: AdminNodeStatus
  labelKey: ParseKeys
}[] = [
  { value: "online", labelKey: "admin.status.nodeOnline" },
  { value: "maintenance", labelKey: "admin.status.nodeMaintenance" },
  { value: "offline", labelKey: "admin.status.nodeOffline" },
]

const binarySourceOptions: readonly {
  value: AdminBinarySource
  labelKey: ParseKeys
}[] = [
  { value: "auto", labelKey: "admin.nodes.install.binary.auto" },
  { value: "github", labelKey: "admin.nodes.install.binary.github" },
  { value: "master", labelKey: "admin.nodes.install.binary.master" },
]

function DefaultGatewayFields({
  idPrefix,
  values,
  errors,
  disabled,
  onChange,
  onClearError,
}: {
  idPrefix: string
  values: NodeGatewayFormValues
  errors: NodeGatewayValidationErrors
  disabled: boolean
  onChange: (values: NodeGatewayFormValues) => void
  onClearError: (field: NodeGatewayFormField) => void
}) {
  const { t } = useTranslation()
  return (
    <div className="flex flex-col gap-3 rounded-md border border-border bg-muted/40 p-3">
      <div className="flex flex-col gap-1">
        <h3 className="text-section">{t("admin.nodes.gateway.title")}</h3>
        <p className="text-ui color-muted">
          {t("admin.nodes.gateway.description")}
        </p>
      </div>
      <Field
        data-disabled={disabled}
        data-invalid={!!errors.gatewayConnectUrl}
      >
        <FieldLabel
          className="text-ui"
          htmlFor={`${idPrefix}-gateway-connect-url`}
        >
          {t("admin.nodes.gateway.fields.connectUrl")}
        </FieldLabel>
        <Input
          id={`${idPrefix}-gateway-connect-url`}
          autoComplete="off"
          value={values.gatewayConnectUrl}
          onChange={(event) => {
            onChange({ ...values, gatewayConnectUrl: event.target.value })
            onClearError("gatewayConnectUrl")
          }}
          placeholder={t("admin.nodes.gateway.fields.connectUrlPlaceholder")}
          disabled={disabled}
          aria-invalid={!!errors.gatewayConnectUrl}
        />
        <FieldDescription className="text-ui">
          {t("admin.nodes.gateway.fields.connectUrlHint")}
        </FieldDescription>
        {errors.gatewayConnectUrl && (
          <FieldError className="text-ui">
            {t(errors.gatewayConnectUrl)}
          </FieldError>
        )}
      </Field>
      <div className="grid grid-cols-1 gap-4 sm:grid-cols-[minmax(0,1fr)_8rem]">
        <Field data-disabled={disabled} data-invalid={!!errors.gatewayBindAddr}>
          <FieldLabel
            className="text-ui"
            htmlFor={`${idPrefix}-gateway-bind-addr`}
          >
            {t("admin.nodes.gateway.fields.bindAddr")}
          </FieldLabel>
          <Input
            id={`${idPrefix}-gateway-bind-addr`}
            autoComplete="off"
            value={values.gatewayBindAddr}
            onChange={(event) => {
              onChange({ ...values, gatewayBindAddr: event.target.value })
              onClearError("gatewayBindAddr")
            }}
            placeholder={t("admin.nodes.gateway.fields.bindAddrPlaceholder")}
            disabled={disabled}
            aria-invalid={!!errors.gatewayBindAddr}
          />
          <FieldDescription className="text-ui">
            {t("admin.nodes.gateway.fields.bindAddrHint")}
          </FieldDescription>
          {errors.gatewayBindAddr && (
            <FieldError className="text-ui">
              {t(errors.gatewayBindAddr)}
            </FieldError>
          )}
        </Field>
        <Field data-disabled={disabled} data-invalid={!!errors.gatewayBindPort}>
          <FieldLabel
            className="text-ui"
            htmlFor={`${idPrefix}-gateway-bind-port`}
          >
            {t("admin.nodes.gateway.fields.bindPort")}
          </FieldLabel>
          <Input
            id={`${idPrefix}-gateway-bind-port`}
            type="number"
            inputMode="numeric"
            min={1}
            max={65535}
            value={values.gatewayBindPort}
            onChange={(event) => {
              onChange({ ...values, gatewayBindPort: event.target.value })
              onClearError("gatewayBindPort")
            }}
            placeholder={t("admin.nodes.gateway.fields.bindPortPlaceholder")}
            disabled={disabled}
            aria-invalid={!!errors.gatewayBindPort}
          />
          {errors.gatewayBindPort && (
            <FieldError className="text-ui">
              {t(errors.gatewayBindPort)}
            </FieldError>
          )}
        </Field>
      </div>
      <p className="text-ui color-muted">
        {t("admin.nodes.gateway.sharingNote")}
      </p>
    </div>
  )
}

function ManualNodeForm({
  state,
  onSharedChange,
  onGatewayChange,
  onManualChange,
  onOpenChange,
  onBusyChange,
}: {
  state: NodeCreateState
  onSharedChange: (patch: Partial<NodeCreateSharedState>) => void
  onGatewayChange: (patch: Partial<NodeGatewayFormValues>) => void
  onManualChange: (patch: Partial<NodeCreateManualState>) => void
  onOpenChange: (open: boolean) => void
  onBusyChange: (busy: boolean) => void
}) {
  const { t } = useTranslation()
  const mutations = useAdminNodeMutations()
  const submitLock = useRef(false)
  const [errors, setErrors] = useState<NodeManualValidationErrors>({})
  const pending = mutations.create.isPending
  const { draft } = state
  const { name, region, remark, gateway } = draft.shared
  const { code, status } = draft.manual
  const statusLabel = (value: AdminNodeStatus) =>
    t(
      manualStatusOptions.find((item) => item.value === value)?.labelKey ??
        "admin.status.nodeOnline"
    )
  function clearError(field: keyof NodeManualValidationErrors) {
    setErrors((prev) => {
      if (!prev[field]) return prev
      const next = { ...prev }
      delete next[field]
      return next
    })
  }
  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    if (submitLock.current || pending) return
    const nextErrors = validateNodeManualForm(nodeManualValuesFromDraft(draft))
    setErrors(nextErrors)
    if (Object.keys(nextErrors).length > 0) return
    submitLock.current = true
    onBusyChange(true)
    let created = false
    try {
      await mutations.create.mutateAsync({
        name: draft.shared.name.trim(),
        code: draft.manual.code.trim(),
        region: draft.shared.region,
        status: draft.manual.status,
        remark: draft.shared.remark.trim(),
        gateway: nodeGatewayInputFromForm(draft.shared.gateway),
      })
      notifySuccess(t("admin.nodes.created"))
      created = true
    } catch {
      // 错误在弹窗内展示。
    } finally {
      submitLock.current = false
      onBusyChange(false)
    }
    if (created) onOpenChange(false)
  }
  return (
    <form
      onSubmit={submit}
      noValidate
      className="flex flex-col gap-4"
      aria-busy={pending}
    >
      <FieldGroup className="gap-4">
        <Field data-disabled={pending} data-invalid={!!errors.name}>
          <FieldLabel className="text-ui" htmlFor="node-manual-name">
            {t("admin.nodes.fields.name")}
          </FieldLabel>
          <Input
            id="node-manual-name"
            name="name"
            value={name}
            onChange={(event) => {
              onSharedChange({ name: event.target.value })
              clearError("name")
            }}
            placeholder={t("admin.nodes.fields.namePlaceholder")}
            disabled={pending}
            aria-invalid={!!errors.name}
          />
          {errors.name && (
            <FieldError className="text-ui">{t(errors.name)}</FieldError>
          )}
        </Field>
        <Field data-disabled={pending}>
          <FieldLabel className="text-ui" htmlFor="node-manual-code">
            {t("admin.nodes.fields.code")}
          </FieldLabel>
          <Input
            id="node-manual-code"
            name="code"
            value={code}
            onChange={(event) => onManualChange({ code: event.target.value })}
            placeholder={t("admin.nodes.fields.codePlaceholder")}
            disabled={pending}
          />
        </Field>
        <Field data-disabled={pending}>
          <FieldLabel className="text-ui">
            {t("admin.nodes.fields.region")}
          </FieldLabel>
          <Select
            value={region}
            readOnly={pending}
            onValueChange={(value) => {
              if (value !== null) onSharedChange({ region: String(value) })
            }}
          >
            <SelectTrigger
              className="w-full"
              aria-label={t("admin.nodes.fields.region")}
            >
              <SelectValue>{region}</SelectValue>
            </SelectTrigger>
            <SelectContent>
              <SelectGroup>
                {adminNodeRegions.map((item) => (
                  <SelectItem key={item} value={item}>
                    {item}
                  </SelectItem>
                ))}
              </SelectGroup>
            </SelectContent>
          </Select>
        </Field>
        <Field data-disabled={pending}>
          <FieldLabel className="text-ui">
            {t("admin.nodes.fields.status")}
          </FieldLabel>
          <Select
            value={status}
            readOnly={pending}
            onValueChange={(value) => {
              if (value !== null)
                onManualChange({ status: value as AdminNodeStatus })
            }}
          >
            <SelectTrigger
              className="w-full"
              aria-label={t("admin.nodes.fields.status")}
            >
              <SelectValue>{statusLabel(status)}</SelectValue>
            </SelectTrigger>
            <SelectContent>
              <SelectGroup>
                {manualStatusOptions.map((item) => (
                  <SelectItem key={item.value} value={item.value}>
                    {t(item.labelKey)}
                  </SelectItem>
                ))}
              </SelectGroup>
            </SelectContent>
          </Select>
        </Field>
        <Field data-disabled={pending}>
          <FieldLabel className="text-ui" htmlFor="node-manual-remark">
            {t("admin.nodes.fields.remark")}
          </FieldLabel>
          <Input
            id="node-manual-remark"
            name="remark"
            value={remark}
            onChange={(event) =>
              onSharedChange({ remark: event.target.value })
            }
            placeholder={t("admin.nodes.fields.remarkPlaceholder")}
            disabled={pending}
          />
        </Field>
        <DefaultGatewayFields
          idPrefix="node-manual"
          values={gateway}
          errors={errors}
          disabled={pending}
          onChange={(values) => onGatewayChange(values)}
          onClearError={clearError}
        />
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
        <Button type="submit" disabled={pending}>
          {pending && <Spinner data-icon="inline-start" />}
          {t("admin.common.create")}
        </Button>
      </DialogFooter>
    </form>
  )
}

function SshInstallForm({
  state,
  onSharedChange,
  onGatewayChange,
  onSshChange,
  onStarted,
  onOpenChange,
  onBusyChange,
}: {
  state: NodeCreateState
  onSharedChange: (patch: Partial<NodeCreateSharedState>) => void
  onGatewayChange: (patch: Partial<NodeGatewayFormValues>) => void
  onSshChange: (patch: Partial<NodeCreateSshState>) => void
  onStarted: (result: AdminNodeInstallResult) => void
  onOpenChange: (open: boolean) => void
  onBusyChange: (busy: boolean) => void
}) {
  const { t } = useTranslation()
  const install = useAdminNodeInstall()
  const platform = useQuery(platformOptions)
  const submitLock = useRef(false)
  const [errors, setErrors] = useState<NodeInstallValidationErrors>({})
  const [submitting, setSubmitting] = useState(false)
  const pending = submitting || install.isPending
  const { draft } = state
  const { name, region, remark, gateway } = draft.shared
  const {
    sshHost,
    sshPort,
    sshUser,
    sshPassword,
    revealPassword,
    apiUrl,
    releaseTag,
    binarySource,
  } = draft.ssh
  const currentReleaseTag = platform.data?.agentReleaseTag || "alpha"
  const currentHostname =
    typeof window === "undefined" ? "" : window.location.hostname
  const showLoopbackHint = shouldWarnLoopbackMaster(apiUrl, currentHostname)
  const autoLoopbackHint = !apiUrl.trim() && showLoopbackHint
  const binarySourceLabel = (value: AdminBinarySource) =>
    t(
      binarySourceOptions.find((item) => item.value === value)?.labelKey ??
        "admin.nodes.install.binary.auto"
    )

  function clearError(field: NodeInstallFormField) {
    setErrors((prev) => {
      if (!prev[field]) return prev
      const next = { ...prev }
      delete next[field]
      return next
    })
  }

  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    if (submitLock.current || pending) return
    const values = nodeInstallValuesFromDraft(draft)
    const nextErrors = validateNodeInstallForm(values)
    setErrors(nextErrors)
    if (Object.keys(nextErrors).length > 0) return
    submitLock.current = true
    setSubmitting(true)
    onBusyChange(true)
    install.reset()
    try {
      const result = await install.mutateAsync({
        name: draft.shared.name.trim(),
        region: draft.shared.region,
        remark: draft.shared.remark.trim(),
        sshHost: draft.ssh.sshHost.trim(),
        sshPort: Number(draft.ssh.sshPort.trim()),
        sshUser: draft.ssh.sshUser.trim(),
        sshPassword: draft.ssh.sshPassword,
        apiUrl: draft.ssh.apiUrl.trim() || undefined,
        releaseTag: draft.ssh.releaseTag.trim() || undefined,
        binarySource: draft.ssh.binarySource,
        gateway: nodeGatewayInputFromForm(draft.shared.gateway),
      })
      onSshChange({ sshPassword: "" })
      onStarted(result)
    } catch {
      // 错误在表单内展示，密码输入会被清空。
    } finally {
      onSshChange({ sshPassword: "" })
      setSubmitting(false)
      submitLock.current = false
      onBusyChange(false)
    }
  }

  return (
    <form
      onSubmit={submit}
      noValidate
      className="flex flex-col gap-4"
      aria-busy={pending}
    >
      <FieldGroup className="gap-4">
        <Field data-disabled={pending} data-invalid={!!errors.name}>
          <FieldLabel className="text-ui" htmlFor="node-install-name">
            {t("admin.nodes.fields.name")}
          </FieldLabel>
          <Input
            id="node-install-name"
            value={name}
            onChange={(event) => {
              onSharedChange({ name: event.target.value })
              clearError("name")
            }}
            placeholder={t("admin.nodes.fields.namePlaceholder")}
            maxLength={255}
            disabled={pending}
            aria-invalid={!!errors.name}
          />
          {errors.name && (
            <FieldError className="text-ui">{t(errors.name)}</FieldError>
          )}
        </Field>
        <div className="grid grid-cols-1 gap-4 sm:grid-cols-2">
          <Field data-disabled={pending}>
            <FieldLabel className="text-ui">
              {t("admin.nodes.fields.region")}
            </FieldLabel>
            <Select
              value={region}
              readOnly={pending}
              onValueChange={(value) => {
                if (value !== null) onSharedChange({ region: String(value) })
              }}
            >
              <SelectTrigger
                className="w-full"
                aria-label={t("admin.nodes.fields.region")}
              >
                <SelectValue>{region}</SelectValue>
              </SelectTrigger>
              <SelectContent>
                <SelectGroup>
                  {adminNodeRegions.map((item) => (
                    <SelectItem key={item} value={item}>
                      {item}
                    </SelectItem>
                  ))}
                </SelectGroup>
              </SelectContent>
            </Select>
          </Field>
          <Field data-disabled={pending}>
            <FieldLabel className="text-ui" htmlFor="node-install-remark">
              {t("admin.nodes.fields.remark")}
            </FieldLabel>
            <Input
              id="node-install-remark"
              value={remark}
              onChange={(event) =>
                onSharedChange({ remark: event.target.value })
              }
              placeholder={t("admin.nodes.fields.remarkPlaceholder")}
              disabled={pending}
            />
          </Field>
        </div>
        <DefaultGatewayFields
          idPrefix="node-install"
          values={gateway}
          errors={errors}
          disabled={pending}
          onChange={(values) => onGatewayChange(values)}
          onClearError={clearError}
        />
        <div className="grid grid-cols-1 gap-4 sm:grid-cols-[minmax(0,1fr)_7rem]">
          <Field data-disabled={pending} data-invalid={!!errors.sshHost}>
            <FieldLabel className="text-ui" htmlFor="node-install-host">
              {t("admin.nodes.install.fields.sshHost")}
            </FieldLabel>
            <Input
              id="node-install-host"
              value={sshHost}
              onChange={(event) => {
                onSshChange({ sshHost: event.target.value })
                clearError("sshHost")
              }}
              placeholder={t("admin.nodes.install.fields.sshHostPlaceholder")}
              disabled={pending}
              aria-invalid={!!errors.sshHost}
            />
            {errors.sshHost && (
              <FieldError className="text-ui">{t(errors.sshHost)}</FieldError>
            )}
          </Field>
          <Field data-disabled={pending} data-invalid={!!errors.sshPort}>
            <FieldLabel className="text-ui" htmlFor="node-install-port">
              {t("admin.nodes.install.fields.sshPort")}
            </FieldLabel>
            <Input
              id="node-install-port"
              type="number"
              inputMode="numeric"
              min={1}
              max={65535}
              value={sshPort}
              onChange={(event) => {
                onSshChange({ sshPort: event.target.value })
                clearError("sshPort")
              }}
              disabled={pending}
              aria-invalid={!!errors.sshPort}
            />
            {errors.sshPort && (
              <FieldError className="text-ui">{t(errors.sshPort)}</FieldError>
            )}
          </Field>
        </div>
        <div className="grid grid-cols-1 gap-4 sm:grid-cols-2">
          <Field data-disabled={pending} data-invalid={!!errors.sshUser}>
            <FieldLabel className="text-ui" htmlFor="node-install-user">
              {t("admin.nodes.install.fields.sshUser")}
            </FieldLabel>
            <Input
              id="node-install-user"
              autoComplete="off"
              value={sshUser}
              onChange={(event) => {
                onSshChange({ sshUser: event.target.value })
                clearError("sshUser")
              }}
              placeholder={t("admin.nodes.install.fields.sshUserPlaceholder")}
              disabled={pending}
              aria-invalid={!!errors.sshUser}
            />
            {errors.sshUser && (
              <FieldError className="text-ui">{t(errors.sshUser)}</FieldError>
            )}
          </Field>
          <Field data-disabled={pending} data-invalid={!!errors.sshPassword}>
            <FieldLabel className="text-ui" htmlFor="node-install-password">
              {t("admin.nodes.install.fields.sshPassword")}
            </FieldLabel>
            <InputGroup>
              <InputGroupInput
                id="node-install-password"
                type={revealPassword ? "text" : "password"}
                autoComplete="new-password"
                value={sshPassword}
                onChange={(event) => {
                  onSshChange({ sshPassword: event.target.value })
                  clearError("sshPassword")
                }}
                disabled={pending}
                aria-invalid={!!errors.sshPassword}
              />
              <InputGroupAddon align="inline-end">
                <InputGroupButton
                  size="icon-xs"
                  disabled={pending}
                  aria-label={t(
                    revealPassword
                      ? "admin.auth.hidePassword"
                      : "admin.auth.showPassword"
                  )}
                  aria-pressed={revealPassword}
                  onClick={() =>
                    onSshChange({ revealPassword: !revealPassword })
                  }
                >
                  {revealPassword ? <EyeOffIcon /> : <EyeIcon />}
                </InputGroupButton>
              </InputGroupAddon>
            </InputGroup>
            {errors.sshPassword && (
              <FieldError className="text-ui">
                {t(errors.sshPassword)}
              </FieldError>
            )}
          </Field>
        </div>
      </FieldGroup>

      <div className="flex items-start gap-2 rounded-md border border-border bg-muted/40 px-3 py-2">
        <ShieldAlertIcon
          aria-hidden="true"
          className="mt-0.5 size-4 shrink-0 color-muted"
        />
        <p className="text-ui color-muted">
          {t("admin.nodes.install.securityNote")}
        </p>
      </div>

      <Collapsible className="border border-border">
        <CollapsibleTrigger
          render={
            <Button
              type="button"
              variant="ghost"
              className="w-full justify-between text-ui"
            />
          }
        >
          <span className="flex items-center gap-2">
            <SettingsIcon aria-hidden="true" className="size-4" />
            {t("admin.nodes.install.fields.advancedOptions")}
          </span>
          <ChevronDownIcon
            data-icon="inline-end"
            className="in-aria-expanded:rotate-180"
          />
        </CollapsibleTrigger>
        <CollapsibleContent>
          <FieldGroup className="gap-4 border-t border-border p-4">
            <Field data-disabled={pending} data-invalid={!!errors.apiUrl}>
              <FieldLabel className="text-ui" htmlFor="node-install-api-url">
                {t("admin.nodes.install.fields.apiUrl")}
              </FieldLabel>
              <Input
                id="node-install-api-url"
                value={apiUrl}
                onChange={(event) => {
                  onSshChange({ apiUrl: event.target.value })
                  clearError("apiUrl")
                }}
                placeholder={t(
                  "admin.nodes.install.fields.apiUrlPlaceholder"
                )}
                disabled={pending}
                aria-invalid={!!errors.apiUrl}
              />
              <FieldDescription className="text-ui">
                {t("admin.nodes.install.fields.apiUrlDescription")}
              </FieldDescription>
              {showLoopbackHint && !autoLoopbackHint && (
                <p className="text-ui color-warning">
                  {t("admin.nodes.install.loopbackHint")}
                </p>
              )}
              {errors.apiUrl && (
                <FieldError className="text-ui">{t(errors.apiUrl)}</FieldError>
              )}
            </Field>
            <Field data-disabled={pending} data-invalid={!!errors.releaseTag}>
              <FieldLabel className="text-ui" htmlFor="node-install-tag">
                {t("admin.nodes.install.fields.releaseTag")}
              </FieldLabel>
              <Input
                id="node-install-tag"
                value={releaseTag}
                onChange={(event) => {
                  onSshChange({ releaseTag: event.target.value })
                  clearError("releaseTag")
                }}
                placeholder={t(
                  "admin.nodes.install.fields.releaseTagPlaceholder",
                  { tag: currentReleaseTag }
                )}
                disabled={pending}
                aria-invalid={!!errors.releaseTag}
              />
              <FieldDescription className="text-ui">
                {t("admin.nodes.install.fields.releaseTagDescription")}
              </FieldDescription>
              {errors.releaseTag && (
                <FieldError className="text-ui">
                  {t(errors.releaseTag)}
                </FieldError>
              )}
            </Field>
            <Field data-disabled={pending}>
              <FieldLabel className="text-ui">
                {t("admin.nodes.install.fields.binarySource")}
              </FieldLabel>
              <Select
                value={binarySource}
                readOnly={pending}
                onValueChange={(value) => {
                  if (value !== null)
                    onSshChange({
                      binarySource: value as AdminBinarySource,
                    })
                }}
              >
                <SelectTrigger
                  className="w-full"
                  aria-label={t("admin.nodes.install.fields.binarySource")}
                >
                  <SelectValue>
                    {binarySourceLabel(binarySource)}
                  </SelectValue>
                </SelectTrigger>
                <SelectContent>
                  <SelectGroup>
                    {adminBinarySources.map((item) => (
                      <SelectItem key={item} value={item}>
                        {t(
                          binarySourceOptions.find(
                            (option) => option.value === item
                          )?.labelKey ??
                            "admin.nodes.install.binary.auto"
                        )}
                      </SelectItem>
                    ))}
                  </SelectGroup>
                </SelectContent>
              </Select>
            </Field>
          </FieldGroup>
        </CollapsibleContent>
      </Collapsible>

      {autoLoopbackHint && (
        <p className="text-ui color-warning">
          {t("admin.nodes.install.loopbackHint")}
        </p>
      )}

      {install.error != null && <RequestError error={install.error} />}

      <DialogFooter>
        <Button
          type="button"
          variant="outline"
          disabled={pending}
          onClick={() => onOpenChange(false)}
        >
          {t("common.actions.cancel")}
        </Button>
        <Button type="submit" disabled={pending}>
          {pending && <Spinner data-icon="inline-start" />}
          {t("admin.nodes.install.submit")}
        </Button>
      </DialogFooter>
    </form>
  )
}

export function AdminNodeCreateDialog({
  open,
  onOpenChange,
}: {
  open: boolean
  onOpenChange: (open: boolean) => void
}) {
  const { t } = useTranslation()
  const [state, setState] = useState<NodeCreateState>(createNodeCreateState)
  const [task, setTask] = useState<{
    taskId: string
    node?: AdminNodeItem
    message: string
  } | null>(null)
  const [busy, setBusy] = useState(false)
  const method = state.method

  function handleSharedChange(patch: Partial<NodeCreateSharedState>) {
    setState((previous) => updateNodeCreateShared(previous, patch))
  }
  function handleGatewayChange(patch: Partial<NodeGatewayFormValues>) {
    setState((previous) => updateNodeCreateGateway(previous, patch))
  }
  function handleManualChange(patch: Partial<NodeCreateManualState>) {
    setState((previous) => updateNodeCreateManual(previous, patch))
  }
  function handleSshChange(patch: Partial<NodeCreateSshState>) {
    setState((previous) => updateNodeCreateSsh(previous, patch))
  }

  function handleOpenChange(next: boolean) {
    if (!next && busy) return
    onOpenChange(next)
  }

  return (
    <Dialog open={open} onOpenChange={handleOpenChange}>
      <DialogContent className="max-h-[calc(100dvh-2rem)] overflow-y-auto sm:max-w-lg">
        <DialogHeader>
          <DialogTitle className="text-section">
            {task
              ? t("admin.nodes.install.progressTitle")
              : t("admin.nodes.createTitle")}
          </DialogTitle>
          <DialogDescription className="text-ui">
            {task
              ? t("admin.nodes.install.progressDescription")
              : method === "ssh"
                ? t("admin.nodes.install.formDescription")
                : t("admin.nodes.createDescription")}
          </DialogDescription>
        </DialogHeader>
        {task ? (
          <NodeInstallProgress
            taskId={task.taskId}
            node={task.node}
            message={task.message}
            onClose={() => onOpenChange(false)}
          />
        ) : (
          <div className="flex flex-col gap-4">
            <div className="flex flex-wrap items-center gap-2">
              <span className="text-ui color-muted">
                {t("admin.nodes.install.methodLabel")}
              </span>
              <ToggleGroup
                variant="outline"
                spacing={0}
                value={[method]}
                aria-label={t("admin.nodes.install.methodLabel")}
                disabled={busy}
                onValueChange={([value]) => {
                  if (value === "ssh" || value === "manual")
                    setState((previous) =>
                      setNodeCreateMethod(previous, value)
                    )
                }}
              >
                <ToggleGroupItem
                  value="ssh"
                  className="text-ui aria-pressed:border-primary aria-pressed:bg-primary/5 aria-pressed:text-primary"
                >
                  {t("admin.nodes.install.methodSsh")}
                </ToggleGroupItem>
                <ToggleGroupItem
                  value="manual"
                  className="text-ui aria-pressed:border-primary aria-pressed:bg-primary/5 aria-pressed:text-primary"
                >
                  {t("admin.nodes.install.methodManual")}
                </ToggleGroupItem>
              </ToggleGroup>
            </div>
            {method === "ssh" ? (
              <SshInstallForm
                state={state}
                onSharedChange={handleSharedChange}
                onGatewayChange={handleGatewayChange}
                onSshChange={handleSshChange}
                onStarted={(result) =>
                  setTask({
                    taskId: result.taskId,
                    node: result.node,
                    message: result.message,
                  })
                }
                onOpenChange={onOpenChange}
                onBusyChange={setBusy}
              />
            ) : (
              <ManualNodeForm
                state={state}
                onSharedChange={handleSharedChange}
                onGatewayChange={handleGatewayChange}
                onManualChange={handleManualChange}
                onOpenChange={onOpenChange}
                onBusyChange={setBusy}
              />
            )}
          </div>
        )}
      </DialogContent>
    </Dialog>
  )
}

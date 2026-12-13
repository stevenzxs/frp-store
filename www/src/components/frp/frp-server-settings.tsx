import { useState, useEffect } from "react"
import { useTranslation } from "react-i18next"
import type { FRPServerInfo } from "@/lib/pb/types_frp"
import { FRPDesiredState, FRPServerSharing } from "@/lib/pb/types_frp"
import { UpdateFRPServerRequest } from "@/lib/pb/api_frp"
import { FormInput } from "@/components/base/form-input"
import { AgentCombobox } from "@/components/agent/agent-combobox"
import { RequestError } from "@/components/base/request-error"
import { ConfigurationLayout } from "@/components/base/configuration-layout"
import { Button } from "@/components/ui/button"
import { Checkbox } from "@/components/ui/checkbox"
import {
  FieldGroup,
  Field,
  FieldDescription,
  FieldLabel,
} from "@/components/ui/field"
import { Input } from "@/components/ui/input"
import { Switch } from "@/components/ui/switch"
import { useQuery } from "@tanstack/react-query"
import { agentNameOptions } from "@/lib/query/agent"
import { ConfigurationChangeDialog } from "@/components/base/configuration-change-dialog"
import { DangerZone } from "@/components/base/danger-zone"
import { PageActions } from "@/components/base/page-layout"
import { useDraftBaseline } from "@/hooks/use-draft-baseline"
import { FRPServerDeleteDialog } from "./frp-server-delete"
import { FRPServerStopDialog } from "./frp-server-stop-dialog"
import type { DraftBaselineRules } from "@/lib/draft-baseline"

const SHARING_PROTOCOLS = ["tcp", "udp", "http", "https"] as const

type SettingsDraft = {
  name: string
  agentId: string
  sharingEnabled: boolean
  sharingProtocols: string[]
  sharingStart: string
  sharingEnd: string
  sharingBandwidth: string
  sharingNote: string
}

function normalizeSharingProtocols(protocols?: readonly string[]): string[] {
  const selected = SHARING_PROTOCOLS.filter((protocol) =>
    protocols?.includes(protocol)
  )
  return selected.length > 0 ? [...selected] : ["tcp", "udp"]
}

function sameProtocols(a: readonly string[], b: readonly string[]): boolean {
  return a.length === b.length && a.every((item, index) => item === b[index])
}

const settingsRules: DraftBaselineRules<FRPServerInfo, SettingsDraft> = {
  readDraft: (s) => ({
    name: s.name,
    agentId: s.agentId ?? "",
    sharingEnabled: s.sharing?.enabled ?? false,
    sharingProtocols: normalizeSharingProtocols(s.sharing?.protocols),
    sharingStart: s.sharing?.portRangeStart
      ? String(s.sharing.portRangeStart)
      : "",
    sharingEnd: s.sharing?.portRangeEnd ? String(s.sharing.portRangeEnd) : "",
    sharingBandwidth: s.sharing?.bandwidthMbps
      ? String(s.sharing.bandwidthMbps)
      : "",
    sharingNote: s.sharing?.note ?? "",
  }),
  isSameSaved: (a, b) => a.version === b.version,
  isSameDraft: (a, b) =>
    a.name.trim() === b.name.trim() &&
    a.agentId === b.agentId &&
    a.sharingEnabled === b.sharingEnabled &&
    sameProtocols(a.sharingProtocols, b.sharingProtocols) &&
    a.sharingStart === b.sharingStart &&
    a.sharingEnd === b.sharingEnd &&
    a.sharingBandwidth === b.sharingBandwidth &&
    a.sharingNote === b.sharingNote,
}

export function FRPServerSettings({
  server,
  active,
  refreshEpoch,
  pending,
  canMutate,
  blockedReason,
  onUpdate,
  onDelete,
  onDirtyChange,
}: {
  server: FRPServerInfo
  active: boolean
  refreshEpoch: number
  pending: boolean
  canMutate: boolean
  blockedReason?: string // canMutate 为 false 的原因，显示在危险操作的说明下
  onUpdate: (request: UpdateFRPServerRequest) => Promise<FRPServerInfo>
  onDirtyChange: (dirty: boolean) => void
  onDelete: () => Promise<void>
}) {
  const { t } = useTranslation()
  const edit = useDraftBaseline({
    saved: server,
    pending,
    rules: settingsRules,
  })
  const {
    name,
    agentId,
    sharingEnabled,
    sharingProtocols,
    sharingStart,
    sharingEnd,
    sharingBandwidth,
    sharingNote,
  } = edit.draft
  const [confirmation, setConfirmation] = useState<"stop" | "delete" | "bind">()
  const [error, setError] = useState<unknown>()
  const nameChanged = name.trim() !== edit.baseline.name
  const nodeChanged = agentId !== (edit.baseline.agentId ?? "")
  const savedDraft = settingsRules.readDraft(edit.baseline)
  const sharingChanged =
    sharingEnabled !== savedDraft.sharingEnabled ||
    !sameProtocols(sharingProtocols, savedDraft.sharingProtocols) ||
    sharingStart !== savedDraft.sharingStart ||
    sharingEnd !== savedDraft.sharingEnd ||
    sharingBandwidth !== savedDraft.sharingBandwidth ||
    sharingNote !== savedDraft.sharingNote
  const startNum = Number(sharingStart)
  const endNum = Number(sharingEnd)
  const sharingValid =
    !sharingEnabled ||
    (Number.isInteger(startNum) &&
      Number.isInteger(endNum) &&
      startNum >= 1 &&
      endNum <= 65535 &&
      startNum <= endNum)
  const valid =
    Array.from(name.trim()).length > 0 &&
    Array.from(name.trim()).length <= 255 &&
    (!nodeChanged || !!agentId) &&
    sharingValid
  const settingsPatch = {
    ...(nameChanged ? { name: name.trim() } : {}),
    ...(nodeChanged ? { agentId } : {}),
    ...(sharingChanged
      ? {
          sharing: FRPServerSharing.create({
            enabled: sharingEnabled,
            protocols: sharingProtocols,
            portRangeStart: sharingEnabled ? startNum : 0,
            portRangeEnd: sharingEnabled ? endNum : 0,
            bandwidthMbps: Number(sharingBandwidth) || 0,
            note: sharingNote.trim(),
          }),
        }
      : {}),
  }
  const beforeNode = useQuery({
    ...agentNameOptions(edit.baseline.agentId ?? ""),
    enabled: !!edit.baseline.agentId,
  })
  const afterNode = useQuery({
    ...agentNameOptions(agentId),
    enabled: !!agentId,
  })
  const [readEpoch, setReadEpoch] = useState(refreshEpoch)
  if (readEpoch !== refreshEpoch) {
    setReadEpoch(refreshEpoch)
    setError(undefined)
  }
  useEffect(() => {
    onDirtyChange(edit.dirty)
  }, [edit.dirty, onDirtyChange])
  const disabled = pending || !canMutate
  async function update(fields: {
    name?: string
    agentId?: string
    desiredState?: FRPDesiredState
    sharing?: FRPServerSharing
  }) {
    setError(undefined)
    try {
      const updated = await onUpdate(
        UpdateFRPServerRequest.create({
          frpServerId: server.frpServerId,
          expectedVersion:
            fields.desiredState === undefined
              ? edit.baseline.version
              : server.version,
          ...fields,
        })
      )
      edit.commit(updated)
      setConfirmation(undefined)
    } catch (failure) {
      setError(failure)
    }
  }
  async function confirm() {
    if (disabled) return
    if (confirmation === "bind") await update(settingsPatch)
    else if (confirmation === "stop")
      await update({ desiredState: FRPDesiredState.FRP_DESIRED_STATE_STOPPED })
  }
  return (
    <div className="flex w-full min-w-0 flex-col gap-4">
      {edit.stale && (
        <p role="status" className="text-ui color-warning">
          {t("edit.savedChanged")}
        </p>
      )}
      <FieldGroup>
        <form
          id="ingress-settings"
          className="flex flex-col gap-2"
          onSubmit={(event) => {
            event.preventDefault()
            if (disabled || !edit.dirty || !valid) return
            setError(undefined)
            if (nodeChanged) setConfirmation("bind")
            else void update(settingsPatch)
          }}
        >
          <FormInput
            id="ingress-settings-name"
            label={t("ingress.fields.name")}
            value={name}
            required
            disabled={disabled}
            onChange={(event) =>
              edit.setDraft({ ...edit.draft, name: event.target.value })
            }
          />
        </form>
        <ConfigurationLayout title={t("ingress.sharing.title")}>
          <FieldDescription className="text-ui">
            {t("ingress.sharing.hint")}
          </FieldDescription>
          <Field
            orientation="horizontal"
            className="flex items-center justify-between gap-4"
          >
            <FieldLabel className="text-ui" htmlFor="ingress-sharing-enabled">
              {t("ingress.sharing.enable")}
            </FieldLabel>
            <Switch
              id="ingress-sharing-enabled"
              checked={sharingEnabled}
              disabled={disabled}
              onCheckedChange={(checked) =>
                edit.setDraft({ ...edit.draft, sharingEnabled: checked })
              }
            />
          </Field>
          <Field>
            <FieldLabel
              id="ingress-sharing-protocols-label"
              className="text-ui"
            >
              {t("ingress.sharing.protocols")}
            </FieldLabel>
            <div
              role="group"
              aria-labelledby="ingress-sharing-protocols-label"
              aria-describedby="ingress-sharing-protocols-hint"
              className="flex flex-wrap items-center gap-x-4 gap-y-1"
            >
              {SHARING_PROTOCOLS.map((protocol) => {
                const id = `ingress-sharing-protocol-${protocol}`
                const checked = sharingProtocols.includes(protocol)
                return (
                  <Field
                    key={protocol}
                    orientation="horizontal"
                    className="min-h-8 w-auto"
                  >
                    <Checkbox
                      id={id}
                      checked={checked}
                      disabled={
                        disabled ||
                        !sharingEnabled ||
                        (checked && sharingProtocols.length === 1)
                      }
                      onCheckedChange={(next) => {
                        const nextProtocols = next
                          ? [...sharingProtocols, protocol]
                          : sharingProtocols.filter((item) => item !== protocol)
                        edit.setDraft({
                          ...edit.draft,
                          sharingProtocols:
                            normalizeSharingProtocols(nextProtocols),
                        })
                      }}
                    />
                    <FieldLabel className="text-ui" htmlFor={id}>
                      {protocol.toUpperCase()}
                    </FieldLabel>
                  </Field>
                )
              })}
            </div>
            <FieldDescription
              id="ingress-sharing-protocols-hint"
              className="text-ui"
            >
              {t("ingress.sharing.protocolsHint")}
            </FieldDescription>
          </Field>
          <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
            <Field>
              <FieldLabel className="text-ui" htmlFor="ingress-sharing-start">
                {t("ingress.sharing.portStart")}
              </FieldLabel>
              <Input
                id="ingress-sharing-start"
                type="number"
                min={1}
                max={65535}
                value={sharingStart}
                disabled={disabled || !sharingEnabled}
                aria-invalid={sharingEnabled && !sharingValid}
                onChange={(event) =>
                  edit.setDraft({
                    ...edit.draft,
                    sharingStart: event.target.value,
                  })
                }
              />
            </Field>
            <Field>
              <FieldLabel className="text-ui" htmlFor="ingress-sharing-end">
                {t("ingress.sharing.portEnd")}
              </FieldLabel>
              <Input
                id="ingress-sharing-end"
                type="number"
                min={1}
                max={65535}
                value={sharingEnd}
                disabled={disabled || !sharingEnabled}
                aria-invalid={sharingEnabled && !sharingValid}
                onChange={(event) =>
                  edit.setDraft({
                    ...edit.draft,
                    sharingEnd: event.target.value,
                  })
                }
              />
            </Field>
          </div>
          {sharingEnabled && !sharingValid && (
            <p className="text-ui color-destructive">
              {t("ingress.sharing.invalidRange")}
            </p>
          )}
          <Field>
            <FieldLabel className="text-ui" htmlFor="ingress-sharing-bandwidth">
              {t("ingress.sharing.bandwidth")}
            </FieldLabel>
            <Input
              id="ingress-sharing-bandwidth"
              type="number"
              min={0}
              value={sharingBandwidth}
              disabled={disabled || !sharingEnabled}
              onChange={(event) =>
                edit.setDraft({
                  ...edit.draft,
                  sharingBandwidth: event.target.value,
                })
              }
            />
          </Field>
          <Field>
            <FieldLabel className="text-ui" htmlFor="ingress-sharing-note">
              {t("ingress.sharing.note")}
            </FieldLabel>
            <Input
              id="ingress-sharing-note"
              value={sharingNote}
              disabled={disabled || !sharingEnabled}
              onChange={(event) =>
                edit.setDraft({
                  ...edit.draft,
                  sharingNote: event.target.value,
                })
              }
            />
          </Field>
        </ConfigurationLayout>
        {server.agentId && (
          <>
            <AgentCombobox
              value={agentId}
              onChange={(next) =>
                edit.setDraft({ ...edit.draft, agentId: next })
              }
              disabled={disabled}
            />
            <Field>
              <FieldLabel className="text-ui">
                {t("agent.columns.desiredState")}
              </FieldLabel>
              <div className="flex gap-2">
                <Button
                  variant="outline"
                  disabled={
                    disabled ||
                    edit.dirty ||
                    server.desiredState ===
                      FRPDesiredState.FRP_DESIRED_STATE_RUNNING
                  }
                  onClick={() => {
                    void update({
                      desiredState: FRPDesiredState.FRP_DESIRED_STATE_RUNNING,
                    })
                  }}
                >
                  {t("ingress.start")}
                </Button>
                <Button
                  variant="outline"
                  disabled={
                    disabled ||
                    edit.dirty ||
                    server.desiredState ===
                      FRPDesiredState.FRP_DESIRED_STATE_STOPPED
                  }
                  onClick={() => {
                    setError(undefined)
                    setConfirmation("stop")
                  }}
                >
                  {t("ingress.stop")}
                </Button>
              </div>
            </Field>
          </>
        )}
      </FieldGroup>
      {edit.dirty && (
        <p role="status" className="text-ui color-warning">
          {t("edit.unsent")}
        </p>
      )}
      {active && (
        <PageActions>
          <Button
            variant="outline"
            disabled={pending || !edit.dirty}
            onClick={() => {
              edit.revert()
              setError(undefined)
              setConfirmation(undefined)
            }}
          >
            {t("ingress.revert")}
          </Button>
          <Button
            type="submit"
            form="ingress-settings"
            disabled={disabled || !edit.dirty || !valid || edit.stale}
          >
            {t("ingress.apply")}
          </Button>
        </PageActions>
      )}
      {!!error && !confirmation && <RequestError error={error} />}
      <DangerZone
        description={t(
          server.agentId
            ? "ingress.deleteNodeHint"
            : "ingress.deleteExternalHint"
        )}
        actionLabel={t("common.actions.delete")}
        disabled={disabled || edit.dirty}
        disabledReason={edit.dirty ? t("ingress.dirtyActions") : blockedReason}
        onAction={() => {
          setError(undefined)
          setConfirmation("delete")
        }}
      />
      <ConfigurationChangeDialog
        open={confirmation === "bind"}
        onOpenChange={(open) => {
          if (!open) setConfirmation(undefined)
        }}
        title={t("ingress.change", { name: server.name })}
        description={t("ingress.rebindHint")}
        changes={[
          ...(nameChanged
            ? [
                {
                  label: t("ingress.fields.name"),
                  before: edit.baseline.name,
                  after: name.trim(),
                },
              ]
            : []),
          {
            label: t("ingress.node"),
            before: beforeNode.data?.name ?? edit.baseline.agentId,
            after: afterNode.data?.name ?? agentId,
          },
        ]}
        preview={!!error && <RequestError error={error} />}
        confirmLabel={t("ingress.confirm")}
        pending={pending}
        onConfirm={() => {
          void confirm()
        }}
      />
      <FRPServerStopDialog
        server={server}
        open={confirmation === "stop"}
        error={error}
        pending={pending}
        blocked={!canMutate}
        onOpenChange={(open) => {
          if (!open) setConfirmation(undefined)
        }}
        onConfirm={() => {
          void confirm()
        }}
      />
      <FRPServerDeleteDialog
        server={server}
        open={confirmation === "delete"}
        pending={pending}
        disabled={!canMutate}
        onDelete={async () => {
          await onDelete()
          setConfirmation(undefined)
        }}
        onOpenChange={(open) => {
          if (!open) setConfirmation(undefined)
        }}
      />
    </div>
  )
}

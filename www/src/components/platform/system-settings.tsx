import { useState } from "react"
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query"
import { useTranslation } from "react-i18next"
import { PageActions } from "@/components/base/page-layout"
import { ConfigurationLayout } from "@/components/base/configuration-layout"
import { RequestError } from "@/components/base/request-error"
import { UnsavedChangesGuard } from "@/components/base/unsaved-changes-guard"
import { Button } from "@/components/ui/button"
import { Input } from "@/components/ui/input"
import { Field, FieldDescription, FieldLabel } from "@/components/ui/field"
import { Textarea } from "@/components/ui/textarea"
import { Switch } from "@/components/ui/switch"
import { getRuntimeConfig, updateRuntimeConfig } from "@/lib/api/platform"
import { GeoIPDBStatus } from "@/lib/pb/api_runtime_config"
import { platformOptions } from "@/lib/query/platform"

// SystemSettings 编辑 Master 的来源 IP 请求头、Agent 下载版本和城市库地址。
export function SystemSettings({ userId }: { userId: string }) {
  // 1. 读取当前配置，编辑时使用独立草稿。
  const { t } = useTranslation()
  const client = useQueryClient()
  const queryKey = ["platform", "runtimeConfig", userId]
  const config = useQuery({
    queryKey,
    queryFn: ({ signal }) => getRuntimeConfig({ signal }),
    refetchInterval: ({ state }) =>
      state.data?.geoipDbStatus === GeoIPDBStatus.GEO_IP_DB_STATUS_DOWNLOADING
        ? 1000
        : false,
  })
  const saved = config.data?.clientIpHeaders.join("\n") ?? ""
  const [draft, setDraft] = useState<string>()
  const [tagDraft, setTagDraft] = useState<string>()
  const [geoipDBURLDraft, setGeoipDBURLDraft] = useState<string>()
  const value = draft ?? saved
  const savedTag = config.data?.agentReleaseTag ?? ""
  const releaseTag = tagDraft ?? savedTag
  const savedGeoipDBURL = config.data?.geoipDbUrl ?? ""
  const geoipDBURL = geoipDBURLDraft ?? savedGeoipDBURL
  const geoipDBURLChanged = geoipDBURL !== savedGeoipDBURL
  const geoipDBStatus = geoipDBURLChanged
    ? undefined
    : config.data?.geoipDbStatus
  const geoipDownloadFailed =
    geoipDBStatus === GeoIPDBStatus.GEO_IP_DB_STATUS_FAILED
  const savedSmtp = {
    host: config.data?.smtp?.host ?? "",
    port: String(config.data?.smtp?.port || 465),
    username: config.data?.smtp?.username ?? "",
    fromAddress: config.data?.smtp?.fromAddress ?? "",
    useTls: config.data?.smtp?.useTls ?? true,
    password: "",
  }
  const [smtpDraft, setSmtpDraft] = useState<typeof savedSmtp>()
  const smtp = smtpDraft ?? savedSmtp
  const smtpChanged =
    smtp.host !== savedSmtp.host ||
    smtp.port !== savedSmtp.port ||
    smtp.username !== savedSmtp.username ||
    smtp.fromAddress !== savedSmtp.fromAddress ||
    smtp.useTls !== savedSmtp.useTls ||
    smtp.password !== ""
  function changeSmtp(patch: Partial<typeof savedSmtp>) {
    setSmtpDraft({ ...smtp, ...patch })
    update.reset()
  }
  const dirty =
    value !== saved ||
    releaseTag !== savedTag ||
    geoipDBURLChanged ||
    smtpChanged
  const canApply = dirty || geoipDownloadFailed
  const update = useMutation({
    mutationFn: updateRuntimeConfig,
    onSuccess: async (response) => {
      await client.cancelQueries({ queryKey })
      client.setQueryData(queryKey, response)
      setDraft(undefined)
      setTagDraft(undefined)
      setGeoipDBURLDraft(undefined)
      setSmtpDraft(undefined)
      await client.invalidateQueries({
        queryKey: platformOptions.queryKey,
        exact: true,
      })
    },
  })
  const disabled = !config.isSuccess || update.isPending
  function changeTag(tag: string) {
    setTagDraft(tag)
    update.reset()
  }

  // 2. 按行编辑优先级，并在区块内反馈保存结果。
  return (
    <>
      <p className="text-ui color-muted">{t("systemSettings.scope")}</p>
      <UnsavedChangesGuard dirty={dirty} enabled={config.isSuccess} />
      <PageActions>
        <Button
          type="button"
          variant="outline"
          disabled={disabled || !dirty}
          onClick={() => {
            setDraft(undefined)
            setTagDraft(undefined)
            setGeoipDBURLDraft(undefined)
            setSmtpDraft(undefined)
            update.reset()
          }}
        >
          {t("ingress.revert")}
        </Button>
        <Button
          type="submit"
          form="system-settings"
          disabled={disabled || !canApply}
        >
          {t("ingress.apply")}
        </Button>
      </PageActions>
      {config.isError ? (
        <RequestError
          error={config.error}
          onRetry={() => void config.refetch()}
        />
      ) : (
        <form
          id="system-settings"
          className="flex min-w-0 flex-col gap-4"
          onSubmit={(event) => {
            event.preventDefault()
            if (config.isSuccess && canApply && !update.isPending)
              update.mutate({
                clientIpHeaders: value.split("\n"),
                agentReleaseTag: releaseTag,
                geoipDbUrl:
                  geoipDBURLChanged || geoipDownloadFailed
                    ? geoipDBURL
                    : undefined,
                smtp: smtpChanged
                  ? {
                      host: smtp.host.trim(),
                      port: Number(smtp.port) || 0,
                      username: smtp.username.trim(),
                      fromAddress: smtp.fromAddress.trim(),
                      useTls: smtp.useTls,
                      ...(smtp.password ? { password: smtp.password } : {}),
                    }
                  : undefined,
              })
          }}
        >
          {update.isError && <RequestError error={update.error} />}
          <ConfigurationLayout title={t("systemSettings.headers")}>
            <Field>
              <FieldLabel htmlFor="proxy-client-ip-headers" className="sr-only">
                {t("systemSettings.headers")}
              </FieldLabel>
              <Textarea
                id="proxy-client-ip-headers"
                value={value}
                disabled={disabled}
                placeholder={
                  "EO-Connecting-IP\nCF-Connecting-IP\nX-Real-IP\nX-Forwarded-For"
                }
                aria-describedby="proxy-client-ip-headers-description"
                onChange={(event) => {
                  setDraft(event.target.value)
                  update.reset()
                }}
              />
              <FieldDescription id="proxy-client-ip-headers-description">
                {t("systemSettings.description")}
              </FieldDescription>
            </Field>
          </ConfigurationLayout>
          <ConfigurationLayout title={t("systemSettings.releaseTag")}>
            <Field>
              <FieldLabel htmlFor="agent-release-tag" className="sr-only">
                {t("systemSettings.releaseTag")}
              </FieldLabel>
              <Input
                id="agent-release-tag"
                value={releaseTag}
                placeholder={config.data?.defaultAgentReleaseTag || "alpha"}
                disabled={disabled}
                aria-describedby="agent-release-tag-description"
                onChange={(event) => changeTag(event.target.value)}
              />
              <FieldDescription id="agent-release-tag-description">
                {t("systemSettings.releaseTagHint")}
              </FieldDescription>
              <div className="flex flex-wrap gap-2">
                {["", "alpha", "latest"].map((tag) => (
                  <Button
                    key={tag}
                    type="button"
                    size="sm"
                    variant="outline"
                    disabled={disabled}
                    onClick={() => changeTag(tag)}
                  >
                    {tag || t("systemSettings.followMaster")}
                  </Button>
                ))}
              </div>
            </Field>
          </ConfigurationLayout>
          <ConfigurationLayout title={t("systemSettings.geoipDBURL")}>
            <Field>
              <FieldLabel htmlFor="geoip-db-url" className="sr-only text-ui">
                {t("systemSettings.geoipDBURL")}
              </FieldLabel>
              <Input
                id="geoip-db-url"
                type="url"
                value={geoipDBURL}
                disabled={disabled}
                aria-describedby="geoip-db-url-description"
                onChange={(event) => {
                  setGeoipDBURLDraft(event.target.value)
                  update.reset()
                }}
              />
              <FieldDescription
                id="geoip-db-url-description"
                className="text-ui"
              >
                {t("systemSettings.geoipDBURLHint")}
              </FieldDescription>
              {geoipDBStatus === GeoIPDBStatus.GEO_IP_DB_STATUS_DOWNLOADING && (
                <p role="status" className="text-ui color-muted">
                  {t("systemSettings.geoipDownloading")}
                </p>
              )}
              {geoipDBStatus === GeoIPDBStatus.GEO_IP_DB_STATUS_APPLIED && (
                <p role="status" className="text-ui color-success">
                  {t("systemSettings.geoipApplied")}
                </p>
              )}
              {geoipDownloadFailed && (
                <p role="status" className="text-ui color-warning">
                  {t("systemSettings.geoipFailed")}
                </p>
              )}
            </Field>
          </ConfigurationLayout>
          <ConfigurationLayout title={t("systemSettings.smtpTitle")}>
            <FieldDescription className="text-ui">
              {t("systemSettings.smtpHint")}
            </FieldDescription>
            <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
              <Field>
                <FieldLabel className="text-ui" htmlFor="smtp-host">
                  {t("systemSettings.smtpHost")}
                </FieldLabel>
                <Input
                  id="smtp-host"
                  value={smtp.host}
                  disabled={disabled}
                  placeholder="smtp.example.com"
                  onChange={(event) => changeSmtp({ host: event.target.value })}
                />
              </Field>
              <Field>
                <FieldLabel className="text-ui" htmlFor="smtp-port">
                  {t("systemSettings.smtpPort")}
                </FieldLabel>
                <Input
                  id="smtp-port"
                  type="number"
                  min={1}
                  max={65535}
                  value={smtp.port}
                  disabled={disabled}
                  onChange={(event) => changeSmtp({ port: event.target.value })}
                />
              </Field>
              <Field>
                <FieldLabel className="text-ui" htmlFor="smtp-username">
                  {t("systemSettings.smtpUsername")}
                </FieldLabel>
                <Input
                  id="smtp-username"
                  autoComplete="off"
                  value={smtp.username}
                  disabled={disabled}
                  onChange={(event) =>
                    changeSmtp({ username: event.target.value })
                  }
                />
              </Field>
              <Field>
                <FieldLabel className="text-ui" htmlFor="smtp-password">
                  {t("systemSettings.smtpPassword")}
                </FieldLabel>
                <Input
                  id="smtp-password"
                  type="password"
                  autoComplete="new-password"
                  value={smtp.password}
                  disabled={disabled}
                  placeholder={
                    config.data?.smtpPasswordConfigured
                      ? t("systemSettings.smtpPasswordKeep")
                      : undefined
                  }
                  onChange={(event) =>
                    changeSmtp({ password: event.target.value })
                  }
                />
              </Field>
              <Field className="sm:col-span-2">
                <FieldLabel className="text-ui" htmlFor="smtp-from">
                  {t("systemSettings.smtpFrom")}
                </FieldLabel>
                <Input
                  id="smtp-from"
                  type="email"
                  value={smtp.fromAddress}
                  disabled={disabled}
                  placeholder="no-reply@example.com"
                  onChange={(event) =>
                    changeSmtp({ fromAddress: event.target.value })
                  }
                />
              </Field>
              <Field
                orientation="horizontal"
                className="flex items-center justify-between gap-4 sm:col-span-2"
              >
                <FieldLabel className="text-ui" htmlFor="smtp-use-tls">
                  {t("systemSettings.smtpUseTls")}
                </FieldLabel>
                <Switch
                  id="smtp-use-tls"
                  checked={smtp.useTls}
                  disabled={disabled}
                  onCheckedChange={(checked) => changeSmtp({ useTls: checked })}
                />
              </Field>
            </div>
          </ConfigurationLayout>
          {update.isSuccess && (
            <p role="status" className="text-ui color-muted">
              {t("systemSettings.saved")}
            </p>
          )}
        </form>
      )}
    </>
  )
}

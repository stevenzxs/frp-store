import { useState } from "react"
import { Link, useNavigate, useSearchParams } from "react-router"
import { getReturnPath } from "@/lib/return-path"
import { useTranslation } from "react-i18next"
import { CheckIcon, PlusIcon, ShieldCheckIcon } from "lucide-react"
import { PageLayout } from "@/components/base/page-layout"
import { RequestError } from "@/components/base/request-error"
import { FormInput } from "@/components/base/form-input"
import { DataTable, type DataTableColumn } from "@/components/base/data-table"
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
import { InputGroup, InputGroupAddon, InputGroupInput } from "@/components/ui/input-group"
import { SearchIcon } from "lucide-react"
import { Skeleton } from "@/components/ui/skeleton"
import { StatusBadge } from "@/components/base/status-badge"
import { DomainWizard } from "@/components/console/domain-wizard"
import { canDeleteDomain, normalizeHostname } from "@/lib/console/domain"
import {
  useAddDomain,
  useCheckDomainDns,
  useConsoleDomains,
  useConsoleNodes,
  useDeleteDomain,
  useVerifyDomain,
} from "@/lib/console/query"
import { DeleteImpactDialog } from "@/components/base/delete-impact-dialog"
import type { ConsoleDomain } from "@/lib/console/types"
import { cn } from "@/lib/utils"
import { notifyFailure, notifySuccess } from "@/lib/notify"
import { formatTimestamp, type Locale } from "@/i18n"

const verifyLabelKeys = {
  verified: "console.domains.verify.verified",
  pending: "console.domains.verify.pending",
  failed: "console.domains.verify.failed",
} as const
const dnsLabelKeys = {
  matched: "console.domains.dns.matched",
  unconfigured: "console.domains.dns.unconfigured",
  unchecked: "console.domains.dns.unchecked",
} as const
const ruleKeys = ["console.domains.rule1", "console.domains.rule2", "console.domains.rule3"] as const

export function ConsoleDomainsPage() {
  const { t, i18n } = useTranslation()
  const locale = i18n.resolvedLanguage as Locale
  const navigate = useNavigate()
  const [params, setParams] = useSearchParams()
  const returnTo = params.get("returnTo")
    ? getReturnPath(params.get("returnTo"))
    : undefined
  const domainsQuery = useConsoleDomains()
  const nodesQuery = useConsoleNodes()
  const addMutation = useAddDomain()
  const verifyMutation = useVerifyDomain()
  const checkDnsMutation = useCheckDomainDns()
  const deleteMutation = useDeleteDomain()
  const [deleteOpen, setDeleteOpen] = useState(false)
  const [dnsGuideOpen, setDnsGuideOpen] = useState(false)
  const [keyword, setKeyword] = useState("")
  const [selectedId, setSelectedId] = useState<string>()
  const addOpen = params.get("add") === "1"
  const [hostname, setHostname] = useState("")
  const [addError, setAddError] = useState<string>()

  const domains = (domainsQuery.data ?? []).filter((d) =>
    d.hostname.toLowerCase().includes(keyword.trim().toLowerCase())
  )
  const selected =
    (domainsQuery.data ?? []).find((d) => d.id === selectedId) ??
    (domainsQuery.data ?? [])[0]

  function closeAdd() {
    const next = new URLSearchParams(params)
    next.delete("add")
    setParams(next, { replace: true })
    setHostname("")
    setAddError(undefined)
  }

  async function submitAdd() {
    const normalized = normalizeHostname(hostname)
    if (!normalized.ok) {
      setAddError(t(normalized.reasonKey))
      return
    }
    try {
      const created = await addMutation.mutateAsync(normalized.hostname)
      setSelectedId(created.id)
      notifySuccess(t("console.domains.added"))
      if (returnTo?.startsWith("/console/tunnels/create")) {
        const sep = returnTo.includes("?") ? "&" : "?"
        void navigate(`${returnTo}${sep}domainId=${encodeURIComponent(created.id)}`)
      } else {
        closeAdd()
      }
    } catch (error) {
      setAddError(error instanceof Error ? error.message : t("console.errors.domainExists"))
    }
  }

  const columns: DataTableColumn<ConsoleDomain>[] = [
    {
      id: "hostname",
      header: t("console.domains.columns.hostname"),
      cell: (row) => (
        <div className="flex min-w-0 flex-col gap-0.5">
          <span className="font-mono text-table font-medium wrap-anywhere">{row.hostname}</span>
          {row.boundTunnelName && <span className="text-ui color-muted">{row.boundTunnelName}</span>}
        </div>
      ),
    },
    {
      id: "verify",
      header: t("console.domains.columns.verify"),
      cell: (row) => (
        <StatusBadge
          tone={row.verifyStatus === "verified" ? "success" : row.verifyStatus === "failed" ? "destructive" : "warning"}
          confirmed={row.verifyStatus !== "pending"}
        >
          {t(verifyLabelKeys[row.verifyStatus])}
        </StatusBadge>
      ),
    },
    {
      id: "dns",
      header: t("console.domains.columns.dns"),
      cell: (row) => (
        <StatusBadge
          tone={row.dnsStatus === "matched" ? "success" : row.dnsStatus === "unconfigured" ? "warning" : "neutral"}
          confirmed={row.dnsStatus !== "unchecked"}
        >
          {t(dnsLabelKeys[row.dnsStatus])}
        </StatusBadge>
      ),
    },
    {
      id: "tunnel",
      header: t("console.domains.columns.tunnel"),
      cell: (row) => (
        <span className={row.boundTunnelName ? "text-link text-table" : "text-table color-muted"}>
          {row.boundTunnelName ?? t("console.domains.unbound")}
        </span>
      ),
    },
  ]

  const checkedLogs = (domainsQuery.data ?? [])
    .filter((d) => d.lastCheckedAt)
    .map((d) => ({
      id: d.id,
      time: formatTimestamp(BigInt(new Date(d.lastCheckedAt!).getTime()), locale) ?? "—",
      hostname: d.hostname,
      message: d.lastErrorKey ? t(d.lastErrorKey) : t("console.domains.verify.verified"),
      ok: !d.lastErrorKey,
    }))

  return (
    <PageLayout
      title={t("console.domains.title")}
      description={t("console.domains.subtitle")}
      actions={
        <>
          <Button variant="outline" onClick={() => setDnsGuideOpen(true)}>{t("console.domains.dnsGuide")}</Button>
          <Button onClick={() => setParams((prev) => { const next = new URLSearchParams(prev); next.set("add", "1"); return next })}>
            <PlusIcon data-icon="inline-start" />
            {t("console.domains.add")}
          </Button>
        </>
      }
    >
      {domainsQuery.error ? (
        <RequestError error={domainsQuery.error} onRetry={() => void domainsQuery.refetch()} />
      ) : domainsQuery.isPending ? (
        <Skeleton className="h-96 w-full" />
      ) : (
        <div className="grid grid-cols-1 items-start gap-4 xl:grid-cols-[minmax(0,1.15fr)_minmax(20rem,1fr)]">
          <div className="flex min-w-0 flex-col gap-4">
            <Card className="min-w-0">
              <CardHeader className="flex-row items-center justify-between gap-3 border-b pb-3">
                <CardTitle className="text-section">{t("console.domains.myDomains")}</CardTitle>
                <InputGroup className="w-56">
                  <InputGroupInput
                    aria-label={t("console.domains.searchPlaceholder")}
                    placeholder={t("console.domains.searchPlaceholder")}
                    value={keyword}
                    onChange={(e) => setKeyword(e.target.value)}
                  />
                  <InputGroupAddon align="inline-end"><SearchIcon className="size-4" /></InputGroupAddon>
                </InputGroup>
              </CardHeader>
              <CardContent className="p-0">
                <DataTable
                  caption={t("console.domains.myDomains")}
                  columns={columns}
                  result={{ state: "ready", rows: domains }}
                  getRowId={(row) => row.id}
                  onRowClick={(row) => setSelectedId(row.id)}
                  isRowSelected={(row) => row.id === selected?.id}
                  empty={
                    <p className="p-4 text-table color-muted">
                      {keyword ? t("console.domains.noMatch") : t("console.domains.emptyDesc")}
                    </p>
                  }
                />
              </CardContent>
            </Card>
            <Card>
              <CardHeader className="border-b pb-3">
                <CardTitle className="text-section">{t("console.domains.rulesTitle")}</CardTitle>
              </CardHeader>
              <CardContent className="flex flex-col gap-2">
                {ruleKeys.map((key) => (
                  <p key={key} className="flex items-start gap-2 text-ui color-muted">
                    <CheckIcon aria-hidden className="mt-0.5 size-3.5 shrink-0 color-success" />
                    {t(key)}
                  </p>
                ))}
              </CardContent>
            </Card>
          </div>
          <div className="flex min-w-0 flex-col gap-4">
            {returnTo && (
              <Link to={returnTo} className="text-link text-ui">
                ← {t("console.detail.back")}
              </Link>
            )}
            <DomainWizard
              domain={selected}
              verifying={verifyMutation.isPending}
              checkingDns={checkDnsMutation.isPending}
              onVerify={() => {
                if (!selected) return
                verifyMutation.mutate(selected.id, {
                  onSuccess: () => notifySuccess(t("console.domains.verifySuccess")),
                  onError: (error) => notifyFailure(error, t),
                })
              }}
              onCheckDns={(nodeId) => {
                if (!selected) return
                checkDnsMutation.mutate({ id: selected.id, nodeId }, {
                  onSuccess: (updated) =>
                    notifySuccess(t(updated.dnsStatus === "matched" ? "console.domains.dnsMatched" : "console.domains.dnsUnmatched")),
                  onError: (error) => notifyFailure(error, t),
                })
              }}
            />
            <Card>
              <CardHeader className="border-b pb-3">
                <CardTitle className="text-section">{t("console.domains.recentChecks")}</CardTitle>
              </CardHeader>
              <CardContent className="flex flex-col gap-2">
                {checkedLogs.map((log) => (
                  <div key={log.id} className="flex flex-wrap items-center justify-between gap-2 text-ui">
                    <span className="font-mono color-muted">{log.time} · {log.hostname}</span>
                    <span className={log.ok ? "color-success" : "color-warning"}>{log.message}</span>
                  </div>
                ))}
              </CardContent>
            </Card>
            {selected && (
              <Card>
                <CardContent className="flex flex-wrap items-center justify-between gap-3">
                  <div className="flex min-w-0 items-center gap-2 text-ui color-muted">
                    <ShieldCheckIcon className="size-4 shrink-0" />
                    <span>
                      {canDeleteDomain(selected)
                        ? t("console.domains.dnsOnlyCheck")
                        : t("console.domains.boundDeleteHint", { name: selected.boundTunnelName ?? "" })}
                    </span>
                  </div>
                  <Button
                    variant="outline"
                    className="color-destructive"
                    disabled={!canDeleteDomain(selected)}
                    onClick={() => setDeleteOpen(true)}
                  >
                    {t("console.actions.delete")}
                  </Button>
                </CardContent>
              </Card>
            )}
          </div>
        </div>
      )}
      <Dialog open={addOpen} onOpenChange={(open) => { if (!open) closeAdd() }}>
        <DialogContent className="text-body">
          <DialogHeader>
            <DialogTitle className="text-section">{t("console.domains.addTitle")}</DialogTitle>
            <DialogDescription className="text-ui">{t("console.domains.hostnameDesc")}</DialogDescription>
          </DialogHeader>
          <FormInput
            label={t("console.domains.hostnameLabel")}
            placeholder="photos.example.com"
            value={hostname}
            error={addError}
            onChange={(e) => { setHostname(e.target.value); setAddError(undefined) }}
            onKeyDown={(e) => { if (e.key === "Enter") void submitAdd() }}
            className={cn("font-mono")}
          />
          <DialogFooter>
            <Button variant="outline" onClick={closeAdd}>{t("console.actions.cancel")}</Button>
            <Button disabled={addMutation.isPending} onClick={() => void submitAdd()}>
              {t("console.actions.add")}
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>
      {nodesQuery.error && <RequestError error={nodesQuery.error} />}
      <Dialog open={dnsGuideOpen} onOpenChange={setDnsGuideOpen}>
        <DialogContent className="text-body">
          <DialogHeader>
            <DialogTitle className="text-section">{t("console.domains.dnsGuide")}</DialogTitle>
          </DialogHeader>
          <ol className="flex flex-col gap-2 text-ui">
            <li>1. {t("console.domains.step1")}</li>
            <li>2. {t("console.domains.step2")}</li>
            <li>3. {t("console.domains.rule2")}</li>
          </ol>
          <p className="text-ui color-muted">{t("console.domains.httpsNotice")}</p>
          <DialogFooter>
            <Button onClick={() => setDnsGuideOpen(false)}>{t("common.actions.cancel")}</Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>
      <DeleteImpactDialog
        open={deleteOpen}
        title={t("console.domains.deleteTitle", { name: selected?.hostname ?? "" })}
        description={t("console.domains.deleteDesc")}
        impact={{ impact: { mode: "free", dependents: [], total: 0 }, isPending: false, error: undefined, refetch: () => {} }}
        pending={deleteMutation.isPending}
        onOpenChange={setDeleteOpen}
        onDelete={async () => {
          if (!selected) return
          await deleteMutation.mutateAsync(selected.id)
          setSelectedId(undefined)
          setDeleteOpen(false)
        }}
      />
    </PageLayout>
  )
}

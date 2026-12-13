import { useState } from "react"
import { Link } from "react-router"
import { useTranslation } from "react-i18next"
import { PlusIcon, RefreshCwIcon, SearchIcon } from "lucide-react"
import { PageLayout } from "@/components/base/page-layout"
import { RequestError } from "@/components/base/request-error"
import { ListFilterLayout } from "@/components/base/list-filter-layout"
import { ListSearch } from "@/components/base/list-search"
import { ListEmpty } from "@/components/base/list-empty"
import { NodeCard } from "@/components/console/node-card"
import { Button } from "@/components/ui/button"
import { Card, CardContent } from "@/components/ui/card"
import { Field, FieldLabel } from "@/components/ui/field"
import { Select, SelectContent, SelectGroup, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select"
import { Skeleton } from "@/components/ui/skeleton"
import { useConsoleNodes } from "@/lib/console/query"
import type { ConsoleNodeStatus, ConsoleProtocol } from "@/lib/console/types"
import { protocolLabels } from "@/lib/console/draft"
import { formatTimestamp, type Locale } from "@/i18n"

export function ConsoleNodesPage() {
  const { t, i18n } = useTranslation()
  const locale = i18n.resolvedLanguage as Locale
  const nodesQuery = useConsoleNodes()
  const [keyword, setKeyword] = useState("")
  const [region, setRegion] = useState("")
  const [protocol, setProtocol] = useState<ConsoleProtocol | "">("")
  const [statusFilter, setStatusFilter] = useState<"" | "creatable">("")

  const all = nodesQuery.data ?? []
  const filtered = all.filter((node) => {
    const kw = keyword.trim().toLowerCase()
    if (kw && !node.name.toLowerCase().includes(kw) && !node.region.toLowerCase().includes(kw)) return false
    if (region && node.region !== region) return false
    if (protocol && !node.protocols.includes(protocol)) return false
    if (statusFilter === "creatable" && node.status !== "online") return false
    return true
  })
  const regions = [...new Set(all.map((n) => n.region))]
  const updatedAt = all[0]?.lastHeartbeat
  const filteredOut = Boolean(keyword || region || protocol || statusFilter)

  return (
    <PageLayout
      title={t("console.nodes.title")}
      description={t("console.nodes.subtitle")}
      actions={
        <>
          <Button variant="outline" onClick={() => void nodesQuery.refetch()}>
            <RefreshCwIcon data-icon="inline-start" />
            {t("console.nodes.refresh")}
          </Button>
          <Button render={<Link to="/console/tunnels/create" />}>
            <PlusIcon data-icon="inline-start" />
            {t("console.actions.createTunnel")}
          </Button>
        </>
      }
      toolbar={
        <ListFilterLayout
          actions={
            <Button variant="outline" onClick={() => void nodesQuery.refetch()}>
              <RefreshCwIcon data-icon="inline-start" />
              {t("common.actions.refresh")}
            </Button>
          }
        >
          <form onSubmit={(e) => { e.preventDefault(); setKeyword(String(new FormData(e.currentTarget).get("keyword") ?? "")) }}>
            <ListSearch
              keyword={keyword}
              placeholder={t("console.nodes.searchPlaceholder")}
              aria-label={t("console.nodes.searchPlaceholder")}
              onClear={() => setKeyword("")}
            />
          </form>
          {regions.length > 0 && (
            <Field>
              <FieldLabel htmlFor="node-region">{t("console.nodes.regionFilter")}</FieldLabel>
              <Select value={region || "all"} onValueChange={(value) => setRegion(value && value !== "all" ? value : "")}>
                <SelectTrigger id="node-region" className="w-full">
                  <SelectValue>{region || t("console.nodes.regionFilter")}</SelectValue>
                </SelectTrigger>
                <SelectContent><SelectGroup>
                  <SelectItem value="all" className="text-table">{t("console.nodes.regionFilter")}</SelectItem>
                  {regions.map((r) => <SelectItem key={r} value={r} className="text-table">{r}</SelectItem>)}
                </SelectGroup></SelectContent>
              </Select>
            </Field>
          )}
          <Field>
            <FieldLabel htmlFor="node-protocol">{t("console.nodes.protocolFilter")}</FieldLabel>
            <Select value={protocol || "all"} onValueChange={(value) => setProtocol(value && value !== "all" ? (value as ConsoleProtocol) : "")}>
              <SelectTrigger id="node-protocol" className="w-full">
                <SelectValue>{protocol ? protocolLabels[protocol] : t("console.nodes.protocolFilter")}</SelectValue>
              </SelectTrigger>
              <SelectContent><SelectGroup>
                <SelectItem value="all" className="text-table">{t("console.nodes.protocolFilter")}</SelectItem>
                {(["tcp", "udp", "http", "https"] as const).map((p) => (
                  <SelectItem key={p} value={p} className="text-table">{protocolLabels[p]}</SelectItem>
                ))}
              </SelectGroup></SelectContent>
            </Select>
          </Field>
          <Field>
            <FieldLabel htmlFor="node-status">{t("console.nodes.statusFilter")}</FieldLabel>
            <Select value={statusFilter || "all"} onValueChange={(value) => setStatusFilter(value === "creatable" ? "creatable" : "")}>
              <SelectTrigger id="node-status" className="w-full">
                <SelectValue>{statusFilter === "creatable" ? t("console.nodes.canCreateYes") : t("console.nodes.statusFilter")}</SelectValue>
              </SelectTrigger>
              <SelectContent><SelectGroup>
                <SelectItem value="all" className="text-table">{t("console.nodes.statusFilter")}</SelectItem>
                <SelectItem value="creatable" className="text-table">{t("console.nodes.canCreateYes")}</SelectItem>
              </SelectGroup></SelectContent>
            </Select>
          </Field>
        </ListFilterLayout>
      }
    >
      {nodesQuery.error ? (
        <RequestError error={nodesQuery.error} onRetry={() => void nodesQuery.refetch()} />
      ) : nodesQuery.isPending ? (
        <Skeleton className="h-96 w-full" />
      ) : (
        <>
          <Card>
            <CardContent className="flex flex-wrap items-center gap-x-8 gap-y-3 py-4">
              {([
                [t("console.nodes.authorized"), all.length, ""],
                [t("console.nodes.online"), all.filter((n) => n.status === "online").length, "color-success"],
                [t("console.nodes.maintenance"), all.filter((n) => n.status === "maintenance").length, "color-warning"],
                [t("console.nodes.unavailable"), all.filter((n) => n.status === "unavailable").length, "color-destructive"],
              ] as const).map(([label, count, tone]) => (
                <div key={label} className="flex items-baseline gap-2">
                  <span className="text-ui color-muted">{label}</span>
                  <span className={`text-metric tabular-nums ${tone}`}>{count}</span>
                </div>
              ))}
              {updatedAt && (
                <span className="ml-auto flex items-center gap-2 text-ui color-muted">
                  <span aria-hidden className="size-2 rounded-full bg-success" />
                  {t("console.nodes.lastUpdated", {
                    time: formatTimestamp(BigInt(new Date(updatedAt).getTime()), locale) ?? "—",
                  })}
                </span>
              )}
            </CardContent>
          </Card>
          {filtered.length === 0 ? (
            <Card><CardContent>
              <ListEmpty
                filtered={filteredOut}
                title={t("console.dashboard.availableNodes")}
                noMatchTitle={t("console.tunnels.noMatch")}
                onClearFilters={() => { setKeyword(""); setRegion(""); setProtocol(""); setStatusFilter("") }}
              />
            </CardContent></Card>
          ) : (
            <div className="grid grid-cols-1 gap-4 xl:grid-cols-2">
              {filtered.map((node) => <NodeCard key={node.id} node={node} />)}
            </div>
          )}
          <p className="flex items-center gap-2 text-ui color-muted">
            <SearchIcon aria-hidden className="size-3.5" />
            {t("console.nodes.footnote")}
          </p>
        </>
      )}
    </PageLayout>
  )
}

export type { ConsoleNodeStatus }

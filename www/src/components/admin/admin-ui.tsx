import type { ReactNode } from "react"
import type { LucideIcon } from "lucide-react"
import {
  CheckIcon,
  ChevronLeftIcon,
  ChevronRightIcon,
  EllipsisIcon,
  MinusIcon,
} from "lucide-react"
import { useTranslation } from "react-i18next"
import { Button } from "@/components/ui/button"
import {
  Select,
  SelectContent,
  SelectGroup,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@/components/ui/select"
import {
  Tooltip,
  TooltipContent,
  TooltipTrigger,
} from "@/components/ui/tooltip"
import { ListSearch } from "@/components/base/list-search"
import { ConfigurationChangeDialog } from "@/components/base/configuration-change-dialog"
import { RequestError } from "@/components/base/request-error"
import { formatNumber, type Locale } from "@/i18n"
import { cn } from "@/lib/utils"

export function AdminTriCheckbox({
  checked,
  indeterminate = false,
  onCheckedChange,
  label,
  disabled,
}: {
  checked: boolean
  indeterminate?: boolean
  onCheckedChange: (checked: boolean) => void
  label: string
  disabled?: boolean
}) {
  return (
    <button
      type="button"
      role="checkbox"
      aria-checked={indeterminate ? "mixed" : checked}
      aria-label={label}
      disabled={disabled}
      onClick={(event) => {
        event.preventDefault()
        event.stopPropagation()
        onCheckedChange(!checked)
      }}
      className={cn(
        "flex size-4 shrink-0 items-center justify-center rounded border transition-colors outline-none focus-visible:ring-1 focus-visible:ring-ring disabled:cursor-not-allowed disabled:opacity-50",
        checked || indeterminate
          ? "border-primary bg-primary text-primary-foreground"
          : "border-input bg-card"
      )}
    >
      {indeterminate ? (
        <MinusIcon className="size-3" />
      ) : checked ? (
        <CheckIcon className="size-3" />
      ) : null}
    </button>
  )
}

export function AdminConfirmDialog({
  open,
  title,
  description,
  confirmLabel,
  destructive = false,
  pending,
  error,
  onConfirm,
  onOpenChange,
}: {
  open: boolean
  title: ReactNode
  description: ReactNode
  confirmLabel: string
  destructive?: boolean
  pending: boolean
  error?: unknown
  onConfirm(): void
  onOpenChange(open: boolean): void
}) {
  return (
    <ConfigurationChangeDialog
      open={open}
      title={title}
      description={description}
      changes={[]}
      preview={error != null ? <RequestError error={error} /> : undefined}
      confirmLabel={confirmLabel}
      destructive={destructive}
      pending={pending}
      onConfirm={onConfirm}
      onOpenChange={onOpenChange}
    />
  )
}

export function AdminPage({
  title,
  description,
  actions,
  titleExtra,
  children,
  visibleHeader = false,
}: {
  title: string
  description?: ReactNode
  actions?: ReactNode
  titleExtra?: ReactNode
  children: ReactNode
  visibleHeader?: boolean
}) {
  const heading = (
    <>
      <h1 className="text-title">{title}</h1>
      {description && <p className="text-ui color-muted">{description}</p>}
      {titleExtra}
    </>
  )
  return (
    <section className="flex min-w-0 flex-col gap-5">
      {visibleHeader ? (
        <header className="flex min-w-0 flex-wrap items-start justify-between gap-3">
          <div className="flex min-w-0 flex-1 flex-col gap-1">{heading}</div>
          {actions && (
            <div className="ml-auto flex max-w-full min-w-0 flex-wrap items-center gap-2">
              {actions}
            </div>
          )}
        </header>
      ) : (
        <>
          <header className="sr-only">{heading}</header>
          {actions && (
            <div className="flex flex-wrap items-center justify-end gap-2">
              {actions}
            </div>
          )}
        </>
      )}
      <div className="flex min-w-0 flex-col gap-4">{children}</div>
    </section>
  )
}

export function AdminToolbar({
  keyword,
  searchPlaceholder,
  onSearch,
  filters,
  extra,
  actions,
}: {
  keyword: string
  searchPlaceholder: string
  onSearch: (keyword: string) => void
  filters?: ReactNode
  extra?: ReactNode
  actions?: ReactNode
}) {
  const { t } = useTranslation()
  return (
    <form
      className="flex min-w-0 flex-wrap items-end gap-3"
      onSubmit={(event) => {
        event.preventDefault()
        const form = new FormData(event.currentTarget)
        onSearch(String(form.get("keyword") ?? "").trim())
      }}
    >
      <div className="w-full min-w-0 sm:w-72">
        <ListSearch
          keyword={keyword}
          placeholder={searchPlaceholder}
          aria-label={searchPlaceholder}
          onClear={() => onSearch("")}
        />
      </div>
      {filters}
      {extra}
      <div className="ml-auto flex flex-wrap items-center gap-2">
        {keyword && (
          <Button
            type="button"
            variant="ghost"
            className="text-ui"
            onClick={() => onSearch("")}
          >
            {t("common.actions.clearSearch")}
          </Button>
        )}
        {actions}
      </div>
    </form>
  )
}

export function AdminFilterSelect({
  label,
  value,
  options,
  onChange,
  disabled,
}: {
  label: string
  value: string
  options: readonly { value: string; label: string }[]
  onChange: (value: string) => void
  disabled?: boolean
}) {
  const { t } = useTranslation()
  const allValue = "__all__"
  const selected = value || allValue
  const current =
    options.find((option) => option.value === selected)?.label ??
    t("admin.common.all")
  return (
    <Select
      value={selected}
      readOnly={disabled}
      onValueChange={(next) => {
        if (next === null) return
        onChange(next === allValue ? "" : String(next))
      }}
    >
      <SelectTrigger
        aria-label={label}
        className="h-8 min-w-32 text-ui"
        disabled={disabled}
      >
        <SelectValue>{`${label}：${current}`}</SelectValue>
      </SelectTrigger>
      <SelectContent>
        <SelectGroup>
          <SelectItem value={allValue}>{t("admin.common.all")}</SelectItem>
          {options.map((option) => (
            <SelectItem key={option.value} value={option.value}>
              {option.label}
            </SelectItem>
          ))}
        </SelectGroup>
      </SelectContent>
    </Select>
  )
}

export function AdminRowAction({
  label,
  icon: Icon,
  onClick,
  disabled,
  destructive = false,
}: {
  label: string
  icon: LucideIcon
  onClick?: () => void
  disabled?: boolean
  destructive?: boolean
}) {
  return (
    <Tooltip>
      <TooltipTrigger render={<span className="inline-flex" />}>
        <Button
          type="button"
          variant="outline"
          size="icon-sm"
          aria-label={label}
          disabled={disabled}
          onClick={onClick}
          className={
            destructive
              ? "border-transparent bg-transparent color-destructive hover:bg-destructive/10"
              : "bg-secondary"
          }
        >
          <Icon className="size-3.5" />
        </Button>
      </TooltipTrigger>
      <TooltipContent side="top" className="text-ui">
        {label}
      </TooltipContent>
    </Tooltip>
  )
}

export function AdminIconButton({
  label,
  icon: Icon,
  onClick,
  disabled,
}: {
  label: string
  icon: LucideIcon
  onClick?: () => void
  disabled?: boolean
}) {
  return (
    <Tooltip>
      <TooltipTrigger render={<span className="inline-flex" />}>
        <Button
          type="button"
          variant="ghost"
          size="icon"
          aria-label={label}
          disabled={disabled}
          onClick={onClick}
          className="size-8"
        >
          <Icon className="size-4" />
        </Button>
      </TooltipTrigger>
      <TooltipContent side="bottom" className="text-ui">
        {label}
      </TooltipContent>
    </Tooltip>
  )
}

export function AdminPagination({
  total,
  page,
  pageSize,
  rowCount,
  disabled,
  onPageChange,
}: {
  total: bigint
  page: number
  pageSize: number
  rowCount?: number
  disabled?: boolean
  onPageChange: (page: number) => void
}) {
  const { t, i18n } = useTranslation()
  const language = i18n.resolvedLanguage as Locale
  const totalNumber = Number(total)
  const pages = Math.max(1, Math.ceil(totalNumber / pageSize))
  const start = totalNumber === 0 ? 0 : (page - 1) * pageSize + 1
  const end =
    totalNumber === 0
      ? 0
      : rowCount !== undefined
        ? Math.min(totalNumber, start + Math.max(0, rowCount) - 1)
        : Math.min(totalNumber, page * pageSize)
  const pageNumbers: (number | "ellipsis")[] = []
  if (pages <= 5) {
    for (let index = 1; index <= pages; index += 1) pageNumbers.push(index)
  } else {
    const windowStart = Math.max(1, Math.min(page - 1, pages - 3))
    const windowEnd = Math.min(pages, windowStart + 2)
    if (windowStart > 1) {
      pageNumbers.push(1)
      if (windowStart > 2) pageNumbers.push("ellipsis")
    }
    for (let index = windowStart; index <= windowEnd; index += 1)
      pageNumbers.push(index)
    if (windowEnd < pages) {
      if (windowEnd < pages - 1) pageNumbers.push("ellipsis")
      pageNumbers.push(pages)
    }
  }
  return (
    <div className="flex flex-wrap items-center justify-between gap-3 rounded-lg border border-border bg-card px-4 py-3">
      <span className="text-ui color-muted tabular-nums">
        {t("admin.pagination.summary", {
          start: formatNumber(start, language),
          end: formatNumber(end, language),
          total: formatNumber(totalNumber, language),
          pageSize: formatNumber(pageSize, language),
        })}
      </span>
      <nav
        className="flex items-center gap-1.5"
        aria-label={t("common.pagination.label")}
      >
        <Button
          type="button"
          variant="outline"
          size="icon-sm"
          aria-label={t("common.pagination.previous")}
          disabled={disabled || page <= 1}
          onClick={() => onPageChange(page - 1)}
        >
          <ChevronLeftIcon />
        </Button>
        {pageNumbers.map((item, index) =>
          item === "ellipsis" ? (
            <span
              key={`ellipsis-${index}`}
              className="inline-flex size-7 items-center justify-center color-muted"
              aria-hidden="true"
            >
              <EllipsisIcon className="size-3.5" />
            </span>
          ) : (
            <Button
              key={item}
              type="button"
              variant={item === page ? "default" : "outline"}
              size="icon-sm"
              aria-label={t("admin.pagination.goTo", { page: item })}
              aria-current={item === page ? "page" : undefined}
              disabled={disabled}
              onClick={() => onPageChange(item)}
            >
              {formatNumber(item, language)}
            </Button>
          )
        )}
        <Button
          type="button"
          variant="outline"
          size="icon-sm"
          aria-label={t("common.pagination.next")}
          disabled={disabled || page >= pages}
          onClick={() => onPageChange(page + 1)}
        >
          <ChevronRightIcon />
        </Button>
      </nav>
    </div>
  )
}

export function AdminCountChip({
  children,
  tone = "default",
}: {
  children: ReactNode
  tone?: "default" | "primary"
}) {
  return (
    <span
      className={
        tone === "primary"
          ? "inline-flex h-6 items-center rounded-full bg-accent px-2.5 text-ui text-accent-foreground"
          : "inline-flex h-6 items-center rounded-full border border-border px-2.5 text-ui color-muted"
      }
    >
      {children}
    </span>
  )
}

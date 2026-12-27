import { useMemo, useState } from "react"
import type { FormEvent } from "react"
import { useTranslation } from "react-i18next"
import { useStore } from "@nanostores/react"
import {
  BanIcon,
  CircleCheckIcon,
  CopyIcon,
  DownloadIcon,
  EyeIcon,
  KeyRoundIcon,
  PencilIcon,
  PlusIcon,
  RefreshCwIcon,
  Trash2Icon,
} from "lucide-react"
import type { ParseKeys } from "i18next"
import { Badge } from "@/components/ui/badge"
import { Button } from "@/components/ui/button"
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
  FieldError,
  FieldGroup,
  FieldLabel,
} from "@/components/ui/field"
import { Input } from "@/components/ui/input"
import {
  Select,
  SelectContent,
  SelectGroup,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@/components/ui/select"
import { Spinner } from "@/components/ui/spinner"
import { DataTable, type DataTableColumn } from "@/components/base/data-table"
import { ListEmpty } from "@/components/base/list-empty"
import { RequestError } from "@/components/base/request-error"
import {
  AdminConfirmDialog,
  AdminFilterSelect,
  AdminPage,
  AdminPagination,
  AdminRowAction,
  AdminToolbar,
} from "./admin-ui"
import { AdminUserStatusBadge } from "./admin-status"
import { useAdminListQuery } from "@/hooks/use-admin-list-query"
import { $session } from "@/lib/api/session"
import { resolveSessionPermissions } from "@/lib/authz"
import {
  useAdminOptions,
  useAdminUserMutations,
  useAdminUsers,
} from "@/lib/query/admin"
import { listAdminUsers } from "@/lib/api/admin"
import type { AdminUserItem, AdminUserStatus } from "@/lib/api/admin"
import { copyText } from "@/lib/clipboard"
import {
  exportCsv,
  formatDate,
  formatRelativeTime,
  generateStrongPassword,
  isStrongPassword,
} from "@/lib/admin/format"
import { notifyFailure, notifySuccess } from "@/lib/notify"

const roleKeys = [
  "super_admin",
  "ops_admin",
  "domain_admin",
  "auditor",
  "user",
  "guest",
] as const

const roleLabelKeys: Record<string, ParseKeys> = {
  super_admin: "admin.roles.superAdmin",
  ops_admin: "admin.roles.opsAdmin",
  domain_admin: "admin.roles.domainAdmin",
  auditor: "admin.roles.auditor",
  user: "admin.roles.user",
  guest: "admin.roles.guest",
}

const userStatusKeys: Record<
  AdminUserStatus,
  "admin.status.userActive" | "admin.status.userPending" | "admin.status.userDisabled"
> = {
  active: "admin.status.userActive",
  pending: "admin.status.userPending",
  disabled: "admin.status.userDisabled",
}

function useRoleLabel() {
  const { t } = useTranslation()
  return (role: string, roleName?: string) => {
    if (roleName) return roleName
    const key = roleLabelKeys[role]
    return key ? t(key) : role || "—"
  }
}

function UserFormDialog({
  open,
  onOpenChange,
  user,
}: {
  open: boolean
  onOpenChange: (open: boolean) => void
  user?: AdminUserItem
}) {
  const { t } = useTranslation()
  const mutations = useAdminUserMutations()
  const options = useAdminOptions()
  const roleLabel = useRoleLabel()
  const [role, setRole] = useState(user?.role || "user")
  const [status, setStatus] = useState<AdminUserStatus>(
    user?.status ?? "active"
  )
  const pending = mutations.create.isPending || mutations.update.isPending
  const error = mutations.create.error ?? mutations.update.error
  const roles = options.data?.roles?.length
    ? options.data.roles
    : roleKeys.map((key) => ({ id: 0n, key, name: roleLabel(key) }))

  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    const form = new FormData(event.currentTarget)
    const username = String(form.get("username") ?? "").trim()
    const email = String(form.get("email") ?? "").trim()
    try {
      if (user) {
        await mutations.update.mutateAsync({
          id: String(user.id),
          username,
          email,
          role,
          status,
        })
        notifySuccess(t("admin.users.updated"))
      } else {
        const password = String(form.get("password") ?? "")
        const result = await mutations.create.mutateAsync({
          username,
          email,
          role,
          status,
          password: password || undefined,
        })
        notifySuccess(t("admin.users.created"))
        if (result.temporaryPassword) {
          notifySuccess(t("admin.users.createdWithPassword"), result.temporaryPassword)
        }
      }
      onOpenChange(false)
    } catch {
      // 错误在弹窗内展示。
    }
  }
  return (
    <Dialog open={open} onOpenChange={(next) => !pending && onOpenChange(next)}>
      <DialogContent className="sm:max-w-md">
        <DialogHeader>
          <DialogTitle className="text-section">
            {user ? t("admin.users.editTitle") : t("admin.users.createTitle")}
          </DialogTitle>
          <DialogDescription className="text-ui">
            {user ? user.email : t("admin.users.createDescription")}
          </DialogDescription>
        </DialogHeader>
        <form onSubmit={submit} className="flex flex-col gap-4" aria-busy={pending}>
          <FieldGroup className="gap-4">
            <Field data-disabled={pending}>
              <FieldLabel className="text-ui" htmlFor="user-username">
                {t("auth.username")}
              </FieldLabel>
              <Input
                id="user-username"
                name="username"
                defaultValue={user?.username ?? ""}
                required
                disabled={pending}
              />
            </Field>
            <Field data-disabled={pending}>
              <FieldLabel className="text-ui" htmlFor="user-email">
                {t("auth.email")}
              </FieldLabel>
              <Input
                id="user-email"
                name="email"
                type="email"
                defaultValue={user?.email ?? ""}
                required
                disabled={pending}
              />
            </Field>
            <Field data-disabled={pending}>
              <FieldLabel className="text-ui">{t("admin.users.fields.role")}</FieldLabel>
              <Select
                value={role}
                readOnly={pending}
                onValueChange={(value) => {
                  if (value !== null) setRole(String(value))
                }}
              >
                <SelectTrigger className="w-full" aria-label={t("admin.users.fields.role")}>
                  <SelectValue>{roleLabel(role)}</SelectValue>
                </SelectTrigger>
                <SelectContent>
                  <SelectGroup>
                    {roles.map((item) => (
                      <SelectItem key={item.key} value={item.key}>
                        {roleLabel(item.key, item.name)}
                      </SelectItem>
                    ))}
                  </SelectGroup>
                </SelectContent>
              </Select>
            </Field>
            <Field data-disabled={pending}>
              <FieldLabel className="text-ui">{t("admin.users.fields.status")}</FieldLabel>
              <Select
                value={status}
                readOnly={pending}
                onValueChange={(value) => {
                  if (value !== null) setStatus(value as AdminUserStatus)
                }}
              >
                <SelectTrigger className="w-full" aria-label={t("admin.users.fields.status")}>
                  <SelectValue>{t(userStatusKeys[status])}</SelectValue>
                </SelectTrigger>
                <SelectContent>
                  <SelectGroup>
                    {(Object.keys(userStatusKeys) as AdminUserStatus[]).map(
                      (item) => (
                        <SelectItem key={item} value={item}>
                          {t(userStatusKeys[item])}
                        </SelectItem>
                      )
                    )}
                  </SelectGroup>
                </SelectContent>
              </Select>
            </Field>
            {!user && (
              <Field data-disabled={pending}>
                <FieldLabel className="text-ui" htmlFor="user-password">
                  {t("admin.users.fields.password")}
                </FieldLabel>
                <Input
                  id="user-password"
                  name="password"
                  type="password"
                  autoComplete="new-password"
                  placeholder={t("admin.users.fields.passwordPlaceholder")}
                  disabled={pending}
                />
              </Field>
            )}
          </FieldGroup>
          {error != null && <RequestError error={error} />}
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
              {user ? t("admin.common.save") : t("admin.common.create")}
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  )
}

function ResetPasswordDialog({
  user,
  onOpenChange,
}: {
  user?: AdminUserItem
  onOpenChange: (open: boolean) => void
}) {
  const { t } = useTranslation()
  const mutations = useAdminUserMutations()
  const [mode, setMode] = useState<"random" | "custom">("random")
  const [generated, setGenerated] = useState(() => generateStrongPassword(14))
  const [mismatch, setMismatch] = useState(false)
  const [weak, setWeak] = useState(false)
  const [issued, setIssued] = useState("")
  const pending = mutations.resetPassword.isPending
  if (!user) return null

  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    if (!user) return
    setMismatch(false)
    setWeak(false)
    const form = new FormData(event.currentTarget)
    const password = String(form.get("newPassword") ?? "")
    if (mode === "custom") {
      if (!isStrongPassword(password)) {
        setWeak(true)
        return
      }
      if (password !== form.get("confirmPassword")) {
        setMismatch(true)
        return
      }
    }
    try {
      const result = await mutations.resetPassword.mutateAsync({
        id: String(user.id),
        passwordMode: mode,
        password: mode === "custom" ? password : undefined,
      })
      if (mode === "random") {
        setIssued(result.temporaryPassword || generated)
        notifySuccess(t("admin.users.reset.success"))
      } else {
        notifySuccess(t("admin.users.reset.success"))
        onOpenChange(false)
      }
    } catch {
      // 错误在弹窗内展示。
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

  if (issued) {
    return (
      <Dialog open onOpenChange={(next) => !pending && onOpenChange(next)}>
        <DialogContent className="sm:max-w-md">
          <DialogHeader>
            <DialogTitle className="text-section">
              {t("admin.users.reset.issuedTitle")}
            </DialogTitle>
            <DialogDescription className="text-ui">
              {t("admin.users.reset.issuedDescription", {
                name: user.username,
              })}
            </DialogDescription>
          </DialogHeader>
          <div className="flex items-center gap-2 rounded-lg border border-border bg-secondary p-3">
            <code className="min-w-0 flex-1 font-mono text-body break-all">
              {issued}
            </code>
            <Button
              type="button"
              variant="outline"
              size="icon-sm"
              aria-label={t("common.actions.copy")}
              onClick={() => void copy(issued)}
            >
              <CopyIcon className="size-3.5" />
            </Button>
          </div>
          <p className="text-ui color-muted">
            {t("admin.users.reset.issuedHint")}
          </p>
          <DialogFooter>
            <Button type="button" onClick={() => onOpenChange(false)}>
              {t("admin.common.close")}
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>
    )
  }

  return (
    <Dialog open onOpenChange={(next) => !pending && onOpenChange(next)}>
      <DialogContent className="sm:max-w-lg">
        <DialogHeader>
          <DialogTitle className="text-section">
            {t("admin.users.reset.title")}
          </DialogTitle>
          <DialogDescription className="text-ui">
            {t("admin.users.reset.description", {
              name: user.username,
              email: user.email,
            })}
          </DialogDescription>
        </DialogHeader>
        <form onSubmit={submit} className="flex flex-col gap-4" aria-busy={pending}>
          <fieldset className="flex flex-col gap-3">
            <legend className="sr-only">{t("admin.users.reset.modeLabel")}</legend>
            <label
              className={
                mode === "random"
                  ? "flex cursor-pointer flex-col gap-3 rounded-lg border border-primary bg-accent p-3"
                  : "flex cursor-pointer flex-col gap-3 rounded-lg border border-border p-3"
              }
            >
              <span className="flex items-center gap-2">
                <input
                  type="radio"
                  name="passwordMode"
                  value="random"
                  checked={mode === "random"}
                  onChange={() => setMode("random")}
                  className="accent-[var(--primary)]"
                />
                <span className="text-body font-medium">
                  {t("admin.users.reset.random")}
                </span>
                <Badge variant="secondary" className="text-ui">
                  {t("admin.users.reset.recommended")}
                </Badge>
              </span>
              {mode === "random" && (
                <>
                  <span className="flex items-center gap-2">
                    <code className="flex h-9 min-w-0 flex-1 items-center rounded-lg border border-border bg-card px-3 font-mono text-body">
                      {generated}
                    </code>
                    <Button
                      type="button"
                      variant="outline"
                      size="icon"
                      aria-label={t("admin.users.reset.regenerate")}
                      title={t("admin.users.reset.regenerate")}
                      onClick={() => setGenerated(generateStrongPassword(14))}
                    >
                      <RefreshCwIcon className="size-4" />
                    </Button>
                    <Button
                      type="button"
                      variant="outline"
                      size="icon"
                      aria-label={t("common.actions.copy")}
                      title={t("common.actions.copy")}
                      onClick={() => void copy(generated)}
                    >
                      <CopyIcon className="size-4" />
                    </Button>
                  </span>
                  <span className="text-ui color-muted">
                    {t("admin.users.reset.randomHint")}
                  </span>
                </>
              )}
            </label>
            <label
              className={
                mode === "custom"
                  ? "flex cursor-pointer flex-col gap-3 rounded-lg border border-primary bg-accent p-3"
                  : "flex cursor-pointer flex-col gap-3 rounded-lg border border-border p-3"
              }
            >
              <span className="flex items-center gap-2">
                <input
                  type="radio"
                  name="passwordMode"
                  value="custom"
                  checked={mode === "custom"}
                  onChange={() => setMode("custom")}
                  className="accent-[var(--primary)]"
                />
                <span className="text-body font-medium">
                  {t("admin.users.reset.custom")}
                </span>
              </span>
              {mode === "custom" && (
                <span className="flex flex-col gap-3">
                  <Field data-invalid={weak}>
                    <FieldLabel className="text-ui" htmlFor="reset-new-password">
                      {t("admin.users.reset.newPassword")}
                    </FieldLabel>
                    <Input
                      id="reset-new-password"
                      name="newPassword"
                      type="password"
                      autoComplete="new-password"
                      placeholder={t("admin.users.reset.newPasswordPlaceholder")}
                      required
                      disabled={pending}
                      aria-invalid={weak}
                      onChange={() => {
                        setWeak(false)
                        setMismatch(false)
                      }}
                    />
                    {weak && (
                      <FieldError className="text-ui">
                        {t("admin.users.reset.weakPassword")}
                      </FieldError>
                    )}
                  </Field>
                  <Field data-invalid={mismatch}>
                    <FieldLabel className="text-ui" htmlFor="reset-confirm-password">
                      {t("admin.users.reset.confirmPassword")}
                    </FieldLabel>
                    <Input
                      id="reset-confirm-password"
                      name="confirmPassword"
                      type="password"
                      autoComplete="new-password"
                      placeholder={t("admin.users.reset.confirmPlaceholder")}
                      required
                      disabled={pending}
                      aria-invalid={mismatch}
                      onChange={() => setMismatch(false)}
                    />
                    {mismatch && (
                      <FieldError className="text-ui">
                        {t("auth.passwordMismatch")}
                      </FieldError>
                    )}
                  </Field>
                </span>
              )}
            </label>
          </fieldset>
          <p className="text-ui color-muted">
            {t("admin.users.reset.ruleHint")}
          </p>
          {mutations.resetPassword.error != null && (
            <RequestError error={mutations.resetPassword.error} />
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
              {t("admin.users.reset.action")}
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  )
}

function UserViewDialog({
  user,
  onOpenChange,
}: {
  user?: AdminUserItem
  onOpenChange: (open: boolean) => void
}) {
  const { t } = useTranslation()
  const roleLabel = useRoleLabel()
  if (!user) return null
  const rows = [
    [t("auth.username"), user.username],
    [t("auth.email"), user.email],
    [t("admin.users.fields.role"), roleLabel(user.role, user.roleName)],
    [
      t("admin.users.fields.status"),
      <AdminUserStatusBadge key="status" status={user.status} />,
    ],
    [t("admin.users.columns.createdAt"), formatDate(user.createdAt)],
    [
      t("admin.users.columns.lastLogin"),
      formatRelativeTime(user.lastLoginAt, t),
    ],
  ] as const
  return (
    <Dialog open onOpenChange={onOpenChange}>
      <DialogContent className="sm:max-w-md">
        <DialogHeader>
          <DialogTitle className="text-section">{user.username}</DialogTitle>
          <DialogDescription className="text-ui">{user.email}</DialogDescription>
        </DialogHeader>
        <dl className="grid grid-cols-[7rem_minmax(0,1fr)] gap-x-3 gap-y-2 text-table">
          {rows.map(([label, value], index) => (
            <div key={index} className="contents">
              <dt className="text-ui color-muted">{label}</dt>
              <dd className="min-w-0 wrap-anywhere">{value}</dd>
            </div>
          ))}
        </dl>
      </DialogContent>
    </Dialog>
  )
}

export function AdminUsersPage() {
  const { t } = useTranslation()
  const list = useAdminListQuery(20)
  const session = useStore($session)
  const permissions = resolveSessionPermissions(session)
  const can = (code: string) => permissions.buttonCodes.has(code)
  const roleLabel = useRoleLabel()
  const query = useAdminUsers({
    page: list.page,
    pageSize: list.pageSize,
    keyword: list.keyword,
    role: list.get("role"),
    status: list.get("status"),
  })
  const mutations = useAdminUserMutations()
  const [formOpen, setFormOpen] = useState(false)
  const [editUser, setEditUser] = useState<AdminUserItem | undefined>()
  const [viewUser, setViewUser] = useState<AdminUserItem | undefined>()
  const [resetUser, setResetUser] = useState<AdminUserItem | undefined>()
  const [deleteUser, setDeleteUser] = useState<AdminUserItem | undefined>()
  const [deleteError, setDeleteError] = useState<unknown>()
  const [toggleUser, setToggleUser] = useState<AdminUserItem | undefined>()
  const [toggleError, setToggleError] = useState<unknown>()
  const [exporting, setExporting] = useState(false)

  const roleOptions = useMemo(
    () => roleKeys.map((key) => ({ value: key, label: roleLabel(key) })),
    // eslint-disable-next-line react-hooks/exhaustive-deps
    [t]
  )
  const statusOptions = useMemo(
    () => [
      { value: "active", label: t("admin.status.userActive") },
      { value: "pending", label: t("admin.status.userPending") },
      { value: "disabled", label: t("admin.status.userDisabled") },
    ],
    [t]
  )
  const rows = query.data?.users ?? []
  const total = query.data?.total ?? 0n
  const filtered = Boolean(
    list.keyword || list.get("role") || list.get("status")
  )

  function clearFilters() {
    list.update({ keyword: "", role: "", status: "" })
  }

  async function handleExport() {
    if (exporting) return
    setExporting(true)
    try {
      const all = await listAdminUsers({
        page: 1,
        pageSize: 1000,
        keyword: list.keyword,
        role: list.get("role"),
        status: list.get("status"),
      })
      exportCsv(
        "users.csv",
        [
          t("admin.users.columns.user"),
          t("admin.users.fields.role"),
          t("auth.email"),
          t("admin.users.fields.status"),
          t("admin.users.columns.createdAt"),
          t("admin.users.columns.lastLogin"),
        ],
        all.users.map((user) => [
          user.username,
          roleLabel(user.role, user.roleName),
          user.email,
          user.status,
          formatDate(user.createdAt),
          formatDate(user.lastLoginAt),
        ])
      )
      notifySuccess(t("admin.common.exported"))
    } catch (error) {
      notifyFailure(error, t)
    } finally {
      setExporting(false)
    }
  }

  async function confirmToggle() {
    if (!toggleUser) return
    setToggleError(undefined)
    try {
      const nextStatus: AdminUserStatus =
        toggleUser.status === "disabled" ? "active" : "disabled"
      await mutations.setStatus.mutateAsync({
        id: String(toggleUser.id),
        status: nextStatus,
      })
      notifySuccess(
        nextStatus === "active"
          ? t("admin.users.enabled")
          : t("admin.users.disabled")
      )
      setToggleUser(undefined)
    } catch (error) {
      setToggleError(error)
    }
  }

  const columns: DataTableColumn<AdminUserItem>[] = [
    {
      id: "user",
      header: t("admin.users.columns.user"),
      cell: (user) => (
        <div className="flex min-w-0 items-center gap-2.5">
          <span
            aria-hidden="true"
            className="flex size-7 shrink-0 items-center justify-center rounded-full bg-accent text-ui font-medium text-accent-foreground"
          >
            {user.username.slice(0, 1).toUpperCase()}
          </span>
          <span className="truncate font-medium">{user.username}</span>
        </div>
      ),
    },
    {
      id: "role",
      header: t("admin.users.fields.role"),
      cell: (user) => roleLabel(user.role, user.roleName),
    },
    {
      id: "email",
      header: t("auth.email"),
      cell: (user) => (
        <span className="color-muted">{user.email || "—"}</span>
      ),
    },
    {
      id: "status",
      header: t("admin.users.fields.status"),
      cell: (user) => <AdminUserStatusBadge status={user.status} />,
    },
    {
      id: "createdAt",
      header: t("admin.users.columns.createdAt"),
      cell: (user) => (
        <span className="color-muted">{formatDate(user.createdAt)}</span>
      ),
    },
    {
      id: "lastLogin",
      header: t("admin.users.columns.lastLogin"),
      cell: (user) => (
        <span className="color-muted">
          {formatRelativeTime(user.lastLoginAt, t)}
        </span>
      ),
    },
    {
      id: "actions",
      header: t("admin.common.actions"),
      cell: (user) => (
        <div className="flex items-center justify-end gap-1.5">
          {can("system:user:reset-password") && (
            <AdminRowAction
              label={t("admin.users.actions.resetPassword")}
              icon={KeyRoundIcon}
              onClick={() => setResetUser(user)}
            />
          )}
          {can("system:user:view") && (
            <AdminRowAction
              label={t("admin.common.view")}
              icon={EyeIcon}
              onClick={() => setViewUser(user)}
            />
          )}
          {can("system:user:update") && (
            <AdminRowAction
              label={t("admin.users.actions.edit")}
              icon={PencilIcon}
              onClick={() => {
                setEditUser(user)
                setFormOpen(true)
              }}
            />
          )}
          {can("system:user:toggle-status") && (
            <AdminRowAction
              label={
                user.status === "disabled"
                  ? t("admin.users.actions.enable")
                  : t("admin.users.actions.disable")
              }
              icon={user.status === "disabled" ? CircleCheckIcon : BanIcon}
              onClick={() => {
                setToggleError(undefined)
                setToggleUser(user)
              }}
            />
          )}
          {can("system:user:delete") && (
            <AdminRowAction
              label={t("common.actions.delete")}
              icon={Trash2Icon}
              destructive
              onClick={() => {
                setDeleteError(undefined)
                setDeleteUser(user)
              }}
            />
          )}
        </div>
      ),
    },
  ]

  const result =
    query.isPending && !query.data
      ? ({ state: "loading" } as const)
      : query.isError && !query.data
        ? ({ state: "error", error: query.error } as const)
        : ({ state: "ready", rows } as const)

  return (
    <AdminPage title={t("admin.nav.users")}>
      <AdminToolbar
        keyword={list.keyword}
        searchPlaceholder={t("admin.users.searchPlaceholder")}
        onSearch={list.setKeyword}
        filters={
          <>
            <AdminFilterSelect
              label={t("admin.users.filters.role")}
              value={list.get("role")}
              options={roleOptions}
              onChange={(value) => list.setFilter("role", value)}
            />
            <AdminFilterSelect
              label={t("admin.users.filters.status")}
              value={list.get("status")}
              options={statusOptions}
              onChange={(value) => list.setFilter("status", value)}
            />
          </>
        }
        actions={
          <>
            {can("system:user:export") && (
              <Button
                variant="outline"
                onClick={() => void handleExport()}
                disabled={exporting}
              >
                <DownloadIcon data-icon="inline-start" />
                {t("admin.common.export")}
              </Button>
            )}
            {can("system:user:create") && (
              <Button
                onClick={() => {
                  setEditUser(undefined)
                  setFormOpen(true)
                }}
              >
                <PlusIcon data-icon="inline-start" />
                {t("admin.users.createAction")}
              </Button>
            )}
          </>
        }
      />
      <div className="overflow-hidden rounded-lg border border-border bg-card">
        <DataTable
          caption={t("admin.nav.users")}
          columns={columns}
          result={result}
          getRowId={(user) => String(user.id)}
          empty={
            <ListEmpty
              filtered={filtered}
              title={t("admin.users.empty")}
              description={t("admin.users.emptyDescription")}
              noMatchTitle={t("admin.common.noMatch", { resource: t("admin.nav.users") })}
              onClearFilters={clearFilters}
            />
          }
          onRetry={() => void query.refetch()}
        />
      </div>
      {query.data && (
        <AdminPagination
          total={total}
          page={list.page}
          pageSize={list.pageSize}
          rowCount={rows.length}
          disabled={query.isFetching}
          onPageChange={list.setPage}
        />
      )}
      {formOpen && (
        <UserFormDialog
          key={editUser ? String(editUser.id) : "create"}
          open={formOpen}
          onOpenChange={setFormOpen}
          user={editUser}
        />
      )}
      {viewUser && (
        <UserViewDialog
          user={viewUser}
          onOpenChange={() => setViewUser(undefined)}
        />
      )}
      {resetUser && (
        <ResetPasswordDialog
          key={String(resetUser.id)}
          user={resetUser}
          onOpenChange={() => setResetUser(undefined)}
        />
      )}
      <AdminConfirmDialog
        open={!!deleteUser}
        title={t("admin.users.deleteTitle", { name: deleteUser?.username ?? "" })}
        description={t("admin.users.deleteDescription")}
        confirmLabel={t("common.actions.delete")}
        destructive
        pending={mutations.remove.isPending}
        error={deleteError}
        onOpenChange={(open) => {
          if (!open && !mutations.remove.isPending) {
            setDeleteUser(undefined)
            setDeleteError(undefined)
          }
        }}
        onConfirm={() => {
          if (!deleteUser) return
          setDeleteError(undefined)
          mutations.remove
            .mutateAsync(String(deleteUser.id))
            .then(() => {
              notifySuccess(t("admin.users.deleted"))
              setDeleteUser(undefined)
            })
            .catch((error: unknown) => setDeleteError(error))
        }}
      />
      <AdminConfirmDialog
        open={!!toggleUser}
        title={
          toggleUser?.status === "disabled"
            ? t("admin.users.enableTitle", { name: toggleUser?.username ?? "" })
            : t("admin.users.disableTitle", { name: toggleUser?.username ?? "" })
        }
        description={
          toggleUser?.status === "disabled"
            ? t("admin.users.enableDescription")
            : t("admin.users.disableDescription")
        }
        confirmLabel={
          toggleUser?.status === "disabled"
            ? t("admin.users.actions.enable")
            : t("admin.users.actions.disable")
        }
        pending={mutations.setStatus.isPending}
        error={toggleError}
        onOpenChange={(open) => {
          if (!open && !mutations.setStatus.isPending) {
            setToggleUser(undefined)
            setToggleError(undefined)
          }
        }}
        onConfirm={() => void confirmToggle()}
      />
    </AdminPage>
  )
}

import { useMemo, useState } from "react"
import type { FormEvent } from "react"
import { useTranslation } from "react-i18next"
import { useStore } from "@nanostores/react"
import {
  CheckIcon,
  EyeIcon,
  PencilIcon,
  PlusIcon,
  RotateCcwIcon,
  SaveIcon,
  SearchIcon,
  ShieldCheckIcon,
  Trash2Icon,
  XIcon,
} from "lucide-react"
import { Button } from "@/components/ui/button"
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
import {
  Sheet,
  SheetContent,
  SheetDescription,
  SheetTitle,
} from "@/components/ui/sheet"
import { Spinner } from "@/components/ui/spinner"
import { Tabs, TabsContent, TabsList, TabsTrigger } from "@/components/ui/tabs"
import { DataTable, type DataTableColumn } from "@/components/base/data-table"
import { ListEmpty } from "@/components/base/list-empty"
import { RequestError } from "@/components/base/request-error"
import {
  AdminConfirmDialog,
  AdminCountChip,
  AdminFilterSelect,
  AdminPage,
  AdminPagination,
  AdminRowAction,
  AdminToolbar,
  AdminTriCheckbox,
} from "./admin-ui"
import { AdminRoleStatusBadge } from "./admin-status"
import { useAdminListQuery } from "@/hooks/use-admin-list-query"
import { $session } from "@/lib/api/session"
import { resolveSessionPermissions } from "@/lib/authz"
import {
  useAdminRoleMutations,
  useAdminRoles,
  useRoleButtonPermissions,
  useRoleMenuPermissions,
} from "@/lib/query/admin"
import {
  allButtonPermissionCodes,
  allMenuPermissionCodes,
  buttonPermissionModules,
  menuPermissionGroups,
} from "@/lib/admin/permissions"
import type { AdminRoleItem } from "@/lib/api/admin"
import { formatDate } from "@/lib/admin/format"
import { notifySuccess } from "@/lib/notify"
import { formatNumber, type Locale } from "@/i18n"

function TriMark({
  checked,
  indeterminate = false,
}: {
  checked: boolean
  indeterminate?: boolean
}) {
  return (
    <span
      aria-hidden="true"
      className={
        checked || indeterminate
          ? "flex size-4 shrink-0 items-center justify-center rounded border border-primary bg-primary text-primary-foreground"
          : "flex size-4 shrink-0 items-center justify-center rounded border border-input bg-card"
      }
    >
      {indeterminate ? (
        <span className="h-0.5 w-2 rounded bg-current" />
      ) : checked ? (
        <CheckIcon className="size-3" />
      ) : null}
    </span>
  )
}

function RoleFormDialog({
  open,
  onOpenChange,
  role,
}: {
  open: boolean
  onOpenChange: (open: boolean) => void
  role?: AdminRoleItem
}) {
  const { t } = useTranslation()
  const mutations = useAdminRoleMutations()
  const [status, setStatus] = useState<"active" | "disabled">(
    role?.status ?? "active"
  )
  const pending = mutations.create.isPending || mutations.update.isPending
  const error = mutations.create.error ?? mutations.update.error
  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    const form = new FormData(event.currentTarget)
    const name = String(form.get("name") ?? "").trim()
    const key = String(form.get("key") ?? "").trim()
    const description = String(form.get("description") ?? "").trim()
    try {
      if (role) {
        await mutations.update.mutateAsync({
          id: String(role.id),
          name,
          description,
          status,
        })
        notifySuccess(t("admin.roles.updated"))
      } else {
        await mutations.create.mutateAsync({ name, key, description, status })
        notifySuccess(t("admin.roles.created"))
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
            {role ? t("admin.roles.editTitle") : t("admin.roles.createTitle")}
          </DialogTitle>
          <DialogDescription className="text-ui">
            {role ? role.key : t("admin.roles.createDescription")}
          </DialogDescription>
        </DialogHeader>
        <form onSubmit={submit} className="flex flex-col gap-4" aria-busy={pending}>
          <FieldGroup className="gap-4">
            <Field data-disabled={pending}>
              <FieldLabel className="text-ui" htmlFor="role-name">
                {t("admin.roles.fields.name")}
              </FieldLabel>
              <Input
                id="role-name"
                name="name"
                defaultValue={role?.name ?? ""}
                required
                disabled={pending}
              />
            </Field>
            <Field data-disabled={pending}>
              <FieldLabel className="text-ui" htmlFor="role-key">
                {t("admin.roles.fields.key")}
              </FieldLabel>
              <Input
                id="role-key"
                name="key"
                defaultValue={role?.key ?? ""}
                placeholder="ops_admin"
                required
                disabled={pending || !!role}
              />
            </Field>
            <Field data-disabled={pending}>
              <FieldLabel className="text-ui" htmlFor="role-description">
                {t("admin.roles.fields.description")}
              </FieldLabel>
              <Input
                id="role-description"
                name="description"
                defaultValue={role?.description ?? ""}
                disabled={pending}
              />
            </Field>
            <Field data-disabled={pending}>
              <FieldLabel className="text-ui">{t("admin.roles.fields.status")}</FieldLabel>
              <Select
                value={status}
                readOnly={pending}
                onValueChange={(value) => {
                  if (value !== null) setStatus(value as "active" | "disabled")
                }}
              >
                <SelectTrigger className="w-full" aria-label={t("admin.roles.fields.status")}>
                  <SelectValue>
                    {t(
                      status === "active"
                        ? "admin.status.roleActive"
                        : "admin.status.roleDisabled"
                    )}
                  </SelectValue>
                </SelectTrigger>
                <SelectContent>
                  <SelectGroup>
                    <SelectItem value="active">
                      {t("admin.status.roleActive")}
                    </SelectItem>
                    <SelectItem value="disabled">
                      {t("admin.status.roleDisabled")}
                    </SelectItem>
                  </SelectGroup>
                </SelectContent>
              </Select>
            </Field>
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
              {role ? t("admin.common.save") : t("admin.common.create")}
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  )
}

function RoleViewDialog({
  role,
  onOpenChange,
}: {
  role?: AdminRoleItem
  onOpenChange: (open: boolean) => void
}) {
  const { t, i18n } = useTranslation()
  const language = i18n.resolvedLanguage as Locale
  if (!role) return null
  const rows = [
    [t("admin.roles.fields.name"), role.name],
    [t("admin.roles.fields.key"), role.key],
    [t("admin.roles.fields.description"), role.description || "—"],
    [t("admin.roles.columns.members"), formatNumber(Number(role.memberCount), language)],
    [
      t("admin.roles.fields.status"),
      <AdminRoleStatusBadge key="status" status={role.status} />,
    ],
    [t("admin.roles.columns.createdAt"), formatDate(role.createdAt)],
  ] as const
  return (
    <Dialog open onOpenChange={onOpenChange}>
      <DialogContent className="sm:max-w-md">
        <DialogHeader>
          <DialogTitle className="text-section">{role.name}</DialogTitle>
          <DialogDescription className="text-ui">{role.key}</DialogDescription>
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

function MenuPermissionDrawer({
  role,
  onOpenChange,
}: {
  role?: AdminRoleItem
  onOpenChange: (open: boolean) => void
}) {
  const { t } = useTranslation()
  const roleId = role ? String(role.id) : undefined
  const query = useRoleMenuPermissions(roleId)
  const mutation = useAdminRoleMutations().saveMenuPermissions
  const dataCodes = useMemo(
    () => new Set(query.data?.codes ?? []),
    [query.data]
  )
  const [draftOverride, setDraftOverride] = useState<Set<string> | null>(null)
  const draft = draftOverride ?? dataCodes
  const [search, setSearch] = useState("")
  function updateDraft(mutate: (next: Set<string>) => void) {
    setDraftOverride((prev) => {
      const next = new Set(prev ?? dataCodes)
      mutate(next)
      return next
    })
  }

  const total = allMenuPermissionCodes.length
  const selectedTotal = useMemo(
    () => allMenuPermissionCodes.filter((code) => draft.has(code)).length,
    [draft]
  )
  const filteredGroups = useMemo(() => {
    const text = search.trim().toLowerCase()
    if (!text) return menuPermissionGroups
    return menuPermissionGroups
      .map((group) => ({
        ...group,
        items: group.items.filter(
          (item) =>
            t(item.nameKey).toLowerCase().includes(text) ||
            item.code.toLowerCase().includes(text)
        ),
      }))
      .filter((group) => group.items.length > 0)
  }, [search, t])

  function toggle(code: string) {
    updateDraft((next) => {
      if (next.has(code)) next.delete(code)
      else next.add(code)
    })
  }
  function toggleGroup(codes: string[], allSelected: boolean) {
    updateDraft((next) => {
      for (const code of codes) {
        if (allSelected) next.delete(code)
        else next.add(code)
      }
    })
  }
  async function save() {
    if (!roleId) return
    try {
      await mutation.mutateAsync({ roleId, codes: Array.from(draft) })
      notifySuccess(t("admin.roles.permissionsSaved"))
      onOpenChange(false)
    } catch {
      // 错误展示在抽屉内。
    }
  }
  return (
    <Sheet open={!!role} onOpenChange={(next) => !mutation.isPending && onOpenChange(next)}>
      <SheetContent
        side="right"
        showCloseButton={false}
        className="w-full gap-0 p-0 sm:w-[440px] sm:max-w-[440px]"
      >
        <div className="flex flex-col gap-1 border-b border-border px-5 pt-5 pb-4">
          <div className="flex items-center gap-2">
            <SheetTitle className="text-title">
              {t("admin.roles.drawer.title")}
            </SheetTitle>
            {role && (
              <span className="inline-flex h-5 items-center rounded-full bg-accent px-2 text-ui text-accent-foreground">
                {role.name}
              </span>
            )}
            <Button
              type="button"
              variant="ghost"
              size="icon-sm"
              className="ml-auto text-muted-foreground"
              aria-label={t("admin.common.close")}
              onClick={() => onOpenChange(false)}
              disabled={mutation.isPending}
            >
              <XIcon className="size-4" />
            </Button>
          </div>
          <SheetDescription className="text-ui">
            {t("admin.roles.drawer.subtitle", {
              selected: selectedTotal,
              total,
            })}
          </SheetDescription>
        </div>

        <div className="flex min-h-0 flex-1 flex-col gap-3 overflow-hidden px-5 py-4">
          <div className="relative">
            <SearchIcon
              aria-hidden="true"
              className="pointer-events-none absolute top-1/2 left-2.5 size-4 -translate-y-1/2 color-muted"
            />
            <Input
              value={search}
              onChange={(event) => setSearch(event.target.value)}
              placeholder={t("admin.roles.drawer.searchPlaceholder")}
              aria-label={t("admin.roles.drawer.searchPlaceholder")}
              className="pl-8 text-ui"
            />
          </div>
          {query.isError && (
            <RequestError error={query.error} onRetry={() => void query.refetch()} />
          )}
          {mutation.error != null && <RequestError error={mutation.error} />}
          <div className="flex min-h-0 flex-1 flex-col gap-4 overflow-y-auto pr-1">
            {query.isPending && !query.data ? (
              <p className="flex items-center gap-2 py-6 text-ui color-muted">
                <Spinner aria-label={t("common.loading")} />
                {t("common.loading")}
              </p>
            ) : filteredGroups.length === 0 ? (
              <p className="py-8 text-center text-ui color-muted">
                {t("admin.roles.drawer.noMatch")}
              </p>
            ) : (
              filteredGroups.map((group) => {
                const codes = group.items.map((item) => item.code)
                const selectedInGroup = codes.filter((code) =>
                  draft.has(code)
                ).length
                const allSelected = selectedInGroup === codes.length
                const indeterminate =
                  selectedInGroup > 0 && selectedInGroup < codes.length
                return (
                  <div key={group.group} className="flex flex-col">
                    <div className="flex items-center gap-2 py-1.5">
                      <AdminTriCheckbox
                        checked={allSelected}
                        indeterminate={indeterminate}
                        label={t(group.nameKey)}
                        onCheckedChange={() => toggleGroup(codes, allSelected)}
                      />
                      <span className="text-body font-medium">
                        {t(group.nameKey)}
                      </span>
                      <span className="ml-auto text-ui color-muted tabular-nums">
                        {selectedInGroup} / {codes.length}
                      </span>
                    </div>
                    {group.items.map((item) => {
                      const checked = draft.has(item.code)
                      return (
                        <button
                          key={item.code}
                          type="button"
                          role="checkbox"
                          aria-checked={checked}
                          className="flex items-center gap-2 rounded-md py-1.5 pl-6 text-left text-body outline-none hover:bg-muted focus-visible:ring-1 focus-visible:ring-ring"
                          onClick={() => toggle(item.code)}
                        >
                          <TriMark checked={checked} />
                          <span
                            className={
                              checked ? "" : "color-muted"
                            }
                          >
                            {t(item.nameKey)}
                          </span>
                        </button>
                      )
                    })}
                  </div>
                )
              })
            )}
          </div>
        </div>

        <div className="flex items-center justify-end gap-2 border-t border-border px-5 py-4">
          <Button
            type="button"
            variant="outline"
            disabled={mutation.isPending}
            onClick={() => onOpenChange(false)}
          >
            {t("common.actions.cancel")}
          </Button>
          <Button
            type="button"
            disabled={
              mutation.isPending || !roleId || role?.key === "super_admin"
            }
            title={
              role?.key === "super_admin"
                ? t("admin.roles.superAdminReadonly")
                : undefined
            }
            onClick={() => void save()}
          >
            {mutation.isPending ? (
              <Spinner data-icon="inline-start" />
            ) : (
              <CheckIcon data-icon="inline-start" />
            )}
            {t("admin.roles.drawer.save")}
          </Button>
        </div>
      </SheetContent>
    </Sheet>
  )
}

function ButtonPermissionConfig({
  canAssign,
}: {
  canAssign: boolean
}) {
  const { t } = useTranslation()
  const list = useAdminListQuery(20)
  const rolesQuery = useAdminRoles({ page: 1, pageSize: 100 })
  const roles = useMemo(() => rolesQuery.data?.roles ?? [], [rolesQuery.data])
  const requestedRoleId = list.get("roleId")
  const selectedRole = useMemo(() => {
    if (requestedRoleId) {
      const requested = roles.find(
        (role) => String(role.id) === requestedRoleId
      )
      if (requested) return requested
    }
    return (
      roles.find((role) => role.key === "ops_admin") ?? roles[0] ?? undefined
    )
  }, [roles, requestedRoleId])
  if (rolesQuery.isError && !rolesQuery.data)
    return (
      <RequestError
        error={rolesQuery.error}
        onRetry={() => void rolesQuery.refetch()}
      />
    )
  if (!rolesQuery.data)
    return (
      <p className="flex items-center gap-2 text-ui color-muted">
        <Spinner aria-label={t("common.loading")} />
        {t("common.loading")}
      </p>
    )
  if (!selectedRole)
    return (
      <p className="py-8 text-center text-ui color-muted">
        {t("admin.roles.buttons.noRole")}
      </p>
    )
  return (
    <ButtonPermissionEditor
      key={String(selectedRole.id)}
      role={selectedRole}
      roles={roles}
      canAssign={canAssign}
      onRoleChange={(nextRoleId) =>
        list.update({ roleId: nextRoleId }, { resetPage: false })
      }
    />
  )
}

function ButtonPermissionEditor({
  role,
  roles,
  canAssign,
  onRoleChange,
}: {
  role: AdminRoleItem
  roles: readonly AdminRoleItem[]
  canAssign: boolean
  onRoleChange: (roleId: string) => void
}) {
  const { t } = useTranslation()
  const roleId = String(role.id)
  const permQuery = useRoleButtonPermissions(roleId)
  const mutations = useAdminRoleMutations()
  const dataCodes = useMemo(
    () => new Set(permQuery.data?.codes ?? []),
    [permQuery.data]
  )
  const [draftOverride, setDraftOverride] = useState<Set<string> | null>(null)
  const draft = draftOverride ?? dataCodes
  function updateDraft(mutate: (next: Set<string>) => void) {
    setDraftOverride((prev) => {
      const next = new Set(prev ?? dataCodes)
      mutate(next)
      return next
    })
  }

  const total = allButtonPermissionCodes.length
  const selectedTotal = useMemo(
    () => allButtonPermissionCodes.filter((code) => draft.has(code)).length,
    [draft]
  )
  const menuSelected = permQuery.data?.menuSelectedCount ?? 0n
  const members = permQuery.data?.memberCount ?? role.memberCount ?? 0n
  const pending =
    mutations.saveButtonPermissions.isPending ||
    mutations.resetButtonPermissions.isPending
  const error =
    mutations.saveButtonPermissions.error ??
    mutations.resetButtonPermissions.error

  function toggle(code: string) {
    updateDraft((next) => {
      if (next.has(code)) next.delete(code)
      else next.add(code)
    })
  }
  function toggleModule(codes: string[], allSelected: boolean) {
    updateDraft((next) => {
      for (const code of codes) {
        if (allSelected) next.delete(code)
        else next.add(code)
      }
    })
  }
  async function save() {
    if (!roleId) return
    try {
      await mutations.saveButtonPermissions.mutateAsync({
        roleId,
        codes: Array.from(draft),
      })
      notifySuccess(t("admin.roles.buttons.saved"))
    } catch {
      // 错误显示在页面上方。
    }
  }
  async function reset() {
    if (!roleId) return
    try {
      const result = await mutations.resetButtonPermissions.mutateAsync(roleId)
      setDraftOverride(new Set(result.codes))
      notifySuccess(t("admin.roles.buttons.resetDone"))
    } catch {
      // 错误显示在页面上方。
    }
  }

  return (
    <div className="flex min-w-0 flex-col gap-4">
      <div className="flex flex-wrap items-center gap-3">
        <span className="text-ui color-muted">
          {t("admin.roles.buttons.configRole")}
        </span>
        <Select
          value={roleId}
          onValueChange={(value) => {
            if (value !== null) onRoleChange(String(value))
          }}
        >
          <SelectTrigger
            className="h-8 min-w-44 text-ui"
            aria-label={t("admin.roles.buttons.configRole")}
          >
            <SelectValue>
              {role.name}
            </SelectValue>
          </SelectTrigger>
          <SelectContent>
            <SelectGroup>
              {roles.map((role) => (
                <SelectItem key={String(role.id)} value={String(role.id)}>
                  {role.name}
                </SelectItem>
              ))}
            </SelectGroup>
          </SelectContent>
        </Select>
        <AdminCountChip tone="primary">
          {t("admin.roles.buttons.menuConfigured", {
            count: Number(menuSelected),
          })}
        </AdminCountChip>
        <AdminCountChip>
          {t("admin.roles.buttons.members", { count: Number(members) })}
        </AdminCountChip>
        <div className="ml-auto flex flex-wrap items-center gap-2">
          {role.key === "super_admin" && (
            <span className="text-ui color-muted">
              {t("admin.roles.superAdminReadonly")}
            </span>
          )}
          <Button
            variant="outline"
            disabled={
              !canAssign || pending || !roleId || role.key === "super_admin"
            }
            onClick={() => void reset()}
          >
            <RotateCcwIcon data-icon="inline-start" />
            {t("admin.roles.buttons.reset")}
          </Button>
          <Button
            disabled={
              !canAssign || pending || !roleId || role.key === "super_admin"
            }
            onClick={() => void save()}
          >
            {pending ? (
              <Spinner data-icon="inline-start" />
            ) : (
              <SaveIcon data-icon="inline-start" />
            )}
            {t("admin.roles.buttons.save")}
          </Button>
        </div>
      </div>

      <div className="flex items-start gap-2 rounded-lg border border-border bg-accent px-4 py-3 text-ui text-accent-foreground">
        <ShieldCheckIcon className="mt-0.5 size-4 shrink-0" />
        <p>{t("admin.roles.buttons.banner")}</p>
      </div>

      {error != null && <RequestError error={error} />}
      {permQuery.isError && !permQuery.data ? (
        <RequestError
          error={permQuery.error}
          onRetry={() => void permQuery.refetch()}
        />
      ) : (
        <div className="overflow-hidden rounded-lg border border-border bg-card">
          <div className="flex flex-wrap items-center justify-between gap-2 border-b border-border px-5 py-4">
            <div className="flex flex-col gap-1">
              <h2 className="text-title">
                {t("admin.roles.buttons.title")}
              </h2>
              <span className="text-ui color-muted">
                {t("admin.roles.buttons.subtitle", {
                  selected: selectedTotal,
                  total,
                })}
              </span>
            </div>
            <span className="flex items-center gap-1.5 text-ui color-muted">
              <ShieldCheckIcon className="size-3.5" />
              {t("admin.roles.buttons.meta", {
                modules: buttonPermissionModules.length,
                total,
              })}
            </span>
          </div>
          <div className="flex flex-col">
            {buttonPermissionModules.map((module) => {
              const codes = module.items.map((item) => item.code)
              const selectedInModule = codes.filter((code) =>
                draft.has(code)
              ).length
              const allSelected = selectedInModule === codes.length
              const indeterminate =
                selectedInModule > 0 && selectedInModule < codes.length
              const ModuleIcon = module.iconComponent
              return (
                <div
                  key={module.key}
                  className="flex flex-col gap-3 border-b border-border px-5 py-4 last:border-b-0"
                >
                  <div className="flex flex-wrap items-center gap-2">
                    <span className="flex size-6 items-center justify-center rounded-md border border-border bg-secondary color-muted">
                      <ModuleIcon className="size-3.5" />
                    </span>
                    <span className="text-body font-medium">
                      {t(module.nameKey)}
                    </span>
                    <span className="text-ui color-muted">
                      {t("admin.roles.buttons.moduleSelected", {
                        selected: selectedInModule,
                        total: codes.length,
                      })}
                    </span>
                    <span className="ml-auto flex items-center gap-1.5 text-ui color-muted">
                      {t("admin.roles.buttons.selectModule")}
                      <AdminTriCheckbox
                        checked={allSelected}
                        indeterminate={indeterminate}
                        label={t("admin.roles.buttons.selectModule")}
                        onCheckedChange={() => toggleModule(codes, allSelected)}
                      />
                    </span>
                  </div>
                  <div className="flex flex-wrap gap-2">
                    {module.items.map((item) => {
                      const checked = draft.has(item.code)
                      return (
                        <button
                          key={item.code}
                          type="button"
                          role="checkbox"
                          aria-checked={checked}
                          onClick={() => toggle(item.code)}
                          className={
                            checked
                              ? "flex h-8 items-center gap-2 rounded-lg border border-primary bg-accent px-3 text-ui font-medium text-accent-foreground outline-none focus-visible:ring-1 focus-visible:ring-ring"
                              : "flex h-8 items-center gap-2 rounded-lg border border-border bg-card px-3 text-ui color-muted outline-none hover:bg-muted focus-visible:ring-1 focus-visible:ring-ring"
                          }
                        >
                          <TriMark checked={checked} />
                          {t(item.nameKey)}
                        </button>
                      )
                    })}
                  </div>
                </div>
              )
            })}
          </div>
        </div>
      )}
    </div>
  )
}

export function AdminRolesPage() {
  const { t } = useTranslation()
  const list = useAdminListQuery(20)
  const tab = list.get("tab") === "buttons" ? "buttons" : "roles"
  const session = useStore($session)
  const permissions = resolveSessionPermissions(session)
  const can = (code: string) => permissions.buttonCodes.has(code)
  const query = useAdminRoles({
    page: list.page,
    pageSize: list.pageSize,
    keyword: list.keyword,
    status: list.get("status"),
  })
  const mutations = useAdminRoleMutations()
  const [formOpen, setFormOpen] = useState(false)
  const [editRole, setEditRole] = useState<AdminRoleItem | undefined>()
  const [viewRole, setViewRole] = useState<AdminRoleItem | undefined>()
  const [permRole, setPermRole] = useState<AdminRoleItem | undefined>()
  const [deleteRole, setDeleteRole] = useState<AdminRoleItem | undefined>()
  const [deleteError, setDeleteError] = useState<unknown>()

  const statusOptions = useMemo(
    () => [
      { value: "active", label: t("admin.status.roleActive") },
      { value: "disabled", label: t("admin.status.roleDisabled") },
    ],
    [t]
  )
  const rows = query.data?.roles ?? []
  const total = query.data?.total ?? 0n
  const filtered = Boolean(list.keyword || list.get("status"))

  function clearFilters() {
    list.update({ keyword: "", status: "" })
  }

  const columns: DataTableColumn<AdminRoleItem>[] = [
    {
      id: "name",
      header: t("admin.roles.columns.name"),
      cell: (role) => (
        <div className="flex min-w-0 items-center gap-2.5">
          <span
            aria-hidden="true"
            className="flex size-7 shrink-0 items-center justify-center rounded-lg bg-accent text-accent-foreground"
          >
            <ShieldCheckIcon className="size-4" />
          </span>
          <span className="truncate font-medium">{role.name}</span>
        </div>
      ),
    },
    {
      id: "key",
      header: t("admin.roles.columns.key"),
      cell: (role) => <span className="color-muted">{role.key}</span>,
    },
    {
      id: "description",
      header: t("admin.roles.columns.description"),
      cell: (role) => (
        <span className="color-muted">{role.description || "—"}</span>
      ),
    },
    {
      id: "members",
      header: t("admin.roles.columns.members"),
      cell: (role) => String(role.memberCount),
    },
    {
      id: "status",
      header: t("admin.roles.columns.status"),
      cell: (role) => <AdminRoleStatusBadge status={role.status} />,
    },
    {
      id: "createdAt",
      header: t("admin.roles.columns.createdAt"),
      cell: (role) => (
        <span className="color-muted">{formatDate(role.createdAt)}</span>
      ),
    },
    {
      id: "actions",
      header: t("admin.common.actions"),
      cell: (role) => (
        <div className="flex items-center justify-end gap-1.5">
          {can("system:role:view") && (
            <AdminRowAction
              label={t("admin.common.view")}
              icon={EyeIcon}
              onClick={() => setViewRole(role)}
            />
          )}
          {can("system:role:assign-permission") && (
            <AdminRowAction
              label={t("admin.roles.actions.configurePermission")}
              icon={ShieldCheckIcon}
              onClick={() => setPermRole(role)}
            />
          )}
          {can("system:role:update") && (
            <AdminRowAction
              label={t("admin.common.edit")}
              icon={PencilIcon}
              onClick={() => {
                setEditRole(role)
                setFormOpen(true)
              }}
            />
          )}
          {can("system:role:delete") && (
            <AdminRowAction
              label={t("common.actions.delete")}
              icon={Trash2Icon}
              destructive
              onClick={() => {
                setDeleteError(undefined)
                setDeleteRole(role)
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
    <AdminPage title={t("admin.nav.roles")}>
      <Tabs
        value={tab}
        onValueChange={(value) => {
          list.update(
            { tab: value === "buttons" ? "buttons" : "" },
            { resetPage: false }
          )
        }}
      >
        <TabsList>
          <TabsTrigger value="roles" className="text-ui">
            {t("admin.roles.tabs.roles")}
          </TabsTrigger>
          <TabsTrigger value="buttons" className="text-ui">
            {t("admin.roles.tabs.buttons")}
          </TabsTrigger>
        </TabsList>
        <TabsContent value="roles" className="flex flex-col gap-4">
          <AdminToolbar
            keyword={list.keyword}
            searchPlaceholder={t("admin.roles.searchPlaceholder")}
            onSearch={list.setKeyword}
            filters={
              <AdminFilterSelect
                label={t("admin.roles.filters.status")}
                value={list.get("status")}
                options={statusOptions}
                onChange={(value) => list.setFilter("status", value)}
              />
            }
            actions={
              can("system:role:create") && (
                <Button
                  onClick={() => {
                    setEditRole(undefined)
                    setFormOpen(true)
                  }}
                >
                  <PlusIcon data-icon="inline-start" />
                  {t("admin.roles.createAction")}
                </Button>
              )
            }
          />
          <div className="overflow-hidden rounded-lg border border-border bg-card">
            <DataTable
              caption={t("admin.nav.roles")}
              columns={columns}
              result={result}
              getRowId={(role) => String(role.id)}
              empty={
                <ListEmpty
                  filtered={filtered}
                  title={t("admin.roles.empty")}
                  description={t("admin.roles.emptyDescription")}
                  noMatchTitle={t("admin.common.noMatch", { resource: t("admin.nav.roles") })}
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
        </TabsContent>
        <TabsContent value="buttons">
          <ButtonPermissionConfig
            canAssign={can("system:role:assign-permission")}
          />
        </TabsContent>
      </Tabs>

      {formOpen && (
        <RoleFormDialog
          key={editRole ? String(editRole.id) : "create"}
          open={formOpen}
          onOpenChange={setFormOpen}
          role={editRole}
        />
      )}
      {viewRole && (
        <RoleViewDialog
          role={viewRole}
          onOpenChange={() => setViewRole(undefined)}
        />
      )}
      {permRole && (
        <MenuPermissionDrawer
          key={String(permRole.id)}
          role={permRole}
          onOpenChange={() => setPermRole(undefined)}
        />
      )}
      <AdminConfirmDialog
        open={!!deleteRole}
        title={t("admin.roles.deleteTitle", { name: deleteRole?.name ?? "" })}
        description={t("admin.roles.deleteDescription")}
        confirmLabel={t("common.actions.delete")}
        destructive
        pending={mutations.remove.isPending}
        error={deleteError}
        onOpenChange={(open) => {
          if (!open && !mutations.remove.isPending) {
            setDeleteRole(undefined)
            setDeleteError(undefined)
          }
        }}
        onConfirm={() => {
          if (!deleteRole) return
          setDeleteError(undefined)
          mutations.remove
            .mutateAsync(String(deleteRole.id))
            .then(() => {
              notifySuccess(t("admin.roles.deleted"))
              setDeleteRole(undefined)
            })
            .catch((error: unknown) => setDeleteError(error))
        }}
      />
    </AdminPage>
  )
}

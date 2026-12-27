import { useMemo, useState } from "react"
import type { FormEvent } from "react"
import { useTranslation } from "react-i18next"
import { useStore } from "@nanostores/react"
import {
  BanIcon,
  ChevronDownIcon,
  ChevronRightIcon,
  CircleCheckIcon,
  EyeIcon,
  PencilIcon,
  PlusIcon,
  Trash2Icon,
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
import { AdminMenuStatusBadge, AdminMenuTypeBadge } from "./admin-status"
import { useAdminListQuery } from "@/hooks/use-admin-list-query"
import { $session } from "@/lib/api/session"
import { resolveSessionPermissions } from "@/lib/authz"
import { useAdminMenuMutations, useAdminMenus } from "@/lib/query/admin"
import type {
  AdminMenuItem,
  AdminMenuStatus,
  AdminMenuType,
} from "@/lib/api/admin"
import { resolveAdminIcon } from "@/lib/admin/permissions"
import { notifySuccess } from "@/lib/notify"

const menuTypes: AdminMenuType[] = ["directory", "menu", "button"]

const menuTypeKeys: Record<
  AdminMenuType,
  "admin.status.menuDirectory" | "admin.status.menuMenu" | "admin.status.menuButton"
> = {
  directory: "admin.status.menuDirectory",
  menu: "admin.status.menuMenu",
  button: "admin.status.menuButton",
}

type FlatRow = {
  menu: AdminMenuItem
  depth: number
  hasChildren: boolean
}

function menuKey(menu: AdminMenuItem): string {
  return String(menu.id)
}

function buildRows(
  menus: readonly AdminMenuItem[],
  collapsed: ReadonlySet<string>
): FlatRow[] {
  // 菜单唯一键为 id：system:setting:view 同时存在菜单与按钮节点（唯一约束为 type+code），
  // 父节点按非按钮节点的 code 匹配，避免同 code 的两条记录互相覆盖。
  const parentByCode = new Map<string, AdminMenuItem>()
  for (const menu of menus) {
    if (menu.type !== "button" && menu.code && !parentByCode.has(menu.code))
      parentByCode.set(menu.code, menu)
  }
  const children = new Map<string, AdminMenuItem[]>()
  const roots: AdminMenuItem[] = []
  for (const menu of menus) {
    const parent = menu.parentCode
      ? parentByCode.get(menu.parentCode)
      : undefined
    if (parent && menuKey(parent) !== menuKey(menu)) {
      const key = menuKey(parent)
      const list = children.get(key) ?? []
      list.push(menu)
      children.set(key, list)
    } else {
      roots.push(menu)
    }
  }
  const sortItems = (list: AdminMenuItem[]) =>
    [...list].sort(
      (a, b) =>
        a.sort - b.sort ||
        (a.id < b.id ? -1 : a.id > b.id ? 1 : 0) ||
        a.name.localeCompare(b.name)
    )
  const rows: FlatRow[] = []
  function walk(list: AdminMenuItem[], depth: number) {
    for (const menu of sortItems(list)) {
      const key = menuKey(menu)
      const kids = children.get(key) ?? []
      rows.push({ menu, depth, hasChildren: kids.length > 0 })
      if (kids.length > 0 && !collapsed.has(key)) walk(kids, depth + 1)
    }
  }
  walk(roots, 0)
  return rows
}

function MenuFormDialog({
  open,
  onOpenChange,
  menu,
  menus,
}: {
  open: boolean
  onOpenChange: (open: boolean) => void
  menu?: AdminMenuItem
  menus: readonly AdminMenuItem[]
}) {
  const { t } = useTranslation()
  const mutations = useAdminMenuMutations()
  const [type, setType] = useState<AdminMenuType>(menu?.type ?? "menu")
  const [status, setStatus] = useState<AdminMenuStatus>(menu?.status ?? "enabled")
  const [parentCode, setParentCode] = useState(menu?.parentCode ?? "")
  const pending = mutations.create.isPending || mutations.update.isPending
  const error = mutations.create.error ?? mutations.update.error
  const isButton = type === "button"
  const parentOptions = useMemo(
    () =>
      menus.filter(
        (item) =>
          item.type !== "button" &&
          item.code &&
          item.id !== menu?.id
      ),
    [menus, menu?.id]
  )
  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    const form = new FormData(event.currentTarget)
    const name = String(form.get("name") ?? "").trim()
    const code = String(form.get("code") ?? "").trim()
    const path = String(form.get("path") ?? "").trim()
    const icon = String(form.get("icon") ?? "").trim()
    const sort = Number(form.get("sort") ?? 0)
    try {
      if (menu) {
        await mutations.update.mutateAsync({
          id: String(menu.id),
          name,
          code,
          type,
          parentCode,
          path,
          icon,
          sort,
          status,
        })
        notifySuccess(t("admin.menus.updated"))
      } else {
        await mutations.create.mutateAsync({
          name,
          code,
          type,
          parentCode,
          path,
          icon,
          sort,
          status,
        })
        notifySuccess(t("admin.menus.created"))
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
            {menu ? t("admin.menus.editTitle") : t("admin.menus.createTitle")}
          </DialogTitle>
          <DialogDescription className="text-ui">
            {menu ? menu.code : t("admin.menus.createDescription")}
          </DialogDescription>
        </DialogHeader>
        <form onSubmit={submit} className="flex flex-col gap-4" aria-busy={pending}>
          <FieldGroup className="gap-4">
            <Field data-disabled={pending}>
              <FieldLabel className="text-ui" htmlFor="menu-name">
                {t("admin.menus.fields.name")}
              </FieldLabel>
              <Input
                id="menu-name"
                name="name"
                defaultValue={menu?.name ?? ""}
                required
                disabled={pending}
              />
            </Field>
            <div className="grid grid-cols-2 gap-3">
              <Field data-disabled={pending}>
                <FieldLabel className="text-ui">{t("admin.menus.fields.type")}</FieldLabel>
                <Select
                  value={type}
                  readOnly={pending}
                  onValueChange={(value) => {
                    if (value !== null) setType(value as AdminMenuType)
                  }}
                >
                  <SelectTrigger className="w-full" aria-label={t("admin.menus.fields.type")}>
                    <SelectValue>{t(menuTypeKeys[type])}</SelectValue>
                  </SelectTrigger>
                  <SelectContent>
                    <SelectGroup>
                      {menuTypes.map((item) => (
                        <SelectItem key={item} value={item}>
                          {t(menuTypeKeys[item])}
                        </SelectItem>
                      ))}
                    </SelectGroup>
                  </SelectContent>
                </Select>
              </Field>
              <Field data-disabled={pending}>
                <FieldLabel className="text-ui">{t("admin.menus.fields.status")}</FieldLabel>
                <Select
                  value={status}
                  readOnly={pending}
                  onValueChange={(value) => {
                    if (value !== null) setStatus(value as AdminMenuStatus)
                  }}
                >
                  <SelectTrigger className="w-full" aria-label={t("admin.menus.fields.status")}>
                    <SelectValue>
                      {t(
                        status === "enabled"
                          ? "admin.status.menuEnabled"
                          : "admin.status.menuDisabled"
                      )}
                    </SelectValue>
                  </SelectTrigger>
                  <SelectContent>
                    <SelectGroup>
                      <SelectItem value="enabled">
                        {t("admin.status.menuEnabled")}
                      </SelectItem>
                      <SelectItem value="disabled">
                        {t("admin.status.menuDisabled")}
                      </SelectItem>
                    </SelectGroup>
                  </SelectContent>
                </Select>
              </Field>
            </div>
            <Field data-disabled={pending}>
              <FieldLabel className="text-ui">{t("admin.menus.fields.parent")}</FieldLabel>
              <Select
                value={parentCode || "__root__"}
                readOnly={pending}
                onValueChange={(value) => {
                  if (value !== null)
                    setParentCode(value === "__root__" ? "" : String(value))
                }}
              >
                <SelectTrigger className="w-full" aria-label={t("admin.menus.fields.parent")}>
                  <SelectValue>
                    {parentOptions.find((item) => item.code === parentCode)?.name ||
                      t("admin.menus.fields.noParent")}
                  </SelectValue>
                </SelectTrigger>
                <SelectContent>
                  <SelectGroup>
                    <SelectItem value="__root__">
                      {t("admin.menus.fields.noParent")}
                    </SelectItem>
                    {parentOptions.map((item) => (
                      <SelectItem key={item.code} value={item.code}>
                        {item.name}
                      </SelectItem>
                    ))}
                  </SelectGroup>
                </SelectContent>
              </Select>
            </Field>
            <Field data-disabled={pending}>
              <FieldLabel className="text-ui" htmlFor="menu-code">
                {t("admin.menus.fields.code")}
              </FieldLabel>
              <Input
                id="menu-code"
                name="code"
                defaultValue={menu?.code ?? ""}
                placeholder={isButton ? "system:user:create" : "admin:node:list"}
                required
                disabled={pending}
              />
            </Field>
            {!isButton && (
              <Field data-disabled={pending}>
                <FieldLabel className="text-ui" htmlFor="menu-path">
                  {t("admin.menus.fields.path")}
                </FieldLabel>
                <Input
                  id="menu-path"
                  name="path"
                  defaultValue={menu?.path ?? ""}
                  placeholder="/admin/nodes"
                  disabled={pending}
                />
              </Field>
            )}
            <div className="grid grid-cols-2 gap-3">
              <Field data-disabled={pending}>
                <FieldLabel className="text-ui" htmlFor="menu-icon">
                  {t("admin.menus.fields.icon")}
                </FieldLabel>
                <Input
                  id="menu-icon"
                  name="icon"
                  defaultValue={menu?.icon ?? ""}
                  placeholder="server"
                  disabled={pending}
                />
              </Field>
              <Field data-disabled={pending}>
                <FieldLabel className="text-ui" htmlFor="menu-sort">
                  {t("admin.menus.fields.sort")}
                </FieldLabel>
                <Input
                  id="menu-sort"
                  name="sort"
                  type="number"
                  defaultValue={menu?.sort ?? 1}
                  disabled={pending}
                />
              </Field>
            </div>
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
              {menu ? t("admin.common.save") : t("admin.common.create")}
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  )
}

function MenuViewDialog({
  menu,
  onOpenChange,
}: {
  menu?: AdminMenuItem
  onOpenChange: (open: boolean) => void
}) {
  const { t } = useTranslation()
  if (!menu) return null
  const rows = [
    [t("admin.menus.fields.name"), menu.name],
    [t("admin.menus.fields.type"), <AdminMenuTypeBadge key="type" type={menu.type} />],
    [t("admin.menus.fields.code"), menu.code],
    [t("admin.menus.fields.path"), menu.path || "—"],
    [t("admin.menus.fields.parent"), menu.parentCode || "—"],
    [t("admin.menus.fields.icon"), menu.icon || "—"],
    [t("admin.menus.fields.sort"), String(menu.sort)],
    [
      t("admin.menus.fields.status"),
      <AdminMenuStatusBadge key="status" status={menu.status} />,
    ],
  ] as const
  return (
    <Dialog open onOpenChange={onOpenChange}>
      <DialogContent className="sm:max-w-md">
        <DialogHeader>
          <DialogTitle className="text-section">{menu.name}</DialogTitle>
          <DialogDescription className="text-ui">{menu.code}</DialogDescription>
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

export function AdminMenusPage() {
  const { t } = useTranslation()
  const list = useAdminListQuery(20)
  const session = useStore($session)
  const permissions = resolveSessionPermissions(session)
  const can = (code: string) => permissions.buttonCodes.has(code)
  const query = useAdminMenus({
    page: 1,
    pageSize: 1000,
    keyword: list.keyword,
    type: list.get("type"),
    status: list.get("status"),
  })
  const mutations = useAdminMenuMutations()
  const [collapsed, setCollapsed] = useState<Set<string>>(new Set())
  const [formOpen, setFormOpen] = useState(false)
  const [editMenu, setEditMenu] = useState<AdminMenuItem | undefined>()
  const [viewMenu, setViewMenu] = useState<AdminMenuItem | undefined>()
  const [deleteMenu, setDeleteMenu] = useState<AdminMenuItem | undefined>()
  const [deleteError, setDeleteError] = useState<unknown>()
  const [toggleMenu, setToggleMenu] = useState<AdminMenuItem | undefined>()
  const [toggleError, setToggleError] = useState<unknown>()

  const typeOptions = useMemo(
    () => menuTypes.map((item) => ({ value: item, label: t(menuTypeKeys[item]) })),
    [t]
  )
  const statusOptions = useMemo(
    () => [
      { value: "enabled", label: t("admin.status.menuEnabled") },
      { value: "disabled", label: t("admin.status.menuDisabled") },
    ],
    [t]
  )
  const rows = useMemo(() => query.data?.menus ?? [], [query.data])
  const filtered = Boolean(
    list.keyword || list.get("type") || list.get("status")
  )
  const flatRows = useMemo(() => buildRows(rows, collapsed), [rows, collapsed])
  const totalCount = flatRows.length
  const maxPage = Math.max(1, Math.ceil(totalCount / list.pageSize))
  const currentPage = Math.min(list.page, maxPage)
  const pageRows = useMemo(() => {
    const start = (currentPage - 1) * list.pageSize
    return flatRows.slice(start, start + list.pageSize)
  }, [flatRows, currentPage, list.pageSize])

  function clearFilters() {
    list.update({ keyword: "", type: "", status: "" })
  }
  function toggleCollapsed(code: string) {
    setCollapsed((prev) => {
      const next = new Set(prev)
      if (next.has(code)) next.delete(code)
      else next.add(code)
      return next
    })
  }
  async function confirmToggle() {
    if (!toggleMenu) return
    setToggleError(undefined)
    try {
      const nextStatus: AdminMenuStatus =
        toggleMenu.status === "enabled" ? "disabled" : "enabled"
      await mutations.update.mutateAsync({
        id: String(toggleMenu.id),
        name: toggleMenu.name,
        code: toggleMenu.code,
        type: toggleMenu.type,
        parentCode: toggleMenu.parentCode,
        path: toggleMenu.path,
        icon: toggleMenu.icon,
        sort: toggleMenu.sort,
        status: nextStatus,
      })
      notifySuccess(
        nextStatus === "enabled"
          ? t("admin.menus.enabled")
          : t("admin.menus.disabled")
      )
      setToggleMenu(undefined)
    } catch (error) {
      setToggleError(error)
    }
  }

  const columns: DataTableColumn<FlatRow>[] = [
    {
      id: "name",
      header: t("admin.menus.columns.name"),
      cell: ({ menu, depth, hasChildren }) => (
        <div
          className="flex items-center gap-1.5"
          style={{ paddingLeft: `${depth * 20}px` }}
        >
          {hasChildren ? (
            <button
              type="button"
              aria-label={
                collapsed.has(menuKey(menu))
                  ? t("common.actions.expand")
                  : t("common.actions.collapse")
              }
              aria-expanded={!collapsed.has(menuKey(menu))}
              onClick={() => toggleCollapsed(menuKey(menu))}
              className="flex size-5 shrink-0 items-center justify-center rounded text-muted-foreground hover:bg-muted hover:text-foreground"
            >
              {collapsed.has(menuKey(menu)) ? (
                <ChevronRightIcon className="size-3.5" />
              ) : (
                <ChevronDownIcon className="size-3.5" />
              )}
            </button>
          ) : (
            <span aria-hidden="true" className="size-5 shrink-0" />
          )}
          <span className="truncate font-medium">{menu.name}</span>
        </div>
      ),
    },
    {
      id: "icon",
      header: t("admin.menus.columns.icon"),
      cell: ({ menu }) => {
        if (!menu.icon) return <span className="color-muted">—</span>
        const Icon = resolveAdminIcon(menu.icon)
        return (
          <span
            className="flex size-6 items-center justify-center rounded-md border border-border bg-secondary color-muted"
            title={menu.icon}
          >
            <Icon className="size-3.5" />
          </span>
        )
      },
    },
    {
      id: "code",
      header: t("admin.menus.columns.routeOrCode"),
      cell: ({ menu }) => (
        <span className="color-muted">{menu.path || menu.code || "—"}</span>
      ),
    },
    {
      id: "type",
      header: t("admin.menus.columns.type"),
      cell: ({ menu }) => <AdminMenuTypeBadge type={menu.type} />,
    },
    {
      id: "sort",
      header: t("admin.menus.columns.sort"),
      cell: ({ menu }) => String(menu.sort),
    },
    {
      id: "status",
      header: t("admin.menus.columns.status"),
      cell: ({ menu }) => <AdminMenuStatusBadge status={menu.status} />,
    },
    {
      id: "actions",
      header: t("admin.common.actions"),
      cell: ({ menu }) => (
        <div className="flex items-center justify-end gap-1.5">
          {can("system:menu:view") && (
            <AdminRowAction
              label={t("admin.common.view")}
              icon={EyeIcon}
              onClick={() => setViewMenu(menu)}
            />
          )}
          {can("system:menu:update") && (
            <AdminRowAction
              label={t("admin.menus.actions.edit")}
              icon={PencilIcon}
              onClick={() => {
                setEditMenu(menu)
                setFormOpen(true)
              }}
            />
          )}
          {can("system:menu:update") && (
            <AdminRowAction
              label={
                menu.status === "enabled"
                  ? t("admin.menus.actions.disable")
                  : t("admin.menus.actions.enable")
              }
              icon={menu.status === "enabled" ? BanIcon : CircleCheckIcon}
              onClick={() => {
                setToggleError(undefined)
                setToggleMenu(menu)
              }}
            />
          )}
          {can("system:menu:delete") && (
            <AdminRowAction
              label={t("common.actions.delete")}
              icon={Trash2Icon}
              destructive
              onClick={() => {
                setDeleteError(undefined)
                setDeleteMenu(menu)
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
        : ({ state: "ready", rows: pageRows } as const)

  const parentMenus = rows

  return (
    <AdminPage title={t("admin.nav.menus")}>
      <AdminToolbar
        keyword={list.keyword}
        searchPlaceholder={t("admin.menus.searchPlaceholder")}
        onSearch={list.setKeyword}
        filters={
          <>
            <AdminFilterSelect
              label={t("admin.menus.filters.type")}
              value={list.get("type")}
              options={typeOptions}
              onChange={(value) => list.setFilter("type", value)}
            />
            <AdminFilterSelect
              label={t("admin.menus.filters.status")}
              value={list.get("status")}
              options={statusOptions}
              onChange={(value) => list.setFilter("status", value)}
            />
          </>
        }
        actions={
          can("system:menu:create") && (
            <Button
              onClick={() => {
                setEditMenu(undefined)
                setFormOpen(true)
              }}
            >
              <PlusIcon data-icon="inline-start" />
              {t("admin.menus.createAction")}
            </Button>
          )
        }
      />
      <div className="overflow-hidden rounded-lg border border-border bg-card">
        <DataTable
          caption={t("admin.nav.menus")}
          columns={columns}
          result={result}
          getRowId={({ menu }) => String(menu.id)}
          empty={
            <ListEmpty
              filtered={filtered}
              title={t("admin.menus.empty")}
              description={t("admin.menus.emptyDescription")}
              noMatchTitle={t("admin.common.noMatch", { resource: t("admin.nav.menus") })}
              onClearFilters={clearFilters}
            />
          }
          onRetry={() => void query.refetch()}
        />
      </div>
      {query.data && totalCount > 0 && (
        <AdminPagination
          total={BigInt(totalCount)}
          page={currentPage}
          pageSize={list.pageSize}
          rowCount={pageRows.length}
          disabled={query.isFetching}
          onPageChange={list.setPage}
        />
      )}
      {formOpen && (
        <MenuFormDialog
          key={editMenu ? String(editMenu.id) : "create"}
          open={formOpen}
          onOpenChange={setFormOpen}
          menu={editMenu}
          menus={parentMenus}
        />
      )}
      {viewMenu && (
        <MenuViewDialog
          menu={viewMenu}
          onOpenChange={() => setViewMenu(undefined)}
        />
      )}
      <AdminConfirmDialog
        open={!!deleteMenu}
        title={t("admin.menus.deleteTitle", { name: deleteMenu?.name ?? "" })}
        description={t("admin.menus.deleteDescription")}
        confirmLabel={t("common.actions.delete")}
        destructive
        pending={mutations.remove.isPending}
        error={deleteError}
        onOpenChange={(open) => {
          if (!open && !mutations.remove.isPending) {
            setDeleteMenu(undefined)
            setDeleteError(undefined)
          }
        }}
        onConfirm={() => {
          if (!deleteMenu) return
          setDeleteError(undefined)
          mutations.remove
            .mutateAsync(String(deleteMenu.id))
            .then(() => {
              notifySuccess(t("admin.menus.deleted"))
              setDeleteMenu(undefined)
            })
            .catch((error: unknown) => setDeleteError(error))
        }}
      />
      <AdminConfirmDialog
        open={!!toggleMenu}
        title={
          toggleMenu?.status === "enabled"
            ? t("admin.menus.disableTitle", { name: toggleMenu?.name ?? "" })
            : t("admin.menus.enableTitle", { name: toggleMenu?.name ?? "" })
        }
        description={
          toggleMenu?.status === "enabled"
            ? t("admin.menus.disableDescription")
            : t("admin.menus.enableDescription")
        }
        confirmLabel={
          toggleMenu?.status === "enabled"
            ? t("admin.menus.actions.disable")
            : t("admin.menus.actions.enable")
        }
        pending={mutations.update.isPending}
        error={toggleError}
        onOpenChange={(open) => {
          if (!open && !mutations.update.isPending) {
            setToggleMenu(undefined)
            setToggleError(undefined)
          }
        }}
        onConfirm={() => void confirmToggle()}
      />
    </AdminPage>
  )
}

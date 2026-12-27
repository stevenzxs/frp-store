import { useEffect, useMemo, useRef, useState } from "react"
import type { CSSProperties } from "react"
import { Link, NavLink, Outlet, useLocation, useNavigate } from "react-router"
import { useTranslation } from "react-i18next"
import { useStore } from "@nanostores/react"
import { useMutation, useQuery } from "@tanstack/react-query"
import {
  BellIcon,
  CircleHelpIcon,
  KeyRoundIcon,
  LogOutIcon,
  MoonIcon,
  PanelLeftCloseIcon,
  PanelLeftOpenIcon,
  SearchIcon,
  SunIcon,
  UserIcon,
} from "lucide-react"
import { Button } from "@/components/ui/button"
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuGroup,
  DropdownMenuItem,
  DropdownMenuLabel,
  DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu"
import {
  Tooltip,
  TooltipContent,
  TooltipProvider,
  TooltipTrigger,
} from "@/components/ui/tooltip"
import { ChangePasswordDialog } from "./change-password-dialog"
import { adminNavItems, isAdminNavActive } from "./admin-nav"
import { $session } from "@/lib/api/session"
import { resolveSessionPermissions } from "@/lib/authz"
import { logoutOptions } from "@/lib/query/auth"
import { $appearance, setAppearance } from "@/lib/appearance/preferences"
import {
  $adminDisplay,
  initializeAdminDisplay,
  setAdminDisplay,
} from "@/lib/admin/preferences"
import { ApiError } from "@/lib/api/request"
import { platformOptions } from "@/lib/query/platform"
import { cn } from "@/lib/utils"

export function AdminLayout() {
  const { t } = useTranslation()
  const session = useStore($session)
  const user = session.user
  const appearance = useStore($appearance)
  const display = useStore($adminDisplay)
  const location = useLocation()
  const navigate = useNavigate()
  const [collapsed, setCollapsed] = useState(
    () => typeof window !== "undefined" && window.innerWidth < 1024
  )
  const [passwordOpen, setPasswordOpen] = useState(false)
  const [search, setSearch] = useState("")
  const [searchOpen, setSearchOpen] = useState(false)
  const searchRef = useRef<HTMLDivElement>(null)
  const logout = useMutation(logoutOptions)
  const platform = useQuery(platformOptions)

  useEffect(() => {
    initializeAdminDisplay()
    const root = document.documentElement
    root.classList.add("admin-theme")
    return () => {
      root.classList.remove("admin-theme")
    }
  }, [])

  // 后台页脚、水印与默认主题来自通用设置，经平台信息下发；仅首次无本地主题偏好时应用默认主题。
  useEffect(() => {
    const data = platform.data
    if (!data) return
    if (data.showFooter !== undefined || data.pageWatermark !== undefined) {
      setAdminDisplay({
        showFooter: data.showFooter ?? true,
        watermark: data.pageWatermark ?? false,
      })
    }
    const defaultTheme = data.defaultTheme
    if (
      defaultTheme === "light" ||
      defaultTheme === "dark" ||
      defaultTheme === "system"
    ) {
      let hasStored: boolean
      try {
        hasStored = window.localStorage.getItem("frp-panel.appearance") !== null
      } catch {
        hasStored = false
      }
      if (!hasStored) {
        const current = $appearance.get()
        if (current.mode !== defaultTheme)
          setAppearance({ ...current, mode: defaultTheme })
      }
    }
  }, [platform.data])

  useEffect(() => {
    function onPointerDown(event: PointerEvent) {
      if (
        searchRef.current &&
        !searchRef.current.contains(event.target as Node)
      ) {
        setSearchOpen(false)
      }
    }
    document.addEventListener("pointerdown", onPointerDown)
    return () => document.removeEventListener("pointerdown", onPointerDown)
  }, [])

  const permissions = resolveSessionPermissions(session)
  const visibleNav = useMemo(
    () =>
      adminNavItems.filter((item) => permissions.menuCodes.has(item.menuCode)),
    [permissions]
  )

  const currentNav = [...adminNavItems]
    .reverse()
    .find((item) => isAdminNavActive(location.pathname, item.path))
  const pageTitle = currentNav
    ? t(currentNav.labelKey)
    : t("admin.shell.title")
  useEffect(() => {
    document.title = `${pageTitle} · FRP 控制台`
  }, [pageTitle])

  const isDark =
    appearance.mode === "dark" ||
    (appearance.mode === "system" &&
      typeof window !== "undefined" &&
      window.matchMedia("(prefers-color-scheme: dark)").matches)

  function toggleTheme() {
    setAppearance({ ...appearance, mode: isDark ? "light" : "dark" })
  }

  async function signOut() {
    if (logout.isPending) return
    let logoutError: object | undefined
    try {
      await logout.mutateAsync()
    } catch (error) {
      const failure =
        error instanceof Error
          ? error
          : new ApiError("退出失败", {
              kind: "network",
              localMessage: { key: "common.errors.requestFailed" },
            })
      logoutError = {
        ...failure,
        message: failure.message,
        cause: failure.cause,
      }
    }
    navigate("/login", { replace: true, state: { logoutError } })
  }

  const searchResults = useMemo(() => {
    const query = search.trim().toLowerCase()
    if (!query) return visibleNav
    return visibleNav.filter(
      (item) =>
        t(item.labelKey).toLowerCase().includes(query) ||
        item.path.toLowerCase().includes(query)
    )
  }, [search, visibleNav, t])

  const iconButtonClass =
    "size-10 justify-start gap-2.5 px-3 text-body font-normal text-muted-foreground hover:bg-muted hover:text-foreground"

  return (
    <TooltipProvider>
      <div className="admin-shell flex min-h-svh w-full bg-background text-foreground">
        <aside
          className={cn(
            "fixed inset-y-0 left-0 z-40 flex flex-col border-r border-sidebar-border bg-sidebar text-sidebar-foreground transition-[width] duration-200",
            collapsed ? "w-[72px]" : "w-60"
          )}
        >
          {collapsed ? (
            <div className="flex flex-col items-center gap-2 px-3 pt-4">
              <span
                aria-hidden="true"
                className="flex size-9 items-center justify-center rounded-xl bg-primary text-ui font-semibold text-primary-foreground"
              >
                FRP
              </span>
              <Tooltip>
                <TooltipTrigger render={<span className="inline-flex" />}>
                  <Button
                    type="button"
                    variant="ghost"
                    size="icon"
                    aria-label={t("admin.shell.expandSidebar")}
                    onClick={() => setCollapsed(false)}
                    className="size-9 text-muted-foreground"
                  >
                    <PanelLeftOpenIcon className="size-4" />
                  </Button>
                </TooltipTrigger>
                <TooltipContent side="right" className="text-ui">
                  {t("admin.shell.expandSidebar")}
                </TooltipContent>
              </Tooltip>
            </div>
          ) : (
            <div className="flex items-center gap-2.5 px-4 py-4">
              <span
                aria-hidden="true"
                className="flex size-9 shrink-0 items-center justify-center rounded-xl bg-primary text-ui font-semibold text-primary-foreground"
              >
                FRP
              </span>
              <div className="flex min-w-0 flex-1 flex-col">
                <span className="truncate text-body font-medium">
                  {t("admin.shell.brand")}
                </span>
                <span className="truncate text-ui color-muted">
                  {t("admin.shell.brandSub")}
                </span>
              </div>
              <Tooltip>
                <TooltipTrigger render={<span className="inline-flex" />}>
                  <Button
                    type="button"
                    variant="ghost"
                    size="icon-sm"
                    aria-label={t("admin.shell.collapseSidebar")}
                    onClick={() => setCollapsed(true)}
                    className="text-muted-foreground"
                  >
                    <PanelLeftCloseIcon className="size-4" />
                  </Button>
                </TooltipTrigger>
                <TooltipContent side="bottom" className="text-ui">
                  {t("admin.shell.collapseSidebar")}
                </TooltipContent>
              </Tooltip>
            </div>
          )}

          <nav
            className="flex min-h-0 flex-1 flex-col gap-1 overflow-y-auto px-3 py-2"
            aria-label={t("admin.shell.navigation")}
          >
            {visibleNav.map((item) => {
              const active = isAdminNavActive(location.pathname, item.path)
              const Icon = item.icon
              const label = t(item.labelKey)
              const link = (
                <NavLink
                  key={item.path}
                  to={item.path}
                  aria-current={active ? "page" : undefined}
                  className={cn(
                    "flex h-10 items-center gap-2.5 rounded-lg text-body transition-colors outline-none focus-visible:ring-2 focus-visible:ring-ring",
                    collapsed ? "justify-center px-0" : "px-3",
                    active
                      ? "bg-sidebar-accent font-medium text-sidebar-accent-foreground"
                      : "text-muted-foreground hover:bg-muted hover:text-foreground"
                  )}
                >
                  <Icon className="size-4 shrink-0" />
                  {!collapsed && <span className="truncate">{label}</span>}
                </NavLink>
              )
              if (!collapsed) return link
              return (
                <Tooltip key={item.path}>
                  <TooltipTrigger render={<span className="block" />}>
                    {link}
                  </TooltipTrigger>
                  <TooltipContent side="right" className="text-ui">
                    {label}
                  </TooltipContent>
                </Tooltip>
              )
            })}
          </nav>

          <div className="flex flex-col gap-1 border-t border-sidebar-border px-3 py-4">
            {collapsed ? (
              <Tooltip>
                <TooltipTrigger render={<span className="inline-flex" />}>
                  <Button
                    type="button"
                    variant="ghost"
                    aria-label={
                      isDark
                        ? t("admin.shell.themeToLight")
                        : t("admin.shell.themeToDark")
                    }
                    onClick={toggleTheme}
                    className={cn(iconButtonClass, "w-10 px-0 justify-center")}
                  >
                    {isDark ? (
                      <SunIcon className="size-4" />
                    ) : (
                      <MoonIcon className="size-4" />
                    )}
                  </Button>
                </TooltipTrigger>
                <TooltipContent side="right" className="text-ui">
                  {isDark
                    ? t("admin.shell.themeToLight")
                    : t("admin.shell.themeToDark")}
                </TooltipContent>
              </Tooltip>
            ) : (
              <Button
                type="button"
                variant="ghost"
                onClick={toggleTheme}
                className={cn(iconButtonClass, "w-full")}
              >
                {isDark ? (
                  <SunIcon className="size-4" />
                ) : (
                  <MoonIcon className="size-4" />
                )}
                {isDark
                  ? t("admin.shell.themeToLight")
                  : t("admin.shell.themeToDark")}
              </Button>
            )}

            {collapsed ? (
              <Tooltip>
                <TooltipTrigger render={<span className="inline-flex" />}>
                  <NavLink
                    to="/settings/account"
                    aria-label={t("admin.shell.profile")}
                    className={cn(iconButtonClass, "w-10 justify-center px-0")}
                  >
                    <UserIcon className="size-4" />
                  </NavLink>
                </TooltipTrigger>
                <TooltipContent side="right" className="text-ui">
                  {t("admin.shell.profile")}
                </TooltipContent>
              </Tooltip>
            ) : (
              <Button
                variant="ghost"
                nativeButton={false}
                render={<Link to="/settings/account" />}
                className={cn(iconButtonClass, "w-full")}
              >
                <UserIcon className="size-4" />
                {t("admin.shell.profile")}
              </Button>
            )}

            {collapsed ? (
              <Tooltip>
                <TooltipTrigger render={<span className="inline-flex" />}>
                  <Button
                    type="button"
                    variant="ghost"
                    aria-label={t("admin.shell.changePassword")}
                    onClick={() => setPasswordOpen(true)}
                    className={cn(iconButtonClass, "w-10 justify-center px-0")}
                  >
                    <KeyRoundIcon className="size-4" />
                  </Button>
                </TooltipTrigger>
                <TooltipContent side="right" className="text-ui">
                  {t("admin.shell.changePassword")}
                </TooltipContent>
              </Tooltip>
            ) : (
              <Button
                type="button"
                variant="ghost"
                onClick={() => setPasswordOpen(true)}
                className={cn(iconButtonClass, "w-full")}
              >
                <KeyRoundIcon className="size-4" />
                {t("admin.shell.changePassword")}
              </Button>
            )}

            {collapsed ? (
              <Tooltip>
                <TooltipTrigger render={<span className="inline-flex" />}>
                  <Button
                    type="button"
                    variant="ghost"
                    aria-label={t("admin.shell.logout")}
                    disabled={logout.isPending}
                    onClick={() => void signOut()}
                    className={cn(iconButtonClass, "w-10 justify-center px-0")}
                  >
                    <LogOutIcon className="size-4" />
                  </Button>
                </TooltipTrigger>
                <TooltipContent side="right" className="text-ui">
                  {t("admin.shell.logout")}
                </TooltipContent>
              </Tooltip>
            ) : (
              <Button
                type="button"
                variant="ghost"
                disabled={logout.isPending}
                onClick={() => void signOut()}
                className={cn(iconButtonClass, "w-full")}
              >
                <LogOutIcon className="size-4" />
                {t("admin.shell.logout")}
              </Button>
            )}
          </div>
        </aside>

        <div
          className={cn(
            "flex min-h-svh min-w-0 flex-1 flex-col transition-[padding-left] duration-200",
            collapsed ? "pl-[72px]" : "pl-60"
          )}
        >
          <header className="sticky top-0 z-30 flex h-16 shrink-0 items-center gap-4 border-b border-border bg-card px-6">
            <div ref={searchRef} className="relative w-full max-w-75">
              <div className="flex h-9 items-center gap-2 rounded-lg border border-border bg-secondary px-3 focus-within:border-ring focus-within:ring-1 focus-within:ring-ring/50">
                <SearchIcon className="size-4 shrink-0 color-muted" />
                <input
                  type="search"
                  value={search}
                  onChange={(event) => {
                    setSearch(event.target.value)
                    setSearchOpen(true)
                  }}
                  onFocus={() => setSearchOpen(true)}
                  onKeyDown={(event) => {
                    if (event.key === "Enter" && searchResults[0]) {
                      event.preventDefault()
                      navigate(searchResults[0].path)
                      setSearch("")
                      setSearchOpen(false)
                    }
                    if (event.key === "Escape") setSearchOpen(false)
                  }}
                  placeholder={t("admin.shell.searchPlaceholder")}
                  aria-label={t("admin.shell.searchPlaceholder")}
                  className="h-full w-full min-w-0 border-0 bg-transparent text-body outline-none placeholder:text-muted-foreground"
                />
              </div>
              {searchOpen && search.trim() && (
                <div className="absolute top-11 left-0 z-50 w-full min-w-64 rounded-lg border border-border bg-popover p-1 shadow-md">
                  {searchResults.length === 0 ? (
                    <p className="px-3 py-2 text-ui color-muted">
                      {t("admin.shell.noSearchResults")}
                    </p>
                  ) : (
                    searchResults.map((item) => {
                      const Icon = item.icon
                      return (
                        <button
                          key={item.path}
                          type="button"
                          className="flex w-full items-center gap-2 rounded-md px-3 py-2 text-left text-body hover:bg-accent hover:text-accent-foreground"
                          onClick={() => {
                            navigate(item.path)
                            setSearch("")
                            setSearchOpen(false)
                          }}
                        >
                          <Icon className="size-4 shrink-0" />
                          <span className="min-w-0 flex-1 truncate">
                            {t(item.labelKey)}
                          </span>
                          <span className="text-ui color-muted">
                            {item.path}
                          </span>
                        </button>
                      )
                    })
                  )}
                </div>
              )}
            </div>

            <div className="ml-auto flex shrink-0 items-center gap-1">
              <DropdownMenu>
                <DropdownMenuTrigger
                  render={
                    <Button
                      type="button"
                      variant="ghost"
                      size="icon"
                      aria-label={t("admin.shell.notifications")}
                      title={t("admin.shell.notifications")}
                      className="size-8 text-muted-foreground"
                    />
                  }
                >
                  <BellIcon className="size-4" />
                </DropdownMenuTrigger>
                <DropdownMenuContent align="end" className="min-w-48">
                  <DropdownMenuGroup>
                    <DropdownMenuLabel className="text-ui">
                      {t("admin.shell.noNotifications")}
                    </DropdownMenuLabel>
                  </DropdownMenuGroup>
                </DropdownMenuContent>
              </DropdownMenu>

              <DropdownMenu>
                <DropdownMenuTrigger
                  render={
                    <Button
                      type="button"
                      variant="ghost"
                      size="icon"
                      aria-label={t("admin.shell.help")}
                      title={t("admin.shell.help")}
                      className="size-8 text-muted-foreground"
                    />
                  }
                >
                  <CircleHelpIcon className="size-4" />
                </DropdownMenuTrigger>
                <DropdownMenuContent align="end" className="min-w-48">
                  <DropdownMenuGroup>
                    <DropdownMenuLabel className="text-ui">
                      {t("admin.shell.help")}
                    </DropdownMenuLabel>
                    <DropdownMenuItem
                      render={<Link to="/console/dashboard" />}
                      className="text-body"
                    >
                      {t("admin.shell.consoleHome")}
                    </DropdownMenuItem>
                  </DropdownMenuGroup>
                </DropdownMenuContent>
              </DropdownMenu>
            </div>
          </header>

          <main className="relative flex min-h-0 flex-1 flex-col px-6 py-6 md:px-7">
            <div className="flex-1">
              <Outlet />
            </div>
            {display.showFooter && (
              <footer className="mt-6 flex flex-wrap items-center justify-between gap-2 border-t border-border pt-4 text-ui color-muted">
                <span>{t("admin.shell.footerCopyright")}</span>
                <span className="flex flex-wrap items-center gap-4">
                  <span>{t("admin.shell.footerIcp")}</span>
                  <span>{t("admin.shell.footerPolice")}</span>
                </span>
              </footer>
            )}
          </main>
        </div>

        {display.watermark && user && (
          <div
            aria-hidden="true"
            className="pointer-events-none fixed inset-0 z-30 overflow-hidden select-none"
          >
            <div
              className="grid h-full w-full opacity-[0.045]"
              style={{
                gridTemplateColumns: "repeat(4, minmax(0, 1fr))",
                gap: "64px",
                padding: "48px",
              } as CSSProperties}
            >
              {Array.from({ length: 24 }, (_, index) => (
                <span
                  key={index}
                  className="text-body whitespace-nowrap"
                  style={{ transform: "rotate(-18deg)" }}
                >
                  {user.userName} · {new Date().toLocaleString()}
                </span>
              ))}
            </div>
          </div>
        )}

        {passwordOpen && (
          <ChangePasswordDialog
            open={passwordOpen}
            onOpenChange={setPasswordOpen}
          />
        )}
      </div>
    </TooltipProvider>
  )
}

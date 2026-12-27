import type { LucideIcon } from "lucide-react"
import {
  DownloadIcon,
  GlobeIcon,
  LayoutDashboardIcon,
  MenuIcon,
  ServerIcon,
  SettingsIcon,
  ShieldCheckIcon,
  UsersIcon,
  WaypointsIcon,
} from "lucide-react"
import type { ParseKeys } from "i18next"

export type AdminNavItem = {
  path: string
  labelKey: ParseKeys
  icon: LucideIcon
  menuCode: string
}

// 管理后台主菜单：与菜单权限 33 项及设计稿页面保持一致。
export const adminNavItems: readonly AdminNavItem[] = [
  {
    path: "/admin/overview",
    labelKey: "admin.nav.overview",
    icon: LayoutDashboardIcon,
    menuCode: "admin:overview",
  },
  {
    path: "/admin/nodes",
    labelKey: "admin.nav.nodes",
    icon: ServerIcon,
    menuCode: "admin:node:list",
  },
  {
    path: "/admin/tunnels",
    labelKey: "admin.nav.tunnels",
    icon: WaypointsIcon,
    menuCode: "admin:tunnel:list",
  },
  {
    path: "/admin/domains",
    labelKey: "admin.nav.domains",
    icon: GlobeIcon,
    menuCode: "admin:domain:list",
  },
  {
    path: "/admin/downloads",
    labelKey: "admin.nav.downloads",
    icon: DownloadIcon,
    menuCode: "admin:download:list",
  },
  {
    path: "/admin/system/users",
    labelKey: "admin.nav.users",
    icon: UsersIcon,
    menuCode: "system:user:list",
  },
  {
    path: "/admin/system/roles",
    labelKey: "admin.nav.roles",
    icon: ShieldCheckIcon,
    menuCode: "system:role:list",
  },
  {
    path: "/admin/system/menus",
    labelKey: "admin.nav.menus",
    icon: MenuIcon,
    menuCode: "system:menu:list",
  },
  {
    path: "/admin/settings",
    labelKey: "admin.nav.settings",
    icon: SettingsIcon,
    menuCode: "system:setting:view",
  },
]

export function isAdminNavActive(pathname: string, path: string): boolean {
  return pathname === path || pathname.startsWith(path + "/")
}

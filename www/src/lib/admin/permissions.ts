import type { LucideIcon } from "lucide-react"
import {
  BoxesIcon,
  CirclePlusIcon,
  CpuIcon,
  DoorOpenIcon,
  DownloadIcon,
  GlobeIcon,
  LayoutDashboardIcon,
  MenuIcon,
  NetworkIcon,
  PaletteIcon,
  PlugIcon,
  PlugZapIcon,
  ScrollTextIcon,
  SendIcon,
  ServerIcon,
  SettingsIcon,
  ShieldCheckIcon,
  TerminalIcon,
  UserIcon,
  UsersIcon,
  WaypointsIcon,
} from "lucide-react"
import type { ParseKeys } from "i18next"

export type PermissionItemType = "menu" | "button" | "directory"

export type PermissionMenuItem = {
  code: string
  nameKey: ParseKeys
  type: PermissionItemType
  parentCode?: string
  path: string
  icon: string
  iconComponent: LucideIcon
  sort: number
}

export type PermissionMenuGroup = {
  group: string
  nameKey: ParseKeys
  icon: string
  iconComponent: LucideIcon
  order: number
  items: PermissionMenuItem[]
}

export type PermissionButtonItem = {
  code: string
  nameKey: ParseKeys
  module: string
  sort: number
  defaultSelected: boolean
}

export type PermissionButtonModule = {
  key: string
  nameKey: ParseKeys
  icon: string
  iconComponent: LucideIcon
  sort: number
  items: PermissionButtonItem[]
}

const iconByName: Record<string, LucideIcon> = {
  "layout-dashboard": LayoutDashboardIcon,
  "circle-plus": CirclePlusIcon,
  waypoints: WaypointsIcon,
  globe: GlobeIcon,
  server: ServerIcon,
  download: DownloadIcon,
  users: UsersIcon,
  "shield-check": ShieldCheckIcon,
  menu: MenuIcon,
  settings: SettingsIcon,
  terminal: TerminalIcon,
  "scroll-text": ScrollTextIcon,
  boxes: BoxesIcon,
  "door-open": DoorOpenIcon,
  plug: PlugIcon,
  network: NetworkIcon,
  cpu: CpuIcon,
  send: SendIcon,
  user: UserIcon,
  palette: PaletteIcon,
  "plug-zap": PlugZapIcon,
}

export function resolveAdminIcon(name: string): LucideIcon {
  return iconByName[name] ?? LayoutDashboardIcon
}

// 与 backend 菜单权限常量保持一致：33 项，按目录分组。
export const menuPermissionGroups: PermissionMenuGroup[] = [
  {
    group: "console",
    nameKey: "admin.permissionGroups.console",
    icon: "layout-dashboard",
    iconComponent: LayoutDashboardIcon,
    order: 1,
    items: [
      {
        code: "console:dashboard",
        nameKey: "admin.permissions.dashboard",
        type: "menu",
        path: "/console/dashboard",
        icon: "layout-dashboard",
        iconComponent: LayoutDashboardIcon,
        sort: 1,
      },
      {
        code: "console:tunnel:create",
        nameKey: "admin.permissions.createTunnel",
        type: "menu",
        path: "/console/tunnels/create",
        icon: "circle-plus",
        iconComponent: CirclePlusIcon,
        sort: 2,
      },
      {
        code: "console:tunnel:list",
        nameKey: "admin.permissions.manageTunnels",
        type: "menu",
        path: "/console/tunnels",
        icon: "waypoints",
        iconComponent: WaypointsIcon,
        sort: 3,
      },
      {
        code: "console:domain:list",
        nameKey: "admin.permissions.domains",
        type: "menu",
        path: "/console/domains",
        icon: "globe",
        iconComponent: GlobeIcon,
        sort: 4,
      },
      {
        code: "console:node:list",
        nameKey: "admin.permissions.nodeStatus",
        type: "menu",
        path: "/console/nodes",
        icon: "server",
        iconComponent: ServerIcon,
        sort: 5,
      },
      {
        code: "console:download:list",
        nameKey: "admin.permissions.downloads",
        type: "menu",
        path: "/console/downloads",
        icon: "download",
        iconComponent: DownloadIcon,
        sort: 6,
      },
    ],
  },
  {
    group: "ops",
    nameKey: "admin.permissionGroups.opsManagement",
    icon: "layout-dashboard",
    iconComponent: LayoutDashboardIcon,
    order: 2,
    items: [
      {
        code: "admin:overview",
        nameKey: "admin.nav.overview",
        type: "menu",
        path: "/admin/overview",
        icon: "layout-dashboard",
        iconComponent: LayoutDashboardIcon,
        sort: 1,
      },
      {
        code: "admin:node:list",
        nameKey: "admin.nav.nodes",
        type: "menu",
        path: "/admin/nodes",
        icon: "server",
        iconComponent: ServerIcon,
        sort: 2,
      },
      {
        code: "admin:tunnel:list",
        nameKey: "admin.nav.tunnels",
        type: "menu",
        path: "/admin/tunnels",
        icon: "waypoints",
        iconComponent: WaypointsIcon,
        sort: 3,
      },
      {
        code: "admin:domain:list",
        nameKey: "admin.nav.domains",
        type: "menu",
        path: "/admin/domains",
        icon: "globe",
        iconComponent: GlobeIcon,
        sort: 4,
      },
      {
        code: "ops:agent:list",
        nameKey: "admin.permissions.agentList",
        type: "menu",
        path: "/agents",
        icon: "server",
        iconComponent: ServerIcon,
        sort: 5,
      },
      {
        code: "admin:download:list",
        nameKey: "admin.permissions.downloads",
        type: "menu",
        path: "/admin/downloads",
        icon: "download",
        iconComponent: DownloadIcon,
        sort: 6,
      },
    ],
  },
  {
    group: "system",
    nameKey: "admin.permissionGroups.system",
    icon: "settings",
    iconComponent: SettingsIcon,
    order: 3,
    items: [
      {
        code: "system:user:list",
        nameKey: "admin.nav.users",
        type: "menu",
        path: "/admin/system/users",
        icon: "users",
        iconComponent: UsersIcon,
        sort: 1,
      },
      {
        code: "system:role:list",
        nameKey: "admin.nav.roles",
        type: "menu",
        path: "/admin/system/roles",
        icon: "shield-check",
        iconComponent: ShieldCheckIcon,
        sort: 2,
      },
      {
        code: "system:menu:list",
        nameKey: "admin.nav.menus",
        type: "menu",
        path: "/admin/system/menus",
        icon: "menu",
        iconComponent: MenuIcon,
        sort: 3,
      },
      {
        code: "system:setting:view",
        nameKey: "admin.nav.settings",
        type: "menu",
        path: "/admin/settings",
        icon: "settings",
        iconComponent: SettingsIcon,
        sort: 4,
      },
    ],
  },
  {
    group: "devops",
    nameKey: "admin.permissionGroups.devops",
    icon: "terminal",
    iconComponent: TerminalIcon,
    order: 4,
    items: [
      {
        code: "ops:debug:view",
        nameKey: "admin.permissions.debugTools",
        type: "menu",
        path: "/debug",
        icon: "terminal",
        iconComponent: TerminalIcon,
        sort: 1,
      },
      {
        code: "ops:audit:view",
        nameKey: "admin.permissions.auditLogs",
        type: "menu",
        path: "/admin/ops/audit",
        icon: "scroll-text",
        iconComponent: ScrollTextIcon,
        sort: 2,
      },
    ],
  },
  {
    group: "network",
    nameKey: "admin.permissionGroups.network",
    icon: "network",
    iconComponent: NetworkIcon,
    order: 5,
    items: [
      {
        code: "network:service:list",
        nameKey: "admin.permissions.serviceList",
        type: "menu",
        path: "/services",
        icon: "boxes",
        iconComponent: BoxesIcon,
        sort: 1,
      },
      {
        code: "network:service:detail",
        nameKey: "admin.permissions.serviceDetail",
        type: "menu",
        path: "/services/detail",
        icon: "boxes",
        iconComponent: BoxesIcon,
        sort: 2,
      },
      {
        code: "network:service:create",
        nameKey: "admin.permissions.serviceCreate",
        type: "menu",
        path: "/services/create",
        icon: "circle-plus",
        iconComponent: CirclePlusIcon,
        sort: 3,
      },
      {
        code: "network:gateway:list",
        nameKey: "admin.permissions.gatewayList",
        type: "menu",
        path: "/frp/servers",
        icon: "door-open",
        iconComponent: DoorOpenIcon,
        sort: 4,
      },
      {
        code: "network:gateway:create",
        nameKey: "admin.permissions.gatewayCreate",
        type: "menu",
        path: "/frp/servers/create",
        icon: "circle-plus",
        iconComponent: CirclePlusIcon,
        sort: 5,
      },
      {
        code: "network:gateway:detail",
        nameKey: "admin.permissions.gatewayDetail",
        type: "menu",
        path: "/frp/servers/detail",
        icon: "door-open",
        iconComponent: DoorOpenIcon,
        sort: 6,
      },
      {
        code: "network:connector:list",
        nameKey: "admin.permissions.connectorList",
        type: "menu",
        path: "/frp/clients",
        icon: "plug",
        iconComponent: PlugIcon,
        sort: 7,
      },
      {
        code: "network:connector:detail",
        nameKey: "admin.permissions.connectorDetail",
        type: "menu",
        path: "/frp/clients/detail",
        icon: "plug",
        iconComponent: PlugIcon,
        sort: 8,
      },
      {
        code: "network:wireguard:list",
        nameKey: "admin.permissions.wireguardList",
        type: "menu",
        path: "/wireguard",
        icon: "network",
        iconComponent: NetworkIcon,
        sort: 9,
      },
    ],
  },
  {
    group: "application",
    nameKey: "admin.permissionGroups.application",
    icon: "cpu",
    iconComponent: CpuIcon,
    order: 6,
    items: [
      {
        code: "app:worker:list",
        nameKey: "admin.permissions.workerList",
        type: "menu",
        path: "/workers",
        icon: "cpu",
        iconComponent: CpuIcon,
        sort: 1,
      },
      {
        code: "app:worker:create",
        nameKey: "admin.permissions.workerCreate",
        type: "menu",
        path: "/workers/create",
        icon: "circle-plus",
        iconComponent: CirclePlusIcon,
        sort: 2,
      },
      {
        code: "app:worker:publish",
        nameKey: "admin.permissions.workerPublish",
        type: "menu",
        path: "/workers/publish",
        icon: "send",
        iconComponent: SendIcon,
        sort: 3,
      },
    ],
  },
  {
    group: "account",
    nameKey: "admin.permissionGroups.account",
    icon: "user",
    iconComponent: UserIcon,
    order: 7,
    items: [
      {
        code: "settings:account:view",
        nameKey: "admin.permissions.accountSettings",
        type: "menu",
        path: "/settings/account",
        icon: "user",
        iconComponent: UserIcon,
        sort: 1,
      },
      {
        code: "settings:appearance:view",
        nameKey: "admin.permissions.appearanceSettings",
        type: "menu",
        path: "/settings/appearance",
        icon: "palette",
        iconComponent: PaletteIcon,
        sort: 2,
      },
      {
        code: "settings:connection:view",
        nameKey: "admin.permissions.connectionSettings",
        type: "menu",
        path: "/settings/connection",
        icon: "plug-zap",
        iconComponent: PlugZapIcon,
        sort: 3,
      },
    ],
  },
]

// 与 backend 按钮权限常量保持一致：7 个功能模块、36 项。
export const buttonPermissionModules: PermissionButtonModule[] = [
  {
    key: "user",
    nameKey: "admin.nav.users",
    icon: "users",
    iconComponent: UsersIcon,
    sort: 1,
    items: [
      { code: "system:user:view", nameKey: "admin.permissionButtons.viewUser", module: "user", sort: 1, defaultSelected: true },
      { code: "system:user:create", nameKey: "admin.permissionButtons.createUser", module: "user", sort: 2, defaultSelected: true },
      { code: "system:user:update", nameKey: "admin.permissionButtons.updateUser", module: "user", sort: 3, defaultSelected: true },
      { code: "system:user:reset-password", nameKey: "admin.permissionButtons.resetPassword", module: "user", sort: 4, defaultSelected: true },
      { code: "system:user:toggle-status", nameKey: "admin.permissionButtons.toggleUser", module: "user", sort: 5, defaultSelected: true },
      { code: "system:user:export", nameKey: "admin.permissionButtons.exportUser", module: "user", sort: 6, defaultSelected: true },
      { code: "system:user:delete", nameKey: "admin.permissionButtons.deleteUser", module: "user", sort: 7, defaultSelected: false },
    ],
  },
  {
    key: "role",
    nameKey: "admin.nav.roles",
    icon: "shield-check",
    iconComponent: ShieldCheckIcon,
    sort: 2,
    items: [
      { code: "system:role:view", nameKey: "admin.permissionButtons.viewRole", module: "role", sort: 1, defaultSelected: true },
      { code: "system:role:create", nameKey: "admin.permissionButtons.createRole", module: "role", sort: 2, defaultSelected: true },
      { code: "system:role:update", nameKey: "admin.permissionButtons.updateRole", module: "role", sort: 3, defaultSelected: false },
      { code: "system:role:assign-permission", nameKey: "admin.permissionButtons.assignPermission", module: "role", sort: 4, defaultSelected: true },
      { code: "system:role:delete", nameKey: "admin.permissionButtons.deleteRole", module: "role", sort: 5, defaultSelected: false },
    ],
  },
  {
    key: "menu",
    nameKey: "admin.nav.menus",
    icon: "menu",
    iconComponent: MenuIcon,
    sort: 3,
    items: [
      { code: "system:menu:view", nameKey: "admin.permissionButtons.viewMenu", module: "menu", sort: 1, defaultSelected: true },
      { code: "system:menu:create", nameKey: "admin.permissionButtons.createMenu", module: "menu", sort: 2, defaultSelected: true },
      { code: "system:menu:update", nameKey: "admin.permissionButtons.updateMenu", module: "menu", sort: 3, defaultSelected: false },
      { code: "system:menu:delete", nameKey: "admin.permissionButtons.deleteMenu", module: "menu", sort: 4, defaultSelected: false },
    ],
  },
  {
    key: "node",
    nameKey: "admin.nav.nodes",
    icon: "server",
    iconComponent: ServerIcon,
    sort: 4,
    items: [
      { code: "admin:node:view", nameKey: "admin.permissionButtons.viewNode", module: "node", sort: 1, defaultSelected: true },
      { code: "admin:node:create", nameKey: "admin.permissionButtons.createNode", module: "node", sort: 2, defaultSelected: true },
      { code: "admin:node:update", nameKey: "admin.permissionButtons.updateNode", module: "node", sort: 3, defaultSelected: true },
      { code: "admin:node:toggle-status", nameKey: "admin.permissionButtons.toggleNode", module: "node", sort: 4, defaultSelected: true },
      { code: "admin:node:export", nameKey: "admin.permissionButtons.exportNode", module: "node", sort: 5, defaultSelected: true },
      { code: "admin:node:delete", nameKey: "admin.permissionButtons.deleteNode", module: "node", sort: 6, defaultSelected: false },
    ],
  },
  {
    key: "tunnel",
    nameKey: "admin.nav.tunnels",
    icon: "waypoints",
    iconComponent: WaypointsIcon,
    sort: 5,
    items: [
      { code: "admin:tunnel:view", nameKey: "admin.permissionButtons.viewTunnel", module: "tunnel", sort: 1, defaultSelected: true },
      { code: "admin:tunnel:copy-address", nameKey: "admin.permissionButtons.copyAddress", module: "tunnel", sort: 2, defaultSelected: true },
      { code: "admin:tunnel:toggle-status", nameKey: "admin.permissionButtons.toggleTunnel", module: "tunnel", sort: 3, defaultSelected: true },
      { code: "admin:tunnel:export", nameKey: "admin.permissionButtons.exportTunnel", module: "tunnel", sort: 4, defaultSelected: true },
      { code: "admin:tunnel:delete", nameKey: "admin.permissionButtons.deleteTunnel", module: "tunnel", sort: 5, defaultSelected: false },
    ],
  },
  {
    key: "domain",
    nameKey: "admin.nav.domains",
    icon: "globe",
    iconComponent: GlobeIcon,
    sort: 6,
    items: [
      { code: "admin:domain:view", nameKey: "admin.permissionButtons.viewDomain", module: "domain", sort: 1, defaultSelected: true },
      { code: "admin:domain:create", nameKey: "admin.permissionButtons.createDomain", module: "domain", sort: 2, defaultSelected: true },
      { code: "admin:domain:recheck", nameKey: "admin.permissionButtons.recheckDomain", module: "domain", sort: 3, defaultSelected: true },
      { code: "admin:domain:delete", nameKey: "admin.permissionButtons.deleteDomain", module: "domain", sort: 4, defaultSelected: false },
    ],
  },
  {
    key: "setting",
    nameKey: "admin.nav.settings",
    icon: "settings",
    iconComponent: SettingsIcon,
    sort: 7,
    items: [
      { code: "system:setting:view", nameKey: "admin.permissionButtons.viewSetting", module: "setting", sort: 1, defaultSelected: true },
      { code: "system:setting:update-general", nameKey: "admin.permissionButtons.saveGeneralSettings", module: "setting", sort: 2, defaultSelected: true },
      { code: "system:setting:update-email", nameKey: "admin.permissionButtons.updateEmail", module: "setting", sort: 3, defaultSelected: true },
      { code: "system:setting:test-email", nameKey: "admin.permissionButtons.testEmail", module: "setting", sort: 4, defaultSelected: true },
      { code: "system:setting:rotate-key", nameKey: "admin.permissionButtons.rotateKey", module: "setting", sort: 5, defaultSelected: false },
    ],
  },
]

export const allMenuPermissionCodes = menuPermissionGroups.flatMap((group) =>
  group.items.map((item) => item.code)
)
export const allButtonPermissionCodes = buttonPermissionModules.flatMap(
  (group) => group.items.map((item) => item.code)
)

export const opsAdminMenuCodes = [
  "console:dashboard",
  "console:tunnel:list",
  "console:domain:list",
  "admin:overview",
  "admin:node:list",
  "admin:tunnel:list",
  "admin:domain:list",
  "system:user:list",
  "system:role:list",
]

export const defaultButtonCodesForOpsAdmin = buttonPermissionModules.flatMap(
  (group) => group.items.filter((item) => item.defaultSelected).map((item) => item.code)
)

export type RolePermissionDefaults = {
  menus: readonly string[]
  buttons: readonly string[]
}

const userRoleMenus = [
  "console:dashboard",
  "console:tunnel:create",
  "console:tunnel:list",
  "console:domain:list",
  "console:node:list",
  "console:download:list",
  "settings:account:view",
]

export const rolePermissionDefaults: Record<string, RolePermissionDefaults> = {
  super_admin: { menus: allMenuPermissionCodes, buttons: allButtonPermissionCodes },
  ops_admin: { menus: opsAdminMenuCodes, buttons: defaultButtonCodesForOpsAdmin },
  domain_admin: {
    menus: [
      "console:dashboard",
      "console:domain:list",
      "admin:overview",
      "admin:domain:list",
    ],
    buttons: [
      "system:user:view",
      "admin:node:view",
      "admin:tunnel:view",
      "admin:domain:view",
      "admin:domain:create",
      "admin:domain:recheck",
      "admin:domain:delete",
    ],
  },
  auditor: {
    menus: [
      "admin:overview",
      "admin:node:list",
      "admin:tunnel:list",
      "admin:domain:list",
      "ops:debug:view",
    ],
    buttons: [
      "system:user:view",
      "system:role:view",
      "system:menu:view",
      "admin:node:view",
      "admin:tunnel:view",
      "admin:domain:view",
      "system:setting:view",
    ],
  },
  user: { menus: userRoleMenus, buttons: [] },
  guest: { menus: ["console:node:list"], buttons: [] },
}

export function defaultPermissionsForRole(
  roleKey: string,
  legacyRole?: string
): RolePermissionDefaults {
  const found = rolePermissionDefaults[roleKey]
  if (found) return found
  if (legacyRole === "admin")
    return rolePermissionDefaults.super_admin
  return rolePermissionDefaults.user
}

export const menuPermissionNameByCode = new Map<string, ParseKeys>()
export const menuPermissionIconByCode = new Map<string, string>()
for (const group of menuPermissionGroups) {
  for (const item of group.items) {
    menuPermissionNameByCode.set(item.code, item.nameKey)
    menuPermissionIconByCode.set(item.code, item.icon)
  }
}
export const buttonPermissionNameByCode = new Map<string, ParseKeys>()
for (const group of buttonPermissionModules) {
  for (const item of group.items) {
    buttonPermissionNameByCode.set(item.code, item.nameKey)
  }
}

import {
  CirclePlusIcon,
  DownloadIcon,
  GlobeIcon,
  LayoutDashboardIcon,
  ServerIcon,
  WaypointsIcon,
  type LucideIcon,
} from "lucide-react"
import type { ParseKeys } from "i18next"

export type ConsoleNavItem = {
  path: string
  labelKey: ParseKeys
  icon: LucideIcon
}

export const consoleNavItems: readonly ConsoleNavItem[] = [
  {
    path: "/console/dashboard",
    labelKey: "navigation.consoleDashboard",
    icon: LayoutDashboardIcon,
  },
  {
    path: "/console/tunnels/create",
    labelKey: "navigation.consoleCreate",
    icon: CirclePlusIcon,
  },
  {
    path: "/console/tunnels",
    labelKey: "navigation.consoleTunnels",
    icon: WaypointsIcon,
  },
  {
    path: "/console/domains",
    labelKey: "navigation.consoleDomains",
    icon: GlobeIcon,
  },
  {
    path: "/console/nodes",
    labelKey: "navigation.consoleNodes",
    icon: ServerIcon,
  },
  {
    path: "/console/downloads",
    labelKey: "navigation.consoleDownloads",
    icon: DownloadIcon,
  },
]

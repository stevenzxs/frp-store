import { useTranslation } from "react-i18next"
import type { ParseKeys } from "i18next"
import { StatusBadge } from "@/components/base/status-badge"
import type { StatusTone } from "@/lib/resource-status"
import type {
  AdminDownloadAvailability,
  AdminDnsStatus,
  AdminMenuStatus,
  AdminMenuType,
  AdminNodeStatus,
  AdminReleaseStatus,
  AdminRoleStatus,
  AdminTunnelStatus,
  AdminUserStatus,
  AdminVerifyStatus,
} from "@/lib/api/admin"
import {
  downloadAvailabilityMeta,
  releaseStatusMeta,
} from "@/lib/admin/downloads"

function StatusPill({
  tone,
  labelKey,
  confirmed = true,
}: {
  tone: StatusTone
  labelKey: ParseKeys
  confirmed?: boolean
}) {
  const { t } = useTranslation()
  return (
    <StatusBadge tone={tone} confirmed={confirmed}>
      {t(labelKey)}
    </StatusBadge>
  )
}

const tunnelMap: Record<
  AdminTunnelStatus,
  { tone: StatusTone; key: ParseKeys; confirmed?: boolean }
> = {
  running: { tone: "success", key: "admin.status.tunnelRunning" },
  pending_update: { tone: "warning", key: "admin.status.tunnelPendingUpdate" },
  pending_connect: {
    tone: "warning",
    key: "admin.status.tunnelPendingConnect",
    confirmed: false,
  },
  node_offline: { tone: "destructive", key: "admin.status.tunnelNodeOffline" },
  apply_failed: { tone: "destructive", key: "admin.status.tunnelApplyFailed" },
  stopped: { tone: "neutral", key: "admin.status.tunnelStopped" },
}

export function AdminTunnelStatusBadge({ status }: { status: AdminTunnelStatus }) {
  const item = tunnelMap[status] ?? tunnelMap.pending_connect
  return (
    <StatusPill
      tone={item.tone}
      labelKey={item.key}
      confirmed={item.confirmed}
    />
  )
}

const nodeMap: Record<
  AdminNodeStatus,
  { tone: StatusTone; key: ParseKeys; confirmed?: boolean }
> = {
  online: { tone: "success", key: "admin.status.nodeOnline" },
  maintenance: { tone: "warning", key: "admin.status.nodeMaintenance" },
  offline: { tone: "destructive", key: "admin.status.nodeOffline" },
}

export function AdminNodeStatusBadge({ status }: { status: AdminNodeStatus }) {
  const item = nodeMap[status] ?? nodeMap.offline
  return (
    <StatusPill
      tone={item.tone}
      labelKey={item.key}
      confirmed={item.confirmed}
    />
  )
}

const userMap: Record<
  AdminUserStatus,
  { tone: StatusTone; key: ParseKeys; confirmed?: boolean }
> = {
  active: { tone: "success", key: "admin.status.userActive" },
  pending: { tone: "warning", key: "admin.status.userPending", confirmed: false },
  disabled: { tone: "neutral", key: "admin.status.userDisabled" },
}

export function AdminUserStatusBadge({ status }: { status: AdminUserStatus }) {
  const item = userMap[status] ?? userMap.disabled
  return (
    <StatusPill
      tone={item.tone}
      labelKey={item.key}
      confirmed={item.confirmed}
    />
  )
}

const roleMap: Record<
  AdminRoleStatus,
  { tone: StatusTone; key: ParseKeys }
> = {
  active: { tone: "success", key: "admin.status.roleActive" },
  disabled: { tone: "neutral", key: "admin.status.roleDisabled" },
}

export function AdminRoleStatusBadge({ status }: { status: AdminRoleStatus }) {
  const item = roleMap[status] ?? roleMap.disabled
  return <StatusPill tone={item.tone} labelKey={item.key} />
}

const verifyMap: Record<
  AdminVerifyStatus,
  { tone: StatusTone; key: ParseKeys; confirmed?: boolean }
> = {
  verified: { tone: "success", key: "admin.status.domainVerified" },
  pending: { tone: "warning", key: "admin.status.domainPending", confirmed: false },
  failed: { tone: "destructive", key: "admin.status.domainFailed" },
}

export function AdminVerifyStatusBadge({
  status,
}: {
  status: AdminVerifyStatus
}) {
  const item = verifyMap[status] ?? verifyMap.pending
  return (
    <StatusPill
      tone={item.tone}
      labelKey={item.key}
      confirmed={item.confirmed}
    />
  )
}

const dnsMap: Record<
  AdminDnsStatus,
  { tone: StatusTone; key: ParseKeys; confirmed?: boolean }
> = {
  pointed: { tone: "success", key: "admin.status.dnsPointed" },
  pending_cname: {
    tone: "warning",
    key: "admin.status.dnsPendingCname",
    confirmed: false,
  },
  unchecked: {
    tone: "neutral",
    key: "admin.status.dnsUnchecked",
    confirmed: false,
  },
}

export function AdminDnsStatusBadge({ status }: { status: AdminDnsStatus }) {
  const item = dnsMap[status] ?? dnsMap.unchecked
  return (
    <StatusPill
      tone={item.tone}
      labelKey={item.key}
      confirmed={item.confirmed}
    />
  )
}

const menuTypeMap: Record<AdminMenuType, { tone: StatusTone; key: ParseKeys }> = {
  directory: { tone: "success", key: "admin.status.menuDirectory" },
  menu: { tone: "success", key: "admin.status.menuMenu" },
  button: { tone: "warning", key: "admin.status.menuButton" },
}

export function AdminMenuTypeBadge({ type }: { type: AdminMenuType }) {
  const item = menuTypeMap[type] ?? menuTypeMap.menu
  return <StatusPill tone={item.tone} labelKey={item.key} />
}

const menuStatusMap: Record<
  AdminMenuStatus,
  { tone: StatusTone; key: ParseKeys }
> = {
  enabled: { tone: "success", key: "admin.status.menuEnabled" },
  disabled: { tone: "neutral", key: "admin.status.menuDisabled" },
}

export function AdminMenuStatusBadge({ status }: { status: AdminMenuStatus }) {
  const item = menuStatusMap[status] ?? menuStatusMap.disabled
  return <StatusPill tone={item.tone} labelKey={item.key} />
}

export function AdminReleaseStatusBadge({
  status,
}: {
  status: AdminReleaseStatus
}) {
  const item = releaseStatusMeta[status]
  return (
    <StatusPill
      tone={item.tone}
      labelKey={item.labelKey}
      confirmed={item.confirmed}
    />
  )
}

export function AdminDownloadAvailabilityBadge({
  availability,
}: {
  availability: AdminDownloadAvailability
}) {
  const item = downloadAvailabilityMeta[availability]
  return (
    <StatusPill
      tone={item.tone}
      labelKey={item.labelKey}
      confirmed={item.confirmed}
    />
  )
}

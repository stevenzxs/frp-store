import {
  ChangePasswordRequest,
  ChangePasswordResponse,
} from "../pb/api_user"
import {
  CheckAdminDomainDNSRequest,
  CheckAdminDomainDNSResponse,
  CheckAdminNodeRequest,
  CheckAdminNodeResponse,
  AdminSettingsResponse,
  CreateAdminDomainRequest,
  CreateAdminDomainResponse,
  CreateAdminMenuRequest,
  CreateAdminMenuResponse,
  CreateAdminNodeRequest,
  CreateAdminNodeResponse,
  CreateAdminRoleRequest,
  CreateAdminRoleResponse,
  CreateAdminTunnelRequest,
  CreateAdminTunnelResponse,
  CreateAdminUserRequest,
  CreateAdminUserResponse,
  DeleteAdminDomainRequest,
  DeleteAdminDomainResponse,
  DeleteAdminMenuRequest,
  DeleteAdminMenuResponse,
  DeleteAdminNodeRequest,
  DeleteAdminNodeResponse,
  DeleteAdminRoleRequest,
  DeleteAdminRoleResponse,
  DeleteAdminTunnelRequest,
  DeleteAdminTunnelResponse,
  DeleteAdminUserRequest,
  DeleteAdminUserResponse,
  EnsureAdminNodeGatewayRequest,
  EnsureAdminNodeGatewayResponse,
  GetAdminDownloadsRequest,
  GetAdminDownloadsResponse,
  GetAdminNodeInstallStatusRequest,
  GetAdminNodeInstallStatusResponse,
  GetAdminOptionsRequest,
  GetAdminOptionsResponse,
  GetAdminOverviewRequest,
  GetAdminOverviewResponse,
  GetAdminSettingsRequest,
  GrantAdminTrafficPackageRequest,
  GrantAdminTrafficPackageResponse,
  InstallAdminNodeRequest,
  InstallAdminNodeResponse,
  GetRoleButtonPermissionsRequest,
  GetRoleMenuPermissionsRequest,
  ListAdminDomainsRequest,
  ListAdminDomainsResponse,
  ListAdminMenusRequest,
  ListAdminMenusResponse,
  ListAdminNodesRequest,
  ListAdminNodesResponse,
  ListAdminRolesRequest,
  ListAdminRolesResponse,
  ListAdminTunnelsRequest,
  ListAdminTunnelsResponse,
  ListAdminUsersRequest,
  ListAdminUsersResponse,
  ResetAdminUserPasswordRequest,
  ResetAdminUserPasswordResponse,
  ResetRoleButtonPermissionsRequest,
  RolePermissionsResponse,
  RotateAdminKeyRequest,
  RotateAdminKeyResponse,
  SaveRoleButtonPermissionsRequest,
  SaveRoleMenuPermissionsRequest,
  TestAdminEmailRequest,
  TestAdminEmailResponse,
  ToggleAdminTunnelRequest,
  ToggleAdminTunnelResponse,
  ToggleAdminUserStatusRequest,
  ToggleAdminUserStatusResponse,
  UpdateAdminMenuRequest,
  UpdateAdminMenuResponse,
  UpdateAdminNodeRequest,
  UpdateAdminNodeResponse,
  UpdateAdminRoleRequest,
  UpdateAdminRoleResponse,
  UpdateAdminSettingsRequest,
  UpdateAdminTunnelRequest,
  UpdateAdminTunnelResponse,
  UpdateAdminUserRequest,
  UpdateAdminUserResponse,
  VerifyAdminDomainRequest,
  VerifyAdminDomainResponse,
  type AdminDownloadRow as PbAdminDownloadRow,
  type AdminNodeInstallStep as PbAdminNodeInstallStep,
  type AdminDomainItem as PbAdminDomainItem,
  type AdminMenuItem as PbAdminMenuItem,
  type AdminNodeGateway as PbAdminNodeGateway,
  type AdminNodeItem as PbAdminNodeItem,
  type AdminOptionDomain as PbAdminOptionDomain,
  type AdminOptionGateway as PbAdminOptionGateway,
  type AdminRoleItem as PbAdminRoleItem,
  type AdminTunnelItem as PbAdminTunnelItem,
  type AdminUserItem as PbAdminUserItem,
  type NodeHealthItem as PbNodeHealthItem,
  type TrafficTrendBucket as PbTrafficTrendBucket,
} from "../pb/api_admin"
import { AdminNodeGatewayOptions } from "../pb/api_admin"
import { request } from "./request"
import type { RequestOptions } from "./request"

// 管理后台接口契约见 docs/admin-contract-frontend.md；编解码使用 idl/api_admin.proto 生成的类型。

export type AdminListParams = Partial<
  Pick<ListAdminUsersRequest, "page" | "pageSize" | "keyword">
>

export type AdminNodeStatus = "online" | "maintenance" | "offline"
export type AdminTunnelStatus =
  | "running"
  | "pending_update"
  | "pending_connect"
  | "node_offline"
  | "apply_failed"
  | "stopped"
export type AdminUserStatus = "active" | "pending" | "disabled"
export type AdminRoleStatus = "active" | "disabled"
export type AdminMenuType = "directory" | "menu" | "button"
export type AdminMenuStatus = "enabled" | "disabled"
export type AdminVerifyStatus = "verified" | "pending" | "failed"
export type AdminDnsStatus = "pointed" | "pending_cname" | "unchecked"
export type AdminDownloadComponent = "master" | "agent" | "client"
export type AdminDownloadOs = "linux" | "windows" | "darwin"
export type AdminDownloadArch = "amd64" | "arm64"
export type AdminDownloadAvailability = "available" | "unpublished" | "unknown"
export type AdminReleaseStatus = "published" | "unpublished" | "unknown"
export type AdminBinarySource = "auto" | "github" | "master"
export type AdminNodeInstallState = "pending" | "running" | "success" | "failed"
export type AdminNodeInstallStepStatus =
  | "pending"
  | "running"
  | "success"
  | "failed"
export type AdminNodeGateway = PbAdminNodeGateway
export type AdminOptionGateway = PbAdminOptionGateway
export type AdminOptionDomain = Omit<
  PbAdminOptionDomain,
  "verifyStatus"
> & {
  verifyStatus: AdminVerifyStatus
}

// 视图类型在生成的消息类型上收窄状态字段，避免手写字段与 proto 漂移。
export type AdminOverview = Omit<
  GetAdminOverviewResponse,
  "status" | "trafficSeries" | "recentTunnels" | "nodeHealth"
> & {
  trafficSeries: AdminTrafficBucket[]
  recentTunnels: AdminTunnelItem[]
  nodeHealth: AdminNodeHealthItem[]
}

export type AdminTrafficBucket = PbTrafficTrendBucket

export type AdminNodeHealthItem = Omit<PbNodeHealthItem, "status"> & {
  status: AdminNodeStatus
}

export type AdminNodeItem = Omit<PbAdminNodeItem, "status" | "gateway"> & {
  status: AdminNodeStatus
  gateway?: AdminNodeGateway
}

export type AdminTunnelItem = Omit<PbAdminTunnelItem, "status"> & {
  status: AdminTunnelStatus
}

export type AdminDomainItem = Omit<
  PbAdminDomainItem,
  "verifyStatus" | "dnsStatus"
> & {
  verifyStatus: AdminVerifyStatus
  dnsStatus: AdminDnsStatus
}

export type AdminUserItem = Omit<PbAdminUserItem, "status"> & {
  status: AdminUserStatus
}

export type AdminRoleItem = Omit<PbAdminRoleItem, "status"> & {
  status: AdminRoleStatus
}

export type AdminMenuItem = Omit<PbAdminMenuItem, "type" | "status"> & {
  type: AdminMenuType
  status: AdminMenuStatus
}

export type AdminDownloadRow = Omit<
  PbAdminDownloadRow,
  "component" | "os" | "arch" | "availability"
> & {
  component: AdminDownloadComponent
  os: AdminDownloadOs
  arch: AdminDownloadArch
  availability: AdminDownloadAvailability
}

export type AdminDownloads = Omit<
  GetAdminDownloadsResponse,
  "status" | "releaseStatus" | "rows"
> & {
  releaseStatus: AdminReleaseStatus
  rows: AdminDownloadRow[]
}

export type AdminNodeInstallStep = {
  key: string
  label: string
  status: AdminNodeInstallStepStatus
  detail: string
}

export type AdminNodeInstallStatus = {
  taskId: string
  state: AdminNodeInstallState
  message: string
  node?: AdminNodeItem
  steps: AdminNodeInstallStep[]
}

export type AdminNodeInstallResult = {
  taskId: string
  node?: AdminNodeItem
  state: AdminNodeInstallState
  message: string
}

type PbGeneralSettings = NonNullable<AdminSettingsResponse["general"]>
type PbEmailSettings = NonNullable<AdminSettingsResponse["email"]>
type PbSecuritySettings = NonNullable<AdminSettingsResponse["security"]>

export type AdminSettings = {
  general: Omit<PbGeneralSettings, "defaultTheme"> & {
    defaultTheme: "light" | "dark" | "system"
  }
  email: Omit<PbEmailSettings, "encryption"> & {
    encryption: "ssl_tls" | "starttls" | "none"
  }
  security: PbSecuritySettings
}

export type AdminOptions = {
  users: { id: bigint; username: string; email: string }[]
  nodes: { id: string; name: string; code: string }[]
  gateways: AdminOptionGateway[]
  domains: AdminOptionDomain[]
  roles: { id: bigint; key: string; name: string }[]
}

export type AdminNodeGatewayInput = {
  connectUrl: string
  bindAddr: string
  bindPort: number
}

export type AdminOptionsParams = {
  userId?: string | bigint | number
  onlyVerifiedDomains?: boolean
}

// 仅把与默认网关表单对应的三项传入 gateway 选项；其余字段留给后端默认值。
export function buildAdminNodeGatewayOptions(
  input: AdminNodeGatewayInput
): AdminNodeGatewayOptions {
  return AdminNodeGatewayOptions.create({
    connectUrls: [input.connectUrl.trim()],
    bindAddr: input.bindAddr.trim(),
    bindPort: input.bindPort,
  })
}

function normalizeNodeGateway(
  raw: PbAdminNodeGateway | undefined
): AdminNodeGateway | undefined {
  if (!raw) return undefined
  const frpServerId = raw.frpServerId ?? ""
  const name = raw.name ?? ""
  if (!frpServerId && !name) return undefined
  return {
    frpServerId,
    name,
    connectUrls: raw.connectUrls ?? [],
    bindAddr: raw.bindAddr ?? "",
    bindPort: raw.bindPort ?? 0,
    platformAuth: raw.platformAuth ?? false,
    sharingEnabled: raw.sharingEnabled ?? false,
    sharingProtocols: raw.sharingProtocols ?? [],
    sharingPortStart: raw.sharingPortStart ?? 0,
    sharingPortEnd: raw.sharingPortEnd ?? 0,
    configMode: raw.configMode ?? "",
    desiredState: raw.desiredState ?? "",
    accessHosts: raw.accessHosts ?? [],
    version: raw.version ?? 0n,
  }
}

function normalizeNode(raw: PbAdminNodeItem): AdminNodeItem {
  return {
    id: raw.id,
    name: raw.name,
    code: raw.code,
    region: raw.region,
    status: raw.status as AdminNodeStatus,
    loadPercent: raw.loadPercent,
    tunnelCount: raw.tunnelCount ?? 0n,
    version: raw.version,
    updatedAt: raw.updatedAt ?? 0n,
    lastSeenAt: raw.lastSeenAt ?? 0n,
    remark: raw.remark,
    gateway: normalizeNodeGateway(raw.gateway),
  }
}

function normalizeVerifyStatus(value: string): AdminVerifyStatus {
  return value === "verified" || value === "failed" ? value : "pending"
}

function normalizeDownloadComponent(value: string): AdminDownloadComponent {
  return value === "agent" || value === "client" ? value : "master"
}

function normalizeDownloadOs(value: string): AdminDownloadOs {
  return value === "windows" || value === "darwin" ? value : "linux"
}

function normalizeDownloadArch(value: string): AdminDownloadArch {
  return value === "arm64" ? "arm64" : "amd64"
}

function normalizeReleaseStatus(value: string): AdminReleaseStatus {
  return value === "published" || value === "unpublished" ? value : "unknown"
}

function normalizeDownloadAvailability(
  value: string
): AdminDownloadAvailability {
  return value === "available" || value === "unpublished" ? value : "unknown"
}

function normalizeNodeInstallState(value: string): AdminNodeInstallState {
  return value === "running" || value === "success" || value === "failed"
    ? value
    : "pending"
}

function normalizeInstallStepStatus(
  value: string
): AdminNodeInstallStepStatus {
  return value === "running" || value === "success" || value === "failed"
    ? value
    : "pending"
}

function normalizeDownloadRow(raw: PbAdminDownloadRow): AdminDownloadRow {
  return {
    component: normalizeDownloadComponent(raw.component),
    os: normalizeDownloadOs(raw.os),
    arch: normalizeDownloadArch(raw.arch),
    fileName: raw.fileName,
    version: raw.version,
    downloadUrl: raw.downloadUrl,
    dockerImage: raw.dockerImage,
    dockerCommand: raw.dockerCommand,
    availability: normalizeDownloadAvailability(raw.availability),
    note: raw.note,
  }
}

function normalizeInstallSteps(
  steps: readonly PbAdminNodeInstallStep[] | undefined
): AdminNodeInstallStep[] {
  return (steps ?? []).map((step) => ({
    key: step.key,
    label: step.label,
    status: normalizeInstallStepStatus(step.status),
    detail: step.detail,
  }))
}

function normalizeTunnel(raw: PbAdminTunnelItem): AdminTunnelItem {
  return {
    id: raw.id,
    name: raw.name,
    protocol: raw.protocol,
    status: raw.status as AdminTunnelStatus,
    userId: raw.userId ?? 0n,
    userName: raw.userName,
    nodeId: raw.nodeId,
    nodeName: raw.nodeName,
    publicEntry: raw.publicEntry,
    localAddress: raw.localAddress,
    localPort: raw.localPort,
    remotePort: raw.remotePort,
    publicUrl: raw.publicUrl,
    version: raw.version ?? 0n,
    createdAt: raw.createdAt ?? 0n,
    updatedAt: raw.updatedAt ?? 0n,
    bandwidthLimitMbps: raw.bandwidthLimitMbps ?? 0,
    quotaBytes: raw.quotaBytes ?? 0n,
    quotaCycleStartedAt: raw.quotaCycleStartedAt ?? 0n,
    quotaCycleEndsAt: raw.quotaCycleEndsAt ?? 0n,
    quotaCycleUsedOutBytes: raw.quotaCycleUsedOutBytes ?? 0n,
    packageBalanceBytes: raw.packageBalanceBytes ?? 0n,
    quotaRemainingBytes: raw.quotaRemainingBytes ?? 0n,
    quotaBlocked: raw.quotaBlocked ?? false,
    quotaBlockedAt: raw.quotaBlockedAt ?? 0n,
    quotaUnlimited: raw.quotaUnlimited ?? (raw.quotaBytes ?? 0n) <= 0n,
    stopped: raw.stopped ?? false,
  }
}

function normalizeDomain(raw: PbAdminDomainItem): AdminDomainItem {
  return {
    id: raw.id,
    hostname: raw.hostname,
    userId: raw.userId ?? 0n,
    userName: raw.userName,
    verifyStatus: raw.verifyStatus as AdminVerifyStatus,
    dnsStatus: raw.dnsStatus as AdminDnsStatus,
    boundTunnelId: raw.boundTunnelId,
    boundTunnelName: raw.boundTunnelName,
    createdAt: raw.createdAt ?? 0n,
    boundAt: raw.boundAt ?? 0n,
    lastCheckedAt: raw.lastCheckedAt ?? 0n,
    lastErrorReason: raw.lastErrorReason,
    txtToken: raw.txtToken,
  }
}

function normalizeUser(raw: PbAdminUserItem): AdminUserItem {
  return {
    id: raw.id ?? 0n,
    username: raw.username,
    email: raw.email,
    role: raw.role,
    roleName: raw.roleName,
    status: raw.status as AdminUserStatus,
    createdAt: raw.createdAt ?? 0n,
    lastLoginAt: raw.lastLoginAt ?? 0n,
  }
}

function normalizeRole(raw: PbAdminRoleItem): AdminRoleItem {
  return {
    id: raw.id ?? 0n,
    name: raw.name,
    key: raw.key,
    description: raw.description,
    memberCount: raw.memberCount ?? 0n,
    status: raw.status as AdminRoleStatus,
    createdAt: raw.createdAt ?? 0n,
    menuPermissionCount: raw.menuPermissionCount ?? 0n,
    buttonPermissionCount: raw.buttonPermissionCount ?? 0n,
  }
}

function normalizeMenu(raw: PbAdminMenuItem): AdminMenuItem {
  return {
    id: raw.id ?? 0n,
    name: raw.name,
    code: raw.code,
    type: raw.type as AdminMenuType,
    parentCode: raw.parentCode,
    path: raw.path,
    icon: raw.icon,
    sort: raw.sort,
    status: raw.status as AdminMenuStatus,
    createdAt: raw.createdAt ?? 0n,
  }
}

function normalizeSettings(raw: AdminSettingsResponse): AdminSettings {
  const general = raw.general
  const email = raw.email
  const security = raw.security
  const theme = general?.defaultTheme ?? ""
  const encryption = email?.encryption ?? ""
  return {
    general: {
      defaultTheme:
        theme === "dark" || theme === "system" ? theme : "light",
      showFooter: general?.showFooter ?? true,
      watermark: general?.watermark ?? false,
    },
    email: {
      smtpHost: email?.smtpHost ?? "",
      smtpPort: email?.smtpPort || 465,
      fromEmail: email?.fromEmail ?? "",
      authCode: email?.authCode ?? "",
      authCodeConfigured: email?.authCodeConfigured ?? false,
      encryption:
        encryption === "starttls" || encryption === "none"
          ? encryption
          : "ssl_tls",
      registerEmailCodeEnabled: email?.registerEmailCodeEnabled ?? true,
    },
    security: {
      twoFactorEnabled: security?.twoFactorEnabled ?? false,
      lastKeyRotatedAt: security?.lastKeyRotatedAt ?? 0n,
      keyRotationDays: security?.keyRotationDays || 90,
      loginFailureLimit: security?.loginFailureLimit || 5,
      loginLockMinutes: security?.loginLockMinutes || 15,
    },
  }
}

function toRolePermissionSet(response: RolePermissionsResponse): RolePermissionSet {
  return {
    role: response.role ? normalizeRole(response.role) : undefined,
    codes: response.codes ?? [],
    menuSelectedCount: response.menuSelectedCount ?? 0n,
    memberCount: response.memberCount ?? 0n,
    buttonSelectedCount: response.buttonSelectedCount ?? 0n,
  }
}

function parseBigIntId(value: string | undefined): bigint {
  if (!value) return 0n
  try {
    return BigInt(value)
  } catch {
    return 0n
  }
}

// 概览
export async function getAdminOverview(
  rangeDays: 7 | 30,
  options?: RequestOptions
): Promise<AdminOverview> {
  const response = await request(
    "/api/v2/admin/overview/get",
    "POST",
    GetAdminOverviewRequest,
    GetAdminOverviewResponse,
    { rangeDays },
    options
  )
  return {
    capturedAtMs: response.capturedAtMs ?? 0n,
    nodesTotal: response.nodesTotal ?? 0n,
    nodesOnline: response.nodesOnline ?? 0n,
    nodesMaintenance: response.nodesMaintenance ?? 0n,
    nodesOffline: response.nodesOffline ?? 0n,
    tunnelsRunning: response.tunnelsRunning ?? 0n,
    tunnelsPending: response.tunnelsPending ?? 0n,
    tunnelsError: response.tunnelsError ?? 0n,
    usersTotal: response.usersTotal ?? 0n,
    usersNewThisMonth: response.usersNewThisMonth ?? 0n,
    usersAdmin: response.usersAdmin ?? 0n,
    todayTrafficInBytes: response.todayTrafficInBytes ?? 0n,
    todayTrafficOutBytes: response.todayTrafficOutBytes ?? 0n,
    todayTrafficTotalBytes: response.todayTrafficTotalBytes ?? 0n,
    trafficSeries: (response.trafficSeries ?? []).map(
      (item: PbTrafficTrendBucket) => ({
        day: item.day,
        trafficIn: item.trafficIn ?? 0n,
        trafficOut: item.trafficOut ?? 0n,
      })
    ),
    recentTunnels: (response.recentTunnels ?? []).map(normalizeTunnel),
    nodeHealth: (response.nodeHealth ?? []).map((item: PbNodeHealthItem) => ({
      nodeId: item.nodeId,
      name: item.name,
      region: item.region,
      status: item.status as AdminNodeStatus,
      loadPercent: item.loadPercent,
      lastSeenAt: item.lastSeenAt ?? 0n,
    })),
  }
}

// 节点
export type AdminNodeListParams = AdminListParams & {
  status?: string
  region?: string
}

export async function listAdminNodes(
  params: AdminNodeListParams = {},
  options?: RequestOptions
) {
  const response = await request(
    "/api/v2/admin/nodes/list",
    "POST",
    ListAdminNodesRequest,
    ListAdminNodesResponse,
    {
      page: params.page ?? 1,
      pageSize: params.pageSize ?? 20,
      keyword: params.keyword ?? "",
      status: params.status ?? "",
      region: params.region ?? "",
      sort: "",
    },
    options
  )
  return {
    nodes: (response.nodes ?? []).map(normalizeNode),
    total: response.total ?? 0n,
  }
}

export async function createAdminNode(input: {
  name: string
  code?: string
  region: string
  status?: AdminNodeStatus
  remark?: string
  gateway?: AdminNodeGatewayInput
}) {
  const response = await request(
    "/api/v2/admin/nodes/create",
    "POST",
    CreateAdminNodeRequest,
    CreateAdminNodeResponse,
    {
      name: input.name,
      code: input.code ?? "",
      region: input.region,
      status: input.status ?? "",
      remark: input.remark ?? "",
      gateway: input.gateway
        ? buildAdminNodeGatewayOptions(input.gateway)
        : undefined,
    }
  )
  return normalizeNode(response.node ?? ({} as PbAdminNodeItem))
}

export async function updateAdminNode(input: {
  id: string
  name: string
  region: string
  status: AdminNodeStatus
  remark?: string
}) {
  const response = await request(
    "/api/v2/admin/nodes/update",
    "POST",
    UpdateAdminNodeRequest,
    UpdateAdminNodeResponse,
    {
      id: input.id,
      name: input.name,
      region: input.region,
      status: input.status,
      remark: input.remark ?? "",
      expectedVersion: 0n,
    }
  )
  return normalizeNode(response.node ?? ({} as PbAdminNodeItem))
}

export async function checkAdminNode(id: string) {
  const response = await request(
    "/api/v2/admin/nodes/check",
    "POST",
    CheckAdminNodeRequest,
    CheckAdminNodeResponse,
    { id }
  )
  return normalizeNode(response.node ?? ({} as PbAdminNodeItem))
}

export async function deleteAdminNode(id: string) {
  await request(
    "/api/v2/admin/nodes/delete",
    "POST",
    DeleteAdminNodeRequest,
    DeleteAdminNodeResponse,
    { id }
  )
}

export async function ensureAdminNodeGateway(input: {
  id: string
  gateway?: AdminNodeGatewayInput
}) {
  const response = await request(
    "/api/v2/admin/nodes/gateway/ensure",
    "POST",
    EnsureAdminNodeGatewayRequest,
    EnsureAdminNodeGatewayResponse,
    EnsureAdminNodeGatewayRequest.create({
      id: input.id,
      gateway: input.gateway
        ? buildAdminNodeGatewayOptions(input.gateway)
        : undefined,
    })
  )
  return {
    node: response.node ? normalizeNode(response.node) : undefined,
    gateway: normalizeNodeGateway(response.gateway),
    created: response.created ?? false,
  }
}

export async function installAdminNode(input: {
  name: string
  code?: string
  region?: string
  remark?: string
  sshHost: string
  sshPort?: number
  sshUser: string
  sshPassword: string
  apiUrl?: string
  releaseTag?: string
  binarySource?: AdminBinarySource
  gateway?: AdminNodeGatewayInput
}): Promise<AdminNodeInstallResult> {
  const response = await request(
    "/api/v2/admin/nodes/install",
    "POST",
    InstallAdminNodeRequest,
    InstallAdminNodeResponse,
    {
      name: input.name,
      code: input.code ?? "",
      region: input.region ?? "",
      remark: input.remark ?? "",
      sshHost: input.sshHost,
      sshPort: input.sshPort ?? 22,
      sshUser: input.sshUser,
      sshPassword: input.sshPassword,
      apiUrl: input.apiUrl ?? "",
      releaseTag: input.releaseTag ?? "",
      binarySource: input.binarySource ?? "auto",
      gateway: input.gateway
        ? buildAdminNodeGatewayOptions(input.gateway)
        : undefined,
    }
  )
  const rawNode = response.node
  return {
    taskId: response.taskId ?? "",
    node:
      rawNode && (rawNode.id || rawNode.name)
        ? normalizeNode(rawNode)
        : undefined,
    state: normalizeNodeInstallState(response.state),
    message: response.message ?? "",
  }
}

export async function getAdminNodeInstallStatus(
  taskId: string,
  options?: RequestOptions
): Promise<AdminNodeInstallStatus> {
  const response = await request(
    "/api/v2/admin/nodes/install/status",
    "POST",
    GetAdminNodeInstallStatusRequest,
    GetAdminNodeInstallStatusResponse,
    { taskId },
    options
  )
  const rawNode = response.node
  return {
    taskId: response.taskId || taskId,
    state: normalizeNodeInstallState(response.state),
    message: response.message ?? "",
    node:
      rawNode && (rawNode.id || rawNode.name)
        ? normalizeNode(rawNode)
        : undefined,
    steps: normalizeInstallSteps(response.steps),
  }
}

// 软件下载
export async function getAdminDownloads(
  params: { releaseTag?: string } = {},
  options?: RequestOptions
): Promise<AdminDownloads> {
  const response = await request(
    "/api/v2/admin/downloads/get",
    "POST",
    GetAdminDownloadsRequest,
    GetAdminDownloadsResponse,
    { releaseTag: params.releaseTag?.trim() ?? "" },
    options
  )
  return {
    gitVersion: response.gitVersion,
    gitCommit: response.gitCommit,
    buildDate: response.buildDate,
    releaseTag: response.releaseTag,
    defaultReleaseTag: response.defaultReleaseTag,
    repo: response.repo,
    dockerImage: response.dockerImage,
    githubProxyUrl: response.githubProxyUrl,
    releaseStatus: normalizeReleaseStatus(response.releaseStatus),
    rows: (response.rows ?? []).map(normalizeDownloadRow),
  }
}

// 隧道
export type AdminTunnelListParams = AdminListParams & {
  protocol?: string
  status?: string
}

export async function listAdminTunnels(
  params: AdminTunnelListParams = {},
  options?: RequestOptions
) {
  const response = await request(
    "/api/v2/admin/tunnels/list",
    "POST",
    ListAdminTunnelsRequest,
    ListAdminTunnelsResponse,
    {
      page: params.page ?? 1,
      pageSize: params.pageSize ?? 20,
      keyword: params.keyword ?? "",
      protocol: params.protocol ?? "",
      status: params.status ?? "",
      sort: "",
    },
    options
  )
  return {
    tunnels: (response.tunnels ?? []).map(normalizeTunnel),
    total: response.total ?? 0n,
  }
}

export async function createAdminTunnel(input: {
  name: string
  protocol: string
  userId: string
  nodeId: string
  localAddress: string
  localPort: number
  remotePort?: number
  domainId?: string
  bandwidthLimitMbps?: number
  quotaBytes?: bigint | number
  idempotencyKey: string
}) {
  const userId = parseBigIntId(input.userId)
  const response = await request(
    "/api/v2/admin/tunnels/create",
    "POST",
    CreateAdminTunnelRequest,
    CreateAdminTunnelResponse,
    {
      name: input.name,
      protocol: input.protocol,
      userId,
      nodeId: input.nodeId,
      localAddress: input.localAddress,
      localPort: input.localPort,
      remotePort: input.remotePort ?? 0,
      domainId: input.domainId ?? "",
      idempotencyKey: input.idempotencyKey,
      bandwidthLimitMbps: input.bandwidthLimitMbps ?? 0,
      quotaBytes: toBigIntBytes(input.quotaBytes),
    }
  )
  return normalizeTunnel(response.tunnel ?? ({} as PbAdminTunnelItem))
}

function toBigIntBytes(value: bigint | number | undefined): bigint {
  if (typeof value === "bigint") return value
  if (typeof value === "number" && Number.isFinite(value) && value > 0)
    return BigInt(Math.trunc(value))
  return 0n
}

export async function updateAdminTunnel(input: {
  id: string
  localAddress?: string
  localPort?: number
  bandwidthLimitMbps?: number
  quotaBytes?: bigint | number
}) {
  const payload: UpdateAdminTunnelRequest = {
    id: input.id,
    localAddress: input.localAddress ?? "",
    localPort: input.localPort ?? 0,
    expectedVersion: 0n,
  }
  if (input.bandwidthLimitMbps !== undefined)
    payload.bandwidthLimitMbps = input.bandwidthLimitMbps
  if (input.quotaBytes !== undefined)
    payload.quotaBytes = toBigIntBytes(input.quotaBytes)
  const response = await request(
    "/api/v2/admin/tunnels/update",
    "POST",
    UpdateAdminTunnelRequest,
    UpdateAdminTunnelResponse,
    payload
  )
  return normalizeTunnel(response.tunnel ?? ({} as PbAdminTunnelItem))
}

export async function grantAdminTrafficPackage(input: {
  tunnelId?: string
  frpClientProxyId?: string
  packageId?: string
  packageBytes?: bigint | number
  note?: string
}) {
  const response = await request(
    "/api/v2/admin/tunnels/traffic-packages/grant",
    "POST",
    GrantAdminTrafficPackageRequest,
    GrantAdminTrafficPackageResponse,
    {
      id: "",
      tunnelId: input.tunnelId ?? "",
      frpClientProxyId: input.frpClientProxyId ?? "",
      packageId: input.packageId ?? "",
      packageBytes: toBigIntBytes(input.packageBytes),
      note: input.note ?? "",
    }
  )
  return {
    tunnel: normalizeTunnel(response.tunnel ?? ({} as PbAdminTunnelItem)),
    message: response.message ?? "",
  }
}

export async function setAdminTunnelStopped(id: string, stopped: boolean) {
  const response = await request(
    "/api/v2/admin/tunnels/toggle",
    "POST",
    ToggleAdminTunnelRequest,
    ToggleAdminTunnelResponse,
    { id, expectedVersion: 0n, stopped }
  )
  return normalizeTunnel(response.tunnel ?? ({} as PbAdminTunnelItem))
}

export async function deleteAdminTunnel(id: string) {
  await request(
    "/api/v2/admin/tunnels/delete",
    "POST",
    DeleteAdminTunnelRequest,
    DeleteAdminTunnelResponse,
    { id, expectedVersion: 0n }
  )
}

// 域名
export type AdminDomainListParams = AdminListParams & {
  verifyStatus?: string
  dnsStatus?: string
}

export async function listAdminDomains(
  params: AdminDomainListParams = {},
  options?: RequestOptions
) {
  const response = await request(
    "/api/v2/admin/domains/list",
    "POST",
    ListAdminDomainsRequest,
    ListAdminDomainsResponse,
    {
      page: params.page ?? 1,
      pageSize: params.pageSize ?? 20,
      keyword: params.keyword ?? "",
      verifyStatus: params.verifyStatus ?? "",
      dnsStatus: params.dnsStatus ?? "",
      sort: "",
    },
    options
  )
  return {
    domains: (response.domains ?? []).map(normalizeDomain),
    total: response.total ?? 0n,
  }
}

export async function createAdminDomain(input: {
  hostname: string
  userId?: string
}) {
  const userId = parseBigIntId(input.userId)
  const response = await request(
    "/api/v2/admin/domains/create",
    "POST",
    CreateAdminDomainRequest,
    CreateAdminDomainResponse,
    { hostname: input.hostname, userId }
  )
  return normalizeDomain(response.domain ?? ({} as PbAdminDomainItem))
}

export async function verifyAdminDomain(id: string) {
  const response = await request(
    "/api/v2/admin/domains/verify",
    "POST",
    VerifyAdminDomainRequest,
    VerifyAdminDomainResponse,
    { id }
  )
  return normalizeDomain(response.domain ?? ({} as PbAdminDomainItem))
}

export async function checkAdminDomainDns(id: string) {
  const response = await request(
    "/api/v2/admin/domains/check-dns",
    "POST",
    CheckAdminDomainDNSRequest,
    CheckAdminDomainDNSResponse,
    { id }
  )
  return normalizeDomain(response.domain ?? ({} as PbAdminDomainItem))
}

export async function deleteAdminDomain(id: string) {
  await request(
    "/api/v2/admin/domains/delete",
    "POST",
    DeleteAdminDomainRequest,
    DeleteAdminDomainResponse,
    { id }
  )
}

// 用户
export type AdminUserListParams = AdminListParams & {
  role?: string
  status?: string
}

export async function listAdminUsers(
  params: AdminUserListParams = {},
  options?: RequestOptions
) {
  const response = await request(
    "/api/v2/admin/users/list",
    "POST",
    ListAdminUsersRequest,
    ListAdminUsersResponse,
    {
      page: params.page ?? 1,
      pageSize: params.pageSize ?? 20,
      keyword: params.keyword ?? "",
      role: params.role ?? "",
      status: params.status ?? "",
      sort: "",
    },
    options
  )
  return {
    users: (response.users ?? []).map(normalizeUser),
    total: response.total ?? 0n,
  }
}

export async function createAdminUser(input: {
  username: string
  email: string
  role: string
  status?: AdminUserStatus
  password?: string
}) {
  const response = await request(
    "/api/v2/admin/users/create",
    "POST",
    CreateAdminUserRequest,
    CreateAdminUserResponse,
    {
      username: input.username,
      email: input.email,
      role: input.role,
      status: input.status ?? "",
      password: input.password ?? "",
    }
  )
  return {
    user: normalizeUser(response.user ?? ({} as PbAdminUserItem)),
    temporaryPassword: response.temporaryPassword ?? "",
  }
}

export async function updateAdminUser(input: {
  id: string
  username?: string
  email?: string
  role?: string
  status?: AdminUserStatus
}) {
  const response = await request(
    "/api/v2/admin/users/update",
    "POST",
    UpdateAdminUserRequest,
    UpdateAdminUserResponse,
    {
      id: BigInt(input.id || "0"),
      username: input.username ?? "",
      email: input.email ?? "",
      role: input.role ?? "",
      status: input.status ?? "",
    }
  )
  return normalizeUser(response.user ?? ({} as PbAdminUserItem))
}

export async function setAdminUserStatus(id: string, status: AdminUserStatus) {
  const response = await request(
    "/api/v2/admin/users/toggle-status",
    "POST",
    ToggleAdminUserStatusRequest,
    ToggleAdminUserStatusResponse,
    { id: BigInt(id || "0"), status }
  )
  return normalizeUser(response.user ?? ({} as PbAdminUserItem))
}

export async function deleteAdminUser(id: string) {
  await request(
    "/api/v2/admin/users/delete",
    "POST",
    DeleteAdminUserRequest,
    DeleteAdminUserResponse,
    { id: BigInt(id || "0") }
  )
}

export async function resetAdminUserPassword(input: {
  id: string
  passwordMode: "random" | "custom"
  password?: string
}) {
  const response = await request(
    "/api/v2/admin/users/reset-password",
    "POST",
    ResetAdminUserPasswordRequest,
    ResetAdminUserPasswordResponse,
    {
      id: BigInt(input.id || "0"),
      passwordMode: input.passwordMode,
      password: input.password ?? "",
    }
  )
  return { temporaryPassword: response.temporaryPassword ?? "" }
}

// 角色与权限
export type AdminRoleListParams = AdminListParams & { status?: string }

export async function listAdminRoles(
  params: AdminRoleListParams = {},
  options?: RequestOptions
) {
  const response = await request(
    "/api/v2/admin/roles/list",
    "POST",
    ListAdminRolesRequest,
    ListAdminRolesResponse,
    {
      page: params.page ?? 1,
      pageSize: params.pageSize ?? 20,
      keyword: params.keyword ?? "",
      status: params.status ?? "",
      sort: "",
    },
    options
  )
  return {
    roles: (response.roles ?? []).map(normalizeRole),
    total: response.total ?? 0n,
  }
}

export async function createAdminRole(input: {
  name: string
  key: string
  description: string
  status?: AdminRoleStatus
}) {
  const response = await request(
    "/api/v2/admin/roles/create",
    "POST",
    CreateAdminRoleRequest,
    CreateAdminRoleResponse,
    {
      name: input.name,
      key: input.key,
      description: input.description,
      status: input.status ?? "",
    }
  )
  return normalizeRole(response.role ?? ({} as PbAdminRoleItem))
}

export async function updateAdminRole(input: {
  id: string
  name: string
  description: string
  status?: AdminRoleStatus
}) {
  const response = await request(
    "/api/v2/admin/roles/update",
    "POST",
    UpdateAdminRoleRequest,
    UpdateAdminRoleResponse,
    {
      id: BigInt(input.id || "0"),
      name: input.name,
      description: input.description,
      status: input.status ?? "",
    }
  )
  return normalizeRole(response.role ?? ({} as PbAdminRoleItem))
}

export async function deleteAdminRole(id: string) {
  await request(
    "/api/v2/admin/roles/delete",
    "POST",
    DeleteAdminRoleRequest,
    DeleteAdminRoleResponse,
    { id: BigInt(id || "0") }
  )
}

export type RolePermissionSet = Omit<
  RolePermissionsResponse,
  "status" | "role"
> & {
  role?: AdminRoleItem
}

export async function getRoleMenuPermissions(
  roleId: string,
  options?: RequestOptions
): Promise<RolePermissionSet> {
  const response = await request(
    "/api/v2/admin/roles/menu-permissions/get",
    "POST",
    GetRoleMenuPermissionsRequest,
    RolePermissionsResponse,
    { roleId: BigInt(roleId || "0") },
    options
  )
  return toRolePermissionSet(response)
}

export async function saveRoleMenuPermissions(
  roleId: string,
  codes: string[]
): Promise<RolePermissionSet> {
  const response = await request(
    "/api/v2/admin/roles/menu-permissions/save",
    "POST",
    SaveRoleMenuPermissionsRequest,
    RolePermissionsResponse,
    { roleId: BigInt(roleId || "0"), codes }
  )
  return toRolePermissionSet(response)
}

export async function getRoleButtonPermissions(
  roleId: string,
  options?: RequestOptions
): Promise<RolePermissionSet> {
  const response = await request(
    "/api/v2/admin/roles/button-permissions/get",
    "POST",
    GetRoleButtonPermissionsRequest,
    RolePermissionsResponse,
    { roleId: BigInt(roleId || "0") },
    options
  )
  return toRolePermissionSet(response)
}

export async function saveRoleButtonPermissions(
  roleId: string,
  codes: string[]
): Promise<RolePermissionSet> {
  const response = await request(
    "/api/v2/admin/roles/button-permissions/save",
    "POST",
    SaveRoleButtonPermissionsRequest,
    RolePermissionsResponse,
    { roleId: BigInt(roleId || "0"), codes }
  )
  return toRolePermissionSet(response)
}

export async function resetRoleButtonPermissions(
  roleId: string
): Promise<RolePermissionSet> {
  const response = await request(
    "/api/v2/admin/roles/button-permissions/reset",
    "POST",
    ResetRoleButtonPermissionsRequest,
    RolePermissionsResponse,
    { roleId: BigInt(roleId || "0") }
  )
  return toRolePermissionSet(response)
}

// 菜单
export type AdminMenuListParams = {
  keyword?: string
  type?: string
  status?: string
  page?: number
  pageSize?: number
}

export async function listAdminMenus(
  params: AdminMenuListParams = {},
  options?: RequestOptions
) {
  const response = await request(
    "/api/v2/admin/menus/list",
    "POST",
    ListAdminMenusRequest,
    ListAdminMenusResponse,
    {
      keyword: params.keyword ?? "",
      type: params.type ?? "",
      status: params.status ?? "",
      page: params.page ?? 1,
      pageSize: params.pageSize ?? 20,
    },
    options
  )
  return {
    menus: (response.menus ?? []).map(normalizeMenu),
    total: response.total ?? 0n,
  }
}

export async function createAdminMenu(input: {
  name: string
  code: string
  type: AdminMenuType
  parentCode?: string
  path?: string
  icon?: string
  sort: number
  status?: AdminMenuStatus
}) {
  const response = await request(
    "/api/v2/admin/menus/create",
    "POST",
    CreateAdminMenuRequest,
    CreateAdminMenuResponse,
    {
      name: input.name,
      code: input.code,
      type: input.type,
      parentCode: input.parentCode ?? "",
      path: input.path ?? "",
      icon: input.icon ?? "",
      sort: input.sort,
      status: input.status ?? "",
    }
  )
  return normalizeMenu(response.menu ?? ({} as PbAdminMenuItem))
}

export async function updateAdminMenu(input: {
  id: string
  name: string
  code: string
  type: AdminMenuType
  parentCode?: string
  path?: string
  icon?: string
  sort: number
  status: AdminMenuStatus
}) {
  const response = await request(
    "/api/v2/admin/menus/update",
    "POST",
    UpdateAdminMenuRequest,
    UpdateAdminMenuResponse,
    {
      id: BigInt(input.id || "0"),
      name: input.name,
      code: input.code,
      type: input.type,
      parentCode: input.parentCode ?? "",
      path: input.path ?? "",
      icon: input.icon ?? "",
      sort: input.sort,
      status: input.status,
    }
  )
  return normalizeMenu(response.menu ?? ({} as PbAdminMenuItem))
}

export async function deleteAdminMenu(id: string) {
  await request(
    "/api/v2/admin/menus/delete",
    "POST",
    DeleteAdminMenuRequest,
    DeleteAdminMenuResponse,
    { id: BigInt(id || "0") }
  )
}

// 系统设置
export async function getAdminSettings(
  options?: RequestOptions
): Promise<AdminSettings> {
  const response = await request(
    "/api/v2/admin/settings/get",
    "POST",
    GetAdminSettingsRequest,
    AdminSettingsResponse,
    {},
    options
  )
  return normalizeSettings(response)
}

// 仅提交调用方提供的变更段：backend 按实际变更段分别校验 update-general / update-email。
export async function updateAdminSettings(
  input: Partial<AdminSettings>
): Promise<AdminSettings> {
  const payload: UpdateAdminSettingsRequest = {}
  if (input.general) {
    payload.general = {
      defaultTheme: input.general.defaultTheme,
      showFooter: input.general.showFooter,
      watermark: input.general.watermark,
    }
  }
  if (input.email) {
    payload.email = {
      smtpHost: input.email.smtpHost,
      smtpPort: input.email.smtpPort,
      fromEmail: input.email.fromEmail,
      authCode: input.email.authCode,
      authCodeConfigured: input.email.authCodeConfigured,
      encryption: input.email.encryption,
      registerEmailCodeEnabled: input.email.registerEmailCodeEnabled,
    }
  }
  if (input.security) {
    payload.security = {
      twoFactorEnabled: input.security.twoFactorEnabled,
      lastKeyRotatedAt: input.security.lastKeyRotatedAt,
      keyRotationDays: input.security.keyRotationDays,
      loginFailureLimit: input.security.loginFailureLimit,
      loginLockMinutes: input.security.loginLockMinutes,
    }
  }
  const response = await request(
    "/api/v2/admin/settings/update",
    "POST",
    UpdateAdminSettingsRequest,
    AdminSettingsResponse,
    payload
  )
  return normalizeSettings(response)
}

export async function sendAdminTestEmail(to?: string) {
  const response = await request(
    "/api/v2/admin/settings/test-email",
    "POST",
    TestAdminEmailRequest,
    TestAdminEmailResponse,
    { to: to ?? "" }
  )
  return { message: response.message ?? "" }
}

export async function rotateAdminKey(): Promise<{
  newKey: string
  rotatedAt: bigint
}> {
  const response = await request(
    "/api/v2/admin/settings/rotate-key",
    "POST",
    RotateAdminKeyRequest,
    RotateAdminKeyResponse,
    {}
  )
  return {
    newKey: response.newKey ?? "",
    rotatedAt: response.rotatedAt ?? 0n,
  }
}

export async function getAdminOptions(
  params: AdminOptionsParams = {},
  options?: RequestOptions
): Promise<AdminOptions> {
  const response = await request(
    "/api/v2/admin/options/get",
    "POST",
    GetAdminOptionsRequest,
    GetAdminOptionsResponse,
    GetAdminOptionsRequest.create({
      userId:
        params.userId === undefined
          ? 0n
          : typeof params.userId === "bigint"
            ? params.userId
            : typeof params.userId === "number"
              ? BigInt(Math.max(0, Math.trunc(params.userId)))
              : parseBigIntId(params.userId),
      onlyVerifiedDomains: params.onlyVerifiedDomains ?? false,
    }),
    options
  )
  return {
    users: (response.users ?? []).map((item) => ({
      id: item.id ?? 0n,
      username: item.username,
      email: item.email,
    })),
    nodes: (response.nodes ?? []).map((item) => ({
      id: item.id,
      name: item.name,
      code: item.code,
    })),
    gateways: (response.gateways ?? [])
      .map((item) => ({
        id: item.id,
        name: item.name,
        nodeId: item.nodeId,
        nodeName: item.nodeName,
        shared: item.shared ?? false,
        protocols: item.protocols ?? [],
        portRangeStart: item.portRangeStart ?? 0,
        portRangeEnd: item.portRangeEnd ?? 0,
        connectUrls: item.connectUrls ?? [],
        bindAddr: item.bindAddr,
        bindPort: item.bindPort ?? 0,
      }))
      .filter((item) => item.id !== ""),
    domains: (response.domains ?? []).map((item) => ({
      id: item.id,
      hostname: item.hostname,
      userId: item.userId ?? 0n,
      userName: item.userName,
      verifyStatus: normalizeVerifyStatus(item.verifyStatus),
      verified: item.verified ?? false,
      bound: item.bound ?? false,
    })),
    roles: (response.roles ?? []).map((item) => ({
      id: item.id ?? 0n,
      key: item.key,
      name: item.name,
    })),
  }
}

// 自助修改密码（侧栏「修改密码」）
export async function changeOwnPassword(input: {
  currentPassword: string
  newPassword: string
}) {
  await request(
    "/api/v2/user/change-password",
    "POST",
    ChangePasswordRequest,
    ChangePasswordResponse,
    {
      currentPassword: input.currentPassword,
      newPassword: input.newPassword,
    }
  )
}

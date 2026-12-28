import {
  queryOptions,
  useMutation,
  useQuery,
  useQueryClient,
} from "@tanstack/react-query"
import type { QueryClient } from "@tanstack/react-query"
import {
  checkAdminDomainDns,
  checkAdminNode,
  createAdminDomain,
  createAdminMenu,
  createAdminNode,
  createAdminRole,
  createAdminTunnel,
  createAdminUser,
  deleteAdminDomain,
  deleteAdminMenu,
  deleteAdminNode,
  deleteAdminRole,
  deleteAdminTunnel,
  deleteAdminUser,
  ensureAdminNodeGateway,
  getAdminOptions,
  getAdminOverview,
  getAdminDownloads,
  getAdminNodeInstallStatus,
  getAdminSettings,
  getRoleButtonPermissions,
  getRoleMenuPermissions,
  grantAdminTrafficPackage,
  installAdminNode,
  listAdminDomains,
  listAdminMenus,
  listAdminNodes,
  listAdminRoles,
  listAdminTunnels,
  listAdminUsers,
  resetAdminUserPassword,
  resetRoleButtonPermissions,
  rotateAdminKey,
  saveRoleButtonPermissions,
  saveRoleMenuPermissions,
  sendAdminTestEmail,
  setAdminTunnelStopped,
  setAdminUserStatus,
  updateAdminMenu,
  updateAdminNode,
  updateAdminRole,
  updateAdminSettings,
  updateAdminTunnel,
  updateAdminUser,
  verifyAdminDomain,
  type AdminDomainListParams,
  type AdminMenuListParams,
  type AdminNodeInstallStatus,
  type AdminNodeListParams,
  type AdminOptionsParams,
  type AdminRoleListParams,
  type AdminTunnelListParams,
  type AdminUserListParams,
} from "../api/admin"
import { usePageVisible } from "./visibility"

export const adminKeys = {
  all: ["admin"] as const,
  overview: (rangeDays: 7 | 30) => ["admin", "overview", rangeDays] as const,
  downloads: (releaseTag: string) =>
    ["admin", "downloads", releaseTag] as const,
  nodes: (params?: AdminNodeListParams) =>
    ["admin", "nodes", params ?? {}] as const,
  nodeInstallStatus: (taskId: string) =>
    ["admin", "nodes", "install", taskId] as const,
  tunnels: (params?: AdminTunnelListParams) =>
    ["admin", "tunnels", params ?? {}] as const,
  domains: (params?: AdminDomainListParams) =>
    ["admin", "domains", params ?? {}] as const,
  users: (params?: AdminUserListParams) =>
    ["admin", "users", params ?? {}] as const,
  roles: (params?: AdminRoleListParams) =>
    ["admin", "roles", params ?? {}] as const,
  roleMenuPermissions: (roleId: string) =>
    ["admin", "roles", roleId, "menuPermissions"] as const,
  roleButtonPermissions: (roleId: string) =>
    ["admin", "roles", roleId, "buttonPermissions"] as const,
  menus: (params?: AdminMenuListParams) =>
    ["admin", "menus", params ?? {}] as const,
  settings: () => ["admin", "settings"] as const,
  options: (params?: AdminOptionsParams) =>
    ["admin", "options", params ?? {}] as const,
}

export const adminOverviewOptions = (rangeDays: 7 | 30) =>
  queryOptions({
    queryKey: adminKeys.overview(rangeDays),
    queryFn: ({ signal }) => getAdminOverview(rangeDays, { signal }),
    staleTime: 30_000,
  })

export const adminNodesOptions = (params: AdminNodeListParams) =>
  queryOptions({
    queryKey: adminKeys.nodes(params),
    queryFn: ({ signal }) => listAdminNodes(params, { signal }),
    staleTime: 15_000,
  })

export const adminDownloadsOptions = (releaseTag = "") =>
  queryOptions({
    queryKey: adminKeys.downloads(releaseTag),
    queryFn: ({ signal }) => getAdminDownloads({ releaseTag }, { signal }),
    staleTime: 30_000,
  })

const installStatusPollInterval = 1_500

export type AdminNodeInstallPollResult = {
  data?: AdminNodeInstallStatus
  error?: unknown
  failures: number
}

export const adminNodeInstallStatusOptions = (
  taskId: string,
  enabled = true
) =>
  queryOptions({
    queryKey: adminKeys.nodeInstallStatus(taskId),
    queryFn: async ({
      client,
      queryKey,
      signal,
    }): Promise<AdminNodeInstallPollResult> => {
      const previous = client.getQueryData<AdminNodeInstallPollResult>(queryKey)
      try {
        const data = await getAdminNodeInstallStatus(taskId, { signal })
        return { data, error: undefined, failures: 0 }
      } catch (error) {
        if (error instanceof Error && error.name === "AbortError") throw error
        return {
          data: previous?.data,
          error,
          failures: (previous?.failures ?? 0) + 1,
        }
      }
    },
    enabled: enabled && Boolean(taskId),
    retry: false,
    staleTime: 0,
    refetchInterval: (query) => {
      const state = query.state.data?.data?.state
      return state === "success" || state === "failed"
        ? false
        : installStatusPollInterval
    },
    refetchIntervalInBackground: true,
  })

export const adminTunnelsOptions = (params: AdminTunnelListParams) =>
  queryOptions({
    queryKey: adminKeys.tunnels(params),
    queryFn: ({ signal }) => listAdminTunnels(params, { signal }),
    staleTime: 15_000,
  })

export const adminDomainsOptions = (params: AdminDomainListParams) =>
  queryOptions({
    queryKey: adminKeys.domains(params),
    queryFn: ({ signal }) => listAdminDomains(params, { signal }),
    staleTime: 15_000,
  })

export const adminUsersOptions = (params: AdminUserListParams) =>
  queryOptions({
    queryKey: adminKeys.users(params),
    queryFn: ({ signal }) => listAdminUsers(params, { signal }),
    staleTime: 15_000,
  })

export const adminRolesOptions = (params: AdminRoleListParams) =>
  queryOptions({
    queryKey: adminKeys.roles(params),
    queryFn: ({ signal }) => listAdminRoles(params, { signal }),
    staleTime: 15_000,
  })

export const adminMenusOptions = (params: AdminMenuListParams) =>
  queryOptions({
    queryKey: adminKeys.menus(params),
    queryFn: ({ signal }) => listAdminMenus(params, { signal }),
    staleTime: 15_000,
  })

export const adminSettingsOptions = () =>
  queryOptions({
    queryKey: adminKeys.settings(),
    queryFn: ({ signal }) => getAdminSettings({ signal }),
    staleTime: 15_000,
  })

export const adminOptionsOptions = (params: AdminOptionsParams = {}) =>
  queryOptions({
    queryKey: adminKeys.options(params),
    queryFn: ({ signal }) => getAdminOptions(params, { signal }),
    staleTime: 60_000,
  })

export function useAdminOverview(rangeDays: 7 | 30) {
  return useQuery(adminOverviewOptions(rangeDays))
}

export function useAdminDownloads(releaseTag = "") {
  return useQuery(adminDownloadsOptions(releaseTag))
}

export function useAdminNodes(params: AdminNodeListParams) {
  return useQuery(adminNodesOptions(params))
}

export function useAdminNodeInstallStatus(taskId: string, enabled = true) {
  return useQuery(adminNodeInstallStatusOptions(taskId, enabled))
}

export function useAdminTunnels(params: AdminTunnelListParams) {
  const visible = usePageVisible()
  return useQuery({
    ...adminTunnelsOptions(params),
    refetchInterval: visible ? 15_000 : false,
  })
}

export function useAdminDomains(params: AdminDomainListParams) {
  return useQuery(adminDomainsOptions(params))
}

export function useAdminUsers(params: AdminUserListParams) {
  return useQuery(adminUsersOptions(params))
}

export function useAdminRoles(params: AdminRoleListParams) {
  return useQuery(adminRolesOptions(params))
}

export function useAdminMenus(params: AdminMenuListParams) {
  return useQuery(adminMenusOptions(params))
}

export function useAdminSettings() {
  return useQuery(adminSettingsOptions())
}

export function useAdminOptions(
  params: AdminOptionsParams = {},
  enabled = true
) {
  return useQuery({
    ...adminOptionsOptions(params),
    enabled,
    placeholderData: (previous) => previous,
  })
}

export function useRoleMenuPermissions(roleId: string | undefined) {
  return useQuery({
    queryKey: adminKeys.roleMenuPermissions(roleId ?? ""),
    queryFn: ({ signal }) => getRoleMenuPermissions(roleId!, { signal }),
    enabled: !!roleId,
    staleTime: 10_000,
  })
}

export function useRoleButtonPermissions(roleId: string | undefined) {
  return useQuery({
    queryKey: adminKeys.roleButtonPermissions(roleId ?? ""),
    queryFn: ({ signal }) => getRoleButtonPermissions(roleId!, { signal }),
    enabled: !!roleId,
    staleTime: 10_000,
  })
}

export function useInvalidateAdmin() {
  const client = useQueryClient()
  return () => {
    void client.invalidateQueries({ queryKey: adminKeys.all })
    void client.invalidateQueries({ queryKey: ["session"] })
  }
}

export function useAdminInvalidatingMutation<TInput, TOutput>(
  fn: (input: TInput) => Promise<TOutput>
) {
  const client = useQueryClient()
  return useMutation({
    mutationFn: fn,
    onSettled: () => {
      void client.invalidateQueries({ queryKey: adminKeys.all })
    },
  })
}

// 节点及其默认网关变化会影响后台节点/选项、网关列表以及控制台公共节点缓存。
export function invalidateAdminNodeRelatedCaches(client: QueryClient) {
  void client.invalidateQueries({ queryKey: adminKeys.all })
  void client.invalidateQueries({ queryKey: ["frpServers"] })
  void client.invalidateQueries({ queryKey: ["platform"] })
  void client.invalidateQueries({ queryKey: ["console"] })
  void client.invalidateQueries({ queryKey: ["agents"] })
}

function useAdminNodeInvalidatingMutation<TInput, TOutput>(
  fn: (input: TInput) => Promise<TOutput>
) {
  const client = useQueryClient()
  return useMutation({
    mutationFn: fn,
    onSettled: () => {
      invalidateAdminNodeRelatedCaches(client)
    },
  })
}

export function useAdminNodeMutations() {
  return {
    create: useAdminNodeInvalidatingMutation(createAdminNode),
    update: useAdminNodeInvalidatingMutation(updateAdminNode),
    check: useAdminNodeInvalidatingMutation((id: string) =>
      checkAdminNode(id)
    ),
    remove: useAdminNodeInvalidatingMutation((id: string) =>
      deleteAdminNode(id)
    ),
    ensureGateway: useAdminNodeInvalidatingMutation(ensureAdminNodeGateway),
    install: useAdminNodeInstall(),
  }
}

export function useAdminNodeInstall() {
  return useAdminNodeInvalidatingMutation(installAdminNode)
}

export function useAdminTunnelMutations() {
  return {
    create: useAdminInvalidatingMutation(createAdminTunnel),
    update: useAdminInvalidatingMutation(updateAdminTunnel),
    grant: useAdminInvalidatingMutation(grantAdminTrafficPackage),
    toggle: useAdminInvalidatingMutation(
      ({ id, stopped }: { id: string; stopped: boolean }) =>
        setAdminTunnelStopped(id, stopped)
    ),
    remove: useAdminInvalidatingMutation((id: string) => deleteAdminTunnel(id)),
  }
}

export function useAdminDomainMutations() {
  return {
    create: useAdminInvalidatingMutation(createAdminDomain),
    verify: useAdminInvalidatingMutation((id: string) =>
      verifyAdminDomain(id)
    ),
    checkDns: useAdminInvalidatingMutation((id: string) =>
      checkAdminDomainDns(id)
    ),
    remove: useAdminInvalidatingMutation((id: string) =>
      deleteAdminDomain(id)
    ),
  }
}

export function useAdminUserMutations() {
  return {
    create: useAdminInvalidatingMutation(createAdminUser),
    update: useAdminInvalidatingMutation(updateAdminUser),
    setStatus: useAdminInvalidatingMutation(
      ({ id, status }: { id: string; status: "active" | "disabled" | "pending" }) =>
        setAdminUserStatus(id, status)
    ),
    remove: useAdminInvalidatingMutation((id: string) => deleteAdminUser(id)),
    resetPassword: useAdminInvalidatingMutation(resetAdminUserPassword),
  }
}

export function useAdminRoleMutations() {
  const client = useQueryClient()
  const invalidate = () => {
    void client.invalidateQueries({ queryKey: adminKeys.all })
    void client.invalidateQueries({ queryKey: ["session"] })
  }
  return {
    create: useAdminInvalidatingMutation(createAdminRole),
    update: useAdminInvalidatingMutation(updateAdminRole),
    remove: useAdminInvalidatingMutation((id: string) => deleteAdminRole(id)),
    saveMenuPermissions: useMutation({
      mutationFn: ({
        roleId,
        codes,
      }: {
        roleId: string
        codes: string[]
      }) => saveRoleMenuPermissions(roleId, codes),
      onSettled: invalidate,
    }),
    saveButtonPermissions: useMutation({
      mutationFn: ({
        roleId,
        codes,
      }: {
        roleId: string
        codes: string[]
      }) => saveRoleButtonPermissions(roleId, codes),
      onSettled: invalidate,
    }),
    resetButtonPermissions: useMutation({
      mutationFn: (roleId: string) => resetRoleButtonPermissions(roleId),
      onSettled: invalidate,
    }),
  }
}

export function useAdminMenuMutations() {
  return {
    create: useAdminInvalidatingMutation(createAdminMenu),
    update: useAdminInvalidatingMutation(updateAdminMenu),
    remove: useAdminInvalidatingMutation((id: string) => deleteAdminMenu(id)),
  }
}

export function useAdminSettingsMutations() {
  return {
    update: useAdminInvalidatingMutation(updateAdminSettings),
    testEmail: useMutation({ mutationFn: (to?: string) => sendAdminTestEmail(to) }),
    rotateKey: useMutation({ mutationFn: () => rotateAdminKey() }),
  }
}

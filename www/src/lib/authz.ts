import type { User } from "./pb/common"
import type { SessionSnapshot } from "./api/session"
import { defaultPermissionsForRole } from "./admin/permissions"

export function isAdminUser(user?: User): boolean {
  return user?.role === "admin"
}

export function adminRoleKeyForUser(user?: User): string {
  return isAdminUser(user) ? "super_admin" : "user"
}

export function defaultHomeForUser(user?: User): string {
  return isAdminUser(user) ? "/admin/overview" : "/console/dashboard"
}

export function resolveSessionPermissions(session: SessionSnapshot): {
  roleKey: string
  roleName?: string
  menuCodes: ReadonlySet<string>
  buttonCodes: ReadonlySet<string>
} {
  const user = session.user
  const stored = session.permissions
  const fallbackRoleKey = adminRoleKeyForUser(user)
  const roleKey = stored?.roleKey || fallbackRoleKey
  const hasStoredMenus = Array.isArray(stored?.menuPermissions)
  const hasStoredButtons = Array.isArray(stored?.buttonPermissions)
  const defaults = defaultPermissionsForRole(roleKey, user?.role)
  return {
    roleKey,
    roleName: stored?.roleName,
    menuCodes: new Set(hasStoredMenus ? stored!.menuPermissions : defaults.menus),
    buttonCodes: new Set(
      hasStoredButtons ? stored!.buttonPermissions : defaults.buttons
    ),
  }
}

export function hasMenuPermission(
  session: SessionSnapshot,
  code: string
): boolean {
  return resolveSessionPermissions(session).menuCodes.has(code)
}

export function hasButtonPermission(
  session: SessionSnapshot,
  code: string
): boolean {
  return resolveSessionPermissions(session).buttonCodes.has(code)
}

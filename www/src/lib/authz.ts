import type { User } from "./pb/common"

export function isAdminUser(user?: User): boolean {
  return user?.role === "admin"
}

export function defaultHomeForUser(user?: User): string {
  return isAdminUser(user) ? "/" : "/console/dashboard"
}

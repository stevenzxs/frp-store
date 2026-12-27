import { atom } from "nanostores"
import type { User } from "../pb/common"
import type { GetUserInfoResponse } from "../pb/api_user"

export type SessionPermissions = Pick<
  GetUserInfoResponse,
  "roleKey" | "roleName" | "menuPermissions" | "buttonPermissions"
>

export type SessionSnapshot = {
  token?: string
  user?: User
  permissions?: SessionPermissions
}

export const $session = atom<SessionSnapshot>({})

export function isSessionCurrent(origin: SessionSnapshot): boolean {
  const session = $session.get()
  return (
    session.user === origin.user &&
    (!!origin.user || session.token === origin.token)
  )
}

export function setSessionToken(token: string): void {
  $session.set({ ...$session.get(), token })
}

export function setSessionUser(user: User): void {
  $session.set({ ...$session.get(), user })
}

export function setSessionIdentity(
  user: User,
  permissions: SessionPermissions
): void {
  $session.set({ ...$session.get(), user, permissions })
}

export function clearSession(): void {
  $session.set({})
}

import {
  GetRegisterStatusRequest,
  GetRegisterStatusResponse,
  LoginRequest,
  LoginResponse,
  RegisterRequest,
  RegisterResponse,
  SendEmailCodeRequest,
  SendEmailCodeResponse,
} from "../pb/api_auth"
import { CommonResponse } from "../pb/common"
import { ApiError, request } from "./request"
import type { RequestOptions } from "./request"
import {
  clearSession,
  $session,
  isSessionCurrent,
  setSessionIdentity,
  setSessionToken,
  type SessionPermissions,
} from "./session"
import { getUserInfo } from "./user"
import { adminRoleKeyForUser } from "../authz"
import { defaultPermissionsForRole } from "../admin/permissions"
import type { GetUserInfoResponse } from "../pb/api_user"

// 从生成类型提取权限字段；仅当响应完全没有权限信息时按旧角色字段兜底。
export function permissionsFromUserInfo(
  response: GetUserInfoResponse
): SessionPermissions {
  const user = response.userInfo
  const roleKey = response.roleKey || adminRoleKeyForUser(user)
  const roleName = response.roleName || undefined
  const menuPermissions = response.menuPermissions ?? []
  const buttonPermissions = response.buttonPermissions ?? []
  const hasServerPermissions =
    !!response.roleKey ||
    menuPermissions.length > 0 ||
    buttonPermissions.length > 0 ||
    (response.permissionVersion ?? 0n) > 0n
  const defaults = defaultPermissionsForRole(roleKey, user?.role)
  return {
    roleKey,
    roleName,
    menuPermissions: hasServerPermissions
      ? menuPermissions
      : [...defaults.menus],
    buttonPermissions: hasServerPermissions
      ? buttonPermissions
      : [...defaults.buttons],
  }
}

export async function login(
  req: LoginRequest,
  options?: RequestOptions
): Promise<LoginResponse> {
  const response = await request(
    "/api/v2/auth/login",
    "POST",
    LoginRequest,
    LoginResponse,
    req,
    options
  )
  if (response.twoFactorRequired)
    throw new ApiError("two_factor_required", { kind: "business" })
  if (!response.token)
    throw new ApiError("登录响应缺少 token", {
      kind: "decode",
      localMessage: { key: "common.errors.missingToken" },
    })
  options?.signal?.throwIfAborted()
  setSessionToken(response.token)
  const loginSession = $session.get()
  try {
    const identity = await getUserInfo(options)
    options?.signal?.throwIfAborted()
    if (!identity.userInfo)
      throw new ApiError("响应缺少用户信息", {
        kind: "decode",
        localMessage: { key: "common.errors.missingUser" },
      })
    setSessionIdentity(identity.userInfo, permissionsFromUserInfo(identity))
  } catch (error) {
    if ($session.get() === loginSession) clearSession()
    throw error
  }
  return response
}

export function register(
  req: RegisterRequest,
  options?: RequestOptions
): Promise<RegisterResponse> {
  return request(
    "/api/v2/auth/register",
    "POST",
    RegisterRequest,
    RegisterResponse,
    req,
    options
  )
}

export function getRegisterStatus(
  options?: RequestOptions
): Promise<GetRegisterStatusResponse> {
  return request(
    "/api/v2/auth/register-status",
    "GET",
    GetRegisterStatusRequest,
    GetRegisterStatusResponse,
    undefined,
    options
  )
}

export function sendEmailCode(
  req: SendEmailCodeRequest,
  options?: RequestOptions
): Promise<SendEmailCodeResponse> {
  return request(
    "/api/v2/auth/send-email-code",
    "POST",
    SendEmailCodeRequest,
    SendEmailCodeResponse,
    req,
    options
  )
}

export async function logout(
  options?: RequestOptions
): Promise<CommonResponse> {
  const sessionOrigin = $session.get()
  try {
    return await request(
      "/api/v2/auth/logout",
      "GET",
      undefined,
      CommonResponse,
      undefined,
      options
    )
  } finally {
    if (isSessionCurrent(sessionOrigin)) clearSession()
  }
}

export async function restoreSession(options?: RequestOptions): Promise<void> {
  const response = await getUserInfo(options)
  options?.signal?.throwIfAborted()
  if (!response.userInfo)
    throw new ApiError("响应缺少用户信息", {
      kind: "decode",
      localMessage: { key: "common.errors.missingUser" },
    })
  setSessionIdentity(response.userInfo, permissionsFromUserInfo(response))
}

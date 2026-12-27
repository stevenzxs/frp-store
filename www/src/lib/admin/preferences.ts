import { atom } from "nanostores"

export type AdminDisplayPreferences = {
  showFooter: boolean
  watermark: boolean
}

export const defaultAdminDisplay: AdminDisplayPreferences = {
  showFooter: true,
  watermark: false,
}

const storageKey = "frp-panel.admin.display"

export const $adminDisplay = atom<AdminDisplayPreferences>({
  ...defaultAdminDisplay,
})

export function parseAdminDisplay(value: unknown): AdminDisplayPreferences {
  if (!value || typeof value !== "object") return { ...defaultAdminDisplay }
  const raw = value as Record<string, unknown>
  return {
    showFooter:
      typeof raw.showFooter === "boolean"
        ? raw.showFooter
        : defaultAdminDisplay.showFooter,
    watermark:
      typeof raw.watermark === "boolean"
        ? raw.watermark
        : defaultAdminDisplay.watermark,
  }
}

export function initializeAdminDisplay(): void {
  try {
    $adminDisplay.set(
      parseAdminDisplay(
        JSON.parse(window.localStorage.getItem(storageKey) || "null")
      )
    )
  } catch {
    $adminDisplay.set({ ...defaultAdminDisplay })
  }
}

export function setAdminDisplay(prefs: AdminDisplayPreferences): void {
  const next = parseAdminDisplay(prefs)
  $adminDisplay.set(next)
  try {
    window.localStorage.setItem(storageKey, JSON.stringify(next))
  } catch {
    // 存储不可用时本次会话仍可生效。
  }
}

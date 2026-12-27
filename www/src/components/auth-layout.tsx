import type { ReactNode } from "react"
import { useEffect } from "react"
import { useTranslation } from "react-i18next"
import { LanguageSwitcher } from "@/components/language-switcher"
import {
  Card,
  CardContent,
  CardDescription,
  CardHeader,
  CardTitle,
} from "@/components/ui/card"

export function AuthBrand() {
  const { t } = useTranslation()
  return (
    <div className="flex items-center gap-3">
      <span
        aria-hidden="true"
        className="flex size-10 shrink-0 items-center justify-center rounded-xl bg-primary text-ui font-semibold text-primary-foreground"
      >
        FRP
      </span>
      <div className="flex flex-col">
        <span className="text-section font-medium">{t("admin.shell.brand")}</span>
        <span className="text-ui color-muted">{t("admin.shell.brandSub")}</span>
      </div>
    </div>
  )
}

export function AuthLayout({
  title,
  description,
  badge,
  children,
}: {
  title: string
  description: string
  badge?: ReactNode
  children: ReactNode
}) {
  const { t } = useTranslation()
  useEffect(() => {
    document.title = title + " · FRP 控制台"
  }, [title])
  useEffect(() => {
    const root = document.documentElement
    root.classList.add("admin-theme")
    return () => {
      root.classList.remove("admin-theme")
    }
  }, [])
  return (
    <main className="flex min-h-svh flex-col bg-background text-foreground">
      <div className="relative flex flex-1 flex-col items-center justify-center gap-6 px-4 py-10">
        <div className="absolute top-4 right-4">
          <LanguageSwitcher />
        </div>
        <AuthBrand />
        <Card className="w-full max-w-[420px] gap-0 border-border bg-card py-0 shadow-sm">
          <CardHeader className="gap-1.5 px-7 pt-7 pb-0">
            {badge}
            <CardTitle className="text-title">
              <h1 className="text-title">{title}</h1>
            </CardTitle>
            <CardDescription className="text-ui">{description}</CardDescription>
          </CardHeader>
          <CardContent className="px-7 pt-5 pb-7 text-body">
            {children}
          </CardContent>
        </Card>
      </div>
      <footer className="flex h-14 shrink-0 flex-wrap items-center justify-center gap-x-6 gap-y-1 border-t border-border px-4 text-ui color-muted">
        <span>{t("admin.shell.footerCopyright")}</span>
        <span>{t("admin.shell.footerIcp")}</span>
        <span>{t("admin.shell.footerPolice")}</span>
      </footer>
    </main>
  )
}

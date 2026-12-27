import { Link } from "react-router"
import { useTranslation } from "react-i18next"
import { AuthLayout } from "@/components/auth-layout"
import { Button } from "@/components/ui/button"

export function ForgotPasswordPage() {
  const { t } = useTranslation()
  return (
    <AuthLayout
      title={t("admin.auth.forgotTitle")}
      description={t("admin.auth.forgotDescription")}
    >
      <div className="flex flex-col gap-4">
        <p className="text-ui color-muted">{t("admin.auth.forgotHint")}</p>
        <Button
          nativeButton={false}
          render={<Link to="/login" />}
          className="h-10 w-full text-body"
        >
          {t("auth.login.back")}
        </Button>
      </div>
    </AuthLayout>
  )
}

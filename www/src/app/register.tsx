import { useQuery } from "@tanstack/react-query"
import { Link, useSearchParams } from "react-router"
import { useTranslation } from "react-i18next"
import { Badge } from "@/components/ui/badge"
import { Button } from "@/components/ui/button"
import { Spinner } from "@/components/ui/spinner"
import { AuthLayout } from "@/components/auth-layout"
import { RegisterComponent } from "@/components/register"
import { RequestError } from "@/components/base/request-error"
import { getRegisterStatus } from "@/lib/api/auth"

export function RegisterPage() {
  const { t } = useTranslation()
  const [params] = useSearchParams()
  const registerStatus = useQuery({
    queryKey: ["session", "registerStatus"],
    queryFn: ({ signal }) => getRegisterStatus({ signal }),
    staleTime: 30_000,
  })
  const status = registerStatus.data
  const explicitInit = params.get("mode") === "init"
  const mode: "init" | "register" | "disabled" =
    explicitInit ||
    status?.mode === "init_admin" ||
    status?.firstRun === true ||
    status?.initialized === false
      ? "init"
      : status?.mode === "disabled" || status?.registerEnabled === false
        ? "disabled"
        : "register"
  const codeRequired = status?.codeRequired ?? true
  const initCodeRequired = status?.firstAdminCodeRequired === true
  return (
    <AuthLayout
      title={
        mode === "init"
          ? t("auth.register.initTitle")
          : mode === "disabled"
            ? t("auth.register.disabledTitle")
            : t("admin.auth.registerTitle")
      }
      description={
        mode === "init"
          ? t("auth.register.initDescription")
          : mode === "disabled"
            ? t("auth.register.disabledDescription")
            : t("admin.auth.registerDescription")
      }
      badge={
        mode === "init" ? (
          <Badge
            variant="secondary"
            className="mb-2 w-fit border border-border text-ui"
          >
            {t(
              initCodeRequired
                ? "auth.register.initBadgeCodeRequired"
                : "auth.register.initBadge"
            )}
          </Badge>
        ) : undefined
      }
    >
      {registerStatus.isPending ? (
        <p role="status" className="flex items-center gap-2 text-ui color-muted">
          <Spinner aria-label={t("common.loading")} />
          {t("common.loading")}
        </p>
      ) : registerStatus.isError ? (
        <div className="flex flex-col gap-3">
          <RequestError
            error={registerStatus.error}
            onRetry={() => void registerStatus.refetch()}
          />
          <Button
            variant="outline"
            onClick={() => void registerStatus.refetch()}
          >
            {t("common.actions.retry")}
          </Button>
        </div>
      ) : mode === "disabled" ? (
        <div className="flex flex-col gap-4">
          <p className="rounded-lg border border-border bg-secondary px-3 py-2.5 text-ui color-muted">
            {t("auth.register.disabledHint")}
          </p>
          <Button
            nativeButton={false}
            render={<Link to="/login" />}
            className="h-10 w-full text-body"
          >
            {t("auth.register.backToLogin")}
          </Button>
        </div>
      ) : (
        <RegisterComponent
          mode={mode}
          codeRequired={mode === "init" ? initCodeRequired : codeRequired}
        />
      )}
    </AuthLayout>
  )
}

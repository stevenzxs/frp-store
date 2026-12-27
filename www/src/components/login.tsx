import { useEffect, useRef, useState } from "react"
import type { FormEvent } from "react"
import { Link, useLocation, useNavigate, useSearchParams } from "react-router"
import { useTranslation } from "react-i18next"
import {
  EyeIcon,
  EyeOffIcon,
  KeyRoundIcon,
  LockIcon,
  MailIcon,
  ShieldCheckIcon,
  UserIcon,
} from "lucide-react"
import { Spinner } from "@/components/ui/spinner"
import { Button } from "@/components/ui/button"
import { Checkbox } from "@/components/ui/checkbox"
import {
  Field,
  FieldGroup,
  FieldLabel,
} from "@/components/ui/field"
import { Input } from "@/components/ui/input"
import { useMutation } from "@tanstack/react-query"
import { loginOptions, sendEmailCodeOptions } from "@/lib/query/auth"
import { ApiError } from "@/lib/api/request"
import { RequestError } from "@/components/base/request-error"
import { getReturnPath } from "@/lib/return-path"
import { $session } from "@/lib/api/session"
import { defaultHomeForUser } from "@/lib/authz"
import { notifySuccess } from "@/lib/notify"

const emailPattern = /^[^\s@]+@[^\s@]+\.[^\s@]+$/

function looksLikeTwoFactorRequired(error: unknown): boolean {
  if (!(error instanceof ApiError)) return false
  return /email_code|two.?factor|2fa|verification code|验证码|动态/i.test(
    error.message
  )
}

export function LoginComponent() {
  const { t } = useTranslation()
  const [params] = useSearchParams()
  const navigate = useNavigate()
  const location = useLocation()
  const rawReturnTo = params.get("returnTo")
  const returnTo = rawReturnTo ? getReturnPath(rawReturnTo) : undefined
  const mutation = useMutation(loginOptions)
  const sendCode = useMutation(sendEmailCodeOptions)
  const pending = mutation.isPending
  const [remember, setRemember] = useState(false)
  const [showPassword, setShowPassword] = useState(false)
  const [needsCode, setNeedsCode] = useState(false)
  const [email, setEmail] = useState("")
  const [countdown, setCountdown] = useState(0)
  const [logoutError, setLogoutError] = useState<unknown>(() => {
    const failure = location.state?.logoutError
    if (!failure) return undefined
    return failure.kind
      ? new ApiError(failure.message, failure, failure.cause)
      : new Error(failure.message, { cause: failure.cause })
  })
  const request = useRef<AbortController | null>(null)
  useEffect(() => () => request.current?.abort(), [])
  useEffect(() => {
    if (countdown <= 0) return
    const timer = setTimeout(() => setCountdown((value) => value - 1), 1000)
    return () => clearTimeout(timer)
  }, [countdown])

  async function handleSendCode() {
    const target = email.trim()
    if (!emailPattern.test(target) || countdown > 0 || sendCode.isPending)
      return
    sendCode.reset()
    try {
      await sendCode.mutateAsync({
        email: {
          email: target,
          purpose: "login",
        },
      })
      setCountdown(60)
      notifySuccess(t("auth.login.codeSent"))
    } catch {
      // 错误由 RequestError 展示。
    }
  }

  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    if (request.current) return
    const form = new FormData(event.currentTarget)
    const username = String(form.get("username") ?? "").trim()
    const emailCode = String(form.get("emailCode") ?? "").trim()
    const controller = new AbortController()
    request.current = controller
    setLogoutError(undefined)
    try {
      await mutation.mutateAsync({
        credentials: {
          username,
          password: String(form.get("password") ?? ""),
          remember,
          ...(needsCode ? { emailCode } : {}),
        },
        signal: controller.signal,
      })
      if (!controller.signal.aborted) {
        const destination =
          returnTo ?? defaultHomeForUser($session.get().user)
        navigate(destination, { replace: true })
      }
    } catch (error) {
      if (
        !controller.signal.aborted &&
        !needsCode &&
        looksLikeTwoFactorRequired(error)
      ) {
        setNeedsCode(true)
        if (!email && emailPattern.test(username)) setEmail(username)
      }
      // Mutation 保存请求诊断；取消后不发布身份。
    } finally {
      if (!controller.signal.aborted) {
        request.current = null
      }
    }
  }
  const error = mutation.error ?? sendCode.error ?? logoutError
  const visibleError =
    needsCode &&
    error instanceof ApiError &&
    error.message === "two_factor_required"
      ? undefined
      : error
  const registerTo = `/register${rawReturnTo ? `?returnTo=${encodeURIComponent(returnTo ?? "/")}` : ""}`
  const initTo = `/register?mode=init${rawReturnTo ? `&returnTo=${encodeURIComponent(returnTo ?? "/")}` : ""}`
  return (
    <form onSubmit={submit} aria-busy={pending} className="flex flex-col gap-4">
      <FieldGroup className="gap-4">
        <Field data-disabled={pending}>
          <FieldLabel className="text-ui" htmlFor="username">
            {t("auth.login.account")}
          </FieldLabel>
          <div className="relative">
            <UserIcon
              aria-hidden="true"
              className="pointer-events-none absolute top-1/2 left-2.5 size-4 -translate-y-1/2 color-muted"
            />
            <Input
              id="username"
              name="username"
              autoComplete="username"
              placeholder="admin@frp.example.com"
              required
              disabled={pending}
              autoFocus
              className="h-10 pl-8 text-body"
            />
          </div>
        </Field>
        <Field data-disabled={pending}>
          <FieldLabel className="text-ui" htmlFor="password">
            {t("auth.login.password")}
          </FieldLabel>
          <div className="relative">
            <LockIcon
              aria-hidden="true"
              className="pointer-events-none absolute top-1/2 left-2.5 size-4 -translate-y-1/2 color-muted"
            />
            <Input
              id="password"
              name="password"
              type={showPassword ? "text" : "password"}
              autoComplete="current-password"
              required
              disabled={pending}
              className="h-10 pr-9 pl-8 text-body"
            />
            <Button
              type="button"
              variant="ghost"
              size="icon-sm"
              aria-label={
                showPassword
                  ? t("admin.auth.hidePassword")
                  : t("admin.auth.showPassword")
              }
              aria-pressed={showPassword}
              disabled={pending}
              onClick={() => setShowPassword((value) => !value)}
              className="absolute top-1/2 right-1 -translate-y-1/2 text-muted-foreground"
            >
              {showPassword ? (
                <EyeOffIcon className="size-4" />
              ) : (
                <EyeIcon className="size-4" />
              )}
            </Button>
          </div>
        </Field>
        {needsCode && (
          <>
            <p className="rounded-lg border border-border bg-secondary px-3 py-2 text-ui color-muted">
              {t("auth.login.twoFactorHint")}
            </p>
            <Field data-disabled={pending}>
              <FieldLabel className="text-ui" htmlFor="login-email">
                {t("auth.login.email")}
              </FieldLabel>
              <div className="relative">
                <MailIcon
                  aria-hidden="true"
                  className="pointer-events-none absolute top-1/2 left-2.5 size-4 -translate-y-1/2 color-muted"
                />
                <Input
                  id="login-email"
                  name="email"
                  type="email"
                  autoComplete="email"
                  value={email}
                  onChange={(event) => setEmail(event.target.value)}
                  placeholder="admin@frp.example.com"
                  required
                  disabled={pending}
                  className="h-10 pl-8 text-body"
                />
              </div>
            </Field>
            <Field data-disabled={pending}>
              <FieldLabel className="text-ui" htmlFor="login-email-code">
                {t("auth.login.emailCode")}
              </FieldLabel>
              <div className="flex items-center gap-2">
                <div className="relative min-w-0 flex-1">
                  <ShieldCheckIcon
                    aria-hidden="true"
                    className="pointer-events-none absolute top-1/2 left-2.5 size-4 -translate-y-1/2 color-muted"
                  />
                  <Input
                    id="login-email-code"
                    name="emailCode"
                    inputMode="numeric"
                    autoComplete="one-time-code"
                    maxLength={6}
                    placeholder={t("auth.login.emailCodePlaceholder")}
                    required
                    disabled={pending}
                    className="h-10 pl-8 text-body"
                  />
                </div>
                <Button
                  type="button"
                  variant="outline"
                  className="h-10 shrink-0 text-ui"
                  disabled={
                    pending ||
                    sendCode.isPending ||
                    countdown > 0 ||
                    !emailPattern.test(email.trim())
                  }
                  onClick={() => void handleSendCode()}
                >
                  {sendCode.isPending && <Spinner data-icon="inline-start" />}
                  {countdown > 0
                    ? t("auth.login.resendIn", { seconds: countdown })
                    : t("auth.login.sendCode")}
                </Button>
              </div>
            </Field>
          </>
        )}
      </FieldGroup>
      <div className="flex items-center justify-between gap-2">
        <label className="flex cursor-pointer items-center gap-2 text-ui color-muted">
          <Checkbox
            checked={remember}
            onCheckedChange={(checked) => setRemember(Boolean(checked))}
            disabled={pending}
            aria-label={t("auth.login.remember")}
          />
          {t("auth.login.remember")}
        </label>
        <Link
          to="/forgot-password"
          className="text-ui text-primary hover:underline"
        >
          {t("auth.login.forgot")}
        </Link>
      </div>
      {visibleError != null && <RequestError error={visibleError} />}
      <Button
        type="submit"
        disabled={pending}
        className="h-10 w-full text-body"
      >
        {pending && (
          <Spinner
            data-icon="inline-start"
            aria-label={t("auth.login.pending")}
          />
        )}
        {t(pending ? "auth.login.pending" : "auth.login.action")}
      </Button>
      <div className="flex items-center gap-3 text-ui color-muted">
        <span className="h-px flex-1 bg-border" />
        <span>{t("admin.auth.or")}</span>
        <span className="h-px flex-1 bg-border" />
      </div>
      <Button
        variant="outline"
        nativeButton={false}
        render={<Link to={initTo} />}
        className="h-10 w-full text-body"
      >
        <KeyRoundIcon data-icon="inline-start" />
        {t("auth.login.initAdmin")}
      </Button>
      <p className="text-center text-ui color-muted">
        {t("auth.login.noAccount")}{" "}
        <Link to={registerTo} className="text-primary hover:underline">
          {t("auth.login.registerUser")}
        </Link>
      </p>
    </form>
  )
}

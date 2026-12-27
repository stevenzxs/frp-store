import { useEffect, useRef, useState } from "react"
import type { FormEvent } from "react"
import { Link, useNavigate, useSearchParams } from "react-router"
import { useTranslation } from "react-i18next"
import {
  LockIcon,
  MailIcon,
  ShieldCheckIcon,
  UserIcon,
} from "lucide-react"
import { Spinner } from "@/components/ui/spinner"
import { Button } from "@/components/ui/button"
import {
  Field,
  FieldError,
  FieldGroup,
  FieldLabel,
} from "@/components/ui/field"
import { Input } from "@/components/ui/input"
import { useMutation } from "@tanstack/react-query"
import {
  loginOptions,
  registerOptions,
  sendEmailCodeOptions,
} from "@/lib/query/auth"
import { RequestError } from "@/components/base/request-error"
import { getReturnPath } from "@/lib/return-path"
import { notifySuccess } from "@/lib/notify"
import { $session } from "@/lib/api/session"
import { defaultHomeForUser } from "@/lib/authz"

const emailPattern = /^[^\s@]+@[^\s@]+\.[^\s@]+$/

export type RegisterMode = "init" | "register"

function passwordProblem(value: string): "short" | "weak" | null {
  if (value.length < 8) return "short"
  if (!/[A-Za-z]/.test(value) || !/\d/.test(value)) return "weak"
  return null
}

export function RegisterComponent({
  mode,
  codeRequired,
}: {
  mode: RegisterMode
  codeRequired: boolean
}) {
  const { t } = useTranslation()
  const [params] = useSearchParams()
  const rawReturnTo = params.get("returnTo")
  const returnTo = rawReturnTo ? getReturnPath(rawReturnTo) : undefined
  const navigate = useNavigate()
  const registration = useMutation(registerOptions)
  const signIn = useMutation(loginOptions)
  const sendCode = useMutation(sendEmailCodeOptions)
  const pending =
    registration.isPending || signIn.isPending
  const [mismatch, setMismatch] = useState(false)
  const [passwordError, setPasswordError] = useState<"short" | "weak" | null>(
    null
  )
  const [emailDraft, setEmailDraft] = useState("")
  const [sentTo, setSentTo] = useState("")
  const [countdown, setCountdown] = useState(0)
  const error = registration.error ?? signIn.error ?? sendCode.error
  const request = useRef<AbortController | null>(null)
  useEffect(() => () => request.current?.abort(), [])
  useEffect(() => {
    if (countdown <= 0) return
    const timer = setTimeout(() => setCountdown((value) => value - 1), 1000)
    return () => clearTimeout(timer)
  }, [countdown])

  const loginLink = `/login${rawReturnTo ? `?returnTo=${encodeURIComponent(returnTo ?? "/")}` : ""}`

  async function handleSendCode() {
    const email = emailDraft.trim()
    if (!emailPattern.test(email) || countdown > 0 || sendCode.isPending) return
    sendCode.reset()
    try {
      await sendCode.mutateAsync({ email: { email } })
      setCountdown(60)
      setSentTo(email)
      notifySuccess(t("auth.register.codeSent"))
    } catch {
      // 错误由 RequestError 展示。
    }
  }

  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    if (request.current) return
    const form = new FormData(event.currentTarget)
    const username = String(form.get("username") ?? "").trim()
    const email = String(form.get("email") ?? "").trim()
    const password = String(form.get("password") ?? "")
    const problem = passwordProblem(password)
    if (problem) {
      setPasswordError(problem)
      return
    }
    if (password !== form.get("confirmPassword")) {
      setMismatch(true)
      return
    }
    setPasswordError(null)
    setMismatch(false)
    const controller = new AbortController()
    request.current = controller
    try {
      await registration.mutateAsync({
        credentials: {
          username,
          email,
          password,
          confirmPassword: password,
          emailCode: codeRequired
            ? String(form.get("emailCode") ?? "").trim()
            : "",
        },
        signal: controller.signal,
      })
      if (controller.signal.aborted) return
      if (mode === "init") {
        await signIn.mutateAsync({
          credentials: { username, password },
          signal: controller.signal,
        })
        if (!controller.signal.aborted) {
          notifySuccess(t("admin.auth.initSuccess"))
          navigate(
            returnTo ?? defaultHomeForUser($session.get().user),
            { replace: true }
          )
        }
      } else {
        notifySuccess(t("admin.auth.registerSuccess"))
        navigate(loginLink, { replace: true })
      }
    } catch {
      // 注册与自动登录的错误分别由 RequestError 表达。
    } finally {
      if (!controller.signal.aborted) request.current = null
    }
  }

  return (
    <form onSubmit={submit} aria-busy={pending} className="flex flex-col gap-4">
      <FieldGroup className="gap-4">
        <Field data-disabled={pending}>
          <FieldLabel className="text-ui" htmlFor="username">
            {mode === "init" ? t("auth.register.adminUsername") : t("auth.username")}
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
              placeholder={
                mode === "init"
                  ? t("auth.register.adminUsernamePlaceholder")
                  : "lin.xiao"
              }
              required
              disabled={pending}
              autoFocus
              className="h-10 pl-8 text-body"
            />
          </div>
        </Field>
        <Field data-disabled={pending}>
          <FieldLabel className="text-ui" htmlFor="email">
            {t("auth.email")}
          </FieldLabel>
          <div className="relative">
            <MailIcon
              aria-hidden="true"
              className="pointer-events-none absolute top-1/2 left-2.5 size-4 -translate-y-1/2 color-muted"
            />
            <Input
              id="email"
              name="email"
              type="email"
              autoComplete="email"
              placeholder={
                mode === "init" ? "admin@example.com" : "lin.xiao@example.com"
              }
              required
              disabled={pending}
              value={emailDraft}
              onChange={(event) => setEmailDraft(event.target.value)}
              className="h-10 pl-8 text-body"
            />
          </div>
        </Field>

        {codeRequired && (
          <Field data-disabled={pending}>
            <FieldLabel className="text-ui" htmlFor="email-code">
              {t("auth.register.emailCode")}
            </FieldLabel>
            <div className="flex items-center gap-2">
              <div className="relative min-w-0 flex-1">
                <ShieldCheckIcon
                  aria-hidden="true"
                  className="pointer-events-none absolute top-1/2 left-2.5 size-4 -translate-y-1/2 color-muted"
                />
                <Input
                  id="email-code"
                  name="emailCode"
                  inputMode="numeric"
                  autoComplete="one-time-code"
                  maxLength={6}
                  placeholder={t("auth.register.emailCodePlaceholder")}
                  required={codeRequired}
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
                  !emailPattern.test(emailDraft.trim())
                }
                onClick={() => void handleSendCode()}
              >
                {sendCode.isPending && <Spinner data-icon="inline-start" />}
                {countdown > 0
                  ? t("auth.register.resendIn", { seconds: countdown })
                  : t("auth.register.sendCode")}
              </Button>
            </div>
            {sentTo && (
              <p className="text-ui color-muted">
                {t("auth.register.codeSentTo", { email: sentTo })}
              </p>
            )}
          </Field>
        )}
        {!codeRequired && mode === "register" && (
          <p className="text-ui color-muted">
            {t("auth.register.codeNotRequired")}
          </p>
        )}

        <Field
          data-disabled={pending}
          data-invalid={passwordError !== null}
        >
          <FieldLabel className="text-ui" htmlFor="password">
            {mode === "init" ? t("auth.register.setPassword") : t("auth.register.setPassword")}
          </FieldLabel>
          <div className="relative">
            <LockIcon
              aria-hidden="true"
              className="pointer-events-none absolute top-1/2 left-2.5 size-4 -translate-y-1/2 color-muted"
            />
            <Input
              id="password"
              name="password"
              type="password"
              autoComplete="new-password"
              placeholder={t("auth.register.passwordPlaceholder")}
              required
              disabled={pending}
              aria-invalid={passwordError !== null}
              onChange={() => {
                setPasswordError(null)
                setMismatch(false)
              }}
              className="h-10 pl-8 text-body"
            />
          </div>
          {passwordError && (
            <FieldError className="text-ui">
              {passwordError === "short"
                ? t("auth.register.passwordTooShort")
                : t("auth.register.passwordTooWeak")}
            </FieldError>
          )}
        </Field>
        <Field data-invalid={mismatch} data-disabled={pending}>
          <FieldLabel className="text-ui" htmlFor="confirm-password">
            {t("auth.confirmPassword")}
          </FieldLabel>
          <div className="relative">
            <LockIcon
              aria-hidden="true"
              className="pointer-events-none absolute top-1/2 left-2.5 size-4 -translate-y-1/2 color-muted"
            />
            <Input
              id="confirm-password"
              name="confirmPassword"
              type="password"
              autoComplete="new-password"
              placeholder={t("auth.register.confirmPlaceholder")}
              required
              disabled={pending}
              aria-invalid={mismatch}
              aria-describedby={mismatch ? "password-error" : undefined}
              onChange={() => setMismatch(false)}
              className="h-10 pl-8 text-body"
            />
          </div>
          {mismatch && (
            <FieldError className="text-ui" id="password-error">
              {t("auth.passwordMismatch")}
            </FieldError>
          )}
        </Field>
      </FieldGroup>

      {mode === "init" ? (
        <p className="rounded-lg border border-border bg-secondary px-3 py-2.5 text-ui color-muted">
          {t("auth.register.initHint")}
        </p>
      ) : (
        <p className="text-ui color-muted">
          {t("auth.register.passwordRule")}
        </p>
      )}

      {error != null && <RequestError error={error} />}
      <Button
        type="submit"
        disabled={pending}
        className="h-10 w-full text-body"
      >
        {pending && (
          <Spinner
            data-icon="inline-start"
            aria-label={t("auth.register.pending")}
          />
        )}
        {pending
          ? t("auth.register.pending")
          : mode === "init"
            ? t("auth.register.initAction")
            : t("auth.register.registerAction")}
      </Button>
      <p className="text-center text-ui color-muted">
        {t("auth.register.hasAccount")}{" "}
        <Link to={loginLink} className="text-primary hover:underline">
          {t("auth.register.backToLogin")}
        </Link>
      </p>
    </form>
  )
}

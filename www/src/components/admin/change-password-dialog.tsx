import { useEffect, useRef, useState } from "react"
import type { FormEvent } from "react"
import { useMutation } from "@tanstack/react-query"
import { useTranslation } from "react-i18next"
import { Spinner } from "@/components/ui/spinner"
import { Button } from "@/components/ui/button"
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog"
import {
  Field,
  FieldError,
  FieldGroup,
  FieldLabel,
} from "@/components/ui/field"
import { Input } from "@/components/ui/input"
import { RequestError } from "@/components/base/request-error"
import { changeOwnPassword } from "@/lib/api/admin"
import { notifySuccess } from "@/lib/notify"

export function ChangePasswordDialog({
  open,
  onOpenChange,
}: {
  open: boolean
  onOpenChange: (open: boolean) => void
}) {
  const { t } = useTranslation()
  const [mismatch, setMismatch] = useState(false)
  const [short, setShort] = useState(false)
  const request = useRef<AbortController | null>(null)
  const mutation = useMutation({
    mutationFn: changeOwnPassword,
  })
  useEffect(
    () => () => {
      request.current?.abort()
    },
    []
  )
  const pending = mutation.isPending
  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    if (pending) return
    const form = new FormData(event.currentTarget)
    const currentPassword = String(form.get("currentPassword") ?? "")
    const newPassword = String(form.get("newPassword") ?? "")
    const confirmPassword = String(form.get("confirmPassword") ?? "")
    if (newPassword.length < 8) {
      setShort(true)
      return
    }
    if (newPassword !== confirmPassword) {
      setMismatch(true)
      return
    }
    setShort(false)
    setMismatch(false)
    const controller = new AbortController()
    request.current = controller
    try {
      await mutation.mutateAsync({
        currentPassword,
        newPassword,
      })
      notifySuccess(t("admin.changePassword.success"))
      onOpenChange(false)
    } catch {
      // 错误由 RequestError 展示。
    } finally {
      request.current = null
    }
  }
  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent className="sm:max-w-md">
        <DialogHeader>
          <DialogTitle className="text-section">
            {t("admin.changePassword.title")}
          </DialogTitle>
          <DialogDescription className="text-ui">
            {t("admin.changePassword.description")}
          </DialogDescription>
        </DialogHeader>
        <form onSubmit={submit} className="flex flex-col gap-4" aria-busy={pending}>
          <FieldGroup className="gap-4">
            <Field data-disabled={pending}>
              <FieldLabel className="text-ui" htmlFor="self-current-password">
                {t("admin.changePassword.current")}
              </FieldLabel>
              <Input
                id="self-current-password"
                name="currentPassword"
                type="password"
                autoComplete="current-password"
                required
                disabled={pending}
              />
            </Field>
            <Field data-disabled={pending} data-invalid={short}>
              <FieldLabel className="text-ui" htmlFor="self-new-password">
                {t("admin.changePassword.new")}
              </FieldLabel>
              <Input
                id="self-new-password"
                name="newPassword"
                type="password"
                autoComplete="new-password"
                required
                disabled={pending}
                aria-invalid={short}
                onChange={() => {
                  setShort(false)
                  setMismatch(false)
                }}
              />
              {short && (
                <FieldError className="text-ui">
                  {t("admin.changePassword.tooShort")}
                </FieldError>
              )}
            </Field>
            <Field data-disabled={pending} data-invalid={mismatch}>
              <FieldLabel className="text-ui" htmlFor="self-confirm-password">
                {t("admin.changePassword.confirm")}
              </FieldLabel>
              <Input
                id="self-confirm-password"
                name="confirmPassword"
                type="password"
                autoComplete="new-password"
                required
                disabled={pending}
                aria-invalid={mismatch}
                onChange={() => setMismatch(false)}
              />
              {mismatch && (
                <FieldError className="text-ui">
                  {t("auth.passwordMismatch")}
                </FieldError>
              )}
            </Field>
          </FieldGroup>
          {mutation.error != null && <RequestError error={mutation.error} />}
          <DialogFooter>
            <Button
              type="button"
              variant="outline"
              disabled={pending}
              onClick={() => onOpenChange(false)}
            >
              {t("common.actions.cancel")}
            </Button>
            <Button type="submit" disabled={pending}>
              {pending && <Spinner data-icon="inline-start" />}
              {pending
                ? t("admin.changePassword.pending")
                : t("admin.changePassword.action")}
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  )
}

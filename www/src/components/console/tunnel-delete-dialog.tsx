import { useTranslation } from "react-i18next"
import { DeleteImpactDialog } from "@/components/base/delete-impact-dialog"
import type { ConsoleTunnel } from "@/lib/console/types"

export function TunnelDeleteDialog({
  tunnel,
  open,
  pending,
  onDelete,
  onOpenChange,
}: {
  tunnel?: ConsoleTunnel
  open: boolean
  pending: boolean
  onDelete: () => Promise<void>
  onOpenChange: (open: boolean) => void
}) {
  const { t } = useTranslation()
  return (
    <DeleteImpactDialog
      open={open}
      title={t("console.tunnels.deleteTitle", { name: tunnel?.name ?? "" })}
      description={t("console.tunnels.deleteDesc")}
      impact={{ impact: { mode: "free", dependents: [], total: 0 }, isPending: false, error: undefined, refetch: () => {} }}
      pending={pending}
      onDelete={onDelete}
      onOpenChange={onOpenChange}
    />
  )
}

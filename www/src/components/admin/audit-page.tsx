import { useTranslation } from "react-i18next"
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card"
import { AdminPage } from "./admin-ui"

export function AdminAuditPage() {
  const { t } = useTranslation()
  return (
    <AdminPage title={t("admin.nav.audit")}>
      <Card className="min-w-0 gap-0 border-border py-0">
        <CardHeader className="px-5 pt-5 pb-2">
          <CardTitle className="text-section">{t("admin.audit.title")}</CardTitle>
        </CardHeader>
        <CardContent className="px-5 pb-5">
          <p className="text-ui color-muted">{t("admin.audit.description")}</p>
        </CardContent>
      </Card>
    </AdminPage>
  )
}

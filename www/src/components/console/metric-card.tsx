import type { LucideIcon } from "lucide-react"
import { Card, CardContent } from "@/components/ui/card"
import { cn } from "@/lib/utils"

export function MetricCard({
  label,
  value,
  hint,
  icon: Icon,
  tone = "default",
}: {
  label: string
  value: string
  hint: string
  icon: LucideIcon
  tone?: "default" | "success" | "warning"
}) {
  return (
    <Card size="sm" className="min-w-0 justify-between gap-3">
      <CardContent className="flex flex-col gap-2">
        <div className="flex items-center justify-between gap-2">
          <span className="text-ui color-muted">{label}</span>
          <span className="flex size-7 items-center justify-center rounded-md bg-muted">
            <Icon
              aria-hidden
              className={cn(
                "size-4",
                tone === "success" && "color-success",
                tone === "warning" && "color-warning",
                tone === "default" && "color-primary"
              )}
            />
          </span>
        </div>
        <span className="text-metric tabular-nums">{value}</span>
        <span
          className={cn(
            "truncate text-ui color-muted",
            tone === "success" && "color-success",
            tone === "warning" && "color-warning"
          )}
        >
          {hint}
        </span>
      </CardContent>
    </Card>
  )
}

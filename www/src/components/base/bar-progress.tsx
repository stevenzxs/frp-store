import { cn } from "@/lib/utils"

export function BarProgress({
  percent,
  label,
}: {
  percent: number | null
  label: string
}) {
  if (percent === null) return null
  const value = Math.min(100, Math.max(0, percent))
  return (
    <div
      role="progressbar"
      aria-label={label}
      aria-valuemin={0}
      aria-valuemax={100}
      aria-valuenow={Math.round(value)}
      className="h-1.5 w-full overflow-hidden rounded-full bg-muted"
    >
      <div
        className={cn(
          "h-full rounded-full transition-[width]",
          value >= 100
            ? "bg-destructive"
            : value >= 80
              ? "bg-warning"
              : "bg-primary"
        )}
        style={{ width: `${value}%` }}
      />
    </div>
  )
}

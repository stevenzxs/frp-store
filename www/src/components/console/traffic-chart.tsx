import { useMemo, useRef, useState } from "react"
import { useTranslation } from "react-i18next"
import { ToggleGroup, ToggleGroupItem } from "@/components/ui/toggle-group"
import type { ConsoleTrafficPoint, TrafficRange } from "@/lib/console/types"
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card"

const W = 720
const H = 210
const PAD = { left: 42, right: 16, top: 16, bottom: 28 }
const MAX_GB = 20

function segments(
  points: ReadonlyArray<{ x: number; y: number | null }>
): string[] {
  const paths: string[] = []
  let current: string[] = []
  for (const p of points) {
    if (p.y === null) {
      if (current.length > 1) paths.push(current.join(" "))
      current = []
    } else {
      current.push(`${current.length === 0 ? "M" : "L"} ${p.x} ${p.y}`)
    }
  }
  if (current.length > 1) paths.push(current.join(" "))
  return paths
}

export function TrafficChart({
  points,
  range,
  onRangeChange,
}: {
  points: readonly ConsoleTrafficPoint[]
  range: TrafficRange
  onRangeChange: (range: TrafficRange) => void
}) {
  const { t } = useTranslation()
  const svgRef = useRef<SVGSVGElement>(null)
  const [hover, setHover] = useState<number | null>(null)
  const innerW = W - PAD.left - PAD.right
  const innerH = H - PAD.top - PAD.bottom
  const step = points.length > 1 ? innerW / (points.length - 1) : innerW

  const received = useMemo(
    () =>
      points.map((p, i) => ({
        x: PAD.left + i * step,
        y: p.receivedGb === null ? null : PAD.top + innerH * (1 - p.receivedGb / MAX_GB),
      })),
    [points, step, innerH]
  )
  const sent = useMemo(
    () =>
      points.map((p, i) => ({
        x: PAD.left + i * step,
        y: p.sentGb === null ? null : PAD.top + innerH * (1 - p.sentGb / MAX_GB),
      })),
    [points, step, innerH]
  )
  const areaPath = useMemo(() => {
    const valid = received.filter((p): p is { x: number; y: number } => p.y !== null)
    if (valid.length < 2) return ""
    return `M ${valid[0].x} ${PAD.top + innerH} ${valid.map((p) => `L ${p.x} ${p.y}`).join(" ")} L ${valid[valid.length - 1].x} ${PAD.top + innerH} Z`
  }, [received, innerH])

  const active = hover !== null ? points[hover] : undefined
  const activeX = hover !== null ? PAD.left + hover * step : 0
  const activeY =
    hover !== null && points[hover]?.receivedGb !== null && points[hover]?.receivedGb !== undefined
      ? PAD.top + innerH * (1 - points[hover].receivedGb / MAX_GB)
      : 0

  return (
    <Card className="min-w-0">
      <CardHeader className="flex-row flex-wrap items-start justify-between gap-2 border-b pb-3">
        <div className="flex flex-col gap-1">
          <CardTitle className="text-section">{t("console.dashboard.trafficTrend")}</CardTitle>
          <span className="text-ui color-muted tabular-nums">
            {t("console.dashboard.last7Range", {
              start: points[0]?.day ?? "",
              end: points[points.length - 1]?.day ?? "",
            })}
          </span>
        </div>
        <ToggleGroup
          variant="outline"
          spacing={0}
          value={[range]}
          onValueChange={([value]) => {
            if (value === "7d" || value === "30d") onRangeChange(value)
          }}
          aria-label={t("console.dashboard.trafficTrend")}
        >
          <ToggleGroupItem value="7d" className="text-ui aria-pressed:bg-primary aria-pressed:text-primary-foreground">
            {t("console.dashboard.last7Days")}
          </ToggleGroupItem>
          <ToggleGroupItem value="30d" className="text-ui aria-pressed:bg-primary aria-pressed:text-primary-foreground">
            {t("console.dashboard.last30Days")}
          </ToggleGroupItem>
        </ToggleGroup>
      </CardHeader>
      <CardContent className="flex flex-col gap-3">
        <div className="flex flex-wrap gap-4 text-ui color-muted">
          <span className="inline-flex items-center gap-2">
            <span aria-hidden className="h-0.5 w-3 bg-primary" />
            {t("console.dashboard.received")}
          </span>
          <span className="inline-flex items-center gap-2">
            <span aria-hidden className="h-0.5 w-3 bg-cyan-500" />
            {t("console.dashboard.sent")}
          </span>
        </div>
        <div className="relative min-w-0">
          <svg
            ref={svgRef}
            viewBox={`0 0 ${W} ${H}`}
            role="img"
            aria-label={t("console.dashboard.trafficTrend")}
            className="h-auto w-full overflow-visible"
            onMouseLeave={() => setHover(null)}
            onMouseMove={(event) => {
              const rect = svgRef.current?.getBoundingClientRect()
              if (!rect) return
              const x = ((event.clientX - rect.left) / rect.width) * W
              const idx = Math.round((x - PAD.left) / step)
              setHover(idx >= 0 && idx < points.length ? idx : null)
            }}
          >
            <defs>
              <linearGradient id="console-traffic-fill" x1="0" y1="0" x2="0" y2="1">
                <stop offset="0%" stopColor="var(--primary)" stopOpacity="0.22" />
                <stop offset="100%" stopColor="var(--primary)" stopOpacity="0" />
              </linearGradient>
            </defs>
            {[0, 5, 10, 15, 20].map((tick) => {
              const y = PAD.top + innerH * (1 - tick / MAX_GB)
              return (
                <g key={tick}>
                  <line x1={PAD.left} x2={W - PAD.right} y1={y} y2={y} stroke="var(--border)" strokeWidth="1" />
                  <text x={PAD.left - 8} y={y + 3} textAnchor="end" className="fill-muted-foreground text-ui tabular-nums">
                    {tick}
                  </text>
                </g>
              )
            })}
            {areaPath && <path d={areaPath} fill="url(#console-traffic-fill)" />}
            {segments(received).map((d, i) => (
              <path key={`in-${i}`} d={d} fill="none" stroke="var(--primary)" strokeWidth="2" />
            ))}
            {segments(sent).map((d, i) => (
              <path key={`out-${i}`} d={d} fill="none" stroke="#06b6d4" strokeWidth="1.75" />
            ))}
            {points.map((p, i) =>
              range === "7d" || i % 5 === 0 || i === points.length - 1 ? (
                <text key={p.day} x={PAD.left + i * step} y={H - 6} textAnchor="middle" className="fill-muted-foreground text-ui tabular-nums">
                  {p.day.slice(5)}
                </text>
              ) : null
            )}
            {active && (
              <g>
                <line x1={activeX} x2={activeX} y1={PAD.top} y2={PAD.top + innerH} stroke="var(--primary)" strokeDasharray="3 3" opacity="0.5" />
                <circle cx={activeX} cy={activeY} r="4" fill="var(--background)" stroke="var(--primary)" strokeWidth="2" />
              </g>
            )}
          </svg>
          {active && (
            <div
              className="pointer-events-none absolute top-2 z-10 min-w-36 rounded-md bg-foreground px-3 py-2 text-ui text-background shadow-md"
              style={{ left: `${Math.min(78, Math.max(6, (activeX / W) * 100))}%` }}
            >
              <p className="font-medium">{active.day} UTC</p>
              <p>{t("console.dashboard.received")} {active.receivedGb ?? "—"} GB</p>
              <p>{t("console.dashboard.sent")} {active.sentGb ?? "—"} GB</p>
            </div>
          )}
        </div>
        <p className="text-ui color-muted">{t("console.dashboard.trafficFootnote")}</p>
      </CardContent>
    </Card>
  )
}

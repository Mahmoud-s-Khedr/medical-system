import { useEffect, useRef, useState } from "react";
import {
  extremaPoints,
  type DerivedRecord,
  type SignalPoint,
} from "@medical/shared";

export function SignalChart({
  title,
  points,
  overlay = [],
  range,
  start,
  end,
  events = [],
  reference = false,
  unit = "counts",
  empty = "Waiting for waveform",
}: {
  title: string;
  points: SignalPoint[];
  overlay?: SignalPoint[];
  range: [number, number];
  start: bigint;
  end: bigint;
  events?: DerivedRecord[];
  reference?: boolean;
  unit?: string;
  empty?: string;
}) {
  const [cursor, setCursor] = useState<number | null>(null);
  const container = useRef<HTMLElement>(null);
  const [width, setWidth] = useState(1000);
  useEffect(() => {
    const observer = new ResizeObserver((entries) =>
      setWidth(Math.max(280, entries[0].contentRect.width)),
    );
    if (container.current) observer.observe(container.current);
    return () => observer.disconnect();
  }, []);
  const plotWidth = width - 85;
  const visible = points.filter(
    (p) => BigInt(p.t) >= start && BigInt(p.t) <= end,
  );
  const x = (t: string) =>
    65 +
    (Number(BigInt(t) - start) / Math.max(1, Number(end - start))) * plotWidth;
  const y = (v: number) =>
    180 -
    ((Math.max(range[0], Math.min(range[1], v)) - range[0]) /
      (range[1] - range[0])) *
      150;
  const path = (items: SignalPoint[]) =>
    extremaPoints(items)
      .map(
        (p, i) =>
          `${p.move || i === 0 ? "M" : "L"}${x(p.t).toFixed(2)},${y(p.value).toFixed(2)}`,
      )
      .join(" ");
  const hovered =
    cursor === null
      ? undefined
      : visible.reduce<SignalPoint | undefined>(
          (best, p) =>
            !best || Math.abs(x(p.t) - cursor) < Math.abs(x(best.t) - cursor)
              ? p
              : best,
          undefined,
        );
  const out = visible.filter((p) => p.value < range[0] || p.value > range[1]);
  const flags = visible.filter((p) => p.clipped || p.leadsOff);
  let elapsed = 0n,
    count = 0;
  visible.forEach((p, i) => {
    if (
      i &&
      BigInt(p.t) > BigInt(visible[i - 1].t) &&
      BigInt(p.t) - BigInt(visible[i - 1].t) <=
        (title.startsWith("ECG") ? 6000n : 30000n)
    ) {
      elapsed += BigInt(p.t) - BigInt(visible[i - 1].t);
      count++;
    }
  });
  return (
    <section
      ref={container}
      className="mb-4 rounded-xl border border-slate-800 bg-slate-900 p-4"
    >
      <h2 className="font-medium">{title}</h2>
      <svg
        role="img"
        aria-label={`${title}, numeric ${unit} and acquisition seconds axes`}
        viewBox={`0 0 ${width} 220`}
        className="w-full min-h-40"
        onPointerMove={(e) =>
          setCursor(
            ((e.clientX - e.currentTarget.getBoundingClientRect().left) /
              e.currentTarget.getBoundingClientRect().width) *
              width,
          )
        }
        onPointerLeave={() => setCursor(null)}
      >
        {reference && (
          <rect
            x="65"
            y={y(100)}
            width={plotWidth}
            height={y(60) - y(100)}
            fill="#34d399"
            opacity=".08"
          />
        )}
        {[0, 0.25, 0.5, 0.75, 1].map((f) => (
          <g key={f}>
            <line
              x1={65 + plotWidth * f}
              x2={65 + plotWidth * f}
              y1="30"
              y2="180"
              stroke="#334155"
            />
            <line
              x1="65"
              x2={width - 20}
              y1={30 + 150 * f}
              y2={30 + 150 * f}
              stroke="#334155"
            />
            <text
              x="58"
              y={34 + 150 * f}
              textAnchor="end"
              fill="#94a3b8"
              fontSize="12"
            >
              {(range[1] - (range[1] - range[0]) * f).toFixed(
                unit === "°C" ? 1 : 0,
              )}
            </text>
            <text
              x={65 + plotWidth * f}
              y="201"
              textAnchor="middle"
              fill="#94a3b8"
              fontSize="12"
            >
              {((-Number(end - start) / 1e6) * (1 - f)).toFixed(1)}s
            </text>
          </g>
        ))}
        <text x="65" y="16" fill="#94a3b8" fontSize="12">
          {unit}
        </text>
        {visible
          .filter(
            (p, i) => p.move && (!p.leadsOff || !visible[i - 1]?.leadsOff),
          )
          .map((p) => (
            <line
              key={`gap${p.t}`}
              x1={x(p.t)}
              x2={x(p.t)}
              y1="30"
              y2="180"
              stroke="#fbbf24"
              strokeDasharray="3 4"
            >
              <title>Gap or segment start · {p.t} µs</title>
            </line>
          ))}
        <path
          d={path(visible)}
          fill="none"
          stroke="#34d399"
          strokeWidth="1.5"
        />
        <path
          d={path(
            overlay.filter((p) => BigInt(p.t) >= start && BigInt(p.t) <= end),
          )}
          fill="none"
          stroke="#fb7185"
          strokeWidth="1.3"
        />
        {extremaPoints(
          visible
            .filter((p) => p.warmup && !p.leadsOff)
            .map((p) => ({ ...p, move: false })),
          100,
        ).map((p) => (
          <circle
            key={`warm${p.t}`}
            cx={x(p.t)}
            cy={y(p.value)}
            r="1.7"
            fill="#fbbf24"
          />
        ))}
        {extremaPoints(
          [...flags, ...out].map((p) => ({ ...p, move: false })),
          160,
        ).map((p, i) => (
          <path
            key={`flag${i}`}
            d={`M${x(p.t) - 3},${y(p.value) - 3}l6,6m-6,0l6,-6`}
            stroke="#fb7185"
          >
            <title>
              {p.leadsOff
                ? "Lead off"
                : p.clipped
                  ? "Clipping"
                  : "Outside axis range"}{" "}
              · {p.t} µs · {p.raw} raw
            </title>
          </path>
        ))}
        {events
          .filter((e) => BigInt(e.end_us) >= start && BigInt(e.end_us) <= end)
          .map((e) => (
            <g key={e.id}>
              <line
                x1={x(e.end_us)}
                x2={x(e.end_us)}
                y1="30"
                y2="180"
                stroke={
                  e.reasons.includes("rejected_interval")
                    ? "#fb7185"
                    : "#a78bfa"
                }
                strokeDasharray={
                  e.reasons.includes("rejected_interval") ? "2 4" : "6 4"
                }
              />
              <title>
                Provisional detection · {e.end_us} µs ·{" "}
                {e.reasons.join(", ") || e.landmark}
              </title>
            </g>
          ))}
        {hovered && (
          <line
            x1={x(hovered.t)}
            x2={x(hovered.t)}
            y1="30"
            y2="180"
            stroke="white"
          />
        )}
      </svg>
      <p className="text-xs text-slate-400" aria-live="polite">
        {hovered
          ? `${hovered.t} µs · ${hovered.value.toFixed(2)} ${unit} · original ${hovered.raw} · segment ${hovered.segment}${unit === "counts" ? ` · lead-off flags ${hovered.leadFlags ?? 0}${hovered.clipped ? " · clipped" : ""}` : ""}${hovered.warmup ? " · baseline warmup" : ""}`
          : visible.length
            ? `Acquisition end ${end} µs · ${unit === "counts" && elapsed > 0n ? `${((count * 1e6) / Number(elapsed)).toFixed(1)} observed samples/s · ` : ""}${out.length} outside range · ${flags.length} clipping/lead-off samples`
            : empty}
      </p>
      {visible.some((p) => p.warmup) && (
        <p className="text-xs text-amber-300">
          Amber: one-second display baseline warmup
        </p>
      )}
      {visible.some((p) => p.leadsOff) && (
        <p className="text-xs text-rose-300">
          ECG leads off: reconnect electrodes; readings are unreliable.
        </p>
      )}
      {visible.some((p) => p.clipped) && (
        <p className="text-xs text-rose-300">
          Clipping at the raw sensor limits.
        </p>
      )}
      {!!events.length && (
        <p className="text-xs text-violet-300">
          Dashed purple: provisional detections · red dotted: rejected intervals
        </p>
      )}
    </section>
  );
}

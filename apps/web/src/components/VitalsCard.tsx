interface VitalsCardProps {
  label: string;
  sensor: string;
  value: string;
  unit?: string;
  status?: "ok" | "warn" | "muted";
  subtitle?: string;
}

export function VitalsCard({
  label,
  sensor,
  value,
  unit,
  status = "ok",
  subtitle,
}: VitalsCardProps) {
  const accent =
    status === "warn"
      ? "border-amber-600/60 bg-amber-950/20"
      : status === "muted"
        ? "border-slate-800 bg-slate-900/50"
        : "border-slate-800 bg-slate-900/80";

  return (
    <div className={`rounded-xl border p-4 ${accent}`}>
      <div className="flex items-center justify-between text-xs text-slate-400">
        <span>{label}</span>
        <span className="font-mono text-[11px] text-slate-500">{sensor}</span>
      </div>
      <div className="mt-2 flex items-baseline gap-1.5">
        <span className="text-3xl font-bold tracking-tight text-slate-100">
          {value}
        </span>
        {unit && <span className="text-sm text-slate-400">{unit}</span>}
      </div>
      {subtitle && <p className="mt-1 text-xs text-slate-400">{subtitle}</p>}
    </div>
  );
}

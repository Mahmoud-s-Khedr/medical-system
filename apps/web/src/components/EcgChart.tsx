import { useEffect, useRef } from "react";

interface EcgChartProps {
  samples: number[];
  leadsOff: boolean;
  sampleRateHz: number;
}

export function EcgChart({ samples, leadsOff, sampleRateHz }: EcgChartProps) {
  const canvasRef = useRef<HTMLCanvasElement | null>(null);

  useEffect(() => {
    const canvas = canvasRef.current;
    if (!canvas) return;
    const ctx = canvas.getContext("2d");
    if (!ctx) return;

    const w = canvas.width;
    const h = canvas.height;

    // Background
    ctx.fillStyle = "#020617";
    ctx.fillRect(0, 0, w, h);

    // Subtle ECG paper grid
    ctx.strokeStyle = "#0f172a";
    ctx.lineWidth = 1;
    for (let x = 0; x <= w; x += 25) {
      ctx.beginPath();
      ctx.moveTo(x, 0);
      ctx.lineTo(x, h);
      ctx.stroke();
    }
    for (let y = 0; y <= h; y += 25) {
      ctx.beginPath();
      ctx.moveTo(0, y);
      ctx.lineTo(w, y);
      ctx.stroke();
    }

    if (samples.length < 2) return;

    ctx.strokeStyle = leadsOff ? "#ef4444" : "#22c55e";
    ctx.lineWidth = 2;
    ctx.beginPath();

    for (let i = 0; i < samples.length; i++) {
      const x = (i / (samples.length - 1)) * w;
      const clamped = Math.max(0, Math.min(4095, samples[i]));
      const y = h - (clamped / 4095) * (h - 24) - 12;
      if (i === 0) ctx.moveTo(x, y);
      else ctx.lineTo(x, y);
    }
    ctx.stroke();
  }, [samples, leadsOff]);

  return (
    <div className="rounded-xl border border-slate-800 bg-slate-900/70 p-4">
      <div className="mb-3 flex items-center justify-between">
        <div>
          <h2 className="text-sm font-semibold text-slate-200">
            Single-Lead ECG (AD8232)
          </h2>
          <p className="text-xs text-slate-400">
            Live waveform • {sampleRateHz} Hz • 12-bit ADC
          </p>
        </div>
        <span
          className={`rounded-full px-2.5 py-0.5 text-xs font-medium ${
            leadsOff
              ? "bg-red-950 text-red-300 ring-1 ring-red-700"
              : "bg-emerald-950 text-emerald-300 ring-1 ring-emerald-700"
          }`}
        >
          {leadsOff ? "LEADS OFF" : "LEADS OK"}
        </span>
      </div>
      <canvas
        ref={canvasRef}
        width={900}
        height={220}
        className="h-52 w-full rounded-lg border border-slate-800"
      />
    </div>
  );
}

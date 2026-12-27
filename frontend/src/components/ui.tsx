import React from "react";

export type ToastKind = "ok" | "err";

export function errorText(err: unknown): string {
  if (!err) return "Erro desconhecido";
  if (typeof err === "string") return err;
  if (err instanceof Error) return err.message || String(err);
  const anyErr = err as { message?: string; cause?: unknown; toString?: () => string };
  if (typeof anyErr.message === "string" && anyErr.message) return anyErr.message;
  try {
    return JSON.stringify(err);
  } catch {
    return String(err);
  }
}

export function normalize(text: string): string {
  return text
    .normalize("NFD")
    .replace(/[\u0300-\u036f]/g, "")
    .toLowerCase();
}

let uiShowFullHash = false;
let uiConfirmDiscard = true;

/** Aplicado pelo App a partir de Configurações (mostra o SHA-256 completo). */
export function setShowFullHash(value: boolean): void {
  uiShowFullHash = value;
}

/** Aplicado pelo App a partir de Configurações (confirmação ao descartar). */
export function setConfirmDiscard(value: boolean): void {
  uiConfirmDiscard = value;
}

export function confirmDiscard(message = "Descartar as alterações não salvas?"): boolean {
  return !uiConfirmDiscard || window.confirm(message);
}

export function shortHash(hash: string): string {
  if (!hash) return "";
  return uiShowFullHash ? hash : hash.slice(0, 16) + "…";
}

export function formatBytes(size: number): string {
  if (size < 1024) return `${size} B`;
  if (size < 1024 * 1024) return `${(size / 1024).toFixed(1)} KB`;
  return `${(size / (1024 * 1024)).toFixed(2)} MB`;
}

export function starRating(p: { power: number; contact: number; glove: number; arm: number; speed: number }): number {
  const avg = (p.power + p.contact + p.glove + p.arm + p.speed) / 5;
  return Math.max(1, Math.min(6, Math.trunc(avg + 0.5)));
}

export const POS_SHORT = ["P", "C", "1B", "2B", "3B", "SS", "LF", "CF", "RF", "DH"];

export function ratingColor(v: number): string {
  if (v >= 6) return "text-amber-300";
  if (v >= 5) return "text-emerald-300";
  if (v >= 4) return "text-sky-300";
  if (v >= 3) return "text-slate-300";
  if (v >= 2) return "text-slate-400";
  return "text-slate-500";
}

export const inputCls =
  "w-full rounded-lg border border-ink-600 bg-ink-900/80 px-3 py-1.5 text-sm text-slate-100 outline-none transition focus:border-accent-500 focus:ring-2 focus:ring-accent-500/20 disabled:opacity-50";

export const selectCls = inputCls + " cursor-pointer";

export const labelCls = "text-[11px] font-semibold uppercase tracking-wider text-slate-400";

export function cx(...parts: Array<string | false | null | undefined>): string {
  return parts.filter(Boolean).join(" ");
}

export function Field(props: { label: string; children: React.ReactNode; hint?: string }) {
  return (
    <label className="block space-y-1">
      <span className={labelCls}>{props.label}</span>
      {props.children}
      {props.hint ? <span className="block text-[11px] text-slate-500">{props.hint}</span> : null}
    </label>
  );
}

export function Badge(props: {
  children: React.ReactNode;
  tone?: "neutral" | "ok" | "warn" | "err" | "gold" | "info";
  title?: string;
}) {
  const tones: Record<string, string> = {
    neutral: "border-ink-600 bg-ink-800/70 text-slate-300",
    ok: "border-emerald-500/40 bg-emerald-500/10 text-emerald-300",
    warn: "border-amber-500/40 bg-amber-500/10 text-amber-300",
    err: "border-rose-500/40 bg-rose-500/10 text-rose-300",
    gold: "border-accent-500/40 bg-accent-500/10 text-accent-400",
    info: "border-sky-500/40 bg-sky-500/10 text-sky-300",
  };
  return (
    <span
      title={props.title}
      className={cx(
        "inline-flex shrink-0 items-center gap-1 whitespace-nowrap rounded-full border px-2 py-0.5 text-[11px] font-medium leading-none",
        tones[props.tone ?? "neutral"],
      )}
    >
      {props.children}
    </span>
  );
}

export function Card(props: { children: React.ReactNode; className?: string }) {
  return (
    <div className={cx("rounded-2xl border border-ink-700/80 bg-ink-850/70 shadow-xl shadow-black/20 backdrop-blur", props.className)}>
      {props.children}
    </div>
  );
}

export function EmptyState(props: { title: string; children?: React.ReactNode }) {
  return (
    <div className="flex h-full flex-col items-center justify-center gap-2 p-10 text-center">
      <div className="text-lg font-semibold text-slate-200">{props.title}</div>
      <div className="max-w-md text-sm text-slate-400">{props.children}</div>
    </div>
  );
}

export function Button(props: React.ButtonHTMLAttributes<HTMLButtonElement> & {
  tone?: "primary" | "ghost" | "danger";
}) {
  const { tone = "ghost", className, ...rest } = props;
  const tones: Record<string, string> = {
    primary:
      "bg-accent-500 text-ink-950 hover:bg-accent-400 disabled:bg-ink-700 disabled:text-slate-500 shadow-lg shadow-accent-500/10",
    ghost: "border border-ink-600 bg-ink-800/70 text-slate-200 hover:border-ink-600 hover:bg-ink-700/70 disabled:opacity-50",
    danger: "border border-rose-500/40 bg-rose-500/10 text-rose-300 hover:bg-rose-500/20 disabled:opacity-50",
  };
  return (
    <button
      type="button"
      {...rest}
      className={cx(
        "inline-flex items-center justify-center gap-1.5 rounded-lg px-3 py-1.5 text-sm font-semibold transition disabled:cursor-not-allowed",
        tones[tone],
        className,
      )}
    />
  );
}

import { useMemo } from "react";
import type { Player } from "../../bindings/thebigs2editor/internal/codec/models";
import { cx } from "./ui";

type ZoneStats = {
  power: number;
  contact: number;
  glove: number;
  arm: number;
  speed: number;
  pitch_velocity: number;
  pitch_control: number;
  pitch_curve: number;
  pitch_offspeed: number;
  role: number;
  bats: number;
};

function normalized(raw: number[], strength: number): number[] {
  const mean = raw.reduce((a, b) => a + b, 0) / raw.length;
  const maxAbs = Math.max(...raw.map((v) => Math.abs(v - mean)), 0.0001);
  return raw.map((v) => Math.max(-1, Math.min(1, ((v - mean) / maxAbs) * strength)));
}

/** Estimativa relativa das 9 zonas de rebatida derivada de Força/Contato/Velocidade. */
export function battingZones(s: ZoneStats): number[] {
  const p = Math.max(0, Math.min(1, (s.power - 1) / 5));
  const c = Math.max(0, Math.min(1, (s.contact - 1) / 5));
  const sp = Math.max(0, Math.min(1, (s.speed - 1) / 5));
  const raw = [
    // Alta: dentro, meio, fora
    c * 0.55 + p * 0.35,
    c * 0.75 + p * 0.32,
    c * 0.68 + p * 0.14,
    // Média
    p * 0.82 + c * 0.28,
    (p + c) / 2 + 0.06,
    c * 0.85 + p * 0.2,
    // Baixa
    p * 0.9 + c * 0.18,
    p * 0.62 + c * 0.36 + sp * 0.08,
    c * 0.55 + p * 0.22 + sp * 0.16,
  ];
  return normalized(raw, 0.42 + 0.58 * ((p + c) / 2));
}

/** Estimativa relativa das 9 zonas de arremesso derivada dos 4 atributos de arremesso. */
export function pitchingZones(s: ZoneStats): number[] | null {
  if (s.role !== 1) return null;
  const cl = (v: number) => Math.max(0, Math.min(1, v / 6));
  const v = cl(s.pitch_velocity);
  const c = cl(s.pitch_control);
  const cu = cl(s.pitch_curve);
  const o = cl(s.pitch_offspeed);
  const raw = [
    // Alta: canto do braço, centro, canto oposto — controle + velocidade
    c * 0.7 + v * 0.3,
    c * 0.55 + v * 0.45,
    c * 0.72 + v * 0.25,
    // Média
    c * 0.55 + cu * 0.28,
    c * 0.42 + v * 0.3 + cu * 0.2,
    c * 0.58 + cu * 0.32,
    // Baixa: curva e off-speed
    c * 0.5 + cu * 0.46,
    cu * 0.45 + o * 0.38 + c * 0.2,
    c * 0.5 + o * 0.42 + cu * 0.16,
  ];
  return normalized(raw, 0.4 + 0.6 * ((v + c + cu + o) / 4));
}

function zoneColor(v: number): string {
  const abs = Math.abs(v);
  const alpha = 0.16 + abs * 0.62;
  if (v >= 0) {
    const hue = 38 - v * 32; // 38 (âmbar) → 6 (vermelho)
    return `hsl(${hue} 88% 46% / ${alpha})`;
  }
  const hue = 198 + Math.abs(v) * 14; // azul
  return `hsl(${hue} 85% 48% / ${alpha})`;
}

function zoneWord(v: number): string {
  if (v >= 0.28) return "Quente";
  if (v <= -0.28) return "Fria";
  return "Neutra";
}

function ZoneGrid(props: { values: number[] | null; cols: string[]; rows: string[]; emptyText?: string }) {
  const { values, cols, rows, emptyText } = props;
  return (
    <div className="relative">
      <div className="mb-1 grid grid-cols-[38px_repeat(3,minmax(0,1fr))] gap-1 text-center text-[9px] font-semibold uppercase tracking-wider text-slate-500">
        <span />
        {cols.map((c) => (
          <span key={c}>{c}</span>
        ))}
      </div>
      <div className="grid grid-cols-[38px_repeat(3,minmax(0,1fr))] gap-1">
        {rows.map((r, ri) => (
          <div key={r} className="contents">
            <div className="flex items-center justify-end pr-1 text-[9px] font-semibold uppercase tracking-wider text-slate-500">
              {r}
            </div>
            {cols.map((c, ci) => {
              const idx = ri * 3 + ci;
              const v = values ? values[idx] ?? 0 : 0;
              return (
                <div
                  key={c}
                  title={
                    values
                      ? `${r} · ${c}: ${zoneWord(v)} (${v >= 0 ? "+" : ""}${v.toFixed(2)}) — estimativa derivada dos atributos`
                      : emptyText ?? "Sem dados"
                  }
                  className="flex h-[54px] flex-col items-center justify-center rounded-lg border border-ink-700/80 text-xs font-bold tabular-nums text-slate-100"
                  style={{
                    background: values
                      ? zoneColor(v)
                      : "repeating-linear-gradient(135deg, hsl(215 25% 18% / .7) 0 6px, hsl(215 25% 13% / .7) 6px 12px)",
                  }}
                >
                  {values ? (
                    <>
                      <span className="text-[13px] leading-none">{v >= 0 ? "+" : ""}{v.toFixed(1)}</span>
                      <span className={cx("mt-0.5 text-[8px] font-semibold uppercase leading-none tracking-wide", v >= 0.28 ? "text-rose-100" : v <= -0.28 ? "text-sky-100" : "text-slate-200/80")}>
                        {zoneWord(v)}
                      </span>
                    </>
                  ) : (
                    <span className="px-1 text-center text-[8px] font-medium leading-tight text-slate-500">—</span>
                  )}
                </div>
              );
            })}
          </div>
        ))}
      </div>
    </div>
  );
}

export function HotColdZones(props: { stats: ZoneStats }) {
  const { stats } = props;
  const bat = useMemo(() => battingZones(stats), [stats]);
  const pitch = useMemo(() => pitchingZones(stats), [stats]);
  return (
    <div className="space-y-3">
      <div className="flex flex-wrap items-center gap-2 text-[11px] text-slate-400">
        <span className="font-semibold uppercase tracking-wider text-slate-300">Zonas quente / fria</span>
        <span className="inline-flex items-center gap-1">
          <span className="h-2.5 w-4 rounded-sm bg-sky-500/80" /> Fria
          <span className="h-2.5 w-4 rounded-sm bg-slate-600" /> Neutra
          <span className="h-2.5 w-4 rounded-sm bg-rose-500/85" /> Quente
        </span>
        <span className="ml-auto rounded-md border border-amber-500/30 bg-amber-500/10 px-1.5 py-0.5 text-[9px] font-semibold text-amber-300">
          estimativa
        </span>
      </div>

      <div className="grid gap-3">
        <div className="rounded-xl border border-ink-700/70 bg-ink-900/50 p-3">
          <div className="mb-2 flex items-center justify-between gap-2">
            <div className="text-xs font-semibold text-slate-200">Zona de rebatida</div>
            <span className="text-[10px] text-slate-500">Força {stats.power} · Contato {stats.contact} · Vel. {stats.speed}</span>
          </div>
          <ZoneGrid values={bat} cols={["Dentro", "Meio", "Fora"]} rows={["Alta", "Média", "Baixa"]} />
        </div>

        <div className="rounded-xl border border-ink-700/70 bg-ink-900/50 p-3">
          <div className="mb-2 flex items-center justify-between gap-2">
            <div className="text-xs font-semibold text-slate-200">Zona de arremesso</div>
            <span className="text-[10px] text-slate-500">
              {pitch
                ? `Vel. ${stats.pitch_velocity} · Ctrl. ${stats.pitch_control} · Curva ${stats.pitch_curve} · Off ${stats.pitch_offspeed}`
                : "não é arremessador"}
            </span>
          </div>
          <ZoneGrid
            values={pitch}
            cols={["Braço", "Meio", "Oposto"]}
            rows={["Alta", "Média", "Baixa"]}
            emptyText="Jogador de linha não possui atributos de arremesso; sem mapa de zonas."
          />
          {!pitch ? (
            <div className="mt-2 text-[10px] leading-relaxed text-slate-500">
              Este jogador não é arremessador (papel de linha). O mapa de arremesso fica neutro/indisponível.
            </div>
          ) : null}
        </div>
      </div>

      <div className="rounded-xl border border-ink-700/70 bg-ink-900/40 p-3 text-[10px] leading-relaxed text-slate-500">
        <b className="text-slate-400">Como é calculado:</b> o <code className="font-mono">players.bcd</code> não
        armazena zonas quente/fria por jogador — o jogo calcula a “wheelhouse” em tempo de execução a partir dos
        atributos e regras. Este gráfico é uma <b className="text-amber-300">estimativa visual</b> derivada de
        Força/Contato/Velocidade (rebatida) e Velocidade/Controle/Curva/Off-speed (arremesso). Valores positivos
        (vermelho/âmbar) indicam zonas relativamente mais fortes; negativos (azul) indicam zonas mais frias.
      </div>
    </div>
  );
}

export function statsFromPlayer(p: Player, get?: (key: string) => any): ZoneStats {
  const val = (key: string): number => {
    const raw = get ? get(key) : (p as unknown as Record<string, unknown>)[key];
    const n = Number(raw);
    return Number.isFinite(n) ? n : 0;
  };
  return {
    power: val("power"),
    contact: val("contact"),
    glove: val("glove"),
    arm: val("arm"),
    speed: val("speed"),
    pitch_velocity: val("pitch_velocity"),
    pitch_control: val("pitch_control"),
    pitch_curve: val("pitch_curve"),
    pitch_offspeed: val("pitch_offspeed"),
    role: val("role"),
    bats: val("bats"),
  };
}

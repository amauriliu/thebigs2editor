import { useEffect, useMemo, useRef, useState } from "react";
import { EditorService } from "../../bindings/thebigs2editor/internal/services";
import type { FormMeta, Option, SaveResult } from "../../bindings/thebigs2editor/internal/services/models";
import type { Player } from "../../bindings/thebigs2editor/internal/codec/models";
import { useListKeys } from "../hooks/useListKeys";
import {
  Badge,
  Button,
  EmptyState,
  Field,
  POS_SHORT,
  cx,
  errorText,
  inputCls,
  normalize,
  ratingColor,
  selectCls,
  starRating,
} from "../components/ui";
import { IconSearch } from "../components/icons";
import { TableHeader, useTableControls, type TableColumn } from "../components/table";
import { HotColdZones, statsFromPlayer } from "../components/HotColdZones";

type TabKey = "basic" | "skills" | "pitch" | "zones" | "appearance";

function optionMap(options: Option[] | null | undefined): Record<number, string> {
  const out: Record<number, string> = {};
  for (const o of options ?? []) out[o.value] = o.label;
  return out;
}

function mirrorKey(key: string, mirrored: { [k: string]: string | undefined } | null | undefined): string | null {
  if (!mirrored) return null;
  if (mirrored[key]) return mirrored[key] ?? null;
  for (const [k, v] of Object.entries(mirrored)) {
    if (v === key) return k;
  }
  return null;
}

export function PlayersPage(props: {
  players: Player[];
  meta: FormMeta;
  primaryTeams: Record<number, string>;
  initialIndex: number | null;
  confirmDiscard?: boolean;
  onSaved: (result: SaveResult) => void;
  onToast: (kind: "ok" | "err", text: string) => void;
}) {
  const { players, meta, primaryTeams, initialIndex, confirmDiscard = true, onSaved, onToast } = props;
  const [selected, setSelected] = useState<number | null>(null);
  const [draft, setDraft] = useState<Record<string, any>>({});
  const [saving, setSaving] = useState(false);

  const [query, setQuery] = useState("");
  const [teamFilter, setTeamFilter] = useState("all");
  const [posFilter, setPosFilter] = useState("all");

  useEffect(() => {
    if (initialIndex !== null && players.some((p) => p.index === initialIndex)) {
      setSelected(initialIndex);
      setDraft({});
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [initialIndex]);

  const posName = useMemo(() => optionMap(meta.positions), [meta.positions]);
  const roleName = useMemo(() => optionMap(meta.roles), [meta.roles]);
  const handName = useMemo(() => optionMap(meta.hands), [meta.hands]);
  const throwName = useMemo(() => optionMap(meta.throws), [meta.throws]);

  const teamsInUse = useMemo(() => {
    const set = new Set<string>();
    for (const t of Object.values(primaryTeams)) set.add(t);
    return [...set].sort((a, b) => a.localeCompare(b, "pt-BR"));
  }, [primaryTeams]);

  const filtered = useMemo(() => {
    const q = normalize(query.trim());
    return players.filter((p) => {
      const team = primaryTeams[p.index];
      if (teamFilter === "__unassigned__") {
        if (team) return false;
      } else if (teamFilter !== "all" && team !== teamFilter) {
        return false;
      }
      if (posFilter !== "all" && String(p.position) !== posFilter) return false;
      if (q) {
        const hay = normalize(
          `${p.first_name} ${p.last_name} ${p.pid} ${p.index} ${p.number} ${team ?? ""} ${posName[p.position] ?? ""}`,
        );
        if (!hay.includes(q)) return false;
      }
      return true;
    });
  }, [players, primaryTeams, teamFilter, posFilter, query, posName]);

  const columns = useMemo<TableColumn<Player>[]>(
    () => [
      {
        key: "id",
        label: "ID",
        value: (p) => p.index,
        filterValue: (p) => `${p.index} ${p.pid}`,
        placeholder: "ID/PID…",
        headClassName: "px-4",
      },
      {
        key: "name",
        label: "Nome",
        value: (p) => `${p.first_name} ${p.last_name}`,
        filterValue: (p) => `${p.first_name} ${p.last_name} ${p.number} ${p.pid} ${p.index}`,
        placeholder: "Nome/nº/PID…",
      },
      {
        key: "team",
        label: "Time",
        value: (p) => primaryTeams[p.index] ?? "",
        filterValue: (p) => primaryTeams[p.index] ?? "fora dos 30 sem time",
        placeholder: "Time…",
      },
      {
        key: "pos",
        label: "Pos",
        value: (p) => POS_SHORT[p.position] ?? p.position,
        filterValue: (p) => `${POS_SHORT[p.position] ?? ""} ${posName[p.position] ?? ""}`,
        placeholder: "Posição…",
      },
      {
        key: "role",
        label: "Papel",
        value: (p) => roleName[p.role] ?? p.role,
        placeholder: "Papel…",
      },
      {
        key: "number",
        label: "Nº",
        value: (p) => p.number,
        headClassName: "text-center",
        placeholder: "Nº…",
      },
      {
        key: "skills",
        label: "For · Con · Luv · Bra · Vel",
        value: (p) => p.power + p.contact + p.glove + p.arm + p.speed,
        filterValue: (p) => `${p.power} ${p.contact} ${p.glove} ${p.arm} ${p.speed}`,
        title: "Força, Contato, Luva, Braço, Velocidade — clique para ordenar pela soma",
        placeholder: "Ex.: 6 5…",
      },
      {
        key: "overall",
        label: "Geral",
        value: (p) => starRating(p),
        headClassName: "text-center px-4",
        placeholder: "1–6…",
      },
    ],
    [primaryTeams, posName, roleName],
  );
  const table = useTableControls(filtered, columns);
  const visible = table.rows;

  const player = selected !== null ? players.find((p) => p.index === selected) ?? null : null;

  const selectRow = (index: number) => {
    if (index === selected) return;
    if (confirmDiscard && Object.keys(draft).length > 0 && !window.confirm("Descartar as alterações não salvas deste jogador?")) {
      return;
    }
    setSelected(index);
    setDraft({});
  };

  const listRef = useRef<HTMLDivElement>(null);
  const selectedIndex = selected === null ? -1 : visible.findIndex((p) => p.index === selected);
  useListKeys({
    count: visible.length,
    active: selectedIndex,
    onSelect: (i) => {
      const next = visible[i];
      if (next) selectRow(next.index);
    },
    containerRef: listRef,
  });

  const save = async () => {
    if (!player || Object.keys(draft).length === 0) return;
    setSaving(true);
    try {
      const result = await EditorService.SavePlayers([{ index: player.index, fields: draft }]);
      setDraft({});
      onSaved(result);
    } catch (err) {
      onToast("err", errorText(err));
    } finally {
      setSaving(false);
    }
  };

  return (
    <div className="flex h-full min-h-0">
      <div className="flex min-w-0 flex-1 flex-col">
        <div className="flex flex-wrap items-center gap-2 border-b border-ink-700/70 bg-ink-900/40 px-4 py-3">
          <div className="relative min-w-[220px] flex-1">
            <span className="pointer-events-none absolute left-3 top-1/2 -translate-y-1/2 text-slate-500">
              <IconSearch className="h-4 w-4" />
            </span>
            <input
              className={inputCls + " pl-9"}
              placeholder="Buscar por nome, ID, PID, número ou time…"
              value={query}
              onChange={(e) => setQuery(e.target.value)}
            />
          </div>
          <select className={selectCls + " w-auto min-w-[170px]"} value={teamFilter} onChange={(e) => setTeamFilter(e.target.value)}>
            <option value="all">Todos os times</option>
            <option value="__unassigned__">Fora dos 30 elencos MLB</option>
            {teamsInUse.map((t) => (
              <option key={t} value={t}>
                {t}
              </option>
            ))}
          </select>
          <select className={selectCls + " w-auto"} value={posFilter} onChange={(e) => setPosFilter(e.target.value)}>
            <option value="all">Todas as posições</option>
            {(meta.positions ?? []).map((o) => (
              <option key={o.value} value={String(o.value)}>
                {POS_SHORT[o.value] ?? o.value} — {o.label}
              </option>
            ))}
          </select>
          <Badge tone="info">
            {visible.length} / {players.length}
          </Badge>
          {table.activeFilterCount > 0 ? (
            <button
              type="button"
              onClick={table.clearFilters}
              className="rounded-lg border border-ink-600 px-2 py-1 text-[11px] font-semibold text-slate-300 hover:bg-ink-800"
              title="Limpar filtros por coluna"
            >
              Limpar colunas ({table.activeFilterCount})
            </button>
          ) : null}
        </div>

        <div ref={listRef} className="min-h-0 flex-1 overflow-auto">
          <table className="w-full border-separate border-spacing-0 text-sm">
            <TableHeader columns={columns} controls={table} />
            <tbody>
              {visible.map((p, idx) => {
                const active = p.index === selected;
                const team = primaryTeams[p.index];
                return (
                  <tr
                    key={p.index}
                    data-list-index={idx}
                    onClick={() => selectRow(p.index)}
                    className={cx(
                      "cursor-pointer border-b border-ink-800/60 transition",
                      active ? "bg-accent-500/10 hover:bg-accent-500/15" : "hover:bg-ink-800/60",
                    )}
                  >
                    <td className="px-4 py-2 align-middle">
                      <div className="font-semibold tabular-nums text-slate-200">{p.index}</div>
                      <div className="text-[10px] tabular-nums text-slate-500">PID {p.pid}</div>
                    </td>
                    <td className="px-2 py-2 align-middle">
                      <div className="font-medium text-slate-100">
                        {p.first_name} {p.last_name}
                      </div>
                      <div className="text-[11px] text-slate-500">
                        {handName[p.bats] ?? p.bats} · {throwName[p.throws] ?? p.throws}
                      </div>
                    </td>
                    <td className="max-w-[170px] truncate px-2 py-2 align-middle text-xs text-slate-400" title={team ?? "Fora dos 30 elencos MLB"}>
                      {team ?? <span className="italic text-slate-600">Fora dos 30</span>}
                    </td>
                    <td className="px-2 py-2 align-middle">
                      <span className="rounded-md bg-ink-800 px-1.5 py-0.5 text-[11px] font-bold text-slate-200">
                        {POS_SHORT[p.position] ?? p.position}
                      </span>
                    </td>
                    <td className="max-w-[110px] truncate px-2 py-2 align-middle text-xs text-slate-400" title={roleName[p.role]}>
                      {roleName[p.role] ?? p.role}
                    </td>
                    <td className="px-2 py-2 text-center align-middle tabular-nums text-slate-300">{p.number}</td>
                    <td className="px-2 py-2 align-middle">
                      <div className="flex items-center gap-1.5 text-xs font-bold tabular-nums">
                        <span className={ratingColor(p.power)}>{p.power}</span>
                        <span className={ratingColor(p.contact)}>{p.contact}</span>
                        <span className={ratingColor(p.glove)}>{p.glove}</span>
                        <span className={ratingColor(p.arm)}>{p.arm}</span>
                        <span className={ratingColor(p.speed)}>{p.speed}</span>
                      </div>
                    </td>
                    <td className="px-4 py-2 text-center align-middle">
                      <span className="inline-flex h-6 w-6 items-center justify-center rounded-full border border-accent-500/30 bg-accent-500/10 text-xs font-bold tabular-nums text-accent-400">
                        {starRating(p)}
                      </span>
                    </td>
                  </tr>
                );
              })}
            </tbody>
          </table>
          {visible.length === 0 ? (
            <EmptyState title="Nenhum jogador encontrado">
              Ajuste a busca, os filtros de time/posição ou os filtros por coluna.
            </EmptyState>
          ) : null}
        </div>
      </div>

      <aside className="flex w-[440px] shrink-0 flex-col border-l border-ink-700/80 bg-ink-900/50">
        {player ? (
          <PlayerEditor
            key={player.index}
            player={player}
            meta={meta}
            team={primaryTeams[player.index]}
            draft={draft}
            setDraft={setDraft}
            saving={saving}
            onSave={save}
            onDiscard={() => setDraft({})}
          />
        ) : (
          <EmptyState title="Selecione um jogador">
            Clique em uma linha da tabela para editar nome, número, posição, power-up, habilidades, arremessos e
            aparência. Toda gravação cria backup verificado de <code>players.bcd</code>.
          </EmptyState>
        )}
      </aside>
    </div>
  );
}

function PlayerEditor(props: {
  player: Player;
  meta: FormMeta;
  team: string | undefined;
  draft: Record<string, any>;
  setDraft: React.Dispatch<React.SetStateAction<Record<string, any>>>;
  saving: boolean;
  onSave: () => void;
  onDiscard: () => void;
}) {
  const { player, meta, team, draft, setDraft, saving, onSave, onDiscard } = props;
  const [tab, setTab] = useState<TabKey>("basic");

  const appearances = meta.appearance ?? [];
  const appTabs = useMemo(() => {
    const seen: string[] = [];
    for (const f of appearances) if (!seen.includes(f.tab)) seen.push(f.tab);
    return seen;
  }, [appearances]);
  const [appTab, setAppTab] = useState(appTabs[0] ?? "");
  const [appQuery, setAppQuery] = useState("");
  const appQ = normalize(appQuery.trim());
  const appFieldList = useMemo(
    () =>
      appearances.filter((f) => {
        if (appTab !== "__all__" && f.tab !== appTab) return false;
        if (!appQ) return true;
        const hay = normalize(
          `${f.tab} ${f.label} ${f.key} ${f.low} ${f.high} ${(f.options ?? []).map((o) => o.label).join(" ")}`,
        );
        return hay.includes(appQ);
      }),
    [appearances, appTab, appQ],
  );

  const record = player as unknown as Record<string, any>;
  // O codec usa a chave "perk" nas edições (o campo parseado se chama "perk_id").
  const valueOf = (key: string): any => {
    if (key === "perk_id") return "perk" in draft ? draft.perk : record.perk_id;
    return key in draft ? draft[key] : record[key];
  };

  const setField = (key: string, value: any) => {
    setDraft((prev) => {
      const next = { ...prev };
      const draftKey = key === "perk_id" ? "perk" : key;
      const current = key === "perk_id" ? record.perk_id : record[key];
      const apply = (k: string, v: any, cur: any) => {
        if (v === cur) delete next[k];
        else next[k] = v;
      };
      apply(draftKey, value, current);
      const mirror = mirrorKey(key, meta.mirrored);
      if (mirror) apply(mirror, value, record[mirror]);
      return next;
    });
  };

  const numericInput = (key: string, min: number, max: number) => (
    <input
      type="number"
      className={inputCls + " tabular-nums"}
      min={min}
      max={max}
      value={Number.isFinite(Number(valueOf(key))) ? Number(valueOf(key)) : ""}
      onChange={(e) => {
        const n = e.target.valueAsNumber;
        if (Number.isFinite(n)) setField(key, Math.trunc(n));
      }}
    />
  );

  const selectField = (key: string, options: Option[] | null | undefined) => {
    const list = options ?? [];
    const current = Number(valueOf(key));
    const has = list.some((o) => o.value === current);
    return (
      <select className={selectCls} value={String(current)} onChange={(e) => setField(key, Number(e.target.value))}>
        {!has ? <option value={String(current)}>{`Valor ${current} (fora do catálogo)  [${current}]`}</option> : null}
        {list.map((o) => (
          <option key={o.value} value={String(o.value)}>
            {o.label} [{o.value}]
          </option>
        ))}
      </select>
    );
  };

  const numericSelect = (key: string, max: number) => {
    const opts: Option[] = [];
    for (let i = 0; i <= max; i++) opts.push({ value: i, label: String(i) });
    return selectField(key, opts);
  };

  const skills: Array<{ key: string; label: string; min: number }> = [
    { key: "power", label: "Força", min: 1 },
    { key: "contact", label: "Contato", min: 1 },
    { key: "glove", label: "Luva", min: 1 },
    { key: "arm", label: "Braço", min: 1 },
    { key: "speed", label: "Velocidade", min: 1 },
  ];
  const pitching: Array<{ key: string; label: string }> = [
    { key: "pitch_velocity", label: "Velocidade do arremesso" },
    { key: "pitch_control", label: "Controle" },
    { key: "pitch_curve", label: "Curva" },
    { key: "pitch_offspeed", label: "Off-speed" },
  ];

  const dirtyCount = Object.keys(draft).length;

  const tabs: Array<{ key: TabKey; label: string }> = [
    { key: "basic", label: "Básico" },
    { key: "skills", label: "Habilidades" },
    { key: "pitch", label: "Arremessos" },
    { key: "zones", label: "Zonas" },
    { key: "appearance", label: "Aparência" },
  ];
  const zoneStats = statsFromPlayer(player, valueOf);

  return (
    <>
      <div className="border-b border-ink-700/70 px-5 py-4">
        <div className="flex items-start justify-between gap-3">
          <div className="min-w-0">
            <div className="truncate text-lg font-bold text-slate-100">
              {player.first_name} {player.last_name}
            </div>
            <div className="mt-0.5 flex flex-wrap items-center gap-1.5 text-[11px] text-slate-400">
              <span className="font-mono">ID {player.index}</span>
              <span className="text-slate-600">·</span>
              <span className="font-mono">PID {player.pid}</span>
              <span className="text-slate-600">·</span>
              <span>{team ?? "Fora dos 30 elencos MLB"}</span>
            </div>
          </div>
          {dirtyCount > 0 ? <Badge tone="warn">{dirtyCount} {dirtyCount > 1 ? "alterados" : "alterado"}</Badge> : <Badge tone="ok">Sem alterações</Badge>}
        </div>
        <div className="mt-3 flex gap-1 rounded-xl bg-ink-900/80 p-1">
          {tabs.map((t) => (
            <button
              key={t.key}
              type="button"
              onClick={() => setTab(t.key)}
              className={cx(
                "flex-1 rounded-lg px-2 py-1.5 text-xs font-semibold transition",
                tab === t.key ? "bg-accent-500 text-ink-950 shadow" : "text-slate-400 hover:bg-ink-800 hover:text-slate-200",
              )}
            >
              {t.label}
            </button>
          ))}
        </div>
      </div>

      <div className="min-h-0 flex-1 space-y-4 overflow-y-auto px-5 py-4">
        {tab === "basic" ? (
          <>
            <div className="grid grid-cols-2 gap-3">
              <Field label="Nome">
                <input className={inputCls} value={String(valueOf("first_name"))} onChange={(e) => setField("first_name", e.target.value)} />
              </Field>
              <Field label="Sobrenome">
                <input className={inputCls} value={String(valueOf("last_name"))} onChange={(e) => setField("last_name", e.target.value)} />
              </Field>
            </div>
            <div className="grid grid-cols-2 gap-3">
              <Field label="Número (0–99)" hint="ASCII; nomes aceitam até 15 caracteres.">
                {numericInput("number", 0, 99)}
              </Field>
              <Field label="Tom de pele">{numericSelect("skin_tone", 15)}</Field>
            </div>
            <div className="grid grid-cols-2 gap-3">
              <Field label="Posição">{selectField("position", meta.positions)}</Field>
              <Field label="Papel">{selectField("role", meta.roles)}</Field>
            </div>
            <div className="grid grid-cols-2 gap-3">
              <Field label="Rebatida (bats)">{selectField("bats", meta.hands)}</Field>
              <Field label="Arremesso (throws)">{selectField("throws", meta.throws)}</Field>
            </div>
            <Field label="Power-up (perk)" hint="IDs 1–79 correspondem ao catálogo de boosts do jogo; 0 = nenhum.">
              {selectField("perk_id", meta.perks)}
            </Field>
          </>
        ) : null}

        {tab === "skills" ? (
          <div className="space-y-3">
            {skills.map((s) => (
              <div key={s.key} className="grid grid-cols-[1fr_120px] items-center gap-3">
                <div>
                  <div className="text-sm font-medium text-slate-200">{s.label}</div>
                  <div className="text-[11px] text-slate-500">Escala 1–6</div>
                </div>
                <select className={selectCls} value={String(valueOf(s.key))} onChange={(e) => setField(s.key, Number(e.target.value))}>
                  {[1, 2, 3, 4, 5, 6].map((n) => (
                    <option key={n} value={String(n)}>
                      {n}
                    </option>
                  ))}
                </select>
              </div>
            ))}
            <div className="rounded-xl border border-ink-700/70 bg-ink-900/50 p-3 text-[11px] leading-relaxed text-slate-400">
              O overall exibido na tabela é a média arredondada (1–6) de Força, Contato, Luva, Braço e Velocidade —
              mesma regra do editor Python.
            </div>
          </div>
        ) : null}

        {tab === "pitch" ? (
          <div className="space-y-4">
            <div className="grid grid-cols-3 gap-2">
              <Field label="Lance 1">{selectField("pitch_type_1", meta.pitches)}</Field>
              <Field label="Lance 2">{selectField("pitch_type_2", meta.pitches)}</Field>
              <Field label="Lance 3">{selectField("pitch_type_3", meta.pitches)}</Field>
            </div>
            <div className="space-y-2.5">
              {pitching.map((s) => (
                <div key={s.key} className="grid grid-cols-[1fr_120px] items-center gap-3">
                  <div className="text-sm font-medium text-slate-200">{s.label}</div>
                  <select className={selectCls} value={String(valueOf(s.key))} onChange={(e) => setField(s.key, Number(e.target.value))}>
                    {[0, 1, 2, 3, 4, 5, 6].map((n) => (
                      <option key={n} value={String(n)}>
                        {n}
                      </option>
                    ))}
                  </select>
                </div>
              ))}
            </div>
            <p className="text-[11px] leading-relaxed text-slate-500">
              Slots de lance: 0 = vazio, 1–12 = Fastball, Curveball, Changeup, Slider, Sinker, Knuckleball, 2 Seam,
              Cutter, Splitter, Gyro, Fuego, Screwball (ordem do Criar Jogador).
            </p>
          </div>
        ) : null}

        {tab === "zones" ? <HotColdZones stats={zoneStats} /> : null}

        {tab === "appearance" ? (
          <>
            <div className="flex flex-wrap items-center gap-1">
              <button
                type="button"
                onClick={() => setAppTab("__all__")}
                className={cx(
                  "rounded-lg px-2.5 py-1 text-[11px] font-semibold transition",
                  appTab === "__all__" ? "bg-ink-600 text-slate-100" : "bg-ink-800/70 text-slate-400 hover:text-slate-200",
                )}
              >
                Todos
              </button>
              {appTabs.map((t) => (
                <button
                  key={t}
                  type="button"
                  onClick={() => setAppTab(t)}
                  className={cx(
                    "rounded-lg px-2.5 py-1 text-[11px] font-semibold transition",
                    appTab === t ? "bg-ink-600 text-slate-100" : "bg-ink-800/70 text-slate-400 hover:text-slate-200",
                  )}
                >
                  {t}
                </button>
              ))}
              <div className="relative ml-auto min-w-[140px] flex-1">
                <span className="pointer-events-none absolute left-2 top-1/2 -translate-y-1/2 text-slate-500">
                  <IconSearch className="h-3.5 w-3.5" />
                </span>
                <input
                  className="w-full rounded-lg border border-ink-600 bg-ink-900/80 py-1 pl-7 pr-2 text-[11px] text-slate-100 outline-none transition placeholder:text-slate-500 focus:border-accent-500 focus:ring-2 focus:ring-accent-500/20"
                  placeholder="Filtrar campos…"
                  aria-label="Filtrar campos de aparência"
                  value={appQuery}
                  onChange={(e) => setAppQuery(e.target.value)}
                />
              </div>
            </div>
            <div className="space-y-3">
              {appFieldList.map((f) => (
                <div key={f.key} className="grid grid-cols-[1fr_190px] items-center gap-3">
                  <div className="min-w-0">
                    <div className="truncate text-sm font-medium text-slate-200">{f.label}</div>
                    <div className="font-mono text-[10px] text-slate-500">
                      {appTab === "__all__" || appQ ? `${f.tab} · ` : ""}
                      {f.key} · faixa {f.low}–{f.high}
                    </div>
                  </div>
                  {f.catalog && f.options && f.options.length > 0 ? (
                    selectField(f.key, f.options)
                  ) : (
                    numericInput(f.key, f.low, f.high)
                  )}
                </div>
              ))}
              {appFieldList.length === 0 ? (
                <div className="rounded-xl border border-ink-700/70 bg-ink-900/50 px-3 py-4 text-center text-xs text-slate-500">
                  Nenhum campo de aparência corresponde ao filtro.
                </div>
              ) : null}
            </div>
            <p className="text-[11px] leading-relaxed text-slate-500">
              Campos sem catálogo textual usam entrada numérica dentro da faixa validada. O jogo espelha{" "}
              <code className="text-slate-300">turtleneck</code> e <code className="text-slate-300">shin_guard</code>:
              editar um atualiza o outro automaticamente. Aparência não altera o modelo 3D do elenco MLB.
            </p>
          </>
        ) : null}
      </div>

      <div className="flex items-center justify-between gap-3 border-t border-ink-700/70 bg-ink-900/70 px-5 py-3">
        <Button onClick={onDiscard} disabled={dirtyCount === 0 || saving}>
          Descartar
        </Button>
        <Button tone="primary" onClick={onSave} disabled={dirtyCount === 0 || saving} className="min-w-[150px]">
          {saving ? "Gravando…" : "Salvar alterações"}
        </Button>
      </div>
    </>
  );
}

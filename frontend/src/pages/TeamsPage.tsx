import { useMemo, useRef, useState } from "react";
import { EditorService } from "../../bindings/thebigs2editor/internal/services";
import type { SaveResult } from "../../bindings/thebigs2editor/internal/services/models";
import type { Team } from "../../bindings/thebigs2editor/internal/codec/models";
import { useListKeys } from "../hooks/useListKeys";
import { TableHeader, useTableControls, type TableColumn } from "../components/table";
import {
  Badge,
  Button,
  EmptyState,
  Field,
  confirmDiscard,
  cx,
  errorText,
  inputCls,
  normalize,
  selectCls,
} from "../components/ui";
import { IconSearch, IconShield } from "../components/icons";

const LEAGUES = [
  { value: 0, label: "AL — Liga Americana" },
  { value: 1, label: "NL — Liga Nacional" },
];
const DIVISIONS = [
  { value: 0, label: "Leste" },
  { value: 1, label: "Central" },
  { value: 2, label: "Oeste" },
];

function leagueName(v: number): string {
  return LEAGUES.find((l) => l.value === v)?.label.split(" — ")[0] ?? `?${v}`;
}
function divisionName(v: number): string {
  return DIVISIONS.find((d) => d.value === v)?.label ?? `?${v}`;
}

export function TeamsPage(props: {
  teams: Team[];
  onSaved: (result: SaveResult) => void;
  onToast: (kind: "ok" | "err", text: string) => void;
}) {
  const { teams, onSaved, onToast } = props;
  const [selected, setSelected] = useState<number | null>(null);
  const [draft, setDraft] = useState<Record<string, any>>({});
  const [saving, setSaving] = useState(false);
  const [query, setQuery] = useState("");
  const [leagueFilter, setLeagueFilter] = useState("all");
  const [divisionFilter, setDivisionFilter] = useState("all");

  const filtered = useMemo(() => {
    const q = normalize(query.trim());
    return teams.filter((t) => {
      if (leagueFilter !== "all" && String(t.league) !== leagueFilter) return false;
      if (divisionFilter !== "all" && String(t.division) !== divisionFilter) return false;
      if (q) {
        const hay = normalize(`${t.index} ${t.city} ${t.name} ${t.abbr1} ${t.abbr2} ${t.league} ${t.division}`);
        if (!hay.includes(q)) return false;
      }
      return true;
    });
  }, [teams, query, leagueFilter, divisionFilter]);

  const columns = useMemo<TableColumn<Team>[]>(
    () => [
      {
        key: "index",
        label: "#",
        value: (t) => t.index,
        filterValue: (t) => t.index,
        placeholder: "Índice…",
        headClassName: "px-4",
      },
      {
        key: "city",
        label: "Cidade",
        value: (t) => t.city,
        filterValue: (t) => `${t.city} ${t.name}`,
        placeholder: "Cidade…",
      },
      {
        key: "name",
        label: "Nome",
        value: (t) => t.name.replace(/\^+$/, ""),
        placeholder: "Nome…",
      },
      {
        key: "abbr",
        label: "Abbr",
        value: (t) => t.abbr1,
        filterValue: (t) => `${t.abbr1} ${t.abbr2}`,
        placeholder: "Abreviação…",
      },
      {
        key: "league",
        label: "Liga",
        value: (t) => leagueName(t.league),
        filterValue: (t) => `${t.league} ${leagueName(t.league)}`,
        placeholder: "Liga…",
      },
      {
        key: "division",
        label: "Divisão",
        value: (t) => t.division,
        filterValue: (t) => `${t.division} ${divisionName(t.division)}`,
        placeholder: "Divisão…",
        headClassName: "px-4",
      },
    ],
    [],
  );
  const table = useTableControls(filtered, columns);
  const visible = table.rows;

  const team = selected !== null ? teams.find((t) => t.index === selected) ?? null : null;

  const selectRow = (index: number) => {
    if (index === selected) return;
    if (Object.keys(draft).length > 0 && !confirmDiscard("Descartar as alterações não salvas deste time?")) return;
    setSelected(index);
    setDraft({});
  };

  const listRef = useRef<HTMLDivElement>(null);
  const selectedIndex = selected === null ? -1 : visible.findIndex((t) => t.index === selected);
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
    if (!team || Object.keys(draft).length === 0) return;
    setSaving(true);
    try {
      const result = await EditorService.SaveTeams([{ index: team.index, fields: draft }]);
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
              placeholder="Buscar por cidade, nome, abreviação ou índice…"
              value={query}
              onChange={(e) => setQuery(e.target.value)}
            />
          </div>
          <select className={selectCls + " w-auto"} value={leagueFilter} onChange={(e) => setLeagueFilter(e.target.value)}>
            <option value="all">Todas as ligas</option>
            {LEAGUES.map((l) => (
              <option key={l.value} value={String(l.value)}>
                {l.label}
              </option>
            ))}
          </select>
          <select className={selectCls + " w-auto"} value={divisionFilter} onChange={(e) => setDivisionFilter(e.target.value)}>
            <option value="all">Todas as divisões</option>
            {DIVISIONS.map((d) => (
              <option key={d.value} value={String(d.value)}>
                {d.label}
              </option>
            ))}
          </select>
          <Badge tone="info">
            {visible.length} / {teams.length}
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
              {visible.map((t, idx) => {
                const active = t.index === selected;
                return (
                  <tr
                    key={t.index}
                    data-list-index={idx}
                    onClick={() => selectRow(t.index)}
                    className={cx(
                      "cursor-pointer border-b border-ink-800/60 transition",
                      active ? "bg-accent-500/10 hover:bg-accent-500/15" : "hover:bg-ink-800/60",
                    )}
                  >
                    <td className="px-4 py-2 align-middle">
                      <div className="flex items-center gap-2">
                        <span className="flex h-7 w-7 shrink-0 items-center justify-center rounded-lg bg-ink-800 text-slate-400">
                          <IconShield className="h-4 w-4" />
                        </span>
                        <span className="font-semibold tabular-nums text-slate-300">{t.index}</span>
                      </div>
                    </td>
                    <td className="px-2 py-2 font-medium text-slate-100">{t.city}</td>
                    <td className="px-2 py-2 text-slate-200">{t.name.replace(/\^+$/, "")}</td>
                    <td className="px-2 py-2">
                      <span className="rounded-md bg-ink-800 px-1.5 py-0.5 font-mono text-[11px] font-bold uppercase text-slate-200">
                        {t.abbr1}
                      </span>
                    </td>
                    <td className="px-2 py-2 text-xs text-slate-400" title={leagueName(t.league)}>
                      {leagueName(t.league)}
                    </td>
                    <td className="px-4 py-2 text-xs text-slate-400" title={divisionName(t.division)}>
                      {divisionName(t.division)}
                    </td>
                  </tr>
                );
              })}
            </tbody>
          </table>
          {visible.length === 0 ? (
            <EmptyState title="Nenhum time encontrado">Ajuste a busca, os filtros de liga/divisão ou os filtros por coluna.</EmptyState>
          ) : null}
        </div>
      </div>

      <aside className="flex w-[420px] shrink-0 flex-col border-l border-ink-700/80 bg-ink-900/50">
        {team ? (
          <TeamEditor
            key={team.index}
            team={team}
            draft={draft}
            setDraft={setDraft}
            saving={saving}
            onSave={save}
            onDiscard={() => setDraft({})}
          />
        ) : (
          <EmptyState title="Selecione um time">
            Edite cidade, nome, abreviações, liga e divisão. Os 40 índices de cor são preservados e exibidos
            somente para leitura. Toda gravação cria backup verificado de <code>teams.bcd</code>.
          </EmptyState>
        )}
      </aside>
    </div>
  );
}

function TeamEditor(props: {
  team: Team;
  draft: Record<string, any>;
  setDraft: React.Dispatch<React.SetStateAction<Record<string, any>>>;
  saving: boolean;
  onSave: () => void;
  onDiscard: () => void;
}) {
  const { team, draft, setDraft, saving, onSave, onDiscard } = props;
  const record = team as unknown as Record<string, any>;
  const valueOf = (key: string): any => (key in draft ? draft[key] : record[key]);
  const setField = (key: string, value: any) => {
    setDraft((prev) => {
      const next = { ...prev };
      if (value === record[key]) delete next[key];
      else next[key] = value;
      return next;
    });
  };
  const dirtyCount = Object.keys(draft).length;

  return (
    <>
      <div className="border-b border-ink-700/70 px-5 py-4">
        <div className="flex items-start justify-between gap-3">
          <div className="min-w-0">
            <div className="truncate text-lg font-bold text-slate-100">
              {team.city} {team.name.replace(/\^+$/, "")}
            </div>
            <div className="mt-0.5 flex flex-wrap items-center gap-1.5 text-[11px] text-slate-400">
              <span className="font-mono">Time #{team.index}</span>
              <span className="text-slate-600">·</span>
              <span className="font-mono">{team.abbr1}</span>
              <span className="text-slate-600">·</span>
              <span>
                {team.league === 0 ? "AL" : team.league === 1 ? "NL" : `Liga ${team.league}`}
              </span>
            </div>
          </div>
          {dirtyCount > 0 ? (
            <Badge tone="warn">
              {dirtyCount} {dirtyCount > 1 ? "alterados" : "alterado"}
            </Badge>
          ) : (
            <Badge tone="ok">Sem alterações</Badge>
          )}
        </div>
      </div>

      <div className="min-h-0 flex-1 space-y-4 overflow-y-auto px-5 py-4">
        <div className="space-y-3">
          <Field label="Cidade" hint="ASCII, até 31 caracteres.">
            <input className={inputCls} value={String(valueOf("city"))} onChange={(e) => setField("city", e.target.value)} />
          </Field>
          <Field label="Nome" hint="ASCII, até 31 caracteres. O terminador ^ no final é parte do campo gravado.">
            <input className={inputCls} value={String(valueOf("name"))} onChange={(e) => setField("name", e.target.value)} />
          </Field>
          <div className="grid grid-cols-2 gap-3">
            <Field label="Abreviação 1" hint="Até 3 caracteres.">
              <input className={inputCls} value={String(valueOf("abbr1"))} onChange={(e) => setField("abbr1", e.target.value)} />
            </Field>
            <Field label="Abreviação 2" hint="Até 3 caracteres.">
              <input className={inputCls} value={String(valueOf("abbr2"))} onChange={(e) => setField("abbr2", e.target.value)} />
            </Field>
          </div>
          <div className="grid grid-cols-2 gap-3">
            <Field label="Liga (BE32)">
              <select className={selectCls} value={String(valueOf("league"))} onChange={(e) => setField("league", Number(e.target.value))}>
                {LEAGUES.map((l) => (
                  <option key={l.value} value={String(l.value)}>
                    {l.label}
                  </option>
                ))}
                {![0, 1].includes(Number(valueOf("league"))) ? (
                  <option value={String(valueOf("league"))}>{`Valor atual ${valueOf("league")}`}</option>
                ) : null}
              </select>
            </Field>
            <Field label="Divisão (BE32)">
              <select className={selectCls} value={String(valueOf("division"))} onChange={(e) => setField("division", Number(e.target.value))}>
                {DIVISIONS.map((d) => (
                  <option key={d.value} value={String(d.value)}>
                    {d.label}
                  </option>
                ))}
                {![0, 1, 2].includes(Number(valueOf("division"))) ? (
                  <option value={String(valueOf("division"))}>{`Valor atual ${valueOf("division")}`}</option>
                ) : null}
              </select>
            </Field>
          </div>
        </div>

        <div className="rounded-xl border border-ink-700/70 bg-ink-900/50 p-3">
          <div className="mb-2 flex items-center justify-between">
            <span className="text-[11px] font-semibold uppercase tracking-wider text-slate-400">Índices de cor (40× BE32)</span>
            <span className="text-[11px] text-slate-500">somente leitura</span>
          </div>
          <div className="grid grid-cols-8 gap-1">
            {(team.color_indices ?? []).map((c, i) => (
              <span
                key={i}
                title={`#${i}: ${c}`}
                className="rounded-md bg-ink-800 px-1 py-0.5 text-center font-mono text-[11px] tabular-nums text-slate-300"
              >
                {c}
              </span>
            ))}
          </div>
        </div>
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

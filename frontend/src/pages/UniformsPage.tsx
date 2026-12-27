import { useMemo, useRef, useState } from "react";
import { EditorService } from "../../bindings/thebigs2editor/internal/services";
import type { SaveResult } from "../../bindings/thebigs2editor/internal/services/models";
import type { Team, Uniform } from "../../bindings/thebigs2editor/internal/codec/models";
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
import { IconSearch, IconShirt } from "../components/icons";

const TYPE_LABEL: Record<string, string> = {
  Home: "Casa",
  Away: "Visitante",
  Alternate: "Alternativo",
  Alt: "Alternativo",
  Road: "Visitante",
};

function teamAbbr(u: Uniform): string {
  return `team_${Math.floor(u.index / 4)}`;
}

function teamFullName(team: Team | undefined): string {
  if (!team) return "";
  const city = (team.city ?? "").trim();
  const name = (team.name ?? "").replace(/\^+$/, "").trim();
  return `${city} ${name}`.trim();
}

function teamLabel(teams: Team[], index: number): string {
  const name = teamFullName(teams[index]);
  return name ? `${name} (team_${index})` : `Time ${index} (team_${index})`;
}

export function UniformsPage(props: {
  uniforms: Uniform[];
  teams: Team[];
  onSaved: (result: SaveResult) => void;
  onToast: (kind: "ok" | "err", text: string) => void;
}) {
  const { uniforms, teams, onSaved, onToast } = props;
  const [selected, setSelected] = useState<number | null>(null);
  const [draft, setDraft] = useState<Record<string, any>>({});
  const [saving, setSaving] = useState(false);
  const [query, setQuery] = useState("");
  const [teamFilter, setTeamFilter] = useState("all");

  const teamCount = Math.max(Math.ceil(uniforms.length / 4), teams.length);
  const filtered = useMemo(() => {
    const q = normalize(query.trim());
    return uniforms.filter((u) => {
      const teamIdx = Math.floor(u.index / 4);
      if (teamFilter !== "all" && teamIdx !== Number(teamFilter)) return false;
      if (q) {
        const hay = normalize(
          `${u.index} ${teamAbbr(u)} ${teamFullName(teams[teamIdx])} ${u.type_name} ${u.texture_name} ${u.texture_ref} ${u.style} ${(u.colors ?? []).join(" ")}`,
        );
        if (!hay.includes(q)) return false;
      }
      return true;
    });
  }, [uniforms, teams, query, teamFilter]);

  const columns = useMemo<TableColumn<Uniform>[]>(
    () => [
      {
        key: "index",
        label: "#",
        value: (u) => u.index,
        filterValue: (u) => u.index,
        placeholder: "Índice…",
        headClassName: "px-4",
      },
      {
        key: "team",
        label: "Time",
        value: (u) => teamFullName(teams[Math.floor(u.index / 4)]) || teamAbbr(u),
        filterValue: (u) => `${teamFullName(teams[Math.floor(u.index / 4)])} ${teamAbbr(u)}`,
        placeholder: "Time…",
      },
      {
        key: "type",
        label: "Tipo",
        value: (u) => u.type_name,
        filterValue: (u) => `${u.type_name} ${TYPE_LABEL[u.type_name] ?? ""}`,
        placeholder: "Tipo…",
      },
      {
        key: "texture",
        label: "Textura",
        value: (u) => u.texture_name,
        placeholder: "Textura…",
      },
      {
        key: "ref",
        label: "Referência",
        value: (u) => u.texture_ref,
        placeholder: "Referência…",
      },
      {
        key: "style",
        label: "Estilo",
        value: (u) => u.style,
        filterValue: (u) => `${u.style} ${(u.colors ?? []).join(" ")}`,
        placeholder: "Estilo/cor…",
        headClassName: "px-4",
      },
    ],
    [teams],
  );
  const table = useTableControls(filtered, columns);
  const visible = table.rows;

  const uniform = selected !== null ? uniforms.find((u) => u.index === selected) ?? null : null;

  const selectRow = (index: number) => {
    if (index === selected) return;
    if (Object.keys(draft).length > 0 && !confirmDiscard("Descartar as alterações não salvas deste uniforme?")) return;
    setSelected(index);
    setDraft({});
  };

  const listRef = useRef<HTMLDivElement>(null);
  const selectedIndex = selected === null ? -1 : visible.findIndex((u) => u.index === selected);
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
    if (!uniform || Object.keys(draft).length === 0) return;
    setSaving(true);
    try {
      const result = await EditorService.SaveUniforms([{ index: uniform.index, fields: draft }]);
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
              placeholder="Buscar por time, tipo, textura, referência, estilo ou cor…"
              value={query}
              onChange={(e) => setQuery(e.target.value)}
            />
          </div>
          <select className={selectCls + " w-auto min-w-[150px]"} value={teamFilter} onChange={(e) => setTeamFilter(e.target.value)}>
            <option value="all">Todos os times</option>
            {Array.from({ length: teamCount }, (_, i) => i).map((t) => (
              <option key={t} value={String(t)}>
                {teamLabel(teams, t)}
              </option>
            ))}
          </select>
          <Badge tone="info">
            {visible.length} / {uniforms.length}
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
              {visible.map((u, idx) => {
                const active = u.index === selected;
                return (
                  <tr
                    key={u.index}
                    data-list-index={idx}
                    onClick={() => selectRow(u.index)}
                    className={cx(
                      "cursor-pointer border-b border-ink-800/60 transition",
                      active ? "bg-accent-500/10 hover:bg-accent-500/15" : "hover:bg-ink-800/60",
                    )}
                  >
                    <td className="px-4 py-2 align-middle">
                      <div className="flex items-center gap-2">
                        <span className="flex h-7 w-7 shrink-0 items-center justify-center rounded-lg bg-ink-800 text-slate-400">
                          <IconShirt className="h-4 w-4" />
                        </span>
                        <span className="font-semibold tabular-nums text-slate-300">{u.index}</span>
                      </div>
                    </td>
                    <td className="px-2 py-2 align-middle">
                      {teamFullName(teams[Math.floor(u.index / 4)]) ? (
                        <div className="min-w-0">
                          <div className="max-w-[190px] truncate text-xs font-medium text-slate-200" title={teamLabel(teams, Math.floor(u.index / 4))}>
                            {teamFullName(teams[Math.floor(u.index / 4)])}
                          </div>
                          <div className="font-mono text-[10px] text-slate-500">{teamAbbr(u)}</div>
                        </div>
                      ) : (
                        <span className="font-mono text-xs text-slate-400">{teamAbbr(u)}</span>
                      )}
                    </td>
                    <td className="px-2 py-2 text-slate-200">
                      {u.type_name || <span className="italic text-slate-600">(vazio)</span>}
                      {TYPE_LABEL[u.type_name] ? <span className="ml-1 text-[11px] text-slate-500">{TYPE_LABEL[u.type_name]}</span> : null}
                    </td>
                    <td className="px-2 py-2 font-mono text-xs text-slate-300">{u.texture_name}</td>
                    <td className="px-2 py-2 font-mono text-xs text-slate-400">{u.texture_ref}</td>
                    <td className="px-4 py-2 align-middle">
                      <StyleBadge style={u.style} />
                    </td>
                  </tr>
                );
              })}
            </tbody>
          </table>
          {visible.length === 0 ? (
            <EmptyState title="Nenhum uniforme encontrado">Ajuste a busca, o filtro de time ou os filtros por coluna.</EmptyState>
          ) : null}
        </div>
      </div>

      <aside className="flex w-[420px] shrink-0 flex-col border-l border-ink-700/80 bg-ink-900/50">
        {uniform ? (
          <UniformEditor
            key={uniform.index}
            uniform={uniform}
            teamName={teamFullName(teams[Math.floor(uniform.index / 4)])}
            teamIdx={Math.floor(uniform.index / 4)}
            draft={draft}
            setDraft={setDraft}
            saving={saving}
            onSave={save}
            onDiscard={() => setDraft({})}
          />
        ) : (
          <EmptyState title="Selecione um uniforme">
            Edite nome do tipo, textura, referência, estilo, as 6 cores e os 12 valores de <code>pattern_data</code>.
            O índice do time é derivado de <code>índice / 4</code>. Gravação com backup verificado de{" "}
            <code>uniforms.bcd</code>.
          </EmptyState>
        )}
      </aside>
    </div>
  );
}

function StyleBadge(props: { style: string }) {
  const raw = props.style;
  if (!raw) return <span className="italic text-slate-600">(vazio)</span>;
  const codes = [...raw].map((ch) => ch.charCodeAt(0));
  const printable = codes.every((c) => c >= 32 && c <= 126);
  return (
    <span className="inline-flex items-center gap-1.5" title={`Bytes: ${codes.join(", ")}`}>
      <span className="rounded-md bg-ink-800 px-1.5 py-0.5 font-mono text-[11px] text-slate-200">
        {printable ? raw : `\\x${codes.map((c) => c.toString(16).padStart(2, "0")).join("\\x")}`}
      </span>
      <span className="font-mono text-[10px] text-slate-500">[{codes.join(",")}]</span>
    </span>
  );
}

function UniformEditor(props: {
  uniform: Uniform;
  teamName: string;
  teamIdx: number;
  draft: Record<string, any>;
  setDraft: React.Dispatch<React.SetStateAction<Record<string, any>>>;
  saving: boolean;
  onSave: () => void;
  onDiscard: () => void;
}) {
  const { uniform, teamName, teamIdx, draft, setDraft, saving, onSave, onDiscard } = props;
  const record = uniform as unknown as Record<string, any>;
  const valueOf = (key: string): any => (key in draft ? draft[key] : record[key]);
  const setField = (key: string, value: any) => {
    setDraft((prev) => {
      const next = { ...prev };
      if (JSON.stringify(value) === JSON.stringify(record[key])) delete next[key];
      else next[key] = value;
      return next;
    });
  };

  const colors: string[] = Array.isArray(valueOf("colors")) ? [...valueOf("colors")] : ["", "", "", "", "", ""];
  const pattern: number[] = Array.isArray(valueOf("pattern_data")) ? [...valueOf("pattern_data")] : [];
  const setColor = (i: number, v: string) => {
    const next = [...colors];
    next[i] = v;
    setField("colors", next);
  };
  const setPattern = (i: number, v: number) => {
    const next = [...pattern];
    next[i] = Number.isFinite(v) ? Math.trunc(v) : 0;
    setField("pattern_data", next);
  };

  const dirtyCount = Object.keys(draft).length;

  return (
    <>
      <div className="border-b border-ink-700/70 px-5 py-4">
        <div className="flex items-start justify-between gap-3">
          <div className="min-w-0">
            <div className="truncate text-lg font-bold text-slate-100">
              {uniform.type_name || "Uniforme"} · {uniform.texture_name}
            </div>
            <div className="mt-0.5 flex flex-wrap items-center gap-1.5 text-[11px] text-slate-400">
              <span className="font-mono">Uniforme #{uniform.index}</span>
              <span className="text-slate-600">·</span>
              <span className="font-medium text-slate-300" title={`team_${teamIdx}`}>
                {teamName || `team_${teamIdx}`}
              </span>
              <span className="font-mono text-slate-500">(team_{teamIdx})</span>
              <span className="text-slate-600">·</span>
              <span className="font-mono">{uniform.texture_ref}</span>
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
        <div className="grid grid-cols-2 gap-3">
          <Field label="Nome do tipo" hint="ASCII, até 9 caracteres.">
            <input className={inputCls} value={String(valueOf("type_name"))} onChange={(e) => setField("type_name", e.target.value)} />
          </Field>
          <Field label="Referência" hint="ASCII, até 9 caracteres.">
            <input className={inputCls} value={String(valueOf("texture_ref"))} onChange={(e) => setField("texture_ref", e.target.value)} />
          </Field>
        </div>
        <div className="grid grid-cols-2 gap-3">
          <Field label="Textura" hint="ASCII, até 9 caracteres.">
            <input className={inputCls} value={String(valueOf("texture_name"))} onChange={(e) => setField("texture_name", e.target.value)} />
          </Field>
          <Field label="Estilo" hint={`ASCII, até 7 caracteres. Bytes atuais: ${
            [...uniform.style].map((ch) => ch.charCodeAt(0)).join(", ") || "(vazio)"
          }`}>
            <input
              className={inputCls + " font-mono"}
              value={String(valueOf("style"))}
              onChange={(e) => setField("style", e.target.value)}
            />
          </Field>
        </div>

        <div className="rounded-xl border border-ink-700/70 bg-ink-900/50 p-3">
          <div className="mb-2 text-[11px] font-semibold uppercase tracking-wider text-slate-400">Cores (6× 8 bytes)</div>
          <div className="grid grid-cols-2 gap-2">
            {colors.map((c, i) => (
              <label key={i} className="flex items-center gap-2">
                <span className="w-12 text-[11px] tabular-nums text-slate-500">cor {i}</span>
                <input
                  className={inputCls + " px-2 py-1 font-mono text-xs"}
                  maxLength={7}
                  value={c}
                  placeholder="(vazio)"
                  onChange={(e) => setColor(i, e.target.value)}
                />
              </label>
            ))}
          </div>
        </div>

        <div className="rounded-xl border border-ink-700/70 bg-ink-900/50 p-3">
          <div className="mb-2 text-[11px] font-semibold uppercase tracking-wider text-slate-400">pattern_data (12× LE32)</div>
          <div className="grid grid-cols-3 gap-2">
            {pattern.map((v, i) => (
              <label key={i} className="flex items-center gap-1.5">
                <span className="w-5 text-right text-[11px] tabular-nums text-slate-500">{i}</span>
                <input
                  type="number"
                  className={inputCls + " px-2 py-1 text-xs tabular-nums"}
                  value={Number.isFinite(v) ? v : 0}
                  onChange={(e) => setPattern(i, e.target.valueAsNumber)}
                />
              </label>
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

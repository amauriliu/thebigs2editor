import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { EditorService } from "../../bindings/thebigs2editor/internal/services";
import type { SaveResult, SwapEdit, TeamRoster } from "../../bindings/thebigs2editor/internal/services/models";
import type { Player, RosterPreset, RosterPresetEdit, Team } from "../../bindings/thebigs2editor/internal/codec/models";
import {
  Badge,
  Button,
  EmptyState,
  Field,
  POS_SHORT,
  confirmDiscard,
  cx,
  errorText,
  inputCls,
  normalize,
  ratingColor,
  selectCls,
} from "../components/ui";
import { IconGrip, IconList, IconSearch } from "../components/icons";
import { useListKeys } from "../hooks/useListKeys";
import { TableHeader, useTableControls, type TableColumn } from "../components/table";

function slotLabel(slot: number): string {
  if (slot < 18) return `Titular ${slot + 1}`;
  return `Reserva ${slot - 17}`;
}

type RosterGroupKey = "mlb" | "extras" | "legends";

function rosterGroup(r: TeamRoster): RosterGroupKey {
  if (r.group === "mlb" || r.group === "extras" || r.group === "legends") return r.group;
  if (r.block < 30) return "mlb";
  if (r.block >= 44) return "legends";
  return "extras";
}

const GROUP_HEADINGS: Array<{ key: RosterGroupKey; label: string }> = [
  { key: "mlb", label: "MLB — 30 times" },
  { key: "extras", label: "Extras e outras ligas — 14 times" },
  { key: "legends", label: "Lendas / sem time atual — 1 elenco" },
];

function presetTypeInfo(index: number): { dh: boolean; hand: "LHP" | "RHP"; title: string; short: string; hint: string } {
  switch (index) {
    case 0:
      return {
        dh: true,
        hand: "LHP",
        title: "Com DH · contra arremessador canhoto (LHP)",
        short: "DH / LHP",
        hint: "9 rebatedores titulares (DH) + arremessador inicial; a ordem de rebatida usa os mesmos 9 rebatedores.",
      };
    case 1:
      return {
        dh: true,
        hand: "RHP",
        title: "Com DH · contra arremessador destro (RHP)",
        short: "DH / RHP",
        hint: "9 rebatedores titulares (DH) + arremessador inicial; a ordem de rebatida usa os mesmos 9 rebatedores.",
      };
    case 2:
      return {
        dh: false,
        hand: "LHP",
        title: "Sem DH · contra arremessador canhoto (LHP)",
        short: "Sem DH / LHP",
        hint: "8 rebatedores titulares + arremessador inicial; o arremessador rebate na 9ª posição da ordem.",
      };
    default:
      return {
        dh: false,
        hand: "RHP",
        title: "Sem DH · contra arremessador destro (RHP)",
        short: "Sem DH / RHP",
        hint: "8 rebatedores titulares + arremessador inicial; o arremessador rebate na 9ª posição da ordem.",
      };
  }
}

function teamSubtitle(block: number, team: Team | undefined): string {
  if (block < 30) {
    const league = team ? (team.league === 0 ? "AL" : team.league === 1 ? "NL" : `Liga ${team.league}`) : "";
    if (team && team.division <= 2) {
      const div = ["Leste", "Central", "Oeste"][team.division];
      return `Bloco ${block} · MLB ${league} · Divisão ${div}`;
    }
    return `Bloco ${block} · MLB ${league}`;
  }
  if (block === 44) return "Bloco 44 · elenco de lendas (sem registro de time em teams.bcd)";
  return `Bloco ${block} · elenco extra / outra liga (registro ${block} de teams.bcd)`;
}

export function RostersPage(props: {
  rosters: TeamRoster[];
  players: Player[];
  teams: Team[];
  onSaved: (result: SaveResult) => void;
  onToast: (kind: "ok" | "err", text: string) => void;
  onOpenPlayer: (index: number) => void;
}) {
  const { rosters, players, teams, onSaved, onToast, onOpenPlayer } = props;
  const [selectedBlock, setSelectedBlock] = useState<number>(rosters[0]?.block ?? 0);
  const [query, setQuery] = useState("");
  const [teamQuery, setTeamQuery] = useState("");
  const [teamFilter, setTeamFilter] = useState("all");
  const [drag, setDrag] = useState<{ kind: "order" | "lineup"; index: number } | null>(null);
  const [dragOver, setDragOver] = useState<string>("");
  const [tradeOpen, setTradeOpen] = useState(false);
  const [presetsOpen, setPresetsOpen] = useState(false);
  const [presetIndex, setPresetIndex] = useState(0);
  const [presetPending, setPresetPending] = useState<Record<string, RosterPresetEdit>>({});
  const [savingPresets, setSavingPresets] = useState(false);

  const [swapTeamB, setSwapTeamB] = useState<string>("");
  const [swapPlayerA, setSwapPlayerA] = useState<number | "">("");
  const [swapPlayerB, setSwapPlayerB] = useState<number | "">("");
  const [pending, setPending] = useState<SwapEdit[]>([]);
  const [saving, setSaving] = useState(false);
  const sidebarRef = useRef<HTMLDivElement>(null);

  // Garante um bloco válido quando a lista é recarregada.
  useEffect(() => {
    if (rosters.length === 0) return;
    if (!rosters.some((r) => r.block === selectedBlock)) {
      setSelectedBlock(rosters[0].block);
    }
  }, [rosters, selectedBlock]);

  const byIndex = useMemo(() => {
    const map = new Map<number, Player>();
    for (const p of players) map.set(p.index, p);
    return map;
  }, [players]);
  const byPID = useMemo(() => {
    const map = new Map<number, Player>();
    for (const p of players) map.set(p.pid, p);
    return map;
  }, [players]);
  const teamByIndex = useMemo(() => {
    const map = new Map<number, Team>();
    for (const t of teams) map.set(t.index, t);
    return map;
  }, [teams]);

  const activeTeam = rosters.find((r) => r.block === selectedBlock) ?? null;
  const isMLB = activeTeam ? rosterGroup(activeTeam) === "mlb" : false;
  const mlbRosters = useMemo(() => rosters.filter((r) => rosterGroup(r) === "mlb"), [rosters]);

  // Mantém o time de destino das trocas em um time MLB diferente do selecionado.
  useEffect(() => {
    if (!activeTeam || !isMLB) return;
    const candidates = mlbRosters.filter((r) => r.team !== activeTeam.team);
    if (!candidates.some((r) => r.team === swapTeamB)) {
      setSwapTeamB(candidates[0]?.team ?? "");
      setSwapPlayerB("");
    }
  }, [activeTeam, isMLB, mlbRosters, swapTeamB]);

  const teamB = mlbRosters.find((r) => r.team === swapTeamB) ?? null;

  const changeBlock = useCallback((block: number) => {
    setSelectedBlock((cur) => (cur === block ? cur : block));
  }, []);

  // Ao trocar de bloco, limpa os seletores e a busca do elenco anterior.
  useEffect(() => {
    setSwapPlayerA("");
    setSwapPlayerB("");
    setQuery("");
  }, [selectedBlock]);

  // Lista lateral filtrada por time (busca + caixa suspensa); a navegação por
  // setas percorre exatamente os itens visíveis.
  const filteredRosters = useMemo(() => {
    const q = normalize(teamQuery.trim());
    return rosters.filter((r) => {
      if (teamFilter !== "all" && String(r.block) !== teamFilter) return false;
      if (!q) return true;
      const group = rosterGroup(r) === "mlb" ? "mlb 30 times" : rosterGroup(r) === "legends" ? "lendas" : "extras outras ligas";
      return normalize(`${r.block} ${r.team} ${group}`).includes(q);
    });
  }, [rosters, teamQuery, teamFilter]);

  const filteredActiveIndex = activeTeam ? filteredRosters.findIndex((r) => r.block === activeTeam.block) : -1;

  useListKeys({
    count: filteredRosters.length,
    active: filteredActiveIndex,
    onSelect: (i) => {
      const next = filteredRosters[i];
      if (next) changeBlock(next.block);
    },
    containerRef: sidebarRef,
  });

  const rows = useMemo(() => {
    if (!activeTeam) return [];
    const q = normalize(query.trim());
    return (activeTeam.entries ?? [])
      .map((e) => ({ entry: e, player: byIndex.get(e.index) }))
      .filter(({ entry, player }) => {
        if (!q) return true;
        const name = player ? `${player.first_name} ${player.last_name}` : "";
        const hay = normalize(`${slotLabel(entry.slot)} ${entry.index} ${name} ${player?.number ?? ""} ${player?.pid ?? ""}`);
        return hay.includes(q);
      });
  }, [activeTeam, byIndex, query]);

  const rosterColumns = useMemo(
    () =>
      [
        {
          key: "slot",
          label: "Vaga",
          value: (row: (typeof rows)[number]) => slotLabel(row.entry.slot),
          sortValue: (row: (typeof rows)[number]) => row.entry.slot,
          filterValue: (row: (typeof rows)[number]) => `${slotLabel(row.entry.slot)} ${row.entry.slot} ${row.entry.slot < 18 ? "titular" : "reserva"}`,
          placeholder: "Titular/reserva…",
          headClassName: "px-4",
        },
        {
          key: "player",
          label: "Jogador",
          value: (row: (typeof rows)[number]) =>
            row.player ? `${row.player.first_name} ${row.player.last_name}` : `#${row.entry.index}`,
          filterValue: (row: (typeof rows)[number]) =>
            row.player
              ? `${row.player.first_name} ${row.player.last_name} ${POS_SHORT[row.player.position] ?? ""} ${row.player.number}`
              : `#${row.entry.index}`,
          placeholder: "Nome/pos/nº…",
        },
        {
          key: "ids",
          label: "Índice / PID",
          value: (row: (typeof rows)[number]) => row.entry.index,
          filterValue: (row: (typeof rows)[number]) => `${row.entry.index} ${row.player?.pid ?? ""}`,
          placeholder: "Índice/PID…",
        },
        {
          key: "skills",
          label: "For · Con · Luv · Bra · Vel",
          value: (row: (typeof rows)[number]) =>
            row.player ? row.player.power + row.player.contact + row.player.glove + row.player.arm + row.player.speed : 0,
          filterValue: (row: (typeof rows)[number]) =>
            row.player
              ? `${row.player.power} ${row.player.contact} ${row.player.glove} ${row.player.arm} ${row.player.speed}`
              : "",
          title: "Força, Contato, Luva, Braço, Velocidade — clique para ordenar pela soma",
          placeholder: "Ex.: 6 5…",
        },
        {
          key: "actions",
          label: "Ações",
          value: () => "",
          sortable: false,
          filterable: false,
          headClassName: "text-right px-4",
        },
      ] as TableColumn<(typeof rows)[number]>[],
    [rows],
  );
  const rosterTable = useTableControls(rows, rosterColumns);
  const visibleRows = rosterTable.rows;

  // Jogadores do elenco atual (18) separados por papel para os presets.
  const rosterPlayers = useMemo(() => {
    if (!activeTeam) return [];
    const seen = new Set<number>();
    const list: Player[] = [];
    for (const e of activeTeam.entries ?? []) {
      const p = byIndex.get(e.index);
      if (p && !seen.has(p.pid)) {
        seen.add(p.pid);
        list.push(p);
      }
    }
    return list;
  }, [activeTeam, byIndex]);
  const spPlayers = useMemo(() => rosterPlayers.filter((p) => p.role === 1), [rosterPlayers]);
  const batterPlayers = useMemo(() => rosterPlayers.filter((p) => p.role === 0), [rosterPlayers]);
  const playerName = useCallback(
    (pid: number) => {
      if (!pid) return "—";
      const p = byPID.get(pid);
      return p ? `${p.first_name} ${p.last_name}` : `PID ${pid}`;
    },
    [byPID],
  );

  // ------------------------------------------------------------- escalações
  const pendingPresetCount = Object.keys(presetPending).length;
  const activePreset: RosterPreset | null =
    activeTeam && presetsOpen ? (activeTeam.presets ?? []).find((p) => p.index === presetIndex) ?? null : null;
  const activePresetKey = activeTeam ? `${activeTeam.block}:${presetIndex}` : "";
  const activePresetEdit = activePresetKey ? presetPending[activePresetKey] ?? null : null;
  const presetInfo = presetTypeInfo(presetIndex);
  const draftLineup = activePresetEdit?.lineup ?? activePreset?.lineup ?? [];
  const draftOrder = activePresetEdit?.battingOrder ?? activePreset?.battingOrder ?? [];
  const lineupBattersCount = presetInfo.dh ? 9 : 8;

  const updatePresetDraft = useCallback(
    (mutate: (lineup: number[], order: number[]) => void) => {
      if (!activeTeam || !activePreset) return;
      const key = `${activeTeam.block}:${presetIndex}`;
      const base = presetPending[key];
      const lineage = [...(base?.lineup ?? activePreset.lineup ?? [])];
      const order = [...(base?.battingOrder ?? activePreset.battingOrder ?? [])];
      mutate(lineage, order);
      setPresetPending((prev) => ({
        ...prev,
        [key]: { block: activeTeam.block, preset: presetIndex, lineup: lineage, battingOrder: order },
      }));
    },
    [activeTeam, activePreset, presetIndex, presetPending],
  );

  const resetPresetDraft = useCallback(() => {
    if (!activeTeam) return;
    const key = `${activeTeam.block}:${presetIndex}`;
    if (!(key in presetPending)) return;
    if (!confirmDiscard("Descartar as alterações não salvas deste preset?")) return;
    setPresetPending((prev) => {
      if (!(key in prev)) return prev;
      const next = { ...prev };
      delete next[key];
      return next;
    });
  }, [activeTeam, presetIndex, presetPending]);

  const savePresets = async () => {
    const edits = Object.values(presetPending);
    if (edits.length === 0 || savingPresets) return;
    setSavingPresets(true);
    try {
      const result = await EditorService.SaveRosterPresets(edits);
      setPresetPending({});
      onSaved(result);
    } catch (err) {
      onToast("err", `Erro ao salvar escalações: ${errorText(err)}`);
    } finally {
      setSavingPresets(false);
    }
  };

  // ------------------------------------------------------------------ trocas
  const pendingLabel = (sw: SwapEdit): string => {
    const a = byIndex.get(sw.playerA);
    const b = byIndex.get(sw.playerB);
    return `${a ? `${a.first_name} ${a.last_name}` : `#${sw.playerA}`} (${sw.teamA}) ⇄ ${
      b ? `${b.first_name} ${b.last_name}` : `#${sw.playerB}`
    } (${sw.teamB})`;
  };

  const addSwap = () => {
    if (!activeTeam || swapPlayerA === "" || swapPlayerB === "") return;
    if (swapTeamB === activeTeam.team) {
      onToast("err", "Origem e destino não podem ser o mesmo time.");
      return;
    }
    const used = new Set<number>();
    for (const s of pending) {
      used.add(s.playerA);
      used.add(s.playerB);
    }
    if (used.has(Number(swapPlayerA)) || used.has(Number(swapPlayerB))) {
      onToast("err", "Um jogador aparece em mais de uma troca agendada.");
      return;
    }
    setPending((prev) => [
      ...prev,
      { playerA: Number(swapPlayerA), teamA: activeTeam.team, teamB: swapTeamB, playerB: Number(swapPlayerB) },
    ]);
    setSwapPlayerA("");
    setSwapPlayerB("");
  };

  const saveSwaps = async () => {
    if (pending.length === 0) return;
    setSaving(true);
    try {
      const result = await EditorService.SaveRosterSwaps(pending);
      setPending([]);
      setSwapPlayerA("");
      setSwapPlayerB("");
      onSaved(result);
    } catch (err) {
      onToast("err", errorText(err));
    } finally {
      setSaving(false);
    }
  };

  const renderPlayerCell = (player: Player | undefined, index: number) => {
    if (!player) {
      return (
        <span className="text-slate-500">
          #{index} <span className="text-[11px]">(não encontrado no players.bcd)</span>
        </span>
      );
    }
    return (
      <div className="flex min-w-0 items-center gap-2">
        <span className="truncate font-medium text-slate-100">
          {player.first_name} {player.last_name}
        </span>
        <span className="rounded-md bg-ink-800 px-1.5 py-0.5 text-[10px] font-bold text-slate-300">
          {POS_SHORT[player.position] ?? player.position}
        </span>
        <span className="text-[11px] tabular-nums text-slate-500">#{player.number}</span>
      </div>
    );
  };

  // ------------------------------------------------------------- aba escalações
  const renderPresetEditor = () => {
    if (!activeTeam || !activePreset) return null;
    const usedLineup = new Set<number>();
    for (let i = 1; i < draftLineup.length; i++) {
      if (draftLineup[i]) usedLineup.add(draftLineup[i]);
    }
    const orderBatters = draftLineup.slice(1, 1 + lineupBattersCount);
    const usedOrder = new Set<number>();
    for (let i = 1; i < draftOrder.length; i++) {
      if (draftOrder[i]) usedOrder.add(draftOrder[i]);
    }
    const anomaly =
      !presetInfo.dh && (draftLineup[9] !== 0 || draftOrder.slice(1, 9).some((pid) => !pid));
    const battersInOrder = new Set(draftOrder.slice(1, 9));
    const missingFromOrder =
      !presetInfo.dh ? draftLineup.slice(1, 9).filter((pid) => pid && !battersInOrder.has(pid)) : [];

    const dragKey = (kind: "order" | "lineup", index: number) => `${kind}:${index}`;
    const resetDrag = () => {
      setDrag(null);
      setDragOver("");
    };
    const startDrag = (e: React.DragEvent, kind: "order" | "lineup", index: number) => {
      e.stopPropagation();
      e.dataTransfer.effectAllowed = "move";
      e.dataTransfer.setData("text/plain", dragKey(kind, index));
      setDrag({ kind, index });
    };
    const overTarget = (e: React.DragEvent, kind: "order" | "lineup", index: number) => {
      if (!drag || drag.kind !== kind) return;
      e.preventDefault();
      e.dataTransfer.dropEffect = "move";
      const key = dragKey(kind, index);
      if (dragOver !== key) setDragOver(key);
    };
    const dropOrder = (e: React.DragEvent, pos: number) => {
      if (!drag || drag.kind !== "order") return;
      e.preventDefault();
      const from = drag.index;
      resetDrag();
      if (from === pos) return;
      updatePresetDraft((_lineup, order) => {
        const tmp = order[from];
        order[from] = order[pos];
        order[pos] = tmp;
      });
    };
    const dropLineup = (e: React.DragEvent, slot: number) => {
      if (!drag || drag.kind !== "lineup") return;
      e.preventDefault();
      const from = drag.index;
      resetDrag();
      if (from === slot) return;
      updatePresetDraft((lineup, order) => {
        const oldA = lineup[slot];
        const oldB = lineup[from];
        lineup[slot] = oldB;
        lineup[from] = oldA;
        // Mantém a ordem de rebatida apontando para os mesmos jogadores.
        for (let j = 1; j < order.length; j++) {
          if (order[j] === oldA) order[j] = oldB;
          else if (order[j] === oldB) order[j] = oldA;
        }
        if (!presetInfo.dh) order[9] = lineup[0];
      });
    };
    const grip = (kind: "order" | "lineup", index: number, title: string) => (
      <span
        draggable
        onDragStart={(e) => startDrag(e, kind, index)}
        onDragEnd={resetDrag}
        title={title}
        className="flex h-6 w-4 shrink-0 cursor-grab items-center justify-center rounded text-slate-500 transition hover:bg-ink-700 hover:text-accent-300 active:cursor-grabbing"
        aria-label={title}
      >
        <IconGrip className="h-3.5 w-3.5" />
      </span>
    );

    return (
      <div className="space-y-3 border-b border-ink-700/70 bg-ink-850/60 px-4 py-4">
        <div className="flex flex-wrap items-center gap-2">
          <div className="text-xs font-semibold uppercase tracking-wider text-slate-300">Escalações padrão do bloco</div>
          <span className="text-[11px] text-slate-500">
            {activeTeam.team} · 4 presets de 112 B ({pendingPresetCount > 0 ? `${pendingPresetCount} alterado(s) aguardando salvar` : "sem alterações pendentes"})
          </span>
          <div className="ml-auto flex items-center gap-2">
            {pendingPresetCount > 0 ? (
              <Button
                tone="ghost"
                className="px-2 py-1 text-[11px]"
                disabled={savingPresets}
                onClick={() => {
                  if (confirmDiscard(`Descartar ${pendingPresetCount} escalação(ões) alterada(s) não salva(s)?`)) {
                    setPresetPending({});
                  }
                }}
              >
                Descartar todas
              </Button>
            ) : null}
            <Button
              tone="primary"
              className="px-3 py-1.5 text-xs"
              disabled={pendingPresetCount === 0 || savingPresets}
              onClick={() => void savePresets()}
              title="Gravar em rosters.bcd com backup verificado e validação"
            >
              {savingPresets ? "Gravando…" : `Salvar escalações${pendingPresetCount > 0 ? ` (${pendingPresetCount})` : ""}`}
            </Button>
          </div>
        </div>

        <div className="flex flex-wrap gap-2">
          {(activeTeam.presets ?? []).map((p) => {
            const info = presetTypeInfo(p.index);
            const key = `${activeTeam.block}:${p.index}`;
            const hasPending = Boolean(presetPending[key]);
            const selected = p.index === presetIndex;
            return (
              <button
                key={p.index}
                type="button"
                onClick={() => setPresetIndex(p.index)}
                className={cx(
                  "rounded-xl border px-3 py-2 text-left transition",
                  selected
                    ? "border-accent-500/60 bg-accent-500/15 text-accent-200"
                    : "border-ink-700/80 bg-ink-900/50 text-slate-300 hover:bg-ink-800/70",
                )}
              >
                <div className="flex items-center gap-2 text-xs font-semibold">
                  {info.short}
                  {hasPending ? <span className="h-1.5 w-1.5 rounded-full bg-amber-400" title="Alterações pendentes" /> : null}
                </div>
                <div className="mt-0.5 text-[10px] text-slate-500">{p.name || `preset ${p.index}`}</div>
              </button>
            );
          })}
        </div>

        <div className="rounded-xl border border-ink-700/70 bg-ink-900/50 p-3">
          <div className="flex flex-wrap items-center justify-between gap-2">
            <div>
              <div className="text-sm font-semibold text-slate-100">{presetInfo.title}</div>
              <div className="text-[11px] text-slate-500">{presetInfo.hint}</div>
            </div>
            <div className="flex items-center gap-2">
              {activePresetEdit ? <Badge tone="warn">não salvo</Badge> : <Badge tone="neutral">original</Badge>}
              <Button className="px-2 py-1 text-[11px]" disabled={!activePresetEdit} onClick={resetPresetDraft}>
                Restaurar preset
              </Button>
            </div>
          </div>

          {anomaly ? (
            <div className="mt-2 rounded-lg border border-amber-500/30 bg-amber-500/10 px-3 py-2 text-[11px] leading-relaxed text-amber-200">
              ⚠ Escalação original fora do padrão sem DH
              {draftLineup[9] !== 0 ? " (posição 9 dos titulares preenchida)" : ""}
              {missingFromOrder.length > 0 ? ` (rebatedor ausente na ordem: ${missingFromOrder.map(playerName).join(", ")})` : ""}
              . Escolha o jogador faltante na ordem de rebatida e salve para corrigir.
            </div>
          ) : null}

          <div className="mt-3 grid gap-3 lg:grid-cols-[220px_minmax(0,1fr)]">
            <div
              onDragOver={(e) => overTarget(e, "lineup", 0)}
              onDrop={(e) => dropLineup(e, 0)}
              className={cx(
                "rounded-xl p-1.5 transition",
                dragOver === "lineup:0" && drag ? "bg-accent-500/10 ring-2 ring-accent-500/60" : "",
              )}
            >
              <Field label="Arremessador inicial (SP)">
                <div className="flex items-center gap-1.5">
                  {grip("lineup", 0, "Arraste o SP para uma vaga de titular para trocar, ou arraste um titular para cá")}
                  <select
                    className={selectCls + " min-w-0 flex-1"}
                    value={String(draftLineup[0] ?? 0)}
                    onChange={(e) => {
                      const pid = Number(e.target.value);
                      updatePresetDraft((lineup, order) => {
                        lineup[0] = pid;
                        if (!presetInfo.dh) order[9] = pid;
                      });
                    }}
                  >
                    {spPlayers.length === 0 ? <option value="0">Nenhum SP no elenco</option> : null}
                    {spPlayers.map((p) => (
                      <option key={p.pid} value={String(p.pid)}>
                        {p.first_name} {p.last_name} (#{p.number})
                      </option>
                    ))}
                  </select>
                </div>
                <div className="mt-1 text-[10px] text-slate-500">
                  {presetInfo.dh
                    ? "Não entra na ordem de rebatida nos presets com DH."
                    : "Rebate na 9ª posição da ordem nos presets sem DH."}
                </div>
              </Field>
            </div>

            <div>
              <div className="mb-1 flex flex-wrap items-center gap-2 text-[10px] font-semibold uppercase tracking-wider text-slate-500">
                <span>Ordem de rebatida (1º ao {presetInfo.dh ? "9º" : "8º"} rebatedor)</span>
                <span className="font-normal normal-case tracking-normal text-slate-600">
                  arraste pelo ícone ⠿ para trocar duas posições
                </span>
              </div>
              <div className={cx("grid gap-1.5", presetInfo.dh ? "grid-cols-3 xl:grid-cols-3" : "grid-cols-2 xl:grid-cols-4")}>
                {Array.from({ length: lineupBattersCount }, (_, k) => k + 1).map((pos) => {
                  const cur = draftOrder[pos] ?? 0;
                  const key = dragKey("order", pos);
                  const dropOk = drag?.kind === "order";
                  return (
                    <div
                      key={pos}
                      onDragOver={(e) => overTarget(e, "order", pos)}
                      onDrop={(e) => dropOrder(e, pos)}
                      className={cx(
                        "flex items-center gap-1 rounded-lg border border-transparent p-0.5 transition",
                        dragOver === key && dropOk ? "border-accent-500/70 bg-accent-500/10" : "",
                        drag?.kind === "order" && drag.index === pos ? "opacity-50" : "",
                      )}
                    >
                      <span className="w-5 shrink-0 text-right text-[10px] font-bold tabular-nums text-slate-500">{pos}º</span>
                      {grip("order", pos, "Arraste para outra posição da ordem de rebatida")}
                      <select
                        className={selectCls + " min-w-0 flex-1 py-1 text-xs"}
                        value={String(cur)}
                        onChange={(e) => {
                          const pid = Number(e.target.value);
                          updatePresetDraft((_lineup, order) => {
                            order[pos] = pid;
                          });
                        }}
                      >
                        {cur === 0 ? <option value="0">— vazio (corrigir) —</option> : null}
                        {orderBatters.map((pid) => (
                          <option key={pid} value={String(pid)} disabled={pid !== cur && usedOrder.has(pid)}>
                            {playerName(pid)}
                          </option>
                        ))}
                      </select>
                    </div>
                  );
                })}
                {!presetInfo.dh ? (
                  <div
                    onDragOver={(e) => overTarget(e, "lineup", 0)}
                    onDrop={(e) => dropLineup(e, 0)}
                    className={cx(
                      "flex items-center gap-1 rounded-lg border border-transparent p-0.5 transition",
                      dragOver === "lineup:0" && drag?.kind === "lineup" ? "border-accent-500/70 bg-accent-500/10" : "",
                    )}
                  >
                    <span className="w-5 shrink-0 text-right text-[10px] font-bold tabular-nums text-slate-500">9º</span>
                    <div
                      className="min-w-0 flex-1 truncate rounded-lg border border-ink-700 bg-ink-800/50 px-2 py-1 text-xs text-slate-400"
                      title="O arremessador inicial rebate na 9ª posição quando não há DH — solte aqui um titular para trocar com o SP"
                    >
                      {playerName(draftLineup[0] ?? 0)} <span className="text-[10px] text-slate-600">(SP)</span>
                    </div>
                  </div>
                ) : null}
              </div>
            </div>
          </div>

          <div className="mt-3">
            <div className="mb-1 text-[10px] font-semibold uppercase tracking-wider text-slate-500">
              Titulares rebatedores ({lineupBattersCount} vagas{presetInfo.dh ? " + DH" : ""})
            </div>
            <div className={cx("grid gap-1.5", presetInfo.dh ? "grid-cols-3" : "grid-cols-2 xl:grid-cols-4")}>
              {Array.from({ length: lineupBattersCount }, (_, k) => k + 1).map((slot) => {
                const cur = draftLineup[slot] ?? 0;
                const key = dragKey("lineup", slot);
                return (
                  <div
                    key={slot}
                    onDragOver={(e) => overTarget(e, "lineup", slot)}
                    onDrop={(e) => dropLineup(e, slot)}
                    className={cx(
                      "flex items-center gap-1 rounded-lg border border-transparent p-0.5 transition",
                      dragOver === key && drag?.kind === "lineup" ? "border-accent-500/70 bg-accent-500/10" : "",
                      drag?.kind === "lineup" && drag.index === slot ? "opacity-50" : "",
                    )}
                  >
                    <span className="w-6 shrink-0 text-[10px] tabular-nums text-slate-500">
                      {slot === 9 ? "DH" : `T${slot}`}
                    </span>
                    {grip("lineup", slot, "Arraste para trocar dois titulares (ou com o SP)")}
                    <select
                      className={selectCls + " min-w-0 flex-1 py-1 text-xs"}
                      value={String(cur)}
                      onChange={(e) => {
                        const pid = Number(e.target.value);
                        updatePresetDraft((lineup, order) => {
                          const old = lineup[slot];
                          lineup[slot] = pid;
                          if (old && old !== pid) {
                            for (let j = 1; j < order.length; j++) {
                              if (order[j] === old) order[j] = pid;
                            }
                          }
                        });
                      }}
                    >
                      {cur === 0 ? <option value="0">— vazio —</option> : null}
                      {batterPlayers.map((p) => (
                        <option key={p.pid} value={String(p.pid)} disabled={p.pid !== cur && usedLineup.has(p.pid)}>
                          {p.first_name} {p.last_name} ({POS_SHORT[p.position] ?? p.position} #{p.number})
                        </option>
                      ))}
                    </select>
                  </div>
                );
              })}
            </div>
            <div className="mt-2 text-[10px] leading-relaxed text-slate-500">
              Alterar um titular substitui o mesmo jogador na ordem de rebatida; a ordem só oferece os titulares escolhidos.
              Você também pode <b className="text-slate-400">arrastar pelo ícone ⠿</b> para trocar titulares entre si, trocar
              o SP com um titular ou reordenar a ordem de rebatida — os selects continuam funcionando. A gravação altera
              apenas os PIDs dos presets modificados — nomes e demais bytes de{" "}
              <code className="font-mono text-slate-400">rosters.bcd</code> ficam intactos, com backup verificado.
            </div>
          </div>
        </div>
      </div>
    );
  };

  // ------------------------------------------------------------------- render
  return (
    <div className="flex h-full min-h-0">
      <aside className="flex w-[280px] shrink-0 flex-col border-r border-ink-700/80 bg-ink-900/50">
        <div className="flex items-center gap-2 border-b border-ink-700/70 px-4 py-3">
          <IconList className="h-4 w-4 text-accent-400" />
          <div className="text-sm font-semibold text-slate-100">Elencos</div>
          <Badge tone="neutral">{filteredRosters.length}/{rosters.length}</Badge>
          <span className="ml-auto text-[10px] text-slate-500" title="Use ↑ e ↓ para navegar na lista">
            ↑ ↓
          </span>
        </div>
        <div className="space-y-1.5 border-b border-ink-700/70 bg-ink-900/30 px-3 py-2.5">
          <div className="relative">
            <span className="pointer-events-none absolute left-2.5 top-1/2 -translate-y-1/2 text-slate-500">
              <IconSearch className="h-3.5 w-3.5" />
            </span>
            <input
              className={inputCls + " py-1.5 pl-8 text-xs"}
              placeholder="Pesquisar time, bloco ou grupo…"
              aria-label="Pesquisar elenco por time"
              value={teamQuery}
              onChange={(e) => setTeamQuery(e.target.value)}
              onKeyDown={(e) => {
                if (e.key === "Escape") setTeamQuery("");
              }}
            />
          </div>
          <div className="flex items-center gap-1.5">
            <select
              className={selectCls + " min-w-0 flex-1 py-1.5 text-xs"}
              value={teamFilter}
              onChange={(e) => setTeamFilter(e.target.value)}
              aria-label="Filtrar elencos por time"
              title="Caixa suspensa com os times"
            >
              <option value="all">Todos os times</option>
              {rosters.map((r) => (
                <option key={r.block} value={String(r.block)}>
                  {rosterGroup(r) === "legends" ? `Lendas — ${r.team}` : `${r.team} · bloco ${r.block}`}
                </option>
              ))}
            </select>
            {teamQuery || teamFilter !== "all" ? (
              <button
                type="button"
                onClick={() => {
                  setTeamQuery("");
                  setTeamFilter("all");
                }}
                className="shrink-0 rounded-lg border border-ink-600 px-2 py-1.5 text-[11px] font-semibold text-slate-300 hover:bg-ink-800"
                title="Limpar filtro de times"
              >
                Limpar
              </button>
            ) : null}
          </div>
        </div>
        <div ref={sidebarRef} className="min-h-0 flex-1 overflow-auto p-2">
          {filteredRosters.length === 0 ? (
            <div className="px-3 py-6 text-center text-xs leading-relaxed text-slate-500">
              Nenhum elenco corresponde a “{teamQuery || teamFilter}”.
            </div>
          ) : null}
          {GROUP_HEADINGS.map((g) => {
            const items = filteredRosters
              .map((r, idx) => ({ r, idx }))
              .filter(({ r }) => rosterGroup(r) === g.key);
            if (items.length === 0) return null;
            return (
              <div key={g.key} className="mb-2">
                <div className="px-2 pb-1 pt-2 text-[10px] font-semibold uppercase tracking-wider text-slate-500">
                  {g.label}
                </div>
                {items.map(({ r, idx }) => {
                  const active = r.block === selectedBlock;
                  return (
                    <button
                      key={r.block}
                      type="button"
                      data-list-index={idx}
                      onClick={() => changeBlock(r.block)}
                      title={`Bloco ${r.block} — ${r.team}`}
                      className={cx(
                        "flex w-full items-center justify-between gap-2 rounded-lg px-3 py-2 text-left text-sm transition",
                        active ? "bg-accent-500/15 font-semibold text-accent-300" : "text-slate-300 hover:bg-ink-800/70",
                      )}
                    >
                      <span className="flex min-w-0 items-center gap-2">
                        <span className="w-4 shrink-0 text-right text-[10px] tabular-nums text-slate-600">{r.block}</span>
                        <span className="truncate">{r.team}</span>
                      </span>
                      <span className="text-[11px] tabular-nums text-slate-500">{(r.entries ?? []).length}</span>
                    </button>
                  );
                })}
              </div>
            );
          })}
        </div>
      </aside>

      <div className="flex min-w-0 flex-1 flex-col">
        <div className="flex flex-wrap items-center gap-2 border-b border-ink-700/70 bg-ink-900/40 px-4 py-3">
          <div className="min-w-0">
            <div className="flex items-center gap-2">
              <div className="truncate text-base font-bold text-slate-100">{activeTeam?.team ?? "Elencos"}</div>
              {activeTeam ? (
                <Badge tone={isMLB ? "neutral" : "info"}>{isMLB ? "MLB" : rosterGroup(activeTeam) === "legends" ? "Lendas" : "Extra"}</Badge>
              ) : null}
            </div>
            <div className="truncate text-[11px] text-slate-500">
              {activeTeam
                ? `${teamSubtitle(activeTeam.block, teamByIndex.get(activeTeam.block))} · ${(activeTeam.entries ?? []).length} jogadores reconhecidos`
                : "Selecione um elenco"}
            </div>
          </div>
          <div className="relative ml-auto min-w-[200px] flex-1 max-w-sm">
            <span className="pointer-events-none absolute left-3 top-1/2 -translate-y-1/2 text-slate-500">
              <IconSearch className="h-4 w-4" />
            </span>
            <input
              className={inputCls + " pl-9"}
              placeholder="Filtrar por nome, número, PID ou vaga…"
              value={query}
              onChange={(e) => setQuery(e.target.value)}
            />
          </div>
          <Button
            tone={presetsOpen ? "primary" : "ghost"}
            onClick={() => setPresetsOpen((v) => !v)}
            title="Editar as 4 escalações padrão (lineup e rotação por LHP/RHP, com e sem DH)"
          >
            Escalações
            {pendingPresetCount > 0 ? <Badge tone="warn">{pendingPresetCount}</Badge> : null}
          </Button>
          <Button
            tone={tradeOpen ? "primary" : "ghost"}
            disabled={!isMLB}
            title={isMLB ? "Agendar trocas entre os 30 times MLB" : "Trocas disponíveis apenas para os 30 elencos MLB (blocos 0–29)"}
            onClick={() => setTradeOpen((v) => !v)}
          >
            Trocar jogadores
            {pending.length > 0 ? <Badge tone="warn">{pending.length}</Badge> : null}
          </Button>
        </div>

        {presetsOpen ? renderPresetEditor() : null}

        {!isMLB && activeTeam && !presetsOpen ? (
          <div className="border-b border-ink-700/50 bg-ink-900/25 px-4 py-1.5 text-[11px] text-slate-500">
            Elenco extra/outras ligas ou lendas: visualização do elenco e edição das escalações padrão; as trocas ficam
            restritas aos 30 times MLB.
          </div>
        ) : null}

        {tradeOpen && isMLB && activeTeam ? (
          <div className="border-b border-ink-700/70 bg-ink-850/60 px-4 py-4">
            <div className="grid gap-3 lg:grid-cols-[1fr_auto_1fr] lg:items-end">
              <div className="space-y-2 rounded-xl border border-ink-700/70 bg-ink-900/50 p-3">
                <div className="flex items-center justify-between">
                  <span className="text-xs font-semibold text-slate-200">Sai de {activeTeam.team}</span>
                  <Badge tone="neutral">Origem</Badge>
                </div>
                <Field label="Jogador de origem">
                  <select
                    className={selectCls}
                    value={swapPlayerA === "" ? "" : String(swapPlayerA)}
                    onChange={(e) => setSwapPlayerA(e.target.value === "" ? "" : Number(e.target.value))}
                  >
                    <option value="">Selecione um jogador…</option>
                    {(activeTeam.entries ?? []).map((e) => {
                      const p = byIndex.get(e.index);
                      return (
                        <option key={e.index} value={String(e.index)}>
                          {slotLabel(e.slot)} — {p ? `${p.first_name} ${p.last_name} (${POS_SHORT[p.position] ?? p.position} #${p.number})` : `#${e.index}`}
                        </option>
                      );
                    })}
                  </select>
                </Field>
              </div>

              <div className="hidden pb-3 text-center text-lg font-bold text-accent-400 lg:block">⇄</div>

              <div className="space-y-2 rounded-xl border border-ink-700/70 bg-ink-900/50 p-3">
                <div className="flex items-center justify-between">
                  <span className="text-xs font-semibold text-slate-200">Entra para {activeTeam.team}</span>
                  <Badge tone="neutral">Destino</Badge>
                </div>
                <Field label="Time de destino (30 MLB)">
                  <select
                    className={selectCls}
                    value={swapTeamB}
                    onChange={(e) => {
                      setSwapTeamB(e.target.value);
                      setSwapPlayerB("");
                    }}
                  >
                    {mlbRosters
                      .filter((r) => r.team !== activeTeam.team)
                      .map((r) => (
                        <option key={r.block} value={r.team}>
                          {r.team}
                        </option>
                      ))}
                  </select>
                </Field>
                <Field label="Jogador de destino">
                  <select
                    className={selectCls}
                    value={swapPlayerB === "" ? "" : String(swapPlayerB)}
                    onChange={(e) => setSwapPlayerB(e.target.value === "" ? "" : Number(e.target.value))}
                  >
                    <option value="">Selecione um jogador…</option>
                    {(teamB?.entries ?? []).map((e) => {
                      const p = byIndex.get(e.index);
                      return (
                        <option key={e.index} value={String(e.index)}>
                          {slotLabel(e.slot)} — {p ? `${p.first_name} ${p.last_name} (${POS_SHORT[p.position] ?? p.position} #${p.number})` : `#${e.index}`}
                        </option>
                      );
                    })}
                  </select>
                </Field>
              </div>
            </div>

            <div className="mt-3 flex flex-wrap items-center justify-between gap-2">
              <div className="text-[11px] text-slate-500">
                A troca substitui o PID do jogador em todas as vagas do bloco do time (18 ativas + extras + escalações
                padrão). Toda gravação cria backup verificado de <code className="text-slate-300">rosters.bcd</code>.
              </div>
              <Button
                onClick={addSwap}
                disabled={swapPlayerA === "" || swapPlayerB === "" || swapTeamB === activeTeam.team || swapTeamB === ""}
              >
                Agendar troca
              </Button>
            </div>

            {pending.length > 0 ? (
              <div className="mt-3 space-y-2 rounded-xl border border-accent-500/30 bg-accent-500/5 p-3">
                <div className="text-[11px] font-semibold uppercase tracking-wider text-accent-400">
                  Trocas agendadas ({pending.length})
                </div>
                {pending.map((sw) => (
                  <div key={`${sw.playerA}-${sw.playerB}`} className="flex items-center justify-between gap-2 text-xs text-slate-200">
                    <span className="min-w-0 truncate">{pendingLabel(sw)}</span>
                    <button
                      type="button"
                      className="shrink-0 rounded-md px-2 py-0.5 text-[11px] font-semibold text-rose-300 hover:bg-rose-500/10"
                      onClick={() => setPending((prev) => prev.filter((x) => x !== sw))}
                      disabled={saving}
                    >
                      Remover
                    </button>
                  </div>
                ))}
                <div className="flex justify-end pt-1">
                  <Button tone="primary" onClick={() => void saveSwaps()} disabled={saving}>
                    {saving ? "Gravando…" : `Salvar ${pending.length} troca${pending.length > 1 ? "s" : ""}`}
                  </Button>
                </div>
              </div>
            ) : null}
          </div>
        ) : null}

        <div className="min-h-0 flex-1 overflow-auto">
          {activeTeam ? (
            <table className="w-full border-separate border-spacing-0 text-sm">
              <TableHeader columns={rosterColumns} controls={rosterTable} />
              <tbody>
                {visibleRows.map(({ entry, player }) => (
                  <tr key={`${entry.slot}-${entry.index}`} className="border-b border-ink-800/60 transition hover:bg-ink-800/50">
                    <td className="px-4 py-2 align-middle">
                      <span
                        className={cx(
                          "inline-flex rounded-md px-2 py-0.5 text-[11px] font-semibold tabular-nums",
                          entry.slot < 18 ? "bg-accent-500/10 text-accent-300" : "bg-ink-800 text-slate-400",
                        )}
                      >
                        {slotLabel(entry.slot)}
                      </span>
                    </td>
                    <td className="max-w-[280px] px-2 py-2 align-middle">{renderPlayerCell(player, entry.index)}</td>
                    <td className="px-2 py-2 align-middle">
                      <div className="font-mono text-[11px] text-slate-400">
                        #{entry.index} · PID {player?.pid ?? "?"}
                      </div>
                    </td>
                    <td className="px-2 py-2 align-middle">
                      {player ? (
                        <div className="flex items-center gap-1.5 text-xs font-bold tabular-nums">
                          <span className={ratingColor(player.power)}>{player.power}</span>
                          <span className={ratingColor(player.contact)}>{player.contact}</span>
                          <span className={ratingColor(player.glove)}>{player.glove}</span>
                          <span className={ratingColor(player.arm)}>{player.arm}</span>
                          <span className={ratingColor(player.speed)}>{player.speed}</span>
                        </div>
                      ) : null}
                    </td>
                    <td className="px-4 py-2 text-right align-middle">
                      <Button onClick={() => onOpenPlayer(entry.index)} className="px-2 py-1 text-xs">
                        Abrir no editor
                      </Button>
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          ) : null}
          {activeTeam && visibleRows.length === 0 ? (
            <EmptyState title="Nenhum jogador neste filtro">
              Limpe a busca ou os filtros por coluna para ver o elenco inteiro do time.
            </EmptyState>
          ) : null}
        </div>
      </div>
    </div>
  );
}

import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { EditorService } from "../../bindings/thebigs2editor/internal/services";
import type {
  KitArchiveInfo,
  KitArchiveSave,
  KitCatalog,
  KitLayerInfo,
  KitPendingItem,
  KitTeamOption,
  KitUniformOption,
} from "../../bindings/thebigs2editor/internal/services/models";
import {
  Badge,
  Button,
  EmptyState,
  cx,
  errorText,
  formatBytes,
  inputCls,
  labelCls,
  normalize,
  selectCls,
  shortHash,
} from "../components/ui";
import {
  IconCopy,
  IconDownload,
  IconLock,
  IconSearch,
  IconShirt,
  IconUpload,
} from "../components/icons";
import { ZoomablePreview } from "../components/Preview";
import { useListKeys } from "../hooks/useListKeys";

type BusyKind = "" | "import" | "export" | "clean" | "repair" | "discard" | "discardAll" | "save";

type KitTeam = Omit<KitTeamOption, "uniforms"> & { uniforms: KitUniformOption[] };
type KitCategory = Omit<KitCatalog, "teams" | "notes" | "brandLayers" | "pending"> & {
  teams: KitTeam[];
  notes: Record<string, string>;
  brandLayers: string[];
  pending: KitPendingItem[];
};
type KitArchive = Omit<KitArchiveInfo, "entries"> & { entries: KitLayerInfo[] };

function basename(path: string): string {
  return path.split(/[\\/]/).pop() || path;
}

function encodeQuery(params: Record<string, string>): string {
  return Object.entries(params)
    .map(([k, v]) => `${encodeURIComponent(k)}=${encodeURIComponent(v)}`)
    .join("&");
}

function kitPreviewURL(rel: string, entry: string, revision: number): string {
  return `/api/kits/preview?${encodeQuery({ rel, entry, w: "768", v: String(revision) })}`;
}

function normalizeCatalog(next: KitCatalog | null | undefined): KitCategory {
  return {
    teams: (next?.teams ?? []).map((t) => ({ ...t, uniforms: t.uniforms ?? [] })),
    notes: (next?.notes ?? {}) as Record<string, string>,
    brandLayers: next?.brandLayers ?? [],
    defaultTeam: next?.defaultTeam ?? 0,
    pending: next?.pending ?? [],
  };
}

function normalizeArchive(next: KitArchiveInfo | null | undefined): KitArchive {
  return { ...(next as KitArchiveInfo), entries: next?.entries ?? [] };
}

export function KitsPage(props: { onToast: (kind: "ok" | "err", text: string) => void }) {
  const { onToast } = props;

  const [cat, setCat] = useState<KitCategory | null>(null);
  const [catLoading, setCatLoading] = useState(true);
  const [catErr, setCatErr] = useState<string | null>(null);

  const [teamIndex, setTeamIndex] = useState(0);
  const [uniformRel, setUniformRel] = useState("");

  const [archive, setArchive] = useState<KitArchive | null>(null);
  const [archiveLoading, setArchiveLoading] = useState(false);
  const [archiveErr, setArchiveErr] = useState<string | null>(null);
  const [selectedLayer, setSelectedLayer] = useState<string | null>(null);

  const [query, setQuery] = useState("");
  const [revision, setRevision] = useState(0);
  const [busy, setBusy] = useState<BusyKind>("");
  const [statusMsg, setStatusMsg] = useState("");

  const loadCatalog = useCallback(async (showError: boolean): Promise<KitCategory | null> => {
    if (showError) {
      setCatLoading(true);
      setCatErr(null);
    }
    try {
      const next = normalizeCatalog(await EditorService.KitCatalog());
      setCat(next);
      setCatErr(null);
      return next;
    } catch (err) {
      if (showError) setCatErr(errorText(err));
      return null;
    } finally {
      if (showError) setCatLoading(false);
    }
  }, []);

  const loadInitial = useCallback(async () => {
    setCatLoading(true);
    setCatErr(null);
    try {
      const next = normalizeCatalog(await EditorService.KitCatalog());
      setCat(next);
      const def = next.teams.find((t) => t.index === next.defaultTeam) ?? next.teams[0];
      if (def) {
        setTeamIndex(def.index);
        const u = def.uniforms.find((x) => x.exists) ?? def.uniforms[0];
        setUniformRel(u?.rel ?? "");
      } else {
        setUniformRel("");
      }
    } catch (err) {
      setCatErr(errorText(err));
    } finally {
      setCatLoading(false);
    }
  }, []);

  useEffect(() => {
    void loadInitial();
  }, [loadInitial]);

  const loadArchive = useCallback(
    async (rel: string, preferLayer: string | null): Promise<KitArchive | null> => {
      if (!rel) {
        setArchive(null);
        setSelectedLayer(null);
        setArchiveErr(null);
        return null;
      }
      setArchiveLoading(true);
      try {
        const info = normalizeArchive(await EditorService.KitArchive(rel));
        setArchive(info);
        setArchiveErr(null);
        const names = info.entries.map((e) => e.name);
        setSelectedLayer(() => {
          if (preferLayer && names.includes(preferLayer)) return preferLayer;
          if (names.includes("generic_shirt_cm.bct")) return "generic_shirt_cm.bct";
          return names[0] ?? null;
        });
        return info;
      } catch (err) {
        setArchive(null);
        setSelectedLayer(null);
        setArchiveErr(errorText(err));
        return null;
      } finally {
        setArchiveLoading(false);
      }
    },
    [],
  );

  useEffect(() => {
    setQuery("");
    setSelectedLayer(null);
    void loadArchive(uniformRel, null);
  }, [uniformRel, loadArchive]);

  const teams = cat?.teams ?? [];
  const team: KitTeam | undefined = teams.find((t) => t.index === teamIndex);
  const uniforms = team?.uniforms ?? [];
  const pending = cat?.pending ?? [];
  const pendingTotal = pending.length;
  const pendingRels = useMemo(() => Array.from(new Set(pending.map((p) => p.rel))), [pending]);

  const entries = archive?.entries ?? [];
  const selected: KitLayerInfo | null = useMemo(
    () => entries.find((e) => e.name === selectedLayer) ?? null,
    [entries, selectedLayer],
  );

  const filtered = useMemo(() => {
    const q = normalize(query.trim());
    if (!q) return entries;
    return entries.filter((e) => normalize(`${e.name} ${e.note}`).includes(q));
  }, [entries, query]);

  const layerListRef = useRef<HTMLDivElement>(null);
  useListKeys({
    enabled: Boolean(archive?.exists && !archive.error),
    count: filtered.length,
    active: selectedLayer ? filtered.findIndex((e) => e.name === selectedLayer) : -1,
    onSelect: (i) => {
      const layer = filtered[i];
      if (layer) setSelectedLayer(layer.name);
    },
    containerRef: layerListRef,
  });

  const previewUrl = useMemo(() => {
    if (!uniformRel || !selectedLayer || !archive?.exists) return "";
    return kitPreviewURL(uniformRel, selectedLayer, revision);
  }, [uniformRel, selectedLayer, archive?.exists, revision]);

  const onTeamChange = (idx: number) => {
    const nextTeam = teams.find((t) => t.index === idx);
    setTeamIndex(idx);
    setSelectedLayer(null);
    setQuery("");
    const u = nextTeam?.uniforms.find((x) => x.exists) ?? nextTeam?.uniforms[0];
    setUniformRel(u?.rel ?? "");
  };

  const onUniformChange = (rel: string) => {
    setSelectedLayer(null);
    setQuery("");
    setUniformRel(rel);
  };

  const refreshCatalog = useCallback(async () => {
    await loadCatalog(false);
  }, [loadCatalog]);

  // ------------------------------------------------------------------ actions
  const importLayer = async () => {
    if (!selected || !archive?.exists || busy) return;
    if (!selected.safe) {
      onToast("err", `Camada somente leitura: ${selected.name} não aceita importação. ${selected.reason}`);
      return;
    }
    setBusy("import");
    try {
      const pick = await EditorService.PickKitPNG(uniformRel, selected.name);
      if (!pick || pick.cancelled) {
        setStatusMsg("Importação cancelada.");
        return;
      }
      let resize = false;
      if (pick.needsResize) {
        const ok = window.confirm(
          `Redimensionar?\n\nO PNG "${pick.sourceName}" tem ${pick.sourceWidth}×${pick.sourceHeight}, mas a camada ${pick.entry} tem ${pick.targetWidth}×${pick.targetHeight}.\n\nOK redimensiona com Lanczos e importa; Cancelar cancela a importação.`,
        );
        if (!ok) {
          setStatusMsg(
            `Importação de ${pick.sourceName} cancelada (PNG ${pick.sourceWidth}×${pick.sourceHeight} difere de ${pick.targetWidth}×${pick.targetHeight}).`,
          );
          return;
        }
        resize = true;
      }
      const res = await EditorService.ImportKitPNG(uniformRel, pick.entry, pick.path, resize);
      const cleaned = res?.cleaned ?? [];
      setRevision((r) => r + 1);
      await Promise.all([loadArchive(uniformRel, pick.entry), refreshCatalog()]);
      let msg = `${res?.rel || uniformRel} :: ${res?.entry || pick.entry} pronto`;
      if (res?.resized) {
        msg += ` (redimensionado de ${pick.sourceWidth}×${pick.sourceHeight} para ${res.width}×${res.height})`;
      }
      if (cleaned.length > 0) msg += ` — relevo antigo limpo em ${cleaned.join(", ")}`;
      if (res?.warning) msg += ` — aviso: ${res.warning}`;
      msg += "; mipmaps serão regenerados ao salvar.";
      setStatusMsg(msg);
      onToast("ok", msg);
    } catch (err) {
      const detail = errorText(err);
      setStatusMsg(`Erro ao importar PNG: ${detail}`);
      onToast("err", `Erro ao importar PNG: ${detail}`);
    } finally {
      setBusy("");
    }
  };

  const exportLayer = async () => {
    if (!selected || !archive?.exists || busy) return;
    setBusy("export");
    try {
      const relStem = basename(uniformRel).replace(/\.tex$/i, "");
      const entryStem = selected.name.replace(/\.bct$/i, "");
      const dest = await EditorService.ExportKitPNG(uniformRel, selected.name, `${relStem}_${entryStem}.png`);
      if (!dest) {
        setStatusMsg("Exportação cancelada.");
        return;
      }
      setStatusMsg(`Exportado: ${dest}`);
      onToast("ok", `PNG exportado para ${dest}`);
    } catch (err) {
      const detail = errorText(err);
      setStatusMsg(`Erro ao exportar PNG: ${detail}`);
      onToast("err", `Erro ao exportar PNG: ${detail}`);
    } finally {
      setBusy("");
    }
  };

  const cleanRelief = async () => {
    if (!uniformRel || !archive?.exists || busy) return;
    setBusy("clean");
    try {
      const res = await EditorService.KitCleanRelief(uniformRel);
      const cleaned = res?.cleaned ?? [];
      setRevision((r) => r + 1);
      await Promise.all([loadArchive(uniformRel, selectedLayer), refreshCatalog()]);
      if (cleaned.length === 0) {
        setStatusMsg("Nenhuma diferença de marca detectada em relação ao backup.");
      } else {
        const msg = `${uniformRel}: relevo limpo em ${cleaned.join(", ")} — clique em Salvar para gravar.`;
        setStatusMsg(msg);
        onToast("ok", msg);
      }
    } catch (err) {
      const detail = errorText(err);
      setStatusMsg(`Erro ao limpar relevo: ${detail}`);
      onToast("err", `Erro ao limpar relevo: ${detail}`);
    } finally {
      setBusy("");
    }
  };

  const repairMips = async () => {
    if (!uniformRel || !archive?.exists || busy) return;
    setBusy("repair");
    try {
      const res = await EditorService.KitScheduleMipRepair(uniformRel);
      await Promise.all([loadArchive(uniformRel, selectedLayer), refreshCatalog()]);
      const count = res?.count ?? 0;
      if (count === 0) {
        setStatusMsg("Este uniforme não tem camadas de marca conhecidas.");
      } else {
        const msg = `${uniformRel}: reparo de ${count} camadas à distância preparado para salvar.`;
        setStatusMsg(msg);
        onToast("ok", msg);
      }
    } catch (err) {
      const detail = errorText(err);
      setStatusMsg(`Erro ao preparar reparo: ${detail}`);
      onToast("err", `Erro ao preparar reparo: ${detail}`);
    } finally {
      setBusy("");
    }
  };

  const discardLayer = async () => {
    if (!uniformRel || !selected || busy) return;
    setBusy("discard");
    try {
      const removed = await EditorService.DiscardKitPending(uniformRel, selected.name);
      setRevision((r) => r + 1);
      await Promise.all([loadArchive(uniformRel, selected.name), refreshCatalog()]);
      setStatusMsg(
        removed
          ? `Pendência de ${uniformRel} :: ${selected.name} descartada (nada foi gravado).`
          : `${selected.name} não tinha pendência.`,
      );
    } catch (err) {
      const detail = errorText(err);
      setStatusMsg(`Erro ao descartar pendência: ${detail}`);
      onToast("err", `Erro ao descartar pendência: ${detail}`);
    } finally {
      setBusy("");
    }
  };

  const discardAll = async () => {
    if (pendingTotal === 0 || busy) return;
    if (
      !window.confirm(
        `Descartar ${pendingTotal} pendência(s) de ${pendingRels.length} uniforme(s)? Nada será gravado.`,
      )
    ) {
      return;
    }
    setBusy("discardAll");
    try {
      await EditorService.ClearKitPending("");
      setRevision((r) => r + 1);
      await refreshCatalog();
      if (uniformRel) await loadArchive(uniformRel, selectedLayer);
      setStatusMsg("Pendências descartadas (nada foi gravado).");
    } catch (err) {
      const detail = errorText(err);
      setStatusMsg(`Erro ao descartar pendências: ${detail}`);
      onToast("err", `Erro ao descartar pendências: ${detail}`);
    } finally {
      setBusy("");
    }
  };

  const saveAll = async () => {
    if (!cat || pendingTotal === 0 || busy) return;
    const rels = pendingRels;
    const lines = pending
      .map((item) =>
        item.kind === "repair"
          ? `Reparar distância: ${item.rel} :: ${item.entry}`
          : `Em campo: ${item.rel} :: ${item.entry}`,
      )
      .sort((a, b) => a.localeCompare(b));
    if (
      !window.confirm(
        `Salvar ${lines.length} alteração(ões)?\n\n${lines.slice(0, 12).join("\n")}${
          lines.length > 12 ? `\n… e mais ${lines.length - 12}` : ""
        }\n\nBackups verificados serão criados ao lado de cada uniforme e a substituição é atômica. O jogo precisa estar fechado. Continuar?`,
      )
    ) {
      return;
    }
    setBusy("save");
    try {
      const archives: KitArchiveSave[] = [];
      for (const rel of rels) {
        const info = await EditorService.KitArchive(rel);
        if (!info?.exists || !info.sha256) {
          throw new Error(`${rel}: arquivo do uniforme não encontrado no disco.`);
        }
        archives.push({ rel, sha256: info.sha256 });
      }
      const res = await EditorService.SaveKits({ archives });
      setRevision((r) => r + 1);
      await refreshCatalog();
      if (uniformRel) await loadArchive(uniformRel, selectedLayer);
      const savedList = (res?.archives ?? []).map(
        (a) =>
          `${a.rel} (${(a.saved ?? []).length + (a.repaired ?? []).length}) · backup ${basename(a.backup)}`,
      );
      const msg = `${res?.count ?? lines.length} alteração(ões) gravada(s): ${savedList.join("; ")}`;
      setStatusMsg(msg);
      onToast("ok", msg);
    } catch (err) {
      const detail = errorText(err);
      await refreshCatalog();
      if (uniformRel) await loadArchive(uniformRel, selectedLayer);
      setStatusMsg(`Erro ao salvar: ${detail}`);
      onToast("err", `Erro ao salvar uniformes: ${detail}`);
    } finally {
      setBusy("");
    }
  };

  // ------------------------------------------------------------------- render
  if (catLoading && !cat) {
    return (
      <div className="flex h-full flex-col items-center justify-center gap-3">
        <div className="h-9 w-9 animate-spin rounded-full border-2 border-ink-600 border-t-accent-500" />
        <div className="text-sm font-medium text-slate-300">Lendo os uniformes em campo…</div>
        <div className="text-xs text-slate-500">models/players/&lt;ref&gt;.tex — nada é alterado nesta etapa</div>
      </div>
    );
  }
  if (catErr && !cat) {
    return (
      <div className="flex h-full items-center justify-center p-8">
        <div className="max-w-xl rounded-2xl border border-rose-500/30 bg-ink-850/80 p-6 shadow-2xl">
          <div className="text-lg font-bold text-rose-300">Não foi possível carregar os uniformes em campo</div>
          <p className="mt-2 whitespace-pre-wrap text-sm text-slate-300">{catErr}</p>
          <div className="mt-4 flex justify-end">
            <Button tone="primary" onClick={() => void loadInitial()}>
              Tentar novamente
            </Button>
          </div>
        </div>
      </div>
    );
  }

  const busyAny = busy !== "";
  const archiveOpen = Boolean(archive?.exists && !archive.error);
  const statusTone = pendingTotal > 0 ? "text-amber-300" : "text-slate-400";

  return (
    <div className="flex h-full min-h-0 flex-col">
      {/* Seleção time / uniforme */}
      <div className="flex flex-wrap items-center gap-2 border-b border-ink-700/70 bg-ink-900/45 px-4 py-2.5">
        <span className={labelCls}>Time</span>
        <select
          className={selectCls + " w-auto min-w-[250px] max-w-[360px] py-1 text-xs"}
          value={teamIndex}
          onChange={(e) => onTeamChange(Number(e.target.value))}
          disabled={busyAny}
        >
          {teams.map((t) => (
            <option key={t.index} value={t.index}>
              {t.label}
              {t.uniforms.length === 0 ? " (sem uniformes)" : ""}
            </option>
          ))}
        </select>
        <span className={cx(labelCls, "ml-2")}>Uniforme</span>
        <select
          className={selectCls + " w-auto min-w-[220px] max-w-[330px] py-1 text-xs"}
          value={uniformRel}
          onChange={(e) => onUniformChange(e.target.value)}
          disabled={busyAny || uniforms.length === 0}
        >
          {uniforms.length === 0 ? <option value="">(nenhum uniforme)</option> : null}
          {uniforms.map((u) => (
            <option key={u.rel} value={u.rel}>
              {u.label}
              {u.exists ? "" : " (arquivo ausente)"}
            </option>
          ))}
        </select>
        {archiveOpen ? (
          <>
            <Badge tone="info">{archive?.entryCount ?? 0} camadas</Badge>
            <Badge tone={(archive?.pendingCount ?? 0) + (archive?.repairCount ?? 0) > 0 ? "warn" : "ok"}>
              {archive?.pendingCount ?? 0} troca(s) · {archive?.repairCount ?? 0} reparo(s)
            </Badge>
          </>
        ) : null}
        <span className="ml-auto truncate font-mono text-[10px] text-slate-500" title={uniformRel}>
          {uniformRel || "—"}
        </span>
      </div>

      {/* Pendências + salvar */}
      <div className="flex flex-wrap items-center gap-2 border-b border-ink-700/70 bg-ink-900/25 px-4 py-2">
        <span className={cx("min-w-0 flex-1 truncate text-xs", statusTone)}>
          {pendingTotal > 0
            ? `${pendingTotal} pendência(s) em ${pendingRels.length} uniforme(s) — nada foi gravado ainda.`
            : "Nenhuma alteração pendente. Importar um PNG só prepara a troca até Salvar Tudo."}
        </span>
        {pendingTotal > 0 ? (
          <Button
            tone="ghost"
            className="px-2 py-1 text-[11px]"
            disabled={busyAny}
            onClick={() => void discardAll()}
            title="Descartar todas as pendências de todos os uniformes sem gravar"
          >
            {busy === "discardAll" ? "Descartando…" : "Descartar pendências"}
          </Button>
        ) : null}
        <Button
          tone="primary"
          className="px-3 py-1.5 text-xs"
          disabled={pendingTotal === 0 || busyAny}
          onClick={() => void saveAll()}
          title="Validar e gravar os uniformes pendentes com backup verificado e troca atômica"
        >
          {busy === "save" ? "Salvando…" : `Salvar Tudo (com backup)${pendingTotal > 0 ? ` · ${pendingTotal}` : ""}`}
        </Button>
      </div>

      {/* Dica do fluxo */}
      <div className="border-b border-ink-700/50 bg-ink-900/20 px-4 py-1.5 text-[10px] leading-snug text-slate-500">
        O PNG importado é codificado direto na camada (RGBA cru do arquivo) e os mipmaps são regenerados ao salvar. Trocar{" "}
        <code className="font-mono">generic_shirt_cm</code> ou <code className="font-mono">generic_cap_cm</code> limpa
        automaticamente o relevo antigo nas camadas pareadas usando o backup mais antigo. “Reparar arte à distância”
        reconstrói os mipmaps das camadas de marca a partir de um backup.
      </div>

      {statusMsg ? (
        <div
          className="truncate border-b border-ink-700/60 bg-ink-900/50 px-4 py-1.5 text-[11px] text-slate-300"
          title={statusMsg}
        >
          {statusMsg}
        </div>
      ) : null}

      <div className="flex min-h-0 flex-1">
        <section className="flex min-w-0 flex-1 flex-col">
          {!uniformRel ? (
            <EmptyState title={team && uniforms.length === 0 ? "Time sem uniformes em campo" : "Selecione um uniforme"}>
              {team && uniforms.length === 0
                ? "Este time não tem uniformes cadastrados em uniforms.bcd com textura em campo."
                : "Escolha um time e um uniforme na barra acima para listar as camadas do kit em campo."}
            </EmptyState>
          ) : archiveErr ? (
            <EmptyState title="Erro ao abrir o uniforme">{archiveErr}</EmptyState>
          ) : archiveLoading && !archive ? (
            <div className="flex flex-1 flex-col items-center justify-center gap-2">
              <div className="h-8 w-8 animate-spin rounded-full border-2 border-ink-600 border-t-accent-500" />
              <div className="text-xs text-slate-400">Abrindo {uniformRel}…</div>
            </div>
          ) : archive && !archive.exists ? (
            <EmptyState title="Arquivo do uniforme ausente">
              {archive.error || `${uniformRel} não existe no disco.`} Copie o arquivo original para{" "}
              <code>models/players</code> ou escolha outro uniforme.
            </EmptyState>
          ) : archive && archive.error ? (
            <EmptyState title="Não foi possível abrir o uniforme">{archive.error}</EmptyState>
          ) : (
            <>
              <div className="flex flex-wrap items-center gap-2 border-b border-ink-700/70 bg-ink-900/25 px-4 py-2">
                <span className="flex h-7 w-7 shrink-0 items-center justify-center rounded-lg bg-ink-800 text-accent-400">
                  <IconShirt className="h-4 w-4" />
                </span>
                <span className="truncate font-mono text-xs font-semibold text-slate-200" title={uniformRel}>
                  {uniformRel}
                </span>
                {archive?.sha256 ? (
                  <span
                    className="font-mono text-[10px] text-slate-500"
                    title={`SHA-256 ${archive.sha256}`}
                  >
                    {shortHash(archive.sha256)} · {formatBytes(archive.size ?? 0)}
                  </span>
                ) : null}
                <div className="relative ml-auto min-w-[160px] max-w-[240px] flex-1">
                  <span className="pointer-events-none absolute left-2.5 top-1/2 -translate-y-1/2 text-slate-500">
                    <IconSearch className="h-3.5 w-3.5" />
                  </span>
                  <input
                    className={inputCls + " py-1 pl-8 text-xs"}
                    placeholder="Buscar camada ou nota…"
                    value={query}
                    onChange={(e) => setQuery(e.target.value)}
                  />
                </div>
                <Badge tone="info">
                  {filtered.length} / {entries.length}
                </Badge>
              </div>

              {entries.length === 0 ? (
                <EmptyState title="Uniforme sem camadas">Este .tex não contém entradas reconhecidas.</EmptyState>
              ) : filtered.length === 0 ? (
                <div className="p-6 text-center text-xs text-slate-500">Nenhuma camada encontrada para “{query}”.</div>
              ) : (
                <>
                  <div className="grid grid-cols-[22px_minmax(0,1.35fr)_minmax(0,1.1fr)_116px_76px] items-center gap-2 border-b border-ink-700/70 bg-ink-900/40 px-4 py-1.5 text-[10px] font-semibold uppercase tracking-wider text-slate-500">
                    <span />
                    <span>Camada</span>
                    <span>Nota</span>
                    <span className="text-right">Dimensões</span>
                    <span className="text-right">Estado</span>
                  </div>
                  <div ref={layerListRef} className="min-h-0 flex-1 overflow-auto">
                    {filtered.map((layer, idx) => {
                      const active = layer.name === selectedLayer;
                      return (
                        <button
                          key={layer.name}
                          type="button"
                          data-list-index={idx}
                          onClick={() => setSelectedLayer(layer.name)}
                          title={
                            layer.pending
                              ? `Troca pendente: ${layer.pendingSource || "PNG importado"} (${formatBytes(layer.pendingSize)})`
                              : layer.repair
                                ? "Reparo de mipmaps agendado"
                                : layer.note || layer.name
                          }
                          className={cx(
                            "grid w-full grid-cols-[22px_minmax(0,1.35fr)_minmax(0,1.1fr)_116px_76px] items-center gap-2 border-b border-ink-800/60 px-4 py-2 text-left transition",
                            active
                              ? "bg-accent-500/15 shadow-inner"
                              : layer.pending
                                ? "bg-amber-500/5 hover:bg-ink-800/60"
                                : layer.repair
                                  ? "bg-sky-500/5 hover:bg-ink-800/60"
                                  : "hover:bg-ink-800/60",
                          )}
                        >
                          <span
                            className={cx(
                              "text-center text-[11px] font-bold",
                              layer.pending ? "text-amber-400" : layer.repair ? "text-sky-400" : "text-slate-700",
                            )}
                          >
                            {layer.pending ? "●" : layer.repair ? "↻" : "·"}
                          </span>
                          <span className="flex min-w-0 items-center gap-1.5">
                            <span
                              className={cx(
                                "truncate font-mono text-[11.5px]",
                                active ? "text-accent-200" : layer.pending ? "text-amber-100" : "text-slate-200",
                              )}
                            >
                              {layer.name}
                              {layer.pending ? <span className="ml-0.5 font-bold text-amber-400">*</span> : null}
                            </span>
                            {!layer.safe ? (
                              <span title="Camada somente leitura" className="shrink-0">
                                <IconLock className="h-3 w-3 text-rose-300" />
                              </span>
                            ) : null}
                          </span>
                          <span className="truncate text-[11px] text-slate-400" title={layer.error || layer.note}>
                            {layer.note || <span className="italic text-slate-600">(sem nota)</span>}
                          </span>
                          <span className="text-right font-mono text-[10.5px] text-slate-400">
                            {layer.width}×{layer.height} <span className="text-slate-600">f{layer.format}</span>
                          </span>
                          <span className="flex justify-end">
                            {layer.pending ? (
                              <Badge tone="warn">Pendente</Badge>
                            ) : layer.repair ? (
                              <Badge tone="info">Reparo</Badge>
                            ) : !layer.safe ? (
                              <Badge tone="err">Leitura</Badge>
                            ) : (
                              <span className="text-[10px] text-slate-600">original</span>
                            )}
                          </span>
                        </button>
                      );
                    })}
                  </div>
                </>
              )}
            </>
          )}
        </section>

        <aside className="flex w-[430px] shrink-0 flex-col gap-3 overflow-auto border-l border-ink-700/80 bg-ink-900/45 p-4 [&>*]:shrink-0">
          {!uniformRel ? (
            <div className="min-h-0 flex-1">
              <EmptyState title="Escolha um uniforme">
                Selecione um time e um uniforme para ver as camadas do kit em campo. Cada uniforme tem seu{" "}
                <code>models/players/&lt;ref&gt;.tex</code> com as camadas de camisa, calça, boné, elmo etc.
              </EmptyState>
            </div>
          ) : archive && !archive.exists ? (
            <div className="min-h-0 flex-1">
              <EmptyState title="Uniforme ausente">
                O arquivo <code className="break-all">{uniformRel}</code> não existe no disco. Escolha outro uniforme ou
                restaure o arquivo original em <code>models/players</code>.
              </EmptyState>
            </div>
          ) : archive && archive.error ? (
            <div className="min-h-0 flex-1">
              <EmptyState title="Não foi possível abrir o uniforme">{archive.error}</EmptyState>
            </div>
          ) : !selected ? (
            <div className="min-h-0 flex-1">
              <EmptyState title="Selecione uma camada">
                Clique em uma camada na lista para ver a prévia, exportar/importar PNG, limpar relevo antigo ou agendar
                reparo de mipmaps. Camadas com <span className="font-bold text-amber-400">*</span> têm troca pendente em
                memória; nada é gravado até clicar em <b className="text-slate-300">Salvar Tudo (com backup)</b>.
              </EmptyState>
            </div>
          ) : (
            <>
              <div className="flex items-start justify-between gap-2">
                <div className="min-w-0">
                  <div className="break-all font-mono text-sm font-semibold text-slate-100" title={selected.name}>
                    {selected.name}
                  </div>
                  <div className="mt-0.5 text-[11px] leading-snug text-slate-500">
                    {selected.note || "Camada do uniforme em campo"}
                  </div>
                </div>
                <div className="flex shrink-0 flex-wrap justify-end gap-1">
                  {selected.pending ? (
                    <Badge tone="warn">Pendente</Badge>
                  ) : selected.repair ? (
                    <Badge tone="info">Reparo agendado</Badge>
                  ) : !selected.safe ? (
                    <Badge tone="err">Somente leitura</Badge>
                  ) : (
                    <Badge tone="ok">Original</Badge>
                  )}
                </div>
              </div>

              <div className="grid grid-cols-2 gap-2 rounded-xl border border-ink-700/70 bg-ink-850/60 p-3 text-[11px]">
                <div>
                  <div className={labelCls}>Dimensões</div>
                  <div className="mt-0.5 font-mono text-slate-200">
                    {selected.width}×{selected.height}
                  </div>
                </div>
                <div>
                  <div className={labelCls}>Formato</div>
                  <div className="mt-0.5 font-mono text-slate-200">
                    {selected.format} <span className="text-slate-500">({selected.format === 2 ? "tiled" : selected.format === 0 ? "linear" : "?"})</span>
                  </div>
                </div>
                <div className="col-span-2">
                  <div className={labelCls}>Uniforme</div>
                  <div className="mt-0.5 break-all font-mono text-[11px] text-slate-300">{uniformRel}</div>
                  <div className="mt-0.5 font-mono text-[10px] text-slate-500" title={archive?.sha256 ?? ""}>
                    SHA-256 {shortHash(archive?.sha256 ?? "")} · {formatBytes(archive?.size ?? 0)}
                  </div>
                </div>
              </div>

              <div className="overflow-hidden rounded-xl border border-ink-700/70 bg-ink-900/70">
                <div className="flex items-center justify-between gap-2 border-b border-ink-800/70 px-3 py-1.5">
                  <span className={labelCls}>Prévia</span>
                  <span className="truncate font-mono text-[10px] text-slate-500">
                    {selected.width}×{selected.height}
                    {selected.pending ? " · pendente" : ""}
                  </span>
                </div>
                <div className="p-2">
                  {previewUrl ? (
                    <ZoomablePreview
                      src={previewUrl}
                      alt={`Prévia de ${selected.name}`}
                      initialHeight={280}
                      checker
                      failedText="Não foi possível gerar a prévia desta camada."
                    />
                  ) : (
                    <div className="checkerboard flex h-[280px] items-center justify-center rounded-xl border border-ink-700 text-xs text-slate-400">
                      Sem prévia.
                    </div>
                  )}
                </div>
              </div>

              {selected.pending ? (
                <div className="rounded-xl border border-amber-500/30 bg-amber-500/5 p-3 text-[11px] leading-relaxed text-amber-200">
                  <div className="font-semibold text-amber-300">Troca pendente em memória</div>
                  <div className="mt-0.5">
                    Origem: <span className="break-all font-mono">{selected.pendingSource || "PNG importado"}</span>
                  </div>
                  <div>
                    Tamanho: {formatBytes(selected.pendingSize)} · será codificado e terá os mipmaps regenerados ao
                    salvar.
                  </div>
                </div>
              ) : null}
              {selected.repair && !selected.pending ? (
                <div className="rounded-xl border border-sky-500/30 bg-sky-500/5 p-3 text-[11px] leading-relaxed text-sky-200">
                  <div className="font-semibold text-sky-300">Reparo de mipmaps agendado</div>
                  <div className="mt-0.5">
                    Ao salvar, os mipmaps desta camada serão reconstruídos a partir do backup mais antigo do uniforme.
                  </div>
                </div>
              ) : null}
              {!selected.safe ? (
                <div className="rounded-xl border border-rose-500/30 bg-rose-500/10 p-3 text-[11px] leading-relaxed text-rose-200">
                  <div className="font-semibold text-rose-300">Camada somente leitura</div>
                  <div className="mt-0.5 break-words">{selected.reason || "Esta camada não aceita importação."}</div>
                </div>
              ) : null}
              {selected.error ? (
                <div className="rounded-xl border border-rose-500/30 bg-rose-500/10 p-3 text-[11px] leading-relaxed text-rose-200">
                  {selected.error}
                </div>
              ) : null}

              <div className="grid grid-cols-2 gap-2">
                <Button
                  className="text-xs"
                  disabled={busyAny}
                  onClick={() => void exportLayer()}
                  title="Exportar a camada (incluindo a pendência em memória, se houver) como PNG"
                >
                  <IconDownload className="h-3.5 w-3.5" /> {busy === "export" ? "Exportando…" : "Exportar PNG"}
                </Button>
                <Button
                  tone="primary"
                  className="text-xs"
                  disabled={busyAny || !selected.safe}
                  onClick={() => void importLayer()}
                  title={
                    !selected.safe
                      ? `Camada somente leitura: ${selected.reason}`
                      : "Escolher PNG para substituir a camada; se o tamanho diferir, pergunta antes de redimensionar com Lanczos"
                  }
                >
                  <IconUpload className="h-3.5 w-3.5" /> {busy === "import" ? "Importando…" : "Importar PNG"}
                </Button>
              </div>

              <Button
                className="w-full justify-start text-xs"
                disabled={busyAny || !archiveOpen}
                onClick={() => void cleanRelief()}
                title="Compara as camadas de cor (pendentes ou atuais) com o backup mais antigo e limpa o relevo antigo em _sm/_nm; nada é gravado até Salvar"
              >
                <IconShirt className="h-3.5 w-3.5" />{" "}
                {busy === "clean" ? "Limpando relevo…" : "Limpar relevo antigo deste uniforme"}
              </Button>
              <Button
                className="w-full justify-start text-xs"
                disabled={busyAny || !archiveOpen}
                onClick={() => void repairMips()}
                title="Agenda o reparo dos mipmaps das camadas de marca (camisa, boné, elmo) usando o backup mais antigo; nada é gravado até Salvar"
              >
                <IconCopy className="h-3.5 w-3.5" />{" "}
                {busy === "repair" ? "Preparando reparo…" : "Reparar arte à distância deste uniforme"}
              </Button>
              {selected.pending || selected.repair ? (
                <Button
                  tone="danger"
                  className="w-full justify-start text-xs"
                  disabled={busyAny}
                  onClick={() => void discardLayer()}
                  title="Descartar a(s) pendência(s) desta camada sem gravar"
                >
                  {busy === "discard" ? "Descartando…" : "Descartar pendência desta camada"}
                </Button>
              ) : null}

              <div className="rounded-xl border border-ink-700/70 bg-ink-850/60 p-3 text-[11px] leading-relaxed text-slate-400">
                <div className={labelCls}>Fluxo da camada</div>
                <p className="mt-1">
                  A prévia e a exportação usam a pendência em memória quando existe. O PNG importado entra cru (RGBA do
                  arquivo, sem <code className="font-mono">RGBAForStorage</code>); ao salvar, a camada é recodificada e
                  os mipmaps são regenerados.
                </p>
                <p className="mt-1 text-slate-500">
                  Notas das camadas: camisa <code className="font-mono">_cm</code> + <code className="font-mono">_sm</code>;
                  normal maps <code className="font-mono">skinny_shirt_nm</code> e{" "}
                  <code className="font-mono">stocky_shirt_nm</code>; boné <code className="font-mono">_cm/_sm/_nm</code>;
                  elmo e elmo ventilado. Se você trocar um <code className="font-mono">_cm</code>, o relevo antigo das
                  camadas pareadas é limpo automaticamente antes de salvar.
                </p>
              </div>
            </>
          )}
        </aside>
      </div>
    </div>
  );
}

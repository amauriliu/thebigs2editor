import { useCallback, useEffect, useMemo, useRef, useState, type ReactNode } from "react";
import { EditorService } from "../../bindings/thebigs2editor/internal/services";
import type {
  AudioBankCatalog,
  AudioCatalog,
  AudioEntryInfo,
} from "../../bindings/thebigs2editor/internal/services/models";
import type { AudioReference } from "../../bindings/thebigs2editor/internal/codec/models";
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
} from "../components/ui";
import { IconAudio, IconDownload, IconSearch, IconUpload } from "../components/icons";
import { useListKeys } from "../hooks/useListKeys";

type AudioTab = string;

const EVENTS_TAB = "events";

function encodeQuery(params: Record<string, string>): string {
  return Object.entries(params)
    .map(([k, v]) => `${encodeURIComponent(k)}=${encodeURIComponent(v)}`)
    .join("&");
}

function previewURL(bank: string, entry: string, revision: number): string {
  return `/api/audio/preview?${encodeQuery({ bank, entry, v: String(revision) })}`;
}

function basename(path: string): string {
  return path.split(/[\\/]/).pop() || path;
}

function stem(name: string): string {
  const dot = name.lastIndexOf(".");
  return dot > 0 ? name.slice(0, dot) : name;
}

function channelText(channels: number): string {
  if (channels === 1) return "1 (mono)";
  if (channels === 2) return "2 (estéreo)";
  return "detectado ao ouvir";
}

function VirtualList<T>(props: {
  items: T[];
  rowHeight: number;
  className?: string;
  itemKey?: (item: T, index: number) => string | number;
  scrollToIndex?: number;
  render: (item: T, index: number) => ReactNode;
}) {
  const { items, rowHeight, className, itemKey, scrollToIndex, render } = props;
  const ref = useRef<HTMLDivElement>(null);
  const [scrollTop, setScrollTop] = useState(0);
  const [viewH, setViewH] = useState(0);

  useEffect(() => {
    const el = ref.current;
    if (!el || scrollToIndex === undefined || scrollToIndex < 0 || scrollToIndex >= items.length) return;
    const top = scrollToIndex * rowHeight;
    const bottom = top + rowHeight;
    const clientH = el.clientHeight || 480;
    if (top < el.scrollTop || bottom > el.scrollTop + clientH) {
      el.scrollTop = Math.max(0, top - Math.max(0, Math.floor((clientH - rowHeight) / 2)));
    }
  }, [scrollToIndex, rowHeight, items.length]);

  useEffect(() => {
    const el = ref.current;
    if (!el) return;
    const measure = () => setViewH(el.clientHeight);
    measure();
    if (typeof ResizeObserver === "undefined") {
      window.addEventListener("resize", measure);
      return () => window.removeEventListener("resize", measure);
    }
    const ro = new ResizeObserver(measure);
    ro.observe(el);
    return () => ro.disconnect();
  }, []);

  const total = items.length;
  const first = Math.max(0, Math.floor(scrollTop / rowHeight) - 5);
  const visibleCount = Math.ceil((viewH || 480) / rowHeight) + 10;
  const last = Math.min(total, first + visibleCount);
  return (
    <div
      ref={ref}
      className={cx("relative overflow-auto", className)}
      onScroll={(e) => setScrollTop(e.currentTarget.scrollTop)}
    >
      <div style={{ height: total * rowHeight, position: "relative" }}>
        {items.slice(first, last).map((item, i) => {
          const idx = first + i;
          return (
            <div
              key={itemKey ? itemKey(item, idx) : idx}
              style={{ position: "absolute", top: idx * rowHeight, left: 0, right: 0, height: rowHeight }}
            >
              {render(item, idx)}
            </div>
          );
        })}
      </div>
    </div>
  );
}

function TabButton(props: {
  active: boolean;
  onClick: () => void;
  label: string;
  sub?: string;
  icon: ReactNode;
  badge?: number;
}) {
  const { active, onClick, label, sub, icon, badge } = props;
  return (
    <button
      type="button"
      onClick={onClick}
      className={cx(
        "flex items-center gap-2 rounded-t-xl border-b-2 px-3 py-2 text-left transition",
        active
          ? "border-accent-500 bg-ink-850/80 text-accent-300"
          : "border-transparent text-slate-400 hover:bg-ink-800/50 hover:text-slate-200",
      )}
    >
      <span className={cx("shrink-0", active ? "text-accent-400" : "text-slate-500")}>{icon}</span>
      <span className="min-w-0">
        <span className="flex items-center gap-1.5 text-sm font-semibold">
          {label}
          {badge && badge > 0 ? (
            <span className="rounded-full border border-amber-500/40 bg-amber-500/15 px-1.5 py-0.5 text-[9px] font-bold text-amber-300">
              {badge}
            </span>
          ) : null}
        </span>
        {sub ? <span className="block max-w-[260px] truncate text-[10px] text-slate-500">{sub}</span> : null}
      </span>
    </button>
  );
}

function bankPending(bank: AudioBankCatalog): AudioEntryInfo[] {
  return (bank.entries ?? []).filter((e) => e.pending);
}

export function AudioPage(props: { onToast: (kind: "ok" | "err", text: string) => void }) {
  const { onToast } = props;
  const [data, setData] = useState<AudioCatalog | null>(null);
  const [loading, setLoading] = useState(true);
  const [loadError, setLoadError] = useState<string | null>(null);
  const [statusMsg, setStatusMsg] = useState("");
  const [tab, setTab] = useState<AudioTab>("music");
  const [filters, setFilters] = useState<Record<string, string>>({});
  const [selected, setSelected] = useState<Record<string, string | null>>({});
  const [refs, setRefs] = useState<AudioReference[]>([]);
  const [revision, setRevision] = useState(0);
  const [saving, setSaving] = useState(false);

  const [exporting, setExporting] = useState(false);
  const [importing, setImporting] = useState(false);
  const [discarding, setDiscarding] = useState(false);

  const [audioTrack, setAudioTrack] = useState<{ bank: string; entry: string; src: string } | null>(null);
  const [labelDraft, setLabelDraft] = useState("");
  const [labelSaving, setLabelSaving] = useState(false);
  const [audioState, setAudioState] = useState<"idle" | "loading" | "playing" | "paused" | "error">("idle");
  const [audioError, setAudioError] = useState("");
  const audioRef = useRef<HTMLAudioElement | null>(null);

  const [eventsQuery, setEventsQuery] = useState("");
  const [eventsResults, setEventsResults] = useState<AudioReference[] | null>(null);
  const [eventsSearching, setEventsSearching] = useState(false);

  const loadCatalog = useCallback(async (showSpinner: boolean): Promise<AudioCatalog | null> => {
    if (showSpinner) {
      setLoading(true);
      setLoadError(null);
    }
    try {
      const next = await EditorService.AudioCatalog();
      const normalized: AudioCatalog = {
        dataDir: next?.dataDir ?? "",
        audioDir: next?.audioDir ?? "",
        banks: (next?.banks ?? []).map((b) => ({
          ...b,
          entries: b.entries ?? [],
        })) as AudioBankCatalog[],
        warnings: next?.warnings ?? [],
        labelsFile: next?.labelsFile ?? "",
        scenegraphBlocks: next?.scenegraphBlocks ?? 0,
        scenegraphProps: next?.scenegraphProps ?? 0,
        emitterBlocks: next?.emitterBlocks ?? 0,
        emitterProps: next?.emitterProps ?? 0,
        tools: next?.tools ?? { vgmstream: "", ffmpeg: "", ready: false },
      };
      setData(normalized);
      setLoadError(null);
      const available = normalized.banks ?? [];
      setTab((cur) => {
        if (cur === EVENTS_TAB) return cur;
        return available.some((b) => b.key === cur) ? cur : available[0]?.key ?? EVENTS_TAB;
      });
      return normalized;
    } catch (err) {
      setLoadError(errorText(err));
      return null;
    } finally {
      if (showSpinner) setLoading(false);
    }
  }, []);

  useEffect(() => {
    void loadCatalog(true);
  }, [loadCatalog]);

  const banks = useMemo(() => data?.banks ?? [], [data]);
  const warnings = data?.warnings ?? [];
  const activeBank = useMemo(() => banks.find((b) => b.key === tab) ?? null, [banks, tab]);

  const pendingBanks = useMemo(() => banks.filter((b) => bankPending(b).length > 0), [banks]);
  const pendingTotal = useMemo(
    () => pendingBanks.reduce((sum, b) => sum + bankPending(b).length, 0),
    [pendingBanks],
  );

  const activeFilter = filters[tab] ?? "";
  const filteredEntries = useMemo(() => {
    const entries = activeBank?.entries ?? [];
    const q = normalize(activeFilter.trim());
    if (!q) return entries;
    return entries.filter((e) =>
      normalize(`${e.name} ${e.title ?? ""} ${e.kind ?? ""} ${e.id ?? ""}`).includes(q),
    );
  }, [activeBank, activeFilter]);

  const selectedName = tab === EVENTS_TAB ? null : selected[tab] ?? null;
  const selectedEntry = useMemo(
    () => (activeBank?.entries ?? []).find((e) => e.name === selectedName) ?? null,
    [activeBank, selectedName],
  );
  const selectedIndex = selectedName === null ? undefined : filteredEntries.findIndex((e) => e.name === selectedName);

  useListKeys({
    enabled: tab !== EVENTS_TAB,
    count: filteredEntries.length,
    active: selectedIndex ?? -1,
    onSelect: (i) => {
      const e = filteredEntries[i];
      if (!e) return;
      setSelected((s) => ({ ...s, [tab]: e.name }));
      setStatusMsg(`Faixa selecionada: ${e.name}`);
    },
  });

  // Rascunho do rótulo (texto no jogo) acompanha a faixa selecionada.
  useEffect(() => {
    setLabelDraft(selectedEntry?.customTitle ?? "");
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [tab, selectedName, selectedEntry?.customTitle, selectedEntry?.titleSource]);

  // Referências do item selecionado (scenegraph/emitters).
  useEffect(() => {
    if (tab === EVENTS_TAB || !selectedName) {
      setRefs([]);
      return;
    }
    let alive = true;
    EditorService.AudioReferences(stem(selectedName))
      .then((list) => {
        if (alive) setRefs(list ?? []);
      })
      .catch(() => {
        if (alive) setRefs([]);
      });
    return () => {
      alive = false;
    };
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [tab, selectedName, data]);

  const stopAudio = useCallback(() => {
    const el = audioRef.current;
    if (el) {
      el.pause();
      try {
        el.currentTime = 0;
      } catch {
        // ignorado
      }
    }
    setAudioTrack(null);
    setAudioState("idle");
    setAudioError("");
  }, []);

  // Para a prévia ao trocar de banco/aba ou descarregar a página.
  useEffect(() => {
    stopAudio();
  }, [tab, stopAudio]);
  useEffect(() => () => stopAudio(), [stopAudio]);

  const playEntry = (bank: AudioBankCatalog, entry: AudioEntryInfo) => {
    const src = previewURL(bank.key, entry.name, revision);
    setAudioError("");
    setAudioState("loading");
    setAudioTrack({ bank: bank.key, entry: entry.name, src });
    setStatusMsg(`Convertendo ${entry.name} para WAV temporário…`);
  };

  useEffect(() => {
    const el = audioRef.current;
    if (!el || !audioTrack) return;
    el.src = audioTrack.src;
    el.load();
    const p = el.play();
    if (p && typeof p.catch === "function") {
      p.catch(() => {
        // O evento "error" do elemento traz o erro real; falhas de autoplay caem aqui.
      });
    }
  }, [audioTrack]);

  const audioFailed = (message: string) => {
    setAudioState("error");
    setAudioError(message);
    setStatusMsg("Falha na prévia de áudio.");
  };

  const onAudioError = () => {
    const src = audioRef.current?.currentSrc || audioTrack?.src;
    if (src) {
      fetch(src)
        .then(async (res) => (res.ok ? "" : await res.text()))
        .then((text) => {
          if (text.trim()) audioFailed(text.trim());
          else audioFailed("Não foi possível decodificar esta faixa XMA. Verifique vgmstream-cli/ffmpeg em tools_bin ou no PATH.");
        })
        .catch(() => audioFailed("Não foi possível decodificar esta faixa XMA."));
    } else {
      audioFailed("Não foi possível decodificar esta faixa XMA.");
    }
  };

  const selectedTrackIsCurrent =
    !!audioTrack &&
    !!selectedEntry &&
    activeBank !== null &&
    audioTrack.bank === activeBank.key &&
    audioTrack.entry === selectedEntry.name &&
    audioState !== "idle" &&
    audioState !== "error";

  const pauseAudio = () => {
    audioRef.current?.pause();
    setStatusMsg(`Pausado: ${audioTrack?.entry ?? ""}`);
  };
  const resumeAudio = () => {
    const p = audioRef.current?.play();
    if (p && typeof p.catch === "function") p.catch(() => undefined);
    setStatusMsg(`Tocando: ${audioTrack?.entry ?? ""}`);
  };

  // ------------------------------------------------------------- export/import
  const exportWav = async () => {
    if (!activeBank || !selectedEntry || exporting) return;
    setExporting(true);
    try {
      const dest = await EditorService.ExportAudioWav(activeBank.key, selectedEntry.name, `${stem(selectedEntry.name)}.wav`);
      if (dest) {
        setStatusMsg(`Exportado: ${dest}`);
        onToast("ok", `WAV exportado para ${dest}`);
      }
    } catch (err) {
      const detail = errorText(err);
      setStatusMsg(`Erro ao exportar: ${detail}`);
      onToast("err", `Erro ao exportar WAV: ${detail}`);
    } finally {
      setExporting(false);
    }
  };

  const importXma = async () => {
    if (!activeBank || !selectedEntry || importing) return;
    setImporting(true);
    try {
      const res = await EditorService.PickAudioXMA(activeBank.key, selectedEntry.name);
      if (!res || res.cancelled) return;
      await loadCatalog(false);
      if (res.warning) {
        setStatusMsg(res.warning);
        onToast("err", `${res.entry}: ${res.warning}`);
      } else {
        setStatusMsg(`${res.entry}: ${res.name} (${formatBytes(res.size ?? 0)}) pronto para salvar — clique em Salvar Tudo.`);
        onToast("ok", `${res.entry}: ${res.name} preparado como pendência. Clique em Salvar Tudo para gravar.`);
      }
    } catch (err) {
      const detail = errorText(err);
      setStatusMsg(`Erro ao importar: ${detail}`);
      onToast("err", `Erro ao importar .xma: ${detail}`);
    } finally {
      setImporting(false);
    }
  };

  const discardEntry = async () => {
    if (!activeBank || !selectedEntry || discarding) return;
    setDiscarding(true);
    try {
      await EditorService.DiscardAudioPending(activeBank.key, selectedEntry.name);
      await loadCatalog(false);
      setStatusMsg(`Troca pendente de ${selectedEntry.name} descartada (nada foi gravado).`);
    } catch (err) {
      onToast("err", `Erro ao descartar pendência: ${errorText(err)}`);
    } finally {
      setDiscarding(false);
    }
  };

  const discardAll = async () => {
    if (pendingTotal === 0 || discarding) return;
    if (!window.confirm(`Descartar ${pendingTotal} troca(s) pendente(s)? Nada será gravado.`)) return;
    setDiscarding(true);
    try {
      await EditorService.ClearAudioPending("");
      await loadCatalog(false);
      setStatusMsg("Pendências descartadas (nada foi gravado).");
    } catch (err) {
      onToast("err", `Erro ao descartar pendências: ${errorText(err)}`);
    } finally {
      setDiscarding(false);
    }
  };

  // ----------------------------------------------------------------------- save
  const saveAll = async () => {
    if (!data || saving || pendingTotal === 0) return;
    const changes: string[] = [];
    for (const bank of pendingBanks) {
      for (const entry of bankPending(bank)) changes.push(`${bank.file}: ${entry.name}`);
    }
    if (
      !window.confirm(
        `Salvar ${changes.length} alteração(ões) de áudio?\n\n${changes.slice(0, 12).join("\n")}${
          changes.length > 12 ? `\n… e mais ${changes.length - 12}` : ""
        }\n\nBackups verificados serão criados ao lado de cada banco e a substituição é atômica. O jogo precisa estar fechado. Continuar?`,
      )
    ) {
      return;
    }
    setSaving(true);
    try {
      stopAudio();
      const res = await EditorService.SaveAudioBanks({
        banks: pendingBanks.map((bank) => ({
          bank: bank.key,
          sha256: bank.sha256 ?? "",
          entries: bankPending(bank).map((e) => e.name),
        })),
      });
      const saved = (res?.banks ?? []).map(
        (item) => `${item.file} (${item.count ?? 0}) · backup ${basename(item.backup ?? "")}`,
      );
      setRevision((r) => r + 1);
      await loadCatalog(false);
      const msg = `${res?.count ?? changes.length} alteração(ões) gravada(s): ${saved.join("; ")}`;
      setStatusMsg(msg);
      onToast("ok", msg);
    } catch (err) {
      const detail = errorText(err);
      await loadCatalog(false);
      setStatusMsg(`Erro ao salvar: ${detail}`);
      onToast("err", `Erro ao salvar áudio: ${detail}`);
    } finally {
      setSaving(false);
    }
  };

  // -------------------------------------------------------------------- rótulos
  const saveLabel = async (clear: boolean) => {
    if (!activeBank || !selectedEntry || labelSaving) return;
    const text = clear ? "" : labelDraft.trim();
    if (!clear && !text) {
      onToast("err", "Digite um texto para o rótulo ou use Restaurar para voltar ao manifesto.");
      return;
    }
    setLabelSaving(true);
    try {
      const res = await EditorService.SaveAudioLabel(activeBank.key, selectedEntry.name, text);
      await loadCatalog(false);
      if (clear) {
        setLabelDraft("");
        if ((res?.titleSource ?? "none") === "manifest") {
          setStatusMsg(`Rótulo personalizado removido — voltou ao título do manifesto: ${res?.title ?? ""}`);
        } else {
          setStatusMsg(`Rótulo personalizado removido de ${selectedEntry.name}.`);
        }
      } else {
        setLabelDraft(res?.customTitle ?? text);
        setStatusMsg(`Rótulo salvo em audio_textos.json: ${res?.title ?? text} (o banco .big não foi alterado).`);
        onToast("ok", `Texto no jogo atualizado: ${res?.title ?? text}`);
      }
    } catch (err) {
      const detail = errorText(err);
      setStatusMsg(`Erro ao salvar rótulo: ${detail}`);
      onToast("err", `Erro ao salvar rótulo: ${detail}`);
    } finally {
      setLabelSaving(false);
    }
  };

  // --------------------------------------------------------------------- events
  const searchEvents = async () => {
    const query = eventsQuery.trim();
    if (!query || eventsSearching) return;
    setEventsSearching(true);
    try {
      const list = (await EditorService.AudioReferences(query)) ?? [];
      setEventsResults(list);
      setStatusMsg(`Encontradas ${list.length} referências para “${query}”.`);
    } catch (err) {
      onToast("err", `Erro ao buscar referências: ${errorText(err)}`);
    } finally {
      setEventsSearching(false);
    }
  };

  // --------------------------------------------------------------------- render
  if (loading && !data) {
    return (
      <div className="flex h-full flex-col items-center justify-center gap-3">
        <div className="h-9 w-9 animate-spin rounded-full border-2 border-ink-600 border-t-accent-500" />
        <div className="text-sm font-medium text-slate-300">Lendo os seis bancos de áudio (.big)…</div>
        <div className="text-xs text-slate-500">Música, walk-ups e narração — o jogo não é alterado nesta etapa</div>
      </div>
    );
  }
  if (loadError && !data) {
    return (
      <div className="flex h-full items-center justify-center p-8">
        <div className="max-w-xl rounded-2xl border border-rose-500/30 bg-ink-850/80 p-6 shadow-2xl">
          <div className="text-lg font-bold text-rose-300">Não foi possível carregar os bancos de áudio</div>
          <p className="mt-2 whitespace-pre-wrap text-sm text-slate-300">{loadError}</p>
          <div className="mt-4 flex justify-end">
            <Button tone="primary" onClick={() => void loadCatalog(true)}>
              Tentar novamente
            </Button>
          </div>
        </div>
      </div>
    );
  }

  const toolLine = data?.tools?.ready
    ? `Decodificadores: ${[data.tools.vgmstream ? `vgmstream-cli (${basename(data.tools.vgmstream)})` : "", data.tools.ffmpeg ? `ffmpeg (${basename(data.tools.ffmpeg)})` : ""]
        .filter(Boolean)
        .join(" · ")}`
    : "Nenhum decodificador encontrado (vgmstream-cli/ffmpeg).";

  return (
    <div className="flex h-full min-h-0 flex-col">
      <div className="flex flex-wrap items-end gap-1 border-b border-ink-700/70 bg-ink-900/45 px-3 pt-1.5">
        {banks.map((bank) => {
          const pending = bankPending(bank).length;
          return (
            <TabButton
              key={bank.key}
              active={tab === bank.key}
              onClick={() => setTab(bank.key)}
              label={bank.tabLabel ?? bank.file}
              sub={bank.error ? `erro: ${bank.error}` : `${(bank.entries ?? []).length} faixas · ${formatBytes(bank.size ?? 0)}`}
              icon={<IconAudio className="h-[18px] w-[18px]" />}
              badge={pending}
            />
          );
        })}
        <TabButton
          active={tab === EVENTS_TAB}
          onClick={() => setTab(EVENTS_TAB)}
          label="Mapeamento de Eventos"
          sub={`scenegraph ${data?.scenegraphBlocks ?? 0} blocos · emitters ${data?.emitterBlocks ?? 0} blocos`}
          icon={<IconSearch className="h-[18px] w-[18px]" />}
        />
      </div>

      <div className="flex flex-wrap items-center gap-2 border-b border-ink-700/70 bg-ink-900/25 px-4 py-2">
        <span className={cx("min-w-0 flex-1 truncate text-xs", pendingTotal > 0 ? "text-amber-300" : "text-slate-400")}>
          {pendingTotal > 0
            ? `${pendingTotal} troca(s) pendente(s) em ${pendingBanks.length} banco(s) — nada foi gravado ainda.`
            : "Nenhuma alteração pendente. Importar um .xma só prepara a troca até Salvar Tudo."}
        </span>
        {pendingTotal > 0 ? (
          <Button
            tone="ghost"
            className="px-2 py-1 text-[11px]"
            disabled={saving || discarding}
            onClick={() => void discardAll()}
            title="Descartar todas as trocas pendentes sem gravar"
          >
            Descartar pendências
          </Button>
        ) : null}
        <Button
          tone="primary"
          className="px-3 py-1.5 text-xs"
          disabled={pendingTotal === 0 || saving || discarding}
          onClick={() => void saveAll()}
          title="Validar e gravar os bancos pendentes com backup verificado e troca atômica"
        >
          {saving ? "Salvando…" : `Salvar Tudo (com backup)${pendingTotal > 0 ? ` · ${pendingTotal}` : ""}`}
        </Button>
      </div>

      <div className="flex flex-wrap items-center gap-x-4 gap-y-1 border-b border-ink-700/50 bg-ink-900/20 px-4 py-1.5 text-[10px] leading-snug text-slate-500">
        <span>
          Ouvir/exportar usa WAV temporário (48 kHz PCM) via vgmstream-cli/ffmpeg; o fluxo XMA bruto do jogo não é
          alterado. Importar só aceita <code className="font-mono">.xma</code> bruto (≥ 2.048 bytes, sem RIFF).
        </span>
        <span className={data?.tools?.ready ? "text-slate-500" : "text-amber-300"}>{toolLine}</span>
      </div>

      {warnings.length > 0 ? (
        <div className="border-b border-amber-500/30 bg-amber-500/10 px-4 py-2 text-[11px] leading-relaxed text-amber-200">
          {warnings.map((w, i) => (
            <div key={i}>⚠ {w}</div>
          ))}
        </div>
      ) : null}
      {statusMsg ? (
        <div className="truncate border-b border-ink-700/60 bg-ink-900/50 px-4 py-1.5 text-[11px] text-slate-300" title={statusMsg}>
          {statusMsg}
        </div>
      ) : null}

      {/* Prévia de áudio: o backend sempre devolve WAV PCM pela rota HTTP. */}
      <audio
        ref={audioRef}
        preload="none"
        className="hidden"
        onPlaying={() => {
          setAudioState("playing");
          setStatusMsg(`Tocando: ${audioTrack?.entry ?? ""} (WAV temporário; o jogo não foi alterado)`);
        }}
        onPause={() => {
          setAudioState((cur) => (cur === "playing" ? "paused" : cur));
        }}
        onEnded={() => {
          setAudioState("idle");
          setAudioTrack(null);
          setStatusMsg("Prévia encerrada.");
        }}
        onError={() => {
          if (audioTrack) onAudioError();
        }}
      />

      {/* ------------------------------------------------------------- banco ativo */}
      {tab !== EVENTS_TAB && activeBank ? (
        <div className="flex min-h-0 flex-1">
          <section className="flex min-w-0 flex-1 flex-col">
            <div className="flex flex-wrap items-center gap-2 border-b border-ink-700/70 px-3 py-2">
              <span className={labelCls}>{activeBank.listLabel ?? activeBank.file}</span>
              <div className="relative ml-auto min-w-[170px] max-w-[280px] flex-1">
                <span className="pointer-events-none absolute left-2.5 top-1/2 -translate-y-1/2 text-slate-500">
                  <IconSearch className="h-3.5 w-3.5" />
                </span>
                <input
                  className={inputCls + " py-1 pl-8 text-xs"}
                  placeholder="Buscar arquivo, título ou tipo…"
                  value={activeFilter}
                  onChange={(e) => setFilters((f) => ({ ...f, [tab]: e.target.value }))}
                />
              </div>
              <Badge tone="info">
                {filteredEntries.length} / {(activeBank.entries ?? []).length}
              </Badge>
            </div>
            {activeBank.error ? (
              <div className="m-4 rounded-xl border border-rose-500/30 bg-rose-500/10 px-4 py-3 text-xs leading-relaxed text-rose-200">
                Não foi possível ler <b>{activeBank.file}</b>: {activeBank.error}
              </div>
            ) : (activeBank.entries ?? []).length === 0 ? (
              <div className="min-h-0 flex-1">
                <EmptyState title="Banco sem faixas">Este .big não contém entradas reconhecidas.</EmptyState>
              </div>
            ) : filteredEntries.length === 0 ? (
              <div className="p-6 text-center text-xs text-slate-500">Nenhuma faixa encontrada para “{activeFilter}”.</div>
            ) : (
              <>
                <div className="grid grid-cols-[118px_minmax(0,1.25fr)_84px_minmax(0,0.9fr)_22px] gap-2 border-b border-ink-700/70 bg-ink-900/40 px-3 py-1.5 text-[10px] font-semibold uppercase tracking-wider text-slate-500">
                  <span>Arquivo</span>
                  <span>Texto no jogo</span>
                  <span className="text-right">Tamanho</span>
                  <span>Tipo</span>
                  <span />
                </div>
                <VirtualList
                  key={`entries-${tab}-${activeFilter}`}
                  items={filteredEntries}
                  rowHeight={38}
                  className="min-h-0 flex-1"
                  itemKey={(e) => e.name}
                  scrollToIndex={selectedIndex}
                  render={(e) => {
                    const sel = e.name === selectedName;
                    return (
                      <button
                        type="button"
                        onClick={() => {
                          setSelected((s) => ({ ...s, [tab]: e.name }));
                          setStatusMsg(`Faixa selecionada: ${e.name}`);
                        }}
                        className={cx(
                          "grid h-full w-full grid-cols-[118px_minmax(0,1.25fr)_84px_minmax(0,0.9fr)_22px] items-center gap-2 border-b border-ink-800/60 px-3 text-left transition",
                          sel
                            ? "bg-accent-500/15 shadow-inner"
                            : e.pending
                              ? "bg-amber-500/5 hover:bg-ink-800/60"
                              : "hover:bg-ink-800/60",
                        )}
                      >
                        <span
                          className={cx("truncate font-mono text-[11px]", sel ? "text-accent-200" : "text-slate-300")}
                          title={e.name}
                        >
                          {e.name}
                        </span>
                        <span
                          className={cx("truncate text-[12px]", e.pending ? "text-amber-100" : sel ? "text-accent-100" : "text-slate-200")}
                          title={e.title ? `${e.title}${e.titleSource === "custom" ? " (rótulo personalizado do editor)" : ""}` : "—"}
                        >
                          {e.title || <span className="text-slate-600">—</span>}
                          {e.titleSource === "custom" ? (
                            <span className="ml-1 text-[9px] font-semibold text-sky-400">✎</span>
                          ) : null}
                        </span>
                        <span className="text-right font-mono text-[11px] text-slate-400">{formatBytes(e.size ?? 0)}</span>
                        <span className="truncate text-[11px] text-slate-400" title={e.kind ?? ""}>
                          {e.kind ?? ""}
                        </span>
                        <span
                          className="text-right text-[10px] font-bold text-amber-400"
                          title={e.pending ? `Troca pendente (${formatBytes(e.pendingSize ?? 0)}) — ainda não gravada` : ""}
                        >
                          {e.pending ? "●" : ""}
                        </span>
                      </button>
                    );
                  }}
                />
              </>
            )}
          </section>

          <aside className="flex w-[390px] shrink-0 flex-col gap-3 overflow-auto border-l border-ink-700/80 bg-ink-900/45 p-4">
            {!selectedEntry ? (
              <div className="min-h-0 flex-1">
                <EmptyState title="Selecione uma faixa">
                  Clique em um arquivo na lista para ouvir, exportar em WAV, importar outro <code>.xma</code> ou ver onde
                  ele toca. Nada é gravado até você clicar em{" "}
                  <b className="text-slate-300">Salvar Tudo (com backup)</b>.
                </EmptyState>
              </div>
            ) : (
              <>
                <div className="flex items-start justify-between gap-2">
                  <div className="min-w-0">
                    <div className="truncate font-mono text-sm font-semibold text-slate-100" title={selectedEntry.name}>
                      {selectedEntry.name}
                    </div>
                    <div className="truncate text-[11px] text-slate-400" title={selectedEntry.title || ""}>
                      {selectedEntry.title || "Sem título no manifesto"}
                      {selectedEntry.titleSource === "custom" ? (
                        <span className="ml-1.5 rounded bg-sky-500/15 px-1 py-0.5 text-[9px] font-semibold text-sky-300">
                          personalizado
                        </span>
                      ) : selectedEntry.titleSource === "manifest" ? (
                        <span className="ml-1.5 rounded bg-ink-700/60 px-1 py-0.5 text-[9px] font-semibold text-slate-400">
                          manifesto
                        </span>
                      ) : null}
                    </div>
                  </div>
                  <div className="flex shrink-0 flex-wrap justify-end gap-1">
                    {selectedEntry.pending ? <Badge tone="warn">Pendente</Badge> : <Badge tone="ok">Original</Badge>}
                  </div>
                </div>

                <div className="rounded-xl border border-ink-700/70 bg-ink-850/60 p-3">
                  <div className="flex items-center justify-between gap-2">
                    <label className={labelCls} htmlFor="audio-label-input">
                      Texto no jogo (rótulo da faixa)
                    </label>
                    <span
                      className={cx(
                        "rounded px-1.5 py-0.5 text-[9px] font-semibold",
                        selectedEntry.titleSource === "custom"
                          ? "bg-sky-500/15 text-sky-300"
                          : selectedEntry.titleSource === "manifest"
                            ? "bg-ink-700/60 text-slate-400"
                            : "bg-amber-500/10 text-amber-300/80",
                      )}
                    >
                      {selectedEntry.titleSource === "custom"
                        ? "personalizado"
                        : selectedEntry.titleSource === "manifest"
                          ? "do manifesto"
                          : "sem título"}
                    </span>
                  </div>
                  <input
                    id="audio-label-input"
                    className={inputCls + " mt-1.5 w-full py-1.5 text-xs"}
                    maxLength={200}
                    placeholder="Ex.: Locução de home run (aparece na busca e na lista)"
                    value={labelDraft}
                    onChange={(e) => setLabelDraft(e.target.value)}
                    onKeyDown={(e) => {
                      if (e.key === "Enter") void saveLabel(false);
                    }}
                  />
                  {selectedEntry.manifestTitle ? (
                    <div className="mt-1 truncate text-[10px] text-slate-500" title={selectedEntry.manifestTitle}>
                      Título do manifesto: <span className="text-slate-400">{selectedEntry.manifestTitle}</span>
                    </div>
                  ) : null}
                  <div className="mt-2 grid grid-cols-2 gap-2">
                    <Button
                      tone="primary"
                      className="text-xs"
                      disabled={labelSaving}
                      onClick={() => void saveLabel(false)}
                      title="Salvar o texto do editor (não altera o banco .big, music.txt nem ditty.txt)"
                    >
                      {labelSaving ? "Salvando…" : "Salvar texto"}
                    </Button>
                    <Button
                      className="text-xs"
                      disabled={labelSaving || selectedEntry.titleSource !== "custom"}
                      onClick={() => void saveLabel(true)}
                      title="Remover o texto personalizado e voltar ao título do manifesto (ou ficar sem título)"
                    >
                      Restaurar
                    </Button>
                  </div>
                  <div className="mt-2 text-[10px] leading-relaxed text-slate-500">
                    Fica salvo no sidecar do editor{" "}
                    <code className="font-mono text-slate-400" title={data?.labelsFile || ""}>
                      audio/audio_textos.json
                    </code>
                    . O banco de áudio, <code className="font-mono">music.txt</code> e{" "}
                    <code className="font-mono">ditty.txt</code> não são alterados. Máximo de 200 caracteres.
                  </div>
                </div>

                <div className="grid grid-cols-2 gap-2 rounded-xl border border-ink-700/70 bg-ink-850/60 p-3 text-[11px]">
                  <div>
                    <div className={labelCls}>Tamanho</div>
                    <div className="mt-0.5 text-slate-200">
                      {(selectedEntry.size ?? 0).toLocaleString("pt-BR")} bytes
                      <span className="text-slate-500"> · {formatBytes(selectedEntry.size ?? 0)}</span>
                    </div>
                  </div>
                  <div>
                    <div className={labelCls}>Tipo</div>
                    <div className="mt-0.5 text-slate-200">{selectedEntry.kind || "—"}</div>
                  </div>
                  <div>
                    <div className={labelCls}>Taxa</div>
                    <div className="mt-0.5 text-slate-200">
                      {selectedEntry.sampleRate ? `${Math.round(selectedEntry.sampleRate / 1000)} kHz` : "?"}
                      <span className="text-slate-500"> · ID {selectedEntry.id ?? "—"}</span>
                    </div>
                  </div>
                  <div>
                    <div className={labelCls}>Canais</div>
                    <div className="mt-0.5 text-slate-200">{channelText(selectedEntry.channels ?? 0)}</div>
                  </div>
                  {selectedEntry.durationMs ? (
                    <div className="col-span-2">
                      <div className={labelCls}>Duração</div>
                      <div className="mt-0.5 text-slate-200">{(selectedEntry.durationMs / 1000).toFixed(2)} s</div>
                    </div>
                  ) : null}
                </div>

                <div className="space-y-2">
                  <div className={labelCls}>Ouvir / Exportar</div>
                  <Button
                    tone="primary"
                    className="w-full text-xs"
                    disabled={audioState === "loading"}
                    onClick={() => playEntry(activeBank, selectedEntry)}
                    title="Decodifica a faixa para um WAV temporário via rota HTTP e toca no navegador"
                  >
                    ▶ {audioState === "loading" && audioTrack?.entry === selectedEntry.name ? "Convertendo para WAV…" : "Ouvir (WAV temporário)"}
                  </Button>
                  <div className="grid grid-cols-3 gap-2">
                    <Button
                      className="text-xs"
                      disabled={!selectedTrackIsCurrent || audioState !== "playing"}
                      onClick={pauseAudio}
                    >
                      ⏸ Pausar
                    </Button>
                    <Button
                      className="text-xs"
                      disabled={!selectedTrackIsCurrent || audioState !== "paused"}
                      onClick={resumeAudio}
                    >
                      ▶ Retomar
                    </Button>
                    <Button
                      className="text-xs"
                      disabled={!selectedTrackIsCurrent && audioState !== "loading"}
                      onClick={() => {
                        stopAudio();
                        setStatusMsg("Prévia parada.");
                      }}
                    >
                      ⏹ Parar
                    </Button>
                  </div>
                  {audioState === "error" && audioError ? (
                    <div className="rounded-lg border border-rose-500/30 bg-rose-500/10 px-3 py-2 text-[11px] leading-relaxed text-rose-200">
                      {audioError}
                      <div className="mt-1 text-rose-300/70">O arquivo do jogo não foi alterado.</div>
                    </div>
                  ) : null}
                  <div className="grid grid-cols-2 gap-2">
                    <Button className="text-xs" disabled={exporting || saving} onClick={() => void exportWav()}>
                      <IconDownload className="h-3.5 w-3.5" /> {exporting ? "Exportando…" : "Exportar WAV"}
                    </Button>
                    <Button className="text-xs" disabled={importing || saving} onClick={() => void importXma()}>
                      <IconUpload className="h-3.5 w-3.5" /> {importing ? "Importando…" : "Importar .xma"}
                    </Button>
                  </div>
                </div>

                {selectedEntry.pending ? (
                  <div className="rounded-lg border border-amber-500/30 bg-amber-500/10 px-3 py-2 text-[11px] leading-relaxed text-amber-200">
                    <div className="flex items-center justify-between gap-2">
                      <span className="font-semibold">Troca pendente (ainda não gravada)</span>
                      <Button
                        tone="danger"
                        className="px-2 py-0.5 text-[10px]"
                        disabled={discarding || saving}
                        onClick={() => void discardEntry()}
                      >
                        Descartar
                      </Button>
                    </div>
                    <div className="mt-1 text-amber-100/90">
                      Novo fluxo: {formatBytes(selectedEntry.pendingSize ?? 0)} ({selectedEntry.pendingSize ?? 0} bytes)
                      {selectedEntry.pendingSource ? (
                        <>
                          {" "}
                          de <span className="font-mono">{basename(selectedEntry.pendingSource)}</span>
                        </>
                      ) : null}
                    </div>
                    {selectedEntry.pendingWarning ? (
                      <div className="mt-1 text-amber-300">⚠ {selectedEntry.pendingWarning}</div>
                    ) : null}
                  </div>
                ) : null}

                <div className="flex min-h-[140px] flex-1 flex-col rounded-xl border border-ink-700/70 bg-ink-850/60">
                  <div className="border-b border-ink-700/60 px-3 py-2 text-[11px] font-semibold text-slate-300">
                    Onde toca? (scenegraph/emitters)
                  </div>
                  <div className="max-h-[220px] overflow-auto px-3 py-2 font-mono text-[10px] leading-relaxed text-slate-400">
                    {refs.length > 0 ? (
                      <>
                        {refs.slice(0, 20).map((r, i) => (
                          <div key={i} className="break-words">
                            <span className="text-sky-400">[{r.source}]</span> {r.object}.{r.property} = {r.value}
                          </div>
                        ))}
                        {refs.length > 20 ? <div className="mt-1 text-slate-600">… e mais {refs.length - 20}</div> : null}
                      </>
                    ) : (
                      <>
                        <div>Nenhuma referência direta encontrada.</div>
                        <div className="mt-1 font-sans text-slate-600">
                          Nota: o jogo pode usar índices numéricos internos. Use a aba Mapeamento de Eventos para buscar
                          por nome de banco ou evento.
                        </div>
                      </>
                    )}
                  </div>
                </div>
              </>
            )}
          </aside>
        </div>
      ) : null}

      {/* ---------------------------------------------------------- mapeamento */}
      {tab === EVENTS_TAB ? (
        <div className="flex min-h-0 flex-1 flex-col">
          <div className="flex flex-wrap items-center gap-2 border-b border-ink-700/70 px-4 py-2.5">
            <span className="text-sm font-semibold text-slate-200">Mapeamento de Eventos de Áudio</span>
            <span className="text-[11px] text-slate-500">
              scenegraph.txt ({data?.scenegraphBlocks ?? 0} blocos, {data?.scenegraphProps ?? 0} propriedades) + emitters.txt (
              {data?.emitterBlocks ?? 0} blocos, {data?.emitterProps ?? 0} propriedades)
            </span>
            <div className="relative ml-auto w-[280px]">
              <span className="pointer-events-none absolute left-2.5 top-1/2 -translate-y-1/2 text-slate-500">
                <IconSearch className="h-3.5 w-3.5" />
              </span>
              <input
                className={inputCls + " py-1 pl-8 text-xs"}
                placeholder="Ex.: reaction.big, crowd_sm.big, Default…"
                value={eventsQuery}
                onChange={(e) => setEventsQuery(e.target.value)}
                onKeyDown={(e) => {
                  if (e.key === "Enter") void searchEvents();
                }}
              />
            </div>
            <Button
              tone="primary"
              className="px-3 py-1.5 text-xs"
              disabled={!eventsQuery.trim() || eventsSearching}
              onClick={() => void searchEvents()}
            >
              {eventsSearching ? "Buscando…" : "Buscar"}
            </Button>
          </div>

          {eventsResults === null ? (
            <div className="min-h-0 flex-1">
              <EmptyState title="Busque referências de áudio">
                Digite parte do nome de um banco, evento ou propriedade para encontrar onde o som é usado nos arquivos
                de cena e emissores. A busca não diferencia maiúsculas/minúsculas.
              </EmptyState>
            </div>
          ) : eventsResults.length === 0 ? (
            <div className="p-6 text-center text-xs text-slate-500">
              Nenhuma referência encontrada para “{eventsQuery.trim()}”.
            </div>
          ) : (
            <>
              <div className="flex items-center gap-2 border-b border-ink-700/70 bg-ink-900/40 px-4 py-1.5 text-[11px] text-slate-400">
                <Badge tone="info">{eventsResults.length} referências</Badge>
                <span className="truncate">consulta: “{eventsQuery.trim()}”</span>
              </div>
              <div className="grid grid-cols-[92px_minmax(0,1fr)_minmax(0,0.9fr)_minmax(0,1.6fr)] gap-2 border-b border-ink-700/70 bg-ink-900/40 px-4 py-1.5 text-[10px] font-semibold uppercase tracking-wider text-slate-500">
                <span>Origem</span>
                <span>Objeto</span>
                <span>Propriedade</span>
                <span>Valor</span>
              </div>
              <VirtualList
                key={`events-${eventsQuery.trim()}`}
                items={eventsResults}
                rowHeight={30}
                className="min-h-0 flex-1"
                render={(r, i) => (
                  <div
                    key={i}
                    className="grid h-full grid-cols-[92px_minmax(0,1fr)_minmax(0,0.9fr)_minmax(0,1.6fr)] items-center gap-2 border-b border-ink-800/60 px-4 text-[11px] hover:bg-ink-800/50"
                  >
                    <span className={cx("font-mono", r.source === "emitters" ? "text-amber-300" : "text-sky-300")}>
                      {r.source}
                    </span>
                    <span className="truncate text-slate-200" title={r.object}>
                      {r.object}
                    </span>
                    <span className="truncate font-mono text-slate-400" title={r.property}>
                      {r.property}
                    </span>
                    <span className="truncate text-slate-300" title={r.value}>
                      {r.value}
                    </span>
                  </div>
                )}
              />
            </>
          )}
        </div>
      ) : null}
    </div>
  );
}

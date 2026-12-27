import { useCallback, useEffect, useMemo, useRef, useState, type ReactNode } from "react";
import { EditorService } from "../../bindings/thebigs2editor/internal/services";
import type {
  DittyTextEdit,
  GameTexts,
  GlobalTextEdit,
  MusicTextEdit,
  MusicTextItem,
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
  shortHash,
} from "../components/ui";
import { IconBook, IconDownload, IconSearch, IconUpload } from "../components/icons";
import { useListKeys } from "../hooks/useListKeys";

type TabKey = "globals" | "music" | "ditty";
type PendingMusic = { name: string; artist: string; album: string };

const CP1252_SPECIALS = new Set(Array.from("€‚ƒ„…†‡ˆ‰Š‹ŒŽ‘’“”•–—˜™š›œžŸ"));

/** Valida um texto contra o Windows-1252 aceito pelo jogo (espelha o codec Go). */
function validateText(value: string, label: string, oneLine: boolean): string | null {
  if (value.includes("\0")) return `${label}: o texto não pode conter o caractere NUL.`;
  if (oneLine && /[\r\n]/.test(value)) return `${label}: não use quebra de linha neste campo.`;
  for (const ch of value) {
    const cp = ch.codePointAt(0) ?? 0;
    if (cp <= 0x7f) continue;
    if (cp >= 0xa0 && cp <= 0xff) continue;
    if (CP1252_SPECIALS.has(ch)) continue;
    const hex = cp.toString(16).toUpperCase().padStart(4, "0");
    return `${label}: o caractere '${ch}' (U+${hex}) não existe no Windows-1252. O jogo não armazena japonês/emoji nos textos internos; use caracteres latinos.`;
  }
  return null;
}

function basename(path: string): string {
  return path.split(/[\\/]/).pop() || path;
}

function sanitizeLangName(name: string): string {
  const clean = Array.from(name.trim())
    .filter((ch) => /[\p{L}\p{N}_-]/u.test(ch))
    .join("");
  return Array.from(clean).slice(0, 24).join("");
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
        {sub ? <span className="block max-w-[320px] truncate text-[10px] text-slate-500">{sub}</span> : null}
      </span>
    </button>
  );
}

function editorRowTitle(id: string, subtitle: string, pending: boolean) {
  return (
    <div className="flex items-start justify-between gap-2">
      <div className="min-w-0">
        <div className="truncate font-mono text-sm font-semibold text-slate-100">{id}</div>
        <div className="truncate text-[11px] text-slate-500">{subtitle}</div>
      </div>
      <div className="flex shrink-0 flex-wrap justify-end gap-1">
        {pending ? <Badge tone="warn">Pendente</Badge> : <Badge tone="ok">Original</Badge>}
      </div>
    </div>
  );
}

export function TextsPage(props: { onToast: (kind: "ok" | "err", text: string) => void }) {
  const { onToast } = props;
  const [tab, setTab] = useState<TabKey>("globals");
  const [data, setData] = useState<GameTexts | null>(null);
  const [loading, setLoading] = useState(true);
  const [loadError, setLoadError] = useState<string | null>(null);
  const [statusMsg, setStatusMsg] = useState("");

  const [pendingGlobals, setPendingGlobals] = useState<Record<number, string>>({});
  const [pendingMusic, setPendingMusic] = useState<Record<number, PendingMusic>>({});
  const [pendingDitty, setPendingDitty] = useState<Record<number, string>>({});
  const [saving, setSaving] = useState(false);
  const [exporting, setExporting] = useState(false);
  const [importing, setImporting] = useState(false);

  const [globalFilter, setGlobalFilter] = useState("");
  const [musicFilter, setMusicFilter] = useState("");
  const [dittyFilter, setDittyFilter] = useState("");

  const [selectedGlobal, setSelectedGlobal] = useState<number | null>(null);
  const [globalDraft, setGlobalDraft] = useState("");
  const [selectedMusic, setSelectedMusic] = useState<number | null>(null);
  const [musicDraft, setMusicDraft] = useState<PendingMusic>({ name: "", artist: "", album: "" });
  const [selectedDitty, setSelectedDitty] = useState<number | null>(null);
  const [dittyDraft, setDittyDraft] = useState("");

  const [packages, setPackages] = useState<string[]>([]);
  const [selectedPackage, setSelectedPackage] = useState("");
  const [packageBusy, setPackageBusy] = useState<"save" | "activate" | null>(null);

  const loadTexts = useCallback(async (showSpinner: boolean): Promise<GameTexts | null> => {
    if (showSpinner) {
      setLoading(true);
      setLoadError(null);
    }
    try {
      const next = await EditorService.GameTexts();
      setData({
        globals: next.globals ?? [],
        music: next.music ?? [],
        ditty: next.ditty ?? [],
        globalsSha256: next.globalsSha256 ?? "",
        musicSha256: next.musicSha256 ?? "",
        dittySha256: next.dittySha256 ?? "",
        globalsSize: next.globalsSize ?? 0,
        musicSize: next.musicSize ?? 0,
        dittySize: next.dittySize ?? 0,
        globalsPath: next.globalsPath ?? "",
        musicPath: next.musicPath ?? "",
        dittyPath: next.dittyPath ?? "",
        warnings: next.warnings ?? [],
      });
      setLoadError(null);
      return next;
    } catch (err) {
      setLoadError(errorText(err));
      return null;
    } finally {
      if (showSpinner) setLoading(false);
    }
  }, []);

  const loadPackages = useCallback(async () => {
    try {
      const list = (await EditorService.LanguagePackages()) ?? [];
      setPackages(list);
      setSelectedPackage((cur) => (cur && list.includes(cur) ? cur : list[0] ?? ""));
    } catch (err) {
      onToast("err", `Erro ao listar pacotes de idioma: ${errorText(err)}`);
    }
  }, [onToast]);

  useEffect(() => {
    void loadTexts(true);
    void loadPackages();
  }, [loadTexts, loadPackages]);

  const globals = useMemo(() => data?.globals ?? [], [data]);
  const music = useMemo(() => data?.music ?? [], [data]);
  const ditty = useMemo(() => data?.ditty ?? [], [data]);
  const warnings = data?.warnings ?? [];

  const globalByKey = useMemo(() => {
    const map = new Map<number, { key: number; text: string }>();
    for (const item of globals) map.set(item.key, item);
    return map;
  }, [globals]);
  const musicByMID = useMemo(() => {
    const map = new Map<number, MusicTextItem>();
    for (const item of music) map.set(item.mid, item);
    return map;
  }, [music]);
  const dittyByDID = useMemo(() => {
    const map = new Map<number, { did: number; text: string }>();
    for (const item of ditty) map.set(item.did, item);
    return map;
  }, [ditty]);

  const pendingGlobalCount = Object.keys(pendingGlobals).length;
  const pendingMusicCount = Object.keys(pendingMusic).length;
  const pendingDittyCount = Object.keys(pendingDitty).length;
  const pendingTotal = pendingGlobalCount + pendingMusicCount + pendingDittyCount;

  const filteredGlobals = useMemo(() => {
    const q = normalize(globalFilter.trim());
    if (!q) return globals;
    return globals.filter((g) => normalize(`${g.key} ${pendingGlobals[g.key] ?? g.text}`).includes(q));
  }, [globals, globalFilter, pendingGlobals]);

  const filteredMusic = useMemo(() => {
    const q = normalize(musicFilter.trim());
    if (!q) return music;
    return music.filter((t) => {
      const p = pendingMusic[t.mid];
      const name = p?.name ?? t.name;
      const artist = p?.artist ?? t.artist;
      const album = p?.album ?? t.album;
      return normalize(`${t.mid} ${name} ${artist} ${album} ${t.flags}`).includes(q);
    });
  }, [music, musicFilter, pendingMusic]);

  const filteredDitty = useMemo(() => {
    const q = normalize(dittyFilter.trim());
    if (!q) return ditty;
    return ditty.filter((d) => normalize(`${d.did} ${pendingDitty[d.did] ?? d.text}`).includes(q));
  }, [ditty, dittyFilter, pendingDitty]);

  const selectedGlobalIndex = selectedGlobal === null ? -1 : filteredGlobals.findIndex((g) => g.key === selectedGlobal);
  const selectedMusicIndex = selectedMusic === null ? -1 : filteredMusic.findIndex((t) => t.mid === selectedMusic);
  const selectedDittyIndex = selectedDitty === null ? -1 : filteredDitty.findIndex((d) => d.did === selectedDitty);

  useListKeys({
    enabled: tab === "globals",
    count: filteredGlobals.length,
    active: selectedGlobalIndex,
    onSelect: (i) => {
      const g = filteredGlobals[i];
      if (g) selectGlobal(g);
    },
  });
  useListKeys({
    enabled: tab === "music",
    count: filteredMusic.length,
    active: selectedMusicIndex,
    onSelect: (i) => {
      const t = filteredMusic[i];
      if (t) selectMusic(t);
    },
  });
  useListKeys({
    enabled: tab === "ditty",
    count: filteredDitty.length,
    active: selectedDittyIndex,
    onSelect: (i) => {
      const d = filteredDitty[i];
      if (d) selectDitty(d);
    },
  });

  // ------------------------------------------------------------ globals actions
  const stageGlobal = (key: number, value: string, silent = false): boolean => {
    const original = globalByKey.get(key);
    if (!original) return false;
    const err = validateText(value, `texto ${key}`, false);
    if (err) {
      onToast("err", err);
      return false;
    }
    setPendingGlobals((prev) => {
      const next = { ...prev };
      if (value === original.text) delete next[key];
      else next[key] = value;
      return next;
    });
    if (!silent) {
      setStatusMsg(
        value === original.text
          ? "Texto restaurado para o original. Nenhuma gravação foi feita."
          : "Alteração aplicada à lista (ainda não gravada).",
      );
    }
    return true;
  };

  const selectGlobal = (g: { key: number; text: string }) => {
    if (selectedGlobal !== null && selectedGlobal !== g.key) {
      const current = globalByKey.get(selectedGlobal);
      if (current && globalDraft !== (pendingGlobals[selectedGlobal] ?? current.text)) {
        if (!stageGlobal(selectedGlobal, globalDraft, true)) return;
      }
    }
    setSelectedGlobal(g.key);
    setGlobalDraft(pendingGlobals[g.key] ?? g.text);
    setStatusMsg(`Texto selecionado: ID ${g.key}`);
  };

  const restoreGlobal = () => {
    if (selectedGlobal === null) {
      onToast("err", "Escolha um texto na lista.");
      return;
    }
    const original = globalByKey.get(selectedGlobal);
    if (!original) return;
    setPendingGlobals((prev) => {
      if (!(selectedGlobal in prev)) return prev;
      const next = { ...prev };
      delete next[selectedGlobal];
      return next;
    });
    setGlobalDraft(original.text);
    setStatusMsg("Texto restaurado para o original. Nenhuma gravação foi feita.");
  };

  // -------------------------------------------------------------- music actions
  const selectMusic = (t: MusicTextItem) => {
    if (selectedMusic !== null && selectedMusic !== t.mid) {
      const cur = musicByMID.get(selectedMusic);
      if (cur) {
        const staged = pendingMusic[selectedMusic] ?? { name: cur.name, artist: cur.artist, album: cur.album };
        if (musicDraft.name !== staged.name || musicDraft.artist !== staged.artist || musicDraft.album !== staged.album) {
          if (!stageMusic(selectedMusic, musicDraft, true)) return;
        }
      }
    }
    const pending = pendingMusic[t.mid];
    setSelectedMusic(t.mid);
    setMusicDraft(
      pending ? { ...pending } : { name: t.name, artist: t.artist, album: t.album },
    );
    setStatusMsg(`Música selecionada: ID ${t.mid}`);
  };

  const stageMusic = (mid: number, draft: PendingMusic, silent = false): boolean => {
    const track = musicByMID.get(mid);
    if (!track) return false;
    const nameErr = validateText(draft.name, "Nome da música", true);
    if (nameErr) {
      onToast("err", nameErr);
      return false;
    }
    const artistErr = validateText(draft.artist, "Artista", true);
    if (artistErr) {
      onToast("err", artistErr);
      return false;
    }
    const albumErr = validateText(draft.album, "Álbum", true);
    if (albumErr) {
      onToast("err", albumErr);
      return false;
    }
    const unchanged = draft.name === track.name && draft.artist === track.artist && draft.album === track.album;
    setPendingMusic((prev) => {
      const next = { ...prev };
      if (unchanged) delete next[mid];
      else next[mid] = { ...draft };
      return next;
    });
    if (!silent) {
      setStatusMsg("Alteração aplicada à lista (ainda não gravada).");
    }
    return true;
  };

  const undoMusic = () => {
    if (selectedMusic === null) {
      onToast("err", "Escolha uma música na lista.");
      return;
    }
    const track = musicByMID.get(selectedMusic);
    if (!track) return;
    setPendingMusic((prev) => {
      if (!(selectedMusic in prev)) return prev;
      const next = { ...prev };
      delete next[selectedMusic];
      return next;
    });
    setMusicDraft({ name: track.name, artist: track.artist, album: track.album });
    setStatusMsg("Nenhuma gravação foi feita.");
  };

  // -------------------------------------------------------------- ditty actions
  const selectDitty = (d: { did: number; text: string }) => {
    if (selectedDitty !== null && selectedDitty !== d.did) {
      const cur = dittyByDID.get(selectedDitty);
      if (cur && dittyDraft !== (pendingDitty[selectedDitty] ?? cur.text)) {
        if (!stageDitty(selectedDitty, dittyDraft, true)) return;
      }
    }
    setSelectedDitty(d.did);
    setDittyDraft(pendingDitty[d.did] ?? d.text);
    setStatusMsg(`Walk-up selecionado: ID ${d.did}`);
  };

  const stageDitty = (did: number, value: string, silent = false): boolean => {
    const original = dittyByDID.get(did);
    if (!original) return false;
    const err = validateText(value, "Texto exibido", true);
    if (err) {
      onToast("err", err);
      return false;
    }
    setPendingDitty((prev) => {
      const next = { ...prev };
      if (value === original.text) delete next[did];
      else next[did] = value;
      return next;
    });
    if (!silent) setStatusMsg("Alteração aplicada à lista (ainda não gravada).");
    return true;
  };

  const undoDitty = () => {
    if (selectedDitty === null) {
      onToast("err", "Escolha um walk-up na lista.");
      return;
    }
    const entry = dittyByDID.get(selectedDitty);
    if (!entry) return;
    setPendingDitty((prev) => {
      if (!(selectedDitty in prev)) return prev;
      const next = { ...prev };
      delete next[selectedDitty];
      return next;
    });
    setDittyDraft(entry.text);
    setStatusMsg("Nenhuma gravação foi feita.");
  };

  // ----------------------------------------------------------- pending reconcile
  const reconcileAfterReload = useCallback((fresh: GameTexts) => {
    const freshGlobals = new Map((fresh.globals ?? []).map((g) => [g.key, g.text]));
    const freshMusic = new Map((fresh.music ?? []).map((t) => [t.mid, t]));
    const freshDitty = new Map((fresh.ditty ?? []).map((d) => [d.did, d.text]));
    setPendingGlobals((prev) => {
      const next: Record<number, string> = {};
      for (const [keyRaw, value] of Object.entries(prev)) {
        const key = Number(keyRaw);
        const now = freshGlobals.get(key);
        if (now !== undefined && now !== value) next[key] = value;
      }
      return next;
    });
    setPendingMusic((prev) => {
      const next: Record<number, PendingMusic> = {};
      for (const [midRaw, p] of Object.entries(prev)) {
        const mid = Number(midRaw);
        const track = freshMusic.get(mid);
        if (!track) continue;
        const changed: PendingMusic = {
          name: p.name === track.name ? track.name : p.name,
          artist: p.artist === track.artist ? track.artist : p.artist,
          album: p.album === track.album ? track.album : p.album,
        };
        if (changed.name !== track.name || changed.artist !== track.artist || changed.album !== track.album) {
          next[mid] = changed;
        }
      }
      return next;
    });
    setPendingDitty((prev) => {
      const next: Record<number, string> = {};
      for (const [didRaw, value] of Object.entries(prev)) {
        const did = Number(didRaw);
        const now = freshDitty.get(did);
        if (now !== undefined && now !== value) next[did] = value;
      }
      return next;
    });
  }, []);

  // ---------------------------------------------------------------- export/import
  const exportTxt = async () => {
    if (exporting) return;
    setExporting(true);
    try {
      const dest = await EditorService.ExportGameTexts("textos_do_jogo.txt");
      if (dest) {
        setStatusMsg(
          `Exportados ${globals.length + music.length + ditty.length} textos para ${dest} (as pendências não aplicadas não entram no arquivo).`,
        );
        onToast("ok", `Textos exportados para ${dest}`);
      }
    } catch (err) {
      onToast("err", `Erro ao exportar: ${errorText(err)}`);
    } finally {
      setExporting(false);
    }
  };

  const importTxt = async () => {
    if (importing) return;
    setImporting(true);
    try {
      const res = await EditorService.ImportGameTexts();
      if (res.cancelled) return;
      const gList: GlobalTextEdit[] = res.globals ?? [];
      const mList: MusicTextEdit[] = res.music ?? [];
      const dList: DittyTextEdit[] = res.ditty ?? [];
      if ((res.count ?? 0) === 0 || !gList.length && !mList.length && !dList.length) {
        onToast("ok", "O arquivo não altera nenhum texto em relação ao que está carregado.");
        setStatusMsg("Nada mudou na importação.");
        return;
      }
      setPendingGlobals((prev) => {
        const next = { ...prev };
        for (const e of gList) next[e.key] = e.text;
        return next;
      });
      const mergedMusic: Record<number, PendingMusic> = { ...pendingMusic };
      for (const e of mList) {
        const track = musicByMID.get(e.mid);
        if (!track) continue;
        const base = mergedMusic[e.mid] ?? { name: track.name, artist: track.artist, album: track.album };
        const fields = e.fields ?? {};
        mergedMusic[e.mid] = {
          name: fields.name ?? base.name,
          artist: fields.artist ?? base.artist,
          album: fields.album ?? base.album,
        };
      }
      setPendingMusic(mergedMusic);
      setPendingDitty((prev) => {
        const next = { ...prev };
        for (const e of dList) next[e.did] = e.text;
        return next;
      });
      // Atualiza o editor aberto se a chave selecionada veio na importação.
      for (const e of gList) {
        if (e.key === selectedGlobal) setGlobalDraft(e.text);
      }
      if (selectedMusic !== null && mergedMusic[selectedMusic]) {
        setMusicDraft({ ...mergedMusic[selectedMusic] });
      }
      for (const e of dList) {
        if (e.did === selectedDitty) setDittyDraft(e.text);
      }
      const count = res.count ?? gList.length + mList.length + dList.length;
      setStatusMsg(`${count} texto(s) importado(s) como pendência de ${res.path || "arquivo .txt"}.`);
      onToast("ok", `${count} texto(s) importados de ${res.path ? basename(res.path) : "arquivo .txt"}. Revise e clique em Salvar tudo.`);
    } catch (err) {
      onToast("err", `Erro ao importar: ${errorText(err)}`);
    } finally {
      setImporting(false);
    }
  };

  // ------------------------------------------------------------------------ save
  const saveAll = async () => {
    if (!data || saving) return;
    // Consolida os rascunhos abertos (mesmo sem clicar Aplicar) em mapas efetivos.
    const effGlobals: Record<number, string> = { ...pendingGlobals };
    if (selectedGlobal !== null) {
      const cur = globalByKey.get(selectedGlobal);
      const staged = effGlobals[selectedGlobal] ?? cur?.text;
      if (cur && staged !== undefined && globalDraft !== staged) {
        const err = validateText(globalDraft, `texto ${selectedGlobal}`, false);
        if (err) {
          onToast("err", err);
          return;
        }
        if (globalDraft === cur.text) delete effGlobals[selectedGlobal];
        else effGlobals[selectedGlobal] = globalDraft;
      }
    }
    const effMusic: Record<number, PendingMusic> = { ...pendingMusic };
    if (selectedMusic !== null) {
      const cur = musicByMID.get(selectedMusic);
      const staged = effMusic[selectedMusic] ?? (cur ? { name: cur.name, artist: cur.artist, album: cur.album } : null);
      if (cur && staged) {
        if (musicDraft.name !== staged.name || musicDraft.artist !== staged.artist || musicDraft.album !== staged.album) {
          for (const [label, value] of [
            ["Nome da música", musicDraft.name],
            ["Artista", musicDraft.artist],
            ["Álbum", musicDraft.album],
          ] as const) {
            const err = validateText(value, label, true);
            if (err) {
              onToast("err", err);
              return;
            }
          }
          if (musicDraft.name === cur.name && musicDraft.artist === cur.artist && musicDraft.album === cur.album) {
            delete effMusic[selectedMusic];
          } else {
            effMusic[selectedMusic] = { ...musicDraft };
          }
        }
      }
    }
    const effDitty: Record<number, string> = { ...pendingDitty };
    if (selectedDitty !== null) {
      const cur = dittyByDID.get(selectedDitty);
      const staged = effDitty[selectedDitty] ?? cur?.text;
      if (cur && staged !== undefined && dittyDraft !== staged) {
        const err = validateText(dittyDraft, "Texto exibido", true);
        if (err) {
          onToast("err", err);
          return;
        }
        if (dittyDraft === cur.text) delete effDitty[selectedDitty];
        else effDitty[selectedDitty] = dittyDraft;
      }
    }

    const gEdits: GlobalTextEdit[] = Object.entries(effGlobals).map(([k, text]) => ({ key: Number(k), text }));
    const mEdits: MusicTextEdit[] = [];
    for (const [midRaw, p] of Object.entries(effMusic)) {
      const mid = Number(midRaw);
      const track = musicByMID.get(mid);
      if (!track) continue;
      const fields: Record<string, string> = {};
      if (p.name !== track.name) fields.name = p.name;
      if (p.artist !== track.artist) fields.artist = p.artist;
      if (p.album !== track.album) fields.album = p.album;
      if (Object.keys(fields).length) mEdits.push({ mid, fields });
    }
    const dEdits: DittyTextEdit[] = Object.entries(effDitty).map(([k, text]) => ({ did: Number(k), text }));
    const total = gEdits.length + mEdits.length + dEdits.length;
    if (total === 0) {
      onToast("ok", "Não há alterações pendentes.");
      return;
    }
    const files = [
      gEdits.length ? `globstr.bcs (${gEdits.length})` : "",
      mEdits.length ? `music.txt (${mEdits.length})` : "",
      dEdits.length ? `ditty.txt (${dEdits.length})` : "",
    ]
      .filter(Boolean)
      .join(", ");
    if (
      !window.confirm(
        `Salvar ${total} texto(s) em ${files}?\n\nBackups verificados serão criados ao lado de cada arquivo e a substituição é atômica. O jogo precisa estar fechado. Continuar?`,
      )
    ) {
      return;
    }
    setSaving(true);
    try {
      const res = await EditorService.SaveGameTexts({
        globals: gEdits,
        music: mEdits,
        ditty: dEdits,
        globalsSha256: data.globalsSha256 ?? "",
        musicSha256: data.musicSha256 ?? "",
        dittySha256: data.dittySha256 ?? "",
      });
      const saved: string[] = [];
      for (const item of [res.globals, res.music, res.ditty]) {
        if (item) {
          saved.push(`${item.file ?? "?"} (${item.count ?? 0}) · backup ${basename(item.backup ?? "")}`);
        }
      }
      setPendingGlobals({});
      setPendingMusic({});
      setPendingDitty({});
      const fresh = await loadTexts(false);
      if (fresh) {
        // Mantém os editores abertos coerentes com o conteúdo recarregado.
        if (selectedGlobal !== null) {
          const g = (fresh.globals ?? []).find((x) => x.key === selectedGlobal);
          if (g) setGlobalDraft(g.text);
        }
        if (selectedMusic !== null) {
          const t = (fresh.music ?? []).find((x) => x.mid === selectedMusic);
          if (t) setMusicDraft({ name: t.name, artist: t.artist, album: t.album });
        }
        if (selectedDitty !== null) {
          const d = (fresh.ditty ?? []).find((x) => x.did === selectedDitty);
          if (d) setDittyDraft(d.text);
        }
      }
      const msg = `Textos do jogo salvos com backups: ${saved.join("; ") || `${total} alteração(ões)`}`;
      setStatusMsg(msg);
      onToast("ok", msg);
    } catch (err) {
      const detail = errorText(err);
      const fresh = await loadTexts(false);
      if (fresh) reconcileAfterReload(fresh);
      setStatusMsg(`Erro ao salvar: ${detail}`);
      onToast("err", `Erro ao salvar textos: ${detail}`);
    } finally {
      setSaving(false);
    }
  };

  // ------------------------------------------------------------ language packages
  const savePackage = async () => {
    if (packageBusy) return;
    if (pendingTotal > 0) {
      onToast("err", "Há pendências não gravadas. Clique em Salvar tudo antes de criar o pacote de idioma.");
      return;
    }
    const answer = window.prompt("Nome do pacote de idioma (ex.: pt-br, en, es):", selectedPackage || "pt-br");
    if (answer === null) return;
    const name = sanitizeLangName(answer);
    if (!name) {
      onToast("err", "Nome do pacote de idioma inválido: use letras, números, '-' ou '_'.");
      return;
    }
    setPackageBusy("save");
    try {
      let savedPath = "";
      try {
        savedPath = await EditorService.SaveLanguagePackage(name, false);
      } catch (err) {
        const msg = errorText(err);
        if (msg.includes("já existe")) {
          if (!window.confirm(`O pacote ${name} já existe. Substituir?`)) return;
          savedPath = await EditorService.SaveLanguagePackage(name, true);
        } else {
          throw err;
        }
      }
      await loadPackages();
      setSelectedPackage(name);
      setStatusMsg(`Pacote ${name} salvo em ${savedPath}`);
      onToast("ok", `Pacote de idioma ${name} salvo em ${savedPath}`);
    } catch (err) {
      onToast("err", `Erro ao salvar pacote: ${errorText(err)}`);
    } finally {
      setPackageBusy(null);
    }
  };

  const activatePackage = async () => {
    if (packageBusy) return;
    if (!selectedPackage) {
      onToast("err", "Crie um pacote com Salvar idioma atual como pacote…");
      return;
    }
    if (pendingTotal > 0) {
      onToast("err", "Há pendências não gravadas. Salve tudo antes de trocar o idioma.");
      return;
    }
    if (
      !window.confirm(
        `Ativar o pacote ${selectedPackage}?\n\nO frontend/globstr.bcs atual será substituído pelo pacote ${selectedPackage} após criar backup verificado. Continuar?`,
      )
    ) {
      return;
    }
    setPackageBusy("activate");
    try {
      const res = await EditorService.ActivateLanguagePackage(selectedPackage);
      const fresh = await loadTexts(false);
      if (fresh) reconcileAfterReload(fresh);
      setPendingGlobals({});
      setStatusMsg(`Idioma ${selectedPackage} ativado (globstr.bcs substituído com backup ${basename(res.backup ?? "")}).`);
      onToast(
        "ok",
        `Idioma ${selectedPackage} ativado · ${formatBytes(res.size ?? 0)} · SHA ${shortHash(res.sha256 ?? "")} · backup ${basename(res.backup ?? "")}`,
      );
      // Recarrega os editores abertos com o novo conteúdo.
      if (fresh) {
        if (selectedGlobal !== null) {
          const g = (fresh.globals ?? []).find((x) => x.key === selectedGlobal);
          setGlobalDraft(g ? g.text : "");
          if (!g) setSelectedGlobal(null);
        }
        if (selectedMusic !== null) {
          const t = (fresh.music ?? []).find((x) => x.mid === selectedMusic);
          if (t) setMusicDraft({ name: t.name, artist: t.artist, album: t.album });
          else setSelectedMusic(null);
        }
        if (selectedDitty !== null) {
          const d = (fresh.ditty ?? []).find((x) => x.did === selectedDitty);
          setDittyDraft(d ? d.text : "");
          if (!d) setSelectedDitty(null);
        }
      }
    } catch (err) {
      const detail = errorText(err);
      setStatusMsg(`Erro ao ativar pacote: ${detail}`);
      onToast("err", `Erro ao ativar pacote: ${detail}`);
    } finally {
      setPackageBusy(null);
    }
  };

  // ---------------------------------------------------------------------- render
  if (loading && !data) {
    return (
      <div className="flex h-full flex-col items-center justify-center gap-3">
        <div className="h-9 w-9 animate-spin rounded-full border-2 border-ink-600 border-t-accent-500" />
        <div className="text-sm font-medium text-slate-300">Lendo globstr.bcs, music.txt e ditty.txt…</div>
        <div className="text-xs text-slate-500">Textos internos em Windows-1252 (somente leitura até salvar)</div>
      </div>
    );
  }
  if (loadError && !data) {
    return (
      <div className="flex h-full items-center justify-center p-8">
        <div className="max-w-xl rounded-2xl border border-rose-500/30 bg-ink-850/80 p-6 shadow-2xl">
          <div className="text-lg font-bold text-rose-300">Não foi possível carregar os textos do jogo</div>
          <p className="mt-2 whitespace-pre-wrap text-sm text-slate-300">{loadError}</p>
          <div className="mt-4 flex justify-end">
            <Button tone="primary" onClick={() => void loadTexts(true)}>
              Tentar novamente
            </Button>
          </div>
        </div>
      </div>
    );
  }

  const selectedGlobalItem = selectedGlobal === null ? null : globalByKey.get(selectedGlobal) ?? null;
  const selectedMusicItem = selectedMusic === null ? null : musicByMID.get(selectedMusic) ?? null;
  const selectedDittyItem = selectedDitty === null ? null : dittyByDID.get(selectedDitty) ?? null;
  const selectedGlobalPending = selectedGlobal !== null && pendingGlobals[selectedGlobal] !== undefined;
  const selectedMusicPending = selectedMusic !== null && pendingMusic[selectedMusic] !== undefined;
  const selectedDittyPending = selectedDitty !== null && pendingDitty[selectedDitty] !== undefined;

  return (
    <div className="flex h-full min-h-0 flex-col">
      <div className="flex flex-wrap items-end gap-1 border-b border-ink-700/70 bg-ink-900/45 px-4 pt-1.5">
        <TabButton
          active={tab === "globals"}
          onClick={() => setTab("globals")}
          label="Textos do Jogo"
          sub={`globstr.bcs · ${globals.length} textos · ${formatBytes(data?.globalsSize ?? 0)}`}
          icon={<IconBook className="h-[18px] w-[18px]" />}
          badge={pendingGlobalCount}
        />
        <TabButton
          active={tab === "music"}
          onClick={() => setTab("music")}
          label="Músicas de Menu"
          sub={`music.txt · ${music.length} faixas · ${formatBytes(data?.musicSize ?? 0)}`}
          icon={<IconBook className="h-[18px] w-[18px]" />}
          badge={pendingMusicCount}
        />
        <TabButton
          active={tab === "ditty"}
          onClick={() => setTab("ditty")}
          label="Walk-ups / PA"
          sub={`ditty.txt · ${ditty.length} textos · ${formatBytes(data?.dittySize ?? 0)}`}
          icon={<IconBook className="h-[18px] w-[18px]" />}
          badge={pendingDittyCount}
        />
        <div className="ml-auto hidden max-w-[420px] pb-2 text-right text-[10px] leading-snug text-slate-500 xl:block">
          Textos em Windows-1252. As alterações ficam pendentes até <b className="text-slate-300">Salvar tudo</b>; a
          gravação recalcula offsets e cria backup verificado.
        </div>
      </div>

      <div className="flex flex-wrap items-center gap-2 border-b border-ink-700/70 bg-ink-900/25 px-4 py-2">
        <Button
          tone="ghost"
          className="px-2.5 py-1 text-xs"
          disabled={exporting || saving}
          onClick={() => void exportTxt()}
          title="Exportar todas as seções para um .txt UTF-8 pelo diálogo nativo"
        >
          <IconDownload className="h-3.5 w-3.5" /> {exporting ? "Exportando…" : "Exportar .txt…"}
        </Button>
        <Button
          tone="ghost"
          className="px-2.5 py-1 text-xs"
          disabled={importing || saving}
          onClick={() => void importTxt()}
          title="Ler um .txt exportado e transformar as diferenças em pendências"
        >
          <IconUpload className="h-3.5 w-3.5" /> {importing ? "Importando…" : "Importar .txt…"}
        </Button>
        <span className={cx("min-w-0 flex-1 truncate text-xs", pendingTotal > 0 ? "text-amber-300" : "text-slate-400")}>
          {pendingTotal > 0
            ? `${pendingTotal} texto(s) alterado(s) — nada foi gravado ainda.`
            : "Nenhuma alteração pendente."}
        </span>
        {pendingTotal > 0 ? (
          <Button
            tone="ghost"
            className="px-2 py-1 text-[11px]"
            disabled={saving}
            onClick={() => {
              if (!window.confirm(`Descartar ${pendingTotal} alteração(ões) pendente(s)? Nada será gravado.`)) return;
              setPendingGlobals({});
              setPendingMusic({});
              setPendingDitty({});
              if (selectedGlobalItem) setGlobalDraft(selectedGlobalItem.text);
              if (selectedMusicItem) setMusicDraft({ name: selectedMusicItem.name, artist: selectedMusicItem.artist, album: selectedMusicItem.album });
              if (selectedDittyItem) setDittyDraft(selectedDittyItem.text);
              setStatusMsg("Pendências descartadas (nada foi gravado).");
            }}
          >
            Descartar
          </Button>
        ) : null}
        <Button
          tone="primary"
          className="px-3 py-1.5 text-xs"
          disabled={pendingTotal === 0 || saving}
          onClick={() => void saveAll()}
          title="Validar e gravar todos os textos pendentes com backup verificado e troca atômica"
        >
          {saving ? "Salvando…" : `Salvar tudo (com backup)${pendingTotal > 0 ? ` · ${pendingTotal}` : ""}`}
        </Button>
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

      {/* ---------------------------------------------------------------- globais */}
      {tab === "globals" ? (
        <div className="flex min-h-0 flex-1">
          <section className="flex min-w-0 flex-1 flex-col">
            <div className="flex flex-wrap items-center gap-2 border-b border-ink-700/70 px-3 py-2">
              <span className={labelCls}>Filtrar textos</span>
              <div className="relative min-w-[180px] max-w-[320px] flex-1">
                <span className="pointer-events-none absolute left-2.5 top-1/2 -translate-y-1/2 text-slate-500">
                  <IconSearch className="h-3.5 w-3.5" />
                </span>
                <input
                  className={inputCls + " py-1 pl-8 text-xs"}
                  placeholder="Buscar ID ou texto…"
                  value={globalFilter}
                  onChange={(e) => setGlobalFilter(e.target.value)}
                />
              </div>
              <Badge tone="info">
                {filteredGlobals.length} / {globals.length}
              </Badge>
              <span className="ml-auto hidden text-[10px] text-slate-500 lg:block">
                O jogo armazena estes textos em Windows-1252. Acentos latinos funcionam; japonês e emoji não.
              </span>
            </div>
            {filteredGlobals.length === 0 ? (
              <div className="p-6 text-center text-xs text-slate-500">Nenhum texto encontrado para “{globalFilter}”.</div>
            ) : (
              <VirtualList
                key={`globals-${globalFilter}`}
                items={filteredGlobals}
                rowHeight={34}
                className="min-h-0 flex-1"
                itemKey={(g) => g.key}
                scrollToIndex={selectedGlobalIndex}
                render={(g) => {
                  const sel = g.key === selectedGlobal;
                  const pending = pendingGlobals[g.key] !== undefined;
                  const shown = pendingGlobals[g.key] ?? g.text;
                  return (
                    <button
                      type="button"
                      onClick={() => selectGlobal(g)}
                      className={cx(
                        "flex h-full w-full items-center gap-2 border-b border-ink-800/60 px-3 text-left transition",
                        sel ? "bg-accent-500/15 shadow-inner" : pending ? "bg-amber-500/5 hover:bg-ink-800/60" : "hover:bg-ink-800/60",
                      )}
                    >
                      <span className="w-14 shrink-0 font-mono text-[11px] text-slate-500">{g.key}</span>
                      <span
                        className={cx(
                          "min-w-0 flex-1 truncate text-[12px]",
                          sel ? "text-accent-100" : pending ? "text-amber-100" : "text-slate-200",
                        )}
                        title={shown}
                      >
                        {shown.replace(/\r?\n/g, " ↵ ")}
                      </span>
                      {pending ? (
                        <span className="shrink-0 text-[10px] font-bold text-amber-400" title="Alteração pendente">
                          ●
                        </span>
                      ) : null}
                    </button>
                  );
                }}
              />
            )}
          </section>
          <aside className="flex w-[448px] shrink-0 flex-col overflow-auto border-l border-ink-700/80 bg-ink-900/45 p-4">
            {!selectedGlobalItem ? (
              <EmptyState title="Selecione um texto">
                Escolha um texto na lista para editar. As alterações ficam pendentes até você clicar em{" "}
                <b className="text-slate-300">Salvar tudo (com backup)</b>.
              </EmptyState>
            ) : (
              <div className="flex min-h-0 flex-1 flex-col gap-3">
                {editorRowTitle(
                  `Texto ID ${selectedGlobalItem.key}`,
                  `original: ${selectedGlobalItem.text.length} caractere(s)`,
                  selectedGlobalPending,
                )}
                <div>
                  <div className={labelCls}>Texto selecionado</div>
                  <p className="mt-1 text-[11px] leading-relaxed text-slate-500">
                    Digite a nova versão do texto. Mantenha os marcadores como <code className="font-mono">%1</code> e{" "}
                    <code className="font-mono">%2</code>. Quebras de linha são permitidas (escapadas como <code>\n</code>{" "}
                    no .txt).
                  </p>
                </div>
                <textarea
                  className={inputCls + " min-h-[180px] flex-1 resize-none font-mono text-[12px] leading-relaxed"}
                  value={globalDraft}
                  spellCheck={false}
                  onChange={(e) => setGlobalDraft(e.target.value)}
                />
                <div className="flex flex-wrap gap-2">
                  <Button
                    tone="primary"
                    className="flex-1 text-xs"
                    onClick={() => {
                      stageGlobal(selectedGlobalItem.key, globalDraft);
                    }}
                  >
                    Aplicar alteração
                  </Button>
                  <Button className="text-xs" onClick={restoreGlobal} disabled={!selectedGlobalPending}>
                    Restaurar texto original
                  </Button>
                </div>
                {selectedGlobalPending ? (
                  <div className="rounded-lg border border-amber-500/25 bg-amber-500/5 px-3 py-2 text-[11px] leading-relaxed text-amber-200">
                    Pendente. Original: <span className="text-slate-300">{selectedGlobalItem.text}</span>
                  </div>
                ) : (
                  <div className="text-[11px] leading-relaxed text-slate-500">
                    Texto muito longo? O jogo pode cortar a exibição, mas o arquivo será preservado.
                  </div>
                )}
              </div>
            )}
          </aside>
        </div>
      ) : null}

      {/* ----------------------------------------------------------------- músicas */}
      {tab === "music" ? (
        <div className="flex min-h-0 flex-1">
          <section className="flex min-w-0 flex-1 flex-col">
            <div className="flex flex-wrap items-center gap-2 border-b border-ink-700/70 px-3 py-2">
              <span className={labelCls}>Nomes e artistas das músicas (music.txt)</span>
              <div className="relative ml-auto min-w-[150px] max-w-[240px] flex-1">
                <span className="pointer-events-none absolute left-2.5 top-1/2 -translate-y-1/2 text-slate-500">
                  <IconSearch className="h-3.5 w-3.5" />
                </span>
                <input
                  className={inputCls + " py-1 pl-8 text-xs"}
                  placeholder="Buscar ID, nome, artista…"
                  value={musicFilter}
                  onChange={(e) => setMusicFilter(e.target.value)}
                />
              </div>
              <Badge tone="info">
                {filteredMusic.length} / {music.length}
              </Badge>
            </div>
            <div className="grid grid-cols-[56px_minmax(0,1.3fr)_minmax(0,1.1fr)_minmax(0,0.9fr)_28px] gap-2 border-b border-ink-700/70 bg-ink-900/40 px-3 py-1.5 text-[10px] font-semibold uppercase tracking-wider text-slate-500">
              <span>ID</span>
              <span>Nome da música</span>
              <span>Artista</span>
              <span>Álbum</span>
              <span />
            </div>
            {filteredMusic.length === 0 ? (
              <div className="p-6 text-center text-xs text-slate-500">Nenhuma música encontrada.</div>
            ) : (
              <VirtualList
                key={`music-${musicFilter}`}
                items={filteredMusic}
                rowHeight={40}
                className="min-h-0 flex-1"
                itemKey={(t) => t.mid}
                scrollToIndex={selectedMusicIndex}
                render={(t) => {
                  const sel = t.mid === selectedMusic;
                  const p = pendingMusic[t.mid];
                  const pending = p !== undefined;
                  const name = p?.name ?? t.name;
                  const artist = p?.artist ?? t.artist;
                  const album = p?.album ?? t.album;
                  return (
                    <button
                      type="button"
                      onClick={() => selectMusic(t)}
                      className={cx(
                        "grid h-full w-full grid-cols-[56px_minmax(0,1.3fr)_minmax(0,1.1fr)_minmax(0,0.9fr)_28px] items-center gap-2 border-b border-ink-800/60 px-3 text-left transition",
                        sel ? "bg-accent-500/15 shadow-inner" : pending ? "bg-amber-500/5 hover:bg-ink-800/60" : "hover:bg-ink-800/60",
                      )}
                    >
                      <span className="font-mono text-[11px] text-slate-500">{t.mid}</span>
                      <span className={cx("truncate text-[12px]", sel ? "text-accent-100" : pending ? "text-amber-100" : "text-slate-200")} title={name}>
                        {name}
                      </span>
                      <span className="truncate text-[12px] text-slate-300" title={artist}>
                        {artist}
                      </span>
                      <span className="truncate text-[12px] text-slate-400" title={album}>
                        {album}
                      </span>
                      <span className="text-right text-[10px] font-bold text-amber-400">{pending ? "●" : ""}</span>
                    </button>
                  );
                }}
              />
            )}
          </section>
          <aside className="flex w-[448px] shrink-0 flex-col overflow-auto border-l border-ink-700/80 bg-ink-900/45 p-4">
            {!selectedMusicItem ? (
              <EmptyState title="Selecione uma música">
                Escolha uma faixa na lista para alterar nome, artista e álbum em <b className="text-slate-300">music.txt</b>.
                Campos de uma linha só (sem CR/LF).
              </EmptyState>
            ) : (
              <div className="flex flex-col gap-3">
                {editorRowTitle(
                  `Música ID ${selectedMusicItem.mid}`,
                  `flags ${selectedMusicItem.flags || "—"} · original: ${selectedMusicItem.name} — ${selectedMusicItem.artist}`,
                  selectedMusicPending,
                )}
                <label className="block space-y-1">
                  <span className={labelCls}>Nome da música</span>
                  <input
                    className={inputCls}
                    value={musicDraft.name}
                    spellCheck={false}
                    onChange={(e) => setMusicDraft((d) => ({ ...d, name: e.target.value }))}
                  />
                </label>
                <label className="block space-y-1">
                  <span className={labelCls}>Artista</span>
                  <input
                    className={inputCls}
                    value={musicDraft.artist}
                    spellCheck={false}
                    onChange={(e) => setMusicDraft((d) => ({ ...d, artist: e.target.value }))}
                  />
                </label>
                <label className="block space-y-1">
                  <span className={labelCls}>Álbum</span>
                  <input
                    className={inputCls}
                    value={musicDraft.album}
                    spellCheck={false}
                    onChange={(e) => setMusicDraft((d) => ({ ...d, album: e.target.value }))}
                  />
                </label>
                <div className="flex flex-wrap gap-2">
                  <Button
                    tone="primary"
                    className="flex-1 text-xs"
                    onClick={() => {
                      stageMusic(selectedMusicItem.mid, musicDraft);
                    }}
                  >
                    Aplicar alteração
                  </Button>
                  <Button className="text-xs" onClick={undoMusic} disabled={!selectedMusicPending}>
                    Desfazer pendência
                  </Button>
                </div>
                {selectedMusicPending ? (
                  <div className="rounded-lg border border-amber-500/25 bg-amber-500/5 px-3 py-2 text-[11px] leading-relaxed text-amber-200">
                    Pendente em music.txt. Nada foi gravado ainda.
                  </div>
                ) : null}
              </div>
            )}
          </aside>
        </div>
      ) : null}

      {/* ------------------------------------------------------------------ ditty */}
      {tab === "ditty" ? (
        <div className="flex min-h-0 flex-1">
          <section className="flex min-w-0 flex-1 flex-col">
            <div className="flex flex-wrap items-center gap-2 border-b border-ink-700/70 px-3 py-2">
              <span className={labelCls}>Textos dos walk-ups/PA (ditty.txt)</span>
              <div className="relative ml-auto min-w-[150px] max-w-[240px] flex-1">
                <span className="pointer-events-none absolute left-2.5 top-1/2 -translate-y-1/2 text-slate-500">
                  <IconSearch className="h-3.5 w-3.5" />
                </span>
                <input
                  className={inputCls + " py-1 pl-8 text-xs"}
                  placeholder="Buscar ID ou texto…"
                  value={dittyFilter}
                  onChange={(e) => setDittyFilter(e.target.value)}
                />
              </div>
              <Badge tone="info">
                {filteredDitty.length} / {ditty.length}
              </Badge>
            </div>
            <div className="grid grid-cols-[60px_minmax(0,1fr)_28px] gap-2 border-b border-ink-700/70 bg-ink-900/40 px-3 py-1.5 text-[10px] font-semibold uppercase tracking-wider text-slate-500">
              <span>ID</span>
              <span>Texto exibido</span>
              <span />
            </div>
            {filteredDitty.length === 0 ? (
              <div className="p-6 text-center text-xs text-slate-500">Nenhum walk-up encontrado.</div>
            ) : (
              <VirtualList
                key={`ditty-${dittyFilter}`}
                items={filteredDitty}
                rowHeight={38}
                className="min-h-0 flex-1"
                itemKey={(d) => d.did}
                scrollToIndex={selectedDittyIndex}
                render={(d) => {
                  const sel = selectedDitty !== null && d.did === selectedDitty;
                  const pending = pendingDitty[d.did] !== undefined;
                  const shown = pendingDitty[d.did] ?? d.text;
                  return (
                    <button
                      type="button"
                      onClick={() => selectDitty(d)}
                      className={cx(
                        "grid h-full w-full grid-cols-[60px_minmax(0,1fr)_28px] items-center gap-2 border-b border-ink-800/60 px-3 text-left transition",
                        sel ? "bg-accent-500/15 shadow-inner" : pending ? "bg-amber-500/5 hover:bg-ink-800/60" : "hover:bg-ink-800/60",
                      )}
                    >
                      <span className="font-mono text-[11px] text-slate-500">{d.did}</span>
                      <span
                        className={cx("truncate text-[12px]", sel ? "text-accent-100" : pending ? "text-amber-100" : "text-slate-200")}
                        title={shown}
                      >
                        {shown}
                      </span>
                      <span className="text-right text-[10px] font-bold text-amber-400">{pending ? "●" : ""}</span>
                    </button>
                  );
                }}
              />
            )}
          </section>
          <aside className="flex w-[448px] shrink-0 flex-col overflow-auto border-l border-ink-700/80 bg-ink-900/45 p-4">
            {!selectedDittyItem ? (
              <EmptyState title="Selecione um walk-up">
                Escolha uma entrada na lista para alterar o texto exibido nos walk-ups/PA ({`ditty.txt`}). Uma linha só
                (sem CR/LF).
              </EmptyState>
            ) : (
              <div className="flex flex-col gap-3">
                {editorRowTitle(
                  `Walk-up ID ${selectedDittyItem.did}`,
                  `original: ${selectedDittyItem.text}`,
                  selectedDittyPending,
                )}
                <label className="block space-y-1">
                  <span className={labelCls}>Texto exibido</span>
                  <input
                    className={inputCls}
                    value={dittyDraft}
                    spellCheck={false}
                    onChange={(e) => setDittyDraft(e.target.value)}
                  />
                </label>
                <div className="flex flex-wrap gap-2">
                  <Button
                    tone="primary"
                    className="flex-1 text-xs"
                    onClick={() => {
                      stageDitty(selectedDittyItem.did, dittyDraft);
                    }}
                  >
                    Aplicar alteração
                  </Button>
                  <Button className="text-xs" onClick={undoDitty} disabled={!selectedDittyPending}>
                    Desfazer pendência
                  </Button>
                </div>
                {selectedDittyPending ? (
                  <div className="rounded-lg border border-amber-500/25 bg-amber-500/5 px-3 py-2 text-[11px] leading-relaxed text-amber-200">
                    Pendente em ditty.txt. Nada foi gravado ainda.
                  </div>
                ) : null}
              </div>
            )}
          </aside>
        </div>
      ) : null}

      {/* ----------------------------------------------------- pacotes de idioma */}
      <div className="flex flex-wrap items-center gap-2 border-t border-ink-700/70 bg-ink-900/50 px-4 py-2">
        <span className={labelCls}>Idioma ativo do jogo (globstr.bcs)</span>
        <select
          className="min-w-[170px] rounded-lg border border-ink-600 bg-ink-900/80 px-2 py-1 text-xs text-slate-100 outline-none focus:border-accent-500 disabled:opacity-50"
          value={selectedPackage}
          onChange={(e) => setSelectedPackage(e.target.value)}
          disabled={packages.length === 0 || packageBusy !== null}
          title="Pacotes instalados em textos_idiomas/globstr_<nome>.bcs"
        >
          {packages.length === 0 ? <option value="">(nenhum pacote salvo)</option> : null}
          {packages.map((name) => (
            <option key={name} value={name}>
              {name}
            </option>
          ))}
        </select>
        <Button
          tone="ghost"
          className="px-2 py-1 text-[11px]"
          disabled={packageBusy !== null || saving}
          onClick={() => void savePackage()}
          title="Copiar o globstr.bcs atual para textos_idiomas/globstr_<nome>.bcs"
        >
          {packageBusy === "save" ? "Salvando pacote…" : "Salvar idioma atual como pacote…"}
        </Button>
        <Button
          tone="ghost"
          className="px-2 py-1 text-[11px]"
          disabled={!selectedPackage || packageBusy !== null || saving}
          onClick={() => void activatePackage()}
          title="Substituir frontend/globstr.bcs pelo pacote selecionado, com backup verificado"
        >
          {packageBusy === "activate" ? "Ativando…" : "Ativar pacote selecionado"}
        </Button>
        <span className="ml-auto hidden max-w-[360px] truncate text-[10px] text-slate-500 xl:block">
          Exporte o .txt, traduza, importe, salve como pacote e ative-o para trocar a língua exibida pelo jogo.
        </span>
      </div>
    </div>
  );
}

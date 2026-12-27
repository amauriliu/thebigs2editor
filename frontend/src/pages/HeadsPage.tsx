import { useCallback, useEffect, useMemo, useRef, useState, type ReactNode } from "react";
import { EditorService } from "../../bindings/thebigs2editor/internal/services";
import type {
  HeadAvailableRow,
  HeadPlayerRow,
  HeadSwapRequest,
  HeadTextureInfo,
  HeadsCatalog,
  PhotoRow,
  PhotoUpload,
  PhotosCatalog,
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
  IconCamera,
  IconCopy,
  IconDownload,
  IconFace,
  IconSearch,
  IconUpload,
} from "../components/icons";
import { ZoomablePreview } from "../components/Preview";
import { useListKeys } from "../hooks/useListKeys";

type TabKey = "heads" | "photos";
type PendingSwap = { playerIndex: number; sourcePid: number };
type PendingPhoto = {
  pid: number;
  dataURL: string;
  name: string;
  width: number;
  height: number;
  alphaUnique: number;
  allOpaque: boolean;
};
type PhotoFilter = "all" | "with" | "without" | "extras";

function hexDigits(pid: number): string {
  return pid.toString(16).padStart(4, "0");
}

function hex4(pid: number): string {
  return "0x" + hexDigits(pid);
}

function pad4(pid: number): string {
  return String(pid).padStart(4, "0");
}

function basename(path: string): string {
  return path.split(/[\\/]/).pop() || path;
}

function encodeQuery(params: Record<string, string | number>): string {
  return Object.entries(params)
    .map(([k, v]) => `${encodeURIComponent(k)}=${encodeURIComponent(String(v))}`)
    .join("&");
}

function headPreviewURL(pid: number, entry: string, width: number, revision: number): string {
  return `/api/heads/preview?${encodeQuery({ pid, entry, w: width, v: revision })}`;
}

function photoPreviewURL(pid: number, width: number, revision: number): string {
  return `/api/photos/preview?${encodeQuery({ pid, w: width, v: revision })}`;
}

function defaultHeadEntry(entries: Array<{ name: string }> | null | undefined): string {
  const list = entries ?? [];
  const cm = list.find((e) => e.name.toLowerCase().includes("cm"));
  return (cm ?? list[0])?.name ?? "";
}

function transparentPNGDataURL(): string {
  const canvas = document.createElement("canvas");
  canvas.width = 256;
  canvas.height = 256;
  const ctx = canvas.getContext("2d");
  if (ctx) {
    ctx.clearRect(0, 0, 256, 256);
  }
  return canvas.toDataURL("image/png");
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

function LazyThumb(props: { src: string; alt: string; failedText?: string; className?: string }) {
  const { src, alt, failedText, className } = props;
  const holderRef = useRef<HTMLDivElement>(null);
  const [visible, setVisible] = useState(false);
  const [loadedSrc, setLoadedSrc] = useState<string | null>(null);
  const [failedSrc, setFailedSrc] = useState<string | null>(null);
  const loading = Boolean(src) && loadedSrc !== src && failedSrc !== src;
  const failed = !src || failedSrc === src;

  useEffect(() => {
    const el = holderRef.current;
    if (!el) return;
    if (typeof IntersectionObserver === "undefined") {
      setVisible(true);
      return;
    }
    const observer = new IntersectionObserver(
      (entries) => {
        if (entries.some((entry) => entry.isIntersecting)) {
          setVisible(true);
          observer.disconnect();
        }
      },
      { rootMargin: "300px 0px" },
    );
    observer.observe(el);
    return () => observer.disconnect();
  }, []);

  return (
    <div
      ref={holderRef}
      className={cx(
        "checkerboard relative flex w-full items-center justify-center overflow-hidden rounded-lg border border-ink-700/80",
        className ?? "h-24",
      )}
    >
      {visible && src ? (
        <img
          src={src}
          alt={alt}
          loading="lazy"
          decoding="async"
          draggable={false}
          onLoad={() => setLoadedSrc(src)}
          onError={() => setFailedSrc(src)}
          className={cx(
            "max-h-full max-w-full object-contain transition-opacity duration-150",
            loadedSrc === src ? "opacity-100" : "opacity-0",
          )}
        />
      ) : null}
      {loading ? (
        <span className="pointer-events-none absolute inset-0 flex items-center justify-center text-[10px] text-slate-500">
          {visible ? "Carregando…" : ""}
        </span>
      ) : null}
      {failed ? (
        <span className="px-2 text-center text-[10px] leading-tight text-slate-500">{failedText ?? "Sem prévia"}</span>
      ) : null}
    </div>
  );
}

function Meta(props: { label: string; value: string; mono?: boolean; className?: string }) {
  return (
    <div className={cx("rounded-lg border border-ink-800/80 bg-ink-900/50 px-2.5 py-1.5", props.className)}>
      <div className="text-[9px] font-semibold uppercase tracking-wider text-slate-500">{props.label}</div>
      <div className={cx("mt-0.5 break-words text-[11px] text-slate-200", props.mono ? "font-mono" : "")}>
        {props.value}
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

export function HeadsPage(props: { onToast: (kind: "ok" | "err", text: string) => void }) {
  const { onToast } = props;
  const [tab, setTab] = useState<TabKey>("heads");
  const [statusMsg, setStatusMsg] = useState("");

  // ------------------------------------------------------------------ heads
  const [headsCatalog, setHeadsCatalog] = useState<HeadsCatalog | null>(null);
  const [headsLoading, setHeadsLoading] = useState(true);
  const [headsError, setHeadsError] = useState<string | null>(null);
  const [playerFilter, setPlayerFilter] = useState("");
  const [headFilter, setHeadFilter] = useState("");
  const [selectedPlayer, setSelectedPlayer] = useState<number | null>(null);
  const [selectedHeadPid, setSelectedHeadPid] = useState<number | null>(null);
  const [pendingSwaps, setPendingSwaps] = useState<PendingSwap[]>([]);
  const [headRevision, setHeadRevision] = useState(0);
  const [headReloadToken, setHeadReloadToken] = useState(0);

  const [texInfo, setTexInfo] = useState<HeadTextureInfo | null>(null);
  const [texLoading, setTexLoading] = useState(false);
  const [texError, setTexError] = useState<string | null>(null);
  const [selectedEntry, setSelectedEntry] = useState("");
  const [texBusy, setTexBusy] = useState<"import" | "export" | null>(null);

  const [instructionsOpen, setInstructionsOpen] = useState(false);
  const [instructionsText, setInstructionsText] = useState("");
  const [instructionsBusy, setInstructionsBusy] = useState<"generate" | "export" | null>(null);

  const headsLoadedRef = useRef(false);

  // ----------------------------------------------------------------- photos
  const [photosCatalog, setPhotosCatalog] = useState<PhotosCatalog | null>(null);
  const [photosError, setPhotosError] = useState<string | null>(null);
  const [photosLoaded, setPhotosLoaded] = useState(false);
  const photosRequestedRef = useRef(false);
  const [photoQuery, setPhotoQuery] = useState("");
  const [photoFilter, setPhotoFilter] = useState<PhotoFilter>("all");
  const [selectedPhotoKey, setSelectedPhotoKey] = useState<string | null>(null);
  const [navScope, setNavScope] = useState<"players" | "heads">("players");
  const photoGridRef = useRef<HTMLDivElement>(null);
  const [pendingPhotos, setPendingPhotos] = useState<Record<number, PendingPhoto>>({});
  const [photoRevision, setPhotoRevision] = useState(0);
  const [savingPhotos, setSavingPhotos] = useState(false);
  const [photoBusy, setPhotoBusy] = useState<"import" | "export" | null>(null);

  const loadHeadsCatalog = useCallback(async (showSpinner: boolean) => {
    if (showSpinner) {
      setHeadsLoading(true);
      setHeadsError(null);
    }
    try {
      const res = await EditorService.HeadsCatalog();
      const next: HeadsCatalog = {
        players: res.players ?? [],
        heads: res.heads ?? [],
        filetbl_count: res.filetbl_count,
        filetbl_sha256: res.filetbl_sha256,
      };
      setHeadsCatalog(next);
      setHeadsError(null);
    } catch (err) {
      setHeadsError(errorText(err));
    } finally {
      if (showSpinner) setHeadsLoading(false);
    }
  }, []);

  const loadPhotosCatalog = useCallback(async (showSpinner: boolean) => {
    if (showSpinner) {
      setPhotosError(null);
    }
    try {
      const res = await EditorService.PhotosCatalog();
      const next: PhotosCatalog = {
        rel: res.rel,
        size: res.size,
        sha256: res.sha256,
        count: res.count,
        player_count: res.player_count,
        with_photo: res.with_photo,
        extras: res.extras,
        rows: res.rows ?? [],
      };
      setPhotosCatalog(next);
      setPhotosError(null);
      setPhotosLoaded(true);
    } catch (err) {
      setPhotosError(errorText(err));
    }
  }, []);

  useEffect(() => {
    if (headsLoadedRef.current) return;
    headsLoadedRef.current = true;
    void loadHeadsCatalog(true);
  }, [loadHeadsCatalog]);

  useEffect(() => {
    if (tab !== "photos" || photosLoaded || photosRequestedRef.current) return;
    photosRequestedRef.current = true;
    void loadPhotosCatalog(true).finally(() => {
      photosRequestedRef.current = false;
    });
  }, [tab, photosLoaded, loadPhotosCatalog]);

  // ------------------------------------------------------------ heads derived
  const headPlayers = useMemo(() => headsCatalog?.players ?? [], [headsCatalog]);
  const availableHeads = useMemo(() => headsCatalog?.heads ?? [], [headsCatalog]);

  const headPlayerByIndex = useMemo(() => {
    const map = new Map<number, HeadPlayerRow>();
    for (const p of headPlayers) map.set(p.player_index, p);
    return map;
  }, [headPlayers]);

  const filteredPlayers = useMemo(() => {
    const q = normalize(playerFilter.trim());
    if (!q) return headPlayers;
    return headPlayers.filter((p) =>
      normalize(
        `${p.name} ${p.team} ${p.player_index} ${p.pid} ${hex4(p.pid)} ${p.head_file} ${p.texture_file}`,
      ).includes(q),
    );
  }, [headPlayers, playerFilter]);

  const filteredHeads = useMemo(() => {
    const q = normalize(headFilter.trim());
    if (!q) return availableHeads;
    return availableHeads.filter((h) =>
      normalize(`${h.hex} ${h.pid} ${h.head_file} ${h.tex_file} ${h.player_name}`).includes(q),
    );
  }, [availableHeads, headFilter]);

  const selectedHeadIndex = useMemo(() => {
    if (selectedHeadPid === null) return undefined;
    const idx = filteredHeads.findIndex((h) => h.pid === selectedHeadPid);
    return idx >= 0 ? idx : undefined;
  }, [filteredHeads, selectedHeadPid]);

  const playerRow = useMemo(
    () => (selectedPlayer === null ? null : headPlayerByIndex.get(selectedPlayer) ?? null),
    [headPlayerByIndex, selectedPlayer],
  );
  const headRow = useMemo(
    () => (selectedHeadPid === null ? null : availableHeads.find((h) => h.pid === selectedHeadPid) ?? null),
    [availableHeads, selectedHeadPid],
  );
  const pendingByPlayer = useMemo(() => {
    const map = new Map<number, PendingSwap>();
    for (const s of pendingSwaps) map.set(s.playerIndex, s);
    return map;
  }, [pendingSwaps]);
  const playerPendingSwap = selectedPlayer === null ? undefined : pendingByPlayer.get(selectedPlayer);

  const texEntries = texInfo?.entries ?? [];
  const texEntryInfo = texEntries.find((e) => e.name === selectedEntry) ?? null;

  useEffect(() => {
    if (selectedHeadPid === null) {
      setTexInfo(null);
      setTexError(null);
      setTexLoading(false);
      setSelectedEntry("");
      return;
    }
    let cancelled = false;
    setTexInfo(null);
    setTexError(null);
    setTexLoading(true);
    EditorService.HeadTextureInfo(selectedHeadPid)
      .then((info) => {
        if (cancelled) return;
        setTexInfo(info);
        const entries = info.entries ?? [];
        setSelectedEntry(defaultHeadEntry(entries));
      })
      .catch((err) => {
        if (cancelled) return;
        setTexInfo(null);
        setSelectedEntry("");
        setTexError(errorText(err));
      })
      .finally(() => {
        if (!cancelled) setTexLoading(false);
      });
    return () => {
      cancelled = true;
    };
  }, [selectedHeadPid, headReloadToken]);

  // ----------------------------------------------------------- photos derived
  const photoRows = useMemo(() => photosCatalog?.rows ?? [], [photosCatalog]);
  const photoByKey = useMemo(() => {
    const map = new Map<string, PhotoRow>();
    for (const r of photoRows) map.set(r.key, r);
    return map;
  }, [photoRows]);

  const photoCounts = useMemo(() => {
    let withPhoto = 0;
    let extras = 0;
    for (const r of photoRows) {
      if (r.has_photo) withPhoto += 1;
      if (r.kind === "extra") extras += 1;
    }
    return { withPhoto, without: photoRows.length - withPhoto, extras };
  }, [photoRows]);

  const filteredPhotos = useMemo(() => {
    const q = normalize(photoQuery.trim());
    return photoRows.filter((row) => {
      if (photoFilter === "with" && !row.has_photo) return false;
      if (photoFilter === "without" && row.has_photo) return false;
      if (photoFilter === "extras" && row.kind !== "extra") return false;
      if (!q) return true;
      return normalize(
        `${row.name} ${row.team} ${row.hex} ${row.pid} ${row.entry} ${row.kind} ${row.player_index}`,
      ).includes(q);
    });
  }, [photoRows, photoQuery, photoFilter]);

  const selectedPhoto = selectedPhotoKey ? photoByKey.get(selectedPhotoKey) ?? null : null;
  const pendingPhotoList = useMemo(
    () => Object.values(pendingPhotos).sort((a, b) => a.pid - b.pid),
    [pendingPhotos],
  );
  const pendingPhotoCount = pendingPhotoList.length;

  // ------------------------------------------------------------- head actions
  const selectPlayer = (p: HeadPlayerRow) => {
    setSelectedPlayer(p.player_index);
    // Mantém o vínculo jogador → head atual: ao escolher o jogador, localiza
    // automaticamente o headXXXX.big/.tex dele na lista e abre a textura.
    if (p.has_head) {
      setSelectedHeadPid(p.pid);
      setStatusMsg(
        `Jogador selecionado: ${p.name} (ID ${p.player_index}, PID ${p.pid}) — head atual ${p.texture_file || p.head_file}`,
      );
    } else {
      setSelectedHeadPid(null);
      setStatusMsg(
        `Jogador selecionado: ${p.name} (ID ${p.player_index}, PID ${p.pid}) — sem head no filetbl`,
      );
    }
  };

  const selectHead = (h: HeadAvailableRow) => {
    setSelectedHeadPid(h.pid);
    setStatusMsg(`Head selecionado: PID ${h.pid} (${h.hex})${h.has_tex ? "" : " — sem textura .tex"}`);
  };

  const assignHead = () => {
    if (!playerRow) {
      onToast("err", "Escolha um jogador na lista à esquerda.");
      return;
    }
    if (!headRow) {
      onToast("err", "Escolha um head disponível na lista.");
      return;
    }
    if (headRow.pid === playerRow.pid) {
      onToast("err", "Este jogador já usa esse head.");
      return;
    }
    setPendingSwaps((prev) => {
      const next = prev.filter((s) => s.playerIndex !== playerRow.player_index);
      next.push({ playerIndex: playerRow.player_index, sourcePid: headRow.pid });
      return next;
    });
    setStatusMsg(
      `Agendado: ${playerRow.name} receberá head${hexDigits(headRow.pid)}.big (PID ${headRow.pid}) — nada foi gravado`,
    );
  };

  const removeSwap = (playerIndex: number) => {
    setPendingSwaps((prev) => prev.filter((s) => s.playerIndex !== playerIndex));
    setStatusMsg("Troca removida (nada foi gravado).");
  };

  const clearSwaps = () => {
    if (!pendingSwaps.length) return;
    if (!window.confirm("Remover todas as trocas agendadas?")) return;
    setPendingSwaps([]);
    setStatusMsg("Trocas canceladas.");
  };

  const swapRequests = (): HeadSwapRequest[] =>
    pendingSwaps.map((s) => ({ player_index: s.playerIndex, source_pid: s.sourcePid }));

  const generateInstructions = async () => {
    if (!pendingSwaps.length) {
      onToast("err", "Nenhuma troca agendada.");
      return;
    }
    setInstructionsBusy("generate");
    try {
      const text = await EditorService.HeadSwapInstructions(swapRequests());
      setInstructionsText(text);
      setInstructionsOpen(true);
      setStatusMsg("Instruções de troca geradas.");
    } catch (err) {
      onToast("err", `Erro ao gerar instruções: ${errorText(err)}`);
    } finally {
      setInstructionsBusy(null);
    }
  };

  const exportInstructions = async () => {
    if (!pendingSwaps.length) {
      onToast("err", "Nenhuma troca agendada.");
      return;
    }
    setInstructionsBusy("export");
    try {
      const dest = await EditorService.ExportHeadSwapInstructions(swapRequests());
      if (dest) {
        setStatusMsg(`Instruções exportadas: ${dest}`);
        onToast("ok", `Instruções salvas em ${dest}`);
      }
    } catch (err) {
      onToast("err", `Erro ao exportar instruções: ${errorText(err)}`);
    } finally {
      setInstructionsBusy(null);
    }
  };

  const copyInstructions = async () => {
    try {
      if (navigator.clipboard?.writeText) {
        await navigator.clipboard.writeText(instructionsText);
      } else {
        const area = document.createElement("textarea");
        area.value = instructionsText;
        area.style.position = "fixed";
        area.style.opacity = "0";
        document.body.appendChild(area);
        area.select();
        document.execCommand("copy");
        area.remove();
      }
      onToast("ok", "Instruções copiadas para a área de transferência.");
    } catch (err) {
      onToast("err", `Não foi possível copiar: ${errorText(err)}`);
    }
  };

  const importHeadPng = async () => {
    if (!headRow || !texInfo || !selectedEntry || texBusy) return;
    const pid = headRow.pid;
    const entry = selectedEntry;
    setTexBusy("import");
    try {
      const pick = await EditorService.PickHeadImage(pid, entry);
      if (pick.cancelled || !pick.path) return;
      let resize = false;
      if (pick.needs_resize) {
        const ok = window.confirm(
          `${pick.entry || entry} tem ${pick.target_width}×${pick.target_height}; o PNG tem ${pick.width}×${pick.height}.\n\nRedimensionar para ${pick.target_width}×${pick.target_height}?`,
        );
        if (!ok) return;
        resize = true;
      }
      const ok2 = window.confirm(
        `O arquivo ${texInfo.tex_file} será reescrito (só a entrada ${pick.entry || entry}), com backup verificado. Continuar?`,
      );
      if (!ok2) return;
      const saved = await EditorService.SaveHeadTexture(pid, entry, pick.path, resize, pick.tex_sha256);
      setHeadRevision((r) => r + 1);
      setHeadReloadToken((t) => t + 1);
      await loadHeadsCatalog(false);
      const backupName = basename(saved.backup);
      const msg = `Textura salva em ${saved.tex_file} (${saved.entry}) ${saved.width}×${saved.height}${
        saved.resized ? " redimensionada" : ""
      } · backup ${backupName}`;
      setStatusMsg(msg);
      onToast("ok", msg);
    } catch (err) {
      const msg = `Erro ao importar textura: ${errorText(err)}`;
      onToast("err", msg);
      setStatusMsg(msg);
    } finally {
      setTexBusy(null);
    }
  };

  const exportHeadPng = async () => {
    if (!headRow || !selectedEntry || texBusy) return;
    setTexBusy("export");
    try {
      const stem = (texInfo?.tex_file ?? `head${hexDigits(headRow.pid)}.tex`).replace(/\.[^.]+$/, "");
      const suggested = `${stem}_${selectedEntry.replace(/\.[^.]+$/, "")}.png`;
      const dest = await EditorService.ExportHeadTexture(headRow.pid, selectedEntry, suggested);
      if (dest) {
        setStatusMsg(`Textura exportada: ${dest}`);
        onToast("ok", `PNG exportado: ${dest}`);
      }
    } catch (err) {
      onToast("err", `Erro ao exportar textura: ${errorText(err)}`);
    } finally {
      setTexBusy(null);
    }
  };

  // ------------------------------------------------------------ photo actions
  const selectPhoto = (row: PhotoRow) => {
    setSelectedPhotoKey(row.key);
    setStatusMsg(`Foto selecionada: ${row.name} · ${row.entry}`);
  };

  // Navegação por setas: lista de jogadores, lista de heads (o foco/clique
  // define qual das duas listas lado a lado responde) e grade de fotos.
  const selectedPlayerIndex =
    selectedPlayer === null ? -1 : filteredPlayers.findIndex((p) => p.player_index === selectedPlayer);
  const selectedPhotoIndex = selectedPhotoKey ? filteredPhotos.findIndex((r) => r.key === selectedPhotoKey) : -1;
  useListKeys({
    enabled: tab === "heads" && navScope === "players",
    count: filteredPlayers.length,
    active: selectedPlayerIndex,
    onSelect: (i) => {
      const p = filteredPlayers[i];
      if (p) selectPlayer(p);
    },
  });
  useListKeys({
    enabled: tab === "heads" && navScope === "heads",
    count: filteredHeads.length,
    active: selectedHeadIndex ?? -1,
    onSelect: (i) => {
      const h = filteredHeads[i];
      if (h) selectHead(h);
    },
  });
  useListKeys({
    enabled: tab === "photos",
    count: filteredPhotos.length,
    active: selectedPhotoIndex,
    onSelect: (i) => {
      const row = filteredPhotos[i];
      if (row) selectPhoto(row);
    },
    containerRef: photoGridRef,
  });

  const importPhoto = async (row: PhotoRow) => {
    if (photoBusy) return;
    setPhotoBusy("import");
    try {
      const pick = await EditorService.PickPhotoPNG(row.pid);
      if (pick.cancelled || !pick.dataURL) return;
      if (pick.all_opaque) {
        const ok = window.confirm(
          "A imagem parece não ter canal alpha (tudo opaco). O jogo exige fundo transparente. Continuar mesmo assim?",
        );
        if (!ok) return;
      }
      setPendingPhotos((prev) => ({
        ...prev,
        [row.pid]: {
          pid: row.pid,
          dataURL: pick.dataURL,
          name: pick.name || `phot${pad4(row.pid)}.png`,
          width: pick.width,
          height: pick.height,
          alphaUnique: pick.alpha_unique,
          allOpaque: pick.all_opaque,
        },
      }));
      setStatusMsg(
        `PNG importado para PID ${row.pid} (${pick.width}×${pick.height}). Nada foi gravado ainda; use Salvar fotos.`,
      );
    } catch (err) {
      const msg = `Erro ao importar foto: ${errorText(err)}`;
      onToast("err", msg);
      setStatusMsg(msg);
    } finally {
      setPhotoBusy(null);
    }
  };

  const exportPhoto = async (row: PhotoRow, pending?: PendingPhoto) => {
    if (photoBusy) return;
    setPhotoBusy("export");
    try {
      const dest = await EditorService.ExportPhotoPNG(row.pid, pending?.dataURL ?? "", `phot${pad4(row.pid)}.png`);
      if (dest) {
        setStatusMsg(`Foto exportada: ${dest}`);
        onToast("ok", `PNG exportado: ${dest}`);
      }
    } catch (err) {
      onToast("err", `Erro ao exportar foto: ${errorText(err)}`);
    } finally {
      setPhotoBusy(null);
    }
  };

  const restorePhoto = (row: PhotoRow) => {
    setPendingPhotos((prev) => {
      if (!(row.pid in prev)) return prev;
      const next = { ...prev };
      delete next[row.pid];
      return next;
    });
    setStatusMsg("Foto original restaurada (nada foi gravado).");
  };

  const clearPhoto = (row: PhotoRow) => {
    try {
      const dataURL = transparentPNGDataURL();
      setPendingPhotos((prev) => ({
        ...prev,
        [row.pid]: {
          pid: row.pid,
          dataURL,
          name: "(transparente)",
          width: 256,
          height: 256,
          alphaUnique: 1,
          allOpaque: false,
        },
      }));
      setStatusMsg(`Foto ${row.pid} limpa (totalmente transparente) — pendente; use Salvar fotos.`);
    } catch (err) {
      onToast("err", `Erro ao gerar PNG transparente: ${errorText(err)}`);
    }
  };

  const discardPendingPhotos = () => {
    if (!pendingPhotoCount) return;
    if (!window.confirm(`Descartar ${pendingPhotoCount} foto(s) pendente(s)? Nada será gravado.`)) return;
    setPendingPhotos({});
    setStatusMsg("Fotos pendentes descartadas (nada foi gravado).");
  };

  const savePhotos = async () => {
    const list = pendingPhotoList;
    if (!list.length || savingPhotos) return;
    const lines =
      list
        .slice(0, 12)
        .map((p) => `phot${pad4(p.pid)}.bct — ${p.name}`)
        .join("\n") + (list.length > 12 ? `\n… +${list.length - 12}` : "");
    const target = photosCatalog?.rel ?? "photos.big";
    if (
      !window.confirm(
        `Salvar ${list.length} foto(s) em ${target}?\n\n${lines}\n\nBackup verificado + rename atômico.`,
      )
    ) {
      return;
    }
    setSavingPhotos(true);
    try {
      const uploads: PhotoUpload[] = list.map((p) => ({ pid: p.pid, dataURL: p.dataURL }));
      const res = await EditorService.SavePhotos(uploads);
      setPendingPhotos((prev) => {
        const next = { ...prev };
        for (const p of list) {
          if (next[p.pid] && next[p.pid].dataURL === p.dataURL) delete next[p.pid];
        }
        return next;
      });
      setPhotoRevision((r) => r + 1);
      await loadPhotosCatalog(false);
      const newNames = res.new_names ?? [];
      const msg = `${res.saved_names?.length ?? list.length} foto(s) salva(s) em ${res.rel} · ${formatBytes(
        res.size,
      )} · SHA ${shortHash(res.sha256)} · backup ${basename(res.backup)}${
        newNames.length ? ` · novas: ${newNames.slice(0, 3).join(", ")}${newNames.length > 3 ? "…" : ""}` : ""
      }`;
      setStatusMsg(msg);
      onToast("ok", msg);
    } catch (err) {
      const msg = `Erro ao salvar fotos: ${errorText(err)}`;
      onToast("err", msg);
      setStatusMsg(msg);
    } finally {
      setSavingPhotos(false);
    }
  };

  // ------------------------------------------------------------------- render
  const headsSub = headsCatalog
    ? `${headsCatalog.players?.length ?? 0} jogadores · ${headsCatalog.heads?.length ?? 0} heads disponíveis`
    : "catálogo de heads 3D";
  const photosSub = photosCatalog
    ? `${photosCatalog.count} fotos · ${photosCatalog.player_count} jogadores · ${photosCatalog.extras} extras`
    : "photos.big (carregado ao abrir)";

  return (
    <div className="flex h-full min-h-0 flex-col">
      <div className="flex flex-wrap items-end gap-1 border-b border-ink-700/70 bg-ink-900/45 px-4 pt-1.5">
        <TabButton
          active={tab === "heads"}
          onClick={() => {
            setTab("heads");
            setStatusMsg("");
          }}
          label="Heads 3D"
          sub={headsSub}
          icon={<IconFace className="h-[18px] w-[18px]" />}
        />
        <TabButton
          active={tab === "photos"}
          onClick={() => {
            setTab("photos");
            setStatusMsg("");
          }}
          label="Fotos 2D"
          sub={photosSub}
          icon={<IconCamera className="h-[18px] w-[18px]" />}
          badge={pendingPhotoCount}
        />
        <div className="ml-auto hidden max-w-[430px] pb-2 text-right text-[10px] leading-snug text-slate-500 lg:block">
          Heads: trocas são instruções manuais; importar PNG reescreve a textura com backup. Fotos: lote em{" "}
          <code className="font-mono text-slate-400">photos.big</code> com backup.
        </div>
      </div>

      {tab === "heads" ? (
        headsLoading && !headsCatalog ? (
          <div className="flex min-h-0 flex-1 flex-col items-center justify-center gap-3">
            <div className="h-9 w-9 animate-spin rounded-full border-2 border-ink-600 border-t-accent-500" />
            <div className="text-sm font-medium text-slate-300">Lendo jogadores, filetbl e heads…</div>
            <div className="text-xs text-slate-500">Mapeamento de heads 3D e texturas .tex (somente leitura)</div>
          </div>
        ) : headsError && !headsCatalog ? (
          <div className="flex min-h-0 flex-1 items-center justify-center p-8">
            <div className="max-w-xl rounded-2xl border border-rose-500/30 bg-ink-850/80 p-6 shadow-2xl">
              <div className="text-lg font-bold text-rose-300">Não foi possível carregar os heads</div>
              <p className="mt-2 whitespace-pre-wrap text-sm text-slate-300">{headsError}</p>
              <div className="mt-4 flex justify-end">
                <Button tone="primary" onClick={() => void loadHeadsCatalog(true)}>
                  Tentar novamente
                </Button>
              </div>
            </div>
          </div>
        ) : headsCatalog ? (
          <div className="flex min-h-0 flex-1 flex-col">
            {headsError ? (
              <div className="flex items-center gap-2 border-b border-rose-500/30 bg-rose-500/10 px-4 py-2 text-xs text-rose-200">
                <span className="min-w-0 flex-1 truncate">Falha ao recarregar heads: {headsError}</span>
                <button
                  type="button"
                  className="font-semibold text-rose-100 underline hover:text-white"
                  onClick={() => void loadHeadsCatalog(false)}
                >
                  Tentar novamente
                </button>
              </div>
            ) : null}
            <div className="flex min-h-0 flex-1">
              {/* Jogadores */}
              <aside className="flex w-[292px] shrink-0 flex-col border-r border-ink-700/70 bg-ink-900/30">
                <div className="space-y-1.5 border-b border-ink-700/70 px-3 py-2.5">
                  <div className="flex items-center justify-between gap-2">
                    <span className={labelCls}>Jogadores ({headPlayers.length})</span>
                    <Badge tone="info">
                      {filteredPlayers.length}/{headPlayers.length}
                    </Badge>
                  </div>
                  <div className="relative">
                    <span className="pointer-events-none absolute left-3 top-1/2 -translate-y-1/2 text-slate-500">
                      <IconSearch className="h-4 w-4" />
                    </span>
                    <input
                      className={inputCls + " pl-9"}
                      placeholder="Buscar nome, time, ID ou PID…"
                      value={playerFilter}
                      onChange={(e) => setPlayerFilter(e.target.value)}
                    />
                  </div>
                </div>
                {filteredPlayers.length === 0 ? (
                  <div className="p-4 text-center text-[11px] text-slate-500">Nenhum jogador encontrado.</div>
                ) : (
                  <div
                    className="flex min-h-0 flex-1 flex-col"
                    onPointerDown={() => setNavScope("players")}
                    onFocus={() => setNavScope("players")}
                  >
                  <VirtualList
                    key={`players-${playerFilter}`}
                    items={filteredPlayers}
                    rowHeight={56}
                    className="min-h-0 flex-1"
                    itemKey={(p) => p.player_index}
                    scrollToIndex={selectedPlayerIndex >= 0 ? selectedPlayerIndex : undefined}
                    render={(p) => {
                      const sel = p.player_index === selectedPlayer;
                      return (
                        <button
                          type="button"
                          onClick={() => selectPlayer(p)}
                          className={cx(
                            "flex h-full w-full items-center gap-2 border-b border-ink-800/70 px-3 text-left transition",
                            sel ? "bg-accent-500/15 shadow-inner" : "hover:bg-ink-800/60",
                          )}
                        >
                          <span className="w-7 shrink-0 font-mono text-[10px] text-slate-500">
                            {String(p.player_index).padStart(3, "0")}
                          </span>
                          <span className="min-w-0 flex-1">
                            <span
                              className={cx(
                                "block truncate text-[12px] font-semibold",
                                sel ? "text-accent-200" : "text-slate-200",
                              )}
                            >
                              {p.name}
                            </span>
                            <span className="block truncate text-[10px] text-slate-500">
                              {p.team || "sem time"} · PID {p.pid} ({hex4(p.pid)})
                            </span>
                          </span>
                          {pendingByPlayer.has(p.player_index) ? (
                            <span
                              className="h-2 w-2 shrink-0 rounded-full bg-amber-400"
                              title="Troca pendente"
                            />
                          ) : null}
                          {!p.has_head ? (
                            <span className="shrink-0 text-[9px] text-slate-600" title="Sem head no filetbl">
                              sem head
                            </span>
                          ) : null}
                        </button>
                      );
                    }}
                  />
                  </div>
                )}
              </aside>

              {/* Heads disponíveis + trocas pendentes */}
              <section className="flex min-w-0 flex-1 flex-col">
                <div className="border-b border-ink-700/70 bg-ink-900/20 px-3 py-2.5">
                  {playerRow ? (
                    <div className="space-y-0.5">
                      <div className="flex flex-wrap items-center gap-1.5">
                        <span className="truncate text-sm font-bold text-slate-100">{playerRow.name}</span>
                        <Badge tone="neutral">ID {playerRow.player_index}</Badge>
                        {playerRow.team ? <Badge tone="info">{playerRow.team}</Badge> : null}
                      </div>
                      <div className="font-mono text-[11px] text-slate-400">
                        PID {playerRow.pid} ({hex4(playerRow.pid)}) · head atual:{" "}
                        {playerRow.has_head ? `head${hexDigits(playerRow.pid)}.big` : "nenhum (fora do filetbl)"}
                      </div>
                      {playerPendingSwap ? (
                        <div className="text-[11px] font-semibold text-amber-300">
                          → troca pendente para head{hexDigits(playerPendingSwap.sourcePid)}.big (PID{" "}
                          {playerPendingSwap.sourcePid})
                        </div>
                      ) : null}
                    </div>
                  ) : (
                    <div className="text-xs text-slate-500">
                      Selecione um jogador na lista à esquerda para ver o head atual e agendar uma troca.
                    </div>
                  )}
                </div>

                <div className="flex flex-wrap items-center gap-2 border-b border-ink-700/70 px-3 py-2">
                  <span className={labelCls}>
                    Heads disponíveis ({filteredHeads.length}/{availableHeads.length})
                  </span>
                  <div className="relative ml-auto min-w-[140px] max-w-[190px] flex-1">
                    <span className="pointer-events-none absolute left-2.5 top-1/2 -translate-y-1/2 text-slate-500">
                      <IconSearch className="h-3.5 w-3.5" />
                    </span>
                    <input
                      className={inputCls + " py-1 pl-8 text-xs"}
                      placeholder="Buscar head…"
                      value={headFilter}
                      onChange={(e) => setHeadFilter(e.target.value)}
                    />
                  </div>
                  <Button
                    tone="primary"
                    disabled={!playerRow || !headRow || playerRow.pid === headRow.pid}
                    onClick={assignHead}
                    title="Agendar a troca do head do jogador selecionado pelo head disponível selecionado"
                  >
                    Atribuir head
                  </Button>
                </div>

                {filteredHeads.length === 0 ? (
                  <div className="p-4 text-center text-[11px] text-slate-500">
                    Nenhum head disponível encontrado na pasta heads/.
                  </div>
                ) : (
                  <div
                    className="flex min-h-0 flex-1 flex-col"
                    onPointerDown={() => setNavScope("heads")}
                    onFocus={() => setNavScope("heads")}
                  >
                  <VirtualList
                    key={`heads-${headFilter}`}
                    items={filteredHeads}
                    rowHeight={48}
                    className="min-h-0 flex-1"
                    itemKey={(h) => h.pid}
                    scrollToIndex={selectedHeadIndex}
                    render={(h) => {
                      const sel = h.pid === selectedHeadPid;
                      const inUse = Boolean(playerRow && playerRow.pid === h.pid);
                      const swapTarget = Boolean(playerPendingSwap && playerPendingSwap.sourcePid === h.pid);
                      return (
                        <button
                          type="button"
                          onClick={() => selectHead(h)}
                          className={cx(
                            "flex h-full w-full items-center gap-2 border-b border-ink-800/70 px-3 text-left transition",
                            sel ? "bg-accent-500/15 shadow-inner" : "hover:bg-ink-800/60",
                          )}
                        >
                          <span
                            className={cx(
                              "w-12 shrink-0 font-mono text-[11px] font-semibold",
                              sel ? "text-accent-300" : "text-slate-300",
                            )}
                          >
                            {h.hex}
                          </span>
                          <span className="min-w-0 flex-1">
                            <span className="block truncate font-mono text-[10px] text-slate-400">
                              {h.tex_file || `${h.head_file} (sem .tex)`}
                            </span>
                            <span className="block truncate text-[10px] text-slate-500">
                              {h.player_name || "sem jogador no players.bcd"} · {formatBytes(h.head_size)}
                            </span>
                          </span>
                          <span className="flex shrink-0 items-center gap-1">
                            {inUse ? <Badge tone="gold">atual</Badge> : null}
                            {swapTarget ? <Badge tone="warn">destino</Badge> : null}
                            {h.has_tex ? (
                              <span className="text-[9px] font-semibold text-emerald-400" title="Textura .tex presente">
                                TEX ✔
                              </span>
                            ) : (
                              <span className="text-[9px] font-semibold text-rose-400" title="Sem textura .tex">
                                sem TEX
                              </span>
                            )}
                          </span>
                        </button>
                      );
                    }}
                  />
                  </div>
                )}

                <div className="border-t border-ink-700/70 bg-ink-900/35">
                  <div className="flex flex-wrap items-center gap-2 border-b border-ink-800/70 px-3 py-2">
                    <span className={labelCls}>Trocas pendentes ({pendingSwaps.length})</span>
                    <div className="ml-auto flex flex-wrap gap-1.5">
                      <Button
                        tone="ghost"
                        className="px-2 py-1 text-[11px]"
                        disabled={!pendingSwaps.length || instructionsBusy !== null}
                        onClick={() => void generateInstructions()}
                        title="Gerar o texto com os passos manuais de cópia e filetbl.txt"
                      >
                        <IconCopy className="h-3.5 w-3.5" />{" "}
                        {instructionsBusy === "generate" ? "Gerando…" : "Gerar instruções"}
                      </Button>
                      <Button
                        tone="ghost"
                        className="px-2 py-1 text-[11px]"
                        disabled={!pendingSwaps.length || instructionsBusy !== null}
                        onClick={() => void exportInstructions()}
                        title="Salvar as instruções em .txt pelo diálogo nativo"
                      >
                        <IconDownload className="h-3.5 w-3.5" /> Exportar .txt
                      </Button>
                      <Button
                        tone="ghost"
                        className="px-2 py-1 text-[11px]"
                        disabled={!pendingSwaps.length}
                        onClick={clearSwaps}
                      >
                        Limpar
                      </Button>
                    </div>
                  </div>
                  <div className="max-h-[126px] overflow-auto px-2 py-1.5">
                    {pendingSwaps.length === 0 ? (
                      <div className="px-1.5 py-1 text-[11px] leading-relaxed text-slate-500">
                        Nenhuma troca agendada. Selecione um jogador e um head disponível e clique em{" "}
                        <b className="text-slate-300">Atribuir head</b>. O editor não altera os arquivos de head: ele
                        gera instruções manuais.
                      </div>
                    ) : (
                      <ul className="space-y-1">
                        {pendingSwaps.map((s) => {
                          const p = headPlayerByIndex.get(s.playerIndex);
                          return (
                            <li
                              key={s.playerIndex}
                              className="flex items-center gap-2 rounded-lg border border-amber-500/25 bg-amber-500/5 px-2 py-1 text-[11px]"
                            >
                              <span className="min-w-0 flex-1 truncate text-slate-200">
                                {p?.name ?? `Jogador ${s.playerIndex}`}
                              </span>
                              <span className="shrink-0 font-mono text-[10px] text-slate-400">
                                {p ? `head${hexDigits(p.pid)}.big` : "?"} → head{hexDigits(s.sourcePid)}.big
                              </span>
                              <button
                                type="button"
                                onClick={() => removeSwap(s.playerIndex)}
                                className="shrink-0 rounded px-1 text-slate-500 transition hover:bg-rose-500/20 hover:text-rose-300"
                                title="Remover troca pendente"
                              >
                                ✕
                              </button>
                            </li>
                          );
                        })}
                      </ul>
                    )}
                  </div>
                </div>
              </section>

              {/* Textura .tex do head selecionado */}
              <aside className="flex w-[438px] shrink-0 flex-col overflow-auto border-l border-ink-700/80 bg-ink-900/45 p-4">
                {selectedHeadPid === null ? (
                  <EmptyState title="Selecione um head disponível">
                    Escolha um head na lista para inspecionar <b>headXXXX.tex</b>, ver a prévia com transparência,
                    importar um PNG (com redimensionamento opcional) ou exportar a textura como PNG.
                  </EmptyState>
                ) : (
                  <div className="flex flex-col gap-3">
                    <div className="flex items-start justify-between gap-2">
                      <div className="min-w-0">
                        <div className="truncate font-mono text-sm font-semibold text-slate-100">
                          head{hexDigits(selectedHeadPid)}.tex
                        </div>
                        <div className="truncate text-[11px] text-slate-500">
                          {headRow
                            ? `${headRow.hex} · PID ${headRow.pid} · ${headRow.player_name || "sem jogador"}`
                            : `PID ${selectedHeadPid}`}
                        </div>
                      </div>
                      <div className="flex shrink-0 flex-wrap justify-end gap-1">
                        <Badge tone="gold">Head 3D</Badge>
                        {texInfo ? <Badge tone="info">{texInfo.entries?.length ?? 0} textura(s)</Badge> : null}
                      </div>
                    </div>

                    {texLoading ? (
                      <div className="checkerboard flex h-[260px] w-full items-center justify-center rounded-xl border border-ink-700 text-xs text-slate-400">
                        Inspecionando textura…
                      </div>
                    ) : texError ? (
                      <div className="rounded-xl border border-rose-500/40 bg-rose-500/10 px-3 py-3 text-xs leading-relaxed text-rose-200">
                        <b>Sem prévia de textura:</b> {texError}
                      </div>
                    ) : texInfo ? (
                      <>
                        <div className="flex items-center gap-2">
                          <label
                            className="text-[11px] font-semibold uppercase tracking-wider text-slate-400"
                            htmlFor="head-entry-select"
                          >
                            Entrada
                          </label>
                          <select
                            id="head-entry-select"
                            className={selectCls + " min-w-0 flex-1 py-1 text-xs"}
                            value={selectedEntry}
                            onChange={(e) => setSelectedEntry(e.target.value)}
                            disabled={texBusy !== null || texEntries.length === 0}
                          >
                            {texEntries.map((e) => (
                              <option key={e.name} value={e.name}>
                                {`${e.name} · ${e.width}×${e.height} · fmt ${e.fmt}${
                                  e.mips > 0 ? ` · mips ${e.mips}` : ""
                                }`}
                              </option>
                            ))}
                          </select>
                        </div>

                        {selectedEntry ? (
                          <ZoomablePreview
                            src={headPreviewURL(selectedHeadPid, selectedEntry, 640, headRevision)}
                            alt={selectedEntry}
                            initialHeight={270}
                            checker
                            failedText="Não foi possível gerar a prévia da textura."
                          />
                        ) : (
                          <div className="checkerboard flex h-[200px] w-full items-center justify-center rounded-xl border border-ink-700 text-xs text-slate-400">
                            Nenhuma entrada de textura neste arquivo.
                          </div>
                        )}

                        <div className="flex flex-wrap items-center gap-2 border-t border-ink-800/80 pt-3">
                          <Button
                            tone="primary"
                            disabled={!texEntryInfo || texBusy !== null}
                            onClick={() => void importHeadPng()}
                            title="Escolher PNG, confirmar resize se necessário e gravar a textura com backup verificado"
                          >
                            <IconUpload className="h-4 w-4" />{" "}
                            {texBusy === "import" ? "Importando…" : "Importar PNG…"}
                          </Button>
                          <Button
                            tone="ghost"
                            disabled={!texEntryInfo || texBusy !== null}
                            onClick={() => void exportHeadPng()}
                            title="Exportar a textura escolhida como PNG"
                          >
                            <IconDownload className="h-4 w-4" />{" "}
                            {texBusy === "export" ? "Exportando…" : "Exportar PNG"}
                          </Button>
                        </div>

                        {texEntryInfo ? (
                          <div className="grid grid-cols-2 gap-2 text-xs">
                            <Meta label="Entrada" value={selectedEntry} mono className="col-span-2" />
                            <Meta label="Dimensões" value={`${texEntryInfo.width} × ${texEntryInfo.height}`} />
                            <Meta label="Formato" value={`fmt ${texEntryInfo.fmt} · mips ${texEntryInfo.mips}`} />
                            <Meta label="Comprimido" value={formatBytes(texEntryInfo.compressed_size)} />
                            <Meta label="Offset" value={String(texEntryInfo.data_offset)} />
                            <Meta
                              label="Arquivo .tex"
                              value={`${texInfo.tex_file} · ${formatBytes(texInfo.size)}`}
                              mono
                              className="col-span-2"
                            />
                            <Meta label="SHA-256" value={shortHash(texInfo.sha256)} mono className="col-span-2" />
                          </div>
                        ) : null}

                        <div className="rounded-xl border border-ink-700/70 bg-ink-900/50 px-3 py-2.5 text-[11px] leading-relaxed text-slate-400">
                          <b className="text-slate-300">Importação imediata:</b> a textura do rosto (normalmente{" "}
                          <code className="font-mono text-accent-300">head_cm</code>) é reescrita na hora após
                          confirmação, regenerando o nível 0 e toda a cadeia de mips 1..8 a partir da imagem
                          importada (sem herdar a arte antiga do doador) e preservando as demais entradas (ex.:{" "}
                          <code className="font-mono text-slate-300">head_nm</code>), com guarda do jogo fechado,
                          backup verificado e rename atômico. O redimensionamento (Lanczos) só ocorre com sua
                          confirmação.
                        </div>
                      </>
                    ) : null}
                  </div>
                )}
              </aside>
            </div>
          </div>
        ) : null
      ) : (
        <div className="flex min-h-0 flex-1">
          {/* Grade de fotos */}
          <div className="flex min-w-0 flex-1 flex-col">
            <div className="flex flex-wrap items-center gap-2 border-b border-ink-700/70 bg-ink-900/40 px-4 py-2.5">
              <div className="relative min-w-[150px] max-w-[320px] flex-1">
                <span className="pointer-events-none absolute left-3 top-1/2 -translate-y-1/2 text-slate-500">
                  <IconSearch className="h-4 w-4" />
                </span>
                <input
                  className={inputCls + " pl-9"}
                  placeholder="Buscar jogador, time, PID ou entrada…"
                  value={photoQuery}
                  onChange={(e) => setPhotoQuery(e.target.value)}
                />
              </div>
              <div className="w-[156px] shrink-0">
                <select
                  className={selectCls + " py-1.5 text-xs"}
                  value={photoFilter}
                  onChange={(e) => setPhotoFilter(e.target.value as PhotoFilter)}
                  title="Filtrar fotos"
                >
                  <option value="all">Todos ({photoRows.length})</option>
                  <option value="with">Com foto ({photoCounts.withPhoto})</option>
                  <option value="without">Sem foto ({photoCounts.without})</option>
                  <option value="extras">Extras ({photoCounts.extras})</option>
                </select>
              </div>
              <Badge tone="info">
                {filteredPhotos.length} / {photoRows.length}
              </Badge>
              {pendingPhotoCount > 0 ? (
                <Badge tone="warn">
                  {pendingPhotoCount} pendente{pendingPhotoCount === 1 ? "" : "s"}
                </Badge>
              ) : null}
              {pendingPhotoCount > 0 ? (
                <Button
                  tone="ghost"
                  disabled={savingPhotos}
                  onClick={discardPendingPhotos}
                  title="Descartar todas as fotos pendentes (nada foi gravado)"
                >
                  Descartar
                </Button>
              ) : null}
              <Button
                tone="primary"
                disabled={savingPhotos || pendingPhotoCount === 0}
                onClick={() => void savePhotos()}
                title="Montar e gravar photos.big com backup verificado e rename atômico"
              >
                {savingPhotos ? "Salvando…" : `Salvar fotos${pendingPhotoCount > 0 ? ` (${pendingPhotoCount})` : ""}`}
              </Button>
            </div>

            {photosError && photosCatalog ? (
              <div className="flex items-center gap-2 border-b border-rose-500/30 bg-rose-500/10 px-4 py-2 text-xs text-rose-200">
                <span className="min-w-0 flex-1 truncate">Falha ao recarregar fotos: {photosError}</span>
                <button
                  type="button"
                  className="font-semibold text-rose-100 underline hover:text-white"
                  onClick={() => void loadPhotosCatalog(false)}
                >
                  Tentar novamente
                </button>
              </div>
            ) : null}

            <div className="min-h-0 flex-1 overflow-auto p-4">
              {!photosCatalog && !photosError ? (
                <div className="flex h-full flex-col items-center justify-center gap-3">
                  <div className="h-9 w-9 animate-spin rounded-full border-2 border-ink-600 border-t-accent-500" />
                  <div className="text-sm font-medium text-slate-300">Lendo fotos de photos.big…</div>
                  <div className="text-xs text-slate-500">
                    Fotos BCT 256×256 e catálogo de jogadores (somente leitura até salvar)
                  </div>
                </div>
              ) : photosError && !photosCatalog ? (
                <div className="mx-auto mt-10 max-w-xl rounded-2xl border border-rose-500/30 bg-ink-850/80 p-6 shadow-2xl">
                  <div className="text-lg font-bold text-rose-300">Não foi possível carregar as fotos</div>
                  <p className="mt-2 whitespace-pre-wrap text-sm text-slate-300">{photosError}</p>
                  <div className="mt-4 flex justify-end">
                    <Button tone="primary" onClick={() => void loadPhotosCatalog(true)}>
                      Tentar novamente
                    </Button>
                  </div>
                </div>
              ) : filteredPhotos.length === 0 ? (
                <EmptyState title="Nenhuma foto encontrada">Ajuste o filtro ou o texto da busca.</EmptyState>
              ) : (
                <div ref={photoGridRef} className="grid grid-cols-2 gap-3 sm:grid-cols-3 lg:grid-cols-4 2xl:grid-cols-5">
                  {filteredPhotos.map((row, idx) => {
                    const pending = pendingPhotos[row.pid];
                    const selected = row.key === selectedPhotoKey;
                    const src =
                      pending?.dataURL ?? (row.has_photo ? photoPreviewURL(row.pid, 128, photoRevision) : "");
                    return (
                      <button
                        key={row.key}
                        type="button"
                        data-list-index={idx}
                        onClick={() => selectPhoto(row)}
                        title={`${row.name} · ${row.entry}${row.has_photo ? "" : " (sem foto)"}`}
                        className={cx(
                          "group flex flex-col gap-1.5 rounded-xl border p-2 text-left transition",
                          selected
                            ? "border-accent-500/80 bg-accent-500/10 shadow-lg shadow-accent-500/10"
                            : pending
                              ? "border-amber-500/50 bg-amber-500/5 hover:border-amber-400/70"
                              : "border-ink-700/80 bg-ink-850/60 hover:border-ink-600 hover:bg-ink-800/70",
                        )}
                      >
                        <div className="relative">
                          <LazyThumb
                            src={src}
                            alt={row.entry}
                            failedText={row.has_photo ? "Sem prévia" : "Sem foto"}
                            className="h-28"
                          />
                          <span className="pointer-events-none absolute left-1.5 top-1.5 rounded-md bg-ink-950/80 px-1.5 py-0.5 font-mono text-[9px] font-semibold text-slate-200 backdrop-blur">
                            {row.hex}
                          </span>
                          {row.kind === "extra" ? (
                            <span className="pointer-events-none absolute right-1.5 top-1.5 rounded-md bg-sky-500/80 px-1.5 py-0.5 text-[9px] font-semibold uppercase text-white">
                              extra
                            </span>
                          ) : null}
                          {pending ? (
                            <span
                              className="pointer-events-none absolute bottom-1.5 right-1.5 h-2.5 w-2.5 rounded-full bg-amber-400 shadow-[0_0_8px_rgba(251,191,36,0.8)]"
                              title="Foto pendente (ainda não gravada)"
                            />
                          ) : null}
                        </div>
                        <div className="flex items-center justify-between gap-1">
                          <span className="truncate text-[11px] font-semibold text-slate-200" title={row.name}>
                            {row.name}
                          </span>
                          {pending ? (
                            <span className="shrink-0 text-[9px] font-semibold text-amber-300">pendente</span>
                          ) : null}
                        </div>
                        <div className="flex items-center justify-between gap-1 text-[10px] text-slate-500">
                          <span className="truncate">{row.team || (row.kind === "extra" ? "foto extra" : "sem time")}</span>
                          <span className="shrink-0 font-mono">
                            {pending ? "novo" : row.has_photo ? `phot${pad4(row.pid)}` : "sem foto"}
                          </span>
                        </div>
                      </button>
                    );
                  })}
                </div>
              )}
            </div>
          </div>

          {/* Painel da foto selecionada */}
          <aside className="flex w-[424px] shrink-0 flex-col overflow-auto border-l border-ink-700/80 bg-ink-900/50 p-4">
            {selectedPhoto ? (
              (() => {
                const row = selectedPhoto;
                const pending = pendingPhotos[row.pid];
                const photoSrc = pending?.dataURL ?? (row.has_photo ? photoPreviewURL(row.pid, 512, photoRevision) : "");
                return (
                  <div className="flex flex-col gap-3">
                    <div className="flex items-start justify-between gap-2">
                      <div className="min-w-0">
                        <div className="truncate text-sm font-bold text-slate-100" title={row.name}>
                          {row.name}
                        </div>
                        <div className="truncate font-mono text-[10px] text-slate-500">
                          {row.hex} · PID {row.pid} · {row.entry}
                        </div>
                      </div>
                      <div className="flex shrink-0 flex-wrap justify-end gap-1">
                        <Badge tone={row.kind === "extra" ? "info" : "neutral"}>
                          {row.kind === "extra" ? "Foto extra" : "Jogador"}
                        </Badge>
                        <Badge tone={row.has_photo ? "ok" : "neutral"}>
                          {row.has_photo ? "Com foto" : "Sem foto"}
                        </Badge>
                        {pending ? <Badge tone="warn">Pendente</Badge> : null}
                      </div>
                    </div>

                    <ZoomablePreview
                      src={photoSrc}
                      alt={row.entry}
                      initialHeight={240}
                      checker
                      failedText={`Sem foto para PID ${row.pid}. Importe um PNG 256×256 com transparência.`}
                    />

                    {pending ? (
                      <div className="rounded-xl border border-amber-500/40 bg-amber-500/10 px-3 py-2.5 text-xs leading-relaxed text-amber-200">
                        <b>Foto pendente:</b> {pending.name} · {pending.width}×{pending.height} · alpha único{" "}
                        {pending.alphaUnique}
                        {pending.allOpaque ? " · SEM transparência (fundo opaco)" : " · com transparência"}. Nada foi
                        gravado ainda; use <b>Salvar fotos</b>.
                      </div>
                    ) : !row.has_photo ? (
                      <div className="rounded-xl border border-ink-700/70 bg-ink-900/50 px-3 py-2.5 text-xs leading-relaxed text-slate-400">
                        Este PID ainda não tem foto em <code className="font-mono text-slate-300">photos.big</code>.
                        Importe um PNG 256×256 para criá-la (uma nova entrada será anexada ao archive).
                      </div>
                    ) : null}

                    <div className="flex flex-wrap items-center gap-2 border-t border-ink-800/80 pt-3">
                      <Button
                        tone="primary"
                        disabled={photoBusy !== null || savingPhotos}
                        onClick={() => void importPhoto(row)}
                        title="Escolher PNG 256×256 (obrigatório) com transparência"
                      >
                        <IconUpload className="h-4 w-4" />{" "}
                        {photoBusy === "import" ? "Importando…" : "Importar PNG…"}
                      </Button>
                      <Button
                        tone="ghost"
                        disabled={(!pending && !row.has_photo) || photoBusy !== null || savingPhotos}
                        onClick={() => void exportPhoto(row, pending)}
                        title="Exportar a foto exibida (atual ou pendente) como PNG"
                      >
                        <IconDownload className="h-4 w-4" />{" "}
                        {photoBusy === "export" ? "Exportando…" : "Exportar PNG"}
                      </Button>
                      <Button
                        tone="ghost"
                        disabled={!pending || savingPhotos}
                        onClick={() => restorePhoto(row)}
                        title="Descartar a alteração pendente desta foto (nada foi gravado)"
                      >
                        Restaurar
                      </Button>
                      <Button
                        tone="ghost"
                        disabled={savingPhotos}
                        onClick={() => clearPhoto(row)}
                        title="Marcar esta foto como totalmente transparente (pendente; nada foi gravado)"
                      >
                        Limpar
                      </Button>
                    </div>

                    <div className="grid grid-cols-2 gap-2 text-xs">
                      <Meta label="PID" value={`${row.pid} (${row.hex})`} mono />
                      <Meta label="Time" value={row.team || (row.kind === "extra" ? "foto extra" : "sem time")} />
                      <Meta label="Entrada" value={row.entry} mono className="col-span-2" />
                      <Meta
                        label="Comprimido"
                        value={row.has_photo ? formatBytes(row.compressed_size) : "—"}
                      />
                      <Meta label="Offset" value={row.has_photo ? String(row.data_offset) : "—"} />
                      <Meta
                        label="Archive"
                        value={
                          photosCatalog
                            ? `${photosCatalog.rel} · ${photosCatalog.count} fotos · ${formatBytes(photosCatalog.size)}`
                            : "—"
                        }
                        mono
                        className="col-span-2"
                      />
                    </div>

                    <div className="rounded-xl border border-ink-700/70 bg-ink-900/50 px-3 py-2.5 text-[11px] leading-relaxed text-slate-400">
                      <b className="text-slate-300">Fotos 2D:</b> o PNG precisa ter exatamente 256×256; se não tiver
                      canal alpha, o editor pergunta antes de continuar. As alterações ficam pendentes por PID e só são
                      gravadas em lote ao clicar em <b className="text-slate-300">Salvar fotos</b> — o backend recompõe{" "}
                      <code className="font-mono text-slate-300">photos.big</code> preservando as fotos não alteradas, com
                      guarda do jogo fechado, backup verificado e rename atômico.
                    </div>
                  </div>
                );
              })()
            ) : (
              <EmptyState title="Selecione uma foto">
                Escolha um jogador ou foto extra na grade para ver a prévia 256×256, importar um PNG com transparência,
                exportar, restaurar ou limpar. Alterações ficam pendentes até <b>Salvar fotos</b>.
              </EmptyState>
            )}
          </aside>
        </div>
      )}

      {statusMsg ? (
        <div className="border-t border-ink-700/70 bg-ink-900/60 px-4 py-2 text-xs text-slate-400">{statusMsg}</div>
      ) : null}

      {instructionsOpen ? (
        <div
          className="fixed inset-0 z-40 flex items-center justify-center bg-black/60 p-6 backdrop-blur-sm"
          role="dialog"
          aria-modal="true"
        >
          <div className="flex max-h-[82vh] w-full max-w-3xl flex-col overflow-hidden rounded-2xl border border-ink-600 bg-ink-850 shadow-2xl">
            <div className="flex items-center gap-2 border-b border-ink-700/80 px-5 py-3">
              <div className="min-w-0 flex-1">
                <div className="text-sm font-bold text-slate-100">Instruções de troca de head</div>
                <div className="text-[11px] text-slate-500">
                  O editor não altera heads automaticamente: copie e execute os passos manualmente.
                </div>
              </div>
              <Badge tone="warn">
                {pendingSwaps.length} {pendingSwaps.length === 1 ? "troca" : "trocas"}
              </Badge>
              <button
                type="button"
                onClick={() => setInstructionsOpen(false)}
                className="rounded-lg px-2 py-1 text-sm text-slate-400 hover:bg-ink-700 hover:text-slate-100"
                aria-label="Fechar"
              >
                ✕
              </button>
            </div>
            <pre className="min-h-0 flex-1 overflow-auto whitespace-pre-wrap break-words bg-ink-950/70 p-4 font-mono text-[11px] leading-relaxed text-slate-200">
              {instructionsText}
            </pre>
            <div className="flex flex-wrap justify-end gap-2 border-t border-ink-700/80 px-5 py-3">
              <Button tone="ghost" onClick={() => void copyInstructions()}>
                <IconCopy className="h-4 w-4" /> Copiar
              </Button>
              <Button tone="ghost" disabled={instructionsBusy !== null} onClick={() => void exportInstructions()}>
                <IconDownload className="h-4 w-4" />{" "}
                {instructionsBusy === "export" ? "Exportando…" : "Exportar .txt"}
              </Button>
              <Button tone="primary" onClick={() => setInstructionsOpen(false)}>
                Fechar
              </Button>
            </div>
          </div>
        </div>
      ) : null}
    </div>
  );
}

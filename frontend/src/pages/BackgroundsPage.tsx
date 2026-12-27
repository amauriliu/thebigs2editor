import { useCallback, useEffect, useMemo, useRef, useState, type ChangeEvent } from "react";
import { EditorService } from "../../bindings/thebigs2editor/internal/services";
import type {
  BackgroundCatalog,
  BackgroundImageUpload,
  BackgroundRow,
  VideoPickResult,
} from "../../bindings/thebigs2editor/internal/services/models";
import {
  Badge,
  Button,
  EmptyState,
  cx,
  errorText,
  formatBytes,
  inputCls,
  normalize,
  selectCls,
} from "../components/ui";
import {
  IconDownload,
  IconLock,
  IconPlay,
  IconSearch,
  IconUpload,
  IconVideo,
} from "../components/icons";
import { ZoomablePreview } from "../components/Preview";
import { useListKeys } from "../hooks/useListKeys";

type PendingImage = {
  iid: string;
  rel: string;
  entry: string;
  dataURL: string;
  fileName: string;
  srcW: number;
  srcH: number;
  targetW: number;
  targetH: number;
};

type PendingVideo = {
  iid: string;
  rel: string;
  entry: string;
  path: string;
  fileName: string;
  width: number;
  height: number;
  frames: number;
  size: number;
  signature: string;
};

type PlayerState = {
  key: string;
  status: "idle" | "rendering" | "ready" | "error";
  percent: number;
  error?: string;
};

function encodeQuery(params: Record<string, string>): string {
  return Object.entries(params)
    .map(([k, v]) => `${encodeURIComponent(k)}=${encodeURIComponent(v)}`)
    .join("&");
}

function texturePreviewURL(row: BackgroundRow, width: number, revision: number): string {
  const params: Record<string, string> = {
    rel: row.rel,
    entry: row.entry,
    v: String(revision),
  };
  if (width > 0) params.w = String(width);
  return `/api/backgrounds/preview?${encodeQuery(params)}`;
}

function videoFrameURL(row: BackgroundRow, width: number, revision: number): string {
  return `/api/backgrounds/video/frame?${encodeQuery({
    rel: row.rel,
    entry: row.entry,
    w: String(width),
    v: String(revision),
  })}`;
}

function videoStreamURL(row: BackgroundRow, revision: number): string {
  return `/api/backgrounds/video/stream?${encodeQuery({
    rel: row.rel,
    entry: row.entry,
    v: String(revision),
  })}`;
}

function videoStateKey(row: BackgroundRow, revision: number): string {
  return `${row.iid}|${row.size}|${row.frames}|${revision}`;
}

function formatVideoDuration(frames: number): string {
  if (!frames || frames <= 0) return "—";
  const secs = (frames * 1001) / 30000;
  const minutes = Math.floor(secs / 60);
  const rest = secs - minutes * 60;
  return `${minutes}:${rest.toFixed(1).padStart(4, "0")}`;
}

function readFileAsDataURL(file: File): Promise<string> {
  return new Promise((resolve, reject) => {
    const reader = new FileReader();
    reader.onload = () => {
      if (typeof reader.result === "string") resolve(reader.result);
      else reject(new Error("não foi possível ler o arquivo"));
    };
    reader.onerror = () => reject(reader.error ?? new Error("falha ao ler o arquivo"));
    reader.readAsDataURL(file);
  });
}

function loadImageElement(src: string): Promise<HTMLImageElement> {
  return new Promise((resolve, reject) => {
    const img = new Image();
    img.onload = () => resolve(img);
    img.onerror = () => reject(new Error("o navegador não conseguiu decodificar a imagem"));
    img.src = src;
  });
}

function triggerBlobDownload(blob: Blob, filename: string): void {
  const url = URL.createObjectURL(blob);
  const anchor = document.createElement("a");
  anchor.href = url;
  anchor.download = filename;
  anchor.style.display = "none";
  document.body.appendChild(anchor);
  anchor.click();
  anchor.remove();
  window.setTimeout(() => URL.revokeObjectURL(url), 4000);
}

async function downloadDataURLAsPNG(dataURL: string, filename: string): Promise<void> {
  const img = await loadImageElement(dataURL);
  const canvas = document.createElement("canvas");
  canvas.width = img.naturalWidth;
  canvas.height = img.naturalHeight;
  const ctx = canvas.getContext("2d");
  if (!ctx) throw new Error("canvas indisponível para exportar a imagem");
  ctx.clearRect(0, 0, canvas.width, canvas.height);
  ctx.drawImage(img, 0, 0);
  const blob = await new Promise<Blob>((resolve, reject) => {
    canvas.toBlob((result) => {
      if (result) resolve(result);
      else reject(new Error("falha ao codificar PNG"));
    }, "image/png");
  });
  triggerBlobDownload(blob, filename);
}

async function downloadURLAsBlob(url: string, filename: string): Promise<void> {
  const res = await fetch(url);
  if (!res.ok) {
    const detail = (await res.text()).trim();
    throw new Error(detail || `HTTP ${res.status}`);
  }
  triggerBlobDownload(await res.blob(), filename);
}

function pngNameFor(entry: string): string {
  return entry.replace(/\.[^.]+$/, "") + ".png";
}

export function BackgroundsPage(props: { onToast: (kind: "ok" | "err", text: string) => void }) {
  const { onToast } = props;

  const [catalog, setCatalog] = useState<BackgroundCatalog | null>(null);
  const [loading, setLoading] = useState(true);
  const [loadError, setLoadError] = useState<string | null>(null);
  const [groupKey, setGroupKey] = useState<string>("all");
  const [tab, setTab] = useState<"texture" | "video">("texture");
  const [query, setQuery] = useState("");
  const [selectedIid, setSelectedIid] = useState<string | null>(null);

  const [pendingImages, setPendingImages] = useState<Record<string, PendingImage>>({});
  const [pendingVideos, setPendingVideos] = useState<Record<string, PendingVideo>>({});
  const [saving, setSaving] = useState(false);
  const [exporting, setExporting] = useState(false);
  const [uploadingIid, setUploadingIid] = useState<string | null>(null);
  const [revision, setRevision] = useState(0);
  const [statusMsg, setStatusMsg] = useState("");
  const [showOriginal, setShowOriginal] = useState(false);

  const [playerOpen, setPlayerOpen] = useState(false);
  const [playerState, setPlayerState] = useState<PlayerState>({ key: "", status: "idle", percent: 0 });

  const fileInputRef = useRef<HTMLInputElement>(null);
  const gridRef = useRef<HTMLDivElement>(null);
  const uploadTargetRef = useRef<BackgroundRow | null>(null);
  const loadedRef = useRef(false);
  const pollRef = useRef<number | null>(null);
  const pollTokenRef = useRef(0);

  const stopPolling = useCallback(() => {
    if (pollRef.current !== null) {
      window.clearTimeout(pollRef.current);
      pollRef.current = null;
    }
  }, []);

  const loadCatalog = useCallback(async (showSpinner: boolean) => {
    if (showSpinner) setLoading(true);
    try {
      const result = await EditorService.BackgroundCatalog();
      const next: BackgroundCatalog = {
        rows: result.rows ?? [],
        groups: result.groups ?? [],
        video_roles: result.video_roles ?? {},
      };
      setCatalog(next);
      setLoadError(null);
      setGroupKey((prev) =>
        prev === "all" || (next.groups ?? []).some((g) => g.key === prev)
          ? prev
          : (next.groups ?? [])[0]?.key ?? "all",
      );
    } catch (err) {
      setLoadError(errorText(err));
    } finally {
      if (showSpinner) setLoading(false);
    }
  }, []);

  useEffect(() => {
    if (loadedRef.current) return;
    loadedRef.current = true;
    void loadCatalog(true);
  }, [loadCatalog]);

  useEffect(() => {
    return () => {
      pollTokenRef.current += 1;
      stopPolling();
    };
  }, [stopPolling]);

  const rows = useMemo(() => catalog?.rows ?? [], [catalog]);
  const groups = useMemo(() => catalog?.groups ?? [], [catalog]);

  const rowByIid = useMemo(() => {
    const map = new Map<string, BackgroundRow>();
    for (const row of rows) map.set(row.iid, row);
    return map;
  }, [rows]);

  const selected = selectedIid ? rowByIid.get(selectedIid) ?? null : null;
  const pendingImage = selected ? pendingImages[selected.iid] : undefined;
  const pendingVideo = selected ? pendingVideos[selected.iid] : undefined;
  const selectedIsPending = Boolean(pendingImage || pendingVideo);
  const totalPending = Object.keys(pendingImages).length + Object.keys(pendingVideos).length;

  const isTabKind = useCallback((row: BackgroundRow | undefined, which: "texture" | "video"): boolean => {
    if (!row) return false;
    return which === "video" ? row.kind === "video" : row.kind !== "video";
  }, []);

  const kindRows = useMemo(() => rows.filter((row) => isTabKind(row, tab)), [rows, tab, isTabKind]);
  const imageCount = useMemo(() => rows.filter((row) => row.kind !== "video").length, [rows]);
  const videoCount = useMemo(() => rows.filter((row) => row.kind === "video").length, [rows]);

  const groupCounts = useMemo(() => {
    const counts: Record<string, number> = {};
    for (const row of kindRows) counts[row.group_key] = (counts[row.group_key] ?? 0) + 1;
    return counts;
  }, [kindRows]);

  const groupPending = useMemo(() => {
    const counts: Record<string, number> = {};
    const items = tab === "video" ? Object.values(pendingVideos) : Object.values(pendingImages);
    for (const item of items) {
      const row = rowByIid.get(item.iid);
      if (row && isTabKind(row, tab)) counts[row.group_key] = (counts[row.group_key] ?? 0) + 1;
    }
    return counts;
  }, [tab, pendingImages, pendingVideos, rowByIid, isTabKind]);

  const currentGroupPending = useMemo(() => {
    let count = 0;
    const items = tab === "video" ? Object.values(pendingVideos) : Object.values(pendingImages);
    for (const item of items) {
      const row = rowByIid.get(item.iid);
      if (!row || !isTabKind(row, tab)) continue;
      if (groupKey === "all" || row.group_key === groupKey) count += 1;
    }
    return count;
  }, [tab, pendingImages, pendingVideos, rowByIid, groupKey, isTabKind]);

  const filtered = useMemo(() => {
    const q = normalize(query.trim());
    return kindRows.filter((row) => {
      if (groupKey !== "all" && row.group_key !== groupKey) return false;
      if (!q) return true;
      const hay = normalize(
        `${row.entry} ${row.rel} ${row.role ?? ""} ${row.group ?? ""} ${row.kind} ${row.width}x${row.height} ${row.frames ?? ""}`,
      );
      return hay.includes(q);
    });
  }, [kindRows, groupKey, query]);

  const visibleGroups = useMemo(
    () => groups.filter((g) => (groupCounts[g.key] ?? 0) > 0 || (groupPending[g.key] ?? 0) > 0),
    [groups, groupCounts, groupPending],
  );

  const selectedVideoKey =
    selected && selected.kind === "video" ? videoStateKey(selected, revision) : "";

  useEffect(() => {
    setShowOriginal(false);
  }, [selectedIid]);

  useEffect(() => {
    pollTokenRef.current += 1;
    stopPolling();
    setPlayerOpen(false);
    setPlayerState({ key: "", status: "idle", percent: 0 });
  }, [selectedVideoKey, stopPolling]);

  const changeGroup = (next: string) => {
    setGroupKey(next);
    setSelectedIid(null);
  };

  const changeTab = (next: "texture" | "video") => {
    if (next === tab) return;
    setTab(next);
    setSelectedIid(null);
    setShowOriginal(false);
    setPlayerOpen(false);
    setPlayerState({ key: "", status: "idle", percent: 0 });
    pollTokenRef.current += 1;
    stopPolling();
    setStatusMsg("");
    if (groupKey !== "all") {
      const groupRows = rows.filter((row) => row.group_key === groupKey);
      const matches = groupRows.some((row) => (next === "video" ? row.kind === "video" : row.kind !== "video"));
      if (!matches) setGroupKey("all");
    }
  };

  const selectRow = (row: BackgroundRow) => {
    if (row.iid === selectedIid) return;
    setSelectedIid(row.iid);
    setShowOriginal(false);
  };

  useListKeys({
    count: filtered.length,
    active: selectedIid ? filtered.findIndex((row) => row.iid === selectedIid) : -1,
    onSelect: (i) => {
      const row = filtered[i];
      if (row) selectRow(row);
    },
    containerRef: gridRef,
  });

  const openImagePicker = (row: BackgroundRow) => {
    if (!row.safe || saving) return;
    uploadTargetRef.current = row;
    if (fileInputRef.current) {
      fileInputRef.current.value = "";
      fileInputRef.current.click();
    }
  };

  const handleFileChange = async (e: ChangeEvent<HTMLInputElement>) => {
    const file = e.target.files?.[0] ?? null;
    const row = uploadTargetRef.current;
    e.target.value = "";
    uploadTargetRef.current = null;
    if (!file || !row) return;
    if (file.type && !/^image\/(png|jpeg|gif|bmp)$/i.test(file.type)) {
      onToast("err", `Formato não suportado (${file.type}). Use PNG, JPG, GIF ou BMP.`);
      return;
    }
    setUploadingIid(row.iid);
    try {
      const dataURL = await readFileAsDataURL(file);
      const img = await loadImageElement(dataURL);
      const srcW = img.naturalWidth;
      const srcH = img.naturalHeight;
      if (srcW <= 0 || srcH <= 0) throw new Error("imagem sem dimensões válidas");
      if (row.width > 0 && row.height > 0 && (srcW !== row.width || srcH !== row.height)) {
        const ok = window.confirm(
          `${row.entry} tem ${row.width}×${row.height}; o arquivo escolhido tem ${srcW}×${srcH}.\n\nRedimensionar para ${row.width}×${row.height}?`,
        );
        if (!ok) return;
      }
      setPendingImages((prev) => ({
        ...prev,
        [row.iid]: {
          iid: row.iid,
          rel: row.rel,
          entry: row.entry,
          dataURL,
          fileName: file.name || row.entry,
          srcW,
          srcH,
          targetW: row.width,
          targetH: row.height,
        },
      }));
      setShowOriginal(false);
      setStatusMsg(`${row.rel} → ${row.entry} pronto para salvar (clique em Salvar Tudo)`);
    } catch (err) {
      onToast("err", `Erro ao trocar imagem: ${errorText(err)}`);
    } finally {
      setUploadingIid(null);
    }
  };

  const pickVideo = async (row: BackgroundRow) => {
    if (!row.safe || saving) return;
    try {
      const result: VideoPickResult = await EditorService.PickBackgroundVideo(row.rel, row.entry);
      if (result.cancelled) return;
      if (!result.valid) {
        onToast("err", result.reason || "Arquivo não é um vídeo Bink válido.");
        return;
      }
      setPendingVideos((prev) => ({
        ...prev,
        [row.iid]: {
          iid: row.iid,
          rel: row.rel,
          entry: row.entry,
          path: result.path,
          fileName: result.name || result.path.split(/[\\/]/).pop() || row.entry,
          width: result.width,
          height: result.height,
          frames: result.frames,
          size: result.size,
          signature: result.signature,
        },
      }));
      setStatusMsg(`${row.rel} → ${row.entry} (${formatBytes(result.size)}) pronto para salvar (clique em Salvar Tudo)`);
    } catch (err) {
      onToast("err", `Erro ao trocar vídeo: ${errorText(err)}`);
    }
  };

  const restoreSelected = (row: BackgroundRow) => {
    if (row.kind === "video") {
      setPendingVideos((prev) => {
        if (!(row.iid in prev)) return prev;
        const next = { ...prev };
        delete next[row.iid];
        return next;
      });
      setStatusMsg("Vídeo original restaurado (nada foi gravado).");
    } else {
      setPendingImages((prev) => {
        if (!(row.iid in prev)) return prev;
        const next = { ...prev };
        delete next[row.iid];
        return next;
      });
      setShowOriginal(false);
      setStatusMsg("Imagem original restaurada (nada foi gravado).");
    }
  };

  const exportTexture = async (row: BackgroundRow, pending?: PendingImage) => {
    if (exporting) return;
    setExporting(true);
    try {
      const filename = pngNameFor(row.entry);
      if (pending) {
        await downloadDataURLAsPNG(pending.dataURL, filename);
      } else {
        await downloadURLAsBlob(texturePreviewURL(row, 0, revision), filename);
      }
      setStatusMsg(`Imagem exportada: ${filename}`);
    } catch (err) {
      onToast("err", `Erro ao exportar: ${errorText(err)}`);
    } finally {
      setExporting(false);
    }
  };

  const exportVideo = async (row: BackgroundRow, pending?: PendingVideo) => {
    if (exporting) return;
    setExporting(true);
    try {
      const dest = await EditorService.ExportBackgroundVideo(
        row.rel,
        row.entry,
        pending?.path ?? "",
        pending?.fileName ?? row.entry,
      );
      if (dest) setStatusMsg(`Vídeo exportado: ${dest}`);
    } catch (err) {
      onToast("err", `Erro ao exportar vídeo: ${errorText(err)}`);
    } finally {
      setExporting(false);
    }
  };

  const startVideo = (row: BackgroundRow) => {
    if (!row.safe) return;
    stopPolling();
    const token = ++pollTokenRef.current;
    const key = videoStateKey(row, revision);
    setPlayerOpen(true);
    setPlayerState({ key, status: "rendering", percent: 0 });
    const tick = async () => {
      if (token !== pollTokenRef.current) return;
      try {
        const st = await EditorService.VideoPrepare(row.rel, row.entry);
        if (token !== pollTokenRef.current) return;
        if (st.status === "error") {
          setPlayerState({
            key,
            status: "error",
            percent: 0,
            error: st.error || "falha ao preparar o vídeo",
          });
          return;
        }
        if (st.ready) {
          setPlayerState({ key, status: "ready", percent: 100 });
          return;
        }
        const pct = Math.max(0, Math.min(99, Number(st.percent) || 0));
        setPlayerState((prev) => (prev.key === key ? { ...prev, status: "rendering", percent: pct } : prev));
        pollRef.current = window.setTimeout(() => {
          void tick();
        }, 450);
      } catch (err) {
        if (token !== pollTokenRef.current) return;
        setPlayerState({ key, status: "error", percent: 0, error: errorText(err) });
      }
    };
    void tick();
  };

  const closeVideo = () => {
    pollTokenRef.current += 1;
    stopPolling();
    setPlayerOpen(false);
    setPlayerState({ key: "", status: "idle", percent: 0 });
  };

  const savePending = async (scope: "all" | "group") => {
    if (saving) return;
    const wantsGroup = scope === "group" && groupKey !== "all";
    const images = Object.values(pendingImages).filter((p) => {
      if (!wantsGroup) return true;
      return rowByIid.get(p.iid)?.group_key === groupKey;
    });
    const videos = Object.values(pendingVideos).filter((p) => {
      if (!wantsGroup) return true;
      return rowByIid.get(p.iid)?.group_key === groupKey;
    });

    const byRel = new Map<string, PendingImage[]>();
    for (const p of images) {
      const list = byRel.get(p.rel) ?? [];
      list.push(p);
      byRel.set(p.rel, list);
    }
    const total = images.length + videos.length;
    if (total === 0) return;

    const changes: string[] = [];
    for (const [rel, list] of byRel) {
      for (const p of list) changes.push(`${rel}: ${p.entry}`);
    }
    for (const p of videos) changes.push(`${p.rel}: ${p.entry} (vídeo)`);
    const listText = changes.slice(0, 15).join("\n") + (changes.length > 15 ? "\n…" : "");
    const plural = total === 1 ? "alteração" : "alterações";
    if (!window.confirm(`Salvar ${total} ${plural} (imagens/vídeos)?\n\n${listText}`)) return;

    setSaving(true);
    let savedCount = 0;
    const backups: string[] = [];
    let errorMessage = "";
    try {
      savingImages: {
        for (const [rel, list] of byRel) {
          const uploads: BackgroundImageUpload[] = list.map((p) => ({
            entry: p.entry,
            dataURL: p.dataURL,
          }));
          try {
            const result = await EditorService.SaveBackgroundImages(rel, uploads);
            savedCount += list.length;
            backups.push(result.backup);
            setPendingImages((prev) => {
              const next = { ...prev };
              let changed = false;
              for (const p of list) {
                if (next[p.iid] && next[p.iid].dataURL === p.dataURL) {
                  delete next[p.iid];
                  changed = true;
                }
              }
              return changed ? next : prev;
            });
          } catch (err) {
            errorMessage = `Erro ao salvar ${rel}: ${errorText(err)}`;
            break savingImages;
          }
        }
        if (!errorMessage) {
          for (const p of videos) {
            try {
              const result = await EditorService.SaveBackgroundVideo(p.rel, p.entry, p.path);
              savedCount += 1;
              backups.push(result.backup);
              setPendingVideos((prev) => {
                if (!prev[p.iid] || prev[p.iid].path !== p.path) return prev;
                const next = { ...prev };
                delete next[p.iid];
                return next;
              });
            } catch (err) {
              errorMessage = `Erro ao salvar ${p.rel}: ${errorText(err)}`;
              break;
            }
          }
        }
      }
    } finally {
      setSaving(false);
    }

    if (savedCount > 0) {
      setRevision((r) => r + 1);
      await loadCatalog(false);
    }

    if (errorMessage) {
      const prefix = savedCount > 0 ? `${savedCount} alteração(ões) salva(s) antes do erro. ` : "";
      onToast("err", `${prefix}${errorMessage}`);
      setStatusMsg(errorMessage);
    } else {
      const names = backups.map((b) => b.split(/[\\/]/).pop() ?? b);
      const shown = names.slice(0, 3).join(", ") + (names.length > 3 ? ` +${names.length - 3}` : "");
      onToast("ok", `${savedCount} alteração(ões) salva(s) com backup verificado: ${shown}`);
      setStatusMsg("Salvo com sucesso");
    }
  };

  if (loading && !catalog) {
    return (
      <div className="flex h-full flex-col items-center justify-center gap-4">
        <div className="h-9 w-9 animate-spin rounded-full border-2 border-ink-600 border-t-accent-500" />
        <div className="text-sm font-medium text-slate-300">Lendo telas e vídeos do jogo…</div>
        <div className="text-xs text-slate-500">239 texturas BCT + 37 vídeos Bink em 9 grupos (somente leitura)</div>
      </div>
    );
  }

  if (loadError && !catalog) {
    return (
      <div className="flex h-full items-center justify-center p-8">
        <div className="max-w-xl rounded-2xl border border-rose-500/30 bg-ink-850/80 p-6 shadow-2xl">
          <div className="text-lg font-bold text-rose-300">Não foi possível carregar telas e vídeos</div>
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

  const streamURL = selected && selected.kind === "video" ? videoStreamURL(selected, revision) : "";
  const playerMatches = Boolean(selectedVideoKey && playerState.key === selectedVideoKey);

  return (
    <div className="flex h-full min-h-0">
      <input
        ref={fileInputRef}
        type="file"
        accept="image/png,image/jpeg,image/gif,image/bmp,.png,.jpg,.jpeg,.gif,.bmp"
        className="hidden"
        onChange={(e) => void handleFileChange(e)}
      />

      <div className="flex min-w-0 flex-1 flex-col">
        <div className="flex flex-wrap items-center gap-2 border-b border-ink-700/70 bg-ink-900/70 px-4 py-2">
          <div className="flex overflow-hidden rounded-xl border border-ink-600 bg-ink-950/60 p-0.5">
            <button
              type="button"
              onClick={() => changeTab("texture")}
              className={cx(
                "inline-flex items-center gap-2 rounded-lg px-3 py-1.5 text-xs font-semibold transition",
                tab === "texture" ? "bg-accent-500 text-ink-950 shadow" : "text-slate-400 hover:bg-ink-800 hover:text-slate-200",
              )}
            >
              Imagens
              <span
                className={cx(
                  "rounded-md px-1.5 py-0.5 text-[10px] tabular-nums",
                  tab === "texture" ? "bg-ink-950/20 text-ink-950" : "bg-ink-800 text-slate-400",
                )}
              >
                {imageCount}
              </span>
              {Object.keys(pendingImages).length > 0 ? (
                <span className="rounded-md bg-amber-400 px-1.5 py-0.5 text-[10px] font-bold tabular-nums text-ink-950">
                  {Object.keys(pendingImages).length}
                </span>
              ) : null}
            </button>
            <button
              type="button"
              onClick={() => changeTab("video")}
              className={cx(
                "inline-flex items-center gap-2 rounded-lg px-3 py-1.5 text-xs font-semibold transition",
                tab === "video" ? "bg-accent-500 text-ink-950 shadow" : "text-slate-400 hover:bg-ink-800 hover:text-slate-200",
              )}
            >
              <IconVideo className="h-4 w-4" />
              Vídeos
              <span
                className={cx(
                  "rounded-md px-1.5 py-0.5 text-[10px] tabular-nums",
                  tab === "video" ? "bg-ink-950/20 text-ink-950" : "bg-ink-800 text-slate-400",
                )}
              >
                {videoCount}
              </span>
              {Object.keys(pendingVideos).length > 0 ? (
                <span className="rounded-md bg-amber-400 px-1.5 py-0.5 text-[10px] font-bold tabular-nums text-ink-950">
                  {Object.keys(pendingVideos).length}
                </span>
              ) : null}
            </button>
          </div>
          <div className="text-[11px] text-slate-500">
            {tab === "video"
              ? "Vídeos Bink (.bik) — prévia, troca validada pela assinatura Bink e exportação"
              : "Texturas BCT — prévia real com transparência, troca de imagem e exportação PNG"}
          </div>
        </div>
        <div className="flex flex-wrap items-center gap-2 border-b border-ink-700/70 bg-ink-900/40 px-4 py-3">
          <select
            className={selectCls + " w-auto min-w-[220px] max-w-[330px]"}
            value={groupKey}
            onChange={(e) => changeGroup(e.target.value)}
            title={tab === "video" ? "Grupo de vídeos" : "Grupo de telas/imagens"}
          >
            <option value="all">
              {tab === "video" ? "Todos os grupos de vídeo" : "Todos os grupos de imagens"} ({kindRows.length})
            </option>
            {visibleGroups.map((g) => {
              const count = groupCounts[g.key] ?? 0;
              const pendingCount = groupPending[g.key] ?? 0;
              const suffix = pendingCount > 0 ? ` · ${pendingCount} pendente${pendingCount === 1 ? "" : "s"}` : "";
              return (
                <option key={g.key} value={g.key}>
                  {`${g.label} (${count}${suffix})`}
                </option>
              );
            })}
          </select>

          <div className="relative min-w-[200px] flex-1">
            <span className="pointer-events-none absolute left-3 top-1/2 -translate-y-1/2 text-slate-500">
              <IconSearch className="h-4 w-4" />
            </span>
            <input
              className={inputCls + " pl-9"}
              placeholder={
                tab === "video"
                  ? "Buscar por arquivo, entrada, papel do vídeo ou dimensão…"
                  : "Buscar por arquivo, entrada, grupo ou dimensão…"
              }
              value={query}
              onChange={(e) => setQuery(e.target.value)}
            />
          </div>

          <Badge tone="info">
            {filtered.length} / {kindRows.length}
          </Badge>
          {totalPending > 0 ? (
            <Badge tone="warn">
              {totalPending} pendente{totalPending === 1 ? "" : "s"}
            </Badge>
          ) : null}

          {groupKey !== "all" && currentGroupPending > 0 ? (
            <Button
              tone="ghost"
              disabled={saving}
              onClick={() => void savePending("group")}
              title="Salvar apenas as alterações pendentes deste grupo"
            >
              Salvar grupo ({currentGroupPending})
            </Button>
          ) : null}
          <Button
            tone="primary"
            disabled={saving || totalPending === 0}
            onClick={() => void savePending("all")}
            title="Salvar todas as alterações pendentes com backup verificado e rename atômico"
          >
            {saving ? "Salvando…" : `Salvar Tudo${totalPending > 0 ? ` (${totalPending})` : ""}`}
          </Button>
        </div>

        {loadError ? (
          <div className="flex items-center gap-2 border-b border-rose-500/30 bg-rose-500/10 px-4 py-2 text-xs text-rose-200">
            <span className="min-w-0 flex-1 truncate">Falha ao recarregar o catálogo: {loadError}</span>
            <button
              type="button"
              className="font-semibold text-rose-100 underline hover:text-white"
              onClick={() => void loadCatalog(false)}
            >
              Tentar novamente
            </button>
          </div>
        ) : null}

        <div className="flex min-h-0 flex-1">
          <div ref={gridRef} className="min-h-0 flex-1 overflow-auto p-4">
            {filtered.length === 0 ? (
              <EmptyState
                title={tab === "video" ? "Nenhum vídeo encontrado" : "Nenhuma imagem encontrada"}
              >
                Ajuste o grupo ou o texto da busca.
              </EmptyState>
            ) : (
              <div className="grid grid-cols-2 gap-3 sm:grid-cols-3 lg:grid-cols-4 2xl:grid-cols-5">
                {filtered.map((row, idx) => {
                  const pending = Boolean(pendingImages[row.iid] || pendingVideos[row.iid]);
                  const thumbSrc =
                    row.kind === "video"
                      ? row.safe
                        ? videoFrameURL(row, 320, revision)
                        : ""
                      : pendingImages[row.iid]?.dataURL ?? texturePreviewURL(row, 280, revision);
                  return (
                    <BackgroundCard
                      key={row.iid}
                      index={idx}
                      row={row}
                      selected={row.iid === selectedIid}
                      pending={pending}
                      thumbSrc={thumbSrc}
                      onSelect={() => selectRow(row)}
                    />
                  );
                })}
              </div>
            )}
          </div>

          <aside className="flex w-[430px] shrink-0 flex-col overflow-auto border-l border-ink-700/80 bg-ink-900/50">
            {selected ? (
              <div className="flex flex-col gap-4 p-4">
                <div>
                  <div className="flex items-start justify-between gap-2">
                    <div className="min-w-0">
                      <div className="truncate font-mono text-sm font-semibold text-slate-100" title={selected.entry}>
                        {selected.entry}
                      </div>
                      <div className="truncate font-mono text-[10px] text-slate-500" title={selected.rel}>
                        {selected.rel}
                      </div>
                    </div>
                    <div className="flex shrink-0 flex-wrap justify-end gap-1">
                      <Badge tone={selected.kind === "video" ? "info" : "gold"}>
                        {selected.kind === "video" ? "Vídeo Bink" : "Textura BCT"}
                      </Badge>
                      {!selected.safe ? (
                        <Badge tone="err">
                          <IconLock className="h-3 w-3" /> Somente leitura
                        </Badge>
                      ) : null}
                      {selectedIsPending ? <Badge tone="warn">Pendente</Badge> : null}
                    </div>
                  </div>
                  <div className="mt-1 truncate text-[11px] text-slate-400">{selected.group}</div>
                </div>

                {selected.kind === "video" ? (
                  <div className="flex flex-col gap-2">
                    {playerOpen && playerMatches && playerState.status === "ready" ? (
                      <div className="overflow-hidden rounded-xl border border-ink-700 bg-black">
                        <video
                          key={streamURL}
                          controls
                          autoPlay
                          className="aspect-video max-h-[280px] w-full bg-black"
                          src={streamURL}
                        />
                      </div>
                    ) : playerOpen && playerMatches && (playerState.status === "rendering" || playerState.status === "idle") ? (
                      <div className="checkerboard flex h-[240px] w-full flex-col items-center justify-center gap-3 rounded-xl border border-ink-700 px-6 text-center">
                        <div className="text-xs font-medium text-slate-300">Preparando prévia em MP4…</div>
                        <div className="h-2 w-full max-w-xs overflow-hidden rounded-full bg-ink-800">
                          <div
                            className="h-full rounded-full bg-accent-500 transition-all"
                            style={{ width: `${Math.max(4, playerState.percent)}%` }}
                          />
                        </div>
                        <div className="font-mono text-[11px] text-slate-400">
                          {playerState.percent}% · transcodificando via ffmpeg
                        </div>
                      </div>
                    ) : playerOpen && playerMatches && playerState.status === "error" ? (
                      <div className="flex h-[200px] flex-col items-center justify-center gap-2 rounded-xl border border-rose-500/40 bg-rose-500/5 px-5 text-center">
                        <div className="text-xs font-semibold text-rose-300">Não foi possível preparar o vídeo</div>
                        <div className="max-h-24 overflow-auto whitespace-pre-wrap break-words text-[11px] text-rose-200/80">
                          {playerState.error}
                        </div>
                      </div>
                    ) : (
                      <ZoomablePreview
                        src={selected.safe ? videoFrameURL(selected, 640, revision) : ""}
                        alt={selected.entry}
                        initialHeight={240}
                        checker
                        failedText={
                          selected.safe
                            ? "Não foi possível gerar a capa do vídeo (verifique o ffmpeg)."
                            : `Prévia indisponível: ${selected.reason || "vídeo inválido"}`
                        }
                      />
                    )}
                    {selected.safe ? (
                      <div className="flex flex-wrap items-center gap-2">
                        {!playerOpen ? (
                          <Button tone="primary" disabled={saving} onClick={() => startVideo(selected)}>
                            <IconPlay className="h-4 w-4" /> Reproduzir vídeo
                          </Button>
                        ) : (
                          <>
                            {playerMatches && playerState.status === "error" ? (
                              <Button tone="primary" disabled={saving} onClick={() => startVideo(selected)}>
                                <IconPlay className="h-4 w-4" /> Tentar novamente
                              </Button>
                            ) : null}
                            <Button tone="ghost" onClick={closeVideo}>
                              Fechar player
                            </Button>
                          </>
                        )}
                      </div>
                    ) : null}
                  </div>
                ) : (
                  <div className="flex flex-col gap-2">
                    <ZoomablePreview
                      src={
                        pendingImage && !showOriginal
                          ? pendingImage.dataURL
                          : texturePreviewURL(selected, 0, revision)
                      }
                      alt={selected.entry}
                      initialHeight={260}
                      checker
                      failedText="Não foi possível carregar a prévia."
                    />
                    {pendingImage ? (
                      <div className="flex flex-wrap items-center gap-2">
                        <div className="flex overflow-hidden rounded-lg border border-ink-600">
                          <button
                            type="button"
                            onClick={() => setShowOriginal(false)}
                            className={cx(
                              "px-2.5 py-1 text-[11px] font-semibold transition",
                              !showOriginal
                                ? "bg-accent-500 text-ink-950"
                                : "bg-ink-800 text-slate-300 hover:bg-ink-700",
                            )}
                          >
                            Nova imagem
                          </button>
                          <button
                            type="button"
                            onClick={() => setShowOriginal(true)}
                            className={cx(
                              "px-2.5 py-1 text-[11px] font-semibold transition",
                              showOriginal
                                ? "bg-accent-500 text-ink-950"
                                : "bg-ink-800 text-slate-300 hover:bg-ink-700",
                            )}
                          >
                            Original
                          </button>
                        </div>
                        <span className="text-[11px] text-slate-400">
                          {pendingImage.fileName} · {pendingImage.srcW}×{pendingImage.srcH}
                        </span>
                      </div>
                    ) : null}
                  </div>
                )}

                {!selected.safe ? (
                  <div className="rounded-xl border border-rose-500/40 bg-rose-500/10 px-3 py-2.5 text-xs leading-relaxed text-rose-200">
                    <b>Somente leitura:</b> {selected.reason || "esta entrada não pode ser substituída com segurança."}{" "}
                    Você ainda pode visualizar e exportar.
                  </div>
                ) : null}

                {pendingImage ? (
                  <div className="rounded-xl border border-amber-500/40 bg-amber-500/10 px-3 py-2.5 text-xs leading-relaxed text-amber-200">
                    <b>Imagem pendente:</b> {pendingImage.fileName} ({pendingImage.srcW}×{pendingImage.srcH}){" "}
                    {pendingImage.targetW > 0 &&
                    (pendingImage.srcW !== pendingImage.targetW || pendingImage.srcH !== pendingImage.targetH)
                      ? `→ será redimensionada para ${pendingImage.targetW}×${pendingImage.targetH} com Lanczos no backend. `
                      : "→ será recodificada no formato da textura. "}
                    Nada foi gravado ainda; use <b>Salvar Tudo</b>.
                  </div>
                ) : null}

                {pendingVideo ? (
                  <div className="rounded-xl border border-amber-500/40 bg-amber-500/10 px-3 py-2.5 text-xs leading-relaxed text-amber-200">
                    <b>Vídeo pendente:</b> {pendingVideo.fileName} · {pendingVideo.width}×{pendingVideo.height} ·{" "}
                    {pendingVideo.frames} quadros · {formatBytes(pendingVideo.size)} · assinatura{" "}
                    {pendingVideo.signature || "Bink"}. Nada foi gravado ainda; use <b>Salvar Tudo</b>.
                  </div>
                ) : null}

                <div className="grid grid-cols-2 gap-2 text-xs">
                  <Meta
                    label="Dimensões"
                    value={
                      selected.width > 0 && selected.height > 0
                        ? `${selected.width} × ${selected.height}`
                        : "desconhecidas"
                    }
                  />
                  <Meta label="Tamanho" value={formatBytes(selected.size)} />
                  {selected.kind === "video" ? (
                    <>
                      <Meta label="Quadros" value={`${selected.frames ?? 0}`} />
                      <Meta label="Duração" value={formatVideoDuration(selected.frames ?? 0)} />
                    </>
                  ) : (
                    <>
                      <Meta label="Formato" value={selected.fmt != null ? `fmt ${String(selected.fmt)}` : "?"} />
                      <Meta label="Offset" value={`${selected.offset}`} />
                    </>
                  )}
                  {selected.kind === "video" ? (
                    <Meta label="Papel" value={selected.role || "Vídeo Bink"} className="col-span-2" />
                  ) : null}
                  <Meta label="Arquivo" value={selected.rel} mono className="col-span-2" />
                  <Meta label="Entrada" value={selected.entry} mono className="col-span-2" />
                </div>

                <div className="flex flex-wrap items-center gap-2 border-t border-ink-800/80 pt-3">
                  {selected.kind === "video" ? (
                    <>
                      <Button
                        tone="primary"
                        disabled={!selected.safe || saving}
                        onClick={() => void pickVideo(selected)}
                        title={
                          !selected.safe
                            ? "Vídeo somente leitura"
                            : "Escolher um arquivo .bik validado pela assinatura Bink"
                        }
                      >
                        <IconUpload className="h-4 w-4" /> Trocar vídeo (.bik)…
                      </Button>
                      <Button
                        tone="ghost"
                        disabled={!pendingVideo || saving}
                        onClick={() => restoreSelected(selected)}
                        title="Descarta a alteração pendente (nada foi gravado)"
                      >
                        Restaurar
                      </Button>
                      <Button
                        tone="ghost"
                        disabled={saving || exporting}
                        onClick={() => void exportVideo(selected, pendingVideo)}
                        title="Exportar o vídeo atual (ou pendente) para arquivo .bik"
                      >
                        <IconDownload className="h-4 w-4" /> {exporting ? "Exportando…" : "Exportar .bik"}
                      </Button>
                    </>
                  ) : (
                    <>
                      <Button
                        tone="primary"
                        disabled={!selected.safe || saving || uploadingIid === selected.iid}
                        onClick={() => openImagePicker(selected)}
                        title={
                          !selected.safe
                            ? "Imagem somente leitura"
                            : "Escolher PNG/JPG/GIF/BMP para substituir esta textura"
                        }
                      >
                        <IconUpload className="h-4 w-4" />{" "}
                        {uploadingIid === selected.iid ? "Lendo imagem…" : "Trocar imagem…"}
                      </Button>
                      <Button
                        tone="ghost"
                        disabled={!pendingImage || saving}
                        onClick={() => restoreSelected(selected)}
                        title="Descarta a alteração pendente (nada foi gravado)"
                      >
                        Restaurar
                      </Button>
                      <Button
                        tone="ghost"
                        disabled={saving || exporting}
                        onClick={() => void exportTexture(selected, pendingImage)}
                        title="Exportar a imagem exibida como PNG"
                      >
                        <IconDownload className="h-4 w-4" /> Exportar PNG
                      </Button>
                    </>
                  )}
                </div>

                <div className="text-[10px] leading-relaxed text-slate-500">
                  Gravação pelo backend Go: guarda do jogo fechado, backup verificado ao lado do original,
                  arquivo temporário com fsync, rename atômico e validação do candidato. Filtros e prévias são
                  somente leitura.
                </div>
              </div>
            ) : (
              <EmptyState title="Selecione uma textura ou vídeo">
                Escolha um item na grade para ver a prévia real (com transparência) e os metadados. Imagens aceitam
                PNG/JPG/GIF/BMP e são redimensionadas com confirmação; vídeos .bik são validados pela assinatura Bink
                antes de ficar pendentes. Nada é gravado até <b>Salvar Tudo</b>.
              </EmptyState>
            )}
          </aside>
        </div>

        {statusMsg ? (
          <div className="border-t border-ink-700/70 bg-ink-900/60 px-4 py-2 text-xs text-slate-400">
            {statusMsg}
          </div>
        ) : null}
      </div>
    </div>
  );
}

function BackgroundCard(props: {
  index: number;
  row: BackgroundRow;
  selected: boolean;
  pending: boolean;
  thumbSrc: string;
  onSelect: () => void;
}) {
  const { index, row, selected, pending, thumbSrc, onSelect } = props;
  const dims = row.width > 0 && row.height > 0 ? `${row.width}×${row.height}` : "dimensões ?";
  return (
    <button
      type="button"
      data-list-index={index}
      onClick={onSelect}
      title={`${row.rel} · ${row.entry}${row.role ? `\n${row.role}` : ""}${row.safe ? "" : `\nSomente leitura: ${row.reason}`}`}
      className={cx(
        "group flex flex-col gap-1.5 rounded-xl border p-2 text-left transition",
        selected
          ? "border-accent-500/80 bg-accent-500/10 shadow-lg shadow-accent-500/10"
          : pending
            ? "border-amber-500/50 bg-amber-500/5 hover:border-amber-400/70"
            : "border-ink-700/80 bg-ink-850/60 hover:border-ink-600 hover:bg-ink-800/70",
        !row.safe ? "opacity-80" : "",
      )}
    >
      <div className="relative">
        <LazyThumb
          src={thumbSrc}
          alt={row.entry}
          failedText={!row.safe ? row.reason || "Sem prévia" : "Sem prévia"}
        />
        <span className="pointer-events-none absolute left-1.5 top-1.5 inline-flex items-center gap-1 rounded-md bg-ink-950/80 px-1.5 py-0.5 text-[9px] font-semibold uppercase tracking-wide text-slate-200 backdrop-blur">
          {row.kind === "video" ? (
            <>
              <IconVideo className="h-3 w-3" /> BIK
            </>
          ) : (
            "BCT"
          )}
        </span>
        {!row.safe ? (
          <span
            className="pointer-events-none absolute right-1.5 top-1.5 inline-flex items-center gap-1 rounded-md bg-rose-500/85 px-1.5 py-0.5 text-[9px] font-semibold text-white"
            title={row.reason}
          >
            <IconLock className="h-3 w-3" />
          </span>
        ) : null}
      </div>
      <div className="flex items-center justify-between gap-1">
        <span className="truncate font-mono text-[11px] font-medium text-slate-200" title={row.entry}>
          {row.entry}
        </span>
        {pending ? (
          <span
            className="h-2 w-2 shrink-0 rounded-full bg-amber-400 shadow-[0_0_8px_rgba(251,191,36,0.8)]"
            title="Alteração pendente (ainda não gravada)"
          />
        ) : null}
      </div>
      <div className="flex items-center justify-between gap-1 text-[10px] text-slate-500">
        <span>{dims}</span>
        <span>{row.kind === "video" ? `${row.frames} quadros` : formatBytes(row.size)}</span>
      </div>
    </button>
  );
}

function LazyThumb(props: { src: string; alt: string; failedText?: string }) {
  const { src, alt, failedText } = props;
  const holderRef = useRef<HTMLDivElement>(null);
  const [visible, setVisible] = useState(false);
  const [state, setState] = useState<"loading" | "ok" | "err">(src ? "loading" : "err");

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

  useEffect(() => {
    setState(src ? "loading" : "err");
  }, [src]);

  return (
    <div
      ref={holderRef}
      className="checkerboard relative flex h-24 w-full items-center justify-center overflow-hidden rounded-lg border border-ink-700/80"
    >
      {visible && src ? (
        <img
          src={src}
          alt={alt}
          loading="lazy"
          decoding="async"
          draggable={false}
          onLoad={() => setState("ok")}
          onError={() => setState("err")}
          className={cx(
            "max-h-full max-w-full object-contain transition-opacity duration-150",
            state === "ok" ? "opacity-100" : "opacity-0",
          )}
        />
      ) : null}
      {state === "loading" ? (
        <span className="pointer-events-none absolute inset-0 flex items-center justify-center text-[10px] text-slate-500">
          {visible ? "Carregando…" : ""}
        </span>
      ) : null}
      {state === "err" ? (
        <span className="px-2 text-center text-[10px] leading-tight text-rose-300">{failedText ?? "Sem prévia"}</span>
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

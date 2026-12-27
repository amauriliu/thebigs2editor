import { useCallback, useEffect, useRef, useState, type CSSProperties } from "react";
import { createPortal } from "react-dom";
import { cx } from "./ui";
import { IconClose, IconMaximize, IconReset, IconZoomIn, IconZoomOut } from "./icons";

type View = { scale: number; tx: number; ty: number };
const RESET: View = { scale: 1, tx: 0, ty: 0 };
const MIN_SCALE = 0.5;
const MAX_SCALE = 10;

function clampScale(v: number): number {
  return Math.max(MIN_SCALE, Math.min(MAX_SCALE, v));
}

function Surface(props: {
  src: string;
  alt: string;
  view: View;
  setView: React.Dispatch<React.SetStateAction<View>>;
  state: "loading" | "ok" | "err";
  onLoad: () => void;
  onError: () => void;
  checker: boolean;
  failedText: string;
  className?: string;
  fullscreen?: boolean;
}) {
  const { src, alt, view, setView, state, onLoad, onError, checker, failedText, className, fullscreen } = props;
  const drag = useRef<{ x: number; y: number; tx: number; ty: number } | null>(null);
  const boxRef = useRef<HTMLDivElement>(null);

  const zoomAtCenter = useCallback(
    (factor: number) => {
      setView((cur) => {
        const nextScale = clampScale(cur.scale * factor);
        const ratio = nextScale / cur.scale;
        const el = boxRef.current;
        const cx = (el?.clientWidth ?? 0) / 2;
        const cy = (el?.clientHeight ?? 0) / 2;
        return {
          scale: nextScale,
          tx: cur.tx * ratio + cx * (1 - ratio),
          ty: cur.ty * ratio + cy * (1 - ratio),
        };
      });
    },
    [setView],
  );

  const onWheel = (e: React.WheelEvent<HTMLDivElement>) => {
    if (state !== "ok") return;
    e.preventDefault();
    e.stopPropagation();
    const factor = Math.exp(-e.deltaY * 0.0015);
    const rect = boxRef.current?.getBoundingClientRect();
    if (rect && rect.width > 0 && rect.height > 0) {
      const px = e.clientX - (rect.left + rect.width / 2);
      const py = e.clientY - (rect.top + rect.height / 2);
      setView((cur) => {
        const nextScale = clampScale(cur.scale * factor);
        const ratio = nextScale / cur.scale;
        return {
          scale: nextScale,
          tx: px - (px - cur.tx) * ratio,
          ty: py - (py - cur.ty) * ratio,
        };
      });
    } else {
      zoomAtCenter(factor);
    }
  };

  const onPointerDown = (e: React.PointerEvent<HTMLDivElement>) => {
    if (state !== "ok" || e.button !== 0) return;
    e.preventDefault();
    e.currentTarget.setPointerCapture(e.pointerId);
    drag.current = { x: e.clientX, y: e.clientY, tx: view.tx, ty: view.ty };
    e.currentTarget.style.cursor = "grabbing";
  };

  const onPointerMove = (e: React.PointerEvent<HTMLDivElement>) => {
    const d = drag.current;
    if (!d) return;
    setView((cur) => ({ ...cur, tx: d.tx + (e.clientX - d.x), ty: d.ty + (e.clientY - d.y) }));
  };

  const endDrag = (e: React.PointerEvent<HTMLDivElement>) => {
    if (!drag.current) return;
    drag.current = null;
    try {
      e.currentTarget.releasePointerCapture(e.pointerId);
    } catch {
      /* ignore */
    }
    e.currentTarget.style.cursor = state === "ok" ? "grab" : "default";
  };

  const imageStyle: CSSProperties = {
    transform: `translate(${view.tx}px, ${view.ty}px) scale(${view.scale})`,
    transformOrigin: "center center",
    maxWidth: "100%",
    maxHeight: "100%",
    width: "auto",
    height: "auto",
    objectFit: "contain",
    pointerEvents: "none",
    userSelect: "none",
    transition: drag.current ? "none" : "transform 60ms linear",
  };

  return (
    <div
      ref={boxRef}
      className={cx(
        "relative flex items-center justify-center overflow-hidden rounded-xl border border-ink-700",
        checker ? "checkerboard" : "bg-ink-950",
        state === "ok" ? (view.scale > 1 ? "cursor-grab" : "cursor-zoom-in") : "cursor-default",
        className,
      )}
      onWheel={onWheel}
      onPointerDown={onPointerDown}
      onPointerMove={onPointerMove}
      onPointerUp={endDrag}
      onPointerCancel={endDrag}
      onDoubleClick={() => {
        setView((cur) => (cur.scale > 1.01 ? RESET : { scale: 2, tx: 0, ty: 0 }));
      }}
      title="Arraste para mover a imagem · roda do mouse para zoom · duplo clique alterna 1×/2×"
    >
      {src ? (
        <img
          key={src}
          src={src}
          alt={alt}
          draggable={false}
          style={imageStyle}
          className={cx(state === "ok" ? "opacity-100" : "opacity-0", "transition-opacity")}
          onLoad={onLoad}
          onError={onError}
        />
      ) : null}
      {state === "loading" ? (
        <span className="pointer-events-none absolute inset-0 flex items-center justify-center text-[11px] text-slate-400">
          Carregando prévia…
        </span>
      ) : null}
      {state === "err" ? (
        <span className="pointer-events-none px-4 text-center text-[11px] leading-relaxed text-rose-300">
          {failedText || "Não foi possível carregar a prévia."}
        </span>
      ) : null}
      {fullscreen && state === "ok" ? (
        <span className="pointer-events-none absolute bottom-2 left-1/2 -translate-x-1/2 rounded-full bg-black/50 px-2.5 py-0.5 text-[10px] text-slate-300">
          {Math.round(view.scale * 100)}% · arraste para mover · roda para zoom · Esc fecha
        </span>
      ) : null}
    </div>
  );
}

/**
 * Prévia de imagem com arraste (pan), zoom pela roda/botões, caixa
 * redimensionável (alça inferior) e botão de tela cheia. Substitui as caixas
 * fixas de prévia em Kits, Heads/fotos e Telas/vídeos.
 */
export function ZoomablePreview(props: {
  src: string;
  alt: string;
  className?: string;
  initialHeight?: number;
  minHeight?: number;
  maxHeight?: number;
  checker?: boolean;
  failedText?: string;
  onError?: () => void;
}) {
  const {
    src,
    alt,
    className,
    initialHeight = 260,
    minHeight = 170,
    maxHeight = 720,
    checker = true,
    failedText = "Não foi possível carregar a prévia.",
    onError,
  } = props;
  const [view, setView] = useState<View>(RESET);
  const [state, setState] = useState<"loading" | "ok" | "err">(src ? "loading" : "err");
  const [height, setHeight] = useState(initialHeight);
  const [full, setFull] = useState(false);
  const resizeRef = useRef<{ y: number; h: number } | null>(null);

  useEffect(() => {
    setView(RESET);
    setState(src ? "loading" : "err");
  }, [src]);

  useEffect(() => {
    if (!full) return;
    const onKey = (e: KeyboardEvent) => {
      if (e.key === "Escape") {
        e.preventDefault();
        e.stopPropagation();
        setFull(false);
      }
    };
    window.addEventListener("keydown", onKey, true);
    return () => window.removeEventListener("keydown", onKey, true);
  }, [full]);

  const startResize = (e: React.PointerEvent<HTMLDivElement>) => {
    e.preventDefault();
    e.stopPropagation();
    e.currentTarget.setPointerCapture(e.pointerId);
    resizeRef.current = { y: e.clientY, h: height };
  };
  const moveResize = (e: React.PointerEvent<HTMLDivElement>) => {
    const r = resizeRef.current;
    if (!r) return;
    setHeight(Math.max(minHeight, Math.min(maxHeight, r.h + (e.clientY - r.y))));
  };
  const endResize = (e: React.PointerEvent<HTMLDivElement>) => {
    if (!resizeRef.current) return;
    resizeRef.current = null;
    try {
      e.currentTarget.releasePointerCapture(e.pointerId);
    } catch {
      /* ignore */
    }
  };

  const toolBtn =
    "flex h-7 w-7 items-center justify-center rounded-md border border-ink-600/80 bg-ink-900/85 text-slate-200 shadow backdrop-blur transition hover:border-accent-500/50 hover:bg-ink-800 disabled:opacity-40";

  const toolbar = (isFull: boolean) => (
    <div className="absolute right-2 top-2 z-10 flex items-center gap-1">
      <button
        type="button"
        className={toolBtn}
        title="Diminuir zoom"
        onClick={(e) => {
          e.stopPropagation();
          setView((cur) => ({ ...cur, scale: clampScale(cur.scale / 1.25) }));
        }}
        disabled={state !== "ok"}
      >
        <IconZoomOut className="h-4 w-4" />
      </button>
      <button
        type="button"
        className={toolBtn}
        title="Aumentar zoom"
        onClick={(e) => {
          e.stopPropagation();
          setView((cur) => ({ ...cur, scale: clampScale(cur.scale * 1.25) }));
        }}
        disabled={state !== "ok"}
      >
        <IconZoomIn className="h-4 w-4" />
      </button>
      <button
        type="button"
        className={toolBtn}
        title="Restaurar zoom e posição"
        onClick={(e) => {
          e.stopPropagation();
          setView(RESET);
        }}
        disabled={state !== "ok"}
      >
        <IconReset className="h-4 w-4" />
      </button>
      {!isFull ? (
        <button
          type="button"
          className={toolBtn}
          title={height >= 420 ? "Reduzir caixa de prévia" : "Aumentar caixa de prévia"}
          onClick={(e) => {
            e.stopPropagation();
            setHeight((h) => (h >= 420 ? initialHeight : Math.min(maxHeight, 460)));
          }}
        >
          <span className="text-[13px] leading-none">{height >= 420 ? "▴" : "▾"}</span>
        </button>
      ) : null}
      {!isFull ? (
        <button
          type="button"
          className={toolBtn}
          title="Ver em tela cheia"
          onClick={(e) => {
            e.stopPropagation();
            setFull(true);
          }}
          disabled={state !== "ok"}
        >
          <IconMaximize className="h-4 w-4" />
        </button>
      ) : null}
    </div>
  );

  const shared = {
    src,
    alt,
    view,
    setView,
    state,
    onLoad: () => setState("ok"),
    onError: () => {
      setState("err");
      onError?.();
    },
    checker,
    failedText,
  };

  return (
    <div className={cx("relative", className)}>
      <div className="relative overflow-hidden rounded-xl" style={{ height }}>
        <Surface {...shared} className="h-full w-full rounded-xl" />
        {toolbar(false)}
        <div
          className="absolute inset-x-0 bottom-0 z-10 flex h-3 cursor-ns-resize items-end justify-center"
          title="Arraste para aumentar ou diminuir a caixa de prévia"
          onPointerDown={startResize}
          onPointerMove={moveResize}
          onPointerUp={endResize}
          onPointerCancel={endResize}
          onDoubleClick={() => setHeight(initialHeight)}
        >
          <div className="mb-0.5 h-1 w-12 rounded-full bg-slate-400/40 transition group-hover:bg-slate-300/70" />
        </div>
      </div>
      {full
        ? createPortal(
            <div
              className="fixed inset-0 z-[120] flex flex-col gap-2 bg-ink-950/97 p-4 backdrop-blur-sm"
              role="dialog"
              aria-modal="true"
              aria-label={`Prévia em tela cheia: ${alt}`}
            >
              <div className="flex items-center gap-2">
                <div className="min-w-0 flex-1 truncate font-mono text-xs text-slate-300" title={alt}>
                  {alt}
                </div>
                <span className="text-[11px] text-slate-500">Tela cheia · Esc para fechar</span>
                <button
                  type="button"
                  className="flex items-center gap-1 rounded-lg border border-ink-600 bg-ink-800 px-2.5 py-1 text-xs font-semibold text-slate-200 hover:bg-ink-700"
                  onClick={() => setFull(false)}
                  title="Fechar tela cheia (Esc)"
                >
                  <IconClose className="h-4 w-4" /> Fechar
                </button>
              </div>
              <div className="relative min-h-0 flex-1">
                <Surface {...shared} className="h-full w-full" fullscreen />
                {toolbar(true)}
              </div>
            </div>,
            document.body,
          )
        : null}
    </div>
  );
}

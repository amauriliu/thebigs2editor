import { useCallback, useEffect, useMemo, useState } from "react";
import { EditorService } from "../../bindings/thebigs2editor/internal/services";
import type {
  BundleCategory,
  BundleImportResult,
  BundleInspect,
  BundleResult,
  BundleValidation,
  ValidationItem,
} from "../../bindings/thebigs2editor/internal/services/models";
import {
  Badge,
  Button,
  Card,
  EmptyState,
  cx,
  errorText,
  formatBytes,
  shortHash,
} from "../components/ui";
import {
  IconDownload,
  IconFolder,
  IconLock,
  IconPlay,
  IconReset,
  IconTool,
  IconUpload,
} from "../components/icons";

type MediaToolInfo = {
  id: string;
  name: string;
  status: string;
  path: string;
  siteUrl: string;
  downloadUrl: string;
};

const MEDIA_TOOL_PURPOSE: Record<string, string> = {
  ffmpeg:
    "Decodifica e converte os vídeos Bink (.bik) em MP4 para a prévia na página Telas e vídeos e extrai quadros de capa; também serve de alternativa para decodificar áudio em WAV.",
  ffprobe:
    "Inspeciona vídeos e áudios e mostra duração, codecs, resolução e taxa de bits; é um utilitário da suíte FFmpeg para diagnóstico e conferência dos arquivos de mídia.",
  vgmstream:
    "Decodifica os bancos de áudio do jogo (XMA e outros formatos) em WAV para ouvir nas prévias e exportar na página Áudio.",
};

function boolMap(ids: string[], value: boolean): Record<string, boolean> {
  const out: Record<string, boolean> = {};
  for (const id of ids) out[id] = value;
  return out;
}

export function ToolsPage(props: {
  onToast: (kind: "ok" | "err", text: string) => void;
  onReload: () => Promise<void> | void;
  confirmImport?: boolean;
}) {
  const { onToast, onReload, confirmImport = true } = props;

  // ----------------------------------------------------------------- validação
  const [validating, setValidating] = useState(false);
  const [validation, setValidation] = useState<ValidationItem[] | null>(null);
  const [validationErr, setValidationErr] = useState<string | null>(null);

  const runValidate = async () => {
    if (validating) return;
    setValidating(true);
    setValidationErr(null);
    try {
      const items = (await EditorService.ValidateData()) ?? [];
      setValidation(items);
      const errors = items.filter((i) => i.status === "error").length;
      const warns = items.filter((i) => i.status === "warn").length;
      if (errors > 0) onToast("err", `Validação encontrou ${errors} erro(s) e ${warns} aviso(s).`);
      else onToast("ok", `Validação concluída: ${items.length} item(ns), ${warns} aviso(s).`);
    } catch (err) {
      const msg = errorText(err);
      setValidationErr(msg);
      onToast("err", `Falha na validação: ${msg}`);
    } finally {
      setValidating(false);
    }
  };

  const openDataFolder = async () => {
    try {
      await EditorService.OpenDataFolder();
      onToast("ok", "Pasta coletiva aberta no gerenciador de arquivos.");
    } catch (err) {
      onToast("err", `Não foi possível abrir a pasta: ${errorText(err)}`);
    }
  };

  // ------------------------------------------------------ programas de mídia
  const [mediaTools, setMediaTools] = useState<MediaToolInfo[] | null>(null);
  const [mediaLoading, setMediaLoading] = useState(true);
  const [mediaErr, setMediaErr] = useState<string | null>(null);

  const loadMediaTools = useCallback(async () => {
    setMediaLoading(true);
    setMediaErr(null);
    try {
      setMediaTools(((await EditorService.MediaTools()) ?? []) as MediaToolInfo[]);
    } catch (err) {
      setMediaErr(errorText(err));
    } finally {
      setMediaLoading(false);
    }
  }, []);

  useEffect(() => {
    void loadMediaTools();
  }, [loadMediaTools]);

  const openToolURL = async (url: string) => {
    try {
      await EditorService.OpenExternalURL(url);
    } catch (err) {
      onToast("err", `Não foi possível abrir o link: ${errorText(err)}`);
    }
  };

  const openToolsBin = async () => {
    try {
      await EditorService.OpenToolsBinFolder();
      onToast("ok", "Pasta tools_bin aberta no gerenciador de arquivos.");
    } catch (err) {
      onToast("err", `Não foi possível abrir a pasta: ${errorText(err)}`);
    }
  };

  // -------------------------------------------------------------- exportação
  const [categories, setCategories] = useState<BundleCategory[]>([]);
  const [catsLoading, setCatsLoading] = useState(true);
  const [catsErr, setCatsErr] = useState<string | null>(null);
  const [exportSel, setExportSel] = useState<Record<string, boolean>>({});
  const [exporting, setExporting] = useState(false);
  const [exportResult, setExportResult] = useState<BundleResult | null>(null);

  const loadCategories = useCallback(async () => {
    setCatsLoading(true);
    setCatsErr(null);
    try {
      const list = (await EditorService.BundleCategories()) ?? [];
      setCategories(list);
      setExportSel((cur) => {
        const next: Record<string, boolean> = {};
        for (const c of list) next[c.id] = cur[c.id] ?? true;
        return next;
      });
    } catch (err) {
      setCatsErr(errorText(err));
    } finally {
      setCatsLoading(false);
    }
  }, []);

  useEffect(() => {
    void loadCategories();
  }, [loadCategories]);

  const exportChosen = useMemo(
    () => categories.filter((c) => exportSel[c.id] && c.files > 0).map((c) => c.id),
    [categories, exportSel],
  );
  const exportFiles = useMemo(
    () => categories.filter((c) => exportSel[c.id]).reduce((n, c) => n + c.files, 0),
    [categories, exportSel],
  );
  const exportBytes = useMemo(
    () => categories.filter((c) => exportSel[c.id]).reduce((n, c) => n + c.size, 0),
    [categories, exportSel],
  );

  const doExport = async () => {
    if (exporting) return;
    if (exportChosen.length === 0) {
      onToast("err", "Selecione ao menos uma categoria com arquivos para exportar.");
      return;
    }
    setExporting(true);
    try {
      const res = await EditorService.ExportBundle(exportChosen);
      if (!res?.path) {
        onToast("ok", "Exportação cancelada — nenhum pacote foi gravado.");
        return;
      }
      setExportResult(res);
      onToast(
        "ok",
        `Pacote exportado: ${res.fileCount} arquivo(s), ${formatBytes(res.size)} → ${res.path}`,
      );
    } catch (err) {
      onToast("err", `Não foi possível exportar o pacote: ${errorText(err)}`);
    } finally {
      setExporting(false);
    }
  };

  // --------------------------------------------------------------- importação
  const [pickBusy, setPickBusy] = useState(false);
  const [inspect, setInspect] = useState<BundleInspect | null>(null);
  const [importSel, setImportSel] = useState<Record<string, boolean>>({});
  const [validatingBundle, setValidatingBundle] = useState(false);
  const [bundleValidations, setBundleValidations] = useState<BundleValidation[] | null>(null);
  const [bundleValidOK, setBundleValidOK] = useState<boolean | null>(null);
  const [bundleValErr, setBundleValErr] = useState<string | null>(null);
  const [importing, setImporting] = useState(false);
  const [importResult, setImportResult] = useState<BundleImportResult | null>(null);

  const pickBundle = async () => {
    if (pickBusy) return;
    setPickBusy(true);
    try {
      const info = await EditorService.PickImportBundle();
      if (!info?.path) return;
      setInspect(info);
      setImportSel(boolMap((info.categories ?? []).map((c) => c.id), true));
      setBundleValidations(null);
      setBundleValidOK(null);
      setBundleValErr(null);
      setImportResult(null);
    } catch (err) {
      onToast("err", `Pacote inválido ou ilegível: ${errorText(err)}`);
    } finally {
      setPickBusy(false);
    }
  };

  const validateBundle = async () => {
    if (!inspect || validatingBundle) return;
    setValidatingBundle(true);
    setBundleValErr(null);
    try {
      const res = await EditorService.ValidateBundle(inspect.path);
      const list = (res?.[0] ?? []) as BundleValidation[];
      const ok = Boolean(res?.[1]);
      setBundleValidations(list);
      setBundleValidOK(ok);
      if (ok) onToast("ok", `Pacote válido: ${list.length} arquivo(s) conferidos (tamanho, SHA-256 e formato).`);
      else onToast("err", "O pacote contém arquivo(s) inválido(s); nada será importado.");
    } catch (err) {
      const msg = errorText(err);
      setBundleValErr(msg);
      setBundleValidOK(false);
      setBundleValidations([]);
      onToast("err", `Não foi possível validar o pacote: ${msg}`);
    } finally {
      setValidatingBundle(false);
    }
  };

  const importChosen = useMemo(
    () => (inspect?.categories ?? []).filter((c) => importSel[c.id]).map((c) => c.id),
    [inspect, importSel],
  );
  const importFiles = useMemo(
    () =>
      (inspect?.files ?? []).filter((f) => importSel[f.category]).length,
    [inspect, importSel],
  );

  const doImport = async () => {
    if (!inspect || importing) return;
    if (importChosen.length === 0) {
      onToast("err", "Selecione ao menos uma categoria para importar.");
      return;
    }
    if (confirmImport) {
      const cats = (inspect.categories ?? [])
        .filter((c) => importSel[c.id])
        .map((c) => `• ${c.label} (${c.files} arquivo(s))`)
        .join("\n");
      if (
        !window.confirm(
          `Importar ${importFiles} arquivo(s) do pacote para o jogo?\n\n${cats}\n\n` +
            "Arquivos existentes serão substituídos com backup verificado. O jogo precisa estar fechado.",
        )
      ) {
        return;
      }
    }
    setImporting(true);
    try {
      const res = await EditorService.ImportBundle(inspect.path, importChosen);
      setImportResult(res);
      onToast(
        "ok",
        `Pacote importado: ${res.imported?.length ?? 0} arquivo(s), ${formatBytes(res.bytes)} · ` +
          `${res.backups?.length ?? 0} backup(s) criado(s).`,
      );
      await onReload();
      await loadCategories();
    } catch (err) {
      onToast("err", `Falha ao importar o pacote: ${errorText(err)}`);
    } finally {
      setImporting(false);
    }
  };

  const closeInspect = () => {
    setInspect(null);
    setBundleValidations(null);
    setBundleValidOK(null);
    setBundleValErr(null);
    setImportSel({});
  };

  const valByPath = useMemo(() => {
    const out: Record<string, BundleValidation> = {};
    for (const v of bundleValidations ?? []) out[v.path] = v;
    return out;
  }, [bundleValidations]);

  const summaryErrors = (validation ?? []).filter((i) => i.status === "error").length;
  const summaryWarns = (validation ?? []).filter((i) => i.status === "warn").length;

  return (
    <div className="h-full overflow-auto">
      <div className="mx-auto flex max-w-5xl flex-col gap-4 p-5">
        <div className="flex flex-wrap items-end justify-between gap-3">
          <div>
            <div className="flex items-center gap-2 text-[11px] font-bold uppercase tracking-[0.25em] text-accent-400">
              <IconTool className="h-4 w-4" /> Utilitários e pacotes
            </div>
            <h1 className="mt-1 text-2xl font-bold text-slate-100">Ferramentas</h1>
            <p className="mt-1 max-w-2xl text-sm leading-relaxed text-slate-400">
              Valide os arquivos do jogo, abra as pastas de trabalho e troque conteúdo com outros criadores usando pacotes
              portáteis <code className="font-mono text-slate-300">.tb2pack</code>.
            </p>
          </div>
          <div className="flex flex-wrap gap-2">
            <Button tone="ghost" onClick={() => void openDataFolder()} title="Abrir a pasta coletiva game/data no Explorer">
              <IconFolder className="h-4 w-4" /> Abrir pasta coletiva
            </Button>
            <Button
              tone="primary"
              disabled={validating}
              onClick={() => void runValidate()}
              title="Validar formatos e integridade dos arquivos usados pelo editor"
            >
              <IconTool className="h-4 w-4" /> {validating ? "Validando…" : "Validar dados"}
            </Button>
          </div>
        </div>

        {/* -------------------------------------------------------- validação */}
        <Card>
          <div className="flex flex-wrap items-center gap-2 border-b border-ink-700/70 px-4 py-2.5">
            <div className="text-sm font-semibold text-slate-100">Integridade dos dados</div>
            {validation ? (
              <>
                <Badge tone="ok">{validation.filter((i) => i.status === "ok").length} ok</Badge>
                {summaryWarns > 0 ? <Badge tone="warn">{summaryWarns} aviso(s)</Badge> : null}
                {summaryErrors > 0 ? <Badge tone="err">{summaryErrors} erro(s)</Badge> : null}
              </>
            ) : (
              <Badge tone="neutral">não executada</Badge>
            )}
            <span className="ml-auto text-[11px] text-slate-500">
              Somente leitura — não altera nem cria backups.
            </span>
          </div>
          {validationErr ? (
            <div className="m-4 rounded-xl border border-rose-500/40 bg-rose-500/10 px-4 py-3 text-xs text-rose-200">
              {validationErr}
            </div>
          ) : null}
          {!validation && !validationErr ? (
            <div className="px-4 py-6 text-center text-xs leading-relaxed text-slate-500">
              Clique em <b className="text-slate-300">Validar dados</b> para conferir players.bcd, teams.bcd, uniforms.bcd,
              rosters.bcd (contra players), stadiums.bcd, globstr.bcs, music.txt, ditty.txt, filetbl.txt e as pastas
              principais.
            </div>
          ) : null}
          {validation && validation.length > 0 ? (
            <div className="max-h-[420px] overflow-auto">
              <table className="w-full border-separate border-spacing-0 text-sm">
                <thead>
                  <tr className="text-left text-[11px] uppercase tracking-wider text-slate-500">
                    <th className="sticky top-0 z-10 border-b border-ink-700/70 bg-ink-900/95 px-4 py-2 font-semibold">Item</th>
                    <th className="sticky top-0 z-10 border-b border-ink-700/70 bg-ink-900/95 px-3 py-2 font-semibold">Status</th>
                    <th className="sticky top-0 z-10 border-b border-ink-700/70 bg-ink-900/95 px-3 py-2 font-semibold">Detalhe</th>
                    <th className="sticky top-0 z-10 border-b border-ink-700/70 bg-ink-900/95 px-4 py-2 text-right font-semibold">Tamanho</th>
                  </tr>
                </thead>
                <tbody>
                  {validation.map((item, idx) => (
                    <tr key={`${item.name}-${idx}`} className="hover:bg-ink-800/40">
                      <td className="border-b border-ink-800/60 px-4 py-2 align-top">
                        <div className="text-xs font-semibold text-slate-200">{item.name}</div>
                        <div className="mt-0.5 break-all font-mono text-[10px] text-slate-500">{item.path}</div>
                      </td>
                      <td className="border-b border-ink-800/60 px-3 py-2 align-top">
                        <Badge tone={item.status === "ok" ? "ok" : item.status === "warn" ? "warn" : "err"}>
                          {item.status === "ok" ? "OK" : item.status === "warn" ? "Aviso" : "Erro"}
                        </Badge>
                      </td>
                      <td className="border-b border-ink-800/60 px-3 py-2 align-top text-[11px] leading-relaxed text-slate-400">
                        <span className="break-words">{item.detail}</span>
                      </td>
                      <td className="border-b border-ink-800/60 px-4 py-2 text-right align-top font-mono text-[11px] tabular-nums text-slate-400">
                        {item.size > 0 ? formatBytes(item.size) : "—"}
                      </td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          ) : null}
        </Card>

        {/* ------------------------------------------------ programas de mídia */}
        <Card>
          <div className="flex flex-wrap items-center gap-2 border-b border-ink-700/70 px-4 py-2.5">
            <IconPlay className="h-4 w-4 text-accent-400" />
            <div className="text-sm font-semibold text-slate-100">Programas de mídia (ver e ouvir)</div>
            {mediaTools ? (
              <Badge tone={mediaTools.every((t) => t.status === "ok") ? "ok" : "warn"}>
                {mediaTools.filter((t) => t.status === "ok").length} / {mediaTools.length}
              </Badge>
            ) : null}
            <div className="ml-auto flex flex-wrap gap-1.5">
              <Button
                tone="ghost"
                className="px-2 py-1 text-[11px]"
                disabled={mediaLoading}
                onClick={() => void loadMediaTools()}
              >
                Atualizar
              </Button>
              <Button tone="ghost" className="px-2 py-1 text-[11px]" onClick={() => void openToolsBin()}>
                <IconFolder className="h-3.5 w-3.5" /> Abrir pasta tools_bin
              </Button>
            </div>
          </div>
          {mediaErr ? (
            <div className="m-4 rounded-xl border border-rose-500/40 bg-rose-500/10 px-4 py-3 text-xs text-rose-200">
              {mediaErr}
            </div>
          ) : null}
          {mediaLoading && !mediaTools ? (
            <div className="px-4 py-5 text-center text-xs text-slate-500">Procurando programas…</div>
          ) : null}
          {mediaTools && mediaTools.length > 0 ? (
            <div className="grid gap-2 p-4 sm:grid-cols-2">
              {mediaTools.map((tool) => {
                const ok = tool.status === "ok";
                return (
                  <div
                    key={tool.id}
                    className={cx(
                      "flex flex-col rounded-xl border px-3.5 py-3",
                      ok ? "border-emerald-500/30 bg-emerald-500/[0.04]" : "border-amber-500/35 bg-amber-500/[0.05]",
                    )}
                  >
                    <div className="flex flex-wrap items-center gap-1.5">
                      <span className="text-sm font-semibold text-slate-100">{tool.name}</span>
                      <Badge tone={ok ? "ok" : "warn"}>{ok ? "Disponível" : "Ausente"}</Badge>
                    </div>
                    <p className="mt-1.5 text-[11px] leading-relaxed text-slate-400">
                      {MEDIA_TOOL_PURPOSE[tool.id] ?? ""}
                    </p>
                    <div className="mt-2 break-all rounded-lg border border-ink-700/70 bg-ink-900/50 px-2.5 py-1.5 font-mono text-[10px] leading-relaxed text-slate-400">
                      {tool.path || "não encontrado em tools_bin nem no PATH"}
                    </div>
                    <div className="mt-2.5 flex flex-wrap gap-2">
                      <Button
                        tone="ghost"
                        className="px-2.5 py-1 text-[11px]"
                        onClick={() => void openToolURL(tool.siteUrl)}
                      >
                        <span>Abrir site</span>
                        <span aria-hidden="true">↗</span>
                      </Button>
                      <Button
                        tone="primary"
                        className="px-2.5 py-1 text-[11px]"
                        onClick={() => void openToolURL(tool.downloadUrl)}
                      >
                        <span>Baixar</span>
                        <span aria-hidden="true">↗</span>
                      </Button>
                    </div>
                  </div>
                );
              })}
            </div>
          ) : null}
          <div className="border-t border-ink-700/70 bg-ink-900/30 px-4 py-2.5 text-[11px] leading-relaxed text-slate-500">
            Os programas ficam em tools_bin ao lado do editor (ou no PATH) e são opcionais: sem eles o editor abre
            normalmente, mas as prévias de vídeo .bik e a decodificação de áudio ficam indisponíveis. O pacote inclui
            FFmpeg (build LGPL compartilhado), FFprobe e vgmstream-cli; consulte tools_bin/THIRD_PARTY_NOTICES.md.
          </div>
        </Card>

        {/* -------------------------------------------------------- exportação */}
        <Card>
          <div className="flex flex-wrap items-center gap-2 border-b border-ink-700/70 px-4 py-2.5">
            <IconDownload className="h-4 w-4 text-accent-400" />
            <div className="text-sm font-semibold text-slate-100">Exportar pacote (.tb2pack)</div>
            <Badge tone="info">{categories.length} categoria(s)</Badge>
            <div className="ml-auto flex flex-wrap gap-1.5">
              <Button
                tone="ghost"
                className="px-2 py-1 text-[11px]"
                disabled={catsLoading || exporting}
                onClick={() => setExportSel(boolMap(categories.map((c) => c.id), true))}
              >
                Selecionar todas
              </Button>
              <Button
                tone="ghost"
                className="px-2 py-1 text-[11px]"
                disabled={catsLoading || exporting}
                onClick={() => setExportSel(boolMap(categories.map((c) => c.id), false))}
              >
                Limpar seleção
              </Button>
              <Button
                tone="ghost"
                className="px-2 py-1 text-[11px]"
                disabled={catsLoading || exporting}
                onClick={() => void loadCategories()}
                title="Recontar arquivos das origens atuais"
              >
                Atualizar contagem
              </Button>
            </div>
          </div>
          {catsErr ? (
            <div className="m-4 rounded-xl border border-rose-500/40 bg-rose-500/10 px-4 py-3 text-xs text-rose-200">
              {catsErr}
            </div>
          ) : null}
          {catsLoading ? (
            <div className="px-4 py-5 text-center text-xs text-slate-500">Contando arquivos das categorias…</div>
          ) : categories.length === 0 && !catsErr ? (
            <div className="px-4 py-5 text-center text-xs text-slate-500">Nenhuma categoria disponível.</div>
          ) : (
            <div className="grid gap-2 p-4 sm:grid-cols-2">
              {categories.map((c) => {
                const on = Boolean(exportSel[c.id]);
                const empty = c.files === 0;
                return (
                  <label
                    key={c.id}
                    className={cx(
                      "flex cursor-pointer items-start gap-2.5 rounded-xl border px-3 py-2.5 transition",
                      on ? "border-accent-500/50 bg-accent-500/[0.05]" : "border-ink-700/80 bg-ink-900/35 hover:border-ink-600",
                      empty ? "opacity-60" : "",
                    )}
                  >
                    <input
                      type="checkbox"
                      className="mt-0.5 h-4 w-4 shrink-0 accent-amber-400"
                      checked={on}
                      onChange={(e) => setExportSel((cur) => ({ ...cur, [c.id]: e.target.checked }))}
                      disabled={exporting}
                    />
                    <span className="min-w-0">
                      <span className="flex flex-wrap items-center gap-1.5">
                        <span className="text-xs font-semibold text-slate-100">{c.label}</span>
                        <Badge tone={empty ? "warn" : "neutral"}>
                          {c.files} arq. · {formatBytes(c.size)}
                        </Badge>
                      </span>
                      <span className="mt-0.5 block text-[10px] leading-relaxed text-slate-500">{c.hint}</span>
                    </span>
                  </label>
                );
              })}
            </div>
          )}
          <div className="flex flex-wrap items-center gap-3 border-t border-ink-700/70 bg-ink-900/30 px-4 py-3">
            <div className="text-[11px] text-slate-400">
              Selecionado: <b className="text-slate-200">{exportFiles}</b> arquivo(s) ·{" "}
              <b className="text-slate-200">{formatBytes(exportBytes)}</b>
              <span className="ml-2 text-slate-600">O pacote usa as origens individuais ativas.</span>
            </div>
            <Button
              tone="primary"
              className="ml-auto"
              disabled={exporting || exportChosen.length === 0}
              onClick={() => void doExport()}
              title="Escolher onde salvar o pacote .tb2pack (fora de game/data)"
            >
              <IconDownload className="h-4 w-4" /> {exporting ? "Exportando…" : "Exportar pacote…"}
            </Button>
          </div>
          {exportResult ? (
            <div className="border-t border-emerald-500/30 bg-emerald-500/[0.06] px-4 py-3 text-xs leading-relaxed text-emerald-200">
              <div className="font-semibold text-emerald-300">Pacote exportado</div>
              <div className="mt-1 break-all font-mono text-[11px]">{exportResult.path}</div>
              <div className="mt-1 text-[11px] text-emerald-200/80">
                {exportResult.fileCount} arquivo(s) · {formatBytes(exportResult.size)} ·{" "}
                {(exportResult.categories ?? []).map((c) => c.id).join(", ")}
              </div>
            </div>
          ) : null}
        </Card>

        {/* -------------------------------------------------------- importação */}
        <Card>
          <div className="flex flex-wrap items-center gap-2 border-b border-ink-700/70 px-4 py-2.5">
            <IconUpload className="h-4 w-4 text-accent-400" />
            <div className="text-sm font-semibold text-slate-100">Importar pacote (.tb2pack)</div>
            {inspect ? (
              <>
                <Badge tone="info">
                  {inspect.fileCount} arq. · {formatBytes(inspect.totalSize)}
                </Badge>
                {bundleValidOK === true ? <Badge tone="ok">validado</Badge> : null}
                {bundleValidOK === false ? <Badge tone="err">inválido</Badge> : null}
              </>
            ) : (
              <Badge tone="neutral">nenhum pacote selecionado</Badge>
            )}
            <div className="ml-auto flex flex-wrap gap-2">
              {inspect ? (
                <Button tone="ghost" className="px-2 py-1 text-[11px]" disabled={importing} onClick={closeInspect}>
                  <IconReset className="h-3.5 w-3.5" /> Fechar pacote
                </Button>
              ) : null}
              <Button
                tone={inspect ? "ghost" : "primary"}
                disabled={pickBusy || importing}
                onClick={() => void pickBundle()}
                title="Escolher um arquivo .tb2pack e inspecionar o manifesto"
              >
                <IconUpload className="h-4 w-4" /> {pickBusy ? "Lendo pacote…" : inspect ? "Escolher outro pacote…" : "Escolher pacote…"}
              </Button>
            </div>
          </div>

          {!inspect ? (
            <div className="px-4 py-6 text-center text-xs leading-relaxed text-slate-500">
              Escolha um pacote <code className="font-mono text-slate-400">.tb2pack</code> criado pelo editor (ou por outro
              criador). Antes de gravar, use <b className="text-slate-300">Validar pacote</b>: tamanho, SHA-256 e formatos
              conhecidos de <u>todos</u> os arquivos são conferidos. Cada arquivo substituído ganha backup verificado.
            </div>
          ) : (
            <>
              <div className="grid gap-3 border-b border-ink-700/70 px-4 py-3 text-[11px] text-slate-400 sm:grid-cols-2">
                <div>
                  <div className="text-[10px] font-semibold uppercase tracking-wider text-slate-500">Arquivo do pacote</div>
                  <div className="mt-0.5 break-all font-mono text-[11px] text-slate-200">{inspect.path}</div>
                </div>
                <div>
                  <div className="text-[10px] font-semibold uppercase tracking-wider text-slate-500">Manifesto</div>
                  <div className="mt-0.5 font-mono text-[11px] text-slate-300">
                    {inspect.format} · v{inspect.version} · {inspect.createdAt}
                  </div>
                  <div className="mt-0.5 break-all text-[10px] text-slate-500" title={inspect.source}>
                    origem: {inspect.source || "—"}
                  </div>
                </div>
              </div>

              <div className="grid gap-2 px-4 py-3 sm:grid-cols-2">
                {(inspect.categories ?? []).map((c) => {
                  const on = Boolean(importSel[c.id]);
                  return (
                    <label
                      key={c.id}
                      className={cx(
                        "flex cursor-pointer items-start gap-2.5 rounded-xl border px-3 py-2.5 transition",
                        on ? "border-accent-500/50 bg-accent-500/[0.05]" : "border-ink-700/80 bg-ink-900/35 hover:border-ink-600",
                      )}
                    >
                      <input
                        type="checkbox"
                        className="mt-0.5 h-4 w-4 shrink-0 accent-amber-400"
                        checked={on}
                        onChange={(e) => setImportSel((cur) => ({ ...cur, [c.id]: e.target.checked }))}
                        disabled={importing}
                      />
                      <span className="min-w-0">
                        <span className="flex flex-wrap items-center gap-1.5">
                          <span className="text-xs font-semibold text-slate-100">{c.label}</span>
                          <Badge tone="neutral">
                            {c.files} arq. · {formatBytes(c.size)}
                          </Badge>
                        </span>
                        <span className="mt-0.5 block text-[10px] leading-relaxed text-slate-500">{c.hint}</span>
                      </span>
                    </label>
                  );
                })}
              </div>

              <div className="border-t border-ink-700/70">
                <div className="flex items-center justify-between gap-2 bg-ink-900/40 px-4 py-1.5 text-[10px] font-semibold uppercase tracking-wider text-slate-500">
                  <span>Arquivos do pacote ({inspect.fileCount})</span>
                  <span className="font-normal normal-case tracking-normal text-slate-600">
                    desmarque categorias acima para não importá-las
                  </span>
                </div>
                <div className="max-h-[280px] overflow-auto">
                  <table className="w-full border-separate border-spacing-0 text-sm">
                    <thead>
                      <tr className="text-left text-[10px] uppercase tracking-wider text-slate-500">
                        <th className="sticky top-0 z-10 border-b border-ink-700/70 bg-ink-900/95 px-4 py-1.5 font-semibold">Caminho</th>
                        <th className="sticky top-0 z-10 border-b border-ink-700/70 bg-ink-900/95 px-3 py-1.5 font-semibold">Categoria</th>
                        <th className="sticky top-0 z-10 border-b border-ink-700/70 bg-ink-900/95 px-3 py-1.5 text-right font-semibold">Tamanho</th>
                        <th className="sticky top-0 z-10 border-b border-ink-700/70 bg-ink-900/95 px-4 py-1.5 font-semibold">SHA-256</th>
                        {bundleValidations ? (
                          <th className="sticky top-0 z-10 border-b border-ink-700/70 bg-ink-900/95 px-3 py-1.5 font-semibold">Validação</th>
                        ) : null}
                      </tr>
                    </thead>
                    <tbody>
                      {(inspect.files ?? []).map((f) => {
                        const chosen = Boolean(importSel[f.category]);
                        const v = valByPath[f.path];
                        return (
                          <tr key={f.path} className={cx(chosen ? "" : "opacity-40", "hover:bg-ink-800/40")}>
                            <td className="border-b border-ink-800/60 px-4 py-1.5 font-mono text-[11px] text-slate-300">{f.path}</td>
                            <td className="border-b border-ink-800/60 px-3 py-1.5 text-[11px] text-slate-400">{f.category}</td>
                            <td className="border-b border-ink-800/60 px-3 py-1.5 text-right font-mono text-[11px] tabular-nums text-slate-400">
                              {formatBytes(f.size)}
                            </td>
                            <td className="border-b border-ink-800/60 px-4 py-1.5 font-mono text-[10px] text-slate-500" title={f.sha256}>
                              {shortHash(f.sha256)}
                            </td>
                            {bundleValidations ? (
                              <td className="border-b border-ink-800/60 px-3 py-1.5">
                                {v ? (
                                  <Badge tone={v.ok ? "ok" : "err"} title={v.error || "SHA-256 e formato conferem"}>
                                    {v.ok ? "OK" : "erro"}
                                  </Badge>
                                ) : (
                                  <Badge tone="warn">não conferido</Badge>
                                )}
                              </td>
                            ) : null}
                          </tr>
                        );
                      })}
                    </tbody>
                  </table>
                </div>
              </div>

              {bundleValErr ? (
                <div className="mx-4 mt-3 rounded-xl border border-rose-500/40 bg-rose-500/10 px-4 py-3 text-xs text-rose-200">
                  {bundleValErr}
                </div>
              ) : null}
              {bundleValidOK === false && (bundleValidations ?? []).some((v) => !v.ok) ? (
                <div className="mx-4 mt-3 rounded-xl border border-rose-500/40 bg-rose-500/10 px-4 py-3 text-xs leading-relaxed text-rose-200">
                  <div className="font-semibold">Arquivos com problema — a importação será recusada por inteiro:</div>
                  <ul className="mt-1 list-disc space-y-0.5 pl-5">
                    {(bundleValidations ?? [])
                      .filter((v) => !v.ok)
                      .map((v) => (
                        <li key={v.path}>
                          <code className="font-mono">{v.path}</code>: {v.error}
                        </li>
                      ))}
                  </ul>
                </div>
              ) : null}

              <div className="mt-3 flex flex-wrap items-center gap-3 border-t border-ink-700/70 bg-ink-900/30 px-4 py-3">
                <div className="text-[11px] text-slate-400">
                  Selecionado para importar: <b className="text-slate-200">{importFiles}</b> arquivo(s) em{" "}
                  <b className="text-slate-200">{importChosen.length}</b> categoria(s).
                  {confirmImport ? (
                    <span className="ml-2 inline-flex items-center gap-1 text-slate-500">
                      <IconLock className="h-3 w-3" /> confirmação ativada
                    </span>
                  ) : null}
                </div>
                <div className="ml-auto flex flex-wrap items-center gap-2">
                  <Button
                    tone="ghost"
                    disabled={validatingBundle || importing}
                    onClick={() => void validateBundle()}
                    title="Conferir hash, tamanho e formato de todos os arquivos do pacote (sem gravar)"
                  >
                    {validatingBundle ? "Validando…" : "Validar pacote"}
                  </Button>
                  <Button
                    tone="primary"
                    disabled={importing || validatingBundle || bundleValidOK !== true || importChosen.length === 0}
                    onClick={() => void doImport()}
                    title={
                      bundleValidOK === true
                        ? "Gravar as categorias selecionadas com backup verificado por arquivo"
                        : "Valide o pacote antes de importar"
                    }
                  >
                    <IconUpload className="h-4 w-4" /> {importing ? "Importando…" : "Importar selecionadas"}
                  </Button>
                </div>
              </div>

              {importResult ? (
                <div className="border-t border-emerald-500/30 bg-emerald-500/[0.06] px-4 py-3 text-xs leading-relaxed text-emerald-200">
                  <div className="font-semibold text-emerald-300">Pacote importado com sucesso</div>
                  <div className="mt-1 text-[11px] text-emerald-200/85">
                    {importResult.imported?.length ?? 0} arquivo(s) · {formatBytes(importResult.bytes)} ·{" "}
                    {importResult.backups?.length ?? 0} backup(s) criado(s) · categorias:{" "}
                    {(importResult.categories ?? []).join(", ")}
                  </div>
                  {(importResult.imported ?? []).length > 0 ? (
                    <details className="mt-1.5">
                      <summary className="cursor-pointer text-[11px] font-semibold text-emerald-300">
                        Ver arquivos importados
                      </summary>
                      <ul className="mt-1 max-h-40 space-y-0.5 overflow-auto font-mono text-[10px] text-emerald-100/80">
                        {(importResult.imported ?? []).map((p) => (
                          <li key={p}>{p}</li>
                        ))}
                      </ul>
                    </details>
                  ) : null}
                </div>
              ) : null}
            </>
          )}
        </Card>

        {!validation && !categories.length ? (
          <EmptyState title="Ferramentas prontas">
            Use as seções acima para validar os dados, exportar ou importar pacotes.
          </EmptyState>
        ) : null}
      </div>
    </div>
  );
}

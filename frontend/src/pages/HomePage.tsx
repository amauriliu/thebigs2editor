import { useEffect, useMemo, useState } from "react";
import { EditorService } from "../../bindings/thebigs2editor/internal/services";
import type { Status } from "../../bindings/thebigs2editor/internal/services/models";
import type { Page } from "../types";
import { Badge, Button, Card, errorText, formatBytes, inputCls, shortHash } from "../components/ui";
import { IconAudio, IconBook, IconFace, IconImage, IconList, IconShield, IconShirt, IconText, IconUsers } from "../components/icons";
import { OriginsPanel } from "../components/OriginsPanel";
import { TableHeader, useTableControls, type TableColumn } from "../components/table";

export function HomePage(props: {
  status: Status;
  onNavigate: (page: Page) => void;
  onReload: () => Promise<void> | void;
  onToast: (kind: "ok" | "err", text: string) => void;
}) {
  const { status, onNavigate, onReload, onToast } = props;
  const [busy, setBusy] = useState<string>("");
  const [pathInput, setPathInput] = useState(status.dataDir ?? "");

  useEffect(() => {
    setPathInput(status.dataDir ?? "");
  }, [status.dataDir]);

  const files = status.files ?? [];
  const manualFiles = files.filter((f) => f.manual);
  const autoFiles = files.filter((f) => !f.manual);

  type MonFile = (typeof files)[number];
  const fileColumns = useMemo<TableColumn<MonFile>[]>(
    () => [
      {
        key: "file",
        label: "Arquivo",
        value: (f) => f.name,
        filterValue: (f) => `${f.name} ${f.rel ?? ""} ${f.path ?? ""}`,
        placeholder: "Nome/caminho…",
        headClassName: "px-5",
      },
      {
        key: "origin",
        label: "Origem",
        value: (f) => (f.manual ? "manual" : "automático"),
        filterValue: (f) => `${f.manual ? "manual" : "automático"} ${f.rel ?? ""} ${f.path ?? ""}`,
        placeholder: "manual/automático…",
      },
      {
        key: "size",
        label: "Tamanho",
        value: (f) => (f.missing ? -1 : f.size ?? 0),
        filterValue: (f) => (f.missing ? "ausente" : formatBytes(f.size ?? 0)),
        placeholder: "Ex.: KB/MB…",
        headClassName: "px-3",
      },
      {
        key: "sha",
        label: "SHA-256",
        value: (f) => f.sha256 ?? "",
        filterValue: (f) => (f.missing ? "ausente não encontrado" : f.sha256 ?? ""),
        placeholder: "Hash…",
        headClassName: "px-3",
      },
      {
        key: "actions",
        label: "",
        value: () => "",
        sortable: false,
        filterable: false,
        headClassName: "px-5 text-right",
      },
    ],
    [],
  );
  const filesTable = useTableControls(files, fileColumns);
  const visibleFiles = filesTable.rows;

  const run = async (label: string, fn: () => Promise<void>) => {
    if (busy) return;
    setBusy(label);
    try {
      await fn();
    } finally {
      setBusy("");
    }
  };

  const pickDataDir = () =>
    run("Escolhendo pasta…", async () => {
      try {
        const chosen = await EditorService.PickDataDir();
        if (!chosen) return;
        await onReload();
        onToast("ok", `Pasta do jogo alterada para ${chosen}`);
      } catch (err) {
        onToast("err", `Não foi possível usar a pasta: ${errorText(err)}`);
      }
    });

  const useTypedPath = () =>
    run("Abrindo pasta…", async () => {
      const path = pathInput.trim();
      if (!path) {
        onToast("err", "Digite o caminho da pasta do jogo (ou de game\\data).");
        return;
      }
      try {
        await EditorService.SetDataDir(path);
        await onReload();
        onToast("ok", `Pasta do jogo alterada para ${path}`);
      } catch (err) {
        onToast("err", `Não foi possível usar a pasta: ${errorText(err)}`);
      }
    });

  const addManualFiles = () =>
    run("Escolhendo arquivos…", async () => {
      try {
        const added = await EditorService.PickMonitoredFiles();
        if (added > 0) {
          await onReload();
          onToast("ok", `${added} arquivo(s) adicionado(s) aos monitorados (somente leitura).`);
        } else if (added === 0) {
          onToast("ok", "Nenhum arquivo novo adicionado aos monitorados.");
        }
      } catch (err) {
        onToast("err", `Não foi possível adicionar arquivos: ${errorText(err)}`);
      }
    });

  const removeManualFile = (path: string) =>
    run("Removendo…", async () => {
      try {
        await EditorService.RemoveMonitoredFile(path);
        await onReload();
        onToast("ok", `Arquivo removido da lista de monitorados (o arquivo não foi apagado).`);
      } catch (err) {
        onToast("err", `Não foi possível remover: ${errorText(err)}`);
      }
    });

  const clearManualFiles = () =>
    run("Limpando…", async () => {
      if (!window.confirm(`Remover os ${manualFiles.length} arquivo(s) monitorados manuais desta pasta?\n\nOs arquivos no disco não são apagados.`)) {
        return;
      }
      try {
        await EditorService.ClearMonitoredFiles();
        await onReload();
        onToast("ok", "Arquivos monitorados manuais removidos (nada foi apagado do disco).");
      } catch (err) {
        onToast("err", `Não foi possível limpar: ${errorText(err)}`);
      }
    });

  const cards: Array<{ page: Page; title: string; value: string; sub: string; icon: React.ReactNode }> = [
    {
      page: "players",
      title: "Jogadores",
      value: String(status.players),
      sub: "registros em players.bcd",
      icon: <IconUsers className="h-5 w-5" />,
    },
    {
      page: "teams",
      title: "Times",
      value: String(status.teams),
      sub: "times em teams.bcd",
      icon: <IconShield className="h-5 w-5" />,
    },
    {
      page: "rosters",
      title: "Elencos",
      value: "45",
      sub: "30 MLB + 14 extras/outras ligas + lendas",
      icon: <IconList className="h-5 w-5" />,
    },
    {
      page: "uniforms",
      title: "Uniformes",
      value: String(status.uniforms),
      sub: "registros em uniforms.bcd",
      icon: <IconShirt className="h-5 w-5" />,
    },
    {
      page: "kits",
      title: "Kits em campo",
      value: "146 uniformes",
      sub: "models/players/*.tex — camadas, relevo, mipmaps e PNGs",
      icon: <IconShirt className="h-5 w-5" />,
    },
    {
      page: "backgrounds",
      title: "Telas e vídeos",
      value: "276",
      sub: "9 grupos — 239 imagens + 37 vídeos .bik",
      icon: <IconImage className="h-5 w-5" />,
    },
    {
      page: "heads",
      title: "Heads e fotos",
      value: "831 + 639",
      sub: "heads .big na pasta heads/ + fotos em photos.big",
      icon: <IconFace className="h-5 w-5" />,
    },
    {
      page: "texts",
      title: "Textos do jogo",
      value: "3687 + 33",
      sub: "globstr.bcs, music.txt e ditty.txt — .txt e pacotes de idioma",
      icon: <IconText className="h-5 w-5" />,
    },
    {
      page: "audio",
      title: "Áudio",
      value: "6 bancos",
      sub: "music, ditties, annoname, paname, announce, pa — WAV, .xma e eventos",
      icon: <IconAudio className="h-5 w-5" />,
    },
    {
      page: "catalogs",
      title: "Catálogos",
      value: "Power-ups",
      sub: "boosts, arremessos e aparência",
      icon: <IconBook className="h-5 w-5" />,
    },
  ];

  const guardTone = status.gameRunning ? "err" : status.gameCheckKnown ? "ok" : "warn";
  const guardLabel = status.gameRunning
    ? "The Bigs 2 está EM EXECUÇÃO"
    : status.gameCheckKnown
      ? "Jogo fechado — gravação liberada"
      : "Não foi possível verificar o jogo";

  return (
    <div className="mx-auto flex max-w-6xl flex-col gap-5 p-6">
      <div className="flex flex-col gap-1">
        <div className="text-[11px] font-bold uppercase tracking-[0.25em] text-accent-400">Port Go + Wails</div>
        <h1 className="text-2xl font-bold text-slate-100">The Bigs 2 — Editor</h1>
        <p className="max-w-3xl text-sm leading-relaxed text-slate-400">
          Nova interface em React + TypeScript + Tailwind sobre o codec portado para Go. Cada operação é validada
          contra o corpus dourado gerado pelo codec Python (mesmos bytes, mesmos hashes). Toda gravação passa por
          guarda do jogo fechado, backup verificado e substituição atômica.
        </p>
      </div>

      <Card className="flex flex-wrap items-center justify-between gap-3 px-5 py-4">
        <div className="flex items-center gap-3">
          <span
            className={
              "flex h-9 w-9 items-center justify-center rounded-xl border " +
              (status.gameRunning
                ? "border-rose-500/40 bg-rose-500/10 text-rose-300"
                : status.gameCheckKnown
                  ? "border-emerald-500/40 bg-emerald-500/10 text-emerald-300"
                  : "border-amber-500/40 bg-amber-500/10 text-amber-300")
            }
          >
            <IconShield className="h-5 w-5" />
          </span>
          <div>
            <div className="text-sm font-semibold text-slate-100">{guardLabel}</div>
            <div className="text-xs text-slate-400">
              Gravar com o jogo aberto é bloqueado: o recomp lê <code className="text-slate-300">game\data</code>{" "}
              direto e a alteração poderia ser perdida.
            </div>
          </div>
        </div>
        <Badge tone={guardTone}>{status.gameRunning ? "BLOQUEADO" : status.gameCheckKnown ? "OK" : "INDETERMINADO"}</Badge>
      </Card>

      <div className="grid grid-cols-2 gap-4 md:grid-cols-3 xl:grid-cols-4">
        {cards.map((c) => (
          <button
            key={c.page}
            type="button"
            onClick={() => onNavigate(c.page)}
            className="group flex flex-col items-start gap-2 rounded-2xl border border-ink-700/80 bg-ink-850/70 p-4 text-left shadow-xl shadow-black/20 transition hover:border-accent-500/50 hover:bg-ink-800/80"
          >
            <span className="flex h-9 w-9 items-center justify-center rounded-xl bg-ink-800 text-accent-400 transition group-hover:bg-accent-500/15">
              {c.icon}
            </span>
            <div className="text-2xl font-bold tabular-nums text-slate-100">{c.value}</div>
            <div className="text-sm font-semibold text-slate-200">{c.title}</div>
            <div className="text-[11px] leading-snug text-slate-500">{c.sub}</div>
          </button>
        ))}
      </div>

      <div className="grid gap-4 lg:grid-cols-5">
        <Card className="lg:col-span-3">
          <div className="border-b border-ink-700/70 px-5 py-3">
            <div className="flex flex-wrap items-center gap-2">
              <div className="text-sm font-semibold text-slate-100">Arquivos monitorados</div>
              <Badge tone="neutral">{autoFiles.length} do jogo + {manualFiles.length} {manualFiles.length === 1 ? "manual" : "manuais"}</Badge>
              {filesTable.activeFilterCount > 0 ? (
                <button
                  type="button"
                  onClick={filesTable.clearFilters}
                  className="rounded-lg border border-ink-600 px-2 py-1 text-[11px] font-semibold text-slate-300 hover:bg-ink-800"
                  title="Limpar filtros por coluna"
                >
                  Limpar colunas ({filesTable.activeFilterCount})
                </button>
              ) : null}
            </div>
            <div className="mt-0.5 break-all font-mono text-[11px] text-slate-500">{status.dataDir}</div>
          </div>

          <div className="space-y-2 border-b border-ink-700/70 bg-ink-900/30 px-5 py-3">
            <div className="flex flex-wrap items-center gap-2">
              <Button tone="primary" className="text-xs" disabled={!!busy} onClick={() => void pickDataDir()} title="Abrir o seletor de pasta do jogo">
                {busy === "Escolhendo pasta…" ? "Abrindo seletor…" : "Escolher pasta do jogo…"}
              </Button>
              <Button className="text-xs" disabled={!!busy} onClick={() => void addManualFiles()} title="Escolher arquivos de outros locais para acompanhar tamanho e SHA-256 (somente leitura)">
                {busy === "Escolhendo arquivos…" ? "Abrindo seletor…" : "Adicionar arquivos monitorados…"}
              </Button>
              {manualFiles.length > 0 ? (
                <Button tone="ghost" className="text-xs" disabled={!!busy} onClick={() => void clearManualFiles()}>
                  Limpar manuais
                </Button>
              ) : null}
            </div>
            <div className="flex flex-wrap items-center gap-2">
              <input
                className={inputCls + " min-w-[220px] flex-1 py-1.5 font-mono text-[11px]"}
                placeholder="Cole aqui o caminho da pasta do jogo (ou de game\data)…"
                value={pathInput}
                onChange={(e) => setPathInput(e.target.value)}
                onKeyDown={(e) => {
                  if (e.key === "Enter") void useTypedPath();
                }}
              />
              <Button className="text-xs" disabled={!!busy} onClick={() => void useTypedPath()} title="Usar a pasta digitada (valida database/players.bcd)">
                {busy === "Abrindo pasta…" ? "Validando…" : "Usar esta pasta"}
              </Button>
            </div>
            <div className="text-[10px] leading-relaxed text-slate-500">
              Os 5 arquivos <code className="font-mono">.bcd</code> do jogo são acompanhados automaticamente. Os arquivos
              manuais podem estar em qualquer pasta e são apenas lidos (tamanho e SHA-256), nunca gravados. A lista manual
              fica salva nas configurações do editor, separada por pasta do jogo.
            </div>
          </div>

          <div className="overflow-x-auto">
            <table className="w-full border-separate border-spacing-0 text-sm">
              <TableHeader columns={fileColumns} controls={filesTable} />
              <tbody>
                {visibleFiles.map((f) => (
                  <tr key={`${f.manual ? "m" : "a"}-${f.path || f.rel || f.name}`} className="border-t border-ink-800/80">
                    <td className="px-5 py-2 align-top">
                      <div className="break-words font-medium text-slate-200" title={f.path || f.name}>
                        {f.name}
                      </div>
                      {f.manual && f.path && f.path !== f.name ? (
                        <div className="mt-0.5 break-all font-mono text-[10px] leading-tight text-slate-500" title={f.path}>
                          {f.path}
                        </div>
                      ) : null}
                      {f.missing ? (
                        <span className="mt-0.5 inline-flex rounded-md border border-rose-500/40 bg-rose-500/10 px-1.5 py-0.5 text-[9px] font-semibold text-rose-300">
                          ausente
                        </span>
                      ) : null}
                    </td>
                    <td className="px-3 py-2 align-top">
                      {f.manual ? <Badge tone="info">manual</Badge> : <Badge tone="neutral">automático</Badge>}
                    </td>
                    <td className="whitespace-nowrap px-3 py-2 align-top tabular-nums text-slate-400">
                      {f.missing ? "—" : formatBytes(f.size)}
                    </td>
                    <td className="whitespace-nowrap px-3 py-2 align-top font-mono text-xs text-slate-400" title={f.sha256}>
                      {f.missing ? <span className="text-rose-300/80">não encontrado</span> : shortHash(f.sha256)}
                    </td>
                    <td className="whitespace-nowrap px-5 py-2 text-right align-top">
                      {f.manual ? (
                        <button
                          type="button"
                          disabled={!!busy}
                          onClick={() => void removeManualFile(f.path || f.rel || f.name)}
                          className="rounded-md px-2 py-0.5 text-[11px] font-semibold text-rose-300 hover:bg-rose-500/10 disabled:opacity-40"
                          title="Remover da lista de monitorados (não apaga o arquivo)"
                        >
                          Remover
                        </button>
                      ) : null}
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>

          <OriginsPanel
            onToast={onToast}
            onChanged={() => {
              void onReload();
            }}
          />
        </Card>

        <Card className="lg:col-span-2">
          <div className="border-b border-ink-700/70 px-5 py-3">
            <div className="text-sm font-semibold text-slate-100">Etapas da migração</div>
            <div className="text-xs text-slate-500">Python → Go + Wails</div>
          </div>
          <ul className="space-y-2.5 px-5 py-4 text-sm">
            <li className="flex gap-2 text-slate-300">
              <span className="mt-0.5 text-emerald-400">✔</span>
              <span>
                <b>Codec (players, teams, uniforms, rosters, stadiums, catálogos)</b> portado para Go com testes
                diferenciais contra o Python.
              </span>
            </li>
            <li className="flex gap-2 text-slate-300">
              <span className="mt-0.5 text-emerald-400">✔</span>
              <span>
                <b>UI React/TS/Tailwind no Wails v3</b>: edição de jogadores (aparência, habilidades, power-ups,
                arremessos), times, uniformes, trocas de elencos e consulta de catálogos.
              </span>
            </li>
            <li className="flex gap-2 text-slate-300">
              <span className="mt-0.5 text-emerald-400">✔</span>
              <span>
                <b>Telas e vídeos (backgrounds)</b>: 9 grupos, 239 texturas BCT e 37 vídeos Bink com prévias
                PNG/MP4, troca de imagens/vídeos e gravação atômica com backup verificado.
              </span>
            </li>
            <li className="flex gap-2 text-slate-300">
              <span className="mt-0.5 text-emerald-400">✔</span>
              <span>
                <b>Heads 3D e fotos 2D</b>: seletor de heads com prévia .tex em PNG, importação/exportação com backup,
                instruções manuais de troca e editor de fotos 256×256 em lote no photos.big.
              </span>
            </li>
            <li className="flex gap-2 text-slate-300">
              <span className="mt-0.5 text-emerald-400">✔</span>
              <span>
                <b>Textos do jogo</b>: globstr.bcs, music.txt e ditty.txt com busca, edição em lote, exportar/importar
                .txt e pacotes de idioma.
              </span>
            </li>
            <li className="flex gap-2 text-slate-300">
              <span className="mt-0.5 text-emerald-400">✔</span>
              <span>
                <b>Áudio</b>: 6 bancos .big (música, walk-ups e narração), títulos via manifestos, prévia/exportação
                WAV por vgmstream/ffmpeg, importação .xma e mapeamento de eventos.
              </span>
            </li>
            <li className="flex gap-2 text-slate-300">
              <span className="mt-0.5 text-emerald-400">✔</span>
              <span>
                <b>Kits em campo (mips/relief)</b>: camadas de <code>models/players/*.tex</code> com prévia,
                exportação/importação PNG, limpeza automática de relevo (porta de <code>relief.py</code>),
                regeneração e reparo de mipmaps com backup verificado.
              </span>
            </li>
            <li className="flex gap-2 text-slate-300">
              <span className="mt-0.5 text-emerald-400">✔</span>
              <span>
                <b>Elencos completos e escalações</b>: os 45 blocos de <code>rosters.bcd</code> (30 MLB, 14 extras/outras
                ligas e lendas), trocas entre os 30 MLB e edição dos 4 presets de lineup/rotação por bloco.
              </span>
            </li>
            <li className="flex gap-2 text-slate-500">
              <span className="mt-0.5 text-slate-600">□</span>
              <span>Estádios e empacotador headXXXX.big.</span>
            </li>
          </ul>
        </Card>
      </div>
    </div>
  );
}

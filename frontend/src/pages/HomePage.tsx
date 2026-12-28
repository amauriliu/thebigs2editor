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
        value: (f) => (f.manual ? "adicionado" : "do jogo"),
        filterValue: (f) => `${f.manual ? "adicionado" : "do jogo"} ${f.rel ?? ""} ${f.path ?? ""}`,
        placeholder: "adicionado/do jogo…",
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
        onToast("ok", `Pronto! O editor agora está lendo o jogo em ${chosen}. Nada foi alterado nos arquivos.`);
      } catch (err) {
        onToast("err", `${errorText(err)} Nada foi alterado; você pode tentar de novo.`);
      }
    });

  const useTypedPath = () =>
    run("Abrindo pasta…", async () => {
      const path = pathInput.trim();
      if (!path) {
        onToast("err", "Digite o caminho da pasta do jogo (a que contém a pasta game) ou da pasta game\\data.");
        return;
      }
      try {
        const chosen = await EditorService.UseDataDir(path);
        await onReload();
        onToast("ok", `Pronto! O editor agora está lendo o jogo em ${chosen || path}. Nada foi alterado nos arquivos.`);
      } catch (err) {
        onToast("err", `${errorText(err)} Nada foi alterado; você pode tentar de novo.`);
      }
    });

  const addManualFiles = () =>
    run("Escolhendo arquivos…", async () => {
      try {
        const added = await EditorService.PickMonitoredFiles();
        if (added > 0) {
          await onReload();
          onToast("ok", `${added} arquivo(s) adicionado(s) à lista de acompanhados. Eles só são lidos, nunca alterados.`);
        } else if (added === 0) {
          onToast("ok", "Nenhum arquivo novo adicionado à lista de acompanhados.");
        }
      } catch (err) {
        onToast("err", `Não consegui adicionar os arquivos: ${errorText(err)} Nada foi alterado.`);
      }
    });

  const removeManualFile = (path: string) =>
    run("Removendo…", async () => {
      try {
        await EditorService.RemoveMonitoredFile(path);
        await onReload();
        onToast("ok", "Arquivo removido da lista de acompanhados. O arquivo continua no disco; nada foi apagado.");
      } catch (err) {
        onToast("err", `Não consegui remover o arquivo: ${errorText(err)} Nada foi alterado.`);
      }
    });

  const clearManualFiles = () =>
    run("Limpando…", async () => {
      if (!window.confirm(`Remover os ${manualFiles.length} arquivo(s) adicionados por você da lista de acompanhados?\n\nOs arquivos no disco não são apagados.`)) {
        return;
      }
      try {
        await EditorService.ClearMonitoredFiles();
        await onReload();
        onToast("ok", "Arquivos removidos da lista de acompanhados. Nada foi apagado do disco.");
      } catch (err) {
        onToast("err", `Não consegui limpar a lista: ${errorText(err)} Nada foi alterado.`);
      }
    });

  const cards: Array<{ page: Page; title: string; value: string; sub: string; icon: React.ReactNode }> = [
    {
      page: "players",
      title: "Jogadores",
      value: String(status.players),
      sub: "nome, habilidades, arremessos e aparência",
      icon: <IconUsers className="h-5 w-5" />,
    },
    {
      page: "teams",
      title: "Times",
      value: String(status.teams),
      sub: "cidade, nome, liga e divisão",
      icon: <IconShield className="h-5 w-5" />,
    },
    {
      page: "rosters",
      title: "Elencos",
      value: "45",
      sub: "30 times da MLB + outras ligas e lendas",
      icon: <IconList className="h-5 w-5" />,
    },
    {
      page: "uniforms",
      title: "Uniformes",
      value: String(status.uniforms),
      sub: "cores, estilo e padrões",
      icon: <IconShirt className="h-5 w-5" />,
    },
    {
      page: "kits",
      title: "Kits em campo",
      value: "146 uniformes",
      sub: "texturas das roupas durante a partida",
      icon: <IconShirt className="h-5 w-5" />,
    },
    {
      page: "backgrounds",
      title: "Telas e vídeos",
      value: "276",
      sub: "imagens de fundo, logotipos e vídeos de abertura",
      icon: <IconImage className="h-5 w-5" />,
    },
    {
      page: "heads",
      title: "Heads e fotos",
      value: "831 + 639",
      sub: "rostos 3D e fotos 2D dos jogadores",
      icon: <IconFace className="h-5 w-5" />,
    },
    {
      page: "texts",
      title: "Textos do jogo",
      value: "3687 + 33",
      sub: "textos de interface, músicas e frases",
      icon: <IconText className="h-5 w-5" />,
    },
    {
      page: "audio",
      title: "Áudio",
      value: "6 bancos",
      sub: "música, anúncios e narração — ouvir e trocar",
      icon: <IconAudio className="h-5 w-5" />,
    },
    {
      page: "catalogs",
      title: "Catálogos",
      value: "Consulta",
      sub: "posições, arremessos, power-ups e aparência",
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
          Aqui você vê um resumo do The Bigs 2 que o editor encontrou e a pasta que está sendo usada. Escolha um
          cartão para abrir uma área de edição. Navegar não altera nada no jogo: cada gravação só acontece quando você
          clica em Salvar, e o editor guarda uma cópia do arquivo original antes de trocar.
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
              {status.gameRunning
                ? "Feche o The Bigs 2 e clique em Recarregar. Enquanto ele estiver aberto, o editor não grava nada."
                : status.gameCheckKnown
                  ? "Tudo certo para gravar: cada alteração só é aplicada quando você clica em Salvar, e o original é copiado antes."
                  : "Não consegui confirmar se o jogo está fechado; por segurança, a gravação fica bloqueada. Clique em Recarregar ou feche o jogo e tente de novo."}
            </div>
          </div>
        </div>
        <Badge tone={guardTone}>
          {status.gameRunning ? "GRAVAÇÃO BLOQUEADA" : status.gameCheckKnown ? "GRAVAÇÃO LIBERADA" : "BLOQUEADA POR SEGURANÇA"}
        </Badge>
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
              <div className="text-sm font-semibold text-slate-100">Arquivos do jogo acompanhados</div>
              <Badge tone="neutral">
                {autoFiles.length} do jogo + {manualFiles.length}{" "}
                {manualFiles.length === 1 ? "adicionado por você" : "adicionados por você"}
              </Badge>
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
              <Button
                tone="primary"
                className="text-xs"
                disabled={!!busy}
                onClick={() => void pickDataDir()}
                title="Abre uma janela do Windows para você escolher onde o The Bigs 2 está instalado. O editor confere se o jogo está lá e lembra da escolha; nada é alterado."
              >
                {busy === "Escolhendo pasta…" ? "Abrindo a janela de pastas…" : "Escolher pasta do jogo…"}
              </Button>
              <Button
                className="text-xs"
                disabled={!!busy}
                onClick={() => void addManualFiles()}
                title="Escolher outros arquivos do seu computador só para conferir tamanho e código de verificação (SHA-256). Eles são apenas lidos, nunca alterados."
              >
                {busy === "Escolhendo arquivos…" ? "Abrindo a janela de arquivos…" : "Acompanhar outros arquivos…"}
              </Button>
              {manualFiles.length > 0 ? (
                <Button
                  tone="ghost"
                  className="text-xs"
                  disabled={!!busy}
                  onClick={() => void clearManualFiles()}
                  title="Remove da lista os arquivos adicionados por você. Os arquivos continuam no disco; nada é apagado."
                >
                  Limpar adicionados
                </Button>
              ) : null}
            </div>
            <div className="text-[11px] leading-relaxed text-slate-400">
              Ao clicar em “Escolher pasta do jogo…”, o Windows abre uma janela para você localizar a pasta onde o The
              Bigs 2 está instalado (ou a pasta game\data). O editor confere se o jogo está lá, passa a ler dessa pasta
              e lembra da escolha na próxima vez. Se você cancelar, nada muda.
            </div>
            <div className="flex flex-wrap items-center gap-2">
              <input
                className={inputCls + " min-w-[220px] flex-1 py-1.5 font-mono text-[11px]"}
                placeholder="Ou cole aqui o caminho da pasta do jogo (a que contém a pasta game) ou de game\data…"
                value={pathInput}
                onChange={(e) => setPathInput(e.target.value)}
                onKeyDown={(e) => {
                  if (e.key === "Enter") void useTypedPath();
                }}
              />
              <Button
                className="text-xs"
                disabled={!!busy}
                onClick={() => void useTypedPath()}
                title="Confere o caminho digitado, passa a usar essa pasta do jogo e lembra da escolha. Se a pasta estiver errada, nada muda."
              >
                {busy === "Abrindo pasta…" ? "Conferindo…" : "Usar esta pasta"}
              </Button>
            </div>
            <div className="text-[10px] leading-relaxed text-slate-500">
              Digitou o caminho? Ao clicar em “Usar esta pasta”, o editor confere se encontrou o The Bigs 2 nela, passa
              a ler dessa pasta e lembra da escolha na próxima vez. Se a pasta estiver errada, o editor avisa e nada
              muda. O editor também acompanha automaticamente os arquivos principais do jogo e mostra o tamanho e o
              código de verificação (SHA-256) de cada um. Os arquivos adicionados por você podem estar em qualquer
              pasta e são apenas lidos, nunca alterados.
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
                      {f.manual ? <Badge tone="info">adicionado</Badge> : <Badge tone="neutral">do jogo</Badge>}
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
                          title="Remove da lista de acompanhados (o arquivo não é apagado)"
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
            <div className="text-sm font-semibold text-slate-100">O que já funciona neste editor</div>
            <div className="text-xs text-slate-500">Recursos disponíveis nesta versão</div>
          </div>
          <ul className="space-y-2.5 px-5 py-4 text-sm">
            <li className="flex gap-2 text-slate-300">
              <span className="mt-0.5 text-emerald-400">✔</span>
              <span>
                <b>Jogadores, times, uniformes e elencos</b>: nome, atributos, aparência, arremessos, escalações,
                rotações e trocas entre times.
              </span>
            </li>
            <li className="flex gap-2 text-slate-300">
              <span className="mt-0.5 text-emerald-400">✔</span>
              <span>
                <b>Telas e vídeos</b>: imagens de fundo, logotipos e vídeos de abertura, com prévia, troca e cópia do
                original.
              </span>
            </li>
            <li className="flex gap-2 text-slate-300">
              <span className="mt-0.5 text-emerald-400">✔</span>
              <span>
                <b>Heads e fotos</b>: rostos 3D e fotos 2D dos jogadores, com prévia, importação, exportação e
                instruções de troca.
              </span>
            </li>
            <li className="flex gap-2 text-slate-300">
              <span className="mt-0.5 text-emerald-400">✔</span>
              <span>
                <b>Textos do jogo</b>: textos de interface, músicas e frases, com busca, edição, exportar/importar .txt
                e pacotes de idioma.
              </span>
            </li>
            <li className="flex gap-2 text-slate-300">
              <span className="mt-0.5 text-emerald-400">✔</span>
              <span>
                <b>Áudio</b>: música, anúncios e narração, com prévia, exportação em WAV, importação e nomes de eventos.
              </span>
            </li>
            <li className="flex gap-2 text-slate-300">
              <span className="mt-0.5 text-emerald-400">✔</span>
              <span>
                <b>Kits em campo</b>: texturas das roupas durante a partida, com prévia, troca de imagens e reparo com
                cópia do original.
              </span>
            </li>
            <li className="flex gap-2 text-slate-300">
              <span className="mt-0.5 text-emerald-400">✔</span>
              <span>
                <b>Ferramentas</b>: validar os dados do jogo e exportar/importar pacotes de alterações .tb2pack com
                confirmação.
              </span>
            </li>
            <li className="flex gap-2 text-slate-500">
              <span className="mt-0.5 text-slate-600">□</span>
              <span>Ainda não disponível: edição de estádios e criação de pacotes de rosto (headXXXX.big).</span>
            </li>
          </ul>
          <div className="border-t border-ink-700/70 px-5 py-3 text-[11px] leading-relaxed text-slate-500">
            Toda gravação confere os dados, guarda uma cópia do arquivo original e só então substitui o arquivo. Se
            algo falhar, o original é mantido.
          </div>
        </Card>
      </div>
    </div>
  );
}

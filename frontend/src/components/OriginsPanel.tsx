import { useCallback, useEffect, useMemo, useState } from "react";
import { EditorService } from "../../bindings/thebigs2editor/internal/services";
import type { OriginInfo } from "../../bindings/thebigs2editor/internal/services/models";
import { Badge, Button, cx, errorText, formatBytes, shortHash } from "../components/ui";
import { IconFolder, IconSearch } from "../components/icons";

type OriginGroup = { name: string; items: OriginInfo[] };

/**
 * Origens individuais dos conjuntos de dados do jogo (arquivos monitorados):
 * cada item pode vir de uma pasta própria, sem trocar a pasta coletiva.
 */
export function OriginsPanel(props: { onToast: (kind: "ok" | "err", text: string) => void; onChanged?: () => void }) {
  const { onToast, onChanged } = props;
  const [items, setItems] = useState<OriginInfo[]>([]);
  const [loading, setLoading] = useState(true);
  const [busy, setBusy] = useState<string>("");
  const [query, setQuery] = useState("");
  const [showAll, setShowAll] = useState(true);

  const load = useCallback(async () => {
    try {
      const list = await EditorService.Origins();
      setItems(list ?? []);
    } catch (err) {
      onToast("err", `Não foi possível carregar as origens: ${errorText(err)}`);
    } finally {
      setLoading(false);
    }
  }, [onToast]);

  useEffect(() => {
    void load();
  }, [load]);

  const run = async (label: string, fn: () => Promise<void>) => {
    if (busy) return;
    setBusy(label);
    try {
      await fn();
    } catch (err) {
      onToast("err", errorText(err));
    } finally {
      setBusy("");
    }
  };

  const pickOrigin = (item: OriginInfo) =>
    run(`pick:${item.id}`, async () => {
      const chosen = await EditorService.PickOriginDir(item.id);
      if (!chosen) return;
      await load();
      onChanged?.();
      onToast("ok", `Origem individual de “${item.label}” alterada para ${chosen}`);
    });

  const clearOrigin = (item: OriginInfo) =>
    run(`clear:${item.id}`, async () => {
      await EditorService.ClearOriginDir(item.id);
      await load();
      onChanged?.();
      onToast("ok", `“${item.label}” voltou a usar a pasta coletiva.`);
    });

  const clearAll = () =>
    run("clear-all", async () => {
      if (!window.confirm("Remover todas as origens individuais desta pasta do jogo?\n\nOs arquivos no disco não são alterados.")) return;
      await EditorService.ClearAllOriginDirs();
      await load();
      onChanged?.();
      onToast("ok", "Todas as origens individuais foram removidas; vale a pasta coletiva.");
    });

  const openFolder = (item: OriginInfo) =>
    run(`open:${item.id}`, async () => {
      const folder = await EditorService.OpenOriginFolder(item.id);
      onToast("ok", `Pasta aberta: ${folder}`);
    });

  const openData = () =>
    run("open-data", async () => {
      await EditorService.OpenDataFolder();
    });

  const customCount = items.filter((i) => i.custom).length;
  const filtered = useMemo(() => {
    const q = query.trim().toLocaleLowerCase("pt-BR");
    if (!q) return items;
    return items.filter((i) =>
      `${i.label} ${i.group} ${i.rel} ${i.effectivePath} ${i.id}`.toLocaleLowerCase("pt-BR").includes(q),
    );
  }, [items, query]);

  const groups: OriginGroup[] = useMemo(() => {
    const out: OriginGroup[] = [];
    for (const it of filtered) {
      if (!showAll && !it.custom) continue;
      let g = out.find((x) => x.name === it.group);
      if (!g) {
        g = { name: it.group, items: [] };
        out.push(g);
      }
      g.items.push(it);
    }
    return out;
  }, [filtered, showAll]);

  const totalShown = groups.reduce((n, g) => n + g.items.length, 0);

  return (
    <div className="border-t border-ink-700/70">
      <div className="flex flex-wrap items-center gap-2 bg-ink-900/30 px-5 py-3">
        <div className="min-w-0">
          <div className="flex flex-wrap items-center gap-2">
            <span className="text-sm font-semibold text-slate-100">Origens individuais por conjunto de dados</span>
            <Badge tone={customCount > 0 ? "warn" : "neutral"}>
              {customCount > 0 ? `${customCount} personalizada${customCount > 1 ? "s" : ""}` : "todas na pasta coletiva"}
            </Badge>
          </div>
          <div className="mt-0.5 text-[11px] leading-relaxed text-slate-500">
            Troque só a pasta de um conjunto (ex.: uniformes de teste, texturas 3D de jogadores, heads, áudio) sem
            mexer na pasta coletiva do jogo. Para itens de arquivo, escolha a pasta que contém o arquivo de mesmo nome.
          </div>
        </div>
        <div className="ml-auto flex flex-wrap items-center gap-2">
          <Button className="text-xs" disabled={!!busy} onClick={() => void openData()} title="Abrir a pasta coletiva do jogo">
            <IconFolder className="h-3.5 w-3.5" /> Pasta coletiva
          </Button>
          <Button tone="ghost" className="text-xs" disabled={!!busy || customCount === 0} onClick={() => void clearAll()}>
            {busy === "clear-all" ? "Limpando…" : "Limpar todas as origens"}
          </Button>
        </div>
      </div>

      <div className="flex flex-wrap items-center gap-2 border-y border-ink-800/70 bg-ink-950/30 px-5 py-2">
        <div className="relative min-w-[200px] flex-1">
          <span className="pointer-events-none absolute left-2.5 top-1/2 -translate-y-1/2 text-slate-500">
            <IconSearch className="h-3.5 w-3.5" />
          </span>
          <input
            className="w-full rounded-lg border border-ink-600 bg-ink-900/80 py-1.5 pl-8 pr-2 text-xs text-slate-100 outline-none transition placeholder:text-slate-500 focus:border-accent-500 focus:ring-2 focus:ring-accent-500/20"
            placeholder="Filtrar origens por nome, grupo ou caminho (ex.: uniformes, heads, models/players)…"
            aria-label="Filtrar origens individuais"
            value={query}
            onChange={(e) => setQuery(e.target.value)}
          />
        </div>
        <button
          type="button"
          onClick={() => setShowAll((v) => !v)}
          className={cx(
            "rounded-lg border px-2.5 py-1.5 text-[11px] font-semibold transition",
            showAll ? "border-ink-600 bg-ink-800 text-slate-200" : "border-accent-500/50 bg-accent-500/15 text-accent-300",
          )}
          title="Mostrar somente itens com pasta individual"
        >
          {showAll ? "Mostrar todas" : "Somente personalizadas"}
        </button>
        <Button tone="ghost" className="px-2 py-1 text-[11px]" disabled={!!busy} onClick={() => void load()} title="Reler origens efetivas">
          Atualizar
        </Button>
      </div>

      <div className="space-y-3 px-5 py-4">
        {loading ? <div className="py-4 text-center text-xs text-slate-500">Carregando origens…</div> : null}
        {!loading && totalShown === 0 ? (
          <div className="rounded-xl border border-ink-700/70 bg-ink-900/40 px-4 py-5 text-center text-xs text-slate-500">
            {showAll ? "Nenhuma origem corresponde ao filtro." : "Nenhuma origem individual configurada — todos os conjuntos usam a pasta coletiva."}
          </div>
        ) : null}
        {groups.map((g) => (
          <div key={g.name} className="overflow-hidden rounded-xl border border-ink-700/70 bg-ink-900/35">
            <div className="border-b border-ink-700/60 bg-ink-900/70 px-3 py-1.5 text-[10px] font-bold uppercase tracking-wider text-slate-400">
              {g.name} <span className="ml-1 font-normal normal-case text-slate-600">({g.items.length})</span>
            </div>
            <div className="divide-y divide-ink-800/70">
              {g.items.map((it) => {
                const opBusy = busy === `pick:${it.id}` || busy === `clear:${it.id}` || busy === `open:${it.id}`;
                return (
                  <div
                    key={it.id}
                    className={cx(
                      "flex flex-wrap items-start gap-2 px-3 py-2.5",
                      it.custom ? "bg-amber-500/[0.04]" : "",
                    )}
                  >
                    <div className="min-w-0 flex-1 basis-[260px]">
                      <div className="flex flex-wrap items-center gap-1.5">
                        <span className="text-xs font-semibold text-slate-200">{it.label}</span>
                        {it.custom ? (
                          <Badge tone="warn">pasta individual</Badge>
                        ) : it.inherited ? (
                          <Badge tone="info">herdada da origem personalizada</Badge>
                        ) : (
                          <Badge tone="neutral">pasta coletiva</Badge>
                        )}
                        {it.exists ? (
                          <span className="text-[10px] tabular-nums text-slate-500">
                            {it.kind === "dir" ? `${it.files} arquivo(s) · ` : ""}
                            {formatBytes(it.size)}
                          </span>
                        ) : (
                          <Badge tone="err">ausente</Badge>
                        )}
                      </div>
                      <div className="mt-1 flex items-center gap-1.5 font-mono text-[10px] text-slate-500">
                        <span className="shrink-0 rounded bg-ink-800 px-1 py-0.5 text-slate-400">{it.rel}</span>
                        {it.exists && it.sha256 ? <span title={`SHA-256: ${it.sha256}`}>{shortHash(it.sha256)}</span> : null}
                      </div>
                      <div
                        className={cx(
                          "mt-0.5 break-all font-mono text-[10px] leading-snug",
                          it.custom ? "text-amber-200/80" : "text-slate-500",
                        )}
                        title={`Caminho efetivo: ${it.effectivePath}\nCaminho padrão: ${it.defaultPath}`}
                      >
                        {it.effectivePath}
                      </div>
                      {it.custom ? (
                        <div className="break-all font-mono text-[9px] text-slate-600" title="Pasta coletiva padrão">
                          padrão: {it.defaultPath}
                        </div>
                      ) : null}
                    </div>
                    <div className="flex shrink-0 flex-wrap items-center justify-end gap-1.5">
                      <Button
                        className="px-2 py-1 text-[11px]"
                        disabled={!!busy}
                        onClick={() => void pickOrigin(it)}
                        title={`Escolher em qual pasta está ${it.kind === "dir" ? it.rel + "/" : it.rel.split("/").pop()}`}
                      >
                        {busy === `pick:${it.id}` ? "Escolhendo…" : "Usar pasta individual…"}
                      </Button>
                      {it.custom ? (
                        <Button
                          tone="ghost"
                          className="px-2 py-1 text-[11px]"
                          disabled={!!busy}
                          onClick={() => void clearOrigin(it)}
                          title="Voltar a usar a pasta coletiva"
                        >
                          {busy === `clear:${it.id}` ? "Removendo…" : "Usar padrão"}
                        </Button>
                      ) : null}
                      <Button
                        tone="ghost"
                        className="px-2 py-1 text-[11px]"
                        disabled={!!busy || opBusy || !it.exists}
                        onClick={() => void openFolder(it)}
                        title="Abrir a pasta efetiva no gerenciador de arquivos"
                      >
                        Abrir pasta
                      </Button>
                    </div>
                  </div>
                );
              })}
            </div>
          </div>
        ))}
      </div>
    </div>
  );
}

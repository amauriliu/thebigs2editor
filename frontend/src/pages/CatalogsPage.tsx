import { useMemo, useState } from "react";
import type { FormMeta, Option } from "../../bindings/thebigs2editor/internal/services/models";
import { Badge, Card, cx, normalize } from "../components/ui";
import { IconBook, IconSearch } from "../components/icons";
import { TableHeader, useTableControls, type TableColumn } from "../components/table";

type AppearanceField = NonNullable<FormMeta["appearance"]>[number];

function OptionGrid(props: { options: Option[] | null | undefined; columns?: string }) {
  const list = props.options ?? [];
  return (
    <div className={cx("grid gap-1.5", props.columns ?? "grid-cols-2 xl:grid-cols-3")}>
      {list.map((o) => (
        <div
          key={`${o.value}-${o.label}`}
          className="flex items-start gap-2 rounded-lg border border-ink-800/80 bg-ink-900/50 px-2.5 py-1.5"
        >
          <span className="shrink-0 rounded-md bg-ink-800 px-1.5 py-0.5 font-mono text-[11px] font-bold tabular-nums text-accent-300">
            {o.value}
          </span>
          <span className="min-w-0 break-words text-xs leading-relaxed text-slate-300">{o.label}</span>
        </div>
      ))}
      {list.length === 0 ? <div className="text-xs italic text-slate-500">(vazio)</div> : null}
    </div>
  );
}

export function CatalogsPage(props: { meta: FormMeta }) {
  const { meta } = props;
  const [query, setQuery] = useState("");
  const [tab, setTab] = useState<string>("all");

  const appearance = meta.appearance ?? [];
  const tabs = useMemo(() => {
    const seen: string[] = [];
    for (const f of appearance) if (!seen.includes(f.tab)) seen.push(f.tab);
    return seen;
  }, [appearance]);

  const mirrored = useMemo(() => Object.entries(meta.mirrored ?? {}), [meta.mirrored]);
  const q = normalize(query.trim());

  const filteredAppearance = useMemo(() => {
    return appearance.filter((f) => {
      if (tab !== "all" && f.tab !== tab) return false;
      if (!q) return true;
      return normalize(`${f.key} ${f.label} ${f.tab} ${f.low} ${f.high}`).includes(q);
    });
  }, [appearance, tab, q]);

  const appearanceColumns = useMemo<TableColumn<AppearanceField>[]>(
    () => [
      {
        key: "key",
        label: "Campo",
        value: (f) => f.key,
        filterValue: (f) => `${f.key} ${f.label}`,
        placeholder: "Campo/rótulo…",
        headClassName: "px-4",
      },
      {
        key: "label",
        label: "Rótulo",
        value: (f) => f.label,
        filterValue: (f) => `${f.label} ${f.key}`,
        placeholder: "Rótulo…",
        headClassName: "px-3",
      },
      {
        key: "tab",
        label: "Aba",
        value: (f) => f.tab,
        filterValue: (f) => f.tab,
        placeholder: "Aba…",
        headClassName: "px-3",
      },
      {
        key: "range",
        label: "Faixa",
        value: (f) => f.low,
        filterValue: (f) => `${f.low} ${f.high} ${f.low}-${f.high}`,
        placeholder: "Ex.: 0 99…",
        headClassName: "px-3",
      },
      {
        key: "catalog",
        label: "Catálogo / opções",
        value: (f) => (f.catalog ? (f.options ?? []).map((o) => `${o.value}=${o.label}`).join(" · ") : ""),
        filterValue: (f) =>
          f.catalog
            ? `catálogo ${(f.options ?? []).map((o) => `${o.value}=${o.label}`).join(" · ")}`
            : "sem catálogo numérico livre",
        placeholder: "Opções/catálogo…",
        headClassName: "px-4",
      },
    ],
    [],
  );
  const appearanceTable = useTableControls(filteredAppearance, appearanceColumns);
  const visibleAppearance = appearanceTable.rows;

  return (
    <div className="mx-auto flex max-w-6xl flex-col gap-5 p-6">
      <div className="flex flex-wrap items-end justify-between gap-3">
        <div>
          <div className="flex items-center gap-2 text-[11px] font-bold uppercase tracking-[0.25em] text-accent-400">
            <IconBook className="h-4 w-4" /> Catálogos embutidos (Go embed)
          </div>
          <h1 className="mt-1 text-2xl font-bold text-slate-100">Catálogos do editor</h1>
          <p className="mt-1 max-w-3xl text-sm text-slate-400">
            Rótulos, valores e faixas compartilhados entre o codec Go e o formulário React. O JSON de catálogos é
            embutido no binário com <code className="text-slate-300">//go:embed</code> e validado contra o golden do Python.
          </p>
        </div>
        <div className="relative w-[280px]">
          <span className="pointer-events-none absolute left-3 top-1/2 -translate-y-1/2 text-slate-500">
            <IconSearch className="h-4 w-4" />
          </span>
          <input
            className="w-full rounded-lg border border-ink-600 bg-ink-900/80 py-1.5 pl-9 pr-3 text-sm text-slate-100 outline-none transition placeholder:text-slate-500 focus:border-accent-500 focus:ring-2 focus:ring-accent-500/20"
            placeholder="Filtrar campos de aparência…"
            value={query}
            onChange={(e) => setQuery(e.target.value)}
          />
        </div>
      </div>

      <div className="grid gap-4 lg:grid-cols-2">
        <Card className="p-4">
          <SectionTitle title="Posições" count={(meta.positions ?? []).length} />
          <OptionGrid options={meta.positions} columns="grid-cols-2" />
        </Card>
        <Card className="p-4">
          <SectionTitle title="Papéis" count={(meta.roles ?? []).length} />
          <OptionGrid options={meta.roles} columns="grid-cols-2" />
        </Card>
        <Card className="p-4">
          <SectionTitle title="Mãos de rebatida" count={(meta.hands ?? []).length} />
          <OptionGrid options={meta.hands} columns="grid-cols-3" />
        </Card>
        <Card className="p-4">
          <SectionTitle title="Mãos de arremesso" count={(meta.throws ?? []).length} />
          <OptionGrid options={meta.throws} columns="grid-cols-3" />
        </Card>
        <Card className="p-4 lg:col-span-2">
          <SectionTitle title="Tipos de arremesso" count={(meta.pitches ?? []).length} />
          <OptionGrid options={meta.pitches} columns="grid-cols-2 lg:grid-cols-4" />
        </Card>
        <Card className="p-4 lg:col-span-2">
          <SectionTitle title="Power-ups (boosts)" count={(meta.perks ?? []).length} />
          <OptionGrid options={meta.perks} columns="grid-cols-2 lg:grid-cols-3" />
        </Card>
      </div>

      <Card>
        <div className="flex flex-wrap items-center gap-2 border-b border-ink-700/70 px-4 py-3">
          <div className="text-sm font-semibold text-slate-100">Campos de aparência</div>
          <Badge tone="neutral">{appearance.length}</Badge>
          <div className="relative ml-auto w-[200px]">
            <span className="pointer-events-none absolute left-2.5 top-1/2 -translate-y-1/2 text-slate-500">
              <IconSearch className="h-3.5 w-3.5" />
            </span>
            <input
              className="w-full rounded-lg border border-ink-600 bg-ink-900/80 py-1 pl-8 pr-2 text-xs text-slate-100 outline-none transition placeholder:text-slate-500 focus:border-accent-500 focus:ring-2 focus:ring-accent-500/20"
              placeholder="Filtrar campos…"
              aria-label="Filtrar campos de aparência"
              value={query}
              onChange={(e) => setQuery(e.target.value)}
            />
          </div>
          <div className="flex flex-wrap gap-1">
            <button
              type="button"
              onClick={() => setTab("all")}
              className={cx(
                "rounded-lg px-2.5 py-1 text-[11px] font-semibold transition",
                tab === "all" ? "bg-accent-500 text-ink-950" : "bg-ink-800 text-slate-400 hover:text-slate-200",
              )}
            >
              Todos
            </button>
            {tabs.map((t) => (
              <button
                key={t}
                type="button"
                onClick={() => setTab(t)}
                className={cx(
                  "rounded-lg px-2.5 py-1 text-[11px] font-semibold transition",
                  tab === t ? "bg-accent-500 text-ink-950" : "bg-ink-800 text-slate-400 hover:text-slate-200",
                )}
              >
                {t}
              </button>
            ))}
          </div>
        </div>
        <div className="overflow-auto">
          <table className="w-full border-separate border-spacing-0 text-sm">
            <TableHeader columns={appearanceColumns} controls={appearanceTable} />
            <tbody>
              {visibleAppearance.map((f) => (
                <tr key={f.key} className="border-t border-ink-800/70 hover:bg-ink-800/40">
                  <td className="px-4 py-2 font-mono text-xs text-accent-300">{f.key}</td>
                  <td className="px-3 py-2 text-slate-200">{f.label}</td>
                  <td className="px-3 py-2 text-xs text-slate-400">{f.tab}</td>
                  <td className="px-3 py-2 font-mono text-xs tabular-nums text-slate-300">
                    {f.low}–{f.high}
                  </td>
                  <td className="px-4 py-2 text-xs text-slate-400">
                    {f.catalog ? (
                      <span className="flex flex-wrap items-center gap-1">
                        <Badge tone="gold">{(f.options ?? []).length} opções</Badge>
                        <span className="line-clamp-1 max-w-[460px] text-slate-400" title={(f.options ?? []).map((o) => `${o.value}=${o.label}`).join(" · ")}>
                          {(f.options ?? []).map((o) => `${o.value}=${o.label}`).join(" · ")}
                        </span>
                      </span>
                    ) : (
                      <span className="italic text-slate-500">entrada numérica livre na faixa (sem catálogo textual)</span>
                    )}
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
          {visibleAppearance.length === 0 ? (
            <div className="p-6 text-center text-sm text-slate-500">Nenhum campo de aparência neste filtro.</div>
          ) : null}
        </div>
      </Card>

      <div className="grid gap-4 lg:grid-cols-2">
        <Card className="p-4">
          <SectionTitle title="Campos espelhados" count={mirrored.length} />
          <div className="grid gap-1.5 sm:grid-cols-2">
            {mirrored.map(([a, b]) => (
              <div key={a} className="flex items-center gap-2 rounded-lg border border-ink-800/80 bg-ink-900/50 px-2.5 py-1.5 font-mono text-[11px] text-slate-300">
                <span className="text-accent-300">{a}</span>
                <span className="text-slate-600">↔</span>
                <span className="text-sky-300">{b}</span>
              </div>
            ))}
          </div>
        </Card>
        <Card className="p-4">
          <SectionTitle title="Somente numéricos" count={(meta.numericOnly ?? []).length} />
          <div className="flex flex-wrap gap-1.5">
            {(meta.numericOnly ?? []).map((k) => (
              <span key={k} className="rounded-md border border-ink-700 bg-ink-900/50 px-2 py-1 font-mono text-[11px] text-slate-300">
                {k}
              </span>
            ))}
          </div>
        </Card>
      </div>
    </div>
  );
}

function SectionTitle(props: { title: string; count: number }) {
  return (
    <div className="mb-3 flex items-center gap-2">
      <h2 className="text-sm font-semibold text-slate-100">{props.title}</h2>
      <Badge tone="neutral">{props.count}</Badge>
    </div>
  );
}

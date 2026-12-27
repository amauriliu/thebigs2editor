import { useMemo, useState } from "react";
import { cx, normalize } from "./ui";

export type TableColumn<T> = {
  key: string;
  label: string;
  value: (row: T) => string | number;
  sortValue?: (row: T) => string | number;
  filterValue?: (row: T) => string | number;
  sortable?: boolean;
  filterable?: boolean;
  placeholder?: string;
  title?: string;
  headClassName?: string;
  cellClassName?: string;
};

export type TableControls<T> = {
  rows: T[];
  sortKey: string;
  sortDir: "asc" | "desc";
  toggleSort: (key: string) => void;
  filters: Record<string, string>;
  setFilter: (key: string, value: string) => void;
  clearFilters: () => void;
  activeFilterCount: number;
};

const collator = new Intl.Collator("pt-BR", { numeric: true, sensitivity: "base" });

/**
 * Ordenação e filtro por coluna (os títulos da primeira linha da tabela).
 * Clique no título alterna asc/desc; a segunda linha traz um filtro por campo.
 */
export function useTableControls<T>(
  rows: T[],
  columns: TableColumn<T>[],
  options?: { initialSort?: string; initialDir?: "asc" | "desc" },
): TableControls<T> {
  const [sortKey, setSortKey] = useState<string>(options?.initialSort ?? "");
  const [sortDir, setSortDir] = useState<"asc" | "desc">(options?.initialDir ?? "asc");
  const [filters, setFilters] = useState<Record<string, string>>({});

  const activeFilterCount = useMemo(
    () => Object.values(filters).filter((v) => v.trim() !== "").length,
    [filters],
  );

  const rowsOut = useMemo(() => {
    const active = columns
      .map((c) => ({ col: c, text: filters[c.key]?.trim() ?? "" }))
      .filter((item) => item.text !== "");
    let out = rows;
    if (active.length > 0) {
      out = out.filter((row) =>
        active.every(({ col, text }) => {
          const raw = normalize(String((col.filterValue ?? col.value)(row) ?? ""));
          return normalize(text)
            .split(/\s+/)
            .filter(Boolean)
            .every((token) => raw.includes(token));
        }),
      );
    }
    const sortCol = columns.find((c) => c.key === sortKey);
    if (sortCol && sortCol.sortable !== false) {
      const getVal = sortCol.sortValue ?? sortCol.value;
      const dir = sortDir === "asc" ? 1 : -1;
      out = [...out].sort((a, b) => {
        const va = getVal(a);
        const vb = getVal(b);
        let cmp: number;
        if (typeof va === "number" && typeof vb === "number") {
          cmp = va - vb;
        } else {
          cmp = collator.compare(String(va ?? ""), String(vb ?? ""));
        }
        return cmp * dir;
      });
    }
    return out;
  }, [rows, columns, filters, sortKey, sortDir]);

  const toggleSort = (key: string) => {
    if (sortKey === key) {
      setSortDir((d) => (d === "asc" ? "desc" : "asc"));
    } else {
      setSortKey(key);
      setSortDir("asc");
    }
  };

  const setFilter = (key: string, value: string) => {
    setFilters((prev) => ({ ...prev, [key]: value }));
  };

  const clearFilters = () => setFilters({});

  return { rows: rowsOut, sortKey, sortDir, toggleSort, filters, setFilter, clearFilters, activeFilterCount };
}

/** Cabeçalho reutilizável: linha 1 ordena, linha 2 filtra por campo. */
export function TableHeader<T>(props: {
  columns: TableColumn<T>[];
  controls: TableControls<T>;
  filterRow?: boolean;
  className?: string;
}) {
  const { columns, controls, filterRow = true, className } = props;
  const anyFilterable = columns.some((c) => c.filterable !== false);
  const showFilterRow = filterRow && anyFilterable;
  return (
    <thead className={className}>
      <tr className="text-left text-[11px] uppercase tracking-wider text-slate-500">
        {columns.map((c) => {
          const sortable = c.sortable !== false;
          const active = controls.sortKey === c.key;
          return (
            <th
              key={c.key}
              title={c.title ?? (sortable ? `Ordenar por ${c.label}` : undefined)}
              className={cx(
                "sticky top-0 z-20 border-b border-ink-700/70 bg-ink-900/95 px-3 py-2 font-semibold",
                c.headClassName,
              )}
            >
              {sortable ? (
                <button
                  type="button"
                  onClick={() => controls.toggleSort(c.key)}
                  className={cx(
                    "inline-flex items-center gap-1 rounded px-0.5 text-left uppercase tracking-wider transition hover:text-accent-300",
                    active ? "text-accent-300" : "text-slate-400",
                  )}
                  title={`Ordenar por ${c.label} (clique para inverter)`}
                >
                  <span>{c.label}</span>
                  <span className={cx("text-[9px]", active ? "opacity-100" : "opacity-35")}>
                    {active ? (controls.sortDir === "asc" ? "▲" : "▼") : "↕"}
                  </span>
                </button>
              ) : (
                <span>{c.label}</span>
              )}
            </th>
          );
        })}
      </tr>
      {showFilterRow ? (
        <tr>
          {columns.map((c) => (
            <th
              key={c.key}
              className={cx(
                "sticky top-[33px] z-20 border-b border-ink-700/70 bg-ink-900/95 px-2 pb-1.5 pt-0.5 font-normal normal-case",
                c.headClassName,
              )}
            >
              {c.filterable !== false ? (
                <input
                  value={controls.filters[c.key] ?? ""}
                  onChange={(e) => controls.setFilter(c.key, e.target.value)}
                  placeholder={c.placeholder ?? `Filtrar ${c.label.toLowerCase()}…`}
                  aria-label={`Filtrar por ${c.label}`}
                  title={`Filtrar por ${c.label}`}
                  className="w-full min-w-[54px] rounded-md border border-ink-700/80 bg-ink-950/70 px-1.5 py-0.5 text-[10px] text-slate-200 outline-none transition placeholder:text-slate-600 focus:border-accent-500/60 focus:ring-1 focus:ring-accent-500/20"
                />
              ) : null}
            </th>
          ))}
        </tr>
      ) : null}
    </thead>
  );
}

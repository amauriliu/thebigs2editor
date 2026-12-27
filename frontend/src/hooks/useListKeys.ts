import { useEffect, useRef, type RefObject } from "react";

/**
 * Devolve true quando o foco está em um campo de texto/seleção — nesses casos as
 * setas do teclado devem continuar com o comportamento nativo do campo.
 */
export function isEditableTarget(target: EventTarget | null): boolean {
  if (!target || typeof target !== "object") return false;
  const el = target as HTMLElement & { tagName?: string; isContentEditable?: boolean };
  if (el.isContentEditable) return true;
  const tag = (el.tagName ?? "").toLowerCase();
  if (tag === "input" || tag === "textarea" || tag === "select") return true;
  const role = typeof el.getAttribute === "function" ? el.getAttribute("role") : null;
  if (role === "textbox" || role === "combobox" || role === "searchbox") return true;
  return false;
}

export type ListKeysOptions = {
  /** Quantidade de itens navegáveis na lista atual. */
  count: number;
  /** Índice ativo (0..count-1), ou -1 quando nada está selecionado. */
  active: number;
  /** Chamado com o novo índice ao pressionar setas/Home/End/PageUp/PageDown. */
  onSelect: (index: number) => void;
  /** Desliga temporariamente a navegação (ex.: outra lista em foco ou modal aberto). */
  enabled?: boolean;
  /**
   * Contêiner da lista. Se informado, o item ativo é trazido para a área visível
   * procurando um elemento com `data-list-index="<índice>"` dentro dele.
   */
  containerRef?: RefObject<HTMLElement | null>;
  /** Passo de PageUp/PageDown (padrão: 10). */
  pageSize?: number;
  /** Ignora cliques repetidos/roving quando o índice não muda. */
  loop?: boolean;
};

/**
 * Navegação por teclado (↑/↓, Home/End, PageUp/PageDown) para listas de
 * seleção única. Eventos originados em inputs/selects/textareas/editáveis são
 * ignorados para não atrapalhar a digitação; combinações com Alt/Ctrl/Meta
 * também passam direto.
 */
export function useListKeys(opts: ListKeysOptions) {
  const latest = useRef(opts);
  latest.current = opts;

  useEffect(() => {
    const onKeyDown = (e: KeyboardEvent) => {
      const cur = latest.current;
      if (cur.enabled === false) return;
      if (e.defaultPrevented) return;
      if (e.altKey || e.ctrlKey || e.metaKey) return;
      const target = e.target as HTMLElement | null;
      if (isEditableTarget(e.target)) {
        // Em campos de busca/filtro (texto) as setas ↑/↓ continuam navegando a
        // lista enquanto se digita; os demais campos (select, textarea, número,
        // editor) mantêm o comportamento nativo do teclado.
        const tag = (target?.tagName ?? "").toLowerCase();
        const type = ((target as HTMLInputElement | null)?.type ?? "text").toLowerCase();
        const placeholder = (target as HTMLInputElement | null)?.placeholder ?? "";
        const isFilterInput =
          tag === "input" &&
          (type === "text" || type === "search") &&
          (target?.hasAttribute("data-list-nav") || /buscar|filtrar|pesquisar|procurar/i.test(placeholder));
        const isVerticalNav = e.key === "ArrowDown" || e.key === "ArrowUp" || e.key === "PageDown" || e.key === "PageUp";
        if (!isFilterInput || !isVerticalNav) return;
      }
      const count = cur.count;
      if (count <= 0) return;
      const current = cur.active >= 0 && cur.active < count ? cur.active : -1;
      const page = Math.max(1, cur.pageSize ?? 10);
      let next = current;
      switch (e.key) {
        case "ArrowDown":
          next = current < 0 ? 0 : current + 1;
          if (next >= count) next = cur.loop ? 0 : count - 1;
          break;
        case "ArrowUp":
          next = current < 0 ? count - 1 : current - 1;
          if (next < 0) next = cur.loop ? count - 1 : 0;
          break;
        case "PageDown":
          next = current < 0 ? 0 : Math.min(count - 1, current + page);
          break;
        case "PageUp":
          next = current < 0 ? count - 1 : Math.max(0, current - page);
          break;
        case "Home":
          next = count > 0 ? 0 : -1;
          break;
        case "End":
          next = count - 1;
          break;
        default:
          return;
      }
      if (next === current && next >= 0) {
        // Já no limite (ou mesma seleção): evita rolar a página com setas/PageDown.
        e.preventDefault();
        return;
      }
      e.preventDefault();
      if (next >= 0) cur.onSelect(next);
    };
    window.addEventListener("keydown", onKeyDown);
    return () => window.removeEventListener("keydown", onKeyDown);
  }, []);

  // Mantém o item ativo visível quando ele muda (inclusive por clique).
  useEffect(() => {
    const container = opts.containerRef?.current;
    if (!container || opts.active < 0 || opts.enabled === false) return;
    const el = container.querySelector<HTMLElement>(`[data-list-index="${opts.active}"]`);
    if (el && typeof el.scrollIntoView === "function") {
      // Usa o contêiner real mais próximo para manter o item ativo visível
      // mesmo quando existem cabeçalhos fixos (sticky) na tabela.
      el.scrollIntoView({ block: "nearest", inline: "nearest" });
    }
  }, [opts.active, opts.enabled, opts.containerRef, opts.count]);
}

import enJson from "./i18n/en.json";
import esJson from "./i18n/es.json";
import jaJson from "./i18n/ja.json";

/**
 * Idiomas da interface do editor (os mesmos do editor Python: pt_BR, en, es, ja).
 * O texto-fonte da interface é o português (pt-BR). As traduções são aplicadas
 * na camada de apresentação (nós de texto e atributos visíveis como title,
 * placeholder, aria-label e alt) e também nos diálogos nativos confirm/prompt/alert.
 * Nada disso altera dados do jogo nem o estado do React: o React continua
 * escrevendo o texto-fonte em português e a camada traduz para o idioma ativo,
 * preservando o valor original para permitir trocar de idioma quantas vezes for preciso.
 */
export type Language = "pt-BR" | "en" | "es" | "ja";

export const LANGUAGES: Array<{ code: Language; label: string }> = [
  { code: "pt-BR", label: "Português (Brasil)" },
  { code: "en", label: "English" },
  { code: "es", label: "Español" },
  { code: "ja", label: "日本語" },
];

export function normalizeLanguage(value: unknown): Language {
  const v = typeof value === "string" ? value.trim().toLowerCase().replace(/_/g, "-") : "";
  if (v === "en" || v.startsWith("en-")) return "en";
  if (v === "es" || v.startsWith("es-")) return "es";
  if (v === "ja" || v.startsWith("ja-")) return "ja";
  return "pt-BR";
}

export function languageLabel(code: Language): string {
  return LANGUAGES.find((l) => l.code === code)?.label ?? LANGUAGES[0].label;
}

// ---------------------------------------------------------------------------
// Dicionários e casamento de padrões ({0}, {1}, ...)
// ---------------------------------------------------------------------------

// ---------------------------------------------------------------------------
// Casamento de padrões sem regex de backtracking
//
// As chaves com marcadores ({0}, {1}, ...) viram uma sequência de partes
// literais: parts[0] {0} parts[1] {1} ... {k-1} parts[k]. O casamento abaixo
// reproduz a semântica gulosa dos grupos (cada {n} pega o maior trecho possível
// permitindo o restante casar) com programação O(k * n), evitando o backtracking
// explosivo que travava a interface em textos longos (ex.: títulos com listas
// de opções de catálogo).
// ---------------------------------------------------------------------------

type CompiledPattern = {
  key: string;
  parts: string[];
  minLen: number;
  template: string;
};

type CompiledDict = {
  exact: Record<string, string>;
  prefix: Map<string, CompiledPattern[]>;
  suffix: Map<string, CompiledPattern[]>;
  broad: CompiledPattern[];
};

const PLACEHOLDER_RE = /\{(\d+)\}/g;

function compileDict(raw: unknown): CompiledDict {
  const exact: Record<string, string> = Object.create(null);
  const prefix = new Map<string, CompiledPattern[]>();
  const suffix = new Map<string, CompiledPattern[]>();
  const broad: CompiledPattern[] = [];
  if (!raw || typeof raw !== "object") return { exact, prefix, suffix, broad };
  const entries = Object.entries(raw as Record<string, unknown>);
  const patterns: CompiledPattern[] = [];
  for (const [key, value] of entries) {
    if (typeof value !== "string" || !key) continue;
    exact[key] = value;
    if (!/\{\d+\}/.test(key)) continue;
    const parts: string[] = [];
    let last = 0;
    let sequential = true;
    let count = 0;
    PLACEHOLDER_RE.lastIndex = 0;
    let m: RegExpExecArray | null;
    while ((m = PLACEHOLDER_RE.exec(key))) {
      if (Number(m[1]) !== count) {
        sequential = false;
        break;
      }
      parts.push(key.slice(last, m.index));
      last = m.index + m[0].length;
      count++;
    }
    if (!sequential || count === 0) continue;
    parts.push(key.slice(last));
    const minLen = parts.reduce((sum, part) => sum + part.length, 0);
    const pat: CompiledPattern = { key, parts, minLen, template: value };
    patterns.push(pat);
  }
  // Padrões mais específicos (chaves mais longas) primeiro.
  patterns.sort((a, b) => b.key.length - a.key.length);
  for (const pat of patterns) {
    const firstLit = pat.parts[0];
    const lastLit = pat.parts[pat.parts.length - 1];
    if (firstLit.length >= 2) {
      const bucket = firstLit.slice(0, 2);
      const list = prefix.get(bucket) ?? [];
      list.push(pat);
      prefix.set(bucket, list);
    } else if (lastLit.length >= 2) {
      const bucket = lastLit.slice(-2);
      const list = suffix.get(bucket) ?? [];
      list.push(pat);
      suffix.set(bucket, list);
    } else {
      broad.push(pat);
    }
  }
  return { exact, prefix, suffix, broad };
}

const dicts: Record<Exclude<Language, "pt-BR">, CompiledDict> = {
  en: compileDict(enJson),
  es: compileDict(esJson),
  ja: compileDict(jaJson),
};

/**
 * Casa `text` contra um padrão de partes literais e devolve os grupos na ordem
 * dos marcadores, escolhendo para cada grupo o maior trecho possível (guloso).
 * Retorna null se não casar. Custo O(k * n) com k = nº de marcadores.
 */
function matchPattern(pat: CompiledPattern, text: string): string[] | null {
  const parts = pat.parts;
  const k = parts.length - 1;
  if (text.length < pat.minLen) return null;
  const first = parts[0];
  const last = parts[k];
  if (first && !text.startsWith(first)) return null;
  if (last && !text.endsWith(last)) return null;
  const n = text.length;
  const startMin = first.length;
  const endPos = n - last.length;
  if (endPos < startMin) return null;
  if (k === 1) return [text.slice(startMin, endPos)];

  // feasible[i][pos] = parts[i] pode começar em pos e ainda há encaixe para
  // parts[i+1..k] até o fim. nextFrom[pos] indica se existe algum pos' >= pos
  // factível para a parte seguinte.
  const feasible: Array<Uint8Array | null> = new Array(k);
  for (let i = 0; i < k; i++) feasible[i] = null;
  let nextFrom = new Uint8Array(n + 1);
  // A última parte já está fixada em endPos (já validada por endsWith).
  for (let pos = endPos; pos >= 0; pos--) nextFrom[pos] = 1;
  for (let i = k - 1; i >= 1; i--) {
    const part = parts[i];
    const len = part.length;
    const f = new Uint8Array(n + 1);
    const maxStart = Math.min(n - len, endPos);
    for (let pos = maxStart; pos >= 0; pos--) {
      if (nextFrom[pos + len] && text.startsWith(part, pos)) f[pos] = 1;
    }
    feasible[i] = f;
    const nf = new Uint8Array(n + 1);
    let any = 0;
    for (let pos = n; pos >= 0; pos--) {
      if (f[pos]) any = 1;
      nf[pos] = any;
    }
    nextFrom = nf;
  }
  if (!nextFrom[startMin]) return null;

  const groups: string[] = [];
  let prevEnd = startMin;
  for (let i = 1; i <= k; i++) {
    let chosen = -1;
    if (i === k) {
      chosen = endPos;
    } else {
      const f = feasible[i];
      if (f) {
        for (let pos = endPos; pos >= prevEnd; pos--) {
          if (f[pos]) {
            chosen = pos;
            break;
          }
        }
      }
    }
    if (chosen < prevEnd) return null;
    groups.push(text.slice(prevEnd, chosen));
    prevEnd = chosen + parts[i].length;
  }
  return groups;
}

function translateCore(text: string, lang: Language, depth = 0): string {
  if (lang === "pt-BR" || !text || depth > 4) return text;
  const dict = dicts[lang];
  const exact = dict.exact[text];
  if (exact !== undefined) return exact;
  const candidates: CompiledPattern[] = [];
  if (text.length >= 2) {
    const p = dict.prefix.get(text.slice(0, 2));
    if (p) candidates.push(...p);
    const s = dict.suffix.get(text.slice(-2));
    if (s) candidates.push(...s);
  }
  if (dict.broad.length) candidates.push(...dict.broad);
  for (const pat of candidates) {
    const groups = matchPattern(pat, text);
    if (!groups) continue;
    return pat.template.replace(/\{(\d+)\}/g, (_all, d: string) => {
      const raw = groups[Number(d)];
      if (raw === undefined) return "";
      return translateCore(raw, lang, depth + 1);
    });
  }
  return text;
}

function translateWithSpace(text: string, lang: Language): string {
  if (lang === "pt-BR" || !text) return text;
  const m = /^(\s*)([\s\S]*?)(\s*)$/.exec(text);
  if (!m) return text;
  const lead = m[1] ?? "";
  const core = m[2] ?? "";
  const trail = m[3] ?? "";
  if (!core) return text;
  const out = translateCore(core, lang);
  return out === core ? text : lead + out + trail;
}

/** Traduz um texto do português para o idioma ativo (útil para mensagens programáticas). */
export function translate(text: string): string {
  return translateWithSpace(String(text ?? ""), currentLanguage);
}

// ---------------------------------------------------------------------------
// Estado do idioma
// ---------------------------------------------------------------------------

let currentLanguage: Language = "pt-BR";
const listeners = new Set<(lang: Language) => void>();

export function getLanguage(): Language {
  return currentLanguage;
}

export function subscribeLanguage(fn: (lang: Language) => void): () => void {
  listeners.add(fn);
  return () => {
    listeners.delete(fn);
  };
}

// ---------------------------------------------------------------------------
// Aplicação no DOM
// ---------------------------------------------------------------------------

const TEXT_ATTRS = ["title", "placeholder", "aria-label", "alt"] as const;

type TextState = { src: string; out: string };
type AttrState = { src: string; out: string };

const textState = new WeakMap<Text, TextState>();
const attrState = new WeakMap<Element, Map<string, AttrState>>();

let started = false;
let observer: MutationObserver | null = null;
let titleSource: string | null = null;

function skipElement(el: Element | null): boolean {
  if (!el) return true;
  const tag = el.tagName;
  if (tag === "SCRIPT" || tag === "STYLE" || tag === "TEXTAREA" || tag === "NOSCRIPT") return true;
  try {
    if (el.closest("[data-i18n-skip], [contenteditable='true'], [contenteditable='']")) return true;
  } catch {
    // Elementos de outro documento (ex.: portal) não têm closest utilizável.
  }
  return false;
}

function applyTextNode(node: Text): void {
  if (!started) return;
  const raw = node.nodeValue ?? "";
  if (!raw) return;
  if (skipElement(node.parentElement)) return;
  // Se o valor atual é exatamente o que escrevemos por último, a fonte é a
  // guardada (troca de idioma ou mutação disparada por nós mesmos). Caso
  // contrário o React/usuário escreveu um texto novo: ele é a nova fonte.
  const rec = textState.get(node);
  const src = rec && raw === rec.out ? rec.src : raw;
  const out = translateWithSpace(src, currentLanguage);
  textState.set(node, { src, out });
  if (raw !== out) node.nodeValue = out;
}

function applyAttr(el: Element, name: string): void {
  if (!started) return;
  if (skipElement(el)) return;
  const raw = el.getAttribute(name);
  if (raw == null) {
    attrState.get(el)?.delete(name);
    return;
  }
  if (!raw) return;
  let recs = attrState.get(el);
  const rec = recs?.get(name);
  const src = rec && raw === rec.out ? rec.src : raw;
  const out = translateWithSpace(src, currentLanguage);
  if (!recs) {
    recs = new Map();
    attrState.set(el, recs);
  }
  recs.set(name, { src, out });
  if (raw !== out) el.setAttribute(name, out);
}

function walk(root: Node): void {
  if (!started) return;
  if (root.nodeType === Node.TEXT_NODE) {
    applyTextNode(root as Text);
    return;
  }
  if (root.nodeType !== Node.ELEMENT_NODE && root.nodeType !== Node.DOCUMENT_NODE) return;
  if (root.nodeType === Node.ELEMENT_NODE) {
    const el = root as Element;
    if (skipElement(el)) return;
    for (const attr of TEXT_ATTRS) applyAttr(el, attr);
  }
  const walker = document.createTreeWalker(root, NodeFilter.SHOW_TEXT | NodeFilter.SHOW_ELEMENT, {
    acceptNode(node) {
      if (node.nodeType === Node.ELEMENT_NODE) {
        const el = node as Element;
        const tag = el.tagName;
        if (tag === "SCRIPT" || tag === "STYLE" || tag === "TEXTAREA" || tag === "NOSCRIPT") return NodeFilter.FILTER_REJECT;
        try {
          if (el.matches("[data-i18n-skip], [contenteditable='true'], [contenteditable='']")) return NodeFilter.FILTER_REJECT;
        } catch {
          // ignora
        }
      }
      return NodeFilter.FILTER_ACCEPT;
    },
  });
  let n: Node | null = walker.nextNode();
  while (n) {
    if (n.nodeType === Node.TEXT_NODE) applyTextNode(n as Text);
    else if (n.nodeType === Node.ELEMENT_NODE) {
      for (const attr of TEXT_ATTRS) applyAttr(n as Element, attr);
    }
    n = walker.nextNode();
  }
}

function handleMutations(mutations: MutationRecord[]): void {
  if (!started) return;
  for (const m of mutations) {
    if (m.type === "childList") {
      for (const node of Array.from(m.addedNodes)) walk(node);
    } else if (m.type === "characterData") {
      if (m.target.nodeType === Node.TEXT_NODE) applyTextNode(m.target as Text);
    } else if (m.type === "attributes") {
      if (m.target.nodeType === Node.ELEMENT_NODE && m.attributeName) applyAttr(m.target as Element, m.attributeName);
    }
  }
}

function ensureObserver(): void {
  if (observer || !document.body) return;
  observer = new MutationObserver(handleMutations);
  observer.observe(document.body, {
    subtree: true,
    childList: true,
    characterData: true,
    attributes: true,
    attributeFilter: [...TEXT_ATTRS],
  });
}

function applyDocumentTitle(): void {
  if (!started) return;
  if (titleSource === null) titleSource = document.title;
  const next = translateCore(titleSource, currentLanguage);
  if (document.title !== next) document.title = next;
}

// ---------------------------------------------------------------------------
// Diálogos nativos (confirm/prompt/alert) traduzidos
// ---------------------------------------------------------------------------

function translateDialogMessage(message: string): string {
  if (currentLanguage === "pt-BR" || !message) return message;
  return translateWithSpace(message, currentLanguage);
}

let dialogsWrapped = false;

function wrapNativeDialogs(): void {
  if (dialogsWrapped || typeof window === "undefined") return;
  dialogsWrapped = true;
  const origConfirm = window.confirm;
  if (typeof origConfirm === "function") {
    window.confirm = (message?: string) => origConfirm.call(window, translateDialogMessage(String(message ?? "")));
  }
  const origPrompt = window.prompt;
  if (typeof origPrompt === "function") {
    window.prompt = (message?: string, defaultValue?: string) =>
      origPrompt.call(window, translateDialogMessage(String(message ?? "")), defaultValue);
  }
  const origAlert = window.alert;
  if (typeof origAlert === "function") {
    window.alert = (message?: unknown) => origAlert.call(window, translateDialogMessage(String(message ?? "")));
  }
}

// ---------------------------------------------------------------------------
// API principal
// ---------------------------------------------------------------------------

/** Instala a tradução (diálogos, observador de mutações e título). Chamar uma vez no boot. */
export function initI18n(): void {
  wrapNativeDialogs();
  if (typeof document === "undefined") return;
  if (!document.body) {
    document.addEventListener("DOMContentLoaded", () => initI18n(), { once: true });
    return;
  }
  if (started) return;
  started = true;
  if (titleSource === null) titleSource = document.title;
  ensureObserver();
  document.documentElement.lang = currentLanguage;
  walk(document.body);
}

/** Troca o idioma ativo e reaplica em todos os textos/atributos já renderizados. */
export function setLanguage(next: Language | string): Language {
  const lang = normalizeLanguage(next);
  currentLanguage = lang;
  if (typeof document !== "undefined") {
    document.documentElement.lang = lang;
    applyDocumentTitle();
    if (started && document.body) walk(document.body);
  }
  for (const fn of listeners) {
    try {
      fn(lang);
    } catch {
      // um ouvinte com erro não deve impedir os demais
    }
  }
  return lang;
}

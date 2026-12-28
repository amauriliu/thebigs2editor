import { useCallback, useEffect, useState } from "react";
import { EditorService } from "../../bindings/thebigs2editor/internal/services";
import type { Settings } from "../../bindings/thebigs2editor/internal/services/models";
import { Badge, Button, Card, cx, errorText, selectCls } from "../components/ui";
import { IconFolder, IconReset, IconSettings } from "../components/icons";
import { LANGUAGES, normalizeLanguage, type Language } from "../i18n";
import type { Status } from "../../bindings/thebigs2editor/internal/services/models";

const START_OPTIONS: Array<{ value: string; label: string; hint: string }> = [
  { value: "home", label: "Início", hint: "Visão geral e arquivos monitorados" },
  { value: "players", label: "Jogadores", hint: "Atributos, aparência e zonas quente/frio" },
  { value: "teams", label: "Times", hint: "Cidade, nome, abreviações, liga e divisão" },
  { value: "rosters", label: "Elencos", hint: "Escalações, rotações e trocas" },
  { value: "uniforms", label: "Uniformes", hint: "Texturas, estilo e cores" },
  { value: "kits", label: "Kits em campo", hint: "Camadas de uniforme em campo" },
  { value: "backgrounds", label: "Telas e vídeos", hint: "Texturas de frontend e vídeos Bink" },
  { value: "heads", label: "Heads e fotos", hint: "Texturas de rosto e fotos 2D" },
  { value: "texts", label: "Textos do jogo", hint: "globstr, music.txt e ditty.txt" },
  { value: "audio", label: "Áudio", hint: "Bancos, eventos e rótulos" },
  { value: "catalogs", label: "Catálogos", hint: "Rótulos e faixas compartilhados" },
  { value: "tools", label: "Ferramentas", hint: "Validar dados e importar/exportar pacotes" },
  { value: "settings", label: "Configurações", hint: "Esta página" },
];

const DEFAULTS: Settings = {
  startPage: "home",
  language: "pt-BR",
  confirmDiscard: true,
  confirmImport: true,
  showFullHash: false,
};

function ToggleRow(props: {
  label: string;
  hint: string;
  checked: boolean;
  disabled?: boolean;
  onChange: (v: boolean) => void;
}) {
  const { label, hint, checked, disabled, onChange } = props;
  return (
    <label
      className={cx(
        "flex cursor-pointer items-start gap-3 rounded-xl border px-3.5 py-3 transition",
        checked ? "border-accent-500/50 bg-accent-500/[0.06]" : "border-ink-700/80 bg-ink-900/40 hover:border-ink-600",
        disabled ? "cursor-wait opacity-60" : "",
      )}
    >
      <input
        type="checkbox"
        className="mt-0.5 h-4 w-4 shrink-0 accent-amber-400"
        checked={checked}
        disabled={disabled}
        onChange={(e) => onChange(e.target.checked)}
      />
      <span className="min-w-0">
        <span className="block text-sm font-semibold text-slate-100">{label}</span>
        <span className="mt-0.5 block text-[11px] leading-relaxed text-slate-500">{hint}</span>
      </span>
      <Badge tone={checked ? "ok" : "neutral"}>{checked ? "ativado" : "desativado"}</Badge>
    </label>
  );
}

export function SettingsPage(props: {
  status?: Status | null;
  onReload?: () => Promise<unknown> | void;
  onToast: (kind: "ok" | "err", text: string) => void;
  onChanged?: (settings: Settings) => void;
  language?: Language | string;
  onLanguageChange?: (language: Language) => void;
}) {
  const { status, onReload, onToast, onChanged, language, onLanguageChange } = props;
  const [saved, setSaved] = useState<Settings | null>(null);
  const [draft, setDraft] = useState<Settings | null>(null);
  const [loading, setLoading] = useState(true);
  const [saving, setSaving] = useState(false);
  const [pickBusy, setPickBusy] = useState(false);

  // O idioma também pode ser trocado pelo seletor lateral: mantém o rascunho
  // desta página em sincronia com o valor já aplicado/persistido pelo App.
  useEffect(() => {
    if (!language) return;
    const lang = normalizeLanguage(language);
    setSaved((cur) => (cur && cur.language !== lang ? { ...cur, language: lang } : cur));
    setDraft((cur) => (cur && cur.language !== lang ? { ...cur, language: lang } : cur));
  }, [language]);

  const load = useCallback(async () => {
    setLoading(true);
    try {
      const loaded = (await EditorService.GetSettings()) ?? DEFAULTS;
      const s: Settings = { ...DEFAULTS, ...loaded, language: normalizeLanguage(loaded.language) };
      setSaved(s);
      setDraft(s);
    } catch (err) {
      onToast("err", `Não foi possível ler as configurações: ${errorText(err)}`);
      setSaved(DEFAULTS);
      setDraft(DEFAULTS);
    } finally {
      setLoading(false);
    }
  }, [onToast]);

  useEffect(() => {
    void load();
  }, [load]);

  const dirty =
    !!saved &&
    !!draft &&
    (saved.startPage !== draft.startPage ||
      saved.language !== draft.language ||
      saved.confirmDiscard !== draft.confirmDiscard ||
      saved.confirmImport !== draft.confirmImport ||
      saved.showFullHash !== draft.showFullHash);

  const update = (patch: Partial<Settings>) => setDraft((cur) => (cur ? { ...cur, ...patch } : cur));

  const changeLanguage = (value: string) => {
    const lang = normalizeLanguage(value);
    setDraft((cur) => (cur ? { ...cur, language: lang } : cur));
    setSaved((cur) => (cur ? { ...cur, language: lang } : cur));
    onLanguageChange?.(lang);
  };

  const save = async () => {
    if (!draft || saving) return;
    setSaving(true);
    try {
      const next = (await EditorService.SaveSettings({ ...draft, language: normalizeLanguage(draft.language) })) ?? draft;
      const normalized: Settings = { ...next, language: normalizeLanguage(next.language) };
      setSaved(normalized);
      setDraft(normalized);
      onChanged?.(normalized);
      onToast("ok", "Configurações salvas. A página inicial escolhida passa a valer na próxima vez que você abrir o editor.");
    } catch (err) {
      onToast("err", `Não foi possível salvar as configurações: ${errorText(err)}`);
    } finally {
      setSaving(false);
    }
  };

  const pickDataDir = async () => {
    if (pickBusy) return;
    setPickBusy(true);
    try {
      const chosen = await EditorService.PickDataDir();
      if (!chosen) {
        onToast("ok", "Nenhuma pasta foi escolhida. A pasta do jogo continua a mesma e nada foi alterado.");
        return;
      }
      await onReload?.();
      onToast("ok", `Pronto! O editor agora está lendo o jogo em ${chosen}. Nada foi alterado nos arquivos.`);
    } catch (err) {
      onToast("err", `${errorText(err)} Nada foi alterado; você pode tentar de novo.`);
    } finally {
      setPickBusy(false);
    }
  };

  return (
    <div className="h-full overflow-auto">
      <div className="mx-auto flex max-w-3xl flex-col gap-4 p-6">
        <div>
          <div className="flex items-center gap-2 text-[11px] font-bold uppercase tracking-[0.25em] text-accent-400">
            <IconSettings className="h-4 w-4" /> Preferências do editor
          </div>
          <h1 className="mt-1 text-2xl font-bold text-slate-100">Configurações</h1>
          <p className="mt-1 max-w-2xl text-sm leading-relaxed text-slate-400">
            Preferências salvas em <code className="font-mono text-slate-300">settings.json</code>, separadas dos
            arquivos do jogo. Nenhuma alteração aqui modifica <code className="font-mono text-slate-300">game/data</code>.
          </p>
        </div>

        {loading || !draft ? (
          <Card className="flex items-center gap-3 p-6 text-sm text-slate-400">
            <span className="h-5 w-5 animate-spin rounded-full border-2 border-ink-600 border-t-accent-500" />
            Carregando configurações…
          </Card>
        ) : (
          <>
            <Card className="p-5">
              <div className="mb-3 flex flex-wrap items-center gap-2">
                <div className="text-sm font-semibold text-slate-100">Pasta do jogo</div>
                <Badge tone="neutral">de onde o editor lê e grava os dados</Badge>
              </div>
              <p className="text-xs leading-relaxed text-slate-400">
                O editor está usando os arquivos do The Bigs 2 instalados nesta pasta:
              </p>
              <div className="mt-2 break-all rounded-lg border border-ink-700/70 bg-ink-900/50 px-3 py-2 font-mono text-[11px] text-slate-300">
                {status?.dataDir || "Pasta ainda não informada"}
              </div>
              <div className="mt-3 flex flex-wrap items-center gap-2">
                <Button
                  tone="primary"
                  className="text-xs"
                  disabled={pickBusy}
                  onClick={() => void pickDataDir()}
                  title="Abre uma janela do Windows para escolher a pasta do The Bigs 2. O editor confere se o jogo está lá e lembra da escolha; nada é alterado."
                >
                  <IconFolder className="h-4 w-4" />
                  {pickBusy ? "Abrindo a janela de pastas…" : "Escolher outra pasta do jogo…"}
                </Button>
              </div>
              <div className="mt-2 space-y-1 text-[11px] leading-relaxed text-slate-500">
                <div>
                  Ao clicar no botão, o Windows abre uma janela para você escolher a pasta onde o The Bigs 2 está
                  instalado (a que contém a pasta game) ou a pasta game\data. Ao confirmar, o editor confere se o jogo
                  está lá, passa a usar a nova pasta e lembra da escolha na próxima vez.
                </div>
                <div>Se você cancelar ou escolher uma pasta sem o jogo, nada muda. Nenhum arquivo é alterado nesta tela.</div>
              </div>
            </Card>

            <Card className="p-5">
              <div className="mb-3 flex items-center gap-2">
                <div className="text-sm font-semibold text-slate-100">Idioma do editor</div>
                <Badge tone="neutral">aplicado na hora</Badge>
              </div>
              <label className="block space-y-1.5">
                <span className="text-[11px] font-semibold uppercase tracking-wider text-slate-400">Idioma da interface</span>
                <select
                  className={selectCls}
                  value={normalizeLanguage(draft.language)}
                  disabled={saving}
                  onChange={(e) => changeLanguage(e.target.value)}
                >
                  {LANGUAGES.map((l) => (
                    <option key={l.code} value={l.code}>
                      {l.label}
                    </option>
                  ))}
                </select>
              </label>
              <div className="mt-2 space-y-1 text-[11px] text-slate-500">
                <div>Muda apenas o idioma da interface do editor (Português, English, Español, 日本語). Não altera nenhum texto do jogo.</div>
                <div>
                  A escolha é aplicada e salva imediatamente em <code className="font-mono">settings.json</code>.
                </div>
              </div>
            </Card>

            <Card className="p-5">
              <div className="mb-3 flex items-center gap-2">
                <div className="text-sm font-semibold text-slate-100">Página inicial</div>
                <Badge tone="neutral">aplicada ao abrir o editor</Badge>
              </div>
              <label className="block space-y-1.5">
                <span className="text-[11px] font-semibold uppercase tracking-wider text-slate-400">
                  Abrir sempre nesta página
                </span>
                <select
                  className={selectCls}
                  value={draft.startPage}
                  disabled={saving}
                  onChange={(e) => update({ startPage: e.target.value })}
                >
                  {START_OPTIONS.map((o) => (
                    <option key={o.value} value={o.value}>
                      {o.label} — {o.hint}
                    </option>
                  ))}
                </select>
              </label>
              <div className="mt-2 text-[11px] text-slate-500">
                O editor ainda pode abrir em Jogadores quando você clica em “Abrir no editor” a partir de outro recurso.
              </div>
            </Card>

            <Card className="p-5">
              <div className="mb-3 flex items-center gap-2">
                <div className="text-sm font-semibold text-slate-100">Confirmações e exibição</div>
                <Badge tone="neutral">aplicação imediata após salvar</Badge>
              </div>
              <div className="space-y-2.5">
                <ToggleRow
                  label="Confirmar ao descartar alterações não salvas"
                  hint="Pede confirmação ao trocar de item com rascunho pendente (Jogadores, Times, Uniformes, Elencos). Desative para trocar mais rápido; nada é gravado sem clicar em Salvar."
                  checked={draft.confirmDiscard}
                  disabled={saving}
                  onChange={(v) => update({ confirmDiscard: v })}
                />
                <ToggleRow
                  label="Confirmar antes de importar pacotes .tb2pack"
                  hint="Mostra um resumo dos arquivos e categorias antes de gravar. Recomendado manter ativado: a importação substitui arquivos existentes (sempre com backup verificado)."
                  checked={draft.confirmImport}
                  disabled={saving}
                  onChange={(v) => update({ confirmImport: v })}
                />
                <ToggleRow
                  label="Mostrar hash SHA-256 completo"
                  hint="Exibe os 64 caracteres do SHA-256 em vez do resumo de 16 caracteres. Passe o mouse sobre hashes resumidos para ver o valor completo quando disponível."
                  checked={draft.showFullHash}
                  disabled={saving}
                  onChange={(v) => update({ showFullHash: v })}
                />
              </div>
            </Card>

            <div className="flex flex-wrap items-center justify-between gap-2">
              <div className="flex flex-wrap items-center gap-2">
                <Button
                  tone="primary"
                  disabled={!dirty || saving}
                  onClick={() => void save()}
                  title="Gravar settings.json atomicamente"
                >
                  {saving ? "Salvando…" : dirty ? "Salvar configurações" : "Configurações salvas"}
                </Button>
                <Button
                  tone="ghost"
                  disabled={saving || !dirty}
                  onClick={() => setDraft(saved)}
                  title="Descartar alterações ainda não salvas"
                >
                  Descartar
                </Button>
              </div>
              <Button
                tone="ghost"
                disabled={saving}
                onClick={() => {
                  setDraft(DEFAULTS);
                  onToast("ok", "Valores padrão preenchidos — clique em Salvar configurações para gravar.");
                }}
                title="Preencher com os padrões (ainda não salva)"
              >
                <IconReset className="h-4 w-4" /> Restaurar padrões
              </Button>
            </div>

            <div className="rounded-xl border border-ink-700/70 bg-ink-900/40 px-4 py-3 text-[11px] leading-relaxed text-slate-500">
              <b className="text-slate-400">O que acontece quando você grava:</b> toda alteração nos arquivos do jogo
              passa por estas etapas: o The Bigs 2 precisa estar fechado; o editor guarda uma cópia do arquivo
              original; grava em um arquivo temporário e só então substitui o original. Se algo falhar, o original é
              mantido. Pacotes <code className="font-mono">.tb2pack</code> também conferem o tamanho e o código de
              verificação (SHA-256) de cada arquivo antes de substituir qualquer coisa.
            </div>
          </>
        )}
      </div>
    </div>
  );
}

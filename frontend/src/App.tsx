import { useCallback, useEffect, useRef, useState } from "react";
import { EditorService } from "../bindings/thebigs2editor/internal/services";
import type {
  FormMeta,
  PlayerTeam,
  SaveResult,
  Settings,
  Status,
  TeamRoster,
} from "../bindings/thebigs2editor/internal/services/models";
import type { Player, Team, Uniform } from "../bindings/thebigs2editor/internal/codec/models";
import type { Page } from "./types";
import { Badge, cx, errorText, formatBytes, setConfirmDiscard, setShowFullHash, shortHash } from "./components/ui";
import { LANGUAGES, normalizeLanguage, setLanguage, type Language } from "./i18n";
import {
  IconAudio,
  IconBook,
  IconFace,
  IconHelp,
  IconHome,
  IconImage,
  IconInfo,
  IconList,
  IconSettings,
  IconShield,
  IconShirt,
  IconText,
  IconTool,
  IconUsers,
} from "./components/icons";
import { HomePage } from "./pages/HomePage";
import { WelcomePage, type WelcomeNote } from "./pages/WelcomePage";
import { PageGuide, PAGE_GUIDES } from "./components/PageGuide";
import { BackgroundsPage } from "./pages/BackgroundsPage";
import { HeadsPage } from "./pages/HeadsPage";
import { PlayersPage } from "./pages/PlayersPage";
import { TeamsPage } from "./pages/TeamsPage";
import { RostersPage } from "./pages/RostersPage";
import { UniformsPage } from "./pages/UniformsPage";
import { CatalogsPage } from "./pages/CatalogsPage";
import { TextsPage } from "./pages/TextsPage";
import { AudioPage } from "./pages/AudioPage";
import { KitsPage } from "./pages/KitsPage";
import { ToolsPage } from "./pages/ToolsPage";
import { SettingsPage } from "./pages/SettingsPage";
import { AboutPage } from "./pages/AboutPage";
import { HelpPage } from "./pages/HelpPage";

type Toast = { id: number; kind: "ok" | "err"; text: string };

const NAV: Array<{ page: Page; label: string; icon: React.ReactNode; subtitle: string }> = [
  { page: "home", label: "Início", icon: <IconHome className="h-[18px] w-[18px]" />, subtitle: "Visão geral, pasta do jogo e atalhos" },
  { page: "players", label: "Jogadores", icon: <IconUsers className="h-[18px] w-[18px]" />, subtitle: "Nome, habilidades, arremessos e aparência" },
  { page: "teams", label: "Times", icon: <IconShield className="h-[18px] w-[18px]" />, subtitle: "Cidade, nome, liga e divisão" },
  { page: "rosters", label: "Elencos", icon: <IconList className="h-[18px] w-[18px]" />, subtitle: "Escalações, rotações e trocas" },
  { page: "uniforms", label: "Uniformes", icon: <IconShirt className="h-[18px] w-[18px]" />, subtitle: "Estilo, cores e padrões" },
  { page: "kits", label: "Kits em campo", icon: <IconShirt className="h-[18px] w-[18px]" />, subtitle: "Texturas das roupas durante a partida" },
  { page: "backgrounds", label: "Telas e vídeos", icon: <IconImage className="h-[18px] w-[18px]" />, subtitle: "Imagens de fundo, logotipos e vídeos" },
  { page: "heads", label: "Heads e fotos", icon: <IconFace className="h-[18px] w-[18px]" />, subtitle: "Rostos 3D e fotos dos jogadores" },
  { page: "texts", label: "Textos do jogo", icon: <IconText className="h-[18px] w-[18px]" />, subtitle: "Textos de interface, músicas e frases" },
  { page: "audio", label: "Áudio", icon: <IconAudio className="h-[18px] w-[18px]" />, subtitle: "Música, anúncios e narração" },
  { page: "catalogs", label: "Catálogos", icon: <IconBook className="h-[18px] w-[18px]" />, subtitle: "Listas de apoio para entender os campos" },
  { page: "tools", label: "Ferramentas", icon: <IconTool className="h-[18px] w-[18px]" />, subtitle: "Validar dados, abrir pastas e pacotes" },
  { page: "settings", label: "Configurações", icon: <IconSettings className="h-[18px] w-[18px]" />, subtitle: "Pasta do jogo, idioma, página inicial e confirmações" },
  { page: "about", label: "Sobre", icon: <IconInfo className="h-[18px] w-[18px]" />, subtitle: "Sobre o editor, recursos e limites" },
  { page: "help", label: "Ajuda", icon: <IconHelp className="h-[18px] w-[18px]" />, subtitle: "Guia rápido de uso do editor" },
];

const PAGE_IDS: Page[] = NAV.map((n) => n.page);

const DEFAULT_SETTINGS: Settings = {
  startPage: "home",
  language: "pt-BR",
  confirmDiscard: true,
  confirmImport: true,
  showFullHash: false,
};

function applySettings(s: Settings) {
  setConfirmDiscard(s.confirmDiscard);
  setShowFullHash(s.showFullHash);
  setLanguage(normalizeLanguage(s.language));
}

export default function App() {
  const [page, setPage] = useState<Page>("home");
  const [settings, setSettings] = useState<Settings>(DEFAULT_SETTINGS);
  const [status, setStatus] = useState<Status | null>(null);
  const [players, setPlayers] = useState<Player[]>([]);
  const [teams, setTeams] = useState<Team[]>([]);
  const [uniforms, setUniforms] = useState<Uniform[]>([]);
  const [rosters, setRosters] = useState<TeamRoster[]>([]);
  const [meta, setMeta] = useState<FormMeta | null>(null);
  const [primaryTeams, setPrimaryTeams] = useState<Record<number, string>>({});
  const [loading, setLoading] = useState(true);
  const [fatal, setFatal] = useState<string | null>(null);
  const [welcomeBusy, setWelcomeBusy] = useState(false);
  const [welcomeNote, setWelcomeNote] = useState<WelcomeNote>(null);
  const [playersInitial, setPlayersInitial] = useState<number | null>(null);
  const [toast, setToast] = useState<Toast | null>(null);
  const toastTimer = useRef<ReturnType<typeof setTimeout> | null>(null);

  const showToast = useCallback((kind: "ok" | "err", text: string) => {
    const id = Date.now() + Math.random();
    setToast({ id, kind, text });
    if (toastTimer.current) clearTimeout(toastTimer.current);
    toastTimer.current = setTimeout(() => {
      setToast((cur) => (cur && cur.id === id ? null : cur));
    }, kind === "ok" ? 6000 : 9000);
  }, []);

  useEffect(() => {
    return () => {
      if (toastTimer.current) clearTimeout(toastTimer.current);
    };
  }, []);

  // Carrega as preferências uma única vez no boot e aplica a página inicial.
  useEffect(() => {
    let alive = true;
    (async () => {
      try {
        const loaded = (await EditorService.GetSettings()) ?? DEFAULT_SETTINGS;
        if (!alive) return;
        const next: Settings = { ...DEFAULT_SETTINGS, ...loaded };
        applySettings(next);
        setSettings(next);
        const start = PAGE_IDS.includes(next.startPage as Page) ? (next.startPage as Page) : "home";
        if (start !== "home") setPage(start);
      } catch {
        applySettings(DEFAULT_SETTINGS);
      }
    })();
    return () => {
      alive = false;
    };
  }, []);

  const updateSettings = useCallback((next: Settings) => {
    const merged: Settings = { ...DEFAULT_SETTINGS, ...next, language: normalizeLanguage(next.language) };
    applySettings(merged);
    setSettings(merged);
  }, []);

  // O idioma é aplicado na hora (inclusive no seletor lateral) e persistido em
  // settings.json; os demais campos continuam sendo salvos pela página Configurações.
  const changeLanguage = useCallback(
    async (value: Language | string) => {
      const language = normalizeLanguage(value);
      const next: Settings = { ...DEFAULT_SETTINGS, ...settings, language };
      applySettings(next);
      setSettings(next);
      try {
        const saved = await EditorService.SaveSettings(next);
        if (saved) {
          setSettings((now) => ({ ...now, ...saved, language: normalizeLanguage(saved.language) }));
        }
      } catch (err) {
        showToast("err", `Não foi possível salvar o idioma: ${errorText(err)}`);
      }
    },
    [settings, showToast],
  );

  const load = useCallback(async (silent = false) => {
    if (!silent) setLoading(true);
    try {
      const st = await EditorService.Status();
      setStatus(st);
      if (st.notice) showToast("err", st.notice);
      if (!st.found) {
        setFatal(null);
        return;
      }
      setFatal(null);
      setWelcomeNote(null);
      const [ps, ts, us, rs, mt, pt] = await Promise.all([
        EditorService.Players(),
        EditorService.Teams(),
        EditorService.Uniforms(),
        EditorService.Rosters(),
        EditorService.FormMeta(),
        EditorService.PrimaryTeams(),
      ]);
      setPlayers(ps ?? []);
      setTeams(ts ?? []);
      setUniforms(us ?? []);
      setRosters(rs ?? []);
      setMeta(mt);
      const map: Record<number, string> = {};
      for (const item of (pt ?? []) as PlayerTeam[]) map[item.index] = item.team;
      setPrimaryTeams(map);
    } catch (err) {
      setWelcomeNote(null);
      setFatal(errorText(err));
    } finally {
      if (!silent) setLoading(false);
    }
  }, [showToast]);

  useEffect(() => {
    void load();
  }, [load]);

  // Na tela de abertura, o botão chama o seletor nativo de pasta. Se o usuário
  // cancelar, nada muda e explicamos isso; se escolher uma pasta sem o jogo, o
  // backend devolve uma mensagem em linguagem simples; se der certo, os dados
  // são carregados e a tela inicial aparece.
  const pickFromWelcome = useCallback(async () => {
    if (welcomeBusy) return;
    setWelcomeBusy(true);
    setWelcomeNote(null);
    try {
      const chosen = await EditorService.PickDataDir();
      if (!chosen) {
        setWelcomeNote({
          kind: "info",
          text: "Tudo bem — nenhuma pasta foi escolhida e nada foi alterado. Quando quiser, clique em “Escolher a pasta do jogo…” de novo.",
        });
        return;
      }
      setWelcomeNote({ kind: "info", text: `Pasta encontrada: ${chosen}. Abrindo os dados do jogo…` });
      await load();
    } catch (err) {
      setWelcomeNote({ kind: "err", text: `${errorText(err)} Nada foi alterado; você pode tentar de novo.` });
    } finally {
      setWelcomeBusy(false);
    }
  }, [load, welcomeBusy]);

  const handleSaved = useCallback(
    async (result: SaveResult, what: string) => {
      showToast(
        "ok",
        `Alteração gravada em ${what}. O original foi copiado para ${result.backup.split(/[\\/]/).pop() ?? result.backup} (${formatBytes(result.size)}, SHA-256 ${shortHash(result.sha256)}).`,
      );
      await load(true);
    },
    [load, showToast],
  );

  const navigate = (next: Page) => {
    if (next === "players" && page !== "players") setPlayersInitial(null);
    setPage(next);
  };

  const openPlayer = (index: number) => {
    setPlayersInitial(index);
    setPage("players");
  };

  const current = NAV.find((n) => n.page === page) ?? NAV[0];

  if (loading) {
    return (
      <div className="flex h-full flex-col items-center justify-center gap-4 px-6 text-center">
        <div className="h-10 w-10 animate-spin rounded-full border-2 border-ink-600 border-t-accent-500" />
        <div className="text-sm font-medium text-slate-300">Abrindo o editor e procurando o The Bigs 2…</div>
        <div className="text-xs text-slate-500">Só leitura nesta etapa: nada é alterado no seu computador.</div>
      </div>
    );
  }

  if (fatal || !status || !status.found || !meta) {
    const errorMode = fatal !== null || (status !== null && status.found);
    return (
      <WelcomePage
        mode={errorMode ? "error" : "missing"}
        detail={fatal}
        busy={welcomeBusy}
        note={welcomeNote}
        onPick={() => void pickFromWelcome()}
        onRetry={() => {
          setWelcomeNote(null);
          void load();
        }}
      />
    );
  }

  const guardOk = !status.gameRunning && status.gameCheckKnown;

  return (
    <div className="flex h-full min-h-0">
      <aside className="flex w-[228px] shrink-0 flex-col border-r border-ink-700/70 bg-ink-950/70">
        <div className="flex items-center gap-3 border-b border-ink-800/80 px-4 py-4">
          <div className="flex h-10 w-10 items-center justify-center rounded-xl bg-gradient-to-br from-accent-400 to-accent-500 text-base font-black text-ink-950 shadow-lg shadow-accent-500/20">
            2
          </div>
          <div className="min-w-0">
            <div className="truncate text-sm font-bold tracking-tight text-slate-100">The Bigs 2</div>
            <div className="text-[10px] font-semibold uppercase tracking-[0.2em] text-accent-400">Editor · Go + Wails</div>
          </div>
        </div>

        <nav className="flex-1 space-y-1 px-2.5 py-3">
          {NAV.map((item) => {
            const active = item.page === page;
            return (
              <button
                key={item.page}
                type="button"
                onClick={() => navigate(item.page)}
                className={cx(
                  "flex w-full items-center gap-2.5 rounded-xl px-3 py-2 text-left text-sm font-medium transition",
                  active
                    ? "bg-accent-500/15 text-accent-300 shadow-inner"
                    : "text-slate-400 hover:bg-ink-800/70 hover:text-slate-200",
                )}
              >
                <span className={cx("shrink-0", active ? "text-accent-400" : "text-slate-500")}>{item.icon}</span>
                <span className="flex-1 truncate">{item.label}</span>
                {item.page === "players" ? <span className="text-[10px] tabular-nums text-slate-500">{players.length}</span> : null}
                {item.page === "teams" ? <span className="text-[10px] tabular-nums text-slate-500">{teams.length}</span> : null}
                {item.page === "uniforms" ? <span className="text-[10px] tabular-nums text-slate-500">{uniforms.length}</span> : null}
              </button>
            );
          })}
        </nav>

        <div className="border-t border-ink-800/80 p-3">
          <div
            className={cx(
              "flex items-start gap-2 rounded-xl border px-3 py-2.5",
              status.gameRunning
                ? "border-rose-500/40 bg-rose-500/10"
                : status.gameCheckKnown
                  ? "border-emerald-500/30 bg-emerald-500/5"
                  : "border-amber-500/40 bg-amber-500/10",
            )}
          >
            <span
              className={cx(
                "mt-1 h-2 w-2 shrink-0 rounded-full",
                status.gameRunning ? "bg-rose-400" : status.gameCheckKnown ? "bg-emerald-400" : "bg-amber-400",
              )}
            />
            <div className="min-w-0">
              <div
                className={cx(
                  "text-xs font-semibold",
                  status.gameRunning ? "text-rose-300" : status.gameCheckKnown ? "text-emerald-300" : "text-amber-300",
                )}
              >
                {status.gameRunning ? "Jogo em execução" : status.gameCheckKnown ? "Jogo fechado" : "Verificação pendente"}
              </div>
              <div className="mt-0.5 text-[10px] leading-snug text-slate-500">
                {status.gameRunning
                  ? "Feche o The Bigs 2 para poder gravar. Nada foi alterado."
                  : status.gameCheckKnown
                    ? "Gravação liberada: uma cópia do original é guardada antes de alterar."
                    : "Não deu para confirmar se o jogo está fechado; gravação bloqueada por segurança."}
              </div>
            </div>
          </div>
          <div className="mt-2 px-1 font-mono text-[9px] leading-relaxed text-slate-600" title={status.dataDir}>
            {status.dataDir}
          </div>
          <label className="mt-2 block space-y-1 px-1">
            <span className="block text-[10px] font-semibold uppercase tracking-wider text-slate-500">Idioma</span>
            <select
              value={settings.language}
              onChange={(e) => void changeLanguage(e.target.value)}
              title="Idioma da interface do editor (não altera os textos do jogo)"
              className="w-full cursor-pointer rounded-lg border border-ink-700 bg-ink-900/80 px-2 py-1 text-xs text-slate-200 outline-none transition focus:border-accent-500"
            >
              {LANGUAGES.map((l) => (
                <option key={l.code} value={l.code}>
                  {l.label}
                </option>
              ))}
            </select>
          </label>
        </div>
      </aside>

      <main className="flex min-w-0 flex-1 flex-col">
        <header className="flex items-center gap-3 border-b border-ink-700/70 bg-ink-900/40 px-5 py-3">
          <div className="min-w-0 flex-1">
            <h1 className="truncate text-base font-bold text-slate-100">{current.label}</h1>
            <p className="truncate text-xs text-slate-500">{current.subtitle}</p>
          </div>
          <Badge tone={guardOk ? "ok" : status.gameRunning ? "err" : "warn"}>
            {guardOk ? "Gravação liberada" : status.gameRunning ? "Gravação bloqueada" : "Verificação pendente"}
          </Badge>
          <button
            type="button"
            onClick={() => void load(true)}
            className="rounded-lg border border-ink-600 bg-ink-800/70 px-3 py-1.5 text-xs font-semibold text-slate-300 transition hover:border-ink-600 hover:bg-ink-700/70"
            title="Reler os arquivos do jogo e atualizar as listas. Nada é gravado nem alterado."
          >
            Recarregar
          </button>
        </header>

        <PageGuide guide={PAGE_GUIDES[page]} />

        <div className="min-h-0 flex-1 overflow-hidden">
          {page === "home" ? (
            <div className="h-full overflow-auto">
              <HomePage status={status} onNavigate={navigate} onReload={() => load(true)} onToast={showToast} />
            </div>
          ) : null}
          {page === "players" ? (
            <PlayersPage
              key={playersInitial !== null ? `player-${playersInitial}` : "players"}
              players={players}
              meta={meta}
              primaryTeams={primaryTeams}
              initialIndex={playersInitial}
              confirmDiscard={settings.confirmDiscard}
              onSaved={(r) => void handleSaved(r, "players.bcd")}
              onToast={showToast}
            />
          ) : null}
          {page === "teams" ? (
            <TeamsPage teams={teams} onSaved={(r) => void handleSaved(r, "teams.bcd")} onToast={showToast} />
          ) : null}
          {page === "rosters" ? (
            <RostersPage
              rosters={rosters}
              players={players}
              teams={teams}
              onSaved={(r) => void handleSaved(r, "rosters.bcd")}
              onToast={showToast}
              onOpenPlayer={openPlayer}
            />
          ) : null}
          {page === "uniforms" ? (
            <UniformsPage
              uniforms={uniforms}
              teams={teams}
              onSaved={(r) => void handleSaved(r, "uniforms.bcd")}
              onToast={showToast}
            />
          ) : null}
          {page === "kits" ? <KitsPage onToast={showToast} /> : null}
          {page === "backgrounds" ? <BackgroundsPage onToast={showToast} /> : null}
          {page === "heads" ? <HeadsPage onToast={showToast} /> : null}
          {page === "texts" ? <TextsPage onToast={showToast} /> : null}
          {page === "audio" ? <AudioPage onToast={showToast} /> : null}
          {page === "catalogs" ? (
            <div className="h-full overflow-auto">
              <CatalogsPage meta={meta} />
            </div>
          ) : null}
          {page === "tools" ? (
            <ToolsPage
              onToast={showToast}
              onReload={() => load(true)}
              confirmImport={settings.confirmImport}
            />
          ) : null}
          {page === "settings" ? (
            <SettingsPage
              status={status}
              onReload={() => load(true)}
              onToast={showToast}
              onChanged={updateSettings}
              language={settings.language}
              onLanguageChange={(lang) => void changeLanguage(lang)}
            />
          ) : null}
          {page === "about" ? <AboutPage /> : null}
          {page === "help" ? <HelpPage /> : null}
        </div>
      </main>

      {toast ? (
        <div
          className={cx(
            "fixed bottom-5 right-5 z-50 flex max-w-md items-start gap-2.5 rounded-xl border px-4 py-3 text-sm shadow-2xl backdrop-blur",
            toast.kind === "ok"
              ? "border-emerald-500/40 bg-ink-850/95 text-emerald-200"
              : "border-rose-500/40 bg-ink-850/95 text-rose-200",
          )}
        >
          <span className={cx("mt-0.5 font-bold", toast.kind === "ok" ? "text-emerald-400" : "text-rose-400")}>
            {toast.kind === "ok" ? "✔" : "✖"}
          </span>
          <span className="min-w-0 whitespace-pre-wrap break-words leading-snug">{toast.text}</span>
          <button
            type="button"
            onClick={() => setToast(null)}
            className="ml-2 shrink-0 rounded px-1 text-xs text-slate-400 hover:text-slate-200"
            aria-label="Fechar"
          >
            ✕
          </button>
        </div>
      ) : null}
    </div>
  );
}

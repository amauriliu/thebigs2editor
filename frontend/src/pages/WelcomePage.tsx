import { Button, Card, cx } from "../components/ui";
import { IconFolder, IconHelp, IconSearch, IconShield } from "../components/icons";

export type WelcomeNote = { kind: "err" | "info"; text: string } | null;

function TipStep(props: { n: string; children: React.ReactNode }) {
  return (
    <li className="flex gap-2.5">
      <span className="mt-0.5 flex h-5 w-5 shrink-0 items-center justify-center rounded-full bg-ink-800 text-[10px] font-black text-accent-300">
        {props.n}
      </span>
      <span className="min-w-0 leading-relaxed">{props.children}</span>
    </li>
  );
}

/**
 * Porta de entrada amigável quando o editor ainda não sabe onde o jogo está
 * (primeira abertura) ou quando não consegue ler os arquivos da pasta atual.
 * Explica onde o usuário está, o que fazer e o que acontece ao clicar.
 */
export function WelcomePage(props: {
  mode: "missing" | "error";
  detail?: string | null;
  busy?: boolean;
  note?: WelcomeNote;
  onPick: () => void;
  onRetry?: () => void;
}) {
  const { mode, detail, busy, note, onPick, onRetry } = props;
  const missing = mode === "missing";

  return (
    <div className="h-full overflow-auto">
      <div className="mx-auto flex min-h-full max-w-5xl flex-col justify-center gap-5 px-6 py-8">
        <div className="flex items-center gap-3">
          <div className="flex h-11 w-11 items-center justify-center rounded-2xl bg-gradient-to-br from-accent-400 to-accent-500 text-lg font-black text-ink-950 shadow-lg shadow-accent-500/20">
            2
          </div>
          <div>
            <div className="text-[11px] font-bold uppercase tracking-[0.25em] text-accent-400">The Bigs 2 · Editor</div>
            <div className="text-xs text-slate-400">Encontrando o jogo no seu computador</div>
          </div>
        </div>

        <div>
          <h1 className="text-3xl font-bold tracking-tight text-slate-50">
            {missing ? "Vamos encontrar o The Bigs 2 no seu computador" : "Não consegui abrir os arquivos do jogo"}
          </h1>
          <p className="mt-2 max-w-3xl text-sm leading-relaxed text-slate-300">
            {missing
              ? "Você abriu o editor, mas ele ainda não sabe onde o jogo está instalado. Isso é normal na primeira vez. Em poucos cliques você resolve, e o editor vai lembrar da pasta da próxima vez."
              : "A pasta do jogo foi encontrada, mas um dos arquivos não pôde ser lido. Escolha outra pasta do jogo ou tente ler os arquivos de novo. Nada foi alterado."}
          </p>
        </div>

        <div className="grid gap-4 lg:grid-cols-5">
          <Card className="p-5 lg:col-span-3">
            <div className="flex items-start gap-3">
              <span className="flex h-11 w-11 shrink-0 items-center justify-center rounded-xl bg-accent-500/15 text-accent-300">
                <IconFolder className="h-5 w-5" />
              </span>
              <div className="min-w-0 flex-1">
                <h2 className="text-base font-bold text-slate-100">O que fazer agora</h2>
                <p className="mt-1 text-sm leading-relaxed text-slate-300">
                  Clique no botão abaixo e escolha a pasta onde o The Bigs 2 está instalado. Pode ser a pasta do jogo ou a pasta game\data dentro dela.
                </p>
                <Button
                  tone="primary"
                  className="mt-4 px-4 py-2.5 text-sm"
                  disabled={busy}
                  onClick={onPick}
                  title="Abre a janela do Windows para você escolher a pasta do jogo. Nada é alterado."
                >
                  <IconFolder className="h-4 w-4" />
                  {busy
                    ? "Abrindo a janela de pastas…"
                    : missing
                      ? "Escolher a pasta do jogo…"
                      : "Escolher outra pasta do jogo…"}
                </Button>
                <p className="mt-2 text-xs leading-relaxed text-slate-400">
                  O que acontece depois: o Windows abre uma janela para você navegar pelas pastas. Ao confirmar, o editor confere se encontrou os arquivos do jogo e abre a tela inicial. Nada é alterado ou apagado.
                </p>

                {note ? (
                  <div
                    role="status"
                    className={cx(
                      "mt-3 rounded-xl border px-3 py-2.5 text-xs leading-relaxed",
                      note.kind === "err"
                        ? "border-rose-500/35 bg-rose-500/10 text-rose-200"
                        : "border-sky-500/30 bg-sky-500/10 text-sky-200",
                    )}
                  >
                    {note.text}
                  </div>
                ) : null}

                {!missing && detail ? (
                  <details className="mt-3 text-xs text-slate-500">
                    <summary className="cursor-pointer font-semibold text-slate-400">Ver detalhes técnicos</summary>
                    <div className="mt-1 break-words rounded-lg bg-ink-900/70 p-2 font-mono text-[11px] text-slate-400">{detail}</div>
                  </details>
                ) : null}

                {!missing && onRetry ? (
                  <button
                    type="button"
                    onClick={onRetry}
                    disabled={busy}
                    className="mt-3 text-xs font-semibold text-slate-400 underline decoration-slate-600 underline-offset-2 transition hover:text-slate-200 disabled:opacity-50"
                  >
                    Tentar ler os arquivos de novo
                  </button>
                ) : null}
              </div>
            </div>
          </Card>

          <Card className="p-5 lg:col-span-2">
            <div className="flex items-center gap-2">
              <IconHelp className="h-4 w-4 text-accent-400" />
              <h2 className="text-base font-bold text-slate-100">Onde está o jogo?</h2>
            </div>
            <p className="mt-1 text-xs leading-relaxed text-slate-400">Não precisa decorar caminhos. Use estas dicas:</p>
            <ol className="mt-3 space-y-3 text-xs text-slate-300">
              <TipStep n="1">
                Se você usa Steam: abra a Biblioteca, clique com o botão direito em The Bigs 2 e escolha Gerenciar → Procurar arquivos locais. A pasta que abrir é a pasta do jogo.
              </TipStep>
              <TipStep n="2">
                Em outra instalação: procure a pasta que contém a pasta game (dentro dela fica a pasta data). Você pode escolher essa pasta ou a própria game\data.
              </TipStep>
              <TipStep n="3">
                Não sabe onde está? Clique em Escolher a pasta do jogo… e navegue pelas pastas comuns, como Documentos, Downloads ou Program Files (x86). Se escolher a pasta errada, o editor avisa e você tenta de novo.
              </TipStep>
            </ol>
            <div className="mt-4 flex items-start gap-2 rounded-xl border border-emerald-500/25 bg-emerald-500/5 p-3 text-xs leading-relaxed text-slate-300">
              <IconShield className="mt-0.5 h-4 w-4 shrink-0 text-emerald-400" />
              <span>
                Fique tranquilo: nesta etapa o editor só lê os arquivos para conferir. Nada é gravado nem apagado, e você pode trocar a pasta depois na tela inicial ou no menu à esquerda.
              </span>
            </div>
          </Card>
        </div>

        <div className="flex items-center gap-2 text-[11px] text-slate-500">
          <IconSearch className="h-3.5 w-3.5" />
          <span>Os dados do jogo não acompanham o editor: use uma cópia legal do The Bigs 2 instalada no seu computador.</span>
        </div>
      </div>
    </div>
  );
}

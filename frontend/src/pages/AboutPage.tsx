import { Badge, Card } from "../components/ui";
import { IconAudio, IconBook, IconFace, IconFolder, IconImage, IconInfo, IconList, IconSettings, IconShield, IconShirt, IconText, IconTool, IconUsers } from "../components/icons";

const FEATURES: Array<{ icon: React.ReactNode; title: string; text: string }> = [
  {
    icon: <IconUsers className="h-4 w-4" />,
    title: "Jogadores",
    text: "705 registros de players.bcd: atributos, aparência, equipamentos e arremessos, com prévia das zonas quente/frio estimadas.",
  },
  {
    icon: <IconShield className="h-4 w-4" />,
    title: "Times e uniformes",
    text: "45 times e 146 uniformes de teams.bcd/uniforms.bcd com busca, filtros e ordenação por coluna.",
  },
  {
    icon: <IconList className="h-4 w-4" />,
    title: "Elencos e escalações",
    text: "30 times MLB, extras/outras ligas e lendas em rosters.bcd; trocas, titulares, rotações e ordem de rebatida com arrastar e soltar.",
  },
  {
    icon: <IconShirt className="h-4 w-4" />,
    title: "Kits em campo",
    text: "Camadas de models/players/*.tex: prévia com zoom/arraste/tela cheia, importação de PNG, limpeza de relevo e mipmaps.",
  },
  {
    icon: <IconImage className="h-4 w-4" />,
    title: "Telas e vídeos",
    text: "239 texturas BCT e 37 vídeos Bink (.bik) com prévia, reprodução em MP4 pelo ffmpeg e troca com backup verificado.",
  },
  {
    icon: <IconFace className="h-4 w-4" />,
    title: "Heads e fotos",
    text: "Texturas de rosto (.tex em .big) e fotos 2D de photos.big com prévia, importação PNG, exportação e backup verificado.",
  },
  {
    icon: <IconText className="h-4 w-4" />,
    title: "Textos do jogo",
    text: "globstr.bcs, music.txt e ditty.txt: edição com validação Windows-1252, exportar/importar .txt e pacotes de idioma.",
  },
  {
    icon: <IconAudio className="h-4 w-4" />,
    title: "Áudio",
    text: "Bancos .big de música, walk-ups e narração: prévia WAV, exportação, importação .xma, mapeamento de eventos e rótulos.",
  },
  {
    icon: <IconBook className="h-4 w-4" />,
    title: "Catálogos",
    text: "Posições, papéis, power-ups, mãos, arremessos e campos de aparência embutidos via //go:embed e conferidos contra o golden.",
  },
  {
    icon: <IconFolder className="h-4 w-4" />,
    title: "Origens individuais",
    text: "Cada conjunto monitorado (uniformes, texturas 3D, heads, áudio, textos…) pode vir de uma pasta diferente da pasta coletiva do jogo.",
  },
  {
    icon: <IconTool className="h-4 w-4" />,
    title: "Pacotes .tb2pack",
    text: "Exporte e importe jogadores, times, uniformes, elencos, textos, kits, heads, telas e áudio entre criadores e modders.",
  },
  {
    icon: <IconSettings className="h-4 w-4" />,
    title: "Configurações e ferramentas",
    text: "Página inicial, confirmações, hash completo, validação de dados e abertura rápida das pastas.",
  },
];

export function AboutPage() {
  return (
    <div className="h-full overflow-auto">
      <div className="mx-auto flex max-w-4xl flex-col gap-5 p-6">
        <div className="flex items-start gap-4">
          <div className="flex h-14 w-14 shrink-0 items-center justify-center rounded-2xl bg-gradient-to-br from-accent-400 to-accent-500 text-2xl font-black text-ink-950 shadow-lg shadow-accent-500/20">
            2
          </div>
          <div className="min-w-0">
            <div className="flex flex-wrap items-center gap-2">
              <h1 className="text-2xl font-bold text-slate-100">The Bigs 2 Editor</h1>
              <Badge tone="gold">Go + Wails v3</Badge>
              <Badge tone="info">React + TypeScript</Badge>
            </div>
            <p className="mt-1 text-sm leading-relaxed text-slate-400">
              Editor desktop para os arquivos do jogo <b className="text-slate-200">The Bigs 2</b> (PC). Reescrito em Go
              com interface React/Tailwind, usando o editor Python original como oráculo do codec.
            </p>
          </div>
        </div>

        <Card className="p-5">
          <div className="flex items-center gap-2 text-sm font-semibold text-slate-100">
            <IconInfo className="h-4 w-4 text-accent-400" /> Como o editor trabalha
          </div>
          <div className="mt-3 grid gap-2.5 text-[12px] leading-relaxed text-slate-400 sm:grid-cols-2">
            <div className="rounded-xl border border-ink-700/70 bg-ink-900/40 p-3">
              <b className="text-slate-200">Codec Go validado</b>
              <p className="mt-1">
                Leitura e gravação dos formatos <code className="font-mono text-slate-300">.bcd</code>,{" "}
                <code className="font-mono text-slate-300">.bcs</code>, <code className="font-mono text-slate-300">.big</code>,{" "}
                <code className="font-mono text-slate-300">.tex</code>, <code className="font-mono text-slate-300">.bct</code>{" "}
                e <code className="font-mono text-slate-300">.bik</code> conferidos contra um corpus dourado gerado pelo
                editor Python. O editor Python continua sendo o oráculo.
              </p>
            </div>
            <div className="rounded-xl border border-ink-700/70 bg-ink-900/40 p-3">
              <b className="text-slate-200">Gravação segura</b>
              <p className="mt-1">
                O jogo precisa estar fechado. Cada gravação faz backup verificado ao lado do original, escreve em arquivo
                temporário com <code className="font-mono text-slate-300">fsync</code>, renomeia atomicamente e valida o
                candidato. Bytes não editados são preservados.
              </p>
            </div>
            <div className="rounded-xl border border-ink-700/70 bg-ink-900/40 p-3">
              <b className="text-slate-200">Prévias por HTTP</b>
              <p className="mt-1">
                Imagens e áudio nunca trafegam em JSON: as prévias usam rotas HTTP locais{" "}
                <code className="font-mono text-slate-300">/api/…</code>. Vídeos <code className="font-mono text-slate-300">.bik</code>{" "}
                são convertidos para MP4 com ffmpeg para reprodução.
              </p>
            </div>
            <div className="rounded-xl border border-ink-700/70 bg-ink-900/40 p-3">
              <b className="text-slate-200">Origens flexíveis</b>
              <p className="mt-1">
                A pasta coletiva do jogo pode ser combinada com pastas individuais por conjunto de dados, e pacotes{" "}
                <code className="font-mono text-slate-300">.tb2pack</code> levam as alterações entre máquinas e criadores.
              </p>
            </div>
          </div>
        </Card>

        <Card className="p-5">
          <div className="text-sm font-semibold text-slate-100">Recursos</div>
          <div className="mt-3 grid gap-2.5 lg:grid-cols-2">
            {FEATURES.map((f) => (
              <div key={f.title} className="flex items-start gap-2.5 rounded-xl border border-ink-800/80 bg-ink-900/35 px-3 py-2.5">
                <span className="mt-0.5 shrink-0 text-accent-400">{f.icon}</span>
                <div className="min-w-0">
                  <div className="text-xs font-semibold text-slate-200">{f.title}</div>
                  <div className="mt-0.5 text-[11px] leading-relaxed text-slate-500">{f.text}</div>
                </div>
              </div>
            ))}
          </div>
        </Card>

        <Card className="p-5">
          <div className="text-sm font-semibold text-slate-100">Limites conhecidos e avisos</div>
          <ul className="mt-2 list-disc space-y-1.5 pl-5 text-[12px] leading-relaxed text-slate-400">
            <li>
              O gráfico quente/frio de rebatida e arremesso em Jogadores é <b className="text-slate-300">derivado/estimado</b>{" "}
              dos atributos do save — o jogo não armazena essas zonas em campos legíveis do <code className="font-mono text-slate-300">players.bcd</code>.
            </li>
            <li>
              A exportação de um <code className="font-mono text-slate-300">headXXXX.big</code> próprio do Blender e a troca de
              estádios/logos/patch não fazem parte desta versão.
            </li>
            <li>
              Trocas de elenco pelo editor são aplicadas ao elenco de MLB (as demais ligas são somente leitura para trocas,
              mas continuam navegáveis e filtráveis).
            </li>
            <li>
              Sempre mantenha os backups gerados ao lado dos arquivos originais; o editor nunca apaga arquivos do jogo, mas
              mods de terceiros podem ter sido feitos para outra versão do executável.
            </li>
          </ul>
        </Card>

        <div className="pb-2 text-center text-[11px] text-slate-600">
          The Bigs 2 © 2K Sports / Blue Castle Games. Este é um editor comunitário não oficial, sem vínculo com as detentoras
          dos direitos.
        </div>
      </div>
    </div>
  );
}

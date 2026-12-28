import { Badge, Card } from "../components/ui";
import {
  IconBook,
  IconFolder,
  IconHelp,
  IconImage,
  IconList,
  IconMaximize,
  IconSearch,
  IconSettings,
  IconShirt,
  IconTool,
  IconUsers,
} from "../components/icons";

type HelpSection = { icon: React.ReactNode; title: string; items: string[] };

const SECTIONS: HelpSection[] = [
  {
    icon: <IconFolder className="h-4 w-4" />,
    title: "Primeiros passos: onde está o jogo?",
    items: [
      "Se o editor ainda não sabe onde o The Bigs 2 está instalado, ele abre uma tela de boas-vindas. Clique em “Escolher a pasta do jogo…”, indique a pasta do jogo (a que contém a pasta game) ou a própria game\\data e confirme.",
      "O editor confere se o jogo está lá, passa a ler dessa pasta e lembra da escolha nas próximas vezes. Se você cancelar ou escolher a pasta errada, nada muda e o editor explica o que fazer.",
      "Você também pode digitar o caminho na tela inicial, trocar a pasta em Configurações › Pasta do jogo, definir a variável TB2_GAME_DATA ou colocar o executável ao lado da pasta do jogo.",
      "Em todas as telas, o quadro “Guia desta tela” responde: Onde estou? O que posso fazer aqui? O que acontece depois que eu clico?",
    ],
  },
  {
    icon: <IconFolder className="h-4 w-4" />,
    title: "Pastas e origens individuais (Início)",
    items: [
      "A pasta coletiva é definida uma vez: na tela de boas-vindas, na tela inicial, em Configurações › Pasta do jogo, pela variável TB2_GAME_DATA ou ao lado do executável. O editor lembra da pasta escolhida.",
      "Em Início › Origens individuais por conjunto de dados você escolhe uma pasta diferente só para um conjunto: uniformes de teste, texturas 3D de jogadores (models/players), heads, áudio, textos, telas, fotos etc.",
      "Itens de pasta (ex.: models/players) usam a pasta escolhida diretamente; itens de arquivo (ex.: database/players.bcd) procuram um arquivo de mesmo nome dentro da pasta escolhida.",
      "“Usar padrão” remove a origem individual e volta à pasta coletiva; “Limpar todas as origens” faz isso para todos os conjuntos desta pasta do jogo. Nada é movido ou apagado no disco.",
      "Pastas individuais que contêm subpastas herdam a origem para os arquivos internos (indicado pelo selo “herdada”).",
    ],
  },
  {
    icon: <IconUsers className="h-4 w-4" />,
    title: "Jogadores e zonas quente/frio",
    items: [
      "Na tabela, clique no título de uma coluna para ordenar (asc/desc); a segunda linha de cada título filtra aquele campo. Vários filtros podem ser combinados e “Limpar colunas” remove todos.",
      "A aba Zonas mostra nove células quente/frio de rebatida e nove de arremesso. O save não guarda essas zonas: o gráfico é derivado dos atributos (Força/Contato/Velocidade para rebatida; arremessos e papel para arremesso) e é apenas uma estimativa visual.",
      "As setas ↑/↓ percorrem a lista filtrada e a seleção acompanha as setas.",
    ],
  },
  {
    icon: <IconList className="h-4 w-4" />,
    title: "Elencos, escalações e rotações",
    items: [
      "A barra lateral tem pesquisa por time/bloco/grupo e uma caixa suspensa com todos os times. As setas ↑/↓ percorrem apenas os resultados visíveis.",
      "Nas escalações (presets DH/LHP, DH/RHP, NODH/LHP, NODH/RHP): use os selects como antes ou arraste pelo ícone ⠿ para reordenar a ordem de rebatida, trocar titulares entre si ou trocar o arremessador inicial (SP) com um titular.",
      "Titulares e ordem de rebatida permanecem coerentes: trocar um titular atualiza a ordem; sem DH, a 9ª posição da ordem acompanha o SP.",
      "A tabela do elenco também ordena e filtra por coluna (Vaga, Jogador, Índice/PID, Força · Contato · Luva · Braço · Velocidade).",
    ],
  },
  {
    icon: <IconImage className="h-4 w-4" />,
    title: "Prévias com zoom, arraste e tela cheia",
    items: [
      "Caixas de prévia em Kits, Heads/fotos e Telas/vídeos têm controles: − / + para zoom, botão central para voltar a 100%, botão de expandir/recolher a caixa e botão de tela cheia.",
      "Com o mouse: arraste para mover a imagem, use a roda do mouse para zoom e clique duplo para alternar 100% ↔ 200%. A alça fina na borda inferior da caixa redimensiona a altura.",
      "Na tela cheia, Esc fecha, os mesmos botões continuam disponíveis e o nome da entrada fica no topo.",
    ],
  },
  {
    icon: <IconClipboardIcon />,
    title: "Tabelas: ordenar e filtrar pelos títulos",
    items: [
      "Times, Uniformes, Jogadores, Elencos (tabela), Catálogos e a lista de arquivos monitorados do Início usam o mesmo cabeçalho em duas linhas: clique no título para ordenar e digite na linha de baixo para filtrar aquele campo.",
      "Os filtros usam correspondência sem acento e sem diferenciar maiúsculas/minúsculas; várias palavras no mesmo campo precisam aparecer todas.",
      "A seta ▲/▼ indica a coluna e direção ativas; “Limpar colunas (N)” limpa os filtros de coluna.",
    ],
  },
  {
    icon: <IconShirt className="h-4 w-4" />,
    title: "Kits, Heads, Fotos, Telas e Áudio",
    items: [
      "Kits: escolha time e uniforme, clique na camada para préver; importe PNG (resize confirmado quando necessário), exporte PNG, limpe relevo antigo ou regenere mipmaps.",
      "Heads: texturas de rosto (.tex) com importação/exportação PNG; Heads 3D (.big) podados com troca agendada e instruções. Fotos 2D: importe PNG 256×256 (transparência preservada), exporte e salve em lote.",
      "Telas: imagens aceitam PNG/JPG/GIF/BMP com redimensionamento confirmado; vídeos .bik são validados pela assinatura Bink e podem ser reproduzidos via transcodificação ffmpeg.",
      "Áudio: os bancos .big abrem por aba; toque a prévia WAV, exporte WAV, importe outro .xma, edite eventos/scenegraph e rótulos em audio/audio_textos.json. Nada é gravado até Salvar Tudo.",
    ],
  },
  {
    icon: <IconTool className="h-4 w-4" />,
    title: "Pacotes .tb2pack (Ferramentas)",
    items: [
      "Exportar: marque as categorias (banco de dados, textos, idiomas, áudio, kits, heads, telas, fotos) e salve um arquivo .tb2pack. O destino não pode ficar dentro de game/data.",
      "Importar: escolha o pacote (PickImportBundle inspeciona o manifesto), confira os arquivos/categorias, clique em Validar pacote e depois Importar selecionadas.",
      "Antes de gravar qualquer byte, o editor valida tamanho, SHA-256 e o formato dos arquivos conhecidos de todo o pacote. Se algo falhar, nada é gravado.",
      "Cada arquivo substituído ganha backup verificado ao lado do original; arquivos idênticos ao conteúdo do pacote não são reescritos nem geram backup.",
      "Os pacotes respeitam as origens individuais ativas na exportação e importam para o caminho efetivo de cada conjunto.",
    ],
  },
  {
    icon: <IconSettings className="h-4 w-4" />,
    title: "Configurações e Ferramentas",
    items: [
      "Configurações: página inicial, confirmar ao descartar rascunhos pendentes, confirmar antes de importar pacote e exibir SHA-256 completo. Salvas em settings.json, separado do jogo.",
      "Ferramentas › Validar dados confere a integridade/formato de players, times, uniformes, elencos, estádios, textos, manifestos de música/ditty, tabela de arquivos e pastas principais, além de listar origens individuais ativas.",
      "“Abrir pasta coletiva” abre a pasta game/data no Explorer; nas origens individuais cada item pode abrir sua pasta efetiva.",
    ],
  },
];

function IconClipboardIcon() {
  return <IconBook className="h-4 w-4" />;
}

const SHORTCUTS: Array<[string, string]> = [
  ["↑ / ↓", "Navegar na lista ativa (a seleção acompanha e rola até o item)."],
  ["← / →", "Mover o foco entre listas lado a lado quando houver (ex.: Heads e Fotos)."],
  ["Enter", "Abrir o item ativo (quando aplicável)."],
  ["PageUp / PageDown", "Pular na lista ativa pelo tamanho da página."],
  ["Esc", "Sair da tela cheia da prévia; limpar busca em Elencos; fechar diálogos."],
  ["Clique duplo na prévia", "Alternar zoom 100% ↔ 200%."],
  ["Roda do mouse na prévia", "Zoom contínuo em torno do cursor."],
  ["Arrastar na prévia", "Mover a imagem ampliada."],
  ["Arrastar em ⠿", "Reordenar/trocar posições em escalações e rotações."],
];

export function HelpPage() {
  return (
    <div className="h-full overflow-auto">
      <div className="mx-auto flex max-w-4xl flex-col gap-5 p-6">
        <div>
          <div className="flex items-center gap-2 text-[11px] font-bold uppercase tracking-[0.25em] text-accent-400">
            <IconHelp className="h-4 w-4" /> Guia rápido
          </div>
          <h1 className="mt-1 text-2xl font-bold text-slate-100">Ajuda</h1>
          <p className="mt-1 max-w-2xl text-sm leading-relaxed text-slate-400">
            Referência dos recursos do editor: origens individuais, filtros e ordenação, prévias com zoom, arrastar e
            soltar nas escalações, pacotes portáteis e configurações.
          </p>
        </div>

        <Card className="p-5">
          <div className="flex items-center gap-2 text-sm font-semibold text-slate-100">
            <IconMaximize className="h-4 w-4 text-accent-400" /> Atalhos e gestos
          </div>
          <div className="mt-3 divide-y divide-ink-800/70">
            {SHORTCUTS.map(([key, desc]) => (
              <div key={key} className="flex items-start gap-3 py-2">
                <kbd className="min-w-[132px] shrink-0 rounded-md border border-ink-600 bg-ink-900 px-2 py-1 font-mono text-[11px] text-slate-200">
                  {key}
                </kbd>
                <span className="text-[12px] leading-relaxed text-slate-400">{desc}</span>
              </div>
            ))}
          </div>
        </Card>

        <div className="grid gap-4">
          {SECTIONS.map((s) => (
            <Card key={s.title} className="p-5">
              <div className="flex items-center gap-2 text-sm font-semibold text-slate-100">
                <span className="text-accent-400">{s.icon}</span>
                {s.title}
                <Badge tone="neutral">{s.items.length} dicas</Badge>
              </div>
              <ul className="mt-3 space-y-2">
                {s.items.map((it, i) => (
                  <li key={i} className="flex items-start gap-2 text-[12px] leading-relaxed text-slate-400">
                    <span className="mt-[5px] h-1.5 w-1.5 shrink-0 rounded-full bg-accent-500/70" />
                    <span>{it}</span>
                  </li>
                ))}
              </ul>
            </Card>
          ))}
        </div>

        <Card className="p-5">
          <div className="flex items-center gap-2 text-sm font-semibold text-slate-100">
            <IconSearch className="h-4 w-4 text-accent-400" /> Backup e recuperação
          </div>
          <ul className="mt-2 list-disc space-y-1.5 pl-5 text-[12px] leading-relaxed text-slate-400">
            <li>
              Toda gravação cria um backup verificado ao lado do arquivo original (padrão{" "}
              <code className="font-mono text-slate-300">.bak_AAAAMMDD_HHMMSS</code>). Para voltar atrás manualmente, feche o
              jogo e copie o backup sobre o arquivo original.
            </li>
            <li>
              O editor recusa gravar com o jogo aberto quando consegue verificar o processo; se a verificação estiver
              indeterminada (tasklist indisponível), a gravação também é recusada por segurança.
            </li>
            <li>
              Histórico de exportação/importação: use <b className="text-slate-300">Ferramentas › Validar dados</b> após
              importar um pacote para confirmar que todos os arquivos continuam válidos.
            </li>
            <li>
              Em caso de dúvida, exporte antes um pacote <code className="font-mono text-slate-300">.tb2pack</code> das
              categorias que pretende mexer — ele serve como ponto de restauração completo.
            </li>
          </ul>
        </Card>

        <div className="flex flex-wrap gap-2 pb-2 text-[11px] text-slate-600">
          <span className="rounded-full border border-ink-700 px-2 py-0.5">Jogo fechado é obrigatório para gravar</span>
          <span className="rounded-full border border-ink-700 px-2 py-0.5">Backups nunca são apagados</span>
          <span className="rounded-full border border-ink-700 px-2 py-0.5">Nada é gravado sem clicar em Salvar</span>
          <span className="rounded-full border border-ink-700 px-2 py-0.5">Zonas quente/frio são estimadas</span>
        </div>
      </div>
    </div>
  );
}

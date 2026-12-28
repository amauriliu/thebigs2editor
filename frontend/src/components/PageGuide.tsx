import type { Page } from "../types";
import { IconHelp } from "./icons";

export type PageGuideEntry = {
  where: string;
  what: string;
  next: string;
};

/**
 * Respostas em linguagem simples para as três perguntas de cada tela:
 * onde estou, o que posso fazer aqui e o que acontece depois que eu clico.
 * Os textos são fonte em pt-BR e traduzidos pela camada de i18n.
 */
export const PAGE_GUIDES: Record<Page, PageGuideEntry> = {
  home: {
    where:
      "Você está na tela inicial. Aqui aparecem um resumo do jogo, a pasta que está sendo usada e atalhos para todas as áreas de edição.",
    what: "Você pode abrir uma área pelos cartões, trocar a pasta do jogo ou adicionar arquivos só para conferir.",
    next: "Clicar em um cartão abre aquela área. Trocar a pasta muda apenas qual jogo o editor está lendo. Nada é gravado até você clicar em Salvar dentro de uma área.",
  },
  players: {
    where: "Você está em Jogadores. A lista mostra os jogadores encontrados nos arquivos do jogo.",
    what: "Escolha um jogador para ver e editar nome, habilidades, arremessos, equipamentos e aparência.",
    next: "Nada muda no jogo enquanto você digita. Ao clicar em Salvar, o editor confere os dados, guarda uma cópia do arquivo original e grava a alteração. O jogo precisa estar fechado.",
  },
  teams: {
    where: "Você está em Times. A lista mostra os times encontrados nos arquivos do jogo.",
    what: "Escolha um time para editar cidade, nome, abreviação, liga e divisão.",
    next: "Ao clicar em Salvar, o editor confere os dados, guarda uma cópia do arquivo original e grava a alteração. O jogo precisa estar fechado.",
  },
  rosters: {
    where: "Você está em Elencos. Aqui ficam os grupos de jogadores de cada time, os times extras e as lendas.",
    what: "Você pode montar a escalação, a ordem de rebatida e a rotação de arremessadores, além de trocar jogadores entre times.",
    next: "Ao clicar em Salvar, o editor guarda uma cópia do arquivo original e grava o elenco alterado. Jogadores fora do elenco continuam no arquivo; nada é apagado.",
  },
  uniforms: {
    where: "Você está em Uniformes. A lista mostra os uniformes encontrados nos arquivos do jogo.",
    what: "Escolha um uniforme para editar estilo, tecido, cores, padrões e ver a prévia das texturas.",
    next: "Ao clicar em Salvar, o editor guarda uma cópia do arquivo original e grava a alteração. O jogo precisa estar fechado.",
  },
  kits: {
    where: "Você está em Kits em campo. Aqui ficam as texturas das roupas usadas pelos jogadores durante a partida.",
    what: "Escolha um time e uma camada do uniforme para ver a prévia e importar uma nova imagem PNG.",
    next: "Ao confirmar uma importação, o editor guarda uma cópia do arquivo original e substitui só a textura escolhida. Se algo falhar, o original é mantido.",
  },
  backgrounds: {
    where: "Você está em Telas e vídeos. Aqui ficam as imagens de fundo, os logotipos e os vídeos de abertura do jogo.",
    what: "Escolha um grupo e um item para ver a prévia. Você pode trocar uma imagem ou um vídeo pelos seus.",
    next: "Ao confirmar a troca, o editor mostra o que será substituído, guarda uma cópia do original e grava o novo arquivo. Você pode restaurar o original depois.",
  },
  heads: {
    where: "Você está em Heads e fotos. Aqui ficam os rostos 3D dos jogadores e as fotos 2D usadas no jogo.",
    what: "Escolha um jogador para ver a prévia, importar um novo rosto ou foto ou exportar o arquivo atual.",
    next: "Ao confirmar uma importação, o editor guarda uma cópia do original e substitui só o rosto ou a foto escolhida. As instruções de troca manual aparecem na própria tela.",
  },
  texts: {
    where: "Você está em Textos do jogo. Aqui ficam os textos de interface, músicas e pequenas frases gravadas no jogo.",
    what: "Você pode buscar, editar, exportar ou importar textos em arquivos .txt e aplicar pacotes de idioma.",
    next: "Editar na tela não altera o jogo até você clicar em Salvar. Ao salvar ou importar, o editor confere os textos, guarda uma cópia do original e grava o arquivo correspondente.",
  },
  audio: {
    where: "Você está em Áudio. Aqui ficam os bancos de música, anúncios e efeitos de voz do jogo.",
    what: "Você pode ouvir uma prévia, exportar em WAV, importar um áudio .xma ou ajustar os nomes dos eventos.",
    next: "Ao importar ou salvar, o editor guarda uma cópia do original e substitui apenas o áudio escolhido. O jogo precisa estar fechado.",
  },
  catalogs: {
    where: "Você está em Catálogos. Esta é uma tela de consulta com as listas e explicações usadas pelas outras áreas.",
    what: "Você pode consultar posições, funções, power-ups, tipos de arremesso e campos de aparência.",
    next: "Nada é alterado nesta tela. Ela só ajuda a entender os valores que aparecem nos formulários de edição.",
  },
  tools: {
    where: "Você está em Ferramentas. Aqui ficam as ações de conferência, abertura de pastas e os pacotes .tb2pack.",
    what: "Você pode validar os dados do jogo, abrir as pastas usadas, trocar a pasta do jogo ou exportar e importar um pacote de alterações.",
    next: "Validar dados e abrir pastas não alteram nada. Importar um pacote pede confirmação, guarda uma cópia dos originais e substitui os arquivos listados no resumo.",
  },
  settings: {
    where: "Você está em Configurações. Aqui ficam as preferências do editor, guardadas separadas dos arquivos do jogo.",
    what: "Você pode escolher o idioma, a página que abre primeiro e se o editor deve pedir confirmação antes de descartar alterações ou importar pacotes.",
    next: "As mudanças só valem depois de clicar em Salvar configurações. Nenhuma opção desta tela altera os dados do The Bigs 2.",
  },
  about: {
    where: "Você está em Sobre. Aqui estão informações sobre o editor, as tecnologias usadas e os limites conhecidos.",
    what: "Você pode ler o que o editor faz, quais validações existem e quais recursos ainda não estão disponíveis.",
    next: "Esta tela é só de leitura. Navegar por ela não altera nada no jogo.",
  },
  help: {
    where: "Você está em Ajuda. Aqui está o guia rápido de uso do editor.",
    what: "Você pode consultar como funcionam as origens individuais, os filtros, as prévias com zoom, o arrastar e soltar e os pacotes.",
    next: "Esta tela é só de leitura. Use o menu à esquerda quando quiser voltar a editar.",
  },
};

function GuideItem(props: {
  step: string;
  question: string;
  answer: string;
  tone: "sky" | "accent" | "emerald";
}) {
  const tones = {
    sky: "border-sky-500/25 bg-sky-500/[0.05] text-sky-300",
    accent: "border-accent-500/25 bg-accent-500/[0.05] text-accent-300",
    emerald: "border-emerald-500/25 bg-emerald-500/[0.05] text-emerald-300",
  } as const;
  return (
    <div className={`flex items-start gap-2.5 rounded-xl border px-3 py-2 ${tones[props.tone]}`}>
      <span className="mt-0.5 flex h-5 w-5 shrink-0 items-center justify-center rounded-full border border-current text-[10px] font-black">
        {props.step}
      </span>
      <div className="min-w-0">
        <div className="text-[11px] font-bold leading-tight">{props.question}</div>
        <p className="mt-0.5 text-[11px] leading-snug text-slate-300">{props.answer}</p>
      </div>
    </div>
  );
}

export function PageGuide(props: { guide: PageGuideEntry }) {
  return (
    <section aria-label="Guia desta tela" className="border-b border-ink-700/70 bg-ink-900/35 px-5 py-2.5">
      <div className="mb-2 flex items-center gap-1.5 text-[10px] font-bold uppercase tracking-[0.18em] text-slate-500">
        <IconHelp className="h-3.5 w-3.5" />
        Guia desta tela
      </div>
      <div className="grid gap-2 lg:grid-cols-3">
        <GuideItem step="1" question="Onde estou?" answer={props.guide.where} tone="sky" />
        <GuideItem step="2" question="O que posso fazer aqui?" answer={props.guide.what} tone="accent" />
        <GuideItem step="3" question="O que acontece depois que eu clico?" answer={props.guide.next} tone="emerald" />
      </div>
    </section>
  );
}

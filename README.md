# The Bigs 2 Editor (Go + Wails + React)

Editor de arquivos do jogo **The Bigs 2** feito em **Go + Wails v3 + React/TypeScript/Tailwind**:
jogadores, times, uniformes, elencos, kits em campo, telas e vídeos, heads e fotos, textos do
jogo, áudio, catálogos e ferramentas de validação/pacotes `.tb2pack`, com interface em
português, inglês, espanhol e japonês.

O codec Go é validado contra um corpus dourado gerado por um oráculo Python (`golden/`),
que **não é incluído neste repositório**; consulte “Corpus dourado” e `golden/README.md`.

## Baixar e usar (versão portátil)

Para **usar o editor** não é preciso instalar Go, Node ou Wails: baixe o pacote portátil pronto
em **[Releases](https://github.com/amauriliu/thebigs2editor/releases/latest)**.

1. Na página de Releases, baixe `TheBigs2Editor-v0.2.0-portable.zip` (ou o arquivo da versão
   mais recente).
2. Extraia o ZIP por completo (por exemplo em `C:\TheBigs2Editor`) e execute
   `thebigs2editor.exe` ou `Iniciar Editor.cmd`.
3. O pacote já inclui `tools_bin/` (FFmpeg/FFprobe LGPL, vgmstream e o BinkVideoEditor em
   `tools_bin\bink`), então as prévias de vídeo/áudio e a criação de `.bik` funcionam sem
   instalar nada além do editor.
4. Na primeira vez, se o editor ainda não souber onde o jogo está, ele abre uma tela de
   boas-vindas explicando o que fazer. Clique em **Escolher a pasta do jogo…**, indique a
   pasta onde o The Bigs 2 está instalado (a que contém a pasta `game`) ou a própria
   `game\data` e confirme: o editor confere os arquivos, abre a tela inicial e lembra da
   escolha nas próximas vezes (em `%APPDATA%\TheBigs2Editor\game_dir.json`). Você também pode
   digitar o caminho na tela inicial, trocar a pasta depois em **Configurações → Pasta do
   jogo**, definir a variável de ambiente `TB2_GAME_DATA` com o caminho completo de
   `game\data` ou colocar o executável dentro/ao lado da pasta do jogo. Cancelar ou escolher
   uma pasta errada não altera nada. Os dados do jogo **não** são distribuídos no repositório
   nem no ZIP: use uma cópia legal do The Bigs 2.
5. Cada tela traz um **Guia desta tela** com três respostas em linguagem simples: *Onde
   estou?*, *O que posso fazer aqui?* e *O que acontece depois que eu clico?*.

Requisitos: Windows 10/11 (x64) com WebView2 (já incluído no Windows atualizado) e uma cópia
do The Bigs 2. O executável não é assinado digitalmente; se o Windows SmartScreen avisar, use
"Mais informações → Executar assim mesmo" (ou compile você mesmo o código-fonte).

Conteúdo do ZIP portátil:

- `thebigs2editor.exe` - editor;
- `Iniciar Editor.cmd` - atalho para abrir o editor;
- `LEIA-ME.txt` - instruções resumidas;
- `tools_bin/` - programas de mídia (FFmpeg/FFprobe LGPL e vgmstream), `bink/` (RAD Video Tools
  2026.12, manual e `bink-intro.ps1`) e avisos/licenças;
- `README.md` - esta documentação.

## Editar o código e gerar uma nova versão portátil

Quem quiser **modificar o editor** (código Go/React) precisa do ambiente de desenvolvimento:
Git, Go 1.26+, Node.js 20+, Wails CLI v3.1.0
(`go install github.com/wailsapp/wails/v3/cmd/wails3@v3.1.0`) e Windows 10/11 com WebView2.

```powershell
git clone https://github.com/amauriliu/thebigs2editor.git
cd thebigs2editor

cd frontend
npm ci
npx tsc --noEmit
npm run build
cd ..

go vet ./internal/...
go test ./internal/... -skip 'TestBackgroundCatalogMatchesGoldenDiscovery'

wails3 build -nocolour                 # gera bin\thebigs2editor.exe
powershell -ExecutionPolicy Bypass -File .\build-portable.ps1 -Version 0.2.0
# gera dist-portable\TheBigs2Editor-v0.2.0-portable.zip
```

Edite em uma branch (`git switch -c minha-alteracao`), faça commit/push e abra um Pull Request
(ou envie direto se tiver permissão no repositório). O script `build-portable.ps1` refaz o
build Wails, monta a pasta portátil (executável + `tools_bin/` + `LEIA-ME.txt` + atalho) e
compacta o ZIP em `dist-portable/`. Os detalhes de cada parte do editor, dos testes e do
BinkVideoEditor estão nas seções abaixo.

## Estado atual (fases 1 e 2 concluídas, origens individuais, pacotes `.tb2pack`, prévias com zoom, tabelas ordenáveis, idiomas pt-BR/en/es/ja e páginas Configurações/Sobre/Ajuda/Ferramentas)

### Codec Go (`internal/codec`)

- `players.bcd` — 705 registros de 214 bytes: leitura completa com validações do Python
  (`ParseDatabase`), edição preservando bytes não editados (`ApplyPlayerEdits`) e escrita
  atômica com backup verificado (`WritePlayersAtomic`).
- `teams.bcd` — 45 registros de 476 bytes (`ParseTeams`, `ApplyTeamEdits`).
- `uniforms.bcd` — 146 registros de 145 bytes (`ParseUniforms`, `ApplyUniformEdits`).
- `rosters.bcd` — 45 blocos de 1304 B (30 MLB, 14 times atuais de `teams.bcd` por
  índice — KBO/LIDOM/LMB/LVBP — e o bloco de lendas sem time), memberships, escalações,
  trocas (`ParseRosterAssignments`, `GetTeamRoster`, `GetRosterBlock`, `RosterBlockName`,
  `RosterBlockGroup`, `ApplyRosterEdits`) e os 4 presets de escalação por bloco
  (`DH/LHP`, `DH/RHP`, `NODH/LHP`, `NODH/RHP`: `Lineup` com SP + rebatedores e
  `BattingOrder` com permutação/SP na 9ª posição NODH; `ApplyRosterPresetEdits` só altera
  os 80 B de PIDs do preset e revalida as regras; a anomalia real do bloco 42 preset 2
  é preservada até ser corrigida pelo usuário).
- `stadiums.bcd` — extração de nomes (`ParseStadiums`).
- Catálogos (`catalogs.json`) embutidos com `//go:embed`: boosts, arremessos, rótulos e
  faixas de aparência, campos espelhados e somente numéricos.
- Escrita (`bcd.go`): valida o candidato, confere o SHA-256 atual, tamanho igual, cria backup
  `.bak_editor_AAAAMMDD_HHMMSS[_N]` verificado, grava em temporário com `Sync`, renomeia
  atomicamente e confere o SHA-256 final; temporários são limpos em caso de erro.

### Serviço Wails (`internal/services`)

- `EditorService` expõe ao frontend: `Status`, `DataDir`, `SetDataDir`, `PickDataDir`,
  `Players`, `Teams`, `Uniforms`, `Rosters`, `PrimaryTeams`, `FormMeta`, `SavePlayers`,
  `SaveTeams`, `SaveUniforms`, `SaveRosterSwaps`, `SaveRosterPresets`, `BackgroundCatalog`,
  `BackgroundPreview`, `VideoPosterFrame`, `VideoPrepare`, `PickBackgroundVideo`,
  `ExportBackgroundVideo`, `SaveBackgroundImages`, `SaveBackgroundVideo`, `GameTexts`,
  `SaveGameTexts`, `ExportGameTexts`, `ImportGameTexts`, `LanguagePackages`,
  `SaveLanguagePackage`, `ActivateLanguagePackage`, `PickMonitoredFiles`,
  `AddMonitoredFiles`, `RemoveMonitoredFile`, `ClearMonitoredFiles`, `AudioCatalog`,
  `SaveAudioLabel`, `AudioReferences`, `PickAudioXMA`, `DiscardAudioPending`,
  `ClearAudioPending`, `SaveAudioBanks`, `ExportAudioWav`, `KitCatalog`, `KitArchive`,
  `KitPreview`, `PickKitPNG`, `ImportKitPNG`, `ExportKitPNG`, `KitCleanRelief`,
  `KitScheduleMipRepair`, `DiscardKitPending`, `ClearKitPending` e `SaveKits`; e os recursos
  mais recentes: `Origins`, `PickOriginDir`, `SetOriginDir`, `ClearOriginDir`,
  `ClearAllOriginDirs`, `OpenOriginFolder`, `ExportBundle`, `ExportBundleTo`,
  `PickImportBundle`, `InspectBundle`, `ValidateBundle`, `ImportBundle`, `BundleCategories`,
  `GetSettings`, `SaveSettings`, `ValidateData`, `OpenDataFolder`, `MediaTools`,
  `OpenExternalURL` e `OpenToolsBinFolder`.
- Origens individuais (`origins.go`): cada conjunto monitorado (banco de dados, textos,
  idiomas, áudio, kit/texturas 3D de `models/players`, heads, telas, fotos, sistema)
  pode vir de uma pasta própria, além da pasta coletiva do jogo. As escolhas ficam em
  `monitoredConfig.Origins[dataDir][itemID]` no mesmo JSON dos arquivos monitorados
  (`TB2_MONITORED_CONFIG`), separadas por pasta de dados. Precedência pelo caminho relativo
  mais específico (ex.: `models/players/team.tex` vence `models/players`); pastas
  personalizadas são herdadas pelos arquivos internos (indicado no `Origins()`), itens de
  arquivo procuram o arquivo homônimo dentro da pasta escolhida e itens de pasta usam a
  pasta diretamente. `SetOriginDir` valida o ID e a pasta (precisa existir e ser diretório),
  limpa o cache de origens; `ClearOriginDir`/`ClearAllOriginDirs` voltam ao padrão sem
  mexer em nenhum arquivo do jogo; `PickOriginDir`/`OpenOriginFolder` usam diálogo nativo
  e Explorer. Todos os serviços leem os arquivos pelo caminho efetivo (`s.dataPath`), de
  modo que a UI e as gravações respeitam as origens individuais ativas.
- Pacotes portáteis `.tb2pack` (`bundle.go`): ZIP com `manifest.json` (formato/versão, data,
  origem e lista de arquivos com `path`, `category`, `size`, `sha256`) + `files/<rel>`.
  Categorias: `database`, `texts`, `languages`, `audio`, `kits`, `heads`, `backgrounds` e
  `photos` (`BundleCategories` conta arquivos e bytes das origens atuais, ignorando backups).
  `ExportBundleTo` recusa salvar dentro de `game/data`; `InspectBundle` valida o manifesto
  e a presença das entradas; `ValidateBundle` confere tamanho e SHA-256 de todos os
  arquivos do ZIP e o formato conhecido de cada um (`.bcd`, `.bcs`, `.txt`, rótulos de
  áudio etc.), devolvendo `[validações, todosOK]`. `ImportBundle` exige todas as validações
  OK, importa apenas as categorias escolhidas arquivo a arquivo (para o caminho efetivo de
  cada origem), faz backup verificado ao lado do original, grava em temporário com `fsync`
  e renomeia atomicamente; conteúdo idêntico não é reescrito nem gera backup; caminhos com
  traversal e categorias desconhecidas são recusados. `PickImportBundle` usa diálogo nativo
  multiarquivo filtrando `*.tb2pack` e já inspeciona o pacote; cancelamentos devolvem valor
  zero sem erro.
- Configurações do editor (`settings.go`): `GetSettings`/`SaveSettings` persistem
  `settings.json` (`TB2_SETTINGS_CONFIG` ou pasta de configuração do usuário) com
  `startPage` (validado contra as páginas conhecidas; inválido vira `home`), `language`
  (`pt-BR`, `en`, `es` ou `ja`; padrão `pt-BR`; aliases como `pt_BR`, `EN`, `es-ES`
  são normalizados e valor desconhecido/ausente cai para `pt-BR`), `confirmDiscard`
  (padrão `true`), `confirmImport` (padrão `true`) e `showFullHash` (padrão `false`).
  Escrita atômica com verificação; arquivo corrompido devolve padrões + erro e é reparado
  ao salvar; arquivo vazio devolve padrões sem erro. Nenhuma alteração toca `game/data`.
- Ferramentas (`tools.go`): `ValidateData` (somente leitura) confere formato/tamanho/SHA-256
  de `players.bcd`, `teams.bcd`, `uniforms.bcd`, `rosters.bcd` (contra os jogadores),
  `stadiums.bcd`, textos (`globstr.bcs`, `music.txt`, `ditty.txt`), manifestos de áudio,
  `filetbl.txt` e pastas principais (avisos para pastas ausentes, erros para arquivos
  ausentes/inválidos) e lista as origens individuais ativas no caminho efetivo;
  `OpenDataFolder`/`OpenOriginFolder` abrem a pasta coletiva ou a pasta efetiva de uma
  origem no Explorer (a pasta precisa existir). `MediaTools` lista os programas externos
  de mídia encontrados (`ffmpeg.exe`, `ffprobe.exe` via `FindFFprobe`/`TB2_FFPROBE`, e
  `vgmstream-cli.exe`) com status, caminho, site oficial e link de download;
  `OpenExternalURL` valida `http`/`https` e abre o endereço no navegador padrão do sistema
  (`application.Get().Browser.OpenURL`, com fallback por sistema operacional);
  `OpenToolsBinFolder` cria (se preciso) e abre a pasta `tools_bin` local.
- Arquivos monitorados (`monitored.go`): 5 arquivos automáticos + arquivos escolhidos
  manualmente pelo usuário (diálogo nativo multi-seleção ou arrastados/colados em
  `AddMonitoredFiles`, só arquivos existentes, nunca pastas). A lista manual fica em
  `<config>\TheBigs2Editor\monitored_files.json` (override `TB2_MONITORED_CONFIG`),
  separada por pasta de dados (`dirs[dataDir]`); nomes redigidos podem ser removidos ou
  limpos sem apagar nada do disco. Arquivos ausentes aparecem com `Missing=true`/badge
  “ausente”. `PickDataDir` abre o seletor nativo de pasta e `UseDataDir` valida a escolha
  (pasta do jogo, `game\data`, subpasta `data`/`game` ou pasta mãe que contenha a pasta do
  jogo), limpa os caches em memória e grava a escolha em `game_dir.json`
  (`TB2_GAME_DIR_CONFIG` redireciona em testes), separado de `settings.json`; `SetDataDir`
  continua valendo só na sessão. Cancelar o seletor devolve `""` sem erro. Nenhuma escrita é
  feita nos arquivos monitorados.
- Elencos (`editor.go` + `rosters.go`): `Rosters` devolve os 45 blocos com nome/grupo
  (`mlb`, `extras`, `legends`) e os 4 presets de escalação; `SaveRosterPresets` grava em
  lote os presets editados (`RosterPresetEdit`: bloco/preset + `lineup` + `battingOrder`),
  com validação de vínculo dos PIDs ao elenco, regras DH/NODH/permutação/SP, backup
  verificado e rename atômico.
- Rótulos de áudio (`audio_labels.go`): banco sem manifesto (ex.: narração e locução)
  aceita rótulo editável salvo em sidecar `<game_data>/audio/audio_textos.json`
  (`{"version":1,"labels":{banco:{faixa:texto}}}`), sem tocar em `.big`, `music.txt` ou
  `ditty.txt`. `AudioEntryInfo` devolve `title` mesclado com `manifestTitle`/`customTitle`/
  `titleSource`; `SaveAudioLabel` valida banco/faixa, limpa o texto (até 200 runas) e grava
  com backup verificado (ou cria o sidecar com escrita atômica verificada); texto vazio
  remove o rótulo custom; sidecar corrompido não é sobrescrito.
- Textos do jogo (`gametext.go`, `textio.go`, `texts.go`): lê `frontend/globstr.bcs`
  (3.687 textos, `uint32 count` + chaves + offsets + strings NUL-terminadas), `audio/music.txt`
  (17 faixas com `name`/`artist`/`album`/`flags`) e `audio/ditty.txt` (16 walk-ups/PA);
  textos em Windows-1252 (`cp1252`, com os 27 caracteres especiais 0x80–0x9F), rejeitando
  caracteres fora do conjunto, NUL e quebras de linha em `music.txt`/`ditty.txt`.
  `SaveGameTexts` valida IDs duplicados/campos desconhecidos, confere o SHA-256 de cada
  arquivo contra o último carregado, só grava os arquivos com alterações e usa
  `WriteTextAtomic` (recalcula offsets/tamanho do pool, backup verificado, rename atômico);
  `ExportGameTexts`/`ImportGameTexts` trocam um `.txt` UTF-8 (seções `[globstr]`, `[music]`,
  `[ditty]`, TAB entre campos, escapes `\n`, `\t`, `\\`) e `ImportGameTexts` devolve as
  diferenças como edições pendentes; pacotes de idioma ficam em
  `<game_data>/textos_idiomas/globstr_<nome>.bcs` e `ActivateLanguagePackage` substitui
  `globstr.bcs` com backup verificado.
- Backgrounds (`backgrounds.go`, `backgrounds_image.go`, `backgrounds_video.go`):
  descoberta dos 9 grupos / 276 itens (239 texturas BCT + 37 vídeos `.bik`, idêntica ao
  `golden/backgrounds_discovery.json`), prévia PNG com `RGBAForDisplay` e redimensionamento
  Lanczos3, importação de PNG/JPG/GIF/BMP com redimensionamento para as dimensões originais,
  `RGBAForStorage` seguindo a convenção de alfa da textura, validação do candidato e escrita
  atômica própria (`codec.WriteFileAtomic`, que aceita mudança de tamanho de `.tex`/`.big`),
  cópia de `.bik` com assinatura Bink validada e backup verificado. Rotas HTTP
  `/api/backgrounds/preview`, `/video/frame`, `/video/prepare` e `/video/stream` (MP4 em cache
  via ffmpeg com Range/`http.ServeContent`) envolvem o `AssetFileServerFS`; `.bik` nunca é
  enviado a `<video>`. `TB2_FFMPEG` ou `ffmpeg.exe` em `tools_bin`/PATH; cache em
  `TB2_BACKGROUND_CACHE` ou cache do usuário.
- Áudio (`audio.go` no codec; `audio.go` no serviço): lê os 6 bancos `.big` de
  `game/data/audio` (`music`, `ditties`, `annoname`, `paname`, `announce`, `pa`; magic
  `0x01020304`, header de 24 B, entradas `.xma` cruas, `fmt=2048`, `mips=0`, `riff=0`),
  títulos de música/walk-up via `music.txt`/`ditty.txt` (`MusicManifest.Lookup`,
  `DittyManifest.Lookup`) e o mapeamento de eventos de `scenegraph.txt`/`emitters.txt`
  (`ParseNamedBlocks`: 1.411 blocos/13.128 propriedades e 50 blocos/640 propriedades).
  `AudioArchive.BuildWithReplacements` reutiliza o container (`start_alignment` 2048,
  `alignment` dos gaps) e reproduz byte a byte os 6 bancos reais sem alterações e o
  `build_with_replacements` do Python com substituições; única divergência conhecida: faixas
  novas (inexistentes) são acrescentadas em ordem alfabética no Go e na ordem de inserção do
  dict no Python — a UI só substitui faixas existentes. `WrapXMAWav` monta o WAV de prévia
  (fmt de 32 B, tag `0x0165`, `subframe=0`, máscara mono `0x4`/estéreo `0x3`, padding RIFF
  ímpar); entradas RIFF passam direto; `WavInfo`/`WavIsUsable` validam o PCM decodificado.
  `AudioCatalog` devolve bancos, contagens de eventos, avisos e ferramentas; `PickAudioXMA`
  só aceita `.xma` cru (≥ 2.048 B, não-RIFF), guarda a pendência em memória e apenas avisa
  (sem bloquear) quando o tamanho não é múltiplo de 2.048; `SaveAudioBanks` grava só os
  bancos com pendências após conferir o SHA-256 do banco contra o último catálogo (backup
  verificado + rename atômico), `DiscardAudioPending`/`ClearAudioPending` descartam sem
  gravar. `AudioReferences` procura o termo (case-insensitive) nos valores das propriedades
  de `scenegraph`/`emitters`. Prévia/exportação WAV (PCM 16-bit 48 kHz) usa `vgmstream-cli`
  (`TB2_VGMSTREAM`/`TB2_VGMSTREAM_CLI`, `tools_bin`, PATH) com fallback `ffmpeg`
  (candidatos de canais `[default, 2, 1]`, ou `[0]` para RIFF), com cache em
  `TB2_AUDIO_CACHE` ou `%LOCALAPPDATA%\TheBigs2Editor\audio\audio-<chave>.wav`; a rota HTTP
  `/api/audio/preview?bank=<chave>&entry=<nome>` (GET/HEAD) devolve o WAV inline (400 sem
  parâmetros, 404 banco/faixa inexistente, 503 sem ferramentas, 500 erro de decode).
- Kits em campo (`kits.go`, `relief.go` no codec): porta do fluxo de `team_editor.py` para
  `models/players/<ref>.tex` (catálogo de 45 times/146 uniformes e 16 notas de camada,
  `KitCatalog`/`KitArchive`/`KitPreview`). `PickKitPNG`/`ImportKitPNG` aceitam qualquer
  imagem suportada, exigem `ReplacementSafety`, perguntam antes de redimensionar (Lanczos3)
  e gravam o RGBA cru do PNG (sem `RGBAForStorage`) em memória; trocar `generic_shirt_cm`
  ou `generic_cap_cm` limpa automaticamente o relevo antigo das camadas pareadas
  (`_sm`/`_nm`) via `codec.CleanSpecularRelief` (porte validado de `relief.py` contra
  `golden/relief.json`); `KitCleanRelief` e `KitScheduleMipRepair` (9 camadas de marca)
  só preparam pendências. `SaveKits` confere o SHA-256 de cada `.tex`, codifica com
  `BuildWithReplacementsAndMips` (cadeia de mips reconstruída) e repara mipmaps das camadas
  de marca a partir do backup `.bak_editor_*` compatível mais antigo
  (`RebuildMipsFromReference`), tudo com backup verificado e rename atômico; erros de reparo
  sem backup compatível são reportados sem corromper o arquivo. `ExportKitPNG` usa diálogo
  nativo e recusa sobrescrever a origem ou arquivos protegidos; prévia PNG via rota HTTP
  `GET/HEAD /api/kits/preview?rel=...&entry=...&w=...` (400/404/405), nunca RGBA por JSON.
- Localização de `game/data`, em ordem: pasta escolhida na sessão, variável `TB2_GAME_DATA`,
  pasta lembrada em `%APPDATA%\TheBigs2Editor\game_dir.json` (`TB2_GAME_DIR_CONFIG` em
  testes; ignorada se não existir ou não contiver mais o jogo) e, por fim, busca a partir do
  executável / diretório atual subindo até 8 níveis (`game/data` ou `database/players.bcd`).
- Guarda do jogo (`game.go`): antes de gravar, verifica `thebigs2.exe` via `tasklist`; se o
  jogo estiver aberto a gravação é bloqueada; se não for possível verificar, também recusa.
- Serialização de gravações com mutex.

### Frontend (`frontend/`)

- React 18 + TypeScript + Vite 8 + Tailwind CSS 4 (`@tailwindcss/vite`).
- Layout escuro com navegação lateral, estado da guarda do jogo, toasts e recarregamento.
- **Abertura amigável**: quando os dados do jogo não são encontrados, `WelcomePage` explica a
  situação em linguagem simples, oferece **Escolher a pasta do jogo…** (`PickDataDir`), dicas
  para localizar o jogo (Steam, pasta `game` etc.) e avisos de que nada é alterado; cancelar,
  escolher a pasta errada ou falhar mostram uma nota clara sem jargão. Em cada uma das 15
  telas, `PageGuide` (`PAGE_GUIDES`) responde **Onde estou?**, **O que posso fazer aqui?** e
  **O que acontece depois que eu clico?**.
- **Início**: visão geral, arquivos monitorados automáticos + manuais (tamanho + SHA-256,
  botões “Acompanhar outros arquivos…”, “Remover” e “Limpar adicionados”, badge “ausente”
  para arquivo removido do disco), escolha/troca da pasta do jogo com persistência
  (`PickDataDir`/`UseDataDir`) e status da guarda.
  A tabela de arquivos monitorados ordena/filtra por coluna (Arquivo, Origem, Tamanho,
  SHA-256) pelo cabeçalho em duas linhas. Abaixo dela, o painel **Origens individuais por
  conjunto de dados** (`OriginsPanel`): lista todas as origens agrupadas (Banco de dados,
  Textos, Idiomas, Áudio, Kits/models, Heads, Telas, Fotos, Sistema), com busca e alternância
  “Mostrar todas / Somente personalizadas”; mostra caminho efetivo, padrão, rel, hash,
  tamanho e selos `pasta individual`, `herdada da origem personalizada`, `pasta coletiva`
  ou `ausente`, com ações “Usar pasta individual…” (`PickOriginDir`), “Usar padrão”
  (`ClearOriginDir`), “Abrir pasta” (`OpenOriginFolder`), “Pasta coletiva” (`OpenDataFolder`)
  e “Limpar todas as origens” (`ClearAllOriginDirs`) — nenhuma ação move/apaga arquivos.
- **Jogadores**: lista dos 705 jogadores com busca, filtros por time/posição e filtro por
  coluna no cabeçalho (Vaga, Nome, Time, Posição, Índice/PID, atributos etc.); editor com
  abas Básico (nome, sobrenome, número, tom de pele, posição, papel, rebatida, arremesso,
  power-up), Habilidades, Arremessos, Aparência (chips “Todos” + categorias na primeira
  linha filtrando os campos, sincronizados com a busca; catálogos ou faixa numérica;
  espelhamento `turtleneck` ↔ `shin_guard` no cliente) e **Zonas** (`HotColdZones`): grade
  3×3 de zonas quente/fria de rebatida e de arremesso. Essas zonas **não existem no save** —
  são derivadas/estimadas dos atributos (rebatida: Força/Contato/Velocidade; arremesso:
  avaliações de arremesso e papel) e a legenda deixa isso explícito. A troca de jogador com
  rascunho pendente respeita a configuração `confirmDiscard`.
- **Times**: lista dos 45 times com busca/filtros de liga e divisão, ordenação/filtro por
  coluna no cabeçalho; edição de cidade, nome, abreviações, liga, divisão e exibição
  somente leitura dos 40 índices de cor; descarte de rascunho pendente respeita
  `confirmDiscard`.
- **Elencos**: os 45 blocos agrupados em “MLB — 30 times”, “Extras e outras ligas —
  14 times” e “Lendas / sem time atual — 1 elenco”, com nome do time, vagas
  ativas/extras, busca por nome/número/PID/vaga e **filtro de time na barra lateral**:
  campo de pesquisa por time/bloco/grupo + caixa suspensa (`select`) com os 45 times;
  a tabela do elenco ordena/filtra por coluna (Vaga, Jogador, Índice/PID, Força · Contato ·
  Luva · Braço · Velocidade, Ações) e as setas percorrem exatamente os resultados
  filtrados. Abertura do jogador no editor; agendamento e gravação de trocas (trade)
  restritos aos blocos MLB. Botão “Escalações” abre o painel “Escalações padrão do bloco”
  com as 4 abas de preset (SP + rebatedores, ordem de rebatida 1..9 no DH ou 1..8 + 9ª
  fixa SP no NODH, opções restritas aos titulares, aviso âmbar para anomalias como o
  rebatedor ausente do bloco 42 NODH/LHP, “Restaurar preset”, “Descartar todas” e “Salvar
  escalações (N)” com confirmação/backup). **Arrastar e soltar** nas escalações: cada
  rebatedor da ordem tem uma alça (`⠿ draggable`) para reordenar a ordem de rebatida, e
  cada titular da escalação pode ser arrastado para trocar de vaga (incluindo o SP); a
  ordem de rebatida e o 9º slot sem DH são re-sincronizados, com realce do alvo e opacidade
  na origem. “Restaurar preset”/“Descartar todas” respeitam `confirmDiscard`.
- **Uniformes**: lista dos 146 uniformes com busca/filtro por time (nome do time ao lado
  do índice no filtro e na lista; `índice / 4`), ordenação/filtro por coluna no cabeçalho;
  edição de tipo, textura, referência, estilo, 6 cores e 12 valores de `pattern_data`;
  descarte de rascunho pendente respeita `confirmDiscard`.
- **Telas e vídeos**: abas separadas “Imagens” (grupos de texturas) e “Vídeos” (9 grupos:
  título, menu, loading, tutorial, legal, desafios, créditos, mmback e vídeos), busca e
  grade lazy com miniaturas PNG (IntersectionObserver); prévia de imagem em
  `ZoomablePreview` (xadrez de transparência, arrastar, roda para zoom, botões ±/reset,
  redimensionar a caixa pela alça inferior e tela cheia com Esc), troca de imagem com
  confirmação de redimensionamento, vídeos `.bik` com
  capa via ffmpeg e player MP4 streaming (Range), pendências por item/arquivo, Restaurar,
  Exportar e Salvar Tudo/Salvar grupo com confirmação e backup verificado.
- **Heads 3D e fotos** (`heads.go`, `photos.go`, `export_file.go`, `HeadsPage.tsx`):
  - Catálogo de heads a partir de `filetbl.txt` + `players.bcd` + pasta `heads/` (pares
    `.big`/`.tex`, vínculo jogador ↔ PID/head), prévia PNG de qualquer entrada `.tex`
    (padrão `cm`, incluindo níveis fmt 0/fmt 2), auto-localização/seleção do head ao clicar
    no jogador, importação de PNG/JPG com redimensionamento Lanczos opcional e gravação
    imediata via `SaveHeadTexture` (guarda do jogo, hash esperado, backup verificado, rename
    atômico), exportação PNG para fora do jogo.
  - Importação de head regenera o nível 0 **e toda a cadeia de mips 1024×1024** a partir da
    imagem nova, sem herdar mips antigos do doador. O layout stock de 720.896 B (payload)
    foi validado nos 747 `.tex` do backup: fmt 2 tiled (`TiledOffset`/`bpc` de 8 B) em
    L4..L8 e fmt 0 com linhas espaçadas por pitch 256 B (L8 pitch 8), L1..L3 contíguos e
    L4..L8 em três regiões de 8.192 B, padding sempre zerado. Formatos/dimensões sintéticas
    e `keepMips`/`keep_mips` preservam o comportamento legado (alinhamento 4096 B) e os
    vetores dourados.
  - “Trocas pendentes” de heads geram apenas instruções manuais (`HeadSwapInstructions`,
    `ExportHeadSwapInstructions`) — o editor não grava `players.bcd` nesse fluxo.
  - Fotos em `photos.big`: catálogo/prévia PNG, importação de PNG exigindo 256×256 (aviso
    quando o alpha é todo 255), exportação/restauração/limpeza, pendências por PID no
    frontend e gravação em lote via `SavePhotos` com backup verificado e rename atômico.
    RGBA nunca trafega por JSON: prévias usam rotas HTTP (`/api/heads/...`,
    `/api/photos/...`) ou data URL apenas nos fluxos de importação/exportação.
- **Textos do jogo** (`TextsPage.tsx`): abas Globais (3.687 textos, busca sem acento por ID
  ou conteúdo, lista virtualizada, editor com Aplicar/Restaurar), Músicas de Menu (17 faixas:
  nome, artista, álbum) e Walk-ups/PA (16 textos); pendências por aba, Descartar, “Salvar
  tudo (com backup)” com confirmação, Exportar/Importar `.txt` e seção de idioma ativo
  (salvar `globstr.bcs` atual como pacote, com confirmação de sobrescrita, e ativar pacote
  com backup verificado; bloqueado enquanto houver pendências).
- **Áudio** (`AudioPage.tsx`): abas dos 6 bancos (rótulo, contagem de faixas, tamanho e badge
  de pendências) + “Mapeamento de Eventos”; busca sem acento por arquivo, título ou tipo com
  lista virtualizada (Arquivo, Texto no jogo, Tamanho, Tipo e indicador de pendência). No
  painel da faixa, o campo “Texto no jogo (rótulo)” permite editar o título de exibição
  (inclusive em bancos sem manifesto, salvo no sidecar `audio_textos.json`) com “Salvar
  rótulo”/Enter ou “Restaurar” para voltar ao manifesto. Também exibe tamanho, tipo (`Song`/`Sting/Loop`/`Walk-up/PA`/`Clip XMA`), taxa, canais e
  duração; `▶ Ouvir` reproduz o WAV temporário da rota HTTP em `<audio>` com Pausar/Retomar/
  Parar e mensagem de erro amigável; Exportar WAV, Importar `.xma` (aviso âmbar quando o
  tamanho não é múltiplo de 2.048), Descartar pendência/todas com confirmação e “Onde toca?”
  (`AudioReferences` do nome da faixa). “Mapeamento de Eventos” busca em `scenegraph`/
  `emitters` e lista origem/objeto/propriedade/valor. “Salvar Tudo (com backup)” confirma
  listando os bancos/faixas, grava somente os bancos pendentes e mostra os backups gerados.
  Nenhum byte de áudio trafega por JSON.
- **Kits em campo** (`KitsPage.tsx`): seleção de time (45, incluindo times sem uniformes)
  e uniforme (4/team, indica arquivo ausente), lista de camadas com nota, dimensões/formato,
  busca sem acento, marcação de troca pendente (`*`/Pendente) e reparo agendado (`↻`/Reparo),
  prévia PNG via `/api/kits/preview` em `ZoomablePreview` (arrastar, zoom por roda/botões,
  redimensionar a caixa, tela cheia com Esc, xadrez de transparência); painel da camada com
  Exportar PNG (diálogo nativo), Importar PNG (pergunta “Redimensionar?” quando o tamanho
  difere, confirmando Lanczos3), “Limpar relevo antigo deste uniforme”, “Reparar arte à
  distância deste uniforme”, “Descartar pendência desta camada” e “Descartar pendências”
  (com confirmação); barra de pendências por uniforme e “Salvar Tudo (com backup)” que
  confirma listando cada camada, reenvia os SHA-256 atuais e mostra backups/relatório.
- **Catálogos**: visualização de posições, papéis, mãos, arremessos, power-ups, campos de
  aparência (chips de categoria na primeira linha + busca + cabeçalho ordenável/filtrável
  por coluna em Campo, Rótulo, Aba, Faixa e Catálogo/opções), espelhados e somente numéricos.
  A página continua somente leitura (não usa seleção de linha nem o hook de setas).
- **Cabeçalhos ordenáveis/filtráveis** (`components/table.tsx`): `useTableControls` +
  `TableHeader` aplicam ordenação (clique no título alterna asc/desc, indicador ▲/▼/↕) e
  filtro por coluna (segunda linha de inputs; tokens sem acento/caixa, todos precisam bater)
  nas tabelas de Jogadores, Times, Uniformes, Elencos, Catálogos (campos de aparência) e
  arquivos monitorados do Início. “Limpar colunas (N)” limpa os filtros ativos.
- **Prévias com zoom/arraste/tela cheia** (`components/Preview.tsx`): `ZoomablePreview`
  usada em Kits, Heads (texturas e detalhe de foto) e Telas/vídeos: roda do mouse para zoom
  contínuo em torno do cursor, arrastar para mover a imagem ampliada, clique duplo alterna
  100% ↔ 200%, botões −/+/reset, expandir/recolher a caixa, alça inferior para redimensionar
  a altura e botão de tela cheia (portal; Esc fecha). Falhas de carregamento mostram
  `failedText`/`onError` e a imagem nunca trafega por JSON (sempre HTTP `/api/...`).
- **Navegação por setas** (`frontend/src/hooks/useListKeys.ts`): hook `useListKeys` global
  que move a seleção com ↑/↓, PageUp/PageDown, Home e End em todas as listas com seleção
  (Jogadores, Times, Uniformes, Elencos, Heads/fotos, Áudio, Textos, Telas e vídeos, Kits),
  usando apenas os itens visíveis/filtrados (a seleção acompanha as setas) e rolando o item
  ativo para dentro da área visível (`scrollIntoView`/`scrollToIndex`, com `block/inline:
  nearest`). Eventos com Alt/Ctrl/Meta são ignorados; campos `select`/`textarea`/número/
  editáveis mantêm o comportamento nativo. Em campos de busca/filtro em texto (inclusive os
  inputs de filtro por coluna, por `placeholder` ou `data-list-nav`), ↑/↓/PageUp/PageDown
  continuam navegando a lista enquanto se digita.
- **Configurações, Sobre, Ajuda e Ferramentas** (`SettingsPage.tsx`, `AboutPage.tsx`,
  `HelpPage.tsx`, `ToolsPage.tsx`): Configurações edita/salva `GetSettings`/`SaveSettings`
  (idioma da interface, página inicial, `confirmDiscard`, `confirmImport`, `showFullHash`;
  o `App` aplica o idioma via `setLanguage` e os sinalizadores globais
  `setConfirmDiscard`/`setShowFullHash` e passa `confirmDiscard` às
  páginas com rascunho, enquanto `shortHash` exibe 16 caracteres ou o SHA-256 completo);
  o `App` carrega `GetSettings` no boot e aplica `StartPage` uma vez. Sobre descreve o
  editor, codec, gravação segura, recursos e limites conhecidos; Ajuda traz o guia de uso,
  origens, prévias, tabelas, pacotes e atalhos; Ferramentas executa `ValidateData` (tabela
  Item/Status/Detalhe/Tamanho), abre a pasta coletiva (`OpenDataFolder`), exporta pacotes
  escolhendo categorias (`ExportBundle`), escolhe/inspeciona/valida/importa `.tb2pack`
  (`PickImportBundle` → `ValidateBundle` → confirmação opcional → `ImportBundle`), mostra
  erros de validação sem importar e recarrega os dados após importar. O card “Programas de
  mídia (ver e ouvir)” lista FFmpeg, FFprobe e vgmstream-cli com badge Disponível/Ausente,
  explicação do que cada um faz, caminho encontrado e os botões “Abrir site ↗” e
  “Baixar ↗” (abrem o link no navegador padrão, fora da janela do editor), além de
  “Atualizar” e “Abrir pasta tools_bin”.
- **Idiomas da interface** (`frontend/src/i18n.ts`, `frontend/src/i18n/{en,es,ja}.json`):
  seletor “Idioma” no rodapé da barra lateral e card “Idioma do editor” em Configurações
  com Português (Brasil), English, Español e 日本語 (os mesmos do editor Python). A troca
  é aplicada na hora (inclusive no próprio seletor) e persistida em `settings.json`
  (`language`); o `App` carrega `GetSettings` no boot e aplica o idioma antes de navegar.
  O texto-fonte da interface continua em pt-BR; a tradução atua na apresentação (nós de
  texto e atributos `title`/`placeholder`/`aria-label`/`alt`) por um `MutationObserver`
  que preserva o texto original por nó, então o React pode re-renderizar à vontade e a
  troca de idioma pode ser repetida sem recarregar a página. Além de correspondências
  exatas, padrões com `{0}`, `{1}`... traduzem mensagens montadas com template literals e
  mensagens formatadas pelo Go (`%s`/`%d`/`%v` viram placeholders), traduzindo também os
  argumentos aninhados (ex.: erro do backend dentro de “Não foi possível …: {0}”); o
  casamento de padrões usa partes literais com programação O(k·n) e semântica gulosa
  equivalente à dos grupos, sem regex de backtracking (evita travar em textos longos, como
  títulos com listas de opções de catálogo); `window.confirm`, `window.prompt` e
  `window.alert` são envolvidos para traduzir o texto dos diálogos nativos. Nenhum dado do
  jogo é lido ou alterado por essa camada.
- Bindings gerados por `wails3 generate bindings -clean=true -ts -i` (rodar após mudar
  métodos ou modelos do serviço).

### Testes

- `internal/codec/golden_test.go`: testes diferenciais contra o JSON dourado do Python.
- `internal/codec/heads_golden_test.go`: heads `.tex` (parse, load, decode, encode, repack,
  save) contra `golden/heads.json`.
- `internal/codec/heads_stock_test.go`: cadeia stock 1024×1024 (fmt 2 e fmt 0): layout,
  padding zerado, hash igual ao oráculo Python de `encode_head_bct` e mips L1..L8 coerentes
  com o downsample box do novo RGBA; `SaveHeadTexture` em cópias temporárias de
  `head05dd.tex`/`head0000.tex` com backup e preservação das demais entradas.
- `internal/codec/photos_golden_test.go`: fotos contra `golden/photos.json`.
- `internal/codec/bink.go`: validação de assinatura Bink.
- `internal/services/editor_test.go`: lê o corpus dourado, copia para diretório temporário e
  exercita o serviço completo (Status, Players, Teams, Uniforms, Rosters, PrimaryTeams,
  FormMeta, SavePlayers, SaveTeams, SaveUniforms, SaveRosterSwaps) comparando SHA-256 e
  conteúdo do backup com o esperado; valida também rejeição de edição inválida sem tocar no
  arquivo.
- `internal/services/heads_test.go` e `photos_test.go`: catálogo/prévia/serviço HTTP de
  heads e fotos, importação/exportação, backup verificado, resize e lote de fotos.
- `internal/codec/gametext_test.go`, `gametext_golden_test.go` e `internal/services/texts_test.go`:
  round-trip de `globstr.bcs`/`music.txt`/`ditty.txt`, validações Windows-1252/NUL/linhas,
  exportação/importação `.txt` e diffs, comparação com `golden/gametext.json`, gravação
  atômica em lote com backups byte-idênticos, guarda de hash desatualizado e pacotes de
  idioma (salvar, sobrescrever, listar e ativar com backup).
- Validação de desenvolvimento no oráculo Python (27 testes de `test_heads_tex.py`, não
  incluído neste repositório): cadeia stock 1024×1024 e garantia de que `save_head_texture`
  não usa mais `keep_mips`.
- `internal/services/backgrounds_test.go`: descoberta comparada byte a byte com
  `golden/backgrounds_discovery.json`, prévias PNG (alfa de exibição/opaco), gravação de imagens
  em `t.TempDir()` com backup/SHA-256 e preservação das demais entradas, redimensionamento,
  convenção de alfa de `blue.bct`, recusa de entradas inválidas sem tocar no arquivo, gravação
  atômica de `.bik` com backup e fluxo HTTP de capa/transcodificação/stream Range com ffmpeg.
- Os testes de gravação usam somente diretório temporário (`t.TempDir()`); os dados reais do
  jogo não são modificados.
- `internal/codec/audio_golden_test.go`: bancos sintéticos de `golden/data/audio/banks/` (parse,
  `WrapXMAWav`, `WavInfo`/`WavIsUsable`, rebuild com substituição e adição comparado ao
  `golden/audio.json`, rejeição de malformados, `ParseScenegraph`/`ParseEmitters`/
  `FindAudioReferences`) e metadados dos 6 bancos reais (`golden/audio_real.json`, só leitura,
  via `TB2_AUDIO_DIR`).
- `internal/services/audio_test.go`: catálogo de bancos sintéticos, pendências/descarte/
  `SaveAudioBanks` com backup verificado e hash esperado, rejeições e avisos de importação,
  hash desatualizado, referências de eventos e rota HTTP `/api/audio/preview`.
- `internal/services/editor_extras_test.go`: `TestServiceAudioLabels` (rótulos editáveis em
  sidecar via `SaveAudioLabel`, prioridade custom sobre manifesto, criação/remoção/
  restauração, validação de banco/faixa, sidecar corrompido preservado),
  `TestServiceMonitoredFiles` (arquivos monitorados manuais: adicionar/remover/limpar,
  persistência por pasta do jogo, arquivo ausente com `Missing=true`, rejeição de
  pastas/caminhos inexistentes, nenhuma escrita nos arquivos monitorados) e
  `TestServiceSaveRosterPresets` (`SaveRosterPresets` com backup/rename atômico e
  rejeições).
- `internal/services/features_test.go`: `TestOriginsIndividualOverridePrecedenceAndClear`
  (origens individuais, precedência pelo rel mais específico, herança, invalidação do cache
  de origens, limpeza individual/total, validações e arquivos do jogo intactos),
  `TestBundleExportInspectValidateAndImport` e `TestBundleCategoriesOriginsAndSubsetImport`
  (round-trip de `.tb2pack` em `t.TempDir()`, manifesto, validação de todos os arquivos,
  importação parcial, backup verificado/idempotência, categorias com origem individual e
  recusa de destino dentro de `game/data`), `TestBundleRejectsTamperedHashInvalidFormatAndTraversal`
  (hash adulterado, `.bcd` com formato inválido, path traversal, categoria desconhecida,
  entrada ausente e formato/versão inválidos, sempre sem alterar os arquivos),
  `TestSettingsDefaultsPersistAndValidation` (padrões, persistência em `settings.json`,
  `startPage` inválido → `home`, idioma aliases/normalização e desconhecido/ausente →
  `pt-BR`, JSON corrompido/vazio) e `TestValidateDataAndTools`
  (itens ok/aviso/erro em cópia temporária, origens individuais ativas na validação, erros
  seguros de abertura de pasta). Os testes usam `TB2_MONITORED_CONFIG`/`TB2_SETTINGS_CONFIG`
  temporários e nunca tocam nos dados reais.
- `internal/codec/rosters_presets_test.go`: os 45 blocos/presets de `rosters.bcd` contra o
  golden (incluindo a anomalia real do bloco 42) e `ApplyRosterPresetEdits`.
- `internal/codec/relief_test.go`: filtros Pillow (Gaussian/Box/Rank/Median/Nearest) e 8 casos
  de kit/specular/normal map comparados byte a byte com `golden/relief.json`
  (`golden/data/relief/*`), gerado por `golden/gen_relief_golden.py`.
- `internal/services/kits_test.go`: catálogo (45 times/146 uniformes), arquivo `.tex` real
  (`golden/data/models/players/cle_a.tex`/`cle_h.tex`), prévia HTTP (200/400/404/405),
  importação com limpeza automática de relevo idêntica a `CleanSpecularRelief`, descarte/
  reimportação, hash divergente sem gravar, save byte-idêntico a
  `BuildWithReplacementsAndMips` direto com backup e mips localizáveis, reparo das 9 camadas
  a partir do backup (2 backups após reparo), erro sem backup sem alterar arquivos, resize
  Lanczos e entradas inválidas.
- Observação: `TestBackgroundCatalogMatchesGoldenDiscovery` (fora do escopo de heads/fotos)
  falha no baseline ao comparar `golden/backgrounds_discovery.json` com os dados reais atuais,
  pois `frontend/mainmenu.tex` (`thebigs2.bct`) está com 504.864 B e o golden registra
  494.903 B; os demais testes de `./internal/codec` e de heads/fotos em `./internal/services`
  passam.

## Como compilar e testar

Pré-requisitos (versões usadas no desenvolvimento):

- Go 1.26+ (testado com Go 1.27.5).
- Wails CLI v3.1.0 (`go install github.com/wailsapp/wails/v3/cmd/wails3@v3.1.0`) no PATH.
- Node.js 20+ e npm (testado com Node 26).
- Windows 10/11 com WebView2 para executar a janela.

```powershell
# Na raiz do projeto
gofmt -l internal          # deve ficar vazio
go vet ./internal/...
go test ./internal/... -skip 'TestBackgroundCatalogMatchesGoldenDiscovery'
# Sem o corpus dourado, os testes que dependem dele são ignorados automaticamente.
# Com o corpus local (golden/), todos rodam; só o caso acima é pulado pelo baseline conhecido.

# Frontend isolado
cd frontend
npm ci                     # ou npm install
npx tsc --noEmit
npm run build

# Bindings (após mudar métodos/modelos do serviço)
cd ..
wails3 generate bindings -clean=true -ts -i

# Build completo Wails (frontend + bindings + Go)
wails3 build -nocolour
# saída: bin\thebigs2editor.exe
```

Para executar, coloque o executável na pasta do jogo (ou em subpasta) ou defina
`TB2_GAME_DATA` apontando para o diretório `game\data`. Os programas de mídia opcionais
são procurados em `tools_bin` ao lado do executável, `_internal/tools_bin`, diretórios
pais (até 8 níveis, inclusive `TheBigs2Editor/tools_bin`), no PATH e nas variáveis
`TB2_FFMPEG`, `TB2_FFPROBE`, `TB2_VGMSTREAM`/`TB2_VGMSTREAM_CLI`.

## Programas de mídia (`tools_bin`)

O editor não embute decodificadores de mídia: ele chama programas externos opcionais e,
sem eles, continua abrindo normalmente (apenas as prévias de `.bik` e a decodificação de
áudio ficam indisponíveis).

| Programa | Para que serve | Site oficial | Baixar (Windows) |
| --- | --- | --- | --- |
| `ffmpeg.exe` | Converte vídeos Bink (`.bik`) em MP4 H.264/AAC para a prévia e extrai quadros de capa; serve de alternativa para decodificar áudio em WAV. | https://ffmpeg.org/ | https://www.gyan.dev/ffmpeg/builds/ffmpeg-release-essentials.zip |
| `ffprobe.exe` | Inspeciona vídeos e áudios e mostra duração, codecs, resolução e taxa de bits; utilitário da suíte FFmpeg para diagnóstico dos arquivos de mídia. | https://ffmpeg.org/ffprobe.html | https://www.gyan.dev/ffmpeg/builds/ffmpeg-release-essentials.zip |
| `vgmstream-cli.exe` | Decodifica os bancos de áudio do jogo (XMA e outros formatos) em WAV para as prévias e exportação da página Áudio. | https://github.com/vgmstream/vgmstream | https://github.com/vgmstream/vgmstream/releases/latest/download/vgmstream-win64.zip |

Na página **Ferramentas**, o card “Programas de mídia (ver e ouvir)” mostra o status
(Disponível/Ausente), o caminho encontrado, a explicação de cada programa e os botões
**Abrir site ↗** e **Baixar ↗**, que abrem o endereço no navegador padrão do sistema (fora
da janela do editor), além de **Atualizar** e **Abrir pasta tools_bin**.

O pacote publicável já inclui `tools_bin/` com:

- **FFmpeg/FFprobe** `n9.1-60-g6e8d120833` — build compartilhado **LGPL v3** do projeto
  FFmpeg-Builds (BtbN): `ffmpeg.exe`, `ffprobe.exe` e as DLLs `avcodec-63`, `avdevice-63`,
  `avfilter-12`, `avformat-63`, `avutil-61`, `swresample-7` e `swscale-10`. É um build sem
  componentes GPL; a codificação H.264 usa `libopenh264` (Constrained Baseline), detectado
  automaticamente por `pickVideoEncoder`. Os builds estáticos antigos (`ffmpeg.exe` e
  `ffprobe.exe` de ~105 MB) ficavam acima do limite de 100 MiB por arquivo do GitHub e
  foram substituídos por esse build compartilhado (maior arquivo: `avcodec-63.dll`, ~92 MiB).
- **vgmstream-cli** `r2117` (release oficial `vgmstream-win64.zip`) com suas DLLs de
  decodificação; licença ISC.
- `THIRD_PARTY_NOTICES.md` e `licenses/` com versões, origem, links de código-fonte e os
  textos das licenças.

Os binários são localizados automaticamente em `tools_bin`; para substituí-los por builds
mais novos, mantenha as DLLs ao lado dos executáveis (o pacote estático “essentials” do
Gyan, com `libx264`, também funciona). O editor não modifica nem redistribui os programas
além de chamá-los por linha de comando.

### Criação de novos vídeos Bink (`tools_bin/bink`)

Além de ver e ouvir mídia, o pacote inclui o **BinkVideoEditor** para **criar novos vídeos
`.bik`** do jogo (abertura/`intro.bik` ou outros vídeos em `data\misc`), com **1280x720
(16:9 nativo, sem barras pretas)**, **fps 30000/1001 (~29,97)** e **Bink Audio 1.1 DCT
48 kHz estéreo** (`AudioFlags=0x7000`), compatíveis com o decoder Bink antigo do jogo
(2009):

- `tools_bin/bink/RADTools/` — **RAD Video Tools 2026.12** (`radvideo64.exe` + player
  `binkplay.exe` + utilitários; instalador original incluído, não é preciso instalar).
- `tools_bin/bink/MANUAL-BINK-INTRO.md` — manual completo do processo validado: contexto
  técnico, cabeçalho BIK, pipeline (`FFmpeg → RAD binkc`), switches do RAD, validação,
  checklist, diagnóstico de problemas, hashes de referência e tempos de encode.
- `tools_bin/bink/bink-intro.ps1` — script PowerShell que automatiza o pipeline:
  gera o intermediário H.264 1280x720 com o FFmpeg, codifica com `radvideo64.exe binkc`
  (`/Bink1Old /BinkAudio11Deprecated /DataRate1720000 /SoundCompress4
  /OutputSndRate48000 /Overwrite /AutoClose`), valida cabeçalho, `ffprobe` e enquadramento
  (`cropdetect`/`bbox` = `1280:720:0:0`) e, com `-InstallPath`, instala no jogo fazendo
  backup `.bak` do arquivo atual. Suporta `-TestSeconds 10` para um teste rápido.
- `tools_bin/bink/README.md` — visão geral, exemplos de uso, parâmetros e links.

O FFmpeg usado é o do próprio `tools_bin` (LGPL compartilhado, com `libopenh264`); o
script usa `libx264 -preset fast -crf 8` se encontrar um FFmpeg GPL e, nesse caso, aceita
um build GPL colocado em `tools_bin/bink/ffmpeg/` (pasta ignorada pelo Git). Os dois
executáveis GPL estáticos do pacote original (`ffmpeg.exe` e `ffprobe.exe` de ~165 MB cada)
não são versionados por excederem o limite de 100 MiB por arquivo do GitHub; links oficiais
de download (FFmpeg BtbN/Gyan e RAD) estão em `tools_bin/bink/README.md`. A variante com o
FFmpeg LGPL (libopenh264) foi validada em 26/12/2026 com um clipe sintético de 4 s:
`BIKi` 1280x720 30000/1001, `binkvideo` + `binkaudio_dct` 48 kHz estéreo,
`AudioFlags=0x7000`, sem barras. O encode completo no RAD leva ~16 min e pede ~1 GB livre
em `%TEMP%\bik_intro`.

> **Licença do RAD Video Tools:** é um programa proprietário/freeware da RAD Game Tools
> (Epic Games), incluído sem modificação a partir do instalador oficial 2026.12. O uso e
> eventual redistribuição seguem os termos da RAD (https://www.radgametools.com/); se não
> for permitido redistribuir, remova `tools_bin/bink/RADTools/*.exe` e baixe pelo link
> oficial. O FFmpeg GPL opcional não é incluído.

## Corpus dourado

> **Publicação no GitHub:** o corpus dourado não é incluído neste repositório, pois
> `golden/data/` contém arquivos extraídos do jogo e os JSONs derivados; o `.gitignore`
> ignora tudo em `golden/` exceto `golden/README.md`. Sem o corpus, os testes que dependem
> dele são ignorados via `t.Skip` (o restante continua rodando). Para a validação
> diferencial completa, copie/regere o corpus localmente conforme `golden/README.md` (ele
> não será commitado).

O corpus é gerado no ambiente de desenvolvimento (uma cópia local do jogo + o oráculo
Python, ambos não distribuídos aqui) e contém:

- `golden/data/*.bcd` — cópias íntegras dos arquivos usados como fonte;
- `golden/players.json`, `teams.json`, `uniforms.json`, `rosters.json`, `stadiums.json` —
  estado parseado, casos de edição com SHA-256 esperado e listas auxiliares;
- `golden/catalogs.json` (também copiado para `internal/codec/catalogs.json`) — catálogos
  embutidos no binário Go.

Para textos, `golden/gen_gametext_golden.py` copia `globstr.bcs`, `music.txt` e `ditty.txt`
reais para `golden/data/` e grava `golden/gametext.json` (contagem, tamanho, SHA-256 e casos
de edição/candidatos esperados).

Para áudio, `golden/gen_audio_golden.py` grava `golden/audio.json` (6 bancos sintéticos
pequenos em `golden/data/audio/banks/`, 7 wrappers WAV, 5 WAVs de teste em
`golden/data/audio/wav/`, consultas e hashes canônicos de `scenegraph.txt`/`emitters.txt`) e
`golden/audio_real.json` (metadados e SHA-256 das entradas dos 6 bancos reais, sem copiá-los).

Para a suíte completa, copie um corpus gerado no seu ambiente de desenvolvimento para
`golden/` (fora do controle de versão) e rode `go test ./internal/...`.

## Estrutura do repositório e publicação no GitHub

- **Versionado:** `main.go`, `go.mod`, `go.sum`, `Taskfile.yml`, `build/` (configuração e
  assets Wails com metadados do editor), `internal/` (codec e serviços), `frontend/`
  (código-fonte, bindings e arquivos de pacote; `dist/.gitkeep` é apenas um marcador),
  `tools_bin/` (programas de mídia, `tools_bin/bink/` com o BinkVideoEditor/manual/script
  e avisos/licenças), `golden/README.md`, `README.md`, `.gitignore` e `.gitattributes`.
- **Ignorado (gerado localmente):** `bin/`, `.task/`, `frontend/node_modules/`,
  `frontend/dist/*` (exceto `.gitkeep`), o corpus dourado em `golden/` e o FFmpeg GPL
  opcional em `tools_bin/bink/ffmpeg/` (baixado à parte; pode passar de 100 MiB).
- O maior arquivo é `tools_bin/avcodec-63.dll` (~92 MiB), abaixo do limite de 100 MiB por
  arquivo do GitHub; os demais binários também estão abaixo desse limite, portanto **não é
  necessário Git LFS**.
- A licença do código do editor ainda não foi definida pelo autor; os programas em
  `tools_bin/` têm licenças próprias documentadas em `tools_bin/THIRD_PARTY_NOTICES.md`.

```powershell
git init -b main
git add .
git status                 # confira que bin/, node_modules/ e golden/ (exceto README) ficaram de fora
git commit -m "Publica editor The Bigs 2 (Go + Wails + React)"
git remote add origin https://github.com/<usuario>/<repositorio>.git
git push -u origin main
```

Após o primeiro `wails3 build`, o Vite recria `frontend/dist/` e remove o `.gitkeep` (os
arquivos gerados são ignorados pelo Git; restaure o marcador se quiser manter a árvore
limpa). Para gerar um pacote portátil, copie `bin\thebigs2editor.exe` e a pasta
`tools_bin/` para a mesma pasta de distribuição (ou anexe um ZIP em Releases).

## Fase 2 (pendente)

Portar com novos vetores dourados e testes diferenciais, e depois criar as telas
correspondentes:

- `backgrounds.py` — **portado** (`backgrounds.go`/`backgrounds_video.go` + página React
  Telas e vídeos; corpus em `golden/backgrounds.json` e `golden/backgrounds_discovery.json`).
- `heads.py` e fotos/retratos (`photo_panel`, Head Selector) — **portado** (`heads.go`,
  `photos.go`, `HeadsPage.tsx`; corpus em `golden/heads.json` e `golden/photos.json`).
- `gametext.py` e `textio.py` — **portados** (`gametext.go`, `textio.go`, `texts.go`,
  `TextsPage.tsx`; corpus em `golden/gametext.json`).
- `audio.py` — **portado** (`audio.go` no codec e no serviço, `AudioPage.tsx`; corpus em
  `golden/audio.json` e `golden/audio_real.json`; prévia/exportação WAV por rota HTTP com
  `vgmstream-cli`/`ffmpeg`, importação `.xma` cru com pendências e mapeamento de eventos).
- `mips.py`, `normalmaps.py`, `relief.py` — **portados** (`mips.go`, `normalmaps.go`,
  `relief.go`, usados por `kits.go` e `BuildWithReplacementsAndMips`; corpus em
  `golden/relief.json`; telas/vídeos continuam sem regenerar mips, como no Python).
- Editor de logos/estádios/patch e elencos das novas ligas (KBO, LIDOM, LMB, LVBP), quando
  a decisão de escopo for retomada.
- Empacotador `OBJ/Blender → headXXXX.big` e geometria 3D (adiados por decisão do usuário).

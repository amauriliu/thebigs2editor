# Manual / Prompt para IA — Intro `.bik` em The Bigs 2 (16:9 sem barras, áudio funcional)

> **Como usar este arquivo:** entregue o arquivo inteiro para uma IA com acesso a terminal/PowerShell no PC de destino. Ele contém tudo o que foi descoberto, os comandos exatos que funcionaram, os erros que não devem ser repetidos e como validar o resultado.
>
> **Status:** pipeline validado em 19–20/12/2026. O `intro.bik` gerado por este método foi instalado e tocou corretamente no jogo, com áudio e sem barras laterais (confirmado pelo usuário).

> **Adaptação para este repositório (TheBigs2EditorWails-GitHub):** os arquivos deste
> pacote ficam em `tools_bin\bink\` e o RADTools 2026.12 em `tools_bin\bink\RADTools\`.
> Os dois executáveis FFmpeg GPL estáticos originais (~165 MB cada) **não são versionados**
> aqui por excederem o limite de 100 MiB por arquivo do GitHub. O repositório inclui
> `tools_bin\ffmpeg.exe` e `tools_bin\ffprobe.exe` (build **LGPL compartilhado**, com
> `libopenh264` em vez de `libx264`). Para reproduzir o pipeline original com `libx264`,
> baixe um build GPL (seção 3) e coloque `ffmpeg.exe`, `ffprobe.exe` e as DLLs em
> `tools_bin\bink\ffmpeg\`. Sem ele, use o script `tools_bin\bink\bink-intro.ps1`
> (recomendado: escolhe o encoder, valida e instala com backup) ou troque
> `-c:v libx264 -preset fast -crf 8` por `-c:v libopenh264 -b:v 20M` nos comandos FFmpeg
> abaixo. A variante com `libopenh264` foi validada com RAD 2026.12 em um clipe sintético
> de 4 s (BIKi 1280x720, 30000/1001, `binkaudio_dct` 48 kHz estéreo, AudioFlags=0x7000);
> tamanhos, tempos e hashes do Apêndice A referem-se ao pipeline original com `libx264`.
> Valide sempre pelo cabeçalho, `ffprobe`, enquadramento e imagens, não pelo hash.

**Índice**

1. [Missão e protocolo de execução](#1-missão-prompt-para-a-ia)
2. [Ferramentas (neste pacote e em `tools_bin`)](#2-ferramentas-neste-pacote-e-em-tools_bin)
3. [Links (para replicar em outro PC)](#3-links-para-replicar-em-outro-pc)
4. [Contexto técnico](#4-contexto-técnico) (jogo/recompilação, fontes, cabeçalho BIK, por que a 1ª tentativa falhou)
5. [Formato do vídeo: COM barras pretas x SEM barras pretas](#5-formato-do-vídeo-com-barras-pretas-x-sem-barras-pretas) (inclui a variante "com barras")
6. [Regras de ouro — o que FAZER e o que NÃO FAZER](#6-regras-de-ouro--o-que-fazer-e-o-que-não-fazer)
7. [Pipeline resumido](#7-pipeline-resumido-visão-geral)
8. [Passo a passo detalhado (PowerShell)](#8-passo-a-passo-detalhado-powershell)
9. [Diagnóstico rápido de problemas](#9-diagnóstico-rápido-de-problemas)
10. [Checklist final](#10-checklist-final)
11. [Prompt curto para colar em outra IA](#11-prompt-curto-para-colar-em-outra-ia)
12. [Histórico resumido das tentativas](#12-histórico-resumido-das-tentativas-para-não-repetir-erros)
13. [Apêndice A — Hashes SHA-256 e versões](#13-apêndice-a--hashes-sha-256-e-versões)
14. [Apêndice B — Fontes alternativas (intro.avi / intro.mp4)](#14-apêndice-b--fontes-alternativas-introavi--intromp4)
15. [Apêndice C — Espaço em disco, tempos e avisos](#15-apêndice-c--espaço-em-disco-tempos-e-avisos)

---

## 1. Missão (prompt para a IA)

Você é um agente que vai converter um vídeo de introdução (4:3, ~86 s) para o formato `.bik` do jogo **The Bigs 2** (recompilação para PC), para substituir o vídeo de intro em `data/misc/*.bik`.

Requisitos obrigatórios:

1. Vídeo **1280x720, 16:9 nativo, preenchendo o quadro inteiro sem barras pretas** (pillarbox).
2. Áudio **audível, sem picotar**, compatível com o decoder Bink antigo do jogo (2009): **Bink Audio 1.1 (DCT)**, 48 kHz, estéreo, 1 faixa.
3. Compatível com o decoder **Bink 1 antigo**: usar `/Bink1Old`.
4. Não alterar nem apagar os arquivos originais (`2026.mp4`, `intro.avi`, `intro.mp4`, `Trailer.bik`).
5. Validar o resultado (cabeçalho, codec de áudio, volume, frames em vários instantes) antes de instalar.
6. Responder em português.

**Regra de ouro:** o arquivo precisa ser tecnicamente equivalente ao `Trailer.bik` original do jogo (mesmo codec de vídeo, mesmo codec de áudio, mesma resolução, mesmas flags de áudio). Na dúvida, compare o cabeçalho do seu arquivo com o do `Trailer.bik`.

### 1.1 Protocolo de execução (ordem obrigatória)

1. **Ler o manual inteiro** antes de executar qualquer coisa.
2. **Conferir as ferramentas** (seção 2): `radvideo64.exe` deve reportar versão `2026.12` e o FFmpeg deve executar `-version` sem erro. Se faltar alguma, baixar pelos links da seção 3.
3. **Localizar fontes e referência**: `2026.mp4` (fonte principal), `intro.avi`/`intro.mp4` (alternativas), `Trailer.bik` (referência original do jogo). Se possível, comparar os SHA-256 com o Apêndice A. Se não houver `Trailer.bik`, usar os valores de referência da seção 4.3. Se `2026.mp4` não existir, usar o Apêndice B.
4. **Checar recursos**: ~1 GB livres em disco (Apêndice C) e nenhuma instância de `radvideo64.exe` rodando.
5. **Rodar primeiro o teste de 10 s** (Passo 2 da seção 8). Só continuar se: `ffprobe` = `binkvideo` + `binkaudio_dct`; `AudioFlags=0x7000`; 1280x720; fps `30000/1001`; frame extraído visível (não preto).
6. **Rodar o encode completo** (Passo 4) em segundo plano e aguardar a conclusão (não abrir outra instância; não usar um arquivo parcial).
7. **Validar tudo** (Passo 5): cabeçalho, `ffprobe`, `volumedetect`, RMS por trecho, frames em 3/30/60/83/86 s e `cropdetect` = `1280:720:0:0`.
8. **Fazer backup do arquivo de intro atual do jogo** antes de substituir (Passo 6) e manter o `.bak` para rollback.
9. **Substituir** pelo nome exato que o jogo espera e pedir ao usuário para testar no jogo (a confirmação final é sempre o teste no jogo; veja a seção 4.3).
10. **Relatório final em português**: caminho do arquivo, tamanho, hash, cabeçalho, saída do `ffprobe`, `volumedetect`, `cropdetect`, resultado dos frames e onde ficou o backup.

**Critérios de parada (NÃO instalar se ocorrer qualquer um):** codec de áudio diferente de `binkaudio_dct` / `AudioFlags` diferente de `0x7000`; fps diferente de ~29,97 (`30000/1001` ou equivalente); resolução diferente de 1280x720; barras pretas detectadas (`cropdetect` diferente de `1280:720:0:0`); frames pretos/cinza; áudio mudo/estourado (`max_volume` muito acima de 0 dB ou RMS muito abaixo da fonte); falha do RAD (`ExitCode` ≠ 0). Nesses casos, diagnosticar pela seção 9 antes de prosseguir.

---

## 2. Ferramentas (neste pacote e em `tools_bin`)

Este pacote fica em `tools_bin\bink\` (dentro do repositório); o FFmpeg compartilhado do
editor fica um nível acima, em `tools_bin\`.

```text
tools_bin\
├─ ffmpeg.exe / ffprobe.exe              <- FFmpeg LGPL compartilhado do editor (libopenh264 + DLLs av*-*.dll)
├─ ffmpeg\                               <- opcional: build GPL com libx264 (não incluído; baixe pela seção 3)
└─ bink\
   ├─ MANUAL-BINK-INTRO.md               <- este arquivo
   ├─ README.md                          <- visão geral, uso do script e links
   ├─ bink-intro.ps1                     <- script automático (FFmpeg -> RAD -> validação -> instalação opcional)
   └─ RADTools\
      ├─ radvideo64.exe                  <- compressor/decoder RAD Video Tools 2026.12 (usar este)
      ├─ binkplay.exe                    <- player Bink (opcional)
      ├─ smackplw.exe                    <- utilitário RAD (opcional)
      └─ RADTools_installer_2026.12.exe  <- instalador original (NÃO é necessário instalar)
```

No PowerShell, a partir da raiz do repositório, defina os atalhos:

```powershell
$repo    = (Get-Location).Path                      # raiz do repositório (TheBigs2EditorWails-GitHub)
$bink    = Join-Path $repo 'tools_bin\bink'
$rad     = Join-Path $bink 'RADTools\radvideo64.exe'
$ff      = Join-Path $repo 'tools_bin\ffmpeg.exe'  # LGPL compartilhado (libopenh264)
$ffprobe = Join-Path $repo 'tools_bin\ffprobe.exe'
# Se você baixar um FFmpeg GPL com libx264, coloque-o em tools_bin\bink\ffmpeg\ e use:
# $ff      = Join-Path $bink 'ffmpeg\ffmpeg.exe'
# $ffprobe = Join-Path $bink 'ffmpeg\ffprobe.exe'
$work    = Join-Path $env:TEMP 'bik_intro'          # pasta de trabalho (qualquer uma)
New-Item -ItemType Directory -Force -Path $work | Out-Null
```

O **VLC** e o **7-Zip** não são necessários para o pipeline (o 7-Zip só é usado para extrair
o instalador do RAD em um PC novo; o VLC foi usado apenas para diagnóstico visual e pode
ser substituído pelo próprio `ffmpeg` para tirar snapshots). Se for baixar as ferramentas em
outro PC, veja a seção 3.

Versões:

- **RAD Video Tools 2026.12** (`radvideo64.exe`, 64 bits, 2,82 MB) — incluído em
  `RADTools\`, extraído do instalador oficial `RADTools_installer_2026.12.exe` (baixado de
  `https://www.radgametools.com/down/Bink/RADTools.exe`, instalador NSIS) **sem instalar**.
- **FFmpeg do repositório:** build LGPL v3 compartilhado `n9.1-60-g6e8d120833-20261225`
  (BtbN/FFmpeg-Builds), em `tools_bin\ffmpeg.exe`/`ffprobe.exe` + DLLs; tem
  `libopenh264` e **não** tem `libx264`.
- **FFmpeg GPL original (não incluído):** `N-130314-g0fdbea2f63-20261219` (BtbN,
  `ffmpeg-master-latest-win64-gpl.zip`). Necessário apenas se quiser repetir exatamente o
  pipeline com `libx264`.

Conferir as versões:

```powershell
& $ff -version | Select-Object -First 1
(Get-Item $rad).VersionInfo | Select-Object FileVersion, ProductVersion, FileDescription
```

> **Aviso de versão ("latest"):** os links de download do RAD e do FFmpeg são do tipo
> "última versão" e podem mudar com o tempo. O comportamento validado é o do RAD **2026.12**
> + FFmpeg **N-130314-g0fdbea2f63-20261219** (GPL, manual original) ou o FFmpeg LGPL do
> repositório (variante `libopenh264`, validada em teste sintético de 4 s). Se usar outras
> versões, rode o teste de 10 s e revalide o cabeçalho (`AudioFlags=0x7000`, fps
> `30000/1001`) antes do encode completo.

> As ferramentas são de terceiros (RAD Game Tools e FFmpeg) e têm suas próprias licenças:
> o RAD Video Tools é proprietário/freeware da RAD/Epic Games (consulte os termos no site);
> o FFmpeg do repositório é LGPL v3 (veja `tools_bin\THIRD_PARTY_NOTICES.md` e
> `tools_bin\licenses\`); um FFmpeg GPL baixado à parte segue a GPL (texto no pacote de
> origem).

---

## 3. Links (para replicar em outro PC)

| O quê | Link |
|---|---|
| RAD Video Tools (instalador/extraível) | https://www.radgametools.com/down/Bink/RADTools.exe |
| Histórico de versões do Bink (referência sobre Bink Audio) | https://www.radgametools.com/bnkhist.htm |
| FFmpeg build BtbN (Windows 64 bits GPL compartilhado, com `libx264`) | https://github.com/BtbN/FFmpeg-Builds/releases/download/latest/ffmpeg-master-latest-win64-gpl-shared.zip |
| FFmpeg build BtbN (Windows 64 bits GPL estático, usado no pipeline original) | https://github.com/BtbN/FFmpeg-Builds/releases/download/latest/ffmpeg-master-latest-win64-gpl.zip |
| 7-Zip (se precisar extrair os arquivos em outro PC) | https://www.7-zip.org/ |
| VLC (opcional, só para inspecionar vídeo) | https://www.videolan.org/vlc/ |
| Recompilação — repositório `thebigs2` | https://github.com/mdomangue26/thebigs2 |
| Recompilação — repositório `The-Bigs-2-Recompiled` | https://github.com/mdomangue26/The-Bigs-2-Recompiled |
| Código da recompilação que trata `.bik` (`src/bink_video.cpp`) | https://raw.githubusercontent.com/mdomangue26/thebigs2/master/src/bink_video.cpp |
| README da recompilação | https://raw.githubusercontent.com/mdomangue26/thebigs2/master/README.md |

**Dica de download em outro PC (PowerShell):** `Invoke-WebRequest` foi lento/instável para arquivos grandes; use `curl.exe` (nativo do Windows 10/11), que baixou o FFmpeg (206 MB) em ~9 s:

```powershell
New-Item -ItemType Directory -Force -Path "$env:TEMP\bik_dl" | Out-Null
curl.exe -L --max-time 600 -o "$env:TEMP\bik_dl\RADTools.exe" "https://www.radgametools.com/down/Bink/RADTools.exe"
curl.exe -L --max-time 600 -o "$env:TEMP\bik_dl\ffmpeg.zip" "https://github.com/BtbN/FFmpeg-Builds/releases/download/latest/ffmpeg-master-latest-win64-gpl.zip"
& 'C:\Program Files\7-Zip\7z.exe' x "$env:TEMP\bik_dl\RADTools.exe" "-o$env:TEMP\bik_dl\RADTools" -y
& 'C:\Program Files\7-Zip\7z.exe' x "$env:TEMP\bik_dl\ffmpeg.zip" "-o$env:TEMP\bik_dl\ffmpeg" -y
# radvideo64.exe fica em ...\RADTools\radvideo64.exe
# ffmpeg.exe/ffprobe.exe ficam em ...\ffmpeg\ffmpeg-master-latest-win64-gpl\bin\
```

> Evite o build `ffmpeg-release-essentials.zip` do gyan.dev: o download ficou lento (dezenas de minutos). O build BtbN no GitHub foi rápido.

---

## 4. Contexto técnico

### 4.1 O jogo e a recompilação

- The Bigs 2 (Xbox 360) foi recompilado estaticamente para PC com ReXGlue (`mdomangue26/thebigs2`, `mdomangue26/The-Bigs-2-Recompiled`).
- Os vídeos ficam em `data/misc/*.bik`.
- `src/bink_video.cpp` da recompilação basicamente intercepta `CreateFileA`/`CloseHandle` para reconhecer arquivos `.bik`; o decode em si é feito pelo Bink original do jogo (de 2009), portanto **o arquivo precisa ser decodificável pelo Bink 1 antigo e pelo Bink Audio 1.1**.
- O README da recompilação informa que os vídeos sempre tocam em 16:9 com barras quando o conteúdo não é 16:9; os vídeos originais do jogo são 16:9 "flat" (sem barras). Por isso o arquivo de intro precisa ser **16:9 nativo**.
- O `Trailer.bik` original extraído do jogo é a referência perfeita de formato.

### 4.2 Arquivos fonte (pasta `Video The Bigs 2`)

| Arquivo | Resolução | Proporção | Codecs | fps | Duração | Tamanho | Observação |
|---|---|---|---|---|---|---|---|
| `2026.mp4` | 1440x1080 | 4:3 | AV1 (~1,75 Mbps) + AAC 48 kHz estéreo (~314 kbps) | nominal 30000/1001; média 881250/29393 (~29,98) | 86,279 s | 22.293.084 bytes (21,26 MB) | **Fonte escolhida** (maior resolução; 2585 frames). AV1 o RAD não decodifica direito → precisa passar pelo FFmpeg antes. |
| `intro.avi` | 960x720 | 4:3 | MJPEG (~6,47 Mbps) + MP3 44,1 kHz 128 kbps | 29,97 (30000/1001) | 86,36 s | 71.269.410 bytes (67,97 MB) | Alternativa de menor resolução (2587 frames). |
| `intro.mp4` | 960x720 | 4:3 | H.264 (~1,41 Mbps) + AAC 44,1 kHz 128 kbps | 29,97 | 86,34 s | 16.649.586 bytes (15,88 MB) | Alternativa de menor resolução. |
| `Trailer.bik` | 1280x720 | 16:9 | Bink 1 + Bink Audio 1.1 (DCT) | 5000000/166833 (= 29,97) | 30,10 s (902 frames) | 51.780.748 bytes (49,38 MB) | **Referência original do jogo.** Não modificar. |

Todos os três vídeos fonte são 4:3 (960x720 ou 1440x1080). O `2026.mp4` foi o escolhido por ter 1,5x mais resolução que os outros dois (o áudio também já é 48 kHz, igual ao destino).

### 4.3 Cabeçalho BIK — campos e valores de referência

Formato little-endian. Offset em bytes:

| Offset | Campo | `Trailer.bik` (original) | `intro.bik` (gerado, correto) |
|---|---|---|---|
| 0 | Assinatura | `BIKi` | `BIKi` |
| 4 | Tamanho do arquivo menos 8 | 51.780.740 | 148.362.876 |
| 8 | Nº de frames | 902 | 2585 |
| 12 | Maior frame (bytes) | 186.552 | 179.740 |
| 16 | Nº de frames (repetido) | 902 | 2585 |
| 20 | Largura | **1280** | **1280** |
| 24 | Altura | **720** | **720** |
| 28 | fps numerador | 5.000.000 | 30.000 |
| 32 | fps denominador | 166.833 | 1001 |
| 36 | Flags de vídeo | 0x00000000 | 0x00000000 |
| 40 | Faixas de áudio | 1 | 1 |
| 44 | Tamanho máx. do frame de áudio decodificado | 145.920 | 145.920 |
| 48 | Taxa de amostragem do áudio (uint16) | 48000 | 48000 |
| 50 | Flags de áudio (uint16) | **0x7000** | **0x7000** |
| 52 | Track ID do áudio | 0 | 0 |
| 56+ | Offsets dos frames | 3669, 26220, 27808, ... | ... |

Detalhes:

- Tamanho real do arquivo = campo do offset 4 **+ 8 bytes** (convenção do Bink; os dois arquivos têm +8). Não é erro.
- `AudioFlags = 0x7000` = `0x4000` (16 bits) + `0x2000` (estéreo) + `0x1000` (DCT) → **Bink Audio 1.1 (DCT)**. É exatamente o que o `ffprobe` reporta como `binkaudio_dct`.
- `AudioFlags = 0x3000` (sem DCT) seria Bink Audio 1.0 (RDFT) → **NÃO USE** (áudio picota/quase mudo no jogo).
- Bink Audio 2 é o codec padrão do RAD atual (existe desde 2021.06) → **NÃO USE** (decoder de 2009 não toca).
- Os dois fps (5000000/166833 e 30000/1001) valem ~29,97; ambos são aceitos.
- Tamanho: o `intro.bik` gerado tem **148.362.884 bytes (141,49 MB)** — ~3x o trailer original, mas o jogo aceitou normalmente (testado). O campo de tamanho do header é 32 bits; 141 MB está muito longe do limite. Não há necessidade de reduzir `/DataRate`; se um dia precisar de arquivo menor, reduza `/DataRate` (ex.: 1.200.000) mantendo os demais switches e revalide.
- **Aviso importante sobre validação:** VLC, FFmpeg e o RAD moderno decodificam coisas que o decoder antigo do jogo (2009) não decodifica — foi exatamente o caso do Bink Audio 1.0, que tocava no RAD/VLC modernos mas falhava no jogo. Portanto, passar no `ffprobe`/VLC **não é prova suficiente**: o critério é o cabeçalho/codec bater com o `Trailer.bik` (seção 4.3) e, no fim, o teste real dentro do jogo (o `intro.bik` final foi confirmado pelo usuário em jogo).

### 4.4 Por que a primeira tentativa falhou

Primeira versão gerada: `binkc intro.avi intro.bik /Bink1Old /BinkAudio1Deprecated /DataRate700000 /SoundCompress4 /OutputSndRate48000 /Pad1280,720`

- `/BinkAudio1Deprecated` = **Bink Audio 1.0 (RDFT)** → no RAD moderno o áudio até decodifica, mas no decoder antigo do jogo o áudio picotava e ficava praticamente mudo. **A correção é `/BinkAudio11Deprecated` (Bink Audio 1.1 DCT)**, com flags `0x7000`.
- `/Pad1280,720` = pillarbox: a imagem 4:3 (960x720) foi centralizada num quadro 1280x720 com ~160 px de barra preta de cada lado, e as barras ficaram **gravadas nos pixels**. O jogo/recompilação ainda força 16:9, então o resultado são barras pretas laterais visíveis. **Não usar `/Pad`.**
- `/DataRate700000` (0,7 MB/s ≈ 5,6 Mbps) ficou bem abaixo do trailer original (~1,72 MB/s ≈ 13,7 Mbps). O ideal é usar `/DataRate1720000`.
- A fonte usada era `intro.avi` (960x720, MP3 44,1 kHz). Melhor usar `2026.mp4` (1440x1080) para mais detalhe.

---

## 5. Formato do vídeo: COM barras pretas x SEM barras pretas

O objetivo do usuário é **sem barras pretas laterais (pillarbox)**: a imagem deve preencher os 1280x720 inteiros.

### 5.1 Representação visual

```
SEM BARRAS (correto)                         COM BARRAS (errado — ex.: /Pad1280,720)
+----------------------------------+         +----------------------------------+
|                                  |         |                                  |
|                                  |         |  +--------+          +--------+  |
|     imagem preenche 1280x720     |         |  | barras |  imagem  | barras |  |
|     (conteúdo 4:3 esticado       |         |  | pretas | 960x720  | pretas |  |
|      horizontalmente p/ 16:9)    |         |  | ~160px |  4:3     | ~160px |  |
|                                  |         |  |        |          |        |  |
+----------------------------------+         +--+--------+----------+--------+--+
Cabeçalho: 1280x720, 16:9 nativo             Cabeçalho TAMBÉM diz 1280x720 (!),
Pixels: conteúdo em toda a largura           mas os pixels das laterais são pretos
SAR 1:1                                       (pillarbox "queimado" no vídeo)
```

**Atenção:** os dois arquivos têm o mesmo cabeçalho (1280x720). A diferença está **nos pixels codificados**. Não dá para saber só pelo `ffprobe`; é preciso extrair um frame e olhar (ou medir colunas pretas nas laterais). O `intro.bik` errado também era 1280x720 — por isso parecia certo no papel.

### 5.2 Como transformar 4:3 em 16:9 (trade-offs)

O material fonte é 4:3 (1440x1080 ou 960x720). Para virar 16:9 há três caminhos:

| Abordagem | O que faz | Veredito |
|---|---|---|
| **Esticar o quadro inteiro** (escolhida) | 1440x1080 → 1280x720 direto (fator horizontal 4/3 ≈ 1,333; 960x720 → 1280x720 dá o mesmo 1,333) | **Usar esta.** Preenche 100% do quadro, mantém todo o conteúdo/legendas. Distorce levemente na horizontal (alarga ~33%), mas é o que o usuário pediu ("16:9 preenchendo o quadro, sem barras") e ficou visualmente bom. |
| Cortar topo/base para 16:9 (crop) | 1440x1080 → recortar 1440x810 (corta 135 px em cima e 135 embaixo) e escalar p/ 1280x720 | **Rejeitada.** Decepa textos importantes: aos 30 s corta "THOSE HITS" (topo) e "HAVE TO RUB OFF" (base); aos 83 s corta "2026 AMERICAN LEAGUE" no topo. |
| Pillarbox / pad | Manter a imagem 4:3 e preencher as laterais com preto | **Proibida.** É exatamente o problema que o usuário não quer (barras pretas). |

### 5.3 O que o pipeline faz na prática

1. O FFmpeg lê o `2026.mp4` (1440x1080) e aplica `scale=1280:720:flags=lanczos,setsar=1,fps=30000/1001` → gera um intermediário **1280x720, SAR 1:1, 29,97 fps constante**, com o conteúdo esticado preenchendo tudo (sem padding).
2. O RAD Bink recebe esse intermediário que **já está 1280x720** e codifica sem `/Scale` e sem `/Pad` → o BIK final tem conteúdo de borda a borda.

### 5.4 Como conferir se está sem barras

- Extraia frames (seção 8, Passo 5.4) aos 30 s (card branco "THOSE HITS / HAVE TO RUB OFF") e aos 60 s (campo de beisebol): o card branco deve ocupar a largura inteira; não deve haver faixas pretas verticais nas laterais.
- Aos 83 s e 86 s o texto "2026 AMERICAN LEAGUE" no topo deve estar inteiro (se tivesse sido feito crop, sumiria).
- Não confie só no cabeçalho (largura x altura): ambos os formatos têm 1280x720 no header.
- **Checagem automática (recomendada):** o filtro `cropdetect` do FFmpeg mede as bordas e informa o retângulo de conteúdo ativo. Rode:

```powershell
foreach ($t in 30, 60) {
  & $ff -hide_banner -ss $t -i $out -vf 'cropdetect=limit=24:round=2:reset=0' -frames:v 3 -f null - 2>&1 |
    Select-String 'crop=' | Select-Object -Last 1
}
```

Resultado medido no `intro.bik` final (e também no `Trailer.bik` original): `crop=1280:720:0:0` nos dois instantes. Se aparecer largura menor que 1280 ou `x` maior que 0 (ex.: `crop=960:720:160:0`), há barras/faixas laterais gravadas no vídeo. (Em cenas escuras nas bordas o `cropdetect` pode variar; por isso a checagem usa os instantes 30 s e 60 s, que têm conteúdo claro de borda a borda.)

### 5.5 Variante COM barras (documentada, mas NÃO usar neste projeto)

Caso algum dia seja necessário gerar um BIK **com** barras (por exemplo, para preservar a proporção 4:3 original dentro de um quadro 16:9), o caminho seria:

- **Pillarbox (barras laterais):** no FFmpeg, manter a imagem em 4:3 e preencher as laterais com preto, tudo em um quadro 1280x720:
  `scale=960:720:flags=lanczos,setsar=1,pad=1280:720:160:0:black,fps=30000/1001`
  e depois codificar no RAD **sem** `/Pad` (o intermediário já sai 1280x720 com as barras). Alternativamente, com um intermediário 4:3 puro, o próprio RAD criaria as barras com `/Pad1280,720` — foi o que aconteceu na primeira tentativa (barra preta de ~160 px de cada lado).
- **Como ficaria a validação:** `cropdetect` resultaria em algo como `crop=960:720:160:0` (largura ativa 960, deslocada 160 px), e o cabeçalho continuaria dizendo 1280x720.
- **Não usar neste projeto:** o usuário pediu explicitamente 16:9 preenchendo o quadro, sem barras. Esta variante não foi testada neste ciclo; os valores de `cropdetect` acima são o esperado teórico. O caminho validado e usado é o das seções 5.2/5.3 (esticar o quadro inteiro).

---

## 6. Regras de ouro — o que FAZER e o que NÃO FAZER

### FAZER

- Codificar com RAD `binkc`: `/Bink1Old /BinkAudio11Deprecated /DataRate1720000 /SoundCompress4 /OutputSndRate48000 /Overwrite /AutoClose`.
- Passar o `2026.mp4` (AV1) primeiro pelo FFmpeg para um intermediário H.264 **CFR 29,97 fps**, 1280x720, `setsar=1`, áudio AAC 320 kbps 48 kHz estéreo.
- Fazer um **teste curto de 10 s** (intermediário com `-t 10` e RAD) antes do encode completo: leva ~2 min e confirma fps, codec de áudio (binkaudio_dct / 0x7000) e tamanho antes de investir ~16 min no encode completo.
- Validar o BIK final com `ffprobe`, com `volumedetect` (áudio) e extraindo frames em 3 s, 30 s, 60 s, 83 s e 86 s.
- Comparar o cabeçalho do arquivo final com o do `Trailer.bik` (seção 4.3).
- Escrever a saída primeiro como `intro_new.bik` na pasta de trabalho e só depois mover/substituir o `intro.bik` da pasta do jogo.
- Manter os arquivos originais intactos (confira os SHA-256 com o Apêndice A antes e depois).
- Comprovar a ausência de barras com `cropdetect` (`crop=1280:720:0:0`), além de olhar os frames.
- Fazer backup (`.bak`) do arquivo de intro atual do jogo antes de substituir e guardá-lo para rollback; instalar com o nome exato que o jogo espera.
- Reservar ~1 GB de espaço livre em disco (Apêndice C) e rodar o encode completo em segundo plano, sem iniciar outra instância.
- Ter em mente que a validação final é o teste dentro do jogo (veja o aviso da seção 4.3).

### NÃO FAZER

- **NÃO usar `/BinkAudio1Deprecated`** (Bink Audio 1.0) nem deixar o padrão (Bink Audio 2). Causa o áudio picotando/quase mudo no jogo.
- **NÃO usar `/Pad1280,720`** nem qualquer padding. Causa barras laterais.
- **NÃO passar `2026.mp4` (AV1) direto para o RAD**: ele não decodifica AV1 direito e gera frames pretos/cinza (e fps errado, ex.: 15/1 no teste). Use sempre o intermediário do FFmpeg.
- **NÃO usar o transcoder do VLC como intermediário**: ele gerou frames com timing variável (fps 200000/6651 = 30,071) e o BIK saiu com fps errado. Use FFmpeg com `fps=30000/1001`.
- **NÃO fazer crop 16:9** (cortar topo/base): perde as legendas/textos nas bordas.
- **NÃO usar `intro.avi` como fonte principal** (960x720, MP3 44,1 kHz) se o `2026.mp4` estiver disponível; e se um dia usar o `intro.avi`, o áudio precisa ser reamostrado para 48 kHz (ex.: `-ar 48000` no FFmpeg) e o vídeo escalado para 1280x720.
- **NÃO rodar o `radvideo64.exe` sem aspas nos caminhos com espaço** (ex.: `Video The Bigs 2`): dá "Error opening input file" e abre um diálogo que trava o processo. Use `Start-Process -FilePath $rad -ArgumentList @('binkc', "`"$src`"", "`"$dst`"", ...) -Wait -PassThru` ou o call operator `&` com variáveis (o PowerShell aspas sozinho). Se travar, mate `radvideo64` no Gerenciador de Tarefas.
- **NÃO se assustar com o campo de tamanho do BIK**: o header declara `tamanho real - 8`; é normal (o Trailer.bik original também tem +8).
- **NÃO confundir** `chunk JUNK` no WAV extraído pelo `binkconv` com erro; ao analisar o WAV, percorra os chunks (`fmt `, `data`) em vez de assumir offsets fixos.
- **NÃO apagar/sobrescrever os originais** (`2026.mp4`, `intro.avi`, `intro.mp4`, `Trailer.bik`).
- **NÃO instalar o RAD Tools** se não quiser: extrair com 7-Zip e usar `radvideo64.exe` direto (sem admin, sem registro).
- **NÃO confiar só em VLC/FFmpeg/ffprobe modernos** como prova de que toca no jogo: o Bink Audio 1.0 toca no RAD moderno e falhava no decoder de 2009. Compare o cabeçalho com o `Trailer.bik` e teste no jogo.
- **NÃO instalar um BIK parcial/interrompido** nem usar a saída enquanto o `radvideo64.exe` ainda estiver rodando (o arquivo só está completo quando o processo termina com `ExitCode 0`).
- **NÃO sobrescrever nem renomear o `Trailer.bik` original** (ele é a referência de formato) nem apagar o backup `.bak` do arquivo de intro do jogo.
- **NÃO instalar o resultado sem antes** ter feito backup do arquivo de intro que o jogo usa atualmente.
- **NÃO usar versões diferentes das validadas (RAD 2026.12 / FFmpeg BtbN 19/12/2026) sem refazer o teste de 10 s** e revalidar o cabeçalho (veja o aviso de versão na seção 2).

---

## 7. Pipeline resumido (visão geral)

```
2026.mp4 (1440x1080 4:3, AV1 + AAC 48k)
   │  FFmpeg: scale=1280:720 (esticado), setsar=1, fps=30000/1001,
   │          libx264 crf 8 (ou libopenh264 20M no FFmpeg LGPL), AAC 320k 48 kHz estéreo
   ▼
inter_full.mp4 (1280x720 16:9, 29,97 fps CFR, 2585 frames, 86,279 s)
   │  RAD binkc: /Bink1Old /BinkAudio11Deprecated /DataRate1720000
   │             /SoundCompress4 /OutputSndRate48000
   ▼
intro_new.bik (1280x720, Bink 1, Bink Audio 1.1 DCT 48 kHz estéreo)  → validar → mover para intro.bik
```

Tempos medidos (PC usado, RAD 64 bits): teste de 10 s = ~113 s; encode completo (86,25 s) = **982 s (~16,4 min)**.

---

## 8. Passo a passo detalhado (PowerShell)

### Passo 0 — Variáveis

```powershell
$repo    = (Get-Location).Path                      # raiz do repositório (ou ajuste)
$bink    = Join-Path $repo 'tools_bin\bink'
$rad     = Join-Path $bink 'RADTools\radvideo64.exe'
$ff      = Join-Path $repo 'tools_bin\ffmpeg.exe'  # LGPL do repositório (libopenh264)
$ffprobe = Join-Path $repo 'tools_bin\ffprobe.exe'
# Com um FFmpeg GPL em tools_bin\bink\ffmpeg\ use:
# $ff      = Join-Path $bink 'ffmpeg\ffmpeg.exe'
# $ffprobe = Join-Path $bink 'ffmpeg\ffprobe.exe'
$work    = Join-Path $env:TEMP 'bik_intro'
New-Item -ItemType Directory -Force -Path $work | Out-Null
$srcDir  = 'C:\Video The Bigs 2'                   # ajuste para a pasta com 2026.mp4/Trailer.bik
$src     = Join-Path $srcDir '2026.mp4'
$inter   = Join-Path $work 'inter_full.mp4'
$out     = Join-Path $work 'intro_new.bik'

# Conferência rápida das ferramentas
& $ff -version | Select-Object -First 1
(Get-Item $rad).VersionInfo.FileVersion
# Espaço livre em GB na unidade da pasta de trabalho (recomendado >= 1 GB)
New-Item -ItemType Directory -Force -Path $work | Out-Null
$drive = (Get-Item $work).PSDrive.Name
[math]::Round((Get-PSDrive $drive).Free / 1GB, 1)
```

> Reserve **~1 GB livres** na unidade da pasta de trabalho (veja o Apêndice C). Os arquivos de trabalho ficam em `%TEMP%\bik_intro` (ou no `-WorkDir` do script), para ficar independente do restante do sistema.

### Passo 1 — Inspecionar as fontes

```powershell
& $ffprobe -v error -show_entries 'format=duration,size,bit_rate:stream=index,codec_name,codec_type,width,height,r_frame_rate,avg_frame_rate,sample_rate,channels,channel_layout,bit_rate,nb_frames' -of default=noprint_wrappers=1 $src
```

Esperado para o `2026.mp4`: `av1`, 1440x1080, `r_frame_rate=30000/1001`, 2585 frames; `aac`, 48000 Hz, estéreo, ~313 kbps; duração ~86,279 s.

Se existir `Trailer.bik`, inspecione o cabeçalho (referência):

```powershell
function Get-BikHeader([string]$f) {
  $b = [System.IO.File]::ReadAllBytes($f)
  [PSCustomObject]@{
    Arquivo     = Split-Path $f -Leaf
    Bytes       = $b.Length
    Declarado   = [BitConverter]::ToUInt32($b, 4)
    Frames      = [BitConverter]::ToUInt32($b, 8)
    MaiorFrame  = [BitConverter]::ToUInt32($b, 12)
    W           = [BitConverter]::ToUInt32($b, 20)
    H           = [BitConverter]::ToUInt32($b, 24)
    FpsNum      = [BitConverter]::ToUInt32($b, 28)
    FpsDen      = [BitConverter]::ToUInt32($b, 32)
    FlagsVideo  = ('0x{0:X8}' -f [BitConverter]::ToUInt32($b, 36))
    FaixasAudio = [BitConverter]::ToUInt32($b, 40)
    MaxDec      = [BitConverter]::ToUInt32($b, 44)
    Taxa        = [BitConverter]::ToUInt16($b, 48)
    AudioFlags  = ('0x{0:X4}' -f [BitConverter]::ToUInt16($b, 50))
    TrackID     = [BitConverter]::ToUInt32($b, 52)
  }
}
Get-BikHeader (Join-Path $srcDir 'Trailer.bik') | Format-List
```

### Passo 2 — (Recomendado) Teste rápido de 10 s

Gera 10 s do intermediário e codifica um BIK de teste para confirmar o formato antes do encode completo.

> **Encoder:** com um FFmpeg GPL (`libx264`) use `-c:v libx264 -preset fast -crf 8`;
> com o FFmpeg LGPL do repositório (sem `libx264`), troque por `-c:v libopenh264 -b:v 20M`.
> O script `bink-intro.ps1` faz essa escolha automaticamente.

```powershell
$interTest = Join-Path $work 'inter_test.mp4'
$bikTest   = Join-Path $work 'test.bik'

# 10 s do intermediário (mesmos filtros da versão completa)
& $ff -hide_banner -loglevel error -y -i $src -t 10 `
  -vf 'scale=1280:720:flags=lanczos,setsar=1,fps=30000/1001' `
  -c:v libx264 -preset fast -crf 8 -pix_fmt yuv420p `
  -c:a aac -b:a 320k -ar 48000 -ac 2 -movflags +faststart $interTest

# Encode de teste no RAD (leva ~113 s; gera ~16 MB)
$a = @('binkc', "`"$interTest`"", "`"$bikTest`"",
       '/Bink1Old', '/BinkAudio11Deprecated', '/DataRate1720000',
       '/SoundCompress4', '/OutputSndRate48000', '/Overwrite', '/AutoClose')
$p = Start-Process -FilePath $rad -ArgumentList $a -Wait -PassThru
"ExitCode: $($p.ExitCode)"
Get-BikHeader $bikTest | Format-List
& $ffprobe -v error -show_entries 'format=duration,size:stream=codec_name,width,height,r_frame_rate,sample_rate,channels' -of default=noprint_wrappers=1 $bikTest
```

Esperado no teste: `BIKi`, 1280x720, 300 frames, fps 30000/1001 (29,97), `AudioFlags=0x7000`, Taxa=48000, MaxDec=145920, FaixasAudio=1; `ffprobe`: `binkvideo` 1280x720 30000/1001 e `binkaudio_dct` 48000 Hz estéreo; tamanho ~16,04 MB.

> Se o teste falhar (codec de áudio diferente de `binkaudio_dct`, fps estranho, frames pretos), PARE e corrija antes do encode completo.

### Passo 3 — Intermediário completo (FFmpeg)

```powershell
$sw = [System.Diagnostics.Stopwatch]::StartNew()
& $ff -hide_banner -loglevel error -y -i $src `
  -vf 'scale=1280:720:flags=lanczos,setsar=1,fps=30000/1001' `
  -c:v libx264 -preset fast -crf 8 -pix_fmt yuv420p `
  -c:a aac -b:a 320k -ar 48000 -ac 2 -movflags +faststart $inter
"ffmpeg exit=$LASTEXITCODE em $([math]::Round($sw.Elapsed.TotalSeconds,1))s"
& $ffprobe -v error -show_entries 'format=duration,size,bit_rate:stream=codec_name,width,height,r_frame_rate,avg_frame_rate,sample_rate,channels,bit_rate,nb_frames' -of default=noprint_wrappers=1 $inter
```

Medido: **66,7 s**; saída com 1280x720, `30000/1001` (r e avg), 2585 frames, 86,279 s, vídeo H.264 ~14,46 Mbps, áudio AAC ~317,7 kbps, 159.428.166 bytes (~152 MB).

> **Sem FFmpeg GPL:** troque `-c:v libx264 -preset fast -crf 8` por `-c:v libopenh264 -b:v 20M`
> no comando acima (ou use `bink-intro.ps1`). O BIK final continua com o mesmo formato.

Por que cada opção:

- `scale=1280:720:flags=lanczos` → estica o quadro 4:3 inteiro para 16:9 (sem barras, sem crop).
- `setsar=1` → SAR 1:1 (1280x720 é 16:9 com pixels quadrados).
- `fps=30000/1001` → força 29,97 fps constante (o AV1 de origem tem avg_frame_rate levemente diferente, ~29,98).
- `-c:v libx264 -preset fast -crf 8 -pix_fmt yuv420p` → intermediário H.264 de alta qualidade (quase sem perda) que o RAD decodifica bem. No FFmpeg LGPL compartilhado (sem `libx264`), use `-c:v libopenh264 -b:v 20M`; o RAD decodifica o H.264 gerado da mesma forma e o formato do BIK final não muda.
- `-c:a aac -b:a 320k -ar 48000 -ac 2` → áudio 48 kHz estéreo de alta qualidade (a fonte já é 48 kHz).
- `-movflags +faststart` → moov no início (não é obrigatório, mas organização).

### Passo 4 — Encode final no RAD Bink

```powershell
Remove-Item $out -ErrorAction SilentlyContinue
$a = @('binkc', "`"$inter`"", "`"$out`"",
       '/Bink1Old', '/BinkAudio11Deprecated', '/DataRate1720000',
       '/SoundCompress4', '/OutputSndRate48000', '/Overwrite', '/AutoClose')
$sw = [System.Diagnostics.Stopwatch]::StartNew()
$p = Start-Process -FilePath $rad -ArgumentList $a -Wait -PassThru
$sw.Stop()
"ExitCode: $($p.ExitCode) em $([math]::Round($sw.Elapsed.TotalSeconds,1))s"
Get-BikHeader $out | Format-List
```

Medido: **ExitCode 0 em 982 s (~16,4 min)**. Saída esperada: 148.362.884 bytes (141,49 MB), 2585 frames, 1280x720, 30000/1001, MaiorFrame 179740, Declarado 148.362.876, FaixasAudio 1, MaxDec 145920, Taxa 48000, `AudioFlags=0x7000`.

> Dica: como o encode é longo, rode em segundo plano/background e aguarde a notificação; não inicie outra cópia enquanto estiver rodando. Acompanhe o tamanho do `intro_new.bik` crescendo na pasta de trabalho.

Significado dos switches do `binkc` usados:

| Switch | Significado |
|---|---|
| `/Bink1Old` | Gera Bink 1 em formato antigo, para players/decoders anteriores a 1.100k (caso do jogo de 2009). |
| `/BinkAudio11Deprecated` | Usa **Bink Audio 1.1 (DCT)** em vez do Bink Audio 2 (padrão moderno). Flags resultantes: `0x7000`. |
| `/DataRate1720000` | Taxa-alvo em **bytes por segundo** (1,72 MB/s ≈ 13,76 Mbps total) — mesma taxa média do `Trailer.bik` original (51.780.748 bytes / 30,10 s ≈ 1,72 MB/s). |
| `/SoundCompress4` | Qualidade do áudio na escala 0–6 (0 = maior qualidade/tamanho; 4 = melhor qualidade prática; 6 = muito lossy). |
| `/OutputSndRate48000` | Reamostra a saída de áudio para 48 kHz (igual ao trailer e ao áudio fonte). |
| `/Overwrite` | Sobrescreve se existir. |
| `/AutoClose` | Fecha automaticamente (sem diálogo). |

Switches que existem mas **não** devem ser usados aqui: `/BinkAudio1Deprecated` (Bink Audio 1.0), `/Pad...` (barras), `/Bink2` (padrão moderno), `/Scale...` (desnecessário: o intermediário já está 1280x720), `/NoSound`. Outros conhecidos: `/Bink1` (`/V1`), `/DataRateByQuality#.#`, `/PeakDataRateMult#.#` (padrão 3.0), `/KeyFrameEvery#`, `/Crop#,#,#,#` (left,top,width,height), `/Scale#,#`, `/Include(frames)`.

### Passo 5 — Validação do BIK final

**5.1 Codec/streams (ffprobe):**

```powershell
& $ffprobe -v error -show_entries 'format=duration,size,bit_rate:stream=index,codec_name,codec_type,width,height,r_frame_rate,sample_rate,channels' -of default=noprint_wrappers=1 $out
```

Esperado:

```
codec_name=binkvideo
width=1280
height=720
r_frame_rate=30000/1001
codec_name=binkaudio_dct
sample_rate=48000
channels=2
duration=86.252833
size=148362884
bit_rate=13760743
```

Se o áudio aparecer como `binkaudio` "comum" (sem `_dct`) ou `binkaudio_2`, está errado.

**5.2 Volume do áudio (decodificação pelo FFmpeg):**

```powershell
& $ff -hide_banner -nostats -i $out -vn -af volumedetect -f null - 2>&1 | Select-String -Pattern 'mean_volume|max_volume|Duration|Audio:'
```

Esperado: `Audio: binkaudio_dct, 48000 Hz, stereo`; `mean_volume: -16.3 dB`; `max_volume: 0.0 dB`.

**5.3 Extração de áudio pelo RAD + RMS por trecho (opcional, mas foi o que confirmou a fidelidade):**

```powershell
$wav = Join-Path $work 'check.wav'
$p = Start-Process -FilePath $rad -ArgumentList @('binkconv', "`"$out`"", "`"$wav`"", '/Overwrite', '/AutoClose') -Wait -PassThru
"binkconv ExitCode: $($p.ExitCode)"
```

O WAV gerado tem 2ch/48000 Hz/16-bit/86,25 s. Valores medidos no `intro.bik` final (RMS dBFS por faixa de 10 s), comparados com o áudio da fonte `2026.mp4`:

| Trecho | `intro.bik` final | Fonte (`2026.mp4`) |
|---|---|---|
| 0–10 s | -15,9 dB | -15,9 dB |
| 10–20 s | -15,2 dB | -15,2 dB |
| 20–30 s | -17,5 dB | -17,6 dB |
| 30–40 s | -15,7 dB | -15,7 dB |
| 40–50 s | -15,4 dB | -15,4 dB |
| 50–60 s | -16,0 dB | -16,0 dB |
| 60–70 s | -19,4 dB | -19,4 dB |
| 70–80 s | -16,3 dB | -16,4 dB |
| 80–86 s | -17,6 dB | -17,6 dB |

(O áudio do `Trailer.bik` original, para referência, fica entre -16 e -10,8 dBFS, com picos em 0 dBFS.)

**5.4 Frames (imagem sem barras e conteúdo íntegro):**

```powershell
$frames = Join-Path $work 'frames'
New-Item -ItemType Directory -Force -Path $frames | Out-Null
foreach ($t in 3, 30, 60, 83, 86) {
  & $ff -hide_banner -loglevel error -y -ss $t -i $out -frames:v 1 (Join-Path $frames "f_$t.png")
}
Get-ChildItem $frames -Filter 'f_*.png' | Select-Object Name, Length
```

Abra as imagens e confira:

- **3 s:** cena de jogo (jogador de capacete dos Astros) com faixa de texto sobreposta; quadro preenchido.
- **30 s:** card branco "THOSE HITS / HAVE TO RUB OFF" + foto do jogador; **o branco ocupa a largura inteira** (não há barras pretas nas laterais); as duas linhas de texto aparecem completas (topo e base).
- **60 s:** campo de beisebol (rebatedor e catcher), placas "SEATGEEK"/"HOUSTON ASTROS"; imagem de borda a borda.
- **83 s:** logo "MVP" laranja + "2026 AMERICAN LEAGUE" no topo (inteiro) + perfil do jogador.
- **86 s:** cena final com assinatura manuscrita sobre o logo.

**5.5 Checagem automática de barras (`cropdetect`):**

```powershell
foreach ($t in 30, 60) {
  & $ff -hide_banner -ss $t -i $out -vf 'cropdetect=limit=24:round=2:reset=0' -frames:v 3 -f null - 2>&1 |
    Select-String 'crop=' | Select-Object -Last 1
}
```

Esperado nos dois instantes: `crop=1280:720:0:0` (medido no `intro.bik` final e no `Trailer.bik` original). Qualquer outro valor (ex.: `crop=960:720:160:0`) indica barras/faixas laterais.

**5.6 Comparação com o `Trailer.bik`:** rode `Get-BikHeader` nos dois e compare: 1280x720, faixas de áudio 1, MaxDec 145920, Taxa 48000, AudioFlags 0x7000, Flags de vídeo 0. Fps e duração variam (5000000/166833 x 30000/1001; 30,1 s x 86,25 s), o resto deve bater.

### Passo 6 — Instalar no jogo (com backup e rollback)

A pasta `Video The Bigs 2` (ex.: `C:\Video The Bigs 2`, definida em `$srcDir`) é a **pasta de trabalho/referência**: contém os fontes e o `Trailer.bik` original. O jogo lê os vídeos de `data\misc\` dentro da instalação da recompilação — não confunda as duas pastas. Ajuste os caminhos abaixo para o seu caso.

```powershell
# 1) descobrir os .bik do jogo e identificar o arquivo de intro
$misc = 'C:\caminho\da\recompilacao\data\misc'      # ajuste
Get-ChildItem $misc -Filter *.bik | Sort-Object Length | Format-Table Name, Length

# 2) backup do arquivo que o jogo usa hoje + instalação do novo (mesmo nome)
$gameBik = Join-Path $misc 'intro.bik'              # troque pelo nome real do arquivo de intro do jogo
if (Test-Path $gameBik) { Copy-Item $gameBik "$gameBik.bak" -Force }   # backup
Copy-Item $out $gameBik -Force
(Get-FileHash $gameBik -Algorithm SHA256).Hash      # deve ser EE937DB7...FCFED
```

- **Rollback** (se algo der errado): `Copy-Item "$gameBik.bak" $gameBik -Force` (ou renomeie o `.bak` de volta).
- Se o arquivo de intro original do jogo tiver outro nome (ex.: `X.bik`), o backup deve ser feito dele e o `.bik` gerado deve ocupar exatamente esse nome; o nome `intro.bik` é só o nome usado neste projeto.
- Arquivo final de referência: **148.362.884 bytes (141,49 MB)**, SHA-256 `EE937DB707879641845175AE4627E7875B812300B7A8F529A051BB73EEBFCFED`.
- **Não mexa** no `Trailer.bik` da pasta de referência nem nos fontes (`2026.mp4`, `intro.avi`, `intro.mp4`).
- Inicie o jogo e confirme: intro em 16:9 preenchendo a tela, áudio audível e sem picotar. O `intro.bik` gerado por este pipeline foi instalado e aprovado no jogo em 20/12/2026.

---

## 9. Diagnóstico rápido de problemas

| Sintoma | Causa provável | Solução |
|---|---|---|
| Barras pretas laterais no jogo | `/Pad` usado, ou intermediário 4:3 sem esticar | Garantir `scale=1280:720` (esticando) no FFmpeg, `setsar=1`, e **não** usar `/Pad` no RAD; conferir frames extraídos |
| Áudio picotando / quase mudo | Bink Audio 1.0 (`/BinkAudio1Deprecated`) ou Bink Audio 2 (padrão) | Reencodar com `/BinkAudio11Deprecated`; conferir `AudioFlags=0x7000` e `ffprobe` = `binkaudio_dct` |
| Áudio mudo total | Sem faixa de áudio / `/NoSound` / fonte sem áudio | Conferir `FaixasAudio=1`, `Taxa=48000`; testar `volumedetect` |
| RAD gera frames pretos/cinza | Fonte AV1 (`2026.mp4`) entregue direto ao RAD | Transcodificar antes no FFmpeg para H.264 CFR |
| fps errado (ex.: 15/1 ou 200000/6651) | Fonte com fps variável ou intermediário feito pelo VLC | Intermediário FFmpeg com `fps=30000/1001`; conferir `r_frame_rate=30000/1001` com `ffprobe` antes do RAD |
| RAD "Error opening input file" e trava | Caminho com espaço sem aspas no `Start-Process` | Usar aspas nos argumentos como nos exemplos; matar `radvideo64` se necessário |
| Textos no topo/base cortados | Foi feito crop 16:9 em vez de esticar | Reencodar esticando o quadro inteiro (sem crop) |
| Encode parece "travado" | É normal: ~16 min no encode completo | Checar tamanho do arquivo crescendo; não abrir outra instância; testar antes com 10 s |
| Tamanho declarado ≠ tamanho real (diferença de 8 bytes) | Convenção do Bink | Normal (o trailer original também tem +8) |
| WAV do `binkconv` "estranho" | Chunk `JUNK` antes de `fmt ` | Parsear chunks do RIFF em vez de offsets fixos |
| `ffprobe` mostra duração 86,25 s (vs 86,279 s da fonte) | Arredondamento de frames do Bink (2585 frames a 30000/1001 = 86,25 s) | Normal; áudio tem 86,25 s e termina junto |
| Toca em VLC/ffprobe mas falha (ou fica mudo/picotando) no jogo | Codec moderno demais (Bink 2 / Bink Audio 2) ou Bink Audio 1.0 | Reencodar com `/Bink1Old /BinkAudio11Deprecated`; comparar cabeçalho com o `Trailer.bik` (`0x7000`) e testar no jogo |
| `cropdetect` mostra largura < 1280 ou `x` > 0 (ex.: `crop=960:720:160:0`) | Barras/padding gravados no vídeo | Refazer o intermediário esticando (`scale=1280:720`) e codificar no RAD **sem** `/Pad`; revalidar |
| Jogo não abre a intro / tela preta após substituir | Arquivo parcial/corrompido, nome errado ou codec errado | Restaurar o `.bak` (rollback), conferir SHA-256/tamanho, refazer validações e testar de novo |
| `radvideo64.exe` ausente, corrompido ou com versão diferente de 2026.12 | Antivírus removeu, extração incompleta ou download novo | Reextrair o instalador com 7-Zip; se for outra versão, rodar o teste de 10 s e revalidar o cabeçalho antes do encode completo |
| Erro de espaço em disco durante o encode | Intermediário + saída + backups ocupam espaço | Liberar ~1 GB na unidade da pasta de trabalho (Apêndice C) |

---

## 10. Checklist final

- [ ] Ferramentas conferidas: RAD `2026.12` e FFmpeg (GPL `N-130314-g0fdbea2f63-20261219` com `libx264`, ou o LGPL do repositório com `libopenh264`); se forem outras versões, refaça o teste de 10 s.
- [ ] Fonte usada: `2026.mp4` (1440x1080) — originais intactos, SHA-256 conferem com o Apêndice A.
- [ ] Teste de 10 s aprovado antes do encode completo.
- [ ] Intermediário: 1280x720, SAR 1:1, `30000/1001` CFR, 2585 frames, H.264 + AAC 48 kHz.
- [ ] BIK: `BIKi`, 2585 frames, 1280x720, fps 30000/1001, 86,25 s, 148.362.884 bytes, SHA-256 `EE937DB7...FCFED` (ou saída equivalente validada; tamanho/hash de referência do pipeline com `libx264` — com `libopenh264` o tamanho pode variar, valide formato, cabeçalho e imagens).
- [ ] `FaixasAudio=1`, `MaxDec=145920`, `Taxa=48000`, `AudioFlags=0x7000`, `FlagsVideo=0x00000000`.
- [ ] `ffprobe`: `binkvideo` + `binkaudio_dct`, 48000 Hz, estéreo.
- [ ] `volumedetect`: mean ≈ -16,3 dB, max 0,0 dB (não mudo, sem clipping estranho).
- [ ] RMS por trecho de 10 s bate com a fonte (diferença ≤ 0,1 dB).
- [ ] Frames em 3/30/60/83/86 s corretos, sem barras laterais e sem textos cortados.
- [ ] `cropdetect` aos 30 s e 60 s = `crop=1280:720:0:0`.
- [ ] Backup `.bak` do arquivo de intro original do jogo guardado; arquivo novo instalado com o nome correto.
- [ ] Testado no jogo: vídeo em 16:9 preenchendo a tela, áudio audível e sem picotar (rollback disponível se precisar).

---

## 11. Prompt curto (para colar em outra IA)

```text
Converta o vídeo "2026.mp4" (1440x1080, 4:3, AV1+AAC 48 kHz) da pasta "Video The Bigs 2" para um BIK de intro compatível com The Bigs 2 (recompilação PC, decoder Bink de 2009), usando as ferramentas de "tools_bin\bink" no repositório (RADTools\radvideo64.exe 2026.12 e o FFmpeg de tools_bin, ou bink\ffmpeg\ffmpeg.exe se existir; o script bink-intro.ps1 automatiza o pipeline). Leia o MANUAL-BINK-INTRO.md dessa pasta inteiro antes de começar. Requisitos: 1280x720 16:9 PREENCHENDO O QUADRO SEM BARRAS PRETAS; áudio Bink Audio 1.1 DCT 48 kHz estéreo audível e sem picotar; não alterar os originais; responder em português.

Pipeline validado (detalhes e hashes no manual):
1) FFmpeg (intermediário 1280x720 esticado, CFR 29,97): ffmpeg -y -i 2026.mp4 -vf "scale=1280:720:flags=lanczos,setsar=1,fps=30000/1001" -c:v libx264 -preset fast -crf 8 -pix_fmt yuv420p -c:a aac -b:a 320k -ar 48000 -ac 2 -movflags +faststart inter_full.mp4 (se o FFmpeg não tiver libx264, use -c:v libopenh264 -b:v 20M)
2) Faça antes um teste de 10 s (acrescente -t 10 ao FFmpeg e rode o RAD no trecho; ~2 min) e confira o cabeçalho.
3) RAD (encode completo, ~16 min, rodar em segundo plano): radvideo64.exe binkc "inter_full.mp4" "intro_new.bik" /Bink1Old /BinkAudio11Deprecated /DataRate1720000 /SoundCompress4 /OutputSndRate48000 /Overwrite /AutoClose
4) Validar: ffprobe = binkvideo 1280x720 30000/1001 (2585 frames, 86,25 s, 148.362.884 bytes) + binkaudio_dct 48000 Hz estéreo; header do BIK com AudioFlags=0x7000, FaixasAudio=1, Taxa=48000, MaxDec=145920; volumedetect mean ≈ -16,3 dB / max 0,0 dB; frames em 3/30/60/83/86 s corretos; cropdetect aos 30 s e 60 s = crop=1280:720:0:0 (sem barras); "2026 AMERICAN LEAGUE" aos 83 s inteiro. Compare o header com o Trailer.bik original.
5) Só então: faça backup (.bak) do arquivo de intro atual em data\misc do jogo, instale o novo com o nome exato que o jogo espera e peça para testar no jogo. Se falhar, restaure o .bak.

NÃO FAÇA: /BinkAudio1Deprecated (áudio 1.0 picota), /Pad1280,720 (barras pretas), crop 16:9 (corta legendas no topo/base), alimentar o RAD direto com o AV1 (gera frames pretos), intermediário pelo VLC (fps variável 30,071), caminhos com espaço sem aspas no RAD, confiar só em VLC/ffprobe modernos, instalar arquivo parcial, nem apagar os originais. Se faltar o 2026.mp4, use o Apêndice B do manual (intro.avi/intro.mp4, qualidade menor). Guarde o backup .bak até o teste no jogo.
```

---

## 12. Histórico resumido das tentativas (para não repetir erros)

1. `binkc intro.avi intro.bik /Bink1Old /BinkAudio1Deprecated /DataRate700000 /SoundCompress4 /OutputSndRate48000 /Pad1280,720` → 1280x720 COM pillarbox (~160 px de cada lado), Bink Audio 1.0, 60,9 MB. No jogo: áudio picotando/quase mudo + barras laterais. **Falhou.**
2. Teste de 10 s com `2026.mp4` direto no RAD (`/Scale1280,720 /Bink1Old /BinkAudio11Deprecated ... /Include(1-300)`) → header ok (AudioFlags 0x7000) mas fps 15/1 e frames pretos/cinza: o RAD não decodificou o AV1 direito. **Não usar fonte AV1 direto.**
3. Teste com intermediário H.264 gerado pelo transcoder do VLC → fps 200000/6651 (30,071), áudio Bink Audio 1.1 ok, imagem ok. **Fps incorreto; trocar por FFmpeg CFR.**
4. Teste de 10 s com intermediário FFmpeg (scale=1280:720, fps=30000/1001, libx264 crf 10) → BIK 1280x720, 300 frames, 30000/1001, AudioFlags 0x7000, `binkaudio_dct`, mean -15,9 dB. **Formato confirmado.**
5. Encode completo com intermediário FFmpeg (crf 8, 2585 frames) + `/Bink1Old /BinkAudio11Deprecated /DataRate1720000 /SoundCompress4 /OutputSndRate48000` → **intro.bik final validado (148.362.884 bytes, 141,49 MB, SHA-256 EE937DB7...FCFED)**, idêntico em formato ao `Trailer.bik` original. Instalado e aprovado no jogo pelo usuário. **Sucesso.**
6. (26/12/2026) Variante com o FFmpeg LGPL compartilhado do repositório (`libopenh264 -b:v 20M` em vez de `libx264`): teste sintético de 4 s com `bink-intro.ps1` gerou `BIKi` 1280x720 30000/1001, 119 frames, `binkaudio_dct` 48 kHz estéreo, `AudioFlags=0x7000`, `FlagsVideo=0`, `bbox`/`crop=1280:720:0:0` e instalação com backup `.bak`. **Formato confirmado** (o tamanho/hash final difere do pipeline com `libx264`).

---

## 13. Apêndice A — Hashes SHA-256 e versões

**Arquivos de referência (pasta `Video The Bigs 2`, estado validado em 20/12/2026):**

| Arquivo | Bytes | SHA-256 |
|---|---|---|
| `2026.mp4` | 22.293.084 | `0A6366F53B7DBC6091ABD56D5E4AE5D5B93502E694E06DFC380ACAFB30788889` |
| `intro.avi` | 71.269.410 | `8B5A9F94FB0F3E105DB037E1888B43EC3B2F0CD49AAD44A0B6A24F5B662F28DF` |
| `intro.mp4` | 16.649.586 | `975406245D4974BE9890FA0F1A984953E1AB69345B5A25BF8BC494C521A21818` |
| `Trailer.bik` | 51.780.748 | `4A3CB86872F455E65889C6C9B3198308E3FC317B92E47A25A073BBA701A794DC` |
| `intro.bik` (gerado) | 148.362.884 | `EE937DB707879641845175AE4627E7875B812300B7A8F529A051BB73EEBFCFED` |

```powershell
Get-ChildItem $srcDir -File |
  ForEach-Object { '{0,-12} {1,12} {2}' -f $_.Name, $_.Length, (Get-FileHash $_.FullName -Algorithm SHA256).Hash }
```

- Os quatro primeiros (fontes e trailer) **não devem mudar** nunca; se algum hash não bater, o arquivo original foi alterado.
- O hash do `intro.bik` só será idêntico se forem usados exatamente os mesmos fontes, ferramentas e switches neste PC/ambiente. Em outro PC, com versões diferentes ou outra fonte (Apêndice B), o tamanho/hash pode variar um pouco: nesse caso valide por cabeçalho + `ffprobe` + `volumedetect` + `cropdetect` + frames (não pelo hash).

**Versões das ferramentas:**

```powershell
& $ff -version | Select-Object -First 1
(Get-Item $rad).VersionInfo | Select-Object FileVersion, ProductVersion, FileDescription
```

- Pipeline original (validado em 19–20/12/2026): FFmpeg `N-130314-g0fdbea2f63-20261219` (BtbN, GPL estático, 19/12/2026; `ffmpeg.exe` 165,09 MB + `ffprobe.exe` 164,89 MB) e RAD Video Tools `2026.12`. O FFmpeg GPL **não é incluído** neste repositório (excede o limite de 100 MiB por arquivo do GitHub).
- Neste repositório: RAD Video Tools `2026.12` em `tools_bin\bink\RADTools\` e FFmpeg LGPL compartilhado `n9.1-60-g6e8d120833-20261225` em `tools_bin\ffmpeg.exe`/`ffprobe.exe` (com `libopenh264`, sem `libx264`). Para repetir o pipeline original, use um FFmpeg GPL em `tools_bin\bink\ffmpeg\` (ou `-Encoder libx264` no script).

---

## 14. Apêndice B — Fontes alternativas (`intro.avi` / `intro.mp4`)

Se o `2026.mp4` não estiver disponível em outro PC, os outros dois vídeos servem como fonte, com **qualidade menor** (ambos 960x720, 4:3; o `intro.avi` é MJPEG + MP3 44,1 kHz; o `intro.mp4` é H.264 + AAC 44,1 kHz). O pipeline é o mesmo — basta trocar o `$src`:

```powershell
# Exemplo com intro.avi (ou troque para intro.mp4)
$src = Join-Path $srcDir 'intro.avi'
& $ff -hide_banner -loglevel error -y -i $src `
  -vf 'scale=1280:720:flags=lanczos,setsar=1,fps=30000/1001' `
  -c:v libx264 -preset fast -crf 8 -pix_fmt yuv420p `
  -c:a aac -b:a 320k -ar 48000 -ac 2 -movflags +faststart $inter
```

- `scale=1280:720` faz o mesmo esticamento horizontal de 4/3 (960x720 → 1280x720) e `-ar 48000` reamostra o áudio (44,1 kHz → 48 kHz) — por isso a cadeia de filtros/opções é idêntica à do `2026.mp4`.
- Valores esperados: `intro.avi` tem 2587 frames e ~86,36 s de áudio; `intro.mp4` tem ~86,34 s (o `ffprobe` original não informa `nb_frames` para ele). O BIK sairá com duração/frames ligeiramente diferentes do gerado com `2026.mp4` (~86,3 s).
- **Não testado de ponta a ponta neste ciclo** (a primeira tentativa usou `intro.avi` direto no RAD, com codec de áudio e padding errados; o caminho FFmpeg → RAD só foi validado com o `2026.mp4`). Se usar uma alternativa, faça o teste de 10 s e cumpra todas as validações do Passo 5; o hash/tamanho do Apêndice A não se aplica — valide pelo cabeçalho (`0x7000`, 1280x720, fps ~29,97), `ffprobe`, `volumedetect`, `cropdetect` e frames.

---

## 15. Apêndice C — Espaço em disco, tempos e avisos

| Item | Tamanho / Tempo medido |
|---|---|
| Pacote original `Ferramentas Bink` (RADTools + FFmpeg GPL estático + manual) | 334,8 MB (aqui ficam RADTools + manual + script + FFmpeg LGPL compartilhado; o FFmpeg GPL não é incluído) |
| Fontes + referência (`2026.mp4` 21,26 MB + `Trailer.bik` 49,38 MB) | ~71 MB |
| Teste de 10 s: `inter_test.mp4` (~14 MB) + `test.bik` (16,04 MB) | ~30 MB; RAD ~113 s (~1,9 min) |
| Intermediário `inter_full.mp4` | 159.428.166 bytes (152,04 MB); FFmpeg 66,7 s |
| Saída `intro_new.bik` | 148.362.884 bytes (141,49 MB); RAD 982 s (~16,4 min) |
| `check.wav` (extração opcional p/ análise de RMS) | ~15,8 MB |
| Frames PNG de validação (5 arquivos) | ~0,3–1 MB cada |
| **Pico aproximado na pasta de trabalho** | **~330 MB** (intermediário + teste + saída) + backup do intro original do jogo |
| **Espaço recomendado livre** | **≥ 1 GB** (margem para backups, WAV e logs) |
| **Tempo total do processo** | **~20 min** (FFmpeg ~1,1 min + teste ~1,9 min + encode ~16,4 min + validações) |

- Não é necessário instalar nada nem privilégio de administrador: os executáveis são portáteis (RAD extraído com 7-Zip + FFmpeg estático). A internet só é necessária para baixar as ferramentas em um PC novo.
- Os arquivos temporários do processo ficam em `%TEMP%\bik_intro` (ou no `-WorkDir` informado; ~0,5 GB: `inter_full.mp4`, `test*.bik`, WAVs, frames PNG etc.) e podem ser apagados a qualquer momento — nem `tools_bin\bink` nem o `intro.bik` dependem deles.
- **Não apague a pasta `tools_bin\bink`** (nem o FFmpeg em `tools_bin`) se quiser manter a capacidade de replicar o processo neste PC.
- O encode completo usa bastante CPU e leva ~16 min; rode em segundo plano e evite abrir outra instância do RAD. O consumo exato de RAM/CPU não foi medido — em PCs mais modestos pode demorar mais.

# BinkVideoEditor — criação de novos vídeos Bink (`.bik`)

Conjunto de ferramentas e documentação para **criar/substituir vídeos `.bik` do The Bigs 2**
(recompilação PC, decoder Bink 1 antigo de 2009), como a abertura (`intro.bik`) ou outros
vídeos em `data\misc\`. Os vídeos gerados usam **1280x720 (16:9 nativo, sem barras pretas)**,
**fps 30000/1001 (~29,97)** e **Bink Audio 1.1 DCT, 48 kHz, estéreo** (`AudioFlags=0x7000`).

> O editor de arquivos usa FFmpeg/FFprobe/vgmstream apenas para **ver e ouvir** mídia; este
> pacote é para **criar novos vídeos** com o RAD Video Tools.

## Conteúdo

```text
tools_bin\bink\
├─ README.md                  <- este arquivo
├─ MANUAL-BINK-INTRO.md       <- manual completo (contexto, cabeçalho BIK, pipeline, validação, diagnóstico, hashes)
├─ bink-intro.ps1             <- script automático: FFmpeg -> RAD binkc -> validação -> instalação opcional com backup
└─ RADTools\
   ├─ radvideo64.exe                  <- RAD Video Tools 2026.12 (compressor/decoder; é o programa usado)
   ├─ binkplay.exe                    <- player Bink (opcional)
   ├─ smackplw.exe                    <- utilitário RAD (opcional)
   └─ RADTools_installer_2026.12.exe  <- instalador oficial (não é necessário instalar)
```

O FFmpeg/FFprobe usado pelo script fica **um nível acima**, em `tools_bin\`:

- `tools_bin\ffmpeg.exe` e `tools_bin\ffprobe.exe` — build **LGPL v3 compartilhado** do
  FFmpeg `n9.1-60-g6e8d120833-20261225`, com codificador **`libopenh264`** (H.264
  Constrained Baseline) + DLLs `av*-*.dll` em `tools_bin\`.
- `tools_bin\bink\ffmpeg\` (opcional, **não incluído**) — se você baixar um build **GPL**
  do FFmpeg com `libx264` e colocar `ffmpeg.exe`, `ffprobe.exe` e as DLLs nessa pasta, o
  script passa a usá-lo automaticamente (é o pipeline original do manual, com
  `-c:v libx264 -preset fast -crf 8`).

### Por que o FFmpeg GPL original não está incluído

O pacote original `BinkVideoEditor\ffmpeg` usava dois executáveis estáticos GPL muito
grandes (`ffmpeg.exe` 173 MB e `ffprobe.exe` 172 MB), acima do limite de **100 MiB por
arquivo** do GitHub. Em vez deles, o repositório já traz o FFmpeg LGPL compartilhado usado
pelo editor (todos os arquivos abaixo de 100 MiB), e o script funciona com ele usando
`libopenh264`. Para reproduzir exatamente o pipeline original com `libx264`, baixe um build
GPL (links abaixo) e coloque-o em `tools_bin\bink\ffmpeg\`.

## Como usar o script (recomendado)

No PowerShell, a partir da raiz do repositório (ou informe caminhos absolutos):

```powershell
# 1) Teste rápido de 10 s (recomendado antes do encode completo)
powershell -NoProfile -ExecutionPolicy Bypass -File .\tools_bin\bink\bink-intro.ps1 `
  -Source 'C:\Video The Bigs 2\2026.mp4' -TestSeconds 10 -Output .\test.bik

# 2) Encode completo (o RAD leva ~16 min para um vídeo de ~86 s; roda em primeiro plano)
powershell -NoProfile -ExecutionPolicy Bypass -File .\tools_bin\bink\bink-intro.ps1 `
  -Source 'C:\Video The Bigs 2\2026.mp4' -Output '.\intro_new.bik'

# 3) Instalar no jogo (opcional): valida antes e faz backup .bak do arquivo atual
powershell -NoProfile -ExecutionPolicy Bypass -File .\tools_bin\bink\bink-intro.ps1 `
  -Source 'C:\Video The Bigs 2\2026.mp4' -Output '.\intro_new.bik' `
  -InstallPath 'C:\...\data\misc\intro.bik'

# 4) Reaproveitar um intermediário já gerado (em %TEMP%\bik_intro\inter_full.mp4)
powershell -NoProfile -ExecutionPolicy Bypass -File .\tools_bin\bink\bink-intro.ps1 `
  -Source 'C:\Video The Bigs 2\2026.mp4' -ReuseIntermediate -Output '.\intro_new.bik'
```

Parâmetros:

| Parâmetro | Descrição |
| --- | --- |
| `-Source` | Vídeo de entrada (ex.: `2026.mp4`, `intro.avi`, `intro.mp4`). Obrigatório, exceto com `-ReuseIntermediate`. |
| `-Output` | `.bik` de saída (padrão: `%TEMP%\bik_intro\intro_new.bik`, ou `test.bik` com `-TestSeconds`). |
| `-WorkDir` | Pasta de trabalho (padrão: `%TEMP%\bik_intro`). Guarda o intermediário `inter_full.mp4`/`inter_test.mp4`. |
| `-TestSeconds N` | Gera apenas os primeiros `N` segundos (ex.: `10`) para testar o formato. |
| `-Encoder auto\|libx264\|libopenh264` | `auto` (padrão) usa `libx264` se o FFmpeg tiver; senão `libopenh264`. |
| `-ReuseIntermediate` | Não roda o FFmpeg; usa o intermediário já existente em `-WorkDir`. |
| `-InstallPath` | Após validar, copia o `.bik` para o caminho do jogo, fazendo backup `.bak` do arquivo existente. |

O script executa as quatro etapas do manual:

1. **FFmpeg** — `scale=1280:720:flags=lanczos,setsar=1,fps=30000/1001`, vídeo H.264
   (`libx264 -preset fast -crf 8`, ou `libopenh264 -b:v 20M`), `yuv420p`, áudio AAC 320k
   48 kHz estéreo, `-movflags +faststart`.
2. **RAD Video Tools** — `radvideo64.exe binkc "inter.mp4" "saida.bik" /Bink1Old
   /BinkAudio11Deprecated /DataRate1720000 /SoundCompress4 /OutputSndRate48000 /Overwrite
   /AutoClose`.
3. **Validação** — confere o cabeçalho BIK (`BIKi`, 1280x720, fps 30000/1001, 1 faixa de
   áudio, `AudioFlags=0x7000`, `Taxa=48000`, `MaxDec=145920`, `FlagsVideo=0`), o
   `ffprobe` (`binkvideo` + `binkaudio_dct`, 48 kHz, estéreo) e o enquadramento em dois
   instantes (`crop=1280:720:0:0` via `cropdetect` ou, se o FFmpeg não tiver esse filtro,
   via `bbox`). Se algo falhar, o script para e mantém o arquivo para inspeção.
4. **Resumo** — caminho, tamanho, SHA-256 e intermediário usado; instala com backup
   somente se `-InstallPath` for informado.

> **Importante:** o script **não** altera nem apaga os vídeos originais; só grava em
> `-Output` e, opcionalmente, em `-InstallPath` (com backup `.bak` antes).

## O que foi validado

- **Pipeline original (manual, 19–20/12/2026):** RAD Video Tools 2026.12 + FFmpeg GPL
  `N-130314-g0fdbea2f63-20261219` (`libx264 crf 8`) geraram o `intro.bik` completo de
  ~86 s (148.362.884 bytes), com `BIKi` 1280x720, `30000/1001`, `binkaudio_dct` 48 kHz
  estéreo, `AudioFlags=0x7000`, sem barras (`cropdetect` = `1280:720:0:0`) e aprovado no
  jogo. Hashes, tempos e tamanhos de referência estão no `MANUAL-BINK-INTRO.md`.
- **Variante com o FFmpeg LGPL do repositório (`libopenh264`):** validada em 26/12/2026
  com um clipe sintético de 4 s usando o `bink-intro.ps1`: intermediário 1280x720
  `30000/1001`, BIK gerado com `ExitCode 0`, `BIKi` 1280x720 `30000/1001`, 119 frames,
  `binkvideo` + `binkaudio_dct` 48 kHz estéreo, `AudioFlags=0x7000`, `Taxa=48000`,
  `FaixasAudio=1`, `MaxDec=145920`, `FlagsVideo=0`, enquadramento `1280:720:0:0` e
  instalação com backup `.bak` testada. O arquivo final pode ter tamanho/hash diferentes
  do pipeline com `libx264`; valide pelo formato e pelas imagens (o script já faz isso).
- **Limitações:** o encode completo no RAD leva cerca de 16 min (depende da CPU) e exige
  ~1 GB livre na pasta de trabalho; o RAD Video Tools é um programa Windows 64 bits.
  `libopenh264` é um codificador H.264 mais simples que `libx264`; para máxima fidelidade
  no intermediário, use um FFmpeg GPL com `libx264` em `tools_bin\bink\ffmpeg\`.

## Links oficiais e downloads

| O quê | Link |
| --- | --- |
| RAD Video Tools (instalador oficial; inclui `radvideo64.exe`) | https://www.radgametools.com/down/Bink/RADTools.exe |
| Página oficial de downloads do Bink | https://www.radgametools.com/bnkdown.htm |
| FFmpeg (site oficial) | https://ffmpeg.org/ |
| FFmpeg build GPL compartilhado para Windows x64 (BtbN, recomendado se for usar `libx264`) | https://github.com/BtbN/FFmpeg-Builds/releases/download/latest/ffmpeg-master-latest-win64-gpl-shared.zip |
| FFmpeg build GPL estático (BtbN, usado no pipeline original) | https://github.com/BtbN/FFmpeg-Builds/releases/download/latest/ffmpeg-master-latest-win64-gpl.zip |
| FFmpeg builds do Gyan (alternativa com `libx264`) | https://www.gyan.dev/ffmpeg/builds/ |
| 7-Zip (para extrair o instalador do RAD em um PC novo, se necessário) | https://www.7-zip.org/ |

> O FFmpeg GPL compartilhado do BtbN tem `avcodec-63.dll` com ~120 MiB (acima do limite
> de 100 MiB por arquivo do GitHub); se quiser incluí-lo no seu fork/repositório, use
> Git LFS ou publique-o como asset em Releases — ou baixe-o localmente e copie os
> arquivos para `tools_bin\bink\ffmpeg\`.

## Licenças e créditos

- **RAD Video Tools 2026.12** — © RAD Game Tools / Epic Games. É um programa proprietário
  (freeware) distribuído pela RAD; os binários em `RADTools\` são os do instalador oficial
  `RADTools_installer_2026.12.exe` (que não precisa ser instalado; `radvideo64.exe` é
  extraído dele). O uso e eventual redistribuição devem seguir os termos da RAD
  (https://www.radgametools.com/). Se você não puder redistribuí-los, remova
  `RADTools\*.exe` do seu repositório e baixe pelo link oficial acima.
- **FFmpeg** em `tools_bin\` — build LGPL v3 compartilhado do projeto BtbN/FFmpeg-Builds;
  licença em `tools_bin\licenses\FFmpeg-LICENSE.txt` (e `OpenH264-LICENSE.txt`). O FFmpeg
  GPL (`libx264`) não é incluído.
- **Manual (`MANUAL-BINK-INTRO.md`)** — documentação técnica do processo validado em
  19–20/12/2026, adaptada para a estrutura de pastas deste repositório.

Veja também `tools_bin\THIRD_PARTY_NOTICES.md` e o restante do manual em
`MANUAL-BINK-INTRO.md`.

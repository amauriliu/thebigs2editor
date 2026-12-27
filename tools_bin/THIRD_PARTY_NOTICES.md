# Programas de terceiros em `tools_bin`

Os executáveis e bibliotecas desta pasta **não fazem parte do código do editor** e são
distribuídos sob suas próprias licenças. O editor os utiliza apenas como processos
externos opcionais para decodificar mídia do jogo; eles não são modificados pelo editor.
Os textos completos das licenças estão em `licenses/` (quando aplicável).

## FFmpeg e FFprobe — build compartilhado LGPL v3

- **Arquivos:** `ffmpeg.exe`, `ffprobe.exe`, `avcodec-63.dll`, `avdevice-63.dll`,
  `avfilter-12.dll`, `avformat-63.dll`, `avutil-61.dll`, `swresample-7.dll`,
  `swscale-10.dll`.
- **Versão:** `n9.1-60-g6e8d120833-20261225` (FFmpeg n9.1 + commits até g6e8d120833).
- **Origem:** build compartilhado LGPL v3 do projeto FFmpeg-Builds (BtbN):
  https://github.com/BtbN/FFmpeg-Builds — asset
  `ffmpeg-n9.1-latest-win64-lgpl-shared-9.1.zip` (o `ffplay.exe` do pacote não foi incluído).
- **Código-fonte:** https://github.com/FFmpeg/FFmpeg (revisão `g6e8d120833`) e scripts de
  build em https://github.com/BtbN/FFmpeg-Builds.
- **Licença:** GNU Lesser General Public License v3 — texto em
  `licenses/FFmpeg-LICENSE.txt`. O build é configurado sem componentes GPL
  (`--disable-libx264`, `--disable-libx265` etc.); o codificador H.264 disponível é o
  `libopenh264` (Cisco, BSD-2-Clause — texto em `licenses/OpenH264-LICENSE.txt`). Outras
  bibliotecas de código aberto linkadas pelo build (libvpx, dav1d, aom, svt-av1, opus,
  vorbis, etc.) mantêm suas próprias licenças; a lista completa de opções de compilação
  aparece em `ffmpeg.exe -version` e os projetos estão listados em
  https://ffmpeg.org/download.html#get-sources.
- **Para que serve no editor:**
  - `ffmpeg.exe` converte os vídeos Bink (`.bik`) do jogo em MP4 H.264/AAC (prévia na
    página Telas e vídeos), extrai quadros de capa em PNG e serve de alternativa para
    decodificar áudio em WAV quando o vgmstream não está disponível.
  - `ffprobe.exe` inspeciona vídeos e áudios (duração, codecs, resolução, taxa de bits) e
    é um utilitário de diagnóstico da suíte FFmpeg.
- **Detalhes técnicos:** o editor chama `ffmpeg.exe` com `-c:v libopenh264 -b:v 1200k`
  quando o build não tem `libx264` (detecção por `ffmpeg -encoders`), gerando MP4
  compatível com o `<video>` do WebView2; com um build que tenha `libx264`, usa
  `libx264 -preset ultrafast -crf 26`. `ffprobe.exe` não é obrigatório para as prévias.

## vgmstream-cli

- **Arquivos:** `vgmstream-cli.exe`, `avcodec-vgmstream-59.dll`,
  `avformat-vgmstream-59.dll`, `avutil-vgmstream-57.dll`, `swresample-vgmstream-4.dll`,
  `libatrac9.dll`, `libcelt-0061.dll`, `libcelt-0110.dll`, `libg719_decode.dll`,
  `libmpg123-0.dll`, `libspeex-1.dll`, `libvorbis.dll`.
- **Versão:** `r2117` (release oficial `vgmstream-win64.zip` de 19/05/2026).
- **Origem:** https://github.com/vgmstream/vgmstream/releases/tag/r2117
  (desenvolvimento em https://github.com/vgmstream/vgmstream e https://vgmstream.org).
- **Licença:** ISC — texto em `licenses/vgmstream-COPYING.txt`.
- **Para que serve no editor:** decodifica os bancos de áudio do jogo (XMA e outros
  formatos suportados) em WAV para as prévias e exportação da página Áudio.

## BinkVideoEditor — RAD Video Tools 2026.12 (proprietário)

- **Pasta:** `bink/` (`README.md`, `MANUAL-BINK-INTRO.md`, `bink-intro.ps1` e
  `RADTools/`). `MANUAL-BINK-INTRO.md` e `bink-intro.ps1` são documentação/script do
  projeto do editor; `RADTools/` contém binários de terceiros.
- **Arquivos em `bink/RADTools/`:** `radvideo64.exe` (RAD Video Tools 2026.12, 2.959.008 B),
  `binkplay.exe` 2026.12 (454.816 B), `smackplw.exe` 2026.10 (290.464 B) e
  `RADTools_installer_2026.12.exe` (instalador oficial de origem, 1.320.664 B; não é
  necessário instalar).
- **Origem:** RAD Video Tools 2026.12, baixado de
  https://www.radgametools.com/down/Bink/RADTools.exe (página oficial:
  https://www.radgametools.com/bnkdown.htm) e extraído sem instalação; redistribuído aqui
  sem modificação. © RAD Game Tools / Epic Games.
- **Licença:** software **proprietário/freeware** da RAD Game Tools (Epic Games), sem
  código-fonte aberto; não há texto de licença open-source neste pacote. O uso e eventual
  redistribuição estão sujeitos aos termos da RAD (https://www.radgametools.com/). Se a
  redistribuição não for permitida nos termos aplicáveis, remova `bink/RADTools/*.exe` do
  repositório e baixe o instalador pelo link oficial.
- **Para que serve:** `radvideo64.exe` codifica (binkc) os vídeos `.bik` no formato Bink 1
  antigo + Bink Audio 1.1 DCT do The Bigs 2; `binkplay.exe`/`smackplw.exe` são players
  opcionais. O script `bink/bink-intro.ps1` usa o `radvideo64.exe` como processo externo.
- **FFmpeg GPL do pacote original:** os executáveis estáticos `ffmpeg.exe` e `ffprobe.exe`
  do BinkVideoEditor original (build BtbN GPL `N-130314-g0fdbea2f63-20261219`, ~165 MB cada,
  acima do limite de 100 MiB por arquivo do GitHub) **não são incluídos**. O script usa o
  FFmpeg LGPL desta pasta (com `libopenh264`) ou um build GPL colocado pelo usuário em
  `bink/ffmpeg/` (ignorado pelo Git), conforme `bink/README.md`.

## Localização e substituição

- O editor procura `ffmpeg.exe`, `ffprobe.exe` e `vgmstream-cli.exe` em `tools_bin` ao lado
  do executável, em `_internal/tools_bin`, nos diretórios pais (até 8 níveis, incluindo
  `TheBigs2Editor/tools_bin`), no `PATH` e nas variáveis `TB2_FFMPEG`, `TB2_FFPROBE`,
  `TB2_VGMSTREAM` / `TB2_VGMSTREAM_CLI`.
- Os botões **Abrir site ↗** e **Baixar ↗** da página Ferramentas abrem os links oficiais
  no navegador padrão (ffmpeg.org e GitHub do vgmstream); o download do FFmpeg aponta para
  o build estático “essentials” do Gyan (https://www.gyan.dev/ffmpeg/builds/), que contém
  `ffmpeg.exe` e `ffprobe.exe` com `libx264` e funciona sem as DLLs — para usá-lo, basta
  copiar os dois executáveis para `tools_bin` (as DLLs do build compartilhado podem ser
  removidas nesse caso).
- Se substituir por outro build compartilhado, mantenha as DLLs ao lado dos `.exe`.
- Nenhum arquivo de `tools_bin` é carregado no processo do editor; todos rodam como
  processos separados e recebem apenas caminhos de arquivos locais.

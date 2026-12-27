# Corpus dourado (não incluído)

Esta pasta é reservada para o corpus de testes diferenciais (arquivos `*.json` e
`data/...` extraídos do jogo). Ele **não é versionado** porque contém arquivos do jogo e
fixtures derivadas; o `.gitignore` da raiz ignora tudo nesta pasta, exceto este README.

Sem o corpus, `go test ./internal/...` ignora automaticamente os testes que dependem dele
(`t.Skip`) e executa normalmente os testes sintéticos e de unidade. Nenhum arquivo desta
pasta é necessário para compilar ou executar o editor.

Para rodar a suíte diferencial completa em uma cópia local (com uma cópia legal do jogo e
o oráculo Python `TheBigs2Editor`), copie/regere o corpus para esta pasta com a seguinte
estrutura:

- `players.json`, `teams.json`, `uniforms.json`, `rosters.json`, `stadiums.json`,
- `backgrounds.json`, `backgrounds_discovery.json`, `heads.json`, `photos.json`,
  `gametext.json`, `audio.json`, `audio_real.json`, `relief.json`,
- `data/` com os arquivos de origem esperados pelos testes (`players.bcd`, `teams.bcd`,
  `uniforms.bcd`, `rosters.bcd`, `stadiums.bcd`, `frontend/`, `backgrounds/`, `heads/`,
  `models/players/`, `audio/`, `relief/`, `system/filetbl.txt`).

package services

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"thebigs2editor/internal/codec"
)

func TestServiceSaveRosterPresets(t *testing.T) {
	requireGameClosedForTest(t)
	dir, svc := setupTempGame(t)
	rosterPath := filepath.Join(dir, "database", "rosters.bcd")
	original, err := os.ReadFile(rosterPath)
	if err != nil {
		t.Fatal(err)
	}
	originalSHA := codec.Sha256Hex(original)

	rosters, err := svc.Rosters()
	if err != nil {
		t.Fatalf("Rosters: %v", err)
	}
	// Bloco 3 (Red Sox) tem DH/LHP != DH/RHP na ordem de rebatida.
	r3 := rosters[3]
	if r3.Block != 3 || len(r3.Presets) != 4 {
		t.Fatalf("bloco 3 inesperado: %+v", r3)
	}
	edit := codec.RosterPresetEdit{
		Block:        3,
		Preset:       0,
		Lineup:       append([]int(nil), r3.Presets[0].Lineup...),
		BattingOrder: append([]int(nil), r3.Presets[0].BattingOrder...),
	}
	edit.BattingOrder[1], edit.BattingOrder[2] = edit.BattingOrder[2], edit.BattingOrder[1]

	result, err := svc.SaveRosterPresets([]codec.RosterPresetEdit{edit})
	if err != nil {
		t.Fatalf("SaveRosterPresets: %v", err)
	}
	if result.SHA256 == originalSHA {
		t.Fatal("SHA não mudou após editar a escalação")
	}
	assertBackupAndDisk(t, dir, "rosters.bcd", result, result.SHA256, originalSHA)

	after, err := svc.Rosters()
	if err != nil {
		t.Fatalf("Rosters após salvar: %v", err)
	}
	got := after[3].Presets[0]
	if !sameIntSlice(got.Lineup, edit.Lineup) || !sameIntSlice(got.BattingOrder, edit.BattingOrder) {
		t.Fatalf("preset 0 do bloco 3 não persistiu: %+v", got)
	}
	if got.Name != "DH/LHP Default" {
		t.Fatalf("nome do preset mudou: %q", got.Name)
	}
	if !sameIntSlice(after[3].Presets[1].BattingOrder, r3.Presets[1].BattingOrder) {
		t.Fatalf("preset 1 do bloco 3 mudou sem pedido")
	}
	if !sameIntSlice(after[0].Presets[0].BattingOrder, rosters[0].Presets[0].BattingOrder) {
		t.Fatalf("preset do bloco 0 mudou sem pedido")
	}

	// Erro de validação não altera o arquivo.
	bad := codec.RosterPresetEdit{
		Block:        3,
		Preset:       0,
		Lineup:       append([]int(nil), edit.Lineup...),
		BattingOrder: append([]int(nil), edit.BattingOrder...),
	}
	bad.Lineup[0] = bad.Lineup[1]
	before, _ := os.ReadFile(rosterPath)
	if _, err := svc.SaveRosterPresets([]codec.RosterPresetEdit{bad}); err == nil {
		t.Fatal("escalação inválida deveria falhar")
	}
	stale, _ := os.ReadFile(rosterPath)
	if codec.Sha256Hex(before) != codec.Sha256Hex(stale) {
		t.Fatal("arquivo mudou após tentativa inválida")
	}
	if _, err := svc.SaveRosterPresets(nil); err == nil {
		t.Fatal("lista vazia deveria falhar")
	}
}

func sameIntSlice(a, b []int) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func TestServiceMonitoredFiles(t *testing.T) {
	requireGameClosedForTest(t)
	t.Setenv("TB2_MONITORED_CONFIG", filepath.Join(t.TempDir(), "monitored.json"))
	dir, svc := setupTempGame(t)

	otherDir := t.TempDir()
	fileA := filepath.Join(otherDir, "extra.txt")
	if err := os.WriteFile(fileA, []byte("abc"), 0o644); err != nil {
		t.Fatal(err)
	}
	fileB := filepath.Join(otherDir, "outro.bin")
	if err := os.WriteFile(fileB, []byte{1, 2, 3, 4}, 0o644); err != nil {
		t.Fatal(err)
	}

	st, err := svc.Status()
	if err != nil {
		t.Fatalf("Status: %v", err)
	}
	baseCount := len(st.Files)
	if baseCount != len(goldenFiles) {
		t.Fatalf("arquivos automáticos = %d, esperado %d", baseCount, len(goldenFiles))
	}
	for _, f := range st.Files {
		if f.Manual || f.Missing || f.Path == "" || f.Rel == "" || f.SHA256 == "" {
			t.Fatalf("arquivo automático inesperado: %+v", f)
		}
	}

	added, err := svc.AddMonitoredFiles([]string{fileA, fileA})
	if err != nil || added != 1 {
		t.Fatalf("AddMonitoredFiles: added=%d err=%v", added, err)
	}
	// Adicionar de novo não muda nada.
	if added, err := svc.AddMonitoredFiles([]string{fileA}); err != nil || added != 0 {
		t.Fatalf("AddMonitoredFiles duplicado: added=%d err=%v", added, err)
	}
	st, err = svc.Status()
	if err != nil {
		t.Fatal(err)
	}
	if len(st.Files) != baseCount+1 {
		t.Fatalf("Status.Files = %d, esperado %d", len(st.Files), baseCount+1)
	}
	var manual FileInfo
	for _, f := range st.Files {
		if f.Manual {
			manual = f
		}
	}
	wantSHA := codec.Sha256Hex([]byte("abc"))
	if manual.Name != "extra.txt" || manual.Size != 3 || manual.SHA256 != wantSHA || manual.Missing || manual.Path != fileA || manual.Rel != fileA {
		t.Fatalf("arquivo manual inesperado: %+v", manual)
	}
	raw, _ := os.ReadFile(fileA)
	if string(raw) != "abc" {
		t.Fatalf("editor alterou o arquivo monitorado manual: %q", raw)
	}

	// Alteração do arquivo externo aparece no próximo Status.
	if err := os.WriteFile(fileA, []byte("conteudo maior"), 0o644); err != nil {
		t.Fatal(err)
	}
	st, _ = svc.Status()
	for _, f := range st.Files {
		if f.Manual {
			if f.Size != len("conteudo maior") || f.SHA256 != codec.Sha256Hex([]byte("conteudo maior")) {
				t.Fatalf("hash/tamanho manual não atualizou: %+v", f)
			}
		}
	}

	// Pasta e arquivo inexistente são rejeitados.
	if _, err := svc.AddMonitoredFiles([]string{otherDir}); err == nil {
		t.Fatal("adicionar pasta deveria falhar")
	}
	if _, err := svc.AddMonitoredFiles([]string{filepath.Join(otherDir, "nao-existe.txt")}); err == nil {
		t.Fatal("adicionar arquivo inexistente deveria falhar")
	}

	// Vários arquivos + arquivo removido do disco vira Missing.
	if added, err := svc.AddMonitoredFiles([]string{fileA, fileB}); err != nil || added != 1 {
		t.Fatalf("adicionar segundo arquivo: added=%d err=%v", added, err)
	}
	if err := os.Remove(fileB); err != nil {
		t.Fatal(err)
	}
	st, _ = svc.Status()
	missingSeen := false
	for _, f := range st.Files {
		if f.Manual && f.Name == "outro.bin" {
			missingSeen = f.Missing && f.SHA256 == ""
		}
	}
	if !missingSeen {
		t.Fatalf("arquivo removido deveria aparecer como ausente: %+v", st.Files)
	}

	// Remover individualmente e limpar tudo.
	if err := svc.RemoveMonitoredFile(fileB); err != nil {
		t.Fatalf("RemoveMonitoredFile: %v", err)
	}
	if err := svc.RemoveMonitoredFile(fileB); err == nil {
		t.Fatal("remover novamente deveria falhar")
	}
	st, _ = svc.Status()
	if len(st.Files) != baseCount+1 {
		t.Fatalf("após remover B: %d arquivos", len(st.Files))
	}
	if err := svc.ClearMonitoredFiles(); err != nil {
		t.Fatalf("ClearMonitoredFiles: %v", err)
	}
	st, _ = svc.Status()
	if len(st.Files) != baseCount {
		t.Fatalf("após limpar: %d arquivos, esperado %d", len(st.Files), baseCount)
	}
	if err := svc.ClearMonitoredFiles(); err != nil {
		t.Fatalf("limpar lista vazia: %v", err)
	}

	// Trocar a pasta do jogo: aceita raiz da pasta do jogo, resolve game/data,
	// limpa caches e mantém listas manuais separadas por diretório.
	otherGameRoot := t.TempDir()
	otherData := filepath.Join(otherGameRoot, "game", "data")
	if err := os.MkdirAll(filepath.Join(otherData, "database"), 0o755); err != nil {
		t.Fatal(err)
	}
	playersRaw, err := os.ReadFile(goldenPath("data", "players.bcd"))
	skipIfGoldenMissing(t, err)
	if err := os.WriteFile(filepath.Join(otherData, "database", "players.bcd"), playersRaw, 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.AddMonitoredFiles([]string{fileA}); err != nil {
		t.Fatal(err)
	}
	if err := svc.SetDataDir(filepath.Join(otherGameRoot, "nao-existe")); err == nil {
		t.Fatal("SetDataDir inválido deveria falhar")
	}
	if err := svc.SetDataDir(otherGameRoot); err != nil {
		t.Fatalf("SetDataDir raiz do jogo: %v", err)
	}
	resolved, err := svc.DataDir()
	if err != nil || filepath.Clean(resolved) != filepath.Clean(otherData) {
		t.Fatalf("DataDir=%q err=%v, esperado %q", resolved, err, otherData)
	}
	st, err = svc.Status()
	if err != nil {
		t.Fatal(err)
	}
	if len(st.Files) != 1 || st.Files[0].Name != "players.bcd" || st.Files[0].Manual {
		t.Fatalf("Status na nova pasta deveria ter só players.bcd: %+v", st.Files)
	}
	// Voltar à pasta original restaura a lista manual dela.
	if err := svc.SetDataDir(dir); err != nil {
		t.Fatal(err)
	}
	st, _ = svc.Status()
	manualCount := 0
	for _, f := range st.Files {
		if f.Manual {
			manualCount++
		}
	}
	if manualCount != 1 {
		t.Fatalf("lista manual da pasta original deveria ter 1 item, tem %d", manualCount)
	}
}

func TestServiceAudioLabels(t *testing.T) {
	dir, svc := setupAudioTemp(t)
	audioDir := filepath.Join(dir, "audio")
	labelsPath := filepath.Join(audioDir, audioLabelsFileName)
	musicRawBefore, _ := os.ReadFile(filepath.Join(audioDir, "music.txt"))
	dittyRawBefore, _ := os.ReadFile(filepath.Join(audioDir, "ditty.txt"))
	bankRawBefore, _ := os.ReadFile(filepath.Join(audioDir, "annoname.big"))

	catalog, err := svc.AudioCatalog()
	if err != nil {
		t.Fatalf("AudioCatalog: %v", err)
	}
	if catalog.LabelsFile != labelsPath {
		t.Fatalf("LabelsFile = %q, esperado %q", catalog.LabelsFile, labelsPath)
	}
	if _, err := os.Stat(labelsPath); !os.IsNotExist(err) {
		t.Fatalf("sidecar não deveria existir ainda: %v", err)
	}
	annoname := audioBankByKey(t, catalog, "annoname")
	if len(annoname.Entries) == 0 {
		t.Fatal("banco annoname sintético sem faixas")
	}
	entry := annoname.Entries[0]
	if entry.Title != "" || entry.CustomTitle != "" || entry.TitleSource != "none" {
		t.Fatalf("faixa sem manifesto deveria começar sem título: %+v", entry)
	}
	annonameSHA := annoname.SHA256

	// Grava um rótulo novo para faixa sem manifesto.
	res, err := svc.SaveAudioLabel("annoname", entry.Name, "  Locução do estádio\t— teste  ")
	if err != nil {
		t.Fatalf("SaveAudioLabel: %v", err)
	}
	if res.Title != "Locução do estádio — teste" || res.CustomTitle != res.Title || res.TitleSource != "custom" || res.ManifestTitle != "" {
		t.Fatalf("resultado inesperado: %+v", res)
	}
	if res.Backup != "" {
		t.Fatalf("primeira gravação não deveria ter backup: %q", res.Backup)
	}
	if res.SHA256 != codec.Sha256Hex(mustReadFile(t, labelsPath)) || res.Size == 0 {
		t.Fatalf("sha/tamanho do sidecar inesperado: %+v", res)
	}
	firstRaw := mustReadFile(t, labelsPath)
	var doc struct {
		Version int                          `json:"version"`
		Labels  map[string]map[string]string `json:"labels"`
	}
	if err := json.Unmarshal(firstRaw, &doc); err != nil {
		t.Fatalf("sidecar inválido: %v", err)
	}
	if doc.Version != 1 || doc.Labels["annoname"][entry.Name] != "Locução do estádio — teste" {
		t.Fatalf("sidecar inesperado: %+v", doc)
	}

	catalog, err = svc.AudioCatalog()
	if err != nil {
		t.Fatal(err)
	}
	annoname = audioBankByKey(t, catalog, "annoname")
	got := audioEntryByName(t, annoname, entry.Name)
	if got.Title != "Locução do estádio — teste" || got.TitleSource != "custom" || got.CustomTitle != got.Title {
		t.Fatalf("catálogo não refletiu o rótulo: %+v", got)
	}
	if annoname.SHA256 != annonameSHA {
		t.Fatal("SHA do banco mudou ao editar rótulo")
	}
	if len(catalog.Warnings) != 0 {
		t.Fatalf("avisos inesperados: %v", catalog.Warnings)
	}

	// Segundo rótulo: cria backup verificado do sidecar anterior.
	var secondName string
	for _, e := range annoname.Entries {
		if e.Name != entry.Name {
			secondName = e.Name
			break
		}
	}
	if secondName == "" {
		t.Fatal("annoname sintético precisa de duas faixas")
	}
	res2, err := svc.SaveAudioLabel("annoname", secondName, "Segundo rótulo")
	if err != nil {
		t.Fatalf("segundo SaveAudioLabel: %v", err)
	}
	if res2.Backup == "" {
		t.Fatal("segunda gravação deveria criar backup do sidecar")
	}
	backupRaw := mustReadFile(t, res2.Backup)
	if codec.Sha256Hex(backupRaw) != codec.Sha256Hex(firstRaw) {
		t.Fatal("backup do sidecar não contém a versão anterior")
	}
	if !strings.Contains(res2.Backup, "audio_textos") {
		t.Fatalf("nome do backup inesperado: %q", res2.Backup)
	}

	// Rótulo personalizado pode sobrescrever e depois restaurar título do manifesto.
	music := audioBankByKey(t, catalog, "music")
	var manifestEntry AudioEntryInfo
	for _, e := range music.Entries {
		if e.ManifestTitle != "" {
			manifestEntry = e
			break
		}
	}
	if manifestEntry.Name == "" {
		t.Fatal("banco music sintético sem título de manifesto")
	}
	if manifestEntry.TitleSource != "manifest" {
		t.Fatalf("faixa de manifesto deveria ter source=manifest: %+v", manifestEntry)
	}
	if res, err := svc.SaveAudioLabel("music", manifestEntry.Name, "Título provisório"); err != nil {
		t.Fatalf("override de manifesto: %v", err)
	} else if res.Title != "Título provisório" || res.TitleSource != "custom" || res.ManifestTitle != manifestEntry.ManifestTitle {
		t.Fatalf("override inesperado: %+v", res)
	}
	catalog, _ = svc.AudioCatalog()
	gotMusic := audioEntryByName(t, audioBankByKey(t, catalog, "music"), manifestEntry.Name)
	if gotMusic.Title != "Título provisório" || gotMusic.ManifestTitle != manifestEntry.ManifestTitle || gotMusic.TitleSource != "custom" {
		t.Fatalf("catálogo após override: %+v", gotMusic)
	}
	// Texto vazio remove o rótulo personalizado e volta ao manifesto.
	if res, err := svc.SaveAudioLabel("music", manifestEntry.Name, "   "); err != nil {
		t.Fatalf("remover override: %v", err)
	} else if res.CustomTitle != "" || res.Title != manifestEntry.ManifestTitle || res.TitleSource != "manifest" {
		t.Fatalf("remoção de override inesperada: %+v", res)
	}
	catalog, _ = svc.AudioCatalog()
	gotMusic = audioEntryByName(t, audioBankByKey(t, catalog, "music"), manifestEntry.Name)
	if gotMusic.Title != manifestEntry.ManifestTitle || gotMusic.CustomTitle != "" || gotMusic.TitleSource != "manifest" {
		t.Fatalf("catálogo após remover override: %+v", gotMusic)
	}
	// Os outros rótulos continuam no sidecar.
	doc.Labels = nil
	raw := mustReadFile(t, labelsPath)
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	if doc.Labels["music"] != nil || doc.Labels["annoname"][entry.Name] == "" || doc.Labels["annoname"][secondName] == "" {
		t.Fatalf("sidecar após remoções inesperado: %+v", doc)
	}

	// Rejeições não alteram o sidecar.
	rawBefore := mustReadFile(t, labelsPath)
	if _, err := svc.SaveAudioLabel("nao-existe", entry.Name, "x"); err == nil {
		t.Fatal("banco inválido deveria falhar")
	}
	if _, err := svc.SaveAudioLabel("annoname", "nao-existe.xma", "x"); err == nil {
		t.Fatal("faixa inválida deveria falhar")
	}
	if _, err := svc.SaveAudioLabel("annoname", entry.Name, strings.Repeat("a", 201)); err == nil {
		t.Fatal("rótulo > 200 caracteres deveria falhar")
	}
	if codec.Sha256Hex(mustReadFile(t, labelsPath)) != codec.Sha256Hex(rawBefore) {
		t.Fatal("sidecar mudou após tentativas inválidas")
	}

	// music.txt, ditty.txt e o banco .big nunca são alterados por rótulos.
	if string(mustReadFile(t, filepath.Join(audioDir, "music.txt"))) != string(musicRawBefore) ||
		string(mustReadFile(t, filepath.Join(audioDir, "ditty.txt"))) != string(dittyRawBefore) ||
		string(mustReadFile(t, filepath.Join(audioDir, "annoname.big"))) != string(bankRawBefore) {
		t.Fatal("rótulos alteraram manifesto ou banco .big")
	}

	// Sidecar corrompido: catálogo avisa e SaveAudioLabel se recusa a sobrescrever.
	if err := os.WriteFile(labelsPath, []byte("{ isto não é json"), 0o644); err != nil {
		t.Fatal(err)
	}
	corruptRaw := mustReadFile(t, labelsPath)
	catalog, err = svc.AudioCatalog()
	if err != nil {
		t.Fatalf("AudioCatalog com sidecar corrompido: %v", err)
	}
	foundWarning := false
	for _, w := range catalog.Warnings {
		if strings.Contains(w, audioLabelsFileName) {
			foundWarning = true
		}
	}
	if !foundWarning {
		t.Fatalf("catálogo deveria avisar sobre sidecar corrompido: %v", catalog.Warnings)
	}
	if _, err := svc.SaveAudioLabel("annoname", entry.Name, "x"); err == nil || !strings.Contains(err.Error(), "inválido") {
		t.Fatalf("gravar sobre sidecar corrompido deveria falhar: %v", err)
	}
	if codec.Sha256Hex(mustReadFile(t, labelsPath)) != codec.Sha256Hex(corruptRaw) {
		t.Fatal("sidecar corrompido foi sobrescrito")
	}
}

func mustReadFile(t *testing.T, path string) []byte {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("ler %s: %v", path, err)
	}
	return raw
}

package services

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"thebigs2editor/internal/codec"
)

func setupTextsTemp(t *testing.T) (string, *EditorService) {
	t.Helper()
	dir := t.TempDir()
	for _, sub := range []string{"database", "frontend", "audio"} {
		if err := os.MkdirAll(filepath.Join(dir, sub), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	copyGolden := func(goldenRel, destRel string) {
		raw, err := os.ReadFile(goldenPath(strings.Split(filepath.ToSlash(goldenRel), "/")...))
		skipIfGoldenMissing(t, err)
		if err := os.WriteFile(filepath.Join(dir, filepath.FromSlash(destRel)), raw, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	copyGolden("data/players.bcd", "database/players.bcd")
	copyGolden("data/frontend/globstr.bcs", "frontend/globstr.bcs")
	copyGolden("data/audio/music.txt", "audio/music.txt")
	copyGolden("data/audio/ditty.txt", "audio/ditty.txt")
	svc := NewEditorService()
	if err := svc.SetDataDir(dir); err != nil {
		t.Fatal(err)
	}
	return dir, svc
}

type goldenGameTextFile struct {
	Count  int    `json:"count"`
	Size   int    `json:"size"`
	SHA256 string `json:"sha256"`
}

func TestGameTextsLoadsGoldenFiles(t *testing.T) {
	dir, svc := setupTextsTemp(t)
	rawGolden, err := os.ReadFile(goldenPath("gametext.json"))
	skipIfGoldenMissing(t, err)
	var golden struct {
		Globstr goldenGameTextFile `json:"globstr"`
		Music   goldenGameTextFile `json:"music"`
		Ditty   goldenGameTextFile `json:"ditty"`
	}
	if err := json.Unmarshal(rawGolden, &golden); err != nil {
		t.Fatal(err)
	}

	texts, err := svc.GameTexts()
	if err != nil {
		t.Fatalf("GameTexts: %v", err)
	}
	if len(texts.Warnings) != 0 {
		t.Fatalf("avisos inesperados: %v", texts.Warnings)
	}
	if len(texts.Globals) != golden.Globstr.Count || texts.GlobalsSHA256 != golden.Globstr.SHA256 || texts.GlobalsSize != golden.Globstr.Size {
		t.Fatalf("globstr divergente: %d entradas, %d bytes, sha %s", len(texts.Globals), texts.GlobalsSize, texts.GlobalsSHA256)
	}
	if len(texts.Music) != golden.Music.Count || texts.MusicSHA256 != golden.Music.SHA256 || texts.MusicSize != golden.Music.Size {
		t.Fatalf("music divergente: %d faixas, %d bytes, sha %s", len(texts.Music), texts.MusicSize, texts.MusicSHA256)
	}
	if len(texts.Ditty) != golden.Ditty.Count || texts.DittySHA256 != golden.Ditty.SHA256 || texts.DittySize != golden.Ditty.Size {
		t.Fatalf("ditty divergente: %d entradas, %d bytes, sha %s", len(texts.Ditty), texts.DittySize, texts.DittySHA256)
	}
	if texts.GlobalsPath != filepath.Join(dir, "frontend", "globstr.bcs") ||
		texts.MusicPath != filepath.Join(dir, "audio", "music.txt") ||
		texts.DittyPath != filepath.Join(dir, "audio", "ditty.txt") {
		t.Fatalf("caminhos inesperados: %q %q %q", texts.GlobalsPath, texts.MusicPath, texts.DittyPath)
	}
	first := texts.Globals[0]
	if first.Key == 0 && first.Text == "" {
		t.Fatalf("primeira entrada global vazia: %+v", first)
	}
	if texts.Music[0].Name == "" || texts.Music[0].Artist == "" {
		t.Fatalf("primeira música incompleta: %+v", texts.Music[0])
	}
	if texts.Ditty[0].Text == "" {
		t.Fatalf("primeiro walk-up vazio: %+v", texts.Ditty[0])
	}
}

func TestGameTextsWarnsOnMissingFiles(t *testing.T) {
	dir, svc := setupTextsTemp(t)
	if err := os.Remove(filepath.Join(dir, "audio", "ditty.txt")); err != nil {
		t.Fatal(err)
	}
	texts, err := svc.GameTexts()
	if err != nil {
		t.Fatalf("GameTexts: %v", err)
	}
	if len(texts.Warnings) != 1 || !strings.Contains(texts.Warnings[0], "ditty.txt") {
		t.Fatalf("esperado 1 aviso de ditty.txt, veio %v", texts.Warnings)
	}
	if len(texts.Globals) == 0 || len(texts.Music) == 0 || len(texts.Ditty) != 0 {
		t.Fatalf("arquivos restantes deveriam carregar: %d/%d/%d", len(texts.Globals), len(texts.Music), len(texts.Ditty))
	}
}

func TestSaveGameTextsWritesBackupsAndGuards(t *testing.T) {
	dir, svc := setupTextsTemp(t)
	texts, err := svc.GameTexts()
	if err != nil {
		t.Fatal(err)
	}
	globPath := filepath.Join(dir, "frontend", "globstr.bcs")
	musicPath := filepath.Join(dir, "audio", "music.txt")
	dittyPath := filepath.Join(dir, "audio", "ditty.txt")
	origGlob, _ := os.ReadFile(globPath)
	origMusic, _ := os.ReadFile(musicPath)
	origDitty, _ := os.ReadFile(dittyPath)

	editKey := texts.Globals[0].Key
	newText := "Texto de teste maior para validar o recálculo de offsets."
	editMID := texts.Music[0].MID
	editDID := texts.Ditty[0].DID

	req := GameTextEdits{
		Globals:       []GlobalTextEdit{{Key: editKey, Text: newText}},
		Music:         []MusicTextEdit{{MID: editMID, Fields: map[string]string{"name": "Faixa Editada", "album": "Álbum Editado"}}},
		Ditty:         []DittyTextEdit{{DID: editDID, Text: "Walk-up editado com tamanho diferente"}},
		GlobalsSHA256: texts.GlobalsSHA256,
		MusicSHA256:   texts.MusicSHA256,
		DittySHA256:   texts.DittySHA256,
	}
	res, err := svc.SaveGameTexts(req)
	if err != nil {
		t.Fatalf("SaveGameTexts: %v", err)
	}
	if res.Count != 3 || res.Globals == nil || res.Music == nil || res.Ditty == nil {
		t.Fatalf("resultado inesperado: %+v", res)
	}
	if res.Globals.Count != 1 || res.Music.Count != 1 || res.Ditty.Count != 1 {
		t.Fatalf("contagens inesperadas: %+v", res)
	}
	for _, item := range []struct {
		path string
		orig []byte
		save *TextFileSave
		file string
	}{
		{globPath, origGlob, res.Globals, "globstr.bcs"},
		{musicPath, origMusic, res.Music, "music.txt"},
		{dittyPath, origDitty, res.Ditty, "ditty.txt"},
	} {
		saved, err := os.ReadFile(item.path)
		if err != nil {
			t.Fatal(err)
		}
		if bytes.Equal(saved, item.orig) {
			t.Fatalf("%s não foi alterado", item.file)
		}
		if item.save.File != item.file || item.save.Size != len(saved) || item.save.SHA256 != codec.Sha256Hex(saved) {
			t.Fatalf("metadados de %s inconsistentes: %+v", item.file, item.save)
		}
		if !strings.Contains(filepath.Base(item.save.Backup), ".bak_editor_") {
			t.Fatalf("backup de %s com nome inesperado: %s", item.file, item.save.Backup)
		}
		backup, err := os.ReadFile(item.save.Backup)
		if err != nil || !bytes.Equal(backup, item.orig) {
			t.Fatalf("backup de %s difere do original: %v", item.file, err)
		}
	}

	// O restante do conteúdo deve permanecer coerente após a gravação.
	after, err := svc.GameTexts()
	if err != nil {
		t.Fatal(err)
	}
	foundGlobal := false
	for _, item := range after.Globals {
		if item.Key == editKey {
			foundGlobal = true
			if item.Text != newText {
				t.Fatalf("texto gravado = %q", item.Text)
			}
		}
	}
	if !foundGlobal {
		t.Fatalf("chave %d sumiu do globstr", editKey)
	}
	for _, item := range after.Music {
		if item.MID == editMID {
			if item.Name != "Faixa Editada" || item.Album != "Álbum Editado" || item.Artist != texts.Music[0].Artist {
				t.Fatalf("música gravada inesperada: %+v", item)
			}
		}
	}
	for _, item := range after.Ditty {
		if item.DID == editDID && item.Text != "Walk-up editado com tamanho diferente" {
			t.Fatalf("walk-up gravado inesperado: %+v", item)
		}
	}
	if after.GlobalsSHA256 != res.Globals.SHA256 || after.MusicSHA256 != res.Music.SHA256 || after.DittySHA256 != res.Ditty.SHA256 {
		t.Fatalf("hash recarregado difere do salvo")
	}

	// Hash desatualizado: nada pode ser sobrescrito.
	staleReq := GameTextEdits{
		Globals:       []GlobalTextEdit{{Key: editKey, Text: "não deve gravar"}},
		GlobalsSHA256: texts.GlobalsSHA256,
	}
	if _, err := svc.SaveGameTexts(staleReq); err == nil || !strings.Contains(err.Error(), "mudou desde que foi aberto") {
		t.Fatalf("esperado erro de hash desatualizado, veio %v", err)
	}
	still, _ := os.ReadFile(globPath)
	after2, _ := svc.GameTexts()
	if codec.Sha256Hex(still) != after.GlobalsSHA256 {
		t.Fatalf("arquivo mudou após tentativa com hash desatualizado")
	}
	if _, err := svc.SaveGameTexts(GameTextEdits{}); err == nil {
		t.Fatal("pedido vazio deveria falhar")
	}

	// Caractere fora do Windows-1252 e duplicata são recusados sem tocar no arquivo.
	if _, err := svc.SaveGameTexts(GameTextEdits{
		Globals:       []GlobalTextEdit{{Key: editKey, Text: "日本語"}},
		GlobalsSHA256: after2.GlobalsSHA256,
	}); err == nil || !strings.Contains(err.Error(), "Windows-1252") {
		t.Fatalf("esperado erro de Windows-1252, veio %v", err)
	}
	if _, err := svc.SaveGameTexts(GameTextEdits{
		Ditty:       []DittyTextEdit{{DID: editDID, Text: "a"}, {DID: editDID, Text: "b"}},
		DittySHA256: after2.DittySHA256,
	}); err == nil || !strings.Contains(err.Error(), "mais de uma vez") {
		t.Fatalf("esperado erro de duplicata, veio %v", err)
	}
	if _, err := svc.SaveGameTexts(GameTextEdits{
		Globals: []GlobalTextEdit{{Key: editKey, Text: "x"}},
	}); err == nil {
		t.Fatal("hash vazio deveria falhar")
	}
}

func TestLanguagePackagesSaveListActivate(t *testing.T) {
	dir, svc := setupTextsTemp(t)
	globPath := filepath.Join(dir, "frontend", "globstr.bcs")
	origGlob, _ := os.ReadFile(globPath)

	saved, err := svc.SaveLanguagePackage("pt-br", false)
	if err != nil {
		t.Fatalf("SaveLanguagePackage: %v", err)
	}
	wantPkg := filepath.Join(dir, "textos_idiomas", "globstr_pt-br.bcs")
	if saved != wantPkg {
		t.Fatalf("pacote salvo em %q, esperado %q", saved, wantPkg)
	}
	pkgData, err := os.ReadFile(wantPkg)
	if err != nil || !bytes.Equal(pkgData, origGlob) {
		t.Fatalf("pacote deveria ser cópia exata do globstr: %v", err)
	}
	if _, err := svc.SaveLanguagePackage("pt-br", false); err == nil || !strings.Contains(err.Error(), "já existe") {
		t.Fatalf("sobrescrita sem confirmação deveria falhar: %v", err)
	}
	if _, err := svc.SaveLanguagePackage("!!!", false); err == nil {
		t.Fatal("nome inválido deveria falhar")
	}

	// Cria outro pacote sintético com conteúdo válido diferente.
	other, err := codec.LoadGlobalStrings(goldenPath("data", "frontend", "globstr.bcs"))
	if err != nil {
		t.Fatal(err)
	}
	alt, err := other.WithEdits(map[int]string{other.Keys[0]: "Pacote alternativo"})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "textos_idiomas", "globstr_en.bcs"), alt, 0o644); err != nil {
		t.Fatal(err)
	}
	names, err := svc.LanguagePackages()
	if err != nil {
		t.Fatal(err)
	}
	if len(names) != 2 || names[0] != "en" || names[1] != "pt-br" {
		t.Fatalf("pacotes listados = %v", names)
	}

	// Ativa o pacote "en": substitui globstr.bcs com backup verificado.
	act, err := svc.ActivateLanguagePackage("en")
	if err != nil {
		t.Fatalf("ActivateLanguagePackage: %v", err)
	}
	if act.File != "globstr.bcs" || act.SHA256 != codec.Sha256Hex(alt) || act.Size != len(alt) || act.Count != other.Len() {
		t.Fatalf("resultado de ativação inesperado: %+v", act)
	}
	backup, err := os.ReadFile(act.Backup)
	if err != nil || !bytes.Equal(backup, origGlob) {
		t.Fatalf("backup da ativação difere do globstr original: %v", err)
	}
	now, _ := os.ReadFile(globPath)
	if !bytes.Equal(now, alt) {
		t.Fatalf("globstr.bcs não foi substituído pelo pacote")
	}
	if _, err := svc.ActivateLanguagePackage("inexistente"); err == nil {
		t.Fatal("pacote inexistente deveria falhar")
	}
	if _, err := svc.ActivateLanguagePackage(""); err == nil {
		t.Fatal("nome vazio deveria falhar")
	}

	// Pacote inválido nunca pode substituir o globstr atual.
	if err := os.WriteFile(filepath.Join(dir, "textos_idiomas", "globstr_bad.bcs"), []byte("lixo"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.ActivateLanguagePackage("bad"); err == nil {
		t.Fatal("pacote inválido deveria falhar")
	}
	still, _ := os.ReadFile(globPath)
	if !bytes.Equal(still, alt) {
		t.Fatalf("globstr mudou após tentativa de ativar pacote inválido")
	}
}

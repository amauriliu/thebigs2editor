package services

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func fakeGameData(t *testing.T, root string) string {
	t.Helper()
	dataDir := filepath.Join(root, "game", "data")
	if err := os.MkdirAll(filepath.Join(dataDir, "database"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dataDir, "database", "players.bcd"), []byte("fake"), 0o644); err != nil {
		t.Fatal(err)
	}
	return dataDir
}

func TestUseDataDirRemembersFolderForNextLaunch(t *testing.T) {
	cfgPath := filepath.Join(t.TempDir(), "game_dir.json")
	t.Setenv("TB2_GAME_DIR_CONFIG", cfgPath)
	t.Setenv("TB2_GAME_DATA", "")

	gameRoot := filepath.Join(t.TempDir(), "The Bigs 2")
	wantData := fakeGameData(t, gameRoot)

	svc := NewEditorService()
	resolved, err := svc.UseDataDir(gameRoot)
	if err != nil {
		t.Fatalf("UseDataDir: %v", err)
	}
	if filepath.Clean(resolved) != filepath.Clean(wantData) {
		t.Fatalf("resolved = %q, esperado %q", resolved, wantData)
	}

	raw, err := os.ReadFile(cfgPath)
	if err != nil {
		t.Fatalf("ler configuração salva: %v", err)
	}
	var saved gameDirConfig
	if err := json.Unmarshal(raw, &saved); err != nil {
		t.Fatalf("configuração salva inválida: %v", err)
	}
	if filepath.Clean(saved.DataDir) != filepath.Clean(wantData) {
		t.Fatalf("pasta salva = %q, esperado %q", saved.DataDir, wantData)
	}

	// Simula uma nova abertura do editor: o novo serviço encontra a pasta sem
	// receber SetDataDir nem variável de ambiente.
	fresh := NewEditorService()
	got, err := fresh.resolve()
	if err != nil {
		t.Fatalf("resolve após reabrir: %v", err)
	}
	if filepath.Clean(got) != filepath.Clean(wantData) {
		t.Fatalf("pasta lembrada = %q, esperado %q", got, wantData)
	}
	if notice := fresh.takeRememberNotice(); notice != "" {
		t.Fatalf("sem aviso esperado após salvar com sucesso, veio %q", notice)
	}
}

func TestUseDataDirAcceptsParentFolderAndInvalidKeepsPrevious(t *testing.T) {
	cfgPath := filepath.Join(t.TempDir(), "game_dir.json")
	t.Setenv("TB2_GAME_DIR_CONFIG", cfgPath)
	t.Setenv("TB2_GAME_DATA", "")

	parent := filepath.Join(t.TempDir(), "common")
	gameRoot := filepath.Join(parent, "The Bigs 2")
	wantData := fakeGameData(t, gameRoot)

	svc := NewEditorService()
	got, err := svc.UseDataDir(parent)
	if err != nil {
		t.Fatalf("UseDataDir na pasta mãe: %v", err)
	}
	if filepath.Clean(got) != filepath.Clean(wantData) {
		t.Fatalf("resolved = %q, esperado %q", got, wantData)
	}

	invalid := filepath.Join(t.TempDir(), "Downloads")
	if err := os.MkdirAll(invalid, 0o755); err != nil {
		t.Fatal(err)
	}
	_, err = svc.UseDataDir(invalid)
	if err == nil {
		t.Fatal("UseDataDir em pasta sem o jogo deveria falhar")
	}
	if !strings.Contains(err.Error(), "não parece ser a do The Bigs 2") {
		t.Fatalf("erro deveria explicar em linguagem simples, veio: %v", err)
	}

	fresh := NewEditorService()
	after, err := fresh.resolve()
	if err != nil {
		t.Fatalf("resolve após tentativa inválida: %v", err)
	}
	if filepath.Clean(after) != filepath.Clean(wantData) {
		t.Fatalf("tentativa inválida mudou a pasta lembrada: %q, esperado %q", after, wantData)
	}
}

func TestGameDataEnvOverridesRememberedFolderAndStaleConfigIsIgnored(t *testing.T) {
	cfgPath := filepath.Join(t.TempDir(), "game_dir.json")
	t.Setenv("TB2_GAME_DIR_CONFIG", cfgPath)

	rememberedRoot := filepath.Join(t.TempDir(), "The Bigs 2")
	rememberedData := fakeGameData(t, rememberedRoot)
	envRoot := filepath.Join(t.TempDir(), "Outro The Bigs 2")
	envData := fakeGameData(t, envRoot)

	svc := NewEditorService()
	if _, err := svc.UseDataDir(rememberedRoot); err != nil {
		t.Fatalf("UseDataDir: %v", err)
	}

	// TB2_GAME_DATA é uma escolha explícita e vence a pasta lembrada.
	t.Setenv("TB2_GAME_DATA", envData)
	fresh := NewEditorService()
	got, err := fresh.resolve()
	if err != nil {
		t.Fatalf("resolve com TB2_GAME_DATA: %v", err)
	}
	if filepath.Clean(got) != filepath.Clean(envData) {
		t.Fatalf("TB2_GAME_DATA deveria vencer a pasta lembrada: %q, esperado %q", got, envData)
	}

	// Configuração apontando para pasta que não existe mais é ignorada.
	stale, err := json.Marshal(gameDirConfig{DataDir: filepath.Join(t.TempDir(), "movida", "game", "data")})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(cfgPath, stale, 0o644); err != nil {
		t.Fatal(err)
	}
	if saved := loadSavedGameDir(); saved != "" {
		t.Fatalf("pasta lembrada inválida deveria ser ignorada, veio %q", saved)
	}
	_ = rememberedData
}

func TestUseDataDirWarnsWhenChoiceCannotBeRemembered(t *testing.T) {
	// Usa uma pasta como caminho do arquivo de configuração: a gravação falha,
	// mas a pasta escolhida continua valendo nesta sessão e o aviso aparece.
	badCfg := t.TempDir()
	t.Setenv("TB2_GAME_DIR_CONFIG", badCfg)
	t.Setenv("TB2_GAME_DATA", "")

	gameRoot := filepath.Join(t.TempDir(), "The Bigs 2")
	wantData := fakeGameData(t, gameRoot)

	svc := NewEditorService()
	got, err := svc.UseDataDir(gameRoot)
	if err != nil {
		t.Fatalf("UseDataDir deveria continuar funcionando sem lembrar: %v", err)
	}
	if filepath.Clean(got) != filepath.Clean(wantData) {
		t.Fatalf("resolved = %q, esperado %q", got, wantData)
	}
	notice := svc.takeRememberNotice()
	if !strings.Contains(notice, "não consegui lembrá-la") {
		t.Fatalf("aviso deveria explicar que a pasta não será lembrada, veio %q", notice)
	}
	if again := svc.takeRememberNotice(); again != "" {
		t.Fatalf("aviso deveria ser entregue uma única vez, veio %q", again)
	}
}

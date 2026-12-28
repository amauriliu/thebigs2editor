package services

import (
	"os"
	"path/filepath"
	"testing"
)

// TestMain isola o arquivo que lembra a pasta do jogo para que nenhum teste
// leia ou grave a escolha real do usuário em %APPDATA%\TheBigs2Editor.
func TestMain(m *testing.M) {
	if os.Getenv("TB2_GAME_DIR_CONFIG") == "" {
		dir, err := os.MkdirTemp("", "tb2-game-dir-test-")
		if err != nil {
			os.Exit(1)
		}
		_ = os.Setenv("TB2_GAME_DIR_CONFIG", filepath.Join(dir, "game_dir.json"))
		code := m.Run()
		_ = os.RemoveAll(dir)
		os.Exit(code)
	}
	os.Exit(m.Run())
}

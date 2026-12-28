package services

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// gameDirConfig guarda a pasta do jogo escolhida pelo usuário no editor.
// Fica separado de settings.json e dos dados do jogo; TB2_GAME_DIR_CONFIG
// permite redirecionar o arquivo em testes.
type gameDirConfig struct {
	DataDir string `json:"dataDir"`
}

func gameDirConfigPath() string {
	if p := strings.TrimSpace(os.Getenv("TB2_GAME_DIR_CONFIG")); p != "" {
		return p
	}
	base, err := os.UserConfigDir()
	if err != nil || strings.TrimSpace(base) == "" {
		base = os.TempDir()
	}
	return filepath.Join(base, "TheBigs2Editor", "game_dir.json")
}

// loadSavedGameDir devolve a pasta game/data lembrada pelo editor, ou "" se o
// arquivo não existir, estiver inválido ou apontar para uma pasta que não
// contém mais os dados do jogo (ex.: pasta movida ou desinstalada).
func loadSavedGameDir() string {
	raw, err := os.ReadFile(gameDirConfigPath())
	if err != nil || strings.TrimSpace(string(raw)) == "" {
		return ""
	}
	var cfg gameDirConfig
	if err := json.Unmarshal(raw, &cfg); err != nil {
		return ""
	}
	resolved, ok := resolveGameDataCandidate(cfg.DataDir)
	if !ok {
		return ""
	}
	return resolved
}

// saveGameDir grava atomicamente a pasta do jogo escolhida pelo usuário.
func saveGameDir(dir string) error {
	resolved, ok := resolveGameDataCandidate(dir)
	if !ok {
		return fmt.Errorf("pasta do jogo inválida: %s", dir)
	}
	raw, err := json.MarshalIndent(gameDirConfig{DataDir: resolved}, "", "  ")
	if err != nil {
		return err
	}
	raw = append(raw, '\n')
	return writeNewFileAtomic(gameDirConfigPath(), raw, func(b []byte) error {
		var check gameDirConfig
		return json.Unmarshal(b, &check)
	})
}

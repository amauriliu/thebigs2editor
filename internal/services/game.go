// Package services expõe ao frontend (Wails) as operações do editor.
package services

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
)

const GameProcess = "thebigs2.exe"

// GameDataDir procura o diretório game/data a partir de:
//  1. variável de ambiente TB2_GAME_DATA (caminho do próprio data);
//  2. diretório do executável e seus pais (até 8 níveis);
//  3. diretório de trabalho atual e seus pais.
func GameDataDir() (string, error) {
	if env := strings.TrimSpace(os.Getenv("TB2_GAME_DATA")); env != "" {
		if hasGameData(env) {
			return env, nil
		}
		return "", fmt.Errorf("TB2_GAME_DATA aponta para um diretório sem game/data válido: %s", env)
	}
	var starts []string
	if exe, err := os.Executable(); err == nil {
		starts = append(starts, filepath.Dir(exe))
	}
	if cwd, err := os.Getwd(); err == nil {
		starts = append(starts, cwd)
	}
	for _, start := range starts {
		dir := start
		for level := 0; level < 9; level++ {
			if hasGameData(dir) {
				return dir, nil
			}
			candidate := filepath.Join(dir, "game", "data")
			if hasGameData(candidate) {
				return candidate, nil
			}
			parent := filepath.Dir(dir)
			if parent == dir {
				break
			}
			dir = parent
		}
	}
	return "", fmt.Errorf("não encontrei game/data (players.bcd) a partir do executável nem da pasta atual; defina TB2_GAME_DATA")
}

func hasGameData(dir string) bool {
	if dir == "" {
		return false
	}
	info, err := os.Stat(filepath.Join(dir, "database", "players.bcd"))
	return err == nil && !info.IsDir()
}

// GameRunning verifica se thebigs2.exe está em execução.
// known=false significa que não foi possível verificar (tasklist ausente etc.).
func GameRunning() (running bool, known bool) {
	if runtime.GOOS != "windows" {
		return false, false
	}
	tasklist, err := exec.LookPath("tasklist")
	if err != nil {
		return false, false
	}
	cmd := exec.Command(tasklist, "/FI", "IMAGENAME eq "+GameProcess)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000} // CREATE_NO_WINDOW
	out, err := cmd.Output()
	if err != nil {
		return false, false
	}
	return strings.Contains(strings.ToLower(string(out)), GameProcess), true
}

func ensureGameClosed() error {
	running, known := GameRunning()
	if !known {
		return fmt.Errorf("não consegui confirmar se %s está aberto (tasklist indisponível). Feche o jogo e tente novamente.", GameProcess)
	}
	if running {
		return fmt.Errorf("o The Bigs 2 (%s) está em execução. Feche o jogo antes de gravar — o recomp pode reler os arquivos e a gravação seria perdida ou inconsistente.", GameProcess)
	}
	return nil
}

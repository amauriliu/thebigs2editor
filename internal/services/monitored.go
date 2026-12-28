package services

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/wailsapp/wails/v3/pkg/application"

	"thebigs2editor/internal/codec"
)

// Arquivos monitorados manuais: o usuário pode apontar arquivos de outros
// locais para acompanhar tamanho/SHA-256 na tela inicial sem que o editor
// jamais escreva neles. A lista fica em um JSON de configuração do usuário,
// separada por diretório game/data (assim pastas de teste não herdam a lista
// da instalação real). TB2_MONITORED_CONFIG permite redirecionar o arquivo.

type monitoredConfig struct {
	Dirs    map[string][]string          `json:"dirs"`
	Origins map[string]map[string]string `json:"origins,omitempty"`
}

func monitoredConfigPath() string {
	if p := strings.TrimSpace(os.Getenv("TB2_MONITORED_CONFIG")); p != "" {
		return p
	}
	base, err := os.UserConfigDir()
	if err != nil || strings.TrimSpace(base) == "" {
		base = os.TempDir()
	}
	return filepath.Join(base, "TheBigs2Editor", "monitored_files.json")
}

func normalizeMonitoredPath(path string) string {
	path = strings.TrimSpace(path)
	if path == "" {
		return ""
	}
	if abs, err := filepath.Abs(path); err == nil {
		path = abs
	}
	return filepath.Clean(path)
}

func loadMonitoredConfig() (monitoredConfig, []byte, bool, error) {
	path := monitoredConfigPath()
	raw, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return monitoredConfig{Dirs: map[string][]string{}}, nil, false, nil
		}
		return monitoredConfig{}, nil, false, err
	}
	cfg := monitoredConfig{}
	if strings.TrimSpace(string(raw)) != "" {
		if err := json.Unmarshal(raw, &cfg); err != nil {
			return monitoredConfig{}, raw, true, fmt.Errorf("configuração de arquivos monitorados inválida (%s): %v", path, err)
		}
	}
	if cfg.Dirs == nil {
		cfg.Dirs = map[string][]string{}
	}
	if cfg.Origins == nil {
		cfg.Origins = map[string]map[string]string{}
	}
	return cfg, raw, true, nil
}

func writeMonitoredConfig(cfg monitoredConfig) error {
	if cfg.Dirs == nil {
		cfg.Dirs = map[string][]string{}
	}
	if cfg.Origins == nil {
		cfg.Origins = map[string]map[string]string{}
	}
	candidate, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	candidate = append(candidate, '\n')
	return writeNewFileAtomic(monitoredConfigPath(), candidate, func(b []byte) error {
		var check monitoredConfig
		return json.Unmarshal(b, &check)
	})
}

func (s *EditorService) manualMonitoredPaths(dir string) ([]string, error) {
	if strings.TrimSpace(dir) == "" {
		return nil, nil
	}
	cfg, _, _, err := loadMonitoredConfig()
	if err != nil {
		return nil, err
	}
	return append([]string(nil), cfg.Dirs[filepath.Clean(dir)]...), nil
}

func (s *EditorService) saveManualMonitoredPaths(dir string, paths []string) error {
	cfg, _, _, err := loadMonitoredConfig()
	if err != nil {
		return err
	}
	key := filepath.Clean(dir)
	if len(paths) == 0 {
		delete(cfg.Dirs, key)
	} else {
		seen := map[string]bool{}
		clean := make([]string, 0, len(paths))
		for _, p := range paths {
			p = normalizeMonitoredPath(p)
			if p == "" || seen[strings.ToLower(p)] {
				continue
			}
			seen[strings.ToLower(p)] = true
			clean = append(clean, p)
		}
		sort.Strings(clean)
		cfg.Dirs[key] = clean
	}
	return writeMonitoredConfig(cfg)
}

func (s *EditorService) manualFileInfos(dir string) []FileInfo {
	paths, err := s.manualMonitoredPaths(dir)
	if err != nil {
		return nil
	}
	out := make([]FileInfo, 0, len(paths))
	for _, p := range paths {
		info := FileInfo{
			Name:   filepath.Base(p),
			Rel:    p,
			Path:   p,
			Manual: true,
		}
		raw, readErr := os.ReadFile(p)
		if readErr != nil {
			info.Missing = true
		} else {
			info.Size = len(raw)
			info.SHA256 = codec.Sha256Hex(raw)
		}
		out = append(out, info)
	}
	return out
}

// AddMonitoredFiles adiciona arquivos escolhidos manualmente à lista de
// arquivos monitorados do diretório do jogo atual. Apenas lê os arquivos.
func (s *EditorService) AddMonitoredFiles(paths []string) (int, error) {
	dir, err := s.resolve()
	if err != nil {
		return 0, err
	}
	existing, err := s.manualMonitoredPaths(dir)
	if err != nil {
		return 0, err
	}
	seen := map[string]bool{}
	for _, p := range existing {
		seen[strings.ToLower(normalizeMonitoredPath(p))] = true
	}
	added := 0
	for _, raw := range paths {
		p := normalizeMonitoredPath(raw)
		if p == "" {
			continue
		}
		st, statErr := os.Stat(p)
		if statErr != nil {
			return 0, fmt.Errorf("não foi possível acessar %s: %v", p, statErr)
		}
		if st.IsDir() {
			return 0, fmt.Errorf("%s é uma pasta; escolha um arquivo", p)
		}
		key := strings.ToLower(p)
		if seen[key] {
			continue
		}
		seen[key] = true
		existing = append(existing, p)
		added++
	}
	if added == 0 {
		return 0, nil
	}
	if err := s.saveManualMonitoredPaths(dir, existing); err != nil {
		return 0, err
	}
	return added, nil
}

// PickMonitoredFiles abre o diálogo nativo (múltipla seleção) e adiciona os
// arquivos escolhidos aos arquivos monitorados manuais.
func (s *EditorService) PickMonitoredFiles() (int, error) {
	if _, err := s.resolve(); err != nil {
		return 0, err
	}
	app := application.Get()
	if app == nil || app.Dialog == nil {
		return 0, fmt.Errorf("diálogo nativo indisponível")
	}
	dlg := app.Dialog.OpenFile()
	dlg.SetOptions(&application.OpenFileDialogOptions{
		Title:                   "Adicionar arquivos monitorados (somente leitura)",
		CanChooseFiles:          true,
		CanChooseDirectories:    false,
		AllowsMultipleSelection: true,
	})
	paths, err := dlg.AddFilter("Todos os arquivos", "*.*").PromptForMultipleSelection()
	if err != nil {
		if dialogCancelled(err) {
			return 0, nil
		}
		return 0, err
	}
	if len(paths) == 0 {
		return 0, nil
	}
	return s.AddMonitoredFiles(paths)
}

// RemoveMonitoredFile remove um arquivo da lista manual (não apaga o arquivo).
func (s *EditorService) RemoveMonitoredFile(path string) error {
	dir, err := s.resolve()
	if err != nil {
		return err
	}
	target := strings.ToLower(normalizeMonitoredPath(path))
	existing, err := s.manualMonitoredPaths(dir)
	if err != nil {
		return err
	}
	kept := make([]string, 0, len(existing))
	found := false
	for _, p := range existing {
		if strings.ToLower(normalizeMonitoredPath(p)) == target || strings.ToLower(p) == target {
			found = true
			continue
		}
		kept = append(kept, p)
	}
	if !found {
		return fmt.Errorf("arquivo monitorado não encontrado: %s", path)
	}
	return s.saveManualMonitoredPaths(dir, kept)
}

// ClearMonitoredFiles remove todos os arquivos monitorados manuais do
// diretório do jogo atual (os 5 .bcd automáticos continuam).
func (s *EditorService) ClearMonitoredFiles() error {
	dir, err := s.resolve()
	if err != nil {
		return err
	}
	return s.saveManualMonitoredPaths(dir, nil)
}

// gameDataAt procura os dados do jogo em uma pasta e em suas vizinhas
// imediatas conhecidas: a própria pasta (game/data), uma subpasta data, uma
// subpasta game/data ou uma subpasta game.
func gameDataAt(path string) (string, bool) {
	for _, c := range []string{
		path,
		filepath.Join(path, "data"),
		filepath.Join(path, "game", "data"),
		filepath.Join(path, "game"),
	} {
		if hasGameData(c) {
			return c, true
		}
	}
	return "", false
}

// resolveGameDataCandidate aceita a pasta game/data, a pasta do jogo (que
// contenha data/database/players.bcd ou game/data/database/players.bcd) e
// também uma pasta mãe (ex.: "common" da Steam) que tenha a pasta do jogo como
// filha direta. Assim é mais difícil o usuário escolher a pasta errada por um
// nível.
func resolveGameDataCandidate(path string) (string, bool) {
	path = normalizeMonitoredPath(path)
	if path == "" {
		return "", false
	}
	if resolved, ok := gameDataAt(path); ok {
		return resolved, true
	}
	entries, err := os.ReadDir(path)
	if err != nil {
		return "", false
	}
	checked := 0
	for _, entry := range entries {
		if !entry.IsDir() || strings.HasPrefix(entry.Name(), ".") {
			continue
		}
		checked++
		if checked > 64 {
			break
		}
		if resolved, ok := gameDataAt(filepath.Join(path, entry.Name())); ok {
			return resolved, true
		}
	}
	return "", false
}

// invalidGameDataDirError explica, sem termos técnicos, por que a pasta
// escolhida não pôde ser usada e o que o usuário pode fazer.
func invalidGameDataDirError(path string) error {
	return fmt.Errorf("Essa pasta não parece ser a do The Bigs 2: %s. Escolha a pasta onde o jogo está instalado (a que contém a pasta game) ou a pasta game\\data.", path)
}

// rememberSelectedGameDir guarda a escolha do usuário para as próximas
// aberturas. Se a gravação falhar, a pasta continua valendo nesta sessão e o
// aviso aparece no próximo Status.
func (s *EditorService) rememberSelectedGameDir(resolved string) {
	if err := saveGameDir(resolved); err != nil {
		s.rememberNotice = "A pasta do jogo foi carregada, mas não consegui lembrá-la para a próxima vez que você abrir o editor. Ao reabrir, escolha a pasta novamente."
		return
	}
	s.rememberNotice = ""
}

// UseDataDir valida uma pasta informada manualmente, passa a usá-la e guarda a
// escolha para as próximas aberturas do editor. Aceita a pasta do jogo, a
// pasta game\data ou uma pasta mãe que contenha a pasta do jogo.
func (s *EditorService) UseDataDir(path string) (string, error) {
	resolved, ok := resolveGameDataCandidate(path)
	if !ok {
		return "", invalidGameDataDirError(path)
	}
	if err := s.SetDataDir(resolved); err != nil {
		return "", err
	}
	s.rememberSelectedGameDir(resolved)
	return resolved, nil
}

// dialogStartDir escolhe uma pasta inicial amigável para o seletor nativo.
func (s *EditorService) dialogStartDir() string {
	if s.dataDir != "" {
		return s.dataDir
	}
	if home, err := os.UserHomeDir(); err == nil {
		return home
	}
	return ""
}

// PickDataDir abre o seletor nativo de pasta, valida que ela contém os dados
// do jogo, passa a usá-la e lembra da escolha para as próximas aberturas.
func (s *EditorService) PickDataDir() (string, error) {
	app := application.Get()
	if app == nil || app.Dialog == nil {
		return "", fmt.Errorf("A janela para escolher pastas não está disponível neste momento. Tente novamente em instantes.")
	}
	dlg := app.Dialog.OpenFile().
		SetTitle("Escolha a pasta do The Bigs 2").
		SetMessage("Selecione a pasta onde o jogo está instalado (a que contém a pasta game) ou a pasta game\\data. O editor apenas lê os arquivos.").
		SetButtonText("Usar esta pasta").
		CanChooseFiles(false).
		CanChooseDirectories(true).
		CanCreateDirectories(false)
	if start := s.dialogStartDir(); start != "" {
		dlg = dlg.SetDirectory(start)
	}
	path, err := dlg.PromptForSingleSelection()
	if err != nil {
		if dialogCancelled(err) {
			return "", nil
		}
		return "", err
	}
	if strings.TrimSpace(path) == "" {
		return "", nil
	}
	return s.UseDataDir(path)
}

// resetDataCaches limpa caches ligados ao diretório de dados ao trocar de
// pasta do jogo.
func (s *EditorService) resetDataCaches() {
	s.clearOriginCache()

	s.bgMu.Lock()
	s.bgArchives = nil
	s.bgPreviews = nil
	s.bgMu.Unlock()

	s.headMu.Lock()
	s.headPreviews = nil
	s.headMu.Unlock()

	s.photoMu.Lock()
	s.photoCache = nil
	s.photoPreviews = nil
	s.photoMu.Unlock()

	s.audioCacheMu.Lock()
	s.audioCache = nil
	s.audioCacheMu.Unlock()

	s.audioMapsMu.Lock()
	s.audioMaps = nil
	s.audioMapsMu.Unlock()

	s.audioPendingMu.Lock()
	s.audioPending = nil
	s.audioPendingMu.Unlock()

	s.kitMu.Lock()
	s.kitPending = nil
	s.kitRepairs = nil
	s.kitMu.Unlock()
}

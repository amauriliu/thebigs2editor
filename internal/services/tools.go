package services

import (
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/wailsapp/wails/v3/pkg/application"

	"thebigs2editor/internal/codec"
)

// ValidationItem descreve o resultado de uma checagem de integridade em
// Ferramentas > Validar dados.
type ValidationItem struct {
	Name   string `json:"name"`
	Path   string `json:"path"`
	Status string `json:"status"` // "ok", "warn" ou "error"
	Detail string `json:"detail"`
	Size   int64  `json:"size"`
}

// ValidateData confere os arquivos e formatos usados pelas telas do editor.
func (s *EditorService) ValidateData() ([]ValidationItem, error) {
	dir, err := s.resolve()
	if err != nil {
		return nil, err
	}
	var out []ValidationItem
	addFile := func(name, rel string, validate func([]byte) error) {
		path := s.dataPath(dir, rel)
		item := ValidationItem{Name: name, Path: path}
		raw, readErr := os.ReadFile(path)
		if readErr != nil {
			item.Status = "error"
			item.Detail = "arquivo ausente ou ilegível: " + readErr.Error()
			out = append(out, item)
			return
		}
		item.Size = int64(len(raw))
		if validate != nil {
			if err := validate(raw); err != nil {
				item.Status = "error"
				item.Detail = err.Error()
				out = append(out, item)
				return
			}
		}
		item.Status = "ok"
		item.Detail = "válido · SHA-256 " + codec.Sha256Hex(raw)
		out = append(out, item)
	}
	addFile("Jogadores", "database/players.bcd", func(b []byte) error {
		players, err := codec.ParseDatabase(b)
		if err != nil {
			return err
		}
		playersRaw := b
		item := ValidationItem{Name: "Registros de jogadores", Path: s.dataPath(dir, "database/players.bcd")}
		item.Status = "ok"
		item.Detail = fmt.Sprintf("%d jogadores legíveis", len(players))
		out = append(out, item)
		_ = playersRaw
		return nil
	})
	addFile("Times", "database/teams.bcd", func(b []byte) error {
		_, err := codec.ParseTeams(b)
		return err
	})
	addFile("Uniformes", "database/uniforms.bcd", func(b []byte) error {
		_, err := codec.ParseUniforms(b)
		return err
	})
	playersRaw, playersErr := os.ReadFile(s.dataPath(dir, "database/players.bcd"))
	addFile("Elencos e escalações", "database/rosters.bcd", func(b []byte) error {
		if playersErr != nil {
			return fmt.Errorf("players.bcd indisponível para validar o elenco: %v", playersErr)
		}
		_, _, err := codec.ParseRosterAssignments(playersRaw, b)
		return err
	})
	addFile("Estádios", "database/stadiums.bcd", func(b []byte) error {
		if stadiums := codec.ParseStadiums(b); len(stadiums) == 0 {
			return fmt.Errorf("nenhum estádio reconhecido")
		}
		return nil
	})
	addFile("Textos do jogo", "frontend/globstr.bcs", func(b []byte) error {
		_, err := codec.ParseGlobalStrings(b)
		return err
	})
	addFile("Nomes das músicas", "audio/music.txt", func(b []byte) error {
		_, err := codec.ParseMusicManifest(b)
		return err
	})
	addFile("Nomes dos walk-ups", "audio/ditty.txt", func(b []byte) error {
		_, err := codec.ParseDittyManifest(b)
		return err
	})
	addFile("Tabela de arquivos", "system/filetbl.txt", nil)
	if _, err := codec.ReadFile(s.dataPath(dir, "database/players.bcd")); err != nil {
		_ = err
	}
	// Pastas principais (avisa se vazias/ausentes, sem falhar o conjunto).
	for _, d := range []struct{ name, rel string }{
		{"Heads 3D", "heads"},
		{"Kits e texturas 3D", "models/players"},
		{"Telas e vídeos", "misc"},
	} {
		path := s.dataPath(dir, d.rel)
		item := ValidationItem{Name: d.name, Path: path}
		entries, readErr := os.ReadDir(path)
		if readErr != nil {
			item.Status = "warn"
			item.Detail = "pasta ausente ou ilegível: " + readErr.Error()
		} else {
			files := 0
			var total int64
			for _, e := range entries {
				if e.IsDir() || isBackupLikeName(e.Name()) {
					continue
				}
				if info, e2 := e.Info(); e2 == nil {
					files++
					total += info.Size()
				}
			}
			item.Status = "ok"
			if files == 0 {
				item.Status = "warn"
			}
			item.Size = total
			item.Detail = fmt.Sprintf("%d arquivo(s) na pasta", files)
		}
		out = append(out, item)
	}
	overrides := s.originOverrides(dir)
	if len(overrides) > 0 {
		item := ValidationItem{Name: "Origens individuais", Path: dir}
		item.Status = "ok"
		item.Detail = fmt.Sprintf("%d origem(ns) individual(is) configurada(s)", len(overrides))
		out = append(out, item)
	}
	return out, nil
}

func openFolder(path string) error {
	path = strings.TrimSpace(path)
	if path == "" {
		return fmt.Errorf("pasta não informada")
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		return err
	}
	if st, statErr := os.Stat(abs); statErr != nil {
		return fmt.Errorf("pasta não encontrada: %s", abs)
	} else if !st.IsDir() {
		return fmt.Errorf("não é uma pasta: %s", abs)
	}
	switch runtime.GOOS {
	case "windows":
		cmd := exec.Command("explorer.exe", abs)
		if err := cmd.Start(); err != nil {
			return fmt.Errorf("não foi possível abrir o Explorer: %v", err)
		}
		return nil
	case "darwin":
		return exec.Command("open", abs).Start()
	default:
		return exec.Command("xdg-open", abs).Start()
	}
}

// OpenDataFolder abre a pasta coletiva game/data no gerenciador de arquivos.
func (s *EditorService) OpenDataFolder() error {
	dir, err := s.resolve()
	if err != nil {
		return err
	}
	return openFolder(dir)
}

// OpenOriginFolder abre no gerenciador de arquivos a pasta efetiva de um item.
func (s *EditorService) OpenOriginFolder(itemID string) (string, error) {
	sp, ok := originSpecByID[itemID]
	if !ok {
		return "", fmt.Errorf("origem individual desconhecida: %s", itemID)
	}
	dir, err := s.resolve()
	if err != nil {
		return "", err
	}
	eff := s.dataPath(dir, sp.Rel)
	folder := eff
	if sp.Kind == "file" {
		folder = filepath.Dir(eff)
	}
	if err := openFolder(folder); err != nil {
		return "", err
	}
	return folder, nil
}

// ExternalTool descreve um programa opcional usado para ver/ouvir mídia do
// jogo (vídeos .bik em MP4 e bancos de áudio em WAV).
type ExternalTool struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Status      string `json:"status"` // "ok" ou "missing"
	Path        string `json:"path"`
	SiteURL     string `json:"siteUrl"`
	DownloadURL string `json:"downloadUrl"`
}

// MediaTools informa quais programas externos de mídia estão disponíveis,
// onde foram encontrados e os links oficiais para abrir a página ou baixar.
func (s *EditorService) MediaTools() []ExternalTool {
	mk := func(id, name, path, site, download string) ExternalTool {
		tool := ExternalTool{ID: id, Name: name, Status: "missing", Path: path, SiteURL: site, DownloadURL: download}
		if strings.TrimSpace(path) != "" {
			tool.Status = "ok"
		}
		return tool
	}
	return []ExternalTool{
		mk("ffmpeg", "FFmpeg", FindFFmpeg(),
			"https://ffmpeg.org/",
			"https://www.gyan.dev/ffmpeg/builds/ffmpeg-release-essentials.zip"),
		mk("ffprobe", "FFprobe", FindFFprobe(),
			"https://ffmpeg.org/ffprobe.html",
			"https://www.gyan.dev/ffmpeg/builds/ffmpeg-release-essentials.zip"),
		mk("vgmstream", "vgmstream-cli", FindVGMStream(),
			"https://github.com/vgmstream/vgmstream",
			"https://github.com/vgmstream/vgmstream/releases/latest/download/vgmstream-win64.zip"),
	}
}

// OpenExternalURL abre um endereço http(s) no navegador padrão do sistema.
func (s *EditorService) OpenExternalURL(raw string) error {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return fmt.Errorf("endereço não informado")
	}
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return fmt.Errorf("endereço inválido: %s", raw)
	}
	if app := application.Get(); app != nil && app.Browser != nil {
		return app.Browser.OpenURL(u.String())
	}
	switch runtime.GOOS {
	case "windows":
		return exec.Command("rundll32", "url.dll,FileProtocolHandler", u.String()).Start()
	case "darwin":
		return exec.Command("open", u.String()).Start()
	default:
		return exec.Command("xdg-open", u.String()).Start()
	}
}

// localToolsBinDir procura a pasta tools_bin local (ao lado do executável, em
// diretórios pais ou _internal) e, se ainda não existir, devolve o caminho ao
// lado do executável para ser criado.
func localToolsBinDir() string {
	var starts []string
	if exe, err := os.Executable(); err == nil {
		starts = append(starts, filepath.Dir(exe))
	}
	if wd, err := os.Getwd(); err == nil {
		starts = append(starts, wd)
	}
	for _, start := range starts {
		dir := start
		for level := 0; level < 8; level++ {
			for _, cand := range []string{
				filepath.Join(dir, "tools_bin"),
				filepath.Join(dir, "_internal", "tools_bin"),
				filepath.Join(dir, "TheBigs2Editor", "tools_bin"),
			} {
				if st, err := os.Stat(cand); err == nil && st.IsDir() {
					return cand
				}
			}
			parent := filepath.Dir(dir)
			if parent == dir {
				break
			}
			dir = parent
		}
	}
	if exe, err := os.Executable(); err == nil {
		return filepath.Join(filepath.Dir(exe), "tools_bin")
	}
	return "tools_bin"
}

// OpenToolsBinFolder cria (se preciso) e abre no gerenciador de arquivos a
// pasta tools_bin onde ficam os programas de mídia locais.
func (s *EditorService) OpenToolsBinFolder() error {
	dir := localToolsBinDir()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("não foi possível criar a pasta tools_bin: %v", err)
	}
	return openFolder(dir)
}

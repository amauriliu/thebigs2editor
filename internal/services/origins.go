package services

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/wailsapp/wails/v3/pkg/application"

	"thebigs2editor/internal/codec"
)

// Origens individuais: cada conjunto de dados do jogo (ou arquivo) pode vir de
// uma pasta própria, sem trocar a pasta coletiva do jogo. As pastas escolhidas
// ficam no mesmo JSON dos arquivos monitorados manuais, separadas por dataDir.
//
// Para itens "file", a pasta escolhida é aquela que contém o arquivo (o nome do
// arquivo é preservado). Para itens "dir", a pasta escolhida substitui a pasta
// padrão inteira. Em caso de mais de um item aplicável, vence o caminho padrão
// mais específico (ex.: audio/music.big vence a pasta audio).

type originSpec struct {
	ID    string
	Label string
	Group string
	Kind  string // "file" ou "dir"
	Rel   string // caminho relativo a game/data, com /
}

var originSpecs = []originSpec{
	// Banco de dados
	{"db_players", "Jogadores (players.bcd)", "Banco de dados", "file", "database/players.bcd"},
	{"db_teams", "Times (teams.bcd)", "Banco de dados", "file", "database/teams.bcd"},
	{"db_uniforms", "Uniformes (uniforms.bcd)", "Banco de dados", "file", "database/uniforms.bcd"},
	{"db_rosters", "Elencos e escalações (rosters.bcd)", "Banco de dados", "file", "database/rosters.bcd"},
	{"db_stadiums", "Estádios (stadiums.bcd)", "Banco de dados", "file", "database/stadiums.bcd"},
	{"db_dir", "Pasta database/ inteira (demais .bcd)", "Banco de dados", "dir", "database"},

	// Textos
	{"text_globstr", "Textos do jogo (globstr.bcs)", "Textos", "file", "frontend/globstr.bcs"},
	{"text_music", "Nomes das músicas (music.txt)", "Textos", "file", "audio/music.txt"},
	{"text_ditty", "Nomes dos walk-ups (ditty.txt)", "Textos", "file", "audio/ditty.txt"},
	{"text_langs", "Pacotes de idioma (textos_idiomas/)", "Textos", "dir", "textos_idiomas"},

	// Áudio
	{"audio_dir", "Pasta audio/ inteira (bancos, eventos e textos)", "Áudio", "dir", "audio"},
	{"audio_music", "Banco de músicas (music.big)", "Áudio", "file", "audio/music.big"},
	{"audio_ditties", "Banco de walk-ups/PA (ditties.big)", "Áudio", "file", "audio/ditties.big"},
	{"audio_annoname", "Narração — nomes (annoname.big)", "Áudio", "file", "audio/annoname.big"},
	{"audio_paname", "Locução PA — nomes (paname.big)", "Áudio", "file", "audio/paname.big"},
	{"audio_announce", "Anúncios do estádio (announce.big)", "Áudio", "file", "audio/announce.big"},
	{"audio_pa", "Alto-falantes PA (pa.big)", "Áudio", "file", "audio/pa.big"},
	{"audio_scenegraph", "Grafo de cena do áudio (scenegraph.txt)", "Áudio", "file", "audio/scenegraph.txt"},
	{"audio_emitters", "Emissores do áudio (emitters.txt)", "Áudio", "file", "audio/emitters.txt"},

	// Modelos e texturas 3D
	{"models_players", "Texturas 3D dos jogadores (models/players/)", "Modelos e texturas 3D", "dir", "models/players"},
	{"models_players_create", "Textura de criação de jogador (createplayer.tex)", "Modelos e texturas 3D", "file", "models/players/createplayer.tex"},
	{"models_players_bodies", "Corpos dos jogadores (playerbodies.big)", "Modelos e texturas 3D", "file", "models/players/playerbodies.big"},
	{"models_players_team", "Textura base do time (team.tex)", "Modelos e texturas 3D", "file", "models/players/team.tex"},

	// Heads e fotos
	{"heads_dir", "Heads 3D (pasta heads/)", "Heads e fotos", "dir", "heads"},
	{"photos_big", "Fotos 2D (photos.big)", "Heads e fotos", "file", "frontend/photos.big"},
	{"photos_big_db", "Fotos 2D alternativa (database/photos.big)", "Heads e fotos", "file", "database/photos.big"},

	// Telas e vídeos
	{"frontend_dir", "Pasta frontend/ inteira", "Telas e vídeos", "dir", "frontend"},
	{"bg_mainmenu", "Menu principal (mainmenu.tex)", "Telas e vídeos", "file", "frontend/mainmenu.tex"},
	{"bg_fecmn", "Menus (fecmn.tex)", "Telas e vídeos", "file", "frontend/fecmn.tex"},
	{"bg_mmback", "Fundo dos menus (mmback.tex)", "Telas e vídeos", "file", "frontend/mmback.tex"},
	{"bg_loading", "Carregamento (loading.big)", "Telas e vídeos", "file", "frontend/loading.big"},
	{"bg_mmchallenge", "Desafios (mmchallenge.tex)", "Telas e vídeos", "file", "frontend/mmchallenge.tex"},
	{"bg_credits", "Créditos (credits.tex)", "Telas e vídeos", "file", "frontend/credits.tex"},
	{"misc_dir", "Vídeos Bink (pasta misc/)", "Telas e vídeos", "dir", "misc"},

	// Sistema e configuração
	{"system_dir", "Sistema e tabela de arquivos (pasta system/)", "Sistema", "dir", "system"},
	{"filetbl", "Tabela de arquivos (system/filetbl.txt)", "Sistema", "file", "system/filetbl.txt"},
	{"datafile_dir", "Configurações do jogo (pasta datafile/)", "Sistema", "dir", "datafile"},
	{"nis_dir", "Mini-jogos (pasta nis/)", "Sistema", "dir", "nis"},
}

var originSpecByID = func() map[string]originSpec {
	out := make(map[string]originSpec, len(originSpecs))
	for _, sp := range originSpecs {
		out[sp.ID] = sp
	}
	return out
}()

// OriginInfo descreve um item de origem individual e o caminho efetivo atual.
type OriginInfo struct {
	ID            string `json:"id"`
	Label         string `json:"label"`
	Group         string `json:"group"`
	Kind          string `json:"kind"`
	Rel           string `json:"rel"`
	DefaultPath   string `json:"defaultPath"`
	EffectivePath string `json:"effectivePath"`
	Custom        bool   `json:"custom"`
	Inherited     bool   `json:"inherited"`
	Exists        bool   `json:"exists"`
	Size          int64  `json:"size"`
	Files         int    `json:"files"`
	SHA256        string `json:"sha256"`
}

func cleanRel(rel string) string {
	rel = strings.ReplaceAll(strings.TrimSpace(rel), "\\", "/")
	rel = strings.TrimPrefix(rel, "./")
	return strings.TrimPrefix(rel, "/")
}

// originOverrides lê (com cache em memória) os overrides de um dataDir.
// O mapa devolvido não deve ser modificado.
func (s *EditorService) originOverrides(dir string) map[string]string {
	key := filepath.Clean(dir)
	s.originsMu.Lock()
	if s.origins != nil {
		if cached, ok := s.origins[key]; ok {
			s.originsMu.Unlock()
			return cached
		}
	}
	s.originsMu.Unlock()

	cfg, _, _, err := loadMonitoredConfig()
	out := map[string]string{}
	if err == nil {
		for id, folder := range cfg.Origins[key] {
			folder = normalizeMonitoredPath(folder)
			if folder != "" {
				if _, ok := originSpecByID[id]; ok {
					out[id] = folder
				}
			}
		}
	}
	s.originsMu.Lock()
	if s.origins == nil {
		s.origins = map[string]map[string]string{}
	}
	s.origins[key] = out
	s.originsMu.Unlock()
	return out
}

func (s *EditorService) clearOriginCache() {
	s.originsMu.Lock()
	s.origins = nil
	s.originsMu.Unlock()
}

// matchOrigin devolve o spec mais específico que cobre rel e o caminho final.
func (s *EditorService) matchOrigin(dir, rel string) (applied *originSpec, path string, direct bool) {
	rel = cleanRel(rel)
	defaultPath := filepath.Join(dir, filepath.FromSlash(rel))
	overrides := s.originOverrides(dir)
	var best *originSpec
	var bestPath string
	bestDirect := false
	bestLen := -1
	for id := range overrides {
		sp, ok := originSpecByID[id]
		if !ok {
			continue
		}
		folder := overrides[id]
		var cand string
		var matched bool
		switch sp.Kind {
		case "file":
			if rel == sp.Rel {
				cand = filepath.Join(folder, filepath.Base(sp.Rel))
				matched = true
			}
		case "dir":
			if rel == sp.Rel {
				cand = folder
				matched = true
			} else if strings.HasPrefix(rel, sp.Rel+"/") {
				cand = filepath.Join(folder, filepath.FromSlash(strings.TrimPrefix(rel, sp.Rel+"/")))
				matched = true
			}
		}
		if !matched {
			continue
		}
		if len(sp.Rel) > bestLen {
			copySp := sp
			best = &copySp
			bestPath = cand
			bestDirect = true
			bestLen = len(sp.Rel)
		}
	}
	if best != nil {
		return best, bestPath, bestDirect
	}
	return nil, defaultPath, false
}

// dataPath resolve um caminho relativo a game/data respeitando as origens
// individuais. Todos os serviços passam por aqui ao ler/gravar arquivos do jogo.
func (s *EditorService) dataPath(dir, rel string) string {
	_, path, _ := s.matchOrigin(dir, rel)
	return path
}

func (s *EditorService) defaultDataPath(dir, rel string) string {
	return filepath.Join(dir, filepath.FromSlash(cleanRel(rel)))
}

// Origins lista todos os itens de dados com sua origem coletiva/individual.
func (s *EditorService) Origins() ([]OriginInfo, error) {
	dir, err := s.resolve()
	if err != nil {
		return nil, err
	}
	overrides := s.originOverrides(dir)
	out := make([]OriginInfo, 0, len(originSpecs))
	for _, sp := range originSpecs {
		eff := s.dataPath(dir, sp.Rel)
		info := OriginInfo{
			ID:            sp.ID,
			Label:         sp.Label,
			Group:         sp.Group,
			Kind:          sp.Kind,
			Rel:           sp.Rel,
			DefaultPath:   s.defaultDataPath(dir, sp.Rel),
			EffectivePath: eff,
			Custom:        overrides[sp.ID] != "",
			Inherited:     overrides[sp.ID] == "" && !strings.EqualFold(eff, s.defaultDataPath(dir, sp.Rel)),
		}
		if sp.Kind == "dir" {
			if st, statErr := os.Stat(eff); statErr == nil && st.IsDir() {
				info.Exists = true
				var total int64
				files := 0
				_ = filepath.WalkDir(eff, func(path string, d fs.DirEntry, walkErr error) error {
					if walkErr != nil || d == nil || d.IsDir() {
						return nil
					}
					files++
					if fi, e := d.Info(); e == nil {
						total += fi.Size()
					}
					return nil
				})
				info.Files = files
				info.Size = total
			}
		} else {
			if st, statErr := os.Stat(eff); statErr == nil && !st.IsDir() {
				info.Exists = true
				info.Size = st.Size()
				if raw, readErr := os.ReadFile(eff); readErr == nil {
					info.SHA256 = codec.Sha256Hex(raw)
				}
			}
		}
		out = append(out, info)
	}
	return out, nil
}

func (s *EditorService) saveOriginOverride(itemID, folder string, clear bool) error {
	sp, ok := originSpecByID[itemID]
	if !ok {
		return fmt.Errorf("origem individual desconhecida: %s", itemID)
	}
	dir, err := s.resolve()
	if err != nil {
		return err
	}
	if !clear {
		folder = normalizeMonitoredPath(folder)
		if folder == "" {
			return fmt.Errorf("informe uma pasta para %s", sp.Label)
		}
		st, statErr := os.Stat(folder)
		if statErr != nil {
			return fmt.Errorf("não foi possível acessar a pasta %s: %v", folder, statErr)
		}
		if !st.IsDir() {
			return fmt.Errorf("%s não é uma pasta", folder)
		}
	}
	cfg, _, _, err := loadMonitoredConfig()
	if err != nil {
		return err
	}
	if cfg.Origins == nil {
		cfg.Origins = map[string]map[string]string{}
	}
	key := filepath.Clean(dir)
	if clear {
		if m := cfg.Origins[key]; m != nil {
			delete(m, itemID)
			if len(m) == 0 {
				delete(cfg.Origins, key)
			}
		}
	} else {
		if cfg.Origins[key] == nil {
			cfg.Origins[key] = map[string]string{}
		}
		cfg.Origins[key][itemID] = folder
	}
	if err := writeMonitoredConfig(cfg); err != nil {
		return err
	}
	s.clearOriginCache()
	s.resetDataCaches()
	return nil
}

// SetOriginDir define (ou limpa, com folder vazio) a pasta de origem
// individual de um item.
func (s *EditorService) SetOriginDir(itemID, folder string) error {
	folder = strings.TrimSpace(folder)
	return s.saveOriginOverride(itemID, folder, folder == "")
}

// ClearOriginDir remove o override individual e volta à pasta coletiva.
func (s *EditorService) ClearOriginDir(itemID string) error {
	return s.saveOriginOverride(itemID, "", true)
}

// ClearAllOriginDirs remove todos os overrides individuais do dataDir atual.
func (s *EditorService) ClearAllOriginDirs() error {
	dir, err := s.resolve()
	if err != nil {
		return err
	}
	cfg, _, _, err := loadMonitoredConfig()
	if err != nil {
		return err
	}
	key := filepath.Clean(dir)
	if cfg.Origins != nil {
		delete(cfg.Origins, key)
	}
	if err := writeMonitoredConfig(cfg); err != nil {
		return err
	}
	s.clearOriginCache()
	s.resetDataCaches()
	return nil
}

// PickOriginDir abre o seletor nativo de pasta e usa a pasta escolhida como
// origem individual do item. Devolve "" se o usuário cancelar.
func (s *EditorService) PickOriginDir(itemID string) (string, error) {
	sp, ok := originSpecByID[itemID]
	if !ok {
		return "", fmt.Errorf("origem individual desconhecida: %s", itemID)
	}
	app := application.Get()
	if app == nil || app.Dialog == nil {
		return "", fmt.Errorf("diálogo nativo indisponível")
	}
	title := fmt.Sprintf("Escolher pasta de origem — %s", sp.Label)
	if sp.Kind == "file" {
		title += fmt.Sprintf(" (a pasta deve conter %s)", filepath.Base(sp.Rel))
	}
	path, err := app.Dialog.OpenFile().
		SetTitle(title).
		CanChooseFiles(false).
		CanChooseDirectories(true).
		CanCreateDirectories(false).
		PromptForSingleSelection()
	if err != nil {
		if dialogCancelled(err) {
			return "", nil
		}
		return "", err
	}
	path = normalizeMonitoredPath(path)
	if path == "" {
		return "", nil
	}
	if err := s.SetOriginDir(itemID, path); err != nil {
		return "", err
	}
	return path, nil
}

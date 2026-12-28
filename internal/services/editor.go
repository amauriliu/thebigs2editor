package services

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"

	"thebigs2editor/internal/codec"
)

// EditorService é o serviço Wails que serve o codec Go ao frontend.
type EditorService struct {
	dataDir        string
	rememberNotice string
	saveMu         sync.Mutex

	bgMu       sync.Mutex
	bgArchives map[string]bgCachedArchive
	bgPreviews map[string][]byte

	videoMu   sync.Mutex
	videoJobs map[string]*videoJob
	videoSem  chan struct{}

	headMu       sync.Mutex
	headPreviews map[string][]byte

	photoMu       sync.Mutex
	photoCache    *photoCachedArchive
	photoPreviews map[string][]byte

	audioCacheMu sync.Mutex
	audioCache   map[string]audioBankMeta

	audioMapsMu sync.Mutex
	audioMaps   *audioMapsCache

	audioPendingMu sync.Mutex
	audioPending   map[string]map[string]audioPendingEntry

	audioLabelMu sync.Mutex

	audioPreviewMu sync.Mutex

	kitMu      sync.Mutex
	kitPending map[string]map[string]kitPendingEntry
	kitRepairs map[string]map[string]bool

	originsMu sync.Mutex
	origins   map[string]map[string]string
}

// NewEditorService cria o serviço; o diretório do jogo é detectado sob demanda.
func NewEditorService() *EditorService { return &EditorService{} }

func (s *EditorService) resolve() (string, error) {
	if s.dataDir != "" {
		return s.dataDir, nil
	}
	// TB2_GAME_DATA é uma escolha explícita do usuário/ambiente e tem prioridade
	// sobre a pasta lembrada pelo editor.
	if strings.TrimSpace(os.Getenv("TB2_GAME_DATA")) != "" {
		dir, err := GameDataDir()
		if err != nil {
			return "", err
		}
		s.dataDir = dir
		return dir, nil
	}
	if saved := loadSavedGameDir(); saved != "" {
		s.dataDir = saved
		return saved, nil
	}
	dir, err := GameDataDir()
	if err != nil {
		return "", err
	}
	s.dataDir = dir
	return dir, nil
}

// takeRememberNotice devolve (uma única vez) o aviso de que a pasta escolhida
// foi carregada mas não pôde ser lembrada para a próxima abertura.
func (s *EditorService) takeRememberNotice() string {
	notice := s.rememberNotice
	s.rememberNotice = ""
	return notice
}

// DataDir devolve o diretório game/data resolvido.
func (s *EditorService) DataDir() (string, error) { return s.resolve() }

// SetDataDir força um diretório game/data manualmente (ex.: pasta do jogo em outro local).
// Aceita tanto a pasta game/data quanto a pasta do jogo que a contenha.
func (s *EditorService) SetDataDir(path string) error {
	resolved, ok := resolveGameDataCandidate(path)
	if !ok {
		return invalidGameDataDirError(path)
	}
	if filepath.Clean(s.dataDir) != filepath.Clean(resolved) {
		s.dataDir = resolved
		s.resetDataCaches()
	}
	return nil
}

// FileInfo descreve um arquivo monitorado do jogo (ou um arquivo manual
// adicionado pelo usuário em outro local, somente leitura).
type FileInfo struct {
	Name    string `json:"name"`
	Rel     string `json:"rel"`
	Path    string `json:"path"`
	SHA256  string `json:"sha256"`
	Size    int    `json:"size"`
	Manual  bool   `json:"manual"`
	Missing bool   `json:"missing"`
}

// Status resume o estado do diretório do jogo.
type Status struct {
	Found          bool       `json:"found"`
	DataDir        string     `json:"dataDir"`
	Notice         string     `json:"notice,omitempty"`
	GameRunning    bool       `json:"gameRunning"`
	GameCheckKnown bool       `json:"gameCheckKnown"`
	Players        int        `json:"players"`
	Teams          int        `json:"teams"`
	Uniforms       int        `json:"uniforms"`
	Unassigned     int        `json:"unassigned"`
	Files          []FileInfo `json:"files"`
}

var trackedFiles = []struct{ name, rel string }{
	{"players.bcd", "database/players.bcd"},
	{"teams.bcd", "database/teams.bcd"},
	{"uniforms.bcd", "database/uniforms.bcd"},
	{"rosters.bcd", "database/rosters.bcd"},
	{"stadiums.bcd", "database/stadiums.bcd"},
}

// Status lê o estado atual (somente leitura).
func (s *EditorService) Status() (Status, error) {
	dir, err := s.resolve()
	if err != nil {
		return Status{Found: false}, nil
	}
	st := Status{Found: true, DataDir: dir, Notice: s.takeRememberNotice()}
	running, known := GameRunning()
	st.GameRunning = running
	st.GameCheckKnown = known

	playersRaw, err := codec.ReadFile(s.dataPath(dir, "database/players.bcd"))
	if err != nil {
		return st, err
	}
	players, err := codec.ParseDatabase(playersRaw)
	if err != nil {
		return st, err
	}
	st.Players = len(players)
	if rostersRaw, err := codec.ReadFile(s.dataPath(dir, "database/rosters.bcd")); err == nil {
		if primary, _, err := codec.ParseRosterAssignments(playersRaw, rostersRaw); err == nil {
			st.Unassigned = len(players) - len(primary)
		}
	}
	for _, item := range trackedFiles {
		fullPath := s.dataPath(dir, item.rel)
		raw, err := codec.ReadFile(fullPath)
		if err != nil {
			continue
		}
		st.Files = append(st.Files, FileInfo{
			Name:   item.name,
			Rel:    item.rel,
			Path:   fullPath,
			SHA256: codec.Sha256Hex(raw),
			Size:   len(raw),
		})
		switch item.name {
		case "teams.bcd":
			if teams, err := codec.ParseTeams(raw); err == nil {
				st.Teams = len(teams)
			}
		case "uniforms.bcd":
			if uniforms, err := codec.ParseUniforms(raw); err == nil {
				st.Uniforms = len(uniforms)
			}
		}
	}
	st.Files = append(st.Files, s.manualFileInfos(dir)...)
	return st, nil
}

// Players devolve os 705 jogadores (somente leitura).
func (s *EditorService) Players() ([]codec.Player, error) {
	dir, err := s.resolve()
	if err != nil {
		return nil, err
	}
	raw, err := codec.ReadFile(s.dataPath(dir, "database/players.bcd"))
	if err != nil {
		return nil, err
	}
	return codec.ParseDatabase(raw)
}

// Teams devolve os 45 times (somente leitura).
func (s *EditorService) Teams() ([]codec.Team, error) {
	dir, err := s.resolve()
	if err != nil {
		return nil, err
	}
	raw, err := codec.ReadFile(s.dataPath(dir, "database/teams.bcd"))
	if err != nil {
		return nil, err
	}
	return codec.ParseTeams(raw)
}

// Uniforms devolve os 146 uniformes (somente leitura).
func (s *EditorService) Uniforms() ([]codec.Uniform, error) {
	dir, err := s.resolve()
	if err != nil {
		return nil, err
	}
	raw, err := codec.ReadFile(s.dataPath(dir, "database/uniforms.bcd"))
	if err != nil {
		return nil, err
	}
	return codec.ParseUniforms(raw)
}

// RosterEntry é uma vaga de elenco com jogador reconhecido.
type RosterEntry struct {
	Slot  int `json:"slot"`
	Index int `json:"index"`
}

// TeamRoster é o elenco de um bloco de rosters.bcd (0–44).
type TeamRoster struct {
	Team    string               `json:"team"`
	Block   int                  `json:"block"`
	Group   string               `json:"group"`
	Entries []RosterEntry        `json:"entries"`
	Presets []codec.RosterPreset `json:"presets"`
}

// Rosters devolve os 45 elencos de rosters.bcd: 0–29 MLB, 30–43 extras/outras
// ligas (nomes atuais de teams.bcd) e 44 lendas, com as 4 escalações padrão.
func (s *EditorService) Rosters() ([]TeamRoster, error) {
	dir, err := s.resolve()
	if err != nil {
		return nil, err
	}
	playersRaw, err := codec.ReadFile(s.dataPath(dir, "database/players.bcd"))
	if err != nil {
		return nil, err
	}
	rostersRaw, err := codec.ReadFile(s.dataPath(dir, "database/rosters.bcd"))
	if err != nil {
		return nil, err
	}
	var teams []codec.Team
	if teamsRaw, readErr := codec.ReadFile(s.dataPath(dir, "database/teams.bcd")); readErr == nil {
		if parsed, parseErr := codec.ParseTeams(teamsRaw); parseErr == nil {
			teams = parsed
		}
	}
	out := make([]TeamRoster, 0, codec.RosterBlockCount)
	for block := 0; block < codec.RosterBlockCount; block++ {
		rows, err := codec.GetRosterBlock(playersRaw, rostersRaw, block, false)
		if err != nil {
			return nil, err
		}
		presets, err := codec.ParseRosterPresets(rostersRaw, block)
		if err != nil {
			return nil, err
		}
		entries := make([]RosterEntry, 0, len(rows))
		for _, row := range rows {
			entries = append(entries, RosterEntry{Slot: row[1], Index: row[0]})
		}
		out = append(out, TeamRoster{
			Team:    codec.RosterBlockName(block, teams),
			Block:   block,
			Group:   codec.RosterBlockGroup(block),
			Entries: entries,
			Presets: presets,
		})
	}
	return out, nil
}

// PlayerTeam associa um jogador ao seu time principal.
type PlayerTeam struct {
	Index int    `json:"index"`
	Team  string `json:"team"`
}

// PrimaryTeams devolve o time principal de cada jogador dos 30 elencos MLB.
func (s *EditorService) PrimaryTeams() ([]PlayerTeam, error) {
	dir, err := s.resolve()
	if err != nil {
		return nil, err
	}
	playersRaw, err := codec.ReadFile(s.dataPath(dir, "database/players.bcd"))
	if err != nil {
		return nil, err
	}
	rostersRaw, err := codec.ReadFile(s.dataPath(dir, "database/rosters.bcd"))
	if err != nil {
		return nil, err
	}
	primary, _, err := codec.ParseRosterAssignments(playersRaw, rostersRaw)
	if err != nil {
		return nil, err
	}
	out := make([]PlayerTeam, 0, len(primary))
	for index, team := range primary {
		out = append(out, PlayerTeam{Index: index, Team: team})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Index < out[j].Index })
	return out, nil
}

// Option é uma opção de menu (valor + rótulo).
type Option struct {
	Value int    `json:"value"`
	Label string `json:"label"`
}

// AppearanceFieldMeta descreve um campo de aparência editável.
type AppearanceFieldMeta struct {
	Key     string   `json:"key"`
	Label   string   `json:"label"`
	Tab     string   `json:"tab"`
	Low     int      `json:"low"`
	High    int      `json:"high"`
	Catalog bool     `json:"catalog"`
	Options []Option `json:"options"`
}

// FormMeta reúne catálogos e faixas para montar o formulário.
type FormMeta struct {
	Positions   []Option              `json:"positions"`
	Roles       []Option              `json:"roles"`
	Hands       []Option              `json:"hands"`
	Throws      []Option              `json:"throws"`
	Perks       []Option              `json:"perks"`
	Pitches     []Option              `json:"pitches"`
	Appearance  []AppearanceFieldMeta `json:"appearance"`
	Mirrored    map[string]string     `json:"mirrored"`
	NumericOnly []string              `json:"numericOnly"`
}

var appearanceLabels = map[string]string{
	"face": "Rosto (Face)", "skin_tone": "Tom de pele", "eye_color": "Cor dos olhos",
	"hair_style": "Estilo de cabelo", "hair_color": "Cor do cabelo",
	"eyebrow_style": "Estilo de sobrancelha", "eyebrow_color": "Cor da sobrancelha",
	"facial_hair_1": "Barba 1 (estilo)", "facial_hair_color_1": "Barba 1 (cor)",
	"facial_hair_2": "Barba 2 (estilo)", "facial_hair_color_2": "Barba 2 (cor)",
	"facial_hair_3": "Barba 3 (estilo)", "facial_hair_color_3": "Barba 3 (cor)",
	"facial_hair_4": "Barba 4 (estilo)", "facial_hair_color_4": "Barba 4 (cor)",
	"body_type": "Tipo de corpo", "body_scale": "Escala do corpo",
	"helmet_style": "Estilo do capacete",
	"left_wrist":   "Pulso esquerdo (item)", "left_wrist_color": "Pulso esquerdo (cor)",
	"right_wrist": "Pulso direito (item)", "right_wrist_color": "Pulso direito (cor)",
	"sleeve_left": "Manga esquerda", "sleeve_right": "Manga direita",
	"sleeve_visibility": "Visibilidade das mangas",
	"elbow_pad":         "Cotoveleira", "elbow_pad_color": "Cotoveleira (cor)",
	"batting_glove": "Luva de bastão", "batting_glove_color": "Luva de bastão (cor)",
	"turtleneck": "Gola alta", "shin_guard": "Caneleira",
	"shoe_type": "Tipo de tênis", "shoe_color": "Cor do tênis", "high_socks": "Meia alta",
	"bat_graphic": "Gráfico do bastão", "fielding_glove": "Luva de campo",
	"pine_tar": "Piche", "eye_black": "Eye black",
	"shades_mode": "Óculos (modo)", "shades_type": "Óculos (tipo)", "shades_color": "Óculos (cor)",
	"necklace": "Colar", "necklace_color": "Colar (cor)",
	"tattoo_left": "Tatuagem esquerda", "tattoo_right": "Tatuagem direita",
	"ditty": "Ditty (estilo walk-up)", "hr_celebration": "Celebração HR",
	"hrbb_celebration": "Celebração Big Blast", "batter_walkup": "Walk-up music ID",
	"reserved_209": "Reservado 209", "reserved_210": "Reservado 210",
	"reserved_211": "Reservado 211", "reserved_212": "Reservado 212",
	"reserved_213": "Reservado 213",
}

// FormMeta devolve rótulos, faixas e opções para os formulários do frontend.
func (s *EditorService) FormMeta() (FormMeta, error) {
	meta := FormMeta{Mirrored: codec.ParsedCatalogs().Mirrored, NumericOnly: codec.ParsedCatalogs().NumericOnly}
	ranges := codec.AppearanceRanges
	for _, r := range codec.AppearanceTabs {
		for _, key := range r.Fields {
			label := appearanceLabels[key]
			if label == "" {
				label = key
			}
			bounds := ranges[key]
			field := AppearanceFieldMeta{Key: key, Label: label, Tab: r.Name, Low: bounds.Low, High: bounds.High}
			if catalog := codec.AppearanceCatalog(key); catalog != nil {
				field.Catalog = true
				values := make([]int, 0, len(catalog))
				for v := range catalog {
					if v >= bounds.Low && v <= bounds.High {
						values = append(values, v)
					}
				}
				sort.Ints(values)
				for _, v := range values {
					field.Options = append(field.Options, Option{Value: v, Label: catalog[v]})
				}
			}
			meta.Appearance = append(meta.Appearance, field)
		}
	}

	keysSorted := func(m map[int]string) []int {
		out := make([]int, 0, len(m))
		for k := range m {
			out = append(out, k)
		}
		sort.Ints(out)
		return out
	}
	for _, k := range keysSorted(codec.PositionNames) {
		meta.Positions = append(meta.Positions, Option{k, codec.PositionNames[k]})
	}
	for _, k := range keysSorted(codec.RoleNames) {
		meta.Roles = append(meta.Roles, Option{k, codec.RoleNames[k]})
	}
	for _, k := range keysSorted(codec.HandNames) {
		meta.Hands = append(meta.Hands, Option{k, codec.HandNames[k]})
	}
	for _, k := range keysSorted(codec.ThrowNames) {
		meta.Throws = append(meta.Throws, Option{k, codec.ThrowNames[k]})
	}
	meta.Perks = append(meta.Perks, Option{0, "Nenhum (sem power-up)"})
	for _, id := range keysSorted(codec.BoostNames()) {
		meta.Perks = append(meta.Perks, Option{id, fmt.Sprintf("#%d — %s", id, codec.BoostNames()[id])})
	}
	for _, id := range keysSorted(codec.PitchNames()) {
		meta.Pitches = append(meta.Pitches, Option{id, codec.PitchNames()[id]})
	}
	return meta, nil
}

// SaveResult descreve uma gravação concluída.
type SaveResult struct {
	Backup string `json:"backup"`
	SHA256 string `json:"sha256"`
	Size   int    `json:"size"`
}

// PlayerEdit é a edição de um registro de jogador.
type PlayerEdit struct {
	Index  int            `json:"index"`
	Fields map[string]any `json:"fields"`
}

// SavePlayers valida, cria backup verificado e grava players.bcd.
func (s *EditorService) SavePlayers(edits []PlayerEdit) (SaveResult, error) {
	dir, err := s.resolve()
	if err != nil {
		return SaveResult{}, err
	}
	if len(edits) == 0 {
		return SaveResult{}, fmt.Errorf("nenhuma alteração para salvar")
	}
	s.saveMu.Lock()
	defer s.saveMu.Unlock()
	if err := ensureGameClosed(); err != nil {
		return SaveResult{}, err
	}
	path := s.dataPath(dir, "database/players.bcd")
	raw, err := codec.ReadFile(path)
	if err != nil {
		return SaveResult{}, err
	}
	hash := codec.Sha256Hex(raw)
	pm := codec.PlayerEdits{}
	for _, e := range edits {
		if _, dup := pm[e.Index]; dup {
			return SaveResult{}, fmt.Errorf("jogador %d aparece mais de uma vez nas alterações", e.Index)
		}
		pm[e.Index] = e.Fields
	}
	candidate, err := codec.ApplyPlayerEdits(raw, pm)
	if err != nil {
		return SaveResult{}, err
	}
	backup, err := codec.WritePlayersAtomic(path, hash, candidate)
	if err != nil {
		return SaveResult{}, err
	}
	return SaveResult{Backup: backup, SHA256: codec.Sha256Hex(candidate), Size: len(candidate)}, nil
}

// TeamEdit é a edição de um registro de time.
type TeamEdit struct {
	Index  int            `json:"index"`
	Fields map[string]any `json:"fields"`
}

// SaveTeams valida, cria backup verificado e grava teams.bcd.
func (s *EditorService) SaveTeams(edits []TeamEdit) (SaveResult, error) {
	dir, err := s.resolve()
	if err != nil {
		return SaveResult{}, err
	}
	if len(edits) == 0 {
		return SaveResult{}, fmt.Errorf("nenhuma alteração para salvar")
	}
	s.saveMu.Lock()
	defer s.saveMu.Unlock()
	if err := ensureGameClosed(); err != nil {
		return SaveResult{}, err
	}
	path := s.dataPath(dir, "database/teams.bcd")
	raw, err := codec.ReadFile(path)
	if err != nil {
		return SaveResult{}, err
	}
	hash := codec.Sha256Hex(raw)
	em := map[int]map[string]any{}
	for _, e := range edits {
		if _, dup := em[e.Index]; dup {
			return SaveResult{}, fmt.Errorf("time %d aparece mais de uma vez nas alterações", e.Index)
		}
		em[e.Index] = e.Fields
	}
	candidate, err := codec.ApplyTeamEdits(raw, em)
	if err != nil {
		return SaveResult{}, err
	}
	backup, err := codec.WriteAtomic(path, hash, candidate, func(b []byte) error {
		_, err := codec.ParseTeams(b)
		return err
	})
	if err != nil {
		return SaveResult{}, err
	}
	return SaveResult{Backup: backup, SHA256: codec.Sha256Hex(candidate), Size: len(candidate)}, nil
}

// UniformEdit é a edição de um registro de uniforme.
type UniformEdit struct {
	Index  int            `json:"index"`
	Fields map[string]any `json:"fields"`
}

// SaveUniforms valida, cria backup verificado e grava uniforms.bcd.
func (s *EditorService) SaveUniforms(edits []UniformEdit) (SaveResult, error) {
	dir, err := s.resolve()
	if err != nil {
		return SaveResult{}, err
	}
	if len(edits) == 0 {
		return SaveResult{}, fmt.Errorf("nenhuma alteração para salvar")
	}
	s.saveMu.Lock()
	defer s.saveMu.Unlock()
	if err := ensureGameClosed(); err != nil {
		return SaveResult{}, err
	}
	path := s.dataPath(dir, "database/uniforms.bcd")
	raw, err := codec.ReadFile(path)
	if err != nil {
		return SaveResult{}, err
	}
	hash := codec.Sha256Hex(raw)
	em := map[int]map[string]any{}
	for _, e := range edits {
		if _, dup := em[e.Index]; dup {
			return SaveResult{}, fmt.Errorf("uniforme %d aparece mais de uma vez nas alterações", e.Index)
		}
		em[e.Index] = e.Fields
	}
	candidate, err := codec.ApplyUniformEdits(raw, em)
	if err != nil {
		return SaveResult{}, err
	}
	backup, err := codec.WriteAtomic(path, hash, candidate, func(b []byte) error {
		_, err := codec.ParseUniforms(b)
		return err
	})
	if err != nil {
		return SaveResult{}, err
	}
	return SaveResult{Backup: backup, SHA256: codec.Sha256Hex(candidate), Size: len(candidate)}, nil
}

// SwapEdit descreve uma troca (trade) entre dois jogadores de times diferentes.
type SwapEdit struct {
	PlayerA int    `json:"playerA"`
	TeamA   string `json:"teamA"`
	TeamB   string `json:"teamB"`
	PlayerB int    `json:"playerB"`
}

// SaveRosterSwaps valida, cria backup verificado e grava rosters.bcd.
func (s *EditorService) SaveRosterSwaps(swaps []SwapEdit) (SaveResult, error) {
	dir, err := s.resolve()
	if err != nil {
		return SaveResult{}, err
	}
	if len(swaps) == 0 {
		return SaveResult{}, fmt.Errorf("nenhuma troca para salvar")
	}
	s.saveMu.Lock()
	defer s.saveMu.Unlock()
	if err := ensureGameClosed(); err != nil {
		return SaveResult{}, err
	}
	playersPath := s.dataPath(dir, "database/players.bcd")
	rosterPath := s.dataPath(dir, "database/rosters.bcd")
	playersRaw, err := codec.ReadFile(playersPath)
	if err != nil {
		return SaveResult{}, err
	}
	rosterRaw, err := codec.ReadFile(rosterPath)
	if err != nil {
		return SaveResult{}, err
	}
	hash := codec.Sha256Hex(rosterRaw)
	items := make([]codec.RosterSwap, 0, len(swaps))
	for _, sw := range swaps {
		items = append(items, codec.RosterSwap{
			PlayerA: sw.PlayerA,
			TeamA:   sw.TeamA,
			PlayerB: sw.PlayerB,
			TeamB:   sw.TeamB,
		})
	}
	candidate, err := codec.ApplyRosterEdits(playersRaw, rosterRaw, items)
	if err != nil {
		return SaveResult{}, err
	}
	backup, err := codec.WriteAtomic(rosterPath, hash, candidate, func(b []byte) error {
		_, _, err := codec.ParseRosterAssignments(playersRaw, b)
		return err
	})
	if err != nil {
		return SaveResult{}, err
	}
	return SaveResult{Backup: backup, SHA256: codec.Sha256Hex(candidate), Size: len(candidate)}, nil
}

// SaveRosterPresets valida, cria backup verificado e grava rosters.bcd com as
// escalações padrão (lineups/rotação por LHP/RHP, com e sem DH) editadas.
// Apenas os PIDs das escalações alteradas mudam; nomes e demais bytes ficam
// preservados.
func (s *EditorService) SaveRosterPresets(edits []codec.RosterPresetEdit) (SaveResult, error) {
	dir, err := s.resolve()
	if err != nil {
		return SaveResult{}, err
	}
	if len(edits) == 0 {
		return SaveResult{}, fmt.Errorf("nenhuma alteração de escalação para salvar")
	}
	s.saveMu.Lock()
	defer s.saveMu.Unlock()
	if err := ensureGameClosed(); err != nil {
		return SaveResult{}, err
	}
	playersPath := s.dataPath(dir, "database/players.bcd")
	rosterPath := s.dataPath(dir, "database/rosters.bcd")
	playersRaw, err := codec.ReadFile(playersPath)
	if err != nil {
		return SaveResult{}, err
	}
	rosterRaw, err := codec.ReadFile(rosterPath)
	if err != nil {
		return SaveResult{}, err
	}
	hash := codec.Sha256Hex(rosterRaw)
	candidate, err := codec.ApplyRosterPresetEdits(playersRaw, rosterRaw, edits)
	if err != nil {
		return SaveResult{}, err
	}
	backup, err := codec.WriteAtomic(rosterPath, hash, candidate, func(b []byte) error {
		if _, _, err := codec.ParseRosterAssignments(playersRaw, b); err != nil {
			return err
		}
		for _, edit := range edits {
			presets, err := codec.ParseRosterPresets(b, edit.Block)
			if err != nil {
				return err
			}
			if edit.Preset < 0 || edit.Preset >= len(presets) {
				return fmt.Errorf("escalação %d inválida no bloco %d", edit.Preset, edit.Block)
			}
			got := presets[edit.Preset]
			for i := 0; i < codec.RosterPresetListSize; i++ {
				if got.Lineup[i] != edit.Lineup[i] {
					return fmt.Errorf("escalação %d do bloco %d não foi gravada corretamente", edit.Preset, edit.Block)
				}
				if got.BattingOrder[i] != edit.BattingOrder[i] {
					return fmt.Errorf("ordem de rebatida da escalação %d do bloco %d não foi gravada corretamente", edit.Preset, edit.Block)
				}
			}
		}
		return nil
	})
	if err != nil {
		return SaveResult{}, err
	}
	return SaveResult{Backup: backup, SHA256: codec.Sha256Hex(candidate), Size: len(candidate)}, nil
}

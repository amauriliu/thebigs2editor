package services

import (
	"encoding/base64"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"thebigs2editor/internal/codec"
)

// Grupos e listas de texturas portados de ui/background_editor.py.
var titleMainMenuTextures = []string{
	"thebigs2.bct",
	"thebigs_two.bct",
	"glow_reverse.bct",
}

var titleFecmnTextures = []string{
	"pstart.bct",
	"thebigs_small.bct",
	"blueglw0.bct",
	"lensflare.bct",
	"lensflare_1.bct",
	"lensflare_2.bct",
	"lensflare_3.bct",
	"ray.bct",
	"circleglow.bct",
	"double_dash.bct",
	"glint_sm.bct",
}

var mainMenuTextures = []string{
	"background_fog.bct",
	"background_star.bct",
	"background_stripes2.bct",
	"earth.bct",
	"grid512.bct",
	"grid512f.bct",
	"gridmask.bct",
	"bluefade_512.bct",
	"bluefade_vert_512.bct",
	"gradientsides_512.bct",
	"star_large.bct",
	"m_playball.bct",
	"m_becomealegend.bct",
	"m_glossary.bct",
	"m_homerunpinball.bct",
	"m_minigames.bct",
	"m_options.bct",
	"m_xboxlive.bct",
}

var legalFecmnTextures = []string{
	"legal_legendpose.bct",
	"legal_fielder.bct",
	"mlb.bct",
	"mlbpa.bct",
	"esrb.bct",
	"halloffame_logo.bct",
	"cooperstown_collection_logo.bct",
	"gradientup.bct",
}

var tutorialTipsTextures = []string{
	"tips_dugout.bct",
	"tips_comeback.bct",
	"tips_foul_wall.bct",
	"tips_If.bct",
	"tips_landing.bct",
	"tips_Of.bct",
	"tips_turbo.bct",
	"tips_bigplaymeter.bct",
	"tips_turbometer.bct",
}

var challengeTextures = []string{
	"background_legends.bct",
	"world_series_background.bct",
	"worldmap_northamerica.bct",
	"worldmap_clouds.bct",
	"chg_back.bct",
}

type textureSource struct {
	Rel          string
	Fixed        []string
	SkipPrefixes []string
}

type textureGroup struct {
	Key     string
	Label   string
	Sources []textureSource
}

var textureGroups = []textureGroup{
	{
		Key:   "title",
		Label: "Tela de título / logo do jogo",
		Sources: []textureSource{
			{Rel: "frontend/mainmenu.tex", Fixed: titleMainMenuTextures},
			{Rel: "frontend/fecmn.tex", Fixed: titleFecmnTextures},
		},
	},
	{
		Key:   "mainmenu",
		Label: "Menu principal (fundo e botões)",
		Sources: []textureSource{
			{Rel: "frontend/mainmenu.tex", Fixed: mainMenuTextures},
		},
	},
	{
		Key:   "mmback",
		Label: "Menu principal — jogadores e estádios",
		Sources: []textureSource{
			{Rel: "frontend/mmback.tex"},
		},
	},
	{
		Key:   "loading",
		Label: "Telas de carregamento (LOADING!!)",
		Sources: []textureSource{
			{Rel: "frontend/loading.big", SkipPrefixes: []string{"tips_"}},
			{Rel: "frontend/fecmn.tex", Fixed: []string{"loading_text.bct"}},
		},
	},
	{
		Key:   "tutorial",
		Label: "Tutorial / dicas (DUGOUT CATCH)",
		Sources: []textureSource{
			{Rel: "frontend/loading.big", Fixed: tutorialTipsTextures},
		},
	},
	{
		Key:   "legal",
		Label: "Tela legal / logos oficiais",
		Sources: []textureSource{
			{Rel: "frontend/fecmn.tex", Fixed: legalFecmnTextures},
		},
	},
	{
		Key:   "challenge",
		Label: "Desafios / Cooperstown",
		Sources: []textureSource{
			{Rel: "frontend/mmchallenge.tex", Fixed: challengeTextures},
		},
	},
	{
		Key:   "credits",
		Label: "Créditos (rolagem)",
		Sources: []textureSource{
			{Rel: "frontend/credits.tex"},
		},
	},
}

const (
	videoGroupKey   = "videos"
	videoGroupLabel = "Vídeos (.bik) — abertura, trailer, créditos"
)

var videoRoles = map[string]string{
	"bal_intro.bik":          "Abertura / intro do jogo (maior vídeo de todos)",
	"2KSports.bik":           "Logo 2K Sports",
	"mlb2k9.bik":             "Vídeo MLB 2K9 (ação Play_2k9 do menu)",
	"Trailer.bik":            "Trailer",
	"Credits.bik":            "Créditos em vídeo",
	"endmovie.bik":           "Vídeo final do modo carreira (endmovie)",
	"recap.bik":              "Recap / melhores momentos",
	"mlb.bik":                "Vídeo MLB",
	"allstar.bik":            "Vídeo All-Star",
	"japan.bik":              "Intro Japão",
	"mexico.bik":             "Intro México",
	"Cooperstown.bik":        "Cooperstown",
	"HallOfFame.bik":         "Hall of Fame",
	"BCG.bik":                "Vídeo BCG",
	"boggs.bik":              "Lenda — Wade Boggs",
	"brooks.bik":             "Lenda — Brooks Robinson",
	"clemente.bik":           "Lenda — Roberto Clemente",
	"jackson.bik":            "Lenda — Reggie Jackson",
	"ozzie.bik":              "Lenda — Ozzie Smith",
	"Ruth.bik":               "Lenda — Babe Ruth",
	"sandberg.bik":           "Lenda — Ryne Sandberg",
	"winfield.bik":           "Lenda — Dave Winfield",
	"AMLeagueMVP.bik":        "Prêmio — MVP da Liga Americana",
	"AllstarMVP.bik":         "Prêmio — MVP do All-Star",
	"AllstarTrophy.bik":      "Prêmio — troféu All-Star",
	"BabeRuthAward.bik":      "Prêmio — Babe Ruth Award",
	"BattingCrown.bik":       "Prêmio — Batting Crown",
	"GoldenGlove.bik":        "Prêmio — Golden Glove",
	"HRPBTokyo.bik":          "Home Run Pinball — Tóquio",
	"HRPBTrophy.bik":         "Home Run Pinball — troféu",
	"HRPBVegas.bik":          "Home Run Pinball — Las Vegas",
	"JapanAllStarTrophy.bik": "Prêmio — troféu All-Star do Japão",
	"LegacyAward.bik":        "Prêmio — Legacy Award",
	"MagazineCover.bik":      "Capa de revista",
	"NALeagueMVP.bik":        "Prêmio — MVP da Liga Nacional",
	"WorldSeriesMVP.bik":     "Prêmio — MVP da World Series",
	"WorldSeriesTrophy.bik":  "Prêmio — troféu da World Series",
}

var videoPriority = []string{
	"bal_intro.bik",
	"2KSports.bik",
	"mlb2k9.bik",
	"Trailer.bik",
	"Credits.bik",
	"endmovie.bik",
	"recap.bik",
	"mlb.bik",
	"allstar.bik",
	"japan.bik",
	"mexico.bik",
	"Cooperstown.bik",
	"HallOfFame.bik",
}

var knownTextureRels = func() map[string]bool {
	out := map[string]bool{}
	for _, group := range textureGroups {
		for _, src := range group.Sources {
			out[src.Rel] = true
		}
	}
	return out
}()

// BackgroundGroup é um grupo de telas/vídeos exibido no editor.
type BackgroundGroup struct {
	Key   string `json:"key"`
	Label string `json:"label"`
}

// BackgroundRow descreve uma textura ou vídeo descoberto no game/data.
type BackgroundRow struct {
	IID      string `json:"iid"`
	Kind     string `json:"kind"`
	GroupKey string `json:"group_key"`
	Group    string `json:"group"`
	Rel      string `json:"rel"`
	Entry    string `json:"entry"`
	Width    int    `json:"width"`
	Height   int    `json:"height"`
	Fmt      any    `json:"fmt"`
	Size     int64  `json:"size"`
	Offset   int    `json:"offset"`
	Safe     bool   `json:"safe"`
	Reason   string `json:"reason"`
	Role     string `json:"role"`
	Frames   int    `json:"frames,omitempty"`
}

// BackgroundCatalog reúne grupos, linhas e papéis dos vídeos.
type BackgroundCatalog struct {
	Rows       []BackgroundRow   `json:"rows"`
	Groups     []BackgroundGroup `json:"groups"`
	VideoRoles map[string]string `json:"video_roles"`
}

// BackgroundImageUpload é uma imagem (PNG/JPG/GIF/BMP em data URL/base64)
// enviada pelo frontend para substituir uma textura.
type BackgroundImageUpload struct {
	Entry   string `json:"entry"`
	DataURL string `json:"dataURL"`
}

// BackgroundSaveResult descreve a gravação de um arquivo de telas/vídeos.
type BackgroundSaveResult struct {
	Rel    string   `json:"rel"`
	Backup string   `json:"backup"`
	SHA256 string   `json:"sha256"`
	Size   int      `json:"size"`
	Saved  []string `json:"saved"`
}

// VideoPickResult é o resultado do seletor nativo de vídeo .bik.
type VideoPickResult struct {
	Cancelled bool   `json:"cancelled"`
	Path      string `json:"path"`
	Name      string `json:"name"`
	Width     int    `json:"width"`
	Height    int    `json:"height"`
	Frames    int    `json:"frames"`
	Size      int64  `json:"size"`
	Signature string `json:"signature"`
	Valid     bool   `json:"valid"`
	Reason    string `json:"reason"`
}

type bgCachedArchive struct {
	fingerprint string
	arch        *codec.BackgroundArchive
}

func fileFingerprint(path string) (string, error) {
	info, err := os.Stat(path)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("%d:%d", info.ModTime().UnixNano(), info.Size()), nil
}

func (s *EditorService) cachedArchive(dir, rel string) (*codec.BackgroundArchive, error) {
	path := s.dataPath(dir, rel)
	fp, err := fileFingerprint(path)
	if err != nil {
		return nil, err
	}
	s.bgMu.Lock()
	if entry, ok := s.bgArchives[rel]; ok && entry.fingerprint == fp {
		arch := entry.arch
		s.bgMu.Unlock()
		return arch, nil
	}
	s.bgMu.Unlock()
	arch, err := codec.LoadBackground(path)
	if err != nil {
		return nil, err
	}
	s.bgMu.Lock()
	if s.bgArchives == nil {
		s.bgArchives = map[string]bgCachedArchive{}
	}
	s.bgArchives[rel] = bgCachedArchive{fingerprint: fp, arch: arch}
	s.bgMu.Unlock()
	return arch, nil
}

func (s *EditorService) updateArchiveCache(rel, fingerprint string, arch *codec.BackgroundArchive) {
	s.bgMu.Lock()
	if s.bgArchives == nil {
		s.bgArchives = map[string]bgCachedArchive{}
	}
	s.bgArchives[rel] = bgCachedArchive{fingerprint: fingerprint, arch: arch}
	prefix := rel + "|"
	for key := range s.bgPreviews {
		if strings.HasPrefix(key, prefix) {
			delete(s.bgPreviews, key)
		}
	}
	s.bgMu.Unlock()
}

func forwardSlash(rel string) string {
	return strings.ReplaceAll(rel, "\\", "/")
}

// BackgroundCatalog descobre as texturas das telas e os vídeos .bik em game/data.
func (s *EditorService) BackgroundCatalog() (BackgroundCatalog, error) {
	dir, err := s.resolve()
	if err != nil {
		return BackgroundCatalog{}, err
	}
	rows := []BackgroundRow{}
	for _, group := range textureGroups {
		for _, src := range group.Sources {
			arch, err := s.cachedArchive(dir, src.Rel)
			if err != nil || arch == nil {
				continue
			}
			var entries []codec.BGEntry
			if src.Fixed != nil {
				for _, name := range src.Fixed {
					if entry, ok := arch.Entry(name); ok {
						entries = append(entries, *entry)
					}
				}
			} else {
				entries = arch.Entries
			}
			if len(src.SkipPrefixes) > 0 {
				filtered := make([]codec.BGEntry, 0, len(entries))
				for _, entry := range entries {
					skip := false
					for _, prefix := range src.SkipPrefixes {
						if strings.HasPrefix(entry.Name, prefix) {
							skip = true
							break
						}
					}
					if !skip {
						filtered = append(filtered, entry)
					}
				}
				entries = filtered
			}
			for _, entry := range entries {
				name := entry.Name
				if !arch.IsTextureEntry(name) {
					continue
				}
				width, height, format, err := arch.TextureInfo(name)
				if err != nil {
					continue
				}
				safe, reason := arch.ReplacementSafety(name)
				rows = append(rows, BackgroundRow{
					IID:      src.Rel + "::" + name,
					Kind:     "texture",
					GroupKey: group.Key,
					Group:    group.Label,
					Rel:      src.Rel,
					Entry:    name,
					Width:    width,
					Height:   height,
					Fmt:      format,
					Size:     int64(entry.CompressedSize),
					Offset:   entry.DataOffset,
					Safe:     safe,
					Reason:   reason,
					Role:     "",
				})
			}
		}
	}

	miscDir := s.dataPath(dir, "misc")
	if info, err := os.Stat(miscDir); err == nil && info.IsDir() {
		dirents, _ := os.ReadDir(miscDir)
		type videoFile struct {
			name string
		}
		var videos []videoFile
		for _, de := range dirents {
			if de.IsDir() {
				continue
			}
			if !strings.HasSuffix(strings.ToLower(de.Name()), ".bik") {
				continue
			}
			videos = append(videos, videoFile{name: de.Name()})
		}
		priority := make(map[string]int, len(videoPriority))
		for i, name := range videoPriority {
			priority[name] = i
		}
		sort.SliceStable(videos, func(i, j int) bool {
			ni, nj := videos[i].name, videos[j].name
			pi, oki := priority[ni]
			pj, okj := priority[nj]
			if oki && okj {
				return pi < pj
			}
			if oki != okj {
				return oki
			}
			li, lj := strings.ToLower(ni), strings.ToLower(nj)
			if li != lj {
				return li < lj
			}
			return ni < nj
		})
		for _, v := range videos {
			name := v.name
			rel := "misc/" + name
			path := filepath.Join(miscDir, name)
			info, err := codec.ReadBikInfo(path)
			row := BackgroundRow{
				IID:      rel + "::" + name,
				Kind:     "video",
				GroupKey: videoGroupKey,
				Group:    videoGroupLabel,
				Rel:      rel,
				Entry:    name,
				Fmt:      "BIK",
				Offset:   0,
				Role:     videoRolesOr(name),
				Frames:   info.Frames,
				Safe:     info.Valid,
				Reason:   info.Reason,
				Width:    info.Width,
				Height:   info.Height,
				Size:     info.Size,
			}
			if err != nil {
				row.Width = 0
				row.Height = 0
				row.Frames = 0
				row.Safe = false
				row.Reason = fmt.Sprintf("não foi possível ler: %v", err)
				row.Size = 0
			}
			rows = append(rows, row)
		}
	}

	groups := make([]BackgroundGroup, 0, len(textureGroups)+1)
	for _, group := range textureGroups {
		groups = append(groups, BackgroundGroup{Key: group.Key, Label: group.Label})
	}
	groups = append(groups, BackgroundGroup{Key: videoGroupKey, Label: videoGroupLabel})
	roles := make(map[string]string, len(videoRoles))
	for k, v := range videoRoles {
		roles[k] = v
	}
	return BackgroundCatalog{Rows: rows, Groups: groups, VideoRoles: roles}, nil
}

func videoRolesOr(name string) string {
	if role, ok := videoRoles[name]; ok {
		return role
	}
	return "Vídeo Bink"
}

// BackgroundPreview gera um PNG (com alfa de exibição corrigido) da textura.
func (s *EditorService) BackgroundPreview(rel, entry string, width int) ([]byte, error) {
	if !knownTextureRels[rel] {
		return nil, fmt.Errorf("origem de textura desconhecida: %s", rel)
	}
	dir, err := s.resolve()
	if err != nil {
		return nil, err
	}
	path := s.dataPath(dir, rel)
	fp, err := fileFingerprint(path)
	if err != nil {
		return nil, fmt.Errorf("arquivo de textura não encontrado: %s", rel)
	}
	key := fmt.Sprintf("%s|%s|%s|%d", rel, entry, fp, width)
	s.bgMu.Lock()
	if data, ok := s.bgPreviews[key]; ok {
		s.bgMu.Unlock()
		return data, nil
	}
	s.bgMu.Unlock()
	arch, err := s.cachedArchive(dir, rel)
	if err != nil {
		return nil, err
	}
	rgba, w, h, err := arch.DecodeTexture(entry)
	if err != nil {
		return nil, err
	}
	display := codec.RGBAForDisplay(rgba)
	if width > 0 && width < w {
		nh := int(math.Round(float64(h) * float64(width) / float64(w)))
		if nh < 1 {
			nh = 1
		}
		display = resizeRGBA(display, w, h, width, nh)
		w, h = width, nh
	}
	png, err := encodePNG(display, w, h)
	if err != nil {
		return nil, err
	}
	s.bgMu.Lock()
	if s.bgPreviews == nil {
		s.bgPreviews = map[string][]byte{}
	}
	s.bgPreviews[key] = png
	s.bgMu.Unlock()
	return png, nil
}

func decodeBase64Image(data string) ([]byte, error) {
	payload := strings.TrimSpace(data)
	if strings.HasPrefix(payload, "data:") {
		if idx := strings.Index(payload, ","); idx >= 0 {
			payload = payload[idx+1:]
		}
	}
	payload = strings.TrimSpace(payload)
	raw, err := base64.StdEncoding.DecodeString(payload)
	if err != nil {
		if raw2, err2 := base64.RawStdEncoding.DecodeString(payload); err2 == nil {
			return raw2, nil
		}
		return nil, fmt.Errorf("imagem em base64 inválida: %v", err)
	}
	return raw, nil
}

// SaveBackgroundImages valida, cria backup verificado e grava um arquivo de
// texturas (frontend/*.tex ou frontend/loading.big) com as substituições.
func (s *EditorService) SaveBackgroundImages(rel string, uploads []BackgroundImageUpload) (BackgroundSaveResult, error) {
	rel = forwardSlash(rel)
	if !knownTextureRels[rel] {
		return BackgroundSaveResult{}, fmt.Errorf("arquivo de telas inválido: %s", rel)
	}
	if len(uploads) == 0 {
		return BackgroundSaveResult{}, fmt.Errorf("nenhuma imagem para salvar em %s", rel)
	}
	dir, err := s.resolve()
	if err != nil {
		return BackgroundSaveResult{}, err
	}
	s.saveMu.Lock()
	defer s.saveMu.Unlock()
	if err := ensureGameClosed(); err != nil {
		return BackgroundSaveResult{}, err
	}
	target := s.dataPath(dir, rel)
	raw, err := codec.ReadFile(target)
	if err != nil {
		return BackgroundSaveResult{}, err
	}
	expectedHash := codec.Sha256Hex(raw)
	arch, err := codec.BackgroundArchiveFromBytes(target, raw)
	if err != nil {
		return BackgroundSaveResult{}, err
	}
	ordered := make([]codec.TextureReplacement, 0, len(uploads))
	positions := map[string]int{}
	for _, upload := range uploads {
		name := upload.Entry
		if _, exists := arch.Entry(name); !exists {
			return BackgroundSaveResult{}, fmt.Errorf("%s: textura não encontrada em %s", name, rel)
		}
		if !arch.IsTextureEntry(name) {
			return BackgroundSaveResult{}, fmt.Errorf("%s: não é uma textura de %s", name, rel)
		}
		if safe, reason := arch.ReplacementSafety(name); !safe {
			return BackgroundSaveResult{}, fmt.Errorf("%s: %s", name, reason)
		}
		encoded, err := decodeBase64Image(upload.DataURL)
		if err != nil {
			return BackgroundSaveResult{}, fmt.Errorf("%s: %v", name, err)
		}
		rgba, sw, sh, err := decodeImageRGBA(encoded)
		if err != nil {
			return BackgroundSaveResult{}, fmt.Errorf("%s: %v", name, err)
		}
		original, tw, th, err := arch.DecodeTexture(name)
		if err != nil {
			return BackgroundSaveResult{}, fmt.Errorf("%s: %v", name, err)
		}
		if sw != tw || sh != th {
			rgba = resizeRGBA(rgba, sw, sh, tw, th)
		}
		if len(rgba) != tw*th*4 {
			return BackgroundSaveResult{}, fmt.Errorf("%s: RGBA com tamanho inesperado", name)
		}
		stored := codec.RGBAForStorage(rgba, original)
		if pos, ok := positions[name]; ok {
			ordered[pos].RGBA = stored
		} else {
			positions[name] = len(ordered)
			ordered = append(ordered, codec.TextureReplacement{Name: name, RGBA: stored})
		}
	}
	candidate, err := arch.BuildWithReplacements(ordered)
	if err != nil {
		return BackgroundSaveResult{}, err
	}
	savedNames := make([]string, len(ordered))
	for i, replacement := range ordered {
		savedNames[i] = replacement.Name
	}
	validator := func(b []byte) error {
		candidateArch, err := codec.BackgroundArchiveFromBytes(target, b)
		if err != nil {
			return err
		}
		for _, name := range savedNames {
			decoded, w, h, err := candidateArch.DecodeTexture(name)
			if err != nil {
				return err
			}
			if len(decoded) != w*h*4 {
				return fmt.Errorf("%s: textura decodificada com tamanho inválido", name)
			}
		}
		return nil
	}
	backup, err := codec.WriteFileAtomic(target, expectedHash, candidate, validator)
	if err != nil {
		return BackgroundSaveResult{}, err
	}
	if newArch, err := codec.BackgroundArchiveFromBytes(target, candidate); err == nil {
		if fp, err := fileFingerprint(target); err == nil {
			s.updateArchiveCache(rel, fp, newArch)
		}
	}
	return BackgroundSaveResult{
		Rel:    rel,
		Backup: backup,
		SHA256: codec.Sha256Hex(candidate),
		Size:   len(candidate),
		Saved:  savedNames,
	}, nil
}

func validVideoRelEntry(rel, entry string) bool {
	if rel != "misc/"+entry {
		return false
	}
	if entry == "" || entry == "." || entry == ".." {
		return false
	}
	if strings.ContainsAny(entry, `/\`) {
		return false
	}
	return strings.HasSuffix(strings.ToLower(entry), ".bik")
}

// SaveBackgroundVideo valida, cria backup verificado e grava um novo .bik.
func (s *EditorService) SaveBackgroundVideo(rel, entry, sourcePath string) (BackgroundSaveResult, error) {
	rel = forwardSlash(rel)
	if !validVideoRelEntry(rel, entry) {
		return BackgroundSaveResult{}, fmt.Errorf("vídeo inválido: %s", rel)
	}
	if strings.TrimSpace(sourcePath) == "" {
		return BackgroundSaveResult{}, fmt.Errorf("nenhum arquivo de vídeo escolhido")
	}
	dir, err := s.resolve()
	if err != nil {
		return BackgroundSaveResult{}, err
	}
	s.saveMu.Lock()
	defer s.saveMu.Unlock()
	if err := ensureGameClosed(); err != nil {
		return BackgroundSaveResult{}, err
	}
	target := s.dataPath(dir, "misc/"+entry)
	absSource, err := filepath.Abs(sourcePath)
	if err != nil {
		return BackgroundSaveResult{}, err
	}
	absTarget, err := filepath.Abs(target)
	if err != nil {
		return BackgroundSaveResult{}, err
	}
	if strings.EqualFold(filepath.Clean(absSource), filepath.Clean(absTarget)) {
		return BackgroundSaveResult{}, fmt.Errorf("Escolha um arquivo de vídeo diferente do original.")
	}
	info, err := codec.ValidateBikFile(sourcePath)
	if err != nil {
		return BackgroundSaveResult{}, err
	}
	_ = info
	candidate, err := os.ReadFile(sourcePath)
	if err != nil {
		return BackgroundSaveResult{}, fmt.Errorf("não foi possível ler o vídeo de origem: %v", err)
	}
	raw, err := codec.ReadFile(target)
	if err != nil {
		return BackgroundSaveResult{}, err
	}
	expectedHash := codec.Sha256Hex(raw)
	validator := func(b []byte) error {
		_, err := codec.ValidateBikBytes(b)
		return err
	}
	backup, err := codec.WriteFileAtomic(target, expectedHash, candidate, validator)
	if err != nil {
		return BackgroundSaveResult{}, err
	}
	return BackgroundSaveResult{
		Rel:    rel,
		Backup: backup,
		SHA256: codec.Sha256Hex(candidate),
		Size:   len(candidate),
		Saved:  []string{entry},
	}, nil
}

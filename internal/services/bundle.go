package services

import (
	"archive/zip"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"

	"thebigs2editor/internal/codec"
)

// Pacotes portáteis (.tb2pack): ZIP com manifest.json + arquivos do jogo em
// files/<caminho relativo a game/data>. Servem para trocar jogadores, times,
// uniformes, elencos, textos, kits, heads, telas e áudio entre criadores.
// A importação valida hashes e formatos antes de substituir, com backup de
// cada arquivo alterado; nada é apagado.

const bundleFormat = "thebigs2-editor-pack"
const bundleVersion = 1

type BundleCategory struct {
	ID    string `json:"id"`
	Label string `json:"label"`
	Hint  string `json:"hint"`
	Files int    `json:"files"`
	Size  int64  `json:"size"`
}

type bundleCategoryDef struct {
	ID       string
	Label    string
	Hint     string
	Explicit []string
	ScanDirs []string
	Filters  []string // extensões aceitas ao varrer pastas (vazio = todas)
}

var bundleCategoryDefs = []bundleCategoryDef{
	{
		ID: "database", Label: "Jogadores, times, uniformes, elencos e estádios (.bcd)",
		Hint: "database/players.bcd, teams.bcd, uniforms.bcd, rosters.bcd e stadiums.bcd",
		Explicit: []string{
			"database/players.bcd", "database/teams.bcd", "database/uniforms.bcd",
			"database/rosters.bcd", "database/stadiums.bcd",
		},
	},
	{
		ID: "texts", Label: "Textos do jogo",
		Hint:     "frontend/globstr.bcs, audio/music.txt e audio/ditty.txt",
		Explicit: []string{"frontend/globstr.bcs", "audio/music.txt", "audio/ditty.txt"},
	},
	{
		ID: "languages", Label: "Pacotes de idioma (textos_idiomas/)",
		Hint:     "Arquivos globstr_*.bcs e correlatos em textos_idiomas/",
		ScanDirs: []string{"textos_idiomas"},
	},
	{
		ID: "audio", Label: "Bancos e eventos de áudio (pasta audio/)",
		Hint:     "Os 6 bancos .big, scenegraph.txt, emitters.txt e audio_textos.json",
		ScanDirs: []string{"audio"},
	},
	{
		ID: "kits", Label: "Kits e texturas 3D dos jogadores (models/players/)",
		Hint:     "models/players/*.tex, createplayer.tex, playerbodies.big e team.tex",
		ScanDirs: []string{"models/players"},
		Filters:  []string{".tex", ".big"},
	},
	{
		ID: "heads", Label: "Heads 3D (pasta heads/)",
		Hint:     "headXXXX.big, headXXXX.tex e arquivos de apoio da pasta heads/",
		ScanDirs: []string{"heads"},
		Filters:  []string{".big", ".tex", ".txt", ".bct"},
	},
	{
		ID: "backgrounds", Label: "Telas e vídeos",
		Hint: "Texturas de frontend (mainmenu, fecmn, mmback, loading, mmchallenge, credits) e misc/*.bik",
		Explicit: []string{
			"frontend/mainmenu.tex", "frontend/fecmn.tex", "frontend/mmback.tex",
			"frontend/loading.big", "frontend/mmchallenge.tex", "frontend/credits.tex",
		},
		ScanDirs: []string{"misc"},
		Filters:  []string{".bik"},
	},
	{
		ID: "photos", Label: "Fotos 2D (photos.big)",
		Hint:     "frontend/photos.big ou database/photos.big",
		Explicit: []string{"frontend/photos.big", "database/photos.big"},
	},
}

type bundleFileInfo struct {
	Path     string `json:"path"`
	Category string `json:"category"`
	Size     int64  `json:"size"`
	SHA256   string `json:"sha256"`
}

type BundleManifest struct {
	Format    string           `json:"format"`
	Version   int              `json:"version"`
	CreatedAt string           `json:"createdAt"`
	Source    string           `json:"source"`
	Files     []bundleFileInfo `json:"files"`
}

type BundleInspect struct {
	Path       string           `json:"path"`
	Format     string           `json:"format"`
	Version    int              `json:"version"`
	CreatedAt  string           `json:"createdAt"`
	Source     string           `json:"source"`
	TotalSize  int64            `json:"totalSize"`
	FileCount  int              `json:"fileCount"`
	Categories []BundleCategory `json:"categories"`
	Files      []bundleFileInfo `json:"files"`
}

type BundleResult struct {
	Path       string           `json:"path"`
	Size       int64            `json:"size"`
	FileCount  int              `json:"fileCount"`
	Categories []BundleCategory `json:"categories"`
	Manifest   BundleManifest   `json:"manifest"`
}

type BundleImportResult struct {
	Path       string   `json:"path"`
	Imported   []string `json:"imported"`
	Backups    []string `json:"backups"`
	Categories []string `json:"categories"`
	Bytes      int64    `json:"bytes"`
}

type BundleValidation struct {
	Path     string `json:"path"`
	OK       bool   `json:"ok"`
	Error    string `json:"error,omitempty"`
	SHA256   string `json:"sha256"`
	Size     int64  `json:"size"`
	Category string `json:"category"`
}

func bundleCategoryByID(id string) (bundleCategoryDef, bool) {
	for _, def := range bundleCategoryDefs {
		if def.ID == id {
			return def, true
		}
	}
	return bundleCategoryDef{}, false
}

func isBackupLikeName(name string) bool {
	lower := strings.ToLower(name)
	if strings.HasSuffix(lower, ".tmp") || strings.HasSuffix(lower, ".bak") {
		return true
	}
	if strings.Contains(lower, ".bak_") || strings.Contains(lower, ".orig") || strings.Contains(lower, ".backup") {
		return true
	}
	if strings.HasPrefix(name, ".") {
		return true
	}
	return false
}

func extAllowed(name string, filters []string) bool {
	if len(filters) == 0 {
		return true
	}
	ext := strings.ToLower(filepath.Ext(name))
	for _, f := range filters {
		if ext == strings.ToLower(f) {
			return true
		}
	}
	return false
}

// categoryFiles descobre os arquivos relativos (com /) de uma categoria,
// respeitando origens individuais.
func (s *EditorService) categoryFiles(dir, catID string) []string {
	def, ok := bundleCategoryByID(catID)
	if !ok {
		return nil
	}
	seen := map[string]bool{}
	var rels []string
	add := func(rel string) {
		rel = cleanRel(rel)
		if rel == "" || strings.HasPrefix(rel, "../") || strings.Contains(rel, "/../") || seen[strings.ToLower(rel)] {
			return
		}
		if isBackupLikeName(filepath.Base(rel)) {
			return
		}
		seen[strings.ToLower(rel)] = true
		rels = append(rels, rel)
	}
	for _, rel := range def.Explicit {
		eff := s.dataPath(dir, rel)
		if st, err := os.Stat(eff); err == nil && !st.IsDir() {
			add(rel)
		}
	}
	for _, scan := range def.ScanDirs {
		folder := s.dataPath(dir, scan)
		_ = filepath.WalkDir(folder, func(path string, d os.DirEntry, err error) error {
			if err != nil || d == nil || d.IsDir() {
				return nil
			}
			name := d.Name()
			if isBackupLikeName(name) || !extAllowed(name, def.Filters) {
				return nil
			}
			sub, relErr := filepath.Rel(folder, path)
			if relErr != nil {
				return nil
			}
			rel := scan + "/" + filepath.ToSlash(sub)
			// Só inclui se o caminho efetivo resolver para este arquivo.
			if st, statErr := os.Stat(s.dataPath(dir, rel)); statErr == nil && !st.IsDir() {
				add(rel)
			}
			return nil
		})
	}
	sort.Strings(rels)
	return rels
}

// BundleCategories lista as categorias disponíveis com contagem/tamanho atuais.
func (s *EditorService) BundleCategories() ([]BundleCategory, error) {
	dir, err := s.resolve()
	if err != nil {
		return nil, err
	}
	out := make([]BundleCategory, 0, len(bundleCategoryDefs))
	for _, def := range bundleCategoryDefs {
		cat := BundleCategory{ID: def.ID, Label: def.Label, Hint: def.Hint}
		for _, rel := range s.categoryFiles(dir, def.ID) {
			if st, statErr := os.Stat(s.dataPath(dir, rel)); statErr == nil && !st.IsDir() {
				cat.Files++
				cat.Size += st.Size()
			}
		}
		out = append(out, cat)
	}
	return out, nil
}

func normalizeBundleCategories(categories []string) ([]string, error) {
	if len(categories) == 0 {
		return nil, fmt.Errorf("nenhuma categoria selecionada para o pacote")
	}
	seen := map[string]bool{}
	out := make([]string, 0, len(categories))
	for _, raw := range categories {
		id := strings.ToLower(strings.TrimSpace(raw))
		if id == "all" || id == "tudo" {
			for _, def := range bundleCategoryDefs {
				if !seen[def.ID] {
					seen[def.ID] = true
					out = append(out, def.ID)
				}
			}
			continue
		}
		if _, ok := bundleCategoryByID(id); !ok {
			return nil, fmt.Errorf("categoria desconhecida: %s", raw)
		}
		if !seen[id] {
			seen[id] = true
			out = append(out, id)
		}
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("nenhuma categoria selecionada para o pacote")
	}
	return out, nil
}

func writeBundleFile(dest string, data []byte) error {
	return writeExportFile(dest, data)
}

func zipMethodFor(rel string) uint16 {
	ext := strings.ToLower(filepath.Ext(rel))
	switch ext {
	case ".bcd", ".bcs", ".txt", ".json":
		return zip.Deflate
	default:
		return zip.Store
	}
}

// ExportBundleTo cria um pacote .tb2pack no destino informado.
func (s *EditorService) ExportBundleTo(dest string, categories []string) (BundleResult, error) {
	dir, err := s.resolve()
	if err != nil {
		return BundleResult{}, err
	}
	cats, err := normalizeBundleCategories(categories)
	if err != nil {
		return BundleResult{}, err
	}
	dest = strings.TrimSpace(dest)
	if dest == "" {
		return BundleResult{}, fmt.Errorf("destino do pacote não informado")
	}
	absDest, err := filepath.Abs(dest)
	if err != nil {
		return BundleResult{}, fmt.Errorf("destino inválido: %v", err)
	}
	if err := os.MkdirAll(filepath.Dir(absDest), 0o755); err != nil {
		return BundleResult{}, fmt.Errorf("não foi possível criar a pasta de destino: %v", err)
	}
	// Nunca sobrescrever arquivos dentro de game/data por acidente.
	if relToData, relErr := filepath.Rel(dir, absDest); relErr == nil && relToData != ".." && !strings.HasPrefix(relToData, ".."+string(filepath.Separator)) && !filepath.IsAbs(relToData) {
		return BundleResult{}, fmt.Errorf("o pacote não pode ser salvo dentro da pasta game/data")
	}

	type item struct {
		rel  string
		path string
		cat  string
		size int64
		sha  string
	}
	var items []item
	catStats := map[string]*BundleCategory{}
	for _, def := range bundleCategoryDefs {
		catStats[def.ID] = &BundleCategory{ID: def.ID, Label: def.Label, Hint: def.Hint}
	}
	for _, catID := range cats {
		for _, rel := range s.categoryFiles(dir, catID) {
			src := s.dataPath(dir, rel)
			st, statErr := os.Stat(src)
			if statErr != nil || st.IsDir() {
				continue
			}
			// Hash em streaming antes de montar o manifesto.
			f, openErr := os.Open(src)
			if openErr != nil {
				return BundleResult{}, fmt.Errorf("não foi possível ler %s: %v", rel, openErr)
			}
			h := sha256.New()
			n, copyErr := io.Copy(h, f)
			_ = f.Close()
			if copyErr != nil {
				return BundleResult{}, fmt.Errorf("falha ao ler %s: %v", rel, copyErr)
			}
			items = append(items, item{rel: rel, path: src, cat: catID, size: n, sha: hex.EncodeToString(h.Sum(nil))})
			cs := catStats[catID]
			cs.Files++
			cs.Size += n
		}
	}
	if len(items) == 0 {
		return BundleResult{}, fmt.Errorf("nenhum arquivo encontrado nas categorias selecionadas")
	}
	sort.Slice(items, func(i, j int) bool { return items[i].rel < items[j].rel })

	tmp, err := os.CreateTemp(filepath.Dir(absDest), ".tb2pack-*.tmp")
	if err != nil {
		return BundleResult{}, fmt.Errorf("não foi possível criar o pacote: %v", err)
	}
	tmpPath := tmp.Name()
	cleanup := func() {
		_ = tmp.Close()
		_ = os.Remove(tmpPath)
	}
	zw := zip.NewWriter(tmp)
	manifest := BundleManifest{
		Format: bundleFormat, Version: bundleVersion,
		CreatedAt: time.Now().Format(time.RFC3339), Source: dir,
	}
	ok := false
	defer func() {
		if !ok {
			cleanup()
		}
	}()
	for _, it := range items {
		hdr := &zip.FileHeader{Name: "files/" + it.rel, Method: zipMethodFor(it.rel)}
		hdr.Modified = time.Now()
		hdr.UncompressedSize64 = uint64(it.size)
		w, createErr := zw.CreateHeader(hdr)
		if createErr != nil {
			return BundleResult{}, fmt.Errorf("falha ao criar entrada %s: %v", it.rel, createErr)
		}
		src, openErr := os.Open(it.path)
		if openErr != nil {
			return BundleResult{}, fmt.Errorf("não foi possível ler %s: %v", it.rel, openErr)
		}
		wh := sha256.New()
		n, copyErr := io.Copy(io.MultiWriter(w, wh), src)
		_ = src.Close()
		if copyErr != nil {
			return BundleResult{}, fmt.Errorf("falha ao copiar %s: %v", it.rel, copyErr)
		}
		if n != it.size || hex.EncodeToString(wh.Sum(nil)) != it.sha {
			return BundleResult{}, fmt.Errorf("o arquivo %s mudou durante a exportação; tente novamente", it.rel)
		}
		manifest.Files = append(manifest.Files, bundleFileInfo{Path: it.rel, Category: it.cat, Size: it.size, SHA256: it.sha})
	}
	mw, err := zw.Create("manifest.json")
	if err != nil {
		return BundleResult{}, err
	}
	rawManifest, err := json.MarshalIndent(manifest, "", "  ")
	if err != nil {
		return BundleResult{}, err
	}
	if _, err := mw.Write(append(rawManifest, '\n')); err != nil {
		return BundleResult{}, err
	}
	if err := zw.Close(); err != nil {
		return BundleResult{}, fmt.Errorf("falha ao finalizar o pacote: %v", err)
	}
	if err := tmp.Sync(); err != nil {
		cleanup()
		return BundleResult{}, fmt.Errorf("falha ao sincronizar o pacote: %v", err)
	}
	if err := tmp.Close(); err != nil {
		cleanup()
		return BundleResult{}, fmt.Errorf("falha ao fechar o pacote: %v", err)
	}
	if err := os.Rename(tmpPath, absDest); err != nil {
		cleanup()
		return BundleResult{}, fmt.Errorf("falha ao salvar o pacote: %v", err)
	}
	ok = true
	st, _ := os.Stat(absDest)
	var size int64
	if st != nil {
		size = st.Size()
	}
	var catList []BundleCategory
	for _, id := range cats {
		if cs := catStats[id]; cs != nil && cs.Files > 0 {
			catList = append(catList, *cs)
		}
	}
	return BundleResult{Path: absDest, Size: size, FileCount: len(items), Categories: catList, Manifest: manifest}, nil
}

// ExportBundle abre o diálogo nativo de salvar e exporta o pacote.
func (s *EditorService) ExportBundle(categories []string) (BundleResult, error) {
	if _, err := s.resolve(); err != nil {
		return BundleResult{}, err
	}
	app := application.Get()
	if app == nil || app.Dialog == nil {
		return BundleResult{}, fmt.Errorf("diálogo nativo indisponível")
	}
	name := "thebigs2_pack_" + time.Now().Format("20060102_150405") + ".tb2pack"
	dlg := app.Dialog.SaveFile()
	dlg.SetOptions(&application.SaveFileDialogOptions{
		Title:                "Exportar pacote do The Bigs 2 (.tb2pack)",
		Filename:             name,
		CanCreateDirectories: true,
		Filters: []application.FileFilter{
			{DisplayName: "Pacote do The Bigs 2", Pattern: "*.tb2pack"},
			{DisplayName: "Todos os arquivos", Pattern: "*.*"},
		},
		AllowOtherFileTypes: true,
	})
	dest, err := dlg.PromptForSingleSelection()
	if err != nil {
		if dialogCancelled(err) {
			return BundleResult{}, nil
		}
		return BundleResult{}, err
	}
	if strings.TrimSpace(dest) == "" {
		return BundleResult{}, nil
	}
	if filepath.Ext(dest) == "" {
		dest += ".tb2pack"
	}
	return s.ExportBundleTo(dest, categories)
}

func readBundleManifest(zr *zip.Reader) (BundleManifest, *zip.File, error) {
	var manifest BundleManifest
	for _, f := range zr.File {
		if f.Name == "manifest.json" {
			rc, err := f.Open()
			if err != nil {
				return manifest, nil, fmt.Errorf("não foi possível abrir manifest.json: %v", err)
			}
			raw, err := io.ReadAll(io.LimitReader(rc, 32<<20))
			_ = rc.Close()
			if err != nil {
				return manifest, nil, fmt.Errorf("não foi possível ler manifest.json: %v", err)
			}
			if err := json.Unmarshal(raw, &manifest); err != nil {
				return manifest, nil, fmt.Errorf("manifest.json inválido: %v", err)
			}
			if manifest.Format != bundleFormat {
				return manifest, nil, fmt.Errorf("este arquivo não é um pacote do editor The Bigs 2 (formato %q)", manifest.Format)
			}
			if manifest.Version != bundleVersion {
				return manifest, nil, fmt.Errorf("versão de pacote não suportada: %d", manifest.Version)
			}
			return manifest, f, nil
		}
	}
	return manifest, nil, fmt.Errorf("pacote sem manifest.json")
}

func safeBundleRel(rel string) (string, bool) {
	rel = strings.ReplaceAll(strings.TrimSpace(rel), "\\", "/")
	rel = strings.TrimPrefix(rel, "/")
	if rel == "" || strings.Contains(rel, "\x00") {
		return "", false
	}
	for _, part := range strings.Split(rel, "/") {
		if part == "" || part == "." || part == ".." {
			return "", false
		}
	}
	if strings.Contains(rel, ":") {
		return "", false
	}
	return rel, true
}

// InspectBundle lê o manifesto e confere a presença das entradas no ZIP.
func (s *EditorService) InspectBundle(path string) (BundleInspect, error) {
	path = strings.TrimSpace(path)
	if path == "" {
		return BundleInspect{}, fmt.Errorf("caminho do pacote não informado")
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		return BundleInspect{}, err
	}
	zr, err := zip.OpenReader(abs)
	if err != nil {
		return BundleInspect{}, fmt.Errorf("não foi possível abrir o pacote: %v", err)
	}
	defer zr.Close()
	manifest, _, err := readBundleManifest(&zr.Reader)
	if err != nil {
		return BundleInspect{}, err
	}
	entries := map[string]*zip.File{}
	for _, f := range zr.File {
		entries[f.Name] = f
	}
	stats := map[string]*BundleCategory{}
	for _, def := range bundleCategoryDefs {
		stats[def.ID] = &BundleCategory{ID: def.ID, Label: def.Label, Hint: def.Hint}
	}
	out := BundleInspect{
		Path: abs, Format: manifest.Format, Version: manifest.Version,
		CreatedAt: manifest.CreatedAt, Source: manifest.Source,
		FileCount: len(manifest.Files),
	}
	for _, fi := range manifest.Files {
		rel, ok := safeBundleRel(fi.Path)
		if !ok {
			return BundleInspect{}, fmt.Errorf("caminho inválido no manifesto: %q", fi.Path)
		}
		entry := entries["files/"+rel]
		if entry == nil {
			return BundleInspect{}, fmt.Errorf("entrada ausente no pacote: %s", rel)
		}
		if _, ok := bundleCategoryByID(fi.Category); !ok {
			return BundleInspect{}, fmt.Errorf("categoria desconhecida no manifesto: %s", fi.Category)
		}
		fi.Path = rel
		out.Files = append(out.Files, fi)
		out.TotalSize += fi.Size
		if cs := stats[fi.Category]; cs != nil {
			cs.Files++
			cs.Size += fi.Size
		}
	}
	for _, def := range bundleCategoryDefs {
		if cs := stats[def.ID]; cs != nil && cs.Files > 0 {
			out.Categories = append(out.Categories, *cs)
		}
	}
	if len(out.Files) == 0 {
		return BundleInspect{}, fmt.Errorf("o pacote não contém arquivos")
	}
	return out, nil
}

// PickImportBundle abre o seletor de arquivo e inspeciona o pacote escolhido.
func (s *EditorService) PickImportBundle() (BundleInspect, error) {
	app := application.Get()
	if app == nil || app.Dialog == nil {
		return BundleInspect{}, fmt.Errorf("diálogo nativo indisponível")
	}
	dlg := app.Dialog.OpenFile()
	dlg.SetOptions(&application.OpenFileDialogOptions{
		Title:          "Abrir pacote do The Bigs 2 (.tb2pack)",
		CanChooseFiles: true, CanChooseDirectories: false,
		AllowsMultipleSelection: false,
	})
	paths, err := dlg.AddFilter("Pacote do The Bigs 2", "*.tb2pack").PromptForMultipleSelection()
	if err != nil {
		if dialogCancelled(err) {
			return BundleInspect{}, nil
		}
		return BundleInspect{}, err
	}
	if len(paths) == 0 {
		return BundleInspect{}, nil
	}
	return s.InspectBundle(paths[0])
}

var bundleValidationRules = map[string]func(candidate []byte, candidates map[string][]byte) error{
	"database/players.bcd": func(b []byte, _ map[string][]byte) error {
		_, err := codec.ParseDatabase(b)
		return err
	},
	"database/teams.bcd": func(b []byte, _ map[string][]byte) error {
		_, err := codec.ParseTeams(b)
		return err
	},
	"database/uniforms.bcd": func(b []byte, _ map[string][]byte) error {
		_, err := codec.ParseUniforms(b)
		return err
	},
	"database/rosters.bcd": func(b []byte, all map[string][]byte) error {
		players := all["database/players.bcd"]
		if players == nil {
			return nil
		}
		_, _, err := codec.ParseRosterAssignments(players, b)
		return err
	},
	"database/stadiums.bcd": func(b []byte, _ map[string][]byte) error {
		_ = codec.ParseStadiums(b)
		return nil
	},
	"frontend/globstr.bcs": func(b []byte, _ map[string][]byte) error {
		_, err := codec.ParseGlobalStrings(b)
		return err
	},
	"audio/music.txt": func(b []byte, _ map[string][]byte) error {
		_, err := codec.ParseMusicManifest(b)
		return err
	},
	"audio/ditty.txt": func(b []byte, _ map[string][]byte) error {
		_, err := codec.ParseDittyManifest(b)
		return err
	},
	"audio/audio_textos.json": func(b []byte, _ map[string][]byte) error {
		_, err := decodeAudioLabels(b)
		return err
	},
}

// ValidateBundle confere hashes/tamanhos das entradas e valida os formatos
// conhecidos antes de qualquer gravação.
func (s *EditorService) ValidateBundle(path string) ([]BundleValidation, bool, error) {
	inspect, err := s.InspectBundle(path)
	if err != nil {
		return nil, false, err
	}
	zr, err := zip.OpenReader(inspect.Path)
	if err != nil {
		return nil, false, err
	}
	defer zr.Close()
	entries := map[string]*zip.File{}
	for _, f := range zr.File {
		entries[f.Name] = f
	}
	allOK := true
	out := make([]BundleValidation, 0, len(inspect.Files))
	preloaded := map[string][]byte{}
	for _, fi := range inspect.Files {
		v := BundleValidation{Path: fi.Path, Category: fi.Category, Size: fi.Size, SHA256: fi.SHA256}
		f := entries["files/"+fi.Path]
		if f == nil {
			v.Error = "entrada ausente no ZIP"
			allOK = false
			out = append(out, v)
			continue
		}
		rc, openErr := f.Open()
		if openErr != nil {
			v.Error = openErr.Error()
			allOK = false
			out = append(out, v)
			continue
		}
		h := sha256.New()
		rule := bundleValidationRules[fi.Path]
		var data []byte
		if rule != nil {
			raw, readErr := io.ReadAll(io.LimitReader(rc, 256<<20))
			if readErr != nil {
				_ = rc.Close()
				v.Error = readErr.Error()
				allOK = false
				out = append(out, v)
				continue
			}
			data = raw
			_, _ = h.Write(raw)
		} else if _, copyErr := io.Copy(h, rc); copyErr != nil {
			_ = rc.Close()
			v.Error = copyErr.Error()
			allOK = false
			out = append(out, v)
			continue
		}
		_ = rc.Close()
		sum := hex.EncodeToString(h.Sum(nil))
		if sum != fi.SHA256 {
			v.Error = "SHA-256 não confere com o manifesto"
			allOK = false
		}
		if rule != nil {
			preloaded[fi.Path] = data
		}
		v.OK = v.Error == ""
		out = append(out, v)
	}
	// Depois de confirmar os hashes, valida os formatos conhecidos.
	for i := range out {
		if !out[i].OK {
			continue
		}
		rule := bundleValidationRules[out[i].Path]
		if rule == nil {
			continue
		}
		if err := rule(preloaded[out[i].Path], preloaded); err != nil {
			out[i].OK = false
			out[i].Error = "formato inválido: " + err.Error()
			allOK = false
		}
	}
	return out, allOK, nil
}

// ImportBundle importa um pacote previamente inspecionado. Somente as
// categorias escolhidas são aplicadas; cada arquivo existente tem backup
// verificado antes da substituição atômica.
func (s *EditorService) ImportBundle(path string, categories []string) (BundleImportResult, error) {
	dir, err := s.resolve()
	if err != nil {
		return BundleImportResult{}, err
	}
	inspect, err := s.InspectBundle(path)
	if err != nil {
		return BundleImportResult{}, err
	}
	catSet := map[string]bool{}
	for _, c := range categories {
		c = strings.ToLower(strings.TrimSpace(c))
		if c == "all" || c == "tudo" {
			for _, fc := range inspect.Categories {
				catSet[fc.ID] = true
			}
			continue
		}
		if _, ok := bundleCategoryByID(c); !ok {
			return BundleImportResult{}, fmt.Errorf("categoria desconhecida: %s", c)
		}
		catSet[c] = true
	}
	if len(catSet) == 0 {
		return BundleImportResult{}, fmt.Errorf("nenhuma categoria selecionada para importar")
	}
	validations, allOK, err := s.ValidateBundle(inspect.Path)
	if err != nil {
		return BundleImportResult{}, err
	}
	var failed []string
	for _, v := range validations {
		if !v.OK {
			failed = append(failed, v.Path+": "+v.Error)
		}
	}
	if !allOK {
		msg := "pacote inválido; nada foi gravado"
		if len(failed) > 0 {
			msg += " — " + strings.Join(failed, "; ")
		}
		return BundleImportResult{}, fmt.Errorf("%s", msg)
	}
	s.saveMu.Lock()
	defer s.saveMu.Unlock()
	if err := ensureGameClosed(); err != nil {
		return BundleImportResult{}, err
	}
	zr, err := zip.OpenReader(inspect.Path)
	if err != nil {
		return BundleImportResult{}, err
	}
	defer zr.Close()
	entries := map[string]*zip.File{}
	for _, f := range zr.File {
		entries[f.Name] = f
	}
	result := BundleImportResult{Path: inspect.Path}
	selected := make([]bundleFileInfo, 0, len(inspect.Files))
	for _, fi := range inspect.Files {
		if catSet[fi.Category] {
			selected = append(selected, fi)
		}
	}
	if len(selected) == 0 {
		return BundleImportResult{}, fmt.Errorf("o pacote não tem arquivos nas categorias selecionadas")
	}
	for _, fi := range selected {
		backup, err := s.importBundleFile(dir, fi, entries["files/"+fi.Path])
		if err != nil {
			return result, fmt.Errorf("%s (arquivos já importados antes do erro: %d)", err.Error(), len(result.Imported))
		}
		if backup != "" {
			result.Backups = append(result.Backups, backup)
		}
		result.Imported = append(result.Imported, fi.Path)
		result.Bytes += fi.Size
	}
	for c := range catSet {
		result.Categories = append(result.Categories, c)
	}
	sort.Strings(result.Categories)
	s.resetDataCaches()
	return result, nil
}

func (s *EditorService) importBundleFile(dir string, fi bundleFileInfo, zf *zip.File) (string, error) {
	if zf == nil {
		return "", fmt.Errorf("entrada ausente no pacote: %s", fi.Path)
	}
	rel, ok := safeBundleRel(fi.Path)
	if !ok {
		return "", fmt.Errorf("caminho inválido no pacote: %q", fi.Path)
	}
	target := s.dataPath(dir, rel)
	targetDir := filepath.Dir(target)
	if err := os.MkdirAll(targetDir, 0o755); err != nil {
		return "", fmt.Errorf("não foi possível criar a pasta de destino de %s: %v", rel, err)
	}
	rc, err := zf.Open()
	if err != nil {
		return "", fmt.Errorf("não foi possível abrir %s no pacote: %v", rel, err)
	}
	defer rc.Close()
	tmp, err := os.CreateTemp(targetDir, "."+filepath.Base(target)+".import-*.tmp")
	if err != nil {
		return "", fmt.Errorf("não foi possível gravar %s: %v", rel, err)
	}
	tmpPath := tmp.Name()
	cleanup := func() {
		_ = tmp.Close()
		_ = os.Remove(tmpPath)
	}
	h := sha256.New()
	n, err := io.Copy(io.MultiWriter(tmp, h), rc)
	if err != nil {
		cleanup()
		return "", fmt.Errorf("falha ao extrair %s: %v", rel, err)
	}
	sum := hex.EncodeToString(h.Sum(nil))
	if n != fi.Size || sum != fi.SHA256 {
		cleanup()
		return "", fmt.Errorf("%s: conteúdo extraído não confere com o manifesto", rel)
	}
	if err := tmp.Sync(); err != nil {
		cleanup()
		return "", fmt.Errorf("falha ao sincronizar %s: %v", rel, err)
	}
	if err := tmp.Close(); err != nil {
		cleanup()
		return "", fmt.Errorf("falha ao fechar %s: %v", rel, err)
	}
	// Backup do arquivo atual (se existir), verificado por SHA-256.
	backupPath := ""
	if current, readErr := os.ReadFile(target); readErr == nil {
		backup := codec.MakeBackupPath(target)
		backupPath = backup
		if err := copyFileLocal(target, backup); err != nil {
			_ = os.Remove(tmpPath)
			return "", fmt.Errorf("falha ao criar backup de %s: %v", rel, err)
		}
		bakData, bakErr := os.ReadFile(backup)
		if bakErr != nil || codec.Sha256Hex(bakData) != codec.Sha256Hex(current) {
			_ = os.Remove(tmpPath)
			return "", fmt.Errorf("falha ao verificar backup de %s; arquivo não foi substituído", rel)
		}
		// Se o arquivo no jogo tem o mesmo conteúdo do pacote, nada muda.
		if codec.Sha256Hex(current) == fi.SHA256 {
			_ = os.Remove(tmpPath)
			_ = os.Remove(backup)
			return "", nil
		}
	} else if !os.IsNotExist(readErr) {
		_ = os.Remove(tmpPath)
		return "", fmt.Errorf("não foi possível ler %s antes de importar: %v", rel, readErr)
	}
	if err := os.Rename(tmpPath, target); err != nil {
		_ = os.Remove(tmpPath)
		return "", fmt.Errorf("falha ao substituir %s: %v", rel, err)
	}
	written, err := os.ReadFile(target)
	if err != nil || codec.Sha256Hex(written) != fi.SHA256 {
		return backupPath, fmt.Errorf("verificação após importar %s falhou", rel)
	}
	return backupPath, nil
}

func copyFileLocal(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	st, err := in.Stat()
	if err != nil {
		return err
	}
	out, err := os.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_EXCL, st.Mode())
	if err != nil {
		return err
	}
	_, copyErr := io.Copy(out, in)
	syncErr := out.Sync()
	closeErr := out.Close()
	if copyErr != nil {
		return copyErr
	}
	if syncErr != nil {
		return syncErr
	}
	return closeErr
}

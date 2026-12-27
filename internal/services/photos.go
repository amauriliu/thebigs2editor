package services

import (
	"encoding/base64"
	"fmt"
	"math"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"github.com/wailsapp/wails/v3/pkg/application"

	"thebigs2editor/internal/codec"
)

type photoCachedArchive struct {
	rel         string
	path        string
	fingerprint string
	arch        *codec.PhotoArchive
}

// PhotoRow é uma linha do catálogo de fotos: um jogador ou uma foto extra sem
// jogador correspondente no players.bcd.
type PhotoRow struct {
	Key            string `json:"key"`
	Kind           string `json:"kind"`
	PlayerIndex    int    `json:"player_index"`
	PID            int    `json:"pid"`
	Hex            string `json:"hex"`
	Name           string `json:"name"`
	Team           string `json:"team"`
	HasPhoto       bool   `json:"has_photo"`
	Entry          string `json:"entry"`
	CompressedSize int    `json:"compressed_size"`
	DataOffset     int    `json:"data_offset"`
}

// PhotosCatalog reúne o catálogo de fotos e metadados de photos.big.
type PhotosCatalog struct {
	Rel         string     `json:"rel"`
	Size        int        `json:"size"`
	SHA256      string     `json:"sha256"`
	Count       int        `json:"count"`
	PlayerCount int        `json:"player_count"`
	WithPhoto   int        `json:"with_photo"`
	Extras      int        `json:"extras"`
	Rows        []PhotoRow `json:"rows"`
}

// PhotoPickResult é o resultado do diálogo de importação de PNG 256×256.
type PhotoPickResult struct {
	Cancelled   bool   `json:"cancelled"`
	PID         int    `json:"pid"`
	Path        string `json:"path"`
	Name        string `json:"name"`
	DataURL     string `json:"dataURL"`
	Width       int    `json:"width"`
	Height      int    `json:"height"`
	AlphaUnique int    `json:"alpha_unique"`
	AllOpaque   bool   `json:"all_opaque"`
}

// PhotoUpload é uma foto pendente (PNG em data URL, nunca RGBA cru por JSON).
type PhotoUpload struct {
	PID     int    `json:"pid"`
	DataURL string `json:"dataURL"`
}

// PhotoSaveResult descreve a gravação de photos.big.
type PhotoSaveResult struct {
	Rel        string   `json:"rel"`
	Backup     string   `json:"backup"`
	SHA256     string   `json:"sha256"`
	Size       int      `json:"size"`
	Saved      []int    `json:"saved"`
	SavedNames []string `json:"saved_names"`
	NewNames   []string `json:"new_names"`
}

func (s *EditorService) resolvePhotoFile(dir string) (rel, path string, err error) {
	for _, candidate := range []string{"frontend/photos.big", "database/photos.big"} {
		full := s.dataPath(dir, candidate)
		if info, statErr := os.Stat(full); statErr == nil && !info.IsDir() {
			return candidate, full, nil
		}
	}
	return "", "", fmt.Errorf("photos.big não encontrado em frontend/ nem database/.")
}

func (s *EditorService) cachedPhotoArchive(dir string) (rel, path string, arch *codec.PhotoArchive, fingerprint string, err error) {
	rel, path, err = s.resolvePhotoFile(dir)
	if err != nil {
		return "", "", nil, "", err
	}
	fp, err := fileFingerprint(path)
	if err != nil {
		return "", "", nil, "", fmt.Errorf("não foi possível ler photos.big: %v", err)
	}
	s.photoMu.Lock()
	if cache := s.photoCache; cache != nil && cache.path == path && cache.fingerprint == fp {
		arch = cache.arch
		s.photoMu.Unlock()
		return rel, path, arch, fp, nil
	}
	s.photoMu.Unlock()
	data, err := os.ReadFile(path)
	if err != nil {
		return "", "", nil, "", fmt.Errorf("não foi possível ler photos.big: %v", err)
	}
	parsed, err := codec.ParsePhotoArchive(data)
	if err != nil {
		return "", "", nil, "", err
	}
	s.photoMu.Lock()
	s.photoCache = &photoCachedArchive{rel: rel, path: path, fingerprint: fp, arch: parsed}
	s.photoPreviews = map[string][]byte{}
	s.photoMu.Unlock()
	return rel, path, parsed, fp, nil
}

func photoEntryPID(name string) (int, bool) {
	if len(name) != 12 || !strings.HasPrefix(name, "phot") || !strings.HasSuffix(name, ".bct") {
		return 0, false
	}
	pid, err := strconv.Atoi(name[4:8])
	if err != nil || pid < 0 || pid > 0xFFFF {
		return 0, false
	}
	return pid, true
}

// PhotosCatalog lista jogadores e fotos extras com metadados do photos.big.
func (s *EditorService) PhotosCatalog() (PhotosCatalog, error) {
	dir, err := s.resolve()
	if err != nil {
		return PhotosCatalog{}, err
	}
	rel, path, arch, _, err := s.cachedPhotoArchive(dir)
	if err != nil {
		return PhotosCatalog{}, err
	}
	_ = path
	playersRaw, err := codec.ReadFile(s.dataPath(dir, "database/players.bcd"))
	if err != nil {
		return PhotosCatalog{}, err
	}
	players, err := codec.ParseDatabase(playersRaw)
	if err != nil {
		return PhotosCatalog{}, err
	}
	teams := s.playerTeamsBestEffort(dir, playersRaw)

	entryByName := make(map[string]codec.PhotoEntry, len(arch.Entries))
	for _, entry := range arch.Entries {
		entryByName[entry.Name] = entry
	}
	playerPIDs := make(map[int]bool, len(players))
	for _, p := range players {
		playerPIDs[p.PID] = true
	}

	sortedPlayers := append([]codec.Player(nil), players...)
	sort.Slice(sortedPlayers, func(i, j int) bool { return sortedPlayers[i].Index < sortedPlayers[j].Index })
	out := PhotosCatalog{
		Rel:         rel,
		Size:        len(arch.Data),
		SHA256:      codec.Sha256Hex(arch.Data),
		Count:       len(arch.Entries),
		PlayerCount: len(sortedPlayers),
		Rows:        make([]PhotoRow, 0, len(sortedPlayers)+8),
	}
	for _, p := range sortedPlayers {
		entryName, nameErr := codec.PhotoName(p.PID)
		if nameErr != nil {
			continue
		}
		row := PhotoRow{
			Key:         fmt.Sprintf("player:%d", p.Index),
			Kind:        "player",
			PlayerIndex: p.Index,
			PID:         p.PID,
			Hex:         fmt.Sprintf("0x%04x", p.PID),
			Name:        p.FullName(),
			Team:        teams[p.Index],
			Entry:       entryName,
			HasPhoto:    arch.Has(p.PID),
		}
		if row.HasPhoto {
			if entry, ok := entryByName[entryName]; ok {
				row.CompressedSize = entry.CompressedSize
				row.DataOffset = entry.DataOffset
			}
			out.WithPhoto++
		}
		out.Rows = append(out.Rows, row)
	}

	type extraItem struct {
		pid   int
		entry codec.PhotoEntry
	}
	var extras []extraItem
	for _, entry := range arch.Entries {
		pid, ok := photoEntryPID(entry.Name)
		if !ok || playerPIDs[pid] {
			continue
		}
		extras = append(extras, extraItem{pid: pid, entry: entry})
	}
	sort.Slice(extras, func(i, j int) bool { return extras[i].pid < extras[j].pid })
	for _, item := range extras {
		out.Rows = append(out.Rows, PhotoRow{
			Key:            fmt.Sprintf("extra:%d", item.pid),
			Kind:           "extra",
			PlayerIndex:    -1,
			PID:            item.pid,
			Hex:            fmt.Sprintf("0x%04x", item.pid),
			Name:           "Foto extra (sem jogador no players.bcd)",
			Entry:          item.entry.Name,
			HasPhoto:       true,
			CompressedSize: item.entry.CompressedSize,
			DataOffset:     item.entry.DataOffset,
		})
	}
	out.Extras = len(extras)
	return out, nil
}

// PhotoPreview gera um PNG 256×256 (ou miniatura se width < 256) da foto.
func (s *EditorService) PhotoPreview(pid int, width int) ([]byte, error) {
	if !validHeadPID(pid) {
		return nil, fmt.Errorf("PID de foto inválido: %d", pid)
	}
	if width > 4096 {
		width = 4096
	}
	if width < 0 {
		return nil, fmt.Errorf("largura inválida")
	}
	dir, err := s.resolve()
	if err != nil {
		return nil, err
	}
	_, _, arch, fp, err := s.cachedPhotoArchive(dir)
	if err != nil {
		return nil, err
	}
	key := fmt.Sprintf("%d|%d|%s", pid, width, fp)
	s.photoMu.Lock()
	if data, ok := s.photoPreviews[key]; ok {
		s.photoMu.Unlock()
		return data, nil
	}
	s.photoMu.Unlock()
	rgba, err := arch.Decode(pid)
	if err != nil {
		return nil, err
	}
	w, h := codec.PhotoWidth, codec.PhotoHeight
	if width > 0 && width < w {
		nh := int(math.Round(float64(h) * float64(width) / float64(w)))
		if nh < 1 {
			nh = 1
		}
		rgba = resizeRGBA(rgba, w, h, width, nh)
		w, h = width, nh
	}
	pngData, err := encodePNG(rgba, w, h)
	if err != nil {
		return nil, err
	}
	s.photoMu.Lock()
	if s.photoPreviews == nil {
		s.photoPreviews = map[string][]byte{}
	}
	s.photoPreviews[key] = pngData
	s.photoMu.Unlock()
	return pngData, nil
}

func photoAlphaStats(rgba []byte) (unique int, allOpaque bool) {
	seen := make(map[byte]struct{}, 8)
	allOpaque = true
	for i := 3; i < len(rgba); i += 4 {
		a := rgba[i]
		seen[a] = struct{}{}
		if a != 255 {
			allOpaque = false
		}
	}
	return len(seen), allOpaque
}

// PickPhotoPNG abre o diálogo nativo de PNG, exige 256×256 e devolve a imagem
// normalizada como PNG em data URL para ficar pendente no frontend.
func (s *EditorService) PickPhotoPNG(pid int) (PhotoPickResult, error) {
	entryName, err := codec.PhotoName(pid)
	if err != nil {
		return PhotoPickResult{}, err
	}
	dir, err := s.resolve()
	if err != nil {
		return PhotoPickResult{}, err
	}
	if _, _, err := s.resolvePhotoFile(dir); err != nil {
		return PhotoPickResult{}, err
	}
	app := application.Get()
	if app == nil || app.Dialog == nil {
		return PhotoPickResult{}, fmt.Errorf("diálogo nativo indisponível")
	}
	path, err := app.Dialog.OpenFile().
		SetTitle(fmt.Sprintf("Escolha PNG 256×256 com transparência — %s", entryName)).
		AddFilter("Imagem PNG", "*.png").
		AddFilter("Todos os arquivos", "*.*").
		PromptForSingleSelection()
	if err != nil {
		if dialogCancelled(err) {
			return PhotoPickResult{Cancelled: true}, nil
		}
		return PhotoPickResult{}, err
	}
	if strings.TrimSpace(path) == "" {
		return PhotoPickResult{Cancelled: true}, nil
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return PhotoPickResult{}, fmt.Errorf("não foi possível abrir a imagem: %v", err)
	}
	rgba, w, h, err := decodeImageRGBA(raw)
	if err != nil {
		return PhotoPickResult{}, err
	}
	if w != codec.PhotoWidth || h != codec.PhotoHeight {
		return PhotoPickResult{}, fmt.Errorf("Imagem deve ser 256×256; recebido %d×%d.", w, h)
	}
	alphaUnique, allOpaque := photoAlphaStats(rgba)
	pngData, err := encodePNG(rgba, codec.PhotoWidth, codec.PhotoHeight)
	if err != nil {
		return PhotoPickResult{}, err
	}
	return PhotoPickResult{
		PID:         pid,
		Path:        path,
		Name:        filepath.Base(path),
		DataURL:     "data:image/png;base64," + base64.StdEncoding.EncodeToString(pngData),
		Width:       w,
		Height:      h,
		AlphaUnique: alphaUnique,
		AllOpaque:   allOpaque,
	}, nil
}

// ExportPhotoPNG exporta a foto atual ou pendente (data URL PNG) para um PNG
// escolhido no diálogo nativo. Retorna "" quando cancelado.
func (s *EditorService) ExportPhotoPNG(pid int, pendingDataURL, suggestedName string) (string, error) {
	entryName, err := codec.PhotoName(pid)
	if err != nil {
		return "", err
	}
	dir, err := s.resolve()
	if err != nil {
		return "", err
	}
	_, photosPath, err := s.resolvePhotoFile(dir)
	if err != nil {
		return "", err
	}
	var rgba []byte
	if strings.TrimSpace(pendingDataURL) != "" {
		encoded, err := decodeBase64Image(pendingDataURL)
		if err != nil {
			return "", err
		}
		decoded, w, h, err := decodeImageRGBA(encoded)
		if err != nil {
			return "", err
		}
		if w != codec.PhotoWidth || h != codec.PhotoHeight || len(decoded) != codec.PhotoTexels*4 {
			return "", fmt.Errorf("a foto pendente precisa ser 256×256; recebido %d×%d", w, h)
		}
		rgba = decoded
	} else {
		_, _, arch, _, err := s.cachedPhotoArchive(dir)
		if err != nil {
			return "", err
		}
		rgba, err = arch.Decode(pid)
		if err != nil {
			return "", err
		}
	}
	pngData, err := encodePNG(rgba, codec.PhotoWidth, codec.PhotoHeight)
	if err != nil {
		return "", err
	}
	app := application.Get()
	if app == nil || app.Dialog == nil {
		return "", fmt.Errorf("diálogo nativo indisponível")
	}
	name := exportFileName(suggestedName, fmt.Sprintf("phot%04d.png", pid), ".png")
	dlg := app.Dialog.SaveFile()
	dlg.SetOptions(&application.SaveFileDialogOptions{
		Title:                fmt.Sprintf("Exportar %s como PNG", entryName),
		Filename:             name,
		CanCreateDirectories: true,
		Filters:              []application.FileFilter{{DisplayName: "Imagem PNG", Pattern: "*.png"}},
		AllowOtherFileTypes:  true,
	})
	dest, err := dlg.PromptForSingleSelection()
	if err != nil {
		if dialogCancelled(err) {
			return "", nil
		}
		return "", err
	}
	if strings.TrimSpace(dest) == "" {
		return "", nil
	}
	if samePath(dest, photosPath) {
		return "", fmt.Errorf("o destino da exportação não pode ser o próprio photos.big")
	}
	if err := writeExportFile(dest, pngData); err != nil {
		return "", err
	}
	absDest, _ := filepath.Abs(dest)
	return absDest, nil
}

// SavePhotos monta o novo photos.big com todas as fotos enviadas (PNG em data
// URL, 256×256), valida o candidato, cria backup verificado e grava
// atomicamente. Entradas não alteradas preservam os bytes comprimidos originais.
func (s *EditorService) SavePhotos(uploads []PhotoUpload) (PhotoSaveResult, error) {
	if len(uploads) == 0 {
		return PhotoSaveResult{}, fmt.Errorf("nenhuma foto para salvar")
	}
	dir, err := s.resolve()
	if err != nil {
		return PhotoSaveResult{}, err
	}
	s.saveMu.Lock()
	defer s.saveMu.Unlock()
	if err := ensureGameClosed(); err != nil {
		return PhotoSaveResult{}, err
	}
	rel, path, arch, _, err := s.cachedPhotoArchive(dir)
	if err != nil {
		return PhotoSaveResult{}, err
	}
	expectedHash := codec.Sha256Hex(arch.Data)
	replacements := make(map[int][]byte, len(uploads))
	existed := make(map[int]bool, len(uploads))
	for _, upload := range uploads {
		name, err := codec.PhotoName(upload.PID)
		if err != nil {
			return PhotoSaveResult{}, err
		}
		if _, dup := replacements[upload.PID]; dup {
			return PhotoSaveResult{}, fmt.Errorf("a foto %s aparece mais de uma vez nas alterações", name)
		}
		encoded, err := decodeBase64Image(upload.DataURL)
		if err != nil {
			return PhotoSaveResult{}, fmt.Errorf("%s: %v", name, err)
		}
		rgba, w, h, err := decodeImageRGBA(encoded)
		if err != nil {
			return PhotoSaveResult{}, fmt.Errorf("%s: %v", name, err)
		}
		if w != codec.PhotoWidth || h != codec.PhotoHeight || len(rgba) != codec.PhotoTexels*4 {
			return PhotoSaveResult{}, fmt.Errorf("%s: imagem deve ser 256×256; recebido %d×%d", name, w, h)
		}
		replacements[upload.PID] = rgba
		existed[upload.PID] = arch.Has(upload.PID)
	}

	sortedPIDs := make([]int, 0, len(replacements))
	for pid := range replacements {
		sortedPIDs = append(sortedPIDs, pid)
	}
	sort.Ints(sortedPIDs)

	candidate, err := codec.BuildWithPhotos(arch, replacements)
	if err != nil {
		return PhotoSaveResult{}, err
	}
	validator := func(b []byte) error {
		candidateArch, err := codec.ParsePhotoArchive(b)
		if err != nil {
			return err
		}
		for _, pid := range sortedPIDs {
			if !candidateArch.Has(pid) {
				return fmt.Errorf("a foto phot%04d.bct sumiu do candidato", pid)
			}
			decoded, err := candidateArch.Decode(pid)
			if err != nil {
				return err
			}
			if len(decoded) != codec.PhotoTexels*4 {
				return fmt.Errorf("a foto phot%04d.bct decodificou com tamanho inválido", pid)
			}
		}
		return nil
	}
	backup, err := codec.WriteFileAtomic(path, expectedHash, candidate, validator)
	if err != nil {
		return PhotoSaveResult{}, err
	}

	savedNames := make([]string, len(sortedPIDs))
	newNames := make([]string, 0)
	// Recarrega o candidato para deixar o cache coerente com o arquivo gravado.
	newArch, parseErr := codec.ParsePhotoArchive(candidate)
	s.photoMu.Lock()
	s.photoPreviews = map[string][]byte{}
	if parseErr == nil {
		fp := ""
		if statFP, statErr := fileFingerprint(path); statErr == nil {
			fp = statFP
		}
		s.photoCache = &photoCachedArchive{rel: rel, path: path, fingerprint: fp, arch: newArch}
	} else {
		s.photoCache = nil
	}
	s.photoMu.Unlock()

	for i, pid := range sortedPIDs {
		name, _ := codec.PhotoName(pid)
		savedNames[i] = name
		if !existed[pid] {
			newNames = append(newNames, name)
		}
	}
	return PhotoSaveResult{
		Rel:        rel,
		Backup:     backup,
		SHA256:     codec.Sha256Hex(candidate),
		Size:       len(candidate),
		Saved:      sortedPIDs,
		SavedNames: savedNames,
		NewNames:   newNames,
	}, nil
}

// servePhotosHTTP atende /api/photos/preview (PNG 256×256 ou miniatura).
func (s *EditorService) servePhotosHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		writeHTTPError(w, http.StatusMethodNotAllowed, "método não permitido")
		return
	}
	if r.URL.Path != "/api/photos/preview" {
		writeHTTPError(w, http.StatusNotFound, "rota não encontrada")
		return
	}
	query := r.URL.Query()
	pidRaw := strings.TrimSpace(query.Get("pid"))
	if pidRaw == "" {
		writeHTTPError(w, http.StatusBadRequest, "parâmetro pid é obrigatório")
		return
	}
	pid, err := strconv.Atoi(pidRaw)
	if err != nil || !validHeadPID(pid) {
		writeHTTPError(w, http.StatusBadRequest, "pid inválido")
		return
	}
	width := 0
	if raw := query.Get("w"); raw != "" {
		parsed, err := strconv.Atoi(raw)
		if err != nil || parsed < 0 {
			writeHTTPError(w, http.StatusBadRequest, "largura inválida")
			return
		}
		width = parsed
		if width > 4096 {
			width = 4096
		}
	}
	data, err := s.PhotoPreview(pid, width)
	if err != nil {
		writeHTTPError(w, http.StatusNotFound, err.Error())
		return
	}
	w.Header().Set("Content-Type", "image/png")
	w.Header().Set("Content-Length", strconv.Itoa(len(data)))
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(http.StatusOK)
	if r.Method != http.MethodHead {
		_, _ = w.Write(data)
	}
}

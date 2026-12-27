package services

import (
	"encoding/binary"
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

// HeadPlayerRow é um jogador com seu mapeamento de head 3D.
type HeadPlayerRow struct {
	PlayerIndex   int    `json:"player_index"`
	PID           int    `json:"pid"`
	Name          string `json:"name"`
	Team          string `json:"team"`
	HasHead       bool   `json:"has_head"`
	HeadFile      string `json:"head_file"`
	TextureFile   string `json:"texture_file"`
	HeadAvailable bool   `json:"head_available"`
}

// HeadAvailableRow é um head encontrado na pasta heads/.
type HeadAvailableRow struct {
	PID         int    `json:"pid"`
	Hex         string `json:"hex"`
	PlayerIndex int    `json:"player_index"`
	PlayerName  string `json:"player_name"`
	HeadFile    string `json:"head_file"`
	HeadSize    int64  `json:"head_size"`
	TexFile     string `json:"tex_file"`
	HasTex      bool   `json:"has_tex"`
	TexSize     int64  `json:"tex_size"`
}

// HeadsCatalog reúne jogadores, heads disponíveis e metadados do filetbl.
type HeadsCatalog struct {
	Players       []HeadPlayerRow    `json:"players"`
	Heads         []HeadAvailableRow `json:"heads"`
	FileTblCount  int                `json:"filetbl_count"`
	FileTblSHA256 string             `json:"filetbl_sha256"`
}

// HeadTexEntryInfo descreve uma entrada de um arquivo headXXXX.tex.
type HeadTexEntryInfo struct {
	Name           string `json:"name"`
	CompressedSize int    `json:"compressed_size"`
	DataOffset     int    `json:"data_offset"`
	FileFormat     uint32 `json:"file_format"`
	Mips           uint32 `json:"mips"`
	UsesPrefix     bool   `json:"uses_prefix"`
	Fmt            byte   `json:"fmt"`
	Width          int    `json:"width"`
	Height         int    `json:"height"`
}

// HeadTextureInfo descreve o conteúdo de um headXXXX.tex.
type HeadTextureInfo struct {
	PID     int                `json:"pid"`
	TexFile string             `json:"tex_file"`
	Size    int                `json:"size"`
	SHA256  string             `json:"sha256"`
	Entries []HeadTexEntryInfo `json:"entries"`
}

// HeadImagePick é o resultado do diálogo de importação de PNG de rosto.
type HeadImagePick struct {
	Cancelled    bool   `json:"cancelled"`
	Path         string `json:"path"`
	Name         string `json:"name"`
	Width        int    `json:"width"`
	Height       int    `json:"height"`
	TargetWidth  int    `json:"target_width"`
	TargetHeight int    `json:"target_height"`
	NeedsResize  bool   `json:"needs_resize"`
	Entry        string `json:"entry"`
	TexSHA256    string `json:"tex_sha256"`
}

// HeadTextureSaveResult descreve a gravação de uma textura de rosto.
type HeadTextureSaveResult struct {
	PID     int    `json:"pid"`
	Entry   string `json:"entry"`
	TexFile string `json:"tex_file"`
	Backup  string `json:"backup"`
	SHA256  string `json:"sha256"`
	Size    int    `json:"size"`
	Width   int    `json:"width"`
	Height  int    `json:"height"`
	Resized bool   `json:"resized"`
}

// HeadSwapRequest agenda a troca do head do jogador PlayerIndex pelo head
// disponível SourcePID (o Python só prepara as instruções manuais).
type HeadSwapRequest struct {
	PlayerIndex int `json:"player_index"`
	SourcePID   int `json:"source_pid"`
}

func validHeadPID(pid int) bool { return pid >= 0 && pid <= 0xFFFF }

func (s *EditorService) loadHeadMapping(dir string) (playersRaw []byte, players []codec.Player, entries []codec.FileTblEntry, mapping map[int]codec.PlayerHeadInfo, err error) {
	playersRaw, err = codec.ReadFile(s.dataPath(dir, "database/players.bcd"))
	if err != nil {
		return nil, nil, nil, nil, err
	}
	players, err = codec.ParseDatabase(playersRaw)
	if err != nil {
		return nil, nil, nil, nil, err
	}
	fileTblPath := s.dataPath(dir, "system/filetbl.txt")
	fileTblData, err := codec.ReadFile(fileTblPath)
	if err != nil {
		return nil, nil, nil, nil, fmt.Errorf("não foi possível ler system/filetbl.txt: %v", err)
	}
	entries = codec.ParseFileTbl(fileTblData)
	mapping = codec.BuildPlayerHeadMapping(players, entries)
	return playersRaw, players, entries, mapping, nil
}

func (s *EditorService) playerTeamsBestEffort(dir string, playersRaw []byte) map[int]string {
	rosterRaw, err := codec.ReadFile(s.dataPath(dir, "database/rosters.bcd"))
	if err != nil {
		return map[int]string{}
	}
	primary, _, err := codec.ParseRosterAssignments(playersRaw, rosterRaw)
	if err != nil {
		return map[int]string{}
	}
	return primary
}

// HeadsCatalog lista jogadores com head registrado e os heads da pasta heads/.
func (s *EditorService) HeadsCatalog() (HeadsCatalog, error) {
	dir, err := s.resolve()
	if err != nil {
		return HeadsCatalog{}, err
	}
	playersRaw, players, entries, mapping, err := s.loadHeadMapping(dir)
	if err != nil {
		return HeadsCatalog{}, err
	}
	available, err := codec.ScanHeadsFolder(s.dataPath(dir, "heads"))
	if err != nil {
		return HeadsCatalog{}, err
	}
	teams := s.playerTeamsBestEffort(dir, playersRaw)
	fileTblData, _ := os.ReadFile(s.dataPath(dir, "system/filetbl.txt"))

	sortedPlayers := append([]codec.Player(nil), players...)
	sort.Slice(sortedPlayers, func(i, j int) bool { return sortedPlayers[i].Index < sortedPlayers[j].Index })
	out := HeadsCatalog{
		Players:       make([]HeadPlayerRow, 0, len(sortedPlayers)),
		Heads:         make([]HeadAvailableRow, 0, len(available)),
		FileTblCount:  len(entries),
		FileTblSHA256: codec.Sha256Hex(fileTblData),
	}
	pidToPlayer := make(map[int]int, len(sortedPlayers))
	for _, p := range sortedPlayers {
		info, ok := mapping[p.Index]
		if !ok {
			continue
		}
		_, headAvail := available[info.PID]
		out.Players = append(out.Players, HeadPlayerRow{
			PlayerIndex:   p.Index,
			PID:           info.PID,
			Name:          info.Name,
			Team:          teams[p.Index],
			HasHead:       info.HasHead,
			HeadFile:      info.HeadFile,
			TextureFile:   info.TextureFile,
			HeadAvailable: headAvail,
		})
		if _, exists := pidToPlayer[info.PID]; !exists {
			pidToPlayer[info.PID] = p.Index
		}
	}

	pids := make([]int, 0, len(available))
	for pid := range available {
		pids = append(pids, pid)
	}
	sort.Ints(pids)
	for _, pid := range pids {
		pair := available[pid]
		row := HeadAvailableRow{
			PID:         pid,
			Hex:         fmt.Sprintf("0x%04x", pid),
			PlayerIndex: -1,
			HeadFile:    filepath.Base(pair.BigPath),
		}
		if info, err := os.Stat(pair.BigPath); err == nil && !info.IsDir() {
			row.HeadSize = info.Size()
		}
		if pair.TexPath != "" {
			row.TexFile = filepath.Base(pair.TexPath)
			if info, err := os.Stat(pair.TexPath); err == nil && !info.IsDir() {
				row.HasTex = true
				row.TexSize = info.Size()
			}
		}
		if idx, ok := pidToPlayer[pid]; ok {
			row.PlayerIndex = idx
			row.PlayerName = mapping[idx].Name
		}
		out.Heads = append(out.Heads, row)
	}
	return out, nil
}

func (s *EditorService) resolveHeadTexPath(pid int) (string, error) {
	if !validHeadPID(pid) {
		return "", fmt.Errorf("PID de head inválido: %d", pid)
	}
	dir, err := s.resolve()
	if err != nil {
		return "", err
	}
	available, err := codec.ScanHeadsFolder(s.dataPath(dir, "heads"))
	if err != nil {
		return "", err
	}
	pair, ok := available[pid]
	if !ok {
		return "", fmt.Errorf("head%04x.big não encontrado na pasta heads/.", pid)
	}
	if pair.TexPath == "" {
		return "", fmt.Errorf("head%04x.tex não encontrado na pasta heads/.", pid)
	}
	return pair.TexPath, nil
}

func (s *EditorService) loadHeadTex(pid int) (texPath string, data []byte, entries []codec.TexEntry, err error) {
	texPath, err = s.resolveHeadTexPath(pid)
	if err != nil {
		return "", nil, nil, err
	}
	data, err = os.ReadFile(texPath)
	if err != nil {
		return "", nil, nil, fmt.Errorf("não foi possível ler %s: %v", filepath.Base(texPath), err)
	}
	entries, err = codec.ParseHeadTex(data)
	if err != nil {
		return "", nil, nil, fmt.Errorf("%s: %v", filepath.Base(texPath), err)
	}
	return texPath, data, entries, nil
}

func headTexDims(tex []byte) (int, int, error) {
	if len(tex) < codec.TexHeaderSize {
		return 0, 0, fmt.Errorf("BCT de head truncado.")
	}
	w := int(binary.BigEndian.Uint16(tex[4:6]))
	h := int(binary.BigEndian.Uint16(tex[6:8]))
	if w <= 0 || h <= 0 || w > 8192 || h > 8192 {
		return 0, 0, fmt.Errorf("dimensões BCT inválidas: %dx%d", w, h)
	}
	return w, h, nil
}

// HeadTextureInfo inspeciona entradas, formatos e dimensões de headXXXX.tex.
func (s *EditorService) HeadTextureInfo(pid int) (HeadTextureInfo, error) {
	texPath, data, entries, err := s.loadHeadTex(pid)
	if err != nil {
		return HeadTextureInfo{}, err
	}
	info := HeadTextureInfo{
		PID:     pid,
		TexFile: filepath.Base(texPath),
		Size:    len(data),
		SHA256:  codec.Sha256Hex(data),
		Entries: make([]HeadTexEntryInfo, 0, len(entries)),
	}
	for _, entry := range entries {
		tex, err := codec.LoadTexEntry(data, entry)
		if err != nil {
			return HeadTextureInfo{}, err
		}
		item := HeadTexEntryInfo{
			Name:           entry.Name,
			CompressedSize: entry.CompressedSize,
			DataOffset:     entry.DataOffset,
			FileFormat:     entry.FileFormat,
			Mips:           entry.Mips,
			UsesPrefix:     codec.TexEntryUsesPrefix(data, entry),
		}
		if len(tex) >= 8 {
			item.Fmt = tex[3]
			item.Width = int(binary.BigEndian.Uint16(tex[4:6]))
			item.Height = int(binary.BigEndian.Uint16(tex[6:8]))
		}
		info.Entries = append(info.Entries, item)
	}
	return info, nil
}

func findHeadEntryInfo(info HeadTextureInfo, entryName string) (HeadTexEntryInfo, bool) {
	wanted := strings.ToLower(strings.TrimSpace(entryName))
	wantedStem := strings.TrimSuffix(wanted, ".bct")
	for _, entry := range info.Entries {
		name := strings.ToLower(entry.Name)
		if name == wanted || strings.TrimSuffix(name, ".bct") == wantedStem {
			return entry, true
		}
	}
	return HeadTexEntryInfo{}, false
}

func clearHeadPreviews(s *EditorService, pid int) {
	prefix := strconv.Itoa(pid) + "|"
	s.headMu.Lock()
	for key := range s.headPreviews {
		if strings.HasPrefix(key, prefix) {
			delete(s.headPreviews, key)
		}
	}
	s.headMu.Unlock()
}

// HeadPreview gera um PNG da textura de rosto (entrada head_cm ou head_nm).
func (s *EditorService) HeadPreview(pid int, entry string, width int) ([]byte, error) {
	texPath, err := s.resolveHeadTexPath(pid)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(entry) == "" {
		return nil, fmt.Errorf("entrada de textura é obrigatória")
	}
	fp, err := fileFingerprint(texPath)
	if err != nil {
		return nil, fmt.Errorf("textura não encontrada: %v", err)
	}
	if width > 4096 {
		width = 4096
	}
	if width < 0 {
		return nil, fmt.Errorf("largura inválida")
	}
	key := fmt.Sprintf("%d|%s|%s|%d", pid, entry, fp, width)
	s.headMu.Lock()
	if data, ok := s.headPreviews[key]; ok {
		s.headMu.Unlock()
		return data, nil
	}
	s.headMu.Unlock()
	raw, err := os.ReadFile(texPath)
	if err != nil {
		return nil, fmt.Errorf("não foi possível ler %s: %v", filepath.Base(texPath), err)
	}
	rgba, w, h, err := codec.LoadHeadTexture(raw, entry)
	if err != nil {
		return nil, err
	}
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
	s.headMu.Lock()
	if s.headPreviews == nil {
		s.headPreviews = map[string][]byte{}
	}
	s.headPreviews[key] = pngData
	s.headMu.Unlock()
	return pngData, nil
}

// PickHeadImage abre o diálogo nativo de PNG e inspeciona a imagem escolhida
// contra as dimensões da entrada .tex (sem gravar nada ainda).
func (s *EditorService) PickHeadImage(pid int, entry string) (HeadImagePick, error) {
	_, data, entries, err := s.loadHeadTex(pid)
	if err != nil {
		return HeadImagePick{}, err
	}
	canonical, ok := codec.FindTexEntry(entries, entry)
	if !ok {
		return HeadImagePick{}, fmt.Errorf("entrada %q não existe em head%04x.tex", entry, pid)
	}
	targetBCT, err := codec.LoadTexEntry(data, canonical)
	if err != nil {
		return HeadImagePick{}, err
	}
	tw, th, err := headTexDims(targetBCT)
	if err != nil {
		return HeadImagePick{}, err
	}
	app := application.Get()
	if app == nil || app.Dialog == nil {
		return HeadImagePick{}, fmt.Errorf("diálogo nativo indisponível")
	}
	title := fmt.Sprintf("Importar PNG do rosto — head%04x.tex (%s)", pid, canonical.Name)
	path, err := app.Dialog.OpenFile().
		SetTitle(title).
		AddFilter("Imagem PNG", "*.png").
		AddFilter("Todos os arquivos", "*.*").
		PromptForSingleSelection()
	if err != nil {
		if dialogCancelled(err) {
			return HeadImagePick{Cancelled: true}, nil
		}
		return HeadImagePick{}, err
	}
	if strings.TrimSpace(path) == "" {
		return HeadImagePick{Cancelled: true}, nil
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return HeadImagePick{}, fmt.Errorf("não foi possível abrir a imagem: %v", err)
	}
	_, sw, sh, err := decodeImageRGBA(raw)
	if err != nil {
		return HeadImagePick{}, err
	}
	return HeadImagePick{
		Path:         path,
		Name:         filepath.Base(path),
		Width:        sw,
		Height:       sh,
		TargetWidth:  tw,
		TargetHeight: th,
		NeedsResize:  sw != tw || sh != th,
		Entry:        canonical.Name,
		TexSHA256:    codec.Sha256Hex(data),
	}, nil
}

// SaveHeadTexture grava imediatamente a textura de rosto importada (com
// confirmação/backup/rename atômico no codec). Se resize for false e a imagem
// tiver dimensões diferentes do alvo, recusa; se true, redimensiona com
// Lanczos3 no backend.
func (s *EditorService) SaveHeadTexture(pid int, entry, sourcePath string, resize bool, expectedHash string) (HeadTextureSaveResult, error) {
	if strings.TrimSpace(sourcePath) == "" {
		return HeadTextureSaveResult{}, fmt.Errorf("nenhuma imagem escolhida")
	}
	if !validHeadPID(pid) {
		return HeadTextureSaveResult{}, fmt.Errorf("PID de head inválido: %d", pid)
	}
	s.saveMu.Lock()
	defer s.saveMu.Unlock()
	if err := ensureGameClosed(); err != nil {
		return HeadTextureSaveResult{}, err
	}
	texPath, data, entries, err := s.loadHeadTex(pid)
	if err != nil {
		return HeadTextureSaveResult{}, err
	}
	if samePath(sourcePath, texPath) {
		return HeadTextureSaveResult{}, fmt.Errorf("o arquivo de origem não pode ser a própria textura .tex")
	}
	currentHash := codec.Sha256Hex(data)
	if strings.TrimSpace(expectedHash) != "" && currentHash != expectedHash {
		return HeadTextureSaveResult{}, fmt.Errorf("o arquivo mudou desde que foi aberto. Reabra-o para não sobrescrever alterações mais recentes.")
	}
	canonical, ok := codec.FindTexEntry(entries, entry)
	if !ok {
		return HeadTextureSaveResult{}, fmt.Errorf("entrada %q não existe em %s", entry, filepath.Base(texPath))
	}
	originalBCT, err := codec.LoadTexEntry(data, canonical)
	if err != nil {
		return HeadTextureSaveResult{}, err
	}
	tw, th, err := headTexDims(originalBCT)
	if err != nil {
		return HeadTextureSaveResult{}, err
	}
	sourceBytes, err := os.ReadFile(sourcePath)
	if err != nil {
		return HeadTextureSaveResult{}, fmt.Errorf("não foi possível abrir a imagem: %v", err)
	}
	rgba, sw, sh, err := decodeImageRGBA(sourceBytes)
	if err != nil {
		return HeadTextureSaveResult{}, err
	}
	resized := false
	if sw != tw || sh != th {
		if !resize {
			return HeadTextureSaveResult{}, fmt.Errorf("a textura %s tem %d×%d; a imagem tem %d×%d. Confirme o redimensionamento para %d×%d.",
				canonical.Name, tw, th, sw, sh, tw, th)
		}
		rgba = resizeRGBA(rgba, sw, sh, tw, th)
		resized = true
	}
	if len(rgba) != tw*th*4 {
		return HeadTextureSaveResult{}, fmt.Errorf("imagem redimensionada com tamanho inesperado para %d×%d", tw, th)
	}
	backup, err := codec.SaveHeadTexture(texPath, rgba, canonical.Name, currentHash)
	if err != nil {
		return HeadTextureSaveResult{}, err
	}
	clearHeadPreviews(s, pid)
	saved, err := os.ReadFile(texPath)
	if err != nil {
		return HeadTextureSaveResult{}, fmt.Errorf("textura gravada, mas não foi possível reler %s: %v", filepath.Base(texPath), err)
	}
	return HeadTextureSaveResult{
		PID:     pid,
		Entry:   canonical.Name,
		TexFile: filepath.Base(texPath),
		Backup:  backup,
		SHA256:  codec.Sha256Hex(saved),
		Size:    len(saved),
		Width:   tw,
		Height:  th,
		Resized: resized,
	}, nil
}

// ExportHeadTexture exporta a textura de rosto atual como PNG pelo diálogo
// nativo de salvar arquivo. Retorna "" quando o usuário cancela.
func (s *EditorService) ExportHeadTexture(pid int, entry, suggestedName string) (string, error) {
	texPath, data, entries, err := s.loadHeadTex(pid)
	if err != nil {
		return "", err
	}
	canonical, ok := codec.FindTexEntry(entries, entry)
	if !ok {
		return "", fmt.Errorf("entrada %q não existe em %s", entry, filepath.Base(texPath))
	}
	rgba, w, h, err := codec.LoadHeadTexture(data, canonical.Name)
	if err != nil {
		return "", err
	}
	pngData, err := encodePNG(rgba, w, h)
	if err != nil {
		return "", err
	}
	app := application.Get()
	if app == nil || app.Dialog == nil {
		return "", fmt.Errorf("diálogo nativo indisponível")
	}
	stem := strings.TrimSuffix(filepath.Base(texPath), filepath.Ext(texPath))
	name := exportFileName(suggestedName, fmt.Sprintf("%s_%s.png", stem, canonical.Name), ".png")
	dlg := app.Dialog.SaveFile()
	dlg.SetOptions(&application.SaveFileDialogOptions{
		Title:                "Exportar textura do rosto (PNG)",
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
	if samePath(dest, texPath) {
		return "", fmt.Errorf("o destino da exportação não pode ser a própria textura .tex")
	}
	if err := writeExportFile(dest, pngData); err != nil {
		return "", err
	}
	absDest, _ := filepath.Abs(dest)
	return absDest, nil
}

func (s *EditorService) buildHeadSwapPairs(dir string, swaps []HeadSwapRequest) ([][2]int, error) {
	if len(swaps) == 0 {
		return nil, fmt.Errorf("nenhuma troca agendada")
	}
	_, _, _, mapping, err := s.loadHeadMapping(dir)
	if err != nil {
		return nil, err
	}
	available, err := codec.ScanHeadsFolder(s.dataPath(dir, "heads"))
	if err != nil {
		return nil, err
	}
	seen := make(map[int]bool, len(swaps))
	pairs := make([][2]int, 0, len(swaps))
	for _, req := range swaps {
		if seen[req.PlayerIndex] {
			return nil, fmt.Errorf("jogador %d aparece mais de uma vez nas trocas", req.PlayerIndex)
		}
		seen[req.PlayerIndex] = true
		info, ok := mapping[req.PlayerIndex]
		if !ok {
			return nil, fmt.Errorf("jogador %d não encontrado no mapeamento de heads", req.PlayerIndex)
		}
		if !validHeadPID(req.SourcePID) {
			return nil, fmt.Errorf("PID de head inválido: %d", req.SourcePID)
		}
		if _, ok := available[req.SourcePID]; !ok {
			return nil, fmt.Errorf("head%04x.big não encontrado na pasta heads/.", req.SourcePID)
		}
		if req.SourcePID == info.PID {
			return nil, fmt.Errorf("o jogador %s já usa head%04x.big", info.Name, req.SourcePID)
		}
		pairs = append(pairs, [2]int{req.SourcePID, info.PID})
	}
	return pairs, nil
}

// HeadSwapInstructions gera o texto manual de troca de heads 3D para as
// atribuições pendentes (o editor não altera os arquivos de head).
func (s *EditorService) HeadSwapInstructions(swaps []HeadSwapRequest) (string, error) {
	dir, err := s.resolve()
	if err != nil {
		return "", err
	}
	pairs, err := s.buildHeadSwapPairs(dir, swaps)
	if err != nil {
		return "", err
	}
	return codec.BuildHeadSwapInstructions(pairs), nil
}

// ExportHeadSwapInstructions salva o texto de instruções em .txt pelo diálogo
// nativo. Retorna "" quando cancelado.
func (s *EditorService) ExportHeadSwapInstructions(swaps []HeadSwapRequest) (string, error) {
	dir, err := s.resolve()
	if err != nil {
		return "", err
	}
	pairs, err := s.buildHeadSwapPairs(dir, swaps)
	if err != nil {
		return "", err
	}
	instructions := codec.BuildHeadSwapInstructions(pairs)
	app := application.Get()
	if app == nil || app.Dialog == nil {
		return "", fmt.Errorf("diálogo nativo indisponível")
	}
	dlg := app.Dialog.SaveFile()
	dlg.SetOptions(&application.SaveFileDialogOptions{
		Title:                "Exportar instruções de troca de head (.txt)",
		Filename:             "head_swap_instructions.txt",
		CanCreateDirectories: true,
		Filters:              []application.FileFilter{{DisplayName: "Arquivo de texto", Pattern: "*.txt"}},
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
	fileTblPath := s.dataPath(dir, "system/filetbl.txt")
	if samePath(dest, fileTblPath) {
		return "", fmt.Errorf("o destino não pode sobrescrever system/filetbl.txt do jogo")
	}
	if err := writeExportFile(dest, []byte(instructions)); err != nil {
		return "", err
	}
	absDest, _ := filepath.Abs(dest)
	return absDest, nil
}

// serveHeadsHTTP atende /api/heads/preview (PNG da textura de rosto).
func (s *EditorService) serveHeadsHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		writeHTTPError(w, http.StatusMethodNotAllowed, "método não permitido")
		return
	}
	if r.URL.Path != "/api/heads/preview" {
		writeHTTPError(w, http.StatusNotFound, "rota não encontrada")
		return
	}
	query := r.URL.Query()
	pidRaw := strings.TrimSpace(query.Get("pid"))
	entry := strings.TrimSpace(query.Get("entry"))
	if pidRaw == "" || entry == "" {
		writeHTTPError(w, http.StatusBadRequest, "parâmetros pid e entry são obrigatórios")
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
	data, err := s.HeadPreview(pid, entry, width)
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

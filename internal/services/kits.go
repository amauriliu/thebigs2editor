package services

import (
	"fmt"
	"math"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/wailsapp/wails/v3/pkg/application"

	"thebigs2editor/internal/codec"
)

// Serviço dos kits "em campo" (models/players/<ref>.tex): as 16 camadas do
// uniforme que aparece no jogo. Porta o fluxo da aba "Em campo (kit do time)"
// de ui/team_editor.py, incluindo limpeza automática de relevo (codec/relief.py)
// e regeneração/reparo de mipmaps ao salvar.

var kitRelPattern = regexp.MustCompile(`^models/players/([A-Za-z0-9][A-Za-z0-9_-]*)\.tex$`)

// Notas das camadas portadas de TeamEditor._KIT_LAYER_NOTES.
var kitLayerNotes = map[string]string{
	"generic_shirt_cm":         "CAMISA — cor/marca (troque junto com o sm)",
	"generic_shirt_sm":         "CAMISA — specular/relief (marca ANTIGA grava aqui!)",
	"skinny_shirt_nm":          "normal map (dobras) — sem marca",
	"stocky_shirt_nm":          "normal map (dobras) — sem marca",
	"generic_pants_cm":         "calça — cor sólida",
	"generic_pantsock_cm":      "meia — cor sólida",
	"generic_collar_cm":        "gola — cor sólida",
	"generic_sleeve_cm":        "manga — cor sólida",
	"generic_turtleneck_cm":    "gola alta — cor sólida",
	"generic_turtleneck_nm":    "gola alta — normal map",
	"generic_cap_cm":           "boné — cor",
	"generic_cap_sm":           "boné — specular",
	"generic_cap_nm":           "boné — normal map",
	"generic_helmet_cm":        "elmo — cor",
	"generic_helmet_vented_cm": "elmo ventilado — cor",
	"crowd_male_cm":            "torcida (fundo)",
}

// Camadas que carregam marca e entram no reparo de arte à distância.
var kitBrandLayerSet = map[string]bool{
	"generic_shirt_cm.bct":         true,
	"generic_shirt_sm.bct":         true,
	"skinny_shirt_nm.bct":          true,
	"stocky_shirt_nm.bct":          true,
	"generic_cap_cm.bct":           true,
	"generic_cap_sm.bct":           true,
	"generic_cap_nm.bct":           true,
	"generic_helmet_cm.bct":        true,
	"generic_helmet_vented_cm.bct": true,
}

// Ordem fixa dos pares de cor (a mesma de KIT_RELIEF_PAIRS em relief.py).
var kitReliefCmOrder = []string{"generic_shirt_cm.bct", "generic_cap_cm.bct"}

type kitPendingEntry struct {
	RGBA   []byte
	Source string
	Width  int
	Height int
}

// KitUniformOption é um uniforme do time com textura em campo.
type KitUniformOption struct {
	Label  string `json:"label"`
	Ref    string `json:"ref"`
	Rel    string `json:"rel"`
	Exists bool   `json:"exists"`
}

// KitTeamOption é um time com a lista de uniformes (4 por time, deduplicados).
type KitTeamOption struct {
	Index    int                `json:"index"`
	Label    string             `json:"label"`
	Abbr     string             `json:"abbr"`
	City     string             `json:"city"`
	Name     string             `json:"name"`
	Uniforms []KitUniformOption `json:"uniforms"`
}

// KitPendingItem descreve uma pendência (troca de camada ou reparo de mip).
type KitPendingItem struct {
	Rel    string `json:"rel"`
	Entry  string `json:"entry"`
	Kind   string `json:"kind"`
	Size   int    `json:"size,omitempty"`
	Source string `json:"source,omitempty"`
}

// KitCatalog reúne os times/uniformes e o resumo de pendências.
type KitCatalog struct {
	Teams       []KitTeamOption   `json:"teams"`
	Notes       map[string]string `json:"notes"`
	BrandLayers []string          `json:"brandLayers"`
	DefaultTeam int               `json:"defaultTeam"`
	Pending     []KitPendingItem  `json:"pending"`
}

// KitLayerInfo descreve uma camada (.bct) do .tex do uniforme.
type KitLayerInfo struct {
	Name          string `json:"name"`
	Width         int    `json:"width"`
	Height        int    `json:"height"`
	Format        int    `json:"format"`
	Note          string `json:"note"`
	Safe          bool   `json:"safe"`
	Reason        string `json:"reason"`
	Pending       bool   `json:"pending"`
	PendingSize   int    `json:"pendingSize"`
	PendingSource string `json:"pendingSource"`
	Repair        bool   `json:"repair"`
	Error         string `json:"error,omitempty"`
}

// KitArchiveInfo descreve um models/players/<ref>.tex aberto para edição.
type KitArchiveInfo struct {
	Rel          string         `json:"rel"`
	Exists       bool           `json:"exists"`
	Error        string         `json:"error,omitempty"`
	SHA256       string         `json:"sha256,omitempty"`
	Size         int            `json:"size,omitempty"`
	EntryCount   int            `json:"entryCount"`
	Entries      []KitLayerInfo `json:"entries"`
	PendingCount int            `json:"pendingCount"`
	RepairCount  int            `json:"repairCount"`
}

// KitImportPick é o resultado de escolher um PNG para uma camada.
type KitImportPick struct {
	Cancelled    bool   `json:"cancelled"`
	Rel          string `json:"rel"`
	Entry        string `json:"entry"`
	Path         string `json:"path"`
	SourceName   string `json:"sourceName"`
	SourceWidth  int    `json:"sourceWidth"`
	SourceHeight int    `json:"sourceHeight"`
	TargetWidth  int    `json:"targetWidth"`
	TargetHeight int    `json:"targetHeight"`
	NeedsResize  bool   `json:"needsResize"`
	TargetSafe   bool   `json:"targetSafe"`
}

// KitImportResult descreve a importação de PNG (e a limpeza de relevo) já em
// memória, aguardando Salvar.
type KitImportResult struct {
	Rel        string   `json:"rel"`
	Entry      string   `json:"entry"`
	SourcePath string   `json:"sourcePath"`
	SourceName string   `json:"sourceName"`
	Width      int      `json:"width"`
	Height     int      `json:"height"`
	Resized    bool     `json:"resized"`
	Staged     []string `json:"staged"`
	Cleaned    []string `json:"cleaned"`
	Warning    string   `json:"warning,omitempty"`
}

// KitCleanResult é o resultado de "Limpar relevo antigo deste uniforme".
type KitCleanResult struct {
	Rel     string   `json:"rel"`
	Cleaned []string `json:"cleaned"`
}

// KitRepairResult é o resultado de agendar "Reparar arte à distância".
type KitRepairResult struct {
	Rel   string   `json:"rel"`
	Names []string `json:"names"`
	Count int      `json:"count"`
}

// KitArchiveSave identifica um uniforme pendente e o hash esperado do arquivo.
type KitArchiveSave struct {
	Rel    string `json:"rel"`
	SHA256 string `json:"sha256"`
}

// KitSaveRequest reúne os uniformes a gravar.
type KitSaveRequest struct {
	Archives []KitArchiveSave `json:"archives"`
}

// KitArchiveSaveResult descreve a gravação de um uniforme.
type KitArchiveSaveResult struct {
	Rel      string   `json:"rel"`
	Backup   string   `json:"backup"`
	SHA256   string   `json:"sha256"`
	Size     int      `json:"size"`
	Saved    []string `json:"saved"`
	Repaired []string `json:"repaired"`
	Report   []string `json:"report"`
}

// KitSaveResult descreve o que foi gravado.
type KitSaveResult struct {
	Archives []KitArchiveSaveResult `json:"archives"`
	Count    int                    `json:"count"`
}

func normalizeKitRel(rel string) (string, string, error) {
	rel = forwardSlash(strings.TrimSpace(rel))
	m := kitRelPattern.FindStringSubmatch(rel)
	if m == nil {
		return "", "", fmt.Errorf("uniforme em campo inválido: %s", rel)
	}
	return rel, m[1], nil
}

func kitLayerNote(name string) string {
	stem := strings.TrimSuffix(name, ".bct")
	return kitLayerNotes[stem]
}

func kitBackupNames(path string) []string {
	dir := filepath.Dir(path)
	base := filepath.Base(path) + ".bak_editor_"
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	var out []string
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		if strings.HasPrefix(entry.Name(), base) {
			out = append(out, filepath.Join(dir, entry.Name()))
		}
	}
	sort.Strings(out)
	return out
}

// kitPendingFor lê uma troca pendente de camada.
func (s *EditorService) kitPendingFor(rel, entry string) (kitPendingEntry, bool) {
	s.kitMu.Lock()
	defer s.kitMu.Unlock()
	m := s.kitPending[rel]
	if m == nil {
		return kitPendingEntry{}, false
	}
	e, ok := m[entry]
	return e, ok
}

func (s *EditorService) kitPendingMaps(rel string) (map[string]kitPendingEntry, map[string]bool) {
	s.kitMu.Lock()
	defer s.kitMu.Unlock()
	entries := make(map[string]kitPendingEntry, len(s.kitPending[rel]))
	for name, entry := range s.kitPending[rel] {
		entries[name] = entry
	}
	repairs := make(map[string]bool, len(s.kitRepairs[rel]))
	for name := range s.kitRepairs[rel] {
		repairs[name] = true
	}
	return entries, repairs
}

func (s *EditorService) kitClearPendingFor(rel string, entries []string, repairs []string) {
	s.kitMu.Lock()
	defer s.kitMu.Unlock()
	if m := s.kitPending[rel]; m != nil {
		for _, name := range entries {
			delete(m, name)
		}
		if len(m) == 0 {
			delete(s.kitPending, rel)
		}
	}
	if m := s.kitRepairs[rel]; m != nil {
		for _, name := range repairs {
			delete(m, name)
		}
		if len(m) == 0 {
			delete(s.kitRepairs, rel)
		}
	}
}

// KitCatalog lista os times/uniformes com kit em campo e as pendências.
func (s *EditorService) KitCatalog() (KitCatalog, error) {
	out := KitCatalog{
		Teams:       []KitTeamOption{},
		Notes:       map[string]string{},
		BrandLayers: []string{},
		Pending:     []KitPendingItem{},
	}
	for k, v := range kitLayerNotes {
		out.Notes[k] = v
	}
	for name := range kitBrandLayerSet {
		out.BrandLayers = append(out.BrandLayers, name)
	}
	sort.Strings(out.BrandLayers)

	dir, err := s.resolve()
	if err != nil {
		return out, err
	}
	teamsRaw, err := codec.ReadFile(s.dataPath(dir, "database/teams.bcd"))
	if err != nil {
		return out, err
	}
	teams, err := codec.ParseTeams(teamsRaw)
	if err != nil {
		return out, err
	}
	uniformsRaw, err := codec.ReadFile(s.dataPath(dir, "database/uniforms.bcd"))
	if err != nil {
		return out, err
	}
	uniforms, err := codec.ParseUniforms(uniformsRaw)
	if err != nil {
		return out, err
	}

	out.DefaultTeam = 0
	for i, team := range teams {
		option := KitTeamOption{
			Index:    i,
			Label:    fmt.Sprintf("%d: %s - %s", i, team.Abbr(), team.FullName()),
			Abbr:     team.Abbr(),
			City:     team.City,
			Name:     team.FullName(),
			Uniforms: []KitUniformOption{},
		}
		start := i * 4
		seen := map[string]bool{}
		for j := start; j < start+4 && j < len(uniforms); j++ {
			u := uniforms[j]
			ref := strings.TrimSpace(u.TextureRef)
			if ref == "" || seen[ref] {
				continue
			}
			seen[ref] = true
			rel := "models/players/" + ref + ".tex"
			exists := false
			if _, _, err := normalizeKitRel(rel); err == nil {
				if st, statErr := os.Stat(s.dataPath(dir, rel)); statErr == nil && !st.IsDir() {
					exists = true
				}
			}
			option.Uniforms = append(option.Uniforms, KitUniformOption{
				Label:  u.TypeName + " — " + ref,
				Ref:    ref,
				Rel:    rel,
				Exists: exists,
			})
		}
		out.Teams = append(out.Teams, option)
	}

	// Pendências: trocas por camada + reparos de mip que ainda não serão
	// regenerados pela própria troca.
	s.kitMu.Lock()
	rels := map[string]bool{}
	for rel := range s.kitPending {
		rels[rel] = true
	}
	for rel := range s.kitRepairs {
		rels[rel] = true
	}
	sortedRels := make([]string, 0, len(rels))
	for rel := range rels {
		sortedRels = append(sortedRels, rel)
	}
	sort.Strings(sortedRels)
	for _, rel := range sortedRels {
		entries := s.kitPending[rel]
		names := make([]string, 0, len(entries))
		for name := range entries {
			names = append(names, name)
		}
		sort.Strings(names)
		for _, name := range names {
			e := entries[name]
			out.Pending = append(out.Pending, KitPendingItem{
				Rel: rel, Entry: name, Kind: "replace", Size: len(e.RGBA), Source: e.Source,
			})
		}
		reps := make([]string, 0, len(s.kitRepairs[rel]))
		for name := range s.kitRepairs[rel] {
			if _, replaced := entries[name]; replaced {
				continue
			}
			reps = append(reps, name)
		}
		sort.Strings(reps)
		for _, name := range reps {
			out.Pending = append(out.Pending, KitPendingItem{Rel: rel, Entry: name, Kind: "repair"})
		}
	}
	s.kitMu.Unlock()
	return out, nil
}

// KitArchive abre o .tex do uniforme e descreve suas camadas (com as
// pendências em memória anotadas em cada uma).
func (s *EditorService) KitArchive(rel string) (KitArchiveInfo, error) {
	rel, _, err := normalizeKitRel(rel)
	if err != nil {
		return KitArchiveInfo{}, err
	}
	info := KitArchiveInfo{Rel: rel, Entries: []KitLayerInfo{}}
	dir, err := s.resolve()
	if err != nil {
		return info, err
	}
	path := s.dataPath(dir, rel)
	st, err := os.Stat(path)
	if err != nil || st.IsDir() {
		info.Error = fmt.Sprintf("%s não existe no disco.", rel)
		return info, nil
	}
	info.Exists = true
	raw, err := codec.ReadFile(path)
	if err != nil {
		info.Error = fmt.Sprintf("Erro ao abrir %s: %v", rel, err)
		return info, nil
	}
	info.SHA256 = codec.Sha256Hex(raw)
	info.Size = len(raw)
	arch, err := s.cachedArchive(dir, rel)
	if err != nil {
		info.Error = fmt.Sprintf("Erro ao abrir %s: %v", rel, err)
		return info, nil
	}
	entries, repairs := s.kitPendingMaps(rel)
	info.PendingCount = len(entries)
	for name := range repairs {
		if _, replaced := entries[name]; !replaced {
			info.RepairCount++
		}
	}
	for _, entry := range arch.Entries {
		layer := KitLayerInfo{
			Name:   entry.Name,
			Note:   kitLayerNote(entry.Name),
			Safe:   true,
			Repair: repairs[entry.Name],
		}
		width, height, format, infoErr := arch.TextureInfo(entry.Name)
		if infoErr != nil {
			layer.Error = infoErr.Error()
		} else {
			layer.Width, layer.Height, layer.Format = width, height, format
		}
		layer.Safe, layer.Reason = arch.ReplacementSafety(entry.Name)
		if pending, ok := entries[entry.Name]; ok {
			layer.Pending = true
			layer.PendingSize = len(pending.RGBA)
			layer.PendingSource = pending.Source
		}
		info.Entries = append(info.Entries, layer)
	}
	info.EntryCount = len(info.Entries)
	return info, nil
}

// KitPreview gera um PNG da camada (pendente em memória, se houver).
func (s *EditorService) KitPreview(rel, entry string, width int) ([]byte, error) {
	rel, _, err := normalizeKitRel(rel)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(entry) == "" || strings.ContainsAny(entry, `/\`) {
		return nil, fmt.Errorf("camada inválida: %s", entry)
	}
	if width < 0 {
		return nil, fmt.Errorf("largura inválida")
	}
	if width > 4096 {
		width = 4096
	}
	dir, err := s.resolve()
	if err != nil {
		return nil, err
	}
	path := s.dataPath(dir, rel)
	fp, err := fileFingerprint(path)
	if err != nil {
		return nil, fmt.Errorf("arquivo do uniforme não encontrado: %s", rel)
	}
	arch, err := s.cachedArchive(dir, rel)
	if err != nil {
		return nil, err
	}
	if _, ok := arch.Entry(entry); !ok {
		return nil, fmt.Errorf("entrada %q não existe em %s", entry, rel)
	}
	pending, hasPending := s.kitPendingFor(rel, entry)
	pendingTag := ""
	if hasPending {
		pendingTag = codec.Sha256Hex(pending.RGBA)
	}
	key := fmt.Sprintf("%s|kit|%s|%s|%d|%s", rel, entry, fp, width, pendingTag)
	s.bgMu.Lock()
	if data, ok := s.bgPreviews[key]; ok {
		s.bgMu.Unlock()
		return data, nil
	}
	s.bgMu.Unlock()

	var rgba []byte
	var w, h int
	if hasPending {
		rgba = pending.RGBA
		w, h, _, err = arch.TextureInfo(entry)
		if err != nil {
			return nil, err
		}
	} else {
		rgba, w, h, err = arch.DecodeTexture(entry)
		if err != nil {
			return nil, err
		}
	}
	if width > 0 && width < w {
		nh := int(math.Round(float64(h) * float64(width) / float64(w)))
		if nh < 1 {
			nh = 1
		}
		rgba = resizeRGBA(rgba, w, h, width, nh)
		w, h = width, nh
	}
	png, err := encodePNG(rgba, w, h)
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

// PickKitPNG abre o diálogo nativo de PNG para a camada escolhida.
func (s *EditorService) PickKitPNG(rel, entry string) (KitImportPick, error) {
	rel, _, err := normalizeKitRel(rel)
	if err != nil {
		return KitImportPick{}, err
	}
	dir, err := s.resolve()
	if err != nil {
		return KitImportPick{}, err
	}
	arch, err := s.cachedArchive(dir, rel)
	if err != nil {
		return KitImportPick{}, err
	}
	if _, ok := arch.Entry(entry); !ok {
		return KitImportPick{}, fmt.Errorf("entrada %q não existe em %s", entry, rel)
	}
	if safe, reason := arch.ReplacementSafety(entry); !safe {
		return KitImportPick{}, fmt.Errorf("Camada somente leitura: %s não aceita importação: %s", entry, reason)
	}
	tw, th, _, err := arch.TextureInfo(entry)
	if err != nil {
		return KitImportPick{}, err
	}
	app := application.Get()
	if app == nil || app.Dialog == nil {
		return KitImportPick{}, fmt.Errorf("diálogo nativo indisponível")
	}
	path, err := app.Dialog.OpenFile().
		SetTitle(fmt.Sprintf("Importar PNG — %s :: %s", rel, entry)).
		AddFilter("Imagem PNG", "*.png").
		PromptForSingleSelection()
	if err != nil {
		if dialogCancelled(err) {
			return KitImportPick{Cancelled: true}, nil
		}
		return KitImportPick{}, err
	}
	if strings.TrimSpace(path) == "" {
		return KitImportPick{Cancelled: true}, nil
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return KitImportPick{}, fmt.Errorf("não foi possível abrir %s: %v", filepath.Base(path), err)
	}
	_, sw, sh, err := decodeImageRGBA(data)
	if err != nil {
		return KitImportPick{}, err
	}
	abs, _ := filepath.Abs(path)
	return KitImportPick{
		Rel:          rel,
		Entry:        entry,
		Path:         abs,
		SourceName:   filepath.Base(path),
		SourceWidth:  sw,
		SourceHeight: sh,
		TargetWidth:  tw,
		TargetHeight: th,
		NeedsResize:  sw != tw || sh != th,
		TargetSafe:   true,
	}, nil
}

// ImportKitPNG decodifica o PNG escolhido, redimensiona com Lanczos quando
// confirmado e prepara a camada como pendência (nada é gravado ainda). Ao
// trocar uma camada de cor (_cm), limpa automaticamente o relevo antigo nas
// camadas _sm/_nm correspondentes.
func (s *EditorService) ImportKitPNG(rel, entry, sourcePath string, resize bool) (KitImportResult, error) {
	rel, _, err := normalizeKitRel(rel)
	if err != nil {
		return KitImportResult{}, err
	}
	if strings.TrimSpace(sourcePath) == "" {
		return KitImportResult{}, fmt.Errorf("nenhum arquivo PNG escolhido")
	}
	dir, err := s.resolve()
	if err != nil {
		return KitImportResult{}, err
	}
	arch, err := s.cachedArchive(dir, rel)
	if err != nil {
		return KitImportResult{}, err
	}
	if _, ok := arch.Entry(entry); !ok {
		return KitImportResult{}, fmt.Errorf("entrada %q não existe em %s", entry, rel)
	}
	if safe, reason := arch.ReplacementSafety(entry); !safe {
		return KitImportResult{}, fmt.Errorf("Camada somente leitura: %s não aceita importação: %s", entry, reason)
	}
	tw, th, _, err := arch.TextureInfo(entry)
	if err != nil {
		return KitImportResult{}, err
	}
	data, err := os.ReadFile(sourcePath)
	if err != nil {
		return KitImportResult{}, fmt.Errorf("não foi possível abrir %s: %v", filepath.Base(sourcePath), err)
	}
	rgba, sw, sh, err := decodeImageRGBA(data)
	if err != nil {
		return KitImportResult{}, err
	}
	resized := false
	if sw != tw || sh != th {
		if !resize {
			return KitImportResult{}, fmt.Errorf(
				"%s tem %d×%d; o PNG tem %d×%d. Confirme o redimensionamento para importar.",
				entry, tw, th, sw, sh,
			)
		}
		rgba = resizeRGBA(rgba, sw, sh, tw, th)
		resized = true
	}
	if len(rgba) != tw*th*4 {
		return KitImportResult{}, fmt.Errorf("%s: RGBA com tamanho inesperado após redimensionar", entry)
	}
	absSource, _ := filepath.Abs(sourcePath)
	result := KitImportResult{
		Rel:        rel,
		Entry:      entry,
		SourcePath: absSource,
		SourceName: filepath.Base(sourcePath),
		Width:      tw,
		Height:     th,
		Resized:    resized,
		Staged:     []string{entry},
		Cleaned:    []string{},
	}
	s.kitMu.Lock()
	if s.kitPending == nil {
		s.kitPending = map[string]map[string]kitPendingEntry{}
	}
	if s.kitPending[rel] == nil {
		s.kitPending[rel] = map[string]kitPendingEntry{}
	}
	s.kitPending[rel][entry] = kitPendingEntry{RGBA: rgba, Source: absSource, Width: tw, Height: th}
	s.kitMu.Unlock()

	cleaned, cleanErr := s.cleanPairedRelief(dir, rel, entry, rgba, tw, th, arch)
	if cleanErr != nil {
		result.Warning = cleanErr.Error()
	} else if len(cleaned) > 0 {
		result.Cleaned = cleaned
		result.Staged = append(result.Staged, cleaned...)
	}
	return result, nil
}

// kitReferenceCM devolve a textura de cor de referência: o backup mais antigo
// (ordem alfabética de *.bak_editor_*) que contém a camada; se nenhum tiver,
// usa o arquivo atual.
func (s *EditorService) kitReferenceCM(dir, rel, cmName string, arch *codec.BackgroundArchive) ([]byte, int, int, error) {
	target := s.dataPath(dir, rel)
	for _, backup := range kitBackupNames(target) {
		bak, err := codec.LoadBackground(backup)
		if err != nil {
			continue
		}
		if _, ok := bak.Entry(cmName); !ok {
			continue
		}
		rgba, w, h, err := bak.DecodeTexture(cmName)
		if err != nil {
			continue
		}
		return rgba, w, h, nil
	}
	return arch.DecodeTexture(cmName)
}

// cleanPairedRelief porta _clean_paired_relief: ao trocar newCmRGBA, limpa o
// relevo antigo nas camadas pareadas e agenda o resultado como pendência.
func (s *EditorService) cleanPairedRelief(dir, rel, cmName string, newCmRGBA []byte, wCm, hCm int, arch *codec.BackgroundArchive) ([]string, error) {
	targets := codec.KitReliefPairs[cmName]
	if len(targets) == 0 {
		return nil, nil
	}
	oldCmRGBA, oldW, oldH, err := s.kitReferenceCM(dir, rel, cmName, arch)
	if err != nil {
		return nil, err
	}
	if oldW != wCm || oldH != hCm {
		return nil, nil
	}
	cleaned := []string{}
	for _, targetName := range targets {
		if _, ok := arch.Entry(targetName); !ok {
			continue
		}
		if safe, _ := arch.ReplacementSafety(targetName); !safe {
			continue
		}
		layerRGBA, wL, hL, err := arch.DecodeTexture(targetName)
		if err != nil {
			return cleaned, err
		}
		newLayerRGBA, pct, err := codec.CleanSpecularRelief(oldCmRGBA, newCmRGBA, wCm, hCm, layerRGBA, wL, hL)
		if err != nil {
			return cleaned, err
		}
		if pct <= 0.0 {
			continue
		}
		s.kitMu.Lock()
		if s.kitPending == nil {
			s.kitPending = map[string]map[string]kitPendingEntry{}
		}
		if s.kitPending[rel] == nil {
			s.kitPending[rel] = map[string]kitPendingEntry{}
		}
		s.kitPending[rel][targetName] = kitPendingEntry{
			RGBA:   newLayerRGBA,
			Source: "limpeza de relevo de " + cmName,
			Width:  wL,
			Height: hL,
		}
		s.kitMu.Unlock()
		cleaned = append(cleaned, targetName)
	}
	return cleaned, nil
}

// KitCleanRelief é o botão "Limpar relevo antigo deste uniforme": compara as
// camadas de cor (pendentes ou atuais) com o backup e limpa o relevo antigo.
func (s *EditorService) KitCleanRelief(rel string) (KitCleanResult, error) {
	rel, _, err := normalizeKitRel(rel)
	if err != nil {
		return KitCleanResult{}, err
	}
	result := KitCleanResult{Rel: rel, Cleaned: []string{}}
	dir, err := s.resolve()
	if err != nil {
		return result, err
	}
	arch, err := s.cachedArchive(dir, rel)
	if err != nil {
		return result, err
	}
	entries, _ := s.kitPendingMaps(rel)
	for _, cmName := range kitReliefCmOrder {
		if _, ok := arch.Entry(cmName); !ok {
			continue
		}
		var newCm []byte
		var wCm, hCm int
		if pending, ok := entries[cmName]; ok {
			newCm = pending.RGBA
			wCm, hCm, _, err = arch.TextureInfo(cmName)
			if err != nil {
				return result, err
			}
		} else {
			newCm, wCm, hCm, err = arch.DecodeTexture(cmName)
			if err != nil {
				return result, err
			}
		}
		cleaned, cleanErr := s.cleanPairedRelief(dir, rel, cmName, newCm, wCm, hCm, arch)
		result.Cleaned = append(result.Cleaned, cleaned...)
		if cleanErr != nil {
			return result, cleanErr
		}
	}
	return result, nil
}

// KitScheduleMipRepair agenda o reparo dos mipmaps das camadas de marca a
// partir de um backup (para kits gravados por versões antigas).
func (s *EditorService) KitScheduleMipRepair(rel string) (KitRepairResult, error) {
	rel, _, err := normalizeKitRel(rel)
	if err != nil {
		return KitRepairResult{}, err
	}
	result := KitRepairResult{Rel: rel, Names: []string{}}
	dir, err := s.resolve()
	if err != nil {
		return result, err
	}
	arch, err := s.cachedArchive(dir, rel)
	if err != nil {
		return result, err
	}
	for _, entry := range arch.Entries {
		if kitBrandLayerSet[entry.Name] {
			result.Names = append(result.Names, entry.Name)
		}
	}
	sort.Strings(result.Names)
	result.Count = len(result.Names)
	if result.Count == 0 {
		return result, nil
	}
	s.kitMu.Lock()
	if s.kitRepairs == nil {
		s.kitRepairs = map[string]map[string]bool{}
	}
	if s.kitRepairs[rel] == nil {
		s.kitRepairs[rel] = map[string]bool{}
	}
	for _, name := range result.Names {
		s.kitRepairs[rel][name] = true
	}
	s.kitMu.Unlock()
	return result, nil
}

// DiscardKitPending descarta a pendência (troca e/ou reparo) de uma camada.
func (s *EditorService) DiscardKitPending(rel, entry string) (bool, error) {
	rel, _, err := normalizeKitRel(rel)
	if err != nil {
		return false, err
	}
	if strings.TrimSpace(entry) == "" {
		return false, fmt.Errorf("informe a camada para descartar")
	}
	s.kitMu.Lock()
	defer s.kitMu.Unlock()
	removed := false
	if m := s.kitPending[rel]; m != nil {
		if _, ok := m[entry]; ok {
			delete(m, entry)
			removed = true
		}
		if len(m) == 0 {
			delete(s.kitPending, rel)
		}
	}
	if m := s.kitRepairs[rel]; m != nil {
		if m[entry] {
			delete(m, entry)
			removed = true
		}
		if len(m) == 0 {
			delete(s.kitRepairs, rel)
		}
	}
	return removed, nil
}

// ClearKitPending descarta todas as pendências de um uniforme (ou de todos,
// quando rel é vazio). Devolve quantas foram descartadas.
func (s *EditorService) ClearKitPending(rel string) (int, error) {
	if strings.TrimSpace(rel) == "" {
		s.kitMu.Lock()
		defer s.kitMu.Unlock()
		count := 0
		seen := map[string]bool{}
		for r, m := range s.kitPending {
			for name := range m {
				seen[r+"|"+name] = true
			}
		}
		for r, m := range s.kitRepairs {
			for name := range m {
				seen[r+"|"+name] = true
			}
		}
		count = len(seen)
		s.kitPending = nil
		s.kitRepairs = nil
		return count, nil
	}
	rel, _, err := normalizeKitRel(rel)
	if err != nil {
		return 0, err
	}
	s.kitMu.Lock()
	defer s.kitMu.Unlock()
	seen := map[string]bool{}
	for name := range s.kitPending[rel] {
		seen[name] = true
	}
	for name := range s.kitRepairs[rel] {
		seen[name] = true
	}
	delete(s.kitPending, rel)
	delete(s.kitRepairs, rel)
	return len(seen), nil
}

// ExportKitPNG exporta a camada (pendente em memória, se houver) como PNG.
func (s *EditorService) ExportKitPNG(rel, entry, suggestedName string) (string, error) {
	rel, _, err := normalizeKitRel(rel)
	if err != nil {
		return "", err
	}
	dir, err := s.resolve()
	if err != nil {
		return "", err
	}
	target := s.dataPath(dir, rel)
	arch, err := s.cachedArchive(dir, rel)
	if err != nil {
		return "", err
	}
	if _, ok := arch.Entry(entry); !ok {
		return "", fmt.Errorf("entrada %q não existe em %s", entry, rel)
	}
	var rgba []byte
	var w, h int
	if pending, ok := s.kitPendingFor(rel, entry); ok {
		rgba = pending.RGBA
		w, h, _, err = arch.TextureInfo(entry)
		if err != nil {
			return "", err
		}
	} else {
		rgba, w, h, err = arch.DecodeTexture(entry)
		if err != nil {
			return "", err
		}
	}
	pngData, err := encodePNG(rgba, w, h)
	if err != nil {
		return "", err
	}
	app := application.Get()
	if app == nil || app.Dialog == nil {
		return "", fmt.Errorf("diálogo nativo indisponível")
	}
	fallback := fmt.Sprintf("%s_%s.png",
		strings.TrimSuffix(filepath.Base(rel), filepath.Ext(rel)),
		strings.TrimSuffix(entry, ".bct"))
	name := exportFileName(suggestedName, fallback, ".png")
	dlg := app.Dialog.SaveFile()
	dlg.SetOptions(&application.SaveFileDialogOptions{
		Title:                "Exportar camada do uniforme (PNG)",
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
	if samePath(dest, target) {
		return "", fmt.Errorf("o destino da exportação não pode ser o próprio arquivo .tex")
	}
	if s.kitProtectedExportDest(dir, dest) {
		return "", fmt.Errorf("o destino da exportação não pode sobrescrever um arquivo protegido do jogo")
	}
	if err := writeExportFile(dest, pngData); err != nil {
		return "", err
	}
	absDest, _ := filepath.Abs(dest)
	return absDest, nil
}

func (s *EditorService) kitProtectedExportDest(dir, dest string) bool {
	for _, candidate := range []string{
		s.dataPath(dir, "frontend/photos.big"),
		s.dataPath(dir, "database/photos.big"),
		s.dataPath(dir, "system/filetbl.txt"),
	} {
		if samePath(dest, candidate) {
			return true
		}
	}
	if audioDir, err := s.audioDir(); err == nil && audioProtectedPath(audioDir, dest) {
		return true
	}
	return false
}

// SaveKits grava os uniformes pendentes: regenera os mipmaps das camadas
// trocadas, repara a arte à distância a partir de backups quando agendado,
// valida o candidato, cria backup verificado e troca atomicamente.
func (s *EditorService) SaveKits(req KitSaveRequest) (KitSaveResult, error) {
	result := KitSaveResult{Archives: []KitArchiveSaveResult{}}
	if len(req.Archives) == 0 {
		return result, fmt.Errorf("nenhuma alteração pendente para salvar")
	}
	dir, err := s.resolve()
	if err != nil {
		return result, err
	}
	s.saveMu.Lock()
	defer s.saveMu.Unlock()
	if err := ensureGameClosed(); err != nil {
		return result, err
	}

	seen := map[string]bool{}
	written := []string{}
	for _, item := range req.Archives {
		rel, _, normErr := normalizeKitRel(item.Rel)
		if normErr != nil {
			return result, appendSaveNote(normErr, written)
		}
		if seen[rel] {
			return result, appendSaveNote(fmt.Errorf("o uniforme %s aparece mais de uma vez nas alterações", rel), written)
		}
		seen[rel] = true
		if strings.TrimSpace(item.SHA256) == "" {
			return result, appendSaveNote(fmt.Errorf("%s: recarregue o uniforme antes de salvar", rel), written)
		}
		entries, repairs := s.kitPendingMaps(rel)
		if len(entries) == 0 && len(repairs) == 0 {
			return result, appendSaveNote(fmt.Errorf("%s: nenhuma camada pendente", rel), written)
		}
		path := s.dataPath(dir, rel)
		raw, readErr := codec.ReadFile(path)
		if readErr != nil {
			return result, appendSaveNote(fmt.Errorf("%s: não foi possível reler o arquivo: %v", rel, readErr), written)
		}
		if codec.Sha256Hex(raw) != item.SHA256 {
			return result, appendSaveNote(fmt.Errorf(
				"O arquivo %s mudou desde que foi aberto. Reabra o uniforme para não sobrescrever alterações mais recentes",
				rel,
			), written)
		}
		expectedHash := codec.Sha256Hex(raw)
		arch, archErr := codec.BackgroundArchiveFromBytes(path, raw)
		if archErr != nil {
			return result, appendSaveNote(fmt.Errorf("%s: %v", rel, archErr), written)
		}

		entryNames := make([]string, 0, len(entries))
		for name := range entries {
			entryNames = append(entryNames, name)
		}
		sort.Strings(entryNames)
		replacements := make([]codec.TextureReplacement, 0, len(entryNames))
		for _, name := range entryNames {
			if _, ok := arch.Entry(name); !ok {
				return result, appendSaveNote(fmt.Errorf("%s: a camada %s não existe mais no uniforme", rel, name), written)
			}
			tw, th, _, infoErr := arch.TextureInfo(name)
			if infoErr != nil {
				return result, appendSaveNote(fmt.Errorf("%s :: %s: %v", rel, name, infoErr), written)
			}
			rgba := entries[name].RGBA
			if len(rgba) != tw*th*4 {
				return result, appendSaveNote(fmt.Errorf(
					"%s :: %s: RGBA pendente com tamanho inesperado (%d bytes para %d×%d)",
					rel, name, len(rgba), tw, th,
				), written)
			}
			replacements = append(replacements, codec.TextureReplacement{Name: name, RGBA: rgba})
		}

		newData, report, buildErr := arch.BuildWithReplacementsAndMips(replacements)
		if buildErr != nil {
			return result, appendSaveNote(fmt.Errorf("%s: %v", rel, buildErr), written)
		}

		repairNames := make([]string, 0, len(repairs))
		for name := range repairs {
			if _, replaced := entries[name]; replaced {
				continue
			}
			repairNames = append(repairNames, name)
		}
		sort.Strings(repairNames)
		if len(repairNames) > 0 {
			repaired := false
			var lastErr error
			for _, backupPath := range kitBackupNames(path) {
				draft, draftErr := codec.BackgroundArchiveFromBytes(path, newData)
				if draftErr != nil {
					lastErr = draftErr
					continue
				}
				reference, refErr := codec.LoadBackground(backupPath)
				if refErr != nil {
					lastErr = refErr
					continue
				}
				repairedData, repairReport, repairErr := draft.RebuildMipsFromReference(reference, repairNames)
				if repairErr != nil {
					lastErr = repairErr
					continue
				}
				newData = repairedData
				report = append(report, repairReport...)
				repaired = true
				break
			}
			if !repaired {
				msg := fmt.Sprintf("%s: não encontrei backup compatível para reparar a arte à distância.", rel)
				if lastErr != nil {
					msg += " Último detalhe: " + lastErr.Error()
				}
				return result, appendSaveNote(fmt.Errorf("%s", msg), written)
			}
		}

		verifyNames := append(append([]string{}, entryNames...), repairNames...)
		validator := func(b []byte) error {
			candidateArch, parseErr := codec.BackgroundArchiveFromBytes(path, b)
			if parseErr != nil {
				return parseErr
			}
			for _, name := range verifyNames {
				decoded, w, h, decodeErr := candidateArch.DecodeTexture(name)
				if decodeErr != nil {
					return decodeErr
				}
				if len(decoded) != w*h*4 {
					return fmt.Errorf("%s: textura decodificada com tamanho inválido", name)
				}
			}
			return nil
		}
		backup, writeErr := codec.WriteFileAtomic(path, expectedHash, newData, validator)
		if writeErr != nil {
			return result, appendSaveNote(fmt.Errorf("%s: %v", rel, writeErr), written)
		}
		if newArch, parseErr := codec.BackgroundArchiveFromBytes(path, newData); parseErr == nil {
			if fp, fpErr := fileFingerprint(path); fpErr == nil {
				s.updateArchiveCache(rel, fp, newArch)
			}
		}
		s.kitClearPendingFor(rel, entryNames, repairNames)
		written = append(written, rel)
		result.Archives = append(result.Archives, KitArchiveSaveResult{
			Rel:      rel,
			Backup:   backup,
			SHA256:   codec.Sha256Hex(newData),
			Size:     len(newData),
			Saved:    entryNames,
			Repaired: repairNames,
			Report:   report,
		})
		result.Count += len(entryNames) + len(repairNames)
	}
	return result, nil
}

func (s *EditorService) serveKitsHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		writeHTTPError(w, http.StatusMethodNotAllowed, "método não permitido")
		return
	}
	if r.URL.Path != "/api/kits/preview" {
		writeHTTPError(w, http.StatusNotFound, "rota não encontrada")
		return
	}
	query := r.URL.Query()
	rel := query.Get("rel")
	entry := query.Get("entry")
	if rel == "" || entry == "" {
		writeHTTPError(w, http.StatusBadRequest, "parâmetros rel e entry são obrigatórios")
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
	data, err := s.KitPreview(rel, entry, width)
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

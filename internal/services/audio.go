package services

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"

	"thebigs2editor/internal/codec"
)

// ErrAudioToolsNotFound indica que nem vgmstream-cli nem ffmpeg existem.
var ErrAudioToolsNotFound = errors.New(
	"vgmstream-cli.exe e ffmpeg.exe não foram encontrados. Coloque um deles em tools_bin ao lado do editor ou no PATH.",
)

type audioBankSpec struct {
	Key       string
	File      string
	TabLabel  string
	ListLabel string
	Manifest  string
}

// Registry dos 6 bancos, na mesma ordem das abas do editor Python.
var audioBankSpecs = []audioBankSpec{
	{"music", "music.big", "Música de Menu (music.big)", "Músicas de Menu", "music.txt"},
	{"ditties", "ditties.big", "Walk-up / PA (ditties.big)", "Walk-up / PA", "ditty.txt"},
	{"annoname", "annoname.big", "Narração (annoname.big)", "Narração / callnames", ""},
	{"paname", "paname.big", "Locução PA (paname.big)", "Locução PA", ""},
	{"announce", "announce.big", "Anúncios (announce.big)", "Anúncios do estádio", ""},
	{"pa", "pa.big", "PA (pa.big)", "Altifalantes do PA", ""},
}

func audioBankSpecByKey(key string) (audioBankSpec, bool) {
	key = strings.ToLower(strings.TrimSpace(key))
	for _, spec := range audioBankSpecs {
		if spec.Key == key {
			return spec, true
		}
	}
	return audioBankSpec{}, false
}

// AudioTools informa onde estão os decodificadores encontrados.
type AudioTools struct {
	VGMStream string `json:"vgmstream"`
	FFmpeg    string `json:"ffmpeg"`
	Ready     bool   `json:"ready"`
}

// AudioEntryInfo é uma faixa exibida na lista do banco.
type AudioEntryInfo struct {
	Name           string `json:"name"`
	ID             int    `json:"id"`
	Title          string `json:"title"`
	ManifestTitle  string `json:"manifestTitle"`
	CustomTitle    string `json:"customTitle"`
	TitleSource    string `json:"titleSource"`
	Size           int    `json:"size"`
	SampleRate     int    `json:"sampleRate"`
	Channels       int    `json:"channels"`
	DurationMS     int    `json:"durationMs"`
	Kind           string `json:"kind"`
	IsXMA          bool   `json:"isXma"`
	Pending        bool   `json:"pending"`
	PendingSize    int    `json:"pendingSize"`
	PendingSource  string `json:"pendingSource"`
	PendingWarning string `json:"pendingWarning"`
}

// AudioBankCatalog descreve um dos seis bancos de áudio.
type AudioBankCatalog struct {
	Key             string           `json:"key"`
	File            string           `json:"file"`
	TabLabel        string           `json:"tabLabel"`
	ListLabel       string           `json:"listLabel"`
	Manifest        string           `json:"manifest"`
	Path            string           `json:"path"`
	Size            int64            `json:"size"`
	SHA256          string           `json:"sha256"`
	EntryCount      int              `json:"entryCount"`
	DefaultChannels int              `json:"defaultChannels"`
	Entries         []AudioEntryInfo `json:"entries"`
	Error           string           `json:"error"`
}

// AudioCatalog reúne os seis bancos, o mapeamento de eventos e as ferramentas.
type AudioCatalog struct {
	DataDir          string             `json:"dataDir"`
	AudioDir         string             `json:"audioDir"`
	LabelsFile       string             `json:"labelsFile"`
	Banks            []AudioBankCatalog `json:"banks"`
	Warnings         []string           `json:"warnings"`
	ScenegraphBlocks int                `json:"scenegraphBlocks"`
	ScenegraphProps  int                `json:"scenegraphProps"`
	EmitterBlocks    int                `json:"emitterBlocks"`
	EmitterProps     int                `json:"emitterProps"`
	Tools            AudioTools         `json:"tools"`
}

// AudioPickResult é o resultado de escolher um .xma substituto.
type AudioPickResult struct {
	Cancelled bool   `json:"cancelled"`
	Bank      string `json:"bank"`
	Entry     string `json:"entry"`
	Path      string `json:"path"`
	Name      string `json:"name"`
	Size      int    `json:"size"`
	Warning   string `json:"warning"`
}

// AudioBankSave identifica um banco e as faixas pendentes a gravar.
type AudioBankSave struct {
	Bank    string   `json:"bank"`
	SHA256  string   `json:"sha256"`
	Entries []string `json:"entries"`
}

// AudioSaveRequest reúne as pendências de vários bancos.
type AudioSaveRequest struct {
	Banks []AudioBankSave `json:"banks"`
}

// AudioBankSaveResult descreve a gravação de um banco.
type AudioBankSaveResult struct {
	Bank   string `json:"bank"`
	File   string `json:"file"`
	Backup string `json:"backup"`
	SHA256 string `json:"sha256"`
	Size   int    `json:"size"`
	Count  int    `json:"count"`
}

// AudioSaveResult descreve o que foi gravado.
type AudioSaveResult struct {
	Banks []AudioBankSaveResult `json:"banks"`
	Count int                   `json:"count"`
}

type audioBankMeta struct {
	fingerprint     string
	path            string
	size            int64
	sha256          string
	defaultChannels int
	entries         []codec.AudioEntry
}

type audioPendingEntry struct {
	Raw     []byte
	Source  string
	Warning string
}

type audioMapsCache struct {
	sgFP       string
	emFP       string
	scenegraph *codec.NamedBlocks
	emitters   *codec.NamedBlocks
	warnings   []string
}

func (s *EditorService) audioDir() (string, error) {
	dir, err := s.resolve()
	if err != nil {
		return "", err
	}
	return s.dataPath(dir, "audio"), nil
}

func (s *EditorService) audioBankMetaFor(spec audioBankSpec) (audioBankMeta, error) {
	dir, err := s.resolve()
	if err != nil {
		return audioBankMeta{}, err
	}
	path := s.dataPath(dir, "audio/"+spec.File)
	fp, err := fileFingerprint(path)
	if err != nil {
		return audioBankMeta{}, fmt.Errorf("não foi possível ler %s: %v", spec.File, err)
	}
	s.audioCacheMu.Lock()
	if meta, ok := s.audioCache[spec.Key]; ok && meta.fingerprint == fp {
		s.audioCacheMu.Unlock()
		return meta, nil
	}
	s.audioCacheMu.Unlock()

	archive, err := codec.LoadAudio(path)
	if err != nil {
		return audioBankMeta{}, err
	}
	meta := audioBankMeta{
		fingerprint:     fp,
		path:            path,
		size:            int64(len(archive.Data)),
		sha256:          codec.Sha256Hex(archive.Data),
		defaultChannels: archive.DefaultChannels,
		entries:         archive.Entries,
	}
	s.audioCacheMu.Lock()
	if s.audioCache == nil {
		s.audioCache = map[string]audioBankMeta{}
	}
	s.audioCache[spec.Key] = meta
	s.audioCacheMu.Unlock()
	return meta, nil
}

func (s *EditorService) audioPendingSnapshot(bank string) map[string]audioPendingEntry {
	out := map[string]audioPendingEntry{}
	s.audioPendingMu.Lock()
	defer s.audioPendingMu.Unlock()
	for name, pending := range s.audioPending[bank] {
		out[name] = pending
	}
	return out
}

func (s *EditorService) audioNamedBlocks() (*codec.NamedBlocks, *codec.NamedBlocks, []string) {
	dir, err := s.resolve()
	if err != nil {
		return &codec.NamedBlocks{}, &codec.NamedBlocks{}, []string{err.Error()}
	}
	audioDir := s.dataPath(dir, "audio")
	sgPath := filepath.Join(audioDir, "scenegraph.txt")
	emPath := filepath.Join(audioDir, "emitters.txt")
	fingerprint := func(path string) string {
		if fp, err := fileFingerprint(path); err == nil {
			return fp
		}
		return "missing"
	}
	sgFP, emFP := fingerprint(sgPath), fingerprint(emPath)

	s.audioMapsMu.Lock()
	if s.audioMaps != nil && s.audioMaps.sgFP == sgFP && s.audioMaps.emFP == emFP {
		cache := s.audioMaps
		s.audioMapsMu.Unlock()
		return cache.scenegraph, cache.emitters, append([]string(nil), cache.warnings...)
	}
	s.audioMapsMu.Unlock()

	warnings := []string{}
	sg := &codec.NamedBlocks{}
	em := &codec.NamedBlocks{}
	if sgFP != "missing" {
		parsed, parseErr := codec.ParseScenegraph(sgPath)
		if parseErr != nil {
			warnings = append(warnings, fmt.Sprintf("scenegraph.txt: %v", parseErr))
		} else {
			sg = parsed
		}
	} else {
		warnings = append(warnings, "scenegraph.txt não encontrado em audio/")
	}
	if emFP != "missing" {
		parsed, parseErr := codec.ParseEmitters(emPath)
		if parseErr != nil {
			warnings = append(warnings, fmt.Sprintf("emitters.txt: %v", parseErr))
		} else {
			em = parsed
		}
	} else {
		warnings = append(warnings, "emitters.txt não encontrado em audio/")
	}
	cache := &audioMapsCache{sgFP: sgFP, emFP: emFP, scenegraph: sg, emitters: em, warnings: warnings}
	s.audioMapsMu.Lock()
	s.audioMaps = cache
	s.audioMapsMu.Unlock()
	return sg, em, append([]string(nil), warnings...)
}

func audioEntryID(name string) int {
	base := strings.TrimSuffix(name, filepath.Ext(name))
	value, err := strconv.Atoi(base)
	if err != nil {
		return -1
	}
	return value
}

func audioEntryKind(bankKey string, entry codec.AudioEntry) string {
	switch bankKey {
	case "music":
		if entry.CompressedSize > 5_000_000 {
			return "Song"
		}
		return "Sting/Loop"
	case "ditties":
		return "Walk-up/PA"
	default:
		if entry.DurationMS > 0 {
			return fmt.Sprintf("Clip XMA %.1fs", float64(entry.DurationMS)/1000)
		}
		return "Clip XMA"
	}
}

func countNamedProps(blocks *codec.NamedBlocks) int {
	if blocks == nil {
		return 0
	}
	total := 0
	for _, block := range blocks.Blocks {
		total += len(block.Props)
	}
	return total
}

// AudioCatalog lê os seis bancos, os títulos de music/ditty e o mapeamento de
// eventos. Bancos ausentes ou inválidos viram avisos individuais.
func (s *EditorService) AudioCatalog() (AudioCatalog, error) {
	dir, err := s.resolve()
	if err != nil {
		return AudioCatalog{}, err
	}
	audioDir := s.dataPath(dir, "audio")
	out := AudioCatalog{
		DataDir:  dir,
		AudioDir: audioDir,
		Banks:    []AudioBankCatalog{},
		Warnings: []string{},
	}
	titles := map[string]map[int]string{"music": {}, "ditties": {}}
	if raw, readErr := os.ReadFile(filepath.Join(audioDir, "music.txt")); readErr != nil {
		out.Warnings = append(out.Warnings, fmt.Sprintf("music.txt: não foi possível ler (%v)", readErr))
	} else if parsed, parseErr := codec.ParseMusicManifest(raw); parseErr != nil {
		out.Warnings = append(out.Warnings, fmt.Sprintf("music.txt: %v", parseErr))
	} else {
		titles["music"] = parsed.Lookup()
	}
	if raw, readErr := os.ReadFile(filepath.Join(audioDir, "ditty.txt")); readErr != nil {
		out.Warnings = append(out.Warnings, fmt.Sprintf("ditty.txt: não foi possível ler (%v)", readErr))
	} else if parsed, parseErr := codec.ParseDittyManifest(raw); parseErr != nil {
		out.Warnings = append(out.Warnings, fmt.Sprintf("ditty.txt: %v", parseErr))
	} else {
		titles["ditties"] = parsed.Lookup()
	}
	labelsDoc, labelsPath, labelWarnings := loadAudioLabels(audioDir)
	out.LabelsFile = labelsPath
	out.Warnings = append(out.Warnings, labelWarnings...)
	customLabels := labelsDoc.Labels

	for _, spec := range audioBankSpecs {
		bank := AudioBankCatalog{
			Key:       spec.Key,
			File:      spec.File,
			TabLabel:  spec.TabLabel,
			ListLabel: spec.ListLabel,
			Manifest:  spec.Manifest,
			Entries:   []AudioEntryInfo{},
		}
		meta, metaErr := s.audioBankMetaFor(spec)
		if metaErr != nil {
			bank.Error = metaErr.Error()
			out.Warnings = append(out.Warnings, fmt.Sprintf("%s: %v", spec.File, metaErr))
			out.Banks = append(out.Banks, bank)
			continue
		}
		bank.Path = meta.path
		bank.Size = meta.size
		bank.SHA256 = meta.sha256
		bank.EntryCount = len(meta.entries)
		bank.DefaultChannels = meta.defaultChannels
		pending := s.audioPendingSnapshot(spec.Key)
		for _, entry := range meta.entries {
			id := audioEntryID(entry.Name)
			manifestTitle := titles[spec.Key][id]
			customTitle := customLabels[spec.Key][entry.Name]
			title := manifestTitle
			titleSource := "none"
			if customTitle != "" {
				title = customTitle
				titleSource = "custom"
			} else if manifestTitle != "" {
				titleSource = "manifest"
			}
			info := AudioEntryInfo{
				Name:          entry.Name,
				ID:            id,
				Title:         title,
				ManifestTitle: manifestTitle,
				CustomTitle:   customTitle,
				TitleSource:   titleSource,
				Size:          entry.CompressedSize,
				SampleRate:    entry.SampleRate,
				Channels:      entry.Channels,
				DurationMS:    entry.DurationMS,
				Kind:          audioEntryKind(spec.Key, entry),
				IsXMA:         entry.IsXMA(),
			}
			if staged, ok := pending[entry.Name]; ok {
				info.Pending = true
				info.PendingSize = len(staged.Raw)
				info.PendingSource = staged.Source
				info.PendingWarning = staged.Warning
			}
			bank.Entries = append(bank.Entries, info)
		}
		out.Banks = append(out.Banks, bank)
	}

	sg, em, mapWarnings := s.audioNamedBlocks()
	out.Warnings = append(out.Warnings, mapWarnings...)
	out.ScenegraphBlocks = sg.Len()
	out.ScenegraphProps = countNamedProps(sg)
	out.EmitterBlocks = em.Len()
	out.EmitterProps = countNamedProps(em)
	out.Tools = AudioTools{VGMStream: FindVGMStream(), FFmpeg: FindFFmpeg()}
	out.Tools.Ready = out.Tools.VGMStream != "" || out.Tools.FFmpeg != ""
	if !out.Tools.Ready {
		out.Warnings = append(out.Warnings, ErrAudioToolsNotFound.Error())
	}
	return out, nil
}

// AudioReferences procura um som no mapeamento de eventos.
func (s *EditorService) AudioReferences(query string) ([]codec.AudioReference, error) {
	query = strings.TrimSpace(query)
	if query == "" {
		return []codec.AudioReference{}, nil
	}
	sg, em, _ := s.audioNamedBlocks()
	return codec.FindAudioReferences(sg, em, query), nil
}

// PickAudioXMA abre o diálogo nativo e prepara a troca de uma faixa. O arquivo
// do jogo só é gravado depois de Salvar Tudo.
func (s *EditorService) PickAudioXMA(bank, entry string) (AudioPickResult, error) {
	spec, ok := audioBankSpecByKey(bank)
	if !ok {
		return AudioPickResult{}, fmt.Errorf("banco de áudio inválido: %s", bank)
	}
	app := application.Get()
	if app == nil || app.Dialog == nil {
		return AudioPickResult{}, fmt.Errorf("diálogo nativo indisponível")
	}
	path, err := app.Dialog.OpenFile().
		SetTitle(fmt.Sprintf("Importar substituto para %s", entry)).
		AddFilter("XMA do jogo", "*.xma").
		AddFilter("Todos os arquivos", "*.*").
		PromptForSingleSelection()
	if err != nil {
		if dialogCancelled(err) {
			return AudioPickResult{Cancelled: true}, nil
		}
		return AudioPickResult{}, err
	}
	if strings.TrimSpace(path) == "" {
		return AudioPickResult{Cancelled: true}, nil
	}
	return s.stageAudioXMA(spec, entry, path)
}

func (s *EditorService) stageAudioXMA(spec audioBankSpec, entry, sourcePath string) (AudioPickResult, error) {
	meta, err := s.audioBankMetaFor(spec)
	if err != nil {
		return AudioPickResult{}, err
	}
	found := false
	for _, item := range meta.entries {
		if item.Name == entry {
			found = true
			break
		}
	}
	if !found {
		return AudioPickResult{}, fmt.Errorf("faixa não encontrada em %s: %s", spec.File, entry)
	}
	if !strings.EqualFold(filepath.Ext(sourcePath), ".xma") {
		return AudioPickResult{}, fmt.Errorf(
			"O jogo usa XMA bruto. Converta o arquivo para .xma antes de importar. WAV/MP3 não são aceitos diretamente porque o jogo não os decodifica.",
		)
	}
	raw, err := os.ReadFile(sourcePath)
	if err != nil {
		return AudioPickResult{}, fmt.Errorf("não foi possível abrir %s: %v", filepath.Base(sourcePath), err)
	}
	if bytes.HasPrefix(raw, []byte("RIFF")) {
		return AudioPickResult{}, fmt.Errorf(
			"Este arquivo é um WAV/RIFF, não XMA bruto. O jogo espera o fluxo XMA sem cabeçalho RIFF.",
		)
	}
	if len(raw) < 2048 {
		return AudioPickResult{}, fmt.Errorf("Arquivo XMA muito pequeno (mínimo de 2.048 bytes).")
	}
	warning := ""
	if len(raw)%2048 != 0 {
		warning = "O arquivo não tem tamanho múltiplo de 2.048 bytes. O jogo pode não aceitar essa faixa."
	}
	s.audioPendingMu.Lock()
	if s.audioPending == nil {
		s.audioPending = map[string]map[string]audioPendingEntry{}
	}
	if s.audioPending[spec.Key] == nil {
		s.audioPending[spec.Key] = map[string]audioPendingEntry{}
	}
	s.audioPending[spec.Key][entry] = audioPendingEntry{Raw: raw, Source: sourcePath, Warning: warning}
	s.audioPendingMu.Unlock()
	abs, _ := filepath.Abs(sourcePath)
	return AudioPickResult{
		Bank:    spec.Key,
		Entry:   entry,
		Path:    abs,
		Name:    filepath.Base(sourcePath),
		Size:    len(raw),
		Warning: warning,
	}, nil
}

// DiscardAudioPending remove uma troca pendente de uma faixa.
func (s *EditorService) DiscardAudioPending(bank, entry string) (bool, error) {
	spec, ok := audioBankSpecByKey(bank)
	if !ok {
		return false, fmt.Errorf("banco de áudio inválido: %s", bank)
	}
	s.audioPendingMu.Lock()
	defer s.audioPendingMu.Unlock()
	pending := s.audioPending[spec.Key]
	if pending == nil {
		return false, nil
	}
	if _, ok := pending[entry]; !ok {
		return false, nil
	}
	delete(pending, entry)
	if len(pending) == 0 {
		delete(s.audioPending, spec.Key)
	}
	return true, nil
}

// ClearAudioPending descarta todas as trocas pendentes de um banco (ou de
// todos os bancos, quando bank é vazio). Devolve quantas foram descartadas.
func (s *EditorService) ClearAudioPending(bank string) (int, error) {
	s.audioPendingMu.Lock()
	defer s.audioPendingMu.Unlock()
	if strings.TrimSpace(bank) == "" {
		count := 0
		for _, pending := range s.audioPending {
			count += len(pending)
		}
		s.audioPending = nil
		return count, nil
	}
	spec, ok := audioBankSpecByKey(bank)
	if !ok {
		return 0, fmt.Errorf("banco de áudio inválido: %s", bank)
	}
	count := len(s.audioPending[spec.Key])
	delete(s.audioPending, spec.Key)
	return count, nil
}

// SaveAudioBanks valida, cria backup verificado e grava os bancos pendentes.
// Cada banco só é gravado se o hash atual bater com o hash esperado.
func (s *EditorService) SaveAudioBanks(req AudioSaveRequest) (AudioSaveResult, error) {
	result := AudioSaveResult{Banks: []AudioBankSaveResult{}}
	if len(req.Banks) == 0 {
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
	for _, item := range req.Banks {
		spec, ok := audioBankSpecByKey(item.Bank)
		if !ok {
			return result, appendSaveNote(fmt.Errorf("banco de áudio inválido: %s", item.Bank), written)
		}
		if seen[spec.Key] {
			return result, appendSaveNote(fmt.Errorf("o banco %s aparece mais de uma vez nas alterações", spec.File), written)
		}
		seen[spec.Key] = true
		if len(item.Entries) == 0 {
			return result, appendSaveNote(fmt.Errorf("%s: nenhuma faixa pendente", spec.File), written)
		}
		if strings.TrimSpace(item.SHA256) == "" {
			return result, appendSaveNote(fmt.Errorf("%s: recarregue o áudio antes de salvar", spec.File), written)
		}
		path := s.dataPath(dir, "audio/"+spec.File)
		archive, loadErr := codec.LoadAudio(path)
		if loadErr != nil {
			return result, appendSaveNote(fmt.Errorf("%s: não foi possível reler o arquivo: %v", spec.File, loadErr), written)
		}
		if codec.Sha256Hex(archive.Data) != item.SHA256 {
			return result, appendSaveNote(fmt.Errorf(
				"O arquivo %s mudou desde que foi aberto. Reabra o áudio para não sobrescrever alterações mais recentes",
				spec.File,
			), written)
		}
		pending := s.audioPendingSnapshot(spec.Key)
		replacements := make(map[string][]byte, len(item.Entries))
		for _, name := range item.Entries {
			staged, ok := pending[name]
			if !ok {
				return result, appendSaveNote(fmt.Errorf("%s: não há .xma pendente para %s", spec.File, name), written)
			}
			if _, exists := archive.Entry(name); !exists {
				return result, appendSaveNote(fmt.Errorf("%s: a faixa %s não existe mais no banco", spec.File, name), written)
			}
			replacements[name] = staged.Raw
		}
		candidate, buildErr := archive.BuildWithReplacements(replacements)
		if buildErr != nil {
			return result, appendSaveNote(buildErr, written)
		}
		backup, writeErr := codec.WriteFileAtomic(path, item.SHA256, candidate, func(data []byte) error {
			_, parseErr := codec.ParseAudioArchive(path, data)
			return parseErr
		})
		if writeErr != nil {
			return result, appendSaveNote(writeErr, written)
		}
		result.Banks = append(result.Banks, AudioBankSaveResult{
			Bank:   spec.Key,
			File:   spec.File,
			Backup: backup,
			SHA256: codec.Sha256Hex(candidate),
			Size:   len(candidate),
			Count:  len(item.Entries),
		})
		result.Count += len(item.Entries)
		written = append(written, spec.File)
		s.audioPendingMu.Lock()
		if staged := s.audioPending[spec.Key]; staged != nil {
			for _, name := range item.Entries {
				delete(staged, name)
			}
			if len(staged) == 0 {
				delete(s.audioPending, spec.Key)
			}
		}
		s.audioPendingMu.Unlock()
		s.audioCacheMu.Lock()
		delete(s.audioCache, spec.Key)
		s.audioCacheMu.Unlock()
	}
	return result, nil
}

// FindVGMStream procura vgmstream-cli.exe no PATH, em tools_bin ao lado do
// executável e nos diretórios pais (incluindo o editor Python irmão).
func FindVGMStream() string {
	for _, envName := range []string{"TB2_VGMSTREAM", "TB2_VGMSTREAM_CLI"} {
		if env := strings.TrimSpace(os.Getenv(envName)); env != "" {
			if st, err := os.Stat(env); err == nil && !st.IsDir() {
				return env
			}
		}
	}
	const exeName = "vgmstream-cli.exe"
	var candidates []string
	addWithParents := func(start string) {
		dir := start
		for level := 0; level < 8; level++ {
			candidates = append(candidates,
				filepath.Join(dir, "tools_bin", exeName),
				filepath.Join(dir, "_internal", "tools_bin", exeName),
				filepath.Join(dir, "TheBigs2Editor", "tools_bin", exeName),
			)
			parent := filepath.Dir(dir)
			if parent == dir {
				break
			}
			dir = parent
		}
	}
	if exe, err := os.Executable(); err == nil {
		addWithParents(filepath.Dir(exe))
	}
	if wd, err := os.Getwd(); err == nil {
		addWithParents(wd)
	}
	for _, candidate := range candidates {
		if st, err := os.Stat(candidate); err == nil && !st.IsDir() {
			return candidate
		}
	}
	if path, err := exec.LookPath("vgmstream-cli"); err == nil {
		return path
	}
	if path, err := exec.LookPath(exeName); err == nil {
		return path
	}
	return ""
}

func audioCacheDir() string {
	if env := strings.TrimSpace(os.Getenv("TB2_AUDIO_CACHE")); env != "" {
		_ = os.MkdirAll(env, 0o755)
		return env
	}
	base, err := os.UserCacheDir()
	if err != nil || base == "" {
		base = os.TempDir()
	}
	dir := filepath.Join(base, "TheBigs2Editor", "audio")
	_ = os.MkdirAll(dir, 0o755)
	return dir
}

func audioPreviewPath(bank, entry, fingerprint string) string {
	key := cacheKey("audio", bank, entry, fingerprint, "wav-v1")
	return filepath.Join(audioCacheDir(), "audio-"+key+".wav")
}

func lastNonEmptyLine(text string) string {
	lines := strings.Split(text, "\n")
	for i := len(lines) - 1; i >= 0; i-- {
		if line := strings.TrimSpace(lines[i]); line != "" {
			return line
		}
	}
	return ""
}

func truncateText(text string, limit int) string {
	if len(text) <= limit {
		return text
	}
	return text[:limit]
}

func (s *EditorService) audioPreviewFile(bank, entry string) (string, error) {
	spec, ok := audioBankSpecByKey(bank)
	if !ok {
		return "", fmt.Errorf("banco de áudio inválido: %s", bank)
	}
	meta, err := s.audioBankMetaFor(spec)
	if err != nil {
		return "", err
	}
	found := false
	for _, item := range meta.entries {
		if item.Name == entry {
			found = true
			break
		}
	}
	if !found {
		return "", fmt.Errorf("faixa não encontrada em %s: %s", spec.File, entry)
	}
	cachePath := audioPreviewPath(spec.Key, entry, meta.fingerprint)
	if st, statErr := os.Stat(cachePath); statErr == nil && !st.IsDir() && st.Size() > 0 {
		return cachePath, nil
	}
	s.audioPreviewMu.Lock()
	defer s.audioPreviewMu.Unlock()
	if st, statErr := os.Stat(cachePath); statErr == nil && !st.IsDir() && st.Size() > 0 {
		return cachePath, nil
	}
	archive, err := codec.LoadAudio(meta.path)
	if err != nil {
		return "", err
	}
	if err := s.decodeAudioArchiveToWav(archive, entry, cachePath); err != nil {
		return "", err
	}
	return cachePath, nil
}

// decodeAudioArchiveToWav monta o cabeçalho XMA temporário e tenta
// vgmstream-cli e ffmpeg, na mesma ordem do editor Python.
func (s *EditorService) decodeAudioArchiveToWav(archive *codec.AudioArchive, name, dest string) error {
	raw, ok := archive.GetRaw(name)
	if !ok {
		return fmt.Errorf("faixa não encontrada: %s", name)
	}
	vgmstream := FindVGMStream()
	ffmpeg := FindFFmpeg()
	if vgmstream == "" && ffmpeg == "" {
		return ErrAudioToolsNotFound
	}
	candidates := []int{}
	if bytes.HasPrefix(raw, []byte("RIFF")) {
		candidates = append(candidates, 0)
	} else {
		preferred := archive.DefaultChannels
		if preferred == 1 || preferred == 2 {
			candidates = append(candidates, preferred)
		}
		for _, candidate := range []int{2, 1} {
			duplicate := false
			for _, existing := range candidates {
				if existing == candidate {
					duplicate = true
					break
				}
			}
			if !duplicate {
				candidates = append(candidates, candidate)
			}
		}
	}
	destDir := filepath.Dir(dest)
	if err := os.MkdirAll(destDir, 0o755); err != nil {
		return fmt.Errorf("não foi possível criar a pasta de cache de áudio: %v", err)
	}
	errorsSeen := []string{}
	addError := func(message string) {
		for _, existing := range errorsSeen {
			if existing == message {
				return
			}
		}
		errorsSeen = append(errorsSeen, message)
	}
	run := func(tool, exe string, args []string) (bool, string) {
		ctx, cancel := context.WithTimeout(context.Background(), 180*time.Second)
		defer cancel()
		cmd := exec.CommandContext(ctx, exe, args...)
		configureHiddenProcess(cmd)
		var stdout, stderr bytes.Buffer
		cmd.Stdout = &stdout
		cmd.Stderr = &stderr
		runErr := cmd.Run()
		if runErr == nil {
			return true, ""
		}
		detail := lastNonEmptyLine(stderr.String())
		if detail == "" {
			detail = lastNonEmptyLine(stdout.String())
		}
		if detail == "" {
			detail = runErr.Error()
		}
		return false, fmt.Sprintf("%s: %s", tool, truncateText(detail, 220))
	}

	for _, channels := range candidates {
		inputBytes := raw
		if channels != 0 {
			wrapped, err := codec.WrapXMAWav(raw, channels, codec.XMASampleRate)
			if err != nil {
				return err
			}
			inputBytes = wrapped
		}
		inputFile, err := os.CreateTemp("", "bigs2_audio_in_*.wav")
		if err != nil {
			return fmt.Errorf("não foi possível criar o WAV temporário: %v", err)
		}
		inputPath := inputFile.Name()
		if _, err := inputFile.Write(inputBytes); err != nil {
			_ = inputFile.Close()
			_ = os.Remove(inputPath)
			return fmt.Errorf("não foi possível gravar o WAV temporário: %v", err)
		}
		if err := inputFile.Close(); err != nil {
			_ = os.Remove(inputPath)
			return fmt.Errorf("não foi possível fechar o WAV temporário: %v", err)
		}

		outputFile, err := os.CreateTemp(destDir, "bigs2_audio_out_*.wav")
		if err != nil {
			_ = os.Remove(inputPath)
			return fmt.Errorf("não foi possível criar o WAV de saída: %v", err)
		}
		outputPath := outputFile.Name()
		_ = outputFile.Close()

		commands := []struct {
			tool string
			exe  string
			args []string
		}{}
		if vgmstream != "" {
			commands = append(commands, struct {
				tool string
				exe  string
				args []string
			}{"vgmstream", vgmstream, []string{"-i", "-o", outputPath, inputPath}})
		}
		if ffmpeg != "" {
			commands = append(commands, struct {
				tool string
				exe  string
				args []string
			}{"ffmpeg", ffmpeg, []string{
				"-hide_banner", "-loglevel", "error", "-nostdin", "-y",
				"-i", inputPath, "-vn", "-sn", "-dn", "-c:a", "pcm_s16le", outputPath,
			}})
		}
		success := false
		for _, command := range commands {
			okRun, detail := run(command.tool, command.exe, command.args)
			if okRun && codec.WavIsUsable(outputPath) {
				if err := os.Rename(outputPath, dest); err != nil {
					addError(fmt.Sprintf("%s: não foi possível salvar o WAV: %v", command.tool, err))
				} else {
					success = true
				}
				break
			}
			if detail == "" {
				detail = command.tool + ": WAV vazio"
			}
			addError(detail)
			_ = os.Remove(outputPath)
		}
		_ = os.Remove(inputPath)
		if success {
			return nil
		}
		_ = os.Remove(outputPath)
	}
	summary := ""
	if len(errorsSeen) > 0 {
		start := 0
		if len(errorsSeen) > 3 {
			start = len(errorsSeen) - 3
		}
		summary = strings.Join(errorsSeen[start:], "; ")
	}
	if summary != "" {
		return fmt.Errorf("Não foi possível decodificar esta faixa XMA. Detalhe: %s", summary)
	}
	return fmt.Errorf("Não foi possível decodificar esta faixa XMA.")
}

func audioProtectedPath(audioDir, dest string) bool {
	for _, spec := range audioBankSpecs {
		if samePath(dest, filepath.Join(audioDir, spec.File)) {
			return true
		}
	}
	return false
}

// ExportAudioWav decodifica a faixa para WAV PCM e grava no destino escolhido.
func (s *EditorService) ExportAudioWav(bank, entry, suggestedName string) (string, error) {
	spec, ok := audioBankSpecByKey(bank)
	if !ok {
		return "", fmt.Errorf("banco de áudio inválido: %s", bank)
	}
	audioDir, err := s.audioDir()
	if err != nil {
		return "", err
	}
	cachePath, err := s.audioPreviewFile(spec.Key, entry)
	if err != nil {
		return "", err
	}
	app := application.Get()
	if app == nil || app.Dialog == nil {
		return "", fmt.Errorf("diálogo nativo indisponível")
	}
	fallback := strings.TrimSuffix(entry, filepath.Ext(entry)) + ".wav"
	dlg := app.Dialog.SaveFile()
	dlg.SetOptions(&application.SaveFileDialogOptions{
		Title:                "Exportar faixa de áudio (.wav)",
		Filename:             exportFileName(suggestedName, fallback, ".wav"),
		CanCreateDirectories: true,
		Filters: []application.FileFilter{
			{DisplayName: "WAV", Pattern: "*.wav"},
			{DisplayName: "Todos os arquivos", Pattern: "*.*"},
		},
		AllowOtherFileTypes: true,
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
	if audioProtectedPath(audioDir, dest) {
		return "", fmt.Errorf("o destino da exportação não pode sobrescrever um banco de áudio do jogo")
	}
	data, err := os.ReadFile(cachePath)
	if err != nil {
		return "", fmt.Errorf("não foi possível ler o WAV decodificado: %v", err)
	}
	if err := writeExportFile(dest, data); err != nil {
		return "", err
	}
	absDest, _ := filepath.Abs(dest)
	return absDest, nil
}

func (s *EditorService) serveAudioHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		writeHTTPError(w, http.StatusMethodNotAllowed, "método não permitido")
		return
	}
	if r.URL.Path != "/api/audio/preview" {
		writeHTTPError(w, http.StatusNotFound, "rota não encontrada")
		return
	}
	bank := r.URL.Query().Get("bank")
	entry := r.URL.Query().Get("entry")
	if bank == "" || entry == "" {
		writeHTTPError(w, http.StatusBadRequest, "parâmetros bank e entry são obrigatórios")
		return
	}
	path, err := s.audioPreviewFile(bank, entry)
	if err != nil {
		if errors.Is(err, ErrAudioToolsNotFound) {
			writeHTTPError(w, http.StatusServiceUnavailable, err.Error())
			return
		}
		if strings.Contains(err.Error(), "não encontrada") {
			writeHTTPError(w, http.StatusNotFound, err.Error())
			return
		}
		writeHTTPError(w, http.StatusInternalServerError, err.Error())
		return
	}
	file, err := os.Open(path)
	if err != nil {
		writeHTTPError(w, http.StatusNotFound, "prévia não encontrada")
		return
	}
	defer file.Close()
	stat, err := file.Stat()
	if err != nil {
		writeHTTPError(w, http.StatusInternalServerError, err.Error())
		return
	}
	name := strings.TrimSuffix(entry, filepath.Ext(entry)) + ".wav"
	w.Header().Set("Content-Type", "audio/wav")
	w.Header().Set("Content-Disposition", fmt.Sprintf("inline; filename=%q", name))
	w.Header().Set("Cache-Control", "no-store")
	http.ServeContent(w, r, name, stat.ModTime(), file)
}

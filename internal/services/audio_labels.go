package services

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"unicode"

	"thebigs2editor/internal/codec"
)

// Os bancos sem manifesto (annoname, paname, announce e pa) não trazem nomes
// de faixa no jogo. Para facilitar a troca sem tocar nos .big nem em music.txt /
// ditty.txt, o editor guarda rótulos próprios em um sidecar JSON dentro de
// audio/. O sidecar é criado/atualizado com backup verificado e troca atômica.
const audioLabelsFileName = "audio_textos.json"

type audioLabelsDoc struct {
	Version int                          `json:"version"`
	Labels  map[string]map[string]string `json:"labels"`
}

func audioLabelsPath(audioDir string) string {
	return filepath.Join(audioDir, audioLabelsFileName)
}

func normalizeAudioLabelText(text string) string {
	text = strings.TrimSpace(text)
	if text == "" {
		return ""
	}
	var b strings.Builder
	for _, r := range text {
		switch {
		case r == '\n' || r == '\r' || r == '\t':
			b.WriteRune(' ')
		case unicode.IsControl(r):
			continue
		default:
			b.WriteRune(r)
		}
	}
	return strings.TrimSpace(b.String())
}

func decodeAudioLabels(raw []byte) (audioLabelsDoc, error) {
	var doc audioLabelsDoc
	if err := json.Unmarshal(raw, &doc); err != nil {
		return audioLabelsDoc{}, err
	}
	if doc.Labels == nil {
		doc.Labels = map[string]map[string]string{}
	}
	// Limpa entradas vazias para manter o sidecar enxuto e determinístico.
	for bank, entries := range doc.Labels {
		for entry, text := range entries {
			clean := normalizeAudioLabelText(text)
			if clean == "" {
				delete(entries, entry)
				continue
			}
			entries[entry] = clean
		}
		if len(entries) == 0 {
			delete(doc.Labels, bank)
		}
	}
	doc.Version = 1
	return doc, nil
}

// loadAudioLabels lê o sidecar de rótulos. Arquivo ausente devolve um mapa
// vazio sem aviso; arquivo corrompido vira aviso e é ignorado (nunca
// sobrescrito automaticamente).
func loadAudioLabels(audioDir string) (audioLabelsDoc, string, []string) {
	path := audioLabelsPath(audioDir)
	raw, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return audioLabelsDoc{Version: 1, Labels: map[string]map[string]string{}}, path, nil
		}
		return audioLabelsDoc{Version: 1, Labels: map[string]map[string]string{}}, path, []string{
			fmt.Sprintf("%s: não foi possível ler (%v)", audioLabelsFileName, err),
		}
	}
	doc, err := decodeAudioLabels(raw)
	if err != nil {
		return audioLabelsDoc{Version: 1, Labels: map[string]map[string]string{}}, path, []string{
			fmt.Sprintf("%s: %v", audioLabelsFileName, err),
		}
	}
	return doc, path, nil
}

func audioManifestTitles(audioDir string, spec audioBankSpec) map[int]string {
	switch spec.Key {
	case "music":
		if raw, err := os.ReadFile(filepath.Join(audioDir, "music.txt")); err == nil {
			if parsed, err := codec.ParseMusicManifest(raw); err == nil {
				return parsed.Lookup()
			}
		}
	case "ditties":
		if raw, err := os.ReadFile(filepath.Join(audioDir, "ditty.txt")); err == nil {
			if parsed, err := codec.ParseDittyManifest(raw); err == nil {
				return parsed.Lookup()
			}
		}
	}
	return nil
}

// AudioLabelSaveResult descreve a gravação de um rótulo.
type AudioLabelSaveResult struct {
	Bank          string `json:"bank"`
	Entry         string `json:"entry"`
	Title         string `json:"title"`
	ManifestTitle string `json:"manifestTitle"`
	CustomTitle   string `json:"customTitle"`
	TitleSource   string `json:"titleSource"`
	Backup        string `json:"backup"`
	SHA256        string `json:"sha256"`
	Size          int    `json:"size"`
}

// SaveAudioLabel grava (ou remove, com texto vazio) o rótulo exibido para uma
// faixa no sidecar audio/audio_textos.json. Os bancos .big, music.txt e
// ditty.txt nunca são alterados por esta operação.
func (s *EditorService) SaveAudioLabel(bank, entry, text string) (AudioLabelSaveResult, error) {
	spec, ok := audioBankSpecByKey(bank)
	if !ok {
		return AudioLabelSaveResult{}, fmt.Errorf("banco de áudio inválido: %s", bank)
	}
	meta, err := s.audioBankMetaFor(spec)
	if err != nil {
		return AudioLabelSaveResult{}, err
	}
	found := false
	for _, item := range meta.entries {
		if item.Name == entry {
			found = true
			break
		}
	}
	if !found {
		return AudioLabelSaveResult{}, fmt.Errorf("faixa não encontrada em %s: %s", spec.File, entry)
	}
	clean := normalizeAudioLabelText(text)
	if len([]rune(clean)) > 200 {
		return AudioLabelSaveResult{}, fmt.Errorf("rótulo muito longo (máximo de 200 caracteres)")
	}
	audioDir, err := s.audioDir()
	if err != nil {
		return AudioLabelSaveResult{}, err
	}

	s.audioLabelMu.Lock()
	defer s.audioLabelMu.Unlock()

	path := audioLabelsPath(audioDir)
	var (
		doc         audioLabelsDoc
		existingRaw []byte
		hasExisting bool
	)
	if raw, readErr := os.ReadFile(path); readErr == nil {
		hasExisting = true
		existingRaw = raw
		doc, err = decodeAudioLabels(raw)
		if err != nil {
			return AudioLabelSaveResult{}, fmt.Errorf("%s está inválido e não será sobrescrito: %v", audioLabelsFileName, err)
		}
	} else if !os.IsNotExist(readErr) {
		return AudioLabelSaveResult{}, fmt.Errorf("não foi possível ler %s: %v", audioLabelsFileName, readErr)
	} else {
		doc = audioLabelsDoc{Version: 1, Labels: map[string]map[string]string{}}
	}

	if clean == "" {
		if entries := doc.Labels[bank]; entries != nil {
			delete(entries, entry)
			if len(entries) == 0 {
				delete(doc.Labels, bank)
			}
		}
	} else {
		if doc.Labels[bank] == nil {
			doc.Labels[bank] = map[string]string{}
		}
		doc.Labels[bank][entry] = clean
	}
	doc.Version = 1
	candidate, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return AudioLabelSaveResult{}, err
	}
	candidate = append(candidate, '\n')
	validator := func(b []byte) error {
		_, err := decodeAudioLabels(b)
		return err
	}

	backup := ""
	if hasExisting {
		backup, err = codec.WriteFileAtomic(path, codec.Sha256Hex(existingRaw), candidate, validator)
		if err != nil {
			return AudioLabelSaveResult{}, err
		}
	} else {
		if err := writeNewFileAtomic(path, candidate, validator); err != nil {
			return AudioLabelSaveResult{}, err
		}
	}

	manifestTitle := audioManifestTitles(audioDir, spec)[audioEntryID(entry)]
	title := manifestTitle
	source := "none"
	if clean != "" {
		title = clean
		source = "custom"
	} else if manifestTitle != "" {
		source = "manifest"
	}
	return AudioLabelSaveResult{
		Bank:          bank,
		Entry:         entry,
		Title:         title,
		ManifestTitle: manifestTitle,
		CustomTitle:   clean,
		TitleSource:   source,
		Backup:        backup,
		SHA256:        codec.Sha256Hex(candidate),
		Size:          len(candidate),
	}, nil
}

// writeNewFileAtomic cria um arquivo novo com validação, fsync e rename
// atômico (usado para sidecars do editor que ainda não existem).
func writeNewFileAtomic(path string, data []byte, validator func([]byte) error) error {
	if validator != nil {
		if err := validator(data); err != nil {
			return err
		}
	}
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("falha ao criar %s: %v", dir, err)
	}
	tempFile, err := os.CreateTemp(dir, "."+filepath.Base(path)+".*.tmp")
	if err != nil {
		return fmt.Errorf("falha ao gravar %s: %v", filepath.Base(path), err)
	}
	tempPath := tempFile.Name()
	cleanup := func() { _ = os.Remove(tempPath) }
	if _, err := tempFile.Write(data); err != nil {
		_ = tempFile.Close()
		cleanup()
		return fmt.Errorf("falha ao gravar %s: %v", filepath.Base(path), err)
	}
	if err := tempFile.Sync(); err != nil {
		_ = tempFile.Close()
		cleanup()
		return fmt.Errorf("falha ao gravar %s: %v", filepath.Base(path), err)
	}
	if err := tempFile.Close(); err != nil {
		cleanup()
		return fmt.Errorf("falha ao gravar %s: %v", filepath.Base(path), err)
	}
	if err := os.Rename(tempPath, path); err != nil {
		cleanup()
		return fmt.Errorf("falha ao gravar %s: %v", filepath.Base(path), err)
	}
	return nil
}

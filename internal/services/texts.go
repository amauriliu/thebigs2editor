package services

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/wailsapp/wails/v3/pkg/application"

	"thebigs2editor/internal/codec"
)

// GlobalTextItem é uma entrada de frontend/globstr.bcs.
type GlobalTextItem struct {
	Key  int    `json:"key"`
	Text string `json:"text"`
}

// MusicTextItem é uma música de audio/music.txt.
type MusicTextItem struct {
	MID    int    `json:"mid"`
	Name   string `json:"name"`
	Artist string `json:"artist"`
	Album  string `json:"album"`
	Flags  string `json:"flags"`
}

// DittyTextItem é um walk-up/PA de audio/ditty.txt.
type DittyTextItem struct {
	DID  int    `json:"did"`
	Text string `json:"text"`
}

// GameTexts reúne os textos internos do jogo (globais, músicas e walk-ups)
// com os hashes usados como base para gravação.
type GameTexts struct {
	Globals []GlobalTextItem `json:"globals"`
	Music   []MusicTextItem  `json:"music"`
	Ditty   []DittyTextItem  `json:"ditty"`

	GlobalsSHA256 string `json:"globalsSha256"`
	MusicSHA256   string `json:"musicSha256"`
	DittySHA256   string `json:"dittySha256"`
	GlobalsSize   int    `json:"globalsSize"`
	MusicSize     int    `json:"musicSize"`
	DittySize     int    `json:"dittySize"`
	GlobalsPath   string `json:"globalsPath"`
	MusicPath     string `json:"musicPath"`
	DittyPath     string `json:"dittyPath"`

	Warnings []string `json:"warnings"`
}

func (s *EditorService) textPaths() (globPath, musicPath, dittyPath string, err error) {
	dir, err := s.resolve()
	if err != nil {
		return "", "", "", err
	}
	return s.dataPath(dir, "frontend/globstr.bcs"),
		s.dataPath(dir, "audio/music.txt"),
		s.dataPath(dir, "audio/ditty.txt"), nil
}

// GameTexts lê os três arquivos de texto do jogo. Arquivos ausentes ou
// inválidos viram avisos individuais para não impedir a edição dos demais.
func (s *EditorService) GameTexts() (GameTexts, error) {
	globPath, musicPath, dittyPath, err := s.textPaths()
	if err != nil {
		return GameTexts{}, err
	}
	out := GameTexts{
		Globals:     []GlobalTextItem{},
		Music:       []MusicTextItem{},
		Ditty:       []DittyTextItem{},
		GlobalsPath: globPath,
		MusicPath:   musicPath,
		DittyPath:   dittyPath,
		Warnings:    []string{},
	}

	if raw, readErr := os.ReadFile(globPath); readErr != nil {
		out.Warnings = append(out.Warnings, fmt.Sprintf("globstr.bcs: não foi possível ler %s (%v)", globPath, readErr))
	} else {
		out.GlobalsSize = len(raw)
		out.GlobalsSHA256 = codec.Sha256Hex(raw)
		if parsed, parseErr := codec.ParseGlobalStrings(raw); parseErr != nil {
			out.Warnings = append(out.Warnings, fmt.Sprintf("globstr.bcs: %v", parseErr))
		} else {
			out.Globals = make([]GlobalTextItem, 0, parsed.Len())
			for i, key := range parsed.Keys {
				out.Globals = append(out.Globals, GlobalTextItem{Key: key, Text: parsed.Strings[i]})
			}
		}
	}

	if raw, readErr := os.ReadFile(musicPath); readErr != nil {
		out.Warnings = append(out.Warnings, fmt.Sprintf("music.txt: não foi possível ler %s (%v)", musicPath, readErr))
	} else {
		out.MusicSize = len(raw)
		out.MusicSHA256 = codec.Sha256Hex(raw)
		if parsed, parseErr := codec.ParseMusicManifest(raw); parseErr != nil {
			out.Warnings = append(out.Warnings, fmt.Sprintf("music.txt: %v", parseErr))
		} else {
			out.Music = make([]MusicTextItem, 0, len(parsed.Tracks))
			for _, t := range parsed.Tracks {
				out.Music = append(out.Music, MusicTextItem{MID: t.MID, Name: t.Name, Artist: t.Artist, Album: t.Album, Flags: t.Flags})
			}
		}
	}

	if raw, readErr := os.ReadFile(dittyPath); readErr != nil {
		out.Warnings = append(out.Warnings, fmt.Sprintf("ditty.txt: não foi possível ler %s (%v)", dittyPath, readErr))
	} else {
		out.DittySize = len(raw)
		out.DittySHA256 = codec.Sha256Hex(raw)
		if parsed, parseErr := codec.ParseDittyManifest(raw); parseErr != nil {
			out.Warnings = append(out.Warnings, fmt.Sprintf("ditty.txt: %v", parseErr))
		} else {
			out.Ditty = make([]DittyTextItem, 0, len(parsed.Entries))
			for _, e := range parsed.Entries {
				out.Ditty = append(out.Ditty, DittyTextItem{DID: e.DID, Text: e.Text})
			}
		}
	}
	return out, nil
}

// GlobalTextEdit altera o texto de uma chave de globstr.bcs.
type GlobalTextEdit struct {
	Key  int    `json:"key"`
	Text string `json:"text"`
}

// MusicTextEdit altera campos (name/artist/album) de uma música de music.txt.
type MusicTextEdit struct {
	MID    int               `json:"mid"`
	Fields map[string]string `json:"fields"`
}

// DittyTextEdit altera o texto de um walk-up de ditty.txt.
type DittyTextEdit struct {
	DID  int    `json:"did"`
	Text string `json:"text"`
}

// GameTextEdits reúne as pendências dos três arquivos e os hashes esperados
// (os mesmos devolvidos por GameTexts/ImportGameTexts).
type GameTextEdits struct {
	Globals       []GlobalTextEdit `json:"globals"`
	Music         []MusicTextEdit  `json:"music"`
	Ditty         []DittyTextEdit  `json:"ditty"`
	GlobalsSHA256 string           `json:"globalsSha256"`
	MusicSHA256   string           `json:"musicSha256"`
	DittySHA256   string           `json:"dittySha256"`
}

// TextFileSave descreve a gravação de um arquivo de texto.
type TextFileSave struct {
	File   string `json:"file"`
	Backup string `json:"backup"`
	SHA256 string `json:"sha256"`
	Size   int    `json:"size"`
	Count  int    `json:"count"`
}

// GameTextSaveResult descreve o que foi gravado ao salvar os textos.
type GameTextSaveResult struct {
	Globals *TextFileSave `json:"globals"`
	Music   *TextFileSave `json:"music"`
	Ditty   *TextFileSave `json:"ditty"`
	Count   int           `json:"count"`
}

func appendSaveNote(err error, written []string) error {
	if len(written) == 0 {
		return fmt.Errorf("%v. Nada foi gravado.", err)
	}
	return fmt.Errorf("%v. Já gravados com backup: %s", err, strings.Join(written, "; "))
}

// SaveGameTexts valida e grava os textos pendentes com backup verificado e
// troca atômica. Cada arquivo só é gravado se o hash atual bater com o hash
// esperado; arquivos cujo candidato é idêntico ao atual são ignorados.
func (s *EditorService) SaveGameTexts(req GameTextEdits) (GameTextSaveResult, error) {
	total := len(req.Globals) + len(req.Music) + len(req.Ditty)
	if total == 0 {
		return GameTextSaveResult{}, fmt.Errorf("nenhum texto pendente para salvar")
	}
	globPath, musicPath, dittyPath, err := s.textPaths()
	if err != nil {
		return GameTextSaveResult{}, err
	}
	s.saveMu.Lock()
	defer s.saveMu.Unlock()
	if err := ensureGameClosed(); err != nil {
		return GameTextSaveResult{}, err
	}

	result := GameTextSaveResult{}
	written := []string{}

	if len(req.Globals) > 0 {
		if strings.TrimSpace(req.GlobalsSHA256) == "" {
			return result, appendSaveNote(fmt.Errorf("globstr.bcs: recarregue os textos antes de salvar"), written)
		}
		raw, readErr := os.ReadFile(globPath)
		if readErr != nil {
			return result, appendSaveNote(fmt.Errorf("globstr.bcs: não foi possível reler o arquivo: %v", readErr), written)
		}
		if codec.Sha256Hex(raw) != req.GlobalsSHA256 {
			return result, appendSaveNote(fmt.Errorf("O arquivo globstr.bcs mudou desde que foi aberto. Reabra os textos para não sobrescrever alterações mais recentes"), written)
		}
		parsed, parseErr := codec.ParseGlobalStrings(raw)
		if parseErr != nil {
			return result, appendSaveNote(parseErr, written)
		}
		edits := make(map[int]string, len(req.Globals))
		for _, e := range req.Globals {
			if _, dup := edits[e.Key]; dup {
				return result, appendSaveNote(fmt.Errorf("globstr.bcs: o ID %d aparece mais de uma vez nas alterações", e.Key), written)
			}
			edits[e.Key] = e.Text
		}
		candidate, editErr := parsed.WithEdits(edits)
		if editErr != nil {
			return result, appendSaveNote(editErr, written)
		}
		if !bytes.Equal(candidate, raw) {
			backup, writeErr := codec.WriteTextAtomic(globPath, req.GlobalsSHA256, candidate, func(b []byte) error {
				_, err := codec.ParseGlobalStrings(b)
				return err
			})
			if writeErr != nil {
				return result, appendSaveNote(writeErr, written)
			}
			result.Globals = &TextFileSave{File: "globstr.bcs", Backup: backup, SHA256: codec.Sha256Hex(candidate), Size: len(candidate), Count: len(req.Globals)}
			result.Count += len(req.Globals)
			written = append(written, "globstr.bcs")
		}
	}

	if len(req.Music) > 0 {
		if strings.TrimSpace(req.MusicSHA256) == "" {
			return result, appendSaveNote(fmt.Errorf("music.txt: recarregue os textos antes de salvar"), written)
		}
		raw, readErr := os.ReadFile(musicPath)
		if readErr != nil {
			return result, appendSaveNote(fmt.Errorf("music.txt: não foi possível reler o arquivo: %v", readErr), written)
		}
		if codec.Sha256Hex(raw) != req.MusicSHA256 {
			return result, appendSaveNote(fmt.Errorf("O arquivo music.txt mudou desde que foi aberto. Reabra os textos para não sobrescrever alterações mais recentes"), written)
		}
		parsed, parseErr := codec.ParseMusicManifest(raw)
		if parseErr != nil {
			return result, appendSaveNote(parseErr, written)
		}
		edits := make(map[int]map[string]string, len(req.Music))
		for _, e := range req.Music {
			if _, dup := edits[e.MID]; dup {
				return result, appendSaveNote(fmt.Errorf("music.txt: a música %d aparece mais de uma vez nas alterações", e.MID), written)
			}
			edits[e.MID] = e.Fields
		}
		candidate, editErr := parsed.Render(edits)
		if editErr != nil {
			return result, appendSaveNote(editErr, written)
		}
		if !bytes.Equal(candidate, raw) {
			backup, writeErr := codec.WriteTextAtomic(musicPath, req.MusicSHA256, candidate, func(b []byte) error {
				_, err := codec.ParseMusicManifest(b)
				return err
			})
			if writeErr != nil {
				return result, appendSaveNote(writeErr, written)
			}
			result.Music = &TextFileSave{File: "music.txt", Backup: backup, SHA256: codec.Sha256Hex(candidate), Size: len(candidate), Count: len(req.Music)}
			result.Count += len(req.Music)
			written = append(written, "music.txt")
		}
	}

	if len(req.Ditty) > 0 {
		if strings.TrimSpace(req.DittySHA256) == "" {
			return result, appendSaveNote(fmt.Errorf("ditty.txt: recarregue os textos antes de salvar"), written)
		}
		raw, readErr := os.ReadFile(dittyPath)
		if readErr != nil {
			return result, appendSaveNote(fmt.Errorf("ditty.txt: não foi possível reler o arquivo: %v", readErr), written)
		}
		if codec.Sha256Hex(raw) != req.DittySHA256 {
			return result, appendSaveNote(fmt.Errorf("O arquivo ditty.txt mudou desde que foi aberto. Reabra os textos para não sobrescrever alterações mais recentes"), written)
		}
		parsed, parseErr := codec.ParseDittyManifest(raw)
		if parseErr != nil {
			return result, appendSaveNote(parseErr, written)
		}
		edits := make(map[int]string, len(req.Ditty))
		for _, e := range req.Ditty {
			if _, dup := edits[e.DID]; dup {
				return result, appendSaveNote(fmt.Errorf("ditty.txt: o walk-up %d aparece mais de uma vez nas alterações", e.DID), written)
			}
			edits[e.DID] = e.Text
		}
		candidate, editErr := parsed.Render(edits)
		if editErr != nil {
			return result, appendSaveNote(editErr, written)
		}
		if !bytes.Equal(candidate, raw) {
			backup, writeErr := codec.WriteTextAtomic(dittyPath, req.DittySHA256, candidate, func(b []byte) error {
				_, err := codec.ParseDittyManifest(b)
				return err
			})
			if writeErr != nil {
				return result, appendSaveNote(writeErr, written)
			}
			result.Ditty = &TextFileSave{File: "ditty.txt", Backup: backup, SHA256: codec.Sha256Hex(candidate), Size: len(candidate), Count: len(edits)}
			result.Count += len(edits)
			written = append(written, "ditty.txt")
		}
	}

	return result, nil
}

// ExportGameTexts exporta todos os textos para um .txt UTF-8 pelo diálogo
// nativo de salvar arquivo. Retorna "" quando o usuário cancela.
func (s *EditorService) ExportGameTexts(suggestedName string) (string, error) {
	globPath, musicPath, dittyPath, err := s.textPaths()
	if err != nil {
		return "", err
	}
	globRaw, err := os.ReadFile(globPath)
	if err != nil {
		return "", fmt.Errorf("Não foi possível ler globstr.bcs: %v", err)
	}
	globals, err := codec.ParseGlobalStrings(globRaw)
	if err != nil {
		return "", err
	}
	var music *codec.MusicManifest
	if raw, readErr := os.ReadFile(musicPath); readErr == nil {
		if parsed, parseErr := codec.ParseMusicManifest(raw); parseErr == nil {
			music = parsed
		}
	}
	var ditty *codec.DittyManifest
	if raw, readErr := os.ReadFile(dittyPath); readErr == nil {
		if parsed, parseErr := codec.ParseDittyManifest(raw); parseErr == nil {
			ditty = parsed
		}
	}
	content := codec.BuildGameTextExport(globals, music, ditty, time.Now().Format("2006-01-02 15:04"))

	app := application.Get()
	if app == nil || app.Dialog == nil {
		return "", fmt.Errorf("diálogo nativo indisponível")
	}
	dlg := app.Dialog.SaveFile()
	dlg.SetOptions(&application.SaveFileDialogOptions{
		Title:                "Exportar todos os textos do jogo (.txt)",
		Filename:             exportFileName(suggestedName, "textos_do_jogo.txt", ".txt"),
		CanCreateDirectories: true,
		Filters: []application.FileFilter{
			{DisplayName: "Texto", Pattern: "*.txt"},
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
	for _, source := range []string{globPath, musicPath, dittyPath} {
		if samePath(dest, source) {
			return "", fmt.Errorf("o destino da exportação não pode sobrescrever um arquivo de texto do jogo (%s)", filepath.Base(source))
		}
	}
	if err := writeExportFile(dest, []byte(content)); err != nil {
		return "", err
	}
	absDest, _ := filepath.Abs(dest)
	return absDest, nil
}

// GameTextImport é o resultado de importar um .txt: apenas as edições que
// diferem dos arquivos atuais, prontas para virar pendências no frontend.
type GameTextImport struct {
	Cancelled bool   `json:"cancelled"`
	Path      string `json:"path"`

	Globals []GlobalTextEdit `json:"globals"`
	Music   []MusicTextEdit  `json:"music"`
	Ditty   []DittyTextEdit  `json:"ditty"`
	Count   int              `json:"count"`

	GlobalsSHA256 string `json:"globalsSha256"`
	MusicSHA256   string `json:"musicSha256"`
	DittySHA256   string `json:"dittySha256"`
}

// ImportGameTexts lê um .txt exportado pelo diálogo nativo, valida o formato
// e devolve as diferenças em relação aos arquivos atuais (sem gravar nada).
func (s *EditorService) ImportGameTexts() (GameTextImport, error) {
	globPath, musicPath, dittyPath, err := s.textPaths()
	if err != nil {
		return GameTextImport{}, err
	}
	app := application.Get()
	if app == nil || app.Dialog == nil {
		return GameTextImport{}, fmt.Errorf("diálogo nativo indisponível")
	}
	path, err := app.Dialog.OpenFile().
		SetTitle("Importar textos do jogo (.txt)").
		AddFilter("Texto", "*.txt").
		AddFilter("Todos os arquivos", "*.*").
		PromptForSingleSelection()
	if err != nil {
		if dialogCancelled(err) {
			return GameTextImport{Cancelled: true}, nil
		}
		return GameTextImport{}, err
	}
	if strings.TrimSpace(path) == "" {
		return GameTextImport{Cancelled: true}, nil
	}

	raw, err := os.ReadFile(path)
	if err != nil {
		return GameTextImport{}, fmt.Errorf("não foi possível abrir %s: %v", filepath.Base(path), err)
	}
	if !utf8.Valid(raw) {
		return GameTextImport{}, fmt.Errorf("%s não está em UTF-8.", filepath.Base(path))
	}
	content := strings.TrimPrefix(string(raw), "\ufeff")
	parsed, err := codec.ParseGameTextExport(content)
	if err != nil {
		return GameTextImport{}, err
	}

	out := GameTextImport{
		Path:    path,
		Globals: []GlobalTextEdit{},
		Music:   []MusicTextEdit{},
		Ditty:   []DittyTextEdit{},
	}

	globRaw, err := os.ReadFile(globPath)
	if err != nil {
		return GameTextImport{}, fmt.Errorf("não foi possível ler globstr.bcs: %v", err)
	}
	globals, err := codec.ParseGlobalStrings(globRaw)
	if err != nil {
		return GameTextImport{}, err
	}
	out.GlobalsSHA256 = codec.Sha256Hex(globRaw)
	gEdits, err := codec.DiffGlobstr(globals, parsed[codec.TextSectionGlobstr])
	if err != nil {
		return GameTextImport{}, err
	}
	gKeys := make([]int, 0, len(gEdits))
	for key := range gEdits {
		gKeys = append(gKeys, key)
	}
	sort.Ints(gKeys)
	for _, key := range gKeys {
		out.Globals = append(out.Globals, GlobalTextEdit{Key: key, Text: gEdits[key]})
	}

	if len(parsed[codec.TextSectionMusic]) > 0 {
		if raw, readErr := os.ReadFile(musicPath); readErr == nil {
			if music, parseErr := codec.ParseMusicManifest(raw); parseErr == nil {
				mEdits, diffErr := codec.DiffMusic(music, parsed[codec.TextSectionMusic])
				if diffErr != nil {
					return GameTextImport{}, diffErr
				}
				out.MusicSHA256 = codec.Sha256Hex(raw)
				mIDs := make([]int, 0, len(mEdits))
				for mid := range mEdits {
					mIDs = append(mIDs, mid)
				}
				sort.Ints(mIDs)
				for _, mid := range mIDs {
					out.Music = append(out.Music, MusicTextEdit{MID: mid, Fields: mEdits[mid]})
				}
			}
		}
	}
	if len(parsed[codec.TextSectionDitty]) > 0 {
		if raw, readErr := os.ReadFile(dittyPath); readErr == nil {
			if ditty, parseErr := codec.ParseDittyManifest(raw); parseErr == nil {
				dEdits, diffErr := codec.DiffDitty(ditty, parsed[codec.TextSectionDitty])
				if diffErr != nil {
					return GameTextImport{}, diffErr
				}
				out.DittySHA256 = codec.Sha256Hex(raw)
				dIDs := make([]int, 0, len(dEdits))
				for did := range dEdits {
					dIDs = append(dIDs, did)
				}
				sort.Ints(dIDs)
				for _, did := range dIDs {
					out.Ditty = append(out.Ditty, DittyTextEdit{DID: did, Text: dEdits[did]})
				}
			}
		}
	}

	out.Count = len(out.Globals) + len(out.Music) + len(out.Ditty)
	return out, nil
}

// sanitizeLangName mantém letras, dígitos, '-' e '_' (até 24 caracteres).
func sanitizeLangName(name string) string {
	var b strings.Builder
	count := 0
	for _, r := range strings.TrimSpace(name) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) || r == '-' || r == '_' {
			b.WriteRune(r)
			count++
			if count >= 24 {
				break
			}
		}
	}
	return b.String()
}

func (s *EditorService) languagePackagesDir() (string, string, error) {
	dir, err := s.resolve()
	if err != nil {
		return "", "", err
	}
	return dir, s.dataPath(dir, "textos_idiomas"), nil
}

// LanguagePackages lista os pacotes textos_idiomas/globstr_*.bcs instalados.
func (s *EditorService) LanguagePackages() ([]string, error) {
	_, folder, err := s.languagePackagesDir()
	if err != nil {
		return nil, err
	}
	entries, err := os.ReadDir(folder)
	if err != nil {
		if os.IsNotExist(err) {
			return []string{}, nil
		}
		return nil, fmt.Errorf("não foi possível listar %s: %v", folder, err)
	}
	out := []string{}
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		name := entry.Name()
		lower := strings.ToLower(name)
		if strings.HasPrefix(lower, "globstr_") && strings.HasSuffix(lower, ".bcs") {
			stem := name[len("globstr_") : len(name)-len(".bcs")]
			if stem != "" {
				out = append(out, stem)
			}
		}
	}
	sort.Strings(out)
	return out, nil
}

// SaveLanguagePackage salva o globstr.bcs atual como pacote de idioma em
// textos_idiomas/globstr_<nome>.bcs. Se o pacote existir e overwrite for falso,
// devolve erro pedindo confirmação.
func (s *EditorService) SaveLanguagePackage(name string, overwrite bool) (string, error) {
	clean := sanitizeLangName(name)
	if clean == "" {
		return "", fmt.Errorf("nome do pacote de idioma inválido: use letras, números, '-' ou '_'")
	}
	dir, folder, err := s.languagePackagesDir()
	if err != nil {
		return "", err
	}
	globPath := s.dataPath(dir, "frontend/globstr.bcs")
	raw, err := os.ReadFile(globPath)
	if err != nil {
		return "", fmt.Errorf("não foi possível ler globstr.bcs: %v", err)
	}
	if _, err := codec.ParseGlobalStrings(raw); err != nil {
		return "", err
	}
	if err := os.MkdirAll(folder, 0o755); err != nil {
		return "", fmt.Errorf("não foi possível criar %s: %v", folder, err)
	}
	target := filepath.Join(folder, fmt.Sprintf("globstr_%s.bcs", clean))
	if _, statErr := os.Stat(target); statErr == nil && !overwrite {
		return "", fmt.Errorf("o pacote %s já existe. Confirme a substituição para sobrescrever.", clean)
	}
	if err := writeExportFile(target, raw); err != nil {
		return "", err
	}
	return target, nil
}

// ActivateLanguagePackage substitui frontend/globstr.bcs pelo conteúdo de
// textos_idiomas/globstr_<nome>.bcs, com guarda do jogo, backup verificado e
// troca atômica.
func (s *EditorService) ActivateLanguagePackage(name string) (TextFileSave, error) {
	clean := sanitizeLangName(name)
	if clean == "" {
		return TextFileSave{}, fmt.Errorf("nenhum pacote de idioma selecionado")
	}
	dir, folder, err := s.languagePackagesDir()
	if err != nil {
		return TextFileSave{}, err
	}
	source := filepath.Join(folder, fmt.Sprintf("globstr_%s.bcs", clean))
	data, err := os.ReadFile(source)
	if err != nil {
		if os.IsNotExist(err) {
			return TextFileSave{}, fmt.Errorf("o pacote %s não foi encontrado em textos_idiomas", clean)
		}
		return TextFileSave{}, fmt.Errorf("não foi possível ler o pacote %s: %v", clean, err)
	}
	parsed, err := codec.ParseGlobalStrings(data)
	if err != nil {
		return TextFileSave{}, fmt.Errorf("pacote %s inválido: %v", clean, err)
	}
	globPath := s.dataPath(dir, "frontend/globstr.bcs")
	s.saveMu.Lock()
	defer s.saveMu.Unlock()
	if err := ensureGameClosed(); err != nil {
		return TextFileSave{}, err
	}
	current, err := os.ReadFile(globPath)
	if err != nil {
		return TextFileSave{}, fmt.Errorf("não foi possível reler globstr.bcs antes de gravar: %v", err)
	}
	backup, err := codec.WriteTextAtomic(globPath, codec.Sha256Hex(current), data, func(b []byte) error {
		_, err := codec.ParseGlobalStrings(b)
		return err
	})
	if err != nil {
		return TextFileSave{}, err
	}
	return TextFileSave{
		File:   "globstr.bcs",
		Backup: backup,
		SHA256: codec.Sha256Hex(data),
		Size:   len(data),
		Count:  parsed.Len(),
	}, nil
}

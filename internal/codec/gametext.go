package codec

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"os"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// TextEncodingName é a codificação usada pelo jogo nos textos internos.
const TextEncodingName = "windows-1252"

// cp1252High mapeia os bytes 0x80..0x9F do Windows-1252; 0 marca byte indefinido.
var cp1252High = [32]rune{
	'\u20ac', 0, '\u201a', '\u0192', '\u201e', '\u2026', '\u2020', '\u2021',
	'\u02c6', '\u2030', '\u0160', '\u2039', '\u0152', 0, '\u017d', 0,
	0, '\u2018', '\u2019', '\u201c', '\u201d', '\u2022', '\u2013', '\u2014',
	'\u02dc', '\u2122', '\u0161', '\u203a', '\u0153', 0, '\u017e', '\u0178',
}

var cp1252Encode = func() map[rune]byte {
	table := make(map[rune]byte, 256)
	for i := 0; i < 0x80; i++ {
		table[rune(i)] = byte(i)
	}
	for i := 0xa0; i <= 0xff; i++ {
		table[rune(i)] = byte(i)
	}
	for i, r := range cp1252High {
		if r != 0 {
			table[r] = byte(0x80 + i)
		}
	}
	return table
}()

// decodeWindows1252 converte bytes do jogo em texto, recusando os cinco bytes
// indefinidos do Windows-1252 (0x81, 0x8D, 0x8F, 0x90 e 0x9D), como o codec
// Python (“bytes.decode("cp1252")“).
func decodeWindows1252(data []byte) (string, error) {
	var out strings.Builder
	out.Grow(len(data))
	for _, b := range data {
		if b >= 0x80 && b < 0xa0 {
			r := cp1252High[b-0x80]
			if r == 0 {
				return "", dbErr("byte 0x%02X inválido em Windows-1252", b)
			}
			out.WriteRune(r)
			continue
		}
		out.WriteRune(rune(b))
	}
	return out.String(), nil
}

// encodeGameText valida e codifica um texto em Windows-1252. Rejeita NUL e
// caracteres fora do Windows-1252 (japonês, emoji etc.), como o jogo.
func encodeGameText(value, label string) ([]byte, error) {
	if strings.ContainsRune(value, '\x00') {
		return nil, dbErr("%s: o texto não pode conter o caractere NUL.", label)
	}
	out := make([]byte, 0, len(value))
	for _, r := range value {
		b, ok := cp1252Encode[r]
		if !ok {
			return nil, dbErr("%s: o caractere %q não existe no Windows-1252. "+
				"O jogo não armazena japonês/emoji nos textos internos; use caracteres latinos.", label, r)
		}
		out = append(out, b)
	}
	return out, nil
}

// GlobalString é uma entrada de globstr.bcs.
type GlobalString struct {
	Key  int    `json:"key"`
	Text string `json:"text"`
}

// GlobalStrings é a tabela de textos de frontend/globstr.bcs.
type GlobalStrings struct {
	Data    []byte
	Keys    []int
	Offsets []int
	Strings []string
	Tail    []byte

	byKey map[int]int
}

// ParseGlobalStrings lê globstr.bcs. Layout: uint32 count; count chaves
// uint32; count offsets uint32 para a área de strings; strings NUL-terminadas
// em Windows-1252.
func ParseGlobalStrings(data []byte) (*GlobalStrings, error) {
	if len(data) < 4 {
		return nil, dbErr("globstr.bcs muito curto.")
	}
	count := int(binary.LittleEndian.Uint32(data[0:4]))
	if count == 0 {
		return nil, dbErr("globstr.bcs não contém textos.")
	}
	if count > 1_000_000 {
		return nil, dbErr("globstr.bcs tem uma contagem suspeita (%d).", count)
	}
	tableEnd := 4 + count*8
	if tableEnd > len(data) {
		return nil, dbErr("Tabela de globstr.bcs maior que o arquivo.")
	}
	keys := make([]int, count)
	offsets := make([]int, count)
	seen := make(map[int]bool, count)
	for i := 0; i < count; i++ {
		key := int(binary.LittleEndian.Uint32(data[4+i*4:]))
		if seen[key] {
			return nil, dbErr("globstr.bcs contém IDs duplicados; layout não suportado.")
		}
		seen[key] = true
		keys[i] = key
		offsets[i] = int(binary.LittleEndian.Uint32(data[4+count*4+i*4:]))
	}
	stringsOut := make([]string, 0, count)
	lastEnd := tableEnd
	for i, offset := range offsets {
		if offset < tableEnd || offset >= len(data) {
			return nil, dbErr("Offset inválido no texto %d: %d.", keys[i], offset)
		}
		end := bytes.IndexByte(data[offset:], 0)
		if end < 0 {
			return nil, dbErr("Texto %d sem terminador NUL.", keys[i])
		}
		text, err := decodeWindows1252(data[offset : offset+end])
		if err != nil {
			return nil, dbErr("Texto %d contém um byte inválido em Windows-1252.", keys[i])
		}
		stringsOut = append(stringsOut, text)
		if offset+end+1 > lastEnd {
			lastEnd = offset + end + 1
		}
	}
	byKey := make(map[int]int, count)
	for i, key := range keys {
		byKey[key] = i
	}
	return &GlobalStrings{
		Data:    data,
		Keys:    keys,
		Offsets: offsets,
		Strings: stringsOut,
		Tail:    data[lastEnd:],
		byKey:   byKey,
	}, nil
}

// LoadGlobalStrings lê frontend/globstr.bcs do disco.
func LoadGlobalStrings(path string) (*GlobalStrings, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, dbErr("Não foi possível ler %s: %v", path, err)
	}
	return ParseGlobalStrings(data)
}

// Len devolve a quantidade de textos.
func (g *GlobalStrings) Len() int { return len(g.Keys) }

// Items devolve as entradas na ordem do arquivo.
func (g *GlobalStrings) Items() []GlobalString {
	out := make([]GlobalString, len(g.Keys))
	for i, key := range g.Keys {
		out[i] = GlobalString{Key: key, Text: g.Strings[i]}
	}
	return out
}

// TextFor devolve o texto de uma chave, se existir.
func (g *GlobalStrings) TextFor(key int) (string, bool) {
	pos, ok := g.byKey[key]
	if !ok {
		return "", false
	}
	return g.Strings[pos], true
}

// WithEdits devolve o arquivo completo com as edições, sem gravar em disco.
// Os offsets são recalculados e a cauda após a última string é preservada.
func (g *GlobalStrings) WithEdits(edits map[int]string) ([]byte, error) {
	if len(edits) == 0 {
		return g.Data, nil
	}
	values := append([]string(nil), g.Strings...)
	for key, value := range edits {
		pos, ok := g.byKey[key]
		if !ok {
			return nil, dbErr("ID de texto desconhecido: %d", key)
		}
		if values[pos] == value {
			continue
		}
		if _, err := encodeGameText(value, fmt.Sprintf("texto %d", key)); err != nil {
			return nil, err
		}
		values[pos] = value
	}
	changed := false
	for i := range values {
		if values[i] != g.Strings[i] {
			changed = true
			break
		}
	}
	if !changed {
		return g.Data, nil
	}

	encoded := make([][]byte, len(g.Keys))
	total := 0
	for i, value := range values {
		raw, err := encodeGameText(value, fmt.Sprintf("texto %d", g.Keys[i]))
		if err != nil {
			return nil, err
		}
		encoded[i] = raw
		total += len(raw) + 1
	}
	start := 4 + len(g.Keys)*8
	candidate := make([]byte, 0, start+total+len(g.Tail))
	candidate = binary.LittleEndian.AppendUint32(candidate, uint32(len(g.Keys)))
	for _, key := range g.Keys {
		candidate = binary.LittleEndian.AppendUint32(candidate, uint32(key))
	}
	offset := start
	for _, raw := range encoded {
		candidate = binary.LittleEndian.AppendUint32(candidate, uint32(offset))
		offset += len(raw) + 1
	}
	for _, raw := range encoded {
		candidate = append(candidate, raw...)
		candidate = append(candidate, 0)
	}
	candidate = append(candidate, g.Tail...)
	if _, err := ParseGlobalStrings(candidate); err != nil {
		return nil, err
	}
	return candidate, nil
}

// MusicTrack é uma música de audio/music.txt.
type MusicTrack struct {
	MID    int    `json:"mid"`
	Name   string `json:"name"`
	Artist string `json:"artist"`
	Album  string `json:"album"`
	Flags  string `json:"flags"`
}

// DittyEntry é um texto de walk-up/PA de audio/ditty.txt.
type DittyEntry struct {
	DID  int    `json:"did"`
	Text string `json:"text"`
}

type textFieldLine struct {
	line   int
	prefix string
	ending string
}

type textBlock struct {
	fields map[string]textFieldLine
	values map[string]string
}

var textFieldLineRE = regexp.MustCompile(`^(\s*([A-Za-z_][A-Za-z0-9_]*)\s*=\s*)(.*?)(\r?\n)?$`)

// splitLinesKeepEnds replica str.splitlines(keepends=True) para CR/LF.
func splitLinesKeepEnds(text string) []string {
	var lines []string
	start := 0
	for i := 0; i < len(text); i++ {
		switch text[i] {
		case '\n':
			lines = append(lines, text[start:i+1])
			start = i + 1
		case '\r':
			if i+1 < len(text) && text[i+1] == '\n' {
				i++
			}
			lines = append(lines, text[start:i+1])
			start = i + 1
		}
	}
	if start < len(text) {
		lines = append(lines, text[start:])
	}
	return lines
}

func parseTextBlocks(data []byte, kind string) ([]string, []textBlock, error) {
	text, err := decodeWindows1252(data)
	if err != nil {
		return nil, nil, dbErr("%s: arquivo não está em Windows-1252.", kind)
	}
	lines := splitLinesKeepEnds(text)
	var blocks []textBlock
	var current *textBlock
	for index, line := range lines {
		stripped := strings.TrimSpace(line)
		if stripped == "{" {
			if current != nil {
				return nil, nil, dbErr("%s: bloco aninhado na linha %d.", kind, index+1)
			}
			current = &textBlock{fields: map[string]textFieldLine{}, values: map[string]string{}}
			continue
		}
		if stripped == "}" {
			if current == nil {
				return nil, nil, dbErr("%s: '}' sem bloco na linha %d.", kind, index+1)
			}
			blocks = append(blocks, *current)
			current = nil
			continue
		}
		if current == nil {
			continue
		}
		match := textFieldLineRE.FindStringSubmatch(line)
		if match == nil {
			continue
		}
		key := match[2]
		value := strings.TrimSpace(match[3])
		current.fields[key] = textFieldLine{line: index, prefix: match[1], ending: match[4]}
		current.values[key] = value
	}
	if current != nil {
		return nil, nil, dbErr("%s: bloco não terminado.", kind)
	}
	if len(blocks) == 0 {
		return nil, nil, dbErr("%s: nenhum bloco encontrado.", kind)
	}
	first := ""
	for _, line := range lines {
		if trimmed := strings.TrimSpace(line); trimmed != "" {
			first = trimmed
			break
		}
	}
	declared, err := strconv.Atoi(strings.TrimSpace(first))
	if err != nil {
		return nil, nil, dbErr("%s: cabeçalho de contagem inválido.", kind)
	}
	if declared != len(blocks) {
		return nil, nil, dbErr("%s: cabeçalho declara %d blocos, mas há %d.", kind, declared, len(blocks))
	}
	return lines, blocks, nil
}

// MusicManifest é o editor conservador de audio/music.txt.
type MusicManifest struct {
	Data   []byte
	Lines  []string
	Blocks []textBlock
	Tracks []MusicTrack

	byMID map[int]int
}

// ParseMusicManifest lê music.txt (17 músicas no jogo original).
func ParseMusicManifest(data []byte) (*MusicManifest, error) {
	lines, blocks, err := parseTextBlocks(data, "music.txt")
	if err != nil {
		return nil, err
	}
	tracks := make([]MusicTrack, 0, len(blocks))
	seen := make(map[int]bool, len(blocks))
	for i, block := range blocks {
		midRaw, ok := block.values["mid"]
		if !ok {
			return nil, dbErr("music.txt: bloco %d incompleto.", i+1)
		}
		mid, err := strconv.Atoi(strings.TrimSpace(midRaw))
		if err != nil {
			return nil, dbErr("music.txt: bloco %d incompleto.", i+1)
		}
		name, okName := block.values["name"]
		artist, okArtist := block.values["artist"]
		if !okName || !okArtist {
			return nil, dbErr("music.txt: bloco %d incompleto.", i+1)
		}
		if seen[mid] {
			return nil, dbErr("music.txt contém IDs 'mid' duplicados.")
		}
		seen[mid] = true
		tracks = append(tracks, MusicTrack{
			MID:    mid,
			Name:   name,
			Artist: artist,
			Album:  block.values["album"],
			Flags:  block.values["flags"],
		})
	}
	byMID := make(map[int]int, len(tracks))
	for i, track := range tracks {
		byMID[track.MID] = i
	}
	return &MusicManifest{Data: data, Lines: lines, Blocks: blocks, Tracks: tracks, byMID: byMID}, nil
}

// LoadMusicManifest lê audio/music.txt do disco.
func LoadMusicManifest(path string) (*MusicManifest, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, dbErr("Não foi possível ler %s: %v", path, err)
	}
	return ParseMusicManifest(data)
}

// Lookup devolve mid -> "nome — artista".
func (m *MusicManifest) Lookup() map[int]string {
	out := make(map[int]string, len(m.Tracks))
	for _, track := range m.Tracks {
		if track.Artist != "" {
			out[track.MID] = track.Name + " — " + track.Artist
		} else {
			out[track.MID] = track.Name
		}
	}
	return out
}

// Render devolve music.txt com as edições (name/artist/album), preservando as
// demais linhas byte a byte.
func (m *MusicManifest) Render(edits map[int]map[string]string) ([]byte, error) {
	if len(edits) == 0 {
		return m.Data, nil
	}
	lines := append([]string(nil), m.Lines...)
	ids := make([]int, 0, len(edits))
	for mid := range edits {
		ids = append(ids, mid)
	}
	sort.Ints(ids)
	for _, mid := range ids {
		values := edits[mid]
		pos, ok := m.byMID[mid]
		if !ok {
			return nil, dbErr("music.txt: música %d não existe.", mid)
		}
		block := m.Blocks[pos]
		fields := make([]string, 0, len(values))
		for field := range values {
			fields = append(fields, field)
		}
		sort.Strings(fields)
		for _, field := range fields {
			value := values[field]
			if field != "name" && field != "artist" && field != "album" {
				return nil, dbErr("music.txt: campo não editável: %s", field)
			}
			line, ok := block.fields[field]
			if !ok {
				return nil, dbErr("music.txt: bloco %d não tem o campo %s.", mid, field)
			}
			if _, err := encodeGameText(value, fmt.Sprintf("music.txt %d.%s", mid, field)); err != nil {
				return nil, err
			}
			if strings.ContainsAny(value, "\r\n") {
				return nil, dbErr("music.txt %d.%s: não use quebra de linha.", mid, field)
			}
			lines[line.line] = line.prefix + value + line.ending
		}
	}
	candidate := []byte{}
	for _, line := range lines {
		raw, err := encodeGameText(line, "music.txt")
		if err != nil {
			return nil, err
		}
		candidate = append(candidate, raw...)
	}
	if _, err := ParseMusicManifest(candidate); err != nil {
		return nil, err
	}
	return candidate, nil
}

// DittyManifest é o editor conservador de audio/ditty.txt.
type DittyManifest struct {
	Data    []byte
	Lines   []string
	Blocks  []textBlock
	Entries []DittyEntry

	byDID map[int]int
}

// ParseDittyManifest lê ditty.txt (textos dos walk-ups/PA).
func ParseDittyManifest(data []byte) (*DittyManifest, error) {
	lines, blocks, err := parseTextBlocks(data, "ditty.txt")
	if err != nil {
		return nil, err
	}
	entries := make([]DittyEntry, 0, len(blocks))
	seen := make(map[int]bool, len(blocks))
	for i, block := range blocks {
		didRaw, ok := block.values["did"]
		if !ok {
			return nil, dbErr("ditty.txt: bloco %d incompleto.", i+1)
		}
		did, err := strconv.Atoi(strings.TrimSpace(didRaw))
		if err != nil {
			return nil, dbErr("ditty.txt: bloco %d incompleto.", i+1)
		}
		text, ok := block.values["text"]
		if !ok {
			return nil, dbErr("ditty.txt: bloco %d incompleto.", i+1)
		}
		if seen[did] {
			return nil, dbErr("ditty.txt contém IDs 'did' duplicados.")
		}
		seen[did] = true
		entries = append(entries, DittyEntry{DID: did, Text: text})
	}
	byDID := make(map[int]int, len(entries))
	for i, entry := range entries {
		byDID[entry.DID] = i
	}
	return &DittyManifest{Data: data, Lines: lines, Blocks: blocks, Entries: entries, byDID: byDID}, nil
}

// LoadDittyManifest lê audio/ditty.txt do disco.
func LoadDittyManifest(path string) (*DittyManifest, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, dbErr("Não foi possível ler %s: %v", path, err)
	}
	return ParseDittyManifest(data)
}

// Lookup devolve did -> texto.
func (d *DittyManifest) Lookup() map[int]string {
	out := make(map[int]string, len(d.Entries))
	for _, entry := range d.Entries {
		out[entry.DID] = entry.Text
	}
	return out
}

// Render devolve ditty.txt com os textos editados, preservando as demais linhas.
func (d *DittyManifest) Render(edits map[int]string) ([]byte, error) {
	if len(edits) == 0 {
		return d.Data, nil
	}
	lines := append([]string(nil), d.Lines...)
	ids := make([]int, 0, len(edits))
	for did := range edits {
		ids = append(ids, did)
	}
	sort.Ints(ids)
	for _, did := range ids {
		value := edits[did]
		pos, ok := d.byDID[did]
		if !ok {
			return nil, dbErr("ditty.txt: walk-up %d não existe.", did)
		}
		line, ok := d.Blocks[pos].fields["text"]
		if !ok {
			return nil, dbErr("ditty.txt: bloco %d não tem o campo text.", did)
		}
		if _, err := encodeGameText(value, fmt.Sprintf("ditty.txt %d.text", did)); err != nil {
			return nil, err
		}
		if strings.ContainsAny(value, "\r\n") {
			return nil, dbErr("ditty.txt %d.text: não use quebra de linha.", did)
		}
		lines[line.line] = line.prefix + value + line.ending
	}
	candidate := []byte{}
	for _, line := range lines {
		raw, err := encodeGameText(line, "ditty.txt")
		if err != nil {
			return nil, err
		}
		candidate = append(candidate, raw...)
	}
	if _, err := ParseDittyManifest(candidate); err != nil {
		return nil, err
	}
	return candidate, nil
}

// WriteTextAtomic grava um texto do jogo com backup verificado e troca
// atômica. O tamanho pode mudar (globstr.bcs recalcula offsets); o candidato é
// validado antes e o hash do original é conferido para não sobrescrever
// alterações mais recentes.
func WriteTextAtomic(source, expectedHash string, candidate []byte, validator func([]byte) error) (string, error) {
	backup, err := WriteFileAtomic(source, expectedHash, candidate, validator)
	if err != nil {
		return "", err
	}
	return backup, nil
}

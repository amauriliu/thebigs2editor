package codec

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// AudioBigMagic é a assinatura dos bancos .big de áudio (igual a BigMagic).
const AudioBigMagic = BigMagic

// XMASampleRate é a taxa usada pelos fluxos XMA do jogo (48 kHz).
const XMASampleRate = 48_000

// Os bancos abaixo guardam XMA bruto sem cabeçalho. O canal não vem no fluxo:
// o jogo usa a convenção dos pacotes conhecidos. A heurística é a mesma do
// editor Python (codec/audio.py).
var monoAudioArchives = map[string]bool{
	"announce.big": true,
	"annoname.big": true,
	"gasp.big":     true,
	"umpire.big":   true,
}

var stereoAudioArchives = map[string]bool{
	"music.big":    true,
	"ditties.big":  true,
	"pa.big":       true,
	"chants.big":   true,
	"chts_ra.big":  true,
	"crowd.big":    true,
	"crowd_sm.big": true,
	"envamb.big":   true,
	"streamfx.big": true,
}

// GuessAudioChannels devolve 1/2 para os pacotes conhecidos e 0 quando o
// arquivo não está na lista (o decodificador tenta estéreo e depois mono).
func GuessAudioChannels(path string) int {
	name := strings.ToLower(filepath.Base(path))
	if monoAudioArchives[name] {
		return 1
	}
	if stereoAudioArchives[name] {
		return 2
	}
	return 0
}

// WrapXMAWav monta um WAVE XMA1 temporário em volta de um fluxo XMA bruto.
// Esse cabeçalho serve apenas ao decodificador; o jogo continua recebendo o
// fluxo XMA sem RIFF.
func WrapXMAWav(raw []byte, channels, sampleRate int) ([]byte, error) {
	if len(raw) == 0 {
		return nil, dbErr("Fluxo XMA vazio.")
	}
	if bytes.HasPrefix(raw, []byte("RIFF")) {
		return raw, nil
	}
	if channels != 1 && channels != 2 {
		channels = 2
	}
	if sampleRate <= 0 {
		sampleRate = XMASampleRate
	}
	channelMask := uint16(0x3) // estéreo L+R
	if channels == 1 {
		channelMask = 0x4 // mono/centro
	}
	// Layout <HHHHHBBIIIIBBH> (32 bytes), idêntico ao Python.
	var fmtChunk bytes.Buffer
	writeLE := func(value any) { _ = binary.Write(&fmtChunk, binary.LittleEndian, value) }
	writeLE(uint16(0x0165))
	writeLE(uint16(16))
	writeLE(uint16(0))
	writeLE(uint16(0))
	writeLE(uint16(1))
	writeLE(uint8(0))
	writeLE(uint8(0))
	writeLE(uint32(0))
	writeLE(uint32(sampleRate))
	writeLE(uint32(0))
	writeLE(uint32(0))
	writeLE(uint8(0)) // subframe (campo B no struct XMAWAVEFORMAT)
	writeLE(uint8(channels))
	writeLE(channelMask)
	fmtBytes := fmtChunk.Bytes()
	if len(fmtBytes) != 32 {
		return nil, dbErr("Falha interna ao montar o cabeçalho XMA (%d bytes).", len(fmtBytes))
	}

	padded := len(raw) & 1
	riffSize := 4 + (8 + len(fmtBytes)) + (8 + len(raw)) + padded
	if uint64(riffSize) > uint64(^uint32(0)) {
		return nil, dbErr("Fluxo XMA grande demais para o cabeçalho WAV.")
	}
	out := make([]byte, 0, 8+riffSize)
	out = append(out, []byte("RIFF")...)
	var word [4]byte
	binary.LittleEndian.PutUint32(word[:], uint32(riffSize))
	out = append(out, word[:]...)
	out = append(out, []byte("WAVE")...)
	out = append(out, []byte("fmt ")...)
	binary.LittleEndian.PutUint32(word[:], uint32(len(fmtBytes)))
	out = append(out, word[:]...)
	out = append(out, fmtBytes...)
	out = append(out, []byte("data")...)
	binary.LittleEndian.PutUint32(word[:], uint32(len(raw)))
	out = append(out, word[:]...)
	out = append(out, raw...)
	if padded != 0 {
		out = append(out, 0)
	}
	return out, nil
}

// WavInfo lê sample rate e canais de um RIFF/WAVE comum sem depender de
// ffmpeg. Devolve 0, 0 quando o cabeçalho não é reconhecido.
func WavInfo(raw []byte) (sampleRate, channels int) {
	if len(raw) < 12 || string(raw[0:4]) != "RIFF" || string(raw[8:12]) != "WAVE" {
		return 0, 0
	}
	offset := 12
	for offset+8 <= len(raw) {
		chunkID := string(raw[offset : offset+4])
		size := int(binary.LittleEndian.Uint32(raw[offset+4 : offset+8]))
		if chunkID == "fmt " && offset+8+16 <= len(raw) {
			channels = int(binary.LittleEndian.Uint16(raw[offset+10 : offset+12]))
			sampleRate = int(binary.LittleEndian.Uint32(raw[offset+12 : offset+16]))
			return sampleRate, channels
		}
		offset += 8 + size + (size & 1)
	}
	return 0, 0
}

// wavChunks percorre os chunks RIFF/WAVE de forma segura. fn devolve true para
// interromper a varredura.
func wavChunks(raw []byte, fn func(id string, body []byte) bool) bool {
	if len(raw) < 12 || string(raw[0:4]) != "RIFF" || string(raw[8:12]) != "WAVE" {
		return false
	}
	offset := 12
	for offset+8 <= len(raw) {
		id := string(raw[offset : offset+4])
		size := int(binary.LittleEndian.Uint32(raw[offset+4 : offset+8]))
		bodyStart := offset + 8
		if size < 0 || bodyStart+size > len(raw) {
			return false
		}
		if fn(id, raw[bodyStart:bodyStart+size]) {
			return true
		}
		offset = bodyStart + size + (size & 1)
	}
	return false
}

// WavIsUsable confere se o decodificador produziu um WAV PCM com amostras
// reais (o equivalente a wave.open(...).getnframes() > 0 e sampwidth 1..4).
func WavIsUsable(path string) bool {
	raw, err := os.ReadFile(path)
	if err != nil || len(raw) < 12 {
		return false
	}
	var (
		format        uint16
		channels      uint16
		bitsPerSample uint16
		haveFmt       bool
		sampwidth     int
		dataSize      int
		haveData      bool
	)
	wavChunks(raw, func(id string, body []byte) bool {
		switch id {
		case "fmt ":
			if len(body) < 16 {
				return true
			}
			format = binary.LittleEndian.Uint16(body[0:2])
			channels = binary.LittleEndian.Uint16(body[2:4])
			bitsPerSample = binary.LittleEndian.Uint16(body[14:16])
			haveFmt = true
			if format == 0xFFFE && len(body) >= 18 {
				// WAVE_FORMAT_EXTENSIBLE: o subformato PCM fica em 24..26.
				if len(body) >= 26 {
					format = binary.LittleEndian.Uint16(body[24:26])
				}
			}
			sampwidth = (int(bitsPerSample) + 7) / 8
			return false
		case "data":
			dataSize = len(body)
			haveData = true
			return true
		}
		return false
	})
	if !haveFmt || !haveData || format != 1 || channels == 0 || sampwidth < 1 || sampwidth > 4 {
		return false
	}
	frames := dataSize / (int(channels) * sampwidth)
	return frames > 0
}

// AudioEntry é uma faixa dentro de um banco .big de áudio.
type AudioEntry struct {
	Name           string `json:"name"`
	NameOffset     int    `json:"name_offset"`
	CompressedSize int    `json:"compressed_size"`
	DataOffset     int    `json:"data_offset"`
	FileFormat     uint32 `json:"file_format"`
	Mips           uint32 `json:"mips"`
	SampleRate     int    `json:"sample_rate"`
	Channels       int    `json:"channels"`
	DurationMS     int    `json:"duration_ms"`
}

// IsXMA informa se o nome usa a extensão de fluxo do jogo.
func (e AudioEntry) IsXMA() bool {
	lower := strings.ToLower(e.Name)
	return strings.HasSuffix(lower, ".xma") || strings.HasSuffix(lower, ".sfx")
}

// AudioArchive é um banco .big de áudio carregado em memória.
type AudioArchive struct {
	Path            string
	Data            []byte
	Entries         []AudioEntry
	DefaultChannels int
	LastError       string

	byName map[string]int
}

func safeAudioSlice(data []byte, offset, size int) []byte {
	if offset < 0 || offset >= len(data) || size <= 0 {
		return nil
	}
	end := offset + size
	if end < offset || end > len(data) {
		end = len(data)
	}
	return data[offset:end]
}

// ParseAudioArchive interpreta o conteúdo de um .big de áudio. path serve
// apenas para a heurística de canais padrão (nome do pacote).
func ParseAudioArchive(path string, data []byte) (*AudioArchive, error) {
	if len(data) < 24 {
		return nil, dbErr("Arquivo de áudio muito curto.")
	}
	magic, _, _, count, _, _ := audioHeader(data)
	if magic != AudioBigMagic {
		return nil, dbErr("Assinatura BigFile inválida.")
	}
	if count > uint32((len(data)-24)/20) {
		return nil, dbErr("Tabela de entradas de áudio maior que o arquivo.")
	}
	defaultChannels := GuessAudioChannels(path)
	entries := make([]AudioEntry, 0, count)
	byName := make(map[string]int, count)
	for i := uint32(0); i < count; i++ {
		base := 24 + int(i)*20
		no := int(binary.LittleEndian.Uint32(data[base : base+4]))
		cs := int(binary.LittleEndian.Uint32(data[base+4 : base+8]))
		doff := int(binary.LittleEndian.Uint32(data[base+8 : base+12]))
		format := binary.LittleEndian.Uint32(data[base+12 : base+16])
		mips := binary.LittleEndian.Uint32(data[base+16 : base+20])
		if no < 0 || no >= len(data) {
			return nil, dbErr("Offset de nome inválido na entrada %d.", i)
		}
		end := bytes.IndexByte(data[no:], 0)
		if end < 0 {
			return nil, dbErr("Nome sem terminador na entrada %d.", i)
		}
		name := decodeASCIIReplace(data[no : no+end])
		raw := safeAudioSlice(data, doff, cs)
		sampleRate, channels := 0, 0
		if bytes.HasPrefix(raw, []byte("RIFF")) {
			sampleRate, channels = WavInfo(raw)
		} else {
			sampleRate, channels = XMASampleRate, defaultChannels
		}
		if _, dup := byName[name]; !dup {
			byName[name] = len(entries)
		}
		entries = append(entries, AudioEntry{
			Name:           name,
			NameOffset:     no,
			CompressedSize: cs,
			DataOffset:     doff,
			FileFormat:     format,
			Mips:           mips,
			SampleRate:     sampleRate,
			Channels:       channels,
			DurationMS:     0,
		})
	}
	return &AudioArchive{
		Path:            path,
		Data:            data,
		Entries:         entries,
		DefaultChannels: defaultChannels,
		byName:          byName,
	}, nil
}

func audioHeader(data []byte) (magic, dataStart, fileSize, count, headerSize, nameTable uint32) {
	magic = binary.LittleEndian.Uint32(data[0:4])
	dataStart = binary.LittleEndian.Uint32(data[4:8])
	fileSize = binary.LittleEndian.Uint32(data[8:12])
	count = binary.LittleEndian.Uint32(data[12:16])
	headerSize = binary.LittleEndian.Uint32(data[16:20])
	nameTable = binary.LittleEndian.Uint32(data[20:24])
	return
}

// LoadAudio lê um banco .big de áudio do disco.
func LoadAudio(path string) (*AudioArchive, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, dbErr("Não foi possível ler o arquivo de áudio: %v", err)
	}
	return ParseAudioArchive(path, data)
}

// Entry devolve a entrada pelo nome.
func (a *AudioArchive) Entry(name string) (AudioEntry, bool) {
	index, ok := a.byName[name]
	if !ok {
		return AudioEntry{}, false
	}
	return a.Entries[index], true
}

// GetRaw devolve os bytes exatos da entrada (XMA bruto ou RIFF pronto).
func (a *AudioArchive) GetRaw(name string) ([]byte, bool) {
	entry, ok := a.Entry(name)
	if !ok {
		return nil, false
	}
	return safeAudioSlice(a.Data, entry.DataOffset, entry.CompressedSize), true
}

// GetXMAData é o alias histórico do Python: o fluxo começa no byte 0.
func (a *AudioArchive) GetXMAData(name string) ([]byte, bool) {
	return a.GetRaw(name)
}

// BuildWithReplacements monta um novo .big substituindo faixas por XMA bruto.
// Entradas não substituídas preservam bytes, formato e mips originais.
func (a *AudioArchive) BuildWithReplacements(replacements map[string][]byte) ([]byte, error) {
	if len(a.Entries) == 0 {
		return nil, dbErr("Banco de áudio sem entradas.")
	}
	ordered := make([]ContainerEntry, 0, len(a.Entries)+len(replacements))
	existing := make(map[string]bool, len(a.Entries))
	for _, entry := range a.Entries {
		existing[entry.Name] = true
		raw, ok := replacements[entry.Name]
		if !ok {
			raw = safeAudioSlice(a.Data, entry.DataOffset, entry.CompressedSize)
		}
		ordered = append(ordered, ContainerEntry{
			Name:       entry.Name,
			Raw:        raw,
			FileFormat: entry.FileFormat,
			Mips:       entry.Mips,
		})
	}
	newNames := make([]string, 0, len(replacements))
	for name := range replacements {
		if !existing[name] {
			newNames = append(newNames, name)
		}
	}
	sort.Strings(newNames)
	for _, name := range newNames {
		ordered = append(ordered, ContainerEntry{
			Name:       name,
			Raw:        replacements[name],
			FileFormat: 4,
			Mips:       1,
		})
	}
	headerDataStart := int(binary.LittleEndian.Uint32(a.Data[4:8]))
	startAlignment, ok := InferStartAlignment(headerDataStart, a.Entries[0].DataOffset)
	if !ok {
		startAlignment = 0
	}
	offsetsSizes := make([][2]int, 0, len(a.Entries))
	for _, entry := range a.Entries {
		offsetsSizes = append(offsetsSizes, [2]int{entry.DataOffset, entry.CompressedSize})
	}
	alignment := InferContainerAlignment(offsetsSizes, startAlignment)
	return BuildContainer(AudioBigMagic, ordered, alignment, startAlignment)
}

// NamedProp é uma propriedade de um bloco de scenegraph/emitters.
type NamedProp struct {
	Key   string `json:"key"`
	Value string `json:"value"`
}

// NamedBlock é um bloco nomeado dos arquivos de cena/emitter.
type NamedBlock struct {
	Name  string      `json:"name"`
	Props []NamedProp `json:"props"`

	index map[string]int
}

// NamedBlocks preserva a ordem de inserção do dicionário Python, inclusive
// quando blocos/propriedades repetidos recebem sufixo ou têm o valor trocado.
type NamedBlocks struct {
	Blocks []NamedBlock `json:"blocks"`

	index map[string]int
}

// Len devolve a quantidade de blocos.
func (nb *NamedBlocks) Len() int {
	if nb == nil {
		return 0
	}
	return len(nb.Blocks)
}

// Get devolve um bloco pelo nome (com sufixo #2/#3 quando repetido).
func (nb *NamedBlocks) Get(name string) (NamedBlock, bool) {
	if nb == nil || nb.index == nil {
		return NamedBlock{}, false
	}
	index, ok := nb.index[name]
	if !ok {
		return NamedBlock{}, false
	}
	return nb.Blocks[index], true
}

func (nb *NamedBlocks) ensureIndex() {
	if nb.index == nil {
		nb.index = make(map[string]int, len(nb.Blocks))
		for i, block := range nb.Blocks {
			nb.index[block.Name] = i
		}
	}
}

func (nb *NamedBlocks) addBlock(name string) *NamedBlock {
	nb.ensureIndex()
	if index, ok := nb.index[name]; ok {
		return &nb.Blocks[index]
	}
	nb.Blocks = append(nb.Blocks, NamedBlock{Name: name, index: map[string]int{}})
	nb.index[name] = len(nb.Blocks) - 1
	return &nb.Blocks[len(nb.Blocks)-1]
}

func (b *NamedBlock) setProp(key, value string) {
	if b.index == nil {
		b.index = make(map[string]int, len(b.Props))
		for i, prop := range b.Props {
			b.index[prop.Key] = i
		}
	}
	if index, ok := b.index[key]; ok {
		b.Props[index].Value = value
		return
	}
	b.index[key] = len(b.Props)
	b.Props = append(b.Props, NamedProp{Key: key, Value: value})
}

// ParseNamedBlocks lê scenegraph.txt/emitters.txt no formato do jogo:
// cabeçalho do bloco numa linha, "{" na seguinte, blocos aninhados e
// propriedades "chave = valor". Blocos repetidos recebem sufixo #2, #3...
func ParseNamedBlocks(path string) (*NamedBlocks, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, dbErr("Não foi possível ler %s: %v", filepath.Base(path), err)
	}
	return ParseNamedBlocksData(data), nil
}

// ParseNamedBlocksData interpreta o conteúdo já lido (latin1/ISO-8859-1).
func ParseNamedBlocksData(data []byte) *NamedBlocks {
	text := decodeLatin1(data)
	blocks := &NamedBlocks{Blocks: []NamedBlock{}, index: map[string]int{}}
	stack := make([]string, 0, 16)
	seen := make(map[string]int)
	pending := ""
	for _, rawLine := range strings.Split(text, "\n") {
		line := strings.TrimSpace(strings.TrimSuffix(rawLine, "\r"))
		if line == "" || strings.HasPrefix(line, "//") {
			continue
		}
		if line == "{" || (strings.HasSuffix(line, "{") && !strings.Contains(line, "=")) {
			name := pending
			if line != "{" {
				name = strings.TrimSpace(line[:len(line)-1])
			}
			pending = ""
			if name == "" {
				continue
			}
			count := seen[name] + 1
			seen[name] = count
			key := name
			if count > 1 {
				key = fmt.Sprintf("%s #%d", name, count)
			}
			stack = append(stack, key)
			blocks.addBlock(key)
			continue
		}
		if line == "}" {
			if len(stack) > 0 {
				stack = stack[:len(stack)-1]
			}
			continue
		}
		if strings.Contains(line, "=") {
			if len(stack) > 0 {
				parts := strings.SplitN(line, "=", 2)
				key := strings.TrimSpace(parts[0])
				value := strings.TrimRight(strings.TrimSpace(parts[1]), ";")
				blocks.addBlock(stack[len(stack)-1]).setProp(key, value)
			}
			continue
		}
		pending = line
	}
	return blocks
}

// ParseScenegraph lê audio/scenegraph.txt.
func ParseScenegraph(path string) (*NamedBlocks, error) { return ParseNamedBlocks(path) }

// ParseEmitters lê audio/emitters.txt.
func ParseEmitters(path string) (*NamedBlocks, error) { return ParseNamedBlocks(path) }

// AudioReference é uma ocorrência de um som no mapeamento de eventos.
type AudioReference struct {
	Source   string `json:"source"`
	Object   string `json:"object"`
	Property string `json:"property"`
	Value    string `json:"value"`
}

// FindAudioReferences procura o termo (case-insensitive) nos valores das
// propriedades de scenegraph/emitters, preservando a ordem do arquivo.
func FindAudioReferences(scenegraph, emitters *NamedBlocks, term string) []AudioReference {
	query := strings.ToLower(term)
	out := []AudioReference{}
	collect := func(source string, blocks *NamedBlocks) {
		if blocks == nil {
			return
		}
		for _, block := range blocks.Blocks {
			for _, prop := range block.Props {
				if strings.Contains(strings.ToLower(prop.Value), query) {
					out = append(out, AudioReference{
						Source:   source,
						Object:   block.Name,
						Property: prop.Key,
						Value:    prop.Value,
					})
				}
			}
		}
	}
	collect("scenegraph", scenegraph)
	collect("emitters", emitters)
	return out
}

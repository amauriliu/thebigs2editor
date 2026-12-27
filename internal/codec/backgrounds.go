package codec

import (
	"bytes"
	"compress/zlib"
	"encoding/binary"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

var zlibSignatures = [][]byte{{0x78, 0x9c}, {0x78, 0x01}, {0x78, 0xda}}

func hasZlibSignature(raw []byte, at int) bool {
	if len(raw) < at+2 {
		return false
	}
	for _, sig := range zlibSignatures {
		if raw[at] == sig[0] && raw[at+1] == sig[1] {
			return true
		}
	}
	return false
}

func entryIsCompressed(raw []byte) bool {
	if len(raw) >= 6 && hasZlibSignature(raw, 4) {
		return true
	}
	return hasZlibSignature(raw, 0)
}

func zlibDecompress(data []byte) ([]byte, error) {
	reader, err := zlib.NewReader(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	out, err := io.ReadAll(reader)
	if err != nil {
		_ = reader.Close()
		return nil, err
	}
	if err := reader.Close(); err != nil {
		return nil, err
	}
	return out, nil
}

func zlibCompressLevel9(data []byte) ([]byte, error) {
	var buf bytes.Buffer
	w, err := zlib.NewWriterLevel(&buf, zlib.BestCompression)
	if err != nil {
		return nil, err
	}
	if _, err := w.Write(data); err != nil {
		_ = w.Close()
		return nil, err
	}
	if err := w.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// ReadArchiveHeader lê só o cabeçalho de um BigFile e devolve a contagem de
// entradas. ok é false se o arquivo não for um BigFile válido.
func ReadArchiveHeader(path string) (int, bool) {
	file, err := os.Open(path)
	if err != nil {
		return 0, false
	}
	defer file.Close()
	header := make([]byte, 24)
	n, err := io.ReadFull(file, header)
	if err != nil || n < 24 {
		return 0, false
	}
	magic := binary.LittleEndian.Uint32(header[0:])
	count := binary.LittleEndian.Uint32(header[12:])
	hs := binary.LittleEndian.Uint32(header[16:])
	nt := binary.LittleEndian.Uint32(header[20:])
	if magic != BigMagic || hs != 24 || count == 0 || count > 100000 {
		return 0, false
	}
	if nt != 24+count*20 {
		return 0, false
	}
	return int(count), true
}

// ArchiveSummary descreve um BigFile encontrado por ScanTextureArchives.
type ArchiveSummary struct {
	Rel     string `json:"rel"`
	Size    int64  `json:"size"`
	Entries int    `json:"entries"`
}

func asciiReplace(raw []byte) string {
	var builder strings.Builder
	builder.Grow(len(raw))
	for _, b := range raw {
		if b < 0x80 {
			builder.WriteByte(b)
		} else {
			builder.WriteRune('\uFFFD')
		}
	}
	return builder.String()
}

// ScanTextureArchives monta o catálogo lazy de BigFiles sob root.
func ScanTextureArchives(root string) ([]ArchiveSummary, error) {
	base, err := filepath.Abs(root)
	if err != nil {
		return nil, dbErr("Não foi possível ler o diretório: %v", err)
	}
	found := make([]ArchiveSummary, 0)
	err = filepath.WalkDir(base, func(path string, d os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return nil
		}
		if d.IsDir() {
			return nil
		}
		lower := strings.ToLower(d.Name())
		if !strings.HasSuffix(lower, ".big") && !strings.HasSuffix(lower, ".tex") {
			return nil
		}
		count, ok := ReadArchiveHeader(path)
		if !ok {
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return nil
		}
		rel, err := filepath.Rel(base, path)
		if err != nil {
			return nil
		}
		found = append(found, ArchiveSummary{
			Rel:     strings.ReplaceAll(rel, "\\", "/"),
			Size:    info.Size(),
			Entries: count,
		})
		return nil
	})
	if err != nil {
		return nil, dbErr("Não foi possível ler o diretório: %v", err)
	}
	sort.Slice(found, func(i, j int) bool { return found[i].Rel < found[j].Rel })
	return found, nil
}

// ReadArchiveEntryNames lê apenas o cabeçalho, o diretório e a tabela de nomes.
func ReadArchiveEntryNames(path string) ([]string, bool) {
	file, err := os.Open(path)
	if err != nil {
		return nil, false
	}
	defer file.Close()
	header := make([]byte, 24)
	if _, err := io.ReadFull(file, header); err != nil {
		return nil, false
	}
	magic := binary.LittleEndian.Uint32(header[0:])
	count := binary.LittleEndian.Uint32(header[12:])
	hs := binary.LittleEndian.Uint32(header[16:])
	nt := binary.LittleEndian.Uint32(header[20:])
	if magic != BigMagic || hs != 24 || count == 0 || count > 100000 {
		return nil, false
	}
	if nt != 24+count*20 {
		return nil, false
	}
	dire := make([]byte, int(count)*20)
	if _, err := io.ReadFull(file, dire); err != nil {
		return nil, false
	}
	nameOffs := make([]uint32, count)
	dataOffs := make([]uint32, count)
	for i := 0; i < int(count); i++ {
		row := dire[i*20 : (i+1)*20]
		nameOffs[i] = binary.LittleEndian.Uint32(row[0:])
		dataOffs[i] = binary.LittleEndian.Uint32(row[8:])
	}
	namesStart := nt
	for _, off := range nameOffs {
		if off < namesStart {
			namesStart = off
		}
	}
	namesEnd := dataOffs[0]
	for _, off := range dataOffs {
		if off < namesEnd {
			namesEnd = off
		}
	}
	if namesEnd <= namesStart {
		return nil, false
	}
	if _, err := file.Seek(int64(namesStart), io.SeekStart); err != nil {
		return nil, false
	}
	buf := make([]byte, int(namesEnd-namesStart))
	n, _ := io.ReadFull(file, buf)
	buf = buf[:n]
	names := make([]string, 0, count)
	for _, off := range nameOffs {
		relOff := int64(off) - int64(namesStart)
		if relOff >= 0 && relOff < int64(len(buf)) {
			end := bytes.IndexByte(buf[relOff:], 0)
			if end >= 0 {
				names = append(names, asciiReplace(buf[relOff:relOff+int64(end)]))
				continue
			}
		}
		if _, err := file.Seek(int64(off), io.SeekStart); err != nil {
			return nil, false
		}
		chunk := make([]byte, 256)
		cn, _ := file.Read(chunk)
		chunk = chunk[:cn]
		if z := bytes.IndexByte(chunk, 0); z >= 0 {
			names = append(names, asciiReplace(chunk[:z]))
		} else {
			names = append(names, asciiReplace(chunk))
		}
	}
	return names, true
}

// BGEntry é uma entrada do diretório de um BigFile.
type BGEntry struct {
	Name           string `json:"name"`
	NameOffset     int    `json:"name_offset"`
	DataOffset     int    `json:"data_offset"`
	CompressedSize int    `json:"compressed_size"`
	FileFormat     uint32 `json:"file_format"`
	Mips           uint32 `json:"mips"`
	IsCompressed   bool   `json:"is_compressed"`
}

// BackgroundArchive é um BigFile de texturas (.big/.tex).
type BackgroundArchive struct {
	Path         string
	Data         []byte
	Entries      []BGEntry
	IsCompressed bool
	byName       map[string]*BGEntry
}

// LoadBackground carrega um BigFile do disco.
func LoadBackground(path string) (*BackgroundArchive, error) {
	data, err := ReadFile(path)
	if err != nil {
		return nil, err
	}
	return BackgroundArchiveFromBytes(path, data)
}

// BackgroundArchiveFromBytes interpreta um BigFile já montado em memória.
func BackgroundArchiveFromBytes(path string, data []byte) (*BackgroundArchive, error) {
	if len(data) < 24 {
		return nil, dbErr("Arquivo de background muito curto")
	}
	magic := binary.LittleEndian.Uint32(data[0:])
	if magic != BigMagic {
		return nil, dbErr("Assinatura BigFile inválida")
	}
	count := int(binary.LittleEndian.Uint32(data[12:]))
	entries := make([]BGEntry, 0, count)
	anyCompressed := false
	for i := 0; i < count; i++ {
		rowStart := 24 + i*20
		if rowStart+20 > len(data) {
			return nil, dbErr("Diretório truncado na entrada %d", i)
		}
		row := data[rowStart : rowStart+20]
		no := int(binary.LittleEndian.Uint32(row[0:]))
		cs := int(binary.LittleEndian.Uint32(row[4:]))
		doff := int(binary.LittleEndian.Uint32(row[8:]))
		fmtCode := binary.LittleEndian.Uint32(row[12:])
		mips := binary.LittleEndian.Uint32(row[16:])
		if no >= len(data) || no < 0 {
			return nil, dbErr("Offset de nome inválido na entrada %d", i)
		}
		end := bytes.IndexByte(data[no:], 0)
		if end < 0 {
			return nil, dbErr("Nome sem terminador na entrada %d", i)
		}
		name := asciiReplace(data[no : no+end])
		raw := sliceClamp(data, doff, doff+cs)
		compressed := entryIsCompressed(raw)
		if compressed {
			anyCompressed = true
		}
		entries = append(entries, BGEntry{
			Name:           name,
			NameOffset:     no,
			DataOffset:     doff,
			CompressedSize: cs,
			FileFormat:     fmtCode,
			Mips:           mips,
			IsCompressed:   compressed,
		})
	}
	archive := &BackgroundArchive{
		Path:         path,
		Data:         data,
		Entries:      entries,
		IsCompressed: anyCompressed,
		byName:       make(map[string]*BGEntry, len(entries)),
	}
	for i := range archive.Entries {
		entry := &archive.Entries[i]
		if _, exists := archive.byName[entry.Name]; !exists {
			archive.byName[entry.Name] = entry
		}
	}
	return archive, nil
}

func sliceClamp(data []byte, start, end int) []byte {
	if start < 0 {
		start = 0
	}
	if start > len(data) {
		start = len(data)
	}
	if end < start {
		end = start
	}
	if end > len(data) {
		end = len(data)
	}
	return data[start:end]
}

// EntryNames devolve os nomes das entradas na ordem do diretório.
func (a *BackgroundArchive) EntryNames() []string {
	names := make([]string, len(a.Entries))
	for i, entry := range a.Entries {
		names[i] = entry.Name
	}
	return names
}

// Entry procura uma entrada pelo nome.
func (a *BackgroundArchive) Entry(name string) (*BGEntry, bool) {
	entry, ok := a.byName[name]
	return entry, ok
}

// GetTexture devolve o BCT descomprimido (cabeçalho + dados).
func (a *BackgroundArchive) GetTexture(name string) ([]byte, error) {
	entry, ok := a.byName[name]
	if !ok {
		return nil, dbErr("Textura inexistente: %s", name)
	}
	raw := sliceClamp(a.Data, entry.DataOffset, entry.DataOffset+entry.CompressedSize)
	if entry.IsCompressed {
		if hasZlibSignature(raw, 0) {
			tex, err := zlibDecompress(raw)
			if err != nil {
				return nil, dbErr("Falha ao descomprimir %s: %v", name, err)
			}
			return tex, nil
		}
		if len(raw) < 6 {
			return nil, dbErr("Textura comprimida truncada: %s", name)
		}
		usize := int(binary.BigEndian.Uint32(raw[0:4]))
		tex, err := zlibDecompress(raw[4:])
		if err != nil {
			return nil, dbErr("Falha ao descomprimir %s: %v", name, err)
		}
		if len(tex) != usize {
			return nil, dbErr("Tamanho descomprimido diverge em %s", name)
		}
		return tex, nil
	}
	return raw, nil
}

// TextureInfo devolve formato e dimensões sem descomprimir a textura inteira.
func (a *BackgroundArchive) TextureInfo(name string) (width, height, format int, err error) {
	entry, ok := a.byName[name]
	if !ok {
		return 0, 0, 0, dbErr("Textura inexistente: %s", name)
	}
	raw := sliceClamp(a.Data, entry.DataOffset, entry.DataOffset+entry.CompressedSize)
	var head []byte
	if entry.IsCompressed {
		stream := raw
		if !hasZlibSignature(raw, 0) {
			if len(raw) < 4 {
				return 0, 0, 0, dbErr("Cabeçalho de textura truncado: %s", name)
			}
			stream = raw[4:]
		}
		reader, zerr := zlib.NewReader(bytes.NewReader(stream))
		if zerr != nil {
			return 0, 0, 0, dbErr("Cabeçalho de textura truncado: %s", name)
		}
		buf := make([]byte, 8)
		n, _ := io.ReadFull(reader, buf)
		_ = reader.Close()
		if n < 8 {
			return 0, 0, 0, dbErr("Cabeçalho de textura truncado: %s", name)
		}
		head = buf
	} else {
		if len(raw) < 8 {
			return 0, 0, 0, dbErr("Cabeçalho de textura truncado: %s", name)
		}
		head = raw[:8]
	}
	format = int(head[3])
	width = int(binary.BigEndian.Uint16(head[4:6]))
	height = int(binary.BigEndian.Uint16(head[6:8]))
	if !(width > 0 && width <= 8192 && height > 0 && height <= 8192) {
		return 0, 0, 0, dbErr("Cabeçalho BCT inválido em %s: %dx%d", name, width, height)
	}
	return width, height, format, nil
}

// IsTextureEntry diz se a entrada é uma textura BCT que o editor decodifica.
func (a *BackgroundArchive) IsTextureEntry(name string) bool {
	width, height, format, err := a.TextureInfo(name)
	if err != nil {
		return false
	}
	if format != 0 && format != 2 && format != 6 {
		return false
	}
	if width < 4 || height < 4 {
		return false
	}
	tex, err := a.GetTexture(name)
	if err != nil || len(tex) < BCTHeader {
		return false
	}
	data := tex[BCTHeader:]
	gpuFmt := int(tex[8])
	if format == 2 && gpuFmt == 0x1B {
		return len(data) >= (width/4)*(height/4)*16
	}
	if format == 2 && gpuFmt == 0x1C {
		min := (width * height) / 2
		if alt := (width / 4) * (height / 4) * 8; alt > min {
			min = alt
		}
		return len(data) >= min
	}
	return textureLayout(width, height, format, gpuFmt, len(data), int(tex[11])) != nil
}

// textureLayoutInfo é o resultado de textureLayout.
type textureLayoutInfo struct {
	Kind         string
	Width        int
	Height       int
	PitchUnits   int
	AlignedUnits int
	Span         int
}

func align32(value int) int { return (value + 31) &^ 31 }

func textureLayout(width, height, format, gpuFmt, payloadLen int, formatHint int) *textureLayoutInfo {
	if width < 4 || height < 4 {
		return nil
	}
	if format == 0x00 {
		if payloadLen == width*height*4 {
			return &textureLayoutInfo{"argb_linear", width, height, width, height, payloadLen}
		}
		return nil
	}
	if format != 0x02 && format != 0x06 {
		return nil
	}
	if format == 0x02 && (gpuFmt == 0x1B || gpuFmt == 0x1C) {
		return nil
	}
	argbPitch := align32(width)
	argbRows := align32(height)
	argbSpan := argbPitch * argbRows * 4
	hint := formatHint
	if hint != 0x20 && hint != 0x08 && hint != 0x04 {
		hint = -1
	}
	argb := func() *textureLayoutInfo {
		if payloadLen >= argbSpan {
			return &textureLayoutInfo{"argb_tiled", width, height, argbPitch, argbRows, argbSpan}
		}
		return nil
	}
	if hint == 0x20 {
		return argb()
	}
	if hint == 0x08 || hint == 0x04 {
		if width%4 != 0 || height%4 != 0 {
			return nil
		}
		blockLog2 := 3
		if hint == 0x08 {
			blockLog2 = 4
		}
		blockSize := 1 << blockLog2
		blocksX := width / 4
		blocksY := height / 4
		pitch := align32(blocksX)
		rows := align32(blocksY)
		span := pitch * rows * blockSize
		if payloadLen < span {
			return nil
		}
		kind := "dxt1_tiled"
		if blockLog2 == 4 {
			kind = "bc3_tiled"
		}
		return &textureLayoutInfo{kind, width, height, pitch, rows, span}
	}
	if width%4 != 0 || height%4 != 0 {
		return argb()
	}
	blocksX := width / 4
	blocksY := height / 4
	blockLog2 := 3
	if format == 0x06 {
		blockLog2 = 4
	}
	blockSize := 1 << blockLog2
	pitch := align32(blocksX)
	rows := align32(blocksY)
	bcSpan := pitch * rows * blockSize
	if payloadLen >= argbSpan && !(payloadLen == bcSpan || payloadLen == 2*bcSpan) {
		return argb()
	}
	if payloadLen >= bcSpan {
		kind := "dxt1_tiled"
		if format == 0x06 {
			kind = "bc3_tiled"
		}
		return &textureLayoutInfo{kind, width, height, pitch, rows, bcSpan}
	}
	return argb()
}

// RGBAAlphaMode classifica o canal alfa de uma textura decodificada.
func RGBAAlphaMode(rgba []byte) string {
	if len(rgba) == 0 || len(rgba)%4 != 0 {
		return "alpha"
	}
	hasAlpha, allFull := false, true
	for i := 3; i < len(rgba); i += 4 {
		a := rgba[i]
		if a != 0 {
			hasAlpha = true
		}
		if a != 255 {
			allFull = false
		}
	}
	if !hasAlpha {
		return "unused"
	}
	if allFull {
		return "opaque"
	}
	return "alpha"
}

// RGBAForDisplay devolve cópia visível (alfa não usado vira opaco 255).
func RGBAForDisplay(rgba []byte) []byte {
	if RGBAAlphaMode(rgba) != "unused" {
		return rgba
	}
	out := make([]byte, len(rgba))
	copy(out, rgba)
	for i := 3; i < len(out); i += 4 {
		out[i] = 0xFF
	}
	return out
}

// RGBAForStorage ajusta o alfa do RGBA novo à convenção da textura original.
func RGBAForStorage(rgba, original []byte) []byte {
	if len(rgba) == 0 || len(rgba)%4 != 0 {
		return rgba
	}
	mode := RGBAAlphaMode(original)
	if mode == "unused" {
		anyAlpha := false
		for i := 3; i < len(rgba); i += 4 {
			if rgba[i] != 0 {
				anyAlpha = true
				break
			}
		}
		if !anyAlpha {
			return rgba
		}
		out := make([]byte, len(rgba))
		copy(out, rgba)
		for i := 3; i < len(out); i += 4 {
			out[i] = 0
		}
		return out
	}
	if mode == "opaque" {
		allFull := true
		for i := 3; i < len(rgba); i += 4 {
			if rgba[i] != 255 {
				allFull = false
				break
			}
		}
		if allFull {
			return rgba
		}
		out := make([]byte, len(rgba))
		copy(out, rgba)
		for i := 3; i < len(out); i += 4 {
			out[i] = 0xFF
		}
		return out
	}
	return rgba
}

// DecodeTexture decodifica BCT/DXT1/RGBX para RGBA.
func (a *BackgroundArchive) DecodeTexture(name string) ([]byte, int, int, error) {
	tex, err := a.GetTexture(name)
	if err != nil {
		return nil, 0, 0, err
	}
	if len(tex) < BCTHeader+8 {
		return nil, 0, 0, dbErr("Textura BCT truncada: %s", name)
	}
	format := int(tex[3])
	width := int(binary.BigEndian.Uint16(tex[4:6]))
	height := int(binary.BigEndian.Uint16(tex[6:8]))
	if !(width > 0 && width <= 8192 && height > 0 && height <= 8192) {
		return nil, 0, 0, dbErr("Cabeçalho BCT inválido em %s: %dx%d", name, width, height)
	}
	data := tex[BCTHeader:]
	gpuFmt := int(tex[8])
	if format == 0x02 && gpuFmt == 0x1B {
		rgba, ok := DecodeBC5Level(data, width, height)
		if !ok {
			return nil, 0, 0, dbErr("Dados BC5/DXN truncados em %s", name)
		}
		return rgba, width, height, nil
	}
	if format == 0x02 && gpuFmt == 0x1C {
		rgba, ok := DecodeCTX1Level(data, width, height)
		if !ok {
			return nil, 0, 0, dbErr("Dados CTX1 truncados em %s", name)
		}
		return rgba, width, height, nil
	}
	layout := textureLayout(width, height, format, gpuFmt, len(data), int(tex[11]))
	if layout == nil {
		return nil, 0, 0, dbErr("Formato de textura não suportado em %s (formato=%d, %dx%d, %s bytes)",
			name, format, width, height, commaInt(len(data)))
	}
	switch layout.Kind {
	case "argb_linear":
		rgba, err := decodeARGB(data, width, height)
		return rgba, width, height, err
	case "argb_tiled":
		rgba, err := decodeARGBTiled(data, width, height)
		return rgba, width, height, err
	case "bc3_tiled":
		rgba, err := decodeBlocksTiled(data, width, height, 4, true)
		return rgba, width, height, err
	default:
		rgba, err := decodeBlocksTiled(data, width, height, 3, false)
		return rgba, width, height, err
	}
}

// decodeBC1Block decodifica um bloco DXT1/BC1 de 8 bytes em 16 pixels RGBA.
func decodeBC1Block(block []byte, bc3Alpha bool) [16][4]uint8 {
	var out [16][4]uint8
	c0 := int(binary.LittleEndian.Uint16(block[0:]))
	c1 := int(binary.LittleEndian.Uint16(block[2:]))
	idxU32 := binary.LittleEndian.Uint32(block[4:])
	r0 := ((c0 >> 11) & 0x1F) * 255 / 31
	g0 := ((c0 >> 5) & 0x3F) * 255 / 63
	b0 := (c0 & 0x1F) * 255 / 31
	r1 := ((c1 >> 11) & 0x1F) * 255 / 31
	g1 := ((c1 >> 5) & 0x3F) * 255 / 63
	b1 := (c1 & 0x1F) * 255 / 31
	var pal [4][4]uint8
	pal[0] = [4]uint8{uint8(r0), uint8(g0), uint8(b0), 255}
	pal[1] = [4]uint8{uint8(r1), uint8(g1), uint8(b1), 255}
	if c0 > c1 {
		pal[2] = [4]uint8{uint8((2*r0 + r1) / 3), uint8((2*g0 + g1) / 3), uint8((2*b0 + b1) / 3), 255}
		pal[3] = [4]uint8{uint8((r0 + 2*r1) / 3), uint8((g0 + 2*g1) / 3), uint8((b0 + 2*b1) / 3), 255}
	} else {
		pal[2] = [4]uint8{uint8((r0 + r1) / 2), uint8((g0 + g1) / 2), uint8((b0 + b1) / 2), 255}
		alpha3 := uint8(0)
		if bc3Alpha {
			alpha3 = 255
		}
		pal[3] = [4]uint8{0, 0, 0, alpha3}
	}
	for i := 0; i < 16; i++ {
		out[i] = pal[(idxU32>>(2*i))&3]
	}
	return out
}

func decodeBlocksTiled(data []byte, width, height, blockLog2 int, bc3 bool) ([]byte, error) {
	blocksX := width / 4
	blocksY := height / 4
	blockSize := 1 << blockLog2
	pitch := align32(blocksX)
	rows := align32(blocksY)
	span := pitch * rows * blockSize
	if len(data) < span {
		return nil, dbErr("Dados BC truncados (swizzle alinhado)")
	}
	out := make([]byte, width*height*4)
	for by := 0; by < blocksY; by++ {
		for bx := 0; bx < blocksX; bx++ {
			off := TiledOffset(bx, by, pitch, blockLog2)
			swapped := make([]byte, blockSize)
			copy(swapped, data[off:off+blockSize])
			for i := 0; i+1 < len(swapped); i += 2 {
				swapped[i], swapped[i+1] = swapped[i+1], swapped[i]
			}
			var pixels [16][4]uint8
			if bc3 {
				pixels = decodeBC1Block(swapped[8:16], true)
				alphas := decodeBC4Block(swapped[0:8])
				for i := 0; i < 16; i++ {
					pixels[i][3] = alphas[i]
				}
			} else {
				pixels = decodeBC1Block(swapped[0:8], false)
			}
			for py := 0; py < 4; py++ {
				for px := 0; px < 4; px++ {
					dest := ((by*4+py)*width + bx*4 + px) * 4
					pixel := pixels[py*4+px]
					copy(out[dest:dest+4], pixel[:])
				}
			}
		}
	}
	return out, nil
}

func decodeARGB(data []byte, width, height int) ([]byte, error) {
	pixels := width * height
	if len(data) < pixels*4 {
		return nil, dbErr("Dados ARGB truncados")
	}
	out := make([]byte, pixels*4)
	for i := 0; i < pixels; i++ {
		src := i * 4
		dst := i * 4
		// ARGB (A,R,G,B) -> RGBA
		out[dst] = data[src+1]
		out[dst+1] = data[src+2]
		out[dst+2] = data[src+3]
		out[dst+3] = data[src+0]
	}
	return out, nil
}

func encodeARGB(rgba []byte, width, height int) ([]byte, error) {
	pixels := width * height
	if len(rgba) != pixels*4 {
		return nil, dbErr("RGBA com %s bytes; esperado %s.",
			commaInt(len(rgba)), commaInt(pixels*4))
	}
	out := make([]byte, pixels*4)
	for i := 0; i < pixels; i++ {
		src := i * 4
		dst := i * 4
		// RGBA -> ARGB
		out[dst] = rgba[src+3]
		out[dst+1] = rgba[src+0]
		out[dst+2] = rgba[src+1]
		out[dst+3] = rgba[src+2]
	}
	return out, nil
}

func decodeARGBTiled(data []byte, width, height int) ([]byte, error) {
	pitch := align32(width)
	rows := align32(height)
	span := pitch * rows * 4
	if len(data) < span {
		return nil, dbErr("Dados ARGB tiled truncados")
	}
	out := make([]byte, width*height*4)
	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			off := TiledOffset(x, y, pitch, 2)
			dst := (y*width + x) * 4
			out[dst] = data[off+1]
			out[dst+1] = data[off+2]
			out[dst+2] = data[off+3]
			out[dst+3] = data[off+0]
		}
	}
	return out, nil
}

func encodeARGBTiled(rgba []byte, width, height int, oldPayload []byte) ([]byte, error) {
	if len(rgba) != width*height*4 {
		return nil, dbErr("RGBA com %s bytes; esperado %s.",
			commaInt(len(rgba)), commaInt(width*height*4))
	}
	pitch := align32(width)
	rows := align32(height)
	span := pitch * rows * 4
	tiled := make([]byte, span)
	if len(oldPayload) > 0 {
		keep := len(oldPayload)
		if keep > span {
			keep = span
		}
		copy(tiled, oldPayload[:keep])
	}
	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			src := (y*width + x) * 4
			off := TiledOffset(x, y, pitch, 2)
			tiled[off] = rgba[src+3]
			tiled[off+1] = rgba[src+0]
			tiled[off+2] = rgba[src+1]
			tiled[off+3] = rgba[src+2]
		}
	}
	return tiled, nil
}

func scatterBlocksTiled(blocks []byte, width, height, blockLog2 int, oldPayload []byte) ([]byte, error) {
	blocksX := width / 4
	blocksY := height / 4
	blockSize := 1 << blockLog2
	pitch := align32(blocksX)
	rows := align32(blocksY)
	span := pitch * rows * blockSize
	tiled := make([]byte, span)
	if len(oldPayload) > 0 {
		keep := len(oldPayload)
		if keep > span {
			keep = span
		}
		copy(tiled, oldPayload[:keep])
	}
	swapped, err := Swap16(blocks)
	if err != nil {
		return nil, err
	}
	for by := 0; by < blocksY; by++ {
		for bx := 0; bx < blocksX; bx++ {
			src := (by*blocksX + bx) * blockSize
			dst := TiledOffset(bx, by, pitch, blockLog2)
			copy(tiled[dst:dst+blockSize], swapped[src:src+blockSize])
		}
	}
	return tiled, nil
}

func (a *BackgroundArchive) encodeBC3Tiled(rgba []byte, width, height int, oldPayload []byte) ([]byte, error) {
	blocksX := width / 4
	blocksY := height / 4
	if len(rgba) != width*height*4 {
		return nil, dbErr("RGBA com %s bytes; esperado %s.",
			commaInt(len(rgba)), commaInt(width*height*4))
	}
	linear := make([]byte, blocksX*blocksY*16)
	pixels := make([][4]uint8, 16)
	for by := 0; by < blocksY; by++ {
		for bx := 0; bx < blocksX; bx++ {
			idx := 0
			for py := 0; py < 4; py++ {
				for px := 0; px < 4; px++ {
					off := ((by*4+py)*width + bx*4 + px) * 4
					pixels[idx] = [4]uint8{rgba[off], rgba[off+1], rgba[off+2], rgba[off+3]}
					idx++
				}
			}
			block, err := EncodeBC3Block(pixels)
			if err != nil {
				return nil, err
			}
			dst := (by*blocksX + bx) * 16
			copy(linear[dst:dst+16], block)
		}
	}
	return scatterBlocksTiled(linear, width, height, 4, oldPayload)
}

func (a *BackgroundArchive) encodeDXT1Tiled(rgba []byte, width, height int, oldPayload []byte) ([]byte, error) {
	blocksX := width / 4
	blocksY := height / 4
	if len(rgba) != width*height*4 {
		return nil, dbErr("RGBA com %s bytes; esperado %s.",
			commaInt(len(rgba)), commaInt(width*height*4))
	}
	linear := make([]byte, blocksX*blocksY*8)
	pixels := make([][3]int, 16)
	for by := 0; by < blocksY; by++ {
		for bx := 0; bx < blocksX; bx++ {
			idx := 0
			for py := 0; py < 4; py++ {
				for px := 0; px < 4; px++ {
					off := ((by*4+py)*width + bx*4 + px) * 4
					pixels[idx] = [3]int{int(rgba[off]), int(rgba[off+1]), int(rgba[off+2])}
					idx++
				}
			}
			maxR, maxG, maxB := pixels[0][0], pixels[0][1], pixels[0][2]
			minR, minG, minB := pixels[0][0], pixels[0][1], pixels[0][2]
			for i := 1; i < 16; i++ {
				p := pixels[i]
				if p[0] > maxR {
					maxR = p[0]
				}
				if p[1] > maxG {
					maxG = p[1]
				}
				if p[2] > maxB {
					maxB = p[2]
				}
				if p[0] < minR {
					minR = p[0]
				}
				if p[1] < minG {
					minG = p[1]
				}
				if p[2] < minB {
					minB = p[2]
				}
			}
			c0 := int(pack565(maxR, maxG, maxB))
			c1 := int(pack565(minR, minG, minB))
			if c0 < c1 {
				c0, c1 = c1, c0
			}
			if c0 == c1 {
				if c1 > 0 {
					c1--
				}
			}
			r0 := ((c0 >> 11) & 31) * 255 / 31
			g0 := ((c0 >> 5) & 63) * 255 / 63
			b0 := (c0 & 31) * 255 / 31
			r1 := ((c1 >> 11) & 31) * 255 / 31
			g1 := ((c1 >> 5) & 63) * 255 / 63
			b1 := (c1 & 31) * 255 / 31
			bits := uint32(0)
			for i, p := range pixels {
				score0 := sq(p[0]-r0) + sq(p[1]-g0) + sq(p[2]-b0)
				score1 := sq(p[0]-r1) + sq(p[1]-g1) + sq(p[2]-b1)
				if score1 < score0 {
					bits |= 1 << (2 * i)
				}
			}
			off := (by*blocksX + bx) * 8
			linear[off] = byte(c0)
			linear[off+1] = byte(c0 >> 8)
			linear[off+2] = byte(c1)
			linear[off+3] = byte(c1 >> 8)
			binary.LittleEndian.PutUint32(linear[off+4:], bits)
		}
	}
	return scatterBlocksTiled(linear, width, height, 3, oldPayload)
}

// ReplacementSafety diz se a textura aceita importação sem arriscar o layout.
func (a *BackgroundArchive) ReplacementSafety(name string) (bool, string) {
	tex, err := a.GetTexture(name)
	if err != nil {
		return false, "Não foi possível ler " + name + ": " + err.Error()
	}
	if len(tex) < BCTHeader+8 {
		return false, "Não foi possível ler " + name + ": textura truncada"
	}
	format := int(tex[3])
	width := int(binary.BigEndian.Uint16(tex[4:6]))
	height := int(binary.BigEndian.Uint16(tex[6:8]))
	gpuFmt := int(tex[8])
	formatHint := int(tex[11])
	dataLen := len(tex) - BCTHeader
	if format == 0x02 && (gpuFmt == 0x1B || gpuFmt == 0x1C) {
		blockLog2 := 3
		blockSize := 8
		if gpuFmt == 0x1B {
			blockLog2 = 4
			blockSize = 16
		}
		if width < 4 || height < 4 || width%4 != 0 || height%4 != 0 {
			return false, "dimensão não é múltiplo de 4"
		}
		blocksX := width / 4
		blocksY := height / 4
		seen := make(map[int]bool)
		maxEnd := 0
		for by := 0; by < blocksY; by++ {
			for bx := 0; bx < blocksX; bx++ {
				offset := TiledOffset(bx, by, blocksX, blockLog2)
				if seen[offset] || offset+blockSize > dataLen {
					return false, "o swizzle dos blocos não cabe no payload desta entrada."
				}
				seen[offset] = true
				if offset+blockSize > maxEnd {
					maxEnd = offset + blockSize
				}
			}
		}
		entry := a.byName[name]
		if maxEnd > blocksX*blocksY*blockSize && entry != nil && entry.Mips > 1 {
			return false, name + ": o swizzle ocupa bytes demais e há mipmaps; reescrever arriscaria a cadeia de níveis."
		}
		return true, ""
	}
	layout := textureLayout(width, height, format, gpuFmt, dataLen, formatHint)
	if layout == nil {
		return false, "Layout não suportado para gravação: " +
			itoa(width) + "x" + itoa(height) + ", formato " + itoa(format) +
			", payload " + commaInt(dataLen) + " bytes."
	}
	return true, ""
}

func (a *BackgroundArchive) encodeTexture(oldTex, rgba []byte) ([]byte, error) {
	if len(oldTex) < BCTHeader+8 {
		return nil, dbErr("Textura BCT truncada")
	}
	format := int(oldTex[3])
	width := int(binary.BigEndian.Uint16(oldTex[4:6]))
	height := int(binary.BigEndian.Uint16(oldTex[6:8]))
	data := oldTex[BCTHeader:]
	gpuFmt := int(oldTex[8])
	var newBase []byte
	var err error
	if format == 0x02 && gpuFmt == 0x1B {
		newBase, err = EncodeBC5Tiled(rgba, width, height, data)
	} else if format == 0x02 && gpuFmt == 0x1C {
		newBase, err = EncodeCTX1Tiled(rgba, width, height, data)
	} else {
		layout := textureLayout(width, height, format, gpuFmt, len(data), int(oldTex[11]))
		if layout == nil {
			return nil, dbErr("Formato de textura não suportado para gravação (formato=%d, %dx%d).",
				format, width, height)
		}
		switch layout.Kind {
		case "argb_linear":
			newBase, err = encodeARGB(rgba, width, height)
		case "argb_tiled":
			newBase, err = encodeARGBTiled(rgba, width, height, data)
		case "bc3_tiled":
			newBase, err = a.encodeBC3Tiled(rgba, width, height, data)
		default:
			newBase, err = a.encodeDXT1Tiled(rgba, width, height, data)
		}
	}
	if err != nil {
		return nil, err
	}
	if len(newBase) > len(data) {
		return nil, dbErr("Textura %dx%d (formato %d) precisa de %s bytes e o payload original tem %s.",
			width, height, format, commaInt(len(newBase)), commaInt(len(data)))
	}
	out := make([]byte, 0, BCTHeader+len(data))
	out = append(out, oldTex[:BCTHeader]...)
	out = append(out, newBase...)
	out = append(out, data[len(newBase):]...)
	return out, nil
}

// TextureReplacement é uma textura nova em RGBA.
type TextureReplacement struct {
	Name string
	RGBA []byte
}

// EncodeTextureRGBA codifica RGBA usando o formato/tiling/mips da textura antiga.
func (a *BackgroundArchive) EncodeTextureRGBA(oldTex, rgba []byte) ([]byte, error) {
	return a.encodeTexture(oldTex, rgba)
}

// RawTextureReplacement é uma textura BCT já codificada (cabeçalho + dados).
type RawTextureReplacement struct {
	Name    string
	Texture []byte
}

func orderedReplacements(items []TextureReplacement) (map[string][]byte, []string) {
	values := make(map[string][]byte, len(items))
	order := make([]string, 0, len(items))
	for _, item := range items {
		if _, exists := values[item.Name]; !exists {
			order = append(order, item.Name)
		}
		values[item.Name] = item.RGBA
	}
	return values, order
}

// BuildWithReplacements reconstrói o arquivo trocando texturas por RGBA.
func (a *BackgroundArchive) BuildWithReplacements(replacements []TextureReplacement) ([]byte, error) {
	values, _ := orderedReplacements(replacements)
	newEntries := make([]ContainerEntry, 0, len(a.Entries))
	for _, entry := range a.Entries {
		if rgba, ok := values[entry.Name]; ok {
			safe, reason := a.ReplacementSafety(entry.Name)
			if !safe {
				return nil, dbErr("%s: %s", entry.Name, reason)
			}
			oldTex, err := a.GetTexture(entry.Name)
			if err != nil {
				return nil, err
			}
			newTex, err := a.encodeTexture(oldTex, rgba)
			if err != nil {
				return nil, err
			}
			var raw []byte
			if entry.IsCompressed {
				compressed, err := zlibCompressLevel9(newTex)
				if err != nil {
					return nil, dbErr("Falha ao comprimir %s: %v", entry.Name, err)
				}
				raw = make([]byte, 4+len(compressed))
				binary.BigEndian.PutUint32(raw[0:4], uint32(len(newTex)))
				copy(raw[4:], compressed)
			} else {
				raw = newTex
			}
			newEntries = append(newEntries, ContainerEntry{
				Name: entry.Name, Raw: raw, FileFormat: entry.FileFormat, Mips: entry.Mips,
			})
		} else {
			raw := sliceClamp(a.Data, entry.DataOffset, entry.DataOffset+entry.CompressedSize)
			newEntries = append(newEntries, ContainerEntry{
				Name: entry.Name, Raw: raw, FileFormat: entry.FileFormat, Mips: entry.Mips,
			})
		}
	}
	existing := make(map[string]bool, len(newEntries))
	for _, entry := range newEntries {
		existing[entry.Name] = true
	}
	_, order := orderedReplacements(replacements)
	if len(a.Entries) == 0 {
		return nil, dbErr("Arquivo sem textura doadora")
	}
	donor := a.Entries[0]
	for _, name := range order {
		if existing[name] {
			continue
		}
		oldTex, err := a.GetTexture(donor.Name)
		if err != nil {
			return nil, err
		}
		newTex, err := a.encodeTexture(oldTex, values[name])
		if err != nil {
			return nil, err
		}
		var raw []byte
		if donor.IsCompressed {
			compressed, err := zlibCompressLevel9(newTex)
			if err != nil {
				return nil, dbErr("Falha ao comprimir %s: %v", name, err)
			}
			raw = make([]byte, 4+len(compressed))
			binary.BigEndian.PutUint32(raw[0:4], uint32(len(newTex)))
			copy(raw[4:], compressed)
		} else {
			raw = newTex
		}
		newEntries = append(newEntries, ContainerEntry{Name: name, Raw: raw, FileFormat: 4, Mips: 0})
	}
	return a.rebuildContainer(newEntries)
}

// BuildWithRawReplacements reconstrói trocando entradas por BCT já codificado.
func (a *BackgroundArchive) BuildWithRawReplacements(replacements []RawTextureReplacement) ([]byte, error) {
	byName := make(map[string][]byte, len(replacements))
	for _, item := range replacements {
		byName[item.Name] = item.Texture
	}
	newEntries := make([]ContainerEntry, 0, len(a.Entries))
	for _, entry := range a.Entries {
		if newTex, ok := byName[entry.Name]; ok {
			var raw []byte
			if entry.IsCompressed {
				compressed, err := zlibCompressLevel9(newTex)
				if err != nil {
					return nil, dbErr("Falha ao comprimir %s: %v", entry.Name, err)
				}
				raw = make([]byte, 4+len(compressed))
				binary.BigEndian.PutUint32(raw[0:4], uint32(len(newTex)))
				copy(raw[4:], compressed)
			} else {
				raw = newTex
			}
			newEntries = append(newEntries, ContainerEntry{
				Name: entry.Name, Raw: raw, FileFormat: entry.FileFormat, Mips: entry.Mips,
			})
		} else {
			raw := sliceClamp(a.Data, entry.DataOffset, entry.DataOffset+entry.CompressedSize)
			newEntries = append(newEntries, ContainerEntry{
				Name: entry.Name, Raw: raw, FileFormat: entry.FileFormat, Mips: entry.Mips,
			})
		}
	}
	return a.rebuildContainer(newEntries)
}

// BuildWithReplacementsAndMips troca texturas e reconstrói os mipmaps usados à distância.
func (a *BackgroundArchive) BuildWithReplacementsAndMips(replacements []TextureReplacement) ([]byte, []string, error) {
	if len(replacements) == 0 {
		return a.Data, nil, nil
	}
	values, order := orderedReplacements(replacements)
	maps := make(map[string]*MipMap, len(order))
	mapOrder := make([]string, 0, len(order))
	for _, name := range order {
		if _, ok := a.byName[name]; !ok {
			return nil, nil, dbErr("Textura inexistente: %s", name)
		}
		mipMap, err := a.FindMipLevels(name, nil, 0, 8)
		if err != nil {
			return nil, nil, err
		}
		tex, err := a.GetTexture(name)
		if err != nil {
			return nil, nil, err
		}
		if len(tex)-BCTHeader > mipMap.BaseSize() && len(mipMap.Levels) == 0 {
			return nil, nil, dbErr("%s: não localizei os mipmaps; importação cancelada para não manter imagem antiga à distância.", name)
		}
		maps[name] = mipMap
		mapOrder = append(mapOrder, name)
	}
	draftBytes, err := a.BuildWithReplacements(replacements)
	if err != nil {
		return nil, nil, err
	}
	draft, err := BackgroundArchiveFromBytes(a.Path, draftBytes)
	if err != nil {
		return nil, nil, err
	}
	rawList := make([]RawTextureReplacement, 0, len(mapOrder))
	report := make([]string, 0)
	for _, name := range mapOrder {
		mipMap := maps[name]
		if len(mipMap.Levels) == 0 {
			continue
		}
		rgba, width, height, err := draft.DecodeTexture(name)
		if err != nil {
			return nil, nil, err
		}
		rebuilt, lines, err := draft.RebuildMipChain(name, mipMap, rgba, width, height, 0)
		if err != nil {
			return nil, nil, err
		}
		rawList = append(rawList, RawTextureReplacement{Name: name, Texture: rebuilt})
		report = append(report, name+": "+itoa(len(mipMap.Levels))+" mip(s) regenerado(s)")
		report = append(report, lines...)
	}
	_ = values
	result, err := draft.BuildWithRawReplacements(rawList)
	if err != nil {
		return nil, nil, err
	}
	return result, report, nil
}

// RebuildMipsFromReference repara um kit usando os offsets de um backup antigo.
func (a *BackgroundArchive) RebuildMipsFromReference(reference *BackgroundArchive, names []string) ([]byte, []string, error) {
	sortedNames := append([]string(nil), names...)
	sort.Strings(sortedNames)
	rawList := make([]RawTextureReplacement, 0, len(sortedNames))
	report := make([]string, 0)
	for _, name := range sortedNames {
		_, okHere := a.byName[name]
		_, okRef := reference.byName[name]
		if !okHere || !okRef {
			return nil, nil, dbErr("%s: ausente no arquivo ou no backup", name)
		}
		w1, h1, f1, err1 := a.TextureInfo(name)
		w2, h2, f2, err2 := reference.TextureInfo(name)
		if err1 != nil || err2 != nil || w1 != w2 || h1 != h2 || f1 != f2 {
			return nil, nil, dbErr("%s: formato ou dimensões diferem do backup", name)
		}
		mipMap, err := reference.FindMipLevels(name, nil, 0, 8)
		if err != nil {
			return nil, nil, err
		}
		if len(mipMap.Levels) == 0 {
			return nil, nil, dbErr("%s: backup sem mipmaps localizáveis", name)
		}
		rgba, width, height, err := a.DecodeTexture(name)
		if err != nil {
			return nil, nil, err
		}
		rebuilt, lines, err := a.RebuildMipChain(name, mipMap, rgba, width, height, 0)
		if err != nil {
			return nil, nil, err
		}
		rawList = append(rawList, RawTextureReplacement{Name: name, Texture: rebuilt})
		report = append(report, name+": "+itoa(len(mipMap.Levels))+" mip(s) reparado(s)")
		report = append(report, lines...)
	}
	result, err := a.BuildWithRawReplacements(rawList)
	if err != nil {
		return nil, nil, err
	}
	return result, report, nil
}

func (a *BackgroundArchive) rebuildContainer(newEntries []ContainerEntry) ([]byte, error) {
	if len(a.Entries) == 0 {
		return nil, dbErr("Arquivo sem entradas")
	}
	headerDataStart := 0
	if len(a.Data) >= 8 {
		headerDataStart = int(binary.LittleEndian.Uint32(a.Data[4:8]))
	}
	startAlignment, ok := InferStartAlignment(headerDataStart, a.Entries[0].DataOffset)
	extra := 0
	if ok {
		extra = startAlignment
	}
	offsetsSizes := make([][2]int, len(a.Entries))
	for i, entry := range a.Entries {
		offsetsSizes[i] = [2]int{entry.DataOffset, entry.CompressedSize}
	}
	alignment := InferContainerAlignment(offsetsSizes, extra)
	start := -1
	if ok {
		start = startAlignment
	}
	return BuildContainer(BigMagic, newEntries, alignment, start)
}

// TexFile representa um .tex (BigFile com várias texturas).
type TexFile struct {
	Path      string
	Archive   *BackgroundArchive
	EntryName string
	Width     int
	Height    int
	Format    int
	Mips      uint32
}

// LoadTex carrega um .tex e escolhe a primeira entrada .bct.
func LoadTex(path string) (*TexFile, error) {
	archive, err := LoadBackground(path)
	if err != nil {
		return nil, err
	}
	var chosen *BGEntry
	for i := range archive.Entries {
		entry := &archive.Entries[i]
		if strings.HasSuffix(strings.ToLower(entry.Name), ".bct") {
			chosen = entry
			break
		}
	}
	if chosen == nil {
		return nil, dbErr(".tex não contém texturas .bct")
	}
	width, height, format, err := archive.TextureInfo(chosen.Name)
	if err != nil {
		return nil, err
	}
	return &TexFile{
		Path: path, Archive: archive, EntryName: chosen.Name,
		Width: width, Height: height, Format: format, Mips: chosen.Mips,
	}, nil
}

// TextureData devolve o payload (sem cabeçalho) da textura escolhida.
func (t *TexFile) TextureData() ([]byte, error) {
	tex, err := t.Archive.GetTexture(t.EntryName)
	if err != nil {
		return nil, err
	}
	if len(tex) < BCTHeader {
		return nil, dbErr("Textura BCT truncada")
	}
	return tex[BCTHeader:], nil
}

// Decode decodifica a textura escolhida.
func (t *TexFile) Decode() ([]byte, int, int, error) {
	return t.Archive.DecodeTexture(t.EntryName)
}
